//go:build windows

package govba

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
)

// readRecoveryLeaseMarkerAtRoot opens the marker relative to the verified
// directory handle. OPEN_REPARSE_POINT is used by the shared entry helper;
// the metadata checks below reject reparse points and directories.
func readRecoveryLeaseMarkerAtRoot(root string, expected os.FileInfo, name string) (data []byte, retErr error) {
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return nil, err
	}
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery marker directory: %w", closeErr))
		}
	}()

	file, err := openHostArgumentTransactionStoreEntryAt(dir, name)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery marker file: %w", closeErr))
		}
	}()

	var native syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &native); err != nil {
		return nil, err
	}
	if native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 {
		return nil, fmt.Errorf("govba: Windows recovery lease marker is not a regular non-reparse file")
	}
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: Windows recovery lease marker is not regular")
	}
	data, readErr := io.ReadAll(io.LimitReader(file, 64*1024+1))
	if readErr != nil {
		return nil, readErr
	}
	if len(data) > 64*1024 {
		return nil, fmt.Errorf("govba: recovery lease marker exceeds size limit")
	}
	return data, nil
}

// removeRecoveryEntryAtRoot marks the opened child handle for deletion. The
// handle was opened relative to the verified root with OPEN_REPARSE_POINT;
// unlink therefore cannot be redirected by replacing the root pathname.
func removeRecoveryEntryAtRoot(root string, expected os.FileInfo, name string, expectedData []byte) (retErr error) {
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return err
	}
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close recovery marker directory after removal: %w", closeErr))
		}
	}()

	file, err := openHostArgumentTransactionStoreEntryForCleanupAt(dir, name)
	if err != nil {
		return err
	}
	var native syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &native); err != nil {
		return closeWindowsTransactionStoreFileOnError(file, "inspect recovery entry before removal", err)
	}
	if native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 {
		return closeWindowsTransactionStoreFileOnError(file, "reject recovery entry before removal", fmt.Errorf("govba: recovery entry is not a regular non-reparse file"))
	}
	data, readErr := io.ReadAll(io.LimitReader(file, 64*1024+1))
	if readErr != nil || len(data) > 64*1024 || !bytes.Equal(data, expectedData) {
		if readErr == nil { readErr = fmt.Errorf("govba: recovery entry changed before removal") }
		return closeWindowsTransactionStoreFileOnError(file, "verify recovery entry before removal", readErr)
	}
	unlinkErr := unlinkHostArgumentTransactionStoreEntryAt(file)
	closeErr := file.Close()
	if unlinkErr != nil || closeErr != nil {
		return fmt.Errorf("govba: remove recovery entry %q: %w", name, errors.Join(unlinkErr, closeErr))
	}
	return nil
}
