package govba

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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

// HostArgumentTransactionMutationBatchRecoveryLeaseStore serializes recovery
// by operation identity. Durable implementations must be shared by every
// process that can mutate the same Host domain.
type HostArgumentTransactionMutationBatchRecoveryLeaseStore interface {
	Acquire(context.Context, HostArgumentTransactionOperationRequest) (HostArgumentTransactionMutationBatchRecoveryLease, error)
}

type hostArgumentTransactionMutationBatchRecoveryLeaseRecord struct {
	Version int    `json:"version"`
	Domain string `json:"domain"`
	OperationID string `json:"operation_id"`
	Fingerprint string `json:"fingerprint"`
	PID int `json:"pid"`
	Hostname string `json:"hostname"`
	Token string `json:"token"`
	CreatedAt string `json:"created_at"`
}

type FileHostArgumentTransactionMutationBatchRecoveryLeaseStore struct {
	root string
}

type fileHostArgumentTransactionMutationBatchRecoveryLease struct {
	path string
	data []byte
	token string
	once sync.Once
	releaseErr error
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

func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) Acquire(ctx context.Context, request HostArgumentTransactionOperationRequest) (HostArgumentTransactionMutationBatchRecoveryLease, error) {
	if s == nil || s.root == "" || ctx == nil {
		return nil, fmt.Errorf("%w: lease store and context are required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil { return nil, err }
	if err := ctx.Err(); err != nil { return nil, err }
	token := make([]byte, 24)
	if _, err := rand.Read(token); err != nil { return nil, fmt.Errorf("govba: create recovery lease token: %w", err) }
	hostname, _ := os.Hostname()
	record := hostArgumentTransactionMutationBatchRecoveryLeaseRecord{
		Version: 1, Domain: request.DomainIdentity, OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint, PID: os.Getpid(), Hostname: hostname,
		Token: hex.EncodeToString(token), CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	data, err := json.Marshal(record)
	if err != nil { return nil, fmt.Errorf("govba: encode recovery lease: %w", err) }
	path := s.leasePath(request)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			existing, readErr := os.ReadFile(path)
			if readErr != nil { return nil, fmt.Errorf("%w: %s (cannot read marker: %v)", ErrHostArgumentTransactionMutationBatchRecoveryOwned, path, readErr) }
			return nil, fmt.Errorf("%w: %s (%s)", ErrHostArgumentTransactionMutationBatchRecoveryOwned, path, string(existing))
		}
		return nil, fmt.Errorf("govba: create mutation batch recovery lease: %w", err)
	}
	cleanup := func() { _ = file.Close(); _ = os.Remove(path) }
	if err := writeAll(file, data); err != nil { cleanup(); return nil, fmt.Errorf("govba: write recovery lease: %w", err) }
	if err := file.Sync(); err != nil { cleanup(); return nil, fmt.Errorf("govba: sync recovery lease: %w", err) }
	if err := file.Close(); err != nil { _ = os.Remove(path); return nil, fmt.Errorf("govba: close recovery lease: %w", err) }
	if err := syncWALSnapshotDirectory(s.root); err != nil { _ = os.Remove(path); return nil, fmt.Errorf("govba: persist recovery lease directory entry: %w", err) }
	if err := ctx.Err(); err != nil {
		lease := &fileHostArgumentTransactionMutationBatchRecoveryLease{path:path, data:data, token:hex.EncodeToString(token)}
		return nil, errors.Join(err, lease.Release())
	}
	return &fileHostArgumentTransactionMutationBatchRecoveryLease{path:path, data:data, token:hex.EncodeToString(token)}, nil
}

func (l *fileHostArgumentTransactionMutationBatchRecoveryLease) Release() error {
	if l == nil { return nil }
	l.once.Do(func() {
		current, err := os.ReadFile(l.path)
		if errors.Is(err, os.ErrNotExist) {
			l.releaseErr = syncWALSnapshotDirectory(filepath.Dir(l.path))
			return
		}
		if err != nil { l.releaseErr = fmt.Errorf("govba: read recovery lease before release: %w", err); return }
		if !bytes.Equal(current, l.data) { l.releaseErr = fmt.Errorf("govba: recovery lease marker changed; refusing to remove %s", l.path); return }
		if err := os.Remove(l.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			l.releaseErr = fmt.Errorf("govba: remove recovery lease: %w", err); return
		}
		if err := syncWALSnapshotDirectory(filepath.Dir(l.path)); err != nil {
			l.releaseErr = fmt.Errorf("govba: persist recovery lease removal: %w", err)
		}
	})
	return l.releaseErr
}

// RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease removes
// a crash-left lease only after an operator or supervisor has independently
// proved that its owner is stopped and cannot resume. PID liveness is never
// inferred here; verification is an auditable caller-supplied record.
func RemoveVerifiedStaleHostArgumentTransactionMutationBatchRecoveryLease(
	store *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore,
	request HostArgumentTransactionOperationRequest,
	verification string,
) error {
	if store == nil || store.root == "" || verification == "" {
		return fmt.Errorf("%w: lease store and explicit stale-owner verification are required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil { return err }
	path := store.leasePath(request)
	data, err := os.ReadFile(path)
	if err != nil { return err }
	var record hostArgumentTransactionMutationBatchRecoveryLeaseRecord
	if err := json.Unmarshal(data, &record); err == nil {
		if record.Version != 1 || record.Domain != request.DomainIdentity ||
			record.OperationID != string(request.OperationID) || record.Fingerprint != request.Fingerprint || record.Token == "" {
			return fmt.Errorf("govba: recovery lease marker identity mismatch; refusing stale cleanup")
		}
	}
	// A truncated marker can result from process death during initial write.
	// Explicit external verification remains the authority for its removal.
	if err := os.Remove(path); err != nil { return fmt.Errorf("govba: remove verified stale recovery lease: %w", err) }
	if err := syncWALSnapshotDirectory(filepath.Dir(path)); err != nil { return fmt.Errorf("govba: persist stale recovery lease removal: %w", err) }
	return nil
}

// OwnershipToken is unique to this acquired lease instance. It is not a
// monotonically increasing fencing epoch; adapters must validate it against
// the currently active owner record before accepting a mutation.
func (l *fileHostArgumentTransactionMutationBatchRecoveryLease) OwnershipToken() string {
	if l == nil { return "" }
	return l.token
}
