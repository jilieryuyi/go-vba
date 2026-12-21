//go:build !linux && !windows && !darwin && !freebsd

package govba

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func cleanupRecoveryTempsAtRoot(root string, expected os.FileInfo, prefixes []string) error {
	return cleanupRecoveryTempsAtRootWithEnumerationHook(root, expected, prefixes, nil)
}

func cleanupRecoveryTempsAtRootWithEnumerationHook(root string, expected os.FileInfo, prefixes []string, afterEnumeration func() error) (retErr error) {
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return fmt.Errorf("govba: list recovery lease directory: %w", err)
	}
	// Capture directory-entry identities immediately after enumeration so
	// later path opens can reject same-name replacements.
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
		info, infoErr := entry.Info()
		if infoErr != nil {
			enumerationErrors[name] = infoErr
		} else {
			enumeratedInfo[name] = info
		}
	}
	if afterEnumeration != nil {
		if err := afterEnumeration(); err != nil {
			return fmt.Errorf("govba: after recovery temp enumeration: %w", err)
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
		if enumErr := enumerationErrors[name]; enumErr != nil {
			if errors.Is(enumErr, os.ErrNotExist) {
				continue
			}
			retErr = errors.Join(retErr, fmt.Errorf("govba: inspect enumerated recovery temp %s: %w", name, enumErr))
			continue
		}
		info := enumeratedInfo[name]
		if info == nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: enumerated recovery temp %s has no identity", name))
			continue
		}
		path := filepath.Join(root, name)
		if !info.Mode().IsRegular() {
			retErr = errors.Join(retErr, fmt.Errorf("govba: refusing to remove non-regular recovery temp %s", name))
			continue
		}
		if err := removeRecoveryTempPathWithIdentity(root, expected, path, info); err != nil && !errors.Is(err, os.ErrNotExist) {
			retErr = errors.Join(retErr, fmt.Errorf("govba: remove recovery temp %s: %w", name, err))
		}
	}
	return retErr
}


// removeRecoveryTempPathWithIdentity narrows pathname replacement races on
// platforms without a descriptor-relative unlink primitive. The opened file
// must match the entry inspected by the caller; the root and final pathname
// are revalidated before os.Remove. The final check-to-remove race remains.
func removeRecoveryTempPathWithIdentity(root string, expectedRoot os.FileInfo, path string, expectedEntry os.FileInfo) error {
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expectedRoot); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_RDONLY|recoveryTempOpenNonblockFlag, 0)
	if err != nil {
		return err
	}
	openedInfo, statErr := file.Stat()
	closeErr := file.Close()
	if statErr != nil {
		return fmt.Errorf("govba: inspect opened recovery temp before removal: %w", statErr)
	}
	if closeErr != nil {
		return fmt.Errorf("govba: close opened recovery temp before removal: %w", closeErr)
	}
	if !openedInfo.Mode().IsRegular() || !os.SameFile(expectedEntry, openedInfo) {
		return fmt.Errorf("govba: recovery temp identity changed before removal")
	}
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expectedRoot); err != nil {
		return err
	}
	currentInfo, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !currentInfo.Mode().IsRegular() || !os.SameFile(expectedEntry, currentInfo) {
		return fmt.Errorf("govba: recovery temp pathname changed before removal")
	}
	return os.Remove(path)
}
