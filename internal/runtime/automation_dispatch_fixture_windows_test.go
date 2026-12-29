//go:build windows && amd64

package runtime

import (
	"encoding/binary"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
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
	// ownedVTable keeps test-only interface tables inside the same Go object
	// whose address is exposed to native code as a uintptr. The self-pointer
	// in vtable is intentionally not a GC pointer, so the embedded backing
	// storage avoids a separate lifetime edge for retryable fake interfaces.
	ownedVTable [3]uintptr
}

type nativeAutomationDispatchFixtureState struct {
	replacement AutomationValue
	expectedArguments []AutomationVARTYPE
	invoked     bool
	err         error
	invokeResult uintptr
	resultDispatch *NativeAutomationDispatchReference
	resultUnknown *NativeAutomationUnknownReference
	resultUnknownRaw bool
	resultNullUnknown bool
	resultNullDispatch bool
	resultArray uintptr
	resultValue *AutomationValue
	// Keep native fixture storage reachable through the state map. Native
	// interface pointers and embedded vtables are carried as uintptr values,
	// which are intentionally invisible to Go's garbage collector.
	fixtureObject *nativeAutomationDispatchFixtureObject
	expectedValues []AutomationValue
	invokeEntered chan struct{}
	allowInvokeReturn chan struct{}
}

var nativeAutomationDispatchFixtureStates sync.Map

func nativeFixtureObject(this uintptr) *nativeAutomationDispatchFixtureObject {
	return (*nativeAutomationDispatchFixtureObject)(unsafe.Pointer(this))
}

func nativeFixtureQueryInterface(this, iid, result uintptr) uintptr {
	if result != 0 { *(*uintptr)(unsafe.Pointer(result)) = 0 }
	if iid == 0 || result == 0 { return nativeFixtureENoInterface }
	requested := *(*nativeCOMGUID)(unsafe.Pointer(iid))
	if requested != nativeCOMIIDUnknown && requested != nativeCOMIIDDispatch &&
		requested != (nativeCOMGUID{Data1: 0x12345678, Data2: 0x9abc, Data3: 0xdef0, Data4: [8]byte{1, 2, 3, 4, 5, 6, 7, 8}}) {
		return nativeFixtureENoInterface
	}
	object := nativeFixtureObject(this)
	atomic.AddUint32(&object.references, 1)
	*(*uintptr)(unsafe.Pointer(result)) = this
	return nativeFixtureSOK
}

func nativeFixtureUnknownQueryInterface(this, iid, result uintptr) uintptr {
	if result != 0 { *(*uintptr)(unsafe.Pointer(result)) = 0 }
	if iid == 0 || result == 0 { return nativeFixtureENoInterface }
	requested := *(*nativeCOMGUID)(unsafe.Pointer(iid))
	if requested != nativeCOMIIDUnknown { return nativeFixtureENoInterface }
	object := nativeFixtureObject(this)
	object.references++
	*(*uintptr)(unsafe.Pointer(result)) = this
	return nativeFixtureSOK
}

var nativeAutomationUnknownFixtureVTable = [...]uintptr{
	syscall.NewCallback(nativeFixtureUnknownQueryInterface),
	syscall.NewCallback(nativeFixtureAddRef),
	syscall.NewCallback(nativeFixtureRelease),
}

func newNativeAutomationUnknownFixture(state *nativeAutomationDispatchFixtureState) *nativeAutomationDispatchFixtureObject {
	if state == nil {
		state = &nativeAutomationDispatchFixtureState{}
	}
	object := &nativeAutomationDispatchFixtureObject{
		vtable: uintptr(unsafe.Pointer(&nativeAutomationUnknownFixtureVTable[0])),
		references: 1,
	}
	// The interface address is exported as uintptr, which is not a GC root.
	// Keep every fixture object reachable from the registry state, including
	// fixtures that do not need per-test callback configuration.
	state.fixtureObject = object
	nativeAutomationDispatchFixtureStates.Store(uintptr(unsafe.Pointer(object)), state)
	return object
}

func nativeFixtureAddRef(this uintptr) uintptr {
	object := nativeFixtureObject(this)
	object.references++
	return uintptr(atomic.LoadUint32(&object.references))
}

func nativeFixtureRelease(this uintptr) uintptr {
	object := nativeFixtureObject(this)
	if object.references > 0 { atomic.AddUint32(&object.references, ^uint32(0)) }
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
	if state.invokeEntered != nil && state.allowInvokeReturn != nil {
		close(state.invokeEntered)
		<-state.allowInvokeReturn
	}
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
	if state.expectedArguments != nil {
		if params.cArgs != uint32(len(state.expectedArguments)) || params.rgvarg == 0 && params.cArgs != 0 {
			state.err = fmt.Errorf("fixture expected %d arguments, got cArgs=%d", len(state.expectedArguments), params.cArgs)
			return nativeFixtureEFail
		}
		for index, expected := range state.expectedArguments {
			argument := (*nativeVARIANTARGLayout)(unsafe.Pointer(params.rgvarg + uintptr(index)*unsafe.Sizeof(nativeVARIANTARGLayout{})))
			if AutomationVARTYPE(argument.vt) != expected {
				state.err = fmt.Errorf("fixture rgvarg[%d] VARTYPE = %#x, want %#x", index, argument.vt, expected)
				return nativeFixtureEFail
			}
		}
		if state.expectedValues != nil {
			if len(state.expectedValues) != int(params.cArgs) {
				state.err = fmt.Errorf("fixture expected %d argument values, got %d", len(state.expectedValues), params.cArgs)
				return nativeFixtureEFail
			}
			var decodeScope AutomationResourceScope
			for index, expected := range state.expectedValues {
				argument := (*nativeVARIANTARGLayout)(unsafe.Pointer(params.rgvarg + uintptr(index)*unsafe.Sizeof(nativeVARIANTARGLayout{})))
				actual, err := automationValueFromNativeVariantWithScope(argument, &decodeScope)
				if err != nil {
					state.err = fmt.Errorf("fixture decode rgvarg[%d]: %w", index, err)
					_ = decodeScope.Close()
					return nativeFixtureEFail
				}
				if !reflect.DeepEqual(actual, expected) {
					state.err = fmt.Errorf("fixture rgvarg[%d] value = %#v, want %#v", index, actual, expected)
					_ = decodeScope.Close()
					return nativeFixtureEFail
				}
			}
			if err := decodeScope.Close(); err != nil {
				state.err = fmt.Errorf("fixture decoded argument cleanup: %w", err)
				return nativeFixtureEFail
			}
		}
		if state.resultDispatch != nil {
			pointer, err := state.resultDispatch.AddRefPointer()
			if err != nil { state.err = fmt.Errorf("fixture AddRef result IDispatch: %w", err); return nativeFixtureEFail }
			layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(result))
			layout.vt = uint16(AutomationVTDispatch)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(pointer))
		}
		if state.resultUnknown != nil && !state.resultUnknownRaw {
			pointer, err := state.resultUnknown.AddRefPointer()
			if err != nil { state.err = fmt.Errorf("fixture AddRef result IUnknown: %w", err); return nativeFixtureEFail }
			layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(result))
			layout.vt = uint16(AutomationVTUnknown)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(pointer))
		}
		if state.resultUnknownRaw {
			layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(result))
			layout.vt = uint16(AutomationVTUnknown)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(state.resultUnknown.Pointer()))
		}
		if state.resultNullUnknown {
			layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(result))
			layout.vt = uint16(AutomationVTUnknown)
			binary.LittleEndian.PutUint64(layout.unionBytes(), 0)
		}
		if state.resultNullDispatch {
			layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(result))
			layout.vt = uint16(AutomationVTDispatch)
			binary.LittleEndian.PutUint64(layout.unionBytes(), 0)
		}
		if state.resultArray != 0 {
			layout := (*nativeVARIANTARGLayout)(unsafe.Pointer(result))
			layout.vt = uint16(AutomationVTArray | AutomationVTVariant)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(state.resultArray))
			state.resultArray = 0
		}
		if result != 0 && state.resultValue != nil {
			if err := populateNativeAutomationVariantArg(*state.resultValue, (*nativeVARIANTARGLayout)(unsafe.Pointer(result))); err != nil {
				state.err = fmt.Errorf("fixture populate Invoke result: %w", err)
				return nativeFixtureEFail
			}
		}
		// Allow tests to model a server returning a failing HRESULT after it
		// has inspected the complete DISPPARAMS payload. Zero is S_OK, so
		// existing fixtures retain their successful default behavior.
		return state.invokeResult
	}
	if params.cArgs != 1 || params.rgvarg == 0 {
		state.err = fmt.Errorf("fixture expected one argument, got cArgs=%d", params.cArgs)
		return nativeFixtureEFail
	}
	argument := (*nativeVARIANTARGLayout)(unsafe.Pointer(params.rgvarg))
	cell := uintptr(binary.LittleEndian.Uint64(argument.unionBytes()))
	if cell == 0 {
		state.err = fmt.Errorf("fixture received NULL ByRef pointer cell")
		return nativeFixtureEFail
	}
	cellBytes := unsafe.Slice((*byte)(unsafe.Pointer(cell)), 8)
	switch argument.vt {
	case uint16(AutomationVTBSTR|AutomationVTByRef):
		oldBSTR := uintptr(binary.LittleEndian.Uint64(cellBytes))
		if oldBSTR != 0 {
			if err := procSysFreeString.Find(); err != nil {
				state.err = err
				return nativeFixtureEFail
			}
			procSysFreeString.Call(oldBSTR)
		}
		bstr, err := AutomationValueToBSTR(state.replacement)
		if err != nil {
			state.err = err
			return nativeFixtureEFail
		}
		native, err := AllocNativeAutomationBSTR(bstr)
		if err != nil {
			state.err = err
			return nativeFixtureEFail
		}
		newBSTR, err := native.TransferToVariant()
		if err != nil {
			state.err = err
			_ = native.Close()
			return nativeFixtureEFail
		}
		binary.LittleEndian.PutUint64(cellBytes, uint64(newBSTR))
	case uint16(AutomationVTVariant|AutomationVTByRef):
		variantCell := (*nativeVARIANTARGLayout)(unsafe.Pointer(cell))
		if err := procVariantClear.Find(); err != nil {
			state.err = err
			return nativeFixtureEFail
		}
		hr, _, _ := procVariantClear.Call(uintptr(unsafe.Pointer(variantCell)))
		if int32(uint32(hr)) < 0 {
			state.err = fmt.Errorf("fixture VariantClear output cell failed: %#x", uint32(hr))
			return nativeFixtureEFail
		}
		if err := populateNativeAutomationVariantArg(state.replacement, variantCell); err != nil {
			state.err = fmt.Errorf("fixture populate VARIANT* replacement: %w", err)
			return nativeFixtureEFail
		}
	case uint16(AutomationVTArray|AutomationVTVariant|AutomationVTByRef):
		if state.replacement.VARTYPE != AutomationVTArray|AutomationVTVariant {
			state.err = fmt.Errorf("fixture SAFEARRAY** replacement has VARTYPE %#x", state.replacement.VARTYPE)
			return nativeFixtureEFail
		}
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
	case uint16(AutomationVTDispatch|AutomationVTByRef):
		if state.replacement.VARTYPE != AutomationVTDispatch {
			state.err = fmt.Errorf("fixture IDispatch** replacement has VARTYPE %#x", state.replacement.VARTYPE)
			return nativeFixtureEFail
		}
		oldDispatch := uintptr(binary.LittleEndian.Uint64(cellBytes))
		if oldDispatch != 0 {
			if err := releaseNativeAutomationDispatch(oldDispatch); err != nil {
				state.err = fmt.Errorf("fixture release old IDispatch: %w", err)
				return nativeFixtureEFail
			}
		}
		var newDispatch uintptr
		if state.replacement.Value != nil {
			reference, ok := state.replacement.Value.(*NativeAutomationDispatchReference)
			if !ok {
				state.err = fmt.Errorf("fixture replacement is %T, want *NativeAutomationDispatchReference", state.replacement.Value)
				return nativeFixtureEFail
			}
			var err error
			newDispatch, err = reference.AddRefPointer()
			if err != nil {
				state.err = fmt.Errorf("fixture AddRef replacement IDispatch: %w", err)
				return nativeFixtureEFail
			}
		}
		binary.LittleEndian.PutUint64(cellBytes, uint64(newDispatch))
	default:
		state.err = fmt.Errorf("fixture does not support ByRef VARTYPE %#x", argument.vt)
		return nativeFixtureEFail
	}
	if result != 0 && state.resultValue != nil {
		if err := populateNativeAutomationVariantArg(*state.resultValue, (*nativeVARIANTARGLayout)(unsafe.Pointer(result))); err != nil {
			state.err = fmt.Errorf("fixture populate Invoke result: %w", err)
			return nativeFixtureEFail
		}
	}
	if state.invokeResult != nativeFixtureSOK {
		return state.invokeResult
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

func TestNativeAutomationDispatchFixturesRetainObjectsWithoutExplicitState(t *testing.T) {
	constructors := []struct {
		name string
		new  func(*nativeAutomationDispatchFixtureState) *nativeAutomationDispatchFixtureObject
	}{
		{name: "IDispatch", new: newNativeAutomationDispatchFixture},
		{name: "IUnknown", new: newNativeAutomationUnknownFixture},
	}
	for _, constructor := range constructors {
		t.Run(constructor.name, func(t *testing.T) {
			object := constructor.new(nil)
			pointer := uintptr(unsafe.Pointer(object))
			defer nativeAutomationDispatchFixtureStates.Delete(pointer)

			// The wrapper-facing address is uintptr, so after this point the
			// registry must be the strong GC root for the fake COM object.
			runtime.GC()
			if got := nativeFixtureAddRef(pointer); got != 2 {
				t.Fatalf("fixture AddRef after GC = %d, want 2", got)
			}
		})
	}
}

func newNativeAutomationDispatchFixture(state *nativeAutomationDispatchFixtureState) *nativeAutomationDispatchFixtureObject {
	if state == nil {
		state = &nativeAutomationDispatchFixtureState{}
	}
	object := &nativeAutomationDispatchFixtureObject{
		vtable: uintptr(unsafe.Pointer(&nativeAutomationDispatchFixtureVTable[0])),
		references: 1,
	}
	// The interface address is exported as uintptr, which is not a GC root.
	// Keep every fixture object reachable from the registry state, including
	// fixtures that do not need per-test callback configuration.
	state.fixtureObject = object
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


// TestNativeIDispatchInvokeFixtureReplacesDispatchByRef exercises a real
// IDispatch** pointer replacement through the production Invoke path.
func TestNativeIDispatchInvokeFixtureReplacesDispatchByRef(t *testing.T) {
	initialObject := newNativeAutomationDispatchFixture(nil)
	initialPointer := uintptr(unsafe.Pointer(initialObject))
	defer nativeAutomationDispatchFixtureStates.Delete(initialPointer)
	initialReference, err := NewNativeAutomationDispatchReference(initialPointer)
	if err != nil { t.Fatal(err) }

	replacementObject := newNativeAutomationDispatchFixture(nil)
	replacementPointer := uintptr(unsafe.Pointer(replacementObject))
	defer nativeAutomationDispatchFixtureStates.Delete(replacementPointer)
	replacementReference, err := NewNativeAutomationDispatchReference(replacementPointer)
	if err != nil { t.Fatal(err) }

	serverState := &nativeAutomationDispatchFixtureState{
		invokeResult: nativeFixtureEFail,
		replacement: AutomationValue{VARTYPE: AutomationVTDispatch, Value: replacementReference},
	}
	serverObject := newNativeAutomationDispatchFixture(serverState)
	serverPointer := uintptr(unsafe.Pointer(serverObject))
	defer nativeAutomationDispatchFixtureStates.Delete(serverPointer)
	serverReference, err := NewNativeAutomationDispatchReference(serverPointer)
	if err != nil { t.Fatal(err) }

	if initialObject.references != 2 || replacementObject.references != 2 || serverObject.references != 2 {
		t.Fatalf("initial reference counts = old:%d new:%d server:%d; want 2 each", initialObject.references, replacementObject.references, serverObject.references)
	}
	callerReference := &nativeDispatchByRefTestReference{
		value: ObjectValue(initialReference),
	}
	call := AutomationInvokeCall{
		DISPID: 77,
		Flags: 1,
		Parameters: AutomationDispatchParameters{Arguments: []DispatchArgument{{
			Name: "target",
			Value: callerReference.value,
			ByReference: true,
			Reference: callerReference,
			AutomationType: AutomationVTDispatch,
		}}},
	}
	var scope AutomationResourceScope
	if _, err := serverReference.Invoke(call, &scope); err == nil {
		t.Fatal("Invoke unexpectedly succeeded; fixture was configured to return E_FAIL")
	}
	if !serverState.invoked || serverState.err != nil {
		t.Fatalf("fixture invocation state: invoked=%v err=%v", serverState.invoked, serverState.err)
	}
	if initialObject.references != 2 {
		t.Fatalf("old object's references after replacement = %d, want 2", initialObject.references)
	}
	// The returned caller wrapper and the scope-owned staging cell each
	// hold an independent COM reference until the scope is closed.
	if replacementObject.references != 4 {
		t.Fatalf("new object's references after writeback = %d, want 4", replacementObject.references)
	}
	returnedValue, err := VariantToAutomationValue(callerReference.value)
	if err != nil { t.Fatal(err) }
	returned, ok := returnedValue.Value.(*NativeAutomationDispatchReference)
	if !ok || returned == replacementReference {
		t.Fatalf("caller received %T (%v), want a distinct adopted wrapper", returnedValue.Value, returned)
	}
	if returned.Pointer() != replacementPointer {
		t.Fatalf("returned IDispatch pointer = %#x, want %#x", returned.Pointer(), replacementPointer)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if err := returned.Close(); err != nil { t.Fatal(err) }
	if err := replacementReference.Close(); err != nil { t.Fatal(err) }
	if err := initialReference.Close(); err != nil { t.Fatal(err) }
	if err := serverReference.Close(); err != nil { t.Fatal(err) }
	if initialObject.references != 1 || replacementObject.references != 1 || serverObject.references != 1 {
		t.Fatalf("final reference counts = old:%d new:%d server:%d; want 1 each", initialObject.references, replacementObject.references, serverObject.references)
	}
	runtime.KeepAlive(returned)
	runtime.KeepAlive(serverReference)
	runtime.KeepAlive(replacementReference)
	runtime.KeepAlive(initialReference)
}


func TestNativeIDispatchInvokeFixtureReceivesExpandedParamArray(t *testing.T) {
    state := &nativeAutomationDispatchFixtureState{
        expectedArguments: []AutomationVARTYPE{AutomationVTBool, AutomationVTI4, AutomationVTBSTR, AutomationVTI4},
    }
    object := newNativeAutomationDispatchFixture(state)
    objectPointer := uintptr(unsafe.Pointer(object))
    defer nativeAutomationDispatchFixtureStates.Delete(objectPointer)

    dispatch, err := NewNativeAutomationDispatchReference(objectPointer)
    if err != nil { t.Fatal(err) }
    request := DispatchRequest{
        MemberName:"Collect",
        InvokeKind:DispatchInvokeMethod,
        Arguments:[]DispatchArgument{
            {Name:"prefix", Value:Long(10)},
            {Name:"rest", Value:Empty(), IsParamArray:true, Variadic:[]Variant{String("first"), Long(20), Boolean(true)}},
        },
    }
    parameters, err := BuildAutomationDispatchParameters(request, nil)
    if err != nil { t.Fatal(err) }
    call := AutomationInvokeCall{
        DISPID:77,
        Flags:1,
        Parameters:parameters,
    }
    var scope AutomationResourceScope
    if _, err := dispatch.Invoke(call, &scope); err != nil {
        t.Fatalf("Invoke with expanded ParamArray: %v (fixture: %v)", err, state.err)
    }
    if !state.invoked || state.err != nil { t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err) }
    if object.invocations != 1 { t.Fatalf("Invoke count = %d, want 1", object.invocations) }
    if err := scope.Close(); err != nil { t.Fatal(err) }
    if err := dispatch.Close(); err != nil { t.Fatal(err) }
    if object.references != 1 { t.Fatalf("fixture references = %d, want 1", object.references) }
    runtime.KeepAlive(dispatch)
    runtime.KeepAlive(object)
}


func TestNativeIDispatchInvokeFixtureReceivesMixedBSTRAndSafeArrayArguments(t *testing.T) {
	arrayExpected := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 2}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTBSTR, Value: "array-first"},
			{VARTYPE: AutomationVTI4, Value: int32(2026)},
			{VARTYPE: AutomationVTBool, Value: true},
		},
	}
	state := &nativeAutomationDispatchFixtureState{
		expectedArguments: []AutomationVARTYPE{
			AutomationVTBSTR,
			AutomationVTArray | AutomationVTVariant,
			AutomationVTBSTR,
		},
		expectedValues: []AutomationValue{
			{VARTYPE: AutomationVTBSTR, Value: "head"},
			arrayExpected,
			{VARTYPE: AutomationVTBSTR, Value: "tail"},
		},
	}
	object := newNativeAutomationDispatchFixture(state)
	objectPointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(objectPointer)
	dispatch, err := NewNativeAutomationDispatchReference(objectPointer)
	if err != nil {
		t.Fatal(err)
	}
	request := DispatchRequest{
		MemberName: "CollectMixed",
		InvokeKind: DispatchInvokeMethod,
		Arguments: []DispatchArgument{
			{Name: "tail", Value: String("tail")},
			{Name: "items", Value: Array([]Variant{String("array-first"), Long(2026), Boolean(true)})},
			{Name: "head", Value: String("head")},
		},
	}
	parameters, err := BuildAutomationDispatchParameters(request, nil)
	if err != nil {
		t.Fatalf("BuildAutomationDispatchParameters: %v", err)
	}
	var scope AutomationResourceScope
	if _, err := dispatch.Invoke(AutomationInvokeCall{
		DISPID: 77,
		Flags: AutomationDispatchMethod,
		Parameters: parameters,
	}, &scope); err != nil {
		t.Fatalf("Invoke mixed BSTR/SAFEARRAY arguments: %v (fixture: %v)", err, state.err)
	}
	if !state.invoked || state.err != nil {
		t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err)
	}
	if object.invocations != 1 {
		t.Fatalf("Invoke count=%d, want 1", object.invocations)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("release mixed Invoke arguments: %v", err)
	}
	if err := dispatch.Close(); err != nil {
		t.Fatal(err)
	}
	if object.references != 1 {
		t.Fatalf("fixture references=%d, want 1", object.references)
	}
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}


