//go:build openbsd || netbsd || dragonfly || aix || solaris

package govba

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"golang.org/x/sys/unix"
)

// cleanupStaleWALSnapshotTempsAtDirectory uses the retained directory
// descriptor for enumeration, open, and unlink. Unlike pathname cleanup this
// cannot be redirected by replacing the parent directory path. These targets
// do not have a verified no-replace quarantine primitive, so a final-component
// replacement window remains between identity verification and unlinkat.
func cleanupStaleWALSnapshotTempsAtDirectory(directory *os.File, walPath string, walFile *os.File) error {
	return cleanupStaleWALSnapshotTempsAtDirectoryWithEnumerationHook(directory, walPath, walFile, nil)
}

// The hook is invocation-scoped to make the enumerate/replace boundary
// deterministic in platform regression tests.
func cleanupStaleWALSnapshotTempsAtDirectoryWithEnumerationHook(directory *os.File, walPath string, walFile *os.File, afterEnumeration func() error) error {
	return cleanupStaleWALSnapshotTempsAtDirectoryWithHooks(directory, walPath, walFile, func(directory *os.File) error {
		return directory.Sync()
	}, afterEnumeration)
}

// The sync callback is invocation-scoped so durability failures and empty-pass
// retries can be tested without process-global hooks.
func cleanupStaleWALSnapshotTempsAtDirectoryWithHooks(directory *os.File, walPath string, walFile *os.File, syncDirectory func(*os.File) error, afterEnumeration func() error) error {
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		return err
	}
	// Open "." relative to the pinned descriptor for an independent directory
	// stream. This avoids relying on lseek support for directory descriptors
	// and prevents a prior ReadDir call from hiding entries on later passes.
	scanFD, err := unix.Openat(int(directory.Fd()), ".", unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("govba: open pinned WAL directory for snapshot-temp enumeration: %w", err)
	}
	scanDirectory := os.NewFile(uintptr(scanFD), "WAL directory scan")
	pinnedInfo, statErr := directory.Stat()
	scanInfo, scanStatErr := scanDirectory.Stat()
	entries, readErr := scanDirectory.ReadDir(-1)
	closeErr := scanDirectory.Close()
	if statErr != nil || scanStatErr != nil || readErr != nil || closeErr != nil ||
		pinnedInfo == nil || scanInfo == nil || !os.SameFile(pinnedInfo, scanInfo) {
		return errors.Join(
			fmt.Errorf("govba: enumerate stale WAL snapshot temps in pinned directory"),
			statErr, scanStatErr, readErr, closeErr,
			func() error {
				if pinnedInfo == nil || scanInfo == nil || !os.SameFile(pinnedInfo, scanInfo) {
					return fmt.Errorf("govba: directory scan descriptor identity changed")
				}
				return nil
			}(),
		)
	}
	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	infos := make(map[string]os.FileInfo)
	infoErrors := make(map[string]error)
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		// DirEntry.Info resolves through the File name supplied to
		// os.NewFile. That name is intentionally not a pathname for this
		// descriptor, so use openat relative to the pinned directory instead.
		// O_NOFOLLOW prevents symlink traversal and O_NONBLOCK prevents a
		// raced FIFO from hanging cleanup.
		fd, openErr := unix.Openat(int(directory.Fd()), name, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
		if openErr != nil {
			if !errors.Is(openErr, unix.ENOENT) {
				infoErrors[name] = openErr
			}
			continue
		}
		candidate := os.NewFile(uintptr(fd), name)
		info, infoErr := candidate.Stat()
		closeCandidateErr := candidate.Close()
		if infoErr != nil || closeCandidateErr != nil {
			infoErrors[name] = errors.Join(infoErr, closeCandidateErr)
			continue
		}
		infos[name] = info
	}
	if afterEnumeration != nil {
		if err := afterEnumeration(); err != nil {
			return fmt.Errorf("govba: after WAL snapshot-temp enumeration: %w", err)
		}
	}
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		return err
	}

	mutated := false
	var cleanupErr error
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		if infoErr := infoErrors[name]; infoErr != nil {
			if !errors.Is(infoErr, os.ErrNotExist) {
				cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: inspect enumerated stale WAL snapshot temp %s: %w", name, infoErr))
			}
			continue
		}
		expected := infos[name]
		if expected == nil {
			continue
		}
		if !expected.Mode().IsRegular() {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: stale WAL snapshot temp %s is not a regular file", name))
			continue
		}
		fd, openErr := unix.Openat(int(directory.Fd()), name, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
		if openErr != nil {
			if errors.Is(openErr, unix.ENOENT) {
				continue
			}
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: open stale WAL snapshot temp %s relative to pinned directory: %w", name, openErr))
			continue
		}
		file := os.NewFile(uintptr(fd), name)
		current, statErr := file.Stat()
		linkErr := error(nil)
		if statErr == nil && current != nil && current.Mode().IsRegular() && os.SameFile(expected, current) {
			linkErr = verifyHostArgumentTransactionWALSingleLink(file)
		}
		closeErr := file.Close()
		if statErr != nil || closeErr != nil || current == nil || !current.Mode().IsRegular() || !os.SameFile(expected, current) || linkErr != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: stale WAL snapshot temp %s changed or is unsafe; refusing unlink", name), statErr, linkErr, closeErr)
			continue
		}
		// This remains a check-to-unlink race on platforms without an atomic
		// identity-conditional unlink or no-replace quarantine operation.
		if unlinkErr := unix.Unlinkat(int(directory.Fd()), name, 0); unlinkErr != nil {
			if !errors.Is(unlinkErr, unix.ENOENT) {
				cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: unlink stale WAL snapshot temp %s relative to pinned directory: %w", name, unlinkErr))
			}
			continue
		}
		mutated = true
	}
	if (mutated || cleanupErr == nil) && runtime.GOOS != "aix" {
		// AIX fsync requires a descriptor opened for writing and is documented
		// for regular files; this pinned directory descriptor is read-only.
		// fsync_range does not require write access, but AIX documents EINVAL
		// when the target is not a regular file. Do not turn
		// every successful AIX cleanup into EBADF/EINVAL; directory-entry
		// crash durability remains a documented AIX limitation.
		if err := syncDirectory(directory); err != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: persist stale WAL snapshot-temp cleanup: %w", err))
		}
	}
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		cleanupErr = errors.Join(cleanupErr, err)
	}
	return cleanupErr
}
