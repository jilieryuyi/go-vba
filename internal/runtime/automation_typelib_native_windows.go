//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/big"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/jilieryuyi/go-vba/internal/typelib"
)

var (
	nativeTypeLibOLEAut32 = syscall.NewLazyDLL("oleaut32.dll")
	nativeLoadRegTypeLibProc = nativeTypeLibOLEAut32.NewProc("LoadRegTypeLib")
	nativeLoadRegTypeLibCall = func(guid, major, minor, lcid, output uintptr) (uintptr, uintptr, error) {
		return nativeLoadRegTypeLibProc.Call(guid, major, minor, lcid, output)
	}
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
type nativeAutomationTypeLibraryCloseAttempt struct {
	done chan struct{}
	err  error
}

type NativeAutomationTypeLibrary struct {
	mu           sync.Mutex
	pointer      uintptr
	closeAttempt *nativeAutomationTypeLibraryCloseAttempt
}

func LoadNativeAutomationTypeLibrary(guid NativeAutomationTypeLibGUID, major, minor uint16, lcid uint32) (*NativeAutomationTypeLibrary, error) {
	if err := nativeLoadRegTypeLibProc.Find(); err != nil {
		return nil, fmt.Errorf("load oleaut32 LoadRegTypeLib: %w", err)
	}
	var library uintptr
	hr, _, callErr := nativeLoadRegTypeLibCall(
		uintptr(unsafe.Pointer(&guid)), uintptr(major), uintptr(minor),
		uintptr(lcid), uintptr(unsafe.Pointer(&library)))
	runtime.KeepAlive(&guid)
	if int32(hr) < 0 {
		failure := fmt.Errorf("LoadRegTypeLib(%s, %d.%d, LCID %d) failed: HRESULT 0x%08X (%v)",
			guid.String(), major, minor, lcid, uint32(hr), callErr)
		if library != 0 {
			if releaseErr := nativeAutomationReleaseCOMPointer(library); releaseErr != nil {
				return nil, errors.Join(failure, fmt.Errorf("release unexpected ITypeLib output: %w", releaseErr))
			}
		}
		return nil, failure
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
// nativeAutomationTypeLibMethod validates an ITypeLib object and one vtable
// entry before invoking a method. A nil slot is a malformed COM implementation;
// checking it avoids an indirect call through a null function pointer.
func nativeAutomationTypeLibMethod(pointer uintptr, slot uintptr, label string) (uintptr, error) {
	if pointer == 0 {
		return 0, errors.New("ITypeLib pointer is nil")
	}
	vtable := *(*uintptr)(unsafe.Pointer(pointer))
	if vtable == 0 {
		return 0, errors.New("ITypeLib vtable is nil")
	}
	entrySize := unsafe.Sizeof(uintptr(0))
	if slot > (^uintptr(0))/entrySize {
		return 0, fmt.Errorf("ITypeLib %s vtable slot overflows uintptr", label)
	}
	offset := slot * entrySize
	if offset > (^uintptr(0))-vtable {
		return 0, fmt.Errorf("ITypeLib %s vtable address overflows uintptr", label)
	}
	method := *(*uintptr)(unsafe.Pointer(vtable + offset))
	if method == 0 {
		return 0, fmt.Errorf("ITypeLib %s vtable method is nil", label)
	}
	return method, nil
}

func (library *NativeAutomationTypeLibrary) TypeInfoCount() (uint32, error) {
	pointer, unlock, err := library.lockPointer()
	if err != nil { return 0, err }
	defer unlock()
	method, err := nativeAutomationTypeLibMethod(pointer, 3, "GetTypeInfoCount")
	if err != nil {
		return 0, err
	}
	count, _, _ := syscall.SyscallN(method, pointer)
	runtime.KeepAlive(library)
	return uint32(count), nil
}

// TypeInfo acquires an independently owned ITypeInfo reference by index.
// The returned handle must be closed by the caller.
func (library *NativeAutomationTypeLibrary) TypeInfo(index uint32) (*NativeAutomationTypeInfo, error) {
	pointer, unlock, err := library.lockPointer()
	if err != nil { return nil, err }
	defer unlock()
	countMethod, err := nativeAutomationTypeLibMethod(pointer, 3, "GetTypeInfoCount")
	if err != nil {
		return nil, err
	}
	count, _, _ := syscall.SyscallN(countMethod, pointer)
	if index >= uint32(count) { return nil, fmt.Errorf("ITypeInfo index %d is out of range (count %d)", index, uint32(count)) }
	method, err := nativeAutomationTypeLibMethod(pointer, 4, "GetTypeInfo")
	if err != nil {
		return nil, err
	}
	var typeInfo uintptr
	hr, _, _ := syscall.SyscallN(method, pointer, uintptr(index), uintptr(unsafe.Pointer(&typeInfo)))
	runtime.KeepAlive(library)
	if int32(hr) < 0 {
		failure := fmt.Errorf("ITypeLib.GetTypeInfo(%d) failed: HRESULT 0x%08X", index, uint32(hr))
		if typeInfo != 0 {
			if releaseErr := nativeAutomationReleaseCOMPointer(typeInfo); releaseErr != nil {
				return nil, errors.Join(failure, fmt.Errorf("release unexpected ITypeInfo output: %w", releaseErr))
			}
		}
		return nil, failure
	}
	if typeInfo == 0 { return nil, fmt.Errorf("ITypeLib.GetTypeInfo(%d) returned nil", index) }
	return &NativeAutomationTypeInfo{pointer: typeInfo}, nil
}

// Close releases the owned ITypeLib reference. It is idempotent.
func (library *NativeAutomationTypeLibrary) Close() error {
	if library == nil {
		return nil
	}
	library.mu.Lock()
	if attempt := library.closeAttempt; attempt != nil {
		library.mu.Unlock()
		<-attempt.done
		return attempt.err
	}
	pointer := library.pointer
	if pointer == 0 {
		library.mu.Unlock()
		return nil
	}
	attempt := &nativeAutomationTypeLibraryCloseAttempt{done: make(chan struct{})}
	library.closeAttempt = attempt
	// Hide the pointer from other methods while Release runs outside the lock.
	library.pointer = 0
	library.mu.Unlock()

	// A failed Release restores ownership so the caller can retry.
	err := releaseNativeAutomationInterface(pointer)
	runtime.KeepAlive(library)

	library.mu.Lock()
	if err != nil && library.pointer == 0 {
		library.pointer = pointer
	}
	attempt.err = err
	library.closeAttempt = nil
	close(attempt.done)
	library.mu.Unlock()
	return err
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
	// BaseType and BaseTypeLibrary describe the target of a TKIND_ALIAS
	// (TypeKind 6) type info; they stay empty for every other kind.
	BaseType string
	BaseTypeLibrary *typelib.Identity
}

func nativeAutomationCopyBSTR(pointer uintptr) string {
	if pointer == 0 { return "" }
	length, _, _ := procSysStringLen.Call(pointer)
	if length == 0 { return "" }
	units := unsafe.Slice((*uint16)(unsafe.Pointer(pointer)), int(length))
	return string(utf16.Decode(units))
}

// NativeAutomationBSTRReleaseError retains BSTR free obligations when
// SysFreeString cannot complete, allowing callers to retry cleanup.
type NativeAutomationBSTRReleaseError struct {
	Cause   error
	Cleanup *AutomationResourceScope
}

func (err *NativeAutomationBSTRReleaseError) Error() string {
	if err == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%v (BSTR release remains pending)", err.Cause)
}

func (err *NativeAutomationBSTRReleaseError) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.Cause
}

func (err *NativeAutomationBSTRReleaseError) RetryCleanup() error {
	if err == nil || err.Cleanup == nil {
		return nil
	}
	return err.Cleanup.Close()
}

func nativeAutomationReleaseBSTRs(pointers ...uintptr) error {
	var cleanup AutomationResourceScope
	for _, pointer := range pointers {
		if pointer == 0 {
			continue
		}
		current := pointer
		if _, err := cleanup.Own(func() error {
			return runNativeAutomationCallback("SysFreeString", func() error {
				if err := nativeSysFreeStringCall(current); err != nil {
					return err
				}
				runtime.KeepAlive(current)
				return nil
			})
		}); err != nil {
			return &NativeAutomationBSTRReleaseError{
				Cause: fmt.Errorf("register SysFreeString cleanup: %w", err), Cleanup: &cleanup,
			}
		}
	}
	if err := cleanup.Close(); err != nil {
		return &NativeAutomationBSTRReleaseError{
			Cause: fmt.Errorf("SysFreeString: %w", err), Cleanup: &cleanup,
		}
	}
	return nil
}

// NativeAutomationTypeInfoDescriptorReleaseError retains a descriptor cleanup
// obligation when ReleaseTypeAttr/ReleaseFuncDesc/ReleaseVarDesc cannot finish.
type NativeAutomationTypeInfoDescriptorReleaseError struct {
	Cause   error
	Cleanup *AutomationResourceScope
}

func (err *NativeAutomationTypeInfoDescriptorReleaseError) Error() string {
	if err == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%v (ITypeInfo descriptor release remains pending)", err.Cause)
}

func (err *NativeAutomationTypeInfoDescriptorReleaseError) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.Cause
}

// RetryCleanup retries the exact descriptor Release call retained by Cleanup.
func (err *NativeAutomationTypeInfoDescriptorReleaseError) RetryCleanup() error {
	if err == nil || err.Cleanup == nil {
		return nil
	}
	return err.Cleanup.Close()
}

var nativeTypeInfoDescriptorReleaseCall = func(function, infoPointer, descriptorPointer uintptr) {
	syscall.SyscallN(function, infoPointer, descriptorPointer)
}

func nativeAutomationReleaseTypeInfoDescriptor(function, infoPointer, descriptorPointer uintptr, method string) error {
	if descriptorPointer == 0 {
		return nil
	}
	// A failed descriptor Release can outlive the caller's ITypeInfo wrapper.
	// Hold an independent COM reference until the descriptor cleanup succeeds,
	// so RetryCleanup never calls through a pointer the caller has already closed.
	if err := addRefNativeAutomationInterface(infoPointer); err != nil {
		retainErr := fmt.Errorf("retain ITypeInfo for %s cleanup: %w", method, err)
		releaseErr := runNativeAutomationCallback("ITypeInfo."+method, func() error {
			nativeTypeInfoDescriptorReleaseCall(function, infoPointer, descriptorPointer)
			return nil
		})
		runtime.KeepAlive(infoPointer)
		return errors.Join(retainErr, releaseErr)
	}
	var cleanup AutomationResourceScope
	descriptorReleased := false
	if _, err := cleanup.Own(func() error {
		if !descriptorReleased {
			if releaseErr := runNativeAutomationCallback("ITypeInfo."+method, func() error {
				nativeTypeInfoDescriptorReleaseCall(function, infoPointer, descriptorPointer)
				return nil
			}); releaseErr != nil {
				return releaseErr
			}
			descriptorReleased = true
		}
		// Release the extra ITypeInfo reference only after the descriptor is
		// released. If this Release panics, retry skips the already-freed descriptor.
		return releaseNativeAutomationInterface(infoPointer)
	}); err != nil {
		_ = releaseNativeAutomationInterface(infoPointer)
		return &NativeAutomationTypeInfoDescriptorReleaseError{
			Cause: fmt.Errorf("register ITypeInfo.%s cleanup: %w", method, err), Cleanup: &cleanup,
		}
	}
	if err := cleanup.Close(); err != nil {
		runtime.KeepAlive(infoPointer)
		return &NativeAutomationTypeInfoDescriptorReleaseError{
			Cause: fmt.Errorf("ITypeInfo.%s: %w", method, err), Cleanup: &cleanup,
		}
	}
	runtime.KeepAlive(infoPointer)
	return nil
}

// Metadata copies TYPEATTR and ITypeInfo documentation into Go-owned values.
// The TYPEATTR allocation is always returned with ReleaseTypeAttr, including
// when documentation retrieval fails.
func (info *NativeAutomationTypeInfo) Metadata() (NativeAutomationTypeInfoMetadata, error) {
	return info.metadataWithDepth(0)
}

// metadataWithDepth carries the reference depth across GetRefTypeInfo calls.
// A new ITypeInfo wrapper is created for each COM reference, so pointer or
// mutex identity alone cannot detect cyclic alias graphs.
func (info *NativeAutomationTypeInfo) metadataWithDepth(depth int) (result NativeAutomationTypeInfoMetadata, retErr error) {
	if err := nativeAutomationValidateTypeInfoDepth(depth); err != nil {
		return result, err
	}
	if info == nil { return result, errors.New("ITypeInfo is nil") }
	info.mu.Lock()
	defer info.mu.Unlock()
	if info.pointer == 0 { return result, errors.New("ITypeInfo is closed") }
	pointer := info.pointer
	getAttr, err := nativeAutomationTypeInfoMethod(pointer, 3, "GetTypeAttr")
	if err != nil { return result, err }
	releaseAttr, err := nativeAutomationTypeInfoMethod(pointer, 19, "ReleaseTypeAttr")
	if err != nil { return result, err }
	var attrPointer uintptr
	hr, _, _ := syscall.SyscallN(getAttr, pointer, uintptr(unsafe.Pointer(&attrPointer)))
	runtime.KeepAlive(info)
	if int32(hr) < 0 {
		failure := fmt.Errorf("ITypeInfo.GetTypeAttr failed: HRESULT 0x%08X", uint32(hr))
		if attrPointer != 0 {
			if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseAttr, pointer, attrPointer, "ReleaseTypeAttr"); releaseErr != nil {
				failure = errors.Join(failure, releaseErr)
			}
		}
		return result, failure
	}
	if attrPointer == 0 { return result, errors.New("ITypeInfo.GetTypeAttr returned nil TYPEATTR") }
	if err := nativeAutomationValidateDescriptorPointer(attrPointer, unsafe.Alignof(nativeAutomationTypeAttrLayout{}), "TYPEATTR"); err != nil {
		if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseAttr, pointer, attrPointer, "ReleaseTypeAttr"); releaseErr != nil {
			return result, errors.Join(err, releaseErr)
		}
		return result, err
	}
	defer func() {
		if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseAttr, pointer, attrPointer, "ReleaseTypeAttr"); releaseErr != nil {
			retErr = errors.Join(retErr, releaseErr)
		}
	}()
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
	if attr.TypeKind == 6 {
		aliasDesc := *(*nativeAutomationTypeDescLayout)(unsafe.Pointer(&attr.AliasTypeDesc[0]))
		resolved, resolveErr := info.resolveTypeDescLockedAtDepth(aliasDesc, depth)
		if resolveErr != nil { return result, fmt.Errorf("TYPEATTR alias target: %w", resolveErr) }
		result.BaseType = resolved.Type
		result.BaseTypeLibrary = resolved.TypeLibrary
	}

	getDocumentation, err := nativeAutomationTypeInfoMethod(pointer, 12, "GetDocumentation")
	if err != nil { return result, err }
	var name, documentation, helpFile uintptr
	var helpContext uint32
	hr, _, _ = syscall.SyscallN(getDocumentation, pointer, ^uintptr(0),
		uintptr(unsafe.Pointer(&name)), uintptr(unsafe.Pointer(&documentation)),
		uintptr(unsafe.Pointer(&helpContext)), uintptr(unsafe.Pointer(&helpFile)))
	runtime.KeepAlive(info)
	defer func() {
		if releaseErr := nativeAutomationReleaseBSTRs(name, documentation, helpFile); releaseErr != nil {
			retErr = errors.Join(retErr, releaseErr)
		}
	}()
	if int32(hr) < 0 {
		return result, fmt.Errorf("ITypeInfo.GetDocumentation failed: HRESULT 0x%08X", uint32(hr))
	}
	result.Name = nativeAutomationCopyBSTR(name)
	result.Documentation = nativeAutomationCopyBSTR(documentation)
	result.HelpContext = helpContext
	result.HelpFile = nativeAutomationCopyBSTR(helpFile)
	return result, nil
}


