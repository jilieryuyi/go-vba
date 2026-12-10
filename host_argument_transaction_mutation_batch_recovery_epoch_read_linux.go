//go:build linux

package govba

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// readRecoveryEpochFileAtRecoveryRoot resolves the epoch entry relative to an
// opened directory descriptor. The descriptor is checked against the identity
// captured by the store before any child entry is opened. A concurrent rename
// of the pathname cannot redirect this operation to a replacement directory.
func readRecoveryEpochFileAtRecoveryRoot(root string, expected os.FileInfo, name string) ([]byte, error) {
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return nil, fmt.Errorf("govba: invalid recovery epoch entry name")
	}
	dir, err := os.Open(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	openedDir, err := dir.Stat()
	if err != nil {
		return nil, err
	}
	if !openedDir.IsDir() || expected == nil || !os.SameFile(expected, openedDir) {
		return nil, fmt.Errorf("govba: recovery root handle no longer identifies the opened store directory")
	}

	fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		return nil, err
	}
	if stat.Mode&syscall.S_IFMT != syscall.S_IFREG {
		return nil, fmt.Errorf("govba: recovery fencing epoch is not a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(file, 9))
	if err != nil {
		return nil, err
	}
	return data, nil
}
