//go:build freebsd || openbsd || netbsd || dragonfly

package govba

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

func verifyBSDWALWriterLeaseDirectory(info os.FileInfo) error {
	if info == nil || !info.IsDir() {
		return fmt.Errorf("govba: WAL writer lease directory identity is unavailable")
	}
	directoryStat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || directoryStat.Uid != uint32(os.Geteuid()) || info.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("govba: WAL writer lease directory must be owned by the effective user and not group/world-writable")
	}
	return nil
}

// BSD targets have descriptor-relative marker operations. FreeBSD 15.1 and newer
// use renameat2(AT_RENAME_NOREPLACE) to quarantine the marker before unlink; older
// FreeBSD and the other BSD targets retain descriptor-relative unlink with its
// documented final-component race limitation.
func createHostArgumentTransactionWALWriterLeaseMarker(path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if expectedDirectory == nil || !expectedDirectory.IsDir() {
		return nil, fmt.Errorf("govba: WAL writer lease directory identity is unavailable")
	}
	if err := verifyHostArgumentTransactionWALWriterLeaseDirectoryPath(path, expectedDirectory); err != nil {
		return nil, err
	}
	directory, err := os.Open(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	pinned, err := directory.Stat()
	if err != nil || !pinned.IsDir() || !os.SameFile(expectedDirectory, pinned) {
		return nil, errors.Join(fmt.Errorf("govba: WAL writer lease directory changed before marker creation"), err, directory.Close())
	}
	marker, createErr := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, path, pinned, mode)
	closeErr := directory.Close()
	if createErr != nil {
		return nil, errors.Join(createErr, closeErr)
	}
	if closeErr != nil {
		return nil, errors.Join(fmt.Errorf("govba: close pinned WAL writer lease directory after marker creation"), closeErr, marker.Close())
	}
	return marker, nil
}

func createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory *os.File, path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if directory == nil || expectedDirectory == nil || !expectedDirectory.IsDir() {
		return nil, fmt.Errorf("govba: pinned WAL writer lease directory identity is unavailable")
	}
	pinned, err := directory.Stat()
	if err != nil || !pinned.IsDir() || !os.SameFile(pinned, expectedDirectory) {
		return nil, errors.Join(fmt.Errorf("govba: pinned WAL writer lease directory identity changed"), err)
	}
	if err := verifyBSDWALWriterLeaseDirectory(pinned); err != nil {
		return nil, err
	}
	fd, err := unix.Openat(int(directory.Fd()), filepath.Base(path), unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, uint32(mode.Perm()))
	if err != nil {
		return nil, fmt.Errorf("govba: create WAL writer lease marker relative to pinned directory: %w", err)
	}
	return os.NewFile(uintptr(fd), path), nil
}

func removeHostArgumentTransactionWALLeaseMarker(path string, directoryInfo, markerInfo os.FileInfo) error {
	if directoryInfo == nil || markerInfo == nil {
		return fmt.Errorf("govba: WAL writer lease marker identity is unavailable")
	}
	directory, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer directory.Close()
	return removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, path, directoryInfo, markerInfo)
}

func removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory *os.File, path string, directoryInfo, markerInfo os.FileInfo) error {
	return removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(directory, path, directoryInfo, markerInfo, nil)
}

func removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHookBSD(directory *os.File, path string, directoryInfo, markerInfo os.FileInfo, beforeQuarantine func() error) error {
	if directory == nil || directoryInfo == nil || markerInfo == nil || !markerInfo.Mode().IsRegular() {
		return fmt.Errorf("govba: WAL writer lease marker identity is unavailable")
	}
	pinned, err := directory.Stat()
	if err != nil || !pinned.IsDir() || !os.SameFile(pinned, directoryInfo) {
		return errors.Join(fmt.Errorf("govba: pinned WAL writer lease directory identity changed"), err)
	}
	if err := verifyBSDWALWriterLeaseDirectory(pinned); err != nil {
		return err
	}
	name := filepath.Base(path)
	fd, err := unix.Openat(int(directory.Fd()), name, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("govba: open WAL writer lease marker relative to pinned directory: %w", err)
	}
	marker := os.NewFile(uintptr(fd), path)
	openedInfo, statErr := marker.Stat()
	singleLinkErr := error(nil)
	if statErr == nil && openedInfo.Mode().IsRegular() && os.SameFile(markerInfo, openedInfo) {
		singleLinkErr = verifyHostArgumentTransactionWALSingleLink(marker)
	}
	closeErr := marker.Close()
	if statErr != nil || closeErr != nil || openedInfo == nil || !openedInfo.Mode().IsRegular() || !os.SameFile(markerInfo, openedInfo) || singleLinkErr != nil {
		return errors.Join(fmt.Errorf("govba: WAL writer lease marker changed or is unsafe; refusing removal"), statErr, singleLinkErr, closeErr)
	}

	if runtime.GOOS == "freebsd" {
		osrel, versionErr := unix.SysctlUint32("kern.osreldate")
		if versionErr != nil {
			return fmt.Errorf("govba: determine FreeBSD release for atomic WAL marker removal: %w", versionErr)
		}
		if freeBSDSupportsWALLeaseRenameat2(osrel) {
			return removeFreeBSDWALWriterLeaseMarkerAtDirectory(directory, name, path, markerInfo, beforeQuarantine)
		}
	}
	if beforeQuarantine != nil {
		return fmt.Errorf("govba: exclusive WAL marker quarantine hook is unavailable on this BSD release")
	}
	// FreeBSD before 15.1 and the other BSDs do not provide the verified
	// no-replace rename primitive used below. Keep their descriptor-relative
	// unlink behavior, with its documented final-component race limitation.
	if err := unix.Unlinkat(int(directory.Fd()), name, 0); err != nil {
		return fmt.Errorf("govba: unlink WAL writer lease marker relative to pinned directory: %w", err)
	}
	return nil
}

