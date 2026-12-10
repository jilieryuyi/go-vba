//go:build linux

package govba

import (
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

func removeRecoveryEntryAtRoot(root string, expected os.FileInfo, name string) error {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return fmt.Errorf("govba: invalid recovery entry name")
	}
	dir, err := openVerifiedRecoveryRoot(root, expected)
	if err != nil { return err }
	defer dir.Close()
	if err := syscall.Unlinkat(int(dir.Fd()), name); err != nil { return err }
	return dir.Sync()
}
