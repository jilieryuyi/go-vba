//go:build linux || darwin || freebsd || openbsd || netbsd || dragonfly

package govba

import (
	"fmt"
	"os"
	"syscall"
)

// openHostArgumentTransactionMutationBatchRecoveryGateFile refuses links and
// non-regular entries before they can participate in cross-process locking.
func openHostArgumentTransactionMutationBatchRecoveryGateFile(path string) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil { return nil, err }
	file := os.NewFile(uintptr(fd), path)
	var stat syscall.Stat_t
	if err := syscall.Fstat(fd, &stat); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("govba: inspect recovery gate: %w", err)
	}
	if stat.Mode&syscall.S_IFMT != syscall.S_IFREG {
		_ = file.Close()
		return nil, fmt.Errorf("govba: recovery gate is not a regular file")
	}
	return file, nil
}
