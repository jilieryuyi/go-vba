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
	path string
	data []byte
}

func acquireHostArgumentTransactionStagingWriterLease(root string) (*hostArgumentTransactionStagingWriterLease, error) {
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
		_ = file.Close()
		_ = os.Remove(path)
		return nil, fmt.Errorf("govba: write staging writer marker: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return nil, fmt.Errorf("govba: sync staging writer marker: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return nil, fmt.Errorf("govba: close staging writer marker: %w", err)
	}
	if err := syncWALSnapshotDirectory(root); err != nil {
		_ = os.Remove(path)
		return nil, fmt.Errorf("govba: persist staging writer marker: %w", err)
	}
	return &hostArgumentTransactionStagingWriterLease{path: path, data: data}, nil
}

func (l *hostArgumentTransactionStagingWriterLease) release() error {
	if l == nil {
		return nil
	}
	current, err := os.ReadFile(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("govba: read staging writer marker before release: %w", err)
	}
	if !bytes.Equal(current, l.data) {
		return fmt.Errorf("govba: staging writer marker changed; refusing to remove %s", l.path)
	}
	if err := os.Remove(l.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("govba: remove staging writer marker: %w", err)
	}
	if err := syncWALSnapshotDirectory(filepath.Dir(l.path)); err != nil {
		return fmt.Errorf("govba: persist staging writer marker removal: %w", err)
	}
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
	path := filepath.Join(absolute, ".govba-staging.writer-lock")
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var marker hostArgumentTransactionStagingWriterMarker
	if decodeErr := json.Unmarshal(data, &marker); decodeErr == nil {
		if marker.Version != 1 || marker.Root != absolute || marker.Token == "" {
			return fmt.Errorf("govba: staging writer marker belongs to a different or unsupported lease; refusing cleanup")
		}
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("govba: remove verified stale staging writer marker: %w", err)
	}
	if err := syncWALSnapshotDirectory(absolute); err != nil {
		return fmt.Errorf("govba: persist stale staging writer marker removal: %w", err)
	}
	return nil
}
