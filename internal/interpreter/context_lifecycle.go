package interpreter

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// ErrHostCleanupPending indicates that EvaluationContext.Close retained one or more
// Host cleanup obligations and deferred class/environment teardown for a retry.
var ErrHostCleanupPending = errors.New("VBA Host cleanup obligations remain; context teardown is retryable")

// beginOperation admits one ownerless proxy operation. It deliberately counts
// rather than holds a mutex across callbacks, so nested Host re-entry remains
// legal. Close seals admission atomically and refuses to tear down while an
// Close-blocking operation is still executing.
func (c *EvaluationContext) beginOperation() (func(), error) {
	if c == nil {
		return nil, ErrEvaluationContextClosed
	}
	c.operationMu.Lock()
	if c.closedState.Load() || (c.closingState.Load() && c.teardownDepth.Load() == 0) {
		c.operationMu.Unlock()
		return nil, ErrEvaluationContextClosed
	}
	c.activeOperations++
	c.activeCloseBlockingOperations++
	c.operationMu.Unlock()
	var releaseOnce sync.Once
	return func() {
		releaseOnce.Do(func() {
			c.operationMu.Lock()
			if c.activeOperations > 0 {
				c.activeOperations--
			}
			if c.activeCloseBlockingOperations > 0 {
				c.activeCloseBlockingOperations--
			}
			c.operationMu.Unlock()
		})
	}, nil
}

// beginClassHostOperation admits a class-member Host call whose instance
// invocation lease, rather than the Context operation count, protects teardown.
// Close may enter retryable cleanup and report the retained instance instead
// of rejecting the call as a generic active operation.
func (c *EvaluationContext) beginClassHostOperation() (func(), error) {
	if c == nil {
		return nil, ErrEvaluationContextClosed
	}
	c.operationMu.Lock()
	if c.closedState.Load() || (c.closingState.Load() && c.teardownDepth.Load() == 0) {
		c.operationMu.Unlock()
		return nil, ErrEvaluationContextClosed
	}
	c.activeOperations++
	c.activeClassHostOperations.Add(1)
	c.operationMu.Unlock()
	var releaseOnce sync.Once
	return func() {
		releaseOnce.Do(func() {
			c.operationMu.Lock()
			if c.activeOperations > 0 {
				c.activeOperations--
			}
			c.operationMu.Unlock()
			c.activeClassHostOperations.Add(-1)
		})
	}, nil
}

// beginAdmittedOperation admits one further step of work that Close already
// accepted before sealing admission. A class-member invocation that was in
// flight when teardown began still has to publish its final parameter
// snapshots, so this entry only rejects a completed teardown. Sealing remains
// authoritative for work that had not started yet.
func (c *EvaluationContext) beginAdmittedOperation() (func(), error) {
	if c == nil {
		return nil, ErrEvaluationContextClosed
	}
	c.operationMu.Lock()
	if c.closedState.Load() {
		c.operationMu.Unlock()
		return nil, ErrEvaluationContextClosed
	}
	c.activeOperations++
	c.operationMu.Unlock()
	var releaseOnce sync.Once
	return func() {
		releaseOnce.Do(func() {
			c.operationMu.Lock()
			if c.activeOperations > 0 {
				c.activeOperations--
			}
			c.operationMu.Unlock()
		})
	}, nil
}

// beginExternalOperation admits callbacks originating outside the interpreter.
// Unlike beginOperation, it never permits admission during teardown: teardownDepth
// is reserved for cleanup code that must re-enter internal proxy paths, not for
// late notifications from external event sources.
func (c *EvaluationContext) beginExternalOperation() (func(), error) {
	if c == nil {
		return nil, ErrEvaluationContextClosed
	}
	c.operationMu.Lock()
	if c.closedState.Load() || c.closingState.Load() {
		c.operationMu.Unlock()
		return nil, ErrEvaluationContextClosed
	}
	c.activeOperations++
	c.activeCloseBlockingOperations++
	c.activeExternalOperations++
	c.operationMu.Unlock()
	var releaseOnce sync.Once
	return func() {
		releaseOnce.Do(func() {
			c.operationMu.Lock()
			if c.activeOperations > 0 {
				c.activeOperations--
			}
			if c.activeCloseBlockingOperations > 0 {
				c.activeCloseBlockingOperations--
			}
			if c.activeExternalOperations > 0 {
				c.activeExternalOperations--
			}
			c.operationMu.Unlock()
		})
	}, nil
}

// sealOperationsForClose prevents new external proxy operations from entering.
// Ordinary operations and caller-owned external invocations must finish before
// teardown starts. Class-member Host calls use beginClassHostOperation instead;
// their instance invocation leases keep the class registered and let Close
// report retryable cleanup-pending.
func (c *EvaluationContext) sealOperationsForClose() error {
	c.operationMu.Lock()
	defer c.operationMu.Unlock()
	if c.activeCloseBlockingOperations != 0 {
		return ErrEvaluationContextCloseReentrant
	}
	c.closing = true
	c.closingState.Store(true)
	return nil
}

// ensureOpen prevents a context from being reused once teardown has started.
// Close remains callable while closing so failed releases can be retried.
func (c *EvaluationContext) ensureOpen() error {
	if c == nil || c.closedState.Load() {
		return ErrEvaluationContextClosed
	}
	// A Host callback may request Close while a class-member transaction is
	// binding arguments. The already-admitted transaction must still execute
	// its VBA body and publish ByRef values; new Host transactions are rejected
	// by beginClassHostOperation after closing starts.
	if c.closingState.Load() && c.teardownDepth.Load() == 0 && c.activeClassHostOperations.Load() == 0 {
		return ErrEvaluationContextClosed
	}
	return nil
}

// ensureOpenForAdmittedOperation mirrors ensureOpen for work the Context
// accepted before teardown began: only completion closes it.
func (c *EvaluationContext) ensureOpenForAdmittedOperation() error {
	if c == nil || c.closedState.Load() {
		return ErrEvaluationContextClosed
	}
	return nil
}

// retainPendingHostLeaseCleanup transfers a failed lease-release obligation
// to context teardown. The closure itself retains only leases whose release
// has not yet succeeded.
const (
	cleanupOwnerHostLease = "context:host-lease"
	cleanupOwnerEnumerator = "context:enumerator"
	cleanupOwnerTransaction = "context:transaction"
	cleanupOwnerEnvironment = "context:environment"
	cleanupOwnerEnvironmentRetry = "context:environment-retry"
	cleanupOwnerProcedureFrame = "context:procedure-frame"
	cleanupOwnerCloneRollback = "context:clone-rollback"
	cleanupOwnerVariant = "context:variant"
	cleanupOwnerLValue = "context:lvalue-snapshot"
	cleanupOwnerEnvironmentLValue = "environment:lvalue-snapshot"
)

// trackCleanupObligation binds a retry callback to one stable dependency token.
// The token is completed only after the callback succeeds; failures retain both
// the callback and its original obligation for the next Close pass.
func (c *EvaluationContext) closeTrackedEnvironment(environment *Environment) error {
	return c.closeTrackedEnvironmentAs(environment, cleanupOwnerEnvironment)
}

func (c *EvaluationContext) recordCleanupRegistrationError(err error) {
	if c == nil || err == nil { return }
	c.cleanupRegistrationErrors = append(c.cleanupRegistrationErrors, err)
}

// CleanupRegistrationErrors returns a detached snapshot of failures to create
// diagnostic dependency tokens. Cleanup queues remain the authoritative owners.
func (c *EvaluationContext) CleanupRegistrationErrors() []error {
	if c == nil || len(c.cleanupRegistrationErrors) == 0 { return nil }
	return append([]error(nil), c.cleanupRegistrationErrors...)
}

func (c *EvaluationContext) ensureEnvironmentCleanupToken(environment *Environment, owner string) (*CleanupDependencyToken, error) {
	token, _, err := c.resolveEnvironmentCleanupToken(environment, owner, true, false)
	return token, err
}

// resolveEnvironmentCleanupToken binds an Environment to a diagnostic
// dependency token. Teardown callers pass recordDiagnostics=false: their
// tokenless fallback is the documented ownership record, so an exhausted
// registry there is not a degradation worth double-reporting.
func (c *EvaluationContext) resolveEnvironmentCleanupToken(environment *Environment, owner string, recordDiagnostics bool, provisional bool) (*CleanupDependencyToken, bool, error) {
	if environment == nil || c == nil {
		return nil, false, nil
	}
	if c.cleanupDependencies == nil {
		c.cleanupDependencies = NewCleanupDependencyRegistry()
	}
	environment.cleanupTokenMu.Lock()
	defer environment.cleanupTokenMu.Unlock()
	if environment.ownerContext != nil && environment.ownerContext != c {
		return nil, false, fmt.Errorf("Environment is already associated with another EvaluationContext: %w", ErrCleanupDependencyOwnerMismatch)
	}
	environment.ownerContext = c
	token := environment.contextCleanupToken
	if token != nil && environment.contextCleanupRegistry == c.cleanupDependencies && token.IsCompleted() {
		// A completed token is no longer an obligation. Drop the stale
		// attachment so a later teardown registers a fresh dependency instead
		// of inheriting an owner that already discharged its obligation.
		environment.contextCleanupToken = nil
		environment.contextCleanupRegistry = nil
		environment.contextCleanupTokenProvisional = false
		token = nil
	}
	if token != nil && environment.contextCleanupRegistry != c.cleanupDependencies {
		err := fmt.Errorf("Environment cleanup token belongs to another context registry: %w", ErrCleanupDependencyOwnerMismatch)
		c.recordCleanupRegistrationError(err)
		return nil, false, err
	}
	created := false
	if token == nil {
		var err error
		token, err = c.cleanupDependencies.Register(owner)
		if err != nil {
			wrapped := fmt.Errorf("register Environment cleanup dependency: %w", err)
			if recordDiagnostics {
				c.recordCleanupRegistrationError(wrapped)
			}
			return nil, false, wrapped
		}
		environment.contextCleanupToken = token
		environment.contextCleanupRegistry = c.cleanupDependencies
		environment.contextCleanupTokenProvisional = provisional
		created = true
	} else if !provisional {
		environment.contextCleanupTokenProvisional = false
	}
	return token, created, nil
}

func (c *EvaluationContext) retainPendingFrameCleanup(frame *Environment) error {
	if c == nil || frame == nil {
		return nil
	}
	// Bind the obligation at the point ownership transfers to the context,
	// not later when a Close pass happens to drain the frame queue. The queue
	// itself remains the fallback ownership record if token registration fails.
	if c.frameCleanupRetained == nil {
		c.frameCleanupRetained = make(map[*Environment]struct{})
	}
	// Keep one ownership marker across detached Close batches. A callback may
	// re-transfer the same activation while its previous queue entry is being
	// drained; deduplication prevents duplicate Close attempts and token counts.
	if _, retained := c.frameCleanupRetained[frame]; retained {
		return nil
	}
	_, tokenErr := c.ensureEnvironmentCleanupToken(frame, cleanupOwnerProcedureFrame)
	c.frameCleanupRetained[frame] = struct{}{}
	c.pendingFrameCleanup = append(c.pendingFrameCleanup, frame)
	if tokenErr != nil {
		return fmt.Errorf("register procedure activation cleanup dependency: %w", tokenErr)
	}
	return nil
}

// requireCleanupTokenReady prevents a queue callback from releasing a
// prerequisite resource while dependent obligations are still pending.
func requireCleanupTokenReady(token *CleanupDependencyToken, resource string) error {
	if token == nil || token.IsCompleted() || token.CanComplete() {
		return nil
	}
	return fmt.Errorf("%w: %s token %d still has dependent cleanup obligations",
		ErrCleanupDependencyBlocked, resource, token.ID())
}

