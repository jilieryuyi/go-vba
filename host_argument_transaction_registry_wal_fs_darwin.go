//go:build darwin

package govba

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// createHostArgumentTransactionWALWriterLeaseMarker creates the marker
// relative to a verified directory handle, preventing a parent-path swap
// between directory identity validation and exclusive marker creation.
func createHostArgumentTransactionWALWriterLeaseMarker(path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if expectedDirectory == nil || !expectedDirectory.IsDir() {
		return nil, fmt.Errorf("govba: WAL writer lease directory identity is unavailable")
	}
	if err := verifyHostArgumentTransactionWALWriterLeaseDirectoryPath(path, expectedDirectory); err != nil {
		return nil, err
	}
	dirPath := filepath.Dir(path)
	dirFD, err := unix.Open(dirPath, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, fmt.Errorf("govba: open pinned WAL writer lease directory: %w", err)
	}
	directory := os.NewFile(uintptr(dirFD), dirPath)
	info, err := directory.Stat()
	if err != nil {
		return nil, errors.Join(err, directory.Close())
	}
	if !info.IsDir() || !os.SameFile(expectedDirectory, info) {
		return nil, errors.Join(fmt.Errorf("govba: WAL writer lease directory identity changed"), directory.Close())
	}
	marker, createErr := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, path, info, mode)
	closeErr := directory.Close()
	if createErr != nil {
		return nil, errors.Join(createErr, closeErr)
	}
	if closeErr != nil {
		return nil, errors.Join(fmt.Errorf("govba: close pinned WAL writer lease directory after marker creation: %w", closeErr), marker.Close())
	}
	return marker, nil
}

// createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory performs
// exclusive creation relative to the already-pinned directory descriptor.
func createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory *os.File, path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if directory == nil || expectedDirectory == nil || !expectedDirectory.IsDir() {
		return nil, fmt.Errorf("govba: pinned WAL writer lease directory identity is unavailable")
	}
	info, err := directory.Stat()
	if err != nil {
		return nil, fmt.Errorf("govba: inspect pinned WAL writer lease directory: %w", err)
	}
	if !info.IsDir() || !os.SameFile(info, expectedDirectory) {
		return nil, fmt.Errorf("govba: pinned WAL writer lease directory identity changed")
	}
	name := filepath.Base(path)
	fd, err := unix.Openat(int(directory.Fd()), name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, uint32(mode.Perm()))
	if err != nil {
		return nil, fmt.Errorf("govba: create WAL writer lease marker relative to pinned directory: %w", err)
	}
	return os.NewFile(uintptr(fd), path), nil
}


// removeHostArgumentTransactionWALLeaseMarkerAtDirectory quarantines the
// stable marker name with an exclusive rename, then verifies the moved inode
// before unlinking it. A replacement at the original name is therefore not
// mistaken for the verified marker. The random quarantine name remains inside
// the trusted, owner-only directory because Darwin Unlinkat has no
// inode-conditional form for the final unlink.
func removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory *os.File, path string, directoryInfo, markerInfo os.FileInfo) error {
	return removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(directory, path, directoryInfo, markerInfo, nil)
}

