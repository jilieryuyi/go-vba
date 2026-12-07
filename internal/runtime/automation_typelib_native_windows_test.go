//go:build windows && amd64

package runtime

import (\n "testing"\n "unsafe"\n)

func TestNativeAutomationTypeLibGUIDString(t *testing.T) {
	guid := NativeAutomationTypeLibGUID{
		Data1: 0x00112233, Data2: 0x4455, Data3: 0x6677,
		Data4: [8]byte{0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff},
	}
	if got, want := guid.String(), "{00112233-4455-6677-8899-AABBCCDDEEFF}"; got != want {
		t.Fatalf("GUID string = %q, want %q", got, want)
	}
}

func TestNativeAutomationTypeLibraryClosedState(t *testing.T) {
	var nilLibrary *NativeAutomationTypeLibrary
	if err := nilLibrary.Close(); err != nil { t.Fatalf("nil Close: %v", err) }
	if _, err := nilLibrary.TypeInfoCount(); err == nil { t.Fatal("nil library unexpectedly accepted") }

	library := &NativeAutomationTypeLibrary{}
	if err := library.Close(); err != nil { t.Fatalf("zero-value Close: %v", err) }
	if _, err := library.TypeInfoCount(); err == nil { t.Fatal("closed library unexpectedly accepted") }
	if _, err := library.TypeInfo(0); err == nil { t.Fatal("closed library unexpectedly returned ITypeInfo") }
	if err := library.Close(); err != nil { t.Fatalf("second Close: %v", err) }
}

func TestNativeAutomationTypeInfoCloseIsIdempotent(t *testing.T) {
	var nilInfo *NativeAutomationTypeInfo
	if err := nilInfo.Close(); err != nil { t.Fatalf("nil Close: %v", err) }
	info := &NativeAutomationTypeInfo{}
	if err := info.Close(); err != nil { t.Fatalf("zero-value Close: %v", err) }
	if err := info.Close(); err != nil { t.Fatalf("second Close: %v", err) }
}

func TestNativeAutomationTypeAttrLayoutSize(t *testing.T) {
	if got, want := unsafe.Sizeof(nativeAutomationTypeAttrLayout{}), uintptr(96); got != want {
		t.Fatalf("TYPEATTR layout size = %d, want %d", got, want)
	}
}

func TestNativeAutomationTypeInfoMetadataRejectsClosedHandle(t *testing.T) {
	var nilInfo *NativeAutomationTypeInfo
	if _, err := nilInfo.Metadata(); err == nil { t.Fatal("nil ITypeInfo unexpectedly accepted") }
	info := &NativeAutomationTypeInfo{}
	if _, err := info.Metadata(); err == nil { t.Fatal("closed ITypeInfo unexpectedly accepted") }
}
