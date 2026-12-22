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

// cleanupStaleWALSnapshotTempsAtDirectory uses FreeBSD 15.1+'s
// renameat2(RENAME_NOREPLACE) to quarantine and verify each stale entry.
// Older kernels retain the documented pathname fallback.
func cleanupStaleWALSnapshotTempsAtDirectory(directory *os.File, walPath string, walFile *os.File) error {
	osrel, err := unix.SysctlUint32("kern.osreldate")
	if err != nil {
		return fmt.Errorf("govba: determine FreeBSD release for WAL snapshot cleanup: %w", err)
	}
	if !freeBSDSupportsWALLeaseRenameat2(osrel) {
		if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
			return err
		}
		cleanupErr := cleanupStaleWALSnapshotTemps(walPath + ".snapshot")
		verifyErr := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil)
		return errors.Join(cleanupErr, verifyErr)
	}
	return cleanupFreeBSDWALSnapshotTempsAtDirectoryWithHooks(directory, walPath, walFile, nil, nil)
}

func cleanupFreeBSDWALSnapshotTempsAtDirectoryWithHooks(directory *os.File, walPath string, walFile *os.File, afterEnumeration func() error, afterQuarantine func(string) error) error {
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		return err
	}
	entries, err := directory.ReadDir(-1)
	if err != nil {
		return fmt.Errorf("govba: enumerate FreeBSD WAL snapshot temps: %w", err)
	}
	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	infos := make(map[string]os.FileInfo)
	infoErrors := make(map[string]error)
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			infoErrors[name] = infoErr
			continue
		}
		infos[name] = info
	}
	if afterEnumeration != nil {
		if err := afterEnumeration(); err != nil {
			return fmt.Errorf("govba: after FreeBSD WAL snapshot-temp enumeration: %w", err)
		}
	}
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		return err
	}
	directoryInfo, err := directory.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect pinned FreeBSD WAL directory: %w", err)
	}
	if err := verifyBSDWALWriterLeaseDirectory(directoryInfo); err != nil {
		return err
	}
	var cleanupErr error
	mutated := false
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		if infoErr := infoErrors[name]; infoErr != nil {
			if !errors.Is(infoErr, os.ErrNotExist) {
				cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: inspect enumerated FreeBSD WAL temp %s: %w", name, infoErr))
			}
			continue
		}
		expected := infos[name]
		if expected == nil {
			continue
		}
		mutated = true
		_, removeErr := quarantineAndRemoveFreeBSDWALSnapshotTemp(int(directory.Fd()), name, prefix, expected, func(quarantine string) error {
			if afterQuarantine != nil {
				if err := afterQuarantine(quarantine); err != nil {
					return err
				}
			}
			return verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil)
		})
		if removeErr != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: remove stale FreeBSD WAL snapshot temp %s: %w", name, removeErr))
		}
	}
	if mutated || cleanupErr == nil {
		if err := directory.Sync(); err != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: persist FreeBSD WAL snapshot-temp cleanup: %w", err))
		}
	}
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		cleanupErr = errors.Join(cleanupErr, err)
	}
	return cleanupErr
}

func quarantineAndRemoveFreeBSDWALSnapshotTemp(dirFD int, name, prefix string, expected os.FileInfo, afterQuarantine func(string) error) (bool, error) {
	return quarantineAndRemoveFreeBSDWALSnapshotTempWithRename(dirFD, name, prefix, expected, afterQuarantine, renameFreeBSDWALLeaseEntryNoReplace)
}

func quarantineAndRemoveFreeBSDWALSnapshotTempWithRename(dirFD int, name, prefix string, expected os.FileInfo, afterQuarantine func(string) error, renameEntry func(int, string, string) error) (bool, error) {
	if renameEntry == nil {
		return false, fmt.Errorf("exclusive FreeBSD WAL snapshot quarantine primitive is unavailable")
	}
	for attempt := 0; attempt < 8; attempt++ {
		token := make([]byte, 16)
		if _, err := rand.Read(token); err != nil {
			return false, fmt.Errorf("generate FreeBSD WAL snapshot quarantine name: %w", err)
		}
		quarantine := prefix + hex.EncodeToString(token) + ".tmp"
		if err := renameEntry(dirFD, name, quarantine); err != nil {
			if errors.Is(err, syscall.EEXIST) {
				continue
			}
			if errors.Is(err, syscall.ENOENT) {
				return false, nil
			}
			return false, fmt.Errorf("atomically quarantine FreeBSD WAL snapshot temp: %w", err)
		}
		restore := func(cause error) (bool, error) {
			restoreErr := renameEntry(dirFD, quarantine, name)
			if restoreErr != nil {
				return false, errors.Join(cause, fmt.Errorf("restore quarantined FreeBSD WAL temp without replacement: %w", restoreErr))
			}
			return false, cause
		}
		if afterQuarantine != nil {
			if err := afterQuarantine(quarantine); err != nil {
				return restore(fmt.Errorf("after FreeBSD WAL temp quarantine: %w", err))
			}
		}
		fd, err := unix.Openat(dirFD, quarantine, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
		if err != nil {
			return restore(fmt.Errorf("open quarantined FreeBSD WAL temp: %w", err))
		}
		file := os.NewFile(uintptr(fd), quarantine)
		info, statErr := file.Stat()
		linkErr := error(nil)
		if statErr == nil && info != nil && info.Mode().IsRegular() && os.SameFile(expected, info) {
			linkErr = verifyHostArgumentTransactionWALSingleLink(file)
		}
		closeErr := file.Close()
		if statErr != nil || closeErr != nil || info == nil || !info.Mode().IsRegular() || !os.SameFile(expected, info) || linkErr != nil {
			return restore(errors.Join(fmt.Errorf("refusing to remove replaced or aliased FreeBSD WAL temp"), statErr, linkErr, closeErr))
		}
		if err := unix.Unlinkat(dirFD, quarantine, 0); err != nil {
			return restore(fmt.Errorf("unlink quarantined FreeBSD WAL temp: %w", err))
		}
		return true, nil
	}
	return false, fmt.Errorf("could not allocate an exclusive FreeBSD WAL snapshot quarantine name")
}
