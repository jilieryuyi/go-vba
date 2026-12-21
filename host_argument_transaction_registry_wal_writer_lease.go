package govba

import (
	"bytes"
	"crypto/rand"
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

// ErrHostArgumentTransactionWALWriterOwned reports that another process
// already owns the WAL writer lease. The lock marker is intentionally not
// reclaimed automatically after a crash.
var ErrHostArgumentTransactionWALWriterOwned = errors.New("govba: transaction WAL writer lease already exists")

type hostArgumentTransactionWALWriterLeaseRecord struct {
	Version   int    `json:"version"`
	PID       int    `json:"pid"`
	Hostname  string `json:"hostname"`
	Token     string `json:"token"`
	WALPath   string `json:"wal_path"`
	CreatedAt string `json:"created_at"`
}

type hostArgumentTransactionWALWriterLease struct {
	path          string
	data          []byte
	directoryInfo os.FileInfo
	directory   *os.File
	syncDirectory func(string) error
}

var hostArgumentTransactionWALWriterLeases = struct {
	sync.Mutex
	byPath map[string]*hostArgumentTransactionWALWriterLeaseEntry
}{byPath: make(map[string]*hostArgumentTransactionWALWriterLeaseEntry)}

type hostArgumentTransactionWALWriterLeaseEntry struct {
	lease *hostArgumentTransactionWALWriterLease
	refs  int
}

// acquireHostArgumentTransactionWALWriterLease permits multiple handles in
// this process while excluding independent processes through O_EXCL.
func acquireHostArgumentTransactionWALWriterLease(walPath string) (*hostArgumentTransactionWALWriterLease, error) {
	return acquireHostArgumentTransactionWALWriterLeaseWithVerifier(walPath, nil)
}

// acquireHostArgumentTransactionWALWriterLeaseWithVerifier scopes the
// post-create verification seam to one acquire attempt. A nil verifier uses
// the production directory-identity check.
func acquireHostArgumentTransactionWALWriterLeaseWithVerifier(
	walPath string,
	verifyAfterCreate func(*hostArgumentTransactionWALWriterLease) error,
) (leaseResult *hostArgumentTransactionWALWriterLease, retErr error) {
	if verifyAfterCreate == nil {
		verifyAfterCreate = verifyHostArgumentTransactionWALWriterDirectory
	}
	lockPath := walPath + ".writer-lock"
	directoryInfo, err := os.Stat(filepath.Dir(lockPath))
	if err != nil {
		return nil, fmt.Errorf("govba: inspect WAL writer lease directory: %w", err)
	}
	if !directoryInfo.IsDir() {
		return nil, fmt.Errorf("govba: WAL writer lease parent is not a directory")
	}
	hostArgumentTransactionWALWriterLeases.Lock()
	defer hostArgumentTransactionWALWriterLeases.Unlock()

	if entry := hostArgumentTransactionWALWriterLeases.byPath[walPath]; entry != nil {
		if !os.SameFile(directoryInfo, entry.lease.directoryInfo) {
			return nil, fmt.Errorf("govba: WAL writer lease directory changed; refusing to reuse a lease for %s", walPath)
		}
		if entry.refs > 0 {
			if err := verifyHostArgumentTransactionWALWriterDirectory(entry.lease); err != nil {
				return nil, err
			}
			if entry.refs == int(^uint(0)>>1) {
				return nil, fmt.Errorf("govba: WAL writer lease reference count exhausted")
			}
			entry.refs++
			return entry.lease, nil
		}
		// Finish a previous final-close cleanup before publishing a new lease.
		if err := removeHostArgumentTransactionWALWriterLeaseMarkerLocked(entry.lease); err != nil {
			return nil, err
		}
		if entry.lease.directory != nil {
			if err := entry.lease.directory.Close(); err != nil {
				return nil, fmt.Errorf("govba: close pinned WAL writer lease directory before reacquire: %w", err)
			}
			entry.lease.directory = nil
		}
		delete(hostArgumentTransactionWALWriterLeases.byPath, walPath)
	}

	tokenBytes := make([]byte, 16)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, fmt.Errorf("govba: create WAL writer lease token: %w", err)
	}
	hostname, _ := os.Hostname()
	record := hostArgumentTransactionWALWriterLeaseRecord{
		Version: 1, PID: os.Getpid(), Hostname: hostname,
		Token: hex.EncodeToString(tokenBytes), WALPath: walPath,
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	data, err := json.Marshal(record)
	if err != nil {
		return nil, fmt.Errorf("govba: encode WAL writer lease: %w", err)
	}
	directoryHandle, err := os.Open(filepath.Dir(lockPath))
	if err != nil {
		return nil, fmt.Errorf("govba: open pinned WAL writer lease directory: %w", err)
	}
	keepDirectoryHandle := false
	defer func() {
		if !keepDirectoryHandle {
			if closeErr := directoryHandle.Close(); closeErr != nil {
				retErr = errors.Join(retErr, fmt.Errorf("govba: close pinned WAL writer lease directory after failed acquisition: %w", closeErr))
			}
		}
	}()
	pinnedDirectoryInfo, err := directoryHandle.Stat()
	if err != nil || !pinnedDirectoryInfo.IsDir() || !os.SameFile(directoryInfo, pinnedDirectoryInfo) {
		if err != nil {
			return nil, fmt.Errorf("govba: inspect pinned WAL writer lease directory: %w", err)
		}
		return nil, fmt.Errorf("govba: WAL writer lease directory changed before acquisition")
	}
	file, err := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directoryHandle, lockPath, directoryInfo, 0600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			existing, readErr := os.ReadFile(lockPath)
			if readErr != nil {
				return nil, fmt.Errorf("%w: %s (cannot read marker: %v)", ErrHostArgumentTransactionWALWriterOwned, lockPath, readErr)
			}
			return nil, fmt.Errorf("%w: %s (%s)", ErrHostArgumentTransactionWALWriterOwned, lockPath, string(existing))
		}
		return nil, fmt.Errorf("govba: create WAL writer lease marker: %w", err)
	}
	createdInfo, statErr := file.Stat()
	if statErr != nil {
		closeErr := file.Close()
		return nil, errors.Join(
			fmt.Errorf("govba: inspect newly created WAL writer lease marker: %w", statErr),
			func() error { if closeErr != nil { return fmt.Errorf("govba: close WAL writer lease marker after inspection failure: %w", closeErr) }; return nil }(),
		)
	}
	if !createdInfo.Mode().IsRegular() {
		closeErr := file.Close()
		return nil, errors.Join(
			fmt.Errorf("govba: newly created WAL writer lease marker is not a regular file"),
			func() error { if closeErr != nil { return fmt.Errorf("govba: close non-regular WAL writer lease marker: %w", closeErr) }; return nil }(),
		)
	}
	if err := writeAll(file, data); err != nil {
		closeErr := file.Close()
		cleanupErr := removeCreatedHostArgumentTransactionWALWriterLeaseMarker(lockPath, directoryInfo, createdInfo)
		return nil, errors.Join(
			fmt.Errorf("govba: write WAL writer lease marker: %w", err),
			func() error { if closeErr != nil { return fmt.Errorf("govba: close WAL writer lease marker after write failure: %w", closeErr) }; return nil }(),
			cleanupErr,
		)
	}
	if err := file.Sync(); err != nil {
		closeErr := file.Close()
		cleanupErr := removeCreatedHostArgumentTransactionWALWriterLeaseMarker(lockPath, directoryInfo, createdInfo)
		return nil, errors.Join(
			fmt.Errorf("govba: sync WAL writer lease marker: %w", err),
			func() error { if closeErr != nil { return fmt.Errorf("govba: close WAL writer lease marker after sync failure: %w", closeErr) }; return nil }(),
			cleanupErr,
		)
	}
	if err := file.Close(); err != nil {
		cleanupErr := removeCreatedHostArgumentTransactionWALWriterLeaseMarker(lockPath, directoryInfo, createdInfo)
		return nil, errors.Join(fmt.Errorf("govba: close WAL writer lease marker: %w", err), cleanupErr)
	}
	if err := directoryHandle.Sync(); err != nil {
		cleanupErr := removeCreatedHostArgumentTransactionWALWriterLeaseMarker(lockPath, directoryInfo, createdInfo)
		return nil, errors.Join(fmt.Errorf("govba: persist WAL writer lease directory entry: %w", err), cleanupErr)
	}
	lease := &hostArgumentTransactionWALWriterLease{path: lockPath, data: data, directoryInfo: directoryInfo, directory: directoryHandle, syncDirectory: syncWALSnapshotDirectory}
	if err := verifyAfterCreate(lease); err != nil {
		cleanupErr := removeCreatedHostArgumentTransactionWALWriterLeaseMarker(lockPath, directoryInfo, createdInfo)
		return nil, errors.Join(err, cleanupErr)
	}
	hostArgumentTransactionWALWriterLeases.byPath[walPath] = &hostArgumentTransactionWALWriterLeaseEntry{lease: lease, refs: 1}
	keepDirectoryHandle = true
	return lease, nil
}

