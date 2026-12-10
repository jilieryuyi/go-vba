//go:build windows

package govba

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	recoveryLeaseKernel32 = syscall.NewLazyDLL("kernel32.dll")
	recoveryLeaseLockFileEx = recoveryLeaseKernel32.NewProc("LockFileEx")
)

const recoveryLeaseLockfileExclusive = 0x00000002
const recoveryLeaseLockfileFailImmediately = 0x00000001
const recoveryLeaseErrorLockViolation = syscall.Errno(33)

func tryLockHostArgumentTransactionMutationBatchRecoveryGate(file *os.File) (bool, error) {
	var overlapped syscall.Overlapped
	result, _, callErr := recoveryLeaseLockFileEx.Call(
		file.Fd(),
		recoveryLeaseLockfileExclusive|recoveryLeaseLockfileFailImmediately,
		0, 1, 0,
		uintptr(unsafe.Pointer(&overlapped)),
	)
	if result != 0 { return true, nil }
	if callErr == recoveryLeaseErrorLockViolation { return false, nil }
	if callErr == syscall.Errno(0) { return false, syscall.EINVAL }
	return false, callErr
}
