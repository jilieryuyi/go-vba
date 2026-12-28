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
	"strings"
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
	Version int    `json:"version"`
	Domain string `json:"domain"`
	OperationID string `json:"operation_id"`
	Fingerprint string `json:"fingerprint"`
	PID int `json:"pid"`
	Hostname string `json:"hostname"`
	Token string `json:"token"`
	Epoch uint64 `json:"epoch"`
	CreatedAt string `json:"created_at"`
}

// decodeHostArgumentTransactionMutationBatchRecoveryLeaseRecord rejects
// duplicate object keys as well as unknown fields and trailing JSON. The
// encoding/json package otherwise accepts duplicate keys and applies the last
// value, which makes an ownership marker ambiguous to other implementations.
func decodeHostArgumentTransactionMutationBatchRecoveryLeaseRecord(data []byte) (hostArgumentTransactionMutationBatchRecoveryLeaseRecord, error) {
	var record hostArgumentTransactionMutationBatchRecoveryLeaseRecord
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil { return record, err }
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return record, fmt.Errorf("recovery lease marker must be a JSON object")
	}
	seen := make(map[string]struct{})
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil { return record, err }
		key, ok := keyToken.(string)
		if !ok { return record, fmt.Errorf("recovery lease marker contains a non-string object key") }
		// encoding/json matches struct field names using Unicode-aware
		// case folding. Use EqualFold here too, so case aliases cannot bypass
		// duplicate-key rejection and override ownership fields on decode.
		for previous := range seen {
			if strings.EqualFold(previous, key) {
				return record, fmt.Errorf("recovery lease marker contains duplicate field %q (also %q)", key, previous)
			}
		}
		seen[key] = struct{}{}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil { return record, err }
	}
	if _, err := decoder.Token(); err != nil { return record, err }
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil { return record, fmt.Errorf("recovery lease marker contains trailing JSON") }
		return record, fmt.Errorf("recovery lease marker contains trailing data: %w", err)
	}
	strict := json.NewDecoder(bytes.NewReader(data))
	strict.DisallowUnknownFields()
	if err := strict.Decode(&record); err != nil { return record, err }
	return record, nil
}

type hostArgumentTransactionMutationBatchRecoveryGateEntry struct {
	semaphore chan struct{}
	refs int
}

var hostArgumentTransactionMutationBatchRecoveryGateRegistry = struct {
	sync.Mutex
	entries map[string]*hostArgumentTransactionMutationBatchRecoveryGateEntry
}{entries: make(map[string]*hostArgumentTransactionMutationBatchRecoveryGateEntry)}

type hostArgumentTransactionMutationBatchRecoveryGate struct {
	path string
	file *os.File
	entry *hostArgumentTransactionMutationBatchRecoveryGateEntry
	once sync.Once
	closeErr error
	closeFile func(*os.File) error // injectable in package tests
}

// validateHostArgumentTransactionMutationBatchRecoveryGateIdentity verifies that
// the path still names the exact regular file held open by this process. It is
// checked after the OS lock is acquired so a replacement during open/lock
// cannot silently split cooperating processes across different file objects.
// The directory must still be protected from untrusted concurrent writers:
// pathname validation cannot eliminate a replacement immediately after check.
func validateHostArgumentTransactionMutationBatchRecoveryGateIdentity(path string, file *os.File) error {
	if file == nil {
		return fmt.Errorf("govba: recovery gate file is required")
	}
	opened, err := file.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect opened recovery gate: %w", err)
	}
	if !opened.Mode().IsRegular() {
		return fmt.Errorf("govba: opened recovery gate is not a regular file")
	}
	current, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("govba: inspect recovery gate path: %w", err)
	}
	if !current.Mode().IsRegular() || !os.SameFile(opened, current) {
		return fmt.Errorf("govba: recovery gate path no longer identifies the opened file")
	}
	return nil
}

func acquireHostArgumentTransactionMutationBatchRecoveryGate(ctx context.Context, path string) (*hostArgumentTransactionMutationBatchRecoveryGate, error) {
	return acquireHostArgumentTransactionMutationBatchRecoveryGateWithOpener(ctx, path, func() (*os.File, error) {
		return openHostArgumentTransactionMutationBatchRecoveryGateFile(path)
	}, func(file *os.File) error { return validateHostArgumentTransactionMutationBatchRecoveryGateIdentity(path, file) })
}

func acquireHostArgumentTransactionMutationBatchRecoveryGateAtRoot(ctx context.Context, root string, expected os.FileInfo, name string) (*hostArgumentTransactionMutationBatchRecoveryGate, error) {
	path := filepath.Join(root, name)
	return acquireHostArgumentTransactionMutationBatchRecoveryGateWithOpener(ctx, path, func() (*os.File, error) {
		return openHostArgumentTransactionMutationBatchRecoveryGateAtRoot(root, expected, name)
	}, func(file *os.File) error { return validateHostArgumentTransactionMutationBatchRecoveryGateIdentityAtRoot(root, expected, name, file) })
}