// TestNativeIDispatchInvokeFixtureWritesPureOutVariant exercises a real
// VARIANT* output through IDispatch::Invoke, including caller writeback.
func TestNativeIDispatchInvokeFixtureWritesPureOutVariant(t *testing.T) {
	state := &nativeAutomationDispatchFixtureState{
		replacement: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2468)},
	}
	object := newNativeAutomationDispatchFixture(state)
	objectPointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(objectPointer)
	dispatch, err := NewNativeAutomationDispatchReference(objectPointer)
	if err != nil { t.Fatal(err) }
	callerReference := &nativeDispatchByRefTestReference{value: String("stale caller value")}
	call := AutomationInvokeCall{
		DISPID: 77,
		Flags: 1,
		Parameters: AutomationDispatchParameters{Arguments: []DispatchArgument{{
			Name: "result",
			Value: Empty(),
			ByReference: true,
			Reference: callerReference,
			Direction: "out",
			AutomationType: AutomationVTVariant,
		}}},
	}
	var scope AutomationResourceScope
	if _, err := dispatch.Invoke(call, &scope); err != nil {
		t.Fatalf("Invoke pure [out] VARIANT*: %v (fixture: %v)", err, state.err)
	}
	if !state.invoked || state.err != nil { t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err) }
	if got, err := callerReference.value.Int64(); err != nil || got != 2468 {
		t.Fatalf("caller VARIANT output = %v, err=%v; want 2468", callerReference.value, err)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if err := dispatch.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("fixture references = %d, want 1", object.references) }
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}


// TestNativeIDispatchInvokeFixtureWritesPureOutBSTR exercises a real
// BSTR* output through IDispatch::Invoke, including caller writeback.
func TestNativeIDispatchInvokeFixtureWritesPureOutBSTR(t *testing.T) {
	state := &nativeAutomationDispatchFixtureState{
		replacement: AutomationValue{VARTYPE: AutomationVTBSTR, Value: "COM fixture BSTR"},
	}
	object := newNativeAutomationDispatchFixture(state)
	objectPointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(objectPointer)
	dispatch, err := NewNativeAutomationDispatchReference(objectPointer)
	if err != nil { t.Fatal(err) }
	callerReference := &nativeDispatchByRefTestReference{value: Long(999)}
	call := AutomationInvokeCall{
		DISPID: 77,
		Flags: 1,
		Parameters: AutomationDispatchParameters{Arguments: []DispatchArgument{{
			Name: "text",
			Value: Empty(),
			ByReference: true,
			Reference: callerReference,
			Direction: "out",
			AutomationType: AutomationVTBSTR,
		}}},
	}
	var scope AutomationResourceScope
	if _, err := dispatch.Invoke(call, &scope); err != nil {
		t.Fatalf("Invoke pure [out] BSTR*: %v (fixture: %v)", err, state.err)
	}
	if !state.invoked || state.err != nil { t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err) }
	if got, err := callerReference.value.Text(); err != nil || got != "COM fixture BSTR" {
		t.Fatalf("caller BSTR output = %q, err=%v", got, err)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if err := dispatch.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("fixture references = %d, want 1", object.references) }
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}


// Failed Invoke currently still synchronizes native ByRef outputs. Keep this
// behavior explicit: COM servers may populate output storage before returning
// a failing HRESULT, and the runtime reports the Invoke error separately.
func TestNativeIDispatchInvokeFixturePublishesOutBSTROnFailure(t *testing.T) {
	state := &nativeAutomationDispatchFixtureState{
		replacement: AutomationValue{VARTYPE: AutomationVTBSTR, Value: "BSTR output before failure"},
		invokeResult: nativeFixtureEFail,
	}
	object := newNativeAutomationDispatchFixture(state)
	objectPointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(objectPointer)
	dispatch, err := NewNativeAutomationDispatchReference(objectPointer)
	if err != nil { t.Fatal(err) }
	callerReference := &nativeDispatchByRefTestReference{value: Long(1)}
	call := AutomationInvokeCall{
		DISPID: 77, Flags: 1,
		Parameters: AutomationDispatchParameters{Arguments: []DispatchArgument{{
			Name: "text", Value: Empty(), ByReference: true, Reference: callerReference,
			Direction: "out", AutomationType: AutomationVTBSTR,
		}}},
	}
	var scope AutomationResourceScope
	if _, err := dispatch.Invoke(call, &scope); err == nil {
		t.Fatal("Invoke unexpectedly succeeded; fixture returns E_FAIL")
	}
	if !state.invoked || state.err != nil { t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err) }
	if got, err := callerReference.value.Text(); err != nil || got != "BSTR output before failure" {
		t.Fatalf("caller BSTR after failed Invoke = %q, err=%v", got, err)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if err := dispatch.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("fixture references = %d, want 1", object.references) }
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}

func TestNativeIDispatchInvokeFixturePublishesOutVariantOnFailure(t *testing.T) {
	state := &nativeAutomationDispatchFixtureState{
		replacement: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1357)},
		invokeResult: nativeFixtureEFail,
	}
	object := newNativeAutomationDispatchFixture(state)
	objectPointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(objectPointer)
	dispatch, err := NewNativeAutomationDispatchReference(objectPointer)
	if err != nil { t.Fatal(err) }
	callerReference := &nativeDispatchByRefTestReference{value: String("stale")}
	call := AutomationInvokeCall{
		DISPID: 77, Flags: 1,
		Parameters: AutomationDispatchParameters{Arguments: []DispatchArgument{{
			Name: "result", Value: Empty(), ByReference: true, Reference: callerReference,
			Direction: "out", AutomationType: AutomationVTVariant,
		}}},
	}
	var scope AutomationResourceScope
	if _, err := dispatch.Invoke(call, &scope); err == nil {
		t.Fatal("Invoke unexpectedly succeeded; fixture returns E_FAIL")
	}
	if !state.invoked || state.err != nil { t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err) }
	if got, err := callerReference.value.Int64(); err != nil || got != 1357 {
		t.Fatalf("caller VARIANT after failed Invoke = %v, err=%v", callerReference.value, err)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if err := dispatch.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("fixture references = %d, want 1", object.references) }
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}


func TestNativeIDispatchInvokeFixturePublishesOutSafeArrayOnFailure(t *testing.T) {
	state := &nativeAutomationDispatchFixtureState{
		replacement: AutomationValue{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Value: []AutomationValue{
				{VARTYPE: AutomationVTI4, Value: int32(71)},
				{VARTYPE: AutomationVTBSTR, Value: "array output"},
			},
			Bounds: []ArrayBound{{Lower: -2, Upper: -1}},
		},
		invokeResult: nativeFixtureEFail,
	}
	object := newNativeAutomationDispatchFixture(state)
	objectPointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(objectPointer)
	dispatch, err := NewNativeAutomationDispatchReference(objectPointer)
	if err != nil { t.Fatal(err) }
	callerReference := &nativeDispatchByRefTestReference{value: String("stale caller value")}
	call := AutomationInvokeCall{
		DISPID: 77, Flags: 1,
		Parameters: AutomationDispatchParameters{Arguments: []DispatchArgument{{
			Name: "items", Value: Empty(), ByReference: true, Reference: callerReference,
			Direction: "out", AutomationType: AutomationVTArray | AutomationVTVariant,
		}}},
	}
	var scope AutomationResourceScope
	if _, err := dispatch.Invoke(call, &scope); err == nil {
		t.Fatal("Invoke unexpectedly succeeded; fixture returns E_FAIL")
	}
	if !state.invoked || state.err != nil { t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err) }
	if callerReference.value.Kind() != ArrayKind {
		t.Fatalf("caller value kind = %v, want Array", callerReference.value.Kind())
	}
	bounds, err := callerReference.value.ArrayBounds()
	if err != nil || len(bounds) != 1 || bounds[0] != (ArrayBound{Lower: -2, Upper: -1}) {
		t.Fatalf("caller array bounds = %#v, err=%v", bounds, err)
	}
	first, err := callerReference.value.ArrayAt([]int64{-2})
	if err != nil { t.Fatal(err) }
	if got, err := first.Int64(); err != nil || got != 71 {
		t.Fatalf("caller array first element = %v, err=%v; want 71", first, err)
	}
	second, err := callerReference.value.ArrayAt([]int64{-1})
	if err != nil { t.Fatal(err) }
	if got, err := second.Text(); err != nil || got != "array output" {
		t.Fatalf("caller array second element = %q, err=%v", got, err)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if err := dispatch.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("fixture references = %d, want 1", object.references) }
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}


