//go:build aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris

package govba

import (
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// readRecoveryLeaseMarkerAtRoot pins the verified store directory before
// resolving the marker entry. This prevents a pathname replacement of the
// store root from redirecting the read after validation.
func readRecoveryLeaseMarkerAtRoot(root string, expected os.FileInfo, name string) (data []byte, retErr error) {
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return nil, err
	}
	if expected == nil || !expected.IsDir() {
		return nil, fmt.Errorf("govba: recovery marker root identity is unavailable")
	}

	dir, err := os.Open(root)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery marker root directory: %w", closeErr))
		}
	}()

	dirInfo, err := dir.Stat()
	if err != nil {
		return nil, fmt.Errorf("govba: inspect opened recovery marker root: %w", err)
	}
	if !dirInfo.IsDir() || !os.SameFile(expected, dirInfo) {
		return nil, fmt.Errorf("govba: recovery marker root changed before open")
	}

	fd, err := unix.Openat(int(dir.Fd()), name, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("govba: open recovery marker relative to pinned root: %w", err)
	}
	file := os.NewFile(uintptr(fd), name)
	if file == nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("govba: wrap opened recovery marker")
	}

	info, statErr := file.Stat()
	if statErr != nil {
		closeErr := file.Close()
		return nil, fmt.Errorf("govba: inspect recovery marker: %w", errors.Join(statErr, closeErr))
	}
	if !info.Mode().IsRegular() {
		closeErr := file.Close()
		return nil, errors.Join(fmt.Errorf("govba: recovery lease marker is not a regular file"), closeErr)
	}
	data, readErr := io.ReadAll(io.LimitReader(file, 64*1024+1))
	closeErr := file.Close()
	if readErr != nil || closeErr != nil {
		return nil, fmt.Errorf("govba: inspect recovery marker: %w", errors.Join(readErr, closeErr))
	}
	if len(data) > 64*1024 {
		return nil, fmt.Errorf("govba: recovery lease marker exceeds 64 KiB")
	}
	return data, nil
}