func acquireHostArgumentTransactionMutationBatchRecoveryGateWithOpener(ctx context.Context, path string, open func() (*os.File, error), validate func(*os.File) error) (*hostArgumentTransactionMutationBatchRecoveryGate, error) {
	if ctx == nil { return nil, fmt.Errorf("%w: context is required", ErrInvalidHostArgumentTransaction) }
	if err := ctx.Err(); err != nil { return nil, err }
	registry := &hostArgumentTransactionMutationBatchRecoveryGateRegistry
	registry.Lock()
	entry := registry.entries[path]
	if entry == nil {
		entry = &hostArgumentTransactionMutationBatchRecoveryGateEntry{semaphore: make(chan struct{}, 1)}
		entry.semaphore <- struct{}{}
		registry.entries[path] = entry
	}
	entry.refs++
	registry.Unlock()

	dropRef := func() {
		registry.Lock()
		entry.refs--
		if entry.refs == 0 { delete(registry.entries, path) }
		registry.Unlock()
	}
	releaseLocal := func() {
		entry.semaphore <- struct{}{}
		dropRef()
	}
	select {
	case <-ctx.Done():
		dropRef()
		cancelErr := ctx.Err()
		if cancelErr == nil {
			// A Context implementation must report a non-nil Err after Done
			// closes. Preserve the gate helper's nil-gate/non-nil-error contract
			// even if a custom Context violates that requirement.
			cancelErr = context.Canceled
		}
		return nil, cancelErr
	case <-entry.semaphore:
	}

	// The semaphore and context may become ready together; if select chose
	// the semaphore, honor cancellation before opening the platform gate.
	if err := ctx.Err(); err != nil {
		releaseLocal()
		return nil, err
	}
	file, err := open()
	if err != nil {
		releaseLocal()
		return nil, fmt.Errorf("govba: open recovery lease gate: %w", err)
	}
	// Opening the gate may block in a platform-specific opener. Re-check the
	// context before attempting the OS lock so cancellation during open cannot
	// turn into a successful acquisition merely because the lock is available.
	if err := ctx.Err(); err != nil {
		closeErr := closeHostArgumentTransactionMutationBatchRecoveryGateFile(file, "after canceled open")
		releaseLocal()
		return nil, errors.Join(err, closeErr)
	}
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		locked, lockErr := tryLockHostArgumentTransactionMutationBatchRecoveryGate(file)
		if lockErr != nil {
			closeErr := closeHostArgumentTransactionMutationBatchRecoveryGateFile(file, "after lock failure")
			releaseLocal()
			return nil, errors.Join(fmt.Errorf("govba: lock recovery lease gate: %w", lockErr), closeErr)
		}
		if locked {
			// Cancellation can race with a successful non-blocking OS lock
			// attempt. Do not return a gate for a context that is already done.
			if cancelErr := ctx.Err(); cancelErr != nil {
				closeErr := closeHostArgumentTransactionMutationBatchRecoveryGateFile(file, "after lock cancellation")
				releaseLocal()
				return nil, errors.Join(cancelErr, closeErr)
			}
			if identityErr := validate(file); identityErr != nil {
				closeErr := closeHostArgumentTransactionMutationBatchRecoveryGateFile(file, "after identity validation failure")
				releaseLocal()
				return nil, errors.Join(identityErr, closeErr)
			}
			if cancelErr := ctx.Err(); cancelErr != nil {
				closeErr := closeHostArgumentTransactionMutationBatchRecoveryGateFile(file, "after post-validation cancellation")
				releaseLocal()
				return nil, errors.Join(cancelErr, closeErr)
			}
			return &hostArgumentTransactionMutationBatchRecoveryGate{path:path, file:file, entry:entry}, nil
		}
		select {
		case <-ctx.Done():
			closeErr := closeHostArgumentTransactionMutationBatchRecoveryGateFile(file, "after waiting cancellation")
			releaseLocal()
			cancelErr := ctx.Err()
			if cancelErr == nil {
				cancelErr = context.Canceled
			}
			return nil, errors.Join(cancelErr, closeErr)
		case <-ticker.C:
		}
	}
}

func (g *hostArgumentTransactionMutationBatchRecoveryGate) Close() error {
	if g == nil { return nil }
	g.once.Do(func() {
		if g.file != nil {
			if g.closeFile != nil {
				g.closeErr = g.closeFile(g.file)
			} else {
				g.closeErr = g.file.Close()
			}
		}
		entry := g.entry
		entry.semaphore <- struct{}{}
		registry := &hostArgumentTransactionMutationBatchRecoveryGateRegistry
		registry.Lock()
		entry.refs--
		if entry.refs == 0 { delete(registry.entries, g.path) }
		registry.Unlock()
	})
	return g.closeErr
}

// FileHostArgumentTransactionMutationBatchRecoveryLeaseStore persists operation
// ownership markers. Directory-entry durability is platform-dependent: use
// DirectorySyncSupported to distinguish Unix directory fsync from the
// best-effort portable fallback on other platforms.
type FileHostArgumentTransactionMutationBatchRecoveryLeaseStore struct {
	closeMu sync.Mutex
	root string
	rootIdentity os.FileInfo // identity captured from the pinned directory handle
	rootHandle *os.File // pins the directory identity against filesystem ID reuse
	syncDir func(string) error // injectable in package tests; nil uses filesystem sync
	closeGate func(*os.File) error // injectable in package tests
}

// Close releases the pinned directory handle. Callers must stop concurrent
// store operations before closing; the configured durability capabilities remain
// available for inspection after Close.
func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) Close() error {
	if s == nil {
		return nil
	}
	s.closeMu.Lock()
	defer s.closeMu.Unlock()
	if s.rootHandle == nil {
		return nil
	}
	handle := s.rootHandle
	s.rootHandle = nil
	return handle.Close()
}

// HostArgumentTransactionMutationBatchRecoveryLeaseDurability describes
// implementation-level persistence capabilities of the file-backed lease
// store. It is not an end-to-end guarantee about a particular filesystem or
// storage device.
type HostArgumentTransactionMutationBatchRecoveryLeaseDurability struct {
	// AtomicNoReplacePublication indicates lease markers are published without
	// replacing an existing owner marker.
	AtomicNoReplacePublication bool
	// FileContentSync indicates marker and fencing-epoch files are synced before
	// their names become visible.
	FileContentSync bool
	// DirectoryEntrySync indicates the implementation attempts to sync the
	// lease directory after entry creation, removal, or cleanup.
	DirectoryEntrySync bool
	DirectorySyncMode HostArgumentTransactionDirectorySyncMode
}

