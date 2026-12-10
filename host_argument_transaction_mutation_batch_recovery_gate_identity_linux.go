//go:build linux

package govba

import (
	"fmt"
	"os"
	"syscall"
)

func validateHostArgumentTransactionMutationBatchRecoveryGateIdentityAtRoot(root string, expected os.FileInfo, name string, locked *os.File) error {
	dir, err := openVerifiedRecoveryRoot(root, expected)
	if err != nil {
		return err
	}
	defer dir.Close()

	fd, err := syscall.Openat(
		int(dir.Fd()),
		name,
		syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW|syscall.O_NONBLOCK,
		0,
	)
	if err != nil {
		return fmt.Errorf("govba: re-open recovery gate relative to root: %w", err)
	}
	current := os.NewFile(uintptr(fd), name)
	defer current.Close()

	openedInfo, err := locked.Stat()
	if err != nil {
		return err
	}
	currentInfo, err := current.Stat()
	if err != nil {
		return err
	}
	if !openedInfo.Mode().IsRegular() || !currentInfo.Mode().IsRegular() || !os.SameFile(openedInfo, currentInfo) {
		return fmt.Errorf("govba: recovery gate root entry no longer identifies the locked file")
	}
	return nil
}
