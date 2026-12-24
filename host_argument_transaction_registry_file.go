package govba

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

const hostArgumentTransactionRegistryFileVersion uint32 = 1

var ErrHostArgumentTransactionRegistryFileVersion = errors.New("govba: unsupported transaction registry file version")

type hostArgumentTransactionRegistryFileSnapshot struct {
	Version uint32                                  `json:"version"`
	Records []HostArgumentTransactionRegistryRecord `json:"records"`
}

// FileHostArgumentTransactionOperationRegistry persists complete registry
// snapshots using write-sync-rename. Instances for the same canonical path
// share an in-process lock and reload before every operation. Cross-process
// locking is intentionally not provided.
var hostArgumentTransactionFileLocks = struct {
	sync.Mutex
	byPath map[string]*sync.Mutex
}{byPath: make(map[string]*sync.Mutex)}

func hostArgumentTransactionFileLock(path string) *sync.Mutex {
	hostArgumentTransactionFileLocks.Lock()
	defer hostArgumentTransactionFileLocks.Unlock()
	if lock := hostArgumentTransactionFileLocks.byPath[path]; lock != nil {
		return lock
	}
	lock := &sync.Mutex{}
	hostArgumentTransactionFileLocks.byPath[path] = lock
	return lock
}

type FileHostArgumentTransactionOperationRegistry struct {
	lock           *sync.Mutex
	path           string
	memory         *MemoryHostArgumentTransactionOperationRegistry
	writeSnapshot  func(path string, data []byte) (renamed bool, err error)
}

// OpenFileHostArgumentTransactionOperationRegistry opens or initializes a
// single-process durable registry. Multiple instances for the same canonical
// path in this process share a lock and reload before every operation. The
// parent directory is created with owner-only permissions where supported;
// the data file is written as 0600.
func OpenFileHostArgumentTransactionOperationRegistry(path string) (*FileHostArgumentTransactionOperationRegistry, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("%w: registry file path is required", ErrInvalidHostArgumentTransaction)
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("govba: resolve registry file path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		return nil, fmt.Errorf("govba: create registry directory: %w", err)
	}
	// Resolve directory and file symlink aliases before selecting the shared
	// in-process lock; otherwise two handles can mutate one snapshot under
	// different mutexes and lose updates.
	absolute, err = canonicalHostArgumentTransactionWALPath(absolute)
	if err != nil {
		return nil, fmt.Errorf("govba: canonicalize registry path: %w", err)
	}
	registry := &FileHostArgumentTransactionOperationRegistry{
		lock:   hostArgumentTransactionFileLock(absolute),
		path:   absolute,
		memory:        NewMemoryHostArgumentTransactionOperationRegistry(),
		writeSnapshot: writeHostArgumentTransactionRegistrySnapshot,
	}
	registry.lock.Lock()
	defer registry.lock.Unlock()
	if err := registry.load(); err != nil {
		return nil, err
	}
	return registry, nil
}