// NativeAutomationParameterMetadata is a copied FUNCDESC parameter summary.
type NativeAutomationParameterMetadata struct {
	Name string
	VARTYPE uint16
	Type string
	TypeLibrary *typelib.Identity
	Flags uint16
	HasDefault bool
	Default *typelib.AutomationValue
}

// NativeAutomationFunctionMetadata is a copied FUNCDESC summary. It contains
// no pointers into the COM-owned descriptor.
type NativeAutomationFunctionMetadata struct {
	Name string
	HelpString string
	MemberID int32
	FunctionKind int32
	InvokeKind int32
	CallingConvention int32
	FunctionFlags uint16
	OptionalParameterCount int16
	VTableOffset int16
	ReturnVARTYPE uint16
	ReturnType string
	ReturnTypeLibrary *typelib.Identity
	Parameters []NativeAutomationParameterMetadata
}

type nativeAutomationTypeDescLayout struct {
	Union uintptr
	VARTYPE uint16
	_ [6]byte
}

type NativeAutomationTypeDescMetadata struct {
	VARTYPE uint16
	Type string
	TypeLibrary *typelib.Identity
	ByPointer bool
	ArrayDimensions uint16
}

type nativeAutomationArrayBoundLayout struct {
	Elements uint32
	LowerBound int32
}

type nativeAutomationArrayDescLayout struct {
	Element nativeAutomationTypeDescLayout
	Dimensions uint16
	_ [2]byte
	Bounds [1]nativeAutomationArrayBoundLayout
}

 // nativeAutomationArrayBounds validates flexible-array address arithmetic
 // before exposing the ARRAYDESC bounds stored after its fixed header.
 func nativeAutomationArrayBounds(pointer uintptr, dimensions uint16) ([]nativeAutomationArrayBoundLayout, error) {
 	if dimensions == 0 || dimensions > 32 {
 		return nil, fmt.Errorf("CARRAY has invalid dimension count %d", dimensions)
 	}
 	headerSize := uintptr(unsafe.Offsetof(nativeAutomationArrayDescLayout{}.Bounds))
 	boundSize := unsafe.Sizeof(nativeAutomationArrayBoundLayout{})
 	maximum := ^uintptr(0)
 	if pointer == 0 || pointer > maximum-headerSize {
 		return nil, errors.New("ARRAYDESC bounds address overflows uintptr")
 	}
 	boundsPointer := pointer + headerSize
 	count := uintptr(dimensions)
 	if count > (maximum-boundsPointer)/boundSize {
 		return nil, errors.New("ARRAYDESC bounds range overflows uintptr")
 	}
 	return unsafe.Slice((*nativeAutomationArrayBoundLayout)(unsafe.Pointer(boundsPointer)), int(dimensions)), nil
 }

// nativeAutomationContainingLibrary copies the containing TypeLib identity
// from an independently owned ITypeInfo reference.
// nativeAutomationReadOwnedResource scopes a temporary native reference. A
// failed/panicking read gets one best-effort fallback release; after the read
// returns, the normal release is attempted exactly once, even if it panics.
func nativeAutomationReadOwnedResource[T any](
	read func() (T, error),
	closeResource func() error,
) (value T, readErr, closeErr error) {
	completedRead := false
	defer func() {
		if !completedRead { _ = closeResource() }
	}()
	value, readErr = read()
	completedRead = true
	closeErr = closeResource()
	return value, readErr, closeErr
}

func nativeAutomationContainingLibrary(info *NativeAutomationTypeInfo) (*typelib.Identity, error) {
	if info == nil { return nil, errors.New("referenced ITypeInfo is nil") }
	info.mu.Lock()
	defer info.mu.Unlock()
	if info.pointer == 0 { return nil, errors.New("referenced ITypeInfo is closed") }
	pointer := info.pointer
	method, err := nativeAutomationTypeInfoMethod(pointer, 18, "GetContainingTypeLib")
	if err != nil { return nil, err }
	var libraryPointer uintptr
	var index uint32
	hr, _, _ := syscall.SyscallN(method, pointer,
		uintptr(unsafe.Pointer(&libraryPointer)), uintptr(unsafe.Pointer(&index)))
	runtime.KeepAlive(info)
	if int32(hr) < 0 {
		failure := fmt.Errorf("ITypeInfo.GetContainingTypeLib failed: HRESULT 0x%08X", uint32(hr))
		if libraryPointer != 0 {
			if releaseErr := nativeAutomationReleaseCOMPointer(libraryPointer); releaseErr != nil {
				return nil, errors.Join(failure, fmt.Errorf("release unexpected ITypeLib output: %w", releaseErr))
			}
		}
		return nil, failure
	}
	if libraryPointer == 0 { return nil, errors.New("GetContainingTypeLib returned nil ITypeLib") }
	library := &NativeAutomationTypeLibrary{pointer: libraryPointer}
	metadata, err, closeErr := nativeAutomationReadOwnedResource(library.Metadata, library.Close)
	if err != nil {
		if closeErr != nil { return nil, errors.Join(err, fmt.Errorf("release containing ITypeLib: %w", closeErr)) }
		return nil, err
	}
	if closeErr != nil { return nil, fmt.Errorf("release containing ITypeLib: %w", closeErr) }
	identity := nativeAutomationPortableLibraryIdentity(metadata)
	return &identity, nil
}

func nativeAutomationValidateDescriptorCount(count uint16, label string) error {
	const maxNativeAutomationDescriptors = 4096
	if count > maxNativeAutomationDescriptors {
		return fmt.Errorf("%s count %d exceeds limit %d", label, count, maxNativeAutomationDescriptors)
	}
	return nil
}

func nativeAutomationValidateDescriptorPointer(pointer uintptr, alignment uintptr, label string) error {
	if pointer == 0 {
		return fmt.Errorf("%s pointer is nil", label)
	}
	if alignment == 0 || pointer%alignment != 0 {
		return fmt.Errorf("%s pointer 0x%X is not aligned to %d bytes", label, pointer, alignment)
	}
	return nil
}

func nativeAutomationValidateTypeInfoDepth(depth int) error {
	if depth < 0 {
		return fmt.Errorf("negative TypeInfo reference depth %d", depth)
	}
	if depth > 32 {
		return errors.New("TypeInfo reference nesting exceeds 32 levels")
	}
	return nil
}

// nativeAutomationResolveTypeDesc resolves nested TYPEDESC forms. The caller
// owns the source ITypeInfo and must hold its mutex for the duration.
func nativeAutomationResolveTypeDesc(pointer uintptr, descriptor nativeAutomationTypeDescLayout, depth int) (NativeAutomationTypeDescMetadata, error) {
	const (
		vtPointer = 26
		vtSafeArray = 27
		vtCArray = 28
		vtUserDefined = 29
	)
	if err := nativeAutomationValidateTypeInfoDepth(depth); err != nil {
		return NativeAutomationTypeDescMetadata{}, fmt.Errorf("TYPEDESC: %w", err)
	}
	// TYPEDESC uses VT_PTR / VT_SAFEARRAY / VT_CARRAY for indirection and
	// arrays. Modifier bits (VT_VECTOR, VT_ARRAY, VT_BYREF, VT_RESERVED)
	// are not valid substitutes here; masking them would silently change
	// the descriptor's declared representation.
	if modifiers := descriptor.VARTYPE &^ uint16(0x0fff); modifiers != 0 {
		return NativeAutomationTypeDescMetadata{}, fmt.Errorf("TYPEDESC VARTYPE 0x%04X contains unsupported modifier bits 0x%04X", descriptor.VARTYPE, modifiers)
	}
	result := NativeAutomationTypeDescMetadata{VARTYPE: descriptor.VARTYPE}
	base := descriptor.VARTYPE & 0x0fff
	switch base {
	case vtPointer, vtSafeArray:
		if err := nativeAutomationValidateDescriptorPointer(
			descriptor.Union, unsafe.Alignof(nativeAutomationTypeDescLayout{}), "nested TYPEDESC",
		); err != nil {
			return result, fmt.Errorf("TYPEDESC VARTYPE %d: %w", base, err)
		}
		nested := *(*nativeAutomationTypeDescLayout)(unsafe.Pointer(descriptor.Union))
		resolved, err := nativeAutomationResolveTypeDesc(pointer, nested, depth+1)
		if err != nil { return result, err }
		result = resolved
		result.VARTYPE = descriptor.VARTYPE
		if base == vtPointer {
			result.ByPointer = true
			result.Type += "*"
		} else {
			result.ArrayDimensions++
			result.Type += "[]"
		}
		return result, nil
	case vtCArray:
		if err := nativeAutomationValidateDescriptorPointer(
			descriptor.Union, unsafe.Alignof(nativeAutomationArrayDescLayout{}), "ARRAYDESC",
		); err != nil {
			return result, fmt.Errorf("CARRAY TYPEDESC: %w", err)
		}
		array := *(*nativeAutomationArrayDescLayout)(unsafe.Pointer(descriptor.Union))
		if _, boundsErr := nativeAutomationArrayBounds(descriptor.Union, array.Dimensions); boundsErr != nil {
			return result, boundsErr
		}
		resolved, err := nativeAutomationResolveTypeDesc(pointer, array.Element, depth+1)
		if err != nil { return result, err }
		result = resolved
		result.VARTYPE = descriptor.VARTYPE
		result.ArrayDimensions = array.Dimensions
		for i := uint16(0); i < array.Dimensions; i++ { result.Type += "[]" }
		return result, nil
	case vtUserDefined:
		// HREFTYPE is an opaque 32-bit token, not a pointer; zero is not
		// interpreted as a null pointer here.
		getRefTypeInfo, methodErr := nativeAutomationTypeInfoMethod(pointer, 14, "GetRefTypeInfo")
		if methodErr != nil { return result, methodErr }
		var referenced uintptr
		hr, _, _ := syscall.SyscallN(getRefTypeInfo, pointer, descriptor.Union, uintptr(unsafe.Pointer(&referenced)))
		if int32(hr) < 0 {
			failure := fmt.Errorf("ITypeInfo.GetRefTypeInfo failed: HRESULT 0x%08X", uint32(hr))
			if referenced != 0 {
				if releaseErr := nativeAutomationReleaseCOMPointer(referenced); releaseErr != nil {
					return result, errors.Join(failure, fmt.Errorf("release unexpected referenced ITypeInfo: %w", releaseErr))
				}
			}
			return result, failure
		}
		if referenced == 0 { return result, errors.New("GetRefTypeInfo returned nil ITypeInfo") }
		child := &NativeAutomationTypeInfo{pointer: referenced}
		resolved, metaErr, closeErr := nativeAutomationReadOwnedResource(
			func() (struct { metadata NativeAutomationTypeInfoMetadata; identity *typelib.Identity }, error) {
				metadata, readErr := child.metadataWithDepth(depth + 1)
				if readErr != nil { return struct { metadata NativeAutomationTypeInfoMetadata; identity *typelib.Identity }{}, readErr }
				identity, identityErr := nativeAutomationContainingLibrary(child)
				return struct { metadata NativeAutomationTypeInfoMetadata; identity *typelib.Identity }{metadata: metadata, identity: identity}, identityErr
			},
			child.Close,
		)
		if metaErr != nil {
			if closeErr != nil { return result, errors.Join(metaErr, fmt.Errorf("release referenced ITypeInfo: %w", closeErr)) }
			return result, metaErr
		}
		if closeErr != nil { return result, fmt.Errorf("release referenced ITypeInfo: %w", closeErr) }
		result.Type = resolved.metadata.Name
		result.TypeLibrary = resolved.identity
		return result, nil
	default:
		result.Type = nativeAutomationVARTYPEName(descriptor.VARTYPE)
		return result, nil
	}
}

