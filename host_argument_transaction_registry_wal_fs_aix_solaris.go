//go:build aix || solaris

package govba

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"

	"golang.org/x/sys/unix"
)

func openHostArgumentTransactionWALDirectory(path string) (*os.File, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, fmt.Errorf("govba: open pinned WAL directory: %w", err)
	}
	return os.NewFile(uintptr(fd), path), nil
}

// verifyAIXSolarisWALWriterLeaseDirectory enforces the same owner/mode gate
// used by the Darwin and BSD lease-removal paths. It deliberately does not
// claim to inspect extended ACL entries: callers must keep WAL directories
// within their trusted filesystem boundary until complete ACL coverage exists.
func verifyAIXSolarisWALWriterLeaseDirectory(info os.FileInfo) error {
	if info == nil || !info.IsDir() {
		return fmt.Errorf("govba: WAL writer lease directory identity is unavailable")
	}
	stat := reflect.ValueOf(info.Sys())
	if !stat.IsValid() || stat.Kind() != reflect.Ptr || stat.IsNil() {
		return fmt.Errorf("govba: WAL writer lease directory owner is unavailable")
	}
	uid := stat.Elem().FieldByName("Uid")
	if !uid.IsValid() {
		return fmt.Errorf("govba: WAL writer lease directory owner is unavailable")
	}
	var owner uint64
	switch uid.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if uid.Int() < 0 {
			return fmt.Errorf("govba: WAL writer lease directory owner is invalid")
		}
		owner = uint64(uid.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		owner = uid.Uint()
	default:
		return fmt.Errorf("govba: WAL writer lease directory owner has an unsupported representation")
	}
	if owner != uint64(os.Geteuid()) || info.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("govba: WAL writer lease directory must be owned by the effective user and not group/world-writable")
	}
	return nil
}

func createHostArgumentTransactionWALWriterLeaseMarker(path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if expectedDirectory == nil || !expectedDirectory.IsDir() {
		return nil, fmt.Errorf("govba: WAL writer lease directory identity is unavailable")
	}
	if err := verifyHostArgumentTransactionWALWriterLeaseDirectoryPath(path, expectedDirectory); err != nil {
		return nil, err
	}
	directory, err := openHostArgumentTransactionWALDirectory(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	info, err := directory.Stat()
	if err != nil {
		return nil, errors.Join(err, directory.Close())
	}
	if !os.SameFile(expectedDirectory, info) {
		return nil, errors.Join(fmt.Errorf("govba: WAL writer lease directory changed before marker creation"), directory.Close())
	}
	marker, createErr := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, path, info, mode)
	closeErr := directory.Close()
	if createErr != nil {
		return nil, errors.Join(createErr, closeErr)
	}
	if closeErr != nil {
		return nil, errors.Join(closeErr, marker.Close())
	}
	return marker, nil
}

func createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory *os.File, path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if directory == nil || expectedDirectory == nil {
		return nil, fmt.Errorf("govba: pinned WAL writer lease directory identity is unavailable")
	}
	info, err := directory.Stat()
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || !os.SameFile(info, expectedDirectory) {
		return nil, fmt.Errorf("govba: pinned WAL writer lease directory identity changed")
	}
	if err := verifyAIXSolarisWALWriterLeaseDirectory(info); err != nil {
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
	directory, err := openHostArgumentTransactionWALDirectory(filepath.Dir(path))
	if err != nil {
		return err
	}
	removeErr := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, path, directoryInfo, markerInfo)
	return errors.Join(removeErr, directory.Close())
}

func openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory *os.File, path string) (*os.File, error) {
	if directory == nil {
		return nil, fmt.Errorf("govba: pinned WAL writer lease directory is unavailable")
	}
	directoryInfo, err := directory.Stat()
	if err != nil {
		return nil, err
	}
	if err := verifyHostArgumentTransactionWALWriterDirectory(&hostArgumentTransactionWALWriterLease{
		path:          path,
		directory:     directory,
		directoryInfo: directoryInfo,
	}); err != nil {
		return nil, err
	}
	if err := verifyAIXSolarisWALWriterLeaseDirectory(directoryInfo); err != nil {
		return nil, err
	}
	fd, err := unix.Openat(int(directory.Fd()), filepath.Base(path), unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), path)
	info, statErr := file.Stat()
	if statErr != nil || !info.Mode().IsRegular() {
		return nil, errors.Join(fmt.Errorf("govba: WAL writer lease marker is not a regular file"), statErr, file.Close())
	}
	if err := verifyHostArgumentTransactionWALSingleLink(file); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}

func removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory *os.File, path string, directoryInfo, markerInfo os.FileInfo) error {
	return removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(directory, path, directoryInfo, markerInfo, nil)
}

func removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(directory *os.File, path string, directoryInfo, markerInfo os.FileInfo, beforeQuarantine func() error) error {
	if directory == nil || directoryInfo == nil || markerInfo == nil || !markerInfo.Mode().IsRegular() {
		return fmt.Errorf("govba: WAL writer lease marker identity is unavailable")
	}
	pinned, err := directory.Stat()
	if err != nil || !pinned.IsDir() || !os.SameFile(pinned, directoryInfo) {
		return fmt.Errorf("govba: pinned WAL writer lease directory identity changed")
	}
	if err := verifyAIXSolarisWALWriterLeaseDirectory(pinned); err != nil {
		return err
	}
	fd, err := unix.Openat(int(directory.Fd()), filepath.Base(path), unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	marker := os.NewFile(uintptr(fd), path)
	current, statErr := marker.Stat()
	if statErr != nil || !current.Mode().IsRegular() || !os.SameFile(markerInfo, current) {
		return errors.Join(fmt.Errorf("govba: WAL writer lease marker changed; refusing removal"), statErr, marker.Close())
	}
	if err := verifyHostArgumentTransactionWALSingleLink(marker); err != nil {
		return errors.Join(err, marker.Close())
	}
	if beforeQuarantine != nil {
		return errors.Join(fmt.Errorf("govba: pre-quarantine test hook is unsupported without atomic quarantine on AIX/Solaris"), marker.Close())
	}
	unlinkErr := unix.Unlinkat(int(directory.Fd()), filepath.Base(path), 0)
	closeErr := marker.Close()
	if unlinkErr != nil {
		return errors.Join(fmt.Errorf("govba: unlink WAL writer lease marker relative to pinned directory: %w", unlinkErr), closeErr)
	}
	return closeErr
}

func verifyHostArgumentTransactionWALSingleLink(file *os.File) error {
	if file == nil {
		return fmt.Errorf("%w: WAL file handle is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect WAL file link count: %w", err)
	}
	stat := reflect.ValueOf(info.Sys())
	if !stat.IsValid() || stat.Kind() != reflect.Ptr || stat.IsNil() {
		return fmt.Errorf("%w: WAL file link count is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	nlink := stat.Elem().FieldByName("Nlink")
	if !nlink.IsValid() {
		return fmt.Errorf("%w: WAL file link count is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	switch nlink.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if nlink.Int() != 1 {
			return fmt.Errorf("%w: WAL file must have exactly one hard link", ErrHostArgumentTransactionWALPathReplaced)
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		if nlink.Uint() != 1 {
			return fmt.Errorf("%w: WAL file must have exactly one hard link", ErrHostArgumentTransactionWALPathReplaced)
		}
	default:
		return fmt.Errorf("%w: WAL file link count has an unsupported representation", ErrHostArgumentTransactionWALPathReplaced)
	}
	return nil
}

func openHostArgumentTransactionWALFiles(path string) (*os.File, *os.File, error) {
	directory, err := openHostArgumentTransactionWALDirectory(filepath.Dir(path))
	if err != nil {
		return nil, nil, err
	}
	fd, err := unix.Openat(int(directory.Fd()), filepath.Base(path), unix.O_CREAT|unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0600)
	if err != nil {
		return nil, nil, errors.Join(err, directory.Close())
	}
	file := os.NewFile(uintptr(fd), path)
	info, statErr := file.Stat()
	if statErr != nil || !info.Mode().IsRegular() {
		return nil, nil, errors.Join(fmt.Errorf("govba: WAL entry is not a regular file"), statErr, file.Close(), directory.Close())
	}
	if err := verifyHostArgumentTransactionWALSingleLink(file); err != nil {
		return nil, nil, errors.Join(err, file.Close(), directory.Close())
	}
	return directory, file, nil
}

func verifyHostArgumentTransactionWALAtDirectory(directory *os.File, walPath string, walFile *os.File, knownInfo os.FileInfo) error {
	if directory == nil || walFile == nil {
		return fmt.Errorf("%w: WAL directory or file handle is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	directoryInfo, err := directory.Stat()
	if err != nil || !directoryInfo.IsDir() {
		return errors.Join(fmt.Errorf("%w: pinned WAL directory is unavailable", ErrHostArgumentTransactionWALPathReplaced), err)
	}
	pathDirectoryInfo, pathErr := os.Stat(filepath.Dir(walPath))
	if pathErr != nil || !pathDirectoryInfo.IsDir() || !os.SameFile(directoryInfo, pathDirectoryInfo) {
		return fmt.Errorf("%w: WAL parent directory was replaced", ErrHostArgumentTransactionWALPathReplaced)
	}
	fd, err := unix.Openat(int(directory.Fd()), filepath.Base(walPath), unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("%w: reopen WAL relative to pinned directory: %v", ErrHostArgumentTransactionWALPathReplaced, err)
	}
	opened := os.NewFile(uintptr(fd), walPath)
	defer opened.Close()
	openedInfo, err := opened.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect WAL directory entry: %w", err)
	}
	if !openedInfo.Mode().IsRegular() {
		return ErrHostArgumentTransactionWALPathReplaced
	}
	if knownInfo == nil {
		knownInfo, err = walFile.Stat()
		if err != nil {
			return fmt.Errorf("govba: inspect open WAL: %w", err)
		}
	}
	if !os.SameFile(knownInfo, openedInfo) {
		return ErrHostArgumentTransactionWALPathReplaced
	}
	return verifyHostArgumentTransactionWALSingleLink(opened)
}

func verifyHostArgumentTransactionWALSnapshotDirectoryPath(directory *os.File, walPath string) error {
	if directory == nil {
		return fmt.Errorf("govba: WAL snapshot directory handle is unavailable")
	}
	info, err := directory.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect pinned WAL snapshot directory: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("govba: pinned WAL snapshot handle is not a directory")
	}
	pathInfo, err := os.Stat(filepath.Dir(walPath))
	if err != nil || !pathInfo.IsDir() || !os.SameFile(info, pathInfo) {
		return fmt.Errorf("govba: WAL snapshot parent directory changed; refusing pathname cleanup")
	}
	return nil
}

func openHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) (*os.File, error) {
	if directory == nil {
		return nil, fmt.Errorf("govba: WAL directory handle is unavailable")
	}
	fd, err := unix.Openat(int(directory.Fd()), filepath.Base(walPath)+".snapshot", unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), walPath+".snapshot")
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.Join(fmt.Errorf("govba: WAL snapshot is not a regular file"), err, file.Close())
	}
	if err := verifyHostArgumentTransactionWALSingleLink(file); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}

func readHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) ([]byte, error) {
	file, err := openHostArgumentTransactionWALSnapshot(directory, walPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

func statHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) (os.FileInfo, error) {
	file, err := openHostArgumentTransactionWALSnapshot(directory, walPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return file.Stat()
}
