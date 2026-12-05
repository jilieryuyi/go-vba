//go:build windows

package runtime

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	oleaut32              = syscall.NewLazyDLL("oleaut32.dll")
	procSysAllocStringLen = oleaut32.NewProc("SysAllocStringLen")
	procSysStringLen      = oleaut32.NewProc("SysStringLen")
	procSysFreeString     = oleaut32.NewProc("SysFreeString")
)

// NativeAutomationBSTR owns one native BSTR allocation. It is available only
// on Windows; use AutomationBSTR for portable UTF-16 data.
type NativeAutomationBSTR struct {
	mu  sync.Mutex
	ptr uintptr
	done bool
}

// AllocNativeAutomationBSTR allocates a BSTR with an explicit UTF-16 length.
// Embedded NUL code units are preserved by SysAllocStringLen.
func AllocNativeAutomationBSTR(value AutomationBSTR) (*NativeAutomationBSTR, error) {
	if err := value.ValidateLength(); err != nil {
		return nil, err
	}
	if err := procSysAllocStringLen.Find(); err != nil {
		return nil, err
	}
	var source uintptr
	if len(value.Units) > 0 {
		source = uintptr(unsafe.Pointer(&value.Units[0]))
	}
	ptr, _, callErr := procSysAllocStringLen.Call(source, uintptr(uint32(len(value.Units))))
	runtime.KeepAlive(value.Units)
	if ptr == 0 && len(value.Units) > 0 {
		if callErr != syscall.Errno(0) {
			return nil, fmt.Errorf("SysAllocStringLen: %w", callErr)
		}
		return nil, fmt.Errorf("SysAllocStringLen returned NULL")
	}
	return &NativeAutomationBSTR{ptr: ptr}, nil
}

// Pointer returns the native BSTR pointer for a synchronous native call.
// The caller must not free it or retain it beyond this value's lifetime.
func (value *NativeAutomationBSTR) Pointer() uintptr {
	if value == nil {
		return 0
	}
	value.mu.Lock()
	defer value.mu.Unlock()
	return value.ptr
}

// AutomationBSTR copies the full native BSTR payload using SysStringLen.
func (value *NativeAutomationBSTR) AutomationBSTR() (AutomationBSTR, error) {
	if value == nil {
		return AutomationBSTR{}, nil
	}
	value.mu.Lock()
	defer value.mu.Unlock()
	if value.done || value.ptr == 0 {
		return AutomationBSTR{}, nil
	}
	length, _, _ := procSysStringLen.Call(value.ptr)
	if uint64(length) > uint64(^uint(0)>>1) {
		return AutomationBSTR{}, fmt.Errorf("native BSTR length %d exceeds platform int limit", length)
	}
	units := make([]uint16, int(length))
	if length > 0 {
		native := unsafe.Slice((*uint16)(unsafe.Pointer(value.ptr)), int(length))
		copy(units, native)
	}
	return AutomationBSTR{Units: units}, nil
}

// Register adds this allocation to a resource scope. Close remains safe to
// call directly; the scope's later cleanup becomes an idempotent no-op.
func (value *NativeAutomationBSTR) Register(scope *AutomationResourceScope) error {
	if value == nil {
		return fmt.Errorf("nil native BSTR")
	}
	if scope == nil {
		return fmt.Errorf("nil Automation resource scope")
	}
	_, err := scope.Own(value.Close)
	return err
}

// Close releases the BSTR with SysFreeString. Repeated calls are harmless.
func (value *NativeAutomationBSTR) Close() error {
	if value == nil {
		return nil
	}
	value.mu.Lock()
	if value.done {
		value.mu.Unlock()
		return nil
	}
	if err := procSysFreeString.Find(); err != nil {
		value.mu.Unlock()
		return err
	}
	ptr := value.ptr
	value.ptr = 0
	value.done = true
	value.mu.Unlock()
	if ptr == 0 {
		return nil
	}
	procSysFreeString.Call(ptr)
	return nil
}

 
// TransferToVariant transfers this BSTR allocation to a native VARIANT. The
// caller must immediately store the returned pointer in a VT_BSTR VARIANTARG;
// VariantClear then becomes responsible for freeing it.
func (value *NativeAutomationBSTR) TransferToVariant() (uintptr, error) {
	if value == nil {
		return 0, fmt.Errorf("nil native BSTR")
	}
	value.mu.Lock()
	defer value.mu.Unlock()
	if value.done {
		return 0, fmt.Errorf("native BSTR is already closed or transferred")
	}
	ptr := value.ptr
	value.ptr = 0
	value.done = true
	return ptr, nil
}
