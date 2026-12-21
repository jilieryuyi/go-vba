//go:build darwin || freebsd || openbsd || netbsd || dragonfly

package govba

import (
	"fmt"
	"os"
	"syscall"
)

// These Unix platforms expose the inode hard-link count in Stat_t. Reject
// aliases so one journal cannot be opened under independent path locks.
func verifyHostArgumentTransactionWALSingleLink(file *os.File) error {
	if file == nil {
		return fmt.Errorf("%w: WAL file handle is unavailable", ErrHostArgumentTransactionWALPathReplaced)
	}
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect WAL link count: %w", err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 {
		return fmt.Errorf("%w: WAL file must have exactly one hard link", ErrHostArgumentTransactionWALPathReplaced)
	}
	return nil
}
