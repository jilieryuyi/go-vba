package govba

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ErrHostArgumentTransactionMutationBatchRecoveryOwned means another recovery
// process currently owns this operation's mutation-batch recovery lease.
var ErrHostArgumentTransactionMutationBatchRecoveryOwned = errors.New("govba: mutation batch recovery is owned by another process")

// HostArgumentTransactionMutationBatchRecoveryLease is held across all Host
// observations, mutations, receipt writes, and commit-decision publication.
type HostArgumentTransactionMutationBatchRecoveryLease interface {
	Release() error
}

// HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider exposes the
// unforgeable owner token to adapters that enforce lease ownership at the Host boundary.
type HostArgumentTransactionMutationBatchRecoveryLeaseTokenProvider interface {
	OwnershipToken() string
}

// HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider exposes the
// durable, monotonically increasing fencing epoch assigned to an acquisition.
type HostArgumentTransactionMutationBatchRecoveryLeaseEpochProvider interface {
	FencingEpoch() uint64
}

// HostArgumentTransactionMutationBatchRecoveryLeaseStore serializes recovery
// by operation identity. Durable implementations must be shared by every
// process that can mutate the same Host domain.
type HostArgumentTransactionMutationBatchRecoveryLeaseStore interface {
	Acquire(context.Context, HostArgumentTransactionOperationRequest) (HostArgumentTransactionMutationBatchRecoveryLease, error)
}

type hostArgumentTransactionMutationBatchRecoveryLeaseRecord struct {
	Version     int    `json:"version"`
	Domain      string `json:"domain"`
	OperationID string `json:"operation_id"`
	Fingerprint string `json:"fingerprint"`
	PID         int    `json:"pid"`
	Hostname    string `json:"hostname"`
	Token       string `json:"token"`
	Epoch       uint64 `json:"epoch"`
	CreatedAt   string `json:"created_at"`
}

type FileHostArgumentTransactionMutationBatchRecoveryLeaseStore struct {
	root string
}

type fileHostArgumentTransactionMutationBatchRecoveryLease struct {
	path string
	data []byte
	token string
	epoch uint64
	mu sync.Mutex
	released bool
}

// OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore opens a
// directory-backed, cross-process operation lease store. Lease files are
// created with O_EXCL and are never reclaimed automatically after a crash.
func OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root string) (*FileHostArgumentTransactionMutationBatchRecoveryLeaseStore, error) {
	if root == "" { return nil, fmt.Errorf("%w: recovery lease directory is required", ErrInvalidHostArgumentTransaction) }
	absolute, err := filepath.Abs(root)
	if err != nil { return nil, fmt.Errorf("govba: resolve recovery lease directory: %w", err) }
	if err := os.MkdirAll(absolute, 0700); err != nil { return nil, fmt.Errorf("govba: create recovery lease directory: %w", err) }
	return &FileHostArgumentTransactionMutationBatchRecoveryLeaseStore{root: absolute}, nil
}

func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) leasePath(request HostArgumentTransactionOperationRequest) string {
	key := sha256.Sum256([]byte(request.DomainIdentity + "\x00" + string(request.OperationID)))
	return filepath.Join(s.root, hex.EncodeToString(key[:]) + ".recovery-lock")
}


// acquireFileHostArgumentTransactionRecoveryGate obtains an operation-scoped
// cross-process gate using atomic directory creation. It deliberately does
// not expire or steal an existing gate: a crash leaves a fail-closed gate
// that requires operator verification and manual removal.
type hostArgumentTransactionRecoveryGateOwner struct {
	Version int `json:"version"`
	PID int `json:"pid"`
	Hostname string `json:"hostname"`
	Token string `json:"token"`
	CreatedAt string `json:"created_at"`
}

