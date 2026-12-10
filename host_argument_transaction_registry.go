package govba

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

// ErrHostArgumentTransactionOperationNotFound indicates that no operation
// record exists for the requested domain and operation ID.
var ErrHostArgumentTransactionOperationNotFound = errors.New("govba: Host argument transaction operation not found")

// ErrHostArgumentTransactionStateConflict indicates that a compare-and-transition
// request observed a state other than its expected state.
var ErrHostArgumentTransactionStateConflict = errors.New("govba: Host argument transaction state conflict")

// ErrInvalidHostArgumentTransactionState indicates an unsupported state value
// or a transition that violates the recovery state machine.
var ErrInvalidHostArgumentTransactionState = errors.New("govba: invalid Host argument transaction state")

// ErrHostArgumentTransactionAbortEvidenceRequired indicates that Unknown cannot
// be resolved as Aborted without an authoritative, auditable proof.
var ErrHostArgumentTransactionAbortEvidenceRequired = errors.New("govba: authoritative abort evidence is required")

// HostArgumentTransactionOperationRegistry atomically reserves operation IDs
// and stores recovery state. Implementations used for crash recovery must
// durably serialize registry transitions. Registry durability alone does not
// make those transitions atomic with external Host publication; adapters must
// use Host-owned idempotency, fencing, and authoritative outcome evidence for
// that separate side-effect boundary. The in-memory implementation below is
// only a process-local coordination aid.

 // HostArgumentTransactionFencedOperationRegistry atomically persists the
 // recovery owner epoch with a state transition. Implementations must reject
 // epochs lower than the operation's persisted high-water mark.
 type HostArgumentTransactionFencedOperationRegistry interface {
	AdvanceFencingEpoch(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string, fencingEpoch uint64) (HostArgumentTransactionResolution, error)
 	ResolveUnknownHostArgumentTransactionAsAbortedWithFencingEpoch(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string, evidence HostArgumentTransactionAbortEvidence, fencingEpoch uint64) (HostArgumentTransactionResolution, error)
	CompareAndTransitionWithFencingEpoch(
 		domainIdentity string,
 		operationID HostArgumentTransactionOperationID,
 		requestFingerprint string,
 		expected HostArgumentTransactionResolutionState,
 		next HostArgumentTransactionResolutionState,
 		resultToken string,
 		fencingEpoch uint64,
 	) (HostArgumentTransactionResolution, error)
 }

type HostArgumentTransactionOperationRegistry interface {
	Reserve(
		domainIdentity string,
		operationID HostArgumentTransactionOperationID,
		requestFingerprint string,
	) (resolution HostArgumentTransactionResolution, created bool, err error)
	Get(
		domainIdentity string,
		operationID HostArgumentTransactionOperationID,
		requestFingerprint string,
	) (HostArgumentTransactionResolution, error)
	CompareAndTransition(
		domainIdentity string,
		operationID HostArgumentTransactionOperationID,
		requestFingerprint string,
		expected HostArgumentTransactionResolutionState,
		next HostArgumentTransactionResolutionState,
		resultToken string,
	) (HostArgumentTransactionResolution, error)
}

type hostArgumentTransactionRegistryKey struct {
	domainIdentity string
	operationID    HostArgumentTransactionOperationID
}

type memoryHostArgumentTransactionOperation struct {
	resolution HostArgumentTransactionResolution
}

// MemoryHostArgumentTransactionOperationRegistry is a concurrency-safe,
// process-local registry useful for tests and single-process coordination.
// It is NOT durable: process termination loses all records, and it must not be
// advertised as providing crash recovery or exactly-once Host publication.
type MemoryHostArgumentTransactionOperationRegistry struct {
	mu         sync.RWMutex
	operations map[hostArgumentTransactionRegistryKey]memoryHostArgumentTransactionOperation
}

// NewMemoryHostArgumentTransactionOperationRegistry creates an empty
// process-local operation registry.
func NewMemoryHostArgumentTransactionOperationRegistry() *MemoryHostArgumentTransactionOperationRegistry {
	return &MemoryHostArgumentTransactionOperationRegistry{
		operations: make(map[hostArgumentTransactionRegistryKey]memoryHostArgumentTransactionOperation),
	}
}

