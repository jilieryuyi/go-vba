//go:build linux

package govba

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

// createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory creates the marker
// relative to the directory handle retained by the lease for its entire lifetime.
func createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory *os.File, path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if directory == nil || expectedDirectory == nil || !expectedDirectory.IsDir() {
		return nil, fmt.Errorf("govba: pinned WAL writer lease directory identity is unavailable")
	}
	pinnedInfo, err := directory.Stat()
	if err != nil { return nil, fmt.Errorf("govba: inspect pinned WAL writer lease directory: %w", err) }
	if !pinnedInfo.IsDir() || !os.SameFile(expectedDirectory, pinnedInfo) {
		return nil, fmt.Errorf("govba: pinned WAL writer lease directory identity changed")
	}
	fd, err := syscall.Openat(int(directory.Fd()), filepath.Base(path), syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, uint32(mode.Perm()))
	if err != nil { return nil, err }
	return os.NewFile(uintptr(fd), path), nil
}

// createHostArgumentTransactionWALWriterLeaseMarker pins the parent and
// creates the marker relative to that directory, avoiding a pathname swap
// between parent verification and O_EXCL creation.
func createHostArgumentTransactionWALWriterLeaseMarker(path string, expectedDirectory os.FileInfo, mode os.FileMode) (*os.File, error) {
	if expectedDirectory == nil || !expectedDirectory.IsDir() {
		return nil, fmt.Errorf("govba: WAL writer lease directory identity is unavailable")
	}
	dirFD, err := syscall.Open(filepath.Dir(path), syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil { return nil, err }
	directory := os.NewFile(uintptr(dirFD), filepath.Dir(path))
	dirInfo, err := directory.Stat()
	if err != nil || !os.SameFile(expectedDirectory, dirInfo) {
		closeErr := directory.Close()
		if err != nil {
			return nil, errors.Join(fmt.Errorf("govba: inspect pinned WAL writer lease directory: %w", err), closeErr)
		}
		return nil, errors.Join(
			fmt.Errorf("govba: WAL writer lease directory changed before marker creation"),
			func() error { if closeErr != nil { return fmt.Errorf("govba: close pinned WAL writer lease directory after identity mismatch: %w", closeErr) }; return nil }(),
		)
	}
	fd, err := syscall.Openat(dirFD, filepath.Base(path), syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, uint32(mode.Perm()))
	closeErr := directory.Close()
	if err != nil { return nil, errors.Join(err, closeErr) }
	file := os.NewFile(uintptr(fd), path)
	if closeErr != nil { return nil, errors.Join(closeErr, file.Close()) }
	return file, nil
}

func openHostArgumentTransactionWALFiles(path string) (*os.File, *os.File, error) {
	dirPath := filepath.Dir(path)
	dirFD, err := syscall.Open(dirPath, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil { return nil, nil, err }
	directory := os.NewFile(uintptr(dirFD), dirPath)
	walFD, err := syscall.Openat(dirFD, filepath.Base(path), syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		_ = directory.Close()
		return nil, nil, err
	}
	file := os.NewFile(uintptr(walFD), path)
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = file.Close()
		_ = directory.Close()
		if err != nil { return nil, nil, err }
		return nil, nil, fmt.Errorf("WAL entry is not a regular file")
	}
	return directory, file, nil
}

func verifyHostArgumentTransactionWALAtDirectory(directory *os.File, walPath string, walFile *os.File, knownInfo os.FileInfo) error {
	if directory == nil {
		return fmt.Errorf("%w: WAL directory handle is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	pinnedDirectoryInfo, err := directory.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect pinned WAL directory: %w", err)
	}
	currentDirectoryInfo, err := os.Stat(filepath.Dir(walPath))
	if err != nil || !currentDirectoryInfo.IsDir() || !os.SameFile(pinnedDirectoryInfo, currentDirectoryInfo) {
		return fmt.Errorf("%w: WAL parent directory was replaced", ErrHostArgumentTransactionWALPathReplaced)
	}

	if walFile == nil {
		return fmt.Errorf("%w: WAL file handle is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	fd, err := syscall.Openat(int(directory.Fd()), filepath.Base(walPath), syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("%w: reopen WAL relative to pinned directory: %v", ErrHostArgumentTransactionWALPathReplaced, err)
	}
	opened := os.NewFile(uintptr(fd), walPath)
	defer opened.Close()
	openedInfo, err := opened.Stat()
	if err != nil { return fmt.Errorf("govba: inspect WAL directory entry: %w", err) }
	if !openedInfo.Mode().IsRegular() { return ErrHostArgumentTransactionWALPathReplaced }
	if err := verifyHostArgumentTransactionWALSingleLink(opened); err != nil { return err }
	if knownInfo == nil {
		knownInfo, err = walFile.Stat()
		if err != nil { return fmt.Errorf("govba: inspect open WAL: %w", err) }
	}
	if !os.SameFile(knownInfo, openedInfo) { return ErrHostArgumentTransactionWALPathReplaced }
	return nil
}

// cleanupStaleWALSnapshotTempsAtDirectory enumerates and unlinks snapshot
// temps relative to the directory handle already pinned by WAL open.
func cleanupStaleWALSnapshotTempsAtDirectory(directory *os.File, walPath string, walFile *os.File) error {
	return cleanupStaleWALSnapshotTempsAtDirectoryWithSync(directory, walPath, walFile, func(directory *os.File) error {
		return directory.Sync()
	})
}

// The sync callback is invocation-scoped so tests can deterministically cover
// directory durability failures without process-wide hooks.
func cleanupStaleWALSnapshotTempsAtDirectoryWithSync(directory *os.File, walPath string, walFile *os.File, syncDirectory func(*os.File) error) error {
	return cleanupStaleWALSnapshotTempsAtDirectoryWithHooks(directory, walPath, walFile, syncDirectory, nil)
}

// Hooks are scoped to one cleanup invocation; production callers do not supply
// them. This keeps race/failure tests deterministic without global state.
func cleanupStaleWALSnapshotTempsAtDirectoryWithHooks(directory *os.File, walPath string, walFile *os.File, syncDirectory func(*os.File) error, afterQuarantine func(string) error) error {
	return cleanupStaleWALSnapshotTempsAtDirectoryWithEnumerationHook(directory, walPath, walFile, syncDirectory, nil, afterQuarantine)
}

// The enumeration hook is invocation-scoped and is used only to exercise a
// WAL path replacement after the directory snapshot is captured but before
// any stale-temp entry is mutated.
func cleanupStaleWALSnapshotTempsAtDirectoryWithEnumerationHook(directory *os.File, walPath string, walFile *os.File, syncDirectory func(*os.File) error, afterEnumeration func() error, afterQuarantine func(string) error) error {
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		return err
	}
	entries, err := directory.ReadDir(-1)
	if err != nil {
		return fmt.Errorf("govba: enumerate stale WAL snapshot temps in pinned directory: %w", err)
	}
	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	enumeratedInfo := make(map[string]os.FileInfo)
	enumeratedInfoErr := make(map[string]error)
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			enumeratedInfoErr[name] = infoErr
			continue
		}
		enumeratedInfo[name] = info
	}
	if afterEnumeration != nil {
		if err := afterEnumeration(); err != nil {
			return fmt.Errorf("govba: after WAL snapshot-temp enumeration: %w", err)
		}
	}
	// Do not mutate even the pinned directory if the public WAL path was
	// replaced while enumeration was in progress.
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		return err
	}
	directoryInfo, err := directory.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect pinned WAL directory permissions: %w", err)
	}
	directoryStat, ok := directoryInfo.Sys().(*syscall.Stat_t)
	if !ok || directoryStat.Uid != uint32(os.Geteuid()) || directoryInfo.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("govba: WAL directory must be owned by the effective user and not group/world-writable before stale-temp cleanup")
	}
	// Quarantine rename/restore operations mutate directory metadata even
	// when an unsafe entry is rejected and restored. Persist those transitions
	// too: otherwise a crash can replay an older directory state and strand or
	// resurrect an entry outside the recovery state we just reported.
	directoryMutated := false
	var cleanupErr error
	// Revalidate after quarantine too. If the WAL path changed during the
	// quarantine transition, return an error to the helper so it restores the
	// quarantined temp instead of unlinking it.
	verifyAfterQuarantine := func(name string) error {
		if afterQuarantine != nil {
			if err := afterQuarantine(name); err != nil {
				return err
			}
		}
		return verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		if infoErr := enumeratedInfoErr[name]; infoErr != nil {
			if errors.Is(infoErr, os.ErrNotExist) {
				continue
			}
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: inspect enumerated stale WAL snapshot temp %s: %w", name, infoErr))
			continue
		}
		expectedInfo := enumeratedInfo[name]
		if expectedInfo == nil {
			continue
		}
		directoryMutated = true
		_, removeErr := quarantineAndRemoveWALSnapshotTempWithExpectedInfo(int(directory.Fd()), name, prefix, expectedInfo, verifyAfterQuarantine)
		if removeErr != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: remove stale WAL snapshot temp %s: %w", name, removeErr))
			continue
		}
	}
	// Sync even when this pass found no remaining temp entries: a previous
	// cleanup may have unlinked them successfully but failed its directory
	// sync. An empty retry must be able to make that prior mutation durable.
	if directoryMutated || cleanupErr == nil {
		if syncDirectory == nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: persist stale WAL snapshot temp cleanup: directory sync callback is unavailable"))
		} else if err := syncDirectory(directory); err != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: persist stale WAL snapshot temp cleanup: %w", err))
		}
	}
	if err := verifyHostArgumentTransactionWALAtDirectory(directory, walPath, walFile, nil); err != nil {
		cleanupErr = errors.Join(cleanupErr, err)
	}
	return cleanupErr
}

func openHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) (*os.File, error) {
	if directory == nil { return nil, fmt.Errorf("govba: WAL directory handle is unavailable") }
	fd, err := syscall.Openat(int(directory.Fd()), filepath.Base(walPath)+".snapshot", syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil { return nil, err }
	file := os.NewFile(uintptr(fd), walPath+".snapshot")
	info, err := file.Stat()
	if err != nil { _ = file.Close(); return nil, err }
	if !info.Mode().IsRegular() { _ = file.Close(); return nil, fmt.Errorf("WAL snapshot is not a regular file") }
	if err := verifyHostArgumentTransactionWALSingleLink(file); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

func readHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) ([]byte, error) {
	file, err := openHostArgumentTransactionWALSnapshot(directory, walPath)
	if err != nil { return nil, err }
	defer file.Close()
	return io.ReadAll(file)
}

func statHostArgumentTransactionWALSnapshot(directory *os.File, walPath string) (os.FileInfo, error) {
	file, err := openHostArgumentTransactionWALSnapshot(directory, walPath)
	if err != nil { return nil, err }
	defer file.Close()
	return file.Stat()
}

const (
	linuxRenameAt2NoReplace = 1
	linuxRenameAt2AMD64     = 316
	linuxRenameAt2ARM64     = 276
	linuxRenameAt2RISCV64   = 276
	linuxRenameAt2386       = 353
	linuxRenameAt2PPC64     = 357
	linuxRenameAt2PPC64LE   = 357
	linuxRenameAt2S390X     = 347
)

// renameat2NoReplace atomically moves an entry only when the destination does
// not exist. Unsupported architectures fail closed rather than falling back
// to a check-then-rename sequence.
func renameat2NoReplace(dirFD int, oldName, newName string) error {
	var trap uintptr
	switch runtime.GOARCH {
	case "amd64":
		trap = linuxRenameAt2AMD64
	case "arm64":
		trap = linuxRenameAt2ARM64
	case "riscv64":
		trap = linuxRenameAt2RISCV64
	case "386":
		trap = linuxRenameAt2386
	case "ppc64":
		trap = linuxRenameAt2PPC64
	case "ppc64le":
		trap = linuxRenameAt2PPC64LE
	case "s390x":
		trap = linuxRenameAt2S390X
	default:
		return syscall.ENOSYS
	}
	oldPtr, err := syscall.BytePtrFromString(oldName)
	if err != nil { return err }
	newPtr, err := syscall.BytePtrFromString(newName)
	if err != nil { return err }
	_, _, errno := syscall.Syscall6(trap,
		uintptr(dirFD), uintptr(unsafe.Pointer(oldPtr)),
		uintptr(dirFD), uintptr(unsafe.Pointer(newPtr)),
		linuxRenameAt2NoReplace, 0)
	if errno != 0 { return errno }
	return nil
}

// removeHostArgumentTransactionWALLeaseMarker removes the marker by first
// atomically moving the current directory entry to a unique quarantine name.
// It then verifies the moved inode before unlinking it. A replacement
// present at the original name at rename time is detected under quarantine
// and restored without overwriting a new entry. This does not make the final
// quarantine-name unlink conditional on inode identity; callers must not
// assume protection from an adversary that can mutate the same directory.
func removeHostArgumentTransactionWALLeaseMarker(path string, directoryInfo, markerInfo os.FileInfo) error {
	return removeHostArgumentTransactionWALLeaseMarkerWithHooks(path, directoryInfo, markerInfo, nil, nil)
}

// The optional callbacks are scoped to one invocation so tests can exercise
// replacement races without mutating process-wide state or contaminating
// concurrent WAL operations.
func removeHostArgumentTransactionWALLeaseMarkerWithHooks(
	path string,
	directoryInfo, markerInfo os.FileInfo,
	beforeQuarantine func(string) error,
	afterQuarantine func(string, string) error,
) (result error) {
	if directoryInfo == nil || markerInfo == nil || !markerInfo.Mode().IsRegular() {
		return fmt.Errorf("govba: WAL writer lease marker identity is unavailable")
	}
	dirPath := filepath.Dir(path)
	dirFD, err := syscall.Open(dirPath, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return fmt.Errorf("govba: open pinned WAL writer lease directory: %w", err)
	}
	directory := os.NewFile(uintptr(dirFD), dirPath)
	defer func() {
		if err := directory.Close(); err != nil {
			result = errors.Join(result, fmt.Errorf("govba: close pinned WAL writer lease directory: %w", err))
		}
	}()
	openedDirectoryInfo, err := directory.Stat()
	if err != nil || !openedDirectoryInfo.IsDir() || !os.SameFile(directoryInfo, openedDirectoryInfo) {
		return fmt.Errorf("govba: WAL writer lease directory changed; refusing anchored removal")
	}
	// The quarantine rename and inode check cannot make the final unlink
	// conditional on inode identity. Restrict the directory to its owner so
	// unrelated users cannot replace the random quarantine entry between the
	// check and unlink. Same-UID processes and ACL-based grants remain within
	// the caller's trust boundary.
	directoryStat, ok := openedDirectoryInfo.Sys().(*syscall.Stat_t)
	if !ok || directoryStat.Uid != uint32(os.Geteuid()) || openedDirectoryInfo.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("govba: WAL writer lease directory must be owned by the effective user and not group/world-writable")
	}
	markerName := filepath.Base(path)
	markerFD, err := syscall.Openat(dirFD, markerName, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("govba: open WAL writer lease marker relative to pinned directory: %w", err)
	}
	marker := os.NewFile(uintptr(markerFD), path)
	defer func() {
		if err := marker.Close(); err != nil {
			result = errors.Join(result, fmt.Errorf("govba: close opened WAL writer lease marker: %w", err))
		}
	}()
	openedMarkerInfo, err := marker.Stat()
	if err != nil || !openedMarkerInfo.Mode().IsRegular() || !os.SameFile(markerInfo, openedMarkerInfo) {
		return fmt.Errorf("govba: WAL writer lease marker changed; refusing anchored removal")
	}
	markerStat, ok := openedMarkerInfo.Sys().(*syscall.Stat_t)
	if !ok || markerStat.Nlink != 1 {
		return fmt.Errorf("govba: WAL writer lease marker must have exactly one hard link; refusing removal")
	}
	if beforeQuarantine != nil {
		if err := beforeQuarantine(path); err != nil {
			return fmt.Errorf("govba: prepare WAL writer lease marker quarantine: %w", err)
		}
	}

	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return fmt.Errorf("govba: generate WAL writer lease quarantine name: %w", err)
	}
	quarantineName := "." + markerName + ".remove-" + hex.EncodeToString(token)
	if err := renameat2NoReplace(dirFD, markerName, quarantineName); err != nil {
		return fmt.Errorf("govba: quarantine WAL writer lease marker atomically: %w", err)
	}
	if afterQuarantine != nil {
		if err := afterQuarantine(path, quarantineName); err != nil {
			restoreErr := renameat2NoReplace(dirFD, quarantineName, markerName)
			return errors.Join(fmt.Errorf("govba: after WAL writer lease marker quarantine: %w", err), restoreErr)
		}
	}

	quarantineFD, err := syscall.Openat(dirFD, quarantineName, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		restoreErr := renameat2NoReplace(dirFD, quarantineName, markerName)
		return errors.Join(fmt.Errorf("govba: inspect quarantined WAL writer lease marker: %w", err), restoreErr)
	}
	quarantine := os.NewFile(uintptr(quarantineFD), quarantineName)
	quarantineInfo, statErr := quarantine.Stat()
	closeErr := quarantine.Close()
	if statErr != nil || closeErr != nil {
		restoreErr := renameat2NoReplace(dirFD, quarantineName, markerName)
		return errors.Join(fmt.Errorf("govba: inspect quarantined WAL writer lease marker: %w", errors.Join(statErr, closeErr)), restoreErr)
	}
	if !quarantineInfo.Mode().IsRegular() || !os.SameFile(markerInfo, quarantineInfo) {
		restoreErr := renameat2NoReplace(dirFD, quarantineName, markerName)
		if restoreErr != nil {
			return fmt.Errorf("govba: WAL writer lease marker changed during removal; replacement preserved at %s because restoration failed: %w", quarantineName, restoreErr)
		}
		return fmt.Errorf("govba: WAL writer lease marker changed during removal; replacement restored")
	}
	if err := syscall.Unlinkat(dirFD, quarantineName); err != nil {
		restoreErr := renameat2NoReplace(dirFD, quarantineName, markerName)
		return errors.Join(fmt.Errorf("govba: unlink quarantined WAL writer lease marker: %w", err), restoreErr)
	}
	return nil
}