// FreeBSD 16.0 added AT_RENAME_EXCHANGE, while the stable/15 branch has
// renameat2(AT_RENAME_NOREPLACE) from FreeBSD 15.1. The version gate prevents
// invoking an unimplemented syscall on older kernels. Never substitute ordinary
// Renameat: it may replace a concurrently-created quarantine entry.
func freeBSDSupportsWALLeaseRenameat2(osrel uint32) bool {
	return osrel >= 1501000
}
func renameFreeBSDWALLeaseEntryNoReplace(dirFD int, oldName, newName string) error {
	oldPath, err := syscall.BytePtrFromString(oldName)
	if err != nil {
		return err
	}
	newPath, err := syscall.BytePtrFromString(newName)
	if err != nil {
		return err
	}
	_, _, errno := syscall.Syscall6(602,
		uintptr(dirFD), uintptr(unsafe.Pointer(oldPath)),
		uintptr(dirFD), uintptr(unsafe.Pointer(newPath)),
		uintptr(1), 0,
	)
	runtime.KeepAlive(oldPath)
	runtime.KeepAlive(newPath)
	if errno != 0 {
		return errno
	}
	return nil
}

func removeFreeBSDWALWriterLeaseMarkerAtDirectory(directory *os.File, name, path string, markerInfo os.FileInfo, beforeQuarantine func() error) error {
	return removeFreeBSDWALWriterLeaseMarkerAtDirectoryWithRename(directory, name, path, markerInfo, beforeQuarantine, renameFreeBSDWALLeaseEntryNoReplace)
}

// Keep the rename primitive invocation-scoped so unsupported-filesystem errors
// can be tested without weakening the production no-replace requirement.
func removeFreeBSDWALWriterLeaseMarkerAtDirectoryWithRename(directory *os.File, name, path string, markerInfo os.FileInfo, beforeQuarantine func() error, renameEntry func(int, string, string) error) error {
	if renameEntry == nil {
		return fmt.Errorf("govba: exclusive FreeBSD WAL marker rename primitive is unavailable")
	}
	if beforeQuarantine != nil {
		if err := beforeQuarantine(); err != nil {
			return fmt.Errorf("govba: prepare FreeBSD WAL writer lease marker quarantine: %w", err)
		}
	}
	dirFD := int(directory.Fd())
	for attempt := 0; attempt < 8; attempt++ {
		token := make([]byte, 16)
		if _, err := rand.Read(token); err != nil {
			return fmt.Errorf("govba: generate FreeBSD WAL writer lease quarantine name: %w", err)
		}
		quarantine := ".govba-wal-lease-remove-" + hex.EncodeToString(token)
		if err := renameEntry(dirFD, name, quarantine); err != nil {
			if errors.Is(err, syscall.EEXIST) {
				continue
			}
			return fmt.Errorf("govba: atomically quarantine FreeBSD WAL writer lease marker: %w", err)
		}
		restore := func(cause error) error {
			restoreErr := renameEntry(dirFD, quarantine, name)
			if restoreErr != nil {
				return errors.Join(cause, fmt.Errorf("govba: restore quarantined FreeBSD WAL writer lease marker without replacement: %w", restoreErr))
			}
			return cause
		}
		fd, err := unix.Openat(dirFD, quarantine, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
		if err != nil {
			return restore(fmt.Errorf("govba: inspect quarantined FreeBSD WAL writer lease marker: %w", err))
		}
		quarantined := os.NewFile(uintptr(fd), quarantine)
		quarantineInfo, statErr := quarantined.Stat()
		linkErr := error(nil)
		if statErr == nil && quarantineInfo != nil && quarantineInfo.Mode().IsRegular() && os.SameFile(markerInfo, quarantineInfo) {
			linkErr = verifyHostArgumentTransactionWALSingleLink(quarantined)
		}
		closeErr := quarantined.Close()
		if statErr != nil || closeErr != nil || quarantineInfo == nil || !quarantineInfo.Mode().IsRegular() || !os.SameFile(markerInfo, quarantineInfo) || linkErr != nil {
			return restore(errors.Join(fmt.Errorf("govba: FreeBSD WAL writer lease marker changed during atomic quarantine; refusing removal"), statErr, linkErr, closeErr))
		}
		if err := unix.Unlinkat(dirFD, quarantine, 0); err != nil {
			return restore(fmt.Errorf("govba: unlink quarantined FreeBSD WAL writer lease marker: %w", err))
		}
		return nil
	}
	return fmt.Errorf("govba: could not allocate an exclusive FreeBSD WAL writer lease quarantine name")
}

// Keep one grouped platform-test seam: FreeBSD 15.1+ exercises its exclusive
// quarantine path; other BSD releases reject the Darwin/FreeBSD-only hook.
func removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(directory *os.File, path string, directoryInfo, markerInfo os.FileInfo, beforeQuarantine func() error) error {
	return removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHookBSD(directory, path, directoryInfo, markerInfo, beforeQuarantine)
}
