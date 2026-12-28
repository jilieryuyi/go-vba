//go:build windows

package govba

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
)

func readRecoveryEpochFileAtRecoveryRoot(root string, expected os.FileInfo, name string) ([]byte, error) {
	return readRecoveryEpochFileAtRecoveryRootWithClose(root, expected, name,
		func(file *os.File) error { return file.Close() },
		func(dir *os.File) error { return dir.Close() },
	)
}

// The close callbacks preserve the production close order while allowing the
// Windows diagnostic test to identify which native handle close stops making
// progress. Production always supplies os.File.Close for both handles.
func readRecoveryEpochFileAtRecoveryRootWithClose(
	root string,
	expected os.FileInfo,
	name string,
	closeFile func(*os.File) error,
	closeDir func(*os.File) error,
) (data []byte, retErr error) {
	if closeFile == nil || closeDir == nil {
		return nil, fmt.Errorf("govba: Windows recovery epoch reader requires file and directory close operations")
	}
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return nil, err
	}
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := closeDir(dir); closeErr != nil {
			retErr = errors.Join(retErr, fmt.Errorf("govba: close Windows recovery epoch directory: %w", closeErr))
		}
	}()

	file, err := openHostArgumentTransactionStoreEntryAt(dir, name)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := closeFile(file); closeErr != nil {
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
	data, err = io.ReadAll(io.LimitReader(file, 9))
	if err != nil {
		return nil, err
	}
	return data, nil
}
