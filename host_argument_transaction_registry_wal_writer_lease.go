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
	"strings"
	"sync"
	"time"
)

// ErrHostArgumentTransactionWALWriterOwned reports that another process
// already owns the WAL writer lease. The lock marker is intentionally not
// reclaimed automatically after a crash.
var ErrHostArgumentTransactionWALWriterOwned = errors.New("govba: transaction WAL writer lease already exists")

const maxWALWriterLeaseMarkerSize = 64 << 10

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
	directory      *os.File
	closeDirectory func() error
	syncDirectory       func(string) error
	syncDirectoryHandle func(*os.File) error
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
		// Marker removal and directory sync have completed. Retire the map
		// entry before closing: os.File.Close makes the handle unusable even
		// when it reports an error, so retaining it would poison every retry.
		delete(hostArgumentTransactionWALWriterLeases.byPath, walPath)
		if entry.lease.directory != nil {
			closeErr := closeHostArgumentTransactionWALWriterLeaseDirectory(entry.lease)
			entry.lease.directory = nil
			if closeErr != nil {
				return nil, fmt.Errorf("govba: close pinned WAL writer lease directory before reacquire: %w", closeErr)
			}
		}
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
	directoryHandle, err := openHostArgumentTransactionStoreDirectoryPlatform(filepath.Dir(lockPath), directoryInfo)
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
			existing, openErr := openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directoryHandle, lockPath)
			if openErr != nil {
				return nil, fmt.Errorf("%w: %s (cannot safely open marker through pinned directory: %v)", ErrHostArgumentTransactionWALWriterOwned, lockPath, openErr)
			}
			const maxExistingMarkerDiagnosticSize = 4 << 10
			diagnostic, readErr := io.ReadAll(io.LimitReader(existing, maxExistingMarkerDiagnosticSize+1))
			closeErr := existing.Close()
			if readErr != nil || closeErr != nil {
				return nil, errors.Join(
					fmt.Errorf("%w: %s (cannot read existing marker safely)", ErrHostArgumentTransactionWALWriterOwned, lockPath),
					readErr,
					closeErr,
				)
			}
			if len(diagnostic) > maxExistingMarkerDiagnosticSize {
				diagnostic = append(diagnostic[:maxExistingMarkerDiagnosticSize], []byte("…")...)
			}
			return nil, fmt.Errorf("%w: %s (%s)", ErrHostArgumentTransactionWALWriterOwned, lockPath, string(diagnostic))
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

	cleanupFailedCreate := func(cause error) error {
		pending := &hostArgumentTransactionWALWriterLease{path: lockPath, data: data, directoryInfo: directoryInfo, directory: directoryHandle, closeDirectory: directoryHandle.Close, syncDirectory: syncWALSnapshotDirectory}
		// The pinned handle still names the original directory after a rename,
		// but failed-acquire rollback must not mutate that displaced directory
		// once the WAL path has been rebound to a replacement directory. Keep
		// the handle and marker for an explicit, later recovery decision.
		cleanupErr := verifyHostArgumentTransactionWALWriterLeaseDirectoryPath(lockPath, directoryInfo)
		if cleanupErr == nil {
			cleanupErr = removeCreatedHostArgumentTransactionWALWriterLeaseMarker(directoryHandle, lockPath, directoryInfo, createdInfo)
		}
		if cleanupErr != nil {
			// Keep the directory capability reachable so a later acquire can
			// retry cleanup instead of closing the only safe cleanup handle.
			hostArgumentTransactionWALWriterLeases.byPath[walPath] = &hostArgumentTransactionWALWriterLeaseEntry{lease: pending, refs: 0}
			keepDirectoryHandle = true
		}
		return errors.Join(cause, cleanupErr)
	}
	refreshCreatedInfo := func() error {
		// Capture the identity through a fresh handle after the writer handle
		// has been closed. On Windows, file size and last-write metadata can
		// still change as the final handle closes, so Stat on the open writer
		// handle is not a stable cleanup identity.
		marker, openErr := openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directoryHandle, lockPath)
		if openErr != nil {
			return fmt.Errorf("govba: reopen newly created WAL writer lease marker for identity: %w", openErr)
		}
		currentInfo, statErr := marker.Stat()
		closeErr := marker.Close()
		if statErr != nil || closeErr != nil {
			return errors.Join(fmt.Errorf("govba: inspect newly created WAL writer lease marker metadata"), statErr, closeErr)
		}
		if !currentInfo.Mode().IsRegular() {
			return fmt.Errorf("govba: newly created WAL writer lease marker is no longer a regular file")
		}
		createdInfo = currentInfo
		return nil
	}
	if err := writeAll(file, data); err != nil {
		closeErr := file.Close()
		metadataErr := refreshCreatedInfo()
		return nil, cleanupFailedCreate(errors.Join(
			fmt.Errorf("govba: write WAL writer lease marker: %w", err),
			metadataErr,
			func() error { if closeErr != nil { return fmt.Errorf("govba: close WAL writer lease marker after write failure: %w", closeErr) }; return nil }(),
		))
	}
	if err := file.Sync(); err != nil {
		closeErr := file.Close()
		metadataErr := refreshCreatedInfo()
		return nil, cleanupFailedCreate(errors.Join(
			fmt.Errorf("govba: sync WAL writer lease marker: %w", err),
			metadataErr,
			func() error { if closeErr != nil { return fmt.Errorf("govba: close WAL writer lease marker after sync failure: %w", closeErr) }; return nil }(),
		))
	}
	if err := file.Close(); err != nil {
		metadataErr := refreshCreatedInfo()
		return nil, cleanupFailedCreate(errors.Join(
			fmt.Errorf("govba: close WAL writer lease marker: %w", err),
			metadataErr,
		))
	}
	if err := refreshCreatedInfo(); err != nil {
		return nil, cleanupFailedCreate(err)
	}
	lease := &hostArgumentTransactionWALWriterLease{path: lockPath, data: data, directoryInfo: directoryInfo, directory: directoryHandle, closeDirectory: directoryHandle.Close, syncDirectory: syncWALSnapshotDirectory}
	if err := syncHostArgumentTransactionWALWriterLeaseDirectory(lease); err != nil {
		return nil, cleanupFailedCreate(fmt.Errorf("govba: persist WAL writer lease directory entry: %w", err))
	}
	if err := verifyAfterCreate(lease); err != nil {
		return nil, cleanupFailedCreate(err)
	}
	hostArgumentTransactionWALWriterLeases.byPath[walPath] = &hostArgumentTransactionWALWriterLeaseEntry{lease: lease, refs: 1}
	keepDirectoryHandle = true
	return lease, nil
}

