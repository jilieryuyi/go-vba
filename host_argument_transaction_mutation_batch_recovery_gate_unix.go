//go:build linux || darwin || freebsd || openbsd || netbsd || dragonfly

package govba

import (
	"errors"
	"os"
	"syscall"
)

func tryLockHostArgumentTransactionMutationBatchRecoveryGate(file *os.File) (bool, error) {
	err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil { return true, nil }
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) { return false, nil }
	return false, err
}