// DurabilityCapabilities reports the file-backed lease store's implementation
// capabilities. A nil or unopened store reports no capabilities.
func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) DurabilityCapabilities() HostArgumentTransactionMutationBatchRecoveryLeaseDurability {
	if s == nil || s.root == "" {
		return HostArgumentTransactionMutationBatchRecoveryLeaseDurability{}
	}
	return HostArgumentTransactionMutationBatchRecoveryLeaseDurability{
		AtomicNoReplacePublication: true,
		FileContentSync: true,
		DirectoryEntrySync: s.DirectorySyncSupported(),
		DirectorySyncMode: hostArgumentTransactionDirectorySyncMode(s.DirectorySyncSupported()),
	}
}

// DirectorySyncSupported reports whether this build performs an actual
// directory fsync when lease markers are published, removed, or cleaned up.
// A false result means marker-file sync alone does not guarantee that directory
// entry changes survive sudden power loss.
func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) DirectorySyncSupported() bool {
	return s != nil && walSnapshotDirectorySyncSupported()
}

func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) syncDirectory(path string) error {
	if s == nil || s.root == "" || path != s.root {
		return fmt.Errorf("govba: recovery lease directory sync must target this store's configured root")
	}
	// The directory sync implementation accepts a pathname and reopens it.
	// Validate identity both before and after that call: otherwise a root
	// replacement between unlink/publication and sync could make us sync a
	// different directory and incorrectly report durability for the original.
	if err := s.validateRoot(); err != nil {
		return fmt.Errorf("govba: verify recovery lease root before directory sync: %w", err)
	}
	var err error
	if s.syncDir != nil {
		// Package tests inject a callback to exercise replacement races. The
		// production path must sync through the verified directory handle,
		// never reopen the configured pathname after validation.
		err = s.syncDir(path)
	} else {
		err = syncHostArgumentTransactionRecoveryLeaseDirectory(path, s.rootIdentity)
	}
	if err != nil {
		return err
	}
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(path, s.rootIdentity); err != nil {
		return fmt.Errorf("govba: recovery lease root changed during directory sync: %w", err)
	}
	return nil
}

type fileHostArgumentTransactionMutationBatchRecoveryLease struct {
	path string
	gatePath string
	rootIdentity os.FileInfo
	data []byte
	token string
	epoch uint64
	mu sync.Mutex
	released bool
	// removalPending distinguishes a retry after this lease instance removed
	// its marker but failed to sync the directory from an unexpected missing
	// marker (which means ownership was lost outside this Release call).
	removalPending bool
	syncDir func(string) error
	closeGate func(*os.File) error // injectable in package tests
	// removeMarker is an invocation-scoped fault-injection seam. Production
	// leases leave it nil and use the platform's identity-bound remover.
	removeMarker func(string, os.FileInfo, string, []byte) error
}

// OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore opens a
// directory-backed, cross-process operation lease store. Complete lease
// records are published atomically without replacement; crash-left markers
// are never reclaimed automatically without verified stale-owner cleanup.
func OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root string) (*FileHostArgumentTransactionMutationBatchRecoveryLeaseStore, error) {
	if root == "" { return nil, fmt.Errorf("%w: recovery lease directory is required", ErrInvalidHostArgumentTransaction) }
	absolute, err := filepath.Abs(root)
	if err != nil { return nil, fmt.Errorf("govba: resolve recovery lease directory: %w", err) }
	if err := os.MkdirAll(absolute, 0700); err != nil { return nil, fmt.Errorf("govba: create recovery lease directory: %w", err) }
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil { return nil, fmt.Errorf("govba: canonicalize recovery lease directory: %w", err) }
	rootInfo, err := os.Stat(resolved)
	if err != nil { return nil, fmt.Errorf("govba: inspect canonical recovery lease directory: %w", err) }
	if !rootInfo.IsDir() { return nil, fmt.Errorf("govba: canonical recovery lease path %q is not a directory", resolved) }
	rootHandle, err := openHostArgumentTransactionStoreDirectoryPlatform(resolved, rootInfo)
	if err != nil { return nil, fmt.Errorf("govba: pin recovery lease directory: %w", err) }
	handleInfo, err := rootHandle.Stat()
	if err != nil {
		_ = rootHandle.Close()
		return nil, fmt.Errorf("govba: inspect pinned recovery lease directory: %w", err)
	}
	if !handleInfo.IsDir() || !os.SameFile(rootInfo, handleInfo) {
		_ = rootHandle.Close()
		return nil, fmt.Errorf("%w: recovery lease directory changed while opening", ErrHostArgumentTransactionStoreRootReplaced)
	}
	return &FileHostArgumentTransactionMutationBatchRecoveryLeaseStore{root: resolved, rootIdentity: handleInfo, rootHandle: rootHandle}, nil
}

func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) validateRoot() error {
	if s == nil || s.root == "" {
		return fmt.Errorf("%w: recovery lease store is required", ErrInvalidHostArgumentTransaction)
	}
	if s.rootHandle == nil {
		return fmt.Errorf("%w: recovery lease directory identity handle is unavailable", ErrHostArgumentTransactionStoreRootUnavailable)
	}
	pinned, err := s.rootHandle.Stat()
	if err != nil {
		return fmt.Errorf("%w: inspect pinned recovery lease directory: %w", ErrHostArgumentTransactionStoreRootUnavailable, err)
	}
	if !pinned.IsDir() || !os.SameFile(pinned, s.rootIdentity) {
		return fmt.Errorf("%w: pinned recovery lease directory identity changed", ErrHostArgumentTransactionStoreRootReplaced)
	}
	return validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(s.root, pinned)
}

func validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root string, expected ...os.FileInfo) error {
	if root == "" {
		return fmt.Errorf("%w: recovery lease directory is required", ErrInvalidHostArgumentTransaction)
	}
	info, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("%w: inspect recovery lease directory %q: %w", ErrHostArgumentTransactionStoreRootUnavailable, root, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%w: recovery lease path %q is not a directory", ErrHostArgumentTransactionStoreRootReplaced, root)
	}
	if len(expected) > 0 && expected[0] != nil && !os.SameFile(expected[0], info) {
		return fmt.Errorf("%w: recovery lease directory %q no longer identifies the directory opened by this store", ErrHostArgumentTransactionStoreRootReplaced, root)
	}
	return nil
}

func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) operationKey(request HostArgumentTransactionOperationRequest) string {
	key := sha256.Sum256([]byte(request.DomainIdentity + "\x00" + string(request.OperationID)))
	return hex.EncodeToString(key[:])
}

func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) leasePath(request HostArgumentTransactionOperationRequest) string {
	return filepath.Join(s.root, s.operationKey(request) + ".recovery-lock")
}

func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) gatePath(request HostArgumentTransactionOperationRequest) string {
	return filepath.Join(s.root, s.operationKey(request) + ".recovery-gate")
}

// cleanupOrphanRecoveryLeaseTemps removes only this operation's abandoned
// pre-publication files. The operation gate guarantees no live publisher for
// this key can be using one of these names while cleanup runs.
func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) cleanupOrphanRecoveryLeaseTemps(request HostArgumentTransactionOperationRequest) error {
	leaseTempPrefix := ".recovery-lease-" + s.operationKey(request) + "-"
	epochTempPrefix := ".recovery-epoch-" + s.operationKey(request) + "-"
	if err := cleanupRecoveryTempsAtRoot(s.root, s.rootIdentity, []string{leaseTempPrefix, epochTempPrefix}); err != nil {
		return err
	}
	// Always sync after the scan, including when no temp remains. A previous
	// attempt may have unlinked an orphan and then failed to sync the directory.
	if err := s.syncDirectory(s.root); err != nil {
		return fmt.Errorf("govba: persist orphan recovery lease temp cleanup: %w", err)
	}
	return nil
}