// The callback is scoped to one removal attempt and permits deterministic
// testing of a final-name replacement after identity validation but before
// the atomic quarantine rename.
func removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(
	directory *os.File, path string, directoryInfo, markerInfo os.FileInfo,
	beforeQuarantine func() error,
) error {
	if directory == nil || directoryInfo == nil || markerInfo == nil || !markerInfo.Mode().IsRegular() {
		return fmt.Errorf("govba: WAL writer lease marker identity is unavailable")
	}
	pinnedInfo, err := directory.Stat()
	if err != nil || !pinnedInfo.IsDir() || !os.SameFile(pinnedInfo, directoryInfo) {
		return fmt.Errorf("govba: pinned WAL writer lease directory identity changed")
	}
	directoryStat, ok := pinnedInfo.Sys().(*unix.Stat_t)
	if !ok || directoryStat.Uid != uint32(os.Geteuid()) || pinnedInfo.Mode().Perm()&0022 != 0 {
		// This checks ownership and traditional mode bits only. macOS ACL
		// entries are not inspected here and may grant additional principals
		// access; callers must keep the WAL directory within their trusted
		// filesystem boundary rather than treating this as an ACL audit.
		return fmt.Errorf("govba: WAL writer lease directory must be owned by the effective user and not group/world-writable")
	}
	name := filepath.Base(path)
	fd, err := unix.Openat(int(directory.Fd()), name, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("govba: open WAL writer lease marker relative to pinned directory: %w", err)
	}
	marker := os.NewFile(uintptr(fd), name)
	openedInfo, statErr := marker.Stat()
	closeErr := marker.Close()
	if statErr != nil || closeErr != nil {
		return errors.Join(fmt.Errorf("govba: inspect WAL writer lease marker before removal"), statErr, closeErr)
	}
	if !openedInfo.Mode().IsRegular() || !os.SameFile(markerInfo, openedInfo) {
		return fmt.Errorf("govba: WAL writer lease marker changed; refusing removal")
	}
	markerStat, ok := openedInfo.Sys().(*unix.Stat_t)
	if !ok || markerStat.Nlink != 1 {
		return fmt.Errorf("govba: WAL writer lease marker must have exactly one hard link; refusing removal")
	}
	if beforeQuarantine != nil {
		if err := beforeQuarantine(); err != nil {
			return fmt.Errorf("govba: prepare WAL writer lease marker removal: %w", err)
		}
	}
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return fmt.Errorf("govba: generate WAL writer lease quarantine name: %w", err)
	}
	quarantine := ".govba-wal-lease-remove-" + hex.EncodeToString(token)
	dirFD := int(directory.Fd())
	if err := unix.RenameatxNp(dirFD, name, dirFD, quarantine, unix.RENAME_EXCL); err != nil {
		return fmt.Errorf("govba: quarantine WAL writer lease marker relative to pinned directory: %w", err)
	}
	restore := func(cause error) error {
		restoreErr := unix.RenameatxNp(dirFD, quarantine, dirFD, name, unix.RENAME_EXCL)
		if restoreErr != nil {
			return errors.Join(cause, fmt.Errorf("govba: restore quarantined WAL writer lease marker without replacement: %w", restoreErr))
		}
		return cause
	}
	fd, err = unix.Openat(dirFD, quarantine, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return restore(fmt.Errorf("govba: inspect quarantined WAL writer lease marker: %w", err))
	}
	quarantined := os.NewFile(uintptr(fd), quarantine)
	quarantineInfo, statErr := quarantined.Stat()
	quarantineStat, quarantineStatOK := func() (*unix.Stat_t, bool) {
		if statErr != nil || quarantineInfo == nil {
			return nil, false
		}
		value, ok := quarantineInfo.Sys().(*unix.Stat_t)
		return value, ok
	}()
	closeErr = quarantined.Close()
	if statErr != nil || closeErr != nil || !quarantineInfo.Mode().IsRegular() ||
		!os.SameFile(markerInfo, quarantineInfo) || !quarantineStatOK || quarantineStat.Nlink != 1 {
		return restore(errors.Join(fmt.Errorf("govba: WAL writer lease marker changed during quarantine; refusing removal"), statErr, closeErr))
	}
	if err := unix.Unlinkat(dirFD, quarantine, 0); err != nil {
		return restore(fmt.Errorf("govba: unlink quarantined WAL writer lease marker: %w", err))
	}
	return nil
}

// cleanupStaleWALSnapshotTempsAtDirectory performs Darwin snapshot-temp
// cleanup relative to the pinned directory. Entries are atomically moved to
// an exclusive quarantine name and revalidated before unlink.
func cleanupStaleWALSnapshotTempsAtDirectory(directory *os.File, walPath string, walFile *os.File) error {
	return cleanupStaleWALSnapshotTempsAtDirectoryWithHooksDarwin(directory, walPath, walFile, nil, nil)
}