func (info *NativeAutomationTypeInfo) resolveTypeDescLocked(descriptor nativeAutomationTypeDescLayout) (NativeAutomationTypeDescMetadata, error) {
	return info.resolveTypeDescLockedAtDepth(descriptor, 0)
}

func (info *NativeAutomationTypeInfo) resolveTypeDescLockedAtDepth(descriptor nativeAutomationTypeDescLayout, depth int) (NativeAutomationTypeDescMetadata, error) {
	if info == nil || info.pointer == 0 { return NativeAutomationTypeDescMetadata{}, errors.New("ITypeInfo is closed") }
	if err := nativeAutomationValidateTypeInfoDepth(depth); err != nil {
		return NativeAutomationTypeDescMetadata{}, err
	}
	return nativeAutomationResolveTypeDesc(info.pointer, descriptor, depth)
}

type nativeAutomationParamDescLayout struct {
	Extra uintptr
	Flags uint16
	_ [6]byte
}

type nativeAutomationElemDescLayout struct {
	Type nativeAutomationTypeDescLayout
	Param nativeAutomationParamDescLayout
}

type nativeAutomationFuncDescLayout struct {
	MemberID int32
	_ uint32
	SCodes uintptr
	Return nativeAutomationElemDescLayout
	ParameterCount int16
	OptionalParameterCount int16
	VTableOffset int16
	SCodesCount int16
	FunctionKind int32
	InvokeKind int32
	CallingConvention int32
	Parameters uintptr
	FunctionFlags uint16
	_2 [6]byte
}

// nativeAutomationValidateFunctionFlags rejects reserved FUNCFLAGS bits at the native boundary.
func nativeAutomationValidateImplTypeFlags(flags int32) error {
	const knownMask uint32 = 0x000f // FDEFAULT, FSOURCE, FRESTRICTED, FDEFAULTVTABLE
	if unknown := uint32(flags) &^ knownMask; unknown != 0 {
		return fmt.Errorf("IMPLTYPEFLAGS contains unknown bits 0x%08X", unknown)
	}
	return nil
}

func nativeAutomationValidateFunctionFlags(flags uint16) error {
	if unknown := flags &^ typelib.FuncFlagKnownMask; unknown != 0 {
		return fmt.Errorf("FUNCDESC contains unknown FUNCFLAGS bits 0x%04X", unknown)
	}
	return nil
}

// nativeAutomationValidateParameterFlags rejects reserved PARAMFLAGS bits before
// interpreting direction, optionality, or a borrowed PARAMDESCEX pointer.
func nativeAutomationValidateParameterFlags(flags uint16) error {
	if unknown := flags &^ typelib.ParamFlagKnownMask; unknown != 0 {
		return fmt.Errorf("PARAMDESC contains unknown PARAMFLAGS bits 0x%04X", unknown)
	}
	return nil
}

// nativeAutomationValidateFunctionDescriptorCodes rejects unknown FUNCKIND and INVOKEKIND values.
// nativeAutomationValidateVariableFlags rejects reserved VARFLAGS bits while
// preserving every flag defined by Automation, including FIMMEDIATEBIND.
func nativeAutomationValidateVariableFlags(flags uint16) error {
	if unknown := flags &^ typelib.VarFlagKnownMask; unknown != 0 {
		return fmt.Errorf("VARDESC contains unknown VARFLAGS bits 0x%04X", unknown)
	}
	return nil
}

func nativeAutomationValidateVariableValue(kind int32, hasValue bool) error {
	if kind == 2 && !hasValue {
		return errors.New("VAR_CONST is missing its constant value")
	}
	if kind != 2 && hasValue {
		return fmt.Errorf("VARKIND %d must not expose a constant value", kind)
	}
	return nil
}

func nativeAutomationValidateVariableMetadataValue(kind int32, hasValue bool, value *typelib.AutomationValue) error {
	if err := nativeAutomationValidateVariableValue(kind, hasValue); err != nil {
		return err
	}
	if hasValue && value == nil {
		return errors.New("constant VARDESC has no decoded VARIANT payload")
	}
	if !hasValue && value != nil {
		return errors.New("non-constant VARDESC exposes a VARIANT payload")
	}
	if value != nil {
		if err := value.Validate(); err != nil {
			return fmt.Errorf("invalid VARDESC VARIANT payload: %w", err)
		}
	}
	return nil
}

func nativeAutomationValidateVariableVARTYPE(declaredVARTYPE uint16, value *typelib.AutomationValue) error {
	if value == nil {
		return errors.New("constant VARDESC has no decoded VARIANT payload")
	}
	// User-defined aliases/enums and VT_VARIANT intentionally accept payloads
	// whose concrete VARIANT kind is not encoded by the declared TYPEDESC.
	if declaredVARTYPE&0xF000 != 0 {
		return fmt.Errorf("declared VARDESC VARTYPE 0x%04X contains unsupported modifiers", declaredVARTYPE)
	}
	if declaredVARTYPE == 12 || declaredVARTYPE == 29 {
		return nil
	}
	var expected typelib.VariantKind
	switch declaredVARTYPE {
	case 0: expected = typelib.VariantEmpty
	case 1: expected = typelib.VariantNull
	case 2: expected = typelib.VariantI2
	case 3, 22: expected = typelib.VariantI4
	case 4: expected = typelib.VariantR4
	case 5: expected = typelib.VariantR8
	case 6: expected = typelib.VariantCurrency
	case 7: expected = typelib.VariantDate
	case 8: expected = typelib.VariantBSTR
	case 10: expected = typelib.VariantError
	case 11: expected = typelib.VariantBool
	case 14: expected = typelib.VariantDecimal
	case 16: expected = typelib.VariantI1
	case 17: expected = typelib.VariantUI1
	case 18: expected = typelib.VariantUI2
	case 19, 23: expected = typelib.VariantUI4
	case 20: expected = typelib.VariantI8
	case 21: expected = typelib.VariantUI8
	default:
		return fmt.Errorf("unsupported declared VARDESC VARTYPE %d", declaredVARTYPE)
	}
	if declaredVARTYPE == 10 && value.Kind == typelib.VariantMissing {
		return nil
	}
	if value.Kind != expected {
		return fmt.Errorf("declared VARDESC VARTYPE %d requires VARIANT kind %q, got %q", declaredVARTYPE, expected, value.Kind)
	}
	return nil
}

func nativeAutomationValidateVariableKind(kind int32) error {
	switch kind {
	case 0, 1, 2, 3: // VAR_PERINSTANCE, VAR_STATIC, VAR_CONST, VAR_DISPATCH
		return nil
	default:
		return fmt.Errorf("invalid VARKIND %d", kind)
	}
}

func nativeAutomationValidateFunctionDescriptorCodes(functionKind, invokeKind int32) error {
	switch functionKind {
	case 0, 1, 2, 3, 4: // virtual, pure-virtual, non-virtual, static, dispatch
	default:
		return fmt.Errorf("invalid FUNCKIND %d", functionKind)
	}
	switch invokeKind {
	case 1, 2, 4, 8: // FUNC, PROPERTYGET, PROPERTYPUT, PROPERTYPUTREF
	default:
		return fmt.Errorf("invalid INVOKEKIND %d", invokeKind)
	}
	return nil
}

// nativeAutomationValidateOptionalParameterCount checks FUNCDESC.cParamsOpt.
// -1 is the Automation sentinel for a variable-argument member; otherwise the
// optional count must fit within the declared parameter list.
func nativeAutomationValidateOptionalParameterCount(optionalCount, parameterCount int16) error {
	if parameterCount < 0 || parameterCount > 4096 {
		return fmt.Errorf("invalid parameter count %d", parameterCount)
	}
	if optionalCount == -1 {
		return nil
	}
	if optionalCount < 0 || optionalCount > parameterCount {
		return fmt.Errorf("invalid optional parameter count %d for %d parameters", optionalCount, parameterCount)
	}
	return nil
}

// nativeAutomationParameterArray validates the count and address arithmetic before
// constructing a slice over the COM-owned ELEMDESC array. The COM descriptor's
// allocation extent itself is owned by the provider and cannot be proven from
// a raw pointer; this helper enforces the bounds available to the caller.
func nativeAutomationParameterArray(pointer uintptr, count int16) ([]nativeAutomationElemDescLayout, error) {
	if count < 0 || count > 4096 {
		return nil, fmt.Errorf("invalid parameter count %d", count)
	}
	if count == 0 {
		return nil, nil
	}
	if pointer == 0 {
		return nil, errors.New("parameters are nil for a non-empty parameter array")
	}
	alignment := uintptr(unsafe.Alignof(nativeAutomationElemDescLayout{}))
	if pointer%alignment != 0 {
		return nil, fmt.Errorf("parameter array pointer 0x%X is not aligned to %d bytes", pointer, alignment)
	}
	elementSize := unsafe.Sizeof(nativeAutomationElemDescLayout{})
	maximum := ^uintptr(0)
	if uintptr(count) > (maximum-pointer)/elementSize {
		return nil, errors.New("parameter array address range overflows uintptr")
	}
	return unsafe.Slice((*nativeAutomationElemDescLayout)(unsafe.Pointer(pointer)), int(count)), nil
}

type nativeAutomationVariantLayout struct {
	VARTYPE uint16
	Reserved [3]uint16
	Data [16]byte
}

// nativeAutomationReadVariantPointer validates the native VARIANT alignment
// before copying a VARDESC constant payload out of COM-owned memory.
func nativeAutomationReadVariantPointer(pointer uintptr) (nativeAutomationVariantLayout, error) {
	if err := nativeAutomationValidateDescriptorPointer(
		pointer, unsafe.Alignof(uintptr(0)), "VARDESC constant VARIANT",
	); err != nil {
		return nativeAutomationVariantLayout{}, err
	}
	return *(*nativeAutomationVariantLayout)(unsafe.Pointer(pointer)), nil
}

type nativeAutomationParamDescExLayout struct {
	Size uint32
	_ uint32
	Default nativeAutomationVariantLayout
}