func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) Acquire(ctx context.Context, request HostArgumentTransactionOperationRequest) (result HostArgumentTransactionMutationBatchRecoveryLease, retErr error) {
	if s == nil || s.root == "" || ctx == nil {
		return nil, fmt.Errorf("%w: lease store and context are required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil { return nil, err }
	if err := ctx.Err(); err != nil { return nil, err }
	if err := s.validateRoot(); err != nil { return nil, err }

	gate, err := acquireHostArgumentTransactionMutationBatchRecoveryGateAtRoot(ctx, s.root, s.rootIdentity, filepath.Base(s.gatePath(request)))
	if err != nil { return nil, err }
	gate.closeFile = s.closeGate
	gateClosed := false
	defer func() {
		if gateClosed {
			return
		}
		if closeErr := gate.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery lease gate after acquire: %w", closeErr))
			if result != nil {
				releaseErr := result.Release()
				result = nil
				if releaseErr != nil {
					retErr = errors.Join(retErr, fmt.Errorf("govba: release lease after acquire gate close failure: %w", releaseErr))
				}
			}
		}
	}()

	if err := s.cleanupOrphanRecoveryLeaseTemps(request); err != nil { return nil, err }
	path := s.leasePath(request)
	// Check the existing owner before allocating an epoch. Read relative to the
	// verified root so a pathname replacement cannot redirect this check.
	// A rejected contender must never advance the high-water mark.
	existing, readErr := readRecoveryLeaseMarkerAtRoot(s.root, s.rootIdentity, filepath.Base(path))
	if readErr == nil {
		return nil, fmt.Errorf("%w: %s (%s)", ErrHostArgumentTransactionMutationBatchRecoveryOwned, path, string(existing))
	}
	if !errors.Is(readErr, os.ErrNotExist) {
		// A marker that exists but cannot be safely inspected is not evidence
		// that the operation is unowned. Fail closed and classify it as
		// recovery-owned (including Windows reparse points and other unsafe
		// marker entries) while preserving the underlying inspection error.
		return nil, fmt.Errorf("%w: %s (cannot safely inspect existing marker: %w)",
			ErrHostArgumentTransactionMutationBatchRecoveryOwned, path, readErr)
	}
	token := make([]byte, 24)
	if _, err := rand.Read(token); err != nil {
		return nil, fmt.Errorf("govba: create recovery lease token: %w", err)
	}
	// Allocate the fencing epoch before exposing the ownership marker. A crash
	// here may consume an epoch, but cannot leave a partial marker that blocks
	// every future owner.
	epoch, err := incrementHostArgumentTransactionMutationBatchRecoveryEpochAtRoot(s.root, s.rootIdentity, request, s.syncDirectory)
	if err != nil { return nil, err }
	hostname, _ := os.Hostname()
	record := hostArgumentTransactionMutationBatchRecoveryLeaseRecord{
		Version: 2, Domain: request.DomainIdentity, OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint, PID: os.Getpid(), Hostname: hostname,
		Token: hex.EncodeToString(token), Epoch: epoch, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	data, err := json.Marshal(record)
	if err != nil { return nil, fmt.Errorf("govba: encode recovery lease: %w", err) }

	// Publish a fully synced marker with an atomic no-replace link. The
	// platform helper anchors both the temporary and final names to one root.
	tempName := ".recovery-lease-" + s.operationKey(request) + "-" + hex.EncodeToString(token) + ".tmp"
	if err := ctx.Err(); err != nil { return nil, err }
	if err := publishRecoveryLeaseMarkerAtRoot(s.root, s.rootIdentity, tempName, filepath.Base(path), data); err != nil {
		if errors.Is(err, os.ErrExist) {
			existing, readErr := readRecoveryLeaseMarkerAtRoot(s.root, s.rootIdentity, filepath.Base(path))
			if readErr != nil { return nil, fmt.Errorf("%w: %s (cannot read marker: %v)", ErrHostArgumentTransactionMutationBatchRecoveryOwned, path, readErr) }
			return nil, fmt.Errorf("%w: %s (%s)", ErrHostArgumentTransactionMutationBatchRecoveryOwned, path, string(existing))
		}
		return nil, fmt.Errorf("govba: publish mutation batch recovery lease without replacement: %w", err)
	}
	if err := s.syncDirectory(s.root); err != nil {
		return nil, fmt.Errorf("govba: persist recovery lease publication: %w", err)
	}
	lease := &fileHostArgumentTransactionMutationBatchRecoveryLease{path:path, gatePath:s.gatePath(request), rootIdentity:s.rootIdentity, data:data, token:hex.EncodeToString(token), epoch:epoch, syncDir:s.syncDirectory, closeGate:s.closeGate}
	if err := ctx.Err(); err != nil {
		// Release acquires the same operation gate. Drop our acquisition before
		// invoking it, otherwise post-publication cancellation self-deadlocks.
		closeErr := gate.Close()
		gateClosed = true
		if closeErr != nil {
			closeErr = fmt.Errorf("govba: close recovery lease gate before canceled acquire cleanup: %w", closeErr)
		}
		return nil, errors.Join(err, closeErr, lease.Release())
	}
	return lease, nil
}

func (l *fileHostArgumentTransactionMutationBatchRecoveryLease) Release() (retErr error) {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.released {
		return nil
	}

	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(filepath.Dir(l.path), l.rootIdentity); err != nil {
		return err
	}
	gate, err := acquireHostArgumentTransactionMutationBatchRecoveryGateAtRoot(context.Background(), filepath.Dir(l.path), l.rootIdentity, filepath.Base(l.gatePath))
	if err != nil {
		return err
	}
	gate.closeFile = l.closeGate
	defer func() {
		if closeErr := gate.Close(); closeErr != nil {
			// A failed gate close must not make this lease appear fully released.
			// Keep Release retryable: the retry will revalidate the root and
			// re-establish directory-entry durability if the marker was removed.
			l.released = false
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery lease gate after release: %w", closeErr))
		}
	}()

	current, err := readRecoveryLeaseMarkerAtRoot(filepath.Dir(l.path), l.rootIdentity, filepath.Base(l.path))
	if errors.Is(err, os.ErrNotExist) {
		// An absent marker is safe to accept only when this Release call
		// already unlinked it (directory-sync retry), or when a durable audit
		// proves that verified stale-owner cleanup removed this exact marker.
		// Unexpected disappearance is an ownership/fencing violation.
		verifiedCleanup := false
		if !l.removalPending {
			verifiedCleanup, err = hasVerifiedStaleRecoveryLeaseAuditAtRoot(filepath.Dir(l.path), l.rootIdentity, l.data)
			if err != nil {
				return fmt.Errorf("govba: verify missing recovery lease marker audit: %w", err)
			}
			if !verifiedCleanup {
				return fmt.Errorf("%w: recovery lease marker disappeared before release", ErrHostArgumentTransactionMutationReceiptStaleEpoch)
			}
		}
		if err := l.syncDir(filepath.Dir(l.path)); err != nil {
			return err
		}
		l.released = true
		return nil
	}
	if err != nil {
		return fmt.Errorf("govba: read recovery lease before release: %w", err)
	}
	if !bytes.Equal(current, l.data) {
		// A successor may have acquired the operation after a verified stale
		// cleanup. Never remove or silently accept its marker on behalf of the
		// old owner: the newer epoch proves this lease has been superseded.
		ownerRecord, ownerErr := decodeHostArgumentTransactionMutationBatchRecoveryLeaseRecord(l.data)
		currentRecord, currentErr := decodeHostArgumentTransactionMutationBatchRecoveryLeaseRecord(current)
		if ownerErr == nil && currentErr == nil &&
			ownerRecord.Version == 2 && ownerRecord.Token == l.token && ownerRecord.Epoch == l.epoch &&
			currentRecord.Version == 2 &&
			currentRecord.Domain == ownerRecord.Domain &&
			currentRecord.OperationID == ownerRecord.OperationID &&
			currentRecord.Fingerprint == ownerRecord.Fingerprint &&
			currentRecord.Token != "" && currentRecord.Epoch > l.epoch {
			return fmt.Errorf("%w: recovery lease epoch %d was superseded by epoch %d", ErrHostArgumentTransactionMutationReceiptStaleEpoch, l.epoch, currentRecord.Epoch)
		}
		return fmt.Errorf("govba: recovery lease marker changed; refusing to remove %s", l.path)
	}
	removeMarker := l.removeMarker
	if removeMarker == nil {
		removeMarker = removeRecoveryEntryAtRoot
	}
	if err := removeMarker(filepath.Dir(l.path), l.rootIdentity, filepath.Base(l.path), l.data); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: recovery lease marker disappeared during release", ErrHostArgumentTransactionMutationReceiptStaleEpoch)
		}
		return fmt.Errorf("govba: remove recovery lease: %w", err)
	}
	// Record the unlink before syncing. If directory sync fails, a retry on
	// this same lease object may safely finish the durability step. A marker
	// that was already absent on entry is not equivalent to our own unlink.
	l.removalPending = true
	if err := l.syncDir(filepath.Dir(l.path)); err != nil {
		return fmt.Errorf("govba: persist recovery lease removal: %w", err)
	}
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
	if err := store.validateRoot(); err != nil { return err }
	gate, err := acquireHostArgumentTransactionMutationBatchRecoveryGateAtRoot(context.Background(), store.root, store.rootIdentity, filepath.Base(store.gatePath(request)))
	if err != nil { return err }
	gate.closeFile = store.closeGate
	defer func() {
		if closeErr := gate.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery lease gate after stale cleanup: %w", closeErr))
		}
	}()
	path := store.leasePath(request)
	data, err := readRecoveryLeaseMarkerAtRoot(store.root, store.rootIdentity, filepath.Base(path))
	if errors.Is(err, os.ErrNotExist) {
		// A previous cleanup may have unlinked the marker but failed while
		// syncing its parent directory. Re-sync on retry before reporting
		// success so the caller can establish durable removal.
		if syncErr := store.syncDirectory(filepath.Dir(path)); syncErr != nil {
			return fmt.Errorf("govba: persist previously removed stale recovery lease: %w", syncErr)
		}
		return nil
	}
	if err != nil { return err }
	record, err := decodeHostArgumentTransactionMutationBatchRecoveryLeaseRecord(data)
	if err != nil {
		return fmt.Errorf("govba: invalid recovery lease marker; refusing stale cleanup: %w", err)
	}
	if (record.Version != 1 && record.Version != 2) || record.Domain != request.DomainIdentity ||
		record.OperationID != string(request.OperationID) || record.Fingerprint != request.Fingerprint ||
		record.Token == "" || (record.Version == 2 && record.Epoch == 0) {
		return fmt.Errorf("govba: recovery lease marker identity mismatch; refusing stale cleanup")
	}
	// Explicit external verification remains the authority for removal, but
	// it never overrides structural or operation-identity validation.
	//
	// Persist the audit before removal. Both publication and removal are
	// anchored to the verified root on platforms with directory-relative
	// operations; a pathname replacement must not redirect stale cleanup into
	// a different directory.
	if err := persistVerifiedStaleRecoveryLeaseAudit(store.root, store.rootIdentity, request, data, verification); err != nil {
		return fmt.Errorf("govba: persist stale recovery lease audit: %w", err)
	}
	if err := removeRecoveryEntryAtRoot(store.root, store.rootIdentity, filepath.Base(path), data); err != nil {
		return fmt.Errorf("govba: remove verified stale recovery lease marker: %w", err)
	}
	if err := store.syncDirectory(filepath.Dir(path)); err != nil {
		return fmt.Errorf("govba: persist stale recovery lease removal: %w", err)
	}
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


