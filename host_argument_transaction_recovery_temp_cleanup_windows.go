//go:build windows

package govba

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
)

// cleanupRecoveryTempsAtRoot removes only operation-scoped temporary entries.
// Enumeration and deletion stay relative to the same verified directory
// handle; opening the final component without following reparse points avoids
// deleting a symlink target if an attacker swaps an entry after enumeration.
func cleanupRecoveryTempsAtRoot(root string, expected os.FileInfo, prefixes []string) error {
	return cleanupRecoveryTempsAtRootWithEnumerationHook(root, expected, prefixes, nil)
}

func cleanupRecoveryTempsAtRootWithEnumerationHook(root string, expected os.FileInfo, prefixes []string, afterEnumeration func() error) (retErr error) {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close Windows recovery directory after temp cleanup: %w", closeErr))
		}
	}()

	entries, err := dir.ReadDir(-1)
	if err != nil {
		return fmt.Errorf("govba: list Windows recovery directory through pinned handle: %w", err)
	}
	// Resolve candidate identities before the hook can replace an enumerated
	// name. The subsequent delete handle must still identify this same file.
	enumeratedInfo := make(map[string]os.FileInfo)
	enumerationErrors := make(map[string]error)
	for _, entry := range entries {
		name := entry.Name()
		matched := false
		for _, prefix := range prefixes {
			if prefix != "" && strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".tmp") {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		if nameErr := validateHostArgumentTransactionStoreEntryName(name); nameErr != nil {
			enumerationErrors[name] = nameErr
			continue
		}
		file, openErr := openHostArgumentTransactionStoreEntryForCleanupAt(dir, name)
		if openErr != nil {
			enumerationErrors[name] = openErr
			continue
		}
		var native syscall.ByHandleFileInformation
		identityErr := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &native)
		var info os.FileInfo
		if identityErr == nil && native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 {
			identityErr = fmt.Errorf("govba: enumerated Windows recovery temp %q is not a regular file", name)
		}
		if identityErr == nil {
			info, identityErr = file.Stat()
		}
		closeErr := file.Close()
		if identityErr != nil {
			enumerationErrors[name] = errors.Join(identityErr, closeErr)
		} else if closeErr != nil {
			enumerationErrors[name] = closeErr
		} else if info == nil || !info.Mode().IsRegular() {
			enumerationErrors[name] = fmt.Errorf("govba: enumerated Windows recovery temp %q is not a regular file", name)
		} else {
			enumeratedInfo[name] = info
		}
	}
	if afterEnumeration != nil {
		if err := afterEnumeration(); err != nil {
			return fmt.Errorf("govba: after Windows recovery temp enumeration: %w", err)
		}
	}
	for _, entry := range entries {
		name := entry.Name()
		matched := false
		for _, prefix := range prefixes {
			if prefix != "" && strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".tmp") {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: reject unsafe recovery temp name: %w", err))
			continue
		}

		enumInfo := enumeratedInfo[name]
		if enumErr := enumerationErrors[name]; enumErr != nil {
			if errors.Is(enumErr, os.ErrNotExist) {
				continue
			}
			retErr = errors.Join(retErr, fmt.Errorf("govba: inspect enumerated Windows recovery temp %q: %w", name, enumErr))
			continue
		}
		if enumInfo == nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: enumerated Windows recovery temp %q has no identity", name))
			continue
		}
		file, openErr := openHostArgumentTransactionStoreEntryForCleanupAt(dir, name)
		if errors.Is(openErr, os.ErrNotExist) {
			continue
		}
		if openErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: open Windows orphan recovery temp %q: %w", name, openErr))
			continue
		}

		var native syscall.ByHandleFileInformation
		if infoErr := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &native); infoErr != nil {
			retErr = errors.Join(retErr, closeWindowsTransactionStoreFileOnError(file, "inspect orphan recovery temp", infoErr))
			continue
		}
		if native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 {
			rejectErr := fmt.Errorf("govba: refusing to remove non-regular Windows recovery temp %q", name)
			retErr = errors.Join(retErr, closeWindowsTransactionStoreFileOnError(file, "reject orphan recovery temp", rejectErr))
			continue
		}
		info, statErr := file.Stat()
		if statErr != nil {
			retErr = errors.Join(retErr, closeWindowsTransactionStoreFileOnError(file, "stat orphan recovery temp", statErr))
			continue
		}
		if !info.Mode().IsRegular() {
			rejectErr := fmt.Errorf("govba: refusing to remove non-regular Windows recovery temp %q", name)
			retErr = errors.Join(retErr, closeWindowsTransactionStoreFileOnError(file, "reject non-regular orphan recovery temp", rejectErr))
			continue
		}
		if !enumInfo.Mode().IsRegular() || !os.SameFile(enumInfo, info) {
			rejectErr := fmt.Errorf("govba: Windows recovery temp %q changed after directory enumeration", name)
			retErr = errors.Join(retErr, closeWindowsTransactionStoreFileOnError(file, "reject replaced orphan recovery temp", rejectErr))
			continue
		}

		unlinkErr := unlinkHostArgumentTransactionStoreEntryAt(file)
		closeErr := file.Close()
		if unlinkErr != nil && !errors.Is(unlinkErr, os.ErrNotExist) {
			retErr = errors.Join(retErr, fmt.Errorf("govba: unlink Windows orphan recovery temp %q: %w", name, unlinkErr))
		}
		if closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close Windows orphan recovery temp %q: %w", name, closeErr))
		}
	}
	return retErr
}