// removeCreatedHostArgumentTransactionWALWriterLeaseMarker removes only the
// exact regular file created by this acquire attempt. It deliberately leaves
// a replaced entry untouched rather than deleting an unrelated marker.
func removeCreatedHostArgumentTransactionWALWriterLeaseMarker(path string, directoryInfo, createdInfo os.FileInfo) error {
	if directoryInfo == nil || createdInfo == nil || !createdInfo.Mode().IsRegular() {
		return fmt.Errorf("govba: cannot verify newly created WAL writer lease marker identity")
	}
	currentDirectory, err := os.Stat(filepath.Dir(path))
	if err != nil || !currentDirectory.IsDir() || !os.SameFile(directoryInfo, currentDirectory) {
		return fmt.Errorf("govba: WAL writer lease directory changed; refusing failed-create cleanup")
	}
	currentMarker, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("govba: inspect WAL writer lease during failed-create cleanup: %w", err)
	}
	if !currentMarker.Mode().IsRegular() || !os.SameFile(createdInfo, currentMarker) {
		return fmt.Errorf("govba: WAL writer lease marker changed; refusing failed-create cleanup")
	}
	if err := removeHostArgumentTransactionWALLeaseMarker(path, directoryInfo, createdInfo); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("govba: remove failed WAL writer lease marker: %w", err)
	}
	if err := syncWALSnapshotDirectory(filepath.Dir(path)); err != nil {
		return fmt.Errorf("govba: persist failed WAL writer lease cleanup: %w", err)
	}
	return nil
}