// decodeHostArgumentTransactionStaleRecoveryLeaseAudit rejects ambiguous JSON
// objects before decoding the durable cleanup evidence. In particular,
// encoding/json otherwise accepts duplicate keys and silently keeps the last
// value, and it also accepts unknown fields by default.
func decodeHostArgumentTransactionStaleRecoveryLeaseAudit(data []byte) (hostArgumentTransactionStaleRecoveryLeaseAudit, error) {
	var audit hostArgumentTransactionStaleRecoveryLeaseAudit
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil {
		return audit, err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return audit, fmt.Errorf("stale recovery lease audit must be a JSON object")
	}
	seen := make(map[string]struct{})
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return audit, err
		}
		key, ok := keyToken.(string)
		if !ok {
			return audit, fmt.Errorf("stale recovery lease audit contains a non-string object key")
		}
		for previous := range seen {
			if strings.EqualFold(previous, key) {
				return audit, fmt.Errorf("stale recovery lease audit contains duplicate field %q", key)
			}
		}
		seen[key] = struct{}{}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return audit, err
		}
	}
	if _, err := decoder.Token(); err != nil {
		return audit, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return audit, fmt.Errorf("stale recovery lease audit contains trailing JSON")
		}
		return audit, fmt.Errorf("stale recovery lease audit contains trailing data: %w", err)
	}
	strict := json.NewDecoder(bytes.NewReader(data))
	strict.DisallowUnknownFields()
	if err := strict.Decode(&audit); err != nil {
		return audit, err
	}
	if audit.Version != 1 {
		return audit, fmt.Errorf("unsupported stale recovery lease audit version %d", audit.Version)
	}
	if strings.TrimSpace(audit.Domain) == "" || strings.TrimSpace(audit.OperationID) == "" ||
		strings.TrimSpace(audit.Fingerprint) == "" || strings.TrimSpace(audit.Verification) == "" {
		return audit, fmt.Errorf("stale recovery lease audit is missing required identity or verification fields")
	}
	digest, err := hex.DecodeString(audit.MarkerSHA256)
	if err != nil || len(digest) != sha256.Size || hex.EncodeToString(digest) != audit.MarkerSHA256 {
		return audit, fmt.Errorf("stale recovery lease audit marker digest must be canonical lowercase SHA-256 hex")
	}
	recordedAt, err := time.Parse(time.RFC3339Nano, audit.RecordedAt)
	if err != nil || recordedAt.IsZero() || recordedAt.UTC().Format(time.RFC3339Nano) != audit.RecordedAt {
		return audit, fmt.Errorf("stale recovery lease audit timestamp must be canonical UTC RFC3339")
	}
	return audit, nil
}

