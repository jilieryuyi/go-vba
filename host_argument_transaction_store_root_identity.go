package govba

import (
	"errors"
	"fmt"
	"os"
)

var (
	ErrHostArgumentTransactionStoreRootUnavailable = errors.New("govba: transaction store root directory is unavailable")
	ErrHostArgumentTransactionStoreRootReplaced = errors.New("govba: transaction store root directory identity changed")
)

// verifyHostArgumentTransactionStoreRoot compares the current directory entry
// with the directory identity captured when the store was opened. It performs
// filesystem I/O and is a preflight diagnostic, not a directory-handle sandbox.
func verifyHostArgumentTransactionStoreRoot(path string, opened os.FileInfo) error {
	if path == "" || opened == nil {
		return fmt.Errorf("%w: store root was not initialized", ErrInvalidHostArgumentTransaction)
	}
	current, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrHostArgumentTransactionStoreRootUnavailable, err)
	}
	if !current.IsDir() || !os.SameFile(opened, current) {
		return ErrHostArgumentTransactionStoreRootReplaced
	}
	return nil
}
