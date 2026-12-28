package govba

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
)

// hostArgumentTransactionWALRegistryLocks serializes registry-level read/modify/write
// sequences across instances that share one journal path.
var hostArgumentTransactionWALRegistryLocks = struct {
	sync.Mutex
	byPath map[string]*sync.Mutex
}{byPath: make(map[string]*sync.Mutex)}

func hostArgumentTransactionWALRegistryLock(path string) *sync.Mutex {
	hostArgumentTransactionWALRegistryLocks.Lock()
	defer hostArgumentTransactionWALRegistryLocks.Unlock()
	if lock := hostArgumentTransactionWALRegistryLocks.byPath[path]; lock != nil {
		return lock
	}
	lock := &sync.Mutex{}
	hostArgumentTransactionWALRegistryLocks.byPath[path] = lock
	return lock
}

// WALHostArgumentTransactionOperationRegistry is a durable operation registry
// backed by an append-only HostArgumentTransactionRegistryWAL. Every successful
// mutation is appended and synced before it becomes visible in this instance.
// The registry refreshes from the journal before each operation so multiple
// instances in the same process observe one another's completed transitions.
//
// The WAL acquires an exclusive cross-process writer lease and uses
// process-local path coordination for handles in the same process. It does
// not atomically couple journal transitions with external Host writes.
type WALHostArgumentTransactionOperationRegistry struct {
	lock       *sync.Mutex
	mu         sync.Mutex
	wal        *HostArgumentTransactionRegistryWAL
	operations map[hostArgumentTransactionRegistryKey]HostArgumentTransactionResolution
}

// OpenWALHostArgumentTransactionOperationRegistry opens and replays a durable
// registry journal. An invalid or corrupt history causes construction to fail.
func OpenWALHostArgumentTransactionOperationRegistry(path string) (*WALHostArgumentTransactionOperationRegistry, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("%w: WAL registry path is required", ErrInvalidHostArgumentTransaction)
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("govba: resolve WAL registry path: %w", err)
	}
	wal, err := OpenHostArgumentTransactionRegistryWAL(absolute)
	if err != nil {
		return nil, err
	}
	// Use the WAL's resolved path so symlink aliases share the same registry
	// read/modify/write lock as well as the lower-level append lock.
	absolute = wal.path
	registry := &WALHostArgumentTransactionOperationRegistry{
		wal:        wal,
		lock:       hostArgumentTransactionWALRegistryLock(absolute),
		operations: make(map[hostArgumentTransactionRegistryKey]HostArgumentTransactionResolution),
	}
	if err := registry.refreshLocked(); err != nil {
		_ = wal.Close()
		return nil, err
	}
	return registry, nil
}

// Close closes the underlying journal. It is safe to call more than once.
func (r *WALHostArgumentTransactionOperationRegistry) Close() error {
	r.lock.Lock()
	defer r.lock.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.wal.Close()
}

// Reserve atomically binds an operation ID to its first request fingerprint.
// The Prepared event is synced before the reservation is returned.
func (r *WALHostArgumentTransactionOperationRegistry) Reserve(
	domainIdentity string,
	operationID HostArgumentTransactionOperationID,
	requestFingerprint string,
) (HostArgumentTransactionResolution, bool, error) {
	if err := ValidateHostArgumentTransactionRecoveryRequest(domainIdentity, operationID, requestFingerprint); err != nil {
		return HostArgumentTransactionResolution{}, false, err
	}
	domainIdentity = strings.TrimSpace(domainIdentity)
	key := hostArgumentTransactionRegistryKey{domainIdentity: domainIdentity, operationID: operationID}

	r.lock.Lock()
	defer r.lock.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.refreshLocked(); err != nil {
		return HostArgumentTransactionResolution{}, false, err
	}
	if existing, ok := r.operations[key]; ok {
		if existing.Fingerprint != requestFingerprint {
			return HostArgumentTransactionResolution{}, false, ErrHostArgumentTransactionFingerprintMismatch
		}
		return existing, false, nil
	}
	resolution := HostArgumentTransactionResolution{
		State:       HostArgumentTransactionResolutionPrepared,
		OperationID: operationID,
		Fingerprint: requestFingerprint,
	}
	record, err := NewHostArgumentTransactionRegistryRecord(domainIdentity, resolution)
	if err != nil {
		return HostArgumentTransactionResolution{}, false, err
	}
	if _, err := r.wal.Append(record); err != nil {
		return HostArgumentTransactionResolution{}, false, err
	}
	r.operations[key] = resolution
	return resolution, true, nil
}

