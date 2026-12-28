//go:build aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris

package govba

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// removeRecoveryEntryAtRoot pins the verified directory and performs all
// entry opens and unlink operations relative to that descriptor. The final
// open-to-unlink name race is still bounded by the trusted-directory
// requirement; unlike the generic fallback, replacing the root pathname
// cannot redirect the unlink into a different directory.
func removeRecoveryEntryAtRoot(root string, expected os.FileInfo, name string, expectedData []byte) error {
	return removeRecoveryEntryAtRootWithOpenHook(root, expected, name, expectedData, nil)
}

// The hook is invocation-scoped for deterministic root/entry replacement
// tests. It runs after the initial pathname metadata check and before the
// descriptor-relative open.
func removeRecoveryEntryAtRootWithOpenHook(root string, expected os.FileInfo, name string, expectedData []byte, afterLstat func() error) (retErr error) {
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil {
		return err
	}
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return err
	}

	dir, err := os.Open(root)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery marker root directory after removal: %w", closeErr))
		}
	}()
	dirInfo, err := dir.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect opened recovery marker root before removal: %w", err)
	}
	if !dirInfo.IsDir() || !os.SameFile(expected, dirInfo) {
		return fmt.Errorf("govba: recovery marker root changed before removal")
	}

	path := filepath.Join(root, name)
	before, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !before.Mode().IsRegular() {
		return fmt.Errorf("govba: recovery entry is not a regular file")
	}
	if afterLstat != nil {
		if err := afterLstat(); err != nil {
			return fmt.Errorf("govba: after recovery entry lstat: %w", err)
		}
	}

	fd, err := unix.Openat(int(dir.Fd()), name, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	file := os.NewFile(uintptr(fd), name)
	opened, statErr := file.Stat()
	if statErr != nil {
		closeErr := file.Close()
		return fmt.Errorf("govba: inspect recovery entry before removal: %w", errors.Join(statErr, closeErr))
	}
	if !opened.Mode().IsRegular() || !os.SameFile(before, opened) {
		closeErr := file.Close()
		return errors.Join(fmt.Errorf("govba: recovery entry changed before removal"), closeErr)
	}
	data, readErr := io.ReadAll(io.LimitReader(file, 64*1024+1))
	closeErr := file.Close()
	if readErr != nil || closeErr != nil {
		return fmt.Errorf("govba: inspect recovery entry before removal: %w", errors.Join(readErr, closeErr))
	}
	if len(data) > 64*1024 || !bytes.Equal(data, expectedData) {
		return fmt.Errorf("govba: recovery entry changed before removal")
	}

	// Refuse to proceed if the root pathname no longer identifies the
	// descriptor we pinned. Subsequent operations remain descriptor-relative,
	// so a later root rename cannot redirect the unlink.
	if err := validateHostArgumentTransactionMutationBatchRecoveryLeaseRoot(root, expected); err != nil {
		return err
	}

	currentFD, err := unix.Openat(int(dir.Fd()), name, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	current := os.NewFile(uintptr(currentFD), name)
	currentInfo, currentStatErr := current.Stat()
	currentCloseErr := current.Close()
	if currentStatErr != nil || currentCloseErr != nil {
		return fmt.Errorf("govba: recheck recovery entry before unlink: %w", errors.Join(currentStatErr, currentCloseErr))
	}
	if !currentInfo.Mode().IsRegular() || !os.SameFile(opened, currentInfo) {
		return fmt.Errorf("govba: recovery entry identity changed before removal")
	}

	if err := unix.Unlinkat(int(dir.Fd()), name, 0); err != nil {
		return fmt.Errorf("govba: unlink recovery entry relative to pinned root: %w", err)
	}
	return nil
}