func (c *EvaluationContext) closeTrackedEnvironmentAs(environment *Environment, owner string) error {
	if environment == nil {
		return nil
	}
	if c == nil {
		return environment.Close()
	}
	token, _, err := c.resolveEnvironmentCleanupToken(environment, owner, false, false)
	if err != nil {
		// Token IDs are diagnostic ownership metadata; the retained queue is
		// still the authoritative fallback when the registry is exhausted.
		// Do not bypass registry/owner mismatches: another context may own it.
		if errors.Is(err, ErrCleanupDependencyIDExhausted) {
			return environment.Close()
		}
		return err
	}
	// A tracked child must be discharged before its parent Environment.
	// Register both tokens at the point the child enters tracked teardown so
	// the parent token exists even when the child's first Close attempt fails.
	if parent := environment.parent; parent != nil {
		parentToken, _, parentErr := c.resolveEnvironmentCleanupToken(parent, cleanupOwnerEnvironment, true, true)
		if parentErr != nil {
			return fmt.Errorf("register parent Environment cleanup dependency: %w", parentErr)
		}
		if parentToken != nil && token != nil {
			if dependencyErr := c.cleanupDependencies.AddCleanupDependency(token, parentToken); dependencyErr != nil {
				return fmt.Errorf("link child Environment cleanup before parent: %w", dependencyErr)
			}
		}
	}
	if err := requireCleanupTokenReady(token, "Environment"); err != nil {
		return err
	}
	currentOwner := token.Owner()
	if currentOwner != owner && currentOwner != cleanupOwnerEnvironmentRetry {
		// A retry owner may observe an Environment whose first owner is still
		// inside Host Release. The obligation has not failed yet, so there is
		// nothing to retry: report the overlap instead of an ownership
		// invariant violation. The first owner either completes the token or
		// transfers it to the retry owner, and only then may a retry proceed.
		if owner == cleanupOwnerEnvironmentRetry && currentOwner == cleanupOwnerEnvironment {
			return ErrEnvironmentClosing
		}
		return fmt.Errorf("Environment cleanup token owner changed unexpectedly: %w", ErrCleanupDependencyOwnerMismatch)
	}
	if err := environment.Close(); err != nil {
		if currentOwner == owner {
			if transferErr := token.TransferFrom(owner, cleanupOwnerEnvironmentRetry); transferErr != nil {
				return errors.Join(err, fmt.Errorf("transfer failed Environment cleanup to retry owner: %w", transferErr))
			}
		}
		return err
	}
	// Complete and detach the Environment's token under the same mutex used
	// by ensureEnvironmentCleanupToken. Otherwise another Context can observe
	// the completed token in the interval between Complete and pointer reset,
	// mistake it for a live obligation, and fail with an owner mismatch.
	environment.cleanupTokenMu.Lock()
	if environment.contextCleanupToken == token {
		token.Complete()
		environment.contextCleanupToken = nil
		environment.contextCleanupRegistry = nil
		environment.contextCleanupTokenProvisional = false
	}
	environment.cleanupTokenMu.Unlock()
	// Parent tokens created solely as hierarchy gates are diagnostic barriers,
	// not ownership claims. Once every child has completed, discharge that
	// provisional token; a separately tracked parent token is never completed here.
	if parent := environment.parent; parent != nil {
		parent.cleanupTokenMu.Lock()
		parentToken := parent.contextCleanupToken
		if parent.contextCleanupTokenProvisional && parentToken != nil && parentToken.CanComplete() {
			parentToken.Complete()
			parent.contextCleanupToken = nil
			parent.contextCleanupRegistry = nil
			parent.contextCleanupTokenProvisional = false
		}
		parent.cleanupTokenMu.Unlock()
	}
	return nil
}

func (c *EvaluationContext) trackCleanupObligationEntry(owner string, cleanup func() error) trackedCleanupObligation {
	entry := trackedCleanupObligation{cleanup: cleanup}
	if c == nil || cleanup == nil {
		return entry
	}
	if c.cleanupDependencies == nil {
		c.cleanupDependencies = NewCleanupDependencyRegistry()
	}
	token, err := c.cleanupDependencies.Register(owner)
	if err == nil {
		entry.token = token
	} else {
		c.recordCleanupRegistrationError(fmt.Errorf("register %s cleanup dependency: %w", owner, err))
	}
	// The callback remains queued even if diagnostic token registration fails.
	// Its ownership is represented by the queue entry itself.
	return entry
}

func (c *EvaluationContext) trackCleanupObligation(owner string, cleanup func() error) func() error {
	entry := c.trackCleanupObligationEntry(owner, cleanup)
	return func() error {
		if err := requireCleanupTokenReady(entry.token, "tracked cleanup"); err != nil {
			return err
		}
		if entry.cleanup == nil {
			if entry.token != nil {
				entry.token.Complete()
			}
			return nil
		}
		// Use the same panic boundary as the context's other retry callbacks.
		// A panic is a failed cleanup attempt, not a reason to lose its token
		// from the lifecycle history before the outer queue can retain it.
		if err := retryContextCleanup(entry.cleanup); err != nil {
			if entry.token != nil {
				entry.token.RecordFailure(err)
			}
			return err
		}
		if entry.token != nil {
			entry.token.Complete()
		}
		return nil
	}
}

func (c *EvaluationContext) trackLValueCleanup(value runtime.Variant) trackedVariantCleanup {
	if c.cleanupDependencies == nil {
		c.cleanupDependencies = NewCleanupDependencyRegistry()
	}
	token, err := c.cleanupDependencies.Register(cleanupOwnerLValue)
	if err != nil {
		c.recordCleanupRegistrationError(fmt.Errorf("register LValue cleanup dependency: %w", err))
		return trackedVariantCleanup{value: value, deferred: c.lvalueCleanupDraining}
	}
	return trackedVariantCleanup{value: value, token: token, deferred: c.lvalueCleanupDraining}
}

func (c *EvaluationContext) trackVariantCleanup(value runtime.Variant) trackedVariantCleanup {
	if c.cleanupDependencies == nil {
		c.cleanupDependencies = NewCleanupDependencyRegistry()
	}
	token, err := c.cleanupDependencies.Register(cleanupOwnerVariant)
	if err != nil {
		c.recordCleanupRegistrationError(fmt.Errorf("register Variant cleanup dependency: %w", err))
		return trackedVariantCleanup{value: value}
	}
	return trackedVariantCleanup{value: value, token: token}
}

func (c *EvaluationContext) retainPendingCloneCleanup(cleanup *runtime.PendingObjectReferenceCleanup) {
	if c == nil || cleanup == nil {
		return
	}
	// Cleanup may have been discharged by another owner while its original
	// error is still propagating. Never recreate a dependency token for a
	// completed obligation; an in-flight retry remains transferable.
	if _, _, complete := cleanup.Status(); complete {
		return
	}
	if c.cloneCleanupRetained == nil {
		c.cloneCleanupRetained = make(map[*runtime.PendingObjectReferenceCleanup]struct{})
	}
	// Keep one in-flight marker across detached batches so reentrant handoffs
	// cannot enqueue the same retry handle twice.
	if _, retained := c.cloneCleanupRetained[cleanup]; retained {
		return
	}
	if c.cleanupDependencies == nil {
		c.cleanupDependencies = NewCleanupDependencyRegistry()
	}
	var token *CleanupDependencyToken
	if registered, err := c.cleanupDependencies.Register(cleanupOwnerCloneRollback); err == nil {
		token = registered
	} else {
		c.recordCleanupRegistrationError(fmt.Errorf("register clone rollback cleanup dependency: %w", err))
	}
	c.cloneCleanupRetained[cleanup] = struct{}{}
	c.pendingCloneCleanup = append(c.pendingCloneCleanup, trackedCloneCleanup{cleanup: cleanup, token: token})
}

func (c *EvaluationContext) linkEnumeratorAndHostLeaseDependencies(enumerator *CleanupDependencyToken) {
	if c == nil || enumerator == nil || c.cleanupDependencies == nil { return }
	for _, lease := range c.pendingHostLeaseCleanup {
		if lease.token == nil { continue }
		if err := c.cleanupDependencies.AddCleanupDependency(enumerator, lease.token); err != nil {
			c.recordCleanupRegistrationError(fmt.Errorf("link For Each enumerator to Host lease: %w", err))
		}
	}
}

func (c *EvaluationContext) retainPendingHostLeaseCleanup(release func() error) {
	if c == nil || release == nil { return }
	entry := c.trackCleanupObligationEntry(cleanupOwnerHostLease, release)
	c.pendingHostLeaseCleanup = append(c.pendingHostLeaseCleanup, entry)
	if entry.token == nil { return }
	// A lease can be transferred to the context after an enumerator has
	// already failed to close. Link both acquisition orders, not just the
	// case where the lease was pending before For Each began.
	for _, enumerator := range c.pendingEnumeratorCleanup {
		if enumerator.token == nil { continue }
		if err := c.cleanupDependencies.AddCleanupDependency(enumerator.token, entry.token); err != nil {
			c.recordCleanupRegistrationError(fmt.Errorf("link Host lease to pending For Each enumerator: %w", err))
		}
	}
}

func (c *EvaluationContext) retainPendingEnumeratorCleanup(release func() error) {
	if c == nil || release == nil { return }
	entry := c.trackCleanupObligationEntry(cleanupOwnerEnumerator, release)
	c.pendingEnumeratorCleanup = append(c.pendingEnumeratorCleanup, entry)
	c.linkEnumeratorAndHostLeaseDependencies(entry.token)
}

// RetainHostArgumentTransactionCleanup transfers a retryable rejected-Begin
// cleanup obligation to this context. The callback is queued for Close; it is
// never invoked inline. Transfers are rejected after admission is sealed and
// after teardown has completed. An operation admitted before a competing
// Close claim may still transfer its partial-Begin cleanup while Close is
// failing to seal around that active operation. EvaluationContext lifecycle
// methods otherwise require caller serialization; the context is not
// generally goroutine-safe.
func (c *EvaluationContext) RetainHostArgumentTransactionCleanup(cleanup func() error) error {
	if c == nil || cleanup == nil {
		return fmt.Errorf("%w: context and cleanup callback are required", ErrEvaluationContextClosed)
	}
	// Serialize admission with sealOperationsForClose. Without this lock, a
	// caller could pass the atomic state checks, pause, and append after Close
	// detached pendingTransactionCleanup, losing the newly transferred handle.
	c.operationMu.Lock()
	defer c.operationMu.Unlock()
	if c.closedState.Load() {
		return ErrEvaluationContextClosed
	}
	// Close claims closeActive before it takes operationMu. An operation
	// that already owns an operation lease may still need to transfer a
	// partially-created transaction's cleanup obligation during that window.
	// Close cannot detach queues while activeOperations is non-zero: its seal
	// attempt will fail under this same mutex. Permit that in-flight transfer,
	// but continue rejecting reentrant transfers when no operation is active.
	if c.closeActive.Load() && c.activeOperations == 0 {
		return ErrEvaluationContextCloseReentrant
	}
	if c.closingState.Load() {
		return ErrEvaluationContextClosed
	}
	entry := c.trackCleanupObligationEntry(cleanupOwnerTransaction, cleanup)
	c.pendingTransactionCleanup = append(c.pendingTransactionCleanup, entry)
	return nil
}

// HostTransactionCleanupErrors returns a defensive snapshot of every failed
// rejected-transaction cleanup attempt observed by this context. Historical
// failures remain available after a later retry succeeds and the context closes.
// The returned slice is detached; callers cannot mutate the context's history.
// Like other EvaluationContext lifecycle APIs, this method requires callers to
// serialize access with execution and Close.
func (c *EvaluationContext) HostTransactionCleanupErrors() []error {
	if c == nil || len(c.transactionCleanupErrors) == 0 {
		return nil
	}
	return append([]error(nil), c.transactionCleanupErrors...)
}

// HostLeaseCleanupErrors returns a defensive snapshot of failed Host ByRef lease cleanup batches.
// History is retained after a later retry succeeds and the context closes.
// Callers must serialize this read with EvaluationContext lifecycle operations.
func (c *EvaluationContext) HostLeaseCleanupErrors() []error {
	if c == nil || len(c.hostLeaseCleanupErrors) == 0 {
		return nil
	}
	return append([]error(nil), c.hostLeaseCleanupErrors...)
}

