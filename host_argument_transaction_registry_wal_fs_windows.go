//go:build windows

package govba

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// cleanupStaleWALSnapshotTempsAtDirectory enumerates through the pinned
// directory handle and deletes each verified temp through its opened file
// handle. Windows' transaction-store NtCreateFile helper resolves children
// relative to RootDirectory; FILE_OPEN_REPARSE_POINT prevents following a
// swapped final-component reparse point. The final disposition is applied to
// the opened object, not a pathname that may now name a replacement.
func cleanupStaleWALSnapshotTempsAtDirectory(directory *os.File, walPath string, walFile *os.File) error {
	return cleanupStaleWALSnapshotTempsAtDirectoryWithEnumerationHook(directory, walPath, walFile, nil)
}

// The callback is scoped to one cleanup invocation. It allows deterministic
// replacement testing between directory enumeration and child-handle opens.
func cleanupStaleWALSnapshotTempsAtDirectoryWithEnumerationHook(directory *os.File, walPath string, walFile *os.File, afterEnumeration func() error) (retErr error) {
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		return err
	}
	if directory == nil {
		return fmt.Errorf("%w: WAL directory handle is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	entries, err := directory.ReadDir(-1)
	if err != nil {
		return fmt.Errorf("govba: enumerate stale WAL snapshot temps through pinned Windows directory: %w", err)
	}
	// Capture entry identities before exposing the post-enumeration hook.
	// DirEntry.Info may otherwise resolve metadata lazily after a concurrent
	// rename has already installed a replacement under the same name.
	enumeratedInfos := make(map[string]os.FileInfo, len(entries))
	enumerationInfoErrors := make(map[string]error)
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, walSnapshotTempPatternPrefix(walPath+".snapshot")) || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			enumerationInfoErrors[name] = infoErr
			continue
		}
		enumeratedInfos[name] = info
	}
	if afterEnumeration != nil {
		if err := afterEnumeration(); err != nil {
			return fmt.Errorf("govba: after Windows WAL snapshot-temp enumeration: %w", err)
		}
	}
	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: reject unsafe stale WAL snapshot temp name %q: %w", name, err))
			continue
		}
		enumeratedInfo, infoErr := enumeratedInfos[name], enumerationInfoErrors[name]
		if infoErr != nil || enumeratedInfo == nil {
			if infoErr == nil {
				infoErr = fmt.Errorf("enumerated entry identity is unavailable")
			}
			retErr = errors.Join(retErr, fmt.Errorf("govba: inspect enumerated stale WAL snapshot temp %q: %w", name, infoErr))
			continue
		}
		file, openErr := openHostArgumentTransactionStoreEntryForCleanupAt(directory, name)
		if errors.Is(openErr, os.ErrNotExist) {
			continue
		}
		if openErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: open stale WAL snapshot temp %q relative to pinned directory: %w", name, openErr))
			continue
		}
		var native syscall.ByHandleFileInformation
		infoErr = syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &native)
		if infoErr == nil && (native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 || native.NumberOfLinks != 1) {
			infoErr = fmt.Errorf("govba: stale WAL snapshot temp %q is not a single-link regular non-reparse file", name)
		}
		var openedInfo os.FileInfo
		if infoErr == nil {
			openedInfo, infoErr = file.Stat()
		}
		if infoErr == nil && (!openedInfo.Mode().IsRegular() || !enumeratedInfo.Mode().IsRegular() || !os.SameFile(enumeratedInfo, openedInfo)) {
			infoErr = fmt.Errorf("%w: stale WAL snapshot temp %q changed after directory enumeration", ErrHostArgumentTransactionWALPathReplaced, name)
		}
		if infoErr != nil {
			retErr = errors.Join(retErr, closeWindowsTransactionStoreFileOnError(file, "reject stale WAL snapshot temp", fmt.Errorf("govba: inspect stale WAL snapshot temp %q: %w", name, infoErr)))
			continue
		}
		unlinkErr := unlinkHostArgumentTransactionStoreEntryAt(file)
		closeErr := file.Close()
		if unlinkErr != nil && !errors.Is(unlinkErr, os.ErrNotExist) {
			retErr = errors.Join(retErr, fmt.Errorf("govba: delete stale WAL snapshot temp %q by handle: %w", name, unlinkErr))
		}
		if closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close stale WAL snapshot temp %q: %w", name, closeErr))
		}
	}
	retErr = errors.Join(retErr, verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil))
	return retErr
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
	} else if native.NumberOfLinks != 1 {
		result = fmt.Errorf("govba: WAL writer lease marker must have exactly one hard link; refusing removal")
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
