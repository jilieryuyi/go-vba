//go:build darwin

package govba

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// createHostArgumentTransactionWALWriterLeaseMarker creates the marker
// relative to a verified directory handle, preventing a parent-path swap
// between directory identity validation and exclusive marker creation.
func createHostArgumentTransactionWALWriterLeaseMarker(path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if expectedDirectory == nil || !expectedDirectory.IsDir() {
		return nil, fmt.Errorf("govba: WAL writer lease directory identity is unavailable")
	}
	dirPath := filepath.Dir(path)
	dirFD, err := unix.Open(dirPath, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, fmt.Errorf("govba: open pinned WAL writer lease directory: %w", err)
	}
	directory := os.NewFile(uintptr(dirFD), dirPath)
	info, err := directory.Stat()
	if err != nil {
		return nil, errors.Join(err, directory.Close())
	}
	if !info.IsDir() || !os.SameFile(expectedDirectory, info) {
		return nil, errors.Join(fmt.Errorf("govba: WAL writer lease directory identity changed"), directory.Close())
	}
	marker, createErr := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, path, info, mode)
	closeErr := directory.Close()
	if createErr != nil {
		return nil, errors.Join(createErr, closeErr)
	}
	if closeErr != nil {
		return nil, errors.Join(fmt.Errorf("govba: close pinned WAL writer lease directory after marker creation: %w", closeErr), marker.Close())
	}
	return marker, nil
}

// createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory performs
// exclusive creation relative to the already-pinned directory descriptor.
func createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory *os.File, path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if directory == nil || expectedDirectory == nil || !expectedDirectory.IsDir() {
		return nil, fmt.Errorf("govba: pinned WAL writer lease directory identity is unavailable")
	}
	info, err := directory.Stat()
	if err != nil {
		return nil, fmt.Errorf("govba: inspect pinned WAL writer lease directory: %w", err)
	}
	if !info.IsDir() || !os.SameFile(info, expectedDirectory) {
		return nil, fmt.Errorf("govba: pinned WAL writer lease directory identity changed")
	}
	name := filepath.Base(path)
	fd, err := unix.Openat(int(directory.Fd()), name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, uint32(mode.Perm()))
	if err != nil {
		return nil, fmt.Errorf("govba: create WAL writer lease marker relative to pinned directory: %w", err)
	}
	return os.NewFile(uintptr(fd), path), nil
}
