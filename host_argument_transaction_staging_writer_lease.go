package govba

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ErrHostArgumentTransactionStagingWriterOwned reports another process is
// currently mutating this staging directory, or left an unverified marker.
var ErrHostArgumentTransactionStagingWriterOwned = errors.New("govba: transaction staging writer lease already exists")

type hostArgumentTransactionStagingWriterMarker struct {
	Version int `json:"version"`
	PID int `json:"pid"`
	Token string `json:"token"`
	Root string `json:"root"`
	CreatedAt string `json:"created_at"`
}

type hostArgumentTransactionStagingWriterLease struct {
	root string
	path string
	data []byte
	rootInfo os.FileInfo
}

var hostArgumentTransactionStagingWriterLeases = struct {
	sync.Mutex
	byRoot map[string]*hostArgumentTransactionStagingWriterLeaseEntry
}{byRoot: make(map[string]*hostArgumentTransactionStagingWriterLeaseEntry)}

type hostArgumentTransactionStagingWriterLeaseEntry struct {
	lease *hostArgumentTransactionStagingWriterLease
	refs int
}

// acquireHostArgumentTransactionStagingWriterLease shares a root lease between
// concurrent Save calls in this process while excluding other processes.
func acquireHostArgumentTransactionStagingWriterLease(root string) (*hostArgumentTransactionStagingWriterLease, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("govba: resolve staging writer root: %w", err)
	}
	canonical, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, fmt.Errorf("govba: canonicalize staging writer root: %w", err)
	}
	root = canonical
	rootInfo, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("govba: inspect staging writer root: %w", err)
	}
	if !rootInfo.IsDir() {
		return nil, fmt.Errorf("govba: staging writer root is not a directory")
	}

	hostArgumentTransactionStagingWriterLeases.Lock()
	defer hostArgumentTransactionStagingWriterLeases.Unlock()
	if entry := hostArgumentTransactionStagingWriterLeases.byRoot[root]; entry != nil {
		if entry.refs > 0 {
			// A same-process reference is valid only while the path still
			// identifies the directory captured by the original lease.
			if err := verifyHostArgumentTransactionStagingWriterRoot(entry.lease); err != nil {
				return nil, fmt.Errorf("govba: cannot reuse staging writer lease: %w", err)
			}
			if !os.SameFile(rootInfo, entry.lease.rootInfo) {
				return nil, fmt.Errorf("govba: staging writer root identity differs from active lease at %s", root)
			}
			entry.refs++
			return entry.lease, nil
		}
		// A previous final release failed after its caller lost the stack
		// reference. Finish that cleanup before creating a replacement lease.
		if err := removeHostArgumentTransactionStagingWriterMarkerLocked(entry.lease); err != nil {
			return nil, err
		}
		delete(hostArgumentTransactionStagingWriterLeases.byRoot, root)
	}

	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return nil, fmt.Errorf("govba: create staging writer token: %w", err)
	}
	record := hostArgumentTransactionStagingWriterMarker{
		Version: 1, PID: os.Getpid(), Token: hex.EncodeToString(token),
		Root: root, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	data, err := json.Marshal(record)
	if err != nil {
		return nil, fmt.Errorf("govba: encode staging writer marker: %w", err)
	}
	path := filepath.Join(root, ".govba-staging.writer-lock")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			existing, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil, fmt.Errorf("%w: %s (cannot read marker: %v)", ErrHostArgumentTransactionStagingWriterOwned, path, readErr)
			}
			return nil, fmt.Errorf("%w: %s (%s)", ErrHostArgumentTransactionStagingWriterOwned, path, string(existing))
		}
		return nil, fmt.Errorf("govba: create staging writer marker: %w", err)
	}
	if err := writeAll(file, data); err != nil {
		return nil, abortHostArgumentTransactionStagingWriterMarker(path, root, rootInfo, data, file, fmt.Errorf("govba: write staging writer marker: %w", err))
	}
	if err := file.Sync(); err != nil {
		return nil, abortHostArgumentTransactionStagingWriterMarker(path, root, rootInfo, data, file, fmt.Errorf("govba: sync staging writer marker: %w", err))
	}
	if err := file.Close(); err != nil {
		return nil, abortHostArgumentTransactionStagingWriterMarker(path, root, rootInfo, data, nil, fmt.Errorf("govba: close staging writer marker: %w", err))
	}
	if err := syncWALSnapshotDirectory(root); err != nil {
		return nil, abortHostArgumentTransactionStagingWriterMarker(path, root, rootInfo, data, nil, fmt.Errorf("govba: persist staging writer marker: %w", err))
	}
	if current, statErr := os.Stat(root); statErr != nil || !current.IsDir() || !os.SameFile(rootInfo, current) {
		if statErr == nil {
			statErr = fmt.Errorf("staging directory identity changed during lease acquisition")
		}
		return nil, abortHostArgumentTransactionStagingWriterMarker(path, root, rootInfo, data, nil, fmt.Errorf("govba: verify staging writer root after marker publication: %w", statErr))
	}
	lease := &hostArgumentTransactionStagingWriterLease{root: root, path: path, data: data, rootInfo: rootInfo}
	hostArgumentTransactionStagingWriterLeases.byRoot[root] = &hostArgumentTransactionStagingWriterLeaseEntry{lease: lease, refs: 1}
	return lease, nil
}


