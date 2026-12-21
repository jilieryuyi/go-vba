//go:build freebsd || openbsd || netbsd || dragonfly

package govba

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

func verifyBSDWALWriterLeaseDirectory(info os.FileInfo) error {
	if info == nil || !info.IsDir() {
		return fmt.Errorf("govba: WAL writer lease directory identity is unavailable")
	}
	directoryStat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || directoryStat.Uid != uint32(os.Geteuid()) || info.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("govba: WAL writer lease directory must be owned by the effective user and not group/world-writable")
	}
	return nil
}

// BSD targets have openat/unlinkat primitives. Keep lease-marker operations
// anchored to the retained directory instead of falling back to path-based
// os.OpenFile/os.Remove. The final unlink is not inode-conditional; callers
// must retain the owner-only trusted-directory boundary.
func createHostArgumentTransactionWALWriterLeaseMarker(path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if expectedDirectory == nil || !expectedDirectory.IsDir() {
		return nil, fmt.Errorf("govba: WAL writer lease directory identity is unavailable")
	}
	directory, err := os.Open(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	pinned, err := directory.Stat()
	if err != nil || !pinned.IsDir() || !os.SameFile(expectedDirectory, pinned) {
		return nil, errors.Join(fmt.Errorf("govba: WAL writer lease directory changed before marker creation"), err, directory.Close())
	}
	marker, createErr := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, path, pinned, mode)
	closeErr := directory.Close()
	if createErr != nil {
		return nil, errors.Join(createErr, closeErr)
	}
	if closeErr != nil {
		return nil, errors.Join(fmt.Errorf("govba: close pinned WAL writer lease directory after marker creation"), closeErr, marker.Close())
	}
	return marker, nil
}

func createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory *os.File, path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if directory == nil || expectedDirectory == nil || !expectedDirectory.IsDir() {
		return nil, fmt.Errorf("govba: pinned WAL writer lease directory identity is unavailable")
	}
	pinned, err := directory.Stat()
	if err != nil || !pinned.IsDir() || !os.SameFile(pinned, expectedDirectory) {
		return nil, errors.Join(fmt.Errorf("govba: pinned WAL writer lease directory identity changed"), err)
	}
	if err := verifyBSDWALWriterLeaseDirectory(pinned); err != nil {
		return nil, err
	}
	fd, err := unix.Openat(int(directory.Fd()), filepath.Base(path), unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, uint32(mode.Perm()))
	if err != nil {
		return nil, fmt.Errorf("govba: create WAL writer lease marker relative to pinned directory: %w", err)
	}
	return os.NewFile(uintptr(fd), path), nil
}

func removeHostArgumentTransactionWALLeaseMarker(path string, directoryInfo, markerInfo os.FileInfo) error {
	if directoryInfo == nil || markerInfo == nil {
		return fmt.Errorf("govba: WAL writer lease marker identity is unavailable")
	}
	directory, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer directory.Close()
	return removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, path, directoryInfo, markerInfo)
}

func removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory *os.File, path string, directoryInfo, markerInfo os.FileInfo) error {
	if directory == nil || directoryInfo == nil || markerInfo == nil || !markerInfo.Mode().IsRegular() {
		return fmt.Errorf("govba: WAL writer lease marker identity is unavailable")
	}
	pinned, err := directory.Stat()
	if err != nil || !pinned.IsDir() || !os.SameFile(pinned, directoryInfo) {
		return errors.Join(fmt.Errorf("govba: pinned WAL writer lease directory identity changed"), err)
	}
	if err := verifyBSDWALWriterLeaseDirectory(pinned); err != nil {
		return err
	}
	fd, err := unix.Openat(int(directory.Fd()), filepath.Base(path), unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("govba: open WAL writer lease marker relative to pinned directory: %w", err)
	}
	marker := os.NewFile(uintptr(fd), path)
	openedInfo, statErr := marker.Stat()
	singleLinkErr := error(nil)
	if statErr == nil && openedInfo.Mode().IsRegular() && os.SameFile(markerInfo, openedInfo) {
		singleLinkErr = verifyHostArgumentTransactionWALSingleLink(marker)
	}
	closeErr := marker.Close()
	if statErr != nil || closeErr != nil || !openedInfo.Mode().IsRegular() || !os.SameFile(markerInfo, openedInfo) || singleLinkErr != nil {
		return errors.Join(fmt.Errorf("govba: WAL writer lease marker changed or is unsafe; refusing removal"), statErr, singleLinkErr, closeErr)
	}
	if err := unix.Unlinkat(int(directory.Fd()), filepath.Base(path), 0); err != nil {
		return fmt.Errorf("govba: unlink WAL writer lease marker relative to pinned directory: %w", err)
	}
	return nil
}

// Keep the shared non-Linux test source linkable. BSD uses descriptor-relative
// unlink; the Darwin-specific replacement hook has no equivalent BSD seam.
func removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(directory *os.File, path string, directoryInfo, markerInfo os.FileInfo, beforeQuarantine func() error) error {
	if beforeQuarantine != nil {
		return fmt.Errorf("govba: pre-quarantine test hook is unsupported by the BSD unlink implementation")
	}
	return removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, path, directoryInfo, markerInfo)
}