// nativeAutomationReadParamDescEx validates the fixed-size header before
// reading the complete descriptor. PARAMDESCEX is owned by the type library,
// so its advertised size must be checked before touching the embedded VARIANT.
func nativeAutomationReadParamDescEx(pointer unsafe.Pointer) (nativeAutomationParamDescExLayout, error) {
	if pointer == nil {
		return nativeAutomationParamDescExLayout{}, errors.New("nil PARAMDESCEX")
	}
	if err := nativeAutomationValidateDescriptorPointer(
		uintptr(pointer), unsafe.Alignof(nativeAutomationParamDescExLayout{}), "PARAMDESCEX",
	); err != nil {
		return nativeAutomationParamDescExLayout{}, err
	}
	size := *(*uint32)(pointer)
	minimum := uint32(unsafe.Sizeof(nativeAutomationParamDescExLayout{}))
	if size < minimum {
		return nativeAutomationParamDescExLayout{}, fmt.Errorf("truncated PARAMDESCEX (%d bytes; need at least %d)", size, minimum)
	}
	return *(*nativeAutomationParamDescExLayout)(pointer), nil
}

// nativeAutomationParameterDefault decodes PARAMDESCEX only when the
// parameter advertises PARAMFLAG_FHASDEFAULT. Optional-only parameters must
// never cause the Extra pointer to be dereferenced.
func nativeAutomationParameterDefault(flags uint16, extraPointer unsafe.Pointer) (*typelib.AutomationValue, bool, error) {
	if flags&typelib.ParamFlagHasDefault == 0 {
		return nil, false, nil
	}
	if extraPointer == nil {
		return nil, false, errors.New("parameter advertises a default but has nil PARAMDESCEX")
	}
	extra, err := nativeAutomationReadParamDescEx(extraPointer)
	if err != nil {
		return nil, false, err
	}
	value, err := nativeAutomationVariantDefault(extra.Default)
	if err != nil {
		return nil, false, err
	}
	return &value, true, nil
}

// nativeAutomationDecimalDefault decodes the DECIMAL overlay used by VT_DECIMAL.
// DECIMAL occupies the first 16 bytes of VARIANT, so its scale/sign/Hi32
// fields overlap the normal VARIANT reserved words rather than Data alone.
func nativeAutomationDecimalDefault(value nativeAutomationVariantLayout) (typelib.AutomationValue, error) {
	scale := byte(value.Reserved[0])
	sign := byte(value.Reserved[0] >> 8)
	if scale > 28 {
		return typelib.AutomationValue{}, fmt.Errorf("default DECIMAL scale %d exceeds 28", scale)
	}
	if sign != 0 && sign != 0x80 {
		return typelib.AutomationValue{}, fmt.Errorf("default DECIMAL has invalid sign byte 0x%02X", sign)
	}
	hi := uint32(value.Reserved[1]) | uint32(value.Reserved[2])<<16
	lo := binary.LittleEndian.Uint64(value.Data[:8])
	coefficient := new(big.Int).SetUint64(lo)
	coefficient.Add(coefficient, new(big.Int).Lsh(new(big.Int).SetUint64(uint64(hi)), 64))
	digits := coefficient.String()
	if scale > 0 {
		if len(digits) <= int(scale) {
			digits = strings.Repeat("0", int(scale)+1-len(digits)) + digits
		}
		point := len(digits) - int(scale)
		digits = digits[:point] + "." + digits[point:]
	}
	if sign == 0x80 && coefficient.Sign() != 0 {
		digits = "-" + digits
	}
	return typelib.AutomationValue{Kind: typelib.VariantDecimal, Text: digits}, nil
}

func nativeAutomationVariantDefaultRaw(value nativeAutomationVariantLayout) (typelib.AutomationValue, error) {
	const (
		vtEmpty = 0
		vtNull = 1
		vtI2 = 2
		vtI4 = 3
		vtR4 = 4
		vtR8 = 5
		vtCurrency = 6
		vtDate = 7
		vtBSTR = 8
		vtError = 10
		vtBool = 11
		vtI1 = 16
		vtUI1 = 17
		vtUI2 = 18
		vtUI4 = 19
		vtI8 = 20
		vtUI8 = 21
		vtInt = 22
		vtUInt = 23
	)
	vt := value.VARTYPE
	// VT_DECIMAL is the one scalar VARIANT whose DECIMAL payload overlays
	// the normal header; its reserved words carry scale, sign, and Hi32.
	if vt == 14 {
		return nativeAutomationDecimalDefault(value)
	}
	for index, reserved := range value.Reserved {
		if reserved != 0 {
			return typelib.AutomationValue{}, fmt.Errorf("default VARIANT reserved field %d is nonzero (0x%04X)", index+1, reserved)
		}
	}
	// Scalar defaults cannot carry any VARIANT modifier. In addition to
	// BYREF and ARRAY, VECTOR and RESERVED are invalid here; masking them
	// away would otherwise mis-decode (for example) VT_VECTOR|VT_I4 as I4.
	if vt&0xF000 != 0 {
		return typelib.AutomationValue{}, fmt.Errorf("default VARIANT VARTYPE 0x%04X uses unsupported modifiers and is not a scalar default", vt)
	}
	data := value.Data[:]
	switch vt {
	case vtEmpty:
		return typelib.AutomationValue{Kind: typelib.VariantEmpty}, nil
	case vtNull:
		return typelib.AutomationValue{Kind: typelib.VariantNull}, nil
	case vtI1:
		return typelib.AutomationValue{Kind: typelib.VariantI1, Int64: int64(int8(data[0]))}, nil
	case vtUI1:
		return typelib.AutomationValue{Kind: typelib.VariantUI1, Uint64: uint64(data[0])}, nil
	case vtI2:
		n := int16(binary.LittleEndian.Uint16(data))
		return typelib.AutomationValue{Kind: typelib.VariantI2, Int64: int64(n)}, nil
	case vtUI2:
		return typelib.AutomationValue{Kind: typelib.VariantUI2, Uint64: uint64(binary.LittleEndian.Uint16(data))}, nil
	case vtI4, vtInt:
		n := int32(binary.LittleEndian.Uint32(data))
		return typelib.AutomationValue{Kind: typelib.VariantI4, Int64: int64(n)}, nil
	case vtUI4, vtUInt:
		return typelib.AutomationValue{Kind: typelib.VariantUI4, Uint64: uint64(binary.LittleEndian.Uint32(data))}, nil
	case vtI8:
		n := int64(binary.LittleEndian.Uint64(data))
		return typelib.AutomationValue{Kind: typelib.VariantI8, Int64: n}, nil
	case vtUI8:
		return typelib.AutomationValue{Kind: typelib.VariantUI8, Uint64: binary.LittleEndian.Uint64(data)}, nil
	case vtR4:
		n := math.Float32frombits(binary.LittleEndian.Uint32(data))
		return typelib.AutomationValue{Kind: typelib.VariantR4, Float64: float64(n)}, nil
	case vtR8, vtDate:
		n := math.Float64frombits(binary.LittleEndian.Uint64(data))
		kind := typelib.VariantR8
		if vt == vtDate { kind = typelib.VariantDate }
		return typelib.AutomationValue{Kind: kind, Float64: n}, nil
	case vtBool:
		n := int16(binary.LittleEndian.Uint16(data))
		if n != 0 && n != -1 {
			return typelib.AutomationValue{}, fmt.Errorf("default VARIANT_BOOL has noncanonical value 0x%04X", uint16(n))
		}
		return typelib.AutomationValue{Kind: typelib.VariantBool, Bool: n == -1}, nil
	case vtBSTR:
		pointer := uintptr(binary.LittleEndian.Uint64(data))
		return typelib.AutomationValue{Kind: typelib.VariantBSTR, Text: nativeAutomationCopyBSTR(pointer)}, nil
	case vtError:
		n := int32(binary.LittleEndian.Uint32(data))
		if uint32(n) == 0x80020004 {
			return typelib.AutomationValue{Kind: typelib.VariantMissing}, nil
		}
		return typelib.AutomationValue{Kind: typelib.VariantError, ErrorCode: n}, nil
	case vtCurrency:
		n := int64(binary.LittleEndian.Uint64(data))
		whole := n / 10000
		fraction := n % 10000
		if fraction < 0 { fraction = -fraction }
		text := strconv.FormatInt(whole, 10) + "." + fmt.Sprintf("%04d", fraction)
		if n < 0 && whole == 0 { text = "-" + text }
		return typelib.AutomationValue{Kind: typelib.VariantCurrency, Text: text}, nil
	default:
		return typelib.AutomationValue{}, fmt.Errorf("unsupported default VARIANT VARTYPE 0x%04X", vt)
	}
}

// nativeAutomationVariantDefault validates the decoded scalar before exposing it to metadata callers.
func nativeAutomationVariantDefault(value nativeAutomationVariantLayout) (typelib.AutomationValue, error) {
	decoded, err := nativeAutomationVariantDefaultRaw(value)
	if err != nil {
		return typelib.AutomationValue{}, err
	}
	if err := decoded.Validate(); err != nil {
		return typelib.AutomationValue{}, fmt.Errorf("invalid default VARIANT value: %w", err)
	}
	return decoded, nil
}

// nativeAutomationValidateReturnedNameCount rejects a COM provider that reports
// more names than the caller-provided GetNames buffer can hold.
func nativeAutomationValidateReturnedNameCount(returned, capacity uint32) error {
	if returned > capacity {
		return fmt.Errorf("ITypeInfo.GetNames returned %d names for capacity %d", returned, capacity)
	}
	return nil
}

