//go:build !linux && !windows

package govba

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func openHostArgumentTransactionStoreDirectoryPlatform(root string, expected os.FileInfo) (dir *os.File, retErr error) {
	dir, err := os.Open(root)
	if err != nil { return nil, fmt.Errorf("govba: open transaction store directory: %w", err) }
	info, err := dir.Stat()
	if err != nil { return nil, errors.Join(err, closeTransactionStoreDirectory(dir)) }
	if !info.IsDir() || (expected != nil && !os.SameFile(expected, info)) {
		closeErr := closeTransactionStoreDirectory(dir)
		return nil, errors.Join(fmt.Errorf("govba: transaction store directory identity changed"), closeErr)
	}
	return dir, nil
}

// Non-Linux fallback retains and validates a directory handle for enumeration.
// Go 1.24+ provides os.Root for traversal-resistant relative operations, but
// Root.Open follows symlinks that remain inside the root and does not expose a
// portable no-follow/nonblocking open primitive. Replacing this pathname-based
// reader therefore needs an explicit policy for in-root symlinks and special
// files, plus target-platform regression tests; do not treat os.Root alone as
// eliminating those races.
func listHostArgumentTransactionStoreDirectory(root string, expected os.FileInfo) (entries []os.DirEntry, retErr error) {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return nil, err }
	defer func() { retErr = errors.Join(retErr, closeTransactionStoreDirectory(dir)) }()
	return dir.ReadDir(-1)
}


// Non-Linux compatibility implementation. The Go 1.26 standard library does
// not expose a portable directory-relative no-replace publication primitive,
// so this fallback validates the directory handle and then uses pathname operations.
func publishHostArgumentTransactionStoreFilePortable(root string, expected os.FileInfo, targetName string, data []byte) error {
	if err := validateHostArgumentTransactionStoreEntryName(targetName); err != nil { return err }
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return err }
	if err := closeTransactionStoreDirectory(dir); err != nil { return err }
	temp, err := os.CreateTemp(root, ".govba-txn-*.tmp")
	if err != nil { return err }
	tempName := temp.Name()
	defer os.Remove(tempName)
	if err := temp.Chmod(0600); err != nil { _ = temp.Close(); return err }
	if n, err := temp.Write(data); err != nil { _ = temp.Close(); return err } else if n != len(data) { _ = temp.Close(); return io.ErrShortWrite }
	if err := temp.Sync(); err != nil { _ = temp.Close(); return err }
	if err := temp.Close(); err != nil { return err }
	return os.Link(tempName, filepath.Join(root, targetName))
}

func syncHostArgumentTransactionStoreDirectoryPortable(root string, expected os.FileInfo) error {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return err }
	if err := closeTransactionStoreDirectory(dir); err != nil { return err }
	return syncWALSnapshotDirectory(root)
}

// Non-Windows platforms use their own staging-temp recovery policy.
func recoverHostArgumentTransactionStagingTemps(root string, expected os.FileInfo) error {
	return nil
}

func closeTransactionStoreDirectory(dir *os.File) error {
	if dir == nil { return nil }
	if err := dir.Close(); err != nil { return fmt.Errorf("govba: close transaction store directory: %w", err) }
	return nil
}
