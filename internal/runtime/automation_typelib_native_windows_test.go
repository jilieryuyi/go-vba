//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"math"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/jilieryuyi/go-vba/internal/typelib"
)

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

func TestLoadNativeAutomationTypeLibraryReleasesUnexpectedFailureOutput(t *testing.T) {
	originalCall := nativeLoadRegTypeLibCall
	originalRelease := nativeCOMReleaseCall
	defer func() {
		nativeLoadRegTypeLibCall = originalCall
		nativeCOMReleaseCall = originalRelease
	}()

	pointer, keepAlive := newFakeNativeAutomationReferencePointerForTypeLibTest()
	defer keepAlive()
	const failureHRESULT = uintptr(0x80004005)
	var releases int
	nativeLoadRegTypeLibCall = func(guid, major, minor, lcid, output uintptr) (uintptr, uintptr, error) {
		*(*uintptr)(unsafe.Pointer(output)) = pointer
		return failureHRESULT, 0, errors.New("injected LoadRegTypeLib failure")
	}
	nativeCOMReleaseCall = func(function, got uintptr) {
		if got != pointer { t.Errorf("Release pointer = %#x, want %#x", got, pointer) }
		releases++
	}

	library, err := LoadNativeAutomationTypeLibrary(NativeAutomationTypeLibGUID{}, 1, 0, 0)
	if library != nil { t.Fatal("failed LoadRegTypeLib returned a library wrapper") }
	if err == nil || !strings.Contains(err.Error(), "HRESULT 0x80004005") {
		t.Fatalf("LoadRegTypeLib error = %v, want injected HRESULT", err)
	}
	if releases != 1 { t.Fatalf("unexpected output Release calls = %d, want 1", releases) }
}

func TestLoadNativeAutomationTypeLibraryTransfersSuccessfulReference(t *testing.T) {
	originalCall := nativeLoadRegTypeLibCall
	originalRelease := nativeCOMReleaseCall
	defer func() {
		nativeLoadRegTypeLibCall = originalCall
		nativeCOMReleaseCall = originalRelease
	}()

	pointer, keepAlive := newFakeNativeAutomationReferencePointerForTypeLibTest()
	defer keepAlive()
	var releases int
	nativeLoadRegTypeLibCall = func(guid, major, minor, lcid, output uintptr) (uintptr, uintptr, error) {
		*(*uintptr)(unsafe.Pointer(output)) = pointer
		return 0, 0, nil
	}
	nativeCOMReleaseCall = func(function, got uintptr) {
		if got != pointer { t.Errorf("Release pointer = %#x, want %#x", got, pointer) }
		releases++
	}

	library, err := LoadNativeAutomationTypeLibrary(NativeAutomationTypeLibGUID{}, 1, 0, 0)
	if err != nil { t.Fatalf("LoadNativeAutomationTypeLibrary: %v", err) }
	if library == nil || library.pointer != pointer {
		t.Fatalf("loaded library = %#v, want wrapper owning %#x", library, pointer)
	}
	if releases != 0 { t.Fatalf("Release calls before Close = %d, want 0", releases) }
	if err := library.Close(); err != nil { t.Fatalf("Close: %v", err) }
	if releases != 1 { t.Fatalf("Release calls after Close = %d, want 1", releases) }
}

func TestNativeAutomationTypeInfoCloseRetainsPointerAfterReleasePanic(t *testing.T) {
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()

	pointer, keepAlive := newFakeNativeAutomationReferencePointerForTypeLibTest()
	defer keepAlive()
	info := &NativeAutomationTypeInfo{pointer: pointer}
	panicCause := errors.New("injected ITypeInfo Release panic")
	attempts := 0
	nativeCOMReleaseCall = func(function, gotPointer uintptr) {
		if gotPointer != pointer {
			t.Errorf("Release pointer = %#x, want %#x", gotPointer, pointer)
		}
		attempts++
		if attempts == 1 {
			panic(panicCause)
		}
	}

	if err := info.Close(); !errors.Is(err, panicCause) {
		t.Fatalf("first Close error = %v, want recovered Release panic", err)
	}
	if info.pointer != pointer {
		t.Fatalf("pointer after failed Release = %#x, want retained %#x", info.pointer, pointer)
	}
	if err := info.Close(); err != nil {
		t.Fatalf("second Close retry: %v", err)
	}
	if info.pointer != 0 || attempts != 2 {
		t.Fatalf("pointer = %#x, Release attempts = %d; want closed pointer and two attempts", info.pointer, attempts)
	}
	if err := info.Close(); err != nil {
		t.Fatalf("third Close: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("Release attempts after idempotent Close = %d, want 2", attempts)
	}
}

func TestNativeAutomationTypeInfoCloseIsIdempotent(t *testing.T) {
	var nilInfo *NativeAutomationTypeInfo
	if err := nilInfo.Close(); err != nil { t.Fatalf("nil Close: %v", err) }
	info := &NativeAutomationTypeInfo{}
	if err := info.Close(); err != nil { t.Fatalf("zero-value Close: %v", err) }
	if err := info.Close(); err != nil { t.Fatalf("second Close: %v", err) }
}

func TestNativeAutomationTypeLibraryCloseRetainsPointerAfterReleasePanic(t *testing.T) {
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()

	pointer, keepAlive := newFakeNativeAutomationReferencePointerForTypeLibTest()
	defer keepAlive()
	library := &NativeAutomationTypeLibrary{pointer: pointer}
	panicCause := errors.New("injected ITypeLib Release panic")
	attempts := 0
	nativeCOMReleaseCall = func(function, gotPointer uintptr) {
		if gotPointer != pointer {
			t.Errorf("Release pointer = %#x, want %#x", gotPointer, pointer)
		}
		attempts++
		if attempts == 1 {
			panic(panicCause)
		}
	}

	if err := library.Close(); !errors.Is(err, panicCause) {
		t.Fatalf("first Close error = %v, want recovered Release panic", err)
	}
	if library.pointer != pointer {
		t.Fatalf("pointer after failed Release = %#x, want retained %#x", library.pointer, pointer)
	}
	if err := library.Close(); err != nil {
		t.Fatalf("second Close retry: %v", err)
	}
	if library.pointer != 0 || attempts != 2 {
		t.Fatalf("pointer = %#x, Release attempts = %d; want closed pointer and two attempts", library.pointer, attempts)
	}
	if err := library.Close(); err != nil {
		t.Fatalf("third Close: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("Release attempts after idempotent Close = %d, want 2", attempts)
	}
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

func TestNativeAutomationTypeLibDescriptorABIFieldOffsets(t *testing.T) {
	checks := []struct { name string; got, want uintptr }{
		{"TYPEATTR.TypeKind", unsafe.Offsetof(nativeAutomationTypeAttrLayout{}.TypeKind), 44},
		{"TYPEATTR.FunctionCount", unsafe.Offsetof(nativeAutomationTypeAttrLayout{}.FunctionCount), 48},
		{"TYPEATTR.AliasTypeDesc", unsafe.Offsetof(nativeAutomationTypeAttrLayout{}.AliasTypeDesc), 64},
		{"TYPEDESC.VARTYPE", unsafe.Offsetof(nativeAutomationTypeDescLayout{}.VARTYPE), 8},
		{"PARAMDESC.Flags", unsafe.Offsetof(nativeAutomationParamDescLayout{}.Flags), 8},
		{"ELEMDESC.Param", unsafe.Offsetof(nativeAutomationElemDescLayout{}.Param), 16},
		{"FUNCDESC.Return", unsafe.Offsetof(nativeAutomationFuncDescLayout{}.Return), 16},
		{"FUNCDESC.ParameterCount", unsafe.Offsetof(nativeAutomationFuncDescLayout{}.ParameterCount), 48},
		{"FUNCDESC.Parameters", unsafe.Offsetof(nativeAutomationFuncDescLayout{}.Parameters), 72},
		{"FUNCDESC.FunctionFlags", unsafe.Offsetof(nativeAutomationFuncDescLayout{}.FunctionFlags), 80},
		{"VARDESC.Value", unsafe.Offsetof(nativeAutomationVarDescLayout{}.Value), 16},
		{"VARDESC.Element", unsafe.Offsetof(nativeAutomationVarDescLayout{}.Element), 24},
		{"VARDESC.VariableKind", unsafe.Offsetof(nativeAutomationVarDescLayout{}.VariableKind), 60},
		{"PARAMDESCEX.Default", unsafe.Offsetof(nativeAutomationParamDescExLayout{}.Default), 8},
	}
	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s offset = %d, want %d", check.name, check.got, check.want)
		}
	}
}

func TestNativeAutomationTypeLibDescriptorABISizes(t *testing.T) {
	checks := []struct{name string; got, want uintptr}{
		{"TYPEATTR", unsafe.Sizeof(nativeAutomationTypeAttrLayout{}), 96},
		{"TYPEDESC", unsafe.Sizeof(nativeAutomationTypeDescLayout{}), 16},
		{"PARAMDESC", unsafe.Sizeof(nativeAutomationParamDescLayout{}), 16},
		{"ELEMDESC", unsafe.Sizeof(nativeAutomationElemDescLayout{}), 32},
		{"FUNCDESC", unsafe.Sizeof(nativeAutomationFuncDescLayout{}), 88},
		{"VARIANT", unsafe.Sizeof(nativeAutomationVariantLayout{}), 24},
		{"PARAMDESCEX", unsafe.Sizeof(nativeAutomationParamDescExLayout{}), 32},
		{"TLIBATTR", unsafe.Sizeof(nativeAutomationTypeLibAttrLayout{}), 32},
		{"VARDESC", unsafe.Sizeof(nativeAutomationVarDescLayout{}), 64},
		{"ARRAYDESC", unsafe.Sizeof(nativeAutomationArrayDescLayout{}), 32},
	}
	for _, check := range checks {
		if check.got != check.want { t.Errorf("%s size = %d, want %d", check.name, check.got, check.want) }
	}
}

func TestNativeAutomationDescriptorCountValidation(t *testing.T) {
	for _, count := range []uint16{0, 1, 4096} {
		if err := nativeAutomationValidateDescriptorCount(count, "descriptor"); err != nil {
			t.Errorf("valid descriptor count %d rejected: %v", count, err)
		}
	}
	if err := nativeAutomationValidateDescriptorCount(4097, "descriptor"); err == nil {
		t.Fatal("excessive descriptor count accepted")
	}
}

func TestNativeAutomationDescriptorPointerAlignment(t *testing.T) {
	alignment := unsafe.Alignof(nativeAutomationTypeDescLayout{})
	if err := nativeAutomationValidateDescriptorPointer(alignment, alignment, "TYPEDESC"); err != nil {
		t.Fatalf("aligned descriptor pointer rejected: %v", err)
	}
	for _, pointer := range []uintptr{0, 1, alignment + 1} {
		if err := nativeAutomationValidateDescriptorPointer(pointer, alignment, "TYPEDESC"); err == nil {
			t.Errorf("invalid descriptor pointer 0x%X accepted", pointer)
		}
	}
	if err := nativeAutomationValidateDescriptorPointer(alignment, 0, "TYPEDESC"); err == nil {
		t.Fatal("zero alignment accepted")
	}
}

func TestNativeAutomationOptionalParameterCountValidation(t *testing.T) {
	for _, test := range []struct {
		name string
		optional int16
		parameters int16
		wantErr bool
	}{
		{name: "none", optional: 0, parameters: 0},
		{name: "all optional", optional: 3, parameters: 3},
		{name: "some optional", optional: 1, parameters: 3},
		{name: "variable arguments sentinel", optional: -1, parameters: 0},
		{name: "negative below sentinel", optional: -2, parameters: 3, wantErr: true},
		{name: "greater than parameter count", optional: 4, parameters: 3, wantErr: true},
		{name: "negative parameter count", optional: 0, parameters: -1, wantErr: true},
		{name: "excessive parameter count", optional: 0, parameters: 4097, wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := nativeAutomationValidateOptionalParameterCount(test.optional, test.parameters)
			if (err != nil) != test.wantErr {
				t.Fatalf("validate optional=%d parameters=%d error=%v, wantErr %v", test.optional, test.parameters, err, test.wantErr)
			}
		})
	}
}

func TestNativeAutomationParameterArrayValidation(t *testing.T) {
	if values, err := nativeAutomationParameterArray(0, 0); err != nil || len(values) != 0 {
		t.Fatalf("empty parameter array = %#v, %v", values, err)
	}
	if _, err := nativeAutomationParameterArray(0, 1); err == nil {
		t.Fatal("nil non-empty parameter array was accepted")
	}
	if _, err := nativeAutomationParameterArray(1, 1); err == nil {
		t.Fatal("misaligned parameter array was accepted")
	}
	if _, err := nativeAutomationParameterArray(unsafe.Alignof(nativeAutomationElemDescLayout{}), -1); err == nil {
		t.Fatal("negative parameter count was accepted")
	}
	if _, err := nativeAutomationParameterArray(unsafe.Alignof(nativeAutomationElemDescLayout{}), 4097); err == nil {
		t.Fatal("excessive parameter count was accepted")
	}
	nearAddressLimit := ^uintptr(0) - (unsafe.Alignof(nativeAutomationElemDescLayout{}) - 1)
	if _, err := nativeAutomationParameterArray(nearAddressLimit, 1); err == nil {
		t.Fatal("parameter array address overflow was accepted")
	}
	values := [2]nativeAutomationElemDescLayout{
		{Type: nativeAutomationTypeDescLayout{VARTYPE: 3}},
		{Type: nativeAutomationTypeDescLayout{VARTYPE: 8}},
	}
	got, err := nativeAutomationParameterArray(uintptr(unsafe.Pointer(&values[0])), 2)
	if err != nil {
		t.Fatalf("valid parameter array rejected: %v", err)
	}
	if len(got) != 2 || got[0].Type.VARTYPE != 3 || got[1].Type.VARTYPE != 8 {
		t.Fatalf("parameter array contents = %#v", got)
	}
}