// Functions reads all FUNCDESC entries and copies names, flags, VARTYPEs and
// supported scalar PARAMDESCEX defaults before releasing each descriptor.
func (info *NativeAutomationTypeInfo) Functions() (result []NativeAutomationFunctionMetadata, retErr error) {
	if info == nil { return nil, errors.New("ITypeInfo is nil") }
	info.mu.Lock()
	defer info.mu.Unlock()
	if info.pointer == 0 { return nil, errors.New("ITypeInfo is closed") }
	pointer := info.pointer
	getAttr, err := nativeAutomationTypeInfoMethod(pointer, 3, "GetTypeAttr")
	if err != nil { return nil, err }
	releaseAttr, err := nativeAutomationTypeInfoMethod(pointer, 19, "ReleaseTypeAttr")
	if err != nil { return nil, err }
	var attrPointer uintptr
	hr, _, _ := syscall.SyscallN(getAttr, pointer, uintptr(unsafe.Pointer(&attrPointer)))
	if int32(hr) < 0 {
		failure := fmt.Errorf("ITypeInfo.GetTypeAttr failed: HRESULT 0x%08X", uint32(hr))
		if attrPointer != 0 {
			if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseAttr, pointer, attrPointer, "ReleaseTypeAttr"); releaseErr != nil {
				failure = errors.Join(failure, releaseErr)
			}
		}
		return nil, failure
	}
	if attrPointer == 0 { return nil, errors.New("ITypeInfo.GetTypeAttr returned nil TYPEATTR") }
	if err := nativeAutomationValidateDescriptorPointer(attrPointer, unsafe.Alignof(nativeAutomationTypeAttrLayout{}), "TYPEATTR"); err != nil {
		if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseAttr, pointer, attrPointer, "ReleaseTypeAttr"); releaseErr != nil {
			return nil, errors.Join(err, releaseErr)
		}
		return nil, err
	}
	defer func() {
		if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseAttr, pointer, attrPointer, "ReleaseTypeAttr"); releaseErr != nil {
			retErr = errors.Join(retErr, releaseErr)
		}
	}()
	attr := *(*nativeAutomationTypeAttrLayout)(unsafe.Pointer(attrPointer))
	functionCount := attr.FunctionCount
	if err := nativeAutomationValidateDescriptorCount(functionCount, "FUNCDESC"); err != nil {
		return nil, err
	}

	getFuncDesc, err := nativeAutomationTypeInfoMethod(pointer, 5, "GetFuncDesc")
	if err != nil { return nil, err }
	releaseFuncDesc, err := nativeAutomationTypeInfoMethod(pointer, 20, "ReleaseFuncDesc")
	if err != nil { return nil, err }
	getNames, err := nativeAutomationTypeInfoMethod(pointer, 7, "GetNames")
	if err != nil { return nil, err }
	getDocumentation, err := nativeAutomationTypeInfoMethod(pointer, 12, "GetDocumentation")
	if err != nil { return nil, err }
	result = make([]NativeAutomationFunctionMetadata, 0, functionCount)
	for index := uint16(0); index < functionCount; index++ {
		var descPointer uintptr
		hr, _, _ = syscall.SyscallN(getFuncDesc, pointer, uintptr(index), uintptr(unsafe.Pointer(&descPointer)))
		if int32(hr) < 0 {
			failure := fmt.Errorf("ITypeInfo.GetFuncDesc(%d) failed: HRESULT 0x%08X", index, uint32(hr))
			if descPointer != 0 {
				if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseFuncDesc, pointer, descPointer, "ReleaseFuncDesc"); releaseErr != nil {
					failure = errors.Join(failure, releaseErr)
				}
			}
			return nil, failure
		}
		if descPointer == 0 { return nil, fmt.Errorf("ITypeInfo.GetFuncDesc(%d) returned nil FUNCDESC", index) }
		if err := nativeAutomationValidateDescriptorPointer(descPointer, unsafe.Alignof(nativeAutomationFuncDescLayout{}), "FUNCDESC"); err != nil {
			if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseFuncDesc, pointer, descPointer, "ReleaseFuncDesc"); releaseErr != nil {
				return nil, errors.Join(fmt.Errorf("ITypeInfo.GetFuncDesc(%d): %w", index, err), releaseErr)
			}
			return nil, fmt.Errorf("ITypeInfo.GetFuncDesc(%d): %w", index, err)
		}
		entry, entryErr := func() (returnValue NativeAutomationFunctionMetadata, entryErr error) {
			defer func() {
				if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseFuncDesc, pointer, descPointer, "ReleaseFuncDesc"); releaseErr != nil {
					entryErr = errors.Join(entryErr, releaseErr)
				}
			}()
			desc := *(*nativeAutomationFuncDescLayout)(unsafe.Pointer(descPointer))
			if err := nativeAutomationValidateFunctionDescriptorCodes(desc.FunctionKind, desc.InvokeKind); err != nil {
				return NativeAutomationFunctionMetadata{}, fmt.Errorf("ITypeInfo.GetFuncDesc(%d): %w", index, err)
			}
			if err := nativeAutomationValidateOptionalParameterCount(desc.OptionalParameterCount, desc.ParameterCount); err != nil {
				return NativeAutomationFunctionMetadata{}, fmt.Errorf("ITypeInfo.GetFuncDesc(%d): %w", index, err)
			}
			if err := nativeAutomationValidateFunctionFlags(desc.FunctionFlags); err != nil {
				return NativeAutomationFunctionMetadata{}, fmt.Errorf("ITypeInfo.GetFuncDesc(%d): %w", index, err)
			}
			entry := NativeAutomationFunctionMetadata{
				MemberID: desc.MemberID, FunctionKind: desc.FunctionKind,
				InvokeKind: desc.InvokeKind, CallingConvention: desc.CallingConvention,
				FunctionFlags: desc.FunctionFlags,
				OptionalParameterCount: desc.OptionalParameterCount,
				VTableOffset: desc.VTableOffset,
				ReturnVARTYPE: desc.Return.Type.VARTYPE,
			}
			returnType, typeErr := info.resolveTypeDescLocked(desc.Return.Type)
			if typeErr != nil {
				return NativeAutomationFunctionMetadata{}, fmt.Errorf("FUNCDESC %d return type: %w", index, typeErr)
			}
			entry.ReturnType = returnType.Type
			entry.ReturnTypeLibrary = returnType.TypeLibrary
			params, paramsErr := nativeAutomationParameterArray(desc.Parameters, desc.ParameterCount)
			if paramsErr != nil {
				return NativeAutomationFunctionMetadata{}, fmt.Errorf("FUNCDESC %d parameter array: %w", index, paramsErr)
			}
			entry.Parameters = make([]NativeAutomationParameterMetadata, len(params))
			for paramIndex, param := range params {
				p := NativeAutomationParameterMetadata{Name: fmt.Sprintf("arg%d", paramIndex+1), VARTYPE: param.Type.VARTYPE, Flags: param.Param.Flags}
				if err := nativeAutomationValidateParameterFlags(param.Param.Flags); err != nil {
					return NativeAutomationFunctionMetadata{}, fmt.Errorf("FUNCDESC %d parameter %d: %w", index, paramIndex, err)
				}
				parameterType, typeErr := info.resolveTypeDescLocked(param.Type)
				if typeErr != nil {
					return NativeAutomationFunctionMetadata{}, fmt.Errorf("FUNCDESC %d parameter %d type: %w", index, paramIndex, typeErr)
				}
				p.Type = parameterType.Type
				p.TypeLibrary = parameterType.TypeLibrary
				defaultValue, hasDefault, defaultErr := nativeAutomationParameterDefault(
					param.Param.Flags, unsafe.Pointer(param.Param.Extra),
				)
				if defaultErr != nil {
					return NativeAutomationFunctionMetadata{}, fmt.Errorf("FUNCDESC %d parameter %d default: %w", index, paramIndex, defaultErr)
				}
				p.HasDefault = hasDefault
				p.Default = defaultValue
				entry.Parameters[paramIndex] = p
			}

			nameCapacity := int(desc.ParameterCount) + 1
			namePointers := make([]uintptr, nameCapacity)
			defer func() {
				if releaseErr := nativeAutomationReleaseBSTRs(namePointers...); releaseErr != nil {
					entryErr = errors.Join(entryErr, releaseErr)
				}
			}()
			var namesReturned uint32
			hr, _, _ = syscall.SyscallN(getNames, pointer, uintptr(uint32(desc.MemberID)),
				uintptr(unsafe.Pointer(&namePointers[0])), uintptr(nameCapacity), uintptr(unsafe.Pointer(&namesReturned)))
			if int32(hr) >= 0 {
				if countErr := nativeAutomationValidateReturnedNameCount(namesReturned, uint32(len(namePointers))); countErr != nil {
					return NativeAutomationFunctionMetadata{}, fmt.Errorf("FUNCDESC %d names: %w", index, countErr)
				}
				count := int(namesReturned)
				if count > 0 { entry.Name = nativeAutomationCopyBSTR(namePointers[0]) }
				for i := 1; i < count && i <= len(entry.Parameters); i++ {
					entry.Parameters[i-1].Name = nativeAutomationCopyBSTR(namePointers[i])
				}
			}
			var memberName, help, helpFile uintptr
			var helpContext uint32
			hr, _, _ = syscall.SyscallN(getDocumentation, pointer, uintptr(uint32(desc.MemberID)),
				uintptr(unsafe.Pointer(&memberName)), uintptr(unsafe.Pointer(&help)),
				uintptr(unsafe.Pointer(&helpContext)), uintptr(unsafe.Pointer(&helpFile)))
			defer func() {
				if releaseErr := nativeAutomationReleaseBSTRs(memberName, help, helpFile); releaseErr != nil {
					entryErr = errors.Join(entryErr, releaseErr)
				}
			}()
			if int32(hr) >= 0 {
				if entry.Name == "" { entry.Name = nativeAutomationCopyBSTR(memberName) }
				entry.HelpString = nativeAutomationCopyBSTR(help)
			}
			if entry.Name == "" { entry.Name = fmt.Sprintf("member_%d", desc.MemberID) }
			return entry, nil
		}()
		if entryErr != nil { return nil, entryErr }
		result = append(result, entry)
	}
	runtime.KeepAlive(info)
	return result, nil
}


func nativeAutomationVARTYPEName(vt uint16) string {
	switch vt & 0x0fff {
	case 0: return "Empty"
	case 1: return "Null"
	case 2: return "Integer"
	case 3: return "Long"
	case 4: return "Single"
	case 5: return "Double"
	case 6: return "Currency"
	case 7: return "Date"
	case 8: return "String"
	case 9: return "Object"
	case 10: return "Error"
	case 11: return "Boolean"
	case 12: return "Variant"
	case 16: return "SByte" // VT_I1 is signed; VT_UI1 is the VBA Byte type.
	case 17: return "Byte"
	case 18: return "Integer"
	case 19: return "Long"
	case 20: return "LongLong"
	case 21: return "LongLong"
	case 22: return "Long"
	case 23: return "Long"
	case 24: return "Void"
	case 25: return "HRESULT"
	case 26: return "Pointer"
	case 27: return "SafeArray"
	case 28: return "CArray"
	case 29: return "UserDefined"
	default: return fmt.Sprintf("VARTYPE(0x%04X)", vt)
	}
}

func nativeAutomationCallingConvention(code int32) typelib.CallingConvention {
	switch code {
	case 0: return typelib.CallConventionFastCall
	case 1: return typelib.CallConventionCDecl
	case 2: return typelib.CallConventionPascal
	case 3: return typelib.CallConventionMacro
	case 4: return typelib.CallConventionStdCall
	case 5: return typelib.CallConventionFPFastCall
	case 6: return typelib.CallConventionSysCall
	case 7: return typelib.CallConventionMPWCDecl
	case 8: return typelib.CallConventionMPWPascal
	default: return ""
	default: return ""
	}
}

// FunctionMembers adapts the copied native function metadata to the existing
// portable typelib.Member model. Unknown VARTYPEs remain explicit rather than
// being silently coerced to Variant.
func nativeAutomationFunctionMember(function NativeAutomationFunctionMetadata) typelib.Member {
	member := typelib.Member{
		Name: function.Name, Kind: typelib.MemberMethod,
		InvokeKind: typelib.InvokeMethod, CallingConvention: nativeAutomationCallingConvention(function.CallingConvention),
		CallingConventionCode: function.CallingConvention, HasCallingConventionCode: true,
		FunctionFlags: function.FunctionFlags, OptionalParameterCount: function.OptionalParameterCount,
		DISPID: function.MemberID, HasDISPID: true,
		ReturnType: function.ReturnType,
		ReturnTypeLibrary: function.ReturnTypeLibrary,
		HelpString: function.HelpString,
		Hidden: function.FunctionFlags&typelib.FuncFlagHidden != 0,
		Restricted: function.FunctionFlags&typelib.FuncFlagRestricted != 0,
	}
	if member.ReturnType == "" { member.ReturnType = nativeAutomationVARTYPEName(function.ReturnVARTYPE) }
	if function.ReturnTypeLibrary != nil { identity := *function.ReturnTypeLibrary; member.ReturnTypeLibrary = &identity }
	// oVft is meaningful only for virtual and pure-virtual FUNCDESCs.
	// Non-virtual/static functions and dispatch members must not advertise a
	// vtable slot merely because the native descriptor contains an offset field.
	if function.FunctionKind == 0 || function.FunctionKind == 1 {
		member.VTableOffset = function.VTableOffset
		member.HasVTableOffset = true
	}
	switch function.InvokeKind {
	case 2:
		member.Kind = typelib.MemberProperty
		member.InvokeKind = typelib.InvokePropertyGet
	case 4:
		member.Kind = typelib.MemberProperty
		member.InvokeKind = typelib.InvokePropertyPut
	case 8:
		member.Kind = typelib.MemberProperty
		member.InvokeKind = typelib.InvokePropertyPutRef
	}
	member.Parameters = make([]typelib.Parameter, len(function.Parameters))
	for i, parameter := range function.Parameters {
		flags := parameter.Flags
		direction := typelib.DirectionIn
		if flags&typelib.ParamFlagOut != 0 {
			direction = typelib.DirectionOut
			if flags&typelib.ParamFlagIn != 0 { direction = typelib.DirectionInOut }
		}
		member.Parameters[i] = typelib.Parameter{
			Name: parameter.Name, Type: parameter.Type,
			TypeLibrary: parameter.TypeLibrary,
			Direction: direction, ParamFlags: flags, HasParamFlags: true,
			Optional: flags&typelib.ParamFlagOptional != 0,
			ByReference: flags&typelib.ParamFlagOut != 0 || parameter.VARTYPE&0x0fff == 26,
			HasDefault: parameter.HasDefault, IsRetval: flags&typelib.ParamFlagRetval != 0,
			IsLCID: flags&typelib.ParamFlagLCID != 0,
		}
		if member.Parameters[i].Type == "" { member.Parameters[i].Type = nativeAutomationVARTYPEName(parameter.VARTYPE) }
		if parameter.TypeLibrary != nil { identity := *parameter.TypeLibrary; member.Parameters[i].TypeLibrary = &identity }
		if parameter.Default != nil { member.Parameters[i].Default = *parameter.Default }
	}
	return member
}

// FunctionMembers adapts copied native function metadata to the portable model.
func (info *NativeAutomationTypeInfo) FunctionMembers() ([]typelib.Member, error) {
	functions, err := info.Functions()
	if err != nil { return nil, err }
	members := make([]typelib.Member, len(functions))
	for i, function := range functions { members[i] = nativeAutomationFunctionMember(function) }
	return members, nil
}