// HostEnumeratorCleanupErrors returns a defensive snapshot of failed Host enumerator cleanup batches.
// History is retained after a later retry succeeds and the context closes.
// Callers must serialize this read with EvaluationContext lifecycle operations.
func (c *EvaluationContext) HostEnumeratorCleanupErrors() []error {
	if c == nil || len(c.hostEnumeratorCleanupErrors) == 0 {
		return nil
	}
	return append([]error(nil), c.hostEnumeratorCleanupErrors...)
}

func retryContextCleanup(release func() error) (err error) {
	completed := false
	defer func() {
		if !completed {
			err = interpreterCallbackPanic("context cleanup callback panicked", recover())
		}
	}()
	err = release()
	completed = true
	return err
}

// drainContextCleanupBatch executes a detached cleanup batch and returns only
// obligations that still need retrying. Callers must detach the live queue
// before invoking it, so callbacks can safely register new obligations.
func invokeContextCleanup[T any](item T, cleanup func(T) error) (err error) {
	completed := false
	defer func() {
		if !completed {
			err = interpreterCallbackPanic("cleanup callback panicked", recover())
		}
	}()
	err = cleanup(item)
	completed = true
	return err
}

func drainContextCleanupBatch[T any](pending []T, cleanup func(T) error) (remaining []T, result error) {
	for _, item := range pending {
		if err := invokeContextCleanup(item, cleanup); err != nil {
			remaining = append(remaining, item)
			result = errors.Join(result, err)
		}
	}
	return remaining, result
}

// prependContextCleanupRetries keeps older failed obligations ahead of work
// registered by cleanup callbacks while the detached batch was running.
func prependContextCleanupRetries[T any](remaining, newlyRegistered []T) []T {
	return append(remaining, newlyRegistered...)
}

// registerClassInstanceCleanup creates a stable obligation for the instance
// itself. The instance owns its field Environment, so the project root must
// remain alive until Class_Terminate, event detachment, ByRef recovery, and
// field/static cleanup have all completed.
func (c *EvaluationContext) registerClassInstanceCleanup(instance *classInstance) error {
	if c == nil || instance == nil {
		return nil
	}
	if c.cleanupDependencies == nil {
		c.cleanupDependencies = NewCleanupDependencyRegistry()
	}
	token, err := c.cleanupDependencies.Register("context:class-instance")
	if err != nil {
		c.recordCleanupRegistrationError(err)
		return err
	}
	if instance.fields != nil && instance.fields.parent != nil &&
		c.contextManagesEnvironment(instance.fields.parent) {
		parentToken, parentErr := c.ensureEnvironmentCleanupToken(instance.fields.parent, cleanupOwnerEnvironment)
		if parentErr != nil {
			token.Complete()
			return parentErr
		}
		if parentErr = c.cleanupDependencies.AddCleanupDependency(token, parentToken); parentErr != nil {
			token.Complete()
			c.recordCleanupRegistrationError(parentErr)
			return parentErr
		}
	}
	instance.cleanupToken = token
	return nil
}

// registerClassInstance records an instance as owned by this context.
func (c *EvaluationContext) registerClassInstance(instance *classInstance) {
	if c == nil || instance == nil {
		return
	}
	c.classInstancesMu.Lock()
	c.classInstances = append(c.classInstances, instance)
	c.classInstancesMu.Unlock()
}

// unregisterClassInstance removes an instance after all of its owned resources
// have been released. Failed instances remain registered so Close can retry.
func (c *EvaluationContext) unregisterClassInstance(instance *classInstance) {
	if c == nil || instance == nil {
		return
	}
	removed := false
	c.classInstancesMu.Lock()
	for i, candidate := range c.classInstances {
		if candidate == instance {
			copy(c.classInstances[i:], c.classInstances[i+1:])
			c.classInstances[len(c.classInstances)-1] = nil
			c.classInstances = c.classInstances[:len(c.classInstances)-1]
			removed = true
			break
		}
	}
	c.classInstancesMu.Unlock()
	if removed && instance.cleanupToken != nil && !instance.cleanupToken.Complete() {
		c.recordCleanupRegistrationError(fmt.Errorf("complete disposed Class instance cleanup token %d: %w",
			instance.cleanupToken.ID(), ErrCleanupDependencyBlocked))
	}
}

// snapshotClassInstances returns a stable registry snapshot. Never hold the
// registry lock while invoking Class_Terminate or releasing owned resources.
func (c *EvaluationContext) snapshotClassInstances() []*classInstance {
	if c == nil {
		return nil
	}
	c.classInstancesMu.Lock()
	defer c.classInstancesMu.Unlock()
	return append([]*classInstance(nil), c.classInstances...)
}

func (c *EvaluationContext) classInstanceCount() int {
	if c == nil {
		return 0
	}
	c.classInstancesMu.Lock()
	defer c.classInstancesMu.Unlock()
	return len(c.classInstances)
}

func (c *EvaluationContext) clearClassInstances() {
	if c == nil {
		return
	}
	c.classInstancesMu.Lock()
	c.classInstances = nil
	c.classInstancesMu.Unlock()
}

// HostByRefRecoveryStats returns a point-in-time aggregate over class instances
// still registered with this context. Context lifecycle methods are not safe for
// concurrent use; callers must coordinate this read with execution and Close.
func (c *EvaluationContext) HostByRefRecoveryStats() HostByRefContextRecoveryStats {
	var result HostByRefContextRecoveryStats
	if c == nil { return result }
	for _, instance := range c.snapshotClassInstances() {
		if instance == nil { continue }
		result.RegisteredInstances++
		stats := instance.HostByRefCompensationQueueStats()
		if stats.Total > 0 { result.InstancesWithPendingRecovery++ }
		result.Queue.Total += stats.Total
		result.Queue.Pending += stats.Pending
		result.Queue.Retrying += stats.Retrying
		result.Queue.Failed += stats.Failed
		result.Queue.RecoveryLeaseSupported += stats.RecoveryLeaseSupported
		result.Queue.RecoveryLeaseHeld += stats.RecoveryLeaseHeld
		result.Queue.RestoreCompleted += stats.RestoreCompleted
		result.Queue.AcquireErrors += stats.AcquireErrors
		result.Queue.WriteErrors += stats.WriteErrors
		result.Queue.ReleaseErrors += stats.ReleaseErrors
		result.Queue.Panics += stats.Panics
	}
	return result
}

// RetryHostByRefCompensations retries retained Host ByRef restores for every
// class instance still owned by this context. It is intentionally available
// after a failed Close (while the context remains closing), so an embedding
// application can reconcile Host storage and then retry teardown. The context
// remains single-threaded: callers must not invoke this during execution or
// while Close itself is active. Every instance is attempted in registration
// order and all failures are returned together.
func (c *EvaluationContext) RetryHostByRefCompensations() error {
	if c == nil || c.closedState.Load() {
		return ErrEvaluationContextClosed
	}
	if c.closeActive.Load() {
		return ErrEvaluationContextCloseReentrant
	}
	// Admission stays open while the context is closing but not closed. Close
	// never retries compensations itself: class instance disposal only reports
	// them as pending, so an external retry is the only way to make a later
	// Close succeed. Rejecting here would strand the context in a permanently
	// unclosable state.
	if c.moduleStaticResetActive {
		return ErrModuleStaticResetInProgress
	}
	// Atomic counters cover normal concurrent execution. Preserve the legacy
	// depth checks for internal adapters that mark execution directly without
	// entering the public execution-frame helpers.
	if c.activeExecutionFrames.Load() > 0 || c.activeProcedureInvocations.Load() > 0 ||
		c.executeDepth > 0 || c.callDepth > 0 || c.hostArgumentInvocationActive.Load() ||
		(c.projectExecution != nil && c.projectExecution.depth() > 0) {
		return ErrResetDuringExecution
	}
	instances := c.snapshotClassInstances()
	var result error
	for _, instance := range instances {
		if instance == nil || instance.PendingHostByRefCompensations() == 0 {
			continue
		}
		if err := instance.RetryHostByRefCompensation(); err != nil {
			result = errors.Join(result, fmt.Errorf("retry Host ByRef compensation for class %s: %w", instance.className(), err))
		}
	}
	return result
}

// hasPendingCleanupObligations reports cleanup work handed back to the
// context by a callback while a teardown phase was already in progress.
func (c *EvaluationContext) hasPendingCleanupObligations() bool {
	if c == nil {
		return false
	}
	if len(c.pendingHostLeaseCleanup) > 0 ||
		len(c.pendingEnumeratorCleanup) > 0 ||
		len(c.pendingTransactionCleanup) > 0 ||
		len(c.pendingCloneCleanup) > 0 ||
		len(c.pendingVariantCleanup) > 0 ||
		len(c.pendingFrameCleanup) > 0 ||
		len(c.pendingLValueCleanup) > 0 {
		return true
	}
	// A dependency token is itself an outstanding ownership obligation even
	// when its callback is temporarily detached from a queue or represented by
	// an Environment-owned retry handle. Inspect the complete owner snapshot
	// rather than maintaining a partial list that can drift as new owners are
	// added.
	return c.cleanupDependencies != nil && len(c.cleanupDependencies.PendingOwners()) > 0
}

// isEnvironmentCleanupOwner reports whether owner belongs to the Environment
// teardown phase. Such tokens are either the scope this phase is closing or a
// managed-parent barrier that only exists to keep child scopes ordered before
// their parent; neither is "fresh work" handed back to the context by a
// callback, so they must not stop the Environment phase from running.
func isEnvironmentCleanupOwner(owner string) bool {
	switch owner {
	case cleanupOwnerEnvironment, cleanupOwnerEnvironmentRetry, cleanupOwnerEnvironmentLValue:
		return true
	default:
		return false
	}
}

// hasUnownedEnvironmentLValueDependency reports Environment l-value tokens that
// no Environment can discharge. Snapshot dependencies are registered in the
// owning Environment's registry, which normally aliases the context registry, so
// the Environment phase drains them. A token registered directly on the context
// (for example while ownership is in transit between scopes) has no Environment
// queue to drain it; running the phase would release the very scopes that keep
// the detached snapshot alive. Treat it as a blocker so Close stays retryable
// instead of silently dropping the obligation.
func (c *EvaluationContext) hasUnownedEnvironmentLValueDependency(root *Environment) bool {
	if c == nil || c.cleanupDependencies == nil {
		return false
	}
	pending := c.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentLValue)
	if pending == 0 {
		return false
	}
	owned := 0
	for environment := range c.environmentCloseCandidates(root) {
		if environment != nil && environment.cleanupDependencies != nil {
			owned += environment.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentLValue)
		}
	}
	return owned < pending
}

// environmentCloseCandidates lists every Environment this Close pass may close.
func (c *EvaluationContext) environmentCloseCandidates(root *Environment) map[*Environment]struct{} {
	candidates := make(map[*Environment]struct{})
	add := func(environment *Environment) {
		if environment != nil {
			candidates[environment] = struct{}{}
		}
	}
	add(root)
	add(c.Variables)
	for _, module := range c.modules {
		if module == nil {
			continue
		}
		add(module.variables)
		for _, environment := range module.staticLocals {
			add(environment)
		}
	}
	for _, environment := range c.staticLocals {
		add(environment)
	}
	return candidates
}

// hasPendingCleanupOutsideEnvironmentPhase reports cleanup work that must be
// discharged before the Environment teardown phase may advance. Dependencies
// owned by the Environment phase itself are excluded because this phase is
// exactly what retries and discharges them.
func (c *EvaluationContext) hasPendingCleanupOutsideEnvironmentPhase() bool {
	if c == nil {
		return false
	}
	if len(c.pendingHostLeaseCleanup) > 0 ||
		len(c.pendingEnumeratorCleanup) > 0 ||
		len(c.pendingTransactionCleanup) > 0 ||
		len(c.pendingCloneCleanup) > 0 ||
		len(c.pendingVariantCleanup) > 0 ||
		len(c.pendingFrameCleanup) > 0 ||
		len(c.pendingLValueCleanup) > 0 {
		return true
	}
	if c.cleanupDependencies == nil {
		return false
	}
	for owner := range c.cleanupDependencies.PendingOwners() {
		if !isEnvironmentCleanupOwner(owner) {
			return true
		}
	}
	return false
}