// Get returns the latest journal-backed point-in-time operation state.
func (r *WALHostArgumentTransactionOperationRegistry) Get(
	domainIdentity string,
	operationID HostArgumentTransactionOperationID,
	requestFingerprint string,
) (HostArgumentTransactionResolution, error) {
	if err := ValidateHostArgumentTransactionRecoveryRequest(domainIdentity, operationID, requestFingerprint); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	key := hostArgumentTransactionRegistryKey{
		domainIdentity: strings.TrimSpace(domainIdentity),
		operationID: operationID,
	}
	r.lock.Lock()
	defer r.lock.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.refreshLocked(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	existing, ok := r.operations[key]
	if !ok {
		return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionOperationNotFound
	}
	if existing.Fingerprint != requestFingerprint {
		return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionFingerprintMismatch
	}
	return existing, nil
}

// CompareAndTransition appends a validated state transition before publishing
// it to readers. Generic transitions cannot resolve Unknown as Aborted because
// that transition requires auditable external evidence.
func (r *WALHostArgumentTransactionOperationRegistry) CompareAndTransition(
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
	if !validHostArgumentTransactionTransition(expected, next) ||
		next == HostArgumentTransactionResolutionAborted ||
		(resultToken != "" && next != HostArgumentTransactionResolutionCommitted) {
		return HostArgumentTransactionResolution{}, fmt.Errorf("%w: %q -> %q", ErrInvalidHostArgumentTransactionState, expected, next)
	}
	key := hostArgumentTransactionRegistryKey{
		domainIdentity: strings.TrimSpace(domainIdentity),
		operationID: operationID,
	}
	r.lock.Lock()
	defer r.lock.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.refreshLocked(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	current, ok := r.operations[key]
	if !ok {
		return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionOperationNotFound
	}
	if current.Fingerprint != requestFingerprint {
		return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionFingerprintMismatch
	}
	if current.State != expected { return current, ErrHostArgumentTransactionStateConflict }
	if current.RecoveryFencingEpoch > 0 { return current, ErrHostArgumentTransactionMutationReceiptStaleEpoch }
	if current.State == HostArgumentTransactionResolutionCommitDecided {
		current.CommitDecisionRecorded = true
	}
	if next == HostArgumentTransactionResolutionCommitDecided ||
		next == HostArgumentTransactionResolutionCommitted {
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
	record, err := NewHostArgumentTransactionRegistryRecord(key.domainIdentity, current)
	if err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	if _, err := r.wal.Append(record); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	r.operations[key] = current
	return current, nil
}

// AdvanceFencingEpoch durably publishes a newly acquired owner's epoch
// as a same-state WAL event before recovery work starts.
func (r *WALHostArgumentTransactionOperationRegistry) AdvanceFencingEpoch(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string, fencingEpoch uint64) (HostArgumentTransactionResolution, error) {
	if fencingEpoch == 0 { return HostArgumentTransactionResolution{}, fmt.Errorf("%w: positive fencing epoch is required", ErrInvalidHostArgumentTransaction) }
	if err := ValidateHostArgumentTransactionRecoveryRequest(domainIdentity, operationID, requestFingerprint); err != nil { return HostArgumentTransactionResolution{}, err }
	key := hostArgumentTransactionRegistryKey{domainIdentity: strings.TrimSpace(domainIdentity), operationID: operationID}
	r.lock.Lock()
	defer r.lock.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.refreshLocked(); err != nil { return HostArgumentTransactionResolution{}, err }
	current, ok := r.operations[key]
	if !ok { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionOperationNotFound }
	if current.Fingerprint != requestFingerprint { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionFingerprintMismatch }
	if fencingEpoch < current.RecoveryFencingEpoch { return current, ErrHostArgumentTransactionMutationReceiptStaleEpoch }
	if fencingEpoch == current.RecoveryFencingEpoch { return current, nil }
	current.RecoveryFencingEpoch = fencingEpoch
	record, err := NewHostArgumentTransactionRegistryRecord(key.domainIdentity, current)
	if err != nil { return HostArgumentTransactionResolution{}, err }
	if _, err := r.wal.Append(record); err != nil { return HostArgumentTransactionResolution{}, err }
	r.operations[key] = current
	return current, nil
}

// CompareAndTransitionWithFencingEpoch appends the owner epoch and state
// in one checksummed, synced WAL event. A delayed owner cannot overwrite a
// record already advanced by a newer recovery epoch.
func (r *WALHostArgumentTransactionOperationRegistry) CompareAndTransitionWithFencingEpoch(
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
	r.lock.Lock()
	defer r.lock.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.refreshLocked(); err != nil { return HostArgumentTransactionResolution{}, err }
	current, ok := r.operations[key]
	if !ok { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionOperationNotFound }
	if current.Fingerprint != requestFingerprint { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionFingerprintMismatch }
	// Check the fencing epoch before the expected state. A successor may
	// advance both epoch and state; a delayed predecessor must still be
	// classified as stale rather than as an ordinary state conflict.
	if fencingEpoch != current.RecoveryFencingEpoch { return current, ErrHostArgumentTransactionMutationReceiptStaleEpoch }
	if current.State != expected { return current, ErrHostArgumentTransactionStateConflict }
	if current.State == HostArgumentTransactionResolutionCommitDecided { current.CommitDecisionRecorded = true }
	if next == HostArgumentTransactionResolutionCommitDecided || next == HostArgumentTransactionResolutionCommitted { current.CommitDecisionRecorded = true }
	if current.State != next { current.State = next }
	if resultToken != "" {
		if current.ResultToken != "" && current.ResultToken != resultToken { return current, ErrHostArgumentTransactionStateConflict }
		current.ResultToken = resultToken
	}
	current.RecoveryFencingEpoch = fencingEpoch
	record, err := NewHostArgumentTransactionRegistryRecord(key.domainIdentity, current)
	if err != nil { return HostArgumentTransactionResolution{}, err }
	if _, err := r.wal.Append(record); err != nil { return HostArgumentTransactionResolution{}, err }
	r.operations[key] = current
	return current, nil
}

// ResolveUnknownHostArgumentTransactionAsAborted records authoritative abort
// evidence in the same WAL event as the terminal transition.
func (r *WALHostArgumentTransactionOperationRegistry) ResolveUnknownHostArgumentTransactionAsAborted(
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
	r.lock.Lock()
	defer r.lock.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.refreshLocked(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	current, ok := r.operations[key]
	if !ok {
		return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionOperationNotFound
	}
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
	record, err := NewHostArgumentTransactionRegistryRecord(key.domainIdentity, current)
	if err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	if _, err := r.wal.Append(record); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	r.operations[key] = current
	return current, nil
}

func (r *WALHostArgumentTransactionOperationRegistry) refreshLocked() error {
	records, err := r.wal.CurrentRecords()
	if err != nil {
		return err
	}
	operations := make(map[hostArgumentTransactionRegistryKey]HostArgumentTransactionResolution, len(records))
	for _, record := range records {
		key := hostArgumentTransactionRegistryKey{
			domainIdentity: record.DomainIdentity,
			operationID:    record.Resolution.OperationID,
		}
		operations[key] = record.Resolution
	}
	r.operations = operations
	return nil
}


func (r *WALHostArgumentTransactionOperationRegistry) ResolveUnknownHostArgumentTransactionAsAbortedWithFencingEpoch(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string, evidence HostArgumentTransactionAbortEvidence, fencingEpoch uint64) (HostArgumentTransactionResolution, error) {
	if fencingEpoch == 0 { return HostArgumentTransactionResolution{}, fmt.Errorf("%w: positive fencing epoch is required", ErrInvalidHostArgumentTransaction) }
	if err := ValidateHostArgumentTransactionRecoveryRequest(domainIdentity, operationID, requestFingerprint); err != nil { return HostArgumentTransactionResolution{}, err }
	if validateHostArgumentRecoveryText(evidence.Authority, "abort evidence authority", maxHostArgumentTransactionAbortAuthorityBytes) != nil || validateHostArgumentRecoveryText(evidence.Reference, "abort evidence reference", maxHostArgumentTransactionAbortReferenceBytes) != nil { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionAbortEvidenceRequired }
	key := hostArgumentTransactionRegistryKey{domainIdentity: strings.TrimSpace(domainIdentity), operationID: operationID}
	r.lock.Lock(); defer r.lock.Unlock()
	r.mu.Lock(); defer r.mu.Unlock()
	if err := r.refreshLocked(); err != nil { return HostArgumentTransactionResolution{}, err }
	current, ok := r.operations[key]; if !ok { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionOperationNotFound }
	if current.Fingerprint != requestFingerprint { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionFingerprintMismatch }
	if current.State != HostArgumentTransactionResolutionUnknown { return current, ErrHostArgumentTransactionStateConflict }
	if fencingEpoch != current.RecoveryFencingEpoch { return current, ErrHostArgumentTransactionMutationReceiptStaleEpoch }
	if current.CommitDecisionRecorded { return current, fmt.Errorf("%w: operation has an irreversible commit decision", ErrInvalidHostArgumentTransactionState) }
	if current.AbortEvidenceAuthority != "" || current.AbortEvidenceReference != "" { return current, ErrHostArgumentTransactionStateConflict }
	current.State = HostArgumentTransactionResolutionAborted
	current.AbortEvidenceAuthority, current.AbortEvidenceReference = evidence.Authority, evidence.Reference
	record, err := NewHostArgumentTransactionRegistryRecord(key.domainIdentity, current); if err != nil { return HostArgumentTransactionResolution{}, err }
	if _, err := r.wal.Append(record); err != nil { return HostArgumentTransactionResolution{}, err }
	r.operations[key] = current
	return current, nil
}

var _ HostArgumentTransactionOperationRegistry = (*WALHostArgumentTransactionOperationRegistry)(nil)
var _ HostArgumentTransactionUnknownAbortResolver = (*WALHostArgumentTransactionOperationRegistry)(nil)
var _ HostArgumentTransactionFencedOperationRegistry = (*WALHostArgumentTransactionOperationRegistry)(nil)