func TestNativeAutomationReadVariantPointerValidatesAlignment(t *testing.T) {
	if _, err := nativeAutomationReadVariantPointer(0); err == nil {
		t.Fatal("nil constant VARIANT pointer unexpectedly accepted")
	}
	storage := struct {
		_ uintptr
		value nativeAutomationVariantLayout
	}{value: nativeAutomationVariantLayout{VARTYPE: 3}}
	pointer := uintptr(unsafe.Pointer(&storage.value))
	if pointer%unsafe.Alignof(uintptr(0)) != 0 {
		t.Fatalf("test VARIANT storage is not naturally aligned: 0x%X", pointer)
	}
	if _, err := nativeAutomationReadVariantPointer(pointer + 1); err == nil {
		t.Fatal("misaligned constant VARIANT pointer unexpectedly accepted")
	}
	got, err := nativeAutomationReadVariantPointer(pointer)
	if err != nil || got.VARTYPE != 3 {
		t.Fatalf("aligned constant VARIANT = %#v, %v", got, err)
	}
}

func TestNativeAutomationReadParamDescExValidatesBeforeReading(t *testing.T) {
	if _, err := nativeAutomationReadParamDescEx(nil); err == nil {
		t.Fatal("nil PARAMDESCEX unexpectedly accepted")
	}

	descriptor := nativeAutomationParamDescExLayout{
		Size: uint32(unsafe.Sizeof(nativeAutomationParamDescExLayout{})),
		Default: nativeAutomationVariantLayout{VARTYPE: 3},
	}
	if _, err := nativeAutomationReadParamDescEx(unsafe.Pointer(&descriptor)); err != nil {
		t.Fatalf("valid PARAMDESCEX rejected: %v", err)
	}

	for _, size := range []uint32{0, 4, uint32(unsafe.Sizeof(nativeAutomationParamDescExLayout{})) - 1} {
		descriptor.Size = size
		if _, err := nativeAutomationReadParamDescEx(unsafe.Pointer(&descriptor)); err == nil {
			t.Errorf("PARAMDESCEX size %d unexpectedly accepted", size)
		}
	}
	descriptor.Size = uint32(unsafe.Sizeof(nativeAutomationParamDescExLayout{}))
	if got, err := nativeAutomationReadParamDescEx(unsafe.Pointer(&descriptor)); err != nil || got.Default.VARTYPE != 3 {
		t.Fatalf("valid descriptor after truncated cases = %#v, %v", got, err)
	}
}

func TestNativeAutomationParameterDefaultFlagGate(t *testing.T) {
	// FOPT without FHASDEFAULT must not inspect Extra, even when it is nil.
	if value, hasDefault, err := nativeAutomationParameterDefault(typelib.ParamFlagOptional, nil); err != nil || hasDefault || value != nil {
		t.Fatalf("optional-only parameter default = %#v, %v, %v", value, hasDefault, err)
	}
	if value, hasDefault, err := nativeAutomationParameterDefault(0, nil); err != nil || hasDefault || value != nil {
		t.Fatalf("parameter without default flags = %#v, %v, %v", value, hasDefault, err)
	}
	if _, hasDefault, err := nativeAutomationParameterDefault(typelib.ParamFlagHasDefault, nil); err == nil || hasDefault {
		t.Fatalf("FHASDEFAULT with nil descriptor = hasDefault %v, err %v", hasDefault, err)
	}

	descriptor := nativeAutomationParamDescExLayout{
		Size: 0,
		Default: nativeAutomationVariantLayout{VARTYPE: 3},
	}
	// Even a non-nil but malformed Extra must remain untouched for FOPT alone.
	if value, hasDefault, err := nativeAutomationParameterDefault(typelib.ParamFlagOptional, unsafe.Pointer(&descriptor)); err != nil || hasDefault || value != nil {
		t.Fatalf("optional-only parameter inspected malformed Extra = %#v, %v, %v", value, hasDefault, err)
	}

	descriptor.Size = uint32(unsafe.Sizeof(nativeAutomationParamDescExLayout{}))
	value, hasDefault, err := nativeAutomationParameterDefault(typelib.ParamFlagHasDefault, unsafe.Pointer(&descriptor))
	if err != nil || !hasDefault || value == nil || value.Kind != typelib.VariantI4 {
		t.Fatalf("FHASDEFAULT with valid descriptor = %#v, %v, %v", value, hasDefault, err)
	}
	descriptor.Size = 4
	if _, hasDefault, err := nativeAutomationParameterDefault(typelib.ParamFlagHasDefault, unsafe.Pointer(&descriptor)); err == nil || hasDefault {
		t.Fatalf("FHASDEFAULT with truncated descriptor = hasDefault %v, err %v", hasDefault, err)
	}
}

func TestNativeAutomationVariantDefaultScalars(t *testing.T) {
	var i4 nativeAutomationVariantLayout
	i4.VARTYPE = 3
	negative := int32(-42)
	binary.LittleEndian.PutUint32(i4.Data[:4], uint32(negative))
	got, err := nativeAutomationVariantDefault(i4)
	if err != nil { t.Fatal(err) }
	if got.Kind != typelib.VariantI4 || got.Int64 != -42 { t.Fatalf("I4 default = %#v", got) }

	var missing nativeAutomationVariantLayout
	missing.VARTYPE = 10
	binary.LittleEndian.PutUint32(missing.Data[:4], 0x80020004)
	got, err = nativeAutomationVariantDefault(missing)
	if err != nil { t.Fatal(err) }
	if got.Kind != typelib.VariantMissing { t.Fatalf("missing default = %#v", got) }

	var date nativeAutomationVariantLayout
	date.VARTYPE = 7
	binary.LittleEndian.PutUint64(date.Data[:8], math.Float64bits(45292.5))
	got, err = nativeAutomationVariantDefault(date)
	if err != nil { t.Fatal(err) }
	if got.Kind != typelib.VariantDate || got.Float64 != 45292.5 { t.Fatalf("DATE default = %#v", got) }
}

func TestNativeAutomationVariantDefaultScalarBoundaries(t *testing.T) {
	tests := []struct {
		name string
		vt uint16
		write func([]byte)
		kind typelib.VariantKind
		int64 int64
		uint64 uint64
		float64 float64
		boolean bool
		text string
	}{
		{name: "I1 minimum", vt: 16, write: func(b []byte) { b[0] = 0x80 }, kind: typelib.VariantI1, int64: -128},
		{name: "UI1 maximum", vt: 17, write: func(b []byte) { b[0] = 0xff }, kind: typelib.VariantUI1, uint64: 255},
		{name: "I2 minimum", vt: 2, write: func(b []byte) { binary.LittleEndian.PutUint16(b, 0x8000) }, kind: typelib.VariantI2, int64: -32768},
		{name: "UI2 maximum", vt: 18, write: func(b []byte) { binary.LittleEndian.PutUint16(b, 0xffff) }, kind: typelib.VariantUI2, uint64: 65535},
		{name: "I4 minimum", vt: 3, write: func(b []byte) { binary.LittleEndian.PutUint32(b, 0x80000000) }, kind: typelib.VariantI4, int64: -2147483648},
		{name: "UI4 maximum", vt: 19, write: func(b []byte) { binary.LittleEndian.PutUint32(b, 0xffffffff) }, kind: typelib.VariantUI4, uint64: 4294967295},
		{name: "I8 minimum", vt: 20, write: func(b []byte) { binary.LittleEndian.PutUint64(b, 0x8000000000000000) }, kind: typelib.VariantI8, int64: -9223372036854775807 - 1},
		{name: "UI8 maximum", vt: 21, write: func(b []byte) { binary.LittleEndian.PutUint64(b, 0xffffffffffffffff) }, kind: typelib.VariantUI8, uint64: 18446744073709551615},
		{name: "R4", vt: 4, write: func(b []byte) { binary.LittleEndian.PutUint32(b, math.Float32bits(-1.25)) }, kind: typelib.VariantR4, float64: -1.25},
		{name: "R8", vt: 5, write: func(b []byte) { binary.LittleEndian.PutUint64(b, math.Float64bits(1.125)) }, kind: typelib.VariantR8, float64: 1.125},
		{name: "BOOL true", vt: 11, write: func(b []byte) { binary.LittleEndian.PutUint16(b, 0xffff) }, kind: typelib.VariantBool, boolean: true},
		{name: "BOOL false", vt: 11, write: func(b []byte) { binary.LittleEndian.PutUint16(b, 0) }, kind: typelib.VariantBool, boolean: false},
		{name: "CY negative fraction", vt: 6, write: func(b []byte) { binary.LittleEndian.PutUint64(b, ^uint64(0)) }, kind: typelib.VariantCurrency, text: "-0.0001"},
		{name: "CY positive fraction", vt: 6, write: func(b []byte) { binary.LittleEndian.PutUint64(b, 1) }, kind: typelib.VariantCurrency, text: "0.0001"},
		{name: "CY zero", vt: 6, write: func(b []byte) { binary.LittleEndian.PutUint64(b, 0) }, kind: typelib.VariantCurrency, text: "0.0000"},
		{name: "CY minimum", vt: 6, write: func(b []byte) { binary.LittleEndian.PutUint64(b, 0x8000000000000000) }, kind: typelib.VariantCurrency, text: "-922337203685477.5808"},
		{name: "CY maximum", vt: 6, write: func(b []byte) { binary.LittleEndian.PutUint64(b, 0x7fffffffffffffff) }, kind: typelib.VariantCurrency, text: "922337203685477.5807"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var raw nativeAutomationVariantLayout
			raw.VARTYPE = test.vt
			test.write(raw.Data[:])
			got, err := nativeAutomationVariantDefault(raw)
			if err != nil { t.Fatal(err) }
			if got.Kind != test.kind || got.Int64 != test.int64 || got.Uint64 != test.uint64 ||
				got.Float64 != test.float64 || got.Bool != test.boolean || got.Text != test.text {
				t.Fatalf("decoded value = %#v, want kind=%v int=%d uint=%d float=%v bool=%v text=%q",
					got, test.kind, test.int64, test.uint64, test.float64, test.boolean, test.text)
			}
		})
	}
}

func TestNativeAutomationVariantDefaultSpecialScalarValues(t *testing.T) {
	tests := []struct {
		name string
		value nativeAutomationVariantLayout
		kind typelib.VariantKind
		float64 float64
		errorCode int32
	}{
		{name: "empty", value: nativeAutomationVariantLayout{VARTYPE: 0}, kind: typelib.VariantEmpty},
		{name: "null", value: nativeAutomationVariantLayout{VARTYPE: 1}, kind: typelib.VariantNull},
		{name: "date", value: func() nativeAutomationVariantLayout {
			var value nativeAutomationVariantLayout
			value.VARTYPE = 7
			binary.LittleEndian.PutUint64(value.Data[:], math.Float64bits(45292.5))
			return value
		}(), kind: typelib.VariantDate, float64: 45292.5},
		{name: "error", value: func() nativeAutomationVariantLayout {
			var value nativeAutomationVariantLayout
			value.VARTYPE = 10
			binary.LittleEndian.PutUint32(value.Data[:], 0x80004005)
			return value
		}(), kind: typelib.VariantError, errorCode: -2147467259},
		{name: "missing optional argument", value: func() nativeAutomationVariantLayout {
			var value nativeAutomationVariantLayout
			value.VARTYPE = 10
			binary.LittleEndian.PutUint32(value.Data[:], 0x80020004)
			return value
		}(), kind: typelib.VariantMissing},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := nativeAutomationVariantDefault(test.value)
			if err != nil { t.Fatal(err) }
			if got.Kind != test.kind || got.Float64 != test.float64 || got.ErrorCode != test.errorCode {
				t.Fatalf("decoded value = %#v, want kind=%q float=%v error=%d",
					got, test.kind, test.float64, test.errorCode)
			}
		})
	}
}

func TestNativeAutomationVariantDefaultDecimal(t *testing.T) {
	tests := []struct {
		name string
		scale byte
		sign byte
		hi uint32
		lo uint64
		want string
	}{
		{name: "integer", lo: 12345, want: "12345"},
		{name: "fraction", scale: 2, lo: 12345, want: "123.45"},
		{name: "fraction preserves trailing zeroes", scale: 2, lo: 100, want: "1.00"},
		{name: "zero preserves scale", scale: 2, lo: 0, want: "0.00"},
		{name: "negative zero is normalized", scale: 2, sign: 0x80, lo: 0, want: "0.00"},
		{name: "negative fraction", scale: 4, sign: 0x80, lo: 1, want: "-0.0001"},
		{name: "high word", hi: 1, want: "18446744073709551616"},
		{name: "maximum coefficient scale 28", scale: 28, hi: 0xffffffff, lo: 0xffffffffffffffff, want: "7.9228162514264337593543950335"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := nativeAutomationVariantLayout{VARTYPE: 14}
			value.Reserved[0] = uint16(test.scale) | uint16(test.sign)<<8
			value.Reserved[1] = uint16(test.hi)
			value.Reserved[2] = uint16(test.hi >> 16)
			binary.LittleEndian.PutUint64(value.Data[:8], test.lo)
			got, err := nativeAutomationVariantDefault(value)
			if err != nil { t.Fatal(err) }
			if got.Kind != typelib.VariantDecimal || got.Text != test.want {
				t.Fatalf("decoded decimal = %#v, want %q", got, test.want)
			}
			if err := got.Validate(); err != nil { t.Fatalf("decoded decimal failed validation: %v", err) }
		})
	}
}

func TestNativeAutomationVariantDefaultRejectsInvalidDecimalMetadata(t *testing.T) {
	tests := []struct {
		name string
		scale byte
		sign byte
	}{
		{name: "scale above 28", scale: 29},
		{name: "invalid positive sign", sign: 1},
		{name: "invalid sign", sign: 0x7f},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := nativeAutomationVariantLayout{VARTYPE: 14}
			value.Reserved[0] = uint16(test.scale) | uint16(test.sign)<<8
			if _, err := nativeAutomationVariantDefault(value); err == nil {
				t.Fatal("invalid DECIMAL metadata was accepted")
			}
		})
	}
}