// quarantineAndRemoveWALSnapshotTemp atomically detaches the current directory
// entry before inspecting it. The WAL directory must be owner-controlled and
// not group/world-writable (checked by the caller); processes running as the
// same effective user remain inside the directory's trust boundary.
func quarantineAndRemoveWALSnapshotTemp(dirFD int, name, prefix string) (bool, error) {
	return quarantineAndRemoveWALSnapshotTempWithHook(dirFD, name, prefix, nil)
}

// The hook is invocation-scoped and exists only to exercise rename/restore
// races deterministically in tests; production callers pass nil.
func quarantineAndRemoveWALSnapshotTempWithHook(dirFD int, name, prefix string, afterQuarantine func(string) error) (bool, error) {
	return quarantineAndRemoveWALSnapshotTempWithExpectedInfo(dirFD, name, prefix, nil, afterQuarantine)
}

// expectedInfo is captured during directory enumeration. Comparing it with
// the quarantined inode prevents cleanup from deleting a regular file that
// replaced the enumerated entry before the atomic rename.
func quarantineAndRemoveWALSnapshotTempWithExpectedInfo(dirFD int, name, prefix string, expectedInfo os.FileInfo, afterQuarantine func(string) error) (bool, error) {
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return false, fmt.Errorf("generate quarantine name: %w", err)
	}
	quarantineName := prefix + hex.EncodeToString(token) + ".tmp"
	if err := renameat2NoReplace(dirFD, name, quarantineName); err != nil {
		if errors.Is(err, syscall.ENOENT) { return false, nil }
		return false, fmt.Errorf("atomically quarantine entry: %w", err)
	}

	restore := func(cause error) (bool, error) {
		restoreErr := renameat2NoReplace(dirFD, quarantineName, name)
		if restoreErr != nil {
			return false, errors.Join(cause, fmt.Errorf("restore quarantined entry %s: %w", quarantineName, restoreErr))
		}
		return false, cause
	}
	if afterQuarantine != nil {
		if err := afterQuarantine(quarantineName); err != nil {
			return restore(fmt.Errorf("after-quarantine hook: %w", err))
		}
	}
	fd, err := syscall.Openat(dirFD, quarantineName, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return restore(fmt.Errorf("open quarantined entry: %w", err))
	}
	file := os.NewFile(uintptr(fd), quarantineName)
	info, statErr := file.Stat()
	closeErr := file.Close()
	if statErr != nil || closeErr != nil {
		return restore(errors.Join(statErr, closeErr))
	}
	if !info.Mode().IsRegular() {
		return restore(fmt.Errorf("refusing to remove non-regular entry"))
	}
	if expectedInfo != nil && !os.SameFile(expectedInfo, info) {
		return restore(fmt.Errorf("refusing to remove entry replaced after directory enumeration"))
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 {
		return restore(fmt.Errorf("refusing to remove aliased entry"))
	}
	if err := syscall.Unlinkat(dirFD, quarantineName); err != nil {
		return restore(fmt.Errorf("unlink quarantined entry: %w", err))
	}
	return true, nil
}

