//go:build windows

package govba

import (
	"fmt"
	"os"
	"syscall"
)

const (
	recoveryGateGenericRead          = 0x80000000
	recoveryGateGenericWrite         = 0x40000000
	recoveryGateShareRead            = 0x00000001
	recoveryGateShareWrite           = 0x00000002
	recoveryGateOpenAlways           = 4
	recoveryGateFileAttributeNormal  = 0x00000080
	recoveryGateFileFlagOpenReparse  = 0x00200000
	recoveryGateFileAttributeDir     = 0x00000010
	recoveryGateFileAttributeReparse = 0x00000400
	recoveryGateFileTypeDisk         = 1
)

// openHostArgumentTransactionMutationBatchRecoveryGateFile opens the directory
// entry itself, rather than following a reparse point. Omitting
// FILE_SHARE_DELETE prevents the gate name from being renamed or removed while
// this handle is open, so cooperating processes cannot split their locks by
// replacing the pathname during the critical section.
func openHostArgumentTransactionMutationBatchRecoveryGateFile(path string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil { return nil, err }
	handle, err := syscall.CreateFile(
		name,
		recoveryGateGenericRead|recoveryGateGenericWrite,
		recoveryGateShareRead|recoveryGateShareWrite,
		nil,
		recoveryGateOpenAlways,
		recoveryGateFileAttributeNormal|recoveryGateFileFlagOpenReparse,
		0,
	)
	if err != nil { return nil, err }
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(handle, &info); err != nil {
		_ = syscall.CloseHandle(handle)
		return nil, fmt.Errorf("govba: inspect Windows recovery gate handle: %w", err)
	}
	fileType, typeErr := syscall.GetFileType(handle)
	if typeErr != nil {
		_ = syscall.CloseHandle(handle)
		return nil, fmt.Errorf("govba: inspect Windows recovery gate type: %w", typeErr)
	}
	if info.FileAttributes&(recoveryGateFileAttributeReparse|recoveryGateFileAttributeDir) != 0 || fileType != recoveryGateFileTypeDisk {
		_ = syscall.CloseHandle(handle)
		return nil, fmt.Errorf("govba: Windows recovery gate is not a regular non-reparse disk file")
	}
	return os.NewFile(uintptr(handle), path), nil
}