var errNativeFixtureCallerByRefWriteback = errors.New("fixture caller ByRef writeback rejected")

type nativeFailingCallerByRefReference struct {
	value Variant
	writes int
}

func (reference *nativeFailingCallerByRefReference) Read() (Variant, error) {
	return reference.value.Clone(), nil
}
func (reference *nativeFailingCallerByRefReference) Write(value Variant) error {
	reference.writes++
	return errNativeFixtureCallerByRefWriteback
}
func (reference *nativeFailingCallerByRefReference) DispatchReferenceIdentity() any {
	return reference
}

// A failed COM HRESULT and a failed caller-side ByRef writeback are independent
// errors; Invoke must preserve both rather than allowing either to mask the other.
func TestNativeIDispatchInvokeFixtureJoinsHRESULTAndByRefWritebackErrors(t *testing.T) {
	state := &nativeAutomationDispatchFixtureState{
		replacement: AutomationValue{VARTYPE: AutomationVTBSTR, Value: "native output"},
		invokeResult: nativeFixtureEFail,
	}
	object := newNativeAutomationDispatchFixture(state)
	objectPointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(objectPointer)
	dispatch, err := NewNativeAutomationDispatchReference(objectPointer)
	if err != nil {
		t.Fatal(err)
	}
	callerReference := &nativeFailingCallerByRefReference{value: String("before")}
	call := AutomationInvokeCall{
		DISPID: 77,
		Flags: 1,
		Parameters: AutomationDispatchParameters{Arguments: []DispatchArgument{{
			Name: "text",
			Value: String("before"),
			ByReference: true,
			Reference: callerReference,
			AutomationType: AutomationVTBSTR,
		}}},
	}
	var scope AutomationResourceScope
	_, invokeErr := dispatch.Invoke(call, &scope)
	if invokeErr == nil {
		t.Fatal("Invoke unexpectedly succeeded; fixture returns E_FAIL")
	}
	if !state.invoked || state.err != nil {
		t.Fatalf("fixture invocation state: invoked=%v err=%v", state.invoked, state.err)
	}
	if callerReference.writes != 1 {
		t.Fatalf("caller ByRef writeback attempts = %d, want 1", callerReference.writes)
	}
	message := invokeErr.Error()
	if !strings.Contains(message, "80004005") {
		t.Fatalf("Invoke error does not retain E_FAIL HRESULT: %v", invokeErr)
	}
	if !strings.Contains(message, errNativeFixtureCallerByRefWriteback.Error()) {
		t.Fatalf("Invoke error does not retain caller writeback failure: %v", invokeErr)
	}
	if !errors.Is(invokeErr, errNativeFixtureCallerByRefWriteback) {
		t.Fatalf("Invoke error does not preserve caller writeback error identity: %v", invokeErr)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if err := dispatch.Close(); err != nil {
		t.Fatal(err)
	}
	if object.references != 1 {
		t.Fatalf("fixture references after cleanup = %d, want 1", object.references)
	}
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}


// A failed caller writeback must not leak the newly adopted IDispatch output.
// Sync owns the interface reference returned through IDispatch** even when
// publishing it into the caller's VBA storage is rejected.
func TestNativeIDispatchInvokeFixtureReleasesDispatchOutputWhenCallerWritebackFails(t *testing.T) {
	initialObject := newNativeAutomationDispatchFixture(nil)
	initialPointer := uintptr(unsafe.Pointer(initialObject))
	defer nativeAutomationDispatchFixtureStates.Delete(initialPointer)
	initialReference, err := NewNativeAutomationDispatchReference(initialPointer)
	if err != nil { t.Fatal(err) }

	replacementObject := newNativeAutomationDispatchFixture(nil)
	replacementPointer := uintptr(unsafe.Pointer(replacementObject))
	defer nativeAutomationDispatchFixtureStates.Delete(replacementPointer)
	replacementReference, err := NewNativeAutomationDispatchReference(replacementPointer)
	if err != nil { t.Fatal(err) }

	state := &nativeAutomationDispatchFixtureState{
		replacement: AutomationValue{VARTYPE: AutomationVTDispatch, Value: replacementReference},
	}
	serverObject := newNativeAutomationDispatchFixture(state)
	serverPointer := uintptr(unsafe.Pointer(serverObject))
	defer nativeAutomationDispatchFixtureStates.Delete(serverPointer)
	serverReference, err := NewNativeAutomationDispatchReference(serverPointer)
	if err != nil { t.Fatal(err) }

	callerReference := &nativeFailingCallerByRefReference{value: ObjectValue(initialReference)}
	call := AutomationInvokeCall{
		DISPID: 77,
		Flags: 1,
		Parameters: AutomationDispatchParameters{Arguments: []DispatchArgument{{
			Name: "target",
			Value: callerReference.value,
			ByReference: true,
			Reference: callerReference,
			AutomationType: AutomationVTDispatch,
		}}},
	}
	var scope AutomationResourceScope
	_, invokeErr := serverReference.Invoke(call, &scope)
	if invokeErr == nil { t.Fatal("Invoke unexpectedly succeeded at caller writeback") }
	if !state.invoked || state.err != nil { t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err) }
	if !errors.Is(invokeErr, errNativeFixtureCallerByRefWriteback) {
		t.Fatalf("Invoke error does not preserve caller writeback error identity: %v", invokeErr)
	}
	if callerReference.writes != 1 { t.Fatalf("caller writeback attempts = %d, want 1", callerReference.writes) }
	if replacementObject.references != 2 {
		t.Fatalf("replacement references after rejected writeback = %d, want 2 (fixture + source wrapper; adopted output must be released)", replacementObject.references)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if err := serverReference.Close(); err != nil { t.Fatal(err) }
	if err := replacementReference.Close(); err != nil { t.Fatal(err) }
	if err := initialReference.Close(); err != nil { t.Fatal(err) }
	if initialObject.references != 1 || replacementObject.references != 1 || serverObject.references != 1 {
		t.Fatalf("final reference counts = old:%d new:%d server:%d; want 1 each", initialObject.references, replacementObject.references, serverObject.references)
	}
	runtime.KeepAlive(serverReference)
	runtime.KeepAlive(replacementReference)
	runtime.KeepAlive(initialReference)
}


// BSTR* output ownership remains with the native ByRef cell until its scope
// closes, even when the caller rejects the decoded Go string.
func TestNativeIDispatchInvokeFixtureReleasesBSTRWhenCallerWritebackFails(t *testing.T) {
	state := &nativeAutomationDispatchFixtureState{
		replacement: AutomationValue{VARTYPE: AutomationVTBSTR, Value: "output\x00中🙂"},
	}
	object := newNativeAutomationDispatchFixture(state)
	objectPointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(objectPointer)
	dispatch, err := NewNativeAutomationDispatchReference(objectPointer)
	if err != nil { t.Fatal(err) }
	caller := &nativeFailingCallerByRefReference{value: String("before")}
	call := AutomationInvokeCall{DISPID:77, Flags:1, Parameters:AutomationDispatchParameters{
		Arguments:[]DispatchArgument{{Name:"text", Value:String("before"), ByReference:true, Reference:caller, AutomationType:AutomationVTBSTR}},
	}}
	var scope AutomationResourceScope
	_, invokeErr := InvokeNativeAutomationDispatch(dispatch.Pointer(), call, &scope)
	if invokeErr == nil { t.Fatal("Invoke unexpectedly succeeded at caller writeback") }
	if !errors.Is(invokeErr, errNativeFixtureCallerByRefWriteback) {
		t.Fatalf("Invoke error does not preserve caller writeback error: %v", invokeErr)
	}
	if !state.invoked || state.err != nil { t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err) }
	if caller.writes != 1 { t.Fatalf("caller writeback attempts = %d, want 1", caller.writes) }
	if err := scope.Close(); err != nil { t.Fatalf("close BSTR* output scope: %v", err) }
	if err := dispatch.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("fixture references = %d, want 1", object.references) }
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}


// SAFEARRAY** output ownership remains with the native ByRef cell until its
// scope closes, even when caller publication fails after successful decoding.
func TestNativeIDispatchInvokeFixtureReleasesSafeArrayWhenCallerWritebackFails(t *testing.T) {
	state := &nativeAutomationDispatchFixtureState{
		replacement: AutomationValue{
			VARTYPE: AutomationVTArray|AutomationVTVariant,
			Value: []AutomationValue{
				{VARTYPE:AutomationVTI4, Value:int32(91)},
				{VARTYPE:AutomationVTBSTR, Value:"array output"},
				},
			Bounds: []ArrayBound{{Lower:-2, Upper:-1}},
		},
	}
	object := newNativeAutomationDispatchFixture(state)
	objectPointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(objectPointer)
	dispatch, err := NewNativeAutomationDispatchReference(objectPointer)
	if err != nil { t.Fatal(err) }
	initial, err := ArrayWithBounds([]ArrayBound{{Lower:0, Upper:0}}, Empty())
	if err != nil { t.Fatal(err) }
	if err := initial.SetArrayAt([]int64{0}, Long(1)); err != nil { t.Fatal(err) }
	caller := &nativeFailingCallerByRefReference{value:initial}
	call := AutomationInvokeCall{DISPID:77, Flags:1, Parameters:AutomationDispatchParameters{
		Arguments:[]DispatchArgument{{Name:"items", Value:initial, ByReference:true, Reference:caller, AutomationType:AutomationVTArray|AutomationVTVariant}},
	}}
	var scope AutomationResourceScope
	_, invokeErr := InvokeNativeAutomationDispatch(dispatch.Pointer(), call, &scope)
	if invokeErr == nil { t.Fatal("Invoke unexpectedly succeeded at caller writeback") }
	if !errors.Is(invokeErr, errNativeFixtureCallerByRefWriteback) {
		t.Fatalf("Invoke error does not preserve caller writeback error: %v", invokeErr)
	}
	if !state.invoked || state.err != nil { t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err) }
	if caller.writes != 1 { t.Fatalf("caller writeback attempts = %d, want 1", caller.writes) }
	if err := scope.Close(); err != nil { t.Fatalf("close SAFEARRAY** output scope: %v", err) }
	if err := dispatch.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("fixture references = %d, want 1", object.references) }
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}


// An unsupported result VARTYPE must still be cleared by the Invoke scope.
// VT_DISPATCH currently fails conversion, but its AddRef must not leak.
func TestNativeIDispatchInvokeFixtureReturnsOwnedDispatchReference(t *testing.T) {
	resultObject := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{expectedArguments: []AutomationVARTYPE{}})
	resultPointer := uintptr(unsafe.Pointer(resultObject))
	defer nativeAutomationDispatchFixtureStates.Delete(resultPointer)
	resultReference, err := NewNativeAutomationDispatchReference(resultPointer)
	if err != nil { t.Fatal(err) }
	state := &nativeAutomationDispatchFixtureState{
		expectedArguments: []AutomationVARTYPE{},
		resultDispatch: resultReference,
	}
	serverObject := newNativeAutomationDispatchFixture(state)
	serverPointer := uintptr(unsafe.Pointer(serverObject))
	defer nativeAutomationDispatchFixtureStates.Delete(serverPointer)
	serverReference, err := NewNativeAutomationDispatchReference(serverPointer)
	if err != nil { t.Fatal(err) }

	var scope AutomationResourceScope
	got, invokeErr := serverReference.Invoke(AutomationInvokeCall{
		DISPID:77, Flags:1,
		Parameters:AutomationDispatchParameters{Arguments:[]DispatchArgument{}},
	}, &scope)
	if invokeErr != nil {
		t.Fatalf("Invoke VT_DISPATCH result: %v", invokeErr)
	}
	object, err := got.Object()
	if err != nil { t.Fatalf("returned Variant.Object: %v", err) }
	returnedReference, ok := object.(*NativeAutomationDispatchReference)
	if !ok { t.Fatalf("returned object type = %T, want *NativeAutomationDispatchReference", object) }
	if returnedReference.Pointer() != resultPointer {
		t.Fatalf("returned IDispatch pointer=%#x, want %#x", returnedReference.Pointer(), resultPointer)
	}
	if !state.invoked || state.err != nil { t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err) }
	if resultObject.references != 4 {
		t.Fatalf("result references before scope close = %d, want 4 (fixture, original wrapper, result VARIANT, returned wrapper)", resultObject.references)
	}
	if err := scope.Close(); err != nil { t.Fatalf("close result scope: %v", err) }
	if resultObject.references != 3 {
		t.Fatalf("result references after scope close = %d, want 3 (fixture, original wrapper, returned wrapper)", resultObject.references)
	}
	if returnedReference.Pointer() == 0 {
		t.Fatal("returned IDispatch reference became invalid when Invoke scope closed")
	}
	if err := returnedReference.Close(); err != nil { t.Fatalf("close returned IDispatch: %v", err) }
	if resultObject.references != 2 {
		t.Fatalf("result references after returned wrapper close = %d, want 2", resultObject.references)
	}
	if err := serverReference.Close(); err != nil { t.Fatal(err) }
	if err := resultReference.Close(); err != nil { t.Fatal(err) }
	if resultObject.references != 1 || serverObject.references != 1 {
		t.Fatalf("final references = result:%d server:%d, want 1 each", resultObject.references, serverObject.references)
	}
	runtime.KeepAlive(returnedReference)
	runtime.KeepAlive(serverReference)
	runtime.KeepAlive(resultReference)
	runtime.KeepAlive(serverObject)
	runtime.KeepAlive(resultObject)
}