type NativeAutomationImplementedTypeMetadata struct {
	Flags int32
	Type NativeAutomationTypeInfoMetadata
	Library *typelib.Identity
}

// ImplementedTypes resolves ITypeInfo implemented-type references, including
// their IMPLTYPEFLAGS and copied type-level metadata.
// nativeAutomationReadImplementedType adapts child metadata to the shared
// temporary-reference cleanup scope used by other TypeInfo descriptor readers.
func nativeAutomationReadImplementedType(
	read func() (NativeAutomationTypeInfoMetadata, *typelib.Identity, error),
	closeInfo func() error,
) (metadata NativeAutomationTypeInfoMetadata, identity *typelib.Identity, readErr, closeErr error) {
	type copied struct { metadata NativeAutomationTypeInfoMetadata; identity *typelib.Identity }
	value, readErr, closeErr := nativeAutomationReadOwnedResource(func() (copied, error) {
		metadata, identity, err := read()
		return copied{metadata: metadata, identity: identity}, err
	}, closeInfo)
	return value.metadata, value.identity, readErr, closeErr
}

func (info *NativeAutomationTypeInfo) ImplementedTypes() (result []NativeAutomationImplementedTypeMetadata, retErr error) {
	if info == nil { return nil, errors.New("ITypeInfo is nil") }
	info.mu.Lock()
	defer info.mu.Unlock()
	if info.pointer == 0 { return nil, errors.New("ITypeInfo is closed") }
	pointer := info.pointer
	getAttr, err := nativeAutomationTypeInfoMethod(pointer, 3, "GetTypeAttr")
	if err != nil { return nil, err }
	releaseAttr, err := nativeAutomationTypeInfoMethod(pointer, 19, "ReleaseTypeAttr")
	if err != nil { return nil, err }
	var attrPointer uintptr
	hr, _, _ := syscall.SyscallN(getAttr, pointer, uintptr(unsafe.Pointer(&attrPointer)))
	if int32(hr) < 0 {
		failure := fmt.Errorf("ITypeInfo.GetTypeAttr failed: HRESULT 0x%08X", uint32(hr))
		if attrPointer != 0 {
			if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseAttr, pointer, attrPointer, "ReleaseTypeAttr"); releaseErr != nil {
				failure = errors.Join(failure, releaseErr)
			}
		}
		return nil, failure
	}
	if attrPointer == 0 { return nil, errors.New("ITypeInfo.GetTypeAttr returned nil TYPEATTR") }
	if err := nativeAutomationValidateDescriptorPointer(attrPointer, unsafe.Alignof(nativeAutomationTypeAttrLayout{}), "TYPEATTR"); err != nil {
		if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseAttr, pointer, attrPointer, "ReleaseTypeAttr"); releaseErr != nil {
			return nil, errors.Join(err, releaseErr)
		}
		return nil, err
	}
	defer func() {
		if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseAttr, pointer, attrPointer, "ReleaseTypeAttr"); releaseErr != nil {
			retErr = errors.Join(retErr, releaseErr)
		}
	}()
	attr := *(*nativeAutomationTypeAttrLayout)(unsafe.Pointer(attrPointer))
	count := attr.ImplementedTypeCount
	if err := nativeAutomationValidateDescriptorCount(count, "implemented type"); err != nil {
		return nil, err
	}

	getRefTypeOfImpl, err := nativeAutomationTypeInfoMethod(pointer, 8, "GetRefTypeOfImplType")
	if err != nil { return nil, err }
	getImplTypeFlags, err := nativeAutomationTypeInfoMethod(pointer, 9, "GetImplTypeFlags")
	if err != nil { return nil, err }
	getRefTypeInfo, err := nativeAutomationTypeInfoMethod(pointer, 14, "GetRefTypeInfo")
	if err != nil { return nil, err }
	result = make([]NativeAutomationImplementedTypeMetadata, 0, count)
	for index := uint16(0); index < count; index++ {
		var reference uintptr
		hr, _, _ = syscall.SyscallN(getRefTypeOfImpl, pointer, uintptr(index), uintptr(unsafe.Pointer(&reference)))
		if int32(hr) < 0 { return nil, fmt.Errorf("ITypeInfo.GetRefTypeOfImplType(%d) failed: HRESULT 0x%08X", index, uint32(hr)) }
		var flags int32
		hr, _, _ = syscall.SyscallN(getImplTypeFlags, pointer, uintptr(index), uintptr(unsafe.Pointer(&flags)))
		if int32(hr) < 0 { return nil, fmt.Errorf("ITypeInfo.GetImplTypeFlags(%d) failed: HRESULT 0x%08X", index, uint32(hr)) }
		if flagsErr := nativeAutomationValidateImplTypeFlags(flags); flagsErr != nil {
			return nil, fmt.Errorf("ITypeInfo.GetImplTypeFlags(%d): %w", index, flagsErr)
		}
		var childPointer uintptr
		hr, _, _ = syscall.SyscallN(getRefTypeInfo, pointer, reference, uintptr(unsafe.Pointer(&childPointer)))
		if int32(hr) < 0 {
			failure := fmt.Errorf("ITypeInfo.GetRefTypeInfo(%d) failed: HRESULT 0x%08X", index, uint32(hr))
			if childPointer != 0 {
				if releaseErr := nativeAutomationReleaseCOMPointer(childPointer); releaseErr != nil {
					return nil, errors.Join(failure, fmt.Errorf("implemented type %d release unexpected ITypeInfo output: %w", index, releaseErr))
				}
			}
			return nil, failure
		}
		if childPointer == 0 { return nil, fmt.Errorf("ITypeInfo.GetRefTypeInfo(%d) returned nil", index) }
		child := &NativeAutomationTypeInfo{pointer: childPointer}
		metadata, identity, metadataErr, closeErr := nativeAutomationReadImplementedType(
			func() (NativeAutomationTypeInfoMetadata, *typelib.Identity, error) {
				metadata, metadataErr := child.Metadata()
				if metadataErr != nil { return NativeAutomationTypeInfoMetadata{}, nil, metadataErr }
				identity, identityErr := nativeAutomationContainingLibrary(child)
				return metadata, identity, identityErr
			},
			child.Close,
		)
		if metadataErr != nil {
			failure := fmt.Errorf("implemented type %d metadata: %w", index, metadataErr)
			if closeErr != nil { return nil, errors.Join(failure, fmt.Errorf("implemented type %d release: %w", index, closeErr)) }
			return nil, failure
		}
		if closeErr != nil { return nil, fmt.Errorf("implemented type %d release: %w", index, closeErr) }
		result = append(result, NativeAutomationImplementedTypeMetadata{Flags: flags, Type: metadata, Library: identity})
	}
	runtime.KeepAlive(info)
	return result, nil
}

func nativeAutomationImplementedInterface(value NativeAutomationImplementedTypeMetadata) typelib.ImplementedInterface {
	return typelib.ImplementedInterface{
		Reference: typelib.TypeReference{Name: value.Type.Name, Library: value.Library},
		Default: value.Flags&0x1 != 0,
		Source: value.Flags&0x2 != 0,
		Restricted: value.Flags&0x4 != 0,
		DefaultVTable: value.Flags&0x8 != 0,
	}
}

// PortableImplementedInterfaces adapts native implemented-type metadata to
// the repository's portable CoClass/interface relationship model.
func (info *NativeAutomationTypeInfo) PortableImplementedInterfaces() ([]typelib.ImplementedInterface, error) {
	implemented, err := info.ImplementedTypes()
	if err != nil { return nil, err }
	result := make([]typelib.ImplementedInterface, len(implemented))
	for i, value := range implemented { result[i] = nativeAutomationImplementedInterface(value) }
	return result, nil
}


type nativeAutomationVarDescLayout struct {
	MemberID int32
	_ uint32
	Schema uintptr
	Value uintptr
	Element nativeAutomationElemDescLayout
	Flags uint16
	_2 uint16
	VariableKind int32
}

type NativeAutomationVariableMetadata struct {
	Name string
	VARTYPE uint16
	Type string
	TypeLibrary *typelib.Identity
	Kind int32
	Flags uint16
	HasValue bool
	Value *typelib.AutomationValue
	HelpString string
}

func nativeAutomationVariable(value NativeAutomationVariableMetadata) typelib.Variable {
	kind := typelib.VariablePerInstance
	switch value.Kind {
	case 1:
		kind = typelib.VariableStatic
	case 2:
		kind = typelib.VariableConstant
	case 3:
		kind = typelib.VariableDispatch
	}
	result := typelib.Variable{
		Name: value.Name,
		Type: value.Type,
		Kind: kind,
		Flags: value.Flags,
		HasValue: value.HasValue,
		HelpString: value.HelpString,
	}
	if result.Type == "" { result.Type = nativeAutomationVARTYPEName(value.VARTYPE) }
	if value.TypeLibrary != nil { identity := *value.TypeLibrary; result.TypeLibrary = &identity }
	if value.HasValue && value.Value != nil { result.Value = *value.Value }
	return result
}

