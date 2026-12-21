//go:build !linux && !windows && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly && !aix && !solaris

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
// createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory is a
// conservative portable fallback; it verifies the retained handle and path
// immediately before exclusive creation, but cannot provide descriptor-relative
// creation on platforms without a supported primitive.
// removeHostArgumentTransactionWALLeaseMarker is the conservative
// non-Linux fallback. It rejects directory and marker substitutions visible
// during the checks below, but os.Remove resolves the final pathname again.
// The portable standard-library API cannot atomically unlink only when that
// final directory entry still refers to markerInfo, so a check-to-unlink
// replacement race remains. Callers must not treat this fallback as an
// identity-conditional unlink primitive.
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
	return openHostArgumentTransactionWALFilesWithHook(path, nil)
}

// The hook makes the pathname replacement window deterministic in portable
// regression tests; production callers always use the hook-free wrapper.
func openHostArgumentTransactionWALFilesWithHook(path string, beforeOpen func() error) (*os.File, *os.File, error) {
	directory, err := os.Open(filepath.Dir(path))
	if err != nil {
		return nil, nil, err
	}
	closeDirectory := func() { _ = directory.Close() }
	// The portable fallback cannot open the WAL relative to this descriptor.
	// Check that the pathname still resolves to the directory we just pinned
	// before any pathname-based creation can have side effects.
	if err := verifyHostArgumentTransactionWALDirectoryPath(directory, path); err != nil {
		closeDirectory()
		return nil, nil, err
	}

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
	if beforeOpen != nil {
		if err := beforeOpen(); err != nil {
			closeDirectory()
			return nil, nil, err
		}
	}

	openFlags := os.O_CREATE | os.O_RDWR
	if os.IsNotExist(beforeErr) {
		// When the entry was absent at identity capture, never adopt a file
		// created by a competing process before OpenFile resolves the path.
		openFlags |= os.O_EXCL
	}
	file, err := os.OpenFile(path, openFlags, 0600)
	if err != nil {
		closeDirectory()
		return nil, nil, err
	}
	fileInfo, statErr := file.Stat()
	pathInfo, pathErr := os.Lstat(path)
	if statErr != nil || pathErr != nil || !fileInfo.Mode().IsRegular() ||
		!pathInfo.Mode().IsRegular() || !os.SameFile(fileInfo, pathInfo) ||
		(beforeErr == nil && !os.SameFile(beforeInfo, fileInfo)) {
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
	// Revalidate the pinned parent after the pathname-based open. This does
	// not make the portable fallback race-free, but prevents returning a WAL
	// handle opened through a parent path that changed during the operation.
	if err := verifyHostArgumentTransactionWALDirectoryPath(directory, path); err != nil {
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

	if walFile == nil {
		return fmt.Errorf("%w: WAL file handle is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	if knownInfo == nil {
		var err error
		knownInfo, err = walFile.Stat()
		if err != nil {
			return err
		}
	}
	pathInfo, err := os.Stat(walPath)
	if err != nil {
		if os.IsNotExist(err) {
			return ErrHostArgumentTransactionWALPathReplaced
		}
		return err
	}
	if !os.SameFile(knownInfo, pathInfo) {
		return ErrHostArgumentTransactionWALPathReplaced
	}
	if err := verifyHostArgumentTransactionWALSingleLink(walFile); err != nil {
		return err
	}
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

// verifyHostArgumentTransactionWALDirectoryPath ensures the
// replaceable parent pathname still identifies the directory pinned by the
// WAL handle. Portable platforms cannot open the snapshot relative to that
// handle, so callers check both before and after pathname-based operations.
func verifyHostArgumentTransactionWALDirectoryPath(directory *os.File, walPath string) error {
	if directory == nil {
		return fmt.Errorf("govba: WAL directory handle is unavailable")
	}
	pinnedInfo, err := directory.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect pinned WAL directory: %w", err)
	}
	currentInfo, err := os.Stat(filepath.Dir(walPath))
	if err != nil || !currentInfo.IsDir() || !os.SameFile(pinnedInfo, currentInfo) {
		return fmt.Errorf("govba: WAL parent directory changed; refusing pathname access")
	}
	return nil
}

func statHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) (os.FileInfo, error) {
	if err := verifyHostArgumentTransactionWALDirectoryPath(directory, walPath); err != nil {
		return nil, err
	}
	info, err := os.Lstat(walPath + ".snapshot")
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: WAL snapshot is not a regular file")
	}
	if err := verifyHostArgumentTransactionWALDirectoryPath(directory, walPath); err != nil {
		return nil, err
	}
	return info, nil
}

func openHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) (*os.File, error) {
	return openHostArgumentTransactionWALSnapshotWithHook(directory, walPath, nil)
}

// The hook makes the snapshot pathname replacement window deterministic in
// portable regression tests; production callers always use the hook-free wrapper.
func openHostArgumentTransactionWALSnapshotWithHook(directory *os.File, walPath string, beforeOpen func() error) (*os.File, error) {
	if err := verifyHostArgumentTransactionWALDirectoryPath(directory, walPath); err != nil {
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
	if beforeOpen != nil {
		if err := beforeOpen(); err != nil {
			return nil, err
		}
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	fileInfo, statErr := file.Stat()
	pathInfo, pathErr := os.Lstat(path)
	if statErr != nil || pathErr != nil || !fileInfo.Mode().IsRegular() ||
		!pathInfo.Mode().IsRegular() || !os.SameFile(before, fileInfo) ||
		!os.SameFile(fileInfo, pathInfo) {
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
	if err := verifyHostArgumentTransactionWALDirectoryPath(directory, walPath); err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}


// openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory is the portable
// fallback; pathname checks bracket the open because descriptor-relative open
// is not available on every supported platform.
// removeHostArgumentTransactionWALLeaseMarkerAtDirectory is a conservative
// pathname fallback on platforms without a directory-relative unlink API.
// removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook is a
// compile-time counterpart for the Darwin-only deterministic regression. The
// non-Darwin test path skips before invoking this helper.
