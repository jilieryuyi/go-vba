package interpreter

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// isNilHostArgumentReference detects typed-nil values stored in the
// Host reference interface. A non-nil interface can still contain a nil
// pointer, which would otherwise panic when any optional capability is used.
func isNilHostArgumentReference(reference runtime.ArgumentReference) bool {
	if reference == nil {
		return true
	}
	value := reflect.ValueOf(reference)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

// HostArgumentCapabilityPanicError preserves a panic raised by an optional
// Host identity callback. These callbacks run before staging or during
// capability negotiation; converting the panic to an error keeps adapter
// failures inside the normal invocation/lease-cleanup path.
type HostArgumentCapabilityPanicError struct {
	Capability string
	Value      any
}

func (e *HostArgumentCapabilityPanicError) Error() string {
	if e == nil {
		return "<nil>"
	}
	return fmt.Sprintf("Host ByRef %s callback panicked: %s", e.Capability, describeInterpreterPanicValue(e.Value))
}

func (e *HostArgumentCapabilityPanicError) Unwrap() error {
	if e == nil {
		return nil
	}
	cause, _ := e.Value.(error)
	return cause
}

func sampleHostArgumentIdentity(reference runtime.ArgumentReference) (identity string, err error) {
	identified, ok := reference.(runtime.ArgumentReferenceIdentity)
	if !ok {
		return "", nil
	}
	completed := false
	defer func() {
		if !completed {
			err = &HostArgumentCapabilityPanicError{Capability: "identity", Value: recover()}
		}
	}()
	identity = identified.ArgumentReferenceIdentity()
	completed = true
	return identity, nil
}

func sampleHostArgumentTransactionIdentity(reference runtime.ArgumentReference) (identity string, err error) {
	identified, ok := reference.(runtime.HostArgumentTransactionIdentity)
	if !ok {
		return "", fmt.Errorf("%w: Host transaction identity capability is missing", ErrUnsupportedArgument)
	}
	completed := false
	defer func() {
		if !completed {
			err = &HostArgumentCapabilityPanicError{Capability: "transaction identity", Value: recover()}
		}
	}()
	identity = identified.HostArgumentTransactionIdentity()
	completed = true
	return identity, nil
}

// hostArgumentTransactionIdentitiesMatch samples each capability exactly
// once. Adapter identity methods are callbacks and must not be invoked twice
// merely to validate one transaction boundary.
func hostArgumentTransactionIdentitiesMatch(leaseReference, versionedReference runtime.ArgumentReference) (bool, error) {
	if isNilHostArgumentReference(leaseReference) || isNilHostArgumentReference(versionedReference) {
		return false, nil
	}
	leaseTransaction, err := sampleHostArgumentTransactionIdentity(leaseReference)
	if err != nil {
		return false, err
	}
	versionedTransaction, err := sampleHostArgumentTransactionIdentity(versionedReference)
	if err != nil {
		return false, err
	}
	return leaseTransaction != "" && leaseTransaction == versionedTransaction, nil
}

// ErrHostArgumentInvocationReentrant is returned when a Host callback attempts to
// re-enter the same EvaluationContext through the Host ByRef entry point. Session
// execution is serialized; re-entry would otherwise overwrite shared call state.
var ErrHostArgumentInvocationReentrant = errors.New("reentrant Host ByRef invocation on the same EvaluationContext is not supported")

// ErrHostArgumentVersionConflict is the runtime sentinel re-exported for
// callers using the interpreter Host procedure API.
var ErrHostArgumentVersionConflict = runtime.ErrHostArgumentVersionConflict

// HostArgumentRollbackError describes a failed attempt to restore one Host-owned ByRef location.
// HostArgumentLeaseReleaseError reports a failure while releasing invocation
// leases. WritesCommitted is true only after every staged Host write has
// completed successfully. It is false when write-back failed, even if some
// locations were written before the failure; partial-commit and compensation
// uncertainty are reported separately by HostArgumentWriteError.
type HostArgumentLeaseReleaseError struct {
	Cause          error
	WritesCommitted bool
}

func (e *HostArgumentLeaseReleaseError) Error() string {
	if e == nil {
		return "<nil>"
	}
	phase := "before Host write-back completed"
	if e.WritesCommitted {
		phase = "after Host writes were committed"
	}
	return fmt.Sprintf("release Host ByRef invocation leases %s: %v", phase, e.Cause)
}

func (e *HostArgumentLeaseReleaseError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// HostArgumentAdapterPanicError converts a panic raised by a Host adapter
// during transactional write-back into an ordinary error so compensation
// can follow the same path as a returned adapter error.
type HostArgumentAdapterPanicError struct {
	Operation string
	Value any
}

func (e *HostArgumentAdapterPanicError) Error() string {
	if e == nil { return "<nil>" }
	return fmt.Sprintf("Host adapter panicked during %s: %s", e.Operation, describeInterpreterPanicValue(e.Value))
}

func (e *HostArgumentAdapterPanicError) Unwrap() error {
	if e == nil {
		return nil
	}
	cause, _ := e.Value.(error)
	return cause
}

func callHostAdapterWrite(operation string, call func() error) (err error) {
	completed := false
	defer func() {
		if !completed {
			err = &HostArgumentAdapterPanicError{Operation: operation, Value: recover()}
		}
	}()
	err = call()
	completed = true
	return err
}
// HostArgumentInvocationPanicError preserves a panic raised after Host
// invocation leases have been acquired when lease cleanup also fails. The
// original panic payload remains available through Value; CleanupError exposes
// the structured lease-release failure through errors.As / errors.Is.
type HostArgumentInvocationPanicError struct {
	Value        any
	CleanupError error
}

func (e *HostArgumentInvocationPanicError) Error() string {
	if e == nil {
		return "<nil>"
	}
	message := fmt.Sprintf("Host ByRef invocation panicked: %s", describeInterpreterPanicValue(e.Value))
	if e.CleanupError != nil {
		message += fmt.Sprintf("; lease cleanup failed: %v", e.CleanupError)
	}
	return message
}

func (e *HostArgumentInvocationPanicError) Unwrap() []error {
	if e == nil {
		return nil
	}
	causes := make([]error, 0, 2)
	if cause, ok := e.Value.(error); ok && cause != nil {
		causes = append(causes, cause)
	}
	if e.CleanupError != nil {
		causes = append(causes, e.CleanupError)
	}
	return causes
}

type HostArgumentRollbackError struct {
	InputIndex int
	Err error
}

func (e HostArgumentRollbackError) Error() string {
	return fmt.Sprintf("rollback argument %d: %v", e.InputIndex, e.Err)
}

func (e HostArgumentRollbackError) Unwrap() error {
	return e.Err
}

// HostArgumentWriteError preserves the original Host write failure separately
// from any failures encountered while restoring the staged arguments.
// Callers can inspect the primary and rollback failures with errors.Is /
// errors.As, and enumerate rollback failures without parsing an error string.
type HostArgumentWriteError struct {
	InputIndex int
	Cause error
	RollbackErrors []HostArgumentRollbackError
}

func (e *HostArgumentWriteError) Error() string {
	if e == nil { return "<nil>" }
	message := fmt.Sprintf("write ByRef argument %d: %v", e.InputIndex, e.Cause)
	for _, rollbackErr := range e.RollbackErrors {
		message += "; " + rollbackErr.Error()
	}
	return message
}

// Unwrap exposes both the primary write failure and every rollback failure
// to the standard errors.Is / errors.As traversal.
func (e *HostArgumentWriteError) Unwrap() []error {
	if e == nil { return nil }
	causes := make([]error, 0, 1+len(e.RollbackErrors))
	if e.Cause != nil { causes = append(causes, e.Cause) }
	for i := range e.RollbackErrors {
		causes = append(causes, &e.RollbackErrors[i])
	}
	return causes
}

// StorageMayBeInconsistent reports whether at least one Host location could
// not be restored after the failed write-back. A false result means every
// attempted restoration succeeded; it does not imply the original write had
// no externally visible intermediate effects.
func (e *HostArgumentWriteError) StorageMayBeInconsistent() bool {
	return e != nil && len(e.RollbackErrors) != 0
}

// hostArgumentLocation is the per-invocation canonical view of one Host
// storage location. Distinct wrapper objects with the same stable identity are
// aliases and share one staging key; references without an identity remain
// deliberately distinct because the runtime cannot prove they alias.
type hostArgumentLocation struct {
	key          string
	identity     string
	reference    runtime.ArgumentReference
	inputIndexes []int
}

// hostArgumentLocationRegistry owns the identity-to-location mapping for one
// Host invocation. It is intentionally short-lived: identities are only
// required to remain stable for the duration of that invocation.
type hostArgumentLocationRegistry struct {
	byIdentity map[string]*hostArgumentLocation
	byInput    map[int]*hostArgumentLocation
	locations  []*hostArgumentLocation
}

func newHostArgumentLocationRegistry(capacity int) *hostArgumentLocationRegistry {
	return &hostArgumentLocationRegistry{
		byIdentity: make(map[string]*hostArgumentLocation, capacity),
		byInput: make(map[int]*hostArgumentLocation, capacity),
		locations: make([]*hostArgumentLocation, 0, capacity),
	}
}

func (r *hostArgumentLocationRegistry) register(inputIndex int, identity string, reference runtime.ArgumentReference) *hostArgumentLocation {
	if r == nil {
		return nil
	}
	location := r.byIdentity[identity]
	if identity == "" || location == nil {
		key := fmt.Sprintf("argument:%020d", inputIndex)
		if identity != "" {
			key = "identity:" + identity
		}
		location = &hostArgumentLocation{
			key: key, identity: identity, reference: reference,
		}
		r.locations = append(r.locations, location)
		if identity != "" {
			r.byIdentity[identity] = location
		}
	}
	location.inputIndexes = append(location.inputIndexes, inputIndex)
	r.byInput[inputIndex] = location
	return location
}

func (r *hostArgumentLocationRegistry) forInput(inputIndex int) *hostArgumentLocation {
	if r == nil {
		return nil
	}
	return r.byInput[inputIndex]
}

// hostProcedureStage owns one canonical staged value for a Host ByRef
// storage location. Its mutex serializes writes forwarded through aliases.
type hostProcedureStage struct {
	mu sync.Mutex
	owner *runtime.ObjectReferenceOwnerToken
	retired []runtime.Variant
	sourceSnapshots []runtime.Variant
	context *EvaluationContext
	reference runtime.ArgumentReference
	original runtime.Variant
	value runtime.Variant
	cells []*variable
	inputIndex int
	versioned runtime.VersionedArgumentReference
	version string
	arrayVersioned runtime.VersionedArrayArgumentReference
	arrayVersion string
	arrayMetadata runtime.ArrayArgumentMetadata
	originalArrayMetadata runtime.ArrayArgumentMetadata
	transactionalArray bool
	// sourceMetadataDefault is transferred by a transactional ReadArray. It
	// remains owned until the stage has finished and is released with the
	// other source snapshot values.
	sourceMetadataDefault *runtime.Variant
}

func (s *hostProcedureStage) snapshot() runtime.Variant {
	if s == nil { return runtime.Variant{} }
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.value.Clone()
}

func (s *hostProcedureStage) initializeOwned(c *EvaluationContext, value runtime.Variant) error {
	if s == nil || c == nil { return ErrUnknownVariable }
	s.owner = runtime.NewObjectReferenceOwnerToken()
	s.context = c
	original, err := runtime.CloneOwnedObjectReferencesFor(value, s.owner)
	if err != nil {
		var pending *runtime.PendingObjectReferenceCleanup
		if errors.As(err, &pending) { c.retainPendingCloneCleanup(pending) }
		s.owner.CloseAdmission()
		if closeErr := safeCloseHostStageValue(value); closeErr != nil {
			c.retainPendingHostLeaseCleanup(func() error { return safeCloseHostStageValue(value) })
			err = errors.Join(err, fmt.Errorf("release transferred Host ByRef source snapshot: %w", closeErr))
		}
		if s.sourceMetadataDefault != nil {
			metadataDefault := *s.sourceMetadataDefault
			if closeErr := safeCloseHostStageValue(metadataDefault); closeErr != nil {
				c.retainPendingHostLeaseCleanup(func() error { return safeCloseHostStageValue(metadataDefault) })
				err = errors.Join(err, fmt.Errorf("release transferred Host array metadata default: %w", closeErr))
			}
			s.sourceMetadataDefault = nil
		}
		return fmt.Errorf("retain original Host ByRef snapshot: %w", err)
	}
	current, err := runtime.CloneOwnedObjectReferencesFor(value, s.owner)
	if err != nil {
		s.owner.CloseAdmission()
		if closeErr := safeCloseHostStageValue(original); closeErr != nil {
			c.retainPendingHostLeaseCleanup(func() error { return safeCloseHostStageValue(original) })
		}
		if closeErr := safeCloseHostStageValue(value); closeErr != nil {
			c.retainPendingHostLeaseCleanup(func() error { return safeCloseHostStageValue(value) })
			err = errors.Join(err, fmt.Errorf("release transferred Host ByRef source snapshot: %w", closeErr))
		}
		if s.sourceMetadataDefault != nil {
			metadataDefault := *s.sourceMetadataDefault
			if closeErr := safeCloseHostStageValue(metadataDefault); closeErr != nil {
				c.retainPendingHostLeaseCleanup(func() error { return safeCloseHostStageValue(metadataDefault) })
				err = errors.Join(err, fmt.Errorf("release transferred Host array metadata default: %w", closeErr))
			}
			s.sourceMetadataDefault = nil
		}
		var pending *runtime.PendingObjectReferenceCleanup
		if errors.As(err, &pending) { c.retainPendingCloneCleanup(pending) }
		return fmt.Errorf("retain staged Host ByRef snapshot: %w", err)
	}
	s.original, s.value = original, current
	// Read/ReadArray transaction adapters transfer their owned snapshot to
	// this stage. Ordinary borrowed Host values contain no owned leases, so
	// CloseOwnedObjectReferences remains a no-op for those inputs.
	s.sourceSnapshots = append(s.sourceSnapshots, value)
	if s.sourceMetadataDefault != nil {
		s.sourceSnapshots = append(s.sourceSnapshots, *s.sourceMetadataDefault)
		s.sourceMetadataDefault = nil
	}
	return nil
}

func safeCloseHostStageValue(value runtime.Variant) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("Host ByRef staged object cleanup panicked: %v", recovered)
		}
	}()
	return runtime.CloseOwnedObjectReferences(value)
}

