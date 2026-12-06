//go:build windows && amd64

package runtime

import (
	"strings"
	"testing"
	"unsafe"
)

func TestAutomationValueFromNativeSafeArrayUsesValidatedBoundsReader(t *testing.T) {
	oldDim, oldLower, oldUpper, oldGet := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall, safeArrayGetElementCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall = oldDim, oldLower
		safeArrayGetUBoundCall, safeArrayGetElementCall = oldUpper, oldGet
	}()

	tests := []struct {
		name string
		lower func(uintptr, uintptr, uintptr) uintptr
		upper func(uintptr, uintptr, uintptr) uintptr
		want  string
	}{
		{
			name: "lower bound HRESULT",
			lower: func(_, _, _ uintptr) uintptr { return uintptr(uint32(0x80004005)) },
			upper: func(_, _, _ uintptr) uintptr { return 0 },
			want: "SafeArrayGetLBound",
		},
		{
			name: "upper bound HRESULT",
			lower: func(_, _, output uintptr) uintptr {
				*(*int32)(unsafe.Pointer(output)) = 0
				return 0
			},
			upper: func(_, _, _ uintptr) uintptr { return uintptr(uint32(0x80004005)) },
			want: "SafeArrayGetUBound",
		},
		{
			name: "inverted bounds",
			lower: func(_, _, output uintptr) uintptr {
				*(*int32)(unsafe.Pointer(output)) = 5
				return 0
			},
			upper: func(_, _, output uintptr) uintptr {
				*(*int32)(unsafe.Pointer(output)) = 4
				return 0
			},
			want: "invalid bounds",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			safeArrayGetDimCall = func(pointer uintptr) (uintptr, uintptr) {
				if pointer != 0x44 {
					t.Fatalf("SafeArrayGetDim pointer=%#x, want 0x44", pointer)
				}
				return 1, 0
			}
			safeArrayGetLBoundCall = test.lower
			safeArrayGetUBoundCall = test.upper
			elementCalls := 0
			safeArrayGetElementCall = func(_, _, _ uintptr) uintptr {
				elementCalls++
				return 0
			}

			_, err := automationValueFromNativeSafeArray(0x44, nil)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("decode error=%v, want %q", err, test.want)
			}
			if elementCalls != 0 {
				t.Fatalf("SafeArrayGetElement calls=%d, want 0 after invalid descriptor", elementCalls)
			}
		})
	}
}


func TestAutomationValueFromNativeSafeArrayNullPointerRemainsUnallocated(t *testing.T) {
	value, err := automationValueFromNativeSafeArray(0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := value.Validate(); err != nil {
		t.Fatalf("NULL SAFEARRAY Automation value is invalid: %v", err)
	}
	if value.VARTYPE != AutomationVTArray|AutomationVTVariant {
		t.Fatalf("VARTYPE=%#x, want VT_ARRAY|VT_VARIANT", value.VARTYPE)
	}
	if len(value.Bounds) != 0 {
		t.Fatalf("NULL SAFEARRAY bounds=%v, want no dimensions", value.Bounds)
	}
	items, ok := value.Value.([]AutomationValue)
	if !ok || len(items) != 0 {
		t.Fatalf("NULL SAFEARRAY payload=%#v, want empty []AutomationValue", value.Value)
	}
	decoded, err := AutomationValueToVariant(value)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Kind() != ArrayKind || decoded.IsArrayAllocated() {
		t.Fatalf("decoded NULL SAFEARRAY kind=%v allocated=%v, want unallocated Array", decoded.Kind(), decoded.IsArrayAllocated())
	}
}