// removeCreatedHostArgumentTransactionWALWriterLeaseMarker removes only the
// exact regular file created by this acquire attempt. It deliberately leaves
// a replaced entry untouched rather than deleting an unrelated marker.
func removeCreatedHostArgumentTransactionWALWriterLeaseMarker(directory *os.File, path string, directoryInfo, createdInfo os.FileInfo) error {
	return removeCreatedHostArgumentTransactionWALWriterLeaseMarkerWithSync(directory, path, directoryInfo, createdInfo, nil)
}

// The sync callback is invocation-scoped so cleanup retry behavior can be
// tested deterministically. Production callers use the retained directory's
// Sync method.
func removeCreatedHostArgumentTransactionWALWriterLeaseMarkerWithSync(
	directory *os.File,
	path string,
	directoryInfo, createdInfo os.FileInfo,
	syncDirectory func(*os.File) error,
) error {
	if directory == nil || directoryInfo == nil || createdInfo == nil || !createdInfo.Mode().IsRegular() {
		return fmt.Errorf("govba: cannot verify newly created WAL writer lease marker identity")
	}
	pinnedInfo, err := directory.Stat()
	if err != nil || !pinnedInfo.IsDir() || !os.SameFile(directoryInfo, pinnedInfo) {
		return fmt.Errorf("govba: pinned WAL writer lease directory changed; refusing failed-create cleanup")
	}
	syncPinnedDirectory := func() error {
		if syncDirectory != nil {
			return syncDirectory(directory)
		}
		if !walSnapshotDirectorySyncSupported() {
			return nil
		}
		return directory.Sync()
	}
	marker, err := openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, path)
	if errors.Is(err, os.ErrNotExist) {
		// A prior cleanup attempt may have removed the marker but failed to
		// persist that directory mutation. Retry the durability barrier even
		// when there is no marker left to inspect or remove.
		if syncErr := syncPinnedDirectory(); syncErr != nil {
			return fmt.Errorf("govba: persist failed WAL writer lease cleanup: %w", syncErr)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("govba: inspect WAL writer lease through pinned directory during failed-create cleanup: %w", err)
	}
	currentInfo, statErr := marker.Stat()
	closeErr := marker.Close()
	if statErr != nil || closeErr != nil {
		return errors.Join(fmt.Errorf("govba: inspect WAL writer lease during failed-create cleanup"), statErr, closeErr)
	}
	if !currentInfo.Mode().IsRegular() {
		return fmt.Errorf("govba: WAL writer lease marker changed; refusing failed-create cleanup")
	}
	// Delegate identity comparison to the platform's handle-relative removal
	// implementation. On Windows, os.SameFile alone can accept a replacement
	// when the filesystem rapidly recycles a file ID. The pinned helper also
	// compares the immutable metadata captured for the created marker.
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, path, directoryInfo, createdInfo); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("govba: remove failed WAL writer lease marker: %w", err)
	}
	if err := syncPinnedDirectory(); err != nil {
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

func verifyHostArgumentTransactionWALWriterLeaseDirectoryPath(path string, expected os.FileInfo) error {
	if path == "" || expected == nil || !expected.IsDir() {
		return fmt.Errorf("govba: WAL writer lease directory identity is unavailable")
	}
	current, err := os.Stat(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("govba: inspect WAL writer lease parent before marker creation: %w", err)
	}
	if !current.IsDir() || !os.SameFile(expected, current) {
		return fmt.Errorf("govba: WAL writer lease directory changed before marker creation")
	}
	return nil
}

func closeHostArgumentTransactionWALWriterLeaseDirectory(lease *hostArgumentTransactionWALWriterLease) error {
	if lease == nil || lease.directory == nil {
		return nil
	}
	if lease.closeDirectory != nil {
		return lease.closeDirectory()
	}
	return lease.directory.Close()
}

func syncHostArgumentTransactionWALWriterLeaseDirectory(lease *hostArgumentTransactionWALWriterLease) error {
	if lease == nil {
		return fmt.Errorf("govba: WAL writer lease is unavailable")
	}
	// Some supported platforms (notably Windows) cannot durably flush a
	// directory handle. Keep that capability boundary explicit rather than
	// turning every lease acquire/release into an OS-specific failure.
	if !walSnapshotDirectorySyncSupported() {
		return nil
	}
	if lease.syncDirectoryHandle != nil {
		return lease.syncDirectoryHandle(lease.directory)
	}
	if lease.directory != nil {
		return lease.directory.Sync()
	}
	if lease.syncDirectory != nil {
		return lease.syncDirectory(filepath.Dir(lease.path))
	}
	return syncWALSnapshotDirectory(filepath.Dir(lease.path))
}

func removeHostArgumentTransactionWALWriterLeaseMarkerLocked(lease *hostArgumentTransactionWALWriterLease) error {
	if err := verifyHostArgumentTransactionWALWriterDirectory(lease); err != nil {
		return err
	}
	if lease.directory == nil {
		return fmt.Errorf("govba: retained WAL writer lease directory handle is unavailable")
	}
	marker, err := openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(lease.directory, lease.path)
	if errors.Is(err, os.ErrNotExist) {
		// A previous attempt may have removed the marker but failed to sync.
		if err := syncHostArgumentTransactionWALWriterLeaseDirectory(lease); err != nil {
			return fmt.Errorf("govba: persist WAL writer lease removal: %w", err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("govba: inspect WAL writer lease through retained directory: %w", err)
	}
	markerInfo, statErr := marker.Stat()
	if statErr != nil {
		return errors.Join(fmt.Errorf("govba: inspect opened WAL writer lease before release: %w", statErr), marker.Close())
	}
	current, readErr := io.ReadAll(io.LimitReader(marker, int64(len(lease.data))+1))
	closeErr := marker.Close()
	if readErr != nil || closeErr != nil {
		return errors.Join(fmt.Errorf("govba: read WAL writer lease before release"), readErr, closeErr)
	}
	if !markerInfo.Mode().IsRegular() || !bytes.Equal(current, lease.data) {
		return fmt.Errorf("govba: WAL writer lease marker changed; refusing to remove %s", lease.path)
	}
	if err := verifyHostArgumentTransactionWALWriterDirectory(lease); err != nil {
		return err
	}
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(lease.directory, lease.path, lease.directoryInfo, markerInfo); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("govba: remove WAL writer lease marker through retained directory: %w", err)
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
	// Once marker removal is durable, retire bookkeeping before Close. A
	// Close error must not leave an unusable zero-reference handle registered.
	delete(hostArgumentTransactionWALWriterLeases.byPath, walPath)
	if lease.directory != nil {
		closeErr := closeHostArgumentTransactionWALWriterLeaseDirectory(lease)
		lease.directory = nil
		if closeErr != nil {
			return fmt.Errorf("govba: close pinned WAL writer lease directory after release: %w", closeErr)
		}
	}
	return nil
}

func openVerifiedHostArgumentTransactionWALWriterLeaseDirectory(path string, expected os.FileInfo) (*os.File, os.FileInfo, error) {
	directory, err := openHostArgumentTransactionStoreDirectoryPlatform(path, expected)
	if err != nil {
		return nil, nil, fmt.Errorf("govba: open pinned WAL writer lease directory: %w", err)
	}
	info, err := directory.Stat()
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("govba: inspect pinned WAL writer lease directory: %w", err), directory.Close())
	}
	return directory, info, nil
}

// RemoveVerifiedStaleHostArgumentTransactionWALWriterLease removes a leftover
// marker only after the caller has independently verified that the former
// writer process is stopped and no other writer can access this WAL. The
// verification argument is a required, non-empty caller assertion; this
// function neither validates its truth nor persists it as an audit record.
// Callers that need an audit trail must retain that record separately. This
// function does not attempt PID-based liveness detection.
func RemoveVerifiedStaleHostArgumentTransactionWALWriterLease(walPath, verification string) error {
	return removeVerifiedStaleHostArgumentTransactionWALWriterLeaseWithSync(walPath, verification, nil)
}

func removeVerifiedStaleHostArgumentTransactionWALWriterLeaseWithSync(
	walPath, verification string,
	syncDirectory func(*os.File) error,
) (retErr error) {
	if strings.TrimSpace(verification) == "" {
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
	directory, pinnedParentInfo, err := openVerifiedHostArgumentTransactionWALWriterLeaseDirectory(parentPath, parentInfo)
	if err != nil {
		return err
	}
	directoryClosed := false
	defer func() {
		if !directoryClosed {
			directoryClosed = true
			if closeErr := directory.Close(); closeErr != nil {
				retErr = errors.Join(retErr, fmt.Errorf("govba: close pinned stale WAL writer lease directory: %w", closeErr))
			}
		}
	}()
	parentInfo = pinnedParentInfo
	syncPinnedDirectory := func() error {
		if syncDirectory != nil {
			return syncDirectory(directory)
		}
		return syncHostArgumentTransactionWALWriterLeaseDirectory(&hostArgumentTransactionWALWriterLease{
			path: lockPath, directoryInfo: parentInfo, directory: directory,
		})
	}
	marker, err := openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, lockPath)
	if errors.Is(err, os.ErrNotExist) {
		// A previous verified cleanup may have removed the marker but failed
		// to persist the directory mutation. Retry the durability barrier.
		if syncErr := syncPinnedDirectory(); syncErr != nil {
			return fmt.Errorf("govba: persist verified stale WAL writer lease absence: %w", syncErr)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("govba: open stale WAL writer lease marker through pinned directory: %w", err)
	}
	markerInfo, err := marker.Stat()
	if err != nil || !markerInfo.Mode().IsRegular() {
		closeMarkerErr := marker.Close()
		if err != nil {
			return errors.Join(fmt.Errorf("govba: inspect stale WAL writer lease marker: %w", err), closeMarkerErr)
		}
		return errors.Join(fmt.Errorf("govba: stale WAL writer lease marker is not a regular file"), closeMarkerErr)
	}
	data, readErr := io.ReadAll(io.LimitReader(marker, maxWALWriterLeaseMarkerSize+1))
	closeErr := marker.Close()
	if readErr != nil {
		return errors.Join(
			fmt.Errorf("govba: read stale WAL writer lease marker: %w", readErr),
			func() error {
				if closeErr != nil {
					return fmt.Errorf("govba: close stale WAL writer lease after read failure: %w", closeErr)
				}
				return nil
			}(),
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
	decodeErr := decoder.Decode(&firstValue)
	if decodeErr != nil && decodeErr != io.EOF {
		// encoding/json may report a truncated token as io.ErrUnexpectedEOF
		// rather than *json.SyntaxError, depending on where the input ends.
		// Both forms are eligible for the explicit-operator-verification
		// recovery path; malformed syntax with remaining input is not.
		incomplete := errors.Is(decodeErr, io.ErrUnexpectedEOF)
		if !incomplete {
			var syntaxErr *json.SyntaxError
			incomplete = errors.As(decodeErr, &syntaxErr) &&
				syntaxErr.Offset >= int64(len(data)) &&
					strings.Contains(syntaxErr.Error(), "unexpected end of JSON input")
		}
		if !incomplete {
			return fmt.Errorf("govba: malformed WAL writer lease marker; refusing stale cleanup: %w", decodeErr)
		}
	}
	if decodeErr == nil {
		if err := json.Unmarshal(firstValue, &record); err != nil {
			return fmt.Errorf("govba: WAL writer lease marker is a complete but invalid JSON value; refusing stale cleanup: %w", err)
		}
		// A complete JSON object must have one unambiguous, fully supported
		// representation before it can authorize stale-marker removal.
		if err := validateUniqueWALSnapshotJSONKeys(data); err != nil {
			return fmt.Errorf("govba: invalid WAL writer lease marker; refusing stale cleanup: %w", err)
		}
		if err := validateUniqueWALWriterLeaseJSONFields(data); err != nil {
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
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, lockPath, parentInfo, markerInfo); err != nil {
		return fmt.Errorf("govba: remove verified stale WAL writer lease through pinned directory: %w", err)
	}
	if err := syncPinnedDirectory(); err != nil {
		return fmt.Errorf("govba: persist verified stale WAL writer lease removal: %w", err)
	}
	closeErr = directory.Close()
	directoryClosed = true
	if closeErr != nil {
		return fmt.Errorf("govba: close pinned stale WAL writer lease directory: %w", closeErr)
	}
	return nil
}

// validateUniqueWALWriterLeaseJSONFields rejects case-insensitive aliases of
// the lease record's top-level JSON fields. encoding/json accepts field names
// without regard to case, so checking only byte-identical duplicate keys is
// insufficient for a marker that authorizes destructive stale-lease cleanup.
func validateUniqueWALWriterLeaseJSONFields(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	first, err := decoder.Token()
	if err != nil {
		return err
	}
	delim, ok := first.(json.Delim)
	if !ok || delim != '{' {
		return nil // The strict struct decoder below reports non-object values.
	}
	canonicalNames := []string{"version", "pid", "hostname", "token", "wal_path", "created_at"}
	seen := make(map[string]string, len(canonicalNames))
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		name, ok := token.(string)
		if !ok {
			return fmt.Errorf("WAL writer lease marker contains a non-string field name")
		}
		for _, canonical := range canonicalNames {
			if !strings.EqualFold(name, canonical) {
				continue
			}
			if previous, exists := seen[canonical]; exists {
				return fmt.Errorf("duplicate case-insensitive JSON field %q (already supplied as %q)", name, previous)
			}
			seen[canonical] = name
			break
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return err
		}
	}
	if _, err := decoder.Token(); err != nil {
		return err
	}
	return nil
}