// Cleanup phase predicates encode the teardown dependency order. A later
// phase may only run when every earlier phase has no outstanding obligation.
// Keep these predicates explicit so adding a new cleanup queue requires
// updating the dependency boundary in one place.
func (c *EvaluationContext) hasPendingExternalCleanup() bool {
	if c == nil {
		return false
	}
	// Token state is the ownership source of truth for obligations registered
	// through the context handoff APIs. Queue lengths remain a defensive
	// compatibility check for legacy/internal entries created before tracking.
	return c.cleanupDependencies != nil && c.cleanupDependencies.HasPendingBefore(
		cleanupOwnerHostLease, cleanupOwnerEnumerator, cleanupOwnerTransaction,
	) || len(c.pendingHostLeaseCleanup) > 0 ||
		len(c.pendingEnumeratorCleanup) > 0 ||
		len(c.pendingTransactionCleanup) > 0
}

// cleanupPhase describes a teardown boundary. A phase is blocked while any
// obligation owned by an earlier phase remains outstanding. The order mirrors
// Close and is deliberately centralized so queue and token checks cannot drift.
type cleanupPhase uint8

const (
	cleanupPhaseClassTermination cleanupPhase = iota
	cleanupPhaseCloneRollback
	cleanupPhaseVariant
	cleanupPhaseProcedureFrame
	cleanupPhasePersistentLValue
	cleanupPhaseEnvironment
)

// cleanupPhaseBlocker identifies one outstanding prerequisite that prevents
// a teardown phase from running. Queue labels are intentionally distinct from
// registry owners: legacy queued callbacks may not have a dependency token.
type cleanupPhaseBlocker struct {
	Owner   string
	Pending int
}

// cleanupPhaseBlockers returns a stable, phase-local explanation of why a
// teardown phase cannot run. Earlier-phase blockers are included transitively.
func (c *EvaluationContext) cleanupPhaseBlockers(phase cleanupPhase) []cleanupPhaseBlocker {
	if c == nil {
		return nil
	}
	var blockers []cleanupPhaseBlocker
	add := func(owner string, pending int) {
		if pending > 0 {
			blockers = append(blockers, cleanupPhaseBlocker{Owner: owner, Pending: pending})
		}
	}
	pendingFor := func(owner string) int {
		if c.cleanupDependencies == nil {
			return 0
		}
		return c.cleanupDependencies.PendingFor(owner)
	}
	addTrackedQueue := func(owner, queue string, queued int) {
		tracked := pendingFor(owner)
		add(owner, tracked)
		// Most callbacks are represented both by a queue entry and a token.
		// Report only the untracked remainder as a legacy queue blocker.
		if queued > tracked {
			add(queue, queued-tracked)
		}
	}
	addExternal := func() {
		addTrackedQueue(cleanupOwnerHostLease, "queue:host-lease", len(c.pendingHostLeaseCleanup))
		addTrackedQueue(cleanupOwnerEnumerator, "queue:enumerator", len(c.pendingEnumeratorCleanup))
		addTrackedQueue(cleanupOwnerTransaction, "queue:transaction", len(c.pendingTransactionCleanup))
	}
	addToken := func(owner string) {
		add(owner, pendingFor(owner))
	}
	switch phase {
	case cleanupPhaseClassTermination, cleanupPhaseCloneRollback:
		addExternal()
	case cleanupPhaseVariant:
		addExternal()
		addTrackedQueue(cleanupOwnerCloneRollback, "queue:clone-rollback", len(c.pendingCloneCleanup))
	case cleanupPhaseProcedureFrame:
		blockers = append(blockers, c.cleanupPhaseBlockers(cleanupPhaseVariant)...)
		addTrackedQueue(cleanupOwnerVariant, "queue:variant", len(c.pendingVariantCleanup))
	case cleanupPhasePersistentLValue:
		blockers = append(blockers, c.cleanupPhaseBlockers(cleanupPhaseProcedureFrame)...)
		addTrackedQueue(cleanupOwnerProcedureFrame, "queue:procedure-frame", len(c.pendingFrameCleanup))
	case cleanupPhaseEnvironment:
		blockers = append(blockers, c.cleanupPhaseBlockers(cleanupPhasePersistentLValue)...)
		addTrackedQueue(cleanupOwnerLValue, "queue:persistent-lvalue", len(c.pendingLValueCleanup))
		addToken(cleanupOwnerEnvironment)
		addToken(cleanupOwnerEnvironmentLValue)
		addToken(cleanupOwnerEnvironmentRetry)
	default:
		add("phase:unknown", 1)
	}
	return blockers
}

// cleanupPhaseStatus is a read-only snapshot of one teardown boundary.
type cleanupPhaseStatus struct {
	Phase    cleanupPhase
	Blocked  bool
	Blockers []cleanupPhaseBlocker
}

// cleanupPhaseStatuses reports every teardown boundary in execution order.
// Each entry owns its blocker slice, so callers may safely retain the snapshot.
func (c *EvaluationContext) cleanupPhaseStatuses() []cleanupPhaseStatus {
	phases := [...]cleanupPhase{
		cleanupPhaseClassTermination,
		cleanupPhaseCloneRollback,
		cleanupPhaseVariant,
		cleanupPhaseProcedureFrame,
		cleanupPhasePersistentLValue,
		cleanupPhaseEnvironment,
	}
	statuses := make([]cleanupPhaseStatus, 0, len(phases))
	for _, phase := range phases {
		blockers := c.cleanupPhaseBlockers(phase)
		statuses = append(statuses, cleanupPhaseStatus{
			Phase: phase, Blocked: len(blockers) != 0, Blockers: blockers,
		})
	}
	return statuses
}

// cleanupPhaseError preserves the existing sentinel while attaching the
// exact outstanding owners and legacy queues that prevented Close advancing.
func (c *EvaluationContext) cleanupPhaseError(phase cleanupPhase) error {
	blockers := c.cleanupPhaseBlockers(phase)
	if len(blockers) == 0 {
		return fmt.Errorf("cleanup phase %d failed before it could advance: %w", phase, ErrHostCleanupPending)
	}
	details := make([]string, 0, len(blockers))
	for _, blocker := range blockers {
		details = append(details, fmt.Sprintf("%s=%d", blocker.Owner, blocker.Pending))
	}
	return fmt.Errorf("cleanup phase %d blocked by %s: %w", phase, strings.Join(details, ", "), ErrHostCleanupPending)
}

func (c *EvaluationContext) cleanupPhaseBlocked(phase cleanupPhase) bool {
	return len(c.cleanupPhaseBlockers(phase)) > 0
}

// deferredCleanupError reports work that appeared after this Close pass
// drained the phase's own queue: a cleanup callback transferred a new
// obligation into an earlier phase, or a retry failed and stayed queued. Both
// are retained rather than lost, so the caller simply has to call Close again.
func (c *EvaluationContext) deferredCleanupError(phase cleanupPhase) error {
	blockers := c.cleanupPhaseBlockers(phase)
	if len(blockers) == 0 {
		return fmt.Errorf("cleanup obligations were registered during context teardown; call Close again: %w", ErrHostCleanupPending)
	}
	details := make([]string, 0, len(blockers))
	for _, blocker := range blockers {
		details = append(details, fmt.Sprintf("%s=%d", blocker.Owner, blocker.Pending))
	}
	return fmt.Errorf("cleanup phase %d blocked by %s: cleanup obligations were registered during context teardown; call Close again: %w",
		phase, strings.Join(details, ", "), ErrHostCleanupPending)
}
func (c *EvaluationContext) hasPendingCleanupBeforeClone() bool {
	return c.cleanupPhaseBlocked(cleanupPhaseCloneRollback)
}

func (c *EvaluationContext) hasPendingCleanupBeforeVariant() bool {
	return c.cleanupPhaseBlocked(cleanupPhaseVariant)
}

func (c *EvaluationContext) hasPendingCleanupBeforeFrame() bool {
	return c.cleanupPhaseBlocked(cleanupPhaseProcedureFrame)
}

func (c *EvaluationContext) hasPendingCleanupBeforeLValue() bool {
	return c.cleanupPhaseBlocked(cleanupPhasePersistentLValue)
}

// Close deterministically releases resources owned by this EvaluationContext.
// It is safe to call repeatedly: successfully released resources are detached,
// while resources whose cleanup failed remain attached for a later retry.
// A context must not be closed while one of its procedures or statements runs.
// procedureStaticLess provides a stable source-order tie-breaker for
// procedure Static environments whose names and kinds are identical.
func procedureStaticLess(left, right *ast.ProcedureDeclaration, leftSequence, rightSequence uint64) bool {
	if left == nil || right == nil {
		return left != nil
	}
	if left.Name != right.Name {
		return left.Name < right.Name
	}
	if left.Kind != right.Kind {
		return left.Kind < right.Kind
	}
	leftSpan, rightSpan := left.GetSpan(), right.GetSpan()
	if leftSpan.IsValid() != rightSpan.IsValid() {
		return leftSpan.IsValid()
	}
	if leftSpan.IsValid() {
		if leftSpan.Start.Offset != rightSpan.Start.Offset {
			return leftSpan.Start.Offset < rightSpan.Start.Offset
		}
		if leftSpan.End.Offset != rightSpan.End.Offset {
			return leftSpan.End.Offset < rightSpan.End.Offset
		}
	}
	if left.ErlLine != right.ErlLine {
		return left.ErlLine < right.ErlLine
	}
	if left.Access != right.Access {
		return left.Access < right.Access
	}
	if left.IsStatic != right.IsStatic {
		return !left.IsStatic && right.IsStatic
	}
	// Registration sequence distinguishes synthetic or generated AST nodes
	// that have identical source metadata. It is assigned when their persistent
	// Static environment is first created, not derived from pointer addresses.
	return leftSequence < rightSequence
}


// closeOwnedProjectReferenceContexts tears down only contexts that this
// context lazily created for compile-time-only project references. Explicitly
// supplied reference contexts remain caller-owned. Successful children are
// removed immediately; failures stay registered so a later Close retries.
func (c *EvaluationContext) closeOwnedProjectReferenceContexts() error {
	if c == nil {
		return nil
	}
	c.projectReferenceContextMu.Lock()
	identities := make([]string, 0, len(c.ownedProjectReferenceContexts))
	for identity := range c.ownedProjectReferenceContexts {
		identities = append(identities, identity)
	}
	sort.Strings(identities)
	c.projectReferenceContextMu.Unlock()

	var result error
	for _, identity := range identities {
		c.projectReferenceContextMu.Lock()
		target := c.ownedProjectReferenceContexts[identity]
		c.projectReferenceContextMu.Unlock()
		if target == nil {
			continue
		}
		if err := target.Close(); err != nil {
			result = errors.Join(result, fmt.Errorf("close owned referenced project %s: %w", identity, err))
			continue
		}
		c.projectReferenceContextMu.Lock()
		if c.ownedProjectReferenceContexts[identity] == target {
			delete(c.ownedProjectReferenceContexts, identity)
		}
		c.projectReferenceContextMu.Unlock()
	}
	return result
}

