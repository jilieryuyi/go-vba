//go:build darwin

package govba

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

func cleanupRecoveryTempsAtRoot(root string, expected os.FileInfo, prefixes []string) error {
	return cleanupRecoveryTempsAtRootWithEnumerationHook(root, expected, prefixes, nil)
}

func cleanupRecoveryTempsAtRootWithEnumerationHook(root string, expected os.FileInfo, prefixes []string, afterEnumeration func() error) error {
	return cleanupRecoveryTempsAtRootWithSyncHook(root, expected, prefixes, func(dir *os.File) error { return dir.Sync() }, afterEnumeration)
}

// The sync callback is invocation-scoped so directory durability failures can
// be tested deterministically without process-wide hooks.
func cleanupRecoveryTempsAtRootWithSyncHook(root string, expected os.FileInfo, prefixes []string, syncDirectory func(*os.File) error, afterEnumeration func() error) (retErr error) {
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil {
		return err
	}
	fd, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return fmt.Errorf("govba: open pinned Darwin recovery directory: %w", err)
	}
	dir := os.NewFile(uintptr(fd), root)
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close Darwin recovery directory after temp cleanup: %w", closeErr))
		}
	}()
	directoryInfo, err := dir.Stat()
	if err != nil {
		return fmt.Errorf("govba: stat pinned Darwin recovery directory: %w", err)
	}
	if !directoryInfo.IsDir() || !os.SameFile(expected, directoryInfo) {
		return fmt.Errorf("govba: Darwin recovery directory identity changed")
	}
	st, ok := directoryInfo.Sys().(*unix.Stat_t)
	// This verifies owner and traditional mode bits only. Darwin extended ACLs
	// are not enumerated here; the recovery directory must remain inside a
	// filesystem boundary trusted by the effective user. Do not treat this as
	// an ACL audit or as protection from another principal granted ACL access.
	if !ok || st.Uid != uint32(os.Geteuid()) || directoryInfo.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("govba: Darwin recovery directory must be owned by the effective user and not group/world-writable")
	}

	names, err := dir.Readdirnames(-1)
	if err != nil {
		return fmt.Errorf("govba: list Darwin recovery directory through pinned handle: %w", err)
	}
	enumerated := make(map[string]os.FileInfo)
	enumerationErrors := make(map[string]error)
	for _, name := range names {
		if !recoveryTempNameMatches(name, prefixes) || validateHostArgumentTransactionStoreEntryName(name) != nil {
			continue
		}
		info, inspectErr := statDarwinRecoveryTempAt(dir, name)
		if inspectErr != nil {
			enumerationErrors[name] = inspectErr
		} else {
			enumerated[name] = info
		}
	}
	if afterEnumeration != nil {
		if err := afterEnumeration(); err != nil {
			return fmt.Errorf("govba: after Darwin recovery temp enumeration: %w", err)
		}
	}
	cleanupAttempted := false
	for _, name := range names {
		if !recoveryTempNameMatches(name, prefixes) {
			continue
		}
		if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: reject unsafe Darwin recovery temp name: %w", err))
			continue
		}
		if inspectErr := enumerationErrors[name]; inspectErr != nil {
			if errors.Is(inspectErr, os.ErrNotExist) {
				continue
			}
			retErr = errors.Join(retErr, fmt.Errorf("govba: inspect enumerated Darwin recovery temp %s: %w", name, inspectErr))
			continue
		}
		expectedEntry := enumerated[name]
		if expectedEntry == nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: enumerated Darwin recovery temp %s has no identity", name))
			continue
		}
		if !expectedEntry.Mode().IsRegular() {
			retErr = errors.Join(retErr, fmt.Errorf("govba: refusing to remove non-regular Darwin recovery temp %s", name))
			continue
		}
		cleanupAttempted = true
		if err := removeDarwinRecoveryTempAtDirectory(dir, name, expectedEntry, nil); err != nil && !errors.Is(err, os.ErrNotExist) {
			retErr = errors.Join(retErr, fmt.Errorf("govba: remove Darwin recovery temp %s: %w", name, err))
		}
	}
	// Persist quarantine/unlink/restore mutations, including a clean retry
	// after an earlier directory-sync failure.
	if cleanupAttempted || retErr == nil {
		if syncDirectory == nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: persist Darwin recovery temp cleanup: directory sync callback is unavailable"))
		} else if syncErr := syncDirectory(dir); syncErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: persist Darwin recovery temp cleanup: %w", syncErr))
		}
	}
	return retErr
}