// hasVerifiedStaleRecoveryLeaseAuditAtRoot proves that an absent marker was
// removed by the explicit stale-owner cleanup path. The audit binds the
// operation identity and the SHA-256 digest of the exact marker bytes.
func hasVerifiedStaleRecoveryLeaseAuditAtRoot(root string, expected os.FileInfo, marker []byte) (bool, error) {
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil {
		return false, err
	}
	owner, err := decodeHostArgumentTransactionMutationBatchRecoveryLeaseRecord(marker)
	if err != nil {
		return false, fmt.Errorf("decode released recovery lease marker: %w", err)
	}
	digest := sha256.Sum256(marker)
	wantDigest := hex.EncodeToString(digest[:])
	entries, err := os.ReadDir(root)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "stale-lease-cleanup-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		data, readErr := readRecoveryLeaseMarkerAtRoot(root, expected, name)
		if errors.Is(readErr, os.ErrNotExist) {
			continue
		}
		if readErr != nil {
			return false, readErr
		}
		audit, err := decodeHostArgumentTransactionStaleRecoveryLeaseAudit(data)
		if err != nil {
			return false, fmt.Errorf("decode stale recovery lease audit %q: %w", name, err)
		}
		if audit.Version == 1 && audit.Domain == owner.Domain &&
			audit.OperationID == owner.OperationID && audit.Fingerprint == owner.Fingerprint &&
			audit.MarkerSHA256 == wantDigest && strings.TrimSpace(audit.Verification) != "" {
			if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil {
				return false, err
			}
			return true, nil
		}
	}
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil {
		return false, err
	}
	return false, nil
}

func persistVerifiedStaleRecoveryLeaseAudit(root string, expected os.FileInfo, request HostArgumentTransactionOperationRequest, marker []byte, verification string) error {
	markerDigest := sha256.Sum256(marker)
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil { return fmt.Errorf("generate audit identifier: %w", err) }
	suffix := hex.EncodeToString(nonce)
	finalName := "stale-lease-cleanup-" + suffix + ".json"
	tempName := ".stale-lease-audit-" + suffix + ".tmp"
	record := hostArgumentTransactionStaleRecoveryLeaseAudit{
		Version: 1, Domain: request.DomainIdentity, OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint, MarkerSHA256: hex.EncodeToString(markerDigest[:]),
		Verification: verification, RecordedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	data, err := json.Marshal(record)
	if err != nil { return fmt.Errorf("encode audit record: %w", err) }
	if err := publishRecoveryLeaseMarkerAtRoot(root, expected, tempName, finalName, data); err != nil {
		return fmt.Errorf("publish audit record without replacement: %w", err)
	}
	// Persist the audit through the same verified root identity. Do not
	// reopen the configured pathname for a second, potentially redirected sync.
	if err := syncHostArgumentTransactionRecoveryLeaseDirectory(root, expected); err != nil {
		return fmt.Errorf("sync audit directory: %w", err)
	}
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

func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) ValidateActiveRecoveryLease(ctx context.Context, request HostArgumentTransactionOperationRequest, token string, epoch uint64) (retErr error) {
	if s == nil || s.root == "" || ctx == nil || token == "" || epoch == 0 {
		return fmt.Errorf("%w: lease store, context, token, and epoch are required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil { return err }
	if err := ctx.Err(); err != nil { return err }
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(s.root, s.rootIdentity); err != nil { return err }
	gate, err := acquireHostArgumentTransactionMutationBatchRecoveryGateAtRoot(ctx, s.root, s.rootIdentity, filepath.Base(s.gatePath(request)))
	if err != nil { return err }
	gate.closeFile = s.closeGate
	defer func() {
		if closeErr := gate.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery lease gate after active validation: %w", closeErr))
		}
	}()
	data, err := readRecoveryLeaseMarkerAtRoot(s.root, s.rootIdentity, filepath.Base(s.leasePath(request)))
	if err != nil { return fmt.Errorf("%w: active recovery lease is unavailable: %v", ErrHostArgumentTransactionMutationReceiptStaleEpoch, err) }
	record, err := decodeHostArgumentTransactionMutationBatchRecoveryLeaseRecord(data)
	if err != nil { return fmt.Errorf("%w: invalid active recovery lease record: %v", ErrHostArgumentTransactionMutationReceiptStaleEpoch, err) }
	if record.Version != 2 || record.Domain != request.DomainIdentity || record.OperationID != string(request.OperationID) ||
		record.Fingerprint != request.Fingerprint || record.Token != token || record.Epoch != epoch {
		return ErrHostArgumentTransactionMutationReceiptStaleEpoch
	}
	// The marker alone is insufficient: a restored or externally replaced
	// marker must not authorize writes if the durable high-water mark has
	// already advanced beyond its epoch.
	currentEpoch, err := s.CurrentFencingEpoch(ctx, request)
	if err != nil { return err }
	if currentEpoch != record.Epoch {
		return ErrHostArgumentTransactionMutationReceiptStaleEpoch
	}
	if err := ctx.Err(); err != nil { return err }
	return nil
}

// readRecoveryEpochFile rejects symlinks and non-regular files and verifies
// that the opened descriptor still refers to the inode inspected by Lstat.
// The nine-byte limit also detects counters with trailing data without
// allowing an attacker-controlled file to be read without bound.
func readRecoveryEpochFile(path string) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil { return nil, err }
	if !before.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: recovery fencing epoch is not a regular file")
	}
	file, err := os.Open(path)
	if err != nil { return nil, err }
	defer file.Close()
	after, err := file.Stat()
	if err != nil { return nil, err }
	if !after.Mode().IsRegular() || !os.SameFile(before, after) {
		return nil, fmt.Errorf("govba: recovery fencing epoch changed during open")
	}
	data, err := io.ReadAll(io.LimitReader(file, 9))
	if err != nil { return nil, err }
	return data, nil
}