// Variables copies all VARDESC entries before releasing their descriptors.
// Constant VARIANTs are borrowed from the descriptor and are never cleared
// independently; only their scalar/string payload is copied.
func (info *NativeAutomationTypeInfo) Variables() (result []NativeAutomationVariableMetadata, retErr error) {
	if info == nil { return nil, errors.New("ITypeInfo is nil") }
	info.mu.Lock()
	defer info.mu.Unlock()
	if info.pointer == 0 { return nil, errors.New("ITypeInfo is closed") }
	pointer := info.pointer
	getAttr, err := nativeAutomationTypeInfoMethod(pointer, 3, "GetTypeAttr")
	if err != nil { return nil, err }
	releaseAttr, err := nativeAutomationTypeInfoMethod(pointer, 19, "ReleaseTypeAttr")
	if err != nil { return nil, err }
	var attrPointer uintptr
	hr, _, _ := syscall.SyscallN(getAttr, pointer, uintptr(unsafe.Pointer(&attrPointer)))
	if int32(hr) < 0 {
		failure := fmt.Errorf("ITypeInfo.GetTypeAttr failed: HRESULT 0x%08X", uint32(hr))
		if attrPointer != 0 {
			if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseAttr, pointer, attrPointer, "ReleaseTypeAttr"); releaseErr != nil {
				failure = errors.Join(failure, releaseErr)
			}
		}
		return nil, failure
	}
	if attrPointer == 0 { return nil, errors.New("ITypeInfo.GetTypeAttr returned nil TYPEATTR") }
	if err := nativeAutomationValidateDescriptorPointer(attrPointer, unsafe.Alignof(nativeAutomationTypeAttrLayout{}), "TYPEATTR"); err != nil {
		if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseAttr, pointer, attrPointer, "ReleaseTypeAttr"); releaseErr != nil {
			return nil, errors.Join(err, releaseErr)
		}
		return nil, err
	}
	defer func() {
		if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseAttr, pointer, attrPointer, "ReleaseTypeAttr"); releaseErr != nil {
			retErr = errors.Join(retErr, releaseErr)
		}
	}()
	attr := *(*nativeAutomationTypeAttrLayout)(unsafe.Pointer(attrPointer))
	count := attr.VariableCount
	if err := nativeAutomationValidateDescriptorCount(count, "VARDESC"); err != nil {
		return nil, err
	}

	getVarDesc, err := nativeAutomationTypeInfoMethod(pointer, 6, "GetVarDesc")
	if err != nil { return nil, err }
	releaseVarDesc, err := nativeAutomationTypeInfoMethod(pointer, 21, "ReleaseVarDesc")
	if err != nil { return nil, err }
	getNames, err := nativeAutomationTypeInfoMethod(pointer, 7, "GetNames")
	if err != nil { return nil, err }
	getDocumentation, err := nativeAutomationTypeInfoMethod(pointer, 12, "GetDocumentation")
	if err != nil { return nil, err }
	result = make([]NativeAutomationVariableMetadata, 0, count)
	for index := uint16(0); index < count; index++ {
		var descPointer uintptr
		hr, _, _ = syscall.SyscallN(getVarDesc, pointer, uintptr(index), uintptr(unsafe.Pointer(&descPointer)))
		if int32(hr) < 0 {
			failure := fmt.Errorf("ITypeInfo.GetVarDesc(%d) failed: HRESULT 0x%08X", index, uint32(hr))
			if descPointer != 0 {
				if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseVarDesc, pointer, descPointer, "ReleaseVarDesc"); releaseErr != nil {
					failure = errors.Join(failure, releaseErr)
				}
			}
			return nil, failure
		}
		if descPointer == 0 { return nil, fmt.Errorf("ITypeInfo.GetVarDesc(%d) returned nil VARDESC", index) }
		if err := nativeAutomationValidateDescriptorPointer(descPointer, unsafe.Alignof(nativeAutomationVarDescLayout{}), "VARDESC"); err != nil {
			if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseVarDesc, pointer, descPointer, "ReleaseVarDesc"); releaseErr != nil {
				return nil, errors.Join(fmt.Errorf("ITypeInfo.GetVarDesc(%d): %w", index, err), releaseErr)
			}
			return nil, fmt.Errorf("ITypeInfo.GetVarDesc(%d): %w", index, err)
		}
		entry, entryErr := func() (returnValue NativeAutomationVariableMetadata, entryErr error) {
			defer func() {
				if releaseErr := nativeAutomationReleaseTypeInfoDescriptor(releaseVarDesc, pointer, descPointer, "ReleaseVarDesc"); releaseErr != nil {
					entryErr = errors.Join(entryErr, releaseErr)
				}
			}()
			desc := *(*nativeAutomationVarDescLayout)(unsafe.Pointer(descPointer))
			if kindErr := nativeAutomationValidateVariableKind(desc.VariableKind); kindErr != nil {
				return NativeAutomationVariableMetadata{}, fmt.Errorf("VARDESC %d: %w", index, kindErr)
			}
			if flagsErr := nativeAutomationValidateVariableFlags(desc.Flags); flagsErr != nil {
				return NativeAutomationVariableMetadata{}, fmt.Errorf("VARDESC %d: %w", index, flagsErr)
			}
			entry := NativeAutomationVariableMetadata{
				VARTYPE: desc.Element.Type.VARTYPE,
				Kind: desc.VariableKind,
				Flags: desc.Flags,
			}
			variableType, typeErr := info.resolveTypeDescLocked(desc.Element.Type)
			if typeErr != nil {
				return NativeAutomationVariableMetadata{}, fmt.Errorf("VARDESC %d type: %w", index, typeErr)
			}
			entry.Type = variableType.Type
			entry.TypeLibrary = variableType.TypeLibrary
			if desc.VariableKind == 2 {
				if desc.Value == 0 {
					return NativeAutomationVariableMetadata{}, fmt.Errorf("VARDESC %d is constant but has nil VARIANT pointer", index)
				}
				raw, readErr := nativeAutomationReadVariantPointer(desc.Value)
				if readErr != nil {
					return NativeAutomationVariableMetadata{}, fmt.Errorf("VARDESC %d constant: %w", index, readErr)
				}
				decoded, decodeErr := nativeAutomationVariantDefault(raw)
				if decodeErr != nil {
					return NativeAutomationVariableMetadata{}, fmt.Errorf("VARDESC %d constant: %w", index, decodeErr)
				}
				entry.HasValue = true
				entry.Value = &decoded
			}
			if valueErr := nativeAutomationValidateVariableMetadataValue(desc.VariableKind, entry.HasValue, entry.Value); valueErr != nil {
				return NativeAutomationVariableMetadata{}, fmt.Errorf("VARDESC %d: %w", index, valueErr)
			}
			if entry.HasValue {
				if typeErr := nativeAutomationValidateVariableVARTYPE(entry.VARTYPE, entry.Value); typeErr != nil {
					return NativeAutomationVariableMetadata{}, fmt.Errorf("VARDESC %d constant: %w", index, typeErr)
				}
			}
			var names [1]uintptr
			defer func() {
				if releaseErr := nativeAutomationReleaseBSTRs(names[0]); releaseErr != nil {
					entryErr = errors.Join(entryErr, releaseErr)
				}
			}()
			var namesReturned uint32
			hr, _, _ = syscall.SyscallN(getNames, pointer, uintptr(uint32(desc.MemberID)),
				uintptr(unsafe.Pointer(&names[0])), uintptr(1), uintptr(unsafe.Pointer(&namesReturned)))
			if int32(hr) >= 0 {
				if countErr := nativeAutomationValidateReturnedNameCount(namesReturned, uint32(len(names))); countErr != nil {
					return NativeAutomationVariableMetadata{}, fmt.Errorf("VARDESC %d names: %w", index, countErr)
				}
				if namesReturned > 0 { entry.Name = nativeAutomationCopyBSTR(names[0]) }
			}
			var memberName, help, helpFile uintptr
			var helpContext uint32
			hr, _, _ = syscall.SyscallN(getDocumentation, pointer, uintptr(uint32(desc.MemberID)),
				uintptr(unsafe.Pointer(&memberName)), uintptr(unsafe.Pointer(&help)),
				uintptr(unsafe.Pointer(&helpContext)), uintptr(unsafe.Pointer(&helpFile)))
			defer func() {
				if releaseErr := nativeAutomationReleaseBSTRs(memberName, help, helpFile); releaseErr != nil {
					entryErr = errors.Join(entryErr, releaseErr)
				}
			}()
			if int32(hr) >= 0 {
				if entry.Name == "" { entry.Name = nativeAutomationCopyBSTR(memberName) }
				entry.HelpString = nativeAutomationCopyBSTR(help)
			}
			if entry.Name == "" { entry.Name = fmt.Sprintf("variable_%d", desc.MemberID) }
			return entry, nil
		}()
		if entryErr != nil { return nil, entryErr }
		result = append(result, entry)
	}
	runtime.KeepAlive(info)
	return result, nil
}

// PortableVariables adapts copied VARDESC metadata to typelib.Variable.
func (info *NativeAutomationTypeInfo) PortableVariables() ([]typelib.Variable, error) {
	values, err := info.Variables()
	if err != nil { return nil, err }
	result := make([]typelib.Variable, len(values))
	for i, value := range values { result[i] = nativeAutomationVariable(value) }
	return result, nil
}


func nativeAutomationTypeKind(kind int32) typelib.TypeKind {
	switch kind {
	case 0: return typelib.KindEnum
	case 1: return typelib.KindRecord
	case 7: return typelib.KindUnion
	case 2: return typelib.KindModule
	case 3: return typelib.KindInterface
	case 4: return typelib.KindDispatch
	case 5: return typelib.KindCoClass
	case 6: return typelib.KindAlias
	default: return ""
	}
}

// SnapshotType reads and combines the type-level, function, variable and
// implemented-interface metadata into one portable typelib.Type value.
func nativeAutomationPortableType(
	metadata NativeAutomationTypeInfoMetadata,
	functions []NativeAutomationFunctionMetadata,
	variables []NativeAutomationVariableMetadata,
	implemented []NativeAutomationImplementedTypeMetadata,
) typelib.Type {
	result := typelib.Type{
		Name: metadata.Name,
		Kind: nativeAutomationTypeKind(metadata.TypeKind),
		GUID: metadata.GUID.String(),
		Hidden: metadata.TypeFlags&0x0010 != 0,
		Restricted: metadata.TypeFlags&0x0200 != 0,
		BaseType: metadata.BaseType,
		BaseTypeLibrary: metadata.BaseTypeLibrary,
		Members: make([]typelib.Member, len(functions)),
		Variables: make([]typelib.Variable, len(variables)),
		ImplementedInterfaces: make([]typelib.ImplementedInterface, len(implemented)),
	}
	for i, function := range functions { result.Members[i] = nativeAutomationFunctionMember(function) }
	for i, variable := range variables { result.Variables[i] = nativeAutomationVariable(variable) }
	for i, value := range implemented {
		relation := nativeAutomationImplementedInterface(value)
		result.ImplementedInterfaces[i] = relation
		if relation.Default {
			result.DefaultInterface = relation.Reference.Name
			ref := relation.Reference
			result.DefaultInterfaceRef = &ref
		}
		if relation.Source {
			result.SourceInterfaces = append(result.SourceInterfaces, relation.Reference.Name)
			result.SourceInterfaceRefs = append(result.SourceInterfaceRefs, relation.Reference)
		}
	}
	return result
}

// SnapshotType reads and combines type-level, function, variable and
// implemented-interface metadata into one portable typelib.Type value.
// nativeAutomationValidateEnumVariables enforces the Automation enum representation:
// every enum member is a constant whose value is a signed 32-bit VT_I4.
func nativeAutomationValidateEnumVariables(variables []NativeAutomationVariableMetadata) error {
	for index, variable := range variables {
		if variable.Kind != 2 || !variable.HasValue || variable.Value == nil {
			return fmt.Errorf("enum member %d (%q) must be a constant with a value", index, variable.Name)
		}
		if variable.Value.Kind != typelib.VariantI4 {
			return fmt.Errorf("enum member %d (%q) has value kind %q; expected signed 32-bit VT_I4", index, variable.Name, variable.Value.Kind)
		}
		if err := variable.Value.Validate(); err != nil {
			return fmt.Errorf("enum member %d (%q) has invalid value: %w", index, variable.Name, err)
		}
	}
	return nil
}

func (info *NativeAutomationTypeInfo) SnapshotType() (typelib.Type, error) {
	var result typelib.Type
	metadata, err := info.Metadata()
	if err != nil { return result, err }
	functions, err := info.Functions()
	if err != nil { return result, err }
	variables, err := info.Variables()
	if err != nil { return result, err }
	if metadata.TypeKind == 0 {
		if err := nativeAutomationValidateEnumVariables(variables); err != nil {
			return result, fmt.Errorf("enum %q: %w", metadata.Name, err)
		}
	}
	implemented, err := info.ImplementedTypes()
	if err != nil { return result, err }
	return nativeAutomationPortableType(metadata, functions, variables, implemented), nil
}


type nativeAutomationTypeLibAttrLayout struct {
	GUID NativeAutomationTypeLibGUID
	LCID uint32
	SystemKind int32
	MajorVersion uint16
	MinorVersion uint16
	Flags uint16
	_ uint16
}

// NativeAutomationTypeLibraryAttrReleaseError retains a failed ReleaseTLibAttr
// cleanup obligation so callers can retry without losing the descriptor pointer.
type NativeAutomationTypeLibraryAttrReleaseError struct {
	Cause   error
	Cleanup *AutomationResourceScope
}

func (err *NativeAutomationTypeLibraryAttrReleaseError) Error() string {
	if err == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%v (ITypeLib TLIBATTR release remains pending)", err.Cause)
}

func (err *NativeAutomationTypeLibraryAttrReleaseError) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.Cause
}

func (err *NativeAutomationTypeLibraryAttrReleaseError) RetryCleanup() error {
	if err == nil || err.Cleanup == nil {
		return nil
	}
	return err.Cleanup.Close()
}

var nativeTypeLibAttrReleaseCall = func(function, libraryPointer, descriptorPointer uintptr) {
	syscall.SyscallN(function, libraryPointer, descriptorPointer)
}

func nativeAutomationReleaseTypeLibraryAttr(function, libraryPointer, descriptorPointer uintptr) error {
	if descriptorPointer == 0 {
		return nil
	}
	// A pending TLIBATTR release may be retried after the caller closes its
	// ITypeLib wrapper. Retain an independent reference until the descriptor
	// is released, just as for ITypeInfo descriptors.
	if err := addRefNativeAutomationInterface(libraryPointer); err != nil {
		retainErr := fmt.Errorf("retain ITypeLib for TLIBATTR cleanup: %w", err)
		releaseErr := runNativeAutomationCallback("ITypeLib.ReleaseTLibAttr", func() error {
			nativeTypeLibAttrReleaseCall(function, libraryPointer, descriptorPointer)
			return nil
		})
		runtime.KeepAlive(libraryPointer)
		return errors.Join(retainErr, releaseErr)
	}
	var cleanup AutomationResourceScope
	descriptorReleased := false
	if _, err := cleanup.Own(func() error {
		if !descriptorReleased {
			if releaseErr := runNativeAutomationCallback("ITypeLib.ReleaseTLibAttr", func() error {
				nativeTypeLibAttrReleaseCall(function, libraryPointer, descriptorPointer)
				return nil
			}); releaseErr != nil {
				return releaseErr
			}
			descriptorReleased = true
		}
		// If releasing the retained owner fails, retry only that Release.
		return releaseNativeAutomationInterface(libraryPointer)
	}); err != nil {
		_ = releaseNativeAutomationInterface(libraryPointer)
		return &NativeAutomationTypeLibraryAttrReleaseError{
			Cause: fmt.Errorf("register ITypeLib TLIBATTR cleanup: %w", err), Cleanup: &cleanup,
		}
	}
	if err := cleanup.Close(); err != nil {
		runtime.KeepAlive(libraryPointer)
		return &NativeAutomationTypeLibraryAttrReleaseError{
			Cause: fmt.Errorf("ITypeLib.ReleaseTLibAttr: %w", err), Cleanup: &cleanup,
		}
	}
	runtime.KeepAlive(libraryPointer)
	return nil
}