func (s *hostProcedureStage) closeOwned(c *EvaluationContext) error {
	if s == nil || s.owner == nil { return nil }
	s.owner.CloseAdmission()
	s.mu.Lock()
	values := make([]runtime.Variant, 0, len(s.sourceSnapshots)+len(s.retired)+2)
	// Source snapshots were acquired before the stage's original/current
	// copies, so place them first: reverse teardown releases them last.
	values = append(values, s.sourceSnapshots...)
	values = append(values, s.value, s.original)
	values = append(values, s.retired...)
	s.value, s.original = runtime.Empty(), runtime.Empty()
	s.retired = nil
	s.sourceSnapshots = nil
	s.mu.Unlock()
	var result error
	failed := make([]runtime.Variant, 0)
	for i := len(values)-1; i >= 0; i-- {
		if err := safeCloseHostStageValue(values[i]); err != nil {
			result = errors.Join(result, err)
			// A successful Release has discharged this value's ownership.
			// Retrying the whole detached batch would revisit completed
			// references and can re-enter unrelated provider cleanup. Retain
			// only the exact values whose Release remains outstanding.
			failed = append(failed, values[i])
		}
	}
	if len(failed) != 0 && c != nil {
		pending := append([]runtime.Variant(nil), failed...)
		c.retainPendingHostLeaseCleanup(func() error {
			var retryErr error
			remaining := make([]runtime.Variant, 0, len(pending))
			for i := len(pending)-1; i >= 0; i-- {
				if closeErr := safeCloseHostStageValue(pending[i]); closeErr != nil {
					retryErr = errors.Join(retryErr, closeErr)
					remaining = append(remaining, pending[i])
				}
			}
			pending = remaining
			return retryErr
		})
	}
	return result
}

