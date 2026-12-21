//go:build windows

package govba

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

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

// removeHostArgumentTransactionWALLeaseMarker deletes the verified marker
// through a handle opened relative to the expected directory handle. Unlike
// os.Remove(path), the final disposition applies to the opened file object,
// not to a possibly replaced directory entry at the original pathname.
func removeHostArgumentTransactionWALLeaseMarker(path string, directoryInfo, markerInfo os.FileInfo) (result error) {
	if directoryInfo == nil || markerInfo == nil || !markerInfo.Mode().IsRegular() {
		return fmt.Errorf("govba: WAL writer lease marker identity is unavailable")
	}
	name := filepath.Base(path)
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return fmt.Errorf("govba: invalid WAL writer lease marker name: %w", err)
	}
	directory, err := openHostArgumentTransactionStoreDirectory(filepath.Dir(path), directoryInfo)
	if err != nil {
		return fmt.Errorf("govba: open pinned WAL writer lease directory: %w", err)
	}
	defer func() {
		if err := directory.Close(); err != nil {
			result = errors.Join(result, fmt.Errorf("govba: close pinned WAL writer lease directory handle: %w", err))
		}
	}()

	marker, err := openHostArgumentTransactionStoreEntryForCleanupAt(directory, name)
	if err != nil {
		return fmt.Errorf("govba: open WAL writer lease marker relative to pinned directory: %w", err)
	}
	var native syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(marker.Fd()), &native); err != nil {
		result = fmt.Errorf("govba: inspect WAL writer lease marker handle: %w", err)
	} else if native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 {
		result = fmt.Errorf("govba: WAL writer lease marker is not a regular non-reparse file")
	} else if openedInfo, err := marker.Stat(); err != nil {
		result = fmt.Errorf("govba: inspect opened WAL writer lease marker: %w", err)
	} else if !openedInfo.Mode().IsRegular() || !os.SameFile(markerInfo, openedInfo) {
		result = fmt.Errorf("govba: WAL writer lease marker changed; refusing handle deletion")
	} else if err := unlinkHostArgumentTransactionStoreEntryAt(marker); err != nil {
		result = fmt.Errorf("govba: delete WAL writer lease marker by handle: %w", err)
	}
	if err := marker.Close(); err != nil {
		result = errors.Join(result, fmt.Errorf("govba: close WAL writer lease marker handle: %w", err))
	}
	return result
}
