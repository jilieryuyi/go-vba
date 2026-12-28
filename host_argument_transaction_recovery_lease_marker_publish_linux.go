//go:build linux

package govba

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

// publishRecoveryLeaseMarkerAtRoot creates and syncs a private marker inode,
// then links it into place without replacement. Both names are resolved
// relative to the same verified directory descriptor.
func publishRecoveryLeaseMarkerAtRoot(root string, expected os.FileInfo, tempName, finalName string, data []byte) (retErr error) {
	for _, name := range []string{tempName, finalName} {
		if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
			return fmt.Errorf("govba: invalid recovery lease entry name")
		}
	}
	dir, err := openVerifiedRecoveryRoot(root, expected)
	if err != nil { return err }
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery marker root directory after publication: %w", closeErr))
		}
	}()

	fd, err := syscall.Openat(int(dir.Fd()), tempName, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0600)
	if err != nil { return fmt.Errorf("govba: create recovery lease temp file: %w", err) }
	tmp := os.NewFile(uintptr(fd), tempName)
	published := false
	tmpClosed := false
	defer func() {
		if !tmpClosed {
			if closeErr := tmp.Close(); closeErr != nil {
				retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery lease temp file: %w", closeErr))
			}
		}
		if !published { _ = syscall.Unlinkat(int(dir.Fd()), tempName) }
	}()
	if err := writeAll(tmp, data); err != nil { return fmt.Errorf("govba: write recovery lease: %w", err) }
	if err := tmp.Sync(); err != nil { return fmt.Errorf("govba: sync recovery lease: %w", err) }
	if err := tmp.Close(); err != nil { tmpClosed = true; return fmt.Errorf("govba: close recovery lease temp: %w", err) }
	tmpClosed = true

	oldPtr, err := syscall.BytePtrFromString(tempName)
	if err != nil { return err }
	newPtr, err := syscall.BytePtrFromString(finalName)
	if err != nil { return err }
	_, _, errno := syscall.Syscall6(syscall.SYS_LINKAT, dir.Fd(), uintptr(unsafe.Pointer(oldPtr)), dir.Fd(), uintptr(unsafe.Pointer(newPtr)), 0, 0)
	if errno != 0 { return errno }
	published = true
	// A leftover private name is harmless; the next gated acquisition reaps it.
	_ = syscall.Unlinkat(int(dir.Fd()), tempName)
	if err := dir.Sync(); err != nil { return fmt.Errorf("govba: persist recovery lease publication: %w", err) }
	return nil
}