func wrapHostArgumentCleanupError(err error, writesCommitted bool) error {
	if err == nil { return nil }
	return fmt.Errorf("release Host ByRef staged object references (writes committed=%t): %w", writesCommitted, err)
}

func wrapHostArgumentLeaseReleaseError(err error, writesCommitted bool) error {
	if err == nil { return nil }
	return &HostArgumentLeaseReleaseError{Cause: err, WritesCommitted: writesCommitted}
}

func (s *hostProcedureStage) assignAndPublish(writer *variable, value runtime.Variant) error {
	if s == nil { return ErrUnknownVariable }
	s.mu.Lock()
	defer s.mu.Unlock()
	var next runtime.Variant
	var err error
	if s.owner != nil {
		next, err = runtime.CloneOwnedObjectReferencesFor(value, s.owner)
		if err != nil {
			var pending *runtime.PendingObjectReferenceCleanup
			if errors.As(err, &pending) && s.context != nil { s.context.retainPendingCloneCleanup(pending) }
			return err
		}
	} else {
		next = value.Clone()
	}
	if err := publishStagedAliasGroup(s.cells, writer, next); err != nil {
		if s.owner != nil {
			if closeErr := safeCloseHostStageValue(next); closeErr != nil {
				// Retain the failed release in the invocation's stage owner.
				s.retired = append(s.retired, next)
				return errors.Join(err, fmt.Errorf("retain failed Host ByRef candidate cleanup: %w", closeErr))
			}
		}
		return err
	}
	s.retired = append(s.retired, s.value)
	s.value = next
	return nil
}

// InvokePublicProcedureWithHostArguments invokes a public standard-module
// procedure from a host adapter. Unlike InvokePublicProcedure, this entry point
// accepts host-owned ByRef locations and applies their updates transactionally.
// Stable ArgumentReferenceIdentity values preserve aliasing between parameters.
func (c *EvaluationContext) InvokePublicProcedureWithHostArguments(moduleName, procedureName string, supplied []HostCallArgument) (runtime.Variant, []HostCallArgument, error) {
	return c.InvokePublicProcedureWithHostArgumentsContext(context.Background(), moduleName, procedureName, supplied)
}

// InvokePublicProcedureWithHostArgumentsContext is the context-aware Host
// ByRef entry point. The caller's context is propagated through Begin, Read,
// Stage and Commit. Rollback uses a cancellation-detached context so a
// canceled invocation can still discard staged writes before Close.
func (c *EvaluationContext) InvokePublicProcedureWithHostArgumentsContext(ctx context.Context, moduleName, procedureName string, supplied []HostCallArgument) (runtime.Variant, []HostCallArgument, error) {
	return c.invokePublicProcedureWithHostArgumentsContext(ctx, "", nil, moduleName, procedureName, supplied)
}

// InvokePublicProcedureWithHostArgumentsOperationContext invokes a Host ByRef
// procedure with a caller-supplied stable operation ID. Every participating
// transaction coordinator must implement HostArgumentOperationCoordinator;
// ordinary coordinators are rejected rather than silently falling back to a
// non-recoverable Begin. Reuse operationID only when retrying the same logical
// invocation with the same arguments and target locations.
func (c *EvaluationContext) InvokePublicProcedureWithHostArgumentsOperationContext(ctx context.Context, operationID, moduleName, procedureName string, supplied []HostCallArgument) (runtime.Variant, []HostCallArgument, error) {
	operationID = strings.TrimSpace(operationID)
	if operationID == "" {
		return runtime.Variant{}, cloneHostCallArguments(supplied), fmt.Errorf("%w: stable operation ID is required", ErrUnsupportedArgument)
	}
	return c.InvokePublicProcedureWithHostArgumentsOperationMetadataContext(ctx, operationID, nil, moduleName, procedureName, supplied)
}

// InvokePublicProcedureWithHostArgumentsOperationMetadataContext binds
// caller-defined canonical request metadata into the stable invocation
// fingerprint. Metadata must be deterministic and should represent semantic
// inputs not already covered by the procedure and Host location identities.
func (c *EvaluationContext) InvokePublicProcedureWithHostArgumentsOperationMetadataContext(ctx context.Context, operationID string, metadata []byte, moduleName, procedureName string, supplied []HostCallArgument) (runtime.Variant, []HostCallArgument, error) {
	operationID = strings.TrimSpace(operationID)
	if operationID == "" {
		return runtime.Variant{}, cloneHostCallArguments(supplied), fmt.Errorf("%w: stable operation ID is required", ErrUnsupportedArgument)
	}
	return c.invokePublicProcedureWithHostArgumentsContext(ctx, operationID, metadata, moduleName, procedureName, supplied)
}