func TestNativeAutomationVariantDefaultRejectsInvalidFloatingPointAndDate(t *testing.T) {
	tests := []struct {
		name string
		vt uint16
		value float64
	}{
		{name: "R8 NaN", vt: 5, value: math.NaN()},
		{name: "R8 positive infinity", vt: 5, value: math.Inf(1)},
		{name: "R8 negative infinity", vt: 5, value: math.Inf(-1)},
		{name: "DATE below supported range", vt: 7, value: -657435},
		{name: "DATE above supported range", vt: 7, value: 2958467},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value := nativeAutomationVariantLayout{VARTYPE: test.vt}
			binary.LittleEndian.PutUint64(value.Data[:8], math.Float64bits(test.value))
			if _, err := nativeAutomationVariantDefault(value); err == nil {
				t.Fatal("invalid floating-point/date default was accepted")
			}
		})
	}
}

func TestNativeAutomationVariantDefaultRejectsNoncanonicalBool(t *testing.T) {
	for _, raw := range []uint16{1, 2, 0x7fff, 0x8000, 0xfffe} {
		value := nativeAutomationVariantLayout{VARTYPE: 11}
		binary.LittleEndian.PutUint16(value.Data[:2], raw)
		if _, err := nativeAutomationVariantDefault(value); err == nil {
			t.Errorf("noncanonical VARIANT_BOOL 0x%04X was accepted", raw)
		}
	}
}

func TestNativeAutomationVariantDefaultRejectsNonzeroReservedFields(t *testing.T) {
	for index := range [3]uint16{} {
		value := nativeAutomationVariantLayout{VARTYPE: 3}
		value.Reserved[index] = 1
		if _, err := nativeAutomationVariantDefault(value); err == nil {
			t.Errorf("nonzero VARIANT reserved field %d was accepted", index+1)
		}
	}
}

func TestNativeAutomationVariantDefaultRejectsIndirectValues(t *testing.T) {
	for _, vt := range []uint16{
		0x4003, // VT_BYREF | VT_I4
		0x2003, // VT_ARRAY | VT_I4
		0x1003, // VT_VECTOR | VT_I4
		0x8003, // VT_RESERVED | VT_I4
		0x6003, // combined unsupported modifiers
	} {
		value := nativeAutomationVariantLayout{VARTYPE: vt}
		if _, err := nativeAutomationVariantDefault(value); err == nil {
			t.Errorf("VARTYPE 0x%04X unexpectedly accepted", vt)
		}
	}
}


func TestNativeAutomationValidateFunctionAndParameterFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		validate func(uint16) error
		flags uint16
		wantError string
	}{
		{name: "no function flags", validate: nativeAutomationValidateFunctionFlags},
		{name: "all documented function flags", validate: nativeAutomationValidateFunctionFlags, flags: typelib.FuncFlagKnownMask},
		{name: "unknown function flag preserved", validate: nativeAutomationValidateFunctionFlags, flags: 0x2000},
		{name: "documented and unknown function flags preserved", validate: nativeAutomationValidateFunctionFlags, flags: typelib.FuncFlagHidden | 0x8000},
		{name: "no parameter flags", validate: nativeAutomationValidateParameterFlags},
		{name: "all documented parameter flags", validate: nativeAutomationValidateParameterFlags, flags: typelib.ParamFlagKnownMask},
		{name: "unknown parameter flag preserved", validate: nativeAutomationValidateParameterFlags, flags: 0x0080},
		{name: "documented and unknown parameter flags preserved", validate: nativeAutomationValidateParameterFlags, flags: typelib.ParamFlagIn | 0x8000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.validate(tc.flags)
			if tc.wantError == "" {
				if err != nil { t.Fatalf("documented flags rejected: %v", err) }
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("validation error = %v, want %q", err, tc.wantError)
			}
		})
	}
}

func TestNativeAutomationValidateVariableFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		flags uint16
		wantError bool
	}{
		{name: "no flags"},
		{name: "read only", flags: 0x0001},
		{name: "all documented flags", flags: typelib.VarFlagKnownMask},
		{name: "immediate bind", flags: typelib.VarFlagImmediateBind},
		{name: "unknown bit", flags: 0x2000},
		{name: "high unknown bit", flags: 0x8000},
		{name: "documented and unknown", flags: 0x1001 | 0x4000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := nativeAutomationValidateVariableFlags(tc.flags)
			if tc.wantError && err == nil {
				t.Fatal("raw VARFLAGS unexpectedly rejected")
			}
			if !tc.wantError && err != nil {
				t.Fatalf("documented VARFLAGS rejected: %v", err)
			}
		})
	}
}

func TestNativeAutomationValidateVariableMetadataValue(t *testing.T) {
	valid := &typelib.AutomationValue{Kind: typelib.VariantI4, Int64: 42}
	invalid := &typelib.AutomationValue{Kind: typelib.VariantArray}
	for _, tc := range []struct {
		name string
		kind int32
		hasValue bool
		value *typelib.AutomationValue
		wantError string
	}{
		{name: "constant with payload", kind: 2, hasValue: true, value: valid},
		{name: "nonconstant without payload", kind: 0},
		{name: "constant missing payload", kind: 2, hasValue: true, wantError: "no decoded VARIANT"},
		{name: "nonconstant with payload", kind: 0, value: valid, wantError: "exposes a VARIANT payload"},
		{name: "invalid automation payload", kind: 2, hasValue: true, value: invalid, wantError: "invalid VARDESC VARIANT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := nativeAutomationValidateVariableMetadataValue(tc.kind, tc.hasValue, tc.value)
			if tc.wantError == "" && err != nil { t.Fatalf("valid metadata rejected: %v", err) }
			if tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)) {
				t.Fatalf("validation error = %v, want %q", err, tc.wantError)
			}
		})
	}
}

func TestNativeAutomationValidateVariableVARTYPE(t *testing.T) {
	for _, tc := range []struct {
		name string
		declared uint16
		value typelib.AutomationValue
		wantError bool
	}{
		{name: "empty scalar", declared: 0, value: typelib.AutomationValue{Kind: typelib.VariantEmpty}},
		{name: "null scalar", declared: 1, value: typelib.AutomationValue{Kind: typelib.VariantNull}},
		{name: "signed short", declared: 2, value: typelib.AutomationValue{Kind: typelib.VariantI2, Int64: -7}},
		{name: "single precision", declared: 4, value: typelib.AutomationValue{Kind: typelib.VariantR4, Float64: 1.5}},
		{name: "double precision", declared: 5, value: typelib.AutomationValue{Kind: typelib.VariantR8, Float64: 1.5}},
		{name: "currency", declared: 6, value: typelib.AutomationValue{Kind: typelib.VariantCurrency, Text: "1.2500"}},
		{name: "date", declared: 7, value: typelib.AutomationValue{Kind: typelib.VariantDate, Float64: 1}},
		{name: "string", declared: 8, value: typelib.AutomationValue{Kind: typelib.VariantBSTR, Text: "value"}},
		{name: "error", declared: 10, value: typelib.AutomationValue{Kind: typelib.VariantError, ErrorCode: -1}},
		{name: "boolean", declared: 11, value: typelib.AutomationValue{Kind: typelib.VariantBool, Bool: true}},
		{name: "decimal", declared: 14, value: typelib.AutomationValue{Kind: typelib.VariantDecimal, Text: "1.25"}},
		{name: "signed byte", declared: 16, value: typelib.AutomationValue{Kind: typelib.VariantI1, Int64: -7}},
		{name: "unsigned byte", declared: 17, value: typelib.AutomationValue{Kind: typelib.VariantUI1, Uint64: 7}},
		{name: "unsigned short", declared: 18, value: typelib.AutomationValue{Kind: typelib.VariantUI2, Uint64: 7}},
		{name: "signed long long", declared: 20, value: typelib.AutomationValue{Kind: typelib.VariantI8, Int64: -7}},
		{name: "unsigned long long", declared: 21, value: typelib.AutomationValue{Kind: typelib.VariantUI8, Uint64: 7}},
		{name: "unsigned int uses unsigned long storage", declared: 23, value: typelib.AutomationValue{Kind: typelib.VariantUI4, Uint64: 7}},
		{name: "matching signed long", declared: 3, value: typelib.AutomationValue{Kind: typelib.VariantI4, Int64: 7}},
		{name: "VT_INT uses signed long storage", declared: 22, value: typelib.AutomationValue{Kind: typelib.VariantI4, Int64: 7}},
		{name: "matching unsigned long", declared: 19, value: typelib.AutomationValue{Kind: typelib.VariantUI4, Uint64: 7}},
		{name: "missing error sentinel", declared: 10, value: typelib.AutomationValue{Kind: typelib.VariantMissing}},
		{name: "variant accepts scalar", declared: 12, value: typelib.AutomationValue{Kind: typelib.VariantBSTR, Text: "value"}},
		{name: "user-defined enum accepts integer payload", declared: 29, value: typelib.AutomationValue{Kind: typelib.VariantI4, Int64: 7}},
		{name: "mismatched signedness", declared: 3, value: typelib.AutomationValue{Kind: typelib.VariantUI4}, wantError: true},
		{name: "mismatched integer width", declared: 2, value: typelib.AutomationValue{Kind: typelib.VariantI4}, wantError: true},
		{name: "mismatched date", declared: 7, value: typelib.AutomationValue{Kind: typelib.VariantR8, Float64: 1}, wantError: true},
		{name: "mismatched string", declared: 8, value: typelib.AutomationValue{Kind: typelib.VariantI4}, wantError: true},
		{name: "unsupported modifier", declared: 0x2003, value: typelib.AutomationValue{Kind: typelib.VariantI4}, wantError: true},
		{name: "unsupported pointer type", declared: 26, value: typelib.AutomationValue{Kind: typelib.VariantI4}, wantError: true},
		{name: "unsupported void type", declared: 24, value: typelib.AutomationValue{Kind: typelib.VariantEmpty}, wantError: true},
		{name: "unknown declared type", declared: 0xffff, value: typelib.AutomationValue{Kind: typelib.VariantI4}, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := nativeAutomationValidateVariableVARTYPE(tc.declared, &tc.value)
			if (err != nil) != tc.wantError {
				t.Fatalf("validation error = %v, wantError %v", err, tc.wantError)
			}
		})
	}
	if err := nativeAutomationValidateVariableVARTYPE(3, nil); err == nil {
		t.Fatal("nil constant payload unexpectedly accepted")
	}
}

func TestNativeAutomationValidateVariableValue(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind int32
		hasValue bool
		wantError bool
	}{
		{name: "constant has value", kind: 2, hasValue: true},
		{name: "constant missing value", kind: 2, wantError: true},
		{name: "instance variable has no constant value", kind: 0},
		{name: "static variable has no constant value", kind: 1},
		{name: "dispatch variable has no constant value", kind: 3},
		{name: "nonconstant with constant value", kind: 0, hasValue: true, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := nativeAutomationValidateVariableValue(tc.kind, tc.hasValue)
			if tc.wantError && err == nil {
				t.Fatal("expected variable value invariant error")
			}
			if !tc.wantError && err != nil {
				t.Fatalf("valid variable value metadata rejected: %v", err)
			}
		})
	}
}

func TestNativeAutomationValidateVariableKind(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind int32
		wantError bool
	}{
		{name: "per instance", kind: 0},
		{name: "static", kind: 1},
		{name: "constant", kind: 2},
		{name: "dispatch", kind: 3},
		{name: "negative", kind: -1, wantError: true},
		{name: "unknown", kind: 4, wantError: true},
		{name: "large", kind: 0x7fffffff, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := nativeAutomationValidateVariableKind(tc.kind)
			if tc.wantError && (err == nil || !strings.Contains(err.Error(), "invalid VARKIND")) {
				t.Fatalf("validation error = %v, want invalid VARKIND", err)
			}
			if !tc.wantError && err != nil {
				t.Fatalf("valid VARKIND %d rejected: %v", tc.kind, err)
			}
		})
	}
}

func TestNativeAutomationValidateImplTypeFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		flags int32
		wantError bool
	}{
		{name: "no flags"},
		{name: "default", flags: 0x1},
		{name: "source", flags: 0x2},
		{name: "restricted", flags: 0x4},
		{name: "default vtable", flags: 0x8},
		{name: "all documented flags", flags: 0x0f},
		{name: "unknown low bit", flags: 0x10, wantError: true},
		{name: "negative flags", flags: -1, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := nativeAutomationValidateImplTypeFlags(tc.flags)
			if (err != nil) != tc.wantError {
				t.Fatalf("validation error = %v, wantError %v", err, tc.wantError)
			}
		})
	}
}

func TestNativeAutomationValidateFunctionDescriptorCodes(t *testing.T) {
	for _, tc := range []struct {
		name string
		functionKind int32
		invokeKind int32
		wantError string
	}{
		{name: "virtual method", functionKind: 0, invokeKind: 1},
		{name: "static method", functionKind: 3, invokeKind: 1},
		{name: "dispatch property get", functionKind: 4, invokeKind: 2},
		{name: "property let", functionKind: 4, invokeKind: 4},
		{name: "property set", functionKind: 4, invokeKind: 8},
		{name: "unknown function kind", functionKind: 5, invokeKind: 1, wantError: "invalid FUNCKIND"},
		{name: "unknown invocation kind", functionKind: 0, invokeKind: 3, wantError: "invalid INVOKEKIND"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := nativeAutomationValidateFunctionDescriptorCodes(tc.functionKind, tc.invokeKind)
			if tc.wantError == "" {
				if err != nil { t.Fatalf("valid descriptor rejected: %v", err) }
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("descriptor validation error = %v, want %q", err, tc.wantError)
			}
		})
	}
}

