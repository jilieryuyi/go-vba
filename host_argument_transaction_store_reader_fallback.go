//go:build !linux && !windows && !aix && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !solaris

// This is the compatibility reader for remaining Go targets (for example
// illumos, Plan 9, and JavaScript/Wasm). It validates the opened
// file identity, but Lstat followed by pathname Open is not an atomic no-follow
// operation. Do not rely on this fallback against a concurrent entry swap.

package govba

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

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

