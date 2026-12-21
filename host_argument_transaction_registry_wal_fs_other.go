//go:build !linux && !windows

package govba

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// removeHostArgumentTransactionWALLeaseMarker is the conservative
// non-Linux fallback. Platforms without the Linux directory-relative
// unlink primitive retain identity checks but cannot close the parent-path
// replacement window.
func removeHostArgumentTransactionWALLeaseMarker(path string, directoryInfo, markerInfo os.FileInfo) error {
	if directoryInfo == nil || markerInfo == nil || !markerInfo.Mode().IsRegular() {
		return fmt.Errorf("govba: WAL writer lease marker identity is unavailable")
	}
	currentDirectory, err := os.Stat(filepath.Dir(path))
	if err != nil || !currentDirectory.IsDir() || !os.SameFile(directoryInfo, currentDirectory) {
		return fmt.Errorf("govba: WAL writer lease directory changed; refusing marker removal")
	}
	currentMarker, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !currentMarker.Mode().IsRegular() || !os.SameFile(markerInfo, currentMarker) {
		return fmt.Errorf("govba: WAL writer lease marker changed; refusing marker removal")
	}
	return os.Remove(path)
}

func openHostArgumentTransactionWALFiles(path string) (*os.File, *os.File, error) {
	directory, err := os.Open(filepath.Dir(path))
	if err != nil {
		return nil, nil, err
	}
	closeDirectory := func() { _ = directory.Close() }

	// Refuse an existing symlink/reparse point before opening. The post-open
	// Lstat/Stat identity comparison below also catches replacement between
	// this check and OpenFile, before the caller can chmod or write the handle.
	beforeInfo, beforeErr := os.Lstat(path)
	if beforeErr != nil && !os.IsNotExist(beforeErr) {
		closeDirectory()
		return nil, nil, beforeErr
	}
	if beforeErr == nil && !beforeInfo.Mode().IsRegular() {
		closeDirectory()
		return nil, nil, fmt.Errorf("WAL entry is not a regular file")
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		closeDirectory()
		return nil, nil, err
	}
	fileInfo, statErr := file.Stat()
	pathInfo, pathErr := os.Lstat(path)
	if statErr != nil || pathErr != nil || !fileInfo.Mode().IsRegular() ||
		!pathInfo.Mode().IsRegular() || !os.SameFile(fileInfo, pathInfo) {
		_ = file.Close()
		closeDirectory()
		if statErr != nil {
			return nil, nil, statErr
		}
		if pathErr != nil {
			return nil, nil, pathErr
		}
		return nil, nil, fmt.Errorf("WAL entry changed or is not a regular file")
	}
	if err := verifyHostArgumentTransactionWALSingleLink(file); err != nil {
		_ = file.Close()
		closeDirectory()
		return nil, nil, err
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

	if walFile == nil { return fmt.Errorf("%w: WAL file handle is unavailable", ErrHostArgumentTransactionWALPathReplaced) }
	if knownInfo == nil {
		var err error
		knownInfo, err = walFile.Stat()
		if err != nil { return err }
	}
	pathInfo, err := os.Stat(walPath)
	if err != nil {
		if os.IsNotExist(err) { return ErrHostArgumentTransactionWALPathReplaced }
		return err
	}
	if !os.SameFile(knownInfo, pathInfo) { return ErrHostArgumentTransactionWALPathReplaced }
	if err := verifyHostArgumentTransactionWALSingleLink(walFile); err != nil { return err }
	return nil
}

func readHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) ([]byte, error) {
	file, err := openHostArgumentTransactionWALSnapshot(directory, walPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

func statHostArgumentTransactionWALSnapshot(_ *os.File, walPath string) (os.FileInfo, error) {
	info, err := os.Lstat(walPath + ".snapshot")
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: WAL snapshot is not a regular file")
	}
	return info, nil
}

func openHostArgumentTransactionWALSnapshot(_ *os.File, walPath string) (*os.File, error) {
	path := walPath + ".snapshot"
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: WAL snapshot is not a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	fileInfo, statErr := file.Stat()
	pathInfo, pathErr := os.Lstat(path)
	if statErr != nil || pathErr != nil || !fileInfo.Mode().IsRegular() ||
		!pathInfo.Mode().IsRegular() || !os.SameFile(fileInfo, pathInfo) {
		_ = file.Close()
		if statErr != nil {
			return nil, statErr
		}
		if pathErr != nil {
			return nil, pathErr
		}
		return nil, fmt.Errorf("govba: WAL snapshot entry changed or is not a regular file")
	}
	if err := verifyHostArgumentTransactionWALSingleLink(file); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