func TestNativeAutomationVARTYPENameAndCallingConvention(t *testing.T) {
	if got := nativeAutomationVARTYPEName(8); got != "String" { t.Fatalf("BSTR type name = %q", got) }
	if got := nativeAutomationVARTYPEName(16); got != "SByte" { t.Fatalf("VT_I1 signed type name = %q", got) }
	if got := nativeAutomationVARTYPEName(17); got != "Byte" { t.Fatalf("VT_UI1 unsigned type name = %q", got) }

	if got := nativeAutomationVARTYPEName(0x1234); got != "VARTYPE(0x1234)" { t.Fatalf("unknown type name = %q", got) }
	for _, tc := range []struct {
		code int32
		want typelib.CallingConvention
	}{
		{0, typelib.CallConventionFastCall},
		{1, typelib.CallConventionCDecl},
		{2, typelib.CallConventionPascal},
		{3, typelib.CallConventionMacro},
		{4, typelib.CallConventionStdCall},
		{5, typelib.CallConventionFPFastCall},
		{6, typelib.CallConventionSysCall},
		{7, typelib.CallConventionMPWCDecl},
		{8, typelib.CallConventionMPWPascal},
	} {
		if got := nativeAutomationCallingConvention(tc.code); got != tc.want {
			t.Errorf("CALLCONV %d mapping = %q, want %q", tc.code, got, tc.want)
		}
	}
	for _, code := range []int32{9, 99, -1} {
		if got := nativeAutomationCallingConvention(code); got != "" {
			t.Errorf("invalid CALLCONV %d mapped to %q", code, got)
		}
	}
}

func TestNativeAutomationFunctionMemberMapping(t *testing.T) {
	defaultValue := typelib.AutomationValue{Kind: typelib.VariantI4, Int64: 7}
	function := NativeAutomationFunctionMetadata{
		Name: "Find", MemberID: 42, FunctionKind: 0, InvokeKind: 1,
		CallingConvention: 4, FunctionFlags: typelib.FuncFlagHidden,
		OptionalParameterCount: 1, VTableOffset: 24, ReturnVARTYPE: 3,
		Parameters: []NativeAutomationParameterMetadata{
			{Name: "value", VARTYPE: 8, Flags: typelib.ParamFlagIn},
			{Name: "limit", VARTYPE: 3, Flags: typelib.ParamFlagIn | typelib.ParamFlagOptional | typelib.ParamFlagHasDefault, HasDefault: true, Default: &defaultValue},
			{Name: "result", VARTYPE: 26, Flags: typelib.ParamFlagOut | typelib.ParamFlagRetval},
			{Name: "byrefInput", VARTYPE: 26, Flags: typelib.ParamFlagIn},
			{Name: "output", VARTYPE: 3, Flags: typelib.ParamFlagOut},
			{Name: "optionalOnly", VARTYPE: 3, Flags: typelib.ParamFlagIn | typelib.ParamFlagOptional},
			{Name: "defaultOnly", VARTYPE: 3, Flags: typelib.ParamFlagIn | typelib.ParamFlagHasDefault, HasDefault: true, Default: &defaultValue},
		},
	}
	member := nativeAutomationFunctionMember(function)
	if member.Name != "Find" || member.Kind != typelib.MemberMethod || member.InvokeKind != typelib.InvokeMethod {
		t.Fatalf("member identity = %#v", member)
	}
	if !member.HasDISPID || member.DISPID != 42 || member.ReturnType != "Long" || !member.Hidden {
		t.Fatalf("member metadata = %#v", member)
	}
	if !member.HasVTableOffset || member.VTableOffset != 24 || member.CallingConvention != typelib.CallConventionStdCall {
		t.Fatalf("calling metadata = %#v", member)
	}
	if len(member.Parameters) != 7 { t.Fatalf("parameter count = %d", len(member.Parameters)) }
	if !member.Parameters[1].Optional || !member.Parameters[1].HasDefault || member.Parameters[1].Default.(typelib.AutomationValue).Int64 != 7 {
		t.Fatalf("optional parameter = %#v", member.Parameters[1])
	}
	if member.Parameters[2].Direction != typelib.DirectionOut || !member.Parameters[2].ByReference || !member.Parameters[2].IsRetval {
		t.Fatalf("retval parameter = %#v", member.Parameters[2])
	}
	if member.Parameters[3].Direction != typelib.DirectionIn || !member.Parameters[3].ByReference {
		t.Fatalf("VT_PTR [in] parameter mapping = %#v; want DirectionIn and ByReference", member.Parameters[3])
	}
	if member.Parameters[4].Direction != typelib.DirectionOut || !member.Parameters[4].ByReference {
		t.Fatalf("non-pointer [out] parameter mapping = %#v; want DirectionOut and ByReference", member.Parameters[4])
	}
	if !member.Parameters[5].Optional || member.Parameters[5].HasDefault || member.Parameters[5].Default != nil {
		t.Fatalf("FOPT-only parameter mapping = %#v; want Optional without HasDefault", member.Parameters[5])
	}
	if member.Parameters[6].Optional || !member.Parameters[6].HasDefault ||
		member.Parameters[6].Default.(typelib.AutomationValue).Int64 != 7 {
		t.Fatalf("FHASDEFAULT-only parameter mapping = %#v; want default without Optional", member.Parameters[6])
	}

	for _, kind := range []int32{2, 3} {
		function.FunctionKind = kind
		function.InvokeKind = 1
		member := nativeAutomationFunctionMember(function)
		if member.HasVTableOffset {
			t.Errorf("FUNCKIND %d incorrectly advertises vtable offset %d", kind, member.VTableOffset)
		}
	}

	function.FunctionKind = 1
	function.InvokeKind = 1
	pureVirtualMember := nativeAutomationFunctionMember(function)
	if !pureVirtualMember.HasVTableOffset || pureVirtualMember.VTableOffset != 24 {
		t.Fatalf("pure virtual function lost vtable offset: %#v", pureVirtualMember)
	}

	function.FunctionKind = 4
	function.InvokeKind = 2
	dispatchMember := nativeAutomationFunctionMember(function)
	if dispatchMember.Kind != typelib.MemberProperty || dispatchMember.InvokeKind != typelib.InvokePropertyGet || dispatchMember.HasVTableOffset {
		t.Fatalf("dispatch property mapping = %#v", dispatchMember)
	}
}

func TestNativeAutomationImplementedInterfaceFlags(t *testing.T) {
	value := NativeAutomationImplementedTypeMetadata{
		Flags: 0x1 | 0x2 | 0x4 | 0x8,
		Type: NativeAutomationTypeInfoMetadata{Name: "IEvents"},
	}
	got := nativeAutomationImplementedInterface(value)
	if got.Reference.Name != "IEvents" || !got.Default || !got.Source || !got.Restricted || !got.DefaultVTable {
		t.Fatalf("implemented interface mapping = %#v", got)
	}
	ordinary := nativeAutomationImplementedInterface(NativeAutomationImplementedTypeMetadata{
		Flags: 0, Type: NativeAutomationTypeInfoMetadata{Name: "IBase"},
	})
	if ordinary.Default || ordinary.Source || ordinary.Restricted || ordinary.DefaultVTable {
		t.Fatalf("zero-flag interface mapping = %#v", ordinary)
	}
}

func TestNativeAutomationVariableMapping(t *testing.T) {
	value := typelib.AutomationValue{Kind: typelib.VariantI4, Int64: 123}
	tests := []struct {
		name string
		kind int32
		want typelib.VariableKind
		value *typelib.AutomationValue
	}{
		{name: "instance", kind: 0, want: typelib.VariablePerInstance},
		{name: "static", kind: 1, want: typelib.VariableStatic},
		{name: "constant", kind: 2, want: typelib.VariableConstant, value: &value},
		{name: "dispatch", kind: 3, want: typelib.VariableDispatch},
	}
	for _, test := range tests {
		got := nativeAutomationVariable(NativeAutomationVariableMetadata{
			Name: "Answer", VARTYPE: 3, Kind: test.kind,
			Flags: typelib.VarFlagReadOnly | typelib.VarFlagHidden,
			HasValue: test.kind == 2, Value: test.value, HelpString: "A constant or field",
		})
		if got.Name != "Answer" || got.Type != "Long" || got.Kind != test.want ||
			got.Flags != (typelib.VarFlagReadOnly|typelib.VarFlagHidden) ||
			got.HelpString != "A constant or field" {
			t.Fatalf("variable mapping for %s = %#v", test.name, got)
		}
		if test.kind == 2 {
			constant, ok := got.Value.(typelib.AutomationValue)
			if !got.HasValue || !ok || constant.Int64 != 123 {
				t.Fatalf("constant value = %#v (decoded value present: %t)", got, ok)
			}
		} else if got.HasValue {
			t.Fatalf("non-constant %s unexpectedly has value", test.name)
		}
	}
	// A stray payload must not leak into a non-constant portable variable.
	mapped := nativeAutomationVariable(NativeAutomationVariableMetadata{
		Name: "Field", Kind: 0, Value: &value,
	})
	if mapped.HasValue || mapped.Value != nil {
		t.Fatalf("non-constant variable retained stray payload: %#v", mapped)
	}
}

func TestNativeAutomationPortableTypeSnapshot(t *testing.T) {
	guid := NativeAutomationTypeLibGUID{Data1: 0x12345678, Data2: 0x1234, Data3: 0xabcd}
	metadata := NativeAutomationTypeInfoMetadata{
		GUID: guid, Name: "IWorkbook", TypeKind: 3,
		TypeFlags: 0x0010 | 0x0200,
	}
	defaultValue := typelib.AutomationValue{Kind: typelib.VariantI4, Int64: 99}
	got := nativeAutomationPortableType(
		metadata,
		[]NativeAutomationFunctionMetadata{{
			Name: "Open", MemberID: 7, FunctionKind: 0, InvokeKind: 1,
			CallingConvention: 4, ReturnVARTYPE: 3,
		}},
		[]NativeAutomationVariableMetadata{{
			Name: "Version", VARTYPE: 8, Kind: 2, HasValue: true, Value: &defaultValue,
		}},
		[]NativeAutomationImplementedTypeMetadata{
			{Flags: int32(typelib.ImplTypeFlagDefault), Type: NativeAutomationTypeInfoMetadata{Name: "IWorkbookBase"}},
			{Flags: int32(typelib.ImplTypeFlagSource), Type: NativeAutomationTypeInfoMetadata{Name: "IWorkbookEvents"}},
		},
	)
	if got.Name != "IWorkbook" || got.Kind != typelib.KindInterface || got.GUID != guid.String() || !got.Hidden || !got.Restricted {
		t.Fatalf("type identity/flags = %#v", got)
	}
	if len(got.Members) != 1 || got.Members[0].Name != "Open" {
		t.Fatalf("members = %#v", got.Members)
	}
	if len(got.Variables) != 1 || got.Variables[0].Kind != typelib.VariableConstant || !got.Variables[0].HasValue {
		t.Fatalf("variables = %#v", got.Variables)
	}
	if got.DefaultInterface != "IWorkbookBase" || got.DefaultInterfaceRef == nil || got.DefaultInterfaceRef.Name != "IWorkbookBase" {
		t.Fatalf("default interface = %#v", got)
	}
	if len(got.SourceInterfaces) != 1 || got.SourceInterfaces[0] != "IWorkbookEvents" ||
		len(got.SourceInterfaceRefs) != 1 || !got.ImplementedInterfaces[1].Source {
		t.Fatalf("source interfaces = %#v", got)
	}
}

func TestNativeAutomationTypeKindMapping(t *testing.T) {
	tests := []struct{ code int32; want typelib.TypeKind }{
		{0, typelib.KindEnum}, {1, typelib.KindRecord}, {2, typelib.KindModule},
		{3, typelib.KindInterface}, {4, typelib.KindDispatch}, {5, typelib.KindCoClass},
		{6, typelib.KindAlias}, {7, typelib.KindUnion}, {99, ""},
	}
	for _, test := range tests {
		if got := nativeAutomationTypeKind(test.code); got != test.want {
			t.Errorf("type kind %d = %q, want %q", test.code, got, test.want)
		}
	}
}

func TestNativeAutomationPortableLibraryIdentity(t *testing.T) {
	metadata := NativeAutomationTypeLibraryMetadata{
		GUID: NativeAutomationTypeLibGUID{Data1: 0x11223344, Data2: 0x5566, Data3: 0x7788},
		LCID: 1033, MajorVersion: 2, MinorVersion: 7,
	}
	got := nativeAutomationPortableLibraryIdentity(metadata)
	if got.GUID != metadata.GUID.String() || got.Version != "2.7" || got.LCID != "1033" {
		t.Fatalf("portable library identity = %#v", got)
	}
}

func TestNativeAutomationArrayBoundsValidatesFlexibleArrayRange(t *testing.T) {
	type testArrayDesc struct {
		Element nativeAutomationTypeDescLayout
		Dimensions uint16
		_ [2]byte
		Bounds [2]nativeAutomationArrayBoundLayout
	}
	array := testArrayDesc{Dimensions: 2}
	array.Bounds[0] = nativeAutomationArrayBoundLayout{Elements: 4, LowerBound: -1}
	array.Bounds[1] = nativeAutomationArrayBoundLayout{Elements: 3, LowerBound: 2}
	got, err := nativeAutomationArrayBounds(uintptr(unsafe.Pointer(&array)), 2)
	if err != nil {
		t.Fatalf("valid ARRAYDESC bounds rejected: %v", err)
	}
	if len(got) != 2 || got[0] != array.Bounds[0] || got[1] != array.Bounds[1] {
		t.Fatalf("ARRAYDESC bounds = %#v", got)
	}
	if _, err := nativeAutomationArrayBounds(^uintptr(0)-uintptr(unsafe.Offsetof(nativeAutomationArrayDescLayout{}.Bounds))+1, 1); err == nil {
		t.Fatal("overflowing ARRAYDESC bounds address accepted")
	}
	for _, dimensions := range []uint16{0, 33} {
		if _, err := nativeAutomationArrayBounds(uintptr(unsafe.Pointer(&array)), dimensions); err == nil {
			t.Errorf("invalid ARRAYDESC dimension count %d accepted", dimensions)
		}
	}
}

