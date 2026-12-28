//go:build !linux && !windows

package govba

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func openHostArgumentTransactionStoreDirectoryPlatform(root string, expected os.FileInfo) (*os.File, error) {
	dir, err := os.Open(root)
	if err != nil { return nil, fmt.Errorf("govba: open transaction store directory: %w", err) }
	info, err := dir.Stat()
	if err != nil { _ = dir.Close(); return nil, err }
	if !info.IsDir() || (expected != nil && !os.SameFile(expected, info)) {
		_ = dir.Close()
		return nil, fmt.Errorf("govba: transaction store directory identity changed")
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
func readHostArgumentTransactionStoreFile(root string, expected os.FileInfo, name string) ([]byte, error) {
	return readHostArgumentTransactionStoreFileLimited(root, expected, name, 0)
}

func readHostArgumentTransactionStoreFileLimited(root string, expected os.FileInfo, name string, maxBytes int64) ([]byte, error) {
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil { return nil, err }
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return nil, err }
	defer dir.Close()
	path := filepath.Join(root, name)
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: transaction store entry %q is not a regular file", name)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("govba: inspect opened transaction store entry %q: %w", name, err)
	}
	if !opened.Mode().IsRegular() || !os.SameFile(before, opened) {
		return nil, fmt.Errorf("govba: transaction store entry %q changed during open", name)
	}
	directoryInfo, err := dir.Stat()
	if err != nil {
		return nil, fmt.Errorf("govba: inspect pinned transaction store directory: %w", err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("govba: revalidate transaction store directory: %w", err)
	}
	if !rootInfo.IsDir() || !os.SameFile(directoryInfo, rootInfo) {
		return nil, fmt.Errorf("govba: transaction store directory identity changed during read")
	}
	if maxBytes > 0 {
		return readLimitedTransactionStoreFile(file, maxBytes)
	}
	return io.ReadAll(file)
}

func listHostArgumentTransactionStoreDirectory(root string, expected os.FileInfo) ([]os.DirEntry, error) {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return nil, err }
	defer dir.Close()
	return dir.ReadDir(-1)
}


// Non-Linux compatibility implementation. The Go 1.26 standard library does
// not expose a portable directory-relative no-replace publication primitive,
// so this fallback validates the directory handle and then uses pathname operations.
func publishHostArgumentTransactionStoreFilePortable(root string, expected os.FileInfo, targetName string, data []byte) error {
	if err := validateHostArgumentTransactionStoreEntryName(targetName); err != nil { return err }
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return err }
	_ = dir.Close()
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
	_ = dir.Close()
	return syncWALSnapshotDirectory(root)
}

// Non-Windows platforms use their own staging-temp recovery policy.
func recoverHostArgumentTransactionStagingTemps(root string, expected os.FileInfo) error {
	return nil
}
