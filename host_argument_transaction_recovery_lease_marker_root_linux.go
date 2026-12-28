//go:build linux

package govba

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

func readRecoveryLeaseMarkerAtRoot(root string, expected os.FileInfo, name string) (data []byte, retErr error) {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return nil, fmt.Errorf("govba: invalid recovery lease marker entry name")
	}
	dir, err := openVerifiedRecoveryRoot(root, expected)
	if err != nil { return nil, err }
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery marker root directory: %w", closeErr))
		}
	}()
	fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil { return nil, err }
	file := os.NewFile(uintptr(fd), name)
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery marker file: %w", closeErr))
		}
	}()
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil { return nil, err }
	if st.Mode&syscall.S_IFMT != syscall.S_IFREG {
		return nil, fmt.Errorf("govba: recovery lease marker is not a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(file, 64*1024+1))
	if err != nil { return nil, err }
	if len(data) > 64*1024 { return nil, fmt.Errorf("govba: recovery lease marker exceeds size limit") }
	return data, nil
}

// removeRecoveryEntryAtRoot uses the same atomic quarantine and inode
// verification protocol as WAL writer-lease cleanup. The original name is
// detached with renameat2(RENAME_NOREPLACE); the quarantined inode is checked
// against the descriptor opened before the rename and restored on mismatch.
// The containing directory remains owner-controlled as enforced by the
// shared helper; same-effective-UID processes remain within the trust boundary.
func removeRecoveryEntryAtRoot(root string, expected os.FileInfo, name string, expectedData []byte) error {
	return removeRecoveryEntryAtRootWithHooks(root, expected, name, expectedData, nil, nil)
}

// Hooks are invocation-scoped for deterministic replacement-race tests.
func removeRecoveryEntryAtRootWithHooks(
	root string,
	expected os.FileInfo,
	name string,
	expectedData []byte,
	beforeQuarantine func(string) error,
	afterQuarantine func(string, string) error,
) error {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return fmt.Errorf("govba: invalid recovery lease entry name")
	}
	dir, err := openVerifiedRecoveryRoot(root, expected)
	if err != nil { return err }
	dirInfo, err := dir.Stat()
	if err != nil { _ = dir.Close(); return err }
	fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil { _ = dir.Close(); return err }
	file := os.NewFile(uintptr(fd), name)
	info, statErr := file.Stat()
	if statErr != nil {
		closeErr := file.Close()
		dirCloseErr := dir.Close()
		return fmt.Errorf("govba: inspect recovery entry before quarantine: %w", errors.Join(statErr, closeErr, dirCloseErr))
	}
	if !info.Mode().IsRegular() {
		closeErr := file.Close()
		dirCloseErr := dir.Close()
		return errors.Join(fmt.Errorf("govba: recovery entry is not a regular file"), closeErr, dirCloseErr)
	}
	data, readErr := io.ReadAll(io.LimitReader(file, 64*1024+1))
	closeErr := file.Close()
	dirCloseErr := dir.Close()
	if readErr != nil || closeErr != nil || dirCloseErr != nil {
		return fmt.Errorf("govba: inspect recovery entry before quarantine: %w", errors.Join(readErr, closeErr, dirCloseErr))
	}
	if len(data) > 64*1024 || !bytes.Equal(data, expectedData) {
		return fmt.Errorf("govba: recovery entry changed before removal")
	}
	return removeHostArgumentTransactionWALLeaseMarkerWithHooks(
		filepath.Join(root, name), dirInfo, info, beforeQuarantine, afterQuarantine,
	)
}