func (c *EvaluationContext) invokePublicProcedureWithHostArgumentsContext(ctx context.Context, operationID string, metadata []byte, moduleName, procedureName string, supplied []HostCallArgument) (result runtime.Variant, updated []HostCallArgument, err error) {
	if ctx == nil { ctx = context.Background() }
	updated = cloneHostCallArguments(supplied)
	if contextErr := ctx.Err(); contextErr != nil {
		return runtime.Variant{}, updated, contextErr
	}
	if c == nil {
		return runtime.Variant{}, updated, ErrUnknownProcedure
	}
	releaseOperation, operationErr := c.beginExternalOperation()
	if operationErr != nil {
		return runtime.Variant{}, updated, operationErr
	}
	defer releaseOperation()
	if !c.hostArgumentInvocationActive.CompareAndSwap(false, true) {
		return runtime.Variant{}, updated, ErrHostArgumentInvocationReentrant
	}
	defer c.hostArgumentInvocationActive.Store(false)
	moduleState := c.modules[normalizeIdentifier(moduleName)]
	if moduleState == nil {
		return runtime.Variant{}, updated, fmt.Errorf("%w: module %s", ErrUnknownProcedure, moduleName)
	}
	if moduleState.options.PrivateModule {
		return runtime.Variant{}, updated, fmt.Errorf("%w: module %s is Option Private Module", ErrMemberNotAccessible, moduleName)
	}
	procedure := moduleState.procedures[normalizeIdentifier(procedureName)]
	if procedure == nil {
		return runtime.Variant{}, updated, fmt.Errorf("%w: %s.%s", ErrUnknownProcedure, moduleName, procedureName)
	}
	access := semantic.EffectiveAccess(moduleState.module.Kind, procedure)
	if access != ast.PublicAccess && access != ast.GlobalAccess {
		return runtime.Variant{}, updated, fmt.Errorf("%w: %s.%s", ErrMemberNotAccessible, moduleName, procedureName)
	}

	// Use the same declaration validator as source-level procedure calls.
	// Host entry points must not accept signatures that the VBA evaluator rejects.
	parameters := procedure.Parameters
	_, paramArrayIndex, signatureErr := validateProcedureParameters(parameters, true)
	if signatureErr != nil {
		return runtime.Variant{}, updated, signatureErr
	}
	inputs := make([]hostArgumentBindingInput, len(supplied))
	for i, input := range supplied {
		inputs[i] = hostArgumentBindingInput{
			Name: input.Name,
			Missing: input.Value.Kind() == runtime.MissingKind,
			HasReference: input.Reference != nil,
		}
	}
	positions, planErr := planHostProcedureArgumentPositions(parameters, inputs, paramArrayIndex, procedure.Name)
	if planErr != nil {
		return runtime.Variant{}, updated, planErr
	}

	// Missing is the explicit representation of an omitted Optional argument.
	// It cannot simultaneously describe a Host-owned storage location: silently
	// ignoring that reference would hide an adapter contract error.
	for inputIndex, parameterIndex := range positions {
		input := supplied[inputIndex]
		if parameterIndex >= 0 && input.Value.Kind() == runtime.MissingKind {
			if input.Reference != nil {
				return runtime.Variant{}, updated, fmt.Errorf("%w: omitted Optional parameter %s cannot carry a Host reference", ErrUnsupportedArgument, parameters[parameterIndex].Name)
			}
			continue
		}
		// Host references model caller-owned storage for ByRef parameters only.
		// Accepting one for ByVal or a ParamArray element would invoke an adapter
		// read callback even though VBA receives a value, not that storage cell.
		if input.Reference != nil && (parameterIndex < 0 || parameters[parameterIndex].Passing != ast.ByRef) {
			name := "ParamArray element"
			if parameterIndex >= 0 {
				name = "ByVal parameter " + parameters[parameterIndex].Name
			}
			return runtime.Variant{}, updated, fmt.Errorf("%w: %s cannot carry a Host reference", ErrUnsupportedArgument, name)
		}
	}

	// Reject typed-nil references before invoking identity or optional
	// capability methods. A typed-nil interface is not equal to nil in Go.
	for inputIndex, parameterIndex := range positions {
		if parameterIndex < 0 || parameters[parameterIndex].Passing != ast.ByRef ||
			supplied[inputIndex].Value.Kind() == runtime.MissingKind {
			continue
		}
		if isNilHostArgumentReference(supplied[inputIndex].Reference) {
			return runtime.Variant{}, updated, fmt.Errorf("%w: ByRef parameter %s has a nil Host reference", ErrUnsupportedArgument, parameters[parameterIndex].Name)
		}
	}

	// Snapshot Host storage identities as a distinct preflight phase. All
	// later phases consume this immutable result and never re-sample callbacks.
	argumentIdentity, arrayStorageIdentity, locationRegistry, identityErr := snapshotHostArgumentLocations(parameters, supplied, positions)
	if identityErr != nil {
		return runtime.Variant{}, updated, identityErr
	}
	if aliasShapeErr := validateHostArgumentAliasShapes(parameters, positions, argumentIdentity); aliasShapeErr != nil {
		return runtime.Variant{}, updated, aliasShapeErr
	}
	transactionDescriptors, transactionDescriptorErr := snapshotHostArgumentTransactions(parameters, supplied, positions, argumentIdentity)
	if transactionDescriptorErr != nil {
		return runtime.Variant{}, updated, transactionDescriptorErr
	}

	// Legacy Host leases protect the read/execute/write-back interval only
	// when the invocation does not use a coordinator transaction. A transaction
	// coordinator owns the isolation boundary for its complete declared location
	// set; acquiring independent per-location leases as well can double-lock the
	// same storage and deadlock when Begin obtains those locks internally.
	leaseRequests := make([]hostArgumentLeaseRequest, 0, len(supplied))
	if len(transactionDescriptors) == 0 {
		for inputIndex, parameterIndex := range positions {
			if parameterIndex < 0 || parameters[parameterIndex].Passing != ast.ByRef ||
				supplied[inputIndex].Reference == nil || supplied[inputIndex].Value.Kind() == runtime.MissingKind {
				continue
			}
			reference := supplied[inputIndex].Reference
			location := locationRegistry.forInput(inputIndex)
			leaseRequests = append(leaseRequests, hostArgumentLeaseRequest{key: location.key, reference: reference})
		}
	}
	releaseLeases, leaseErr := acquireHostArgumentLeasesForContext(c, leaseRequests)
	if leaseErr != nil {
		return runtime.Variant{}, updated, leaseErr
	}
	stages := make([]*hostProcedureStage, 0)
	// Transaction Read/ReadArray return owned snapshots. Track them as soon
	// as the callback succeeds so validation failures before stage creation
	// cannot strand native leases. Successful stages also register the same
	// values; their shared close states make this final safety net idempotent.
	transactionReadSnapshots := make([]runtime.Variant, 0)
	hostWritesCommitted := false
	defer func() {
		recovered := recover()
		var stageCleanupErr error
		for _, stage := range stages {
			stageCleanupErr = errors.Join(stageCleanupErr, stage.closeOwned(c))
		}
		var readSnapshotCleanupErr error
		for i := len(transactionReadSnapshots) - 1; i >= 0; i-- {
			readSnapshotCleanupErr = errors.Join(readSnapshotCleanupErr, safeCloseHostStageValue(transactionReadSnapshots[i]))
		}
		if readSnapshotCleanupErr != nil {
			snapshots := append([]runtime.Variant(nil), transactionReadSnapshots...)
			c.retainPendingHostLeaseCleanup(func() error {
				var retryErr error
				for i := len(snapshots) - 1; i >= 0; i-- {
					retryErr = errors.Join(retryErr, safeCloseHostStageValue(snapshots[i]))
				}
				return retryErr
			})
		}
		stageCleanupErr = errors.Join(stageCleanupErr, readSnapshotCleanupErr)
		releaseErr := releaseLeases()
		cleanupErr := errors.Join(stageCleanupErr, releaseErr)
		if releaseErr != nil {
			c.retainPendingHostLeaseCleanup(releaseLeases)
		}
		if recovered != nil {
			if cleanupErr != nil {
				panic(&HostArgumentInvocationPanicError{
					Value: recovered,
					CleanupError: errors.Join(
						wrapHostArgumentCleanupError(stageCleanupErr, hostWritesCommitted),
						wrapHostArgumentLeaseReleaseError(releaseErr, hostWritesCommitted),
					),
				})
			}
			panic(recovered)
		}
		err = errors.Join(err,
			wrapHostArgumentCleanupError(stageCleanupErr, hostWritesCommitted),
			wrapHostArgumentLeaseReleaseError(releaseErr, hostWritesCommitted),
		)
	}()

	previousModule := c.currentModule
	c.currentModule = moduleState
	defer func() { c.currentModule = previousModule }()

	// Validate every array declaration contract before the first Host read.
	// The helper samples shared storage metadata once and checks every aliased
	// parameter declaration without touching Host-owned array values.
	arrayRequests := make([]hostArrayMetadataRequest, 0, len(supplied))
	for inputIndex, parameterIndex := range positions {
		if parameterIndex < 0 {
			continue
		}
		parameter, input := parameters[parameterIndex], supplied[inputIndex]
		if parameter.Passing != ast.ByRef || input.Value.Kind() == runtime.MissingKind ||
			(!parameter.IsArray && len(parameter.Dimensions) == 0) {
			continue
		}
		arrayReference, ok := input.Reference.(runtime.ArrayArgumentReference)
		if !ok || arrayReference == nil {
			return runtime.Variant{}, updated, fmt.Errorf("%w: Host ByRef array parameter %s requires ArrayArgumentReference metadata", ErrUnsupportedArgument, parameter.Name)
		}
		arrayRequests = append(arrayRequests, hostArrayMetadataRequest{
			inputIndex: inputIndex,
			parameter: parameter,
			reference: arrayReference,
		})
	}
	arrayMetadata, _, metadataErr := c.snapshotHostArrayArgumentMetadata(arrayRequests, argumentIdentity, arrayStorageIdentity)
	if metadataErr != nil {
		return runtime.Variant{}, updated, metadataErr
	}

	// Reject incompatible aliases before the first Host read. Array aliases
	// must agree on their storage contract too: the same Host location cannot
	// simultaneously describe different bounds or element declarations.
	aliasType := make(map[string]string)
	aliasName := make(map[string]string)
	aliasIsArray := make(map[string]bool)
	aliasArrayMetadata := make(map[string]runtime.ArrayArgumentMetadata)
	for inputIndex, parameterIndex := range positions {
		if parameterIndex < 0 {
			continue
		}
		parameter := parameters[parameterIndex]
		input := supplied[inputIndex]
		if parameter.Passing != ast.ByRef || input.Reference == nil || input.Value.Kind() == runtime.MissingKind {
			continue
		}
		identity := argumentIdentity[inputIndex]
		if identity == "" {
			continue
		}
		_, isArrayParameter := arrayMetadata[inputIndex]
		if previous, exists := aliasIsArray[identity]; exists && previous != isArrayParameter {
			return runtime.Variant{}, updated, fmt.Errorf("%w: aliased ByRef arguments %s and %s mix scalar and array declarations", ErrUnsupportedArgument, aliasName[identity], parameter.Name)
		}
		aliasIsArray[identity] = isArrayParameter
		if metadata, isArray := arrayMetadata[inputIndex]; isArray {
			if previous, exists := aliasArrayMetadata[identity]; exists && !equalHostArrayMetadata(previous, metadata) {
				return runtime.Variant{}, updated, fmt.Errorf("%w: aliased ByRef array arguments %s and %s have incompatible Host storage metadata", ErrUnsupportedArgument, aliasName[identity], parameter.Name)
			}
			aliasArrayMetadata[identity] = metadata
		}
		typeKey := hostByRefParameterTypeKey(c, parameter)
		if previous, exists := aliasType[identity]; exists && previous != typeKey {
			return runtime.Variant{}, updated, fmt.Errorf("%w: aliased ByRef arguments %s and %s have incompatible declarations (%s versus %s); Host storage type is not declared", ErrUnsupportedArgument, aliasName[identity], parameter.Name, previous, typeKey)
		}
		aliasType[identity] = typeKey
		if aliasName[identity] == "" {
			aliasName[identity] = parameter.Name
		}
	}

	var operation *runtime.HostArgumentTransactionOperation
	if operationID != "" {
		operation = &runtime.HostArgumentTransactionOperation{
			OperationID: operationID,
			OperationKind: "vba-procedure-call",
			ModuleName: strings.ToLower(strings.TrimSpace(moduleName)),
			ProcedureName: strings.ToLower(strings.TrimSpace(procedureName)),
			Metadata: append([]byte(nil), metadata...),
		}
	}
	transactionScope, transactionBeginErr := beginHostArgumentTransaction(c, ctx, transactionDescriptors, operation)
	if transactionBeginErr != nil {
		return runtime.Variant{}, updated, transactionBeginErr
	}
	if transactionScope != nil {
		defer func() {
			err = transactionScope.finish(err)
			if cleanup := transactionScope.retryCloseAfterFailure(); cleanup != nil {
				if retainErr := c.RetainHostArgumentTransactionCleanup(cleanup); retainErr != nil {
					err = errors.Join(err, fmt.Errorf("retain failed Host transaction Close: %w", retainErr))
				} else {
				}
			}
		}()
	}

	stageByKey := make(map[string]*hostProcedureStage)
	projectArguments := make([]ProjectProcedureArgument, 0, len(supplied))
	inputStage := make(map[int]*hostProcedureStage)

	for inputIndex, input := range supplied {
		parameterIndex := positions[inputIndex]
		if parameterIndex < 0 {
			// ParamArray elements are value inputs. Host references are rejected
			// during argument preflight, so no adapter Read callback belongs here.
			projectArguments = append(projectArguments, ProjectProcedureArgument{Value: input.Value.Clone(), Missing: input.Value.Kind() == runtime.MissingKind})
			continue
		}
		parameter := parameters[parameterIndex]
		if input.Value.Kind() == runtime.MissingKind {
			projectArguments = append(projectArguments, ProjectProcedureArgument{Name: input.Name, Missing: true})
			continue
		}
		if parameter.Passing != ast.ByRef {
			// Host ByVal is represented by Value, never Reference. Preflight
			// rejects reference-bearing ByVal inputs before this staging loop.
			projectArguments = append(projectArguments, ProjectProcedureArgument{Name: input.Name, Value: input.Value.Clone()})
			continue
		}
		if input.Reference == nil {
			return runtime.Variant{}, updated, fmt.Errorf("%w: ByRef parameter %s requires a Host reference", ErrUnsupportedArgument, parameter.Name)
		}
		location := locationRegistry.forInput(inputIndex)
		key := location.key
		stage := stageByKey[key]
		if stage == nil {
			var value runtime.Variant
			var version string
			var versioned runtime.VersionedArgumentReference
			var transactionalMetadata runtime.ArrayArgumentMetadata
			var readErr error
			if metadata, isArray := arrayMetadata[inputIndex]; isArray {
				if transactionScope != nil {
					value, transactionalMetadata, readErr = transactionScope.readArray(inputIndex)
					if readErr == nil {
						transactionReadSnapshots = append(transactionReadSnapshots, value, transactionalMetadata.ElementDefault)
					}
					if readErr != nil {
						return runtime.Variant{}, updated, fmt.Errorf("snapshot transactional ByRef array argument %s: %w", parameter.Name, readErr)
					}
					if metadataErr := transactionalMetadata.Validate(); metadataErr != nil {
						return runtime.Variant{}, updated, fmt.Errorf("%w: invalid transactional Host array metadata for %s: %v", ErrUnsupportedArgument, parameter.Name, metadataErr)
					}
					if !equalHostArrayMetadata(metadata, transactionalMetadata) {
						return runtime.Variant{}, updated, fmt.Errorf("%w: transactional Host array %s metadata changed after declaration preflight", ErrUnsupportedArgument, parameter.Name)
					}
					if metadataErr := c.validateHostArrayArgumentMetadata(parameter, transactionalMetadata); metadataErr != nil {
						return runtime.Variant{}, updated, metadataErr
					}
					if snapshotErr := validateHostArrayReadSnapshot(parameter, value, transactionalMetadata); snapshotErr != nil {
						return runtime.Variant{}, updated, snapshotErr
					}
					metadataDefault := transactionalMetadata.ElementDefault
					stage = &hostProcedureStage{
						reference: input.Reference,
						inputIndex: inputIndex, arrayMetadata: transactionalMetadata.Clone(),
						originalArrayMetadata: transactionalMetadata.Clone(), transactionalArray: true,
						sourceMetadataDefault: &metadataDefault,
					}
				} else {
					// Array versioning is negotiated only across wrappers for the
					// same non-empty Host ByRef identity. All declarations were
					// preflighted above; now obtain value + metadata + token from
					// one atomic Host snapshot before entering VBA.
					var candidate runtime.VersionedArrayArgumentReference
					identity := argumentIdentity[inputIndex]
					if identity != "" {
						for aliasIndex := 0; aliasIndex < len(supplied); aliasIndex++ {
							aliasIdentity := argumentIdentity[aliasIndex]
							if aliasIdentity != identity || supplied[aliasIndex].Reference == nil {
								continue
							}
							arrayCandidate, ok := supplied[aliasIndex].Reference.(runtime.VersionedArrayArgumentReference)
							if !ok {
								continue
							}
							candidate = arrayCandidate
							break
						}
					}
					if candidate != nil && identity != "" {
						// A lease and a versioned array view may be supplied by
						// different alias wrappers. Matching ByRef identity alone
						// is insufficient: both capabilities must identify the
						// same concrete Host transaction domain.
						var leaseProvider runtime.ArgumentReferenceLease
						for _, request := range leaseRequests {
							if request.key != "identity:"+identity {
								continue
							}
							if provider, ok := request.reference.(runtime.ArgumentReferenceLease); ok && provider != nil {
								leaseProvider = provider
								break
							}
						}
						if leaseProvider != nil {
							matches, identityErr := hostArgumentTransactionIdentitiesMatch(leaseProvider, candidate)
							if identityErr != nil {
								return runtime.Variant{}, updated, fmt.Errorf("validate Host lease/versioned array transaction identity for %q: %w", identity, identityErr)
							}
							if !matches {
								return runtime.Variant{}, updated, fmt.Errorf("%w: Host lease and versioned array provider for ByRef identity %q must expose the same non-empty transaction identity", ErrUnsupportedArgument, identity)
							}
						}
					}
					arrayMetadata := metadata.Clone()
					var arrayVersion string
					var readErr error
					if candidate != nil {
						value, arrayMetadata, arrayVersion, readErr = candidate.ReadArrayWithMetadataAndVersion()
						if readErr != nil {
							return runtime.Variant{}, updated, fmt.Errorf("snapshot versioned ByRef array argument %s: %w", parameter.Name, readErr)
						}
						if arrayVersion == "" {
							return runtime.Variant{}, updated, fmt.Errorf("%w: Host ByRef array argument %s returned an empty version token", runtime.ErrHostArrayVersionTokenInvalid, parameter.Name)
						}
						arrayMetadata = arrayMetadata.Clone()
						if err := arrayMetadata.Validate(); err != nil {
							return runtime.Variant{}, updated, fmt.Errorf("%w: invalid versioned Host array metadata for %s: %v", ErrUnsupportedArgument, parameter.Name, err)
						}
						if !equalHostArrayMetadata(metadata, arrayMetadata) {
							return runtime.Variant{}, updated, fmt.Errorf("%w: versioned Host array %s metadata changed after declaration preflight", ErrUnsupportedArgument, parameter.Name)
						}
						if err := c.validateHostArrayArgumentMetadata(parameter, arrayMetadata); err != nil {
							return runtime.Variant{}, updated, err
						}
					} else {
						value, readErr = input.Reference.Read()
						if readErr != nil {
							return runtime.Variant{}, updated, fmt.Errorf("snapshot ByRef array argument %s: %w", parameter.Name, readErr)
						}
					}
					if err := validateHostArrayReadSnapshot(parameter, value, arrayMetadata); err != nil {
						return runtime.Variant{}, updated, err
					}
					stageReference := input.Reference
					if candidate != nil {
						stageReference = candidate
					}
					stage = &hostProcedureStage{
						reference: stageReference,
						inputIndex: inputIndex, arrayVersioned: candidate, arrayVersion: arrayVersion,
						arrayMetadata: arrayMetadata.Clone(), originalArrayMetadata: arrayMetadata.Clone(),
					}
		
				}
			} else {
				if transactionScope != nil {
					var readErr error
					value, readErr = transactionScope.read(inputIndex)
					if readErr == nil {
						transactionReadSnapshots = append(transactionReadSnapshots, value)
					}
					if readErr != nil {
						return runtime.Variant{}, updated, fmt.Errorf("snapshot transactional ByRef argument %s: %w", parameter.Name, readErr)
					}
					stage = &hostProcedureStage{reference: input.Reference, inputIndex: inputIndex}
				} else {
				candidate, hasVersionedReference := input.Reference.(runtime.VersionedArgumentReference)
				identity := argumentIdentity[inputIndex]
				if !hasVersionedReference && identity != "" {
					for aliasIndex := 0; aliasIndex < len(supplied); aliasIndex++ {
						aliasIdentity := argumentIdentity[aliasIndex]
						if aliasIdentity != identity || supplied[aliasIndex].Reference == nil {
							continue
						}
						if aliasCandidate, ok := supplied[aliasIndex].Reference.(runtime.VersionedArgumentReference); ok {
							if argumentIdentity[aliasIndex] == identity {
								candidate, hasVersionedReference = aliasCandidate, true
								break
							}
						}
					}
				}
				if hasVersionedReference && identity != "" {
					// Scalar and array versioned views obey the same transaction
					// boundary: a lease supplied by another alias wrapper must
					// protect the exact storage/version domain used by CAS.
					var leaseProvider runtime.ArgumentReferenceLease
					for _, request := range leaseRequests {
						if request.key != "identity:"+identity {
							continue
						}
						if provider, ok := request.reference.(runtime.ArgumentReferenceLease); ok && provider != nil {
							leaseProvider = provider
							break
						}
					}
					if leaseProvider != nil {
						matches, identityErr := hostArgumentTransactionIdentitiesMatch(leaseProvider, candidate)
						if identityErr != nil {
							return runtime.Variant{}, updated, fmt.Errorf("validate Host lease/versioned scalar transaction identity for %q: %w", identity, identityErr)
						}
						if !matches {
							return runtime.Variant{}, updated, fmt.Errorf("%w: Host lease and versioned scalar provider for ByRef identity %q must expose the same non-empty transaction identity", ErrUnsupportedArgument, identity)
						}
					}
				}
				if hasVersionedReference {
					versioned = candidate
					var readErr error
					value, version, readErr = versioned.ReadWithVersion()
					if readErr != nil {
						return runtime.Variant{}, updated, fmt.Errorf("snapshot versioned ByRef argument %s: %w", parameter.Name, readErr)
					}
					if version == "" {
						return runtime.Variant{}, updated, fmt.Errorf("%w: Host ByRef argument %s returned an empty version token", runtime.ErrHostArgumentVersionTokenInvalid, parameter.Name)
					}
				} else {
					var readErr error
					value, readErr = input.Reference.Read()
					if readErr != nil {
						return runtime.Variant{}, updated, fmt.Errorf("snapshot ByRef argument %s: %w", parameter.Name, readErr)
					}
				}
					stage = &hostProcedureStage{reference: input.Reference, inputIndex: inputIndex, versioned: versioned, version: version}
				}
			}
			if initErr := stage.initializeOwned(c, value); initErr != nil {
				return runtime.Variant{}, updated, fmt.Errorf("initialize Host ByRef argument %s ownership: %w", parameter.Name, initErr)
			}
			stageByKey[key] = stage
			stages = append(stages, stage)
		}
		var cell *variable
		var err error
		if metadata, isArray := arrayMetadata[inputIndex]; isArray {
			cell, err = c.newHostProcedureArrayReferenceCell(parameter, stage.value, metadata)
		} else {
			cell, err = c.newHostProcedureReferenceCell(parameter, stage.value)
		}
		if err != nil {
			return runtime.Variant{}, updated, err
		}
		cell.proxyContext = c
		stage.cells = append(stage.cells, cell)
		cell.readValue = func() (runtime.Variant, error) { return stage.snapshot(), nil }
		cell.writeValue = func(value runtime.Variant, _ ast.AssignmentKind) error {
			return stage.assignAndPublish(cell, value)
		}
		ref := &VariableReference{owner: c, cell: cell}
		projectArguments = append(projectArguments, ProjectProcedureArgument{Name: input.Name, Reference: ref})
		inputStage[inputIndex] = stage
	}

	result, err = c.InvokePublicProcedure(moduleName, procedureName, projectArguments)
	if err != nil {
		return result, updated, err
	}
	if transactionScope != nil {
		for _, stage := range stages {
			stagedValue := stage.snapshot()
			var stageErr error
			if stage.transactionalArray {
				metadata := stage.arrayMetadata.Clone()
				bounds, boundsErr := stagedValue.ArrayBounds()
				if boundsErr != nil {
					stageErr = fmt.Errorf("inspect transactional Host array bounds: %w", boundsErr)
				} else {
					metadata.Bounds = append([]runtime.ArrayBound(nil), bounds...)
					parameter := parameters[positions[stage.inputIndex]]
					if metadataErr := metadata.Validate(); metadataErr != nil {
						stageErr = fmt.Errorf("validate staged transactional Host array metadata: %w", metadataErr)
					} else if metadataErr := c.validateHostArrayArgumentMetadata(parameter, metadata); metadataErr != nil {
						stageErr = metadataErr
					} else {
						stageErr = transactionScope.stageArray(stage.inputIndex, stagedValue, metadata)
					}
				}
			} else {
				stageErr = transactionScope.stage(stage.inputIndex, stagedValue)
			}
			if stageErr != nil {
				return result, updated, fmt.Errorf("stage transactional Host ByRef argument %d: %w", stage.inputIndex+1, stageErr)
			}
		}
		if commitErr := transactionScope.commit(); commitErr != nil {
			return result, updated, fmt.Errorf("commit Host ByRef transaction: %w", commitErr)
		}
	} else {
	for i, stage := range stages {
		stagedValue := stage.snapshot()
		var writeErr error
		if stage.arrayVersioned != nil {
			metadata := stage.arrayMetadata.Clone()
			bounds, boundsErr := stagedValue.ArrayBounds()
			if boundsErr != nil {
				writeErr = fmt.Errorf("inspect staged Host array bounds: %w", boundsErr)
			} else {
				metadata.Bounds = append([]runtime.ArrayBound(nil), bounds...)
				if metadataErr := metadata.Validate(); metadataErr != nil {
					writeErr = fmt.Errorf("validate staged Host array metadata: %w", metadataErr)
				} else {
					var nextVersion string
					writeErr = callHostAdapterWrite("CompareAndWriteArray", func() error {
						var err error
						nextVersion, err = stage.arrayVersioned.CompareAndWriteArray(stage.arrayVersion, stagedValue.Clone(), metadata.Clone())
						return err
					})
					if writeErr == nil && nextVersion == "" {
						writeErr = fmt.Errorf("%w: Host ByRef array argument %d returned an empty post-write version token", runtime.ErrHostArrayVersionTokenInvalid, stage.inputIndex+1)
					}
					if writeErr == nil {
						stage.arrayVersion = nextVersion
						stage.arrayMetadata = metadata.Clone()
					}
				}
			}
		} else if stage.versioned != nil {
			var nextVersion string
			writeErr = callHostAdapterWrite("CompareAndWrite", func() error {
				var err error
				nextVersion, err = stage.versioned.CompareAndWrite(stage.version, stagedValue.Clone())
				return err
			})
			if writeErr == nil && nextVersion == "" {
				writeErr = fmt.Errorf("%w: Host ByRef argument %d returned an empty post-write version token", runtime.ErrHostArgumentVersionTokenInvalid, stage.inputIndex+1)
			}
			if writeErr == nil { stage.version = nextVersion }
		} else {
			writeErr = callHostAdapterWrite("Write", func() error {
				return stage.reference.Write(stagedValue.Clone())
			})
		}
		if writeErr != nil {
			writeFailure := &HostArgumentWriteError{InputIndex: stage.inputIndex + 1, Cause: writeErr}
			// A failed compare-and-write is guaranteed not to mutate the
			// conflicting location. Legacy Write may have partially mutated it,
			// so preserve the historical best-effort rollback of that location.
			lastRollback := i
			if stage.versioned != nil || stage.arrayVersioned != nil {
				lastRollback--
				// A successful conditional write with an empty returned token,
				// or a panic with an unknown mutation outcome, cannot be safely
				// compensated using the stale pre-write token.
				invalidToken := runtime.ErrHostArgumentVersionTokenInvalid
				if stage.arrayVersioned != nil {
					invalidToken = runtime.ErrHostArrayVersionTokenInvalid
				}
				var adapterPanic *HostArgumentAdapterPanicError
				if errors.Is(writeErr, invalidToken) || errors.As(writeErr, &adapterPanic) {
					writeFailure.RollbackErrors = append(writeFailure.RollbackErrors, HostArgumentRollbackError{
						InputIndex: stage.inputIndex + 1,
						Err: fmt.Errorf("cannot safely compensate a versioned write with an unknown commit outcome: %w", writeErr),
					})
				}
			}
			for j := lastRollback; j >= 0; j-- {
				previous := stages[j]
				var restoreErr error
				if previous.arrayVersioned != nil {
					var nextVersion string
					restoreErr = callHostAdapterWrite("CompareAndWriteArray rollback", func() error {
						var err error
						nextVersion, err = previous.arrayVersioned.CompareAndWriteArray(previous.arrayVersion, previous.original.Clone(), previous.originalArrayMetadata.Clone())
						return err
					})
					if restoreErr == nil && nextVersion == "" {
						restoreErr = fmt.Errorf("%w: Host ByRef array rollback returned an empty version token", runtime.ErrHostArrayVersionTokenInvalid)
					}
					if restoreErr == nil {
						previous.arrayVersion = nextVersion
						previous.arrayMetadata = previous.originalArrayMetadata.Clone()
					}
				} else if previous.versioned != nil {
					var nextVersion string
					restoreErr = callHostAdapterWrite("CompareAndWrite rollback", func() error {
						var err error
						nextVersion, err = previous.versioned.CompareAndWrite(previous.version, previous.original.Clone())
						return err
					})
					if restoreErr == nil && nextVersion == "" {
						restoreErr = fmt.Errorf("%w: Host ByRef rollback returned an empty version token", runtime.ErrHostArgumentVersionTokenInvalid)
					}
					if restoreErr == nil { previous.version = nextVersion }
				} else {
					restoreErr = callHostAdapterWrite("Write rollback", func() error {
						return previous.reference.Write(previous.original.Clone())
					})
				}
				if restoreErr != nil {
					writeFailure.RollbackErrors = append(writeFailure.RollbackErrors, HostArgumentRollbackError{InputIndex: previous.inputIndex + 1, Err: restoreErr})
				}
			}
			return result, updated, writeFailure
		}
	}
	}
	hostWritesCommitted = true
	for inputIndex, stage := range inputStage {
		updated[inputIndex].Value = stage.snapshot()
	}
	return result, updated, nil
}

