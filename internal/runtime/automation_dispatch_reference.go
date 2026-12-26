package runtime

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"sync"
)

// AutomationDispatchReferenceBinding connects one dispatch ByRef argument to
// an owned Automation reference cell. The native adapter may marshal the
// descriptor to a native VARIANTARG; after a successful Invoke it calls
// WriteBack to apply the final cell value to the caller's VBA storage.
type AutomationDispatchReferenceBinding struct {
	ArgumentIndex  int
	Identity       any
	Reference      DispatchReference
	Cell           *AutomationReferenceCell
	Descriptor     AutomationValue
	initial        Variant
	initialVersion uint64
	hasVersion     bool
}

// DispatchReferenceLifecycle is an optional capability for references whose
// validity is tied to an invocation, transaction, or native resource scope.
// ValidateDispatchReference must be a read-only, repeatable check: it must not
// consume, extend, renew, or otherwise mutate the scope whose validity it
// reports. Callers may validate the same reference before staging, before
// write-back, and during compensation. Implementations should return an error
// once the reference can no longer be safely read or written. RetryCompensation
// checks this capability before invoking Write, so expired references remain
// pending without unsafe access.
type DispatchReferenceLifecycle interface {
	ValidateDispatchReference() error
}

// DispatchReferenceWriteValidator optionally rejects writes that are known to
// be invalid before the runtime publishes any ByRef destination. Validation
// must be read-only and repeatable. It complements lifecycle validation for
// constraints such as VBA Const protection; it does not replace Write checks.
type DispatchReferenceWriteValidator interface {
	ValidateDispatchReferenceWrite(value Variant) error
}

// DispatchReferenceWriteLeaseProvider optionally makes lifecycle acquisition
// and one caller-storage write atomic with respect to reference invalidation.
// BeginDispatchReferenceWrite must either fail without granting access or
// return a lease that keeps the destination writable until Close returns.
// Implementations commonly hold a per-reference lock for the lease lifetime.
// The legacy DispatchReference contract remains supported when this capability
// is absent.
type DispatchReferenceWriteLeaseProvider interface {
	BeginDispatchReferenceWrite() (DispatchReferenceWriteLease, error)
}

// DispatchReferenceWriteLease is a short-lived exclusive write capability.
// Close must release the scope/lock even when WriteDispatchReference fails.
type DispatchReferenceWriteLease interface {
	WriteDispatchReference(value Variant) error
	Close() error
}

// DispatchReferenceWriteLeaseLifecycle validates the complete reference
// lifecycle while its exclusive write lease is held. This method replaces,
// rather than supplements, DispatchReferenceLifecycle for that leased write:
// implementations must preserve the same expiry/scope checks and may add
// lease-state checks. Providers whose reference validator takes the same lock
// must implement this capability to avoid re-entering that lock.
type DispatchReferenceWriteLeaseLifecycle interface {
	ValidateDispatchReferenceWriteLease() error
}

// DispatchReferenceWriteBatchProvider allows several references owned by one
// storage domain to share a single exclusive write lease. The identity must
// be comparable and equal for references whose writes share the same lock.
// This identity and its lock semantics are process-wide adapter contracts,
// not scoped to one AutomationDispatchReferenceSet: distinct wrapper objects
// and distinct sets that address the same caller storage must report the same
// domain identity and acquire the same underlying exclusive lock. The runtime
// orders domains within one set; cross-set exclusion is provided by the
// adapter's shared domain lock.
// BeginDispatchReferenceWriteBatch must clean up resources acquired before
// panicking, because a panic cannot return a partially acquired lease. If
// acquisition returns both a non-nil lease and an error, the runtime treats
// that lease as acquired and calls Close exactly once during unwind.
type DispatchReferenceWriteBatchProvider interface {
	DispatchReferenceWriteBatchIdentity() any
	BeginDispatchReferenceWriteBatch(references []DispatchReference) (DispatchReferenceWriteBatchLease, error)
}

// DispatchReferenceWriteBatchOrderProvider exposes a process-local, stable
// total-order key for a batch storage domain. The key must be consistent across
// all wrappers and sets that identify the same domain. Providers that
// participate in cross-domain transactions must return a non-zero key unique
// among live domains. The runtime uses this key to acquire domain leases in the same
// order and avoid lock-order cycles. It is not a persistent identifier.
type DispatchReferenceWriteBatchOrderProvider interface {
	DispatchReferenceWriteBatchOrder() uint64
}

// DispatchReferenceWriteBatchLease pins one storage domain while validating
// revisions and publishing multiple distinct caller locations. Close is
// invoked at most once by the runtime. If Close returns an error or panics,
// the actual release state is adapter-defined and treated as unknown; adapters
// must not rely on the runtime retrying Close.
type DispatchReferenceWriteBatchLease interface {
	DispatchReferenceVersion(reference DispatchReference) (uint64, error)
	WriteDispatchReference(reference DispatchReference, value Variant) error
	Close() error
}

