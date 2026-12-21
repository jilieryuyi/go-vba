//go:build !linux && !windows && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly

package govba

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// createHostArgumentTransactionWALWriterLeaseMarker is the portable
// fallback where directory-relative exclusive creation is unavailable.
func createHostArgumentTransactionWALWriterLeaseMarker(path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if expectedDirectory == nil || !expectedDirectory.IsDir() {
		return nil, fmt.Errorf("govba: WAL writer lease directory identity is unavailable")
	}
	current, err := os.Stat(filepath.Dir(path))
	if err != nil { return nil, err }
	if !current.IsDir() || !os.SameFile(expectedDirectory, current) {
		return nil, fmt.Errorf("govba: WAL writer lease directory changed before marker creation")
	}
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
}

// createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory is a
// conservative portable fallback; it verifies the retained handle and path
// immediately before exclusive creation, but cannot provide descriptor-relative
// creation on platforms without a supported primitive.
func createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory *os.File, path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if directory == nil || expectedDirectory == nil { return nil, fmt.Errorf("govba: pinned WAL writer lease directory identity is unavailable") }
	info, err := directory.Stat()
	if err != nil { return nil, err }
	current, err := os.Stat(filepath.Dir(path))
	if err != nil || !current.IsDir() || !os.SameFile(info, current) || !os.SameFile(info, expectedDirectory) {
		return nil, fmt.Errorf("govba: WAL writer lease directory changed before marker creation")
	}
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
}

// removeHostArgumentTransactionWALLeaseMarker is the conservative
// non-Linux fallback. It rejects directory and marker substitutions visible
// during the checks below, but os.Remove resolves the final pathname again.
// The portable standard-library API cannot atomically unlink only when that
// final directory entry still refers to markerInfo, so a check-to-unlink
// replacement race remains. Callers must not treat this fallback as an
// identity-conditional unlink primitive.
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

// cleanupStaleWALSnapshotTempsAtDirectory brackets the portable pathname
// cleanup with checks that the parent path still identifies the pinned WAL
// directory. Unlike the Linux implementation, this fallback cannot make each
// unlink directory-relative.
func cleanupStaleWALSnapshotTempsAtDirectory(directory *os.File, walPath string, walFile *os.File) error {
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		return err
	}
	cleanupErr := cleanupStaleWALSnapshotTemps(walPath + ".snapshot")
	verifyErr := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil)
	return errors.Join(cleanupErr, verifyErr)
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

// verifyHostArgumentTransactionWALSnapshotDirectoryPath ensures the
// replaceable parent pathname still identifies the directory pinned by the
// WAL handle. Portable platforms cannot open the snapshot relative to that
// handle, so callers check both before and after pathname-based operations.
func verifyHostArgumentTransactionWALSnapshotDirectoryPath(directory *os.File, walPath string) error {
	if directory == nil {
		return fmt.Errorf("govba: WAL snapshot directory handle is unavailable")
	}
	pinnedInfo, err := directory.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect pinned WAL snapshot directory: %w", err)
	}
	currentInfo, err := os.Stat(filepath.Dir(walPath))
	if err != nil || !currentInfo.IsDir() || !os.SameFile(pinnedInfo, currentInfo) {
		return fmt.Errorf("govba: WAL snapshot parent directory changed; refusing pathname access")
	}
	return nil
}

func statHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) (os.FileInfo, error) {
	if err := verifyHostArgumentTransactionWALSnapshotDirectoryPath(directory, walPath); err != nil {
		return nil, err
	}
	info, err := os.Lstat(walPath + ".snapshot")
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: WAL snapshot is not a regular file")
	}
	if err := verifyHostArgumentTransactionWALSnapshotDirectoryPath(directory, walPath); err != nil {
		return nil, err
	}
	return info, nil
}

func openHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) (*os.File, error) {
	if err := verifyHostArgumentTransactionWALSnapshotDirectoryPath(directory, walPath); err != nil {
		return nil, err
	}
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
		closeErr := file.Close()
		if statErr != nil {
			return nil, errors.Join(statErr, closeErr)
		}
		if pathErr != nil {
			return nil, errors.Join(pathErr, closeErr)
		}
		return nil, errors.Join(fmt.Errorf("govba: WAL snapshot entry changed or is not a regular file"), closeErr)
	}
	if err := verifyHostArgumentTransactionWALSingleLink(file); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	if err := verifyHostArgumentTransactionWALSnapshotDirectoryPath(directory, walPath); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}



// openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory is the portable
// fallback; pathname checks bracket the open because descriptor-relative open
// is not available on every supported platform.
func openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory *os.File, path string) (*os.File, error) {
	if err := verifyHostArgumentTransactionWALWriterDirectory(&hostArgumentTransactionWALWriterLease{path: path, directory: directory, directoryInfo: func() os.FileInfo {
		if directory == nil {
			return nil
		}
		info, _ := directory.Stat()
		return info
	}()}); err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: WAL writer lease marker is not a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	opened, statErr := file.Stat()
	if statErr != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, errors.Join(fmt.Errorf("govba: WAL writer lease marker changed during open"), statErr, file.Close())
	}
	return file, nil
}

// removeHostArgumentTransactionWALLeaseMarkerAtDirectory is a conservative
// pathname fallback on platforms without a directory-relative unlink API.
func removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory *os.File, path string, directoryInfo, markerInfo os.FileInfo) error {
	if directory == nil || directoryInfo == nil || markerInfo == nil {
		return fmt.Errorf("govba: WAL writer lease marker identity is unavailable")
	}
	pinned, err := directory.Stat()
	if err != nil || !pinned.IsDir() || !os.SameFile(pinned, directoryInfo) {
		return fmt.Errorf("govba: pinned WAL writer lease directory identity changed")
	}
	if err := removeHostArgumentTransactionWALLeaseMarker(path, directoryInfo, markerInfo); err != nil {
		return err
	}
	current, err := directory.Stat()
	if err != nil || !os.SameFile(current, directoryInfo) {
		return fmt.Errorf("govba: WAL writer lease directory changed during portable removal")
	}
	return nil
}


// removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook is a
// compile-time counterpart for the Darwin-only deterministic regression. The
// non-Darwin test path skips before invoking this helper.
func removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(
	directory *os.File, path string, directoryInfo, markerInfo os.FileInfo,
	beforeQuarantine func() error,
) error {
	if beforeQuarantine != nil {
		return fmt.Errorf("govba: pre-quarantine test hook is unsupported by the portable removal fallback")
	}
	return removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, path, directoryInfo, markerInfo)
}