func recoveryTempNameMatches(name string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if prefix != "" && strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".tmp") {
			return true
		}
	}
	return false
}

func statDarwinRecoveryTempAt(dir *os.File, name string) (os.FileInfo, error) {
	fd, err := unix.Openat(int(dir.Fd()), name, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), name)
	info, statErr := file.Stat()
	closeErr := file.Close()
	if statErr != nil || closeErr != nil {
		return nil, errors.Join(statErr, closeErr)
	}
	if info == nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: recovery temp is not a regular file")
	}
	return info, nil
}

func removeDarwinRecoveryTempAtDirectory(dir *os.File, name string, expected os.FileInfo, beforeQuarantine func() error) error {
	return removeDarwinRecoveryTempAtDirectoryWithRename(dir, name, expected, beforeQuarantine, unix.RenameatxNp)
}

func removeDarwinRecoveryTempAtDirectoryWithRename(
	dir *os.File,
	name string,
	expected os.FileInfo,
	beforeQuarantine func() error,
	renameEntry func(int, string, int, string, uint32) error,
) error {
	if dir == nil || expected == nil || !expected.Mode().IsRegular() || renameEntry == nil {
		return fmt.Errorf("govba: Darwin recovery temp identity or exclusive rename primitive is unavailable")
	}
	directoryInfo, err := dir.Stat()
	if err != nil || !directoryInfo.IsDir() {
		return errors.Join(fmt.Errorf("govba: inspect pinned Darwin recovery directory"), err)
	}
	directoryStat, ok := directoryInfo.Sys().(*unix.Stat_t)
	if !ok || directoryStat.Uid != uint32(os.Geteuid()) || directoryInfo.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("govba: Darwin recovery directory is not a trusted owner-only directory")
	}
	current, err := statDarwinRecoveryTempAt(dir, name)
	if err != nil {
		return err
	}
	if !os.SameFile(expected, current) {
		return fmt.Errorf("govba: Darwin recovery temp identity changed before quarantine")
	}
	if beforeQuarantine != nil {
		if err := beforeQuarantine(); err != nil {
			return fmt.Errorf("govba: prepare Darwin recovery temp quarantine: %w", err)
		}
	}
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return fmt.Errorf("govba: generate Darwin recovery temp quarantine name: %w", err)
	}
	quarantine := ".govba-recovery-temp-remove-" + hex.EncodeToString(token)
	dirFD := int(dir.Fd())
	if err := renameEntry(dirFD, name, dirFD, quarantine, unix.RENAME_EXCL); err != nil {
		return fmt.Errorf("govba: atomically quarantine Darwin recovery temp: %w", err)
	}
	restore := func(cause error) error {
		restoreErr := renameEntry(dirFD, quarantine, dirFD, name, unix.RENAME_EXCL)
		if restoreErr != nil {
			return errors.Join(cause, fmt.Errorf("govba: restore quarantined Darwin recovery temp without replacement: %w", restoreErr))
		}
		return cause
	}
	quarantined, err := statDarwinRecoveryTempAt(dir, quarantine)
	if err != nil {
		return restore(fmt.Errorf("govba: inspect quarantined Darwin recovery temp: %w", err))
	}
	if !os.SameFile(expected, quarantined) {
		return restore(fmt.Errorf("govba: Darwin recovery temp identity changed during quarantine"))
	}
	if err := unix.Unlinkat(dirFD, quarantine, 0); err != nil {
		return restore(fmt.Errorf("govba: unlink quarantined Darwin recovery temp: %w", err))
	}
	return nil
}

