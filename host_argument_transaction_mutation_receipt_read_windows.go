//go:build windows

package govba

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Windows opens the journal relative to a pinned parent directory handle.
// FILE_OPEN_REPARSE_POINT in openHostArgumentTransactionStoreEntryAt prevents
// following a final-component reparse point, closing the Lstat/Open race.
func readHostArgumentTransactionReceiptJournalFile(path string) (data []byte, retErr error) {
	parent := filepath.Dir(path)
	name := filepath.Base(path)
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return nil, err
	}

	dir, err := openHostArgumentTransactionStoreDirectory(parent, nil)
	if err != nil {
		return nil, fmt.Errorf("govba: open receipt journal parent directory: %w", err)
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close receipt journal parent directory: %w", closeErr))
		}
	}()

	file, err := openHostArgumentTransactionStoreEntryAt(dir, name)
	if err != nil {
		return nil, fmt.Errorf("govba: open receipt journal without following reparse points: %w", err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close receipt journal: %w", closeErr))
		}
	}()

	var native syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &native); err != nil {
		return nil, fmt.Errorf("govba: inspect receipt journal handle: %w", err)
	}
	if native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 {
		return nil, fmt.Errorf("govba: receipt journal is not a regular file")
	}
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("govba: stat receipt journal handle: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: receipt journal is not a regular file")
	}
	data, err = readHostArgumentTransactionMutationReceiptFrame(file)
	if err != nil {
		return nil, fmt.Errorf("govba: read receipt journal: %w", err)
	}
	return data, nil
}
