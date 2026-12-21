//go:build linux

package govba

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

func openHostArgumentTransactionWALFiles(path string) (*os.File, *os.File, error) {
	dirPath := filepath.Dir(path)
	dirFD, err := syscall.Open(dirPath, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil { return nil, nil, err }
	directory := os.NewFile(uintptr(dirFD), dirPath)
	walFD, err := syscall.Openat(dirFD, filepath.Base(path), syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		_ = directory.Close()
		return nil, nil, err
	}
	file := os.NewFile(uintptr(walFD), path)
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = file.Close()
		_ = directory.Close()
		if err != nil { return nil, nil, err }
		return nil, nil, fmt.Errorf("WAL entry is not a regular file")
	}
	return directory, file, nil
}

func verifyHostArgumentTransactionWALAtDirectory(directory *os.File, walPath string, walFile *os.File, knownInfo os.FileInfo) error {
	if directory == nil {
		return fmt.Errorf("%w: WAL directory handle is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	pinnedDirectoryInfo, err := directory.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect pinned WAL directory: %w", err)
	}
	currentDirectoryInfo, err := os.Stat(filepath.Dir(walPath))
	if err != nil || !currentDirectoryInfo.IsDir() || !os.SameFile(pinnedDirectoryInfo, currentDirectoryInfo) {
		return fmt.Errorf("%w: WAL parent directory was replaced", ErrHostArgumentTransactionWALPathReplaced)
	}

	if walFile == nil {
		return fmt.Errorf("%w: WAL file handle is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	fd, err := syscall.Openat(int(directory.Fd()), filepath.Base(walPath), syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("%w: reopen WAL relative to pinned directory: %v", ErrHostArgumentTransactionWALPathReplaced, err)
	}
	opened := os.NewFile(uintptr(fd), walPath)
	defer opened.Close()
	openedInfo, err := opened.Stat()
	if err != nil { return fmt.Errorf("govba: inspect WAL directory entry: %w", err) }
	if !openedInfo.Mode().IsRegular() { return ErrHostArgumentTransactionWALPathReplaced }
	if err := verifyHostArgumentTransactionWALSingleLink(opened); err != nil { return err }
	if knownInfo == nil {
		knownInfo, err = walFile.Stat()
		if err != nil { return fmt.Errorf("govba: inspect open WAL: %w", err) }
	}
	if !os.SameFile(knownInfo, openedInfo) { return ErrHostArgumentTransactionWALPathReplaced }
	return nil
}

func openHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) (*os.File, error) {
	if directory == nil { return nil, fmt.Errorf("govba: WAL directory handle is unavailable") }
	fd, err := syscall.Openat(int(directory.Fd()), filepath.Base(walPath)+".snapshot", syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil { return nil, err }
	file := os.NewFile(uintptr(fd), walPath+".snapshot")
	info, err := file.Stat()
	if err != nil { _ = file.Close(); return nil, err }
	if !info.Mode().IsRegular() { _ = file.Close(); return nil, fmt.Errorf("WAL snapshot is not a regular file") }
	return file, nil
}

func readHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) ([]byte, error) {
	file, err := openHostArgumentTransactionWALSnapshot(directory, walPath)
	if err != nil { return nil, err }
	defer file.Close()
	return io.ReadAll(file)
}

func statHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) (os.FileInfo, error) {
	file, err := openHostArgumentTransactionWALSnapshot(directory, walPath)
	if err != nil { return nil, err }
	defer file.Close()
	return file.Stat()
}

// removeHostArgumentTransactionWALLeaseMarker removes a verified marker
// relative to a pinned parent directory. This prevents a parent-path swap
// from redirecting the unlink to a different directory.
func removeHostArgumentTransactionWALLeaseMarker(path string, directoryInfo, markerInfo os.FileInfo) error {
	if directoryInfo == nil || markerInfo == nil || !markerInfo.Mode().IsRegular() {
		return fmt.Errorf("govba: WAL writer lease marker identity is unavailable")
	}
	dirPath := filepath.Dir(path)
	dirFD, err := syscall.Open(dirPath, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return fmt.Errorf("govba: open pinned WAL writer lease directory: %w", err)
	}
	directory := os.NewFile(uintptr(dirFD), dirPath)
	defer directory.Close()
	openedDirectoryInfo, err := directory.Stat()
	if err != nil || !openedDirectoryInfo.IsDir() || !os.SameFile(directoryInfo, openedDirectoryInfo) {
		return fmt.Errorf("govba: WAL writer lease directory changed; refusing anchored removal")
	}
	markerFD, err := syscall.Openat(dirFD, filepath.Base(path), syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("govba: open WAL writer lease marker relative to pinned directory: %w", err)
	}
	marker := os.NewFile(uintptr(markerFD), path)
	defer marker.Close()
	openedMarkerInfo, err := marker.Stat()
	if err != nil || !openedMarkerInfo.Mode().IsRegular() || !os.SameFile(markerInfo, openedMarkerInfo) {
		return fmt.Errorf("govba: WAL writer lease marker changed; refusing anchored removal")
	}
	if err := syscall.Unlinkat(dirFD, filepath.Base(path)); err != nil {
		return fmt.Errorf("govba: unlink WAL writer lease marker relative to pinned directory: %w", err)
	}
	return nil
}

// verifyHostArgumentTransactionWALSingleLink prevents hard-link aliases from
// selecting independent path locks and writer leases for the same inode.
func verifyHostArgumentTransactionWALSingleLink(file *os.File) error {
	info, err := file.Stat()
	if err != nil { return fmt.Errorf("govba: inspect WAL link count: %w", err) }
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 {
		return fmt.Errorf("%w: WAL file must have exactly one hard link", ErrHostArgumentTransactionWALPathReplaced)
	}
	return nil
}
