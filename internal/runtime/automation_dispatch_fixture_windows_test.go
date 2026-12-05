//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"testing"
	"unsafe"
)

const (
	nativeFixtureSOK       = uintptr(0)
	nativeFixtureENoInterface = uintptr(0x80004002)
	nativeFixtureENotImpl  = uintptr(0x80004001)
	nativeFixtureEFail     = uintptr(0x80004005)
)

type nativeAutomationDispatchFixtureObject struct {
	vtable      uintptr
	references  uint32
	invocations uint32
}

type nativeAutomationDispatchFixtureState struct {
	replacement AutomationValue
	invoked     bool
	err         error
}

var nativeAutomationDispatchFixtureStates sync.Map

func nativeFixtureObject(this uintptr) *nativeAutomationDispatchFixtureObject {
	return (*nativeAutomationDispatchFixtureObject)(unsafe.Pointer(this))
}

func nativeFixtureQueryInterface(this, iid, result uintptr) uintptr {
	if result != 0 { *(*uintptr)(unsafe.Pointer(result)) = 0 }
	return nativeFixtureENoInterface
}

func nativeFixtureAddRef(this uintptr) uintptr {
	object := nativeFixtureObject(this)
	object.references++
	return uintptr(object.references)
}

func nativeFixtureRelease(this uintptr) uintptr {
	object := nativeFixtureObject(this)
	if object.references > 0 { object.references-- }
	return uintptr(object.references)
}

func nativeFixtureGetTypeInfoCount(this, count uintptr) uintptr {
	if count != 0 { *(*uint32)(unsafe.Pointer(count)) = 0 }
	return nativeFixtureSOK
}

func nativeFixtureGetTypeInfo(this, index, lcid, result uintptr) uintptr {
	if result != 0 { *(*uintptr)(unsafe.Pointer(result)) = 0 }
	return nativeFixtureENotImpl
}

func nativeFixtureGetIDsOfNames(this, iid, names, count, lcid, dispids uintptr) uintptr {
	return nativeFixtureENotImpl
}

func nativeFixtureInvoke(this, dispid, iid, lcid, flags, parameters, result, exception, argumentError uintptr) uintptr {
	object := nativeFixtureObject(this)
	object.invocations++
	stateValue, ok := nativeAutomationDispatchFixtureStates.Load(this)
	if !ok { return nativeFixtureEFail }
	state := stateValue.(*nativeAutomationDispatchFixtureState)
	state.invoked = true
	if dispid != 77 {
		state.err = fmt.Errorf("fixture DISPID = %d, want 77", int32(dispid))
		return nativeFixtureEFail
	}
	if flags != 1 {
		state.err = fmt.Errorf("fixture dispatch flags = %#x, want DISPATCH_METHOD", flags)
		return nativeFixtureEFail
	}
	if lcid != uintptr(automationLocaleUserDefault) {
		state.err = fmt.Errorf("fixture LCID = %#x, want user default %#x", lcid, automationLocaleUserDefault)
		return nativeFixtureEFail
	}
	if parameters == 0 {
		state.err = fmt.Errorf("IDispatch::Invoke received NULL DISPPARAMS")
		return nativeFixtureEFail
	}
	params := (*nativeDISPPARAMSLayout)(unsafe.Pointer(parameters))
	if params.cArgs != 1 || params.rgvarg == 0 {
		state.err = fmt.Errorf("fixture expected one argument, got cArgs=%d", params.cArgs)
		return nativeFixtureEFail
	}
	argument := (*nativeVARIANTARGLayout)(unsafe.Pointer(params.rgvarg))
	want := uint16(AutomationVTArray|AutomationVTVariant|AutomationVTByRef)
	if argument.vt != want {
		state.err = fmt.Errorf("fixture argument VARTYPE = %#x, want %#x", argument.vt, want)
		return nativeFixtureEFail
	}
	cell := uintptr(binary.LittleEndian.Uint64(argument.unionBytes()))
	if cell == 0 {
		state.err = fmt.Errorf("fixture received NULL SAFEARRAY** cell")
		return nativeFixtureEFail
	}
	cellBytes := unsafe.Slice((*byte)(unsafe.Pointer(cell)), 8)
	oldArray := uintptr(binary.LittleEndian.Uint64(cellBytes))
	if oldArray != 0 {
		if err := procSafeArrayDestroy.Find(); err != nil {
			state.err = err
			return nativeFixtureEFail
		}
		hr, _, _ := procSafeArrayDestroy.Call(oldArray)
		if int32(uint32(hr)) < 0 {
			state.err = fmt.Errorf("fixture SafeArrayDestroy old array failed: %#x", uint32(hr))
			return nativeFixtureEFail
		}
	}
	var scope AutomationResourceScope
	array, err := BuildNativeAutomationSafeArray(state.replacement, &scope)
	if err != nil {
		state.err = err
		return nativeFixtureEFail
	}
	newArray, err := array.TransferToVariant()
	if err != nil {
		state.err = err
		_ = scope.Close()
		return nativeFixtureEFail
	}
	binary.LittleEndian.PutUint64(cellBytes, uint64(newArray))
	if err := scope.Close(); err != nil {
		state.err = err
		return nativeFixtureEFail
	}
	return nativeFixtureSOK
}