func (c *EvaluationContext) Close() error {
	if c == nil {
		return nil
	}
	// Claim the teardown entry atomically. Host cleanup callbacks may re-enter
	// Close, and independent callers must not run two teardown passes at once.
	if !c.closeActive.CompareAndSwap(false, true) {
		return ErrEvaluationContextCloseReentrant
	}
	defer c.closeActive.Store(false)
	if c.closedState.Load() {
		return nil
	}
	// Seal operation admission before reading mutable execution state. Ordinary
	// and caller-owned/project-reference operations are rejected by the seal;
	// class-member Host calls use their explicit non-blocking Context lease and
	// are protected by the instance lease during retryable cleanup.
	wasClosing := c.closingState.Load()
	if err := c.sealOperationsForClose(); err != nil {
		return err
	}
	rejectClose := func(err error) error {
		if !wasClosing {
			c.operationMu.Lock()
			c.closing = false
			c.closingState.Store(false)
			c.operationMu.Unlock()
		}
		return err
	}
	if c.moduleStaticResetActive {
		return rejectClose(ErrModuleStaticResetInProgress)
	}
	// Atomic counters are authoritative for ordinary execution. Preserve
	// compatibility with internal adapters that set legacy depth markers
	// directly, except after overlapping class disposal roots have shared and
	// transiently interleaved those non-atomic cursors.
	legacyExecutionActive := !c.concurrentClassDisposalObserved.Load() && (c.executeDepth > 0 || c.callDepth > 0)
	if c.activeExecutionFrames.Load() > 0 || c.activeProcedureInvocations.Load() > 0 ||
		legacyExecutionActive || (c.projectExecution != nil && c.projectExecution.depth() > 0) {
		return rejectClose(ErrResetDuringExecution)
	}
	var result error

	// Event subscriptions are Context-owned external resources. Detach them
	// before class termination so no external source retains callbacks into a
	// context whose object graph is being dismantled. Failed unsubscriptions
	// remain registered and are retried by the next Close call.
	if err := c.closeEventSubscriptions(); err != nil {
		return errors.Join(ErrHostCleanupPending, err)
	}

	// Detach all three pre-class queues up front. A callback in an earlier
	// sub-phase may register work for a later sub-phase of this same group;
	// that work belongs to the next Close pass because this pass already
	// crossed the phase boundary. Draining it here would run a later phase's
	// obligation before the pass that observed it, and would hide the handoff
	// from the caller.
	pendingEnumerators := c.pendingEnumeratorCleanup
	pendingHostLeases := c.pendingHostLeaseCleanup
	pendingTransactions := c.pendingTransactionCleanup
	c.pendingEnumeratorCleanup = nil
	c.pendingHostLeaseCleanup = nil
	c.pendingTransactionCleanup = nil

	// Host enumerators may depend on Host ByRef leases acquired by their provider.
	// Release the cursor first, while its backing Host storage is still leased;
	// release the leases only after every enumerator close attempt has run.
	remainingEnumerators, cleanupErr := drainContextCleanupBatch(pendingEnumerators, func(entry trackedCleanupObligation) error {
		// Another owner may have completed this shared obligation after it was
		// queued. Drop the stale entry without invoking its release callback again.
		if entry.token != nil && entry.token.IsCompleted() { return nil }
		if entry.token != nil && !entry.token.CanComplete() {
			return fmt.Errorf("%w: For Each enumerator token %d still has dependent cleanup obligations", ErrCleanupDependencyBlocked, entry.token.ID())
		}
		if entry.cleanup == nil {
			if entry.token != nil {
				entry.token.Complete()
			}
			return nil
		}
		if err := retryContextCleanup(entry.cleanup); err != nil {
			if entry.token != nil { entry.token.RecordFailure(err) }
			return fmt.Errorf("retry Host For Each enumerator cleanup: %w", err)
		}
		if entry.token != nil {
			entry.token.Complete()
		}
		return nil
	})
	c.pendingEnumeratorCleanup = prependContextCleanupRetries(remainingEnumerators, c.pendingEnumeratorCleanup)
	if cleanupErr != nil {
		c.hostEnumeratorCleanupErrors = append(c.hostEnumeratorCleanupErrors, cleanupErr)
	}
	result = errors.Join(result, cleanupErr)

	// Host leases protect external storage used by class termination and object
	// teardown. They are released after enumerators, which may still need them
	// while closing, but before any dependent object graph is disposed.
	remainingHostLeases, cleanupErr := drainContextCleanupBatch(pendingHostLeases, func(entry trackedCleanupObligation) error {
		// A completed token means the lease was released by another owner;
		// the context queue must not issue a second Release.
		if entry.token != nil && entry.token.IsCompleted() { return nil }
		if entry.token != nil && !entry.token.CanComplete() {
			return fmt.Errorf("%w: Host ByRef lease token %d still has dependent cleanup obligations", ErrCleanupDependencyBlocked, entry.token.ID())
		}
		if entry.cleanup == nil {
			if entry.token != nil {
				entry.token.Complete()
			}
			return nil
		}
		if err := retryContextCleanup(entry.cleanup); err != nil {
			if entry.token != nil { entry.token.RecordFailure(err) }
			return fmt.Errorf("retry Host ByRef lease cleanup: %w", err)
		}
		if entry.token != nil {
			entry.token.Complete()
		}
		return nil
	})
	c.pendingHostLeaseCleanup = prependContextCleanupRetries(remainingHostLeases, c.pendingHostLeaseCleanup)
	if cleanupErr != nil {
		c.hostLeaseCleanupErrors = append(c.hostLeaseCleanupErrors, cleanupErr)
	}
	result = errors.Join(result, cleanupErr)

	// Rejected idempotent Begin handles own adapter-side resources even though
	// the response was not accepted. Retry these before dependent context
	// resources, retaining every failed callback for the next Close attempt.
	remainingTransactions, cleanupErr := drainContextCleanupBatch(pendingTransactions, func(entry trackedCleanupObligation) error {
		// Rejected-Begin cleanup may have been completed by the adapter before
		// the original error path reaches Context.Close.
		if entry.token != nil && entry.token.IsCompleted() { return nil }
		if err := requireCleanupTokenReady(entry.token, "Host transaction"); err != nil {
			return err
		}
		if entry.cleanup == nil {
			if entry.token != nil {
				entry.token.Complete()
			}
			return nil
		}
		if err := retryContextCleanup(entry.cleanup); err != nil {
			if entry.token != nil { entry.token.RecordFailure(err) }
			return fmt.Errorf("retry rejected Host transaction cleanup: %w", err)
		}
		if entry.token != nil {
			entry.token.Complete()
		}
		return nil
	})
	c.pendingTransactionCleanup = prependContextCleanupRetries(remainingTransactions, c.pendingTransactionCleanup)
	if cleanupErr != nil {
		c.transactionCleanupErrors = append(c.transactionCleanupErrors, cleanupErr)
	}
	result = errors.Join(result, cleanupErr)

	// These three cleanup classes protect external storage and adapter state
	// that class termination and environment teardown may still depend on.
	// A failed callback, or a callback that transfers fresh work into any
	// pre-class queue, must stop this Close pass before Class_Terminate runs.
	// The next Close retries the retained older work before touching objects.
	if result != nil || c.cleanupPhaseBlocked(cleanupPhaseClassTermination) {
		return errors.Join(result, c.cleanupPhaseError(cleanupPhaseClassTermination))
	}

	// A Class instance declared by this Context may still be referenced by a
	// different Context's Environment. Do not run Class_Terminate or dismantle
	// its fields until every such receiving owner has released its lease.
	// The foreign lease remains retryable, so a later Close resumes here.
	if owners, references := c.foreignClassOwnerCounts(); references > 0 {
		return errors.Join(result, &ForeignClassOwnerReferencesError{Owners: owners, References: references})
	}
	// Snapshot the registry before invoking user code. Class_Terminate may
	// explicitly release another instance, which mutates the live registry;
	// iterating the snapshot prevents skipped entries or index invalidation.
	// Terminate in reverse construction order while module variables and file
	// handles are still available to Class_Terminate.
	instances := c.snapshotClassInstances()
	for i := len(instances) - 1; i >= 0; i-- {
		instance := instances[i]
		if instance == nil {
			continue
		}
		if err := invokeContextCleanup(instance, func(instance *classInstance) error {
			return instance.disposeForContextTeardown()
		}); err != nil {
			result = errors.Join(result, fmt.Errorf("dispose class instance %s: %w", instance.className(), err))
		}
	}

	// Class instances may retain ByRef compensation tasks or other resources
	// that require the project/module environments to remain alive. If any
	// instance is still registered after the disposal pass, stop teardown here.
	// A later Close takes a fresh instance snapshot and retries disposal before
	// any dependent environments are closed.
	if c.classInstanceCount() > 0 {
		return errors.Join(result, ErrClassInstanceCleanupPending, fmt.Errorf(
			"%d class instance(s) remain registered; dependent context resources were retained for a later Close",
			c.classInstanceCount(),
		))
	}

	// Class_Terminate is user code and may transfer cleanup work into a phase
	// that has already drained. Do not advance to file/Clone/Variant teardown
	// until those earlier obligations have been retried on a fresh Close pass.
	if c.hasPendingExternalCleanup() {
		return errors.Join(result, ErrHostCleanupPending)
	}

	if err := c.CloseAllFiles(); err != nil {
		// File streams may be backed by Host storage that is also reachable
		// through procedure frames, Variant graphs, or module environments.
		// Keep those dependent objects alive until every stream has closed.
		// CloseAllFiles retains failed file numbers, so a later Close retries
		// the exact stream rather than reopening it.
		return errors.Join(result, fmt.Errorf("close project files: %w", err))
	}

	// A failed AddRef transaction may itself encounter a Release panic while
	// rolling back references acquired earlier in the same nested Variant tree.
	// Runtime keeps those exact leaves in a retry handle; retain the handle until
	// every acquired reference has been released successfully.
	pendingCloneCleanup := c.pendingCloneCleanup
	c.pendingCloneCleanup = nil
	remainingClones, cleanupErr := drainContextCleanupBatch(pendingCloneCleanup, func(entry trackedCloneCleanup) error {
		// The retry handle may have been completed by a secondary rollback owner
		// while this queue entry was still retained. Discard both stale records.
		if entry.token != nil && entry.token.IsCompleted() {
			delete(c.cloneCleanupRetained, entry.cleanup)
			return nil
		}
		if err := requireCleanupTokenReady(entry.token, "Clone rollback"); err != nil {
			return err
		}
		if entry.cleanup == nil {
			if entry.token != nil {
				entry.token.Complete()
			}
			return nil
		}
		if err := entry.cleanup.Retry(); err != nil {
			if entry.token != nil { entry.token.RecordFailure(err) }
			return fmt.Errorf("retry failed clone transaction cleanup: %w", err)
		}
		if entry.token != nil {
			entry.token.Complete()
		}
		// Clear the deduplication marker only after successful release. Failed
		// entries retain both the exact retry handle and its original token.
		delete(c.cloneCleanupRetained, entry.cleanup)
		return nil
	})
	c.pendingCloneCleanup = prependContextCleanupRetries(remainingClones, c.pendingCloneCleanup)
	result = errors.Join(result, cleanupErr)
	// Clone rollback releases Host-backed references, and a failing Release may
	// register fresh external work. The variant-phase gate includes every
	// external queue and token, so it stops this pass before dependent graphs
	// are disposed and defers the new obligation to the next Close.
	if c.cleanupPhaseBlocked(cleanupPhaseVariant) {
		return errors.Join(result, c.deferredCleanupError(cleanupPhaseVariant))
	}

	// Host member argument/result temporaries are normally released at the
	// invocation boundary. If a Release failed (including while a Host callback
	// panicked), retain the exact Variant graph and retry before parent scopes.
	pendingVariants := c.pendingVariantCleanup
	c.pendingVariantCleanup = nil
	remainingVariants, cleanupErr := drainContextCleanupBatch(pendingVariants, func(entry trackedVariantCleanup) error {
		// A nested owner may already have released this Variant graph and
		// completed its obligation. Do not release the same graph twice.
		if entry.token != nil && entry.token.IsCompleted() { return nil }
		if err := requireCleanupTokenReady(entry.token, "Variant"); err != nil {
			return err
		}
		if err := closeOwnedObjectReferencesSafely(entry.value); err != nil {
			if entry.token != nil { entry.token.RecordFailure(err) }
			return fmt.Errorf("retry temporary Host value cleanup: %w", err)
		}
		if entry.token != nil {
			entry.token.Complete()
		}
		return nil
	})
	c.pendingVariantCleanup = prependContextCleanupRetries(remainingVariants, c.pendingVariantCleanup)
	result = errors.Join(result, cleanupErr)
	if c.cleanupPhaseBlocked(cleanupPhaseProcedureFrame) {
		return errors.Join(result, c.deferredCleanupError(cleanupPhaseVariant))
	}

	// Procedure activations normally close during invocation unwind. If a
	// host Release failed while a Go panic was propagating, the activation is
	// retained here so context teardown can retry it before closing parents.
	pendingFrames := c.pendingFrameCleanup
	c.pendingFrameCleanup = nil
	remainingFrames, cleanupErr := drainContextCleanupBatch(pendingFrames, func(frame *Environment) error {
		if frame == nil {
			return nil
		}
		if err := c.closeTrackedEnvironmentAs(frame, cleanupOwnerProcedureFrame); err != nil {
			return fmt.Errorf("retry procedure activation cleanup: %w", err)
		}
		delete(c.frameCleanupRetained, frame)
		return nil
	})
	c.pendingFrameCleanup = prependContextCleanupRetries(remainingFrames, c.pendingFrameCleanup)
	result = errors.Join(result, cleanupErr)
	// Only the procedure-frame phase gates the l-value drain. A pending
	// cleanupOwnerLValue token is what this phase is about to discharge, so
	// testing for it here would prevent the queue from ever being entered.
	// Tokens that survive the drain are still caught by the environment-phase
	// gate below.
	if c.cleanupPhaseBlocked(cleanupPhasePersistentLValue) {
		return errors.Join(result, c.deferredCleanupError(cleanupPhasePersistentLValue))
	}

	// Pending procedure activations are closed before persistent l-value
	// snapshots: a retained activation may still own a ByRef proxy that refers
	// to one of these index graphs.
	pendingLValues := c.pendingLValueCleanup
	c.pendingLValueCleanup = nil
	eligibleLValues := make([]trackedVariantCleanup, 0, len(pendingLValues))
	heldLValues := make([]trackedVariantCleanup, 0, len(pendingLValues))
	for _, entry := range pendingLValues {
		if entry.deferred {
			heldLValues = append(heldLValues, entry)
		} else {
			eligibleLValues = append(eligibleLValues, entry)
		}
	}
	// Keep held entries visible in the pending queue, but do not execute them
	// until the older generation has completed successfully.
	var remainingLValues []trackedVariantCleanup
	var lvalueCleanupErr error
	func() {
		c.lvalueCleanupDraining = true
		defer func() { c.lvalueCleanupDraining = false }()
		remainingLValues, lvalueCleanupErr = drainContextCleanupBatch(eligibleLValues, func(entry trackedVariantCleanup) error {
			if entry.token != nil && entry.token.IsCompleted() {
				return nil
			}
			if err := requireCleanupTokenReady(entry.token, "persistent l-value"); err != nil {
				return err
			}
			if err := closeOwnedObjectReferencesSafely(entry.value); err != nil {
				if entry.token != nil {
					entry.token.RecordFailure(err)
				}
				return fmt.Errorf("retry persistent l-value cleanup: %w", err)
			}
			if entry.token != nil {
				entry.token.Complete()
			}
			return nil
		})
	}()
	// Copy callback-created work before rebuilding the queue. The callback
	// may have appended into a backing array shared with another detached
	// snapshot; never let append reuse that storage and overwrite a retry.
	reentrantLValues := append([]trackedVariantCleanup(nil), c.pendingLValueCleanup...)
	for i := range reentrantLValues {
		reentrantLValues[i].deferred = true
	}
	nextLValues := make([]trackedVariantCleanup, 0,
		len(remainingLValues)+len(heldLValues)+len(reentrantLValues))
	nextLValues = append(nextLValues, remainingLValues...)
	nextLValues = append(nextLValues, heldLValues...)
	nextLValues = append(nextLValues, reentrantLValues...)
	c.pendingLValueCleanup = nextLValues
	// Promote only the held generation. Work registered by callbacks in this
	// pass remains deferred until the next older-generation success boundary.
	if len(remainingLValues) == 0 {
		for i := 0; i < len(heldLValues) && i < len(c.pendingLValueCleanup); i++ {
			c.pendingLValueCleanup[i].deferred = false
		}
	}
	result = errors.Join(result, lvalueCleanupErr)
	// Environment retry tokens belong to this phase: they must be retried
	// here rather than preventing the phase from being entered on a later Close.
	if c.cleanupPhaseBlocked(cleanupPhasePersistentLValue) || c.hasPendingCleanupOutsideEnvironmentPhase() {
		return errors.Join(result, c.cleanupPhaseError(cleanupPhaseEnvironment))
	}
	// An Environment l-value token that no Environment in this pass can drain
	// keeps this phase from running at all. Closing scopes here would release
	// the storage the detached snapshot points into, and no later retry could
	// observe the obligation. Report it so Close stays retryable. This check
	// must precede the Static reset below: that reset closes Static scopes,
	// which are exactly the Environments the gate inspects.
	if phaseRoot := c.projectEnvironment(); c.hasUnownedEnvironmentLValueDependency(phaseRoot) {
		return errors.Join(result, fmt.Errorf(
			"%w: %d Environment l-value cleanup token(s) remain outside every closing scope",
			ErrHostCleanupPending,
			c.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentLValue),
		))
	}

	// Do not reset Static storage if an earlier cleanup callback handed
	// fresh work to the context. That work may still depend on Static cells.
	if !c.hasPendingCleanupOutsideEnvironmentPhase() {
		// The module reset helper already implements retry-safe Static cleanup.
		// If any Static Environment fails, stop this Close pass here. Context-
		// level Static registries may alias the same Environment; proceeding
		// would retry that failed close a second time in the same pass and could
		// release its parent scopes before the original failure is resolved.
		if err := c.resetAllModuleStaticLocalsUnguarded(); err != nil {
			return errors.Join(result, err)
		}
	}

	seen := make(map[*Environment]struct{})
	failedEnvironments := make(map[*Environment]error)
	blockedEnvironments := make(map[*Environment]struct{})
	// parent -> claiming child Environment -> label of that child.
	blockedEnvironmentReasons := make(map[*Environment]map[*Environment]string)
	// A child Environment that failed to close still depends on every parent
	// in its lexical chain. Preserve those parents and retain the child label
	// so Close can explain why each ancestor was not released. Claims are keyed
	// by the child Environment pointer (not by label) so that the same child
	// registered twice stays a single claim and a child that closes later in
	// this pass can release exactly its own claim.
	blockEnvironmentAncestors := func(environment *Environment, childLabel string) {
		if environment == nil {
			return
		}
		for parent := environment.parent; parent != nil; parent = parent.parent {
			reasons := blockedEnvironmentReasons[parent]
			if reasons == nil {
				reasons = make(map[*Environment]string)
				blockedEnvironmentReasons[parent] = reasons
			}
			reasons[environment] = childLabel
			blockedEnvironments[parent] = struct{}{}
		}
	}
	// unblockEnvironmentAncestors drops the claim held by a child Environment
	// that closed successfully in this pass. Without it the pre-pass below
	// would keep every ancestor of every registered Static scope blocked even
	// after the scope is gone, which leaks the parent `context:environment`
	// cleanup token and makes an otherwise clean Close report a retry.
	unblockEnvironmentAncestors := func(environment *Environment) {
		if environment == nil {
			return
		}
		for parent := environment.parent; parent != nil; parent = parent.parent {
			reasons := blockedEnvironmentReasons[parent]
			if reasons == nil {
				continue
			}
			delete(reasons, environment)
			if len(reasons) == 0 {
				delete(blockedEnvironmentReasons, parent)
				delete(blockedEnvironments, parent)
			}
		}
	}
	closeEnvironment := func(label string, environment *Environment) error {
		if environment == nil {
			return nil
		}
		if _, blocked := blockedEnvironments[environment]; blocked {
			return nil
		}
		if _, exists := seen[environment]; exists {
			if err := failedEnvironments[environment]; err != nil {
				return fmt.Errorf("%s: %w", label, err)
			}
			return nil
		}
		seen[environment] = struct{}{}
		if err := c.closeTrackedEnvironment(environment); err != nil {
			failedEnvironments[environment] = err
			blockEnvironmentAncestors(environment, label)
			return fmt.Errorf("%s: %w", label, err)
		}
		unblockEnvironmentAncestors(environment)
		return nil
	}

	// A failed Static Environment remains in its module registry. Its parent
	// module Environment (and every ancestor) must remain alive until retry
	// succeeds. The context-level Static registry has the same dependency.
	for _, module := range c.modules {
		if module == nil {
			continue
		}
		for _, environment := range module.staticLocals {
			if environment != nil {
				// The registry contains only entries not removed by a successful
				// reset; therefore every non-nil entry is still pending.
				blockEnvironmentAncestors(environment, "module "+moduleRuntimeName(module)+" Static locals")
			}
		}
	}
	for _, environment := range c.staticLocals {
		if environment != nil {
			blockEnvironmentAncestors(environment, "procedure Static locals")
		}
	}

	// Module environments are children of the project environment. Closing
	// each environment releases only cells it owns, so the parent relationship
	// does not transfer ownership and each distinct environment is closed once.
	moduleNames := make([]string, 0, len(c.modules))
	for name := range c.modules {
		moduleNames = append(moduleNames, name)
	}
	sort.Strings(moduleNames)
	for _, name := range moduleNames {
		// A child cleanup callback may have transferred fresh work to the
		// context. Without an explicit dependency token, conservatively retain
		// every not-yet-closed parent scope for the next Close pass.
		if c.hasPendingCleanupOutsideEnvironmentPhase() {
			for _, remainingName := range moduleNames {
				remaining := c.modules[remainingName]
				if remaining != nil && remaining.variables != nil {
					blockedEnvironments[remaining.variables] = struct{}{}
					blockEnvironmentAncestors(remaining.variables, "module "+moduleRuntimeName(remaining)+" variables")
				}
			}
			break
		}
		module := c.modules[name]
		if module == nil || module.variables == nil {
			continue
		}
		if _, blocked := blockedEnvironments[module.variables]; blocked {
			continue
		}
		if err := closeEnvironment("module "+moduleRuntimeName(module)+" variables", module.variables); err != nil {
			result = errors.Join(result, err)
			continue
		}
		module.variables = nil
	}

	// Static locals for procedures not associated with a registered module
	// are stored separately from moduleRuntime.staticLocals.
	if c.staticLocals != nil && !c.hasPendingCleanupOutsideEnvironmentPhase() {
		type contextStaticCloseSlot struct {
			procedure  *ast.ProcedureDeclaration
			environment *Environment
		}
		slots := make([]contextStaticCloseSlot, 0, len(c.staticLocals))
		for procedure, environment := range c.staticLocals {
			slots = append(slots, contextStaticCloseSlot{
				procedure: procedure, environment: environment,
			})
		}
		sort.Slice(slots, func(i, j int) bool {
			return procedureStaticLess(slots[i].procedure, slots[j].procedure,
				c.staticLocalSequence[slots[i].procedure], c.staticLocalSequence[slots[j].procedure])
		})
		for _, slot := range slots {
			if c.hasPendingCleanupOutsideEnvironmentPhase() {
				for _, remaining := range c.staticLocals {
					blockEnvironmentAncestors(remaining, "procedure Static locals")
				}
				break
			}
			name := "<unknown>"
			if slot.procedure != nil {
				name = slot.procedure.Name
			}
			if err := closeEnvironment("procedure Static locals "+name, slot.environment); err != nil {
				result = errors.Join(result, err)
				continue
			}
			delete(c.staticLocals, slot.procedure)
			delete(c.staticLocalSequence, slot.procedure)
		}
	}

	root := c.projectEnvironment()
	if c.hasPendingCleanupOutsideEnvironmentPhase() {
		for _, module := range c.modules {
			if module != nil && module.variables != nil {
				blockedEnvironments[module.variables] = struct{}{}
				blockEnvironmentAncestors(module.variables, "module "+moduleRuntimeName(module)+" variables")
			}
		}
		for _, environment := range c.staticLocals {
			blockEnvironmentAncestors(environment, "procedure Static locals")
		}
		blockEnvironmentAncestors(c.Variables, "current variables")
	}
	// Environment-phase tokens that remain at this point are either barriers
	// for the parent scopes closed below or belong to a scope already recorded
	// in blockedEnvironments. Requiring an empty Environment owner count here
	// would deadlock the managed-parent barrier.
	// Close the innermost scope first: a parent Environment refuses to close
	// while a child is still live, so closing the root before c.Variables would
	// always cost an extra Close pass even when both can be released now.
	if c.Variables != nil && !c.hasPendingCleanupOutsideEnvironmentPhase() {
		if _, blocked := blockedEnvironments[c.Variables]; !blocked {
			if err := closeEnvironment("current variables", c.Variables); err != nil {
				result = errors.Join(result, err)
			} else {
				c.Variables = nil
			}
		}
	}
	if _, blocked := blockedEnvironments[root]; !blocked &&
		!c.hasPendingCleanupOutsideEnvironmentPhase() {
		if err := closeEnvironment("project variables", root); err != nil {
			result = errors.Join(result, err)
		} else {
			c.rootVariables = nil
		}
	}

	// Report parent scopes retained because a child Environment failed or
	// remains registered for retry. The child label makes the dependency
	// actionable without exposing Environment pointers in public errors.
	if len(blockedEnvironmentReasons) > 0 {
		labels := make([]string, 0, len(blockedEnvironmentReasons))
		for _, reasons := range blockedEnvironmentReasons {
			for _, reason := range reasons {
				labels = append(labels, reason)
			}
		}
		sort.Strings(labels)
		unique := labels[:0]
		for _, label := range labels {
			if len(unique) == 0 || unique[len(unique)-1] != label {
				unique = append(unique, label)
			}
		}
		result = errors.Join(result, fmt.Errorf(
			"retained parent Environment scopes because child cleanup is pending: %s",
			strings.Join(unique, ", "),
		))
	}

	// A cleanup callback can transfer a new obligation while Close is
	// running. Such obligations were not part of the detached batches above;
	// keep the context retryable rather than marking it closed with live work.
	if len(c.pendingHostLeaseCleanup) > 0 ||
		len(c.pendingEnumeratorCleanup) > 0 ||
		len(c.pendingTransactionCleanup) > 0 ||
		len(c.pendingCloneCleanup) > 0 ||
		len(c.pendingVariantCleanup) > 0 ||
		len(c.pendingFrameCleanup) > 0 ||
		len(c.pendingLValueCleanup) > 0 ||
		(c.cleanupDependencies != nil && (c.cleanupDependencies.PendingFor(cleanupOwnerLValue) > 0 ||
			c.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentLValue) > 0)) {
		result = errors.Join(result, errors.New("cleanup obligations were registered during context teardown; call Close again"))
	}
	// Class_Terminate executes user code. A callback can construct a new
	// instance after the teardown snapshot was taken. Do not discard the
	// registry and mark the context closed while such an instance is alive;
	// a subsequent Close takes a fresh snapshot and disposes it.
	if c.classInstanceCount() > 0 {
		result = errors.Join(result, ErrClassInstanceCleanupPending, fmt.Errorf(
			"%d class instance(s) remain registered after context teardown; call Close again",
			c.classInstanceCount(),
		))
	}
	// Queue checks above protect known cleanup classes. The dependency registry
	// is the final cross-cutting ledger: never mark the context closed while an
	// obligation remains pending, even if a future cleanup owner forgot to add
	// its queue to the explicit checks above.
	if c.cleanupDependencies != nil {
		pending, _, invariantErr := c.cleanupDependencies.SnapshotWithEvents()
		if invariantErr != nil {
			result = errors.Join(result, fmt.Errorf("validate cleanup dependency registry before closing: %w", invariantErr))
		}
		if len(pending) > 0 {
			owners := make(map[string]int)
			for _, obligation := range pending {
				owners[obligation.Owner]++
			}
			ownerNames := make([]string, 0, len(owners))
			for owner := range owners {
				ownerNames = append(ownerNames, owner)
			}
			sort.Strings(ownerNames)
			details := make([]string, 0, len(ownerNames))
			for _, owner := range ownerNames {
				details = append(details, fmt.Sprintf("%s=%d", owner, owners[owner]))
			}
			result = errors.Join(result, fmt.Errorf(
				"%w: %d cleanup dependency token(s) remain before context close (%s)",
				ErrHostCleanupPending, len(pending), strings.Join(details, ", "),
			))
		}
	}
	if result == nil {
		result = errors.Join(result, c.closeOwnedProjectReferenceContexts())
	}
	if result != nil {
		// Keep the context sealed against new work. A subsequent Close retries
		// only the resources that remain attached after successful cleanup.
		return result
	}

	c.clearClassInstances()
	c.pendingFrameCleanup = nil
	clear(c.frameCleanupRetained)
	c.frameCleanupRetained = nil
	c.pendingVariantCleanup = nil
	c.pendingCloneCleanup = nil
	c.pendingLValueCleanup = nil
	c.pendingHostLeaseCleanup = nil
	c.pendingEnumeratorCleanup = nil
	c.pendingTransactionCleanup = nil
	c.modules = make(map[string]*moduleRuntime)
	c.staticLocals = make(map[*ast.ProcedureDeclaration]*Environment)
	c.staticLocalSequence = make(map[*ast.ProcedureDeclaration]uint64)
	c.openFiles = make(map[int]*vbaOpenFile)
	c.dirCursor = nil
	c.withStack = nil
	c.withCellStack = nil
	c.currentObject = runtime.Empty()

	// Proxy revision keys may retain Host receivers. Release this registry only
	// after every other teardown obligation has succeeded; failed Close attempts
	// must keep the counters so a later retry preserves proxy revision semantics.
	c.proxyRevisionMu.Lock()
	clear(c.proxyRevisions)
	c.proxyRevisions = nil
	clear(c.proxyReadSnapshots)
	c.proxyReadSnapshots = nil
	clear(c.proxyReadSnapshotGroups)
	c.proxyReadSnapshotGroups = nil
	c.proxyRevisionMu.Unlock()

	c.closed = true
	c.closedState.Store(true)
	c.closing = false
	c.closingState.Store(false)
	return nil
}