func abortHostArgumentTransactionStagingWriterMarker(path, root string, rootInfo os.FileInfo, expected []byte, file *os.File, cause error) error {
	if file != nil {
		if err := file.Close(); err != nil {
			cause = errors.Join(cause, fmt.Errorf("govba: close failed staging writer marker: %w", err))
		}
	}
	if err := verifyHostArgumentTransactionStagingRootIdentity(root, rootInfo); err != nil {
		return errors.Join(cause, fmt.Errorf("govba: verify staging root before failed marker cleanup: %w", err))
	}
	current, readErr := os.ReadFile(path)
	switch {
	case errors.Is(readErr, os.ErrNotExist):
		// The marker is already absent; still sync the directory below.
	case readErr != nil:
		cause = errors.Join(cause, fmt.Errorf("govba: inspect failed staging writer marker before cleanup: %w", readErr))
		return cause
	case !bytes.Equal(current, expected):
		// Never delete a marker that no longer belongs to this acquisition.
		return errors.Join(cause, fmt.Errorf("govba: staging writer marker changed during failed acquisition; refusing cleanup of %s", path))
	default:
		if err := verifyHostArgumentTransactionStagingRootIdentity(root, rootInfo); err != nil {
			return errors.Join(cause, fmt.Errorf("govba: verify staging root before failed marker removal: %w", err))
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			cause = errors.Join(cause, fmt.Errorf("govba: remove failed staging writer marker: %w", err))
		}
	}
	if err := syncWALSnapshotDirectory(root); err != nil {
		cause = errors.Join(cause, fmt.Errorf("govba: persist failed staging writer marker cleanup: %w", err))
	}
	return cause
}


func verifyHostArgumentTransactionStagingRootIdentity(root string, expected os.FileInfo) error {
	current, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("govba: inspect staging writer root: %w", err)
	}
	if !current.IsDir() || expected == nil || !os.SameFile(expected, current) {
		return fmt.Errorf("govba: staging writer root directory changed; refusing marker mutation at %s", root)
	}
	return nil
}

func verifyHostArgumentTransactionStagingWriterRoot(l *hostArgumentTransactionStagingWriterLease) error {
	return verifyHostArgumentTransactionStagingRootIdentity(l.root, l.rootInfo)
}

