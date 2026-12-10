//go:build linux

package govba

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func openHostArgumentTransactionMutationBatchRecoveryGateAtRoot(root string, expected os.FileInfo, name string) (*os.File, error) {
	if name == "" || filepath.Base(name) != name || name == "." || name == ".." {
		return nil, fmt.Errorf("govba: invalid recovery gate entry name")
	}
	dir, err := openVerifiedRecoveryRoot(root, expected)
	if err != nil {
		return nil, err
	}
	defer dir.Close()

	fd, err := syscall.Openat(
		int(dir.Fd()),
		name,
		syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK,
		0600,
	)
	if err != nil {
		return nil, err
	}
	file := os.NewFile(uintptr(fd), filepath.Join(root, name))
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		_ = file.Close()
		return nil, err
	}
	if st.Mode&syscall.S_IFMT != syscall.S_IFREG {
		_ = file.Close()
		return nil, fmt.Errorf("govba: recovery gate is not a regular file")
	}
	return file, nil
}