// acquireFileHostArgumentTransactionRecoveryGate obtains an operation-scoped
// cross-process gate. Owner metadata is diagnostic only; it never authorizes
// automatic expiry or stale-owner reclamation.
func acquireFileHostArgumentTransactionRecoveryGate(leasePath string) (func() error, error) {
	gatePath := leasePath + ".gate"
	retiredGates, err := filepath.Glob(gatePath + ".released-*")
	if err != nil { return nil, fmt.Errorf("govba: inspect retired recovery gates: %w", err) }
	if len(retiredGates) != 0 {
		return nil, fmt.Errorf("%w: incomplete retired recovery gate requires operator inspection: %s", ErrHostArgumentTransactionMutationBatchRecoveryOwned, retiredGates[0])
	}
	if err := os.Mkdir(gatePath, 0700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("%w: recovery transition gate is already held: %s", ErrHostArgumentTransactionMutationBatchRecoveryOwned, gatePath)
		}
		return nil, fmt.Errorf("govba: create recovery transition gate %s: %w", gatePath, err)
	}
	cleanupGate := func() {
		_ = os.Remove(filepath.Join(gatePath, "owner.json"))
		_ = os.Remove(gatePath)
		_ = syncWALSnapshotDirectory(filepath.Dir(leasePath))
	}
	token := make([]byte, 24)
	if _, err := rand.Read(token); err != nil {
		cleanupGate()
		return nil, fmt.Errorf("govba: generate recovery transition gate token: %w", err)
	}
	hostname, _ := os.Hostname()
	owner := hostArgumentTransactionRecoveryGateOwner{
		Version: 1, PID: os.Getpid(), Hostname: hostname,
		Token: hex.EncodeToString(token), CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	ownerData, err := json.Marshal(owner)
	if err != nil {
		cleanupGate()
		return nil, fmt.Errorf("govba: encode recovery transition gate owner: %w", err)
	}
	ownerPath := filepath.Join(gatePath, "owner.json")
	ownerFile, err := os.OpenFile(ownerPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		cleanupGate()
		return nil, fmt.Errorf("govba: create recovery transition gate owner record: %w", err)
	}
	if err := writeAll(ownerFile, ownerData); err != nil {
		_ = ownerFile.Close()
		cleanupGate()
		return nil, fmt.Errorf("govba: write recovery transition gate owner: %w", err)
	}
	if err := ownerFile.Sync(); err != nil {
		_ = ownerFile.Close()
		cleanupGate()
		return nil, fmt.Errorf("govba: sync recovery transition gate owner: %w", err)
	}
	if err := ownerFile.Close(); err != nil {
		cleanupGate()
		return nil, fmt.Errorf("govba: close recovery transition gate owner: %w", err)
	}
	if err := syncWALSnapshotDirectory(gatePath); err != nil {
		cleanupGate()
		return nil, fmt.Errorf("govba: persist recovery transition gate owner: %w", err)
	}
	if err := syncWALSnapshotDirectory(filepath.Dir(leasePath)); err != nil {
		cleanupGate()
		return nil, fmt.Errorf("govba: persist recovery transition gate: %w", err)
	}
	// Keep retry state in memory. A failed directory sync must not be
	// consumed by sync.Once: callers need to be able to retry the durability
	// barrier without losing ownership evidence.
	var releaseMu sync.Mutex
	ownerRemoved := false
	gateRemoved := false
	return func() error {
		releaseMu.Lock()
		defer releaseMu.Unlock()
		if gateRemoved {
			if err := syncWALSnapshotDirectory(filepath.Dir(leasePath)); err != nil {
				return fmt.Errorf("govba: retry recovery transition gate parent sync: %w", err)
			}
			return nil
		}
		if !ownerRemoved {
			current, err := os.ReadFile(ownerPath)
			if err != nil {
				return fmt.Errorf("govba: read recovery transition gate owner: %w", err)
			}
			if !bytes.Equal(current, ownerData) {
				return fmt.Errorf("govba: recovery transition gate owner changed; refusing removal: %s", gatePath)
			}
			if err := os.Remove(ownerPath); err != nil {
				return fmt.Errorf("govba: remove recovery transition gate owner: %w", err)
			}
			ownerRemoved = true
		}
		if err := syncWALSnapshotDirectory(gatePath); err != nil {
			return fmt.Errorf("govba: persist recovery transition gate owner removal: %w", err)
		}
		// Keep the active gate pathname present until the directory is empty.
		// A crash before Remove leaves an empty gate that blocks new owners.
		if err := os.Remove(gatePath); err != nil {
			return fmt.Errorf("govba: remove recovery transition gate: %w", err)
		}
		gateRemoved = true
		if err := syncWALSnapshotDirectory(filepath.Dir(leasePath)); err != nil {
			return fmt.Errorf("govba: persist recovery transition gate removal: %w", err)
		}
		return nil
	}, nil
}