func TestNativeAutomationResolveNestedTypeDesc(t *testing.T) {
	longDesc := nativeAutomationTypeDescLayout{VARTYPE: 3}
	longPointer := uintptr(unsafe.Pointer(&longDesc))
	pointerDesc := nativeAutomationTypeDescLayout{Union: longPointer, VARTYPE: 26}
	got, err := nativeAutomationResolveTypeDesc(0, pointerDesc, 0)
	if err != nil { t.Fatal(err) }
	if got.Type != "Long*" || !got.ByPointer || got.VARTYPE != 26 {
		t.Fatalf("pointer TYPEDESC = %#v", got)
	}

	safeArrayDesc := nativeAutomationTypeDescLayout{Union: longPointer, VARTYPE: 27}
	got, err = nativeAutomationResolveTypeDesc(0, safeArrayDesc, 0)
	if err != nil { t.Fatal(err) }
	if got.Type != "Long[]" || got.ArrayDimensions != 1 {
		t.Fatalf("SAFEARRAY TYPEDESC = %#v", got)
	}

	type testArrayDesc struct {
		Element nativeAutomationTypeDescLayout
		Dimensions uint16
		_ [2]byte
		Bounds [2]nativeAutomationArrayBoundLayout
	}
	array := testArrayDesc{
		Element: longDesc, Dimensions: 2,
		Bounds: [2]nativeAutomationArrayBoundLayout{
			{Elements: 4, LowerBound: 0}, {Elements: 3, LowerBound: 1},
		},
	}
	cArrayDesc := nativeAutomationTypeDescLayout{
		Union: uintptr(unsafe.Pointer(&array)), VARTYPE: 28,
	}
	got, err = nativeAutomationResolveTypeDesc(0, cArrayDesc, 0)
	if err != nil { t.Fatal(err) }
	if got.Type != "Long[][]" || got.ArrayDimensions != 2 {
		t.Fatalf("CARRAY TYPEDESC = %#v", got)
	}
}

func TestNativeAutomationValidateTypeInfoDepth(t *testing.T) {
	for _, tc := range []struct {
		depth int
		wantError bool
	}{
		{depth: 0},
		{depth: 1},
		{depth: 32},
		{depth: 33, wantError: true},
		{depth: -1, wantError: true},
	} {
		err := nativeAutomationValidateTypeInfoDepth(tc.depth)
		if (err != nil) != tc.wantError {
			t.Errorf("depth %d validation error = %v, wantError %v", tc.depth, err, tc.wantError)
		}
	}
}

func TestNativeAutomationResolveTypeDescBoundsActualRecursiveTrees(t *testing.T) {
	var allowed [33]nativeAutomationTypeDescLayout
	allowed[32] = nativeAutomationTypeDescLayout{VARTYPE: 3}
	for i := 31; i >= 0; i-- {
		allowed[i] = nativeAutomationTypeDescLayout{
			Union: uintptr(unsafe.Pointer(&allowed[i+1])), VARTYPE: 26,
		}
	}
	if _, err := nativeAutomationResolveTypeDesc(0, allowed[0], 0); err != nil {
		t.Fatalf("32 nested pointer descriptors rejected: %v", err)
	}
	runtime.KeepAlive(allowed)

	var excessive [34]nativeAutomationTypeDescLayout
	excessive[33] = nativeAutomationTypeDescLayout{VARTYPE: 3}
	for i := 32; i >= 0; i-- {
		excessive[i] = nativeAutomationTypeDescLayout{
			Union: uintptr(unsafe.Pointer(&excessive[i+1])), VARTYPE: 26,
		}
	}
	if _, err := nativeAutomationResolveTypeDesc(0, excessive[0], 0); err == nil {
		t.Fatal("33 nested pointer descriptors were accepted")
	}
	runtime.KeepAlive(excessive)

	// Malformed self-referential descriptors must terminate at the same
	// recursion limit instead of overflowing the Go stack.
	var cyclic nativeAutomationTypeDescLayout
	cyclic.VARTYPE = 26
	cyclic.Union = uintptr(unsafe.Pointer(&cyclic))
	if _, err := nativeAutomationResolveTypeDesc(0, cyclic, 0); err == nil {
		t.Fatal("cyclic pointer TYPEDESC was accepted")
	}
	runtime.KeepAlive(&cyclic)

	var cyclicSafeArray nativeAutomationTypeDescLayout
	cyclicSafeArray.VARTYPE = 27
	cyclicSafeArray.Union = uintptr(unsafe.Pointer(&cyclicSafeArray))
	if _, err := nativeAutomationResolveTypeDesc(0, cyclicSafeArray, 0); err == nil {
		t.Fatal("cyclic SAFEARRAY TYPEDESC was accepted")
	}
	runtime.KeepAlive(&cyclicSafeArray)

	// CARRAY recursion follows ARRAYDESC.Element rather than the nested
	// TYPEDESC pointer path; exercise its independent cycle edge as well.
	var cyclicArray nativeAutomationArrayDescLayout
	cyclicArray.Dimensions = 1
	cyclicArray.Element = nativeAutomationTypeDescLayout{
		VARTYPE: 28, Union: uintptr(unsafe.Pointer(&cyclicArray)),
	}
	cyclicCArray := nativeAutomationTypeDescLayout{
		VARTYPE: 28, Union: uintptr(unsafe.Pointer(&cyclicArray)),
	}
	if _, err := nativeAutomationResolveTypeDesc(0, cyclicCArray, 0); err == nil {
		t.Fatal("cyclic CARRAY TYPEDESC was accepted")
	}
	runtime.KeepAlive(&cyclicArray)

	// Exercise the exact depth boundary independently for SAFEARRAY and
	// CARRAY, whose recursive edges use different descriptor layouts.
	var safeArrays [33]nativeAutomationTypeDescLayout
	safeArrays[32] = nativeAutomationTypeDescLayout{VARTYPE: 3}
	for i := 31; i >= 0; i-- {
		safeArrays[i] = nativeAutomationTypeDescLayout{
			VARTYPE: 27, Union: uintptr(unsafe.Pointer(&safeArrays[i+1])),
		}
	}
	if _, err := nativeAutomationResolveTypeDesc(0, safeArrays[0], 0); err != nil {
		t.Fatalf("32 nested SAFEARRAY descriptors rejected: %v", err)
	}
	runtime.KeepAlive(safeArrays)

	var excessiveSafeArrays [34]nativeAutomationTypeDescLayout
	excessiveSafeArrays[33] = nativeAutomationTypeDescLayout{VARTYPE: 3}
	for i := 32; i >= 0; i-- {
		excessiveSafeArrays[i] = nativeAutomationTypeDescLayout{
			VARTYPE: 27, Union: uintptr(unsafe.Pointer(&excessiveSafeArrays[i+1])),
		}
	}
	if _, err := nativeAutomationResolveTypeDesc(0, excessiveSafeArrays[0], 0); err == nil {
		t.Fatal("33 nested SAFEARRAY descriptors were accepted")
	}
	runtime.KeepAlive(excessiveSafeArrays)

	var cArrays [32]nativeAutomationArrayDescLayout
	cArrays[31].Dimensions = 1
	cArrays[31].Element = nativeAutomationTypeDescLayout{VARTYPE: 3}
	for i := 30; i >= 0; i-- {
		cArrays[i].Dimensions = 1
		cArrays[i].Element = nativeAutomationTypeDescLayout{
			VARTYPE: 28, Union: uintptr(unsafe.Pointer(&cArrays[i+1])),
		}
	}
	cArrayRoot := nativeAutomationTypeDescLayout{
		VARTYPE: 28, Union: uintptr(unsafe.Pointer(&cArrays[0])),
	}
	if _, err := nativeAutomationResolveTypeDesc(0, cArrayRoot, 0); err != nil {
		t.Fatalf("32 nested CARRAY descriptors rejected: %v", err)
	}
	runtime.KeepAlive(cArrays)

	var excessiveCArrays [33]nativeAutomationArrayDescLayout
	excessiveCArrays[32].Dimensions = 1
	excessiveCArrays[32].Element = nativeAutomationTypeDescLayout{VARTYPE: 3}
	for i := 31; i >= 0; i-- {
		excessiveCArrays[i].Dimensions = 1
		excessiveCArrays[i].Element = nativeAutomationTypeDescLayout{
			VARTYPE: 28, Union: uintptr(unsafe.Pointer(&excessiveCArrays[i+1])),
		}
	}
	excessiveCArrayRoot := nativeAutomationTypeDescLayout{
		VARTYPE: 28, Union: uintptr(unsafe.Pointer(&excessiveCArrays[0])),
	}
	if _, err := nativeAutomationResolveTypeDesc(0, excessiveCArrayRoot, 0); err == nil {
		t.Fatal("33 nested CARRAY descriptors were accepted")
	}
	runtime.KeepAlive(excessiveCArrays)
}

func TestNativeAutomationResolveTypeDescRejectsMalformedAndDeepTrees(t *testing.T) {
	for _, vt := range []uint16{0x1003, 0x2003, 0x4003, 0x8003} {
		if _, err := nativeAutomationResolveTypeDesc(0, nativeAutomationTypeDescLayout{VARTYPE: vt}, 0); err == nil {
			t.Errorf("TYPEDESC VARTYPE 0x%04X with modifier bits was accepted", vt)
		}
	}
	if _, err := nativeAutomationResolveTypeDesc(0, nativeAutomationTypeDescLayout{VARTYPE: 26}, 0); err == nil {
		t.Fatal("nil pointer TYPEDESC was accepted")
	}
	if _, err := nativeAutomationResolveTypeDesc(0, nativeAutomationTypeDescLayout{VARTYPE: 28}, 0); err == nil {
		t.Fatal("nil CARRAY descriptor was accepted")
	}
	if _, err := nativeAutomationResolveTypeDesc(0, nativeAutomationTypeDescLayout{VARTYPE: 3}, 33); err == nil {
		t.Fatal("excessive TYPEDESC depth was accepted")
	}
}

func TestNativeAutomationValidateEnumVariables(t *testing.T) {
	tests := []struct {
		name string
		variables []NativeAutomationVariableMetadata
		wantError bool
	}{
		{
			name: "signed 32-bit constants",
			variables: []NativeAutomationVariableMetadata{
				{Name: "First", Kind: 2, HasValue: true, Value: &typelib.AutomationValue{Kind: typelib.VariantI4, Int64: 1}},
				{Name: "Second", Kind: 2, HasValue: true, Value: &typelib.AutomationValue{Kind: typelib.VariantI4, Int64: -1}},
				{Name: "Minimum", Kind: 2, HasValue: true, Value: &typelib.AutomationValue{Kind: typelib.VariantI4, Int64: -2147483648}},
				{Name: "Maximum", Kind: 2, HasValue: true, Value: &typelib.AutomationValue{Kind: typelib.VariantI4, Int64: 2147483647}},
			},
		},
		{name: "nonconstant member", variables: []NativeAutomationVariableMetadata{{Name: "Field", Kind: 0, HasValue: true, Value: &typelib.AutomationValue{Kind: typelib.VariantI4}}}, wantError: true},
		{name: "missing value", variables: []NativeAutomationVariableMetadata{{Name: "Missing", Kind: 2}}, wantError: true},
		{name: "nil value", variables: []NativeAutomationVariableMetadata{{Name: "Nil", Kind: 2, HasValue: true}}, wantError: true},
		{name: "below signed 32-bit range", variables: []NativeAutomationVariableMetadata{{Name: "TooSmall", Kind: 2, HasValue: true, Value: &typelib.AutomationValue{Kind: typelib.VariantI4, Int64: -2147483649}}}, wantError: true},
		{name: "above signed 32-bit range", variables: []NativeAutomationVariableMetadata{{Name: "TooLarge", Kind: 2, HasValue: true, Value: &typelib.AutomationValue{Kind: typelib.VariantI4, Int64: 2147483648}}}, wantError: true},
		{name: "unsigned value", variables: []NativeAutomationVariableMetadata{{Name: "Unsigned", Kind: 2, HasValue: true, Value: &typelib.AutomationValue{Kind: typelib.VariantUI4}}}, wantError: true},
		{name: "string value", variables: []NativeAutomationVariableMetadata{{Name: "Text", Kind: 2, HasValue: true, Value: &typelib.AutomationValue{Kind: typelib.VariantBSTR, Text: "one"}}}, wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := nativeAutomationValidateEnumVariables(test.variables)
			if test.wantError && err == nil {
				t.Fatal("invalid enum representation was accepted")
			}
			if !test.wantError && err != nil {
				t.Fatalf("valid enum representation rejected: %v", err)
			}
		})
	}
}

func TestNativeAutomationPortableTypePreservesAliasAndExternalReferences(t *testing.T) {
	local := typelib.Identity{GUID: "{11111111-1111-1111-1111-111111111111}", Version: "1.0", LCID: "1033"}
	external := typelib.Identity{GUID: "{22222222-2222-2222-2222-222222222222}", Version: "2.3", LCID: "1033"}
	metadata := NativeAutomationTypeInfoMetadata{
		Name: "ExternalAlias", TypeKind: 6, BaseType: "ExternalRecord",
		BaseTypeLibrary: &external,
	}
	got := nativeAutomationPortableType(metadata, nil, nil, nil)
	if got.Kind != typelib.KindAlias || got.BaseType != "ExternalRecord" ||
		got.BaseTypeLibrary == nil || got.BaseTypeLibrary.Key() != external.Key() {
		t.Fatalf("alias metadata = %#v", got)
	}
	member := nativeAutomationFunctionMember(NativeAutomationFunctionMetadata{
		Name: "Read", ReturnVARTYPE: 29, ReturnType: "ExternalRecord",
		ReturnTypeLibrary: &external,
		Parameters: []NativeAutomationParameterMetadata{{
			Name: "record", VARTYPE: 29, Type: "ExternalRecord", TypeLibrary: &external,
		}},
	})
	if member.ReturnTypeLibrary == nil || member.ReturnTypeLibrary.Key() != external.Key() ||
		member.Parameters[0].TypeLibrary == nil || member.Parameters[0].TypeLibrary.Key() != external.Key() {
		t.Fatalf("external member references = %#v", member)
	}
	variable := nativeAutomationVariable(NativeAutomationVariableMetadata{
		Name: "Current", VARTYPE: 29, Type: "ExternalRecord", TypeLibrary: &external,
	})
	if variable.TypeLibrary == nil || variable.TypeLibrary.Key() != external.Key() {
		t.Fatalf("external variable reference = %#v", variable)
	}
	_ = local
}

