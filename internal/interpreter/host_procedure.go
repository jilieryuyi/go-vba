package interpreter

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"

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
	return fmt.Sprintf("Host ByRef %s callback panicked: %v", e.Capability, e.Value)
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
	defer func() {
		if recovered := recover(); recovered != nil {
			err = &HostArgumentCapabilityPanicError{Capability: "identity", Value: recovered}
		}
	}()
	return identified.ArgumentReferenceIdentity(), nil
}

func sampleHostArgumentTransactionIdentity(reference runtime.ArgumentReference) (identity string, err error) {
	identified, ok := reference.(runtime.HostArgumentTransactionIdentity)
	if !ok {
		return "", fmt.Errorf("%w: Host transaction identity capability is missing", ErrUnsupportedArgument)
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = &HostArgumentCapabilityPanicError{Capability: "transaction identity", Value: recovered}
		}
	}()
	return identified.HostArgumentTransactionIdentity(), nil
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
	return fmt.Sprintf("Host adapter panicked during %s: %v", e.Operation, e.Value)
}

func (e *HostArgumentAdapterPanicError) Unwrap() error {
	if e == nil {
		return nil
	}
	cause, _ := e.Value.(error)
	return cause
}

func callHostAdapterWrite(operation string, call func() error) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = &HostArgumentAdapterPanicError{Operation: operation, Value: recovered}
		}
	}()
	return call()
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
	message := fmt.Sprintf("Host ByRef invocation panicked: %v", e.Value)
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


// hostArgumentTransactionPlan is the invocation-local, complete transaction
// location set. It is created before any Host value read.
type hostArgumentTransactionPlan struct {
	coordinator runtime.HostArgumentTransactionCoordinator
	domain string
	locations []runtime.HostArgumentTransactionLocation
	byInput map[int]runtime.HostArgumentTransactionLocation
}

func snapshotHostArgumentTransactionPlan(parameters []*ast.Parameter, supplied []HostCallArgument, positions []int, identities map[int]string) (*hostArgumentTransactionPlan, bool, error) {
	plan := &hostArgumentTransactionPlan{byInput: make(map[int]runtime.HostArgumentTransactionLocation)}
	hasCapability := false
	for inputIndex, parameterIndex := range positions {
		if parameterIndex < 0 || parameterIndex >= len(parameters) || parameters[parameterIndex] == nil ||
			parameters[parameterIndex].Passing != ast.ByRef || inputIndex >= len(supplied) ||
			supplied[inputIndex].Reference == nil || supplied[inputIndex].Value.Kind() == runtime.MissingKind {
			continue
		}
		if _, ok := supplied[inputIndex].Reference.(runtime.HostArgumentTransactionReference); ok {
			hasCapability = true
		}
	}
	if !hasCapability {
		return nil, false, nil
	}

	plan.locations = make([]runtime.HostArgumentTransactionLocation, 0, len(supplied))
	seen := make(map[string]struct{}, len(supplied))
	for inputIndex, parameterIndex := range positions {
		if parameterIndex < 0 || parameterIndex >= len(parameters) || parameters[parameterIndex] == nil ||
			parameters[parameterIndex].Passing != ast.ByRef || inputIndex >= len(supplied) ||
			supplied[inputIndex].Reference == nil || supplied[inputIndex].Value.Kind() == runtime.MissingKind {
			continue
		}
		if parameters[parameterIndex].IsArray || len(parameters[parameterIndex].Dimensions) != 0 {
			return nil, true, fmt.Errorf("%w: Host transaction bridge currently supports scalar ByRef parameters only", ErrUnsupportedArgument)
		}
		provider, ok := supplied[inputIndex].TransactionReference.(runtime.HostArgumentTransactionReference)
		if !ok || provider == nil {
			return nil, true, fmt.Errorf("%w: every participating scalar ByRef argument must provide a transaction descriptor when any argument opts in", ErrUnsupportedArgument)
		}
		descriptor, err := safeHostArgumentTransactionDescriptor(provider)
		if err != nil {
			return nil, true, fmt.Errorf("describe Host transaction location for argument %d: %w", inputIndex+1, err)
		}
		if descriptor.Coordinator == nil || descriptor.CoordinatorID == "" || descriptor.DomainIdentity == "" ||
			descriptor.Location.Identity == "" || isNilHostTransactionHandle(descriptor.Location.Handle) {
			return nil, true, fmt.Errorf("%w: incomplete Host transaction descriptor for argument %d", ErrUnsupportedArgument, inputIndex+1)
		}
		if identities[inputIndex] != descriptor.Location.Identity {
			return nil, true, fmt.Errorf("%w: transaction location identity for argument %d does not match the invocation alias identity", ErrUnsupportedArgument, inputIndex+1)
		}
		if plan.coordinator == nil {
			plan.coordinator = descriptor.Coordinator
			plan.domain = descriptor.DomainIdentity
		} else if descriptor.CoordinatorID != plan.coordinator.Identity() || descriptor.DomainIdentity != plan.domain {
			return nil, true, fmt.Errorf("%w: all Host ByRef transaction locations must share one coordinator and domain", ErrUnsupportedArgument)
		}
		plan.byInput[inputIndex] = descriptor.Location
		if _, exists := seen[descriptor.Location.Identity]; !exists {
			seen[descriptor.Location.Identity] = struct{}{}
			plan.locations = append(plan.locations, descriptor.Location)
		}
	}
	if len(plan.locations) == 0 {
		return nil, true, fmt.Errorf("%w: transaction capability supplied without participating ByRef locations", ErrUnsupportedArgument)
	}
	return plan, true, nil
}

