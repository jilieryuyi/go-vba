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
func cleanupRecoveryTempsAtRoot(root string, expected os.FileInfo, prefixes []string) (retErr error) {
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