// DispatchReferenceWriteLeaseVersion exposes the revision observed while the
// write lease is held. When a reference supports both DispatchReferenceVersion
// and DispatchReferenceWriteLeaseProvider, the runtime requires this capability
// and compares the captured revision under the lease before publishing. This
// closes the check-to-lock race left by an unlocked optimistic preflight.
type DispatchReferenceWriteLeaseVersion interface {
	DispatchReferenceVersion() (uint64, error)
}

// DispatchReferenceVersion is an optional optimistic-concurrency capability.
// Implementations must return a monotonically increasing revision for the
// caller storage location. Bind captures the revision after reading the
// initial value; WriteBack rejects a changed revision before publishing any
// caller values. This is a preflight guard, not a multi-location atomic commit:
// hosts requiring race-free publication should serialize access around Invoke.
type DispatchReferenceVersion interface {
	DispatchReferenceVersion() (uint64, error)
}

// DispatchReferenceSnapshot provides an atomic caller-value and revision read.
// Hosts that support concurrent mutation should implement this capability so
// the initial value cannot be paired with a revision from a different moment.
type DispatchReferenceSnapshot interface {
	ReadDispatchReferenceSnapshot() (Variant, uint64, error)
}

// AutomationDispatchReferenceSetOutcome describes the dispatch write-back phase.
type AutomationDispatchReferenceSetOutcome uint8

const (
	AutomationDispatchReferenceSetUnknown AutomationDispatchReferenceSetOutcome = iota
	AutomationDispatchReferenceSetBound
	AutomationDispatchReferenceSetWrittenBack
	AutomationDispatchReferenceSetDiscarded
	AutomationDispatchReferenceSetWriteBackFailed
)

func (outcome AutomationDispatchReferenceSetOutcome) String() string {
	switch outcome {
	case AutomationDispatchReferenceSetUnknown:
		return "unknown"
	case AutomationDispatchReferenceSetBound:
		return "bound"
	case AutomationDispatchReferenceSetWrittenBack:
		return "written_back"
	case AutomationDispatchReferenceSetDiscarded:
		return "discarded"
	case AutomationDispatchReferenceSetWriteBackFailed:
		return "write_back_failed"
	default:
		return "unknown"
	}
}

// AutomationDispatchReferenceSetStatus separates write-back outcome from
// whether best-effort compensation obligations have been discharged.
type AutomationDispatchReferenceSetStatus struct {
	Outcome AutomationDispatchReferenceSetOutcome
	CompensationComplete bool
	PendingCompensations int
}

// AutomationDispatchReferenceSet retains one binding per distinct caller
// storage location and maps every ByRef argument slot to its shared binding.
// Aliases are identified with DispatchReferenceIdentity when available;
// otherwise the comparable DispatchReference object itself is the key.
// Lifecycle methods and status snapshots are serialized by mu. Adapter
// callbacks execute while a lifecycle operation owns mu and must not re-enter
// this same set; callers must also finish editing exposed Cells before starting
// WriteBack because Cell mutation is independently synchronized.
type AutomationDispatchReferenceSet struct {
	mu sync.Mutex
	ByArgument []*AutomationDispatchReferenceBinding
	bindings   []*AutomationDispatchReferenceBinding
	closed     bool
	outcome    AutomationDispatchReferenceSetOutcome
	compensationPending []*AutomationDispatchReferenceBinding
}

