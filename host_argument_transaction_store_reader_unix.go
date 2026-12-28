//go:build aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris

package govba

import (
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// AIX, Solaris, Darwin, and the supported BSD targets provide openat
// with O_NOFOLLOW. Resolve the child relative to the already-pinned store
// directory so a pathname replacement cannot redirect the read, and use
// O_NONBLOCK so a raced-in FIFO cannot hang it.
func readHostArgumentTransactionStoreFile(root string, expected os.FileInfo, name string) ([]byte, error) {
	return readHostArgumentTransactionStoreFileLimited(root, expected, name, 0)
}

func readHostArgumentTransactionStoreFileLimited(root string, expected os.FileInfo, name string, maxBytes int64) (data []byte, retErr error) {
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return nil, err
	}
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close transaction store directory: %w", closeErr))
		}
	}()

	fd, err := unix.Openat(int(dir.Fd()), name, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("govba: open transaction store entry %q relative to pinned directory: %w", name, err)
	}
	file := os.NewFile(uintptr(fd), name)
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close transaction store entry %q: %w", name, closeErr))
		}
	}()

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("govba: inspect opened transaction store entry %q: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: transaction store entry %q is not a regular file", name)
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