// verifyHostArgumentTransactionWALSingleLink prevents hard-link aliases from
// selecting independent path locks and writer leases for the same inode.
func verifyHostArgumentTransactionWALSingleLink(file *os.File) error {
	info, err := file.Stat()
	if err != nil { return fmt.Errorf("govba: inspect WAL link count: %w", err) }
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 {
		return fmt.Errorf("%w: WAL file must have exactly one hard link", ErrHostArgumentTransactionWALPathReplaced)
	}
	return nil
}


// openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory inspects the
// lease marker through the directory capability retained by the caller.
func openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory *os.File, path string) (*os.File, error) {
	if directory == nil {
		return nil, fmt.Errorf("govba: WAL writer lease directory handle is unavailable")
	}
	fd, err := syscall.Openat(int(directory.Fd()), filepath.Base(path), syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), path)
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		closeErr := file.Close()
		if err != nil {
			return nil, errors.Join(err, closeErr)
		}
		return nil, errors.Join(fmt.Errorf("govba: WAL writer lease marker is not a regular file"), closeErr)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 {
		return nil, errors.Join(fmt.Errorf("govba: WAL writer lease marker must have exactly one hard link"), file.Close())
	}
	return file, nil
}

// removeHostArgumentTransactionWALLeaseMarkerAtDirectory quarantines and
// removes only the marker inode verified through the retained directory handle.
func removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory *os.File, path string, directoryInfo, markerInfo os.FileInfo) error {
	if directory == nil || directoryInfo == nil || markerInfo == nil {
		return fmt.Errorf("govba: WAL writer lease marker identity is unavailable")
	}
	pinned, err := directory.Stat()
	if err != nil || !pinned.IsDir() || !os.SameFile(pinned, directoryInfo) {
		return fmt.Errorf("govba: pinned WAL writer lease directory identity changed")
	}
	directoryStat, ok := pinned.Sys().(*syscall.Stat_t)
	if !ok || directoryStat.Uid != uint32(os.Geteuid()) || pinned.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("govba: WAL writer lease directory must be owned by the effective user and not group/world-writable")
	}
	marker, err := openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, path)
	if err != nil {
		return err
	}
	openedInfo, statErr := marker.Stat()
	closeErr := marker.Close()
	if statErr != nil || closeErr != nil {
		return errors.Join(statErr, closeErr)
	}
	if !os.SameFile(markerInfo, openedInfo) {
		return fmt.Errorf("govba: WAL writer lease marker changed; refusing removal")
	}
	name := filepath.Base(path)
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return err
	}
	quarantine := "." + name + ".remove-" + hex.EncodeToString(token)
	if err := renameat2NoReplace(int(directory.Fd()), name, quarantine); err != nil {
		return err
	}
	fd, err := syscall.Openat(int(directory.Fd()), quarantine, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		restoreErr := renameat2NoReplace(int(directory.Fd()), quarantine, name)
		return errors.Join(fmt.Errorf("govba: inspect quarantined WAL writer lease marker: %w", err), restoreErr)
	}
	quarantined := os.NewFile(uintptr(fd), quarantine)
	quarantineInfo, statErr := quarantined.Stat()
	quarantineStat, quarantineStatOK := func() (*syscall.Stat_t, bool) {
		if statErr != nil || quarantineInfo == nil {
			return nil, false
		}
		value, ok := quarantineInfo.Sys().(*syscall.Stat_t)
		return value, ok
	}()
	closeErr = quarantined.Close()
	if statErr != nil || closeErr != nil || !os.SameFile(markerInfo, quarantineInfo) || !quarantineStatOK || quarantineStat.Nlink != 1 {
		restoreErr := renameat2NoReplace(int(directory.Fd()), quarantine, name)
		return errors.Join(fmt.Errorf("govba: WAL writer lease marker changed during removal"), statErr, closeErr, restoreErr)
	}
	if err := syscall.Unlinkat(int(directory.Fd()), quarantine); err != nil {
		restoreErr := renameat2NoReplace(int(directory.Fd()), quarantine, name)
		return errors.Join(fmt.Errorf("govba: unlink quarantined WAL writer lease marker: %w", err), restoreErr)
	}
	return nil
}