func TestNativeAutomationAppendTypePromotesModuleVariables(t *testing.T) {
	library := &typelib.Library{Name: "Example"}
	global := typelib.Variable{Name: "GlobalValue", Type: "Long", Kind: typelib.VariablePerInstance}
	module := typelib.Type{
		Name: "Module1", Kind: typelib.KindModule,
		Variables: []typelib.Variable{global},
	}
	nativeAutomationAppendType(library, module)
	if len(library.Types) != 1 || len(library.Types[0].Variables) != 0 {
		t.Fatalf("module type = %#v", library.Types)
	}
	if len(library.Variables) != 1 || library.Variables[0].Name != "GlobalValue" {
		t.Fatalf("library globals = %#v", library.Variables)
	}

	record := typelib.Type{
		Name: "Record1", Kind: typelib.KindRecord,
		Variables: []typelib.Variable{{Name: "Field", Type: "Long"}},
	}
	nativeAutomationAppendType(library, record)
	if len(library.Types) != 2 || len(library.Types[1].Variables) != 1 ||
		library.Types[1].Variables[0].Name != "Field" {
		t.Fatalf("record fields were not retained: %#v", library.Types[1])
	}
}


func TestNativeAutomationTypeLibMethodValidatesVTableEntry(t *testing.T) {
	if _, err := nativeAutomationTypeLibMethod(0, 3, "GetTypeInfoCount"); err == nil {
		t.Fatal("nil ITypeLib pointer unexpectedly accepted")
	}

	var nilVTable uintptr
	object := uintptr(unsafe.Pointer(&nilVTable))
	if _, err := nativeAutomationTypeLibMethod(object, 3, "GetTypeInfoCount"); err == nil {
		t.Fatal("nil ITypeLib vtable unexpectedly accepted")
	}

	method := uintptr(1)
	vtable := []uintptr{0, 0, 0, method, method}
	vtablePointer := uintptr(unsafe.Pointer(&vtable[0]))
	objectPointer := uintptr(unsafe.Pointer(&vtablePointer))
	if got, err := nativeAutomationTypeLibMethod(objectPointer, 3, "GetTypeInfoCount"); err != nil || got != method {
		t.Fatalf("valid ITypeLib method = 0x%X, %v; want 0x%X", got, err, method)
	}
	if _, err := nativeAutomationTypeLibMethod(objectPointer, 2, "Release"); err == nil {
		t.Fatal("nil ITypeLib vtable method unexpectedly accepted")
	}
	if _, err := nativeAutomationTypeLibMethod(objectPointer, ^uintptr(0), "overflow"); err == nil {
		t.Fatal("overflowing ITypeLib vtable slot unexpectedly accepted")
	}
	runtime.KeepAlive(vtable)
	runtime.KeepAlive(&vtablePointer)
}

func TestNativeAutomationTypeInfoMethodValidatesVTableEntry(t *testing.T) {
	if _, err := nativeAutomationTypeInfoMethod(0, 3, "GetTypeAttr"); err == nil {
		t.Fatal("nil ITypeInfo pointer unexpectedly accepted")
	}
	var nilVTable uintptr
	object := uintptr(unsafe.Pointer(&nilVTable))
	if _, err := nativeAutomationTypeInfoMethod(object, 3, "GetTypeAttr"); err == nil {
		t.Fatal("nil ITypeInfo vtable unexpectedly accepted")
	}
	method := uintptr(1)
	vtable := []uintptr{0, 0, 0, method, method}
	vtablePointer := uintptr(unsafe.Pointer(&vtable[0]))
	objectPointer := uintptr(unsafe.Pointer(&vtablePointer))
	if got, err := nativeAutomationTypeInfoMethod(objectPointer, 3, "GetTypeAttr"); err != nil || got != method {
		t.Fatalf("valid ITypeInfo method = 0x%X, %v; want 0x%X", got, err, method)
	}
	if _, err := nativeAutomationTypeInfoMethod(objectPointer, 2, "Release"); err == nil {
		t.Fatal("nil ITypeInfo vtable method unexpectedly accepted")
	}
	if _, err := nativeAutomationTypeInfoMethod(objectPointer, ^uintptr(0), "overflow"); err == nil {
		t.Fatal("overflowing ITypeInfo vtable slot unexpectedly accepted")
	}
	runtime.KeepAlive(vtable)
	runtime.KeepAlive(&vtablePointer)
	maxVTable := ^uintptr(0) - 3
	objectWithOverflowingVTable := []uintptr{maxVTable}
	if _, err := nativeAutomationTypeInfoMethod(uintptr(unsafe.Pointer(&objectWithOverflowingVTable[0])), 1, "address overflow"); err == nil {
		t.Fatal("overflowing ITypeInfo vtable address unexpectedly accepted")
	}
}

func TestNativeAutomationReleaseCOMPointerValidatesIUnknownRelease(t *testing.T) {
	if err := nativeAutomationReleaseCOMPointer(0); err != nil {
		t.Fatalf("nil COM pointer release should be a no-op: %v", err)
	}
	var nilVTable uintptr
	object := uintptr(unsafe.Pointer(&nilVTable))
	if err := nativeAutomationReleaseCOMPointer(object); err == nil {
		t.Fatal("nil COM vtable unexpectedly accepted")
	}
	vtable := []uintptr{0, 0, 0}
	objectPointer := uintptr(unsafe.Pointer(&vtable[0]))
	if err := nativeAutomationReleaseCOMPointer(objectPointer); err == nil {
		t.Fatal("nil IUnknown.Release slot unexpectedly accepted")
	}
}

func TestNativeAutomationCloseRetainsPointerWhenReleaseValidationFails(t *testing.T) {
	var nilVTable uintptr
	pointer := uintptr(unsafe.Pointer(&nilVTable))
	info := &NativeAutomationTypeInfo{pointer: pointer}
	if err := info.Close(); err == nil {
		t.Fatal("TypeInfo.Close accepted an object with a nil vtable")
	}
	if info.pointer != pointer {
		t.Fatal("TypeInfo.Close discarded its pointer after release validation failed")
	}
	library := &NativeAutomationTypeLibrary{pointer: pointer}
	if err := library.Close(); err == nil {
		t.Fatal("TypeLibrary.Close accepted an object with a nil vtable")
	}
	if library.pointer != pointer {
		t.Fatal("TypeLibrary.Close discarded its pointer after release validation failed")
	}
}


func TestNativeAutomationTypeLibMethodValidatesVTableAddress(t *testing.T) {
	if _, err := nativeAutomationTypeLibMethod(0, 3, "GetTypeInfoCount"); err == nil {
		t.Fatal("nil ITypeLib pointer accepted")
	}

	var nilVTable uintptr
	if _, err := nativeAutomationTypeLibMethod(uintptr(unsafe.Pointer(&nilVTable)), 3, "GetTypeInfoCount"); err == nil {
		t.Fatal("nil ITypeLib vtable accepted")
	}

	var object uintptr
	var nilMethodVTable [4]uintptr
	object = uintptr(unsafe.Pointer(&nilMethodVTable[0]))
	if _, err := nativeAutomationTypeLibMethod(uintptr(unsafe.Pointer(&object)), 3, "GetTypeInfoCount"); err == nil {
		t.Fatal("nil ITypeLib vtable method accepted")
	}
	runtime.KeepAlive(nilMethodVTable)

	object = 1
	if _, err := nativeAutomationTypeLibMethod(uintptr(unsafe.Pointer(&object)), ^uintptr(0)/unsafe.Sizeof(uintptr(0))+1, "overflow"); err == nil {
		t.Fatal("vtable slot multiplication overflow accepted")
	}

	object = ^uintptr(0) - (unsafe.Sizeof(uintptr(0)) - 1)
	if _, err := nativeAutomationTypeLibMethod(uintptr(unsafe.Pointer(&object)), 1, "overflow"); err == nil || !strings.Contains(err.Error(), "vtable address overflows") {
		t.Fatalf("vtable address overflow error=%v", err)
	}

	vtable := []uintptr{0, 0, 0, 0x1234}
	object = uintptr(unsafe.Pointer(&vtable[0]))
	got, err := nativeAutomationTypeLibMethod(uintptr(unsafe.Pointer(&object)), 3, "GetTypeInfoCount")
	if err != nil || got != 0x1234 {
		t.Fatalf("valid vtable method=%#x, err=%v; want 0x1234", got, err)
	}
	runtime.KeepAlive(vtable)
}

func TestNativeAutomationValidateReturnedNameCount(t *testing.T) {
	tests := []struct {
		name     string
		returned uint32
		capacity uint32
		wantErr  bool
	}{
		{name: "empty buffer", returned: 0, capacity: 0},
		{name: "no names", returned: 0, capacity: 1},
		{name: "exact capacity", returned: 1, capacity: 1},
		{name: "multiple names", returned: 3, capacity: 4},
		{name: "provider over-reports", returned: 2, capacity: 1, wantErr: true},
		{name: "provider reports with zero capacity", returned: 1, capacity: 0, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := nativeAutomationValidateReturnedNameCount(test.returned, test.capacity)
			if (err != nil) != test.wantErr {
				t.Fatalf("validate(%d, %d) error = %v, wantErr %v", test.returned, test.capacity, err, test.wantErr)
			}
		})
	}
}

func TestNativeAutomationSnapshotTypeInfoCleanup(t *testing.T) {
	t.Run("normal close reports errors once", func(t *testing.T) {
		want := errors.New("release failed")
		closeCalls := 0
		value, snapshotErr, closeErr := nativeAutomationSnapshotTypeInfo(
			func() (typelib.Type, error) { return typelib.Type{Name: "Example"}, nil },
			func() error { closeCalls++; return want },
		)
		if value.Name != "Example" || snapshotErr != nil || !errors.Is(closeErr, want) {
			t.Fatalf("snapshot result = %#v, %v, %v", value, snapshotErr, closeErr)
		}
		if closeCalls != 1 {
			t.Fatalf("Close calls = %d; want 1", closeCalls)
		}
	})

	t.Run("snapshot panic still closes child", func(t *testing.T) {
		closeCalls := 0
		func() {
			defer func() {
				if recovered := recover(); recovered != "snapshot panic" {
					t.Fatalf("panic = %#v; want snapshot panic", recovered)
				}
			}()
			_, _, _ = nativeAutomationSnapshotTypeInfo(
				func() (typelib.Type, error) { panic("snapshot panic") },
				func() error { closeCalls++; return nil },
			)
		}()
		if closeCalls != 1 {
			t.Fatalf("Close calls after panic = %d; want 1", closeCalls)
		}
	})

	t.Run("close panic is not retried", func(t *testing.T) {
		closeCalls := 0
		func() {
			defer func() {
				if recovered := recover(); recovered != "close panic" {
					t.Fatalf("panic = %#v; want close panic", recovered)
				}
			}()
			_, _, _ = nativeAutomationSnapshotTypeInfo(
				func() (typelib.Type, error) { return typelib.Type{Name: "Example"}, nil },
				func() error { closeCalls++; panic("close panic") },
			)
		}()
		if closeCalls != 1 {
			t.Fatalf("Close calls after release panic = %d; want exactly 1", closeCalls)
		}
	})

	t.Run("snapshot and close errors are both retained", func(t *testing.T) {
		snapshotFailure := errors.New("snapshot failed")
		closeFailure := errors.New("close failed")
		_, snapshotErr, closeErr := nativeAutomationSnapshotTypeInfo(
			func() (typelib.Type, error) { return typelib.Type{}, snapshotFailure },
			func() error { return closeFailure },
		)
		if !errors.Is(snapshotErr, snapshotFailure) || !errors.Is(closeErr, closeFailure) {
			t.Fatalf("snapshot error = %v, close error = %v", snapshotErr, closeErr)
		}
	})
}


func TestNativeAutomationReadImplementedTypeCleanup(t *testing.T) {
	readErr := errors.New("metadata read failed")
	t.Run("normal close exactly once", func(t *testing.T) {
		reads, closes := 0, 0
		metadata, identity, gotReadErr, closeErr := nativeAutomationReadImplementedType(
			func() (NativeAutomationTypeInfoMetadata, *typelib.Identity, error) {
				reads++
				return NativeAutomationTypeInfoMetadata{Name: "ITest"}, nil, nil
			},
			func() error { closes++; return nil },
		)
		if reads != 1 || closes != 1 || gotReadErr != nil || closeErr != nil || metadata.Name != "ITest" || identity != nil {
			t.Fatalf("reads=%d closes=%d metadata=%#v identity=%#v readErr=%v closeErr=%v", reads, closes, metadata, identity, gotReadErr, closeErr)
		}
	})
	t.Run("read and close errors preserved", func(t *testing.T) {
		closes := 0
		_, _, gotReadErr, closeErr := nativeAutomationReadImplementedType(
			func() (NativeAutomationTypeInfoMetadata, *typelib.Identity, error) { return NativeAutomationTypeInfoMetadata{}, nil, readErr },
			func() error { closes++; return errors.New("close failed") },
		)
		if !errors.Is(gotReadErr, readErr) || closeErr == nil || closes != 1 {
			t.Fatalf("readErr=%v closeErr=%v closes=%d", gotReadErr, closeErr, closes)
		}
	})
	t.Run("panic fallback closes once", func(t *testing.T) {
		closes := 0
		func() {
			defer func() { if recover() == nil { t.Fatal("expected read panic") } }()
			_, _, _, _ = nativeAutomationReadImplementedType(
				func() (NativeAutomationTypeInfoMetadata, *typelib.Identity, error) { panic("injected metadata panic") },
				func() error { closes++; return nil },
			)
		}()
		if closes != 1 { t.Fatalf("panic cleanup calls=%d, want 1", closes) }
	})
}

