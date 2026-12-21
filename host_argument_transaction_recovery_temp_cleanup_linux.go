//go:build linux

package govba

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// cleanupRecoveryTempEntryAtRootWithHooks removes only the exact regular-file
// identity inspected by the caller. The shared quarantine helper binds the
// eventual name mutation to that identity and restores on replacement.
func cleanupRecoveryTempEntryAtRootWithHooks(
	root string,
	directoryInfo os.FileInfo,
	name string,
	expected os.FileInfo,
	beforeQuarantine func(string) error,
	afterQuarantine func(string, string) error,
) error {
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return err
	}
	return removeHostArgumentTransactionWALLeaseMarkerWithHooks(
		filepath.Join(root, name), directoryInfo, expected, beforeQuarantine, afterQuarantine,
	)
}

func cleanupRecoveryTempsAtRoot(root string, expected os.FileInfo, prefixes []string) error {
	return cleanupRecoveryTempsAtRootWithEnumerationHook(root, expected, prefixes, nil)
}

func cleanupRecoveryTempsAtRootWithEnumerationHook(root string, expected os.FileInfo, prefixes []string, afterEnumeration func() error) error {
	return cleanupRecoveryTempsAtRootWithSyncHook(root, expected, prefixes, func(dir *os.File) error { return dir.Sync() }, afterEnumeration)
}

// The sync callback is invocation-scoped so directory durability failures can
// be tested deterministically without process-wide hooks.
func cleanupRecoveryTempsAtRootWithSyncHook(root string, expected os.FileInfo, prefixes []string, syncDirectory func(*os.File) error, afterEnumeration func() error) (retErr error) {
	dir, err := openVerifiedRecoveryRoot(root, expected)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery directory after temp cleanup: %w", closeErr))
		}
	}()

	directoryInfo, err := dir.Stat()
	if err != nil {
		return fmt.Errorf("govba: stat pinned recovery directory for temp cleanup: %w", err)
	}
	names, err := dir.Readdirnames(-1)
	if err != nil {
		return fmt.Errorf("govba: list recovery directory through root fd: %w", err)
	}
	// Capture each candidate's identity through the pinned directory before
	// allowing concurrent activity after enumeration to replace its name.
	enumeratedInfo := make(map[string]os.FileInfo)
	enumerationErrors := make(map[string]error)
	cleanupAttempted := false
	for _, name := range names {
		matched := false
		for _, prefix := range prefixes {
			if prefix != "" && strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".tmp") {
				matched = true
				break
			}
		}
		if !matched || validateHostArgumentTransactionStoreEntryName(name) != nil {
			continue
		}
		fd, openErr := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if openErr != nil {
			enumerationErrors[name] = openErr
			continue
		}
		file := os.NewFile(uintptr(fd), name)
		info, statErr := file.Stat()
		closeErr := file.Close()
		if statErr != nil {
			enumerationErrors[name] = statErr
		} else if closeErr != nil {
			enumerationErrors[name] = closeErr
		} else {
			enumeratedInfo[name] = info
		}
	}
	if afterEnumeration != nil {
		if err := afterEnumeration(); err != nil {
			return fmt.Errorf("govba: after recovery temp enumeration: %w", err)
		}
	}
	for _, name := range names {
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
		if enumErr := enumerationErrors[name]; enumErr != nil {
			if errors.Is(enumErr, os.ErrNotExist) {
				continue
			}
			retErr = errors.Join(retErr, fmt.Errorf("govba: inspect enumerated recovery temp %s: %w", name, enumErr))
			continue
		}
		enumInfo := enumeratedInfo[name]
		if enumInfo == nil {
			continue
		}
		if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: reject unsafe recovery temp name: %w", err))
			continue
		}

		fd, openErr := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if openErr != nil {
			if errors.Is(openErr, syscall.ENOENT) {
				continue
			}
			retErr = errors.Join(retErr, fmt.Errorf("govba: inspect orphan recovery temp %s: %w", name, openErr))
			continue
		}
		file := os.NewFile(uintptr(fd), name)
		info, statErr := file.Stat()
		closeErr := file.Close()
		if statErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: stat orphan recovery temp %s: %w", name, statErr))
		}
		if closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close orphan recovery temp %s: %w", name, closeErr))
		}
		if statErr != nil || closeErr != nil {
			continue
		}
		if !info.Mode().IsRegular() {
			retErr = errors.Join(retErr, fmt.Errorf("govba: refusing to remove non-regular recovery temp %s", name))
			continue
		}
		if !enumInfo.Mode().IsRegular() || !os.SameFile(enumInfo, info) {
			retErr = errors.Join(retErr, fmt.Errorf("govba: recovery temp %s changed after directory enumeration", name))
			continue
		}
		cleanupAttempted = true
		if err := cleanupRecoveryTempEntryAtRootWithHooks(root, directoryInfo, name, enumInfo, nil, nil); err != nil && !errors.Is(err, os.ErrNotExist) {
			retErr = errors.Join(retErr, fmt.Errorf("govba: remove orphan recovery temp %s: %w", name, err))
		}
	}
	// Sync after any cleanup attempt (including quarantine/restore failures),
	// and on a clean empty pass so a retry can persist an earlier failed sync.
	if cleanupAttempted || retErr == nil {
		if syncDirectory == nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: persist recovery temp cleanup: directory sync callback is unavailable"))
		} else if syncErr := syncDirectory(dir); syncErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: persist recovery temp cleanup: %w", syncErr))
		}
	}
	return retErr
}