func TestNativeIDispatchInvokeClearsMalformedSafeArrayResultAfterElementDecodeFailure(t *testing.T) {
	resultObject := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{expectedArguments: []AutomationVARTYPE{}})
	resultPointer := uintptr(unsafe.Pointer(resultObject))
	defer nativeAutomationDispatchFixtureStates.Delete(resultPointer)
	resultReference, err := NewNativeAutomationDispatchReference(resultPointer)
	if err != nil { t.Fatal(err) }

	if err := procSafeArrayCreate.Find(); err != nil { t.Fatal(err) }
	bound := nativeSAFEARRAYBOUND{elements:2, lower:0}
	arrayPointer, _, callErr := procSafeArrayCreate.Call(uintptr(AutomationVTVariant), 1, uintptr(unsafe.Pointer(&bound)))
	runtime.KeepAlive(&bound)
	if arrayPointer == 0 { t.Fatalf("SafeArrayCreate failed: %v", callErr) }
	if err := procSafeArrayPutElement.Find(); err != nil { procSafeArrayDestroy.Call(arrayPointer); t.Fatal(err) }

	// Element zero is valid and must be copied before element one fails.
	var first nativeVARIANTARGLayout
	first.vt = uint16(AutomationVTI4)
	binary.LittleEndian.PutUint32(first.unionBytes(), uint32(314))
	firstIndex := int32(0)
	hr, _, _ := procSafeArrayPutElement.Call(arrayPointer, uintptr(unsafe.Pointer(&firstIndex)), uintptr(unsafe.Pointer(&first)))
	runtime.KeepAlive(&first)
	if int32(uint32(hr)) < 0 { procSafeArrayDestroy.Call(arrayPointer); t.Fatalf("SafeArrayPutElement first element failed: %#x", uint32(hr)) }
	if clearHR, _, _ := procVariantClear.Call(uintptr(unsafe.Pointer(&first))); int32(uint32(clearHR)) < 0 {
		procSafeArrayDestroy.Call(arrayPointer)
		t.Fatalf("VariantClear first source element failed: %#x", uint32(clearHR))
	}

	// Insert a normal I4 first, then mutate the stored VARIANT in place.
	// SafeArrayPutElement/VariantCopy may canonicalize VT_INT to VT_I4, which
	// would accidentally turn this into a supported element and hide the
	// partial-decode failure this test is intended to cover.
	var second nativeVARIANTARGLayout
	second.vt = uint16(AutomationVTI4)
	binary.LittleEndian.PutUint32(second.unionBytes(), 2718)
	secondIndex := int32(1)
	hr, _, _ = procSafeArrayPutElement.Call(arrayPointer, uintptr(unsafe.Pointer(&secondIndex)), uintptr(unsafe.Pointer(&second)))
	runtime.KeepAlive(&second)
	if int32(uint32(hr)) < 0 {
		procSafeArrayDestroy.Call(arrayPointer)
		t.Fatalf("SafeArrayPutElement second element failed: HRESULT %#x", uint32(hr))
	}
	if err := procSafeArrayAccessData.Find(); err != nil {
		procSafeArrayDestroy.Call(arrayPointer)
		t.Fatal(err)
	}
	var data uintptr
	hr, _, callErr = procSafeArrayAccessData.Call(arrayPointer, uintptr(unsafe.Pointer(&data)))
	if int32(uint32(hr)) < 0 || data == 0 {
		procSafeArrayDestroy.Call(arrayPointer)
		t.Fatalf("SafeArrayAccessData failed: HRESULT %#x (%v)", uint32(hr), callErr)
	}
	storedSecond := (*nativeVARIANTARGLayout)(unsafe.Pointer(data + unsafe.Sizeof(nativeVARIANTARGLayout{})))
	storedSecond.vt = 22 // VT_INT: valid, but not supported by this decoder.
	if err := procSafeArrayUnaccessData.Find(); err != nil {
		procSafeArrayUnaccessData.Call(arrayPointer)
		procSafeArrayDestroy.Call(arrayPointer)
		t.Fatal(err)
	}
	hr, _, callErr = procSafeArrayUnaccessData.Call(arrayPointer)
	if int32(uint32(hr)) < 0 {
		procSafeArrayDestroy.Call(arrayPointer)
		t.Fatalf("SafeArrayUnaccessData failed: HRESULT %#x (%v)", uint32(hr), callErr)
	}
	if resultObject.references != 2 { t.Fatalf("references after array insertion = %d, want 2", resultObject.references) }

	state := &nativeAutomationDispatchFixtureState{expectedArguments: []AutomationVARTYPE{}, resultArray:arrayPointer}
	serverObject := newNativeAutomationDispatchFixture(state)
	serverPointer := uintptr(unsafe.Pointer(serverObject))
	defer nativeAutomationDispatchFixtureStates.Delete(serverPointer)
	serverReference, err := NewNativeAutomationDispatchReference(serverPointer)
	if err != nil { procSafeArrayDestroy.Call(arrayPointer); t.Fatal(err) }
	oldVariantClearCall := variantClearCall
	defer func() { variantClearCall = oldVariantClearCall }()
	clearCalls := 0
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		clearCalls++
		if clearCalls == 1 {
			return uintptr(uint32(0x80004005))
		}
		return oldVariantClearCall(pointer)
	}
	var scope AutomationResourceScope
	_, invokeErr := serverReference.Invoke(AutomationInvokeCall{
		DISPID:77, Flags:1,
		Parameters:AutomationDispatchParameters{Arguments:[]DispatchArgument{}},
	}, &scope)
	if invokeErr == nil || !strings.Contains(invokeErr.Error(), "element 1") || !strings.Contains(invokeErr.Error(), "not yet supported") {
		t.Fatalf("Invoke error = %v, want second-element unsupported VARTYPE", invokeErr)
	}
	if !state.invoked || state.err != nil { t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err) }
	// The first element has already been copied into Go when the second
	// element fails. The temporary copy's first VariantClear is injected to
	// fail; its cleanup must remain in the Invoke scope even after decoding
	// returns and the original result VARIANT destroys the SAFEARRAY.
	if resultObject.references != 2 { t.Fatalf("references before result scope close = %d, want 2", resultObject.references) }
	if err := scope.Close(); err == nil || !strings.Contains(err.Error(), "VariantClear SAFEARRAY element") {
		t.Fatalf("first scope Close error = %v, want retained element cleanup failure", err)
	}
	if resultObject.references != 2 {
		t.Fatalf("references after first scope close = %d, want 2", resultObject.references)
	}
	if err := scope.Close(); err != nil { t.Fatalf("retry malformed result cleanup: %v", err) }
	if clearCalls != 4 {
		t.Fatalf("VariantClear calls = %d, want 4 (failed second element, first element, result VARIANT, retried second element)", clearCalls)
	}
	if resultObject.references != 2 { t.Fatalf("references after cleanup retry = %d, want 2", resultObject.references) }
	if err := serverReference.Close(); err != nil { t.Fatal(err) }
	if err := resultReference.Close(); err != nil { t.Fatal(err) }
	if resultObject.references != 1 || serverObject.references != 1 {
		t.Fatalf("final references = result:%d server:%d, want 1 each", resultObject.references, serverObject.references)
	}
	runtime.KeepAlive(serverReference)
	runtime.KeepAlive(resultReference)
	runtime.KeepAlive(serverObject)
	runtime.KeepAlive(resultObject)
}


func TestNativeIDispatchInvokeScalarBSTRResultVariantClearFailureCanRetry(t *testing.T) {
	originalClear := variantClearCall
	defer func() { variantClearCall = originalClear }()
	resultValue := AutomationValue{VARTYPE: AutomationVTBSTR, Value: "native invoke result"}
	state := &nativeAutomationDispatchFixtureState{expectedArguments: []AutomationVARTYPE{}, resultValue: &resultValue}
	object := newNativeAutomationDispatchFixture(state)
	objectPointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(objectPointer)
	dispatch, err := NewNativeAutomationDispatchReference(objectPointer)
	if err != nil { t.Fatal(err) }
	defer dispatch.Close()
	call := AutomationInvokeCall{DISPID: 77, Flags: 1}
	var scope AutomationResourceScope
	got, err := dispatch.Invoke(call, &scope)
	if err != nil { t.Fatalf("Invoke: %v (fixture: %v)", err, state.err) }
	if text, err := got.Text(); err != nil || text != "native invoke result" {
		t.Fatalf("Invoke result = %q, err=%v", text, err)
	}
	calls := 0
	variantClearCall = func(address unsafe.Pointer) uintptr {
		calls++
		if calls == 1 { return uintptr(uint32(0x80004005)) }
		return originalClear(address)
	}
	if err := scope.Close(); err == nil { t.Fatal("first scope Close succeeded despite injected result VariantClear failure") }
	if err := scope.Close(); err != nil { t.Fatalf("retry scope Close: %v", err) }
	if calls != 2 { t.Fatalf("result VariantClear calls=%d, want 2", calls) }
	if err := scope.Close(); err != nil || calls != 2 { t.Fatalf("Close after retry: err=%v calls=%d", err, calls) }
	if !state.invoked || state.err != nil { t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err) }
}


func TestNativeIDispatchInvokeFixtureFailedHRESULTRetriesMixedArgumentCleanup(t *testing.T) {
	arrayExpected := AutomationValue{VARTYPE: AutomationVTArray | AutomationVTVariant, Bounds: []ArrayBound{{Lower: 0, Upper: 1}}, Value: []AutomationValue{{VARTYPE: AutomationVTBSTR, Value: "failure-array"}, {VARTYPE: AutomationVTI4, Value: int32(77)}}}
	state := &nativeAutomationDispatchFixtureState{invokeResult: nativeFixtureEFail, expectedArguments: []AutomationVARTYPE{AutomationVTBSTR, AutomationVTArray | AutomationVTVariant, AutomationVTBSTR}, expectedValues: []AutomationValue{{VARTYPE: AutomationVTBSTR, Value: "failure-head"}, arrayExpected, {VARTYPE: AutomationVTBSTR, Value: "failure-tail"}}}
	object := newNativeAutomationDispatchFixture(state)
	objectPointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(objectPointer)
	dispatch, err := NewNativeAutomationDispatchReference(objectPointer)
	if err != nil { t.Fatal(err) }
	request := DispatchRequest{MemberName: "FailMixed", InvokeKind: DispatchInvokeMethod, Arguments: []DispatchArgument{{Name: "tail", Value: String("failure-tail")}, {Name: "items", Value: Array([]Variant{String("failure-array"), Long(77)})}, {Name: "head", Value: String("failure-head")}}}
	parameters, err := BuildAutomationDispatchParameters(request, nil)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	if _, err := dispatch.Invoke(AutomationInvokeCall{DISPID: 77, Flags: AutomationDispatchMethod, Parameters: parameters}, &scope); err == nil { t.Fatal("Invoke unexpectedly succeeded despite fixture E_FAIL") }
	if !state.invoked || state.err != nil { t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err) }
	originalClear := variantClearCall
	defer func() { variantClearCall = originalClear }()
	var cleared []unsafe.Pointer
	var failedPointer unsafe.Pointer
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		cleared = append(cleared, pointer)
		if len(cleared) == 3 { failedPointer = pointer; return uintptr(uint32(0x80004005)) }
		return originalClear(pointer)
	}
	if err := scope.Close(); err == nil { t.Fatal("first scope Close succeeded despite injected SAFEARRAY argument clear failure") }
	if failedPointer == nil { t.Fatal("SAFEARRAY argument slot was not selected for injected failure") }
	if err := scope.Close(); err != nil { t.Fatalf("retry scope Close: %v", err) }
	if len(cleared) != 5 { t.Fatalf("VariantClear calls=%d, want 5 (result, tail, failed array, head, array retry)", len(cleared)) }
	if cleared[2] != failedPointer || cleared[4] != failedPointer { t.Fatalf("failed slot pointer=%#x retry pointer=%#x; want same address", failedPointer, cleared[4]) }
	if err := scope.Close(); err != nil || len(cleared) != 5 { t.Fatalf("Close after retry: err=%v calls=%d", err, len(cleared)) }
	if err := dispatch.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("fixture references=%d, want 1", object.references) }
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}


func TestNativeIDispatchInvokeFixtureReturnsNullDispatchAsNothing(t *testing.T) {
	state := &nativeAutomationDispatchFixtureState{expectedArguments: []AutomationVARTYPE{}, resultNullDispatch: true}
	object := newNativeAutomationDispatchFixture(state)
	objectPointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(objectPointer)
	dispatch, err := NewNativeAutomationDispatchReference(objectPointer)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	got, err := dispatch.Invoke(AutomationInvokeCall{DISPID: 77, Flags: AutomationDispatchMethod, Parameters: AutomationDispatchParameters{Arguments: []DispatchArgument{}}}, &scope)
	if err != nil { t.Fatalf("Invoke NULL VT_DISPATCH: %v (fixture: %v)", err, state.err) }
	if got.Kind() != NothingKind { t.Fatalf("NULL VT_DISPATCH result kind=%v, want Nothing", got.Kind()) }
	if err := scope.Close(); err != nil { t.Fatalf("close Invoke scope: %v", err) }
	if err := dispatch.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("fixture references=%d, want 1", object.references) }
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}


func TestNativeAutomationDispatchReferenceAddRefFailureDoesNotTransferOwnership(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	originalAddRef := nativeCOMAddRefCall
	defer func() { nativeCOMAddRefCall = originalAddRef }()
	nativeCOMAddRefCall = func(function, receiver uintptr) uintptr {
		if receiver != pointer {
			t.Fatalf("AddRef receiver=%#x, want fixture %#x", receiver, pointer)
		}
		return 0
	}
	if _, err := NewNativeAutomationDispatchReference(pointer); err == nil || !strings.Contains(err.Error(), "AddRef returned zero") {
		t.Fatalf("constructor error=%v, want AddRef returned zero", err)
	}
	if object.references != 1 {
		t.Fatalf("references after failed constructor AddRef=%d, want 1", object.references)
	}

	// Model an already-owned reference for Adopt; a failed duplication must
	// leave that reference intact and must not mutate the wrapper's pointer.
	object.references++
	adopted, err := AdoptNativeAutomationDispatchReference(pointer)
	if err != nil { t.Fatal(err) }
	if _, err := adopted.AddRefPointer(); err == nil || !strings.Contains(err.Error(), "AddRef returned zero") {
		t.Fatalf("AddRefPointer error=%v, want AddRef returned zero", err)
	}
	if adopted.Pointer() != pointer || object.references != 2 {
		t.Fatalf("after failed AddRefPointer: pointer=%#x refs=%d, want pointer %#x refs=2", adopted.Pointer(), object.references, pointer)
	}
	if err := adopted.Close(); err != nil { t.Fatalf("close adopted reference: %v", err) }
	if object.references != 1 {
		t.Fatalf("references after closing original adopted ownership=%d, want 1", object.references)
	}
	runtime.KeepAlive(adopted)
	runtime.KeepAlive(object)
}


func TestNativeIDispatchInvokeFixtureReturnsOwnedUnknownReference(t *testing.T) {
	resultObject := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	resultPointer := uintptr(unsafe.Pointer(resultObject))
	defer nativeAutomationDispatchFixtureStates.Delete(resultPointer)
	resultObject.references++
	resultReference, err := AdoptNativeAutomationUnknownReference(resultPointer)
	if err != nil { t.Fatal(err) }
	state := &nativeAutomationDispatchFixtureState{expectedArguments: []AutomationVARTYPE{}, resultUnknown: resultReference}
	serverObject := newNativeAutomationDispatchFixture(state)
	serverPointer := uintptr(unsafe.Pointer(serverObject))
	defer nativeAutomationDispatchFixtureStates.Delete(serverPointer)
	serverReference, err := NewNativeAutomationDispatchReference(serverPointer)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	got, err := serverReference.Invoke(AutomationInvokeCall{DISPID:77, Flags:1, Parameters:AutomationDispatchParameters{Arguments:[]DispatchArgument{}}}, &scope)
	if err != nil { t.Fatalf("Invoke VT_UNKNOWN result: %v (fixture: %v)", err, state.err) }
	object, err := got.Object()
	if err != nil { t.Fatalf("returned Variant.Object: %v", err) }
	unknown, ok := object.(*NativeAutomationUnknownReference)
	if !ok { t.Fatalf("returned object type=%T, want *NativeAutomationUnknownReference", object) }
	if unknown.Pointer() != resultPointer { t.Fatalf("IUnknown pointer=%#x, want %#x", unknown.Pointer(), resultPointer) }
	if resultObject.references != 4 { t.Fatalf("references before scope close=%d, want 4", resultObject.references) }
	if err := scope.Close(); err != nil { t.Fatalf("close result scope: %v", err) }
	if resultObject.references != 3 { t.Fatalf("references after scope close=%d, want 3", resultObject.references) }
	if err := unknown.Close(); err != nil { t.Fatalf("close returned IUnknown: %v", err) }
	if err := resultReference.Close(); err != nil { t.Fatalf("close original IUnknown: %v", err) }
	if err := serverReference.Close(); err != nil { t.Fatal(err) }
	if resultObject.references != 1 || serverObject.references != 1 { t.Fatalf("final refs result=%d server=%d, want 1 each", resultObject.references, serverObject.references) }
	runtime.KeepAlive(unknown)
	runtime.KeepAlive(resultReference)
	runtime.KeepAlive(serverReference)
	runtime.KeepAlive(resultObject)
	runtime.KeepAlive(serverObject)
}