func TestNativeAutomationReadOwnedResourceCleanup(t *testing.T) {
	t.Run("normal close exactly once", func(t *testing.T) {
		reads, closes := 0, 0
		value, readErr, closeErr := nativeAutomationReadOwnedResource(
			func() (string, error) { reads++; return "copied", nil },
			func() error { closes++; return nil },
		)
		if value != "copied" || reads != 1 || closes != 1 || readErr != nil || closeErr != nil {
			t.Fatalf("value=%q reads=%d closes=%d readErr=%v closeErr=%v", value, reads, closes, readErr, closeErr)
		}
	})
	t.Run("read and release errors preserved", func(t *testing.T) {
		readFailure := errors.New("read failed")
		_, readErr, closeErr := nativeAutomationReadOwnedResource(
			func() (int, error) { return 0, readFailure },
			func() error { return errors.New("release failed") },
		)
		if !errors.Is(readErr, readFailure) || closeErr == nil { t.Fatalf("readErr=%v closeErr=%v", readErr, closeErr) }
	})
	t.Run("read panic triggers one fallback release", func(t *testing.T) {
		closes := 0
		func() {
			defer func() { if recover() == nil { t.Fatal("expected read panic") } }()
			_, _, _ = nativeAutomationReadOwnedResource(
				func() (int, error) { panic("read panic") },
				func() error { closes++; return nil },
			)
		}()
		if closes != 1 { t.Fatalf("release calls=%d, want 1", closes) }
	})
	t.Run("release panic is not retried", func(t *testing.T) {
		closes := 0
		func() {
			defer func() { if recover() == nil { t.Fatal("expected release panic") } }()
			_, _, _ = nativeAutomationReadOwnedResource(
				func() (int, error) { return 1, nil },
				func() error { closes++; panic("release panic") },
			)
		}()
		if closes != 1 { t.Fatalf("release calls=%d, want 1", closes) }
	})
}


func TestNativeAutomationResolveTypeDescMixedKindsShareDepthBudget(t *testing.T) {
	// Alternate all three recursive descriptor edges. Testing each descriptor
	// kind in isolation is insufficient: a mixed chain must consume the same
	// shared depth budget rather than resetting it at a representation change.
	build := func(levels int) (nativeAutomationTypeDescLayout, []nativeAutomationTypeDescLayout, []nativeAutomationArrayDescLayout) {
		descriptors := make([]nativeAutomationTypeDescLayout, levels+1)
		arrays := make([]nativeAutomationArrayDescLayout, levels)
		descriptors[levels] = nativeAutomationTypeDescLayout{VARTYPE: 3}
		for i := levels - 1; i >= 0; i-- {
			switch i % 3 {
			case 0:
				descriptors[i] = nativeAutomationTypeDescLayout{
					VARTYPE: 26, Union: uintptr(unsafe.Pointer(&descriptors[i+1])),
				}
			case 1:
				descriptors[i] = nativeAutomationTypeDescLayout{
					VARTYPE: 27, Union: uintptr(unsafe.Pointer(&descriptors[i+1])),
				}
			case 2:
				arrays[i] = nativeAutomationArrayDescLayout{
					Dimensions: 1, Element: descriptors[i+1],
				}
				descriptors[i] = nativeAutomationTypeDescLayout{
					VARTYPE: 28, Union: uintptr(unsafe.Pointer(&arrays[i])),
				}
			}
		}
		return descriptors[0], descriptors, arrays
	}

	t.Run("exact shared limit", func(t *testing.T) {
		root, descriptors, arrays := build(32)
		got, err := nativeAutomationResolveTypeDesc(0, root, 0)
		if err != nil {
			t.Fatalf("32 mixed recursive descriptors rejected: %v", err)
		}
		wantType := "Long"
		wantDimensions := 0
		wantByPointer := false
		for i := 31; i >= 0; i-- {
			switch i % 3 {
			case 0:
				wantType += "*"
				wantByPointer = true
			case 1:
				wantType += "[]"
				wantDimensions++
			case 2:
				wantType += "[]"
				wantDimensions++
			}
		}
		if got.Type != wantType || int(got.ArrayDimensions) != wantDimensions || got.ByPointer != wantByPointer {
			t.Fatalf("mixed descriptor metadata = %#v, want Type %q, ArrayDimensions %d, ByPointer %v",
				got, wantType, wantDimensions, wantByPointer)
		}
		runtime.KeepAlive(descriptors)
		runtime.KeepAlive(arrays)
	})

	t.Run("one beyond shared limit", func(t *testing.T) {
		root, descriptors, arrays := build(33)
		if _, err := nativeAutomationResolveTypeDesc(0, root, 0); err == nil {
			t.Fatal("33 mixed recursive descriptors were accepted")
		}
		runtime.KeepAlive(descriptors)
		runtime.KeepAlive(arrays)
	})
}


func TestNativeAutomationReleaseCOMPointerRetainsFailedReleaseForRetry(t *testing.T) {
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()

	pointer, keepAlive := newFakeNativeAutomationReferencePointerForTypeLibTest()
	defer keepAlive()
	var attempts int
	panicCause := errors.New("injected unexpected COM pointer Release panic")
	nativeCOMReleaseCall = func(function, got uintptr) {
		if got != pointer {
			t.Errorf("Release pointer=%#x, want %#x", got, pointer)
		}
		attempts++
		if attempts == 1 {
			panic(panicCause)
		}
	}

	err := nativeAutomationReleaseCOMPointer(pointer)
	if !errors.Is(err, panicCause) {
		t.Fatalf("first Release error = %v, want injected panic", err)
	}
	var cleanupErr *NativeAutomationCOMPointerReleaseError
	if !errors.As(err, &cleanupErr) {
		t.Fatalf("first Release error type = %T, want *NativeAutomationCOMPointerReleaseError", err)
	}
	if cleanupErr.Cleanup == nil {
		t.Fatal("failed Release did not retain a cleanup scope")
	}
	status := cleanupErr.Cleanup.Status()
	if status.OwnedResources != 1 || status.CleanupComplete {
		t.Fatalf("pending cleanup status = %#v, want one owned incomplete resource", status)
	}
	if err := cleanupErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("Release attempts after retry = %d, want 2", attempts)
	}
	if status := cleanupErr.Cleanup.Status(); status.OwnedResources != 0 || !status.CleanupComplete {
		t.Fatalf("completed cleanup status = %#v, want zero owned resources and complete", status)
	}
	if err := cleanupErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after success: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("Release attempts after idempotent retry = %d, want 2", attempts)
	}
}


func TestNativeAutomationDescriptorRetryRetainsITypeInfoAfterWrapperClose(t *testing.T) {
	originalDescriptorRelease := nativeTypeInfoDescriptorReleaseCall
	originalAddRef := nativeCOMAddRefCall
	originalRelease := nativeCOMReleaseCall
	defer func() {
		nativeTypeInfoDescriptorReleaseCall = originalDescriptorRelease
		nativeCOMAddRefCall = originalAddRef
		nativeCOMReleaseCall = originalRelease
	}()

	infoPointer, keepAlive := newFakeNativeAutomationReferencePointerForTypeLibTest()
	defer keepAlive()
	const descriptorPointer = uintptr(0x34560)
	const releaseFunction = uintptr(0x789A0)
	refs, descriptorAttempts, releases := 1, 0, 0
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if pointer != infoPointer { t.Errorf("AddRef pointer = %#x, want %#x", pointer, infoPointer) }
		refs++
		return uintptr(refs + 1)
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if pointer != infoPointer { t.Errorf("Release pointer = %#x, want %#x", pointer, infoPointer) }
		releases++
		refs--
	}
	panicCause := errors.New("injected descriptor Release panic")
	nativeTypeInfoDescriptorReleaseCall = func(function, gotInfo, gotDescriptor uintptr) {
		if function != releaseFunction || gotInfo != infoPointer || gotDescriptor != descriptorPointer {
			t.Errorf("descriptor Release args = (%#x, %#x, %#x)", function, gotInfo, gotDescriptor)
		}
		descriptorAttempts++
		if descriptorAttempts == 1 { panic(panicCause) }
	}

	err := nativeAutomationReleaseTypeInfoDescriptor(releaseFunction, infoPointer, descriptorPointer, "ReleaseTypeAttr")
	var cleanupErr *NativeAutomationTypeInfoDescriptorReleaseError
	if !errors.As(err, &cleanupErr) || !errors.Is(err, panicCause) {
		t.Fatalf("descriptor release error = %v, want retained cleanup and panic cause", err)
	}
	if refs != 2 || releases != 0 {
		t.Fatalf("ITypeInfo refs after AddRef = %d, Release calls = %d; want wrapper plus retained reference", refs, releases)
	}
	// The wrapper may close its own reference while the descriptor cleanup is pending.
	if err := releaseNativeAutomationInterface(infoPointer); err != nil { t.Fatalf("close wrapper reference: %v", err) }
	if refs != 1 || releases != 1 {
		t.Fatalf("refs after wrapper close = %d, Release calls = %d; want only retained reference", refs, releases)
	}
	if err := cleanupErr.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if descriptorAttempts != 2 || releases != 2 || refs != 0 {
		t.Fatalf("descriptor attempts = %d, Release calls = %d, refs = %d; want 2 releases and no remaining refs", descriptorAttempts, releases, refs)
	}
}

func TestNativeAutomationDescriptorRetryDoesNotReleaseDescriptorTwice(t *testing.T) {
	originalDescriptorRelease := nativeTypeInfoDescriptorReleaseCall
	originalAddRef := nativeCOMAddRefCall
	originalRelease := nativeCOMReleaseCall
	defer func() {
		nativeTypeInfoDescriptorReleaseCall = originalDescriptorRelease
		nativeCOMAddRefCall = originalAddRef
		nativeCOMReleaseCall = originalRelease
	}()

	infoPointer, keepAlive := newFakeNativeAutomationReferencePointerForTypeLibTest()
	defer keepAlive()
	const descriptorPointer = uintptr(0x45670)
	const releaseFunction = uintptr(0x89AB0)
	var descriptorAttempts, releaseAttempts int
	panicCause := errors.New("injected retained ITypeInfo Release panic")
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr { return 2 }
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		releaseAttempts++
		if releaseAttempts == 1 { panic(panicCause) }
	}
	nativeTypeInfoDescriptorReleaseCall = func(function, gotInfo, gotDescriptor uintptr) {
		if function != releaseFunction || gotInfo != infoPointer || gotDescriptor != descriptorPointer {
			t.Errorf("descriptor Release args = (%#x, %#x, %#x)", function, gotInfo, gotDescriptor)
		}
		descriptorAttempts++
	}

	err := nativeAutomationReleaseTypeInfoDescriptor(releaseFunction, infoPointer, descriptorPointer, "ReleaseFuncDesc")
	var cleanupErr *NativeAutomationTypeInfoDescriptorReleaseError
	if !errors.As(err, &cleanupErr) || !errors.Is(err, panicCause) {
		t.Fatalf("first cleanup error = %v, want retained owner Release panic", err)
	}
	if descriptorAttempts != 1 || releaseAttempts != 1 {
		t.Fatalf("first attempts: descriptor=%d owner=%d; want 1 each", descriptorAttempts, releaseAttempts)
	}
	if err := cleanupErr.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if descriptorAttempts != 1 || releaseAttempts != 2 {
		t.Fatalf("retry attempts: descriptor=%d owner=%d; want descriptor once and owner twice", descriptorAttempts, releaseAttempts)
	}
	if err := cleanupErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after completion: %v", err)
	}
	if descriptorAttempts != 1 || releaseAttempts != 2 {
		t.Fatalf("attempts after completed cleanup retry: descriptor=%d owner=%d; want no additional calls", descriptorAttempts, releaseAttempts)
	}
}

func TestNativeAutomationReleaseTypeInfoDescriptorRetainsFailedCleanupForRetry(t *testing.T) {
	originalRelease := nativeTypeInfoDescriptorReleaseCall
	originalAddRef := nativeCOMAddRefCall
	originalCOMRelease := nativeCOMReleaseCall
	defer func() {
		nativeTypeInfoDescriptorReleaseCall = originalRelease
		nativeCOMAddRefCall = originalAddRef
		nativeCOMReleaseCall = originalCOMRelease
	}()

	infoPointer, keepAlive := newFakeNativeAutomationReferencePointerForTypeLibTest()
	defer keepAlive()
	const descriptorPointer = uintptr(0x12340)
	const releaseFunction = uintptr(0x56780)
	var attempts int
	panicCause := errors.New("injected descriptor Release panic")
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr { return 2 }
	nativeCOMReleaseCall = func(function, pointer uintptr) {}
	nativeTypeInfoDescriptorReleaseCall = func(function, gotInfo, gotDescriptor uintptr) {
		if function != releaseFunction || gotInfo != infoPointer || gotDescriptor != descriptorPointer {
			t.Errorf("Release args = (%#x, %#x, %#x), want (%#x, %#x, %#x)",
				function, gotInfo, gotDescriptor, releaseFunction, infoPointer, descriptorPointer)
		}
		attempts++
		if attempts == 1 {
			panic(panicCause)
		}
	}

	err := nativeAutomationReleaseTypeInfoDescriptor(releaseFunction, infoPointer, descriptorPointer, "ReleaseTypeAttr")
	if !errors.Is(err, panicCause) {
		t.Fatalf("first descriptor Release error = %v, want injected panic", err)
	}
	var cleanupErr *NativeAutomationTypeInfoDescriptorReleaseError
	if !errors.As(err, &cleanupErr) {
		t.Fatalf("first descriptor Release error type = %T, want *NativeAutomationTypeInfoDescriptorReleaseError", err)
	}
	if cleanupErr.Cleanup == nil {
		t.Fatal("failed descriptor Release did not retain a cleanup scope")
	}
	if status := cleanupErr.Cleanup.Status(); status.OwnedResources != 1 || status.CleanupComplete {
		t.Fatalf("pending descriptor cleanup status = %#v, want one owned incomplete resource", status)
	}
	if err := cleanupErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("descriptor Release attempts after retry = %d, want 2", attempts)
	}
	if status := cleanupErr.Cleanup.Status(); status.OwnedResources != 0 || !status.CleanupComplete {
		t.Fatalf("completed descriptor cleanup status = %#v, want zero owned resources and complete", status)
	}
}