// CleanupDiagnostics is a detached snapshot of cleanup ownership and
// registration degradation. QueueEntries and PendingDependencies describe
// overlapping views of the same obligations when a queue entry has a token;
// callers must not add the two counts together.
// CleanupPhaseDiagnostic describes one teardown boundary and its blockers.
type CleanupPhaseDiagnostic struct {
	Phase string
	Blocked bool
	Blockers []CleanupPhaseBlocker
}

// CleanupPhaseBlocker identifies one outstanding prerequisite for teardown.
type CleanupPhaseBlocker struct {
	Owner string
	Pending int
}

// CleanupQueueMismatch reports disagreement between a retained cleanup queue
// and the dependency-token ledger for the same owner. A mismatch can indicate
// legacy/untracked work, a lost queue entry, or a failed token registration.
type CleanupQueueMismatch struct {
	Queue             string
	Owner             string
	QueueEntries      int
	DependencyTokens  int
}

// CleanupQueueTokenMismatch identifies a queue entry whose token does not
// represent the obligation expected at that queue position.
type CleanupQueueTokenMismatch struct {
	Queue            string
	EntryIndex       int
	TokenID          uint64
	ExpectedOwner    string
	RegisteredOwner  string
	Reason           string
}

// CleanupEnvironmentDiagnostic describes one registry slot that retains an Environment.
// AliasCount counts all discovered context/module slots that point to the same instance.
type CleanupEnvironmentDiagnostic struct {
	Scope string
	Name string
	TokenID uint64
	TokenOwner string
	HasToken bool
	RegistryMatch bool
	TokenPending bool
	AliasCount int

	CloneCleanupHandles int
	CloneCleanupPendingReferences int
	CloneCleanupRetryingHandles int
	CloneCleanupCompletedHandles int
	PendingObjectCleanupValues int
}