func removeHostArgumentTransactionStagingWriterMarkerLocked(l *hostArgumentTransactionStagingWriterLease) error {
	if err := verifyHostArgumentTransactionStagingWriterRoot(l); err != nil {
		return err
	}
	current, err := os.ReadFile(l.path)
	if errors.Is(err, os.ErrNotExist) {
		// The previous attempt may have removed the marker but failed to
		// sync its directory. Retry the sync before treating cleanup as durable.
		if err := syncWALSnapshotDirectory(filepath.Dir(l.path)); err != nil {
			return fmt.Errorf("govba: persist staging writer marker removal: %w", err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("govba: read staging writer marker before release: %w", err)
	}
	if !bytes.Equal(current, l.data) {
		return fmt.Errorf("govba: staging writer marker changed; refusing to remove %s", l.path)
	}
	if err := verifyHostArgumentTransactionStagingWriterRoot(l); err != nil {
		return err
	}
	if err := os.Remove(l.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("govba: remove staging writer marker: %w", err)
	}
	if err := syncWALSnapshotDirectory(filepath.Dir(l.path)); err != nil {
		return fmt.Errorf("govba: persist staging writer marker removal: %w", err)
	}
	return nil
}

func (l *hostArgumentTransactionStagingWriterLease) release() error {
	if l == nil {
		return nil
	}
	hostArgumentTransactionStagingWriterLeases.Lock()
	defer hostArgumentTransactionStagingWriterLeases.Unlock()
	entry := hostArgumentTransactionStagingWriterLeases.byRoot[l.root]
	if entry == nil || entry.lease != l {
		return fmt.Errorf("govba: staging writer lease ownership bookkeeping mismatch")
	}
	if entry.refs > 1 {
		entry.refs--
		return nil
	}
	// A failed final cleanup leaves a zero-reference entry. The same handle
	// can retry release, and a later acquire will finish cleanup before
	// publishing a replacement marker.
	entry.refs = 0
	if err := removeHostArgumentTransactionStagingWriterMarkerLocked(l); err != nil {
		return err
	}
	delete(hostArgumentTransactionStagingWriterLeases.byRoot, l.root)
	return nil
}

// RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease removes a
// crash-left marker only after the caller verifies no writer can still access
// the directory. PID liveness is deliberately not inferred.
func RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, verification string) error {
	if verification == "" {
		return fmt.Errorf("%w: explicit verification record is required", ErrInvalidHostArgumentTransaction)
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return fmt.Errorf("govba: canonicalize staging directory: %w", err)
	}
	hostArgumentTransactionStagingWriterLeases.Lock()
	defer hostArgumentTransactionStagingWriterLeases.Unlock()
	if hostArgumentTransactionStagingWriterLeases.byRoot[absolute] != nil {
		return fmt.Errorf("govba: staging writer is active in this process")
	}
	rootInfo, err := os.Stat(absolute)
	if err != nil {
		return fmt.Errorf("govba: inspect staging directory before stale lease cleanup: %w", err)
	}
	if !rootInfo.IsDir() {
		return fmt.Errorf("govba: staging writer root is not a directory")
	}
	path := filepath.Join(absolute, ".govba-staging.writer-lock")
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	// Cleanup is authorized for the directory that was inspected, not merely
	// for whichever directory later occupies the same pathname.
	if err := verifyHostArgumentTransactionStagingRootIdentity(absolute, rootInfo); err != nil {
		return fmt.Errorf("govba: verify root before stale marker inspection: %w", err)
	}
	var marker hostArgumentTransactionStagingWriterMarker
	if decodeErr := json.Unmarshal(data, &marker); decodeErr == nil {
		if marker.Version != 1 || marker.Root != absolute || marker.Token == "" {
			return fmt.Errorf("govba: staging writer marker belongs to a different or unsupported lease; refusing cleanup")
		}
	}
	if err := verifyHostArgumentTransactionStagingRootIdentity(absolute, rootInfo); err != nil {
		return fmt.Errorf("govba: verify root before stale marker removal: %w", err)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("govba: remove verified stale staging writer marker: %w", err)
	}
	if err := syncWALSnapshotDirectory(absolute); err != nil {
		return fmt.Errorf("govba: persist stale staging writer marker removal: %w", err)
	}
	return nil
}