func (c *EvaluationContext) newHostProcedureReferenceCell(parameter *ast.Parameter, value runtime.Variant) (*variable, error) {
	cell := &variable{name: parameter.Name, value: value.Clone()}
	if parameter.Type == nil {
		cell.declaredVariant = true
		return cell, nil
	}
	_, kind, typed, err := c.variableDefaultForType(parameter.Type, make(map[string]bool))
	if err != nil {
		return nil, err
	}
	if typed {
		cell.declaredKind = kind
		cell.hasDeclaredKind = true
	}
	if isVariantParameter(parameter) {
		cell.declaredVariant = true
	}
	if objectType := c.declaredObjectType(parameter.Type); objectType != "" {
		cell.declaredObjectType = objectType
		cell.declaredObjectIdentity = c.declaredObjectIdentity(parameter.Type)
	}
	if enumType, enumIdentity := c.declaredEnumType(parameter.Type); enumType != "" {
		cell.declaredEnumType = enumType
		cell.declaredEnumIdentity = enumIdentity
	}
	if udtType := c.declaredUDTType(parameter.Type); udtType != "" {
		cell.declaredUDTType = udtType
		cell.declaredUDTIdentity = c.userTypeIdentity(udtType)
		if identity, identityErr := value.UserDefinedTypeIdentity(); identityErr == nil && identity == "" {
			cell.allowIdentitylessUDT = c.acceptsIdentitylessHostUDT(udtType, cell.declaredUDTIdentity)
		}
	}
	if length, fixed, lengthErr := fixedStringLength(parameter.Type); lengthErr != nil {
		return nil, lengthErr
	} else if fixed {
		cell.fixedStringLength = length
	}
	return cell, nil
}

