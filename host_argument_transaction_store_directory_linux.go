//go:build linux

package govba

import (
	"fmt"
	"io"
	"os"
	"syscall"
)

func openHostArgumentTransactionStoreDirectoryPlatform(root string, expected os.FileInfo) (*os.File, error) {
	fd, err := syscall.Open(root, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil { return nil, fmt.Errorf("govba: open transaction store directory without following links: %w", err) }
	dir := os.NewFile(uintptr(fd), root)
	info, err := dir.Stat()
	if err != nil { _ = dir.Close(); return nil, fmt.Errorf("govba: inspect opened transaction store directory: %w", err) }
	if !info.IsDir() || (expected != nil && !os.SameFile(expected, info)) {
		_ = dir.Close()
		return nil, fmt.Errorf("govba: transaction store directory identity changed")
	}
	return dir, nil
}

// readHostArgumentTransactionStoreFile opens a regular file relative to a
// verified directory descriptor. O_NOFOLLOW and O_NONBLOCK prevent a swapped
// symlink or FIFO from redirecting or hanging the reader.
func readHostArgumentTransactionStoreFile(root string, expected os.FileInfo, name string) ([]byte, error) {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return nil, err }
	defer dir.Close()
	fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil { return nil, err }
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	info, err := file.Stat()
	if err != nil { return nil, fmt.Errorf("govba: inspect transaction store entry %q: %w", name, err) }
	if !info.Mode().IsRegular() { return nil, fmt.Errorf("govba: transaction store entry %q is not a regular file", name) }
	return io.ReadAll(file)
}

func listHostArgumentTransactionStoreDirectory(root string, expected os.FileInfo) ([]os.DirEntry, error) {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return nil, err }
	defer dir.Close()
	return dir.ReadDir(-1)
}