type NativeAutomationTypeLibraryMetadata struct {
	GUID NativeAutomationTypeLibGUID
	LCID uint32
	SystemKind int32
	MajorVersion uint16
	MinorVersion uint16
	Flags uint16
	Name string
	Documentation string
	HelpContext uint32
	HelpFile string
}

func (library *NativeAutomationTypeLibrary) Metadata() (result NativeAutomationTypeLibraryMetadata, retErr error) {
	pointer, unlock, err := library.lockPointer()
	if err != nil { return result, err }
	defer unlock()
	getAttr, err := nativeAutomationTypeLibMethod(pointer, 7, "GetLibAttr")
	if err != nil { return result, err }
	releaseAttr, err := nativeAutomationTypeLibMethod(pointer, 12, "ReleaseTLibAttr")
	if err != nil { return result, err }
	var attrPointer uintptr
	hr, _, _ := syscall.SyscallN(getAttr, pointer, uintptr(unsafe.Pointer(&attrPointer)))
	if int32(hr) < 0 {
		failure := fmt.Errorf("ITypeLib.GetLibAttr failed: HRESULT 0x%08X", uint32(hr))
		if attrPointer != 0 {
			if releaseErr := nativeAutomationReleaseTypeLibraryAttr(releaseAttr, pointer, attrPointer); releaseErr != nil {
				failure = errors.Join(failure, releaseErr)
			}
		}
		return result, failure
	}
	if attrPointer == 0 { return result, errors.New("ITypeLib.GetLibAttr returned nil TLIBATTR") }
	if err := nativeAutomationValidateDescriptorPointer(attrPointer, unsafe.Alignof(nativeAutomationTypeLibAttrLayout{}), "TLIBATTR"); err != nil {
		if releaseErr := nativeAutomationReleaseTypeLibraryAttr(releaseAttr, pointer, attrPointer); releaseErr != nil {
			return result, errors.Join(err, releaseErr)
		}
		return result, err
	}
	defer func() {
		if releaseErr := nativeAutomationReleaseTypeLibraryAttr(releaseAttr, pointer, attrPointer); releaseErr != nil {
			retErr = errors.Join(retErr, releaseErr)
		}
	}()
	attr := *(*nativeAutomationTypeLibAttrLayout)(unsafe.Pointer(attrPointer))
	result.GUID = attr.GUID
	result.LCID = attr.LCID
	result.SystemKind = attr.SystemKind
	result.MajorVersion = attr.MajorVersion
	result.MinorVersion = attr.MinorVersion
	result.Flags = attr.Flags

	getDocumentation, err := nativeAutomationTypeLibMethod(pointer, 9, "GetDocumentation")
	if err != nil { return result, err }
	var name, documentation, helpFile uintptr
	var helpContext uint32
	hr, _, _ = syscall.SyscallN(getDocumentation, pointer, ^uintptr(0),
		uintptr(unsafe.Pointer(&name)), uintptr(unsafe.Pointer(&documentation)),
		uintptr(unsafe.Pointer(&helpContext)), uintptr(unsafe.Pointer(&helpFile)))
	defer func() {
		if releaseErr := nativeAutomationReleaseBSTRs(name, documentation, helpFile); releaseErr != nil {
			retErr = errors.Join(retErr, releaseErr)
		}
	}()
	if int32(hr) < 0 {
		return result, fmt.Errorf("ITypeLib.GetDocumentation failed: HRESULT 0x%08X", uint32(hr))
	}
	result.Name = nativeAutomationCopyBSTR(name)
	result.Documentation = nativeAutomationCopyBSTR(documentation)
	result.HelpContext = helpContext
	result.HelpFile = nativeAutomationCopyBSTR(helpFile)
	runtime.KeepAlive(library)
	return result, nil
}

func nativeAutomationPortableLibraryIdentity(metadata NativeAutomationTypeLibraryMetadata) typelib.Identity {
	return typelib.Identity{
		GUID: metadata.GUID.String(),
		Version: fmt.Sprintf("%d.%d", metadata.MajorVersion, metadata.MinorVersion),
		LCID: strconv.FormatUint(uint64(metadata.LCID), 10),
	}
}

// nativeAutomationAppendType places TKIND_MODULE VARDESC entries in the
// library-level variable table; all other type-owned variables stay attached
// to their declaring type.
func nativeAutomationAppendType(library *typelib.Library, value typelib.Type) {
	if library == nil { return }
	if value.Kind == typelib.KindModule {
		library.Variables = append(library.Variables, value.Variables...)
		value.Variables = nil
	}
	library.Types = append(library.Types, value)
}

// nativeAutomationSnapshotTypeInfo guarantees a child ITypeInfo release attempt
// if copying its metadata panics, while preserving normal-path Close errors.
func nativeAutomationSnapshotTypeInfo(
	snapshot func() (typelib.Type, error),
	closeInfo func() error,
) (value typelib.Type, snapshotErr, closeErr error) {
	completed := false
	defer func() {
		if !completed {
			_ = closeInfo()
		}
	}()
	value, snapshotErr = snapshot()
	// The snapshot callback has returned, so ownership cleanup is now the
	// normal path. Mark it complete before invoking Close: if Close itself
	// panics, the fallback must not issue a second Release against the same
	// COM reference.
	completed = true
	closeErr = closeInfo()
	return value, snapshotErr, closeErr
}

// Snapshot loads every exported ITypeInfo into a host-neutral typelib.Library.
// Each child ITypeInfo is independently acquired and released during the pass.
func (library *NativeAutomationTypeLibrary) Snapshot() (*typelib.Library, error) {
	metadata, err := library.Metadata()
	if err != nil { return nil, err }
	count, err := library.TypeInfoCount()
	if err != nil { return nil, err }
	result := &typelib.Library{
		Identity: nativeAutomationPortableLibraryIdentity(metadata),
		Name: metadata.Name,
		Major: metadata.MajorVersion,
		Minor: metadata.MinorVersion,
		LCID: strconv.FormatUint(uint64(metadata.LCID), 10),
		Types: make([]typelib.Type, 0, count),
	}
	for index := uint32(0); index < count; index++ {
		info, acquireErr := library.TypeInfo(index)
		if acquireErr != nil { return nil, fmt.Errorf("ITypeLib.GetTypeInfo(%d): %w", index, acquireErr) }
		// Keep an immediate fallback for an unexpected panic while copying the
		// type. The helper reports ordinary release errors without issuing a
		// redundant second Close after a successful normal-path release.
		typeValue, snapshotErr, closeErr := nativeAutomationSnapshotTypeInfo(info.SnapshotType, info.Close)
		var typeErrors []error
		if snapshotErr != nil { typeErrors = append(typeErrors, fmt.Errorf("type info %d snapshot: %w", index, snapshotErr)) }
		if closeErr != nil { typeErrors = append(typeErrors, fmt.Errorf("type info %d release: %w", index, closeErr)) }
		if err := errors.Join(typeErrors...); err != nil { return nil, err }
		nativeAutomationAppendType(result, typeValue)
	}
	// Collect every external type-library identity referenced by the copied
	// descriptors. The portable validator requires references to be declared.
	references := make(map[string]typelib.Identity)
	addReference := func(identity *typelib.Identity) {
		if identity == nil || identity.Key() == result.Identity.Key() { return }
		references[identity.Key()] = *identity
	}
	for _, variable := range result.Variables { addReference(variable.TypeLibrary) }
	for _, typ := range result.Types {
		addReference(typ.BaseTypeLibrary)
		if typ.DefaultInterfaceRef != nil { addReference(typ.DefaultInterfaceRef.Library) }
		for _, source := range typ.SourceInterfaceRefs { addReference(source.Library) }
		for _, implemented := range typ.ImplementedInterfaces { addReference(implemented.Reference.Library) }
		for _, variable := range typ.Variables { addReference(variable.TypeLibrary) }
		for _, member := range typ.Members {
			addReference(member.ReturnTypeLibrary)
			for _, parameter := range member.Parameters { addReference(parameter.TypeLibrary) }
		}
	}
	referenceKeys := make([]string, 0, len(references))
	for key := range references { referenceKeys = append(referenceKeys, key) }
	sort.Strings(referenceKeys)
	for _, key := range referenceKeys { result.References = append(result.References, references[key]) }
	if err := result.Validate(); err != nil { return nil, fmt.Errorf("native TypeLib snapshot is invalid: %w", err) }
	return result, nil
}

// NativeAutomationTypeInfo owns an ITypeInfo reference returned by GetTypeInfo.
type nativeAutomationTypeInfoCloseAttempt struct {
	done chan struct{}
	err  error
}

type NativeAutomationTypeInfo struct {
	mu           sync.Mutex
	pointer      uintptr
	closeAttempt *nativeAutomationTypeInfoCloseAttempt
}

// nativeAutomationTypeInfoMethod validates an ITypeInfo object and one vtable
// entry before an indirect call. Descriptor release slots are checked before
// acquiring descriptors so every successful acquisition has a callable release.
func nativeAutomationTypeInfoMethod(pointer, slot uintptr, label string) (uintptr, error) {
	if pointer == 0 {
		return 0, errors.New("ITypeInfo pointer is nil")
	}
	vtable := *(*uintptr)(unsafe.Pointer(pointer))
	if vtable == 0 {
		return 0, errors.New("ITypeInfo vtable is nil")
	}
	entrySize := unsafe.Sizeof(uintptr(0))
	if slot > (^uintptr(0))/entrySize {
		return 0, fmt.Errorf("ITypeInfo %s vtable slot overflows uintptr", label)
	}
	offset := slot * entrySize
	if offset > (^uintptr(0))-vtable {
		return 0, fmt.Errorf("ITypeInfo %s vtable address overflows uintptr", label)
	}
	method := *(*uintptr)(unsafe.Pointer(vtable + offset))
	if method == 0 {
		return 0, fmt.Errorf("ITypeInfo %s vtable method is nil", label)
	}
	return method, nil
}

func (info *NativeAutomationTypeInfo) Close() error {
	if info == nil {
		return nil
	}
	info.mu.Lock()
	if attempt := info.closeAttempt; attempt != nil {
		info.mu.Unlock()
		<-attempt.done
		return attempt.err
	}
	pointer := info.pointer
	if pointer == 0 {
		info.mu.Unlock()
		return nil
	}
	attempt := &nativeAutomationTypeInfoCloseAttempt{done: make(chan struct{})}
	info.closeAttempt = attempt
	// Hide the pointer from other methods while Release runs outside the lock.
	info.pointer = 0
	info.mu.Unlock()

	// A recovered callback panic or lookup error restores ownership for retry.
	err := releaseNativeAutomationInterface(pointer)
	runtime.KeepAlive(info)

	info.mu.Lock()
	if err != nil && info.pointer == 0 {
		info.pointer = pointer
	}
	attempt.err = err
	info.closeAttempt = nil
	close(attempt.done)
	info.mu.Unlock()
	return err
}

func nativeAutomationIUnknownReleaseMethod(pointer uintptr) (uintptr, error) {
	return nativeAutomationTypeInfoMethod(pointer, 2, "IUnknown.Release")
}

// NativeAutomationCOMPointerReleaseError preserves an unexpected COM
// reference whose compensating Release failed. The cleanup scope keeps the
// exact pointer reachable so callers can retry without repeating acquisition.
type NativeAutomationCOMPointerReleaseError struct {
	Cause   error
	Cleanup *AutomationResourceScope
}

func (err *NativeAutomationCOMPointerReleaseError) Error() string {
	if err == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%v (COM pointer Release remains pending)", err.Cause)
}

func (err *NativeAutomationCOMPointerReleaseError) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.Cause
}

// RetryCleanup retries only the pending Release operation.
func (err *NativeAutomationCOMPointerReleaseError) RetryCleanup() error {
	if err == nil || err.Cleanup == nil {
		return nil
	}
	return err.Cleanup.Close()
}

func nativeAutomationReleaseCOMPointer(pointer uintptr) error {
	if pointer == 0 {
		return nil
	}
	var cleanup AutomationResourceScope
	if _, err := cleanup.Own(func() error {
		return releaseNativeAutomationInterface(pointer)
	}); err != nil {
		return &NativeAutomationCOMPointerReleaseError{
			Cause:   fmt.Errorf("register COM pointer Release: %w", err),
			Cleanup: &cleanup,
		}
	}
	if err := cleanup.Close(); err != nil {
		return &NativeAutomationCOMPointerReleaseError{
			Cause:   fmt.Errorf("release COM pointer: %w", err),
			Cleanup: &cleanup,
		}
	}
	return nil
}