// equalHostArrayElementDeclaration compares the declaration carried by an
// array's element default, not merely its Variant subtype. Enum and UDT names
// remain part of the contract alongside their project-scoped identities.
// validateHostArrayReadSnapshot verifies that the value read from Host storage
// matches the metadata sampled during declaration preflight. Keep this check
// before procedure invocation so a stale or dishonest adapter snapshot cannot
// enter the VBA call frame or be written back later.
func validateHostArrayReadSnapshot(parameter *ast.Parameter, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) error {
	name := "<unknown>"
	if parameter != nil && parameter.Name != "" {
		name = parameter.Name
	}
	if err := metadata.ValidateValue(value); err != nil {
		return fmt.Errorf("%w: Host array %s snapshot does not match declaration metadata: %v", ErrUnsupportedArgument, name, err)
	}
	return nil
}

func equalHostArrayElementDeclaration(expected, actual runtime.Variant) bool {
	return runtime.EqualUDTDeclarationShape(expected, actual)
}
func equalHostArrayBounds(left, right []runtime.ArrayBound) bool {
	if len(left) != len(right) { return false }
	for i := range left { if left[i] != right[i] { return false } }
	return true
}

func (c *EvaluationContext) newHostProcedureArrayReferenceCell(parameter *ast.Parameter, value runtime.Variant, metadata runtime.ArrayArgumentMetadata) (*variable, error) {
if value.Kind() != runtime.ArrayKind { return nil, fmt.Errorf("%w: Host array parameter %s requires an array value", ErrUnsupportedArgument, parameter.Name) }
	cell := &variable{name: parameter.Name, value: value.Clone(), arrayDeclared: true, arrayFixed: metadata.Fixed, arrayElementDefault: metadata.ElementDefault.Clone()}
	if parameter.Type != nil && !isVariantParameter(parameter) {
		if objectType := c.declaredObjectType(parameter.Type); objectType != "" {
			cell.arrayElementObjectType = objectType
			cell.arrayElementObjectIdentity = c.declaredObjectIdentity(parameter.Type)
		}
		if enumType, enumIdentity := c.declaredEnumType(parameter.Type); enumType != "" {
			cell.declaredEnumType = enumType
			cell.declaredEnumIdentity = enumIdentity
		}
		if length, fixed, err := fixedStringLength(parameter.Type); err != nil { return nil, err } else if fixed { cell.arrayElementFixedStringLength = length }
	}
	return cell, nil
}

