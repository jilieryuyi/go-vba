//go:build aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris

package govba

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// readRecoveryEpochFileAtRecoveryRoot opens the counter relative to a verified
// directory descriptor. O_NOFOLLOW rejects a final-component symlink and
// O_NONBLOCK prevents a replaced FIFO or device from blocking before its type
// can be checked. The nine-byte read preserves the counter's corruption bound.
func readRecoveryEpochFileAtRecoveryRoot(root string, expected os.FileInfo, name string) (data []byte, retErr error) {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return nil, fmt.Errorf("govba: invalid recovery epoch entry name")
	}
	if expected == nil || !expected.IsDir() {
		return nil, fmt.Errorf("govba: recovery root identity is unavailable")
	}

	directory, err := os.Open(root)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := directory.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery epoch root directory: %w", closeErr))
		}
	}()

	directoryInfo, err := directory.Stat()
	if err != nil {
		return nil, fmt.Errorf("govba: inspect opened recovery root: %w", err)
	}
	if !directoryInfo.IsDir() || !os.SameFile(expected, directoryInfo) {
		return nil, fmt.Errorf("govba: recovery root handle no longer identifies the opened store directory")
	}

	fd, err := unix.Openat(int(directory.Fd()), name, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("govba: open recovery epoch relative to pinned root: %w", err)
	}
	file := os.NewFile(uintptr(fd), name)
	if file == nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("govba: wrap opened recovery epoch")
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery epoch file: %w", closeErr))
		}
	}()

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("govba: inspect opened recovery epoch: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: recovery fencing epoch is not a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(file, 9))
	if err != nil {
		return nil, fmt.Errorf("govba: read recovery fencing epoch: %w", err)
	}
	return data, nil
}