type CleanupDiagnostics struct {
	RegistrationErrors          []error
	DependencyInvariantError    error
	PendingDependencies         []CleanupDependencyInfo
	DependencyEdges             []CleanupDependencyEdge
	DependencyEvents            []CleanupDependencyEvent
	QueueEntries                map[string]int
	QueueTokenIDs               map[string][]uint64
	QueueUntrackedEntries       map[string]int
	QueueMismatches             []CleanupQueueMismatch
	QueueTokenMismatches        []CleanupQueueTokenMismatch
	Phases                      []CleanupPhaseDiagnostic
	Environments                []CleanupEnvironmentDiagnostic

	// Clone cleanup status is aggregated from the retained-handle set rather
	// than the live queue, because Close temporarily detaches a batch while
	// invoking Host Release callbacks.
	CloneCleanupHandles                int
	CloneCleanupPendingReferences      int
	CloneCleanupRetryingHandles        int
	CloneCleanupCompletedHandles       int
	CloneCleanupQueueUnretainedEntries []int
	CloneCleanupQueueDuplicateEntries  []int
	CloneCleanupNilRetainedHandles     int
	CloneCleanupRetainedWithoutQueue   int
}

// CleanupDiagnostics returns a point-in-time view of cleanup obligations.
// RegistrationErrors records historical token-allocation failures, while
// PendingDependencies and QueueEntries describe currently outstanding work.
// All returned slices and maps are detached from the EvaluationContext.
func (c *EvaluationContext) CleanupDiagnostics() CleanupDiagnostics {
	result := CleanupDiagnostics{
		QueueEntries: make(map[string]int),
		QueueTokenIDs: make(map[string][]uint64),
		QueueUntrackedEntries: make(map[string]int),
	}
	if c == nil {
		return result
	}
	result.RegistrationErrors = c.CleanupRegistrationErrors()
	for cleanup := range c.cloneCleanupRetained {
		if cleanup == nil {
			result.CloneCleanupNilRetainedHandles++
			continue
		}
		pending, retrying, complete := cleanup.Status()
		result.CloneCleanupHandles++
		result.CloneCleanupPendingReferences += pending
		if retrying {
			result.CloneCleanupRetryingHandles++
		}
		if complete {
			result.CloneCleanupCompletedHandles++
		}
	}
	seenCloneQueueHandles := make(map[*runtime.PendingObjectReferenceCleanup]int, len(c.pendingCloneCleanup))
	for index, entry := range c.pendingCloneCleanup {
		if entry.cleanup == nil {
			result.CloneCleanupQueueUnretainedEntries = append(result.CloneCleanupQueueUnretainedEntries, index)
			continue
		}
		if _, retained := c.cloneCleanupRetained[entry.cleanup]; !retained {
			result.CloneCleanupQueueUnretainedEntries = append(result.CloneCleanupQueueUnretainedEntries, index)
		}
		if _, duplicate := seenCloneQueueHandles[entry.cleanup]; duplicate {
			result.CloneCleanupQueueDuplicateEntries = append(result.CloneCleanupQueueDuplicateEntries, index)
		} else {
			seenCloneQueueHandles[entry.cleanup] = index
		}
	}
	for cleanup := range c.cloneCleanupRetained {
		if cleanup == nil {
			continue
		}
		if _, queued := seenCloneQueueHandles[cleanup]; !queued {
			result.CloneCleanupRetainedWithoutQueue++
		}
	}
	if c.cleanupDependencies != nil {
		pending, edges, events, invariantErr := c.cleanupDependencies.SnapshotWithDependencies()
		result.PendingDependencies, result.DependencyEdges, result.DependencyEvents = pending, edges, events
		result.DependencyInvariantError = invariantErr
	}
	registeredPendingTokenIDs := make(map[uint64]struct{}, len(result.PendingDependencies))
	for _, dependency := range result.PendingDependencies {
		registeredPendingTokenIDs[dependency.ID] = struct{}{}
	}

	// Inventory Environment-backed scopes separately from callback queues.
	// Retry-owned tokens are meaningful only when attached to a concrete
	// Environment slot; do not fold them into the ordinary queue counters.
	type environmentSlot struct {
		scope string
		name  string
		env   *Environment
	}
	var environmentSlots []environmentSlot
	if c.Variables != nil {
		environmentSlots = append(environmentSlots, environmentSlot{
			scope: "context-variables", name: "current", env: c.Variables,
		})
	}
	if c.rootVariables != nil {
		environmentSlots = append(environmentSlots, environmentSlot{
			scope: "root-variables", name: "project", env: c.rootVariables,
		})
	}
	moduleNames := make([]string, 0, len(c.modules))
	for name := range c.modules {
		moduleNames = append(moduleNames, name)
	}
	sort.Strings(moduleNames)
	for _, moduleName := range moduleNames {
		moduleState := c.modules[moduleName]
		if moduleState == nil {
			continue
		}
		if moduleState.variables != nil {
			environmentSlots = append(environmentSlots, environmentSlot{
				scope: "module-variables", name: moduleName, env: moduleState.variables,
			})
		}
		staticNames := make([]string, 0, len(moduleState.staticLocals))
		for name := range moduleState.staticLocals {
			staticNames = append(staticNames, name)
		}
		sort.Strings(staticNames)
		for _, name := range staticNames {
			environmentSlots = append(environmentSlots, environmentSlot{
				scope: "module-static", name: moduleName + "." + name, env: moduleState.staticLocals[name],
			})
		}
	}
	type contextStaticSlot struct {
		procedure  *ast.ProcedureDeclaration
		environment *Environment
	}
	contextStaticSlots := make([]contextStaticSlot, 0, len(c.staticLocals))
	for procedure, environment := range c.staticLocals {
		if environment != nil {
			contextStaticSlots = append(contextStaticSlots, contextStaticSlot{
				procedure: procedure, environment: environment,
			})
		}
	}
	sort.Slice(contextStaticSlots, func(i, j int) bool {
		return procedureStaticLess(contextStaticSlots[i].procedure, contextStaticSlots[j].procedure,
			c.staticLocalSequence[contextStaticSlots[i].procedure], c.staticLocalSequence[contextStaticSlots[j].procedure])
	})
	for _, slot := range contextStaticSlots {
		name := "<procedure>"
		if slot.procedure != nil && slot.procedure.Name != "" {
			name = slot.procedure.Name
		}
		environmentSlots = append(environmentSlots, environmentSlot{
			scope: "context-static", name: name, env: slot.environment,
		})
	}

	// Include lexical ancestors even when they are not directly registered in
	// a Context or Module slot. Parent edges are immutable after publication.
	directSlots := append([]environmentSlot(nil), environmentSlots...)
	for _, slot := range directSlots {
		parent := slot.env.parent
		for depth := 1; parent != nil; depth++ {
			environmentSlots = append(environmentSlots, environmentSlot{
				scope: "environment-parent",
				name:  fmt.Sprintf("%s:%s/parent[%d]", slot.scope, slot.name, depth),
				env:   parent,
			})
			parent = parent.parent
		}
	}

	aliasCounts := make(map[*Environment]int, len(environmentSlots))
	for _, slot := range environmentSlots {
		if slot.env != nil {
			aliasCounts[slot.env]++
		}
	}
	for _, slot := range environmentSlots {
		diagnostic := CleanupEnvironmentDiagnostic{Scope: slot.scope, Name: slot.name}
		if slot.env != nil {
			diagnostic.AliasCount = aliasCounts[slot.env]
			diagnostic.CloneCleanupHandles, diagnostic.CloneCleanupPendingReferences,
				diagnostic.CloneCleanupRetryingHandles, diagnostic.CloneCleanupCompletedHandles,
				diagnostic.PendingObjectCleanupValues = slot.env.cloneCleanupStatus()
			slot.env.cleanupTokenMu.Lock()
			token := slot.env.contextCleanupToken
			registry := slot.env.contextCleanupRegistry
			if token != nil {
				diagnostic.HasToken = true
				diagnostic.TokenID = token.ID()
				diagnostic.TokenOwner = token.Owner()
				diagnostic.RegistryMatch = registry == c.cleanupDependencies && token.registry == c.cleanupDependencies
				if diagnostic.RegistryMatch {
					_, diagnostic.TokenPending = registeredPendingTokenIDs[diagnostic.TokenID]
				}
			}
			slot.env.cleanupTokenMu.Unlock()
		}
		result.Environments = append(result.Environments, diagnostic)
	}
	queues := map[string]int{
		"host-lease": len(c.pendingHostLeaseCleanup),
		"enumerator": len(c.pendingEnumeratorCleanup),
		"transaction": len(c.pendingTransactionCleanup),
		"clone-rollback": len(c.pendingCloneCleanup),
		"variant": len(c.pendingVariantCleanup),
		"procedure-frame": len(c.pendingFrameCleanup),
		"persistent-lvalue": len(c.pendingLValueCleanup),
	}
	for owner, count := range queues {
		if count > 0 {
			result.QueueEntries[owner] = count
		}
	}
	tokenCounts := make(map[string]int)
	for _, dependency := range result.PendingDependencies {
		tokenCounts[dependency.Owner]++
	}
	queueOwners := []struct {
		queue string
		owner string
	}{
		{queue: "host-lease", owner: cleanupOwnerHostLease},
		{queue: "enumerator", owner: cleanupOwnerEnumerator},
		{queue: "transaction", owner: cleanupOwnerTransaction},
		{queue: "clone-rollback", owner: cleanupOwnerCloneRollback},
		{queue: "variant", owner: cleanupOwnerVariant},
		{queue: "procedure-frame", owner: cleanupOwnerProcedureFrame},
		{queue: "persistent-lvalue", owner: cleanupOwnerLValue},
	}
	// Iterate the explicit owner order rather than the queues map so repeated
	// diagnostics have stable output independent of Go map iteration order.
	// Procedure-frame Environments keep their queue entry while a failed
	// Close transfers the same token to the shared Environment-retry owner.
	// Count only retry tokens actually attached to this queue; unrelated
	// Environment retries must not mask a missing frame dependency.
	frameRetryTokens := 0
	for _, frame := range c.pendingFrameCleanup {
		if frame == nil {
			continue
		}
		frame.cleanupTokenMu.Lock()
		token := frame.contextCleanupToken
		if token != nil && frame.contextCleanupRegistry == c.cleanupDependencies &&
			token.registry == c.cleanupDependencies && token.Owner() == cleanupOwnerEnvironmentRetry {
			frameRetryTokens++
		}
		frame.cleanupTokenMu.Unlock()
	}
	for _, mapping := range queueOwners {
		queueCount := queues[mapping.queue]
		tokenCount := tokenCounts[mapping.owner]
		if mapping.queue == "procedure-frame" {
			tokenCount += frameRetryTokens
		}
		if queueCount != tokenCount {
			result.QueueMismatches = append(result.QueueMismatches, CleanupQueueMismatch{
				Queue: mapping.queue, Owner: mapping.owner,
				QueueEntries: queueCount, DependencyTokens: tokenCount,
			})
		}
	}
	registeredOwners := make(map[uint64]string, len(result.PendingDependencies))
	for _, dependency := range result.PendingDependencies {
		registeredOwners[dependency.ID] = dependency.Owner
	}
	seenQueueTokens := make(map[uint64]string)
	recordQueueToken := func(queue, expectedOwner string, index int, token *CleanupDependencyToken) {
		if token == nil {
			result.QueueUntrackedEntries[queue]++
			result.QueueTokenMismatches = append(result.QueueTokenMismatches, CleanupQueueTokenMismatch{
				Queue: queue, EntryIndex: index, ExpectedOwner: expectedOwner, Reason: "missing token",
			})
			return
		}
		id := token.ID()
		result.QueueTokenIDs[queue] = append(result.QueueTokenIDs[queue], id)
		if token.registry != c.cleanupDependencies {
			result.QueueTokenMismatches = append(result.QueueTokenMismatches, CleanupQueueTokenMismatch{
				Queue: queue, EntryIndex: index, TokenID: id, ExpectedOwner: expectedOwner,
				RegisteredOwner: token.Owner(), Reason: "token belongs to a different context registry",
			})
			return
		}
		registeredOwner, registered := registeredOwners[id]
		if !registered {
			result.QueueTokenMismatches = append(result.QueueTokenMismatches, CleanupQueueTokenMismatch{
				Queue: queue, EntryIndex: index, TokenID: id, ExpectedOwner: expectedOwner, Reason: "token is not pending in this context registry",
			})
			return
		}
		// Environment-backed queue entries retain their original queue slot
		// while a failed Close transfers the token to the shared retry owner.
		// That transfer is a valid lifecycle state, not a queue/owner mismatch.
		validRetryOwner := queue == "procedure-frame" && registeredOwner == cleanupOwnerEnvironmentRetry
		if registeredOwner != expectedOwner && !validRetryOwner {
			result.QueueTokenMismatches = append(result.QueueTokenMismatches, CleanupQueueTokenMismatch{
				Queue: queue, EntryIndex: index, TokenID: id, ExpectedOwner: expectedOwner,
				RegisteredOwner: registeredOwner, Reason: "token owner does not match queue owner",
			})
		}
		if previousQueue, duplicate := seenQueueTokens[id]; duplicate {
			result.QueueTokenMismatches = append(result.QueueTokenMismatches, CleanupQueueTokenMismatch{
				Queue: queue, EntryIndex: index, TokenID: id, ExpectedOwner: expectedOwner,
				RegisteredOwner: registeredOwner, Reason: "token is also attached to queue " + previousQueue,
			})
		} else {
			seenQueueTokens[id] = queue
		}
	}
	for i, entry := range c.pendingHostLeaseCleanup {
		recordQueueToken("host-lease", cleanupOwnerHostLease, i, entry.token)
	}
	for i, entry := range c.pendingEnumeratorCleanup {
		recordQueueToken("enumerator", cleanupOwnerEnumerator, i, entry.token)
	}
	for i, entry := range c.pendingTransactionCleanup {
		recordQueueToken("transaction", cleanupOwnerTransaction, i, entry.token)
	}
	for i, entry := range c.pendingCloneCleanup {
		recordQueueToken("clone-rollback", cleanupOwnerCloneRollback, i, entry.token)
	}
	for i, entry := range c.pendingVariantCleanup {
		recordQueueToken("variant", cleanupOwnerVariant, i, entry.token)
	}
	for i, entry := range c.pendingLValueCleanup {
		recordQueueToken("persistent-lvalue", cleanupOwnerLValue, i, entry.token)
	}
	for i, frame := range c.pendingFrameCleanup {
		var token *CleanupDependencyToken
		if frame != nil {
			frame.cleanupTokenMu.Lock()
			if frame.contextCleanupRegistry == c.cleanupDependencies {
				token = frame.contextCleanupToken
			}
			frame.cleanupTokenMu.Unlock()
		}
		recordQueueToken("procedure-frame", cleanupOwnerProcedureFrame, i, token)
	}
	phaseNames := [...]string{
		"class-termination", "clone-rollback", "variant",
		"procedure-frame", "persistent-lvalue", "environment",
	}
	for phase := cleanupPhaseClassTermination; phase <= cleanupPhaseEnvironment; phase++ {
		internalBlockers := c.cleanupPhaseBlockers(phase)
		phaseDiagnostic := CleanupPhaseDiagnostic{
			Phase: phaseNames[int(phase)],
			Blocked: len(internalBlockers) > 0,
		}
		for _, blocker := range internalBlockers {
			phaseDiagnostic.Blockers = append(phaseDiagnostic.Blockers, CleanupPhaseBlocker{
				Owner: blocker.Owner, Pending: blocker.Pending,
			})
		}
		result.Phases = append(result.Phases, phaseDiagnostic)
	}
	return result
}