func cleanupStaleWALSnapshotTempsAtDirectoryWithHooksDarwin(directory *os.File, walPath string, walFile *os.File, afterEnumeration func() error, afterQuarantine func(string) error) error {
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		return err
	}
	entries, err := directory.ReadDir(-1)
	if err != nil {
		return fmt.Errorf("govba: enumerate stale Darwin WAL snapshot temps: %w", err)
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
			return fmt.Errorf("govba: after Darwin WAL snapshot-temp enumeration: %w", err)
		}
	}
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		return err
	}
	directoryInfo, err := directory.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect pinned Darwin WAL directory: %w", err)
	}
	directoryStat, ok := directoryInfo.Sys().(*unix.Stat_t)
	if !ok || directoryStat.Uid != uint32(os.Geteuid()) || directoryInfo.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("govba: Darwin WAL directory must be owned by the effective user and not group/world-writable")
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
				cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: inspect enumerated Darwin WAL temp %s: %w", name, infoErr))
			}
			continue
		}
		expected := infos[name]
		if expected == nil {
			continue
		}
		mutated = true
		_, removeErr := quarantineAndRemoveDarwinWALSnapshotTemp(int(directory.Fd()), name, prefix, expected, func(quarantine string) error {
			if afterQuarantine != nil {
				if err := afterQuarantine(quarantine); err != nil {
					return err
				}
			}
			return verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil)
		})
		if removeErr != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: remove stale Darwin WAL snapshot temp %s: %w", name, removeErr))
		}
	}
	if mutated || cleanupErr == nil {
		if err := directory.Sync(); err != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: persist Darwin WAL snapshot-temp cleanup: %w", err))
		}
	}
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		cleanupErr = errors.Join(cleanupErr, err)
	}
	return cleanupErr
}

func quarantineAndRemoveDarwinWALSnapshotTemp(dirFD int, name, prefix string, expected os.FileInfo, afterQuarantine func(string) error) (bool, error) {
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return false, fmt.Errorf("generate Darwin WAL snapshot quarantine name: %w", err)
	}
	quarantine := prefix + hex.EncodeToString(token) + ".tmp"
	if err := unix.RenameatxNp(dirFD, name, dirFD, quarantine, unix.RENAME_EXCL); err != nil {
		if errors.Is(err, unix.ENOENT) {
			return false, nil
		}
		return false, fmt.Errorf("atomically quarantine Darwin WAL snapshot temp: %w", err)
	}
	restore := func(cause error) (bool, error) {
		restoreErr := unix.RenameatxNp(dirFD, quarantine, dirFD, name, unix.RENAME_EXCL)
		if restoreErr != nil {
			return false, errors.Join(cause, fmt.Errorf("restore quarantined Darwin WAL temp without replacement: %w", restoreErr))
		}
		return false, cause
	}
	if afterQuarantine != nil {
		if err := afterQuarantine(quarantine); err != nil {
			return restore(fmt.Errorf("after Darwin WAL temp quarantine: %w", err))
		}
	}
	fd, err := unix.Openat(dirFD, quarantine, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return restore(fmt.Errorf("open quarantined Darwin WAL temp: %w", err))
	}
	file := os.NewFile(uintptr(fd), quarantine)
	info, statErr := file.Stat()
	var linkErr error
	if statErr == nil && info != nil && info.Mode().IsRegular() && os.SameFile(expected, info) {
		stat, ok := info.Sys().(*unix.Stat_t)
		if !ok || stat.Nlink != 1 {
			linkErr = fmt.Errorf("quarantined Darwin WAL temp must have exactly one hard link")
		}
	}
	closeErr := file.Close()
	if statErr != nil || closeErr != nil || info == nil || !info.Mode().IsRegular() || !os.SameFile(expected, info) || linkErr != nil {
		return restore(errors.Join(fmt.Errorf("refusing to remove replaced or aliased Darwin WAL temp"), statErr, linkErr, closeErr))
	}
	if err := unix.Unlinkat(dirFD, quarantine, 0); err != nil {
		return restore(fmt.Errorf("unlink quarantined Darwin WAL temp: %w", err))
	}
	return true, nil
}