func TestNativeIDispatchInvokeFixtureReturnsNullUnknownAsNothing(t *testing.T) {
	state := &nativeAutomationDispatchFixtureState{expectedArguments: []AutomationVARTYPE{}, resultNullUnknown: true}
	object := newNativeAutomationDispatchFixture(state)
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	dispatch, err := NewNativeAutomationDispatchReference(pointer)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	got, err := dispatch.Invoke(AutomationInvokeCall{DISPID:77, Flags:1, Parameters:AutomationDispatchParameters{Arguments:[]DispatchArgument{}}}, &scope)
	if err != nil { t.Fatalf("Invoke NULL VT_UNKNOWN: %v (fixture: %v)", err, state.err) }
	if got.Kind() != NothingKind { t.Fatalf("NULL VT_UNKNOWN kind=%v, want Nothing", got.Kind()) }
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if err := dispatch.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("fixture references=%d, want 1", object.references) }
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}

func TestNativeIDispatchInvokeUnknownAddRefFailureStillClearsResultVariant(t *testing.T) {
	resultObject := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	resultPointer := uintptr(unsafe.Pointer(resultObject))
	defer nativeAutomationDispatchFixtureStates.Delete(resultPointer)
	resultObject.references++
	resultReference, err := AdoptNativeAutomationUnknownReference(resultPointer)
	if err != nil { t.Fatal(err) }
	// The fixture writes a VARIANT that owns this extra reference directly;
	// decoder AddRef is then isolated and forced to fail.
	resultObject.references++
	state := &nativeAutomationDispatchFixtureState{expectedArguments: []AutomationVARTYPE{}, resultUnknown: resultReference, resultUnknownRaw: true}
	serverObject := newNativeAutomationDispatchFixture(state)
	serverPointer := uintptr(unsafe.Pointer(serverObject))
	defer nativeAutomationDispatchFixtureStates.Delete(serverPointer)
	serverReference, err := NewNativeAutomationDispatchReference(serverPointer)
	if err != nil { t.Fatal(err) }
	originalAddRef := nativeCOMAddRefCall
	defer func() { nativeCOMAddRefCall = originalAddRef }()
	nativeCOMAddRefCall = func(function, receiver uintptr) uintptr { return 0 }
	var scope AutomationResourceScope
	if _, err := serverReference.Invoke(AutomationInvokeCall{DISPID:77, Flags:1, Parameters:AutomationDispatchParameters{Arguments:[]DispatchArgument{}}}, &scope); err == nil || !strings.Contains(err.Error(), "retain VT_UNKNOWN result") {
		t.Fatalf("Invoke error=%v, want VT_UNKNOWN AddRef failure", err)
	}
	if !state.invoked || state.err != nil { t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err) }
	if resultObject.references != 3 { t.Fatalf("references before result cleanup=%d, want 3", resultObject.references) }
	if err := scope.Close(); err != nil { t.Fatalf("scope must clear raw VT_UNKNOWN result after decode failure: %v", err) }
	if resultObject.references != 2 { t.Fatalf("references after result cleanup=%d, want 2", resultObject.references) }
	if err := resultReference.Close(); err != nil { t.Fatal(err) }
	if err := serverReference.Close(); err != nil { t.Fatal(err) }
	if resultObject.references != 1 || serverObject.references != 1 { t.Fatalf("final refs result=%d server=%d, want 1 each", resultObject.references, serverObject.references) }
	runtime.KeepAlive(resultReference)
	runtime.KeepAlive(serverReference)
	runtime.KeepAlive(resultObject)
	runtime.KeepAlive(serverObject)
}


func TestNativeAutomationUnknownReferenceReleaseLookupFailureCanRetry(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	// Give the wrapper its own reference and a private vtable copy so this
	// test cannot mutate the shared fixture vtable used by parallel tests.
	object.references++
	var privateVTable [7]uintptr
	copy(privateVTable[:], unsafe.Slice((*uintptr)(unsafe.Pointer(object.vtable)), len(privateVTable)))
	object.vtable = uintptr(unsafe.Pointer(&privateVTable[0]))
	reference, err := AdoptNativeAutomationUnknownReference(pointer)
	if err != nil { t.Fatal(err) }
	release := privateVTable[2]
	privateVTable[2] = 0
	if err := reference.Close(); err == nil || !strings.Contains(err.Error(), "Release vtable entry is NULL") {
		t.Fatalf("first Close error=%v, want missing Release entry", err)
	}
	if reference.Pointer() != pointer || object.references != 2 {
		t.Fatalf("after failed Release lookup: pointer=%#x refs=%d, want pointer %#x refs=2", reference.Pointer(), object.references, pointer)
	}
	privateVTable[2] = release
	if err := reference.Close(); err != nil { t.Fatalf("retry Close after restoring Release entry: %v", err) }
	if reference.Pointer() != 0 || object.references != 1 {
		t.Fatalf("after successful retry: pointer=%#x refs=%d, want pointer 0 refs=1", reference.Pointer(), object.references)
	}
	if err := reference.Close(); err != nil { t.Fatalf("idempotent Close: %v", err) }
	if object.references != 1 { t.Fatalf("reference count after repeated Close=%d, want 1", object.references) }
	runtime.KeepAlive(reference)
	runtime.KeepAlive(privateVTable)
	runtime.KeepAlive(object)
}


func TestNativeAutomationReferenceAllowsOnlyOneOwningScope(t *testing.T) {
	t.Run("IUnknown", func(t *testing.T) {
		object:=newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{}); pointer:=uintptr(unsafe.Pointer(object)); defer nativeAutomationDispatchFixtureStates.Delete(pointer)
		reference,err:=NewNativeAutomationUnknownReference(pointer);if err!=nil{t.Fatal(err)}
		var first,second AutomationResourceScope
		if err:=reference.Register(&first);err!=nil{t.Fatal(err)}
		if err:=reference.Register(&first);err==nil{t.Fatal("duplicate registration in same scope succeeded")}
		if err:=reference.Register(&second);err==nil{t.Fatal("registration in second scope succeeded")}
		if err:=first.Close();err!=nil{t.Fatal(err)}
		if reference.Pointer()!=0||object.references!=1{t.Fatalf("pointer=%#x refs=%d, want 0/1",reference.Pointer(),object.references)}
		if err:=second.Close();err!=nil{t.Fatal(err)};runtime.KeepAlive(reference);runtime.KeepAlive(object)
	})
	t.Run("IDispatch", func(t *testing.T) {
		object:=newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{});pointer:=uintptr(unsafe.Pointer(object));defer nativeAutomationDispatchFixtureStates.Delete(pointer)
		reference,err:=NewNativeAutomationDispatchReference(pointer);if err!=nil{t.Fatal(err)}
		var first,second AutomationResourceScope
		if err:=reference.Register(&first);err!=nil{t.Fatal(err)}
		if err:=reference.Register(&first);err==nil{t.Fatal("duplicate registration in same scope succeeded")}
		if err:=reference.Register(&second);err==nil{t.Fatal("registration in second scope succeeded")}
		if err:=first.Close();err!=nil{t.Fatal(err)}
		if reference.Pointer()!=0||object.references!=1{t.Fatalf("pointer=%#x refs=%d, want 0/1",reference.Pointer(),object.references)}
		if err:=second.Close();err!=nil{t.Fatal(err)};runtime.KeepAlive(reference);runtime.KeepAlive(object)
	})
	t.Run("generic interface", func(t *testing.T) {
		object:=newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{});pointer:=uintptr(unsafe.Pointer(object));defer nativeAutomationDispatchFixtureStates.Delete(pointer)
		dispatch,err:=NewNativeAutomationDispatchReference(pointer);if err!=nil{t.Fatal(err)}
		reference,err:=dispatch.QueryInterface(NativeAutomationInterfaceID{Data1:0x12345678,Data2:0x9abc,Data3:0xdef0,Data4:[8]byte{1,2,3,4,5,6,7,8}});if err!=nil{t.Fatal(err)}
		var first,second AutomationResourceScope
		if err:=reference.Register(&first);err!=nil{t.Fatal(err)}
		if err:=reference.Register(&first);err==nil{t.Fatal("duplicate registration in same scope succeeded")}
		if err:=reference.Register(&second);err==nil{t.Fatal("registration in second scope succeeded")}
		if err:=first.Close();err!=nil{t.Fatal(err)}
		if reference.Pointer()!=0||object.references!=2{t.Fatalf("pointer=%#x refs=%d, want 0/2",reference.Pointer(),object.references)}
		if err:=dispatch.Close();err!=nil{t.Fatal(err)};if err:=second.Close();err!=nil{t.Fatal(err)}
		runtime.KeepAlive(reference);runtime.KeepAlive(dispatch);runtime.KeepAlive(object)
	})
}

func TestNativeAutomationReferenceCloseCannotRaceRegistration(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	reference, err := NewNativeAutomationDispatchReference(pointer)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	// Hold the scope lock so Register has reserved the wrapper but has not yet
	// attached its cleanup callback. Close must not release the reference in
	// this gap.
	scope.mu.Lock()
	registered := make(chan error, 1)
	go func() { registered <- reference.Register(&scope) }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		reference.mu.Lock()
		inProgress := reference.registering
		reference.mu.Unlock()
		if inProgress { break }
		if time.Now().After(deadline) { scope.mu.Unlock(); t.Fatal("Register did not reserve the wrapper") }
		time.Sleep(time.Millisecond)
	}
	if err := reference.Close(); !errors.Is(err, ErrNativeAutomationReferenceRegistrationInProgress) {
		scope.mu.Unlock()
		t.Fatalf("Close during Register = %v, want registration-in-progress error", err)
	}
	if reference.Pointer() != pointer || object.references != 2 {
		scope.mu.Unlock()
		t.Fatalf("Close released reference during registration: pointer=%#x refs=%d", reference.Pointer(), object.references)
	}
	scope.mu.Unlock()
	if err := <-registered; err != nil { t.Fatalf("Register: %v", err) }
	if err := scope.Close(); err != nil { t.Fatalf("scope Close: %v", err) }
	if reference.Pointer() != 0 || object.references != 1 {
		t.Fatalf("after scope Close: pointer=%#x refs=%d, want 0/1", reference.Pointer(), object.references)
	}
	runtime.KeepAlive(reference)
	runtime.KeepAlive(object)
}
func TestNativeAutomationReferenceConcurrentRegisterHasSingleOwner(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	reference, err := NewNativeAutomationDispatchReference(pointer)
	if err != nil { t.Fatal(err) }
	var first, second AutomationResourceScope
	start := make(chan struct{})
	results := make(chan struct { scope *AutomationResourceScope; err error }, 2)
	go func() { <-start; results <- struct { scope *AutomationResourceScope; err error }{&first, reference.Register(&first)} }()
	go func() { <-start; results <- struct { scope *AutomationResourceScope; err error }{&second, reference.Register(&second)} }()
	close(start)
	firstResult, secondResult := <-results, <-results
	successes := 0
	for _, result := range []struct { scope *AutomationResourceScope; err error }{firstResult, secondResult} {
		if result.err == nil { successes++; if err := result.scope.Close(); err != nil { t.Fatalf("winning scope Close: %v", err) } }
	}
	if successes != 1 { t.Fatalf("successful registrations = %d, want exactly one", successes) }
	if reference.Pointer() != 0 || object.references != 1 { t.Fatalf("pointer=%#x refs=%d, want 0/1", reference.Pointer(), object.references) }
	if err := first.Close(); err != nil { t.Fatal(err) }
	if err := second.Close(); err != nil { t.Fatal(err) }
	runtime.KeepAlive(reference)
	runtime.KeepAlive(object)
}
func TestNativeAutomationReferenceLateScopeRegistrationRetainsRetry(t *testing.T) {
	object:=newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{});pointer:=uintptr(unsafe.Pointer(object));defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	reference,err:=NewNativeAutomationDispatchReference(pointer);if err!=nil{t.Fatal(err)}
	var closedScope,otherScope AutomationResourceScope
	if err:=closedScope.Close();err!=nil{t.Fatal(err)}
	reference.mu.Lock();reference.activeCalls++;reference.mu.Unlock()
	if err:=reference.Register(&closedScope);err==nil{t.Fatal("late registration with failed cleanup unexpectedly succeeded")}
	if err:=reference.Register(&otherScope);err==nil{t.Fatal("reference with retained late cleanup registered in another scope")}
	if reference.Pointer()!=pointer||object.references!=2{t.Fatalf("pointer=%#x refs=%d, want source retained",reference.Pointer(),object.references)}
	reference.mu.Lock();reference.activeCalls--;reference.mu.Unlock()
	if err:=closedScope.Close();err!=nil{t.Fatalf("retry late scope cleanup: %v",err)}
	if reference.Pointer()!=0||object.references!=1{t.Fatalf("after retry pointer=%#x refs=%d, want 0/1",reference.Pointer(),object.references)}
	if err:=otherScope.Close();err!=nil{t.Fatal(err)};runtime.KeepAlive(reference);runtime.KeepAlive(object)
}
func TestNativeAutomationQueryInterfacePinsSourceDuringReentrantCallback(t *testing.T) {
	t.Run("IUnknown", func(t *testing.T) {
		object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
		pointer := uintptr(unsafe.Pointer(object)); defer nativeAutomationDispatchFixtureStates.Delete(pointer)
		reference, err := NewNativeAutomationUnknownReference(pointer); if err != nil { t.Fatal(err) }
		original := nativeCOMQueryInterfaceCall; defer func(){ nativeCOMQueryInterfaceCall = original }()
		nativeCOMQueryInterfaceCall = func(function, receiver, iid, result uintptr) uintptr {
			if err := reference.Close(); !errors.Is(err, ErrNativeAutomationReferenceCloseInProgress) { t.Errorf("reentrant Close = %v", err) }
			return original(function, receiver, iid, result)
		}
		queried, err := reference.QueryInterfaceUnknown(); if err != nil { t.Fatal(err) }
		if queried.Pointer()!=pointer || reference.Pointer()!=pointer || object.references!=3 { t.Fatalf("QI state: source=%#x result=%#x refs=%d",reference.Pointer(),queried.Pointer(),object.references) }
		nativeCOMQueryInterfaceCall=original; if err:=queried.Close();err!=nil{t.Fatal(err)}; if err:=reference.Close();err!=nil{t.Fatal(err)}
		runtime.KeepAlive(reference);runtime.KeepAlive(queried);runtime.KeepAlive(object)
	})
	t.Run("IDispatch", func(t *testing.T) {
		object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
		pointer := uintptr(unsafe.Pointer(object)); defer nativeAutomationDispatchFixtureStates.Delete(pointer)
		reference, err := NewNativeAutomationDispatchReference(pointer); if err != nil { t.Fatal(err) }
		original := nativeCOMQueryInterfaceCall; defer func(){ nativeCOMQueryInterfaceCall = original }()
		nativeCOMQueryInterfaceCall = func(function, receiver, iid, result uintptr) uintptr {
			if err := reference.Close(); !errors.Is(err, ErrNativeAutomationReferenceCloseInProgress) { t.Errorf("reentrant Close = %v", err) }
			return original(function, receiver, iid, result)
		}
		queried, err := reference.QueryInterfaceUnknown(); if err != nil { t.Fatal(err) }
		if queried.Pointer()!=pointer || reference.Pointer()!=pointer || object.references!=3 { t.Fatalf("QI state: source=%#x result=%#x refs=%d",reference.Pointer(),queried.Pointer(),object.references) }
		nativeCOMQueryInterfaceCall=original; if err:=queried.Close();err!=nil{t.Fatal(err)}; if err:=reference.Close();err!=nil{t.Fatal(err)}
		runtime.KeepAlive(reference);runtime.KeepAlive(queried);runtime.KeepAlive(object)
	})
	t.Run("generic interface", func(t *testing.T) {
		object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
		pointer := uintptr(unsafe.Pointer(object)); defer nativeAutomationDispatchFixtureStates.Delete(pointer)
		dispatch, err := NewNativeAutomationDispatchReference(pointer); if err != nil { t.Fatal(err) }
		reference, err := dispatch.QueryInterface(NativeAutomationInterfaceID{Data1:0x12345678,Data2:0x9abc,Data3:0xdef0,Data4:[8]byte{1,2,3,4,5,6,7,8}}); if err != nil { t.Fatal(err) }
		original := nativeCOMQueryInterfaceCall; defer func(){ nativeCOMQueryInterfaceCall = original }()
		nativeCOMQueryInterfaceCall = func(function, receiver, iid, result uintptr) uintptr {
			if err := reference.Close(); !errors.Is(err, ErrNativeAutomationReferenceCloseInProgress) { t.Errorf("reentrant Close = %v", err) }
			return original(function, receiver, iid, result)
		}
		queried, err := reference.QueryInterfaceUnknown(); if err != nil { t.Fatal(err) }
		if queried.Pointer()!=pointer || reference.Pointer()!=pointer || object.references!=4 { t.Fatalf("QI state: source=%#x result=%#x refs=%d",reference.Pointer(),queried.Pointer(),object.references) }
		nativeCOMQueryInterfaceCall=original; if err:=queried.Close();err!=nil{t.Fatal(err)}; if err:=reference.Close();err!=nil{t.Fatal(err)}; if err:=dispatch.Close();err!=nil{t.Fatal(err)}
		runtime.KeepAlive(reference);runtime.KeepAlive(queried);runtime.KeepAlive(dispatch);runtime.KeepAlive(object)
	})
}