func equalHostArrayMetadata(left, right runtime.ArrayArgumentMetadata) bool {
	if left.Fixed != right.Fixed ||
		left.ElementDefault.Kind() != right.ElementDefault.Kind() ||
		left.ElementTypeIdentity != right.ElementTypeIdentity ||
		normalizeIdentifier(left.ObjectTypeName) != normalizeIdentifier(right.ObjectTypeName) ||
		left.ObjectTypeIdentity != right.ObjectTypeIdentity ||
		!equalHostArrayBounds(left.Bounds, right.Bounds) {
		return false
	}
	if left.ElementDefault.Kind() == runtime.UserDefinedKind {
		leftName, leftNameErr := left.ElementDefault.UserDefinedTypeName()
		rightName, rightNameErr := right.ElementDefault.UserDefinedTypeName()
		leftIdentity, leftIdentityErr := left.ElementDefault.UserDefinedTypeIdentity()
		rightIdentity, rightIdentityErr := right.ElementDefault.UserDefinedTypeIdentity()
		return leftNameErr == nil && rightNameErr == nil && normalizeIdentifier(leftName) == normalizeIdentifier(rightName) &&
			leftIdentityErr == nil && rightIdentityErr == nil && leftIdentity == rightIdentity
	}
	leftEnumName, leftEnumIdentity, leftIsEnum := left.ElementDefault.EnumType()
	rightEnumName, rightEnumIdentity, rightIsEnum := right.ElementDefault.EnumType()
	if leftIsEnum || rightIsEnum {
		if !leftIsEnum || !rightIsEnum ||
			normalizeIdentifier(leftEnumName) != normalizeIdentifier(rightEnumName) ||
			leftEnumIdentity != rightEnumIdentity {
			return false
		}
		// Enum values carry both declaration identity and an underlying
		// numeric value. Matching the declaration alone is not a complete
		// comparison of the array's element default.
		equal, err := left.ElementDefault.Equal(right.ElementDefault)
		return err == nil && equal
	}
	// Variant subtype equality is insufficient for scalar defaults: Long(0)
	// and Long(1), for example, have the same Kind but different contracts.
	// Object defaults are interface sentinels whose concrete declaration is
	// carried by ObjectTypeName/ObjectTypeIdentity, so they are not compared
	// by value (matching ValidateValue).
	if left.ElementDefault.Kind() == runtime.ObjectKind {
		return true
	}
	equal, err := left.ElementDefault.Equal(right.ElementDefault)
	return err == nil && equal
}