func verifyHostArgumentTransactionWALWriterDirectory(lease *hostArgumentTransactionWALWriterLease) error {
	if lease == nil || lease.directoryInfo == nil {
		return fmt.Errorf("govba: WAL writer lease directory identity is unavailable")
	}
	current, err := os.Stat(filepath.Dir(lease.path))
	if err != nil {
		return fmt.Errorf("govba: inspect WAL writer lease directory: %w", err)
	}
	if !current.IsDir() || !os.SameFile(lease.directoryInfo, current) {
		return fmt.Errorf("govba: WAL writer lease directory changed; refusing marker mutation at %s", filepath.Dir(lease.path))
	}
	return nil
}

func syncHostArgumentTransactionWALWriterLeaseDirectory(lease *hostArgumentTransactionWALWriterLease) error {
	if lease != nil && lease.directory != nil {
		return lease.directory.Sync()
	}
	if lease != nil && lease.syncDirectory != nil {
		return lease.syncDirectory(filepath.Dir(lease.path))
	}
	if lease == nil {
		return fmt.Errorf("govba: WAL writer lease is unavailable")
	}
	return syncWALSnapshotDirectory(filepath.Dir(lease.path))
}

func removeHostArgumentTransactionWALWriterLeaseMarkerLocked(lease *hostArgumentTransactionWALWriterLease) error {
	if err := verifyHostArgumentTransactionWALWriterDirectory(lease); err != nil {
		return err
	}
	markerInfo, err := os.Lstat(lease.path)
	if errors.Is(err, os.ErrNotExist) {
		// The previous attempt may have removed the marker but failed to
		// sync its directory. Retry the sync before treating cleanup as durable.
		if err := syncHostArgumentTransactionWALWriterLeaseDirectory(lease); err != nil {
			return fmt.Errorf("govba: persist WAL writer lease removal: %w", err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("govba: inspect WAL writer lease before release: %w", err)
	}
	if !markerInfo.Mode().IsRegular() {
		return fmt.Errorf("govba: WAL writer lease marker is not a regular file; refusing to remove %s", lease.path)
	}
	marker, err := os.Open(lease.path)
	if err != nil {
		return fmt.Errorf("govba: open WAL writer lease before release: %w", err)
	}
	openedInfo, statErr := marker.Stat()
	if statErr != nil {
		return errors.Join(
			fmt.Errorf("govba: inspect opened WAL writer lease before release: %w", statErr),
			func() error { if err := marker.Close(); err != nil { return fmt.Errorf("govba: close WAL writer lease after inspection failure: %w", err) }; return nil }(),
		)
	}
	if !openedInfo.Mode().IsRegular() || !os.SameFile(markerInfo, openedInfo) {
		return errors.Join(
			fmt.Errorf("govba: WAL writer lease marker changed during release inspection; refusing to remove %s", lease.path),
			func() error { if err := marker.Close(); err != nil { return fmt.Errorf("govba: close replaced WAL writer lease handle: %w", err) }; return nil }(),
		)
	}
	current, readErr := io.ReadAll(io.LimitReader(marker, int64(len(lease.data))+1))
	closeErr := marker.Close()
	if readErr != nil {
		return errors.Join(
			fmt.Errorf("govba: read WAL writer lease before release: %w", readErr),
			func() error { if closeErr != nil { return fmt.Errorf("govba: close WAL writer lease after read failure: %w", closeErr) }; return nil }(),
		)
	}
	if closeErr != nil {
		return fmt.Errorf("govba: close WAL writer lease before release: %w", closeErr)
	}
	if !bytes.Equal(current, lease.data) {
		return fmt.Errorf("govba: WAL writer lease marker changed; refusing to remove %s", lease.path)
	}
	if err := verifyHostArgumentTransactionWALWriterDirectory(lease); err != nil {
		return err
	}
	currentInfo, err := os.Lstat(lease.path)
	if err != nil {
		return fmt.Errorf("govba: re-inspect WAL writer lease before release: %w", err)
	}
	if !currentInfo.Mode().IsRegular() || !os.SameFile(markerInfo, currentInfo) {
		return fmt.Errorf("govba: WAL writer lease marker changed before release; refusing to remove %s", lease.path)
	}
	if err := removeHostArgumentTransactionWALLeaseMarker(lease.path, lease.directoryInfo, markerInfo); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("govba: remove WAL writer lease marker: %w", err)
	}
	if err := syncHostArgumentTransactionWALWriterLeaseDirectory(lease); err != nil {
		return fmt.Errorf("govba: persist WAL writer lease removal: %w", err)
	}
	return nil
}

func releaseHostArgumentTransactionWALWriterLease(walPath string, lease *hostArgumentTransactionWALWriterLease) error {
	if lease == nil {
		return nil
	}
	hostArgumentTransactionWALWriterLeases.Lock()
	defer hostArgumentTransactionWALWriterLeases.Unlock()
	entry := hostArgumentTransactionWALWriterLeases.byPath[walPath]
	if entry == nil || entry.lease != lease {
		return fmt.Errorf("govba: WAL writer lease ownership bookkeeping mismatch")
	}
	if entry.refs > 1 {
		entry.refs--
		return nil
	}
	// Keep a zero-reference entry if final marker cleanup fails. A later
	// acquire can finish cleanup before publishing a replacement lease.
	entry.refs = 0
	if err := removeHostArgumentTransactionWALWriterLeaseMarkerLocked(lease); err != nil {
		return err
	}
	if lease.directory != nil {
		if err := lease.directory.Close(); err != nil {
			return fmt.Errorf("govba: close pinned WAL writer lease directory after release: %w", err)
		}
		lease.directory = nil
	}
	delete(hostArgumentTransactionWALWriterLeases.byPath, walPath)
	return nil
}

// RemoveVerifiedStaleHostArgumentTransactionWALWriterLease removes a leftover
// marker only after the caller has independently verified that the former
// writer process is stopped and no other writer can access this WAL. This
// function does not attempt PID-based liveness detection.
func RemoveVerifiedStaleHostArgumentTransactionWALWriterLease(walPath, verification string) error {
	if verification == "" {
		return fmt.Errorf("%w: explicit verification record is required", ErrInvalidHostArgumentTransaction)
	}
	absolute, err := filepath.Abs(walPath)
	if err != nil {
		return err
	}
	absolute, err = canonicalHostArgumentTransactionWALPath(absolute)
	if err != nil {
		return err
	}
	hostArgumentTransactionWALWriterLeases.Lock()
	defer hostArgumentTransactionWALWriterLeases.Unlock()
	if hostArgumentTransactionWALWriterLeases.byPath[absolute] != nil {
		return fmt.Errorf("govba: WAL writer is active in this process")
	}
	lockPath := absolute + ".writer-lock"
	parentPath := filepath.Dir(lockPath)
	parentInfo, err := os.Stat(parentPath)
	if err != nil {
		return fmt.Errorf("govba: inspect stale WAL writer lease directory: %w", err)
	}
	if !parentInfo.IsDir() {
		return fmt.Errorf("govba: stale WAL writer lease parent is not a directory")
	}
	markerInfo, err := os.Lstat(lockPath)
	if err != nil {
		return err
	}
	if !markerInfo.Mode().IsRegular() {
		return fmt.Errorf("govba: stale WAL writer lease marker is not a regular file; refusing cleanup")
	}
	marker, err := os.Open(lockPath)
	if err != nil {
		return err
	}
	openedInfo, statErr := marker.Stat()
	if statErr != nil {
		return errors.Join(
			fmt.Errorf("govba: inspect stale WAL writer lease marker: %w", statErr),
			func() error { if err := marker.Close(); err != nil { return fmt.Errorf("govba: close stale WAL writer lease after inspection failure: %w", err) }; return nil }(),
		)
	}
	if !openedInfo.Mode().IsRegular() || !os.SameFile(markerInfo, openedInfo) {
		return errors.Join(
			fmt.Errorf("govba: stale WAL writer lease marker changed during inspection; refusing cleanup"),
			func() error { if err := marker.Close(); err != nil { return fmt.Errorf("govba: close replaced stale WAL writer lease handle: %w", err) }; return nil }(),
		)
	}
	const maxWALWriterLeaseMarkerSize = 64 << 10
	data, readErr := io.ReadAll(io.LimitReader(marker, maxWALWriterLeaseMarkerSize+1))
	closeErr := marker.Close()
	if readErr != nil {
		return errors.Join(
			fmt.Errorf("govba: read stale WAL writer lease marker: %w", readErr),
			func() error { if closeErr != nil { return fmt.Errorf("govba: close stale WAL writer lease after read failure: %w", closeErr) }; return nil }(),
		)
	}
	if closeErr != nil {
		return fmt.Errorf("govba: close stale WAL writer lease marker: %w", closeErr)
	}
	if len(data) > maxWALWriterLeaseMarkerSize {
		return fmt.Errorf("govba: stale WAL writer lease marker exceeds %d bytes; refusing cleanup", maxWALWriterLeaseMarkerSize)
	}
	var record hostArgumentTransactionWALWriterLeaseRecord
	decoder := json.NewDecoder(bytes.NewReader(data))
	var firstValue json.RawMessage
	if decodeErr := decoder.Decode(&firstValue); decodeErr == nil {
		if err := json.Unmarshal(firstValue, &record); err != nil {
			return fmt.Errorf("govba: WAL writer lease marker is a complete but invalid JSON value; refusing stale cleanup: %w", err)
		}
		// A complete JSON object must have one unambiguous, fully supported
		// representation before it can authorize stale-marker removal.
		if err := validateUniqueWALSnapshotJSONKeys(data); err != nil {
			return fmt.Errorf("govba: invalid WAL writer lease marker; refusing stale cleanup: %w", err)
		}
		strictDecoder := json.NewDecoder(bytes.NewReader(data))
		strictDecoder.DisallowUnknownFields()
		if err := strictDecoder.Decode(&record); err != nil {
			return fmt.Errorf("govba: decode WAL writer lease marker: %w", err)
		}
		var trailing any
		if err := strictDecoder.Decode(&trailing); err != io.EOF {
			if err == nil {
				return fmt.Errorf("govba: WAL writer lease marker contains trailing JSON; refusing stale cleanup")
			}
			return fmt.Errorf("govba: WAL writer lease marker has trailing data; refusing stale cleanup: %w", err)
		}
		token, tokenErr := hex.DecodeString(record.Token)
		if record.Version != 1 || record.WALPath != absolute ||
			record.PID <= 0 || tokenErr != nil || len(token) != 16 {
			return fmt.Errorf("govba: WAL writer lease marker belongs to a different or unsupported lease; refusing stale cleanup")
		}
		if _, err := time.Parse(time.RFC3339Nano, record.CreatedAt); err != nil {
			return fmt.Errorf("govba: WAL writer lease marker has an invalid creation time; refusing stale cleanup: %w", err)
		}
	}
	// A process may die while initially writing the marker, leaving truncated
	// JSON. The explicit operator verification above the API boundary is the
	// authority for removing such an incomplete marker. A syntactically
	// complete marker, however, must pass the strict validation above.
	currentParent, err := os.Stat(parentPath)
	if err != nil || !currentParent.IsDir() || !os.SameFile(parentInfo, currentParent) {
		return fmt.Errorf("govba: stale WAL writer lease directory changed; refusing cleanup")
	}
	currentMarker, err := os.Lstat(lockPath)
	if err != nil {
		return err
	}
	if !currentMarker.Mode().IsRegular() || !os.SameFile(markerInfo, currentMarker) {
		return fmt.Errorf("govba: stale WAL writer lease marker changed before removal; refusing cleanup")
	}
	if err := removeHostArgumentTransactionWALLeaseMarker(lockPath, parentInfo, markerInfo); err != nil {
		return fmt.Errorf("govba: remove verified stale WAL writer lease: %w", err)
	}
	if err := syncWALSnapshotDirectory(parentPath); err != nil {
		return fmt.Errorf("govba: persist verified stale WAL writer lease removal: %w", err)
	}
	return nil
}
