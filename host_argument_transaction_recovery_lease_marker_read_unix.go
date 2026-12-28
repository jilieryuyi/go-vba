//go:build aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris

package govba

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

func readHostArgumentTransactionRecoveryLeaseMarkerFile(path string) ([]byte, error) {
	return readHostArgumentTransactionRecoveryLeaseMarkerFileWithHook(path, nil)
}

// The hook remains invocation-scoped so portable replacement-race tests can
// deterministically substitute the entry after the initial metadata check.
// O_NOFOLLOW and O_NONBLOCK make the subsequent open safe against symlink and
// FIFO substitution even when that race is exercised.
func readHostArgumentTransactionRecoveryLeaseMarkerFileWithHook(path string, afterLstat func() error) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: recovery lease marker is not a regular file")
	}
	if afterLstat != nil {
		if err := afterLstat(); err != nil {
			return nil, fmt.Errorf("govba: after recovery lease marker lstat: %w", err)
		}
	}

	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), path)
	if file == nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("govba: wrap opened recovery lease marker")
	}

	opened, statErr := file.Stat()
	if statErr != nil {
		closeErr := file.Close()
		return nil, fmt.Errorf("govba: inspect recovery lease marker: %w", errors.Join(statErr, closeErr))
	}
	if !opened.Mode().IsRegular() || !os.SameFile(before, opened) {
		closeErr := file.Close()
		return nil, errors.Join(fmt.Errorf("govba: recovery lease marker changed during open"), closeErr)
	}
	data, readErr := io.ReadAll(io.LimitReader(file, 64*1024+1))
	closeErr := file.Close()
	if readErr != nil || closeErr != nil {
		return nil, fmt.Errorf("govba: inspect recovery lease marker: %w", errors.Join(readErr, closeErr))
	}
	if len(data) > 64*1024 {
		return nil, fmt.Errorf("govba: recovery lease marker exceeds 64 KiB")
	}
	return bytes.Clone(data), nil
}