func safeHostArgumentTransactionDescriptor(provider runtime.HostArgumentTransactionReference) (descriptor runtime.HostArgumentTransactionDescriptor, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("transaction descriptor callback panicked: %v", recovered)
		}
	}()
	return provider.HostArgumentTransactionDescriptor()
}

func isNilHostTransactionHandle(handle any) bool {
	if handle == nil { return true }
	value := reflect.ValueOf(handle)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

// InvokePublicProcedureWithHostArguments invokes a public standard-module
// procedure from a host adapter. Unlike InvokePublicProcedure, this entry point
// accepts host-owned ByRef locations and applies their updates transactionally.
// Stable ArgumentReferenceIdentity values preserve aliasing between parameters.
func (c *EvaluationContext) InvokePublicProcedureWithHostArguments(moduleName, procedureName string, supplied []HostCallArgument) (result runtime.Variant, updated []HostCallArgument, err error) {
	updated = cloneHostCallArguments(supplied)
	if c == nil {
		return runtime.Variant{}, updated, ErrUnknownProcedure
	}
	if c.hostArgumentInvocationActive {
		return runtime.Variant{}, updated, ErrHostArgumentInvocationReentrant
	}
	c.hostArgumentInvocationActive = true
	defer func() { c.hostArgumentInvocationActive = false }()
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

	// Resolve the complete argument shape before reading any Host reference.
	parameters := procedure.Parameters
	paramArrayIndex := -1
	for i, parameter := range parameters {
		if parameter == nil {
			return runtime.Variant{}, updated, fmt.Errorf("%w: nil parameter at position %d", ErrUnsupportedArgument, i+1)
		}
		if parameter.ParamArray {
			if paramArrayIndex >= 0 || i != len(parameters)-1 || parameter.Passing != ast.ByVal || !isVariantParameter(parameter) || len(parameter.Dimensions) != 0 {
				return runtime.Variant{}, updated, fmt.Errorf("%w: invalid ParamArray declaration %s", ErrUnsupportedArgument, parameter.Name)
			}
			paramArrayIndex = i
		}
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
	argumentIdentity, locationRegistry, identityErr := snapshotHostArgumentLocations(parameters, supplied, positions)
	if identityErr != nil {
		return runtime.Variant{}, updated, identityErr
	}

	transactionPlan, transactionRequested, transactionPlanErr := snapshotHostArgumentTransactionPlan(parameters, supplied, positions, argumentIdentity)
	if transactionPlanErr != nil {
		return runtime.Variant{}, updated, transactionPlanErr
	}

	// Optional Host leases are acquired before metadata sampling and remain
	// held through staging, VBA execution, commit, and compensating rollback.
// The first wrapper for a stable identity remains the staging/read proxy;
// lease capability is negotiated independently across all wrappers for that
// identity, selecting the first lease-capable wrapper in argument order.
	leaseRequests := make([]hostArgumentLeaseRequest, 0, len(supplied))
	for inputIndex, parameterIndex := range positions {
		if parameterIndex < 0 || parameters[parameterIndex].Passing != ast.ByRef ||
			supplied[inputIndex].Reference == nil || supplied[inputIndex].Value.Kind() == runtime.MissingKind {
			continue
		}
		reference := supplied[inputIndex].Reference
		location := locationRegistry.forInput(inputIndex)
		leaseRequests = append(leaseRequests, hostArgumentLeaseRequest{key: location.key, reference: reference})
	}
	releaseLeases, leaseErr := acquireHostArgumentLeases(leaseRequests)
	if leaseErr != nil {
		return runtime.Variant{}, updated, leaseErr
	}
	hostWritesCommitted := false
	defer func() {
		recovered := recover()
		releaseErr := releaseLeases()
		if recovered != nil {
			if releaseErr != nil {
				panic(&HostArgumentInvocationPanicError{
					Value: recovered,
					CleanupError: &HostArgumentLeaseReleaseError{
						Cause: releaseErr, WritesCommitted: hostWritesCommitted,
					},
				})
			}
			panic(recovered)
		}
		if releaseErr != nil {
			err = errors.Join(err, &HostArgumentLeaseReleaseError{
				Cause: releaseErr, WritesCommitted: hostWritesCommitted,
			})
		}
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
	arrayMetadata, _, metadataErr := c.snapshotHostArrayArgumentMetadata(arrayRequests, argumentIdentity)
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

	var hostTransaction runtime.HostArgumentTransaction
	transactionCommitted := false
	if transactionRequested {
		var beginErr error
		hostTransaction, beginErr = transactionPlan.coordinator.Begin(context.Background(), transactionPlan.domain, transactionPlan.locations)
		if beginErr != nil {
			return runtime.Variant{}, updated, fmt.Errorf("begin Host ByRef transaction: %w", beginErr)
		}
		if isNilHostArgumentTransaction(hostTransaction) {
			return runtime.Variant{}, updated, fmt.Errorf("%w: coordinator returned a nil transaction", ErrUnsupportedArgument)
		}
		defer func() {
			if !transactionCommitted {
				if rollbackErr := hostTransaction.Rollback(context.Background()); rollbackErr != nil {
					err = errors.Join(err, fmt.Errorf("rollback Host ByRef transaction: %w", rollbackErr))
				}
			}
			if closeErr := hostTransaction.Close(); closeErr != nil {
				err = errors.Join(err, fmt.Errorf("close Host ByRef transaction: %w", closeErr))
			}
		}()
	}

	type hostStage struct {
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
		transactionLocation runtime.HostArgumentTransactionLocation
	}
	stages := make([]*hostStage, 0)
	stageByKey := make(map[string]*hostStage)
	projectArguments := make([]ProjectProcedureArgument, 0, len(supplied))
	inputStage := make(map[int]*hostStage)

	for inputIndex, input := range supplied {
		parameterIndex := positions[inputIndex]
		if parameterIndex < 0 {
			value := input.Value.Clone()
			if input.Reference != nil {
				var err error
				value, err = input.Reference.Read()
				if err != nil {
					return runtime.Variant{}, updated, fmt.Errorf("read ParamArray element: %w", err)
				}
			}
			projectArguments = append(projectArguments, ProjectProcedureArgument{Value: value})
			continue
		}
		parameter := parameters[parameterIndex]
		if input.Value.Kind() == runtime.MissingKind {
			projectArguments = append(projectArguments, ProjectProcedureArgument{Name: parameter.Name, Missing: true})
			continue
		}
		if parameter.Passing != ast.ByRef {
			value := input.Value.Clone()
			if input.Reference != nil {
				var err error
				value, err = input.Reference.Read()
				if err != nil {
					return runtime.Variant{}, updated, fmt.Errorf("read ByVal argument %s: %w", parameter.Name, err)
				}
			}
			projectArguments = append(projectArguments, ProjectProcedureArgument{Name: parameter.Name, Value: value})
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
			if metadata, isArray := arrayMetadata[inputIndex]; isArray {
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
				stage = &hostStage{
					reference: stageReference, original: value.Clone(), value: value.Clone(),
					inputIndex: inputIndex, arrayVersioned: candidate, arrayVersion: arrayVersion,
					arrayMetadata: arrayMetadata.Clone(), originalArrayMetadata: arrayMetadata.Clone(),
				}
			} else if hostTransaction != nil {
				transactionLocation := transactionPlan.byInput[inputIndex]
				var readErr error
				value, readErr = hostTransaction.Read(context.Background(), transactionLocation)
				if readErr != nil {
					return runtime.Variant{}, updated, fmt.Errorf("read transactional ByRef argument %s: %w", parameter.Name, readErr)
				}
				stage = &hostStage{reference: input.Reference, original: value.Clone(), value: value.Clone(), inputIndex: inputIndex, transactionLocation: transactionLocation}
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
				stage = &hostStage{reference: input.Reference, original: value.Clone(), value: value.Clone(), inputIndex: inputIndex, versioned: versioned, version: version}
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
		stage.cells = append(stage.cells, cell)
		cell.readValue = func() (runtime.Variant, error) { return stage.value.Clone(), nil }
		cell.writeValue = func(value runtime.Variant, _ ast.AssignmentKind) error {
			stage.value = value.Clone()
			for _, alias := range stage.cells {
				alias.value = stage.value.Clone()
			}
			return nil
		}
		ref := &VariableReference{owner: c, cell: cell}
		projectArguments = append(projectArguments, ProjectProcedureArgument{Name: parameter.Name, Reference: ref})
		inputStage[inputIndex] = stage
	}

	result, err = c.InvokePublicProcedure(moduleName, procedureName, projectArguments)
	if err != nil {
		return result, updated, err
	}
	if hostTransaction != nil {
		for _, stage := range stages {
			if stageErr := hostTransaction.Stage(context.Background(), stage.transactionLocation, stage.value.Clone()); stageErr != nil {
				return result, updated, fmt.Errorf("stage transactional Host ByRef argument %d: %w", stage.inputIndex+1, stageErr)
			}
		}
		if commitErr := hostTransaction.Commit(context.Background()); commitErr != nil {
			return result, updated, fmt.Errorf("commit Host ByRef transaction: %w", commitErr)
		}
		transactionCommitted = true
		hostWritesCommitted = true
		for inputIndex, stage := range inputStage {
			updated[inputIndex].Value = stage.value.Clone()
		}
		return result, updated, nil
	}
	for i, stage := range stages {
		var writeErr error
		if stage.arrayVersioned != nil {
			metadata := stage.arrayMetadata.Clone()
			bounds, boundsErr := stage.value.ArrayBounds()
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
						nextVersion, err = stage.arrayVersioned.CompareAndWriteArray(stage.arrayVersion, stage.value.Clone(), metadata.Clone())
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
				nextVersion, err = stage.versioned.CompareAndWrite(stage.version, stage.value.Clone())
				return err
			})
			if writeErr == nil && nextVersion == "" {
				writeErr = fmt.Errorf("%w: Host ByRef argument %d returned an empty post-write version token", runtime.ErrHostArgumentVersionTokenInvalid, stage.inputIndex+1)
			}
			if writeErr == nil { stage.version = nextVersion }
		} else {
			writeErr = callHostAdapterWrite("Write", func() error {
				return stage.reference.Write(stage.value.Clone())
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
	hostWritesCommitted = true
	for inputIndex, stage := range inputStage {
		updated[inputIndex].Value = stage.value.Clone()
	}
	return result, updated, nil
}

func (c *EvaluationContext) newHostProcedureReferenceCell(parameter *ast.Parameter, value runtime.Variant) (*variable, error) {
	cell := &variable{name: parameter.Name, value: value.Clone()}
	if parameter.Type == nil {
		cell.declaredVariant = true
		return cell, nil
	}
	_, kind, typed, err := c.variableDefault(parameter.Type)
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
	if value.Kind() != runtime.ArrayKind {
		return fmt.Errorf("%w: Host ByRef array %s read returned %s", ErrUnsupportedArgument, name, value.Kind())
	}
	bounds, err := value.ArrayBounds()
	if err != nil {
		return fmt.Errorf("inspect Host array %s bounds: %w", name, err)
	}
	if !equalHostArrayBounds(bounds, metadata.Bounds) {
		return fmt.Errorf("%w: Host array %s storage bounds differ from declared metadata", ErrUnsupportedArgument, name)
	}
	defaultValue, err := value.ArrayElementDefault()
	if err != nil || !equalHostArrayElementDeclaration(metadata.ElementDefault, defaultValue) {
		return fmt.Errorf("%w: Host array %s storage element declaration differs from declared metadata", ErrUnsupportedArgument, name)
	}
	return nil
}

func equalHostArrayElementDeclaration(expected, actual runtime.Variant) bool {
	if expected.Kind() != actual.Kind() {
		return false
	}
	// Enum values use Long as their storage subtype. Compare declaration
	// annotations symmetrically so an ordinary Long cannot impersonate an
	// Enum (or vice versa) at the Host Read boundary.
	expectedEnumName, expectedEnumIdentity, expectedIsEnum := expected.EnumType()
	actualEnumName, actualEnumIdentity, actualIsEnum := actual.EnumType()
	if expectedIsEnum || actualIsEnum {
		return expectedIsEnum && actualIsEnum &&
			strings.EqualFold(expectedEnumName, actualEnumName) &&
			expectedEnumIdentity == actualEnumIdentity
	}
	if expected.Kind() == runtime.UserDefinedKind {
		expectedName, expectedNameErr := expected.UserDefinedTypeName()
		actualName, actualNameErr := actual.UserDefinedTypeName()
		expectedIdentity, expectedIdentityErr := expected.UserDefinedTypeIdentity()
		actualIdentity, actualIdentityErr := actual.UserDefinedTypeIdentity()
		return expectedNameErr == nil && actualNameErr == nil && strings.EqualFold(expectedName, actualName) && expectedIdentityErr == nil && actualIdentityErr == nil && expectedIdentity == actualIdentity
	}
	return true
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
	equal, err := left.ElementDefault.Equal(right.ElementDefault)
	return err == nil && equal
}

// snapshotHostArgumentLocations resolves each participating ByRef location
// exactly once. The returned identity map and registry are invocation-local;
// callers must not invoke adapter identity callbacks again during this call.
func isNilHostArgumentTransaction(transaction runtime.HostArgumentTransaction) bool {
	if transaction == nil { return true }
	value := reflect.ValueOf(transaction)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

func snapshotHostArgumentLocations(parameters []*ast.Parameter, supplied []HostCallArgument, positions []int) (map[int]string, *hostArgumentLocationRegistry, error) {
	identities := make(map[int]string, len(supplied))
	registry := newHostArgumentLocationRegistry(len(supplied))
	for inputIndex, parameterIndex := range positions {
		if parameterIndex < 0 || parameterIndex >= len(parameters) ||
			parameters[parameterIndex] == nil || parameters[parameterIndex].Passing != ast.ByRef ||
			inputIndex >= len(supplied) || supplied[inputIndex].Reference == nil ||
			supplied[inputIndex].Value.Kind() == runtime.MissingKind {
			continue
		}
		if isNilHostArgumentReference(supplied[inputIndex].Reference) {
			return nil, nil, fmt.Errorf("%w: ByRef parameter %s has a nil Host reference", ErrUnsupportedArgument, parameters[parameterIndex].Name)
		}
		identity, err := sampleHostArgumentIdentity(supplied[inputIndex].Reference)
		if err != nil {
			return nil, nil, fmt.Errorf("sample Host ByRef identity for argument %d: %w", inputIndex+1, err)
		}
		identities[inputIndex] = identity
		registry.register(inputIndex, identity, supplied[inputIndex].Reference)
	}
	return identities, registry, nil
}
