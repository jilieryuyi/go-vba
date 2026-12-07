//go:build windows && amd64

package runtime

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	nativeTypeLibOLEAut32 = syscall.NewLazyDLL("oleaut32.dll")
	nativeLoadRegTypeLibProc = nativeTypeLibOLEAut32.NewProc("LoadRegTypeLib")
	nativeSysFreeStringProc = nativeTypeLibOLEAut32.NewProc("SysFreeString")
)

// NativeAutomationTypeLibGUID is the Windows GUID ABI used by LoadRegTypeLib.
type NativeAutomationTypeLibGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

func (guid NativeAutomationTypeLibGUID) String() string {
	return fmt.Sprintf("{%08X-%04X-%04X-%02X%02X-%02X%02X%02X%02X%02X%02X}",
		guid.Data1, guid.Data2, guid.Data3, guid.Data4[0], guid.Data4[1],
		guid.Data4[2], guid.Data4[3], guid.Data4[4], guid.Data4[5], guid.Data4[6], guid.Data4[7])
}

// NativeAutomationTypeLibrary owns the ITypeLib reference returned by
// LoadRegTypeLib. All methods must be called from the COM apartment in which
// the reference was acquired. Close releases the reference exactly once.
type NativeAutomationTypeLibrary struct {
	mu sync.Mutex
	pointer uintptr
}

func LoadNativeAutomationTypeLibrary(guid NativeAutomationTypeLibGUID, major, minor uint16, lcid uint32) (*NativeAutomationTypeLibrary, error) {
	if err := nativeLoadRegTypeLibProc.Find(); err != nil {
		return nil, fmt.Errorf("load oleaut32 LoadRegTypeLib: %w", err)
	}
	var library uintptr
	hr, _, callErr := nativeLoadRegTypeLibProc.Call(
		uintptr(unsafe.Pointer(&guid)), uintptr(major), uintptr(minor),
		uintptr(lcid), uintptr(unsafe.Pointer(&library)))
	runtime.KeepAlive(&guid)
	if int32(hr) < 0 {
		return nil, fmt.Errorf("LoadRegTypeLib(%s, %d.%d, LCID %d) failed: HRESULT 0x%08X (%v)",
			guid.String(), major, minor, lcid, uint32(hr), callErr)
	}
	if library == 0 {
		return nil, errors.New("LoadRegTypeLib succeeded with a nil ITypeLib pointer")
	}
	return &NativeAutomationTypeLibrary{pointer: library}, nil
}

func (library *NativeAutomationTypeLibrary) lockPointer() (uintptr, func(), error) {
	if library == nil { return 0, nil, errors.New("ITypeLib is nil") }
	library.mu.Lock()
	if library.pointer == 0 {
		library.mu.Unlock()
		return 0, nil, errors.New("ITypeLib is closed")
	}
	return library.pointer, library.mu.Unlock, nil
}

// TypeInfoCount returns ITypeLib.GetTypeInfoCount.
func (library *NativeAutomationTypeLibrary) TypeInfoCount() (uint32, error) {
	pointer, unlock, err := library.lockPointer()
	if err != nil { return 0, err }
	defer unlock()
	vtable := *(*uintptr)(unsafe.Pointer(pointer))
	methods := *(*uintptr)(unsafe.Pointer(vtable + 3*unsafe.Sizeof(uintptr(0))))
	count, _, _ := syscall.SyscallN(methods, pointer)
	runtime.KeepAlive(library)
	return uint32(count), nil
}

// TypeInfo acquires an independently owned ITypeInfo reference by index.
// The returned handle must be closed by the caller.
func (library *NativeAutomationTypeLibrary) TypeInfo(index uint32) (*NativeAutomationTypeInfo, error) {
	pointer, unlock, err := library.lockPointer()
	if err != nil { return nil, err }
	defer unlock()
	vtable := *(*uintptr)(unsafe.Pointer(pointer))
	countMethod := *(*uintptr)(unsafe.Pointer(vtable + 3*unsafe.Sizeof(uintptr(0))))
	count, _, _ := syscall.SyscallN(countMethod, pointer)
	if index >= uint32(count) { return nil, fmt.Errorf("ITypeInfo index %d is out of range (count %d)", index, uint32(count)) }
	method := *(*uintptr)(unsafe.Pointer(vtable + 4*unsafe.Sizeof(uintptr(0))))
	var typeInfo uintptr
	hr, _, _ := syscall.SyscallN(method, pointer, uintptr(index), uintptr(unsafe.Pointer(&typeInfo)))
	runtime.KeepAlive(library)
	if int32(hr) < 0 { return nil, fmt.Errorf("ITypeLib.GetTypeInfo(%d) failed: HRESULT 0x%08X", index, uint32(hr)) }
	if typeInfo == 0 { return nil, fmt.Errorf("ITypeLib.GetTypeInfo(%d) returned nil", index) }
	return &NativeAutomationTypeInfo{pointer: typeInfo}, nil
}

// Close releases the owned ITypeLib reference. It is idempotent.
func (library *NativeAutomationTypeLibrary) Close() error {
	if library == nil { return nil }
	library.mu.Lock()
	pointer := library.pointer
	library.pointer = 0
	library.mu.Unlock()
	if pointer == 0 { return nil }
	nativeAutomationReleaseCOMPointer(pointer)
	runtime.KeepAlive(library)
	return nil
}


type nativeAutomationTypeAttrLayout struct {
	GUID NativeAutomationTypeLibGUID
	LCID uint32
	Reserved uint32
	ConstructorMemberID int32
	DestructorMemberID int32
	Schema uintptr
	InstanceSize uint32
	TypeKind int32
	FunctionCount uint16
	VariableCount uint16
	ImplementedTypeCount uint16
	VTableSize uint16
	Alignment uint16
	TypeFlags uint16
	MajorVersion uint16
	MinorVersion uint16
	AliasTypeDesc [16]byte
	IDLDesc [16]byte
}

