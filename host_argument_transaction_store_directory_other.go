//go:build !linux

package govba

import (
	"fmt"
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

// Non-Linux fallback retains and validates a directory handle for enumeration,
// but Go 1.23 has no portable directory-relative file-open API. The final file
// open therefore remains pathname-based on these targets.
func readHostArgumentTransactionStoreFile(root string, expected os.FileInfo, name string) ([]byte, error) {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return nil, err }
	defer dir.Close()
	return os.ReadFile(filepath.Join(root, name))
}

func listHostArgumentTransactionStoreDirectory(root string, expected os.FileInfo) ([]os.DirEntry, error) {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return nil, err }
	defer dir.Close()
	return dir.ReadDir(-1)
}
