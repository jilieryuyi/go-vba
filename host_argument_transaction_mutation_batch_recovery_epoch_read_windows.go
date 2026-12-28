//go:build windows

package govba

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
)

func readRecoveryEpochFileAtRecoveryRoot(root string, expected os.FileInfo, name string) (data []byte, retErr error) {
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return nil, err
	}
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := dir.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close Windows recovery epoch directory: %w", closeErr))
		}
	}()

	file, err := openHostArgumentTransactionStoreEntryAt(dir, name)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close Windows recovery epoch file: %w", closeErr))
		}
	}()

	var native syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &native); err != nil {
		return nil, err
	}
	if native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 {
		return nil, fmt.Errorf("govba: Windows recovery fencing epoch is not a regular non-reparse file")
	}
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("govba: Windows recovery fencing epoch is not regular")
	}
	data, err := io.ReadAll(io.LimitReader(file, 9))
	if err != nil {
		return nil, err
	}
	return data, nil
}