func (r *FileHostArgumentTransactionOperationRegistry) load() error {
	data, err := os.ReadFile(r.path)
	if errors.Is(err, os.ErrNotExist) {
		return r.persistLocked()
	}
	if err != nil {
		// On Windows (including Cygwin-mounted temp directories), opening a
		// directory with ReadFile may report ERROR_INVALID_FUNCTION rather
		// than EISDIR. A directory cannot contain a registry snapshot at this
		// file path; treat it as an absent snapshot so callers observe the
		// rolled-back in-memory state instead of a platform-specific read error.
		if info, statErr := os.Stat(r.path); statErr == nil && info.IsDir() {
			r.memory.mu.Lock()
			r.memory.operations = make(map[hostArgumentTransactionRegistryKey]memoryHostArgumentTransactionOperation)
			r.memory.mu.Unlock()
			return nil
		}
		return fmt.Errorf("govba: read transaction registry: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var snapshot hostArgumentTransactionRegistryFileSnapshot
	if err := decoder.Decode(&snapshot); err != nil {
		return fmt.Errorf("%w: decode registry snapshot: %v", ErrHostArgumentTransactionRecordCorrupt, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("%w: trailing registry snapshot data", ErrHostArgumentTransactionRecordCorrupt)
	}
	if snapshot.Version != hostArgumentTransactionRegistryFileVersion {
		return fmt.Errorf("%w: got %d, supported %d", ErrHostArgumentTransactionRegistryFileVersion, snapshot.Version, hostArgumentTransactionRegistryFileVersion)
	}
	loaded := make(map[hostArgumentTransactionRegistryKey]memoryHostArgumentTransactionOperation, len(snapshot.Records))
	for _, record := range snapshot.Records {
		if err := ValidateHostArgumentTransactionRegistryRecord(record); err != nil {
			return err
		}
		key := hostArgumentTransactionRegistryKey{
			domainIdentity: record.DomainIdentity,
			operationID:    record.Resolution.OperationID,
		}
		if _, exists := loaded[key]; exists {
			return fmt.Errorf("%w: duplicate domain/operation key", ErrHostArgumentTransactionRecordCorrupt)
		}
		loaded[key] = memoryHostArgumentTransactionOperation{resolution: record.Resolution}
	}
	r.memory.mu.Lock()
	r.memory.operations = loaded
	r.memory.mu.Unlock()
	return nil
}

func (r *FileHostArgumentTransactionOperationRegistry) persistLocked() error {
	_, err := r.persistLockedWithCommitPoint()
	return err
}

func (r *FileHostArgumentTransactionOperationRegistry) persistLockedWithCommitPoint() (bool, error) {
	r.memory.mu.RLock()
	records := make([]HostArgumentTransactionRegistryRecord, 0, len(r.memory.operations))
	for key, operation := range r.memory.operations {
		record, err := NewHostArgumentTransactionRegistryRecord(key.domainIdentity, operation.resolution)
		if err != nil {
			r.memory.mu.RUnlock()
			return false, err
		}
		records = append(records, record)
	}
	r.memory.mu.RUnlock()
	sort.Slice(records, func(i, j int) bool {
		if records[i].DomainIdentity != records[j].DomainIdentity {
			return records[i].DomainIdentity < records[j].DomainIdentity
		}
		return records[i].Resolution.OperationID < records[j].Resolution.OperationID
	})
	data, err := json.Marshal(hostArgumentTransactionRegistryFileSnapshot{
		Version: hostArgumentTransactionRegistryFileVersion,
		Records: records,
	})
	if err != nil {
		return false, fmt.Errorf("govba: encode transaction registry snapshot: %w", err)
	}
	write := r.writeSnapshot
	if write == nil {
		write = writeHostArgumentTransactionRegistrySnapshot
	}
	return write(r.path, data)
}

func writeHostArgumentTransactionRegistrySnapshot(path string, data []byte) (bool, error) {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, ".govba-registry-*.tmp")
	if err != nil {
		return false, fmt.Errorf("govba: create registry temp file: %w", err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0600); err != nil {
		_ = temp.Close()
		return false, fmt.Errorf("govba: set registry file permissions: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return false, fmt.Errorf("govba: write registry snapshot: %w", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return false, fmt.Errorf("govba: sync registry snapshot: %w", err)
	}
	if err := temp.Close(); err != nil {
		return false, fmt.Errorf("govba: close registry snapshot: %w", err)
	}
	if err := os.Rename(tempName, path); err != nil {
		return false, fmt.Errorf("govba: atomically replace registry snapshot: %w", err)
	}
	// Windows does not support opening/syncing directories through the same
	// portable API. The file itself is synced before rename on every platform.
	if runtime.GOOS != "windows" {
		directory, err := os.Open(dir)
		if err != nil {
			return true, fmt.Errorf("govba: open registry directory for sync: %w", err)
		}
		syncErr := directory.Sync()
		closeErr := directory.Close()
		if syncErr != nil {
			return true, fmt.Errorf("govba: sync registry directory: %w", syncErr)
		}
		if closeErr != nil {
			return true, fmt.Errorf("govba: close registry directory: %w", closeErr)
		}
	}
	return true, nil
}

func (r *FileHostArgumentTransactionOperationRegistry) withMutation(mutate func() error) error {
	before := r.cloneOperations()
	if err := mutate(); err != nil {
		return err
	}
	if renamed, err := r.persistLockedWithCommitPoint(); err != nil {
		if !renamed {
			r.replaceOperations(before)
		}
		return err
	}
	return nil
}

func (r *FileHostArgumentTransactionOperationRegistry) cloneOperations() map[hostArgumentTransactionRegistryKey]memoryHostArgumentTransactionOperation {
	r.memory.mu.RLock()
	defer r.memory.mu.RUnlock()
	cloned := make(map[hostArgumentTransactionRegistryKey]memoryHostArgumentTransactionOperation, len(r.memory.operations))
	for key, value := range r.memory.operations {
		cloned[key] = value
	}
	return cloned
}

func (r *FileHostArgumentTransactionOperationRegistry) replaceOperations(operations map[hostArgumentTransactionRegistryKey]memoryHostArgumentTransactionOperation) {
	r.memory.mu.Lock()
	r.memory.operations = operations
	r.memory.mu.Unlock()
}

func (r *FileHostArgumentTransactionOperationRegistry) Reserve(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string) (HostArgumentTransactionResolution, bool, error) {
	r.lock.Lock()
	defer r.lock.Unlock()
	if err := r.load(); err != nil {
		return HostArgumentTransactionResolution{}, false, err
	}
	if existing, err := r.memory.Get(domainIdentity, operationID, requestFingerprint); err == nil {
		return existing, false, nil
	} else if !errors.Is(err, ErrHostArgumentTransactionOperationNotFound) {
		return HostArgumentTransactionResolution{}, false, err
	}
	var resolution HostArgumentTransactionResolution
	var created bool
	err := r.withMutation(func() error {
		var err error
		resolution, created, err = r.memory.Reserve(domainIdentity, operationID, requestFingerprint)
		return err
	})
	if err != nil {
		return HostArgumentTransactionResolution{}, false, err
	}
	return resolution, created, nil
}

func (r *FileHostArgumentTransactionOperationRegistry) Get(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string) (HostArgumentTransactionResolution, error) {
	r.lock.Lock()
	defer r.lock.Unlock()
	if err := r.load(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	return r.memory.Get(domainIdentity, operationID, requestFingerprint)
}

func (r *FileHostArgumentTransactionOperationRegistry) CompareAndTransition(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string, expected, next HostArgumentTransactionResolutionState, resultToken string) (HostArgumentTransactionResolution, error) {
	r.lock.Lock()
	defer r.lock.Unlock()
	if err := r.load(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	var resolution HostArgumentTransactionResolution
	err := r.withMutation(func() error {
		var err error
		resolution, err = r.memory.CompareAndTransition(domainIdentity, operationID, requestFingerprint, expected, next, resultToken)
		return err
	})
	if err != nil {
		return resolution, err
	}
	return resolution, nil
}

// CompareAndTransitionWithFencingEpoch persists the epoch and state in
// one atomic registry snapshot publication.
func (r *FileHostArgumentTransactionOperationRegistry) CompareAndTransitionWithFencingEpoch(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string, expected, next HostArgumentTransactionResolutionState, resultToken string, fencingEpoch uint64) (HostArgumentTransactionResolution, error) {
	if fencingEpoch == 0 { return HostArgumentTransactionResolution{}, fmt.Errorf("%w: positive fencing epoch is required", ErrInvalidHostArgumentTransaction) }
	r.lock.Lock()
	defer r.lock.Unlock()
	if err := r.load(); err != nil { return HostArgumentTransactionResolution{}, err }
	var resolution HostArgumentTransactionResolution
	err := r.withMutation(func() error {
		var err error
		resolution, err = r.memory.CompareAndTransitionWithFencingEpoch(domainIdentity, operationID, requestFingerprint, expected, next, resultToken, fencingEpoch)
		return err
	})
	if err != nil { return resolution, err }
	return resolution, nil
}

// AdvanceFencingEpoch durably publishes the lease owner's epoch in the
// same atomic snapshot used for operation state.
func (r *FileHostArgumentTransactionOperationRegistry) AdvanceFencingEpoch(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string, fencingEpoch uint64) (HostArgumentTransactionResolution, error) {
	if fencingEpoch == 0 { return HostArgumentTransactionResolution{}, fmt.Errorf("%w: positive fencing epoch is required", ErrInvalidHostArgumentTransaction) }
	r.lock.Lock()
	defer r.lock.Unlock()
	if err := r.load(); err != nil { return HostArgumentTransactionResolution{}, err }
	var resolution HostArgumentTransactionResolution
	err := r.withMutation(func() error {
		var err error
		resolution, err = r.memory.AdvanceFencingEpoch(domainIdentity, operationID, requestFingerprint, fencingEpoch)
		return err
	})
	if err != nil { return resolution, err }
	return resolution, nil
}

func (r *FileHostArgumentTransactionOperationRegistry) ResolveUnknownHostArgumentTransactionAsAborted(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string, evidence HostArgumentTransactionAbortEvidence) (HostArgumentTransactionResolution, error) {
	r.lock.Lock()
	defer r.lock.Unlock()
	if err := r.load(); err != nil {
		return HostArgumentTransactionResolution{}, err
	}
	var resolution HostArgumentTransactionResolution
	err := r.withMutation(func() error {
		var err error
		resolution, err = r.memory.ResolveUnknownHostArgumentTransactionAsAborted(domainIdentity, operationID, requestFingerprint, evidence)
		return err
	})
	if err != nil {
		return resolution, err
	}
	return resolution, nil
}


func (r *FileHostArgumentTransactionOperationRegistry) ResolveUnknownHostArgumentTransactionAsAbortedWithFencingEpoch(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string, evidence HostArgumentTransactionAbortEvidence, fencingEpoch uint64) (HostArgumentTransactionResolution, error) {
	if fencingEpoch == 0 { return HostArgumentTransactionResolution{}, fmt.Errorf("%w: positive fencing epoch is required", ErrInvalidHostArgumentTransaction) }
	r.lock.Lock(); defer r.lock.Unlock()
	if err := r.load(); err != nil { return HostArgumentTransactionResolution{}, err }
	var resolution HostArgumentTransactionResolution
	err := r.withMutation(func() error {
		var err error
		resolution, err = r.memory.ResolveUnknownHostArgumentTransactionAsAbortedWithFencingEpoch(domainIdentity, operationID, requestFingerprint, evidence, fencingEpoch)
		return err
	})
	if err != nil { return resolution, err }
	return resolution, nil
}

var _ HostArgumentTransactionOperationRegistry = (*FileHostArgumentTransactionOperationRegistry)(nil)
var _ HostArgumentTransactionUnknownAbortResolver = (*FileHostArgumentTransactionOperationRegistry)(nil)
var _ HostArgumentTransactionFencedOperationRegistry = (*FileHostArgumentTransactionOperationRegistry)(nil)