func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) Acquire(ctx context.Context, request HostArgumentTransactionOperationRequest) (result HostArgumentTransactionMutationBatchRecoveryLease, retErr error) {
	if s == nil || s.root == "" || ctx == nil {
		return nil, fmt.Errorf("%w: lease store and context are required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil { return nil, err }
	if err := ctx.Err(); err != nil { return nil, err }

	path := s.leasePath(request)
	releaseGate, err := acquireFileHostArgumentTransactionRecoveryGate(path)
	if err != nil { return nil, err }
	defer func() {
		if gateErr := releaseGate(); gateErr != nil {
			result = nil
			retErr = errors.Join(retErr, gateErr)
		}
	}()
	if err := ctx.Err(); err != nil { return nil, err }

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			existing, readErr := os.ReadFile(path)
			if readErr != nil { return nil, fmt.Errorf("%w: %s (cannot read marker: %v)", ErrHostArgumentTransactionMutationBatchRecoveryOwned, path, readErr) }
			return nil, fmt.Errorf("%w: %s (%s)", ErrHostArgumentTransactionMutationBatchRecoveryOwned, path, string(existing))
		}
		return nil, fmt.Errorf("govba: create mutation batch recovery lease: %w", err)
	}
	cleanup := func() { _ = file.Close(); _ = os.Remove(path); _ = syncWALSnapshotDirectory(s.root) }
	token := make([]byte, 24)
	if _, err := rand.Read(token); err != nil { cleanup(); return nil, fmt.Errorf("govba: create recovery lease token: %w", err) }
	epoch, err := incrementHostArgumentTransactionMutationBatchRecoveryEpoch(s.root, request)
	if err != nil { cleanup(); return nil, err }
	hostname, _ := os.Hostname()
	record := hostArgumentTransactionMutationBatchRecoveryLeaseRecord{
		Version: 2, Domain: request.DomainIdentity, OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint, PID: os.Getpid(), Hostname: hostname,
		Token: hex.EncodeToString(token), Epoch: epoch, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	data, err := json.Marshal(record)
	if err != nil { cleanup(); return nil, fmt.Errorf("govba: encode recovery lease: %w", err) }
	if err := writeAll(file, data); err != nil { cleanup(); return nil, fmt.Errorf("govba: write recovery lease: %w", err) }
	if err := file.Sync(); err != nil { cleanup(); return nil, fmt.Errorf("govba: sync recovery lease: %w", err) }
	if err := file.Close(); err != nil { _ = os.Remove(path); _ = syncWALSnapshotDirectory(s.root); return nil, fmt.Errorf("govba: close recovery lease: %w", err) }
	if err := syncWALSnapshotDirectory(s.root); err != nil { _ = os.Remove(path); _ = syncWALSnapshotDirectory(s.root); return nil, fmt.Errorf("govba: persist recovery lease directory entry: %w", err) }
	lease := &fileHostArgumentTransactionMutationBatchRecoveryLease{path:path, data:data, token:hex.EncodeToString(token), epoch:epoch}
	if err := ctx.Err(); err != nil { return nil, errors.Join(err, lease.Release()) }
	return lease, nil
}

func (l *fileHostArgumentTransactionMutationBatchRecoveryLease) Release() (retErr error) {
	if l == nil { return nil }
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.released { return nil }

	releaseGate, err := acquireFileHostArgumentTransactionRecoveryGate(l.path)
	if err != nil { return err }
	gateReleased := false
	defer func() {
		if !gateReleased { retErr = errors.Join(retErr, releaseGate()) }
	}()

	current, err := os.ReadFile(l.path)
	if errors.Is(err, os.ErrNotExist) {
		if err := syncWALSnapshotDirectory(filepath.Dir(l.path)); err != nil {
			return fmt.Errorf("govba: persist missing recovery lease marker: %w", err)
		}
		if err := releaseGate(); err != nil { return err }
		gateReleased = true
		l.released = true
		return nil
	}
	if err != nil { return fmt.Errorf("govba: read recovery lease before release: %w", err) }
	if !bytes.Equal(current, l.data) { return fmt.Errorf("govba: recovery lease marker changed; refusing to remove %s", l.path) }
	if err := os.Remove(l.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("govba: remove recovery lease: %w", err)
	}
	if err := syncWALSnapshotDirectory(filepath.Dir(l.path)); err != nil {
		return fmt.Errorf("govba: persist recovery lease removal: %w", err)
	}
	if err := releaseGate(); err != nil { return err }
	gateReleased = true
	l.released = true
	return nil
}

// RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease removes
// a crash-left lease only after an operator or supervisor has independently
// proved that its owner is stopped and cannot resume. PID liveness is never
// inferred here; verification is an auditable caller-supplied record.
func RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(
	store *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore,
	request HostArgumentTransactionOperationRequest,
	verification string,
) (retErr error) {
	if store == nil || store.root == "" || verification == "" {
		return fmt.Errorf("%w: lease store and explicit stale-owner verification are required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil { return err }
	path := store.leasePath(request)
	releaseGate, err := acquireFileHostArgumentTransactionRecoveryGate(path)
	if err != nil { return err }
	defer func() { retErr = errors.Join(retErr, releaseGate()) }()
	data, err := os.ReadFile(path)
	if err != nil { return err }
	var record hostArgumentTransactionMutationBatchRecoveryLeaseRecord
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&record); err != nil {
		return fmt.Errorf("govba: invalid recovery lease marker; refusing stale cleanup: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("govba: trailing recovery lease marker data; refusing stale cleanup")
	}
	if (record.Version != 1 && record.Version != 2) || record.Domain != request.DomainIdentity ||
		record.OperationID != string(request.OperationID) || record.Fingerprint != request.Fingerprint ||
		record.Token == "" || (record.Version == 2 && record.Epoch == 0) {
		return fmt.Errorf("govba: recovery lease marker identity mismatch; refusing stale cleanup")
	}
	// Claim the exact marker with an atomic same-directory rename. If another
	// process replaced the path after our read, the quarantined bytes will not
	// match and must be restored without overwriting a newly acquired lease.
	quarantine, err := newStaleRecoveryLeaseQuarantinePath(store.root)
	if err != nil { return err }
	if err := os.Rename(path, quarantine); err != nil {
		return fmt.Errorf("govba: claim stale recovery lease marker: %w", err)
	}
	claimed, err := os.ReadFile(quarantine)
	if err != nil {
		return errors.Join(fmt.Errorf("govba: read quarantined recovery lease: %w", err), restoreStaleRecoveryLeaseQuarantine(quarantine, path))
	}
	if !bytes.Equal(claimed, data) {
		restoreErr := restoreStaleRecoveryLeaseQuarantine(quarantine, path)
		return errors.Join(fmt.Errorf("govba: recovery lease marker changed during stale cleanup; refusing removal"), restoreErr)
	}
	if err := syncWALSnapshotDirectory(filepath.Dir(path)); err != nil {
		return fmt.Errorf("govba: persist stale recovery lease quarantine: %w", err)
	}
	// The quarantined file is now the exact marker we validated. Persist its
	// audit before unlinking it; a failed audit leaves the marker recoverable
	// in quarantine rather than risking deletion without an audit trail.
	if err := persistVerifiedStaleRecoveryLeaseAudit(store.root, request, claimed, verification); err != nil {
		return fmt.Errorf("govba: persist stale recovery lease audit (marker retained at %s): %w", quarantine, err)
	}
	if err := os.Remove(quarantine); err != nil { return fmt.Errorf("govba: remove quarantined stale recovery lease %s: %w", quarantine, err) }
	if err := syncWALSnapshotDirectory(filepath.Dir(path)); err != nil { return fmt.Errorf("govba: persist stale recovery lease removal: %w", err) }
	return nil
}

// newStaleRecoveryLeaseQuarantinePath reserves a unique name in the lease
// directory. The placeholder is removed before the atomic rename claims the
// active marker; the random name makes collisions negligible.
func newStaleRecoveryLeaseQuarantinePath(root string) (string, error) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil { return "", fmt.Errorf("govba: generate stale lease quarantine identifier: %w", err) }
	path := filepath.Join(root, ".stale-lease-"+hex.EncodeToString(nonce)+".quarantine")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil { return "", fmt.Errorf("govba: reserve stale lease quarantine path: %w", err) }
	if err := file.Close(); err != nil { _ = os.Remove(path); return "", fmt.Errorf("govba: close stale lease quarantine reservation: %w", err) }
	if err := os.Remove(path); err != nil { return "", fmt.Errorf("govba: release stale lease quarantine reservation: %w", err) }
	return path, nil
}

// restoreStaleRecoveryLeaseQuarantine restores a marker only when the active
// path is still absent. A hard link provides no-replace semantics: it cannot
// overwrite a lease acquired while the marker was quarantined. If linking is
// unsupported or another owner already created the path, retain quarantine.
func restoreStaleRecoveryLeaseQuarantine(quarantine, activePath string) error {
	if err := os.Link(quarantine, activePath); err != nil {
		return fmt.Errorf("govba: cannot safely restore quarantined recovery lease %s (retained): %w", quarantine, err)
	}
	if err := os.Remove(quarantine); err != nil {
		return fmt.Errorf("govba: restored recovery lease but could not remove quarantine %s: %w", quarantine, err)
	}
	if err := syncWALSnapshotDirectory(filepath.Dir(activePath)); err != nil {
		return fmt.Errorf("govba: persist restored recovery lease: %w", err)
	}
	return nil
}

type hostArgumentTransactionStaleRecoveryLeaseAudit struct {
	Version      int    `json:"version"`
	Domain       string `json:"domain"`
	OperationID  string `json:"operation_id"`
	Fingerprint  string `json:"fingerprint"`
	MarkerSHA256 string `json:"marker_sha256"`
	Verification string `json:"verification"`
	RecordedAt   string `json:"recorded_at"`
}

func persistVerifiedStaleRecoveryLeaseAudit(root string, request HostArgumentTransactionOperationRequest, marker []byte, verification string) error {
	markerDigest := sha256.Sum256(marker)
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil { return fmt.Errorf("generate audit identifier: %w", err) }
	path := filepath.Join(root, "stale-lease-cleanup-"+hex.EncodeToString(nonce)+".json")
	record := hostArgumentTransactionStaleRecoveryLeaseAudit{
		Version: 1, Domain: request.DomainIdentity, OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint, MarkerSHA256: hex.EncodeToString(markerDigest[:]),
		Verification: verification, RecordedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	data, err := json.Marshal(record)
	if err != nil { return fmt.Errorf("encode audit record: %w", err) }
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil { return fmt.Errorf("create audit record: %w", err) }
	if err := writeAll(file, data); err != nil { _ = file.Close(); _ = os.Remove(path); return fmt.Errorf("write audit record: %w", err) }
	if err := file.Sync(); err != nil { _ = file.Close(); _ = os.Remove(path); return fmt.Errorf("sync audit record: %w", err) }
	if err := file.Close(); err != nil { _ = os.Remove(path); return fmt.Errorf("close audit record: %w", err) }
	if err := syncWALSnapshotDirectory(root); err != nil { return fmt.Errorf("sync audit directory: %w", err) }
	return nil
}

// OwnershipToken is unique to this acquired lease instance. It is not a
// monotonically increasing fencing epoch; adapters must validate it against
// the currently active owner record before accepting a mutation.
func (l *fileHostArgumentTransactionMutationBatchRecoveryLease) OwnershipToken() string {
	if l == nil { return "" }
	return l.token
}

// FencingEpoch returns the persistent epoch allocated while this operation's
// exclusive lease marker was held. Epochs are never reused, including when a
// process crashes after allocating one but before publishing its lease record.
func (l *fileHostArgumentTransactionMutationBatchRecoveryLease) FencingEpoch() uint64 {
	if l == nil { return 0 }
	return l.epoch
}

func hostArgumentTransactionMutationBatchRecoveryEpochPath(root string, request HostArgumentTransactionOperationRequest) string {
	key := sha256.Sum256([]byte(request.DomainIdentity + "\x00" + string(request.OperationID)))
	return filepath.Join(root, hex.EncodeToString(key[:]) + ".recovery-epoch")
}

func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) ValidateActiveRecoveryLease(ctx context.Context, request HostArgumentTransactionOperationRequest, token string, epoch uint64) error {
	if s == nil || s.root == "" || ctx == nil || token == "" || epoch == 0 {
		return fmt.Errorf("%w: lease store, context, token, and epoch are required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil { return err }
	if err := ctx.Err(); err != nil { return err }
	data, err := os.ReadFile(s.leasePath(request))
	if err != nil { return fmt.Errorf("%w: active recovery lease is unavailable: %v", ErrHostArgumentTransactionMutationReceiptStaleEpoch, err) }
	var record hostArgumentTransactionMutationBatchRecoveryLeaseRecord
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&record); err != nil { return fmt.Errorf("%w: invalid active recovery lease record: %v", ErrHostArgumentTransactionMutationReceiptStaleEpoch, err) }
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF { return fmt.Errorf("%w: trailing active recovery lease data", ErrHostArgumentTransactionMutationReceiptStaleEpoch) }
	if record.Version != 2 || record.Domain != request.DomainIdentity || record.OperationID != string(request.OperationID) ||
		record.Fingerprint != request.Fingerprint || record.Token != token || record.Epoch != epoch {
		return ErrHostArgumentTransactionMutationReceiptStaleEpoch
	}
	if err := ctx.Err(); err != nil { return err }
	return nil
}

func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) CurrentFencingEpoch(ctx context.Context, request HostArgumentTransactionOperationRequest) (uint64, error) {
	if s == nil || s.root == "" || ctx == nil { return 0, fmt.Errorf("%w: lease store and context are required", ErrInvalidHostArgumentTransaction) }
	if err := request.Validate(); err != nil { return 0, err }
	if err := ctx.Err(); err != nil { return 0, err }
	data, err := os.ReadFile(hostArgumentTransactionMutationBatchRecoveryEpochPath(s.root, request))
	if errors.Is(err, os.ErrNotExist) { return 0, nil }
	if err != nil { return 0, fmt.Errorf("govba: read current recovery fencing epoch: %w", err) }
	if len(data) != 8 { return 0, fmt.Errorf("govba: corrupt recovery fencing epoch counter") }
	epoch := binary.BigEndian.Uint64(data)
	if epoch == 0 { return 0, fmt.Errorf("govba: corrupt zero recovery fencing epoch counter") }
	if err := ctx.Err(); err != nil { return 0, err }
	return epoch, nil
}

func incrementHostArgumentTransactionMutationBatchRecoveryEpoch(root string, request HostArgumentTransactionOperationRequest) (uint64, error) {
	path := hostArgumentTransactionMutationBatchRecoveryEpochPath(root, request)
	var current uint64
	data, err := os.ReadFile(path)
	if err == nil {
		if len(data) != 8 { return 0, fmt.Errorf("govba: corrupt recovery fencing epoch file %s", path) }
		current = binary.BigEndian.Uint64(data)
		if current == 0 { return 0, fmt.Errorf("govba: corrupt zero recovery fencing epoch file %s", path) }
	} else if !errors.Is(err, os.ErrNotExist) {
		return 0, fmt.Errorf("govba: read recovery fencing epoch: %w", err)
	}
	if current == ^uint64(0) { return 0, fmt.Errorf("govba: recovery fencing epoch exhausted for operation %q", request.OperationID) }
	next := current + 1
	encoded := make([]byte, 8)
	binary.BigEndian.PutUint64(encoded, next)
	tmp, err := os.CreateTemp(root, ".recovery-epoch-*")
	if err != nil { return 0, fmt.Errorf("govba: create recovery fencing epoch temp file: %w", err) }
	tmpPath := tmp.Name()
	cleanup := func() { _ = tmp.Close(); _ = os.Remove(tmpPath) }
	if err := tmp.Chmod(0600); err != nil { cleanup(); return 0, err }
	if err := writeAll(tmp, encoded); err != nil { cleanup(); return 0, fmt.Errorf("govba: write recovery fencing epoch: %w", err) }
	if err := tmp.Sync(); err != nil { cleanup(); return 0, fmt.Errorf("govba: sync recovery fencing epoch: %w", err) }
	if err := tmp.Close(); err != nil { _ = os.Remove(tmpPath); return 0, fmt.Errorf("govba: close recovery fencing epoch: %w", err) }
	if err := os.Rename(tmpPath, path); err != nil { _ = os.Remove(tmpPath); return 0, fmt.Errorf("govba: publish recovery fencing epoch: %w", err) }
	if err := syncWALSnapshotDirectory(root); err != nil { return 0, fmt.Errorf("govba: persist recovery fencing epoch: %w", err) }
	return next, nil
}
