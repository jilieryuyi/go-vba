//go:build freebsd

package govba

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"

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
	osrel, err := unix.SysctlUint32("kern.osreldate")
	if err != nil {
		return fmt.Errorf("govba: determine FreeBSD release for recovery temp quarantine: %w", err)
	}
	if !freeBSDSupportsWALLeaseRenameat2(osrel) {
		return fmt.Errorf("govba: FreeBSD recovery temp cleanup requires renameat2 no-replace support (kern.osreldate=%d)", osrel)
	}
	fd, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return fmt.Errorf("govba: open pinned FreeBSD recovery directory: %w", err)
	}
	dir := os.NewFile(uintptr(fd), root)
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close FreeBSD recovery directory after temp cleanup: %w", closeErr))
		}
	}()
	directoryInfo, err := dir.Stat()
	if err != nil {
		return fmt.Errorf("govba: stat pinned FreeBSD recovery directory: %w", err)
	}
	if !directoryInfo.IsDir() || !os.SameFile(expected, directoryInfo) {
		return fmt.Errorf("govba: FreeBSD recovery directory identity changed")
	}
	if err := verifyFreeBSDRecoveryTempDirectory(directoryInfo); err != nil {
		return err
	}

	names, err := dir.Readdirnames(-1)
	if err != nil {
		return fmt.Errorf("govba: list FreeBSD recovery directory through pinned handle: %w", err)
	}
	enumerated := make(map[string]os.FileInfo)
	enumerationErrors := make(map[string]error)
	for _, name := range names {
		if !freeBSDRecoveryTempNameMatches(name, prefixes) || validateHostArgumentTransactionStoreEntryName(name) != nil {
			continue
		}
		info, inspectErr := statFreeBSDRecoveryTempAt(dir, name)
		if inspectErr != nil {
			enumerationErrors[name] = inspectErr
		} else {
			enumerated[name] = info
		}
	}
	if afterEnumeration != nil {
		if err := afterEnumeration(); err != nil {
			return fmt.Errorf("govba: after FreeBSD recovery temp enumeration: %w", err)
		}
	}
	cleanupAttempted := false
	for _, name := range names {
		if !freeBSDRecoveryTempNameMatches(name, prefixes) {
			continue
		}
		if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: reject unsafe FreeBSD recovery temp name: %w", err))
			continue
		}
		if inspectErr := enumerationErrors[name]; inspectErr != nil {
			if errors.Is(inspectErr, os.ErrNotExist) {
				continue
			}
			retErr = errors.Join(retErr, fmt.Errorf("govba: inspect enumerated FreeBSD recovery temp %s: %w", name, inspectErr))
			continue
		}
		expectedEntry := enumerated[name]
		if expectedEntry == nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: enumerated FreeBSD recovery temp %s has no identity", name))
			continue
		}
		if !expectedEntry.Mode().IsRegular() {
			retErr = errors.Join(retErr, fmt.Errorf("govba: refusing to remove non-regular FreeBSD recovery temp %s", name))
			continue
		}
		cleanupAttempted = true
		if err := removeFreeBSDRecoveryTempAtDirectory(dir, name, expectedEntry, nil); err != nil && !errors.Is(err, os.ErrNotExist) {
			retErr = errors.Join(retErr, fmt.Errorf("govba: remove FreeBSD recovery temp %s: %w", name, err))
		}
	}
	// Persist quarantine/unlink/restore mutations, including a clean retry
	// after an earlier directory-sync failure.
	if cleanupAttempted || retErr == nil {
		if syncDirectory == nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: persist FreeBSD recovery temp cleanup: directory sync callback is unavailable"))
		} else if syncErr := syncDirectory(dir); syncErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: persist FreeBSD recovery temp cleanup: %w", syncErr))
		}
	}
	return retErr
}

func freeBSDRecoveryTempNameMatches(name string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if prefix != "" && strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".tmp") {
			return true
		}
	}
	return false
}

func verifyFreeBSDRecoveryTempDirectory(info os.FileInfo) error {
	if info == nil || !info.IsDir() {
		return fmt.Errorf("govba: FreeBSD recovery directory identity is unavailable")
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != uint32(os.Geteuid()) || info.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("govba: FreeBSD recovery directory must be owned by the effective user and not group/world-writable")
	}
	return nil
}

func statFreeBSDRecoveryTempAt(dir *os.File, name string) (os.FileInfo, error) {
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
		return nil, fmt.Errorf("govba: FreeBSD recovery temp is not a regular file")
	}
	return info, nil
}

func removeFreeBSDRecoveryTempAtDirectory(dir *os.File, name string, expected os.FileInfo, beforeQuarantine func() error) error {
	return removeFreeBSDRecoveryTempAtDirectoryWithRename(dir, name, expected, beforeQuarantine, renameFreeBSDWALLeaseEntryNoReplace)
}

func removeFreeBSDRecoveryTempAtDirectoryWithRename(
	dir *os.File,
	name string,
	expected os.FileInfo,
	beforeQuarantine func() error,
	renameEntry func(int, string, string) error,
) error {
	if dir == nil || expected == nil || !expected.Mode().IsRegular() || renameEntry == nil {
		return fmt.Errorf("govba: FreeBSD recovery temp identity or exclusive rename primitive is unavailable")
	}
	directoryInfo, err := dir.Stat()
	if err != nil {
		return errors.Join(fmt.Errorf("govba: inspect pinned FreeBSD recovery directory"), err)
	}
	if err := verifyFreeBSDRecoveryTempDirectory(directoryInfo); err != nil {
		return err
	}
	current, err := statFreeBSDRecoveryTempAt(dir, name)
	if err != nil {
		return err
	}
	if !os.SameFile(expected, current) {
		return fmt.Errorf("govba: FreeBSD recovery temp identity changed before quarantine")
	}
	if beforeQuarantine != nil {
		if err := beforeQuarantine(); err != nil {
			return fmt.Errorf("govba: prepare FreeBSD recovery temp quarantine: %w", err)
		}
	}
	dirFD := int(dir.Fd())
	for attempt := 0; attempt < 8; attempt++ {
		token := make([]byte, 16)
		if _, err := rand.Read(token); err != nil {
			return fmt.Errorf("govba: generate FreeBSD recovery temp quarantine name: %w", err)
		}
		quarantine := ".govba-recovery-temp-remove-" + hex.EncodeToString(token)
		if err := renameEntry(dirFD, name, quarantine); err != nil {
			if errors.Is(err, syscall.EEXIST) {
				continue
			}
			return fmt.Errorf("govba: atomically quarantine FreeBSD recovery temp: %w", err)
		}
		restore := func(cause error) error {
			restoreErr := renameEntry(dirFD, quarantine, name)
			if restoreErr != nil {
				return errors.Join(cause, fmt.Errorf("govba: restore quarantined FreeBSD recovery temp without replacement: %w", restoreErr))
			}
			return cause
		}
		quarantined, err := statFreeBSDRecoveryTempAt(dir, quarantine)
		if err != nil {
			return restore(fmt.Errorf("govba: inspect quarantined FreeBSD recovery temp: %w", err))
		}
		if !os.SameFile(expected, quarantined) {
			return restore(fmt.Errorf("govba: FreeBSD recovery temp identity changed during quarantine"))
		}
		if err := unix.Unlinkat(dirFD, quarantine, 0); err != nil {
			return restore(fmt.Errorf("govba: unlink quarantined FreeBSD recovery temp: %w", err))
		}
		return nil
	}
	return fmt.Errorf("govba: could not allocate an exclusive FreeBSD recovery temp quarantine name")
}

