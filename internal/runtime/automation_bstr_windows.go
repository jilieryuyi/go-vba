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

// nativeSysFreeStringCall centralizes the only native BSTR release operation.
// The seam returns errors before ownership is relinquished, allowing callers
// to retain and retry the allocation if the DLL procedure cannot be resolved.
var nativeSysFreeStringCall = func(pointer uintptr) error {
	if pointer == 0 {
		return nil
	}
	if err := procSysFreeString.Find(); err != nil {
		return err
	}
	procSysFreeString.Call(pointer)
	return nil
}

// NativeAutomationBSTR owns one native BSTR allocation.
type NativeAutomationBSTR struct {
	mu   sync.Mutex
	ptr  uintptr
	done bool
}

// AllocNativeAutomationBSTR allocates a counted UTF-16 BSTR.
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

// Pointer returns the native BSTR pointer for a synchronous call.
func (value *NativeAutomationBSTR) Pointer() uintptr {
	if value == nil {
		return 0
	}
	value.mu.Lock()
	defer value.mu.Unlock()
	return value.ptr
}

// AutomationBSTR copies the full counted native BSTR payload.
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

// Register adds this allocation to a resource scope.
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
	ptr := value.ptr
	if err := nativeSysFreeStringCall(ptr); err != nil {
		value.mu.Unlock()
		return fmt.Errorf("SysFreeString: %w", err)
	}
	value.ptr = 0
	value.done = true
	value.mu.Unlock()
	return nil
}

// TransferToVariant transfers BSTR ownership to a native VARIANTARG.
// VariantClear becomes responsible for releasing the transferred allocation.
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
