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

	// Read and verify through a read-only handle. Requesting DELETE and
	// FILE_READ_DATA on the same Windows handle is not portable across ACL
	// providers (notably Cygwin-backed temp directories): the delete-capable
	// handle may be granted deletion but deny ReadFile. Pin the file identity
	// with the read handle, then reopen it with DELETE-only access and compare
	// identities before unlinking.
	readFile, err := openHostArgumentTransactionStoreEntryAt(dir, name)
	if err != nil {
		return err
	}
	var native syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(readFile.Fd()), &native); err != nil {
		return closeWindowsTransactionStoreFileOnError(readFile, "inspect recovery entry before removal", err)
	}
	if native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 {
		return closeWindowsTransactionStoreFileOnError(readFile, "reject recovery entry before removal", fmt.Errorf("govba: recovery entry is not a regular non-reparse file"))
	}
	readInfo, statErr := readFile.Stat()
	data, readErr := io.ReadAll(io.LimitReader(readFile, 64*1024+1))
	readCloseErr := readFile.Close()
	if statErr != nil || readErr != nil || readCloseErr != nil {
		return fmt.Errorf("govba: inspect recovery entry before removal: %w", errors.Join(statErr, readErr, readCloseErr))
	}
	if !readInfo.Mode().IsRegular() || len(data) > 64*1024 || !bytes.Equal(data, expectedData) {
		return fmt.Errorf("govba: recovery entry changed before removal")
	}

	file, err := openHostArgumentTransactionStoreEntryForCleanupAt(dir, name)
	if err != nil {
		return err
	}
	var deleteNative syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &deleteNative); err != nil {
		return closeWindowsTransactionStoreFileOnError(file, "inspect recovery entry delete handle", err)
	}
	if deleteNative.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 {
		return closeWindowsTransactionStoreFileOnError(file, "reject recovery delete handle", fmt.Errorf("govba: recovery entry is not a regular non-reparse file"))
	}
	deleteInfo, statErr := file.Stat()
	if statErr != nil {
		return closeWindowsTransactionStoreFileOnError(file, "stat recovery delete handle", statErr)
	}
	if !deleteInfo.Mode().IsRegular() || !os.SameFile(readInfo, deleteInfo) {
		return closeWindowsTransactionStoreFileOnError(file, "verify recovery delete handle identity", fmt.Errorf("govba: recovery entry identity changed before removal"))
	}
	unlinkErr := unlinkHostArgumentTransactionStoreEntryAt(file)
	closeErr := file.Close()
	if unlinkErr != nil || closeErr != nil {
		return fmt.Errorf("govba: remove recovery entry %q: %w", name, errors.Join(unlinkErr, closeErr))
	}
	return nil
}