func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) CurrentFencingEpoch(ctx context.Context, request HostArgumentTransactionOperationRequest) (uint64, error) {
	if s == nil || s.root == "" || ctx == nil { return 0, fmt.Errorf("%w: lease store and context are required", ErrInvalidHostArgumentTransaction) }
	if err := request.Validate(); err != nil { return 0, err }
	if err := ctx.Err(); err != nil { return 0, err }
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(s.root, s.rootIdentity); err != nil { return 0, err }
	data, err := readRecoveryEpochFileAtRecoveryRoot(s.root, s.rootIdentity, filepath.Base(hostArgumentTransactionMutationBatchRecoveryEpochPath(s.root, request)))
	if errors.Is(err, os.ErrNotExist) { return 0, nil }
	if err != nil { return 0, fmt.Errorf("govba: read current recovery fencing epoch: %w", err) }
	if len(data) != 8 { return 0, fmt.Errorf("govba: corrupt recovery fencing epoch counter") }
	epoch := binary.BigEndian.Uint64(data)
	if epoch == 0 {
		return 0, fmt.Errorf("govba: persisted recovery fencing epoch must be greater than zero")
	}
	if err := ctx.Err(); err != nil { return 0, err }
	return epoch, nil
}

func incrementHostArgumentTransactionMutationBatchRecoveryEpochAtRoot(root string, expected os.FileInfo, request HostArgumentTransactionOperationRequest, syncDirectory func(string) error) (uint64, error) {
	return incrementRecoveryEpochAtRoot(root, expected, request, syncDirectory)
}


// PublishReceiptWithActiveRecoveryLease holds the operation recovery gate
// across ownership validation, epoch high-water validation, and receipt
// publication. This closes the TOCTOU window in which an owner could pass
// preflight validation, lose its lease, and still append a stale receipt.
func (s *FileHostArgumentTransactionMutationBatchRecoveryLeaseStore) PublishReceiptWithActiveRecoveryLease(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	token string,
	epoch uint64,
	publish func() error,
) (retErr error) {
	if s == nil || s.root == "" || ctx == nil || token == "" || epoch == 0 || publish == nil {
		return fmt.Errorf("%w: lease store, context, token, epoch, and receipt publisher are required", ErrInvalidHostArgumentTransaction)
	}
	if err := request.Validate(); err != nil { return err }
	// Reject a replaced lease root before opening or creating the per-operation
	// gate. Checking only in CurrentFencingEpoch is too late: the gate open
	// itself would already have modified the replacement directory.
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(s.root, s.rootIdentity); err != nil { return err }
	gate, err := acquireHostArgumentTransactionMutationBatchRecoveryGateAtRoot(ctx, s.root, s.rootIdentity, filepath.Base(s.gatePath(request)))
	if err != nil { return err }
	gate.closeFile = s.closeGate
	defer func() {
		if closeErr := gate.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery lease gate after receipt publication: %w", closeErr))
		}
	}()
	if err := ctx.Err(); err != nil { return err }

	data, err := readRecoveryLeaseMarkerAtRoot(s.root, s.rootIdentity, filepath.Base(s.leasePath(request)))
	if err != nil {
		return fmt.Errorf("%w: active recovery lease is unavailable: %v", ErrHostArgumentTransactionMutationReceiptStaleEpoch, err)
	}
	record, err := decodeHostArgumentTransactionMutationBatchRecoveryLeaseRecord(data)
	if err != nil {
		return fmt.Errorf("%w: invalid active recovery lease record: %v", ErrHostArgumentTransactionMutationReceiptStaleEpoch, err)
	}
	if record.Version != 2 || record.Domain != request.DomainIdentity ||
		record.OperationID != string(request.OperationID) || record.Fingerprint != request.Fingerprint ||
		record.Token != token || record.Epoch != epoch {
		return ErrHostArgumentTransactionMutationReceiptStaleEpoch
	}
	current, err := s.CurrentFencingEpoch(ctx, request)
	if err != nil { return err }
	if current != epoch {
		return fmt.Errorf("%w: active owner epoch %d, operation high-water %d", ErrHostArgumentTransactionMutationReceiptStaleEpoch, epoch, current)
	}
	if err := ctx.Err(); err != nil { return err }
	return publish()
}

// publishRecoveryLeaseMarkerAtRootWithOps publishes a fully synced temporary
// marker using no-replace hard-link semantics. Once the final link succeeds,
// failure to remove the temporary name is cleanup residue, not publication
// failure: callers must continue to own and release the now-visible marker.
// The next gated acquisition reaps operation-scoped temporary names.
func publishRecoveryLeaseMarkerAtRootWithOps(
	root string,
	expected os.FileInfo,
	tempName, finalName string,
	data []byte,
	link func(string, string) error,
	remove func(string) error,
) error {
	for _, name := range []string{tempName, finalName} {
		if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
			return fmt.Errorf("govba: invalid recovery lease entry name")
		}
	}
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil {
		return err
	}
	if link == nil {
		link = os.Link
	}
	if remove == nil {
		remove = os.Remove
	}
	tmpPath := filepath.Join(root, tempName)
	finalPath := filepath.Join(root, finalName)
	tmp, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("govba: create recovery lease temp file: %w", err)
	}
	published := false
	defer func() {
		if !published {
			_ = tmp.Close()
			_ = remove(tmpPath)
		}
	}()
	if err := writeAll(tmp, data); err != nil {
		return fmt.Errorf("govba: write recovery lease temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("govba: sync recovery lease temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("govba: close recovery lease temp file: %w", err)
	}
	if err := link(tmpPath, finalPath); err != nil {
		return err
	}
	published = true
	// The final name is now authoritative. A failed unlink leaves only a
	// private temporary hard link, which gated orphan cleanup can safely reap.
	_ = remove(tmpPath)
	return nil
}

func closeHostArgumentTransactionMutationBatchRecoveryGateFile(file *os.File, phase string) error {
	if file == nil {
		return nil
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("govba: close recovery lease gate file %s: %w", phase, err)
	}
	return nil
}
