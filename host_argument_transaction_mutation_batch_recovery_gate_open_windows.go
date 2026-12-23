//go:build windows

package govba

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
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


// openHostArgumentTransactionMutationBatchRecoveryGateAtRoot opens or creates
// the gate entry relative to a verified directory handle. The returned gate
// handle deliberately omits FILE_SHARE_DELETE, preserving the cross-process
// lock identity while the gate is held even if the configured root is renamed.
func openHostArgumentTransactionMutationBatchRecoveryGateAtRoot(root string, expected os.FileInfo, name string) (*os.File, error) {
	return openWindowsRecoveryGateAtRoot(root, expected, name, 3) // FILE_OPEN_IF
}

func openWindowsRecoveryGateAtRoot(root string, expected os.FileInfo, name string, disposition uint32) (*os.File, error) {
	if err := validateHostArgumentTransactionStoreEntryName(name); err != nil {
		return nil, err
	}
	dir, err := openHostArgumentTransactionStoreDirectory(root, expected)
	if err != nil {
		return nil, err
	}
	defer dir.Close()

	wide, err := syscall.UTF16FromString(name)
	if err != nil {
		return nil, err
	}
	byteLength := (len(wide) - 1) * 2
	u := transactionStoreUnicodeString{Length: uint16(byteLength), MaximumLength: uint16(byteLength), Buffer: &wide[0]}
	oa := transactionStoreObjectAttributes{
		Length: uint32(unsafe.Sizeof(transactionStoreObjectAttributes{})),
		RootDirectory: dir.Fd(),
		ObjectName: &u,
		Attributes: transactionStoreObjCaseInsensitive,
	}
	var handle syscall.Handle
	var iosb transactionStoreIOStatusBlock
	const fileAttributeNormal = 0x80
	// Use explicit file rights rather than GENERIC_* masks at the native
	// boundary. The observed relative FILE_OPEN_IF call returned
	// STATUS_INVALID_PARAMETER; an exclusive FILE_CREATE followed by
	// FILE_OPEN on name collision preserves race-safe create-or-open behavior.
	// Keep the requested rights to the minimum needed for the lock file:
	// LockFileEx requires read or write access, and creation needs write data.
	// In particular, do not request WRITE_ATTRIBUTES here; this handle never
	// changes metadata, and the sibling transaction-store relative-open path
	// uses the narrower read-data/read-attributes/synchronize access set.
	const gateAccess = transactionStoreFileReadData |
		transactionStoreFileWriteData |
		transactionStoreFileReadAttributes |
		transactionStoreSynchronize
	const gateOptions = transactionStoreFileNonDirectory |
		transactionStoreFileSynchronous |
		transactionStoreOpenReparsePoint
	open := func(createDisposition uint32) error {
		status, _, _ := transactionStoreNtCreateFile.Call(
			uintptr(unsafe.Pointer(&handle)),
			gateAccess,
			uintptr(unsafe.Pointer(&oa)),
			uintptr(unsafe.Pointer(&iosb)),
			0,
			fileAttributeNormal,
			transactionStoreShareRead|transactionStoreShareWrite,
			uintptr(createDisposition),
			gateOptions,
			0,
			0,
		)
		runtime.KeepAlive(wide)
		runtime.KeepAlive(u)
		runtime.KeepAlive(oa)
		runtime.KeepAlive(&iosb)
		runtime.KeepAlive(&handle)
		return windowsTransactionStoreNativeCallError("NtCreateFile relative recovery gate", name, status, &iosb)
	}
	var openErr error
	if disposition == transactionStoreFileOpen {
		openErr = open(transactionStoreFileOpen)
	} else {
		openErr = open(transactionStoreFileCreate)
		if errors.Is(openErr, os.ErrExist) {
			openErr = open(transactionStoreFileOpen)
		}
	}
	if openErr != nil {
		return nil, openErr
	}
	file := os.NewFile(uintptr(handle), name)
	var native syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(handle, &native); err != nil {
		return nil, closeWindowsTransactionStoreFileOnError(file, "inspect recovery gate", err)
	}
	fileType, err := syscall.GetFileType(handle)
	if err != nil {
		return nil, closeWindowsTransactionStoreFileOnError(file, "inspect recovery gate type", err)
	}
	info, statErr := file.Stat()
	if statErr != nil {
		return nil, closeWindowsTransactionStoreFileOnError(file, "stat recovery gate", statErr)
	}
	if native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 ||
		fileType != recoveryGateFileTypeDisk || !info.Mode().IsRegular() {
		err := fmt.Errorf("govba: Windows recovery gate is not a regular non-reparse disk file")
		return nil, closeWindowsTransactionStoreFileOnError(file, "reject recovery gate", err)
	}
	return file, nil
}

// validateHostArgumentTransactionMutationBatchRecoveryGateIdentityAtRoot
// compares the locked handle with the gate entry resolved through the same
// verified directory identity, never by re-resolving the configured pathname.
func validateHostArgumentTransactionMutationBatchRecoveryGateIdentityAtRoot(root string, expected os.FileInfo, name string, locked *os.File) error {
	if locked == nil {
		return fmt.Errorf("govba: Windows recovery gate handle is required")
	}
	candidate, err := openWindowsRecoveryGateAtRoot(root, expected, name, transactionStoreFileOpen)
	if err != nil {
		return err
	}
	defer candidate.Close()
	lockedInfo, err := locked.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect locked Windows recovery gate: %w", err)
	}
	candidateInfo, err := candidate.Stat()
	if err != nil {
		return fmt.Errorf("govba: inspect current Windows recovery gate: %w", err)
	}
	if !os.SameFile(lockedInfo, candidateInfo) {
		return fmt.Errorf("govba: Windows recovery gate identity changed")
	}
	return nil
}