func TestNativeAutomationAddRefPinsSourceDuringReentrantCallback(t *testing.T) {
	t.Run("IUnknown", func(t *testing.T) {
		object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
		pointer := uintptr(unsafe.Pointer(object)); defer nativeAutomationDispatchFixtureStates.Delete(pointer)
		reference, err := NewNativeAutomationUnknownReference(pointer); if err != nil { t.Fatal(err) }
		original := nativeCOMAddRefCall; defer func(){ nativeCOMAddRefCall = original }()
		nativeCOMAddRefCall = func(function, receiver uintptr) uintptr { if err:=reference.Close();!errors.Is(err,ErrNativeAutomationReferenceCloseInProgress){t.Errorf("reentrant Close = %v",err)}; return original(function,receiver) }
		owned, err := reference.AddRefPointer(); if err != nil { t.Fatal(err) }; nativeCOMAddRefCall=original
		clone, err := AdoptNativeAutomationUnknownReference(owned); if err != nil { t.Fatal(err) }
		if object.references!=3 { t.Fatalf("references=%d, want 3",object.references) }; if err:=clone.Close();err!=nil{t.Fatal(err)};if err:=reference.Close();err!=nil{t.Fatal(err)}
		runtime.KeepAlive(reference);runtime.KeepAlive(clone);runtime.KeepAlive(object)
	})
	t.Run("IDispatch", func(t *testing.T) {
		object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
		pointer := uintptr(unsafe.Pointer(object)); defer nativeAutomationDispatchFixtureStates.Delete(pointer)
		reference, err := NewNativeAutomationDispatchReference(pointer); if err != nil { t.Fatal(err) }
		original := nativeCOMAddRefCall; defer func(){ nativeCOMAddRefCall = original }()
		nativeCOMAddRefCall = func(function, receiver uintptr) uintptr { if err:=reference.Close();!errors.Is(err,ErrNativeAutomationReferenceCloseInProgress){t.Errorf("reentrant Close = %v",err)}; return original(function,receiver) }
		owned, err := reference.AddRefPointer(); if err != nil { t.Fatal(err) }; nativeCOMAddRefCall=original
		clone, err := AdoptNativeAutomationDispatchReference(owned); if err != nil { t.Fatal(err) }
		if object.references!=3 { t.Fatalf("references=%d, want 3",object.references) }; if err:=clone.Close();err!=nil{t.Fatal(err)};if err:=reference.Close();err!=nil{t.Fatal(err)}
		runtime.KeepAlive(reference);runtime.KeepAlive(clone);runtime.KeepAlive(object)
	})
	t.Run("generic interface", func(t *testing.T) {
		object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
		pointer := uintptr(unsafe.Pointer(object)); defer nativeAutomationDispatchFixtureStates.Delete(pointer)
		dispatch, err := NewNativeAutomationDispatchReference(pointer); if err != nil { t.Fatal(err) }
		reference, err := dispatch.QueryInterface(NativeAutomationInterfaceID{Data1:0x12345678,Data2:0x9abc,Data3:0xdef0,Data4:[8]byte{1,2,3,4,5,6,7,8}}); if err != nil { t.Fatal(err) }
		original := nativeCOMAddRefCall; defer func(){ nativeCOMAddRefCall = original }()
		nativeCOMAddRefCall = func(function, receiver uintptr) uintptr { if err:=reference.Close();!errors.Is(err,ErrNativeAutomationReferenceCloseInProgress){t.Errorf("reentrant Close = %v",err)}; return original(function,receiver) }
		owned, err := reference.AddRefPointer(); if err != nil { t.Fatal(err) }; nativeCOMAddRefCall=original
		clone, err := AdoptNativeAutomationUnknownReference(owned); if err != nil { t.Fatal(err) }
		if object.references!=4 { t.Fatalf("references=%d, want 4",object.references) }; if err:=clone.Close();err!=nil{t.Fatal(err)};if err:=reference.Close();err!=nil{t.Fatal(err)};if err:=dispatch.Close();err!=nil{t.Fatal(err)}
		runtime.KeepAlive(reference);runtime.KeepAlive(clone);runtime.KeepAlive(dispatch);runtime.KeepAlive(object)
	})
}
func TestNativeAutomationReferenceCloseAllowsReentrantClose(t *testing.T) {
	t.Run("IUnknown", func(t *testing.T) {
		object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
		pointer := uintptr(unsafe.Pointer(object))
		defer nativeAutomationDispatchFixtureStates.Delete(pointer)
		object.references++
		reference, err := AdoptNativeAutomationUnknownReference(pointer)
		if err != nil { t.Fatal(err) }
		original := nativeCOMReleaseCall
		defer func() { nativeCOMReleaseCall = original }()
		calls := 0
		nativeCOMReleaseCall = func(function, receiver uintptr) {
			calls++
			if err := reference.Close(); !errors.Is(err, ErrNativeAutomationReferenceCloseInProgress) { t.Errorf("reentrant Close error = %v, want ErrNativeAutomationReferenceCloseInProgress", err) }
			original(function, receiver)
		}
		if err := reference.Close(); err != nil { t.Fatalf("outer Close: %v", err) }
		nativeCOMReleaseCall = original
		if calls != 1 || reference.Pointer() != 0 || object.references != 1 {
			t.Fatalf("calls=%d pointer=%#x refs=%d, want 1/0/1", calls, reference.Pointer(), object.references)
		}
		runtime.KeepAlive(reference)
		runtime.KeepAlive(object)
	})

	t.Run("IDispatch", func(t *testing.T) {
		object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
		pointer := uintptr(unsafe.Pointer(object))
		defer nativeAutomationDispatchFixtureStates.Delete(pointer)
		object.references++
		reference, err := AdoptNativeAutomationDispatchReference(pointer)
		if err != nil { t.Fatal(err) }
		// An in-flight Invoke pins the pointer. Close must report a retryable
		// state rather than releasing the interface underneath the call.
		reference.mu.Lock()
		reference.activeCalls++
		reference.mu.Unlock()
		if err := reference.Close(); !errors.Is(err, ErrNativeAutomationReferenceCloseInProgress) {
			t.Fatalf("Close during active Invoke = %v, want in-progress error", err)
		}
		if reference.Pointer() != pointer || object.references != 2 {
			t.Fatalf("Close released an in-flight interface: pointer=%#x refs=%d", reference.Pointer(), object.references)
		}
		reference.mu.Lock()
		reference.activeCalls--
		reference.mu.Unlock()
		original := nativeCOMReleaseCall
		defer func() { nativeCOMReleaseCall = original }()
		calls := 0
		nativeCOMReleaseCall = func(function, receiver uintptr) {
			calls++
			if err := reference.Close(); !errors.Is(err, ErrNativeAutomationReferenceCloseInProgress) { t.Errorf("reentrant Close error = %v, want ErrNativeAutomationReferenceCloseInProgress", err) }
			original(function, receiver)
		}
		if err := reference.Close(); err != nil { t.Fatalf("outer Close: %v", err) }
		nativeCOMReleaseCall = original
		if calls != 1 || reference.Pointer() != 0 || object.references != 1 {
			t.Fatalf("calls=%d pointer=%#x refs=%d, want 1/0/1", calls, reference.Pointer(), object.references)
		}
		runtime.KeepAlive(reference)
		runtime.KeepAlive(object)
	})

	t.Run("generic interface", func(t *testing.T) {
		object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
		pointer := uintptr(unsafe.Pointer(object))
		defer nativeAutomationDispatchFixtureStates.Delete(pointer)
		dispatch, err := NewNativeAutomationDispatchReference(pointer)
		if err != nil { t.Fatal(err) }
		generic, err := dispatch.QueryInterface(NativeAutomationInterfaceID{Data1: 0x12345678, Data2: 0x9abc, Data3: 0xdef0, Data4: [8]byte{1, 2, 3, 4, 5, 6, 7, 8}})
		if err != nil { t.Fatal(err) }
		original := nativeCOMReleaseCall
		defer func() { nativeCOMReleaseCall = original }()
		calls := 0
		nativeCOMReleaseCall = func(function, receiver uintptr) {
			calls++
			if err := generic.Close(); !errors.Is(err, ErrNativeAutomationReferenceCloseInProgress) { t.Errorf("reentrant Close error = %v, want ErrNativeAutomationReferenceCloseInProgress", err) }
			original(function, receiver)
		}
		if err := generic.Close(); err != nil { t.Fatalf("outer Close: %v", err) }
		nativeCOMReleaseCall = original
		if calls != 1 || generic.Pointer() != 0 || object.references != 2 {
			t.Fatalf("calls=%d generic pointer=%#x refs=%d, want 1/0/2", calls, generic.Pointer(), object.references)
		}
		if err := dispatch.Close(); err != nil { t.Fatal(err) }
		runtime.KeepAlive(generic)
		runtime.KeepAlive(dispatch)
		runtime.KeepAlive(object)
	})
}
func TestNativeAutomationDispatchScopeRetainsCloseDuringActiveInvoke(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	object.references++
	reference, err := AdoptNativeAutomationDispatchReference(pointer)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	if err := reference.Register(&scope); err != nil { t.Fatal(err) }
	reference.mu.Lock()
	reference.activeCalls++
	reference.mu.Unlock()
	if err := scope.Close(); !errors.Is(err, ErrNativeAutomationReferenceCloseInProgress) {
		t.Fatalf("scope Close during active Invoke = %v, want in-progress error", err)
	}
	if reference.Pointer() != pointer || object.references != 2 {
		t.Fatalf("unexpected reference state during active Invoke: pointer=%#x refs=%d", reference.Pointer(), object.references)
	}
	reference.mu.Lock()
	reference.activeCalls--
	reference.mu.Unlock()
	if err := scope.Close(); err != nil { t.Fatalf("scope Close retry: %v", err) }
	if reference.Pointer() != 0 || object.references != 1 {
		t.Fatalf("after scope retry: pointer=%#x refs=%d, want 0/1", reference.Pointer(), object.references)
	}
	runtime.KeepAlive(reference)
	runtime.KeepAlive(object)
}
func TestNativeAutomationUnknownReferenceConcurrentCloseReleasesOnce(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	object.references++
	reference, err := AdoptNativeAutomationUnknownReference(pointer)
	if err != nil { t.Fatal(err) }
	const workers = 32
	start := make(chan struct{})
	var group sync.WaitGroup
	errorsFound := make(chan error, workers)
	for i := 0; i < workers; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			_ = reference.Pointer()
			if err := reference.Close(); err != nil { errorsFound <- err }
		}()
	}
	close(start)
	group.Wait()
	close(errorsFound)
	for err := range errorsFound {
		if !errors.Is(err, ErrNativeAutomationReferenceCloseInProgress) {
			t.Errorf("concurrent Close: %v", err)
		}
	}
	// A concurrent caller may observe an in-flight Release. Retry after all
	// workers have returned so the cleanup owner can observe its final result.
	if err := reference.Close(); err != nil { t.Fatalf("Close after concurrent attempts: %v", err) }
	if reference.Pointer() != 0 { t.Fatalf("pointer after concurrent Close=%#x, want 0", reference.Pointer()) }
	if object.references != 1 { t.Fatalf("fixture references after concurrent Close=%d, want 1", object.references) }
	runtime.KeepAlive(reference)
	runtime.KeepAlive(object)
}

func TestNativeAutomationUnknownReferenceRegisterTransfersCleanupToScope(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	object.references++
	reference, err := AdoptNativeAutomationUnknownReference(pointer)
	if err != nil { t.Fatal(err) }
	var scope AutomationResourceScope
	if err := reference.Register(&scope); err != nil { t.Fatalf("Register: %v", err) }
	if object.references != 2 { t.Fatalf("references before scope Close=%d, want 2", object.references) }
	if err := scope.Close(); err != nil { t.Fatalf("scope Close: %v", err) }
	if reference.Pointer() != 0 || object.references != 1 {
		t.Fatalf("after scope Close: pointer=%#x refs=%d, want pointer 0 refs 1", reference.Pointer(), object.references)
	}
	if err := reference.Close(); err != nil { t.Fatalf("repeated Close: %v", err) }
	runtime.KeepAlive(reference)
	runtime.KeepAlive(object)
}


func TestNativeAutomationUnknownReferenceAddRefPointerHasIndependentLifetime(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	object.references++
	reference, err := AdoptNativeAutomationUnknownReference(pointer)
	if err != nil { t.Fatal(err) }
	duplicate, err := reference.AddRefPointer()
	if err != nil { t.Fatalf("AddRefPointer: %v", err) }
	if duplicate != pointer || object.references != 3 {
		t.Fatalf("duplicate=%#x refs=%d, want pointer %#x refs=3", duplicate, object.references, pointer)
	}
	if err := reference.Close(); err != nil { t.Fatalf("close wrapper: %v", err) }
	if object.references != 2 { t.Fatalf("references after wrapper Close=%d, want 2", object.references) }
	if err := releaseNativeAutomationInterface(duplicate); err != nil { t.Fatalf("release duplicated reference: %v", err) }
	if object.references != 1 { t.Fatalf("final references=%d, want 1", object.references) }
	runtime.KeepAlive(reference)
	runtime.KeepAlive(object)
}