// BindAutomationDispatchReferences snapshots caller-owned ByRef arguments
// before a native Invoke. baseTypes must have one entry per dispatch argument;
// each ByRef entry supplies its declared COM base VARTYPE (without VT_BYREF).
// Repeated aliases share one AutomationReferenceCell and are read only once.
func BindAutomationDispatchReferences(arguments []DispatchArgument, baseTypes []AutomationVARTYPE) (*AutomationDispatchReferenceSet, error) {
	if len(arguments) != len(baseTypes) {
		return nil, fmt.Errorf("Automation dispatch references: got %d arguments and %d base VARTYPEs", len(arguments), len(baseTypes))
	}
	result := &AutomationDispatchReferenceSet{
		ByArgument: make([]*AutomationDispatchReferenceBinding, len(arguments)),
		outcome: AutomationDispatchReferenceSetBound,
	}
	byIdentity := make(map[any]*AutomationDispatchReferenceBinding)
	for index, argument := range arguments {
		if !argument.ByReference {
			continue
		}
		baseType := baseTypes[index]
		if err := validateAutomationByRefBaseType(baseType); err != nil {
			return nil, fmt.Errorf("Automation dispatch argument %d: %w", index, err)
		}
		if isNilDispatchReference(argument.Reference) {
			return nil, fmt.Errorf("Automation dispatch argument %d (%q) is ByRef but has no reference", index, argument.Name)
		}
		if err := validateDispatchReferenceLifecycle(argument.Reference); err != nil {
			return nil, fmt.Errorf("Automation dispatch argument %d (%q): reference is no longer valid: %w", index, argument.Name, err)
		}
		identity, err := dispatchReferenceIdentity(argument.Reference)
		if err != nil {
			return nil, fmt.Errorf("Automation dispatch argument %d (%q): %w", index, argument.Name, err)
		}
		if existing, ok := byIdentity[identity]; ok {
			if existing.Descriptor.VARTYPE != baseType|AutomationVTByRef {
				return nil, fmt.Errorf("Automation dispatch aliases at arguments %d and %d have incompatible base VARTYPEs %#x and %#x", existing.ArgumentIndex, index, existing.Descriptor.VARTYPE&^AutomationVTByRef, baseType)
			}
			result.ByArgument[index] = existing
			continue
		}
		initial, initialVersion, hasVersion, err := readDispatchReferenceSnapshot(argument.Reference)
		if err != nil {
			return nil, fmt.Errorf("read Automation dispatch ByRef argument %d (%q): %w", index, argument.Name, err)
		}
		encoded, err := VariantToAutomationValue(initial)
		if err != nil {
			return nil, fmt.Errorf("encode Automation dispatch ByRef argument %d (%q): %w", index, argument.Name, err)
		}
		cell, err := NewAutomationReferenceCell(fmt.Sprintf("dispatch-argument-%d", index), encoded)
		if err != nil {
			return nil, err
		}
		descriptor, err := AutomationByRefValue(cell, baseType)
		if err != nil {
			return nil, fmt.Errorf("bind Automation dispatch ByRef argument %d (%q): %w", index, argument.Name, err)
		}
		binding := &AutomationDispatchReferenceBinding{
			ArgumentIndex: index,
			Identity: identity,
			Reference: argument.Reference,
			Cell: cell,
			Descriptor: descriptor,
			initial: initial.Clone(),
			initialVersion: initialVersion,
			hasVersion: hasVersion,
		}
		byIdentity[identity] = binding
		result.bindings = append(result.bindings, binding)
		result.ByArgument[index] = binding
	}
	return result, nil
}

// Bindings returns the unique storage bindings in first-argument order.
func (s *AutomationDispatchReferenceSet) Bindings() []*AutomationDispatchReferenceBinding {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*AutomationDispatchReferenceBinding(nil), s.bindings...)
}