func TestNativeAutomationReleaseTypeLibraryAttrRetainsFailedCleanupForRetry(t *testing.T) {
	originalRelease := nativeTypeLibAttrReleaseCall
	originalAddRef := nativeCOMAddRefCall
	originalCOMRelease := nativeCOMReleaseCall
	defer func() {
		nativeTypeLibAttrReleaseCall = originalRelease
		nativeCOMAddRefCall = originalAddRef
		nativeCOMReleaseCall = originalCOMRelease
	}()

	libraryPointer, keepAlive := newFakeNativeAutomationReferencePointerForTypeLibTest()
	defer keepAlive()
	const descriptorPointer = uintptr(0x23450)
	const releaseFunction = uintptr(0x67890)
	var attempts int
	panicCause := errors.New("injected ReleaseTLibAttr panic")
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr { return 2 }
	nativeCOMReleaseCall = func(function, pointer uintptr) {}
	nativeTypeLibAttrReleaseCall = func(function, gotLibrary, gotDescriptor uintptr) {
		if function != releaseFunction || gotLibrary != libraryPointer || gotDescriptor != descriptorPointer {
			t.Errorf("ReleaseTLibAttr args = (%#x, %#x, %#x), want (%#x, %#x, %#x)",
				function, gotLibrary, gotDescriptor, releaseFunction, libraryPointer, descriptorPointer)
		}
		attempts++
		if attempts == 1 {
			panic(panicCause)
		}
	}

	err := nativeAutomationReleaseTypeLibraryAttr(releaseFunction, libraryPointer, descriptorPointer)
	if !errors.Is(err, panicCause) {
		t.Fatalf("first ReleaseTLibAttr error = %v, want injected panic", err)
	}
	var cleanupErr *NativeAutomationTypeLibraryAttrReleaseError
	if !errors.As(err, &cleanupErr) {
		t.Fatalf("first ReleaseTLibAttr error type = %T, want *NativeAutomationTypeLibraryAttrReleaseError", err)
	}
	if cleanupErr.Cleanup == nil {
		t.Fatal("failed ReleaseTLibAttr did not retain a cleanup scope")
	}
	if status := cleanupErr.Cleanup.Status(); status.OwnedResources != 1 || status.CleanupComplete {
		t.Fatalf("pending TLIBATTR cleanup status = %#v, want one owned incomplete resource", status)
	}
	if err := cleanupErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("ReleaseTLibAttr attempts after retry = %d, want 2", attempts)
	}
	if status := cleanupErr.Cleanup.Status(); status.OwnedResources != 0 || !status.CleanupComplete {
		t.Fatalf("completed TLIBATTR cleanup status = %#v, want zero owned resources and complete", status)
	}
	if err := cleanupErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after success: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("ReleaseTLibAttr attempts after idempotent retry = %d, want 2", attempts)
	}
}


func TestNativeAutomationTypeLibraryAttrRetryRetainsOwnerAfterWrapperClose(t *testing.T) {
	originalAttrRelease := nativeTypeLibAttrReleaseCall
	originalAddRef := nativeCOMAddRefCall
	originalRelease := nativeCOMReleaseCall
	defer func() {
		nativeTypeLibAttrReleaseCall = originalAttrRelease
		nativeCOMAddRefCall = originalAddRef
		nativeCOMReleaseCall = originalRelease
	}()

	libraryPointer, keepAlive := newFakeNativeAutomationReferencePointerForTypeLibTest()
	defer keepAlive()
	const descriptorPointer = uintptr(0x56780)
	const releaseFunction = uintptr(0x9ABCD)
	refs, attrAttempts, releaseAttempts := 1, 0, 0
	panicCause := errors.New("injected TLIBATTR release panic")
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if pointer != libraryPointer { t.Errorf("AddRef pointer = %#x, want %#x", pointer, libraryPointer) }
		refs++
		return uintptr(refs)
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if pointer != libraryPointer { t.Errorf("Release pointer = %#x, want %#x", pointer, libraryPointer) }
		releaseAttempts++
		refs--
	}
	nativeTypeLibAttrReleaseCall = func(function, gotLibrary, gotDescriptor uintptr) {
		if function != releaseFunction || gotLibrary != libraryPointer || gotDescriptor != descriptorPointer {
			t.Errorf("ReleaseTLibAttr args = (%#x, %#x, %#x)", function, gotLibrary, gotDescriptor)
		}
		attrAttempts++
		if attrAttempts == 1 { panic(panicCause) }
	}

	err := nativeAutomationReleaseTypeLibraryAttr(releaseFunction, libraryPointer, descriptorPointer)
	var cleanupErr *NativeAutomationTypeLibraryAttrReleaseError
	if !errors.As(err, &cleanupErr) || !errors.Is(err, panicCause) {
		t.Fatalf("ReleaseTLibAttr error = %v, want retained cleanup and panic cause", err)
	}
	if refs != 2 || releaseAttempts != 0 {
		t.Fatalf("refs after pending cleanup = %d, owner Release calls = %d; want wrapper plus retained reference", refs, releaseAttempts)
	}
	if err := releaseNativeAutomationInterface(libraryPointer); err != nil { t.Fatalf("close wrapper reference: %v", err) }
	if refs != 1 || releaseAttempts != 1 {
		t.Fatalf("refs after wrapper close = %d, owner Release calls = %d; want retained reference only", refs, releaseAttempts)
	}
	if err := cleanupErr.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if attrAttempts != 2 || releaseAttempts != 2 || refs != 0 {
		t.Fatalf("attr attempts=%d owner Release calls=%d refs=%d; want 2, 2, 0", attrAttempts, releaseAttempts, refs)
	}
}

func TestNativeAutomationTypeLibraryAttrRetryDoesNotReleaseAttrTwice(t *testing.T) {
	originalAttrRelease := nativeTypeLibAttrReleaseCall
	originalAddRef := nativeCOMAddRefCall
	originalRelease := nativeCOMReleaseCall
	defer func() {
		nativeTypeLibAttrReleaseCall = originalAttrRelease
		nativeCOMAddRefCall = originalAddRef
		nativeCOMReleaseCall = originalRelease
	}()

	libraryPointer, keepAlive := newFakeNativeAutomationReferencePointerForTypeLibTest()
	defer keepAlive()
	const descriptorPointer = uintptr(0x67890)
	const releaseFunction = uintptr(0xABCDE)
	var attrAttempts, releaseAttempts int
	panicCause := errors.New("injected retained ITypeLib Release panic")
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr { return 2 }
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		releaseAttempts++
		if releaseAttempts == 1 { panic(panicCause) }
	}
	nativeTypeLibAttrReleaseCall = func(function, gotLibrary, gotDescriptor uintptr) {
		if function != releaseFunction || gotLibrary != libraryPointer || gotDescriptor != descriptorPointer {
			t.Errorf("ReleaseTLibAttr args = (%#x, %#x, %#x)", function, gotLibrary, gotDescriptor)
		}
		attrAttempts++
	}

	err := nativeAutomationReleaseTypeLibraryAttr(releaseFunction, libraryPointer, descriptorPointer)
	var cleanupErr *NativeAutomationTypeLibraryAttrReleaseError
	if !errors.As(err, &cleanupErr) || !errors.Is(err, panicCause) {
		t.Fatalf("first cleanup error = %v, want retained owner Release panic", err)
	}
	if attrAttempts != 1 || releaseAttempts != 1 {
		t.Fatalf("first attempts: attr=%d owner=%d; want 1 each", attrAttempts, releaseAttempts)
	}
	if err := cleanupErr.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if attrAttempts != 1 || releaseAttempts != 2 {
		t.Fatalf("retry attempts: attr=%d owner=%d; want attr once and owner twice", attrAttempts, releaseAttempts)
	}
	if err := cleanupErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after completion: %v", err)
	}
	if attrAttempts != 1 || releaseAttempts != 2 {
		t.Fatalf("attempts after completed cleanup retry: attr=%d owner=%d; want no additional calls", attrAttempts, releaseAttempts)
	}
}

func TestNativeAutomationReleaseBSTRsRetainsFailedFreeForRetry(t *testing.T) {
	originalFree := nativeSysFreeStringCall
	defer func() { nativeSysFreeStringCall = originalFree }()

	const first = uintptr(0x34560)
	const second = uintptr(0x45670)
	var attempts []uintptr
	panicCause := errors.New("injected SysFreeString panic")
	nativeSysFreeStringCall = func(pointer uintptr) error {
		attempts = append(attempts, pointer)
		if pointer == second && len(attempts) == 1 {
			panic(panicCause)
		}
		return nil
	}

	err := nativeAutomationReleaseBSTRs(first, 0, second)
	if !errors.Is(err, panicCause) {
		t.Fatalf("first BSTR cleanup error = %v, want injected panic", err)
	}
	var cleanupErr *NativeAutomationBSTRReleaseError
	if !errors.As(err, &cleanupErr) {
		t.Fatalf("first BSTR cleanup error type = %T, want *NativeAutomationBSTRReleaseError", err)
	}
	if cleanupErr.Cleanup == nil {
		t.Fatal("failed BSTR cleanup did not retain a cleanup scope")
	}
	if status := cleanupErr.Cleanup.Status(); status.OwnedResources != 1 || status.CleanupComplete {
		t.Fatalf("pending BSTR cleanup status = %#v, want one owned incomplete resource", status)
	}
	if len(attempts) != 2 || attempts[0] != second || attempts[1] != first {
		t.Fatalf("first cleanup attempts = %#v, want reverse-order attempts [%#x %#x]", attempts, second, first)
	}
	if err := cleanupErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if len(attempts) != 3 || attempts[2] != second {
		t.Fatalf("attempts after retry = %#v, want only pending pointer %#x retried", attempts, second)
	}
	if status := cleanupErr.Cleanup.Status(); status.OwnedResources != 0 || !status.CleanupComplete {
		t.Fatalf("completed BSTR cleanup status = %#v, want zero owned resources and complete", status)
	}
}


func TestNativeAutomationReleaseBSTRsRetriesEveryFailedOutputIndependently(t *testing.T) {
	originalFree := nativeSysFreeStringCall
	defer func() { nativeSysFreeStringCall = originalFree }()

	const first = uintptr(0x56780)
	const second = uintptr(0x67890)
	const third = uintptr(0x789a0)
	firstFailure := errors.New("injected first BSTR free panic")
	thirdFailure := errors.New("injected third BSTR free panic")
	failures := map[uintptr]error{first: firstFailure, third: thirdFailure}
	attempts := make(map[uintptr]int)
	nativeSysFreeStringCall = func(pointer uintptr) error {
		attempts[pointer]++
		if cause := failures[pointer]; cause != nil {
			delete(failures, pointer)
			panic(cause)
		}
		return nil
	}

	err := nativeAutomationReleaseBSTRs(first, second, third)
	if !errors.Is(err, firstFailure) || !errors.Is(err, thirdFailure) {
		t.Fatalf("initial BSTR cleanup error = %v; want both independent failures", err)
	}
	var cleanupErr *NativeAutomationBSTRReleaseError
	if !errors.As(err, &cleanupErr) || cleanupErr.Cleanup == nil {
		t.Fatalf("initial cleanup error = %T; want retained BSTR cleanup scope", err)
	}
	if status := cleanupErr.Cleanup.Status(); status.OwnedResources != 2 || status.CleanupComplete {
		t.Fatalf("pending BSTR cleanup status = %#v; want two failed resources retained", status)
	}
	if attempts[first] != 1 || attempts[second] != 1 || attempts[third] != 1 {
		t.Fatalf("initial free attempts = %#v; want one attempt per output", attempts)
	}

	if err := cleanupErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if attempts[first] != 2 || attempts[second] != 1 || attempts[third] != 2 {
		t.Fatalf("free attempts after retry = %#v; want only the two failed outputs retried", attempts)
	}
	if status := cleanupErr.Cleanup.Status(); status.OwnedResources != 0 || !status.CleanupComplete {
		t.Fatalf("completed BSTR cleanup status = %#v; want no retained outputs", status)
	}
	// Retrying the same retained cleanup after completion must remain a no-op.
	if err := cleanupErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after success: %v", err)
	}
	if attempts[first] != 2 || attempts[second] != 1 || attempts[third] != 2 {
		t.Fatalf("free attempts after completed cleanup retry = %#v; want no additional frees", attempts)
	}
}


func newFakeNativeAutomationReferencePointerForTypeLibTest() (uintptr, func()) {
	vtable := []uintptr{0, 1, 1, 1}
	object := []uintptr{uintptr(unsafe.Pointer(&vtable[0]))}
	pointer := uintptr(unsafe.Pointer(&object[0]))
	keepAlive := func() {
		runtime.KeepAlive(object)
		runtime.KeepAlive(vtable)
	}
	return pointer, keepAlive
}
