//go:build windows

package govba

import (
	"fmt"
	"os"
	"syscall"
)

// Windows file identity exposes the hard-link count through the file handle.
// Reject aliases so one journal cannot be opened under independent path locks.
func verifyHostArgumentTransactionWALSingleLink(file *os.File) error {
	if file == nil { return fmt.Errorf("%w: WAL file handle is unavailable", ErrHostArgumentTransactionWALPathReplaced) }
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &info); err != nil {
		return fmt.Errorf("govba: inspect WAL file identity: %w", err)
	}
	if info.NumberOfLinks != 1 {
		return fmt.Errorf("%w: WAL file must have exactly one hard link", ErrHostArgumentTransactionWALPathReplaced)
	}
	return nil
}