var nativeAutomationDispatchFixtureVTable = [...]uintptr{
	syscall.NewCallback(nativeFixtureQueryInterface),
	syscall.NewCallback(nativeFixtureAddRef),
	syscall.NewCallback(nativeFixtureRelease),
	syscall.NewCallback(nativeFixtureGetTypeInfoCount),
	syscall.NewCallback(nativeFixtureGetTypeInfo),
	syscall.NewCallback(nativeFixtureGetIDsOfNames),
	syscall.NewCallback(nativeFixtureInvoke),
}

func newNativeAutomationDispatchFixture(state *nativeAutomationDispatchFixtureState) *nativeAutomationDispatchFixtureObject {
	object := &nativeAutomationDispatchFixtureObject{
		vtable: uintptr(unsafe.Pointer(&nativeAutomationDispatchFixtureVTable[0])),
		references: 1,
	}
	nativeAutomationDispatchFixtureStates.Store(uintptr(unsafe.Pointer(object)), state)
	return object
}

func TestNativeIDispatchInvokeFixtureReplacesSafeArrayByRef(t *testing.T) {
	initial, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 1}}, Empty())
	if err != nil { t.Fatal(err) }
	if err := initial.SetArrayAt([]int64{0}, Long(10)); err != nil { t.Fatal(err) }
	if err := initial.SetArrayAt([]int64{1}, Long(20)); err != nil { t.Fatal(err) }

	replacement := AutomationValue{
		VARTYPE: AutomationVTArray|AutomationVTVariant,
		Value: []AutomationValue{
			{VARTYPE: AutomationVTI4, Value: int32(701)},
			{VARTYPE: AutomationVTBSTR, Value: "replaced by in-process IDispatch"},
		},
		Bounds: []ArrayBound{{Lower: -3, Upper: -2}},
	}
	state := &nativeAutomationDispatchFixtureState{replacement: replacement}
	object := newNativeAutomationDispatchFixture(state)
	objectPointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(objectPointer)

	dispatch, err := NewNativeAutomationDispatchReference(objectPointer)
	if err != nil { t.Fatal(err) }
	if object.references != 2 { t.Fatalf("references after wrapper acquisition = %d, want 2", object.references) }

	callerReference := &nativeDispatchByRefTestReference{value: initial}
	call := AutomationInvokeCall{
		DISPID: 77,
		Flags: 1, // DISPATCH_METHOD
		Parameters: AutomationDispatchParameters{
			Arguments: []DispatchArgument{{
				Name: "items",
				Value: initial,
				ByReference: true,
				Reference: callerReference,
				AutomationType: AutomationVTArray|AutomationVTVariant,
			}},
		},
	}
	var scope AutomationResourceScope
	if _, err := dispatch.Invoke(call, &scope); err != nil {
		t.Fatalf("Invoke through native IDispatch fixture: %v (fixture: %v)", err, state.err)
	}
	if !state.invoked { t.Fatal("fixture Invoke callback was not called") }
	if state.err != nil { t.Fatalf("fixture callback error: %v", state.err) }
	if object.invocations != 1 { t.Fatalf("Invoke count = %d, want 1", object.invocations) }

	bounds, err := callerReference.value.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(bounds) != 1 || bounds[0] != (ArrayBound{Lower:-3, Upper:-2}) {
		t.Fatalf("caller array bounds = %#v, want [-3,-2]", bounds)
	}
	first, err := callerReference.value.ArrayAt([]int64{-3})
	if err != nil { t.Fatal(err) }
	if got, err := first.Int64(); err != nil || got != 701 {
		t.Fatalf("first replacement element = %v, err=%v; want 701", first, err)
	}
	second, err := callerReference.value.ArrayAt([]int64{-2})
	if err != nil { t.Fatal(err) }
	if got, err := second.Text(); err != nil || got != "replaced by in-process IDispatch" {
		t.Fatalf("second replacement element = %q, err=%v", got, err)
	}

	if err := scope.Close(); err != nil { t.Fatal(err) }
	if err := dispatch.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("references after wrapper close = %d, want 1", object.references) }
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}