// NativeAutomationTypeInfoMetadata is a copied, apartment-independent summary
// of TYPEATTR and ITypeInfo documentation. It contains no borrowed COM memory.
type NativeAutomationTypeInfoMetadata struct {
	GUID NativeAutomationTypeLibGUID
	TypeKind int32
	FunctionCount uint16
	VariableCount uint16
	ImplementedTypeCount uint16
	VTableSize uint16
	Alignment uint16
	TypeFlags uint16
	MajorVersion uint16
	MinorVersion uint16
	Name string
	Documentation string
	HelpContext uint32
	HelpFile string
}

func nativeAutomationCopyBSTR(pointer uintptr) string {
	if pointer == 0 { return "" }
	length, _, _ := procSysStringLen.Call(pointer)
	if length == 0 { return "" }
	units := unsafe.Slice((*uint16)(unsafe.Pointer(pointer)), int(length))
	return string(utf16.Decode(units))
}

func nativeAutomationFreeBSTR(pointer uintptr) {
	if pointer != 0 { nativeSysFreeStringProc.Call(pointer) }
}

// Metadata copies TYPEATTR and ITypeInfo documentation into Go-owned values.
// The TYPEATTR allocation is always returned with ReleaseTypeAttr, including
// when documentation retrieval fails.
func (info *NativeAutomationTypeInfo) Metadata() (NativeAutomationTypeInfoMetadata, error) {
	var result NativeAutomationTypeInfoMetadata
	if info == nil { return result, errors.New("ITypeInfo is nil") }
	info.mu.Lock()
	defer info.mu.Unlock()
	if info.pointer == 0 { return result, errors.New("ITypeInfo is closed") }
	pointer := info.pointer
	vtable := *(*uintptr)(unsafe.Pointer(pointer))
	getAttr := *(*uintptr)(unsafe.Pointer(vtable + 3*unsafe.Sizeof(uintptr(0))))
	releaseAttr := *(*uintptr)(unsafe.Pointer(vtable + 19*unsafe.Sizeof(uintptr(0))))
	var attrPointer uintptr
	hr, _, _ := syscall.SyscallN(getAttr, pointer, uintptr(unsafe.Pointer(&attrPointer)))
	runtime.KeepAlive(info)
	if int32(hr) < 0 { return result, fmt.Errorf("ITypeInfo.GetTypeAttr failed: HRESULT 0x%08X", uint32(hr)) }
	if attrPointer == 0 { return result, errors.New("ITypeInfo.GetTypeAttr returned nil TYPEATTR") }
	defer syscall.SyscallN(releaseAttr, pointer, attrPointer)
	attr := *(*nativeAutomationTypeAttrLayout)(unsafe.Pointer(attrPointer))
	result.GUID = attr.GUID
	result.TypeKind = attr.TypeKind
	result.FunctionCount = attr.FunctionCount
	result.VariableCount = attr.VariableCount
	result.ImplementedTypeCount = attr.ImplementedTypeCount
	result.VTableSize = attr.VTableSize
	result.Alignment = attr.Alignment
	result.TypeFlags = attr.TypeFlags
	result.MajorVersion = attr.MajorVersion
	result.MinorVersion = attr.MinorVersion

	getDocumentation := *(*uintptr)(unsafe.Pointer(vtable + 12*unsafe.Sizeof(uintptr(0))))
	var name, documentation, helpFile uintptr
	var helpContext uint32
	hr, _, _ = syscall.SyscallN(getDocumentation, pointer, ^uintptr(0),
		uintptr(unsafe.Pointer(&name)), uintptr(unsafe.Pointer(&documentation)),
		uintptr(unsafe.Pointer(&helpContext)), uintptr(unsafe.Pointer(&helpFile)))
	runtime.KeepAlive(info)
	if int32(hr) < 0 {
		nativeAutomationFreeBSTR(name)
		nativeAutomationFreeBSTR(documentation)
		nativeAutomationFreeBSTR(helpFile)
		return result, fmt.Errorf("ITypeInfo.GetDocumentation failed: HRESULT 0x%08X", uint32(hr))
	}
	result.Name = nativeAutomationCopyBSTR(name)
	result.Documentation = nativeAutomationCopyBSTR(documentation)
	result.HelpContext = helpContext
	result.HelpFile = nativeAutomationCopyBSTR(helpFile)
	nativeAutomationFreeBSTR(name)
	nativeAutomationFreeBSTR(documentation)
	nativeAutomationFreeBSTR(helpFile)
	return result, nil
}

// NativeAutomationTypeInfo owns an ITypeInfo reference returned by GetTypeInfo.
type NativeAutomationTypeInfo struct {
	mu sync.Mutex
	pointer uintptr
}

func (info *NativeAutomationTypeInfo) Close() error {
	if info == nil { return nil }
	info.mu.Lock()
	pointer := info.pointer
	info.pointer = 0
	info.mu.Unlock()
	if pointer == 0 { return nil }
	nativeAutomationReleaseCOMPointer(pointer)
	runtime.KeepAlive(info)
	return nil
}

func nativeAutomationReleaseCOMPointer(pointer uintptr) {
	if pointer == 0 { return }
	vtable := *(*uintptr)(unsafe.Pointer(pointer))
	release := *(*uintptr)(unsafe.Pointer(vtable + 2*unsafe.Sizeof(uintptr(0))))
	_, _, _ = syscall.SyscallN(release, pointer)
}