func TestNativeAutomationDispatchCloseWaitsForInFlightInvoke(t *testing.T) {
	state := &nativeAutomationDispatchFixtureState{
		expectedArguments: []AutomationVARTYPE{},
		invokeEntered: make(chan struct{}),
		allowInvokeReturn: make(chan struct{}),
	}
	// Do not strand the fixture's native Invoke goroutine if an assertion
	// fails before the normal release point below.
	defer func() {
		select {
		case <-state.allowInvokeReturn:
		default:
			close(state.allowInvokeReturn)
		}
	}()
	object := newNativeAutomationDispatchFixture(state)
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	dispatch, err := NewNativeAutomationDispatchReference(pointer)
	if err != nil { t.Fatal(err) }

	invokeDone := make(chan error, 1)
	go func() {
		var scope AutomationResourceScope
		_, invokeErr := dispatch.Invoke(AutomationInvokeCall{
			DISPID: 77, Flags: AutomationDispatchMethod,
			Parameters: AutomationDispatchParameters{Arguments: []DispatchArgument{}},
		}, &scope)
		if closeErr := scope.Close(); invokeErr == nil { invokeErr = closeErr }
		invokeDone <- invokeErr
	}()

	<-state.invokeEntered
	closeStarted := make(chan struct{})
	closeDone := make(chan error, 1)
	go func() {
		close(closeStarted)
		closeDone <- dispatch.Close()
	}()
	<-closeStarted

	select {
	case err := <-closeDone:
		t.Fatalf("Close returned while Invoke was blocked: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	if object.references != 2 {
		t.Fatalf("references while Invoke is blocked=%d, want 2", object.references)
	}

	close(state.allowInvokeReturn)
	if err := <-invokeDone; err != nil { t.Fatalf("Invoke: %v", err) }
	if err := <-closeDone; err != nil { t.Fatalf("Close after Invoke: %v", err) }
	if dispatch.Pointer() != 0 { t.Fatalf("Pointer after Close=%#x, want 0", dispatch.Pointer()) }
	if object.references != 1 { t.Fatalf("final fixture references=%d, want 1", object.references) }
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}


func TestNativeAutomationDispatchQueryInterfaceReturnsTypedOwnedReferences(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	dispatch, err := NewNativeAutomationDispatchReference(pointer)
	if err != nil { t.Fatal(err) }
	if object.references != 2 { t.Fatalf("initial references=%d, want 2", object.references) }

	unknown, err := dispatch.QueryInterfaceUnknown()
	if err != nil { t.Fatalf("QueryInterfaceUnknown: %v", err) }
	if unknown.Pointer() != pointer || object.references != 3 {
		t.Fatalf("IUnknown pointer=%#x refs=%d, want pointer %#x refs=3", unknown.Pointer(), object.references, pointer)
	}
	unknownAgain, err := unknown.QueryInterfaceUnknown()
	if err != nil { t.Fatalf("IUnknown.QueryInterfaceUnknown: %v", err) }
	if unknownAgain.Pointer() != pointer || object.references != 4 {
		t.Fatalf("IUnknown pointer=%#x refs=%d, want pointer %#x refs=4", unknownAgain.Pointer(), object.references, pointer)
	}
	dispatchAgain, err := unknown.QueryInterfaceDispatch()
	if err != nil { t.Fatalf("IUnknown.QueryInterfaceDispatch: %v", err) }
	if dispatchAgain.Pointer() != pointer || object.references != 5 {
		t.Fatalf("IDispatch pointer=%#x refs=%d, want pointer %#x refs=5", dispatchAgain.Pointer(), object.references, pointer)
	}
	dispatchThird, err := dispatch.QueryInterfaceDispatch()
	if err != nil { t.Fatalf("IDispatch.QueryInterfaceDispatch: %v", err) }
	if dispatchThird.Pointer() != pointer || object.references != 6 {
		t.Fatalf("IDispatch pointer=%#x refs=%d, want pointer %#x refs=6", dispatchThird.Pointer(), object.references, pointer)
	}

	for _, closeReference := range []func() error{dispatch.Close, unknown.Close, unknownAgain.Close, dispatchAgain.Close, dispatchThird.Close} {
		if err := closeReference(); err != nil { t.Fatal(err) }
	}
	if object.references != 1 { t.Fatalf("final references=%d, want 1", object.references) }
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(unknown)
	runtime.KeepAlive(unknownAgain)
	runtime.KeepAlive(dispatchAgain)
	runtime.KeepAlive(dispatchThird)
	runtime.KeepAlive(object)
}

func TestNativeAutomationUnknownQueryInterfaceRejectsUnsupportedIID(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	unknown, err := NewNativeAutomationUnknownReference(pointer)
	if err != nil { t.Fatal(err) }
	original := nativeCOMQueryInterfaceCall
	defer func() { nativeCOMQueryInterfaceCall = original }()
	nativeCOMQueryInterfaceCall = func(function, receiver, iid, result uintptr) uintptr {
		if result != 0 { *(*uintptr)(unsafe.Pointer(result)) = 0 }
		return uintptr(uint32(nativeFixtureENoInterface))
	}
	if _, err := unknown.QueryInterfaceDispatch(); err == nil || !strings.Contains(err.Error(), "QueryInterface failed") {
		t.Fatalf("QueryInterfaceDispatch error=%v, want E_NOINTERFACE", err)
	}
	if unknown.Pointer() != pointer || object.references != 2 {
		t.Fatalf("source after failed QI: pointer=%#x refs=%d, want pointer %#x refs=2", unknown.Pointer(), object.references, pointer)
	}
	if err := unknown.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("final references=%d, want 1", object.references) }
	runtime.KeepAlive(unknown)
	runtime.KeepAlive(object)
}


func TestNativeAutomationQueryInterfaceFailureReleasesUnexpectedOutput(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	unknown, err := NewNativeAutomationUnknownReference(pointer)
	if err != nil { t.Fatal(err) }
	if object.references != 2 { t.Fatalf("initial references=%d, want 2", object.references) }

	original := nativeCOMQueryInterfaceCall
	defer func() { nativeCOMQueryInterfaceCall = original }()
	nativeCOMQueryInterfaceCall = func(function, receiver, iid, result uintptr) uintptr {
		object.references++ // Simulate a broken server returning an owned pointer on failure.
		*(*uintptr)(unsafe.Pointer(result)) = pointer
		return uintptr(uint32(nativeFixtureENoInterface))
	}
	if _, err := unknown.QueryInterfaceDispatch(); err == nil || !strings.Contains(err.Error(), "QueryInterface failed") {
		t.Fatalf("QueryInterfaceDispatch error=%v, want E_NOINTERFACE", err)
	}
	if unknown.Pointer() != pointer || object.references != 2 {
		t.Fatalf("after failed QI cleanup: pointer=%#x refs=%d, want pointer %#x refs=2", unknown.Pointer(), object.references, pointer)
	}
	if err := unknown.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("final references=%d, want 1", object.references) }
	runtime.KeepAlive(unknown)
	runtime.KeepAlive(object)
}


func TestNativeAutomationReferenceCompensationRetainsFailedRelease(t *testing.T) {
	state := &nativeAutomationDispatchFixtureState{}
	object := newNativeAutomationDispatchFixture(state)
	object.references = 2
	object.ownedVTable = [...]uintptr{nativeAutomationDispatchFixtureVTable[0], nativeAutomationDispatchFixtureVTable[1], 0}
	object.vtable = uintptr(unsafe.Pointer(&object.ownedVTable[0]))
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	cause := errors.New("synthetic wrapper adoption failure")
	cleanupErr := cleanupNativeAutomationReferenceAfterFailure(pointer, cause)
	if cleanupErr == nil || !errors.Is(cleanupErr, cause) {
		t.Fatalf("compensation error = %v, want cause and failed Release", cleanupErr)
	}
	var retained *NativeAutomationReferenceCleanupError
	if !errors.As(cleanupErr, &retained) { t.Fatalf("error type = %T, want *NativeAutomationReferenceCleanupError", cleanupErr) }
	if object.references != 2 { t.Fatalf("references after failed compensation = %d, want 2", object.references) }
	if err := retained.RetryCleanup(); err == nil { t.Fatal("RetryCleanup succeeded with NULL Release entry") }

	*(*uintptr)(unsafe.Pointer(object.vtable + 2*unsafe.Sizeof(uintptr(0)))) = nativeAutomationDispatchFixtureVTable[2]
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()
	nativeCOMReleaseCall = func(function, receiver uintptr) {
		if function != nativeAutomationDispatchFixtureVTable[2] {
			t.Errorf("Release function = %#x, want fixture callback %#x", function, nativeAutomationDispatchFixtureVTable[2])
			return
		}
		nativeFixtureRelease(receiver)
	}
	if err := retained.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup after restoring Release: %v", err) }
	if object.references != 1 { t.Fatalf("references after compensation retry = %d, want 1", object.references) }
	if err := retained.RetryCleanup(); err != nil { t.Fatalf("idempotent RetryCleanup: %v", err) }
	if object.references != 1 { t.Fatal("compensation Release was repeated") }
	runtime.KeepAlive(retained)
	runtime.KeepAlive(object)
}
func TestNativeAutomationQueryInterfaceRetainsUnexpectedOutputWhenReleaseFails(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	unknown, err := NewNativeAutomationUnknownReference(pointer)
	if err != nil { t.Fatal(err) }

	// Register the fixture object so the Go runtime must keep its backing
	// storage on the heap while native cleanup retains only uintptr handles.
	unexpected := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	unexpected.references = 2
	unexpected.ownedVTable = [...]uintptr{nativeAutomationDispatchFixtureVTable[0], nativeAutomationDispatchFixtureVTable[1], 0}
	unexpected.vtable = uintptr(unsafe.Pointer(&unexpected.ownedVTable[0]))
	unexpectedPointer := uintptr(unsafe.Pointer(unexpected))
	defer nativeAutomationDispatchFixtureStates.Delete(unexpectedPointer)
	originalQuery := nativeCOMQueryInterfaceCall
	defer func() { nativeCOMQueryInterfaceCall = originalQuery }()
	nativeCOMQueryInterfaceCall = func(function, receiver, iid, result uintptr) uintptr {
		*(*uintptr)(unsafe.Pointer(result)) = unexpectedPointer
		return uintptr(uint32(nativeFixtureENoInterface))
	}

	_, queryErr := unknown.QueryInterfaceDispatch()
	if queryErr == nil || !strings.Contains(queryErr.Error(), "QueryInterface failed") {
		t.Fatalf("QueryInterfaceDispatch error=%v, want E_NOINTERFACE with pending cleanup", queryErr)
	}
	var cleanupErr *NativeAutomationQueryInterfaceError
	if !errors.As(queryErr, &cleanupErr) { t.Fatalf("error type = %T, want *NativeAutomationQueryInterfaceError", queryErr) }
	if unexpected.references != 2 { t.Fatalf("unexpected pointer refs after failed Release = %d, want 2", unexpected.references) }
	if err := cleanupErr.RetryCleanup(); err == nil { t.Fatal("RetryCleanup succeeded while Release vtable entry was NULL") }

	unexpected.ownedVTable[2] = nativeAutomationDispatchFixtureVTable[2]
	if got := unexpected.ownedVTable[2]; got == 0 {
		t.Fatal("Release vtable slot remained NULL after restoring fixture callback")
	}
	runtime.KeepAlive(unexpected)
	originalRelease := nativeCOMReleaseCall
	defer func() { nativeCOMReleaseCall = originalRelease }()
	nativeCOMReleaseCall = func(function, receiver uintptr) {
		if function != nativeAutomationDispatchFixtureVTable[2] {
			t.Errorf("Release function = %#x, want fixture callback %#x", function, nativeAutomationDispatchFixtureVTable[2])
			return
		}
		nativeFixtureRelease(receiver)
	}
	if err := cleanupErr.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup after restoring Release: %v", err) }
	if unexpected.references != 1 { t.Fatalf("unexpected pointer refs after successful retry = %d, want 1", unexpected.references) }
	if err := cleanupErr.RetryCleanup(); err != nil { t.Fatalf("idempotent RetryCleanup: %v", err) }
	if unexpected.references != 1 { t.Fatal("successful unexpected-pointer Release was repeated") }

	if err := unknown.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("source references = %d, want 1", object.references) }
	runtime.KeepAlive(cleanupErr)
	runtime.KeepAlive(unexpected)
	runtime.KeepAlive(unknown)
	runtime.KeepAlive(object)
}

func TestNativeAutomationUnknownOnlyInterfaceRejectsQueryInterfaceDispatch(t *testing.T) {
	object := newNativeAutomationUnknownFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	unknown, err := NewNativeAutomationUnknownReference(pointer)
	if err != nil { t.Fatal(err) }
	if object.references != 2 { t.Fatalf("initial references=%d, want 2", object.references) }

	if _, err := unknown.QueryInterfaceDispatch(); err == nil || !strings.Contains(err.Error(), "QueryInterface failed") {
		t.Fatalf("QueryInterfaceDispatch error=%v, want E_NOINTERFACE", err)
	}
	if unknown.Pointer() != pointer || object.references != 2 {
		t.Fatalf("after unsupported QI: pointer=%#x refs=%d, want pointer %#x refs=2", unknown.Pointer(), object.references, pointer)
	}
	unknownAgain, err := unknown.QueryInterfaceUnknown()
	if err != nil { t.Fatalf("QueryInterfaceUnknown: %v", err) }
	if unknownAgain.Pointer() != pointer || object.references != 3 {
		t.Fatalf("IUnknown QI pointer=%#x refs=%d, want pointer %#x refs=3", unknownAgain.Pointer(), object.references, pointer)
	}
	if err := unknownAgain.Close(); err != nil { t.Fatal(err) }
	if err := unknown.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("final references=%d, want 1", object.references) }
	runtime.KeepAlive(unknownAgain)
	runtime.KeepAlive(unknown)
	runtime.KeepAlive(object)
}

func TestNativeAutomationQueryInterfaceRejectsSuccessWithNullOutput(t *testing.T) {
	object := newNativeAutomationUnknownFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	unknown, err := NewNativeAutomationUnknownReference(pointer)
	if err != nil { t.Fatal(err) }
	original := nativeCOMQueryInterfaceCall
	defer func() { nativeCOMQueryInterfaceCall = original }()
	nativeCOMQueryInterfaceCall = func(function, receiver, iid, result uintptr) uintptr {
		*(*uintptr)(unsafe.Pointer(result)) = 0
		return nativeFixtureSOK
	}
	if _, err := unknown.QueryInterfaceUnknown(); err == nil || !strings.Contains(err.Error(), "succeeded with NULL interface") {
		t.Fatalf("QueryInterfaceUnknown error=%v, want successful NULL output error", err)
	}
	if unknown.Pointer() != pointer || object.references != 2 {
		t.Fatalf("source after malformed QI: pointer=%#x refs=%d, want pointer %#x refs=2", unknown.Pointer(), object.references, pointer)
	}
	if err := unknown.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("final references=%d, want 1", object.references) }
	runtime.KeepAlive(unknown)
	runtime.KeepAlive(object)
}


func TestNativeAutomationGenericInterfaceReferenceOwnsCustomIID(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	dispatch, err := NewNativeAutomationDispatchReference(pointer)
	if err != nil { t.Fatal(err) }
	customIID := NativeAutomationInterfaceID{
		Data1: 0x12345678, Data2: 0x9abc, Data3: 0xdef0,
		Data4: [8]byte{1, 2, 3, 4, 5, 6, 7, 8},
	}
	generic, err := dispatch.QueryInterface(customIID)
	if err != nil { t.Fatalf("QueryInterface(custom IID): %v", err) }
	if generic.Pointer() != pointer || generic.IID() != customIID || object.references != 3 {
		t.Fatalf("generic reference pointer=%#x IID=%#v refs=%d", generic.Pointer(), generic.IID(), object.references)
	}
	independent, err := generic.AddRefPointer()
	if err != nil { t.Fatalf("AddRefPointer: %v", err) }
	if independent != pointer || object.references != 4 {
		t.Fatalf("AddRefPointer=%#x refs=%d, want pointer %#x refs=4", independent, object.references, pointer)
	}

	var scope AutomationResourceScope
	if err := generic.Register(&scope); err != nil { t.Fatalf("Register: %v", err) }
	if err := scope.Close(); err != nil { t.Fatalf("scope Close: %v", err) }
	if generic.Pointer() != 0 || object.references != 3 {
		t.Fatalf("after scope close: pointer=%#x refs=%d, want pointer 0 refs=3", generic.Pointer(), object.references)
	}
	if err := generic.Close(); err != nil { t.Fatalf("idempotent Close: %v", err) }
	if err := releaseNativeAutomationInterface(independent); err != nil { t.Fatalf("release independent pointer: %v", err) }
	if object.references != 2 { t.Fatalf("references after independent release=%d, want 2", object.references) }
	if err := dispatch.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("final references=%d, want 1", object.references) }
	runtime.KeepAlive(generic)
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}


