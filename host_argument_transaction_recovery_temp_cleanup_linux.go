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

func cleanupRecoveryTempsAtRoot(root string, expected os.FileInfo, prefixes []string) (retErr error) {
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
		if err := cleanupRecoveryTempEntryAtRootWithHooks(root, directoryInfo, name, info, nil, nil); err != nil && !errors.Is(err, os.ErrNotExist) {
			retErr = errors.Join(retErr, fmt.Errorf("govba: remove orphan recovery temp %s: %w", name, err))
		}
	}
	return retErr
}