// snapshotHostArgumentLocations resolves each participating ByRef location
// exactly once. The returned identity map and registry are invocation-local;
// callers must not invoke adapter identity callbacks again during this call.
func snapshotHostArgumentLocations(parameters []*ast.Parameter, supplied []HostCallArgument, positions []int) (map[int]string, map[int]string, *hostArgumentLocationRegistry, error) {
	identities := make(map[int]string, len(supplied))
	arrayStorageIdentities := make(map[int]string, len(supplied))
	registry := newHostArgumentLocationRegistry(len(supplied))
	for inputIndex, parameterIndex := range positions {
		if parameterIndex < 0 || parameterIndex >= len(parameters) ||
			parameters[parameterIndex] == nil || parameters[parameterIndex].Passing != ast.ByRef ||
			inputIndex >= len(supplied) ||
			supplied[inputIndex].Value.Kind() == runtime.MissingKind {
			continue
		}
		if isNilHostArgumentReference(supplied[inputIndex].Reference) {
			return nil, nil, nil, fmt.Errorf("%w: ByRef parameter %s has a nil Host reference", ErrUnsupportedArgument, parameters[parameterIndex].Name)
		}
		reference := supplied[inputIndex].Reference
		identity, err := sampleHostArgumentIdentity(reference)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("sample Host ByRef identity for argument %d: %w", inputIndex+1, err)
		}
		identities[inputIndex] = identity
		registry.register(inputIndex, identity, reference)

		parameter := parameters[parameterIndex]
		if parameter.IsArray || len(parameter.Dimensions) > 0 {
			if arrayReference, ok := reference.(runtime.ArrayArgumentReferenceIdentity); ok && arrayReference != nil {
				arrayIdentity, identityErr := sampleHostArrayStorageIdentity(arrayReference)
				if identityErr != nil {
					return nil, nil, nil, fmt.Errorf("sample Host array storage identity for %s: %w", parameter.Name, identityErr)
				}
				if arrayIdentity == "" || identity == "" || arrayIdentity != identity {
					return nil, nil, nil, fmt.Errorf("%w: Host array storage identity for %s must be non-empty and match its ByRef storage identity", ErrUnsupportedArgument, parameter.Name)
				}
				arrayStorageIdentities[inputIndex] = arrayIdentity
			}
		}
	}
	return identities, arrayStorageIdentities, registry, nil
}