// Status reports the write-back outcome independently from compensation state.
// A failed write-back may have no pending compensation, or may retain retries.
func (s *AutomationDispatchReferenceSet) Status() AutomationDispatchReferenceSetStatus {
	if s == nil {
		return AutomationDispatchReferenceSetStatus{Outcome: AutomationDispatchReferenceSetUnknown, CompensationComplete: true}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return AutomationDispatchReferenceSetStatus{
		Outcome: s.outcome,
		CompensationComplete: len(s.compensationPending) == 0,
		PendingCompensations: len(s.compensationPending),
	}
}

// WriteBack applies each unique reference's final cell value exactly once.
// DispatchReference.Write is immediate, so a later failure triggers best-
// effort compensation of earlier writes in reverse order. Adapters requiring
// strict atomicity should expose their transaction capability at the outer
// invocation layer instead of relying on this compatibility fallback.
func (s *AutomationDispatchReferenceSet) WriteBack() error {
	if s == nil {
		return fmt.Errorf("Automation dispatch reference set is nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return fmt.Errorf("Automation dispatch reference set is closed")
	}
	// Validate every destination before the first caller-storage write.
	// This preflight prevents a known-expired later reference from causing
	// avoidable partial publication followed by compensating writes.
	for _, binding := range s.bindings {
		if err := validateDispatchReferenceLifecycle(binding.Reference); err != nil {
			return fmt.Errorf("preflight Automation ByRef argument %d: reference is no longer valid: %w", binding.ArgumentIndex, err)
		}
	}
	for _, binding := range s.bindings {
		if !binding.hasVersion {
			continue
		}
		current, err := currentDispatchReferenceRevision(binding.Reference)
		if err != nil {
			return fmt.Errorf("preflight Automation ByRef argument %d revision: %w", binding.ArgumentIndex, err)
		}
		if current != binding.initialVersion {
			return fmt.Errorf("Automation ByRef argument %d changed during Invoke (revision %d, expected %d)", binding.ArgumentIndex, current, binding.initialVersion)
		}
	}
	// Stage and convert every final value before publishing any caller
	// storage. A late cell-read or conversion failure must not require
	// compensating writes for earlier arguments because no host write has
	// started yet. Keep the set open on this preparation failure so callers
	// may repair a transient cell problem and retry WriteBack.
	staged := make([]automationDispatchStagedWrite, 0, len(s.bindings))
	// Values returned by AutomationReferenceCell.Read are borrowed snapshots.
	// AutomationValueToVariant does not AddRef ordinary VT_UNKNOWN/VT_DISPATCH
	// payloads, so closing a previously converted value here could Release the
	// caller's object. No host writes have started during preparation; simply
	// discard these borrowed Variant views when a later read/conversion fails.
	for _, binding := range s.bindings {
		value, _, err := binding.Cell.Read()
		if err != nil {
			return fmt.Errorf("read final Automation ByRef argument %d: %w", binding.ArgumentIndex, err)
		}
		converted, err := AutomationValueToVariant(value)
		if err != nil {
			return fmt.Errorf("decode final Automation ByRef argument %d: %w", binding.ArgumentIndex, err)
		}
		staged = append(staged, automationDispatchStagedWrite{binding: binding, value: converted})
	}

	// Validate every staged destination/value pair before the first caller-
	// storage write. Adapters can reject deterministic assignment failures
	// (for example, a String result for a typed Long variable) without forcing
	// a partial publication followed by compensation.
	for _, item := range staged {
		if err := validateDispatchReferenceWrite(item.binding.Reference, item.value); err != nil {
			return fmt.Errorf("preflight Automation ByRef argument %d: destination rejected value: %w", item.binding.ArgumentIndex, err)
		}
	}

	// When every destination advertises batch leases, coordinate all
	// storage domains as one ordered transaction. Domains are acquired by
	// their stable order key and released in reverse order.
	if len(staged) > 1 {
		handled, batchErr := s.writeBackBatchDomains(staged)
		if handled {
			return batchErr
		}
	}

	s.closed = true
	written := make([]*AutomationDispatchReferenceBinding, 0, len(staged))
	for _, item := range staged {
		binding := item.binding
		// A versioned lease adapter rechecks the captured revision while its
		// exclusive lease is held, closing the optimistic preflight race.
		expectedVersion := binding.initialVersion
		var expected *uint64
		if binding.hasVersion {
			expected = &expectedVersion
		}
		// A host write may mutate storage before reporting an error. The
		// scoped helper reports whether a write callback was actually entered,
		// so an acquisition or revision conflict creates no false compensation.
		attempted, err := writeDispatchReferenceScopedAtVersion(binding.Reference, item.value, expected)
		if attempted {
			written = append(written, binding)
		}
		if err != nil {
			cause := fmt.Errorf("write back Automation ByRef argument %d: %w", binding.ArgumentIndex, err)
			if !attempted && len(written) == 0 {
				// The writeback phase has failed before publication. No
				// compensation is necessary, but the set must not continue to
				// report itself as bound: callers must observe a terminal failed
				// writeback rather than mistake it for an untouched invocation.
				s.closed = true
				s.outcome = AutomationDispatchReferenceSetWriteBackFailed
				return cause
			}
			return s.compensate(written, cause)
		}
	}
	s.outcome = AutomationDispatchReferenceSetWrittenBack
	return nil
}

// Discard closes the set without writing any values back. Use it when native
// Invoke fails and the adapter's policy is to ignore partial [in,out] changes.
func (s *AutomationDispatchReferenceSet) Discard() error {
	if s == nil {
		return fmt.Errorf("Automation dispatch reference set is nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return fmt.Errorf("Automation dispatch reference set is closed")
	}
	s.closed = true
	s.outcome = AutomationDispatchReferenceSetDiscarded
	return nil
}

// RetryCompensation retries caller-storage restorations that failed during
// WriteBack. The set remains closed to further writes; only failed restoration
// callbacks are retried. It is safe to call repeatedly after transient errors.
func (s *AutomationDispatchReferenceSet) RetryCompensation() error {
	if s == nil {
		return fmt.Errorf("Automation dispatch reference set is nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		return fmt.Errorf("Automation dispatch reference set has not completed WriteBack")
	}
	var failures []*AutomationDispatchReferenceBinding
	var result error
	// compensationPending is recorded in reverse write order; preserve
	// that order so retries continue to restore caller storage in reverse.
	for i := 0; i < len(s.compensationPending); i++ {
		binding := s.compensationPending[i]
		_, err := writeDispatchReferenceScoped(binding.Reference, binding.initial.Clone())
		if err != nil {
			result = errors.Join(result, fmt.Errorf("retry restore Automation ByRef argument %d: %w", binding.ArgumentIndex, err))
			failures = append(failures, binding)
		}
	}
	s.compensationPending = failures
	return result
}

func (s *AutomationDispatchReferenceSet) compensate(written []*AutomationDispatchReferenceBinding, cause error) error {
	s.outcome = AutomationDispatchReferenceSetWriteBackFailed
	var rollbackErrors []error
	for i := len(written) - 1; i >= 0; i-- {
		binding := written[i]
		_, err := writeDispatchReferenceScoped(binding.Reference, binding.initial.Clone())
		if err != nil {
			rollbackErrors = append(rollbackErrors, fmt.Errorf("restore Automation ByRef argument %d: %w", binding.ArgumentIndex, err))
			s.compensationPending = append(s.compensationPending, binding)
		}
	}
	if len(rollbackErrors) == 0 {
		return cause
	}
	return fmt.Errorf("%w; compensation failures: %w", cause, errors.Join(rollbackErrors...))
}



func dispatchReferenceWriteBatchIdentity(provider DispatchReferenceWriteBatchProvider) (identity any, err error) {
	completed := false
	defer func() {
		if !completed {
			identity = nil
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReference batch identity", Value: recover()}
		}
	}()
	identity = provider.DispatchReferenceWriteBatchIdentity()
	completed = true
	if identity == nil {
		return nil, errors.New("DispatchReferenceWriteBatchIdentity returned nil")
	}
	if !reflect.TypeOf(identity).Comparable() {
		return nil, fmt.Errorf("DispatchReferenceWriteBatchIdentity returned non-comparable %T", identity)
	}
	completed = true
	return identity, nil
}

func beginDispatchReferenceWriteBatch(provider DispatchReferenceWriteBatchProvider, references []DispatchReference) (lease DispatchReferenceWriteBatchLease, err error) {
	completed := false
	defer func() {
		if !completed {
			lease = nil
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReference.BeginBatchWrite", Value: recover()}
		}
	}()
	lease, err = provider.BeginDispatchReferenceWriteBatch(references)
	completed = true
	return lease, err
}

func dispatchReferenceWriteBatchVersion(lease DispatchReferenceWriteBatchLease, reference DispatchReference) (version uint64, err error) {
	completed := false
	defer func() {
		if !completed {
			version = 0
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReference batch version", Value: recover()}
		}
	}()
	version, err = lease.DispatchReferenceVersion(reference)
	completed = true
	return version, err
}

func writeDispatchReferenceBatchLease(lease DispatchReferenceWriteBatchLease, reference DispatchReference, value Variant) (err error) {
	completed := false
	defer func() {
		if !completed {
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReference batch write", Value: recover()}
		}
	}()
	err = lease.WriteDispatchReference(reference, value)
	completed = true
	return err
}

func closeDispatchReferenceWriteBatchLease(lease DispatchReferenceWriteBatchLease) (err error) {
	completed := false
	defer func() {
		if !completed {
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReference batch lease Close", Value: recover()}
		}
	}()
	err = lease.Close()
	completed = true
	return err
}

func isNilDispatchReferenceWriteBatchLease(lease DispatchReferenceWriteBatchLease) bool {
	if lease == nil {
		return true
	}
	value := reflect.ValueOf(lease)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

// writeDispatchReferenceScoped performs one write under an adapter-provided
// lease when available. The attempted result distinguishes lease acquisition
// failure (no mutation possible) from a failed/partial write. Legacy adapters
// retain the lifecycle-check-then-Write behavior.
func writeDispatchReferenceScoped(reference DispatchReference, value Variant) (attempted bool, err error) {
	return writeDispatchReferenceScopedAtVersion(reference, value, nil)
}

// writeDispatchReferenceScopedAtVersion optionally verifies an optimistic
// revision while an exclusive lease is held. A versioned lease provider must
// expose its locked revision; otherwise publication is rejected rather than
// silently reintroducing the check-to-lock race.
func writeDispatchReferenceScopedAtVersion(reference DispatchReference, value Variant, expectedVersion *uint64) (attempted bool, err error) {
	if provider, ok := reference.(DispatchReferenceWriteLeaseProvider); ok {
		lease, acquireErr := beginDispatchReferenceWrite(provider)
		if acquireErr != nil {
			// Be defensive against adapters that return a partially acquired
			// lease together with an error: release it rather than leaking a
			// host lock/resource. No write callback has been entered.
			if !isNilDispatchReferenceWriteLease(lease) {
				return false, errors.Join(acquireErr, closeDispatchReferenceWriteLease(lease))
			}
			return false, acquireErr
		}
		if isNilDispatchReferenceWriteLease(lease) {
			return false, errors.New("DispatchReferenceWriteLeaseProvider returned a nil lease")
		}
		if expectedVersion != nil {
			leaseVersion, ok := lease.(DispatchReferenceWriteLeaseVersion)
			if !ok {
				return false, errors.Join(errors.New("versioned DispatchReference lease does not expose its locked revision"), closeDispatchReferenceWriteLease(lease))
			}
			current, versionErr := dispatchReferenceLeaseVersion(leaseVersion)
			if versionErr != nil {
				return false, errors.Join(fmt.Errorf("read locked DispatchReference revision: %w", versionErr), closeDispatchReferenceWriteLease(lease))
			}
			if current != *expectedVersion {
				return false, errors.Join(fmt.Errorf("Automation ByRef destination changed before leased write (revision %d, expected %d)", current, *expectedVersion), closeDispatchReferenceWriteLease(lease))
			}
		}
		// Revalidate after acquiring the exclusive lease. The set-wide
		// preflight is intentionally optimistic; a reference may expire in
		// the gap before this destination's individual write begins.
		var lifecycleErr error
		if leaseLifecycle, ok := lease.(DispatchReferenceWriteLeaseLifecycle); ok {
			lifecycleErr = validateDispatchReferenceWriteLease(leaseLifecycle)
		} else {
			lifecycleErr = validateDispatchReferenceLifecycle(reference)
		}
		if lifecycleErr != nil {
			return false, errors.Join(fmt.Errorf("reference is no longer valid: %w", lifecycleErr), closeDispatchReferenceWriteLease(lease))
		}
		writeErr := writeDispatchReferenceLease(lease, value)
		closeErr := closeDispatchReferenceWriteLease(lease)
		return true, errors.Join(writeErr, closeErr)
	}
	if err := validateDispatchReferenceLifecycle(reference); err != nil {
		return false, fmt.Errorf("reference is no longer valid: %w", err)
	}
	return true, writeDispatchReference(reference, value)
}

func validateDispatchReferenceWriteLease(lease DispatchReferenceWriteLeaseLifecycle) (err error) {
	completed := false
	defer func() {
		if !completed {
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReferenceWriteLease.ValidateLifecycle", Value: recover()}
		}
	}()
	err = lease.ValidateDispatchReferenceWriteLease()
	completed = true
	return err
}

func dispatchReferenceLeaseVersion(lease DispatchReferenceWriteLeaseVersion) (version uint64, err error) {
	completed := false
	defer func() {
		if !completed {
			version = 0
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReferenceWriteLease.Version", Value: recover()}
		}
	}()
	version, err = lease.DispatchReferenceVersion()
	completed = true
	return version, err
}

func beginDispatchReferenceWrite(provider DispatchReferenceWriteLeaseProvider) (lease DispatchReferenceWriteLease, err error) {
	completed := false
	defer func() {
		if !completed {
			lease = nil
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReference.BeginWrite", Value: recover()}
		}
	}()
	lease, err = provider.BeginDispatchReferenceWrite()
	completed = true
	return lease, err
}

func writeDispatchReferenceLease(lease DispatchReferenceWriteLease, value Variant) (err error) {
	completed := false
	defer func() {
		if !completed {
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReferenceWriteLease.Write", Value: recover()}
		}
	}()
	err = lease.WriteDispatchReference(value)
	completed = true
	return err
}

func closeDispatchReferenceWriteLease(lease DispatchReferenceWriteLease) (err error) {
	completed := false
	defer func() {
		if !completed {
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReferenceWriteLease.Close", Value: recover()}
		}
	}()
	err = lease.Close()
	completed = true
	return err
}

func isNilDispatchReferenceWriteLease(lease DispatchReferenceWriteLease) bool {
	if lease == nil {
		return true
	}
	value := reflect.ValueOf(lease)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

// DispatchReferenceCallbackPanicError preserves a panic raised by optional
// DispatchReference identity or lifecycle callbacks.
type DispatchReferenceCallbackPanicError struct {
	Operation string
	Value     any
}

func (err *DispatchReferenceCallbackPanicError) Error() string {
	if err == nil {
		return "DispatchReference callback panicked"
	}
	if err.Operation == "" {
		return fmt.Sprintf("DispatchReference callback panicked: %s", describeAutomationPanicValue(err.Value))
	}
	return fmt.Sprintf("%s panicked: %s", err.Operation, describeAutomationPanicValue(err.Value))
}

func (err *DispatchReferenceCallbackPanicError) Unwrap() error {
	if err == nil {
		return nil
	}
	cause, _ := err.Value.(error)
	return cause
}

// readDispatchReference contains panics from host-provided reference callbacks.
func readDispatchReference(reference DispatchReference) (value Variant, err error) {
	completed := false
	defer func() {
		if !completed {
			value = Variant{}
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReference.Read", Value: recover()}
		}
	}()
	value, err = reference.Read()
	completed = true
	return value, err
}

// writeDispatchReference contains panics from host-provided reference callbacks.
// Callers must treat an error as a possibly-partial write and compensate when
// the destination may have been mutated before the callback panicked.
func writeDispatchReference(reference DispatchReference, value Variant) (err error) {
	completed := false
	defer func() {
		if !completed {
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReference.Write", Value: recover()}
		}
	}()
	err = reference.Write(value)
	completed = true
	return err
}

func readDispatchReferenceSnapshot(reference DispatchReference) (value Variant, version uint64, supported bool, err error) {
	if snapshotter, ok := reference.(DispatchReferenceSnapshot); ok {
		completed := false
		defer func() {
			if !completed {
				value = Variant{}
				version = 0
				err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReference snapshot callback", Value: recover()}
			}
		}()
		value, version, err = snapshotter.ReadDispatchReferenceSnapshot()
		completed = true
		return value, version, true, err
	}
	value, err = readDispatchReference(reference)
	if err != nil {
		return Variant{}, 0, false, err
	}
	version, supported, err = dispatchReferenceVersion(reference)
	return value, version, supported, err
}

// currentDispatchReferenceRevision reads the current revision using either
// the lightweight version callback or the atomic snapshot capability. Snapshot
// providers need not redundantly implement DispatchReferenceVersion.
func currentDispatchReferenceRevision(reference DispatchReference) (version uint64, err error) {
	if _, ok := reference.(DispatchReferenceVersion); ok {
		version, _, err = dispatchReferenceVersion(reference)
		return version, err
	}
	if _, ok := reference.(DispatchReferenceSnapshot); ok {
		_, version, _, snapshotErr := readDispatchReferenceSnapshot(reference)
		return version, snapshotErr
	}
	return 0, errors.New("reference advertised a revision but cannot read its current revision")
}

func dispatchReferenceVersion(reference DispatchReference) (version uint64, supported bool, err error) {
	versioned, ok := reference.(DispatchReferenceVersion)
	if !ok {
		return 0, false, nil
	}
	completed := false
	defer func() {
		if !completed {
			version = 0
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReference version callback", Value: recover()}
		}
	}()
	version, err = versioned.DispatchReferenceVersion()
	completed = true
	return version, true, err
}

func dispatchReferenceIdentity(reference DispatchReference) (identity any, err error) {
	completed := false
	defer func() {
		if !completed {
			identity = nil
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReference identity callback", Value: recover()}
		}
	}()
	identity, err = dispatchReferenceIdentityWithoutPanic(reference)
	completed = true
	return identity, err
}

func dispatchReferenceIdentityWithoutPanic(reference DispatchReference) (any, error) {
	if identified, ok := reference.(DispatchReferenceIdentity); ok {
		identity := identified.DispatchReferenceIdentity()
		if identity == nil {
			return nil, fmt.Errorf("DispatchReferenceIdentity returned nil")
		}
		typeOfIdentity := reflect.TypeOf(identity)
		if !typeOfIdentity.Comparable() {
			return nil, fmt.Errorf("DispatchReferenceIdentity returned non-comparable %T", identity)
		}
		return dispatchReferenceKey{kind: "identity", value: identity}, nil
	}
	typeOfReference := reflect.TypeOf(reference)
	if typeOfReference == nil || !typeOfReference.Comparable() {
		return nil, fmt.Errorf("reference %T must implement DispatchReferenceIdentity or be comparable", reference)
	}
	return dispatchReferenceKey{kind: "reference", value: reference}, nil
}

type dispatchReferenceKey struct {
	kind  string
	value any
}

func isNilDispatchReference(reference DispatchReference) bool {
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

// validateDispatchReferenceLifecycle checks optional reference lifetime
// metadata. A panic is converted to an ordinary error so adapter callbacks do
// not escape the runtime's compensation error path.
func validateDispatchReferenceWrite(reference DispatchReference, value Variant) (err error) {
	validator, ok := reference.(DispatchReferenceWriteValidator)
	if !ok {
		return nil
	}
	completed := false
	defer func() {
		if !completed {
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReference write validation", Value: recover()}
		}
	}()
	err = validator.ValidateDispatchReferenceWrite(value)
	completed = true
	return err
}

func validateDispatchReferenceLifecycle(reference DispatchReference) (err error) {
	lifecycle, ok := reference.(DispatchReferenceLifecycle)
	if !ok {
		return nil
	}
	completed := false
	defer func() {
		if !completed {
			err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReference lifecycle validation", Value: recover()}
		}
	}()
	err = lifecycle.ValidateDispatchReference()
	completed = true
	return err
}


type automationDispatchStagedWrite struct {
	binding *AutomationDispatchReferenceBinding
	value   Variant
}

type automationDispatchWriteBatchDomain struct {
	identity any
	order uint64
	provider DispatchReferenceWriteBatchProvider
	references []DispatchReference
	lease DispatchReferenceWriteBatchLease
}

// writeBackBatchDomains returns handled=false when one or more references do
// not implement the complete multi-domain contract; the caller then uses the
// compatibility per-reference path. Once all domains are acquired, every
// revision is checked before the first write and compensation runs globally
// in reverse publication order while all leases remain held.
func (s *AutomationDispatchReferenceSet) writeBackBatchDomains(staged []automationDispatchStagedWrite) (handled bool, result error) {
	domainsByIdentity := make(map[any]*automationDispatchWriteBatchDomain)
	domainByBinding := make(map[*AutomationDispatchReferenceBinding]*automationDispatchWriteBatchDomain, len(staged))
	domains := make([]*automationDispatchWriteBatchDomain, 0, len(staged))
	for _, item := range staged {
		provider, ok := item.binding.Reference.(DispatchReferenceWriteBatchProvider)
		if !ok { return false, nil }
		orderProvider, ok := item.binding.Reference.(DispatchReferenceWriteBatchOrderProvider)
		if !ok { return false, nil }
		identity, err := dispatchReferenceWriteBatchIdentity(provider)
		if err != nil { return true, err }
		order, err := dispatchReferenceWriteBatchOrder(orderProvider)
		if err != nil { return true, err }
		domain := domainsByIdentity[identity]
		if domain == nil {
			domain = &automationDispatchWriteBatchDomain{identity: identity, order: order, provider: provider}
			domainsByIdentity[identity] = domain
			domains = append(domains, domain)
		} else if domain.order != order {
			return true, fmt.Errorf("DispatchReference batch domain %v advertised inconsistent lock orders %d and %d", identity, domain.order, order)
		}
		domain.references = append(domain.references, item.binding.Reference)
		domainByBinding[item.binding] = domain
	}
	if len(domains) == 0 {
		return false, nil
	}
	orders := make(map[uint64]any, len(domains))
	for _, domain := range domains {
		if domain.order == 0 { return true, errors.New("DispatchReference batch lock order must be non-zero") }
		if previous, exists := orders[domain.order]; exists && previous != domain.identity {
			return true, fmt.Errorf("DispatchReference batch lock order %d is shared by distinct storage domains", domain.order)
		}
		orders[domain.order] = domain.identity
	}
	sort.Slice(domains, func(i, j int) bool { return domains[i].order < domains[j].order })
	acquired := make([]*automationDispatchWriteBatchDomain, 0, len(domains))
	closeAcquired := func() error {
		var closeErr error
		for index := len(acquired)-1; index >= 0; index-- {
			closeErr = errors.Join(closeErr, closeDispatchReferenceWriteBatchLease(acquired[index].lease))
		}
		return closeErr
	}
	for _, domain := range domains {
		lease, err := beginDispatchReferenceWriteBatch(domain.provider, domain.references)
		if !isNilDispatchReferenceWriteBatchLease(lease) {
			domain.lease = lease
			acquired = append(acquired, domain)
		}
		if err != nil {
			s.closed = true
			s.outcome = AutomationDispatchReferenceSetWriteBackFailed
			return true, errors.Join(fmt.Errorf("acquire ByRef batch domain lock %d: %w", domain.order, err), closeAcquired())
		}
		if isNilDispatchReferenceWriteBatchLease(lease) {
			s.closed = true
			s.outcome = AutomationDispatchReferenceSetWriteBackFailed
			return true, errors.Join(fmt.Errorf("ByRef batch domain %d returned a nil lease", domain.order), closeAcquired())
		}
	}
	s.closed = true
	var failure error
	// Complete the global revision preflight before publishing any value.
	for _, item := range staged {
		if !item.binding.hasVersion { continue }
		domain := domainByBinding[item.binding]
		if domain == nil { failure = errors.New("DispatchReference batch domain snapshot missing during commit"); break }
		current, err := dispatchReferenceWriteBatchVersion(domain.lease, item.binding.Reference)
		if err != nil || current != item.binding.initialVersion {
			if err == nil { err = fmt.Errorf("revision %d, expected %d", current, item.binding.initialVersion) }
			failure = fmt.Errorf("Automation ByRef argument %d changed before cross-domain commit: %w", item.binding.ArgumentIndex, err)
			break
		}
	}
	written := make([]automationDispatchStagedWrite, 0, len(staged))
	if failure == nil {
		for _, item := range staged {
			domain := domainByBinding[item.binding]
			if domain == nil { failure = errors.New("DispatchReference batch domain snapshot missing during commit"); break }
			written = append(written, item)
			if err := writeDispatchReferenceBatchLease(domain.lease, item.binding.Reference, item.value); err != nil {
				failure = fmt.Errorf("write back Automation ByRef argument %d: %w", item.binding.ArgumentIndex, err)
				break
			}
		}
	}
	if failure != nil {
		s.outcome = AutomationDispatchReferenceSetWriteBackFailed
		for index := len(written)-1; index >= 0; index-- {
			item := written[index]
			domain := domainByBinding[item.binding]
			if domain == nil {
				s.compensationPending = append(s.compensationPending, item.binding)
				failure = errors.Join(failure, errors.New("DispatchReference batch domain snapshot missing during compensation"))
				continue
			}
			if err := writeDispatchReferenceBatchLease(domain.lease, item.binding.Reference, item.binding.initial.Clone()); err != nil {
				s.compensationPending = append(s.compensationPending, item.binding)
				failure = errors.Join(failure, fmt.Errorf("restore Automation ByRef argument %d: %w", item.binding.ArgumentIndex, err))
			}
		}
	} else {
		s.outcome = AutomationDispatchReferenceSetWrittenBack
	}
	closeErr := closeAcquired()
	if closeErr != nil {
		// Once release has started, some domains may already be unlocked. Do
		// not attempt an in-lease cross-domain rollback against a partially
		// released lock set. Preserve every published destination as retryable
		// compensation instead; RetryCompensation restores them after all
		// leases have had their Close callback.
		if failure == nil {
			s.outcome = AutomationDispatchReferenceSetWriteBackFailed
			for index := len(written) - 1; index >= 0; index-- {
				s.compensationPending = append(s.compensationPending, written[index].binding)
			}
		}
	}
	return true, errors.Join(failure, closeErr)
}

func dispatchReferenceWriteBatchOrder(provider DispatchReferenceWriteBatchOrderProvider) (order uint64, err error) {
	completed := false
	defer func() {
		if !completed { order = 0; err = &DispatchReferenceCallbackPanicError{Operation: "DispatchReference batch lock order", Value: recover()} }
	}()
	order = provider.DispatchReferenceWriteBatchOrder()
	completed = true
	return order, nil
}
