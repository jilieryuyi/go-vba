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
	byRoot map[string][]*hostArgumentTransactionStagingWriterLeaseEntry
}{byRoot: make(map[string][]*hostArgumentTransactionStagingWriterLeaseEntry)}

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
	entries := hostArgumentTransactionStagingWriterLeases.byRoot[root]
	for i, entry := range entries {
		// A path can have multiple in-process lease generations after the
		// directory at that path is replaced. Match by directory identity,
		// not pathname alone, so an old generation cannot block a new root.
		if !sameHostArgumentTransactionStagingRootIdentity(rootInfo, entry.lease.rootInfo) {
			continue
		}
		if entry.refs > 0 {
			if err := verifyHostArgumentTransactionStagingWriterRoot(entry.lease); err != nil {
				return nil, fmt.Errorf("govba: cannot reuse staging writer lease: %w", err)
			}
			entry.refs++
			return entry.lease, nil
		}
		// Retry a failed final release only for this exact directory generation.
		if err := removeHostArgumentTransactionStagingWriterMarkerLocked(entry.lease); err != nil {
			return nil, err
		}
		entries = append(entries[:i], entries[i+1:]...)
		hostArgumentTransactionStagingWriterLeases.byRoot[root] = entries
		break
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
	file, err := createHostArgumentTransactionStagingMarkerAtRoot(root, filepath.Base(path), rootInfo, 0600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			existing, readErr := readHostArgumentTransactionStagingFileAtRoot(root, filepath.Base(path), rootInfo)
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
	if current, statErr := os.Stat(root); statErr != nil || !current.IsDir() || !sameHostArgumentTransactionStagingRootIdentity(rootInfo, current) {
		if statErr == nil {
			statErr = fmt.Errorf("staging directory identity changed during lease acquisition")
		}
		return nil, abortHostArgumentTransactionStagingWriterMarker(path, root, rootInfo, data, nil, fmt.Errorf("govba: verify staging writer root after marker publication: %w", statErr))
	}
	lease := &hostArgumentTransactionStagingWriterLease{root: root, path: path, data: data, rootInfo: rootInfo}
	hostArgumentTransactionStagingWriterLeases.byRoot[root] = append(hostArgumentTransactionStagingWriterLeases.byRoot[root], &hostArgumentTransactionStagingWriterLeaseEntry{lease: lease, refs: 1})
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
	current, readErr := readHostArgumentTransactionStagingFileAtRoot(root, filepath.Base(path), rootInfo)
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
		if err := removeHostArgumentTransactionStagingMarkerAtRoot(root, filepath.Base(path), rootInfo, expected); err != nil && !errors.Is(err, os.ErrNotExist) {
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
	if !current.IsDir() || expected == nil || !sameHostArgumentTransactionStagingRootIdentity(expected, current) {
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
	current, err := readHostArgumentTransactionStagingFileAtRoot(l.root, filepath.Base(l.path), l.rootInfo)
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
	if err := removeHostArgumentTransactionStagingMarkerAtRoot(l.root, filepath.Base(l.path), l.rootInfo, l.data); err != nil && !errors.Is(err, os.ErrNotExist) {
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
	entries := hostArgumentTransactionStagingWriterLeases.byRoot[l.root]
	index := -1
	var entry *hostArgumentTransactionStagingWriterLeaseEntry
	for i, candidate := range entries {
		if candidate.lease == l {
			index, entry = i, candidate
			break
		}
	}
	if entry == nil {
		return fmt.Errorf("govba: staging writer lease ownership bookkeeping mismatch")
	}
	if entry.refs > 1 {
		entry.refs--
		return nil
	}
	// A failed final cleanup retains this exact generation for a later retry.
	entry.refs = 0
	if err := removeHostArgumentTransactionStagingWriterMarkerLocked(l); err != nil {
		return err
	}
	entries = append(entries[:index], entries[index+1:]...)
	if len(entries) == 0 {
		delete(hostArgumentTransactionStagingWriterLeases.byRoot, l.root)
	} else {
		hostArgumentTransactionStagingWriterLeases.byRoot[l.root] = entries
	}
	return nil
}

// RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease removes a
// crash-left marker only after the caller verifies no writer can still access
// the directory. PID liveness is deliberately not inferred.

// rejectDuplicateJSONKeys validates JSON object structure without losing
// duplicate-key information (encoding/json's struct decoder otherwise uses
// the last occurrence of a repeated key).
func rejectDuplicateHostArgumentTransactionJSONKeys(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	var consume func(json.Token) error
	consume = func(token json.Token) error {
		switch delimiter, ok := token.(json.Delim); {
		case ok && delimiter == '{':
			seen := make(map[string]struct{})
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return err
				}
				key, ok := keyToken.(string)
				if !ok {
					return fmt.Errorf("object key is not a string")
				}
				if _, exists := seen[key]; exists {
					return fmt.Errorf("duplicate object key %q", key)
				}
				seen[key] = struct{}{}
				value, err := decoder.Token()
				if err != nil {
					return err
				}
				if err := consume(value); err != nil {
					return err
				}
			}
			end, err := decoder.Token()
			if err != nil {
				return err
			}
			if end != json.Delim('}') {
				return fmt.Errorf("unterminated JSON object")
			}
		case ok && delimiter == '[':
			for decoder.More() {
				value, err := decoder.Token()
				if err != nil {
					return err
				}
				if err := consume(value); err != nil {
					return err
				}
			}
			end, err := decoder.Token()
			if err != nil {
				return err
			}
			if end != json.Delim(']') {
				return fmt.Errorf("unterminated JSON array")
			}
		case ok:
			return fmt.Errorf("unexpected JSON delimiter %q", delimiter)
		}
		return nil
	}

	first, err := decoder.Token()
	if err != nil {
		return err
	}
	if err := consume(first); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err == nil {
			return fmt.Errorf("multiple JSON values")
		}
		return err
	}
	return nil
}

func isValidHostArgumentTransactionStagingWriterToken(token string) bool {
	if len(token) != 32 {
		return false
	}
	for _, c := range token {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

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
	rootInfo, err := os.Stat(absolute)
	if err != nil {
		return fmt.Errorf("govba: inspect staging directory before stale lease cleanup: %w", err)
	}
	if !rootInfo.IsDir() {
		return fmt.Errorf("govba: staging writer root is not a directory")
	}
	for _, entry := range hostArgumentTransactionStagingWriterLeases.byRoot[absolute] {
		if entry.refs > 0 && sameHostArgumentTransactionStagingRootIdentity(rootInfo, entry.lease.rootInfo) {
			return fmt.Errorf("govba: staging writer is active in this process")
		}
	}
	path := filepath.Join(absolute, ".govba-staging.writer-lock")
	data, err := readHostArgumentTransactionStagingFileAtRoot(absolute, filepath.Base(path), rootInfo)
	if err != nil {
		return err
	}
	// Cleanup is authorized for the directory that was inspected, not merely
	// for whichever directory later occupies the same pathname.
	if err := verifyHostArgumentTransactionStagingRootIdentity(absolute, rootInfo); err != nil {
		return fmt.Errorf("govba: verify root before stale marker inspection: %w", err)
	}
	if err := rejectDuplicateHostArgumentTransactionJSONKeys(data); err != nil {
		return fmt.Errorf("govba: validate staging writer marker JSON keys; refusing stale cleanup: %w", err)
	}
	var marker hostArgumentTransactionStagingWriterMarker
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decodeErr := decoder.Decode(&marker); decodeErr != nil {
		return fmt.Errorf("govba: decode staging writer marker; refusing stale cleanup: %w", decodeErr)
	}
	// A marker is exactly one JSON object. Reject concatenated values rather
	// than silently accepting a valid prefix followed by another payload.
	var trailing any
	if decodeErr := decoder.Decode(&trailing); decodeErr != io.EOF {
		if decodeErr == nil {
			return fmt.Errorf("govba: staging writer marker contains multiple JSON values; refusing stale cleanup")
		}
		return fmt.Errorf("govba: decode trailing staging writer marker data; refusing stale cleanup: %w", decodeErr)
	}
	if marker.Version != 1 || marker.PID <= 0 || marker.Root != absolute ||
		!isValidHostArgumentTransactionStagingWriterToken(marker.Token) {
		return fmt.Errorf("govba: staging writer marker is incomplete, foreign, or unsupported; refusing cleanup")
	}
	if _, timeErr := time.Parse(time.RFC3339Nano, marker.CreatedAt); timeErr != nil {
		return fmt.Errorf("govba: staging writer marker has invalid creation time; refusing cleanup: %w", timeErr)
	}
	// The stale writer marker remains in place while orphan temp files are
	// enumerated and removed. A new process therefore cannot acquire the
	// writer lease between recovery cleanup and marker removal.
	if err := removeOrphanHostArgumentTransactionStagingTempsAtRoot(absolute, rootInfo); err != nil {
		return fmt.Errorf("govba: recover orphan staging temp files: %w", err)
	}
	if err := verifyHostArgumentTransactionStagingRootIdentity(absolute, rootInfo); err != nil {
		return fmt.Errorf("govba: verify root before stale marker removal: %w", err)
	}
	if err := removeHostArgumentTransactionStagingMarkerAtRoot(absolute, filepath.Base(path), rootInfo, data); err != nil {
		return fmt.Errorf("govba: remove verified stale staging writer marker: %w", err)
	}
	if err := syncWALSnapshotDirectory(absolute); err != nil {
		return fmt.Errorf("govba: persist stale staging writer marker removal: %w", err)
	}
	return nil
}
