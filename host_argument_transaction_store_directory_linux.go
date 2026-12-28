//go:build linux

package govba

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
	"unsafe"
)

func openHostArgumentTransactionStoreDirectoryPlatform(root string, expected os.FileInfo) (*os.File, error) {
	fd, err := syscall.Open(root, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil { return nil, fmt.Errorf("govba: open transaction store directory without following links: %w", err) }
	dir := os.NewFile(uintptr(fd), root)
	info, err := dir.Stat()
	if err != nil { _ = dir.Close(); return nil, fmt.Errorf("govba: inspect opened transaction store directory: %w", err) }
	if !info.IsDir() || (expected != nil && !os.SameFile(expected, info)) {
		_ = dir.Close()
		return nil, fmt.Errorf("govba: transaction store directory identity changed")
	}
	return dir, nil
}

// readHostArgumentTransactionStoreFile opens a regular file relative to a
// verified directory descriptor. O_NOFOLLOW and O_NONBLOCK prevent a swapped
// symlink or FIFO from redirecting or hanging the reader.
func readHostArgumentTransactionStoreFile(root string, expected os.FileInfo, name string) ([]byte, error) {
	return readHostArgumentTransactionStoreFileLimited(root, expected, name, 0)
}

func readHostArgumentTransactionStoreFileLimited(root string, expected os.FileInfo, name string, maxBytes int64) ([]byte, error) {
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil { return nil, err }
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return nil, err }
	defer dir.Close()
	fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil { return nil, err }
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	info, err := file.Stat()
	if err != nil { return nil, fmt.Errorf("govba: inspect transaction store entry %q: %w", name, err) }
	if !info.Mode().IsRegular() { return nil, fmt.Errorf("govba: transaction store entry %q is not a regular file", name) }
	if maxBytes > 0 { return readLimitedTransactionStoreFile(file, maxBytes) }
	return io.ReadAll(file)
}

func listHostArgumentTransactionStoreDirectory(root string, expected os.FileInfo) ([]os.DirEntry, error) {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return nil, err }
	defer dir.Close()
	return dir.ReadDir(-1)
}


// cleanupHostArgumentTransactionStoreEntryAt closes the staging handle and
// removes its directory entry, retaining both failures for the caller.
func cleanupHostArgumentTransactionStoreEntryAt(dir, file *os.File, name string, unlink func(*os.File, string) error) error {
	var cleanupErr error
	if file != nil {
		if err := file.Close(); err != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("close staging file: %w", err))
		}
	}
	if name != "" {
		if err := unlink(dir, name); err != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("unlink staging entry: %w", err))
		}
	}
	return cleanupErr
}

// publishHostArgumentTransactionStoreFile stages and publishes a file entirely
// relative to a verified directory descriptor. linkat provides atomic
// no-replace publication; unlinkat never re-resolves the root pathname.
func publishHostArgumentTransactionStoreFile(root string, expected os.FileInfo, targetName string, data []byte) error {
	return publishHostArgumentTransactionStoreFileWithHook(root, expected, targetName, data, nil)
}

// publishHostArgumentTransactionStoreFileWithHook exposes deterministic process
// crash boundaries to package tests. Production callers always use the wrapper
// above with no hook.
func publishHostArgumentTransactionStoreFileWithHook(root string, expected os.FileInfo, targetName string, data []byte, crashHook func(string)) (retErr error) {
	reached := func(boundary string) {
		if crashHook != nil {
			crashHook(boundary)
		}
	}
	if err := validateHostArgumentTransactionStoreEntryName(targetName); err != nil {
		return err
	}
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close transaction store directory: %w", closeErr))
		}
	}()

	var tempName string
	var temp *os.File
	defer func() {
		if cleanupErr := cleanupHostArgumentTransactionStoreEntryAt(dir, temp, tempName, unlinkHostArgumentTransactionStoreEntryAt); cleanupErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: cleanup transaction staging entry: %w", cleanupErr))
		}
	}()

	for attempt := 0; attempt < 16; attempt++ {
		var token [16]byte
		if _, err := rand.Read(token[:]); err != nil {
			return fmt.Errorf("govba: generate transaction temp name: %w", err)
		}
		tempName = ".govba-txn-" + hex.EncodeToString(token[:]) + ".tmp"
		fd, openErr := syscall.Openat(int(dir.Fd()), tempName, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0600)
		if errors.Is(openErr, syscall.EEXIST) {
			tempName = ""
			continue
		}
		if openErr != nil {
			return fmt.Errorf("govba: create transaction temp relative to store directory: %w", openErr)
		}
		temp = os.NewFile(uintptr(fd), tempName)
		reached("after-temp-create")
		break
	}
	if temp == nil {
		return fmt.Errorf("govba: unable to allocate unique transaction temp entry")
	}

	if n, writeErr := temp.Write(data); writeErr != nil {
		return fmt.Errorf("govba: write transaction temp: %w", writeErr)
	} else if n != len(data) {
		return io.ErrShortWrite
	}
	reached("after-write")
	if err := temp.Sync(); err != nil {
		return fmt.Errorf("govba: sync transaction temp: %w", err)
	}
	reached("after-file-sync")
	if err := temp.Close(); err != nil {
		temp = nil
		return fmt.Errorf("govba: close transaction temp before publish: %w", err)
	}
	temp = nil
	reached("after-file-close")

	oldPtr, err := syscall.BytePtrFromString(tempName)
	if err != nil {
		return err
	}
	newPtr, err := syscall.BytePtrFromString(targetName)
	if err != nil {
		return err
	}
	_, _, errno := syscall.Syscall6(syscall.SYS_LINKAT, dir.Fd(), uintptr(unsafe.Pointer(oldPtr)), dir.Fd(), uintptr(unsafe.Pointer(newPtr)), 0, 0)
	if errno != 0 {
		return &os.LinkError{Op: "linkat", Old: tempName, New: targetName, Err: errno}
	}
	reached("after-target-link")
	if err := unlinkHostArgumentTransactionStoreEntryAt(dir, tempName); err != nil {
		return fmt.Errorf("govba: remove published transaction temp entry: %w", err)
	}
	tempName = ""
	reached("after-staging-unlink")
	return nil
}

func unlinkHostArgumentTransactionStoreEntryAt(dir *os.File, name string) error {
	namePtr, err := syscall.BytePtrFromString(name)
	if err != nil { return err }
	_, _, errno := syscall.Syscall(syscall.SYS_UNLINKAT, dir.Fd(), uintptr(unsafe.Pointer(namePtr)), 0)
	if errno != 0 && !errors.Is(errno, syscall.ENOENT) { return errno }
	return nil
}

func syncHostArgumentTransactionStoreDirectory(root string, expected os.FileInfo) (retErr error) {
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil { return err }
	if syncErr := dir.Sync(); syncErr != nil {
		retErr = fmt.Errorf("govba: sync transaction store directory handle: %w", syncErr)
	}
	if closeErr := dir.Close(); closeErr != nil {
		retErr = errors.Join(retErr, fmt.Errorf("govba: close transaction store directory handle after sync: %w", closeErr))
	}
	return retErr
}

// Non-Windows platforms use their own staging-temp recovery policy.
func recoverHostArgumentTransactionStagingTemps(root string, expected os.FileInfo) error {
	return nil
}
