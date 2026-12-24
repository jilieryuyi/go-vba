package interpreter

import (
	"errors"
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// cloneOwnedObjectReferencesSafely converts a panic from a host-provided
// Automation reference cloner into an ordinary boundary error. Clone hooks are
// external code just like Invoke/Let/Set hooks: a panic must not bypass the
// caller's cleanup path for snapshots already acquired in the same operation.
func cloneOwnedObjectReferencesSafely(value runtime.Variant) (clone runtime.Variant, err error) {
	completed := false
	defer func() {
		if !completed {
			panicErr := interpreterCallbackPanic("COM object AddRef callback panicked", recover())
			err = fmt.Errorf("COM object AddRef panicked: %w", panicErr)
		}
	}()
	clone, err = runtime.CloneOwnedObjectReferences(value)
	completed = true
	return clone, err
}

func (c *EvaluationContext) cloneOwnedObjectReferences(value runtime.Variant) (runtime.Variant, error) {
	clone, err := cloneOwnedObjectReferencesSafely(value)
	if err == nil {
		return clone, nil
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if errors.As(err, &pending) {
		c.retainPendingCloneCleanup(pending)
	}
	return runtime.Variant{}, err
}

// closeTemporaryVariants releases temporary object-reference graphs in reverse
// argument order. Failed releases remain attached to the EvaluationContext so
// Close can retry them even when the caller is unwinding a Go panic.
func closeOwnedObjectReferencesSafely(value runtime.Variant) (err error) {
	completed := false
	defer func() {
		if !completed {
			panicErr := interpreterCallbackPanic("COM object Release callback panicked", recover())
			err = fmt.Errorf("COM object Release panicked: %w", panicErr)
		}
	}()
	err = runtime.CloseOwnedObjectReferences(value)
	completed = true
	return err
}

func (c *EvaluationContext) closeTemporaryVariants(values []runtime.Variant) error {
	var result error
	for i := len(values) - 1; i >= 0; i-- {
		if err := closeOwnedObjectReferencesSafely(values[i]); err != nil {
			c.pendingVariantCleanup = append(c.pendingVariantCleanup, c.trackVariantCleanup(values[i]))
			result = errors.Join(result, fmt.Errorf("close temporary Host argument/result %d: %w", i+1, err))
		}
	}
	return result
}

// invokeHostMemberCall defines a strict borrow/return boundary for opaque Host
// member adapters. Arguments are borrowed for the duration of invoke; adapters
// that retain them must clone their owned object references. A returned Variant
// is snapshotted before argument cleanup, and the adapter's returned temporary
// is then released. This also handles a result that aliases one of the inputs.
func (c *EvaluationContext) invokeHostMemberCall(
	arguments []runtime.Variant,
	invoke func() (runtime.Variant, error),
) (result runtime.Variant, resultErr error) {
	argumentsClosed := false
	defer func() {
		// This path is principally for a Host callback panic. Preserve the
		// original panic while retaining failed cleanup for EvaluationContext.Close.
		if !argumentsClosed {
			resultErr = errors.Join(resultErr, c.closeTemporaryVariants(arguments))
		}
	}()

	raw, invokeErr := invoke()
	if invokeErr != nil {
		rawCloseErr := c.closeTemporaryVariants([]runtime.Variant{raw})
		argumentCloseErr := c.closeTemporaryVariants(arguments)
		argumentsClosed = true
		return runtime.Variant{}, errors.Join(invokeErr, rawCloseErr, argumentCloseErr)
	}

	retained, cloneErr := c.cloneOwnedObjectReferences(raw)
	rawCloseErr := c.closeTemporaryVariants([]runtime.Variant{raw})
	argumentCloseErr := c.closeTemporaryVariants(arguments)
	argumentsClosed = true
	if cloneErr != nil {
		return runtime.Variant{}, errors.Join(
			fmt.Errorf("retain Host member result: %w", cloneErr),
			rawCloseErr,
			argumentCloseErr,
		)
	}
	if rawCloseErr != nil || argumentCloseErr != nil {
		retainedCloseErr := c.closeTemporaryVariants([]runtime.Variant{retained})
		return runtime.Variant{}, errors.Join(rawCloseErr, argumentCloseErr, retainedCloseErr)
	}
	return retained, nil
}


// invokeHostMemberSetter gives opaque Host Let/Set callbacks an independently
// owned snapshot of every input. A Host that retains an argument must clone
// its owned object references before returning; the interpreter releases the
// call-scoped snapshots after the callback.
func (c *EvaluationContext) invokeHostMemberSetter(
	arguments []runtime.Variant,
	invoke func([]runtime.Variant) error,
) (resultErr error) {
	owned := make([]runtime.Variant, 0, len(arguments))
	for i, argument := range arguments {
		clone, err := c.cloneOwnedObjectReferences(argument)
		if err != nil {
			return errors.Join(
				fmt.Errorf("retain Host setter argument %d: %w", i+1, err),
				c.closeTemporaryVariants(owned),
			)
		}
		owned = append(owned, clone)
	}
	closed := false
	defer func() {
		if !closed {
			resultErr = errors.Join(resultErr, c.closeTemporaryVariants(owned))
		}
	}()
	invokeErr := invoke(owned)
	cleanupErr := c.closeTemporaryVariants(owned)
	closed = true
	return errors.Join(invokeErr, cleanupErr)
}


// retainLValueVariantSnapshots gives a persistent ByRef/property l-value its
// own object-reference graph. The environment active when the l-value is
// resolved owns these snapshots; closing a callee activation that merely
// borrows the l-value must not release them. Failed releases remain registered
// with that owner environment for a later Close retry.
func (c *EvaluationContext) cloneEnvironmentOwnedObjectReferences(value runtime.Variant) (runtime.Variant, error) {
	return c.cloneEnvironmentOwnedObjectReferencesFor(c.Variables, value)
}

func (c *EvaluationContext) cloneEnvironmentOwnedObjectReferencesFor(owner *Environment, value runtime.Variant) (clone runtime.Variant, err error) {
	if owner == nil {
		return c.cloneOwnedObjectReferences(value)
	}
	completed := false
	defer func() {
		if !completed {
			panicErr := interpreterCallbackPanic("COM object AddRef callback panicked", recover())
			err = fmt.Errorf("COM object AddRef panicked: %w", panicErr)
		}
	}()
	clone, err = cloneEnvironmentOwnedObjectReferences(owner, value)
	completed = true
	if err != nil {
		var pending *runtime.PendingObjectReferenceCleanup
		if errors.As(err, &pending) {
			owner.retainPendingCloneCleanup(err)
		}
		return runtime.Variant{}, err
	}
	return clone, nil
}

func (c *EvaluationContext) retainLValueVariantSnapshots(values []runtime.Variant) ([]runtime.Variant, error) {
	return c.retainLValueVariantSnapshotsForEnvironment(c.Variables, values)
}

func (c *EvaluationContext) retainLValueVariantSnapshotsForEnvironment(owner *Environment, values []runtime.Variant) ([]runtime.Variant, error) {
	if owner != nil {
		// Keep the Environment alive from the first owner-aware AddRef through
		// publication of the matching cleanup records. Close uses TryLock, so a
		// Host callback that re-enters Close is rejected instead of completing
		// teardown in the clone/registration gap.
		owner.dispatchMu.RLock()
		if owner.closing {
			owner.dispatchMu.RUnlock()
			return nil, ErrEnvironmentClosing
		}
		if owner.closed {
			// Preserve the low-level setup path for contexts whose Environment
			// has already completed teardown: these snapshots are context-owned.
			owner.dispatchMu.RUnlock()
			owner = nil
		} else {
			defer owner.dispatchMu.RUnlock()
		}
	}

	owned := make([]runtime.Variant, 0, len(values))
	for i, value := range values {
		var clone runtime.Variant
		var err error
		if owner != nil {
			clone, err = c.cloneEnvironmentOwnedObjectReferencesFor(owner, value)
		} else {
			clone, err = c.cloneOwnedObjectReferences(value)
		}
		if err != nil {
			return nil, errors.Join(
				fmt.Errorf("retain l-value argument %d: %w", i+1, err),
				c.closeTemporaryVariants(owned),
			)
		}
		owned = append(owned, clone)
	}
	if owner != nil {
		if c.cleanupDependencies == nil {
			c.cleanupDependencies = NewCleanupDependencyRegistry()
		}
		if err := owner.retainLValueSnapshotsUnderDispatchLease(owned, c.cleanupDependencies); err != nil {
			return nil, errors.Join(
				fmt.Errorf("register persistent l-value snapshots with Environment: %w", err),
				c.closeTemporaryVariants(owned),
			)
		}
	} else {
		// A context without an active Environment still owns the snapshot; this
		// fallback is used only during low-level setup and is retried by Close.
		for _, snapshot := range owned {
			c.pendingLValueCleanup = append(c.pendingLValueCleanup, c.trackLValueCleanup(snapshot))
		}
	}
	return owned, nil
}
