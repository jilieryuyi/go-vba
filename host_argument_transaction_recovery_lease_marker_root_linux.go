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

func readRecoveryLeaseMarkerAtRoot(root string, expected os.FileInfo, name string) ([]byte, error) {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return nil, fmt.Errorf("govba: invalid recovery lease marker entry name")
	}
	dir, err := openVerifiedRecoveryRoot(root, expected)
	if err != nil { return nil, err }
	defer dir.Close()
	fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil { return nil, err }
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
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

// removeRecoveryEntryAtRoot reopens the child relative to the pinned root and
// compares its bounded contents with the marker previously validated by the
// lease owner before unlinking. The final Unlinkat remains name-based: a
// hostile writer with directory write access can still replace the name after
// this comparison. The recovery directory must therefore remain trusted.
func removeRecoveryEntryAtRoot(root string, expected os.FileInfo, name string, expectedData []byte) error {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return fmt.Errorf("govba: invalid recovery lease entry name")
	}
	dir, err := openVerifiedRecoveryRoot(root, expected)
	if err != nil { return err }
	defer dir.Close()
	fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil { return err }
	file := os.NewFile(uintptr(fd), name)
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil { _ = file.Close(); return err }
	if st.Mode&syscall.S_IFMT != syscall.S_IFREG { _ = file.Close(); return fmt.Errorf("govba: recovery entry is not a regular file") }
	data, readErr := io.ReadAll(io.LimitReader(file, 64*1024+1))
	closeErr := file.Close()
	if readErr != nil || closeErr != nil { return fmt.Errorf("govba: inspect recovery entry before removal: %w", errors.Join(readErr, closeErr)) }
	if len(data) > 64*1024 || !bytes.Equal(data, expectedData) {
		return fmt.Errorf("govba: recovery entry changed before removal")
	}
	if err := syscall.Unlinkat(int(dir.Fd()), name); err != nil { return err }
	return nil
}