// Reserve atomically binds an operation ID to one request fingerprint.
// Concurrent or repeated reservations with the same binding return the current
// record and created=false after the first reservation. A mismatched
// fingerprint is rejected without exposing the existing record.
func (r *MemoryHostArgumentTransactionOperationRegistry) Reserve(
	domainIdentity string,
	operationID HostArgumentTransactionOperationID,
	requestFingerprint string,
) (HostArgumentTransactionResolution, bool, error) {
	if err := ValidateHostArgumentTransactionRecoveryRequest(domainIdentity, operationID, requestFingerprint); err != nil {
		return HostArgumentTransactionResolution{}, false, err
	}
	key := hostArgumentTransactionRegistryKey{
		domainIdentity: strings.TrimSpace(domainIdentity),
		operationID:    operationID,
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.operations == nil {
		r.operations = make(map[hostArgumentTransactionRegistryKey]memoryHostArgumentTransactionOperation)
	}
	if existing, ok := r.operations[key]; ok {
		if existing.resolution.Fingerprint != requestFingerprint {
			return HostArgumentTransactionResolution{}, false, ErrHostArgumentTransactionFingerprintMismatch
		}
		return existing.resolution, false, nil
	}
	resolution := HostArgumentTransactionResolution{
		State:       HostArgumentTransactionResolutionPrepared,
		OperationID: operationID,
		Fingerprint: requestFingerprint,
	}
	r.operations[key] = memoryHostArgumentTransactionOperation{resolution: resolution}
	return resolution, true, nil
}

// Get returns the current point-in-time state for an exact ID/fingerprint pair.
func (r *MemoryHostArgumentTransactionOperationRegistry) Get(
	domainIdentity string,
	operationID HostArgumentTransactionOperationID,
	requestFingerprint string,
) (HostArgumentTransactionResolution, error) {
	if err := ValidateHostArgumentTransactionRecoveryRequest(domainIdentity, operationID, requestFingerprint); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	key := hostArgumentTransactionRegistryKey{
		domainIdentity: strings.TrimSpace(domainIdentity),
		operationID:    operationID,
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	existing, ok := r.operations[key]
	if !ok {
		return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionOperationNotFound
	}
	if existing.resolution.Fingerprint != requestFingerprint {
		return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionFingerprintMismatch
	}
	return existing.resolution, nil
}

// CompareAndTransition atomically advances a registered operation. Repeating
// the same transition is idempotent when expected equals the current state.
// Terminal Committed and Aborted states cannot be changed. Unknown may only be
// reconciled to a proven terminal result. A recorded CommitDecided state is
// irreversible: it may become Unknown and later Committed, but never Aborted.
func (r *MemoryHostArgumentTransactionOperationRegistry) CompareAndTransition(
	domainIdentity string,
	operationID HostArgumentTransactionOperationID,
	requestFingerprint string,
	expected HostArgumentTransactionResolutionState,
	next HostArgumentTransactionResolutionState,
	resultToken string,
) (HostArgumentTransactionResolution, error) {
	if err := ValidateHostArgumentTransactionRecoveryRequest(domainIdentity, operationID, requestFingerprint); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	if !validHostArgumentTransactionTransition(expected, next) || next == HostArgumentTransactionResolutionAborted || (resultToken != "" && next != HostArgumentTransactionResolutionCommitted) {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: %q -> %q", ErrInvalidHostArgumentTransactionState, expected, next)
	}
	key := hostArgumentTransactionRegistryKey{
		domainIdentity: strings.TrimSpace(domainIdentity),
		operationID:    operationID,
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	existing, ok := r.operations[key]
	if !ok {
		return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionOperationNotFound
	}
	current := existing.resolution
	if current.Fingerprint != requestFingerprint {
		return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionFingerprintMismatch
	}
	if current.State != expected { return current, ErrHostArgumentTransactionStateConflict }
	if current.RecoveryFencingEpoch > 0 { return current, ErrHostArgumentTransactionMutationReceiptStaleEpoch }
	// CommitDecided is an irreversible publication decision. Preserve that
	// fact across Unknown so later reconciliation cannot incorrectly abort it.
	if current.State == HostArgumentTransactionResolutionCommitDecided {
		current.CommitDecisionRecorded = true
	}
	if next == HostArgumentTransactionResolutionCommitDecided ||
		next == HostArgumentTransactionResolutionCommitted {
		// A committed outcome necessarily proves that publication occurred;
		// keep the monotonic decision marker true even when recovering from
		// Unknown whose earlier history was not available to this process.
		current.CommitDecisionRecorded = true
	}
	if next == HostArgumentTransactionResolutionAborted && current.CommitDecisionRecorded {
		return current, fmt.Errorf("%w: operation has an irreversible commit decision", ErrInvalidHostArgumentTransactionState)
	}
	if current.State != next {
		current.State = next
	}
	if resultToken != "" {
		if current.ResultToken != "" && current.ResultToken != resultToken {
			return current, ErrHostArgumentTransactionStateConflict
		}
		current.ResultToken = resultToken
	}
	existing.resolution = current
	r.operations[key] = existing
	return current, nil
}

// AdvanceFencingEpoch publishes a newly acquired recovery owner's epoch
// before that owner performs any recovery work.
func (r *MemoryHostArgumentTransactionOperationRegistry) AdvanceFencingEpoch(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string, fencingEpoch uint64) (HostArgumentTransactionResolution, error) {
	if fencingEpoch == 0 { return HostArgumentTransactionResolution{}, fmt.Errorf("%w: positive fencing epoch is required", ErrInvalidHostArgumentTransaction) }
	if err := ValidateHostArgumentTransactionRecoveryRequest(domainIdentity, operationID, requestFingerprint); err != nil { return HostArgumentTransactionResolution{}, err }
	key := hostArgumentTransactionRegistryKey{domainIdentity: strings.TrimSpace(domainIdentity), operationID: operationID}
	r.mu.Lock()
	defer r.mu.Unlock()
	currentRecord, ok := r.operations[key]
	if !ok { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionOperationNotFound }
	current := currentRecord.resolution
	if current.Fingerprint != requestFingerprint { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionFingerprintMismatch }
	if fencingEpoch < current.RecoveryFencingEpoch { return current, ErrHostArgumentTransactionMutationReceiptStaleEpoch }
	if fencingEpoch == current.RecoveryFencingEpoch { return current, nil }
	current.RecoveryFencingEpoch = fencingEpoch
	currentRecord.resolution = current
	r.operations[key] = currentRecord
	return current, nil
}

// CompareAndTransitionWithFencingEpoch atomically rejects stale recovery
// owners and persists the accepted epoch with the state transition.
func (r *MemoryHostArgumentTransactionOperationRegistry) CompareAndTransitionWithFencingEpoch(
	domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string,
	expected, next HostArgumentTransactionResolutionState, resultToken string, fencingEpoch uint64,
) (HostArgumentTransactionResolution, error) {
	if fencingEpoch == 0 { return HostArgumentTransactionResolution{}, fmt.Errorf("%w: positive fencing epoch is required", ErrInvalidHostArgumentTransaction) }
	if err := ValidateHostArgumentTransactionRecoveryRequest(domainIdentity, operationID, requestFingerprint); err != nil { return HostArgumentTransactionResolution{}, err }
	if !validHostArgumentTransactionTransition(expected, next) || next == HostArgumentTransactionResolutionAborted ||
		(resultToken != "" && next != HostArgumentTransactionResolutionCommitted) {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: %q -> %q", ErrInvalidHostArgumentTransactionState, expected, next)
	}
	key := hostArgumentTransactionRegistryKey{domainIdentity: strings.TrimSpace(domainIdentity), operationID: operationID}
	r.mu.Lock()
	defer r.mu.Unlock()
	currentRecord, ok := r.operations[key]
	if !ok { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionOperationNotFound }
	current := currentRecord.resolution
	if current.Fingerprint != requestFingerprint { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionFingerprintMismatch }
	if current.State != expected { return current, ErrHostArgumentTransactionStateConflict }
	if fencingEpoch != current.RecoveryFencingEpoch { return current, ErrHostArgumentTransactionMutationReceiptStaleEpoch }
	if current.State == HostArgumentTransactionResolutionCommitDecided { current.CommitDecisionRecorded = true }
	if next == HostArgumentTransactionResolutionCommitDecided || next == HostArgumentTransactionResolutionCommitted { current.CommitDecisionRecorded = true }
	if current.State != next { current.State = next }
	if resultToken != "" {
		if current.ResultToken != "" && current.ResultToken != resultToken { return current, ErrHostArgumentTransactionStateConflict }
		current.ResultToken = resultToken
	}
	current.RecoveryFencingEpoch = fencingEpoch
	currentRecord.resolution = current
	r.operations[key] = currentRecord
	return current, nil
}


func (r *MemoryHostArgumentTransactionOperationRegistry) ResolveUnknownHostArgumentTransactionAsAbortedWithFencingEpoch(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string, evidence HostArgumentTransactionAbortEvidence, fencingEpoch uint64) (HostArgumentTransactionResolution, error) {
	if fencingEpoch == 0 { return HostArgumentTransactionResolution{}, fmt.Errorf("%w: positive fencing epoch is required", ErrInvalidHostArgumentTransaction) }
	if err := ValidateHostArgumentTransactionRecoveryRequest(domainIdentity, operationID, requestFingerprint); err != nil { return HostArgumentTransactionResolution{}, err }
	if validateHostArgumentRecoveryText(evidence.Authority, "abort evidence authority", maxHostArgumentTransactionAbortAuthorityBytes) != nil || validateHostArgumentRecoveryText(evidence.Reference, "abort evidence reference", maxHostArgumentTransactionAbortReferenceBytes) != nil { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionAbortEvidenceRequired }
	key := hostArgumentTransactionRegistryKey{domainIdentity: strings.TrimSpace(domainIdentity), operationID: operationID}
	r.mu.Lock(); defer r.mu.Unlock()
	record, ok := r.operations[key]; if !ok { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionOperationNotFound }
	current := record.resolution
	if current.Fingerprint != requestFingerprint { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionFingerprintMismatch }
	if current.State != HostArgumentTransactionResolutionUnknown { return current, ErrHostArgumentTransactionStateConflict }
	if fencingEpoch != current.RecoveryFencingEpoch { return current, ErrHostArgumentTransactionMutationReceiptStaleEpoch }
	if current.CommitDecisionRecorded { return current, fmt.Errorf("%w: operation has an irreversible commit decision", ErrInvalidHostArgumentTransactionState) }
	if current.AbortEvidenceAuthority != "" || current.AbortEvidenceReference != "" { return current, ErrHostArgumentTransactionStateConflict }
	current.State = HostArgumentTransactionResolutionAborted
	current.AbortEvidenceAuthority, current.AbortEvidenceReference = evidence.Authority, evidence.Reference
	record.resolution = current; r.operations[key] = record
	return current, nil
}

func validHostArgumentTransactionTransition(from, to HostArgumentTransactionResolutionState) bool {
	if from == to {
		return from == HostArgumentTransactionResolutionPrepared ||
			from == HostArgumentTransactionResolutionCommitDecided ||
			from == HostArgumentTransactionResolutionCommitted ||
			from == HostArgumentTransactionResolutionAborted ||
			from == HostArgumentTransactionResolutionUnknown
	}
	switch from {
	case HostArgumentTransactionResolutionPrepared:
		return to == HostArgumentTransactionResolutionCommitDecided ||
			to == HostArgumentTransactionResolutionUnknown
	case HostArgumentTransactionResolutionCommitDecided:
		return to == HostArgumentTransactionResolutionCommitted ||
			to == HostArgumentTransactionResolutionUnknown
	case HostArgumentTransactionResolutionUnknown:
		return to == HostArgumentTransactionResolutionCommitted
	default:
		return false
	}
}


// ResolveUnknownHostArgumentTransactionAsAborted is the only supported
// Unknown -> Aborted path. The evidence is persisted in the same critical
// section as the terminal transition so a durable implementation can make
// the state change and its audit trail atomic.
func (r *MemoryHostArgumentTransactionOperationRegistry) ResolveUnknownHostArgumentTransactionAsAborted(
	domainIdentity string,
	operationID HostArgumentTransactionOperationID,
	requestFingerprint string,
	evidence HostArgumentTransactionAbortEvidence,
) (HostArgumentTransactionResolution, error) {
	if err := ValidateHostArgumentTransactionRecoveryRequest(domainIdentity, operationID, requestFingerprint); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	if validateHostArgumentRecoveryText(evidence.Authority, "abort evidence authority", maxHostArgumentTransactionAbortAuthorityBytes) != nil ||
		validateHostArgumentRecoveryText(evidence.Reference, "abort evidence reference", maxHostArgumentTransactionAbortReferenceBytes) != nil {
		return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionAbortEvidenceRequired
	}
	key := hostArgumentTransactionRegistryKey{
		domainIdentity: strings.TrimSpace(domainIdentity),
		operationID: operationID,
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	existing, ok := r.operations[key]
	if !ok {
		return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionOperationNotFound
	}
	current := existing.resolution
	if current.Fingerprint != requestFingerprint {
		return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionFingerprintMismatch
	}
	if current.State != HostArgumentTransactionResolutionUnknown { return current, ErrHostArgumentTransactionStateConflict }
	if current.RecoveryFencingEpoch > 0 { return current, ErrHostArgumentTransactionMutationReceiptStaleEpoch }
	if current.CommitDecisionRecorded {
		return current, fmt.Errorf("%w: operation has an irreversible commit decision", ErrInvalidHostArgumentTransactionState)
	}
	if current.AbortEvidenceAuthority != "" || current.AbortEvidenceReference != "" {
		return current, ErrHostArgumentTransactionStateConflict
	}
	current.State = HostArgumentTransactionResolutionAborted
	current.AbortEvidenceAuthority = evidence.Authority
	current.AbortEvidenceReference = evidence.Reference
	existing.resolution = current
	r.operations[key] = existing
	return current, nil
}

var _ HostArgumentTransactionUnknownAbortResolver = (*MemoryHostArgumentTransactionOperationRegistry)(nil)
var _ HostArgumentTransactionFencedOperationRegistry = (*MemoryHostArgumentTransactionOperationRegistry)(nil)