type nativeFixtureCountingByRefReference struct {
	value Variant
	writes int
}

func (reference *nativeFixtureCountingByRefReference) Read() (Variant, error) {
	return reference.value.Clone(), nil
}

func (reference *nativeFixtureCountingByRefReference) Write(value Variant) error {
	reference.writes++
	reference.value = value.Clone()
	return nil
}

func (reference *nativeFixtureCountingByRefReference) DispatchReferenceIdentity() any {
	return reference
}

func TestNativeIDispatchInvokeFixtureDoesNotPublishPureInByRefMutation(t *testing.T) {
	state := &nativeAutomationDispatchFixtureState{
		replacement: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(909)},
		invokeResult: nativeFixtureSOK,
	}
	object := newNativeAutomationDispatchFixture(state)
	objectPointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(objectPointer)
	dispatch, err := NewNativeAutomationDispatchReference(objectPointer)
	if err != nil { t.Fatal(err) }
	callerReference := &nativeFixtureCountingByRefReference{value: Long(41)}
	call := AutomationInvokeCall{
		DISPID: 77, Flags: 1,
		Parameters: AutomationDispatchParameters{Arguments: []DispatchArgument{{
			Name: "input", Value: Long(41), ByReference: true, Reference: callerReference,
			Direction: "in", AutomationType: AutomationVTVariant,
		}}},
	}
	var scope AutomationResourceScope
	if _, err := dispatch.Invoke(call, &scope); err != nil {
		t.Fatalf("Invoke pure [in] argument: %v", err)
	}
	if !state.invoked || state.err != nil { t.Fatalf("fixture state: invoked=%v err=%v", state.invoked, state.err) }
	if callerReference.writes != 0 {
		t.Fatalf("pure [in] caller write count = %d, want 0", callerReference.writes)
	}
	if got, err := callerReference.value.Int64(); err != nil || got != 41 {
		t.Fatalf("pure [in] caller value = %d, err=%v; want unchanged 41", got, err)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if err := dispatch.Close(); err != nil { t.Fatal(err) }
	if object.references != 1 { t.Fatalf("fixture references = %d, want 1", object.references) }
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}

// A generic interface reference must remain queryable: its static wrapper
// carries no Invoke capability, but QueryInterface can recover known views.
func TestNativeAutomationGenericInterfaceReferenceCanQueryTypedViews(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	dispatch, err := NewNativeAutomationDispatchReference(pointer)
	if err != nil { t.Fatal(err) }
	customIID := NativeAutomationInterfaceID{
		Data1: 0x12345678, Data2: 0x9abc, Data3: 0xdef0,
		Data4: [8]byte{1, 2, 3, 4, 5, 6, 7, 8},
	}
	generic, err := dispatch.QueryInterface(customIID)
	if err != nil { t.Fatalf("QueryInterface(custom IID): %v", err) }
	if got := object.references; got != 3 { t.Fatalf("references after generic query = %d, want 3", got) }

	typedDispatch, err := generic.QueryInterfaceDispatch()
	if err != nil { t.Fatalf("QueryInterfaceDispatch: %v", err) }
	if typedDispatch.Pointer() != pointer { t.Fatalf("dispatch pointer = %#x, want %#x", typedDispatch.Pointer(), pointer) }
	typedUnknown, err := generic.QueryInterfaceUnknown()
	if err != nil { t.Fatalf("QueryInterfaceUnknown: %v", err) }
	if typedUnknown.Pointer() != pointer { t.Fatalf("unknown pointer = %#x, want %#x", typedUnknown.Pointer(), pointer) }
	if got := object.references; got != 5 { t.Fatalf("references after typed queries = %d, want 5", got) }

	if err := typedDispatch.Close(); err != nil { t.Fatalf("close typed dispatch: %v", err) }
	if err := typedUnknown.Close(); err != nil { t.Fatalf("close typed unknown: %v", err) }
	if got := object.references; got != 3 { t.Fatalf("references after typed closes = %d, want 3", got) }

	if err := generic.Close(); err != nil { t.Fatalf("close generic: %v", err) }
	if err := dispatch.Close(); err != nil { t.Fatalf("close source dispatch: %v", err) }
	if got := object.references; got != 1 { t.Fatalf("final references = %d, want 1", got) }
	runtime.KeepAlive(generic)
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(typedDispatch)
	runtime.KeepAlive(typedUnknown)
	runtime.KeepAlive(object)
}

// QueryInterface on a closed generic wrapper must fail without invoking COM.
func TestNativeAutomationGenericInterfaceReferenceQueryAfterCloseFails(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	dispatch, err := NewNativeAutomationDispatchReference(pointer)
	if err != nil { t.Fatal(err) }
	customIID := NativeAutomationInterfaceID{
		Data1: 0x12345678, Data2: 0x9abc, Data3: 0xdef0,
		Data4: [8]byte{1, 2, 3, 4, 5, 6, 7, 8},
	}
	generic, err := dispatch.QueryInterface(customIID)
	if err != nil { t.Fatalf("QueryInterface: %v", err) }
	if err := generic.Close(); err != nil { t.Fatalf("generic Close: %v", err) }
	before := object.references
	if _, err := generic.QueryInterface(customIID); err == nil {
		t.Fatal("QueryInterface on closed generic reference succeeded")
	}
	if got := object.references; got != before { t.Fatalf("references changed after closed query: got %d, want %d", got, before) }
	if err := dispatch.Close(); err != nil { t.Fatal(err) }
	runtime.KeepAlive(generic)
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}

// Concurrent QueryInterface and Close must serialize on the wrapper. Each
// successful query owns one independent reference and must be released once.
func TestNativeAutomationGenericInterfaceReferenceConcurrentQueryAndClose(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	dispatch, err := NewNativeAutomationDispatchReference(pointer)
	if err != nil { t.Fatal(err) }
	customIID := NativeAutomationInterfaceID{
		Data1: 0x12345678, Data2: 0x9abc, Data3: 0xdef0,
		Data4: [8]byte{1, 2, 3, 4, 5, 6, 7, 8},
	}
	generic, err := dispatch.QueryInterface(customIID)
	if err != nil { t.Fatalf("initial QueryInterface: %v", err) }

	const workers = 32
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			queried, queryErr := generic.QueryInterface(customIID)
			if queryErr != nil {
				// Close may win the race; the only acceptable failure is the
				// wrapper's closed-state rejection.
				if !strings.Contains(queryErr.Error(), "closed") {
					errs <- queryErr
				}
				return
			}
			if closeErr := queried.Close(); closeErr != nil { errs <- closeErr }
		}()
	}
	close(start)
	closeErr := generic.Close()
	wg.Wait()
	if errors.Is(closeErr, ErrNativeAutomationReferenceCloseInProgress) {
		// An admitted QueryInterface pins the source wrapper. Close is
		// intentionally retryable rather than waiting inside a reentrant
		// callback; once all workers have drained, the owner retries it.
		closeErr = generic.Close()
	}
	if closeErr != nil { t.Fatalf("concurrent Close/retry: %v", closeErr) }
	close(errs)
	for err := range errs { t.Errorf("concurrent query/release: %v", err) }
	if got := atomic.LoadUint32(&object.references); got != 2 {
		t.Fatalf("references after generic close and concurrent queries = %d, want source+fixture = 2", got)
	}
	if err := dispatch.Close(); err != nil { t.Fatalf("source Close: %v", err) }
	if got := atomic.LoadUint32(&object.references); got != 1 {
		t.Fatalf("final references = %d, want fixture baseline 1", got)
	}
	runtime.KeepAlive(generic)
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}

// Multiple simultaneous Close calls must release the generic wrapper's one
// owned COM reference exactly once.
func TestNativeAutomationGenericInterfaceReferenceConcurrentCloseIsIdempotent(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)
	dispatch, err := NewNativeAutomationDispatchReference(pointer)
	if err != nil { t.Fatal(err) }
	customIID := NativeAutomationInterfaceID{
		Data1: 0x12345678, Data2: 0x9abc, Data3: 0xdef0,
		Data4: [8]byte{1, 2, 3, 4, 5, 6, 7, 8},
	}
	generic, err := dispatch.QueryInterface(customIID)
	if err != nil { t.Fatalf("QueryInterface: %v", err) }

	const workers = 32
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for {
				err := generic.Close()
				if err == nil { return }
				if !errors.Is(err, ErrNativeAutomationReferenceCloseInProgress) {
					errs <- err
					return
				}
				runtime.Gosched()
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs { t.Errorf("concurrent Close: %v", err) }
	if got := atomic.LoadUint32(&object.references); got != 2 {
		t.Fatalf("references after concurrent Close = %d, want 2", got)
	}
	if err := dispatch.Close(); err != nil { t.Fatalf("source Close: %v", err) }
	if got := atomic.LoadUint32(&object.references); got != 1 {
		t.Fatalf("final references = %d, want fixture baseline 1", got)
	}
	runtime.KeepAlive(generic)
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}

// Custom-IID wrappers cross the portable Variant boundary as VT_UNKNOWN.
// The generic wrapper is retained as the object identity; it is never silently
// promoted to IDispatch merely because the source fixture also supports it.
func TestNativeAutomationGenericInterfaceVariantRoundTripPreservesUnknownType(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)

	source, err := NewNativeAutomationDispatchReference(pointer)
	if err != nil {
		t.Fatal(err)
	}
	customIID := NativeAutomationInterfaceID{
		Data1: 0x12345678, Data2: 0x9abc, Data3: 0xdef0,
		Data4: [8]byte{1, 2, 3, 4, 5, 6, 7, 8},
	}
	generic, err := source.QueryInterface(customIID)
	if err != nil {
		t.Fatalf("QueryInterface(custom IID): %v", err)
	}

	value, err := VariantToAutomationValue(ObjectValue(generic))
	if err != nil {
		t.Fatalf("VariantToAutomationValue(custom interface): %v", err)
	}
	if value.VARTYPE != AutomationVTUnknown {
		t.Fatalf("custom interface VARTYPE = %#x, want VT_UNKNOWN", value.VARTYPE)
	}
	if got, ok := value.Value.(Object); !ok || got != generic {
		t.Fatalf("custom interface payload = %#v, want original generic wrapper", value.Value)
	}
	if err := value.Validate(); err != nil {
		t.Fatalf("validate custom interface value: %v", err)
	}

	decoded, err := AutomationValueToVariant(value)
	if err != nil {
		t.Fatalf("AutomationValueToVariant(custom interface): %v", err)
	}
	if decoded.Kind() != ObjectKind {
		t.Fatalf("decoded Kind = %v, want ObjectKind", decoded.Kind())
	}
	decodedObject, err := decoded.Object()
	if err != nil {
		t.Fatal(err)
	}
	if decodedObject != generic {
		t.Fatalf("decoded object = %#v, want original generic wrapper %#v", decodedObject, generic)
	}

	// An explicit QueryInterface for IID_IDispatch is the only path that
	// creates a dispatch-capable wrapper and therefore VT_DISPATCH.
	typedDispatch, err := generic.QueryInterfaceDispatch()
	if err != nil {
		t.Fatalf("QueryInterfaceDispatch: %v", err)
	}
	dispatchValue, err := VariantToAutomationValue(ObjectValue(typedDispatch))
	if err != nil {
		t.Fatalf("VariantToAutomationValue(IDispatch): %v", err)
	}
	if dispatchValue.VARTYPE != AutomationVTDispatch {
		t.Fatalf("typed IDispatch VARTYPE = %#x, want VT_DISPATCH", dispatchValue.VARTYPE)
	}

	if err := typedDispatch.Close(); err != nil {
		t.Fatalf("close typed dispatch: %v", err)
	}
	if err := generic.Close(); err != nil {
		t.Fatalf("close generic interface: %v", err)
	}
	if err := source.Close(); err != nil {
		t.Fatalf("close source dispatch: %v", err)
	}
	if got := atomic.LoadUint32(&object.references); got != 1 {
		t.Fatalf("final COM references = %d, want fixture baseline 1", got)
	}
	runtime.KeepAlive(decoded)
	runtime.KeepAlive(generic)
	runtime.KeepAlive(typedDispatch)
	runtime.KeepAlive(source)
	runtime.KeepAlive(object)
}

func TestNativeAutomationOwnedVariantCloneHasIndependentCOMLifetime(t *testing.T) {
	object := newNativeAutomationDispatchFixture(&nativeAutomationDispatchFixtureState{})
	pointer := uintptr(unsafe.Pointer(object))
	defer nativeAutomationDispatchFixtureStates.Delete(pointer)

	dispatch, err := NewNativeAutomationDispatchReference(pointer)
	if err != nil {
		t.Fatal(err)
	}
	generic, err := dispatch.QueryInterface(NativeAutomationInterfaceID{
		Data1: 0x12345678, Data2: 0x9abc, Data3: 0xdef0,
		Data4: [8]byte{1, 2, 3, 4, 5, 6, 7, 8},
	})
	if err != nil {
		t.Fatal(err)
	}
	value, err := VariantToAutomationValue(ObjectValue(generic))
	if err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadUint32(&object.references); got != 3 {
		t.Fatalf("references before clone = %d, want 3", got)
	}

	clone, err := CloneOwnedAutomationValue(value)
	if err != nil {
		t.Fatalf("CloneOwnedAutomationValue: %v", err)
	}
	clonedReference, ok := clone.Value.(*NativeAutomationInterfaceReference)
	if !ok {
		t.Fatalf("cloned payload type = %T, want *NativeAutomationInterfaceReference", clone.Value)
	}
	if clonedReference == generic {
		t.Fatal("owned clone reused the original COM wrapper")
	}
	if clonedReference.IID() != generic.IID() {
		t.Fatalf("cloned IID = %#v, want %#v", clonedReference.IID(), generic.IID())
	}
	if got := atomic.LoadUint32(&object.references); got != 4 {
		t.Fatalf("references after clone = %d, want 4", got)
	}

	if err := CloseOwnedAutomationValue(clone); err != nil {
		t.Fatalf("close cloned value: %v", err)
	}
	if clonedReference.Pointer() != 0 || generic.Pointer() == 0 {
		t.Fatalf("clone/original pointer state after clone close: clone=%#x original=%#x", clonedReference.Pointer(), generic.Pointer())
	}
	if got := atomic.LoadUint32(&object.references); got != 3 {
		t.Fatalf("references after clone close = %d, want 3", got)
	}

	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatalf("close original value: %v", err)
	}
	if generic.Pointer() != 0 {
		t.Fatal("closing original value did not close its wrapper")
	}
	if err := dispatch.Close(); err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadUint32(&object.references); got != 1 {
		t.Fatalf("final COM references = %d, want fixture baseline 1", got)
	}
	runtime.KeepAlive(clonedReference)
	runtime.KeepAlive(generic)
	runtime.KeepAlive(dispatch)
	runtime.KeepAlive(object)
}

