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
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"
)

// nativeEventEXCEPINFOEscape keeps test-owned EXCEPINFO storage on the heap.
// Converting a pointer to uintptr never makes the value escape, so a
// stack-allocated EXCEPINFO is relocated when the goroutine stack grows while
// a handler panics unwinds, and the sink then writes to the stale address.
var nativeEventEXCEPINFOEscape *nativeEventEXCEPINFO

func newNativeEventEXCEPINFO() *nativeEventEXCEPINFO {
	exception := new(nativeEventEXCEPINFO)
	nativeEventEXCEPINFOEscape = exception
	return exception
}

// nativeEventVARIANTEscape and its siblings serve the same purpose for ByRef
// callers: the pointer is smuggled through a VARIANTARG union as a uintptr, so
// the pointee would otherwise stay on the goroutine stack and be relocated
// mid-Invoke when the stack grows during panic unwinding.
var (
	nativeEventVARIANTEscape *nativeVARIANTARGLayout
	nativeEventInt16Escape   *int16
	nativeEventInt32Escape   *int32
	nativeEventUint16Escape  *uint16
	nativeEventUint32Escape  *uint32
	nativeEventUintptrEscape *uintptr
	nativeEventGuardedEscape *nativeEventGuardedStorage
)

// nativeEventGuardedStorage pairs an int16 payload with a sentinel neighbour so
// write-back tests can prove the sink does not overrun the caller's cell.
type nativeEventGuardedStorage struct {
	value    int16
	sentinel int16
}

func newNativeEventVARIANT() *nativeVARIANTARGLayout {
	value := new(nativeVARIANTARGLayout)
	nativeEventVARIANTEscape = value
	return value
}

func newNativeEventInt16() *int16 {
	value := new(int16)
	nativeEventInt16Escape = value
	return value
}

func newNativeEventInt32() *int32 {
	value := new(int32)
	nativeEventInt32Escape = value
	return value
}

func newNativeEventUint16() *uint16 {
	value := new(uint16)
	nativeEventUint16Escape = value
	return value
}

func newNativeEventUint32() *uint32 {
	value := new(uint32)
	nativeEventUint32Escape = value
	return value
}

func newNativeEventUintptr() *uintptr {
	value := new(uintptr)
	nativeEventUintptrEscape = value
	return value
}

func newNativeEventGuarded() *nativeEventGuardedStorage {
	value := &nativeEventGuardedStorage{sentinel: 0x1234}
	nativeEventGuardedEscape = value
	return value
}

func newNativeEventBSTRTarget() *nativeVARIANTARGLayout {
	return newNativeEventVARIANT()
}

func TestNativeAutomationEventSinkMapsNativeNamedAndPositionalSlots(t *testing.T) {
	parameters := []NativeAutomationEventParameter{
		{Name: "First", DISPID: 10},
		{Name: "NamedSecond", DISPID: 42},
		{Name: "Third", DISPID: 30},
	}
	var got []AutomationEventArgument
	sink, err := NewNativeAutomationEventSink(func(call NativeAutomationEventCall) error {
		arguments, err := call.AutomationArguments(parameters)
		if err != nil { return err }
		got = arguments
		return nil
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()

	var native [3]nativeVARIANTARGLayout
	values := []int32{200, 300, 100} // named second, positional third, positional first
	for i, value := range values {
		if err := populateNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTI4, Value: value}, &native[i]); err != nil { t.Fatal(err) }
	}
	namedIDs := []int32{42}
	params := nativeEventDISPPARAMS{
		Args: uintptr(unsafe.Pointer(&native[0])),
		NamedArgs: uintptr(unsafe.Pointer(&namedIDs[0])),
		ArgCount: 3,
		NamedArgCount: 1,
	}
	nullIID := nativeCOMGUID{}
	hr := nativeEventInvoke(sink.Pointer(), 94, uintptr(unsafe.Pointer(&nullIID)), 0, 1, uintptr(unsafe.Pointer(&params)), 0, 0, 0)
	if hr != nativeCOMSOK { t.Fatalf("Invoke HRESULT=%#x", hr) }
	if len(got) != 3 { t.Fatalf("formal argument count=%d want=3", len(got)) }
	for i, want := range []int64{100, 200, 300} {
		actual, err := got[i].Value.Int64()
		if err != nil { t.Fatal(err) }
		if actual != want { t.Fatalf("formal argument %d=%d want=%d", i, actual, want) }
	}
}

func TestNativeAutomationEventCallValidatesAndNormalizesParameterDirections(t *testing.T) {
	cases := []struct {
		name, direction string
		want string
		invalid bool
	}{
		{name: "empty", direction: "", want: "in"},
		{name: "trimmed mixed case", direction: " OUT ", want: "out"},
		{name: "inout", direction: "InOuT", want: "inout"},
		{name: "invalid output alias", direction: "output", invalid: true},
		{name: "invalid hyphenated alias", direction: "in-out", invalid: true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			call := NativeAutomationEventCall{DISPID: 930, Arguments: []NativeAutomationEventArgument{{Value: Long(7), ByReference: test.direction != ""}}}
			parameters := []NativeAutomationEventParameter{{Name: "Value", DISPID: 0, Direction: test.direction}}
			arguments, err := call.AutomationArguments(parameters)
			if test.invalid {
				if err == nil || !strings.Contains(err.Error(), "unsupported direction") {
					t.Fatalf("AutomationArguments error=%v; want unsupported direction", err)
				}
				return
			}
			if err != nil { t.Fatal(err) }
			if len(arguments) != 1 || arguments[0].Direction != test.want {
				t.Fatalf("arguments=%+v; want one argument with direction %q", arguments, test.want)
			}
			if parameters[0].Direction != test.direction {
				t.Fatalf("caller metadata mutated: direction=%q want original %q", parameters[0].Direction, test.direction)
			}
		})
	}
}

func TestNativeAutomationEventCallRejectsMissingDeclaredByRefArgument(t *testing.T) {
	call := NativeAutomationEventCall{
		DISPID: 93,
		Arguments: []NativeAutomationEventArgument{{Value: Boolean(true)}},
	}
	_, err := call.AutomationArguments([]NativeAutomationEventParameter{
		{Name: "Cancel", DISPID: 0, Direction: "inout", ByReference: true},
	})
	if err == nil || !strings.Contains(err.Error(), "requires a ByRef VARIANTARG") {
		t.Fatalf("AutomationArguments error=%v; want declared ByRef contract violation", err)
	}
}

func TestNativeAutomationEventCallPreservesDeclaredByRefInputDirection(t *testing.T) {
	call := NativeAutomationEventCall{
		DISPID: 94,
		Arguments: []NativeAutomationEventArgument{{
			Value: Long(42), VARTYPE: AutomationVTI4, ByReference: true,
		}},
	}
	arguments, err := call.AutomationArguments([]NativeAutomationEventParameter{{
		Name: "InputValue", DISPID: 0, Direction: "in", ByReference: true,
	}})
	if err != nil { t.Fatal(err) }
	if len(arguments) != 1 { t.Fatalf("argument count=%d want=1", len(arguments)) }
	if !arguments[0].ByReference || arguments[0].Direction != "in" {
		t.Fatalf("ByRef [in] metadata=%+v; want ByReference=true and Direction=in", arguments[0])
	}
	if got, err := arguments[0].Value.Int64(); err != nil || got != 42 {
		t.Fatalf("ByRef [in] snapshot=%v, err=%v; want 42", got, err)
	}
}

func TestNativeAutomationEventCallKeepsBorrowedByRefObjectUncloned(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	value := ObjectValue(object)
	call := NativeAutomationEventCall{
		Arguments: []NativeAutomationEventArgument{
			{Value: value, ByReference: true},
			{Value: value},
		},
	}
	arguments, err := call.AutomationArguments([]NativeAutomationEventParameter{
		{Name: "Borrowed", Direction: "inout"},
		{Name: "OwnedCopy", Direction: "in"},
	})
	if err != nil { t.Fatal(err) }
	borrowed, err := arguments[0].Value.Object()
	if err != nil { t.Fatal(err) }
	if borrowed != object { t.Fatal("ByRef event argument did not preserve the borrowed object wrapper") }
	if object.clones != 1 { t.Fatalf("object clone count=%d want=1 for the by-value argument only", object.clones) }
	ownedCopy, err := arguments[1].Value.Object()
	if err != nil { t.Fatal(err) }
	if ownedCopy == object { t.Fatal("by-value event argument reused the borrowed object wrapper") }
	if err := CloseAutomationVariantObjects(arguments[1].Value); err != nil { t.Fatal(err) }
}

func TestNativeAutomationEventCallReleasesEarlierByValueClonesWhenLaterArgumentIsInvalid(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	value := ObjectValue(object)
	call := NativeAutomationEventCall{Arguments: []NativeAutomationEventArgument{
		{Value: value},
		{Value: Long(7)},
	}}
	_, err := call.AutomationArguments([]NativeAutomationEventParameter{
		{Name: "Owned", Direction: "in"},
		{Name: "RequiredByRef", Direction: "inout", ByReference: true},
	})
	if err == nil || !strings.Contains(err.Error(), "requires a ByRef VARIANTARG") {
		t.Fatalf("AutomationArguments error=%v; want later ByRef contract violation", err)
	}
	if object.clones != 1 {
		t.Fatalf("object clone count=%d want=1", object.clones)
	}
	if object.lastClone == nil || object.lastClone.closed != 1 {
		t.Fatalf("earlier by-value clone cleanup=%+v; want exactly one Release", object.lastClone)
	}
}

func TestNativeAutomationEventCallMapsNamedArgumentsByDISPID(t *testing.T) {
	call := NativeAutomationEventCall{
		DISPID: 92,
		NamedArgumentDispIDs: []int32{42},
		Arguments: []NativeAutomationEventArgument{
			{Value: Long(200)},
			{Value: Long(100)},
		},
	}
	parameters := []NativeAutomationEventParameter{
		{Name: "First", DISPID: 10},
		{Name: "NamedSecond", DISPID: 42},
	}
	arguments, err := call.AutomationArguments(parameters)
	if err != nil { t.Fatal(err) }
	if len(arguments) != 2 { t.Fatalf("argument count=%d want=2", len(arguments)) }
	if got, _ := arguments[0].Value.Int64(); got != 100 { t.Fatalf("First=%d want=100", got) }
	if got, _ := arguments[1].Value.Int64(); got != 200 { t.Fatalf("NamedSecond=%d want=200", got) }
}

func TestNativeAutomationEventCallRejectsInvalidNamedArgumentDISPIDs(t *testing.T) {
	parameters := []NativeAutomationEventParameter{
		{Name: "First", DISPID: 10},
		{Name: "Second", DISPID: 42},
	}
	tests := []struct {
		name string
		namedIDs []int32
		arguments []NativeAutomationEventArgument
		want string
	}{
		{
			name: "unknown parameter DISPID",
			namedIDs: []int32{99},
			arguments: []NativeAutomationEventArgument{{Value: Long(1)}},
			want: "unknown named parameter DISPID 99",
		},
		{
			name: "duplicate named parameter",
			namedIDs: []int32{42, 42},
			arguments: []NativeAutomationEventArgument{{Value: Long(1)}, {Value: Long(2)}},
			want: "supplied parameter \"Second\" more than once",
		},
		{
			name: "more named DISPIDs than arguments",
			namedIDs: []int32{10, 42},
			arguments: []NativeAutomationEventArgument{{Value: Long(1)}},
			want: "2 named DISPIDs for 1 arguments",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			call := NativeAutomationEventCall{DISPID: 92, NamedArgumentDispIDs: test.namedIDs, Arguments: test.arguments}
			arguments, err := call.AutomationArguments(parameters)
			if err == nil { t.Fatalf("AutomationArguments = %+v, want error containing %q", arguments, test.want) }
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %q, want substring %q", err, test.want)
			}
			if arguments != nil { t.Fatalf("arguments = %+v; want nil on invalid named argument metadata", arguments) }
		})
	}
}

func TestNativeAutomationEventCallRejectsDuplicateParameterMetadataDISPIDs(t *testing.T) {
	// A duplicated DISPID is only fatal when the caller actually resolves an
	// argument by that name; positional mapping does not consult DISPIDs.
	parameters := []NativeAutomationEventParameter{
		{Name: "First", DISPID: 7},
		{Name: "Second", DISPID: 7},
	}
	positional, err := (&NativeAutomationEventCall{DISPID: 92, Arguments: []NativeAutomationEventArgument{{Value: Long(1)}, {Value: Long(2)}}}).AutomationArguments(parameters)
	if err != nil {
		t.Fatalf("positional mapping over duplicated DISPIDs: %v", err)
	}
	if len(positional) != 2 {
		t.Fatalf("positional argument count=%d want=2", len(positional))
	}
	if got, _ := positional[1].Value.Int64(); got != 2 {
		t.Fatalf("positional argument 1=%d want=2", got)
	}

	call := NativeAutomationEventCall{
		DISPID: 92,
		NamedArgumentDispIDs: []int32{7},
		Arguments: []NativeAutomationEventArgument{{Value: Long(1)}},
	}
	arguments, err := call.AutomationArguments(parameters)
	if err == nil {
		t.Fatalf("AutomationArguments = %+v, want duplicate metadata DISPID error", arguments)
	}
	if !strings.Contains(err.Error(), "metadata assigns parameter DISPID 7 to more than one parameter") {
		t.Fatalf("unexpected duplicate metadata error: %v", err)
	}
	if arguments != nil {
		t.Fatalf("arguments = %+v; want nil for ambiguous parameter metadata", arguments)
	}
}

func TestNativeAutomationEventCallMaterializesOmittedOptionalParameters(t *testing.T) {
	call := NativeAutomationEventCall{
		DISPID:    91,
		Arguments: []NativeAutomationEventArgument{{Value: Long(1)}},
	}
	parameters := []NativeAutomationEventParameter{
		// Only trailing parameters may be omitted; the leading required
		// parameter is supplied and the two optionals are materialized.
		{Name: "Required", Direction: "in"},
		{Name: "OptionalMissing", Direction: "in", ByReference: true, Optional: true},
		{Name: "OptionalDefault", Direction: "in", ByReference: true, Optional: true, HasDefault: true, Default: Long(7)},
	}
	arguments, err := call.AutomationArguments(parameters)
	if err != nil { t.Fatal(err) }
	if len(arguments) != 3 { t.Fatalf("argument count=%d want=3", len(arguments)) }
	if !arguments[1].Missing || arguments[1].Value.Kind() != MissingKind {
		t.Fatalf("omitted optional argument=%+v, want Missing", arguments[1])
	}
	if !arguments[1].Optional || arguments[1].ByReference {
		t.Fatalf("omitted optional ByRef argument=%+v; want Missing without an acquired native reference", arguments[1])
	}
	if arguments[2].Missing { t.Fatal("optional parameter with a default was marked Missing") }
	if !arguments[2].Optional || arguments[2].ByReference {
		t.Fatalf("defaulted optional ByRef argument=%+v; want materialized default without a native reference", arguments[2])
	}
	if got, _ := arguments[2].Value.Int64(); got != 7 { t.Fatalf("default value=%d want=7", got) }
	// A required parameter is only omitted when it follows the arguments that
	// were actually supplied; leading parameters cannot be skipped.
	if _, err := call.AutomationArguments([]NativeAutomationEventParameter{
		{Name: "OptionalMissing", Optional: true},
		{Name: "Required"},
	}); err == nil {
		t.Fatal("expected omitted required parameter to be rejected")
	}
}

func TestNativeAutomationEventSinkQueryInterfaceAndReferenceCount(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	pointer := sink.Pointer()
	if pointer == 0 { t.Fatal("sink returned NULL pointer") }
	state := nativeEventState(pointer)
	if state == nil || state.objectStorage == nil || state.vtableStorage == nil {
		t.Fatal("native event sink did not retain typed VirtualAlloc owners")
	}
	if uintptr(state.objectStorage) != pointer || uintptr(state.vtableStorage) != state.vtable {
		t.Fatal("typed VirtualAlloc owners do not match the published COM addresses")
	}
	if got := *(*uintptr)(state.objectStorage); got != state.vtable {
		t.Fatalf("native object vtable=%#x want=%#x", got, state.vtable)
	}
	unsupportedIID := nativeCOMGUID{Data1: 0xdeadbeef}
	queried := ^uintptr(0)
	if hr := nativeEventQueryInterface(pointer, uintptr(unsafe.Pointer(&unsupportedIID)), uintptr(unsafe.Pointer(&queried))); hr != nativeCOMENoInterface {
		t.Fatalf("unsupported QueryInterface HRESULT=%#x", hr)
	}
	if queried != 0 { t.Fatalf("unsupported QueryInterface output=%#x; want NULL", queried) }
	iid := nativeCOMIIDDispatch
	queried = 0
	if hr := nativeEventQueryInterface(pointer, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&queried))); hr != nativeCOMSOK {
		t.Fatalf("QueryInterface HRESULT=%#x", hr)
	}
	if queried != pointer { t.Fatalf("queried pointer=%#x want=%#x", queried, pointer) }
	if got := nativeEventAddRef(pointer); got != 3 { t.Fatalf("AddRef count=%d want=3", got) }
	if got := nativeEventRelease(pointer); got != 2 { t.Fatalf("Release count=%d want=2", got) }
	if err := sink.Close(); err != nil { t.Fatal(err) }
	if got := nativeEventRelease(pointer); got != 0 { t.Fatalf("final Release count=%d want=0", got) }
	if sink.Pointer() != 0 { t.Fatal("closed sink still exposes pointer") }
	queried = ^uintptr(0)
	if hr := nativeEventQueryInterface(pointer, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&queried))); hr != nativeCOMENoInterface {
		t.Fatalf("QueryInterface after final Release HRESULT=%#x", hr)
	}
	if queried != 0 { t.Fatalf("QueryInterface after final Release output=%#x; want NULL", queried) }
}

func TestNativeAutomationEventSinkInvokeSnapshotsReversedScalarAndBSTRArguments(t *testing.T) {
	var got NativeAutomationEventCall
	sink, err := NewNativeAutomationEventSink(func(call NativeAutomationEventCall) error {
		got = call
		return nil
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()
	var first, second nativeVARIANTARGLayout
	first.vt = uint16(AutomationVTI4)
	binary.LittleEndian.PutUint32(first.unionBytes()[:4], 42)
	second.vt = uint16(AutomationVTBSTR)
	// BSTRs are length-prefixed UTF-16. Use the public allocator and keep it
	// alive until Invoke has copied the counted payload.
	bstr, err := AllocNativeAutomationBSTR(AutomationBSTR{Units: []uint16{'o','k'}})
	if err != nil { t.Fatal(err) }
	defer bstr.Close()
	binary.LittleEndian.PutUint64(second.unionBytes()[:8], uint64(bstr.Pointer()))
	args := []nativeVARIANTARGLayout{first, second}
	params := nativeEventDISPPARAMS{Args: uintptr(unsafe.Pointer(&args[0])), ArgCount: 2}
	nullIID := nativeCOMGUID{}
	hr := nativeEventInvoke(sink.Pointer(), 17, uintptr(unsafe.Pointer(&nullIID)), 1033, 1, uintptr(unsafe.Pointer(&params)), 0, 0, 0)
	if hr != nativeCOMSOK { t.Fatalf("Invoke HRESULT=%#x", hr) }
	if got.DISPID != 17 || got.LCID != 1033 || got.Flags != 1 { t.Fatalf("event metadata=%+v", got) }
	if len(got.Arguments) != 2 { t.Fatalf("argument count=%d want=2", len(got.Arguments)) }
	// COM rgvarg is reversed: the second native slot becomes formal arg zero.
	if got.Arguments[0].VARTYPE != AutomationVTBSTR || !reflect.DeepEqual(got.Arguments[0].String.Units, []uint16{'o','k'}) {
		t.Fatalf("first formal argument=%+v", got.Arguments[0])
	}
	if got.Arguments[1].VARTYPE != AutomationVTI4 || binary.LittleEndian.Uint32(got.Arguments[1].Scalar[:4]) != 42 {
		t.Fatalf("second formal argument=%+v", got.Arguments[1])
	}
}

func TestNativeAutomationEventSinkPopulatesEXCEPINFOForHandlerFailures(t *testing.T) {
	tests := []struct {
		name string
		handler NativeAutomationEventHandler
		want string
	}{
		{name: "error", handler: func(NativeAutomationEventCall) error { return errors.New("event callback rejected") }, want: "event callback rejected"},
		{name: "panic", handler: func(NativeAutomationEventCall) error { panic("event callback exploded") }, want: "GoVBA event sink panic: event callback exploded"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sink, err := NewNativeAutomationEventSink(test.handler)
			if err != nil { t.Fatal(err) }
			defer sink.Close()
			exception := newNativeEventEXCEPINFO()
			nullIID := nativeCOMGUID{}
			hr := nativeEventInvoke(sink.Pointer(), 3, uintptr(unsafe.Pointer(&nullIID)), 0, 1, 0, 0, uintptr(unsafe.Pointer(exception)), 0)
			if hr != nativeCOMEFail { t.Fatalf("Invoke HRESULT=%#x want=%#x", hr, nativeCOMEFail) }
			if uint32(exception.Scode) != uint32(nativeCOMEFail) { t.Fatalf("EXCEPINFO scode=%#x want=%#x", uint32(exception.Scode), uint32(nativeCOMEFail)) }
			if exception.Description == nil { t.Fatal("EXCEPINFO description is NULL") }
			length, _, _ := nativeEventSysStringLen.Call(uintptr(exception.Description))
			units := unsafe.Slice((*uint16)(exception.Description), int(length))
			got := string(utf16.Decode(units))
			if got != test.want { t.Fatalf("EXCEPINFO description=%q want=%q", got, test.want) }
			nativeEventSysFreeString.Call(uintptr(exception.Description))
		})
	}
}

func TestNativeAutomationEventSinkReportsArgumentErrorIndex(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error {
		t.Fatal("handler must not run for an unsupported argument")
		return nil
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()
	var argument nativeVARIANTARGLayout
	argument.vt = 0xffff
	params := nativeEventDISPPARAMS{Args: uintptr(unsafe.Pointer(&argument)), ArgCount: 1}
	nullIID := nativeCOMGUID{}
	var argErr uint32
	hr := nativeEventInvoke(sink.Pointer(), 8, uintptr(unsafe.Pointer(&nullIID)), 0, 1,
		uintptr(unsafe.Pointer(&params)), 0, 0, uintptr(unsafe.Pointer(&argErr)))
	if hr != nativeCOMDispETypeMismatch { t.Fatalf("Invoke HRESULT=%#x want=%#x", hr, nativeCOMDispETypeMismatch) }
	if argErr != 0 { t.Fatalf("argument error index=%d want=0", argErr) }
}

func TestNativeAutomationEventMemberBuildsVBAArgumentFrame(t *testing.T) {
	member := NativeAutomationEventMember{
		Name: "BeforeSave",
		DISPID: 23,
		Parameters: []NativeAutomationEventParameter{
			{Name: "SaveAsUI", DISPID: 0, Direction: "in", ParameterType: "Boolean"},
			{Name: "Cancel", DISPID: 1, Direction: "inout", ParameterType: "Boolean"},
			{Name: "Reason", DISPID: 2, Direction: "in", Optional: true, HasDefault: true, Default: String("user")},
		},
	}
	call := NativeAutomationEventCall{DISPID: 23, Arguments: []NativeAutomationEventArgument{
		{Value: Boolean(true)},
		{Value: Boolean(false), ByReference: true},
	}}
	arguments, err := member.Arguments(call)
	if err != nil { t.Fatal(err) }
	if len(arguments) != 3 { t.Fatalf("argument count=%d want 3", len(arguments)) }
	if arguments[0].Name != "SaveAsUI" || arguments[1].Name != "Cancel" || arguments[2].Name != "Reason" { t.Fatalf("argument order=%q, %q, %q", arguments[0].Name, arguments[1].Name, arguments[2].Name) }
	if !arguments[1].ByReference || arguments[1].Direction != "inout" { t.Fatalf("ByRef metadata lost: %+v", arguments[1]) }
	defaultText, defaultErr := arguments[2].Value.Text()
	if defaultErr != nil || defaultText != "user" {
		t.Fatalf("optional default=%v want user", arguments[2].Value)
	}
	if _, err := member.Arguments(NativeAutomationEventCall{DISPID: 99}); err == nil { t.Fatal("expected mismatched DISPID error") }
}

func TestNativeAutomationEventSinkUsesMemberScopedParameterNames(t *testing.T) {
	iid := NativeAutomationInterfaceID{Data1: 0x10203040, Data2: 0x1122, Data3: 0x3344, Data4: [8]byte{1,2,3,4,5,6,7,8}}
	sink, err := NewNativeAutomationEventSinkWithMetadata(iid, func(NativeAutomationEventCall) error { return nil }, []NativeAutomationEventMember{
		{Name: "BeforeSave", DISPID: 11, Parameters: []NativeAutomationEventParameter{{Name: "  Cancel  ", DISPID: 0}}},
		{Name: "BeforeClose", DISPID: 12, Parameters: []NativeAutomationEventParameter{{Name: "Cancel", DISPID: 0}}},
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()
	state := nativeEventState(sink.Pointer())
	if state == nil || state.members[11].Parameters[0].Name != "Cancel" {
		t.Fatalf("stored parameter name was not normalized: state=%+v", state)
	}
	member := append(utf16.Encode([]rune("beforesave")), 0)
	parameter := append(utf16.Encode([]rune("CANCEL")), 0)
	names := []unsafe.Pointer{unsafe.Pointer(&member[0]), unsafe.Pointer(&parameter[0])}
	ids := []int32{-1, -1}
	nullIID := nativeCOMGUID{}
	hr := nativeEventGetIDsOfNames(sink.Pointer(), uintptr(unsafe.Pointer(&nullIID)), uintptr(unsafe.Pointer(&names[0])), 2, 0, uintptr(unsafe.Pointer(&ids[0])))
	if hr != nativeCOMSOK { t.Fatalf("GetIDsOfNames HRESULT=%#x", hr) }
	if ids[0] != 11 || ids[1] != 0 { t.Fatalf("DISPID mapping=%v want [11 0]", ids) }
}


func TestNativeAutomationEventSinkCopiesMemberMetadataAndDefaultValues(t *testing.T) {
	iid := NativeAutomationInterfaceID{Data1: 0x10203042, Data2: 0x1122, Data3: 0x3344, Data4: [8]byte{1,2,3,4,5,6,7,8}}
	defaultValue := Array([]Variant{Long(7), Long(8)})
	members := []NativeAutomationEventMember{{
		Name: "BeforeSave",
		DISPID: 13,
		Parameters: []NativeAutomationEventParameter{{
			Name: "Options",
			DISPID: 0,
			Optional: true,
			HasDefault: true,
			Default: defaultValue,
		}},
	}}
	sink, err := NewNativeAutomationEventSinkWithMetadata(iid, func(NativeAutomationEventCall) error { return nil }, members)
	if err != nil { t.Fatal(err) }
	defer sink.Close()

	// Mutate every caller-owned metadata container after construction. The
	// sink must continue to expose the snapshot it accepted at creation time.
	members[0].Name = "Changed"
	members[0].Parameters[0].Name = "ChangedParameter"
	members[0].Parameters[0].Default = String("replaced")
	if err := defaultValue.SetElement(0, Long(99)); err != nil { t.Fatal(err) }

	state := nativeEventState(sink.Pointer())
	if state == nil { t.Fatal("event sink state is unavailable") }
	member, ok := state.members[13]
	if !ok { t.Fatal("copied event member is missing") }
	if member.Name != "BeforeSave" { t.Fatalf("stored member name=%q want BeforeSave", member.Name) }
	if len(member.Parameters) != 1 { t.Fatalf("stored parameter count=%d want=1", len(member.Parameters)) }
	parameter := member.Parameters[0]
	if parameter.Name != "Options" { t.Fatalf("stored parameter name=%q want Options", parameter.Name) }
	if parameter.Default.Kind() != ArrayKind { t.Fatalf("stored default kind=%v want Array", parameter.Default.Kind()) }
	first, err := parameter.Default.Element(0)
	if err != nil { t.Fatal(err) }
	if got, err := first.Int64(); err != nil || got != 7 {
		t.Fatalf("stored default first element=%v, err=%v; want 7", got, err)
	}
}


func TestNativeAutomationEventSinkRejectsObjectReferenceDefaults(t *testing.T) {
	object := ObjectValue(&struct{}{})
	cases := []struct {
		name string
		value Variant
	}{
		{name: "direct object", value: object},
		{name: "nested array", value: Array([]Variant{Integer(1), Array([]Variant{object})})},
		{name: "nested UDT field", value: UserDefinedValue("Payload", map[string]Variant{
			"Items": Array([]Variant{object}),
		})},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			iid := NativeAutomationInterfaceID{Data1: 0x10203043, Data2: 0x1122, Data3: 0x3344, Data4: [8]byte{1,2,3,4,5,6,7,8}}
			_, err := NewNativeAutomationEventSinkWithMetadata(iid, func(NativeAutomationEventCall) error { return nil }, []NativeAutomationEventMember{{
				Name: "BeforeSave",
				DISPID: 14,
				Parameters: []NativeAutomationEventParameter{{
					Name: "Target",
					DISPID: 0,
					Optional: true,
					HasDefault: true,
					Default: test.value,
				}},
			}})
			if err == nil || !strings.Contains(err.Error(), "object-reference default") {
				t.Fatalf("object-reference default error=%v, want explicit rejection", err)
			}
		})
	}
}

func TestNativeAutomationEventArgumentsValidateDefaultsOutsideSinkConstruction(t *testing.T) {
	object := ObjectValue(&struct{}{})
	cases := []struct {
		name string
		value Variant
	}{
		{name: "direct object", value: object},
		{name: "nested array", value: Array([]Variant{Array([]Variant{object})})},
		{name: "nested UDT field", value: UserDefinedValue("Payload", map[string]Variant{"Target": object})},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := (NativeAutomationEventCall{DISPID: 15}).AutomationArguments([]NativeAutomationEventParameter{{
				Name: "Target", Optional: true, HasDefault: true, Default: test.value,
			}})
			if err == nil || !strings.Contains(err.Error(), "object-reference default") {
				t.Fatalf("AutomationArguments error=%v; want object-reference default rejection", err)
			}
		})
	}
}

func TestNativeAutomationEventArgumentsIgnoreUnsetDefaults(t *testing.T) {
	arguments, err := (NativeAutomationEventCall{DISPID: 16}).AutomationArguments([]NativeAutomationEventParameter{{
		Name: "Target", Optional: true, Default: ObjectValue(&struct{}{}),
	}})
	if err != nil { t.Fatal(err) }
	if len(arguments) != 1 || !arguments[0].Missing {
		t.Fatalf("mapped optional argument=%+v; want one Missing argument", arguments)
	}
	if variantContainsObjectReference(arguments[0].Default) {
		t.Fatal("unset default leaked an unowned object reference into mapped metadata")
	}
}

func TestNativeAutomationEventSinkMetadataNormalizesAndValidatesParameterDirections(t *testing.T) {
	iid := NativeAutomationInterfaceID{Data1: 0x10203051, Data2: 0x1122, Data3: 0x3344, Data4: [8]byte{1, 2, 3, 4, 5, 6, 7, 8}}
	var allocations atomic.Int32
	originalAlloc := nativeEventAllocCall
	nativeEventAllocCall = func(size uintptr) (unsafe.Pointer, error) {
		allocations.Add(1)
		return originalAlloc(size)
	}
	defer func() { nativeEventAllocCall = originalAlloc }()

	for _, direction := range []string{"output", "in-out", "return"} {
		_, err := NewNativeAutomationEventSinkWithMetadata(iid, func(NativeAutomationEventCall) error { return nil }, []NativeAutomationEventMember{{
			Name: "BeforeSave", DISPID: 1,
			Parameters: []NativeAutomationEventParameter{{Name: "Cancel", DISPID: 0, Direction: direction}},
		}})
		if err == nil || !strings.Contains(err.Error(), "unsupported direction") {
			t.Fatalf("direction %q error=%v; want unsupported-direction error", direction, err)
		}
	}
	if got := allocations.Load(); got != 0 {
		t.Fatalf("invalid metadata reached native allocator %d times; want 0", got)
	}

	sink, err := NewNativeAutomationEventSinkWithMetadata(iid, func(NativeAutomationEventCall) error { return nil }, []NativeAutomationEventMember{{
		Name: "BeforeSave", DISPID: 1,
		Parameters: []NativeAutomationEventParameter{{Name: "Cancel", DISPID: 0, Direction: " OUT "}},
	}})
	if err != nil { t.Fatal(err) }
	defer sink.Close()
	state := nativeEventState(sink.Pointer())
	if state == nil { t.Fatal("event sink state is unavailable") }
	if got := state.members[1].Parameters[0].Direction; got != "out" {
		t.Fatalf("stored direction=%q; want normalized out", got)
	}
}

func TestNativeAutomationEventSinkMetadataRejectsDuplicateMembers(t *testing.T) {
	iid := NativeAutomationInterfaceID{Data1: 0x10203041, Data2: 0x1122, Data3: 0x3344, Data4: [8]byte{1,2,3,4,5,6,7,8}}
	_, err := NewNativeAutomationEventSinkWithMetadata(iid, func(NativeAutomationEventCall) error { return nil }, []NativeAutomationEventMember{
		{Name: "Open", DISPID: 1},
		{Name: "open", DISPID: 2},
	})
	if err == nil { t.Fatal("expected duplicate event name error") }
}

func TestDispatchNativeAutomationEventMapsDeclaredArguments(t *testing.T) {
	member := NativeAutomationEventMember{
		Name: "BeforeSave", DISPID: 41,
		Parameters: []NativeAutomationEventParameter{
			{Name: "SaveAsUI", DISPID: 0, Direction: "in"},
			{Name: "Cancel", DISPID: 1, Direction: "inout", Optional: true},
		},
	}
	called := false
	err := dispatchNativeAutomationEvent(member, NativeAutomationEventCall{
		DISPID: 41,
		Arguments: []NativeAutomationEventArgument{{Value: Boolean(true)}},
	}, func(arguments []AutomationEventArgument) error {
		called = true
		if len(arguments) != 2 { t.Fatalf("argument count=%d want 2", len(arguments)) }
		if arguments[0].Name != "SaveAsUI" || arguments[1].Name != "Cancel" { t.Fatalf("argument order: %+v", arguments) }
		if !arguments[1].Missing { t.Fatalf("omitted Optional argument should be Missing: %+v", arguments[1]) }
		return nil
	})
	if err != nil { t.Fatal(err) }
	if !called { t.Fatal("matching event did not invoke handler") }
}

func TestDispatchNativeAutomationEventReleasesByValueObjectClonesAfterCallback(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	value := ObjectValue(object)
	member := NativeAutomationEventMember{
		Name: "Changed", DISPID: 7,
		Parameters: []NativeAutomationEventParameter{{Name: "Target", DISPID: 0, Direction: "in"}},
	}
	callbackErr := errors.New("injected event callback failure")
	for _, test := range []struct {
		name string
		handlerErr error
	}{
		{name: "successful callback"},
		{name: "callback error", handlerErr: callbackErr},
	} {
		t.Run(test.name, func(t *testing.T) {
			object.clones = 0
			object.lastClone = nil
			err := dispatchNativeAutomationEvent(member, NativeAutomationEventCall{
				DISPID: 7,
				Arguments: []NativeAutomationEventArgument{{Value: value}},
			}, func(arguments []AutomationEventArgument) error {
				if len(arguments) != 1 {
					t.Fatalf("callback arguments=%d; want 1", len(arguments))
				}
				if object.lastClone == nil || object.lastClone.closed != 0 {
					t.Fatalf("by-value clone during callback=%+v; want live clone", object.lastClone)
				}
				return test.handlerErr
			})
			if test.handlerErr != nil && !errors.Is(err, test.handlerErr) {
				t.Fatalf("dispatch error=%v; want callback error %v", err, test.handlerErr)
			}
			if test.handlerErr == nil && err != nil {
				t.Fatalf("dispatch: %v", err)
			}
			if object.lastClone == nil || object.lastClone.closed != 1 {
				t.Fatalf("by-value clone after callback=%+v; want exactly one Close", object.lastClone)
			}
		})
	}

	// ByRef arguments are borrowed from the caller and must remain untouched.
	borrowed := &automationOwnedObjectFixture{}
	if err := dispatchNativeAutomationEvent(member, NativeAutomationEventCall{
		DISPID: 7,
		Arguments: []NativeAutomationEventArgument{{Value: ObjectValue(borrowed), ByReference: true}},
	}, func(arguments []AutomationEventArgument) error {
		if len(arguments) != 1 || !arguments[0].ByReference {
			t.Fatalf("ByRef callback arguments=%+v", arguments)
		}
		return nil
	}); err != nil {
		t.Fatalf("dispatch borrowed ByRef argument: %v", err)
	}
	if borrowed.clones != 0 {
		t.Fatalf("ByRef object clone count=%d; want 0", borrowed.clones)
	}
}

func TestDispatchNativeAutomationEventReleasesByValueObjectClonesAfterCallbackPanic(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	member := NativeAutomationEventMember{
		Name: "Changed", DISPID: 8,
		Parameters: []NativeAutomationEventParameter{{Name: "Target", DISPID: 0, Direction: "in"}},
	}
	panicValue := "injected event callback panic"
	func() {
		defer func() {
			if got := recover(); got != panicValue {
				t.Fatalf("callback panic=%v; want %v", got, panicValue)
			}
		}()
		_ = dispatchNativeAutomationEvent(member, NativeAutomationEventCall{
			DISPID: 8,
			Arguments: []NativeAutomationEventArgument{{Value: ObjectValue(object)}},
		}, func([]AutomationEventArgument) error {
			if object.lastClone == nil || object.lastClone.closed != 0 {
				t.Fatalf("by-value clone during callback=%+v; want live clone", object.lastClone)
			}
			panic(panicValue)
		})
	}()
	if object.lastClone == nil || object.lastClone.closed != 1 {
		t.Fatalf("by-value clone after callback panic=%+v; want exactly one Close", object.lastClone)
	}
}

func TestDispatchNativeAutomationEventIgnoresOtherMembers(t *testing.T) {
	called := false
	err := dispatchNativeAutomationEvent(NativeAutomationEventMember{Name: "Open", DISPID: 1}, NativeAutomationEventCall{DISPID: 2}, func([]AutomationEventArgument) error {
		called = true
		return nil
	})
	if err != nil { t.Fatal(err) }
	if called { t.Fatal("unrelated event invoked handler") }
}

func TestNativeAutomationEventSinkResolvesNamesCaseInsensitively(t *testing.T) {
	sink, err := NewNativeAutomationEventSinkWithNameIDs(NativeAutomationInterfaceID{Data1: 0xAABBCCDD, Data2: 0x1234, Data3: 0x5678, Data4: [8]byte{1,2,3,4,5,6,7,8}}, func(NativeAutomationEventCall) error { return nil }, map[string]int32{
		"Workbook_Open": 17,
		"Cancel": 1,
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()
	member := utf16.Encode([]rune("workbook_open"))
	member = append(member, 0)
	parameter := utf16.Encode([]rune("CANCEL"))
	parameter = append(parameter, 0)
	names := []unsafe.Pointer{unsafe.Pointer(&member[0]), unsafe.Pointer(&parameter[0])}
	ids := []int32{-1, -1}
	nullIID := nativeCOMGUID{}
	hr := nativeEventGetIDsOfNames(sink.Pointer(), uintptr(unsafe.Pointer(&nullIID)),
		uintptr(unsafe.Pointer(&names[0])), uintptr(len(names)), 0, uintptr(unsafe.Pointer(&ids[0])))
	if hr != nativeCOMSOK { t.Fatalf("GetIDsOfNames HRESULT=%#x", hr) }
	if ids[0] != 17 || ids[1] != 1 { t.Fatalf("DISPID mapping=%v want [17 1]", ids) }
	unknown := utf16.Encode([]rune("Missing"))
	unknown = append(unknown, 0)
	unknownPointer := []unsafe.Pointer{unsafe.Pointer(&unknown[0])}
	hr = nativeEventGetIDsOfNames(sink.Pointer(), uintptr(unsafe.Pointer(&nullIID)), uintptr(unsafe.Pointer(&unknownPointer[0])), 1, 0, uintptr(unsafe.Pointer(&ids[0])))
	if hr != nativeCOMDispEUnknownName { t.Fatalf("unknown name HRESULT=%#x want=%#x", hr, nativeCOMDispEUnknownName) }
	if ids[0] != -1 { t.Fatalf("unknown name DISPID=%d want DISPID_UNKNOWN (-1)", ids[0]) }

	// A NULL name after a valid first name must not leave caller memory with
	// stale IDs from a previous successful lookup.
	ids = []int32{17, 1}
	nullNamePointers := []unsafe.Pointer{unsafe.Pointer(&member[0]), nil}
	hr = nativeEventGetIDsOfNames(sink.Pointer(), uintptr(unsafe.Pointer(&nullIID)),
		uintptr(unsafe.Pointer(&nullNamePointers[0])), uintptr(len(nullNamePointers)), 0, uintptr(unsafe.Pointer(&ids[0])))
	if hr != nativeCOMDispEUnknownName { t.Fatalf("NULL name HRESULT=%#x want=%#x", hr, nativeCOMDispEUnknownName) }
	if ids[0] != -1 || ids[1] != -1 { t.Fatalf("NULL name output DISPIDs=%v want [-1 -1]", ids) }
}

func TestNativeAutomationEventSinkRejectsMissingArgumentStorage(t *testing.T) {
	called := false
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error {
		called = true
		return nil
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()

	params := nativeEventDISPPARAMS{ArgCount: 1}
	nullIID := nativeCOMGUID{}
	hr := nativeEventInvoke(sink.Pointer(), 3, uintptr(unsafe.Pointer(&nullIID)), 0, 1, uintptr(unsafe.Pointer(&params)), 0, 0, 0)
	if hr != nativeCOMEInvalidArg { t.Fatalf("Invoke HRESULT=%#x want=%#x", hr, nativeCOMEInvalidArg) }
	if called { t.Fatal("handler called with missing DISPPARAMS argument storage") }
}

func TestNativeAutomationEventSinkRejectsUnsafeObjectArgument(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error {
		t.Fatal("handler called for unsupported object argument")
		return nil
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()
	var argument nativeVARIANTARGLayout
	argument.vt = uint16(AutomationVTDispatch)
	params := nativeEventDISPPARAMS{Args: uintptr(unsafe.Pointer(&argument)), ArgCount: 1}
	nullIID := nativeCOMGUID{}
	hr := nativeEventInvoke(sink.Pointer(), 3, uintptr(unsafe.Pointer(&nullIID)), 0, 1, uintptr(unsafe.Pointer(&params)), 0, 0, 0)
	if hr != nativeCOMDispETypeMismatch { t.Fatalf("Invoke HRESULT=%#x want=%#x", hr, nativeCOMDispETypeMismatch) }
}

func TestNativeAutomationEventSinkHandlerErrorAndPanicBecomeHRESULT(t *testing.T) {
	failure := errors.New("handler failure")
	for name, handler := range map[string]NativeAutomationEventHandler{
		"error": func(NativeAutomationEventCall) error { return failure },
		"panic": func(NativeAutomationEventCall) error { panic("handler panic") },
		"panic nil": func(NativeAutomationEventCall) error { panic(nil) },
	} {
		t.Run(name, func(t *testing.T) {
			sink, err := NewNativeAutomationEventSink(handler)
			if err != nil { t.Fatal(err) }
			defer sink.Close()
			nullIID := nativeCOMGUID{}
			hr := nativeEventInvoke(sink.Pointer(), 1, uintptr(unsafe.Pointer(&nullIID)), 0, 1, 0, 0, 0, 0)
			if hr != nativeCOMEFail { t.Fatalf("Invoke HRESULT=%#x want=%#x", hr, nativeCOMEFail) }
		})
	}
}


func TestNativeAutomationEventSinkExportsStructuredErrThroughEXCEPINFO(t *testing.T) {
	cause := NewAutomationExceptionHostError(AutomationExceptionInfo{
		WCode: 23,
		SCODE: int32(-2147352571),
		InvokeHRESULT: int32(-2147352567),
		Description: "Invalid event property value",
		Source: "Example.EventHandler",
		HelpFile: "example.chm",
		HelpContext: 73,
	})
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return cause })
	if err != nil { t.Fatal(err) }
	defer sink.Close()

	exception := newNativeEventEXCEPINFO()
	nullIID := nativeCOMGUID{}
	hr := nativeEventInvoke(sink.Pointer(), 7, uintptr(unsafe.Pointer(&nullIID)), 0, 1, 0, 0, uintptr(unsafe.Pointer(exception)), 0)
	if hr != nativeCOMEFail { t.Fatalf("Invoke HRESULT=%#x want=%#x", hr, nativeCOMEFail) }
	if exception.WCode != 23 { t.Fatalf("EXCEPINFO wCode=%d want=23", exception.WCode) }
	if exception.Scode != int32(-2147352571) { t.Fatalf("EXCEPINFO scode=%#x", uint32(exception.Scode)) }
	readBSTR := func(pointer unsafe.Pointer) string {
		if pointer == nil { return "" }
		length, _, _ := nativeEventSysStringLen.Call(uintptr(pointer))
		return string(utf16.Decode(unsafe.Slice((*uint16)(pointer), int(length))))
	}
	if got := readBSTR(exception.Description); got != "Invalid event property value" {
		t.Fatalf("EXCEPINFO description=%q", got)
	}
	if got := readBSTR(exception.Source); got != "Example.EventHandler" {
		t.Fatalf("EXCEPINFO source=%q", got)
	}
	if got := readBSTR(exception.HelpFile); got != "example.chm" {
		t.Fatalf("EXCEPINFO help file=%q", got)
	}
	if exception.HelpContext != 73 { t.Fatalf("EXCEPINFO help context=%d want=73", exception.HelpContext) }
	for _, pointer := range []unsafe.Pointer{exception.Description, exception.Source, exception.HelpFile} {
		if pointer != nil { nativeEventSysFreeString.Call(uintptr(pointer)) }
	}
}

func TestNativeAutomationEventSinkConcurrentAddRefReleaseKeepsBaseReference(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	defer sink.Close()
	pointer := sink.Pointer()

	const workers = 16
	const iterations = 500
	var group sync.WaitGroup
	errCh := make(chan error, workers)
	for i := 0; i < workers; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for j := 0; j < iterations; j++ {
				if nativeEventAddRef(pointer) == 0 {
					errCh <- errors.New("AddRef failed while base reference was alive")
					return
				}
				if nativeEventRelease(pointer) == 0 {
					errCh <- errors.New("temporary Release unexpectedly destroyed base reference")
					return
				}
			}
		}()
	}
	group.Wait()
	close(errCh)
	for err := range errCh { t.Error(err) }
	state := nativeEventState(pointer)
	if state == nil { t.Fatal("base reference disappeared during concurrent AddRef/Release") }
	if got := state.refs.Load(); got != 1 { t.Fatalf("reference count=%d want=1", got) }
}

func TestNativeAutomationEventSinkTemporaryReferenceSurvivesConcurrentClose(t *testing.T) {
	calls := 0
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error {
		calls++
		return nil
	})
	if err != nil { t.Fatal(err) }
	pointer, err := sink.AddRefPointer()
	if err != nil { t.Fatal(err) }
	// Close refuses to drop the owner reference while a temporary lease is
	// still outstanding, so the native sink cannot be destroyed under it.
	if err := sink.Close(); err == nil {
		_ = sink.ReleasePointer(pointer)
		t.Fatal("Close accepted a sink with an outstanding temporary reference")
	}
	if nativeEventState(pointer) == nil { t.Fatal("temporary reference did not keep native sink alive") }
	nullIID := nativeCOMGUID{}
	if hr := nativeEventInvoke(pointer, 9, uintptr(unsafe.Pointer(&nullIID)), 0, 1, 0, 0, 0, 0); hr != nativeCOMSOK {
		t.Fatalf("Invoke after refused Close HRESULT=%#x", hr)
	}
	if calls != 1 { t.Fatalf("handler calls=%d want=1", calls) }
	if err := sink.ReleasePointer(pointer); err != nil { t.Fatalf("ReleasePointer: %v", err) }
	if err := sink.Close(); err != nil { t.Fatalf("Close after balanced release: %v", err) }
	if nativeEventState(pointer) != nil { t.Fatal("final Close did not destroy native sink") }
}

func TestNativeAutomationEventSinkHidesPointerWhileCloseIsInProgress(t *testing.T) {
	outgoing := NativeAutomationInterfaceID{
		Data1: 0x12345678, Data2: 0x1234, Data3: 0x5678,
		Data4: [8]byte{0x90, 0xab, 0xcd, 0xef, 1, 2, 3, 4},
	}
	sink, err := NewNativeAutomationEventSinkForInterface(outgoing, func(NativeAutomationEventCall) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	pointer := sink.Pointer()
	if pointer == 0 {
		t.Fatal("new sink returned a nil pointer")
	}
	if !sink.SupportsOutgoingInterface(outgoing) {
		t.Fatal("new sink does not report its outgoing interface")
	}

	sink.mu.Lock()
	sink.closing = true
	sink.mu.Unlock()
	if got := sink.Pointer(); got != 0 {
		t.Fatalf("Pointer during Close = %#x, want 0", got)
	}
	if sink.SupportsOutgoingInterface(outgoing) {
		t.Fatal("sink reports outgoing interface while Close is in progress")
	}

	sink.mu.Lock()
	sink.closing = false
	sink.mu.Unlock()
	if got := sink.Pointer(); got != pointer {
		t.Fatalf("Pointer after close reservation rollback = %#x, want %#x", got, pointer)
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestNativeAutomationEventSinkSupportsOutgoingDispinterfaceIID(t *testing.T) {
	outgoing := NativeAutomationInterfaceID{
		Data1: 0x12345678, Data2: 0x1234, Data3: 0x5678,
		Data4: [8]byte{0x90, 0xab, 0xcd, 0xef, 1, 2, 3, 4},
	}
	sink, err := NewNativeAutomationEventSinkForInterface(outgoing, func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	defer sink.Close()
	iid := nativeCOMGUID(outgoing)
	var queried uintptr
	hr := nativeEventQueryInterface(sink.Pointer(), uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&queried)))
	if hr != nativeCOMSOK { t.Fatalf("outgoing IID QueryInterface HRESULT=%#x", hr) }
	if queried != sink.Pointer() { t.Fatalf("outgoing IID pointer=%#x want=%#x", queried, sink.Pointer()) }
	if got := nativeEventRelease(queried); got != 1 { t.Fatalf("release queried outgoing IID count=%d want=1", got) }
}

func TestNativeAutomationEventSinkRejectsIUnknownAsOutgoingIID(t *testing.T) {
	if _, err := NewNativeAutomationEventSinkForInterface(NativeAutomationInterfaceID{}, func(NativeAutomationEventCall) error { return nil }); err == nil {
		t.Fatal("expected reserved IID rejection")
	}
}

func TestNativeAutomationEventSinkRejectsIIDNullQueryInterface(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	defer sink.Close()
	iid := nativeCOMGUID{}
	var queried uintptr
	hr := nativeEventQueryInterface(sink.Pointer(), uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&queried)))
	if hr != nativeCOMENoInterface { t.Fatalf("IID_NULL QueryInterface HRESULT=%#x want=%#x", hr, nativeCOMENoInterface) }
	if queried != 0 { t.Fatalf("IID_NULL QueryInterface returned pointer %#x", queried) }
}

func TestNativeAutomationEventSinkByRefBooleanWritesBackBeforeInvokeReturns(t *testing.T) {
	var callerValue *int16 = newNativeEventInt16()
	var retained DispatchReference
	sink, err := NewNativeAutomationEventSink(func(call NativeAutomationEventCall) error {
		if len(call.Arguments) != 1 { t.Fatalf("argument count=%d want=1",len(call.Arguments)) }
		argument := call.Arguments[0]
		if !argument.ByReference || argument.Reference == nil { t.Fatal("expected callback-scoped ByRef reference") }
		encoded, err := VariantToAutomationValue(argument.Value)
		if err != nil { return err }
		if encoded.VARTYPE != AutomationVTBool || encoded.Value.(bool) { t.Fatalf("initial value=%+v want False",encoded) }
		retained = argument.Reference
		return argument.Reference.Write(Boolean(true))
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()
	var native *nativeVARIANTARGLayout = newNativeEventVARIANT()
	native.vt = uint16(AutomationVTBool|AutomationVTByRef)
	binary.LittleEndian.PutUint64(native.unionBytes()[:8],uint64(uintptr(unsafe.Pointer(callerValue))))
	params := nativeEventDISPPARAMS{Args:uintptr(unsafe.Pointer(native)),ArgCount:1}
	nullIID := nativeCOMGUID{}
	hr := nativeEventInvoke(sink.Pointer(),11,uintptr(unsafe.Pointer(&nullIID)),0,1,uintptr(unsafe.Pointer(&params)),0,0,0)
	if hr != nativeCOMSOK { t.Fatalf("Invoke HRESULT=%#x",hr) }
	if *callerValue != -1 { t.Fatalf("caller VARIANT_BOOL=%d want -1",*callerValue) }
	if _, err := retained.Read(); err == nil { t.Fatal("ByRef reference remained usable after Invoke returned") }
}

func TestNativeAutomationEventByRefDispatchAndUnknownRoundTrip(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(call NativeAutomationEventCall) error {
		if len(call.Arguments) != 1 { return fmt.Errorf("argument count=%d want=1", len(call.Arguments)) }
		argument := call.Arguments[0]
		if !argument.ByReference || argument.Reference == nil { return errors.New("expected interface ByRef reference") }
		encoded, err := VariantToAutomationValue(argument.Value)
		if err != nil { return err }
		if encoded.VARTYPE != argument.VARTYPE&^AutomationVTByRef {
			return fmt.Errorf("snapshot VARTYPE=%#x want=%#x", encoded.VARTYPE, argument.VARTYPE&^AutomationVTByRef)
		}
		return argument.Reference.Write(argument.Value)
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()

	for _, base := range []AutomationVARTYPE{AutomationVTDispatch, AutomationVTUnknown} {
		if got := nativeEventAddRef(sink.Pointer()); got == 0 { t.Fatal("failed to acquire caller-owned COM reference") }
		callerPointer := sink.Pointer()
		var argument nativeVARIANTARGLayout
		argument.vt = uint16(base | AutomationVTByRef)
		binary.LittleEndian.PutUint64(argument.unionBytes()[:8], uint64(uintptr(unsafe.Pointer(&callerPointer))))
		params := nativeEventDISPPARAMS{Args: uintptr(unsafe.Pointer(&argument)), ArgCount: 1}
		nullIID := nativeCOMGUID{}
		hr := nativeEventInvoke(sink.Pointer(), 93, uintptr(unsafe.Pointer(&nullIID)), 0, 1, uintptr(unsafe.Pointer(&params)), 0, 0, 0)
		if hr != nativeCOMSOK { t.Fatalf("VARTYPE %#x Invoke HRESULT=%#x", base, hr) }
		if callerPointer != sink.Pointer() { t.Fatalf("VARTYPE %#x caller pointer changed unexpectedly", base) }
		if remaining := nativeEventRelease(callerPointer); remaining == 0 {
			t.Fatalf("VARTYPE %#x caller release destroyed sink while owner is active", base)
		}
	}
}

func TestNativeAutomationEventByRefSafeArrayReadsAndWritesBack(t *testing.T) {
	makeArray := func(first Variant, second Variant) AutomationValue {
		value, err := ArrayWithBounds([]ArrayBound{{Lower: -1, Upper: 0}}, Empty())
		if err != nil { t.Fatal(err) }
		if err := value.SetArrayAt([]int64{-1}, first); err != nil { t.Fatal(err) }
		if err := value.SetArrayAt([]int64{0}, second); err != nil { t.Fatal(err) }
		encoded, err := VariantToAutomationValue(value)
		if err != nil { t.Fatal(err) }
		return encoded
	}

	initialScope := &AutomationResourceScope{}
	initial, err := BuildNativeAutomationSafeArray(makeArray(String("old"), Long(10)), initialScope)
	if err != nil { t.Fatal(err) }
	initialPointer, err := initial.TransferToVariant()
	if err != nil { t.Fatal(err) }
	if err := initialScope.Close(); err != nil { t.Fatal(err) }
	defer func() {
		if initialPointer != 0 {
			if hr := safeArrayDestroyCall(initialPointer); int32(uint32(hr)) < 0 { t.Errorf("SafeArrayDestroy initial HRESULT=%#x", uint32(hr)) }
		}
	}()

	reference, err := newNativeAutomationEventByRefReference(unsafe.Pointer(&initialPointer), AutomationVTArray|AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	defer reference.close()

	read, err := reference.Read()
	if err != nil { t.Fatal(err) }
	items, err := read.Elements()
	if err != nil { t.Fatal(err) }
	if len(items) != 2 { t.Fatalf("initial array length=%d want=2", len(items)) }
	if got, _ := items[0].Text(); got != "old" { t.Fatalf("initial array[0]=%q want=old", got) }
	if got, _ := items[1].Int64(); got != 10 { t.Fatalf("initial array[1]=%d want=10", got) }

	replacement := makeArray(String("new"), Long(20))
	converted, err := AutomationValueToVariant(replacement)
	if err != nil { t.Fatal(err) }
	if err := reference.Write(converted); err != nil { t.Fatal(err) }
	updated, err := reference.Read()
	if err != nil { t.Fatal(err) }
	items, err = updated.Elements()
	if err != nil { t.Fatal(err) }
	if got, _ := items[0].Text(); got != "new" { t.Fatalf("updated array[0]=%q want=new", got) }
	if got, _ := items[1].Int64(); got != 20 { t.Fatalf("updated array[1]=%d want=20", got) }
}

func TestNativeAutomationEventByRefSafeArrayPreservesOldValueWhenReplacementCleanupIsNeeded(t *testing.T) {
	initialValue, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, String("still-valid"))
	if err != nil { t.Fatal(err) }
	initialEncoded, err := VariantToAutomationValue(initialValue)
	if err != nil { t.Fatal(err) }
	initialScope := &AutomationResourceScope{}
	initial, err := BuildNativeAutomationSafeArray(initialEncoded, initialScope)
	if err != nil { t.Fatal(err) }
	initialPointer, err := initial.TransferToVariant()
	if err != nil { t.Fatal(err) }
	if err := initialScope.Close(); err != nil { t.Fatal(err) }
	originalPointer := initialPointer

	originalDestroy := safeArrayDestroyCall
	var destroyCalls atomic.Int32
	safeArrayDestroyCall = func(pointer uintptr) uintptr {
		if destroyCalls.Add(1) == 1 {
			return uintptr(uint32(0x80004005)) // E_FAIL while destroying the caller's old array.
		}
		return originalDestroy(pointer)
	}
	defer func() { safeArrayDestroyCall = originalDestroy }()
	defer func() {
		if hr := originalDestroy(initialPointer); int32(uint32(hr)) < 0 {
			t.Errorf("SafeArrayDestroy original caller array HRESULT=%#x", uint32(hr))
		}
	}()

	reference, err := newNativeAutomationEventByRefReference(unsafe.Pointer(&initialPointer), AutomationVTArray|AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	defer reference.close()

	replacement, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, String("replacement"))
	if err != nil { t.Fatal(err) }
	if err := reference.Write(replacement); err == nil || !strings.Contains(err.Error(), "SafeArrayDestroy event ByRef target failed") {
		t.Fatalf("ByRef SAFEARRAY write error=%v; want old-array destroy failure", err)
	}
	if got := destroyCalls.Load(); got != 2 {
		t.Fatalf("SafeArrayDestroy calls=%d; want old-array failure plus replacement cleanup", got)
	}
	if initialPointer != originalPointer {
		t.Fatalf("caller SAFEARRAY pointer changed after failed write: got=%#x want=%#x", initialPointer, originalPointer)
	}
	read, err := reference.Read()
	if err != nil { t.Fatalf("read original SAFEARRAY after failed write: %v", err) }
	items, err := read.Elements()
	if err != nil { t.Fatal(err) }
	if len(items) != 1 {
		t.Fatalf("original SAFEARRAY length=%d; want 1", len(items))
	}
	if got, err := items[0].Text(); err != nil || got != "still-valid" {
		t.Fatalf("original SAFEARRAY value=%q, err=%v; want still-valid", got, err)
	}
}

func TestNativeAutomationEventSinkByRefVariantBSTRReadsAndWritesBack(t *testing.T) {
	caller := newNativeEventBSTRTarget()
	if err := populateNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTBSTR, Value: "variant-before"}, caller); err != nil { t.Fatal(err) }
	defer func() {
		if hr := variantClearCall(unsafe.Pointer(caller)); int32(uint32(hr)) < 0 {
			t.Errorf("VariantClear caller VARIANT HRESULT=%#x", uint32(hr))
		}
	}()

	sink, err := NewNativeAutomationEventSink(func(call NativeAutomationEventCall) error {
		if len(call.Arguments) != 1 { t.Fatalf("argument count=%d want=1", len(call.Arguments)) }
		argument := call.Arguments[0]
		if !argument.ByReference || argument.Reference == nil { t.Fatal("expected VARIANT ByRef reference") }
		text, err := argument.Value.Text()
		if err != nil { return err }
		if text != "variant-before" { t.Fatalf("initial VARIANT BSTR=%q", text) }
		return argument.Reference.Write(String("variant-after"))
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()

	argument := newNativeEventVARIANT()
	argument.vt = uint16(AutomationVTVariant | AutomationVTByRef)
	binary.LittleEndian.PutUint64(argument.unionBytes()[:8], uint64(uintptr(unsafe.Pointer(caller))))
	params := nativeEventDISPPARAMS{Args: uintptr(unsafe.Pointer(argument)), ArgCount: 1}
	nullIID := nativeCOMGUID{}
	hr := nativeEventInvoke(sink.Pointer(), 14, uintptr(unsafe.Pointer(&nullIID)), 0, 1, uintptr(unsafe.Pointer(&params)), 0, 0, 0)
	if hr != nativeCOMSOK { t.Fatalf("Invoke HRESULT=%#x", hr) }
	if AutomationVARTYPE(caller.vt) != AutomationVTBSTR { t.Fatalf("caller VARTYPE=%#x want VT_BSTR", caller.vt) }
	updated, err := copyNativeAutomationEventArgument(unsafe.Pointer(caller))
	if err != nil { t.Fatal(err) }
	if got := updated.String.String(); got != "variant-after" { t.Fatalf("caller VARIANT BSTR=%q want=variant-after", got) }
}

func TestNativeAutomationEventVariantByRefSupportsDispatchPayload(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	defer sink.Close()
	dispatch, err := NewNativeAutomationDispatchReference(sink.Pointer())
	if err != nil { t.Fatal(err) }
	defer dispatch.Close()

	caller := newNativeEventVARIANT()
	if err := populateNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTDispatch, Value: dispatch}, caller); err != nil { t.Fatal(err) }
	defer func() {
		if hr := variantClearCall(unsafe.Pointer(caller)); int32(uint32(hr)) < 0 {
			t.Errorf("VariantClear caller VARIANT HRESULT=%#x", uint32(hr))
		}
	}()
	reference, err := newNativeAutomationEventByRefReference(unsafe.Pointer(caller), AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	defer reference.close()

	value, err := reference.Read()
	if err != nil { t.Fatal(err) }
	encoded, err := VariantToAutomationValue(value)
	if err != nil { t.Fatal(err) }
	if encoded.VARTYPE != AutomationVTDispatch { t.Fatalf("payload VARTYPE=%#x want VT_DISPATCH", encoded.VARTYPE) }
	if err := reference.Write(value); err != nil { t.Fatal(err) }
	if AutomationVARTYPE(caller.vt) != AutomationVTDispatch { t.Fatalf("caller VARTYPE=%#x want VT_DISPATCH", caller.vt) }
}

func TestNativeAutomationEventVariantByRefSupportsSAFEARRAYPayload(t *testing.T) {
	var caller nativeVARIANTARGLayout
	if err := populateNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTBSTR, Value: "before-array"}, &caller); err != nil { t.Fatal(err) }
	defer func() {
		if hr := variantClearCall(unsafe.Pointer(&caller)); int32(uint32(hr)) < 0 {
			t.Errorf("VariantClear caller VARIANT HRESULT=%#x", uint32(hr))
		}
	}()
	reference, err := newNativeAutomationEventByRefReference(unsafe.Pointer(&caller), AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	defer reference.close()

	array, err := ArrayWithBounds([]ArrayBound{{Lower: 2, Upper: 3}}, Empty())
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{2}, String("array-value")); err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{3}, Long(321)); err != nil { t.Fatal(err) }
	if err := reference.Write(array); err != nil { t.Fatal(err) }
	if AutomationVARTYPE(caller.vt) != (AutomationVTArray | AutomationVTVariant) {
		t.Fatalf("caller VARTYPE=%#x want VT_ARRAY|VT_VARIANT", caller.vt)
	}
	decoded, err := reference.Read()
	if err != nil { t.Fatal(err) }
	if got, err := decoded.ArrayAt([]int64{2}); err != nil {
		t.Fatal(err)
	} else if text, _ := got.Text(); text != "array-value" {
		t.Fatalf("array[2]=%q want=array-value", text)
	}
	if got, err := decoded.ArrayAt([]int64{3}); err != nil {
		t.Fatal(err)
	} else if number, _ := got.Int64(); number != 321 {
		t.Fatalf("array[3]=%d want=321", number)
	}
}

func TestNativeAutomationEventSinkByRefVariantCanChangePayloadType(t *testing.T) {
	caller := newNativeEventVARIANT()
	if err := populateNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTBSTR, Value: "before"}, caller); err != nil { t.Fatal(err) }
	defer func() {
		if hr := variantClearCall(unsafe.Pointer(caller)); int32(uint32(hr)) < 0 {
			t.Errorf("VariantClear caller VARIANT HRESULT=%#x", uint32(hr))
		}
	}()

	sink, err := NewNativeAutomationEventSink(func(call NativeAutomationEventCall) error {
		if len(call.Arguments) != 1 { t.Fatalf("argument count=%d want=1", len(call.Arguments)) }
		return call.Arguments[0].Reference.Write(Long(1234))
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()

	argument := newNativeEventVARIANT()
	argument.vt = uint16(AutomationVTVariant | AutomationVTByRef)
	binary.LittleEndian.PutUint64(argument.unionBytes()[:8], uint64(uintptr(unsafe.Pointer(caller))))
	params := nativeEventDISPPARAMS{Args: uintptr(unsafe.Pointer(argument)), ArgCount: 1}
	nullIID := nativeCOMGUID{}
	hr := nativeEventInvoke(sink.Pointer(), 15, uintptr(unsafe.Pointer(&nullIID)), 0, 1, uintptr(unsafe.Pointer(&params)), 0, 0, 0)
	if hr != nativeCOMSOK { t.Fatalf("Invoke HRESULT=%#x", hr) }
	if AutomationVARTYPE(caller.vt) != AutomationVTI4 { t.Fatalf("caller VARTYPE=%#x want VT_I4", caller.vt) }
	if got := int32(binary.LittleEndian.Uint32(caller.unionBytes()[:4])); got != 1234 {
		t.Fatalf("caller VARIANT LONG=%d want=1234", got)
	}
}

func TestNativeAutomationEventSinkByRefBSTRReadsAndWritesBack(t *testing.T) {
	initial, err := AllocNativeAutomationBSTR(NewAutomationBSTR("be\x00fore"))
	if err != nil { t.Fatal(err) }
	callerBSTR := newNativeEventUintptr()
	*callerBSTR, err = initial.TransferToVariant()
	if err != nil { t.Fatal(err) }
	defer func() {
		if *callerBSTR != 0 {
			if err := freeNativeAutomationBSTRCall(*callerBSTR); err != nil { t.Error(err) }
		}
	}()

	sink, err := NewNativeAutomationEventSink(func(call NativeAutomationEventCall) error {
		if len(call.Arguments) != 1 { t.Fatalf("argument count=%d want=1", len(call.Arguments)) }
		argument := call.Arguments[0]
		if !argument.ByReference || argument.Reference == nil { t.Fatal("expected BSTR ByRef reference") }
		text, err := argument.Value.Text()
		if err != nil { return err }
		if text != "be\x00fore" { t.Fatalf("initial BSTR=%q want embedded-NUL payload", text) }
		return argument.Reference.Write(String("after\x00tail"))
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()

	argument := newNativeEventVARIANT()
	argument.vt = uint16(AutomationVTBSTR | AutomationVTByRef)
	binary.LittleEndian.PutUint64(argument.unionBytes()[:8], uint64(uintptr(unsafe.Pointer(callerBSTR))))
	params := nativeEventDISPPARAMS{Args: uintptr(unsafe.Pointer(argument)), ArgCount: 1}
	nullIID := nativeCOMGUID{}
	hr := nativeEventInvoke(sink.Pointer(), 13, uintptr(unsafe.Pointer(&nullIID)), 0, 1, uintptr(unsafe.Pointer(&params)), 0, 0, 0)
	if hr != nativeCOMSOK { t.Fatalf("Invoke HRESULT=%#x", hr) }

	length, _, _ := nativeEventSysStringLen.Call(*callerBSTR)
	units := make([]uint16, int(length))
	if length != 0 { copy(units, unsafe.Slice((*uint16)(unsafe.Pointer(*callerBSTR)), int(length))) }
	if got := (AutomationBSTR{Units: units}).String(); got != "after\x00tail" {
		t.Fatalf("caller BSTR=%q want embedded-NUL payload", got)
	}
}

func TestNativeAutomationEventSinkByRefI4AndAliasIdentity(t *testing.T) {
	callerValue := newNativeEventInt32()
	*callerValue = 41
	var identities []any
	sink, err := NewNativeAutomationEventSink(func(call NativeAutomationEventCall) error {
		if len(call.Arguments)!=2 { t.Fatalf("argument count=%d want=2",len(call.Arguments)) }
		for _, argument := range call.Arguments {
			if !argument.ByReference || argument.Reference==nil { t.Fatal("expected ByRef argument") }
			identities=append(identities,argument.Reference.(DispatchReferenceIdentity).DispatchReferenceIdentity())
		}
		return call.Arguments[0].Reference.Write(Long(42))
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()
	first,second := newNativeEventVARIANT(),newNativeEventVARIANT()
	first.vt=uint16(AutomationVTI4|AutomationVTByRef)
	second.vt=uint16(AutomationVTI4|AutomationVTByRef)
	target:=uintptr(unsafe.Pointer(callerValue))
	binary.LittleEndian.PutUint64(first.unionBytes()[:8],uint64(target))
	binary.LittleEndian.PutUint64(second.unionBytes()[:8],uint64(target))
	args:=[]*nativeVARIANTARGLayout{first,second}
	params:=nativeEventDISPPARAMS{Args:uintptr(unsafe.Pointer(args[0])),ArgCount:2}
	nullIID:=nativeCOMGUID{}
	hr:=nativeEventInvoke(sink.Pointer(),12,uintptr(unsafe.Pointer(&nullIID)),0,1,uintptr(unsafe.Pointer(&params)),0,0,0)
	if hr!=nativeCOMSOK { t.Fatalf("Invoke HRESULT=%#x",hr) }
	if *callerValue!=42 { t.Fatalf("caller LONG=%d want=42",*callerValue) }
	if len(identities)!=2 || identities[0]!=identities[1] { t.Fatalf("aliased ByRef identities=%v",identities) }
}

func TestNativeAutomationEventSinkByRefWritesStayWithinCallerStorage(t *testing.T) {
	guarded := newNativeEventGuarded()
	sink, err := NewNativeAutomationEventSink(func(call NativeAutomationEventCall) error {
		return call.Arguments[0].Reference.Write(Boolean(true))
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()
	argument := newNativeEventVARIANT()
	argument.vt=uint16(AutomationVTBool|AutomationVTByRef)
	binary.LittleEndian.PutUint64(argument.unionBytes()[:8],uint64(uintptr(unsafe.Pointer(&guarded.value))))
	params:=nativeEventDISPPARAMS{Args:uintptr(unsafe.Pointer(argument)),ArgCount:1}
	nullIID:=nativeCOMGUID{}
	hr:=nativeEventInvoke(sink.Pointer(),2,uintptr(unsafe.Pointer(&nullIID)),0,1,uintptr(unsafe.Pointer(&params)),0,0,0)
	if hr!=nativeCOMSOK { t.Fatalf("Invoke HRESULT=%#x",hr) }
	if guarded.value!=-1 || guarded.sentinel!=0x1234 { t.Fatalf("guarded storage after writeback=%+v",*guarded) }
}


func TestNativeAutomationEventDateAndDecimalRoundTrips(t *testing.T) {
	dates := []time.Time{
		time.Date(1899, time.December, 29, 6, 0, 0, 0, time.UTC),
		time.Date(1899, time.December, 30, 6, 0, 0, 0, time.UTC),
		time.Date(2024, time.March, 5, 12, 34, 56, 789000000, time.UTC),
	}
	for _, want := range dates {
		encoded, err := automationTimeToOLEDate(want)
		if err != nil { t.Fatal(err) }
		got, err := automationOLEDateToTime(encoded)
		if err != nil { t.Fatal(err) }
		delta := got.Sub(want)
		if delta < 0 { delta = -delta }
		if delta > time.Microsecond { t.Fatalf("OLE DATE round trip got=%s want=%s delta=%s", got, want, delta) }
	}

	endpoints := []time.Time{
		time.Date(100, time.January, 1, 12, 0, 0, 0, time.UTC),
		time.Date(9999, time.December, 31, 18, 0, 0, 0, time.UTC),
	}
	for _, want := range endpoints {
		encoded, err := automationTimeToOLEDate(want)
		if err != nil { t.Fatal(err) }
		got, err := automationOLEDateToTime(encoded)
		if err != nil { t.Fatal(err) }
		delta := got.Sub(want)
		if delta < 0 { delta = -delta }
		if delta > time.Millisecond { t.Fatalf("OLE DATE endpoint round trip got=%s want=%s delta=%s", got, want, delta) }
	}

	var decimal [16]byte
	if err := writeNativeAutomationDecimal(unsafe.Pointer(&decimal[0]), "123.45"); err != nil { t.Fatal(err) }
	gotDecimal, err := readNativeAutomationDecimal(unsafe.Pointer(&decimal[0]))
	if err != nil { t.Fatal(err) }
	if gotDecimal != "2469/20" { t.Fatalf("DECIMAL round trip=%q want=2469/20", gotDecimal) }
}

func TestNativeAutomationEventByRefPromotedUnsignedWrites(t *testing.T) {
	uint16Target := newNativeEventUint16()
	uint16Ref, err := newNativeAutomationEventByRefReference(unsafe.Pointer(uint16Target), AutomationVTUI2)
	if err != nil { t.Fatal(err) }
	defer uint16Ref.close()
	if err := uint16Ref.Write(Long(65535)); err != nil { t.Fatal(err) }
	if *uint16Target != 65535 { t.Fatalf("VT_UI2 target=%d want=65535", *uint16Target) }
	if err := uint16Ref.Write(Long(65536)); err == nil { t.Fatal("expected VT_UI2 overflow to be rejected") }
	if *uint16Target != 65535 { t.Fatalf("VT_UI2 target changed after rejected write: %d", *uint16Target) }

	uint32Target := newNativeEventUint32()
	uint32Ref, err := newNativeAutomationEventByRefReference(unsafe.Pointer(uint32Target), AutomationVTUI4)
	if err != nil { t.Fatal(err) }
	defer uint32Ref.close()
	if err := uint32Ref.Write(LongLong(4294967295)); err != nil { t.Fatal(err) }
	if *uint32Target != ^uint32(0) { t.Fatalf("VT_UI4 target=%d want=%d", *uint32Target, ^uint32(0)) }
	if err := uint32Ref.Write(LongLong(4294967296)); err == nil { t.Fatal("expected VT_UI4 overflow to be rejected") }
	if *uint32Target != ^uint32(0) { t.Fatalf("VT_UI4 target changed after rejected write: %d", *uint32Target) }
}

func TestNativeAutomationEventByRefAliasesSynchronizeConcurrentAccess(t *testing.T) {
	var callerValue int32
	pointer := unsafe.Pointer(&callerValue)
	first, err := newNativeAutomationEventByRefReference(pointer, AutomationVTI4)
	if err != nil { t.Fatal(err) }
	second, err := newNativeAutomationEventByRefReference(pointer, AutomationVTI4)
	if err != nil { t.Fatal(err) }
	defer first.close()
	defer second.close()

	var workers sync.WaitGroup
	errors := make(chan error, 4)
	for worker, reference := range []*nativeAutomationEventByRefReference{first, second} {
		workers.Add(1)
		go func(worker int, reference *nativeAutomationEventByRefReference) {
			defer workers.Done()
			for i := 0; i < 1000; i++ {
				if err := reference.Write(Long(int32(worker*1000+i))); err != nil {
					errors <- err
					return
				}
				if _, err := reference.Read(); err != nil {
					errors <- err
					return
				}
			}
		}(worker, reference)
	}
	workers.Wait()
	close(errors)
	for err := range errors { t.Error(err) }
}

func TestNativeAutomationEventCallAdaptsToRuntimeEventContract(t *testing.T) {
	target := newNativeEventInt32()
	*target = 9
	sink,err:=NewNativeAutomationEventSink(func(call NativeAutomationEventCall) error {
		arguments,err:=call.AutomationArguments([]NativeAutomationEventParameter{{Name:"Cancel",Direction:"inout",ParameterType:"Boolean"}})
		if err!=nil { return err }
		if len(arguments)!=1 || arguments[0].Name!="Cancel" || !arguments[0].ByReference || arguments[0].Direction!="inout" {
			t.Fatalf("runtime event arguments=%+v",arguments)
		}
		return arguments[0].Reference.Write(Long(1))
	})
	if err!=nil { t.Fatal(err) }
	defer sink.Close()
	argument := newNativeEventVARIANT()
	argument.vt=uint16(AutomationVTI4|AutomationVTByRef)
	binary.LittleEndian.PutUint64(argument.unionBytes()[:8],uint64(uintptr(unsafe.Pointer(target))))
	params:=nativeEventDISPPARAMS{Args:uintptr(unsafe.Pointer(argument)),ArgCount:1}
	nullIID:=nativeCOMGUID{}
	hr:=nativeEventInvoke(sink.Pointer(),3,uintptr(unsafe.Pointer(&nullIID)),0,1,uintptr(unsafe.Pointer(&params)),0,0,0)
	if hr!=nativeCOMSOK { t.Fatalf("Invoke HRESULT=%#x",hr) }
	if *target!=1 { t.Fatalf("runtime event writeback=%d want=1",*target) }
}
func TestNativeAutomationEventSinkAddRefRejectsReferenceCountOverflow(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	pointer := sink.Pointer()
	state := nativeEventState(pointer)
	if state == nil { t.Fatal("event sink missing from registry") }
	state.refs.Store(^uint32(0))
	if got := nativeEventAddRef(pointer); got != 0 {
		t.Fatalf("AddRef at saturated reference count=%d; want 0", got)
	}
	// Restore the single owner reference so normal Close can release the test sink.
	state.refs.Store(1)
	if err := sink.Close(); err != nil { t.Fatalf("Close after overflow check: %v", err) }
	if nativeEventState(pointer) != nil { t.Fatal("event sink remains registered after Close") }
}

func TestNativeAutomationEventSinkInvokePinsSinkUntilHandlerReturns(t *testing.T) {
	started := make(chan struct{})
	releaseHandler := make(chan struct{})
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error {
		close(started)
		<-releaseHandler
		return nil
	})
	if err != nil { t.Fatal(err) }
	pointer := sink.Pointer()

	invokeDone := make(chan uintptr, 1)
	go func() {
		invokeDone <- nativeEventInvoke(pointer, 1, 0, 0, 1, 0, 0, 0, 0)
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Invoke handler did not start")
	}

	if err := sink.Close(); err != nil { t.Fatalf("Close during Invoke: %v", err) }
	state := nativeEventState(pointer)
	if state == nil {
		t.Fatal("sink was removed while Invoke still held its temporary reference")
	}
	if got := state.refs.Load(); got != 1 {
		t.Fatalf("references during in-flight Invoke = %d, want 1 temporary reference", got)
	}

	close(releaseHandler)
	select {
	case hr := <-invokeDone:
		if hr != nativeCOMSOK { t.Fatalf("Invoke HRESULT=%#x, want S_OK", hr) }
	case <-time.After(2 * time.Second):
		t.Fatal("Invoke did not return after handler was released")
	}
	if state := nativeEventState(pointer); state != nil {
		t.Fatalf("sink remained registered after Invoke released its final reference: refs=%d", state.refs.Load())
	}
}

func TestNativeAutomationEventGetIDsOfNamesMarksUnknownEntries(t *testing.T) {
	iid := NativeAutomationInterfaceID{Data1: 0x10203050, Data2: 0x1122, Data3: 0x3344, Data4: [8]byte{8,7,6,5,4,3,2,1}}
	sink, err := NewNativeAutomationEventSinkWithMetadata(iid, func(NativeAutomationEventCall) error { return nil }, []NativeAutomationEventMember{
		{Name: "BeforeSave", DISPID: 17, Parameters: []NativeAutomationEventParameter{{Name: "Cancel", DISPID: 1}}},
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()

	member := append(utf16.Encode([]rune("BeforeSave")), 0)
	unknown := append(utf16.Encode([]rune("NotAParameter")), 0)
	names := []unsafe.Pointer{unsafe.Pointer(&member[0]), unsafe.Pointer(&unknown[0])}
	ids := []int32{12345, 67890}
	nullIID := nativeCOMGUID{}
	hr := nativeEventGetIDsOfNames(sink.Pointer(), uintptr(unsafe.Pointer(&nullIID)),
		uintptr(unsafe.Pointer(&names[0])), uintptr(len(names)), 0, uintptr(unsafe.Pointer(&ids[0])))
	if hr != nativeCOMDispEUnknownName { t.Fatalf("GetIDsOfNames HRESULT=%#x want=%#x", hr, nativeCOMDispEUnknownName) }
	if ids[0] != 17 || ids[1] != -1 {
		t.Fatalf("partial name resolution DISPIDs=%v, want [17 -1]", ids)
	}
}

func TestNativeAutomationEventCallNormalizesDispEParamNotFound(t *testing.T) {
	missing := NativeAutomationEventArgument{VARTYPE: AutomationVTError}
	binary.LittleEndian.PutUint32(missing.Scalar[:4], uint32(nativeCOMDispEParamNotFound))

	parameters := []NativeAutomationEventParameter{
		{Name: "OptionalMissing", DISPID: 1, Optional: true},
		{Name: "OptionalDefault", DISPID: 2, Optional: true, HasDefault: true, Default: Long(23)},
	}
	call := NativeAutomationEventCall{DISPID: 92, Arguments: []NativeAutomationEventArgument{missing, missing}}
	arguments, err := call.AutomationArguments(parameters)
	if err != nil { t.Fatal(err) }
	if !arguments[0].Missing || arguments[0].Value.Kind() != MissingKind {
		t.Fatalf("DISP_E_PARAMNOTFOUND without default = %+v, want Missing", arguments[0])
	}
	if arguments[1].Missing { t.Fatalf("DISP_E_PARAMNOTFOUND with default marked Missing: %+v", arguments[1]) }
	if got, _ := arguments[1].Value.Int64(); got != 23 {
		t.Fatalf("default value=%d, want 23", got)
	}

	if _, err := (NativeAutomationEventCall{DISPID: 92, Arguments: []NativeAutomationEventArgument{missing}}).
		AutomationArguments([]NativeAutomationEventParameter{{Name: "Required", DISPID: 1}}); err == nil {
		t.Fatal("required parameter accepted DISP_E_PARAMNOTFOUND")
	}
}


func TestNativeAutomationEventExceptionInfoOwnsDescriptionBSTR(t *testing.T) {
	if got := unsafe.Sizeof(nativeEventEXCEPINFO{}); got != 64 { t.Fatalf("EXCEPINFO size=%d want=64", got) }
	if got := unsafe.Offsetof(nativeEventEXCEPINFO{}.Source); got != 8 { t.Fatalf("EXCEPINFO Source offset=%d want=8", got) }
	if got := unsafe.Offsetof(nativeEventEXCEPINFO{}.Description); got != 16 { t.Fatalf("EXCEPINFO Description offset=%d want=16", got) }
	if got := unsafe.Offsetof(nativeEventEXCEPINFO{}.HelpFile); got != 24 { t.Fatalf("EXCEPINFO HelpFile offset=%d want=24", got) }
	info := newNativeEventEXCEPINFO()
	cause := errors.New("event callback conversion failed")
	nativeEventSetExceptionInfoFromError(uintptr(unsafe.Pointer(info)), cause)
	if uint32(info.Scode) != uint32(nativeCOMEFail) {
		t.Fatalf("EXCEPINFO.scode=%#x want=%#x", uint32(info.Scode), uint32(nativeCOMEFail))
	}
	if info.Description == nil {
		t.Fatal("EXCEPINFO.description was not allocated")
	}
	defer nativeEventSysFreeString.Call(uintptr(info.Description))
	length, _, _ := nativeEventSysStringLen.Call(uintptr(info.Description))
	if length == 0 || length > 1<<16 {
		t.Fatalf("EXCEPINFO.description length=%d", length)
	}
	description := string(utf16.Decode(unsafe.Slice((*uint16)(info.Description), int(length))))
	if !strings.Contains(description, cause.Error()) {
		t.Fatalf("EXCEPINFO.description=%q does not preserve callback error %q", description, cause)
	}
	if info.Source != nil || info.HelpFile != nil || info.HelpContext != 0 {
		t.Fatalf("unexpected optional EXCEPINFO fields: %+v", info)
	}
}


func TestNativeAutomationEventExceptionInfoPreservesTypedMetadata(t *testing.T) {
	cause := &AutomationExceptionError{Info: AutomationExceptionInfo{
		WCode: 438,
		SCODE: int32(-2147352573),
		InvokeHRESULT: int32(-2147352567),
		Description: "Object does not support this event operation",
		Source: "Fixture.Widget",
		HelpFile: "widget.chm",
		HelpContext: 73,
	}}
	info := newNativeEventEXCEPINFO()
	nativeEventSetExceptionInfoFromError(uintptr(unsafe.Pointer(info)), cause)
	if info.WCode != cause.Info.WCode {
		t.Fatalf("EXCEPINFO.wCode=%d want=%d", info.WCode, cause.Info.WCode)
	}
	if info.Scode != cause.Info.SCODE {
		t.Fatalf("EXCEPINFO.scode=%#x want=%#x", uint32(info.Scode), uint32(cause.Info.SCODE))
	}
	if info.HelpContext != uint32(cause.Info.HelpContext) {
		t.Fatalf("EXCEPINFO.dwHelpContext=%d want=%d", info.HelpContext, cause.Info.HelpContext)
	}
	readBSTR := func(pointer unsafe.Pointer) string {
		if pointer == nil { return "" }
		length, _, _ := nativeEventSysStringLen.Call(uintptr(pointer))
		if length > 1<<16 { t.Fatalf("unexpected EXCEPINFO BSTR length %d", length) }
		return string(utf16.Decode(unsafe.Slice((*uint16)(pointer), int(length))))
	}
	for _, pointer := range []unsafe.Pointer{info.Description, info.Source, info.HelpFile} {
		if pointer != nil { defer nativeEventSysFreeString.Call(uintptr(pointer)) }
	}
	if got := readBSTR(info.Description); got != cause.Info.Description {
		t.Fatalf("EXCEPINFO.description=%q want=%q", got, cause.Info.Description)
	}
	if got := readBSTR(info.Source); got != cause.Info.Source {
		t.Fatalf("EXCEPINFO.source=%q want=%q", got, cause.Info.Source)
	}
	if got := readBSTR(info.HelpFile); got != cause.Info.HelpFile {
		t.Fatalf("EXCEPINFO.helpFile=%q want=%q", got, cause.Info.HelpFile)
	}
}


func TestNativeAutomationEventExceptionInfoRollsBackPartialBSTRAllocation(t *testing.T) {
	oldAllocate := nativeEventAllocateBSTRForException
	oldFree := nativeEventFreeBSTRForException
	t.Cleanup(func() {
		nativeEventAllocateBSTRForException = oldAllocate
		nativeEventFreeBSTRForException = oldFree
	})
	allocations := 0
	nativeEventAllocateBSTRForException = func(value string) uintptr {
		allocations++
		if allocations == 1 { return 0x1111 }
		return 0 // deterministic failure on the second BSTR
	}
	var freed []uintptr
	nativeEventFreeBSTRForException = func(pointer uintptr) error { freed = append(freed, pointer); return nil }

	info := newNativeEventEXCEPINFO()
	err := NewHostError(438, "member unavailable", "Fixture.Widget", "widget.chm", 73, nil)
	hr := nativeEventSetExceptionInfoFromError(uintptr(unsafe.Pointer(info)), err)
	if hr != nativeCOMEOutOfMemory {
		t.Fatalf("EXCEPINFO export HRESULT=%#x want=%#x", hr, nativeCOMEOutOfMemory)
	}
	if allocations != 2 { t.Fatalf("BSTR allocation attempts=%d want=2", allocations) }
	if !reflect.DeepEqual(freed, []uintptr{0x1111}) {
		t.Fatalf("freed BSTR pointers=%#v want [0x1111]", freed)
	}
	if info.Source != nil || info.HelpFile != nil || info.Description != nil {
		t.Fatalf("partially initialized EXCEPINFO retained BSTRs: %+v", info)
	}
	if info.Scode != int32(-2147024882) {
		t.Fatalf("EXCEPINFO.scode=%#x want=%#x", uint32(info.Scode), uint32(nativeCOMEOutOfMemory))
	}
}


func TestNativeAutomationEventExceptionBSTRRollbackRetainsFailedFreeForRetry(t *testing.T) {
	oldFree := nativeEventFreeBSTRForException
	t.Cleanup(func() { nativeEventFreeBSTRForException = oldFree })
	if err := nativeEventRetryPendingExceptionBSTRCleanup(); err != nil {
		t.Fatalf("clear pending cleanup before test: %v", err)
	}

	const first = uintptr(0x3111)
	const second = uintptr(0x3222)
	var attempts []uintptr
	panicCause := errors.New("injected Event Sink SysFreeString panic")
	nativeEventFreeBSTRForException = func(pointer uintptr) error {
		attempts = append(attempts, pointer)
		if pointer == second && len(attempts) == 1 {
			panic(panicCause)
		}
		return nil
	}

	err := nativeEventReleaseExceptionBSTRs([]uintptr{first, second})
	if !errors.Is(err, panicCause) {
		t.Fatalf("partial EXCEPINFO cleanup error = %v, want injected panic", err)
	}
	if len(attempts) != 2 || attempts[0] != second || attempts[1] != first {
		t.Fatalf("initial cleanup attempts = %#v, want reverse-order [%#x %#x]", attempts, second, first)
	}
	nativeEventPendingExceptionBSTRCleanup.mu.Lock()
	pendingScopes := len(nativeEventPendingExceptionBSTRCleanup.scopes)
	pendingResources := 0
	for _, scope := range nativeEventPendingExceptionBSTRCleanup.scopes {
		pendingResources += scope.Status().OwnedResources
	}
	nativeEventPendingExceptionBSTRCleanup.mu.Unlock()
	if pendingScopes != 1 || pendingResources != 1 {
		t.Fatalf("retained cleanup scopes/resources = %d/%d, want 1/1", pendingScopes, pendingResources)
	}

	if err := nativeEventRetryPendingExceptionBSTRCleanup(); err != nil {
		t.Fatalf("retry pending Event Sink BSTR cleanup: %v", err)
	}
	if len(attempts) != 3 || attempts[2] != second {
		t.Fatalf("attempts after retry = %#v, want only pending pointer %#x retried", attempts, second)
	}
	nativeEventPendingExceptionBSTRCleanup.mu.Lock()
	pendingScopes = len(nativeEventPendingExceptionBSTRCleanup.scopes)
	nativeEventPendingExceptionBSTRCleanup.mu.Unlock()
	if pendingScopes != 0 {
		t.Fatalf("pending cleanup scopes after retry = %d, want 0", pendingScopes)
	}
}


func TestNativeAutomationEventExceptionInfoRollsBackAtEveryBSTRAllocationBoundary(t *testing.T) {
	oldAllocate := nativeEventAllocateBSTRForException
	oldFree := nativeEventFreeBSTRForException
	t.Cleanup(func() {
		nativeEventAllocateBSTRForException = oldAllocate
		nativeEventFreeBSTRForException = oldFree
	})

	for failAt := 1; failAt <= 3; failAt++ {
		t.Run(fmt.Sprintf("failure_%d", failAt), func(t *testing.T) {
			attempts := 0
			nativeEventAllocateBSTRForException = func(string) uintptr {
				attempts++
				if attempts == failAt { return 0 }
				return uintptr(0x2000 + attempts)
			}
			var freed []uintptr
			nativeEventFreeBSTRForException = func(pointer uintptr) error { freed = append(freed, pointer); return nil }

			info := newNativeEventEXCEPINFO()
			err := NewHostError(438, "member unavailable", "Fixture.Widget", "widget.chm", 73, nil)
			hr := nativeEventSetExceptionInfoFromError(uintptr(unsafe.Pointer(info)), err)
			if hr != nativeCOMEOutOfMemory {
				t.Fatalf("export HRESULT=%#x want=%#x", hr, nativeCOMEOutOfMemory)
			}
			if attempts != failAt {
				t.Fatalf("allocation attempts=%d want=%d", attempts, failAt)
			}
			// AutomationResourceScope releases independent BSTRs in
			// reverse acquisition order (LIFO) during rollback.
			var wantFreed []uintptr
			for i := failAt - 2; i >= 0; i-- {
				wantFreed = append(wantFreed, uintptr(0x2001+i))
			}
			if !reflect.DeepEqual(freed, wantFreed) {
				t.Fatalf("freed pointers=%#v want=%#v", freed, wantFreed)
			}
			if info.Source != nil || info.HelpFile != nil || info.Description != nil {
				t.Fatalf("EXCEPINFO retained a partially allocated BSTR: %+v", info)
			}
			if got := uint32(info.Scode); got != uint32(nativeCOMEOutOfMemory) {
				t.Fatalf("SCODE=%#x want=%#x", got, uint32(nativeCOMEOutOfMemory))
			}
		})
	}
}

func TestNativeAutomationEventByRefVariantClearPanicPreservesCallerAndCleansReplacement(t *testing.T) {
	caller := newNativeEventVARIANT()
	if err := populateNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTBSTR, Value: "before"}, caller); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if hr := variantClearCall(unsafe.Pointer(caller)); int32(uint32(hr)) < 0 {
			t.Errorf("VariantClear caller VARIANT HRESULT=%#x", uint32(hr))
		}
	}()

	reference, err := newNativeAutomationEventByRefReference(unsafe.Pointer(caller), AutomationVTVariant)
	if err != nil { t.Fatal(err) }
	original := variantClearCall
	defer func() { variantClearCall = original }()
	calls := 0
	cause := errors.New("injected event ByRef VariantClear panic")
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		calls++
		if calls == 1 { panic(cause) }
		return original(pointer)
	}
	err = reference.Write(Long(1234))
	var panicErr *NativeAutomationCallbackPanicError
	if !errors.As(err, &panicErr) { t.Fatalf("Write error %T %v; want callback panic error", err, err) }
	if !errors.Is(err, cause) { t.Fatalf("Write error %v does not unwrap panic cause", err) }
	if AutomationVARTYPE(caller.vt) != AutomationVTBSTR {
		t.Fatalf("caller VARIANT changed after failed clear: VARTYPE=%#x", caller.vt)
	}
	variantClearCall = original
	if err := reference.Write(Long(1234)); err != nil { t.Fatalf("Write retry: %v", err) }
	if AutomationVARTYPE(caller.vt) != AutomationVTI4 {
		t.Fatalf("caller VARIANT VARTYPE=%#x, want VT_I4", caller.vt)
	}
	if got := int32(binary.LittleEndian.Uint32(caller.unionBytes()[:4])); got != 1234 {
		t.Fatalf("caller LONG=%d, want 1234", got)
	}
}


func TestNativeAutomationEventByRefVariantReplacementCleanupRetriesOnReferenceClose(t *testing.T) {
	caller := newNativeEventVARIANT()
	if err := populateNativeAutomationVariantArg(AutomationValue{VARTYPE: AutomationVTBSTR, Value: "preserve-on-clear-failure"}, caller); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if hr := variantClearCall(unsafe.Pointer(caller)); int32(uint32(hr)) < 0 {
			t.Errorf("VariantClear caller VARIANT HRESULT=%#x", uint32(hr))
		}
	}()

	reference, err := newNativeAutomationEventByRefReference(unsafe.Pointer(caller), AutomationVTVariant)
	if err != nil {
		t.Fatal(err)
	}
	original := variantClearCall
	defer func() { variantClearCall = original }()
	calls := 0
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		calls++
		if calls <= 3 {
			return uintptr(uint32(0x80004005)) // E_FAIL: old value, immediate cleanup, scope retry.
		}
		return original(pointer)
	}

	if err := reference.Write(Long(5678)); err == nil {
		t.Fatal("Write succeeded despite old-value and replacement cleanup failures")
	}
	if calls != 3 {
		t.Fatalf("VariantClear calls after failed Write=%d, want 3", calls)
	}
	if AutomationVARTYPE(caller.vt) != AutomationVTBSTR {
		t.Fatalf("caller VARIANT changed after failed replacement: VARTYPE=%#x", caller.vt)
	}
	length, _, _ := nativeEventSysStringLen.Call(uintptr(binary.LittleEndian.Uint64(caller.unionBytes())))
	units := make([]uint16, int(length))
	if length != 0 {
		copy(units, unsafe.Slice((*uint16)(unsafe.Pointer(uintptr(binary.LittleEndian.Uint64(caller.unionBytes())))), int(length)))
	}
	if got := (AutomationBSTR{Units: units}).String(); got != "preserve-on-clear-failure" {
		t.Fatalf("caller BSTR=%q, want original value", got)
	}

	if err := reference.close(); err != nil {
		t.Fatalf("reference close did not retry retained replacement cleanup: %v", err)
	}
	if calls != 4 {
		t.Fatalf("VariantClear calls after reference close=%d, want fourth attempt to succeed", calls)
	}
}

func TestNativeAutomationEventSinkInvokePanicReleasesTemporaryReferenceAfterClose(t *testing.T) {
	started := make(chan struct{})
	releaseHandler := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseHandler) }) }
	defer release()
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error {
		close(started)
		<-releaseHandler
		panic("simulated in-flight event panic")
	})
	if err != nil {
		t.Fatal(err)
	}
	pointer := sink.Pointer()

	type invokeResult struct {
		hr uintptr
		exception *nativeEventEXCEPINFO
	}
	invokeDone := make(chan invokeResult, 1)
	go func() {
		exception := newNativeEventEXCEPINFO()
		nullIID := nativeCOMGUID{}
		hr := nativeEventInvoke(pointer, 27, uintptr(unsafe.Pointer(&nullIID)), 0, 1, 0, 0, uintptr(unsafe.Pointer(exception)), 0)
		invokeDone <- invokeResult{hr: hr, exception: exception}
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Invoke handler did not start")
	}

	if err := sink.Close(); err != nil {
		t.Fatalf("Close during in-flight panicking Invoke: %v", err)
	}
	state := nativeEventState(pointer)
	if state == nil {
		t.Fatal("sink was removed before the in-flight Invoke released its temporary reference")
	}
	if got := state.refs.Load(); got != 1 {
		t.Fatalf("references during in-flight Invoke = %d, want one temporary reference", got)
	}

	release()
	select {
	case result := <-invokeDone:
		if result.hr != nativeCOMEFail {
			t.Fatalf("Invoke HRESULT=%#x, want E_FAIL after handler panic", result.hr)
		}
		if result.exception.Description == nil {
			t.Fatal("panic did not populate EXCEPINFO description")
		}
		length, _, _ := nativeEventSysStringLen.Call(uintptr(result.exception.Description))
		description := string(utf16.Decode(unsafe.Slice((*uint16)(result.exception.Description), int(length))))
		nativeEventSysFreeString.Call(uintptr(result.exception.Description))
		if !strings.Contains(description, "simulated in-flight event panic") {
			t.Fatalf("panic EXCEPINFO description=%q", description)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Invoke did not unwind after handler panic")
	}
	if state := nativeEventState(pointer); state != nil {
		t.Fatalf("sink remained registered after panic released final reference: refs=%d", state.refs.Load())
	}
}


func TestNativeAutomationEventSinkInvokeErrorReleasesTemporaryReferenceAfterClose(t *testing.T) {
	started := make(chan struct{})
	releaseHandler := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseHandler) }) }
	defer release()
	handlerErr := errors.New("simulated in-flight event handler failure")
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error {
		close(started)
		<-releaseHandler
		return handlerErr
	})
	if err != nil {
		t.Fatal(err)
	}
	pointer := sink.Pointer()

	type invokeResult struct {
		hr uintptr
		exception *nativeEventEXCEPINFO
	}
	invokeDone := make(chan invokeResult, 1)
	go func() {
		exception := newNativeEventEXCEPINFO()
		nullIID := nativeCOMGUID{}
		hr := nativeEventInvoke(pointer, 28, uintptr(unsafe.Pointer(&nullIID)), 0, 1, 0, 0, uintptr(unsafe.Pointer(exception)), 0)
		invokeDone <- invokeResult{hr: hr, exception: exception}
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Invoke handler did not start")
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("Close during in-flight failed Invoke: %v", err)
	}
	state := nativeEventState(pointer)
	if state == nil || state.refs.Load() != 1 {
		if state == nil {
			t.Fatal("sink removed while Invoke still held its temporary reference")
		}
		t.Fatalf("references during in-flight Invoke=%d want=1", state.refs.Load())
	}

	release()
	select {
	case result := <-invokeDone:
		if result.hr != nativeCOMEFail {
			t.Fatalf("Invoke HRESULT=%#x want E_FAIL", result.hr)
		}
		if result.exception.Description == nil {
			t.Fatal("handler error did not populate EXCEPINFO description")
		}
		length, _, _ := nativeEventSysStringLen.Call(uintptr(result.exception.Description))
		description := string(utf16.Decode(unsafe.Slice((*uint16)(result.exception.Description), int(length))))
		nativeEventSysFreeString.Call(uintptr(result.exception.Description))
		if !strings.Contains(description, handlerErr.Error()) {
			t.Fatalf("EXCEPINFO description=%q want handler error %q", description, handlerErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Invoke did not return after handler error")
	}
	if state := nativeEventState(pointer); state != nil {
		t.Fatalf("sink remained registered after handler error released final reference: refs=%d", state.refs.Load())
	}
}


func TestNativeAutomationEventByRefCleanupFailureIsRetainedAndRetriedOnSTA(t *testing.T) {
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("pre-existing pending event ByRef cleanup count=%d", got)
	}
	var calls atomic.Int32
	scope := &AutomationResourceScope{}
	if _, err := scope.Own(func() error {
		if calls.Add(1) == 1 { return errors.New("injected first Release failure") }
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	apartment, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	defer apartment.Close()
	reference := &nativeAutomationEventByRefReference{active: true, apartment: apartment}
	reference.retainScope(scope)
	if err := reference.close(); err == nil || !strings.Contains(err.Error(), "injected first Release failure") {
		t.Fatalf("first ByRef close error=%v; want injected Release failure", err)
	}
	enqueueNativeAutomationEventByRefCleanup(reference)
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 1 {
		t.Fatalf("pending cleanup count=%d; want 1", got)
	}
	otherApartment, err := NewNativeAutomationSTA()
	if err != nil { t.Fatal(err) }
	defer otherApartment.Close()
	if err := RetryNativeAutomationEventByRefCleanup(otherApartment); err != nil {
		t.Fatalf("retry on unrelated STA: %v", err)
	}
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 1 {
		t.Fatalf("unrelated STA consumed pending cleanup; count=%d", got)
	}

	if err := RetryNativeAutomationEventByRefCleanup(apartment); err != nil {
		t.Fatalf("retry pending ByRef cleanup on owning STA: %v", err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("resource Release attempts=%d; want 2", got)
	}
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("pending cleanup count after retry=%d; want 0", got)
	}
}


func TestNativeAutomationEventByRefSnapshotFailureReturnsLeaseForFinalCleanup(t *testing.T) {
	// A NULL SAFEARRAY is a valid (unallocated) VT_ARRAY value, so inject a
	// descriptor failure instead: the read must fail after the reference has
	// been constructed, and the lease must still be handed back to the caller.
	originalDim := safeArrayGetDimCall
	defer func() { safeArrayGetDimCall = originalDim }()
	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 0, 1 }

	arrayPointer := newNativeEventUintptr()
	*arrayPointer = 0xCAFE
	argument := newNativeEventVARIANT()
	argument.vt = uint16(AutomationVTArray | AutomationVTVariant | AutomationVTByRef)
	binary.LittleEndian.PutUint64(argument.unionBytes()[:8], uint64(uintptr(unsafe.Pointer(arrayPointer))))

	_, reference, err := copyNativeAutomationEventByRefArgument(unsafe.Pointer(argument))
	if err == nil {
		t.Fatal("copyNativeAutomationEventByRefArgument succeeded despite a SAFEARRAY descriptor failure")
	}
	if reference == nil {
		t.Fatal("snapshot conversion error discarded the ByRef lease; Invoke must retain it for final cleanup")
	}
	if err := reference.close(); err != nil {
		t.Fatalf("close retained ByRef lease after snapshot failure: %v", err)
	}
	if reference.active || reference.pointer != nil {
		t.Fatal("ByRef lease remained active after final cleanup")
	}
}


func TestNativeAutomationEventByRefPartialSafeArrayDecodeRetainsFailedInterfaceRelease(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	oldAddRef, oldRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
		nativeCOMAddRefCall, nativeCOMReleaseCall = oldAddRef, oldRelease
	}()

	// Fake IDispatch object with the IUnknown vtable slots used by the
	// reference wrapper. The SAFEARRAY owns the initial reference.
	var vtable [3]uintptr
	var object [2]uintptr
	object[0] = uintptr(unsafe.Pointer(&vtable[0]))
	interfacePointer := uintptr(unsafe.Pointer(&object[0]))
	vtable[1], vtable[2] = 1, 2
	refCount := 1
	addRefCalls, releaseCalls := 0, 0
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if function != 1 || pointer != interfacePointer {
			t.Fatalf("unexpected AddRef function=%#x pointer=%#x", function, pointer)
		}
		addRefCalls++
		refCount++
		return uintptr(refCount)
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 2 || pointer != interfacePointer {
			t.Fatalf("unexpected Release function=%#x pointer=%#x", function, pointer)
		}
		releaseCalls++
		if releaseCalls == 1 {
			panic(errors.New("injected first interface Release failure"))
		}
		refCount--
		if refCount < 0 {
			t.Fatalf("COM reference count underflow: %d", refCount)
		}
	}

	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 1
		return 0
	}
	getCalls := 0
	safeArrayGetElementCall = func(_ uintptr, indices, output unsafe.Pointer) uintptr {
		index := *(*int32)(indices)
		layout := (*nativeVARIANTARGLayout)(output)
		getCalls++
		if index == 0 {
			// First element decodes and acquires an independent interface lease.
			refCount++ // SafeArrayGetElement's temporary VARIANT reference
			layout.vt = uint16(AutomationVTDispatch)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(interfacePointer))
			return 0
		}
		// Force a later element failure after the first lease was acquired.
		layout.vt = 0x7fff
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(pointer)
		if AutomationVARTYPE(layout.vt) == AutomationVTDispatch {
			refCount-- // clear SafeArrayGetElement's temporary VARIANT copy
		}
		*layout = nativeVARIANTARGLayout{}
		return 0
	}

	// Model a native VT_ARRAY|VT_VARIANT|VT_BYREF argument whose target
	// points to the fake SAFEARRAY descriptor.
	arrayPointer := uintptr(0xCAFE)
	var nativeArgument nativeVARIANTARGLayout
	nativeArgument.vt = uint16(AutomationVTArray | AutomationVTVariant | AutomationVTByRef)
	binary.LittleEndian.PutUint64(nativeArgument.unionBytes(), uint64(uintptr(unsafe.Pointer(&arrayPointer))))

	_, reference, decodeErr := copyNativeAutomationEventByRefArgument(unsafe.Pointer(&nativeArgument))
	if decodeErr == nil {
		t.Fatal("expected second SAFEARRAY element to fail decoding")
	}
	if reference == nil {
		t.Fatal("ByRef reference was discarded after partial SAFEARRAY decode failure")
	}
	if addRefCalls != 1 || releaseCalls != 1 {
		t.Fatalf("interface lease calls before final cleanup: AddRef=%d Release=%d, want 1 each", addRefCalls, releaseCalls)
	}
	if refCount != 3 {
		// The durable scope still owns the first element's temporary VARIANT
		// copy (SafeArrayGetElement's reference) alongside the source SAFEARRAY
		// reference and the declared decoded interface lease. Those temporaries
		// are cleared only when the scope closes, so they are still live here.
		t.Fatalf("COM references before retry=%d, want source + retained decoded interface + pending element copy", refCount)
	}
	if err := reference.close(); err != nil {
		t.Fatalf("close retained ByRef reference and retry partial decode cleanup: %v", err)
	}
	if releaseCalls != 2 || refCount != 1 {
		t.Fatalf("after retry: Release calls=%d refs=%d, want 2 calls and source reference only", releaseCalls, refCount)
	}
	if getCalls != 2 {
		t.Fatalf("SafeArrayGetElement calls=%d, want 2", getCalls)
	}
	if err := reference.close(); err != nil {
		t.Fatalf("idempotent ByRef reference close: %v", err)
	}
	if releaseCalls != 2 || refCount != 1 {
		t.Fatalf("idempotent close changed ownership: releases=%d refs=%d", releaseCalls, refCount)
	}
}


func TestNativeAutomationEventInvokePartialByRefSafeArrayFailureQueuesOwningSTACleanup(t *testing.T) {
	oldDim, oldLower, oldUpper := safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall
	oldGet, oldClear := safeArrayGetElementCall, variantClearCall
	oldAddRef, oldRelease := nativeCOMAddRefCall, nativeCOMReleaseCall
	defer func() {
		safeArrayGetDimCall, safeArrayGetLBoundCall, safeArrayGetUBoundCall = oldDim, oldLower, oldUpper
		safeArrayGetElementCall, variantClearCall = oldGet, oldClear
		nativeCOMAddRefCall, nativeCOMReleaseCall = oldAddRef, oldRelease
	}()

	var vtable [3]uintptr
	var object [2]uintptr
	object[0] = uintptr(unsafe.Pointer(&vtable[0]))
	interfacePointer := uintptr(unsafe.Pointer(&object[0]))
	vtable[1], vtable[2] = 1, 2
	refCount, addRefCalls, releaseCalls := 1, 0, 0
	var owningApartment *NativeAutomationSTA
	var releaseOnSTA []bool
	nativeCOMAddRefCall = func(function, pointer uintptr) uintptr {
		if function != 1 || pointer != interfacePointer { t.Fatalf("unexpected AddRef function=%#x pointer=%#x", function, pointer) }
		addRefCalls++
		refCount++
		return uintptr(refCount)
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if function != 2 || pointer != interfacePointer { t.Fatalf("unexpected Release function=%#x pointer=%#x", function, pointer) }
		releaseCalls++
		releaseOnSTA = append(releaseOnSTA, owningApartment != nil && owningApartment.currentThread())
		// The first failure comes from partial-snapshot rollback. The second
		// comes from Invoke's deferred scope close. The owning-STA retry succeeds.
		if releaseCalls <= 2 { panic(errors.New("injected transient IDispatch::Release failure")) }
		refCount--
		if refCount < 0 { t.Fatalf("COM reference count underflow: %d", refCount) }
	}

	safeArrayGetDimCall = func(uintptr) (uintptr, uintptr) { return 1, 0 }
	safeArrayGetLBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 0
		return 0
	}
	safeArrayGetUBoundCall = func(_ uintptr, _ uintptr, output unsafe.Pointer) uintptr {
		*(*int32)(output) = 1
		return 0
	}
	safeArrayGetElementCall = func(_ uintptr, indices, output unsafe.Pointer) uintptr {
		index := *(*int32)(indices)
		layout := (*nativeVARIANTARGLayout)(output)
		if index == 0 {
			refCount++ // SafeArrayGetElement temporary VARIANT owns one reference.
			layout.vt = uint16(AutomationVTDispatch)
			binary.LittleEndian.PutUint64(layout.unionBytes(), uint64(interfacePointer))
			return 0
		}
		layout.vt = 0x7fff
		return 0
	}
	variantClearCall = func(pointer unsafe.Pointer) uintptr {
		layout := (*nativeVARIANTARGLayout)(pointer)
		if AutomationVARTYPE(layout.vt) == AutomationVTDispatch { refCount-- }
		*layout = nativeVARIANTARGLayout{}
		return 0
	}

	arrayPointer := uintptr(0xCAFE)
	var nativeArgument nativeVARIANTARGLayout
	nativeArgument.vt = uint16(AutomationVTArray | AutomationVTVariant | AutomationVTByRef)
	binary.LittleEndian.PutUint64(nativeArgument.unionBytes(), uint64(uintptr(unsafe.Pointer(&arrayPointer))))
	params := nativeEventDISPPARAMS{Args: uintptr(unsafe.Pointer(&nativeArgument)), ArgCount: 1}
	var nullIID nativeCOMGUID
	var argErr uint32
	var handlerCalls atomic.Int32
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error {
		handlerCalls.Add(1)
		return nil
	})
	if err != nil { t.Fatal(err) }
	defer sink.Close()

	apartment, err := NewNativeAutomationSTA()
	if err != nil { t.Fatalf("start owning STA: %v", err) }
	defer apartment.Close()
	owningApartment = apartment
	state := nativeEventState(sink.Pointer())
	if state == nil { t.Fatal("event sink state is not registered") }
	state.apartment = apartment

	var hr uintptr
	if err := apartment.Do(func() error {
		hr = nativeEventInvoke(sink.Pointer(), 77, uintptr(unsafe.Pointer(&nullIID)), 0, 1,
			uintptr(unsafe.Pointer(&params)), 0, 0, uintptr(unsafe.Pointer(&argErr)))
		return nil
	}); err != nil { t.Fatalf("invoke on owning STA: %v", err) }
	if hr != nativeCOMEFail {
		t.Fatalf("Invoke HRESULT=%#x, want E_FAIL because cleanup also failed", hr)
	}
	if argErr != 0 { t.Fatalf("argument error index=%d, want 0", argErr) }
	if handlerCalls.Load() != 0 { t.Fatalf("handler called %d times after argument snapshot failure", handlerCalls.Load()) }
	if addRefCalls != 1 || releaseCalls != 2 {
		t.Fatalf("before STA retry: AddRef=%d Release=%d, want 1 and 2", addRefCalls, releaseCalls)
	}
	if refCount != 2 { t.Fatalf("before STA retry COM refs=%d, want source + retained decoded lease", refCount) }
	nativeAutomationEventByRefCleanupQueue.Lock()
	queued := len(nativeAutomationEventByRefCleanupQueue.items)
	queuedApartment := (*NativeAutomationSTA)(nil)
	if queued != 0 { queuedApartment = nativeAutomationEventByRefCleanupQueue.items[0].apartment }
	nativeAutomationEventByRefCleanupQueue.Unlock()
	if queued != 1 { t.Fatalf("pending cleanup queue length=%d, want 1", queued) }
	if queuedApartment != apartment { t.Fatal("cleanup queue entry is not associated with the source STA") }

	unrelatedApartment, err := NewNativeAutomationSTA()
	if err != nil { t.Fatalf("start unrelated STA: %v", err) }
	defer unrelatedApartment.Close()
	if err := RetryNativeAutomationEventByRefCleanup(unrelatedApartment); err != nil {
		t.Fatalf("retry on unrelated STA: %v", err)
	}
	nativeAutomationEventByRefCleanupQueue.Lock()
	stillQueued := len(nativeAutomationEventByRefCleanupQueue.items)
	nativeAutomationEventByRefCleanupQueue.Unlock()
	if stillQueued != 1 { t.Fatalf("unrelated STA consumed cleanup queue entry: remaining=%d", stillQueued) }

	if err := RetryNativeAutomationEventByRefCleanup(apartment); err != nil {
		t.Fatalf("retry on owning STA: %v", err)
	}
	nativeAutomationEventByRefCleanupQueue.Lock()
	remaining := len(nativeAutomationEventByRefCleanupQueue.items)
	nativeAutomationEventByRefCleanupQueue.Unlock()
	if remaining != 0 { t.Fatalf("cleanup queue remains after owning-STA retry: %d", remaining) }
	if releaseCalls != 3 || refCount != 1 {
		t.Fatalf("after owning-STA retry: Release=%d refs=%d, want 3 and source reference only", releaseCalls, refCount)
	}
	if len(releaseOnSTA) != 3 { t.Fatalf("Release thread observations=%d, want 3", len(releaseOnSTA)) }
	for i, onSTA := range releaseOnSTA { if !onSTA { t.Fatalf("Release attempt %d did not execute on the owning STA", i+1) } }
}


func TestNativeAutomationEventUnsubscribeRetainsOwnersUntilByRefCleanupRetry(t *testing.T) {
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("pre-existing pending event ByRef cleanup count=%d", got)
	}
	sta, err := NewNativeAutomationSTA()
	if err != nil { t.Fatalf("start source STA: %v", err) }
	defer sta.Close()

	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer}
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	sinkPointer := sink.Pointer()
	if err := sink.setApartment(sta); err != nil { t.Fatalf("bind sink to source STA: %v", err) }

	oldAdvise, oldUnadvise, oldRelease := nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall = oldAdvise, oldUnadvise, oldRelease
	}()
	var adviseCalls, unadviseCalls, pointReleaseCalls atomic.Int32
	var cleanupCalls atomic.Int32
	var wrongThread atomic.Bool
	nativeCOMAdviseCall = func(function, connectionPoint, callbackSink, cookieOut uintptr) uintptr {
		if connectionPoint != pointPointer || callbackSink != sinkPointer { t.Errorf("Advise point=%#x sink=%#x", connectionPoint, callbackSink) }
		*(*uint32)(unsafe.Pointer(cookieOut)) = 97
		adviseCalls.Add(1)
		nativeEventAddRef(callbackSink)
		return nativeCOMSOK
	}
	nativeCOMUnadviseCall = func(function, connectionPoint, cookie uintptr) uintptr {
		if connectionPoint != pointPointer || cookie != 97 { t.Errorf("Unadvise point=%#x cookie=%d", connectionPoint, cookie) }
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		if uint32(id) != sta.threadID { wrongThread.Store(true) }
		unadviseCalls.Add(1)
		nativeEventRelease(sinkPointer)
		return nativeCOMSOK
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if pointer != pointPointer { t.Errorf("unexpected native Release pointer=%#x", pointer) }
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		if uint32(id) != sta.threadID { wrongThread.Store(true) }
		pointReleaseCalls.Add(1)
	}

	var subscription *NativeAutomationEventSubscription
	if err := sta.Do(func() error {
		var adviseErr error
		subscription, adviseErr = point.Advise(sinkPointer)
		return adviseErr
	}); err != nil { t.Fatalf("Advise on source STA: %v", err) }
	defer func() {
		if err := closeNativeAutomationEventSubscription(sta, subscription, point, sink, "OnChange test cleanup"); err != nil {
			t.Errorf("finalize test event subscription: %v", err)
		}
	}()
	if adviseCalls.Load() != 1 || subscription.Cookie() != 97 { t.Fatalf("Advise calls=%d cookie=%d", adviseCalls.Load(), subscription.Cookie()) }

	scope := &AutomationResourceScope{}
	if _, err := scope.Own(func() error {
		id, _, _ := nativeCOMGetCurrentThreadID.Call()
		if uint32(id) != sta.threadID { wrongThread.Store(true) }
		if cleanupCalls.Add(1) <= 2 { return errors.New("injected ByRef Release failure") }
		return nil
	}); err != nil { t.Fatal(err) }
	reference := &nativeAutomationEventByRefReference{active: true, apartment: sta}
	reference.retainScope(scope)
	if err := sta.Do(func() error { return reference.close() }); err == nil || !strings.Contains(err.Error(), "injected ByRef Release failure") {
		t.Fatalf("initial ByRef cleanup error=%v; want injected failure", err)
	}
	enqueueNativeAutomationEventByRefCleanup(reference)
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 1 { t.Fatalf("pending cleanup count=%d; want 1", got) }

	if err := closeNativeAutomationEventSubscription(sta, subscription, point, sink, "OnChange"); err == nil || !strings.Contains(err.Error(), "injected ByRef Release failure") {
		t.Fatalf("first unsubscribe cleanup error=%v; want retained ByRef failure", err)
	}
	if subscription.Cookie() != 0 || point.activeSubscriptions != 0 { t.Fatalf("Unadvise state cookie=%d active=%d", subscription.Cookie(), point.activeSubscriptions) }
	if point.closed || point.pointer == 0 || sink.Pointer() == 0 || pointReleaseCalls.Load() != 0 {
		t.Fatal("failed ByRef cleanup released connection point or sink owners")
	}
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 1 { t.Fatalf("cleanup queue after failed unsubscribe=%d; want 1", got) }

	if err := closeNativeAutomationEventSubscription(sta, subscription, point, sink, "OnChange"); err != nil {
		t.Fatalf("retry unsubscribe after ByRef cleanup failure: %v", err)
	}
	if subscription.Cookie() != 0 || !point.closed || point.pointer != 0 || sink.Pointer() != 0 {
		t.Fatalf("final teardown state cookie=%d pointClosed=%v point=%#x sink=%#x", subscription.Cookie(), point.closed, point.pointer, sink.Pointer())
	}
	if adviseCalls.Load() != 1 || unadviseCalls.Load() != 1 || cleanupCalls.Load() != 3 || pointReleaseCalls.Load() != 1 {
		t.Fatalf("calls Advise=%d Unadvise=%d cleanup=%d pointRelease=%d", adviseCalls.Load(), unadviseCalls.Load(), cleanupCalls.Load(), pointReleaseCalls.Load())
	}
	if wrongThread.Load() { t.Fatal("COM cleanup escaped source STA thread") }
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 { t.Fatalf("pending cleanup after successful retry=%d; want 0", got) }
}


func TestNativeAutomationEventByRefCleanupRetryDoesNotDuplicateConcurrentEnqueue(t *testing.T) {
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("pre-existing pending cleanup count=%d", got)
	}
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatal(err)
	}
	defer apartment.Close()

	entered := make(chan struct{})
	allowFailure := make(chan struct{})
	var allowOnce sync.Once
	// Release the blocked retry before the deferred apartment.Close: a Fatalf
	// before allowFailure closes would otherwise leave the STA worker waiting
	// on this callback and deadlock the teardown.
	allowRetry := func() { allowOnce.Do(func() { close(allowFailure) }) }
	defer allowRetry()
	var calls atomic.Int32
	scope := &AutomationResourceScope{}
	if _, err := scope.Own(func() error {
		switch calls.Add(1) {
		case 1:
			return errors.New("injected initial cleanup failure")
		case 2:
			close(entered)
			<-allowFailure
			return errors.New("injected concurrent retry failure")
		default:
			return nil
		}
	}); err != nil {
		t.Fatal(err)
	}
	reference := &nativeAutomationEventByRefReference{active: true, apartment: apartment}
	reference.retainScope(scope)
	if err := reference.close(); err == nil {
		t.Fatal("initial close should fail and retain the resource scope")
	}
	enqueueNativeAutomationEventByRefCleanup(reference)
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 1 {
		t.Fatalf("initial pending cleanup count=%d; want 1", got)
	}

	retryDone := make(chan error, 1)
	go func() { retryDone <- RetryNativeAutomationEventByRefCleanup(apartment) }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup retry did not enter the retained release callback")
	}

	// The queue entry is temporarily detached while retry is in progress and
	// tracked as in-flight. A concurrent enqueue of the same reference must be
	// a no-op rather than adding a second queue entry.
	enqueueNativeAutomationEventByRefCleanup(reference)
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("concurrent enqueue count=%d; want 0 while the entry is in flight", got)
	}
	allowRetry()
	select {
	case err := <-retryDone:
		if err == nil || !strings.Contains(err.Error(), "injected concurrent retry failure") {
			t.Fatalf("first retry error=%v; want injected failure", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first cleanup retry did not finish")
	}
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 1 {
		t.Fatalf("pending cleanup count after failed retry=%d; want exactly 1", got)
	}

	if err := RetryNativeAutomationEventByRefCleanup(apartment); err != nil {
		t.Fatalf("second cleanup retry: %v", err)
	}
	if got := calls.Load(); got != 3 {
		t.Fatalf("release attempts=%d; want 3", got)
	}
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("pending cleanup count after successful retry=%d; want 0", got)
	}
}


func TestNativeAutomationEventByRefCleanupBlocksSTAExitUntilDrained(t *testing.T) {
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("pre-existing pending cleanup count=%d", got)
	}
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatal(err)
	}
	var cleanupCalls atomic.Int32
	failing := atomic.Bool{}
	failing.Store(true)
	scope := &AutomationResourceScope{}
	if _, err := scope.Own(func() error {
		cleanupCalls.Add(1)
		if failing.Load() { return errors.New("injected persistent cleanup failure") }
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reference := &nativeAutomationEventByRefReference{active: true, apartment: apartment}
	reference.retainScope(scope)
	if err := reference.close(); err == nil {
		t.Fatal("initial cleanup should fail")
	}
	enqueueNativeAutomationEventByRefCleanup(reference)
	// STA shutdown drains retained ByRef leases. A failed drain reopens
	// admission and reports the error instead of stranding native ownership.
	if err := apartment.Close(); err == nil || !strings.Contains(err.Error(), "injected persistent cleanup failure") {
		t.Fatalf("close owning STA=%v; want the retained ByRef cleanup failure", err)
	}
	if err := apartment.Do(func() error { return nil }); err != nil {
		t.Fatalf("failed drain must reopen STA admission: %v", err)
	}
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 1 {
		t.Fatalf("pending cleanup count after failed drain=%d; want 1", got)
	}
	if got := cleanupCalls.Load(); got != 2 {
		t.Fatalf("cleanup calls after failed drain=%d; want 2", got)
	}

	// A caller that can clear the retained failure must be able to shut the
	// apartment down cleanly afterwards.
	failing.Store(false)
	nativeAutomationEventByRefCleanupQueue.Lock()
	filtered := nativeAutomationEventByRefCleanupQueue.items[:0]
	for _, item := range nativeAutomationEventByRefCleanupQueue.items {
		if item.reference != reference {
			filtered = append(filtered, item)
		}
	}
	nativeAutomationEventByRefCleanupQueue.items = filtered
	nativeAutomationEventByRefCleanupQueue.Unlock()
	if err := scope.Close(); err != nil {
		t.Fatalf("fixture cleanup after clearing the failure: %v", err)
	}
	if err := apartment.Close(); err != nil {
		t.Fatalf("close STA after draining retained cleanup: %v", err)
	}
	if err := RetryNativeAutomationEventByRefCleanup(apartment); !errors.Is(err, ErrNativeAutomationApartmentClosed) {
		t.Fatalf("retry after STA closure=%v; want ErrNativeAutomationApartmentClosed", err)
	}
}


func TestNativeAutomationEventUnsubscribeIsAtomicAgainstSTAClosure(t *testing.T) {
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatalf("start source STA: %v", err)
	}
	pointObject, pointPointer := newFakeNativeCOMObject(7)
	defer runtime.KeepAlive(pointObject)
	point := &NativeAutomationConnectionPoint{pointer: pointPointer}
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	sinkPointer := sink.Pointer()

	oldAdvise, oldUnadvise, oldRelease := nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall
	defer func() {
		nativeCOMAdviseCall, nativeCOMUnadviseCall, nativeCOMReleaseCall = oldAdvise, oldUnadvise, oldRelease
	}()
	enteredUnadvise := make(chan struct{})
	allowUnadvise := make(chan struct{})
	var pointReleaseCalls atomic.Int32
	nativeCOMAdviseCall = func(function, connectionPoint, callbackSink, cookieOut uintptr) uintptr {
		if connectionPoint != pointPointer || callbackSink != sinkPointer {
			t.Errorf("Advise point=%#x sink=%#x", connectionPoint, callbackSink)
		}
		*(*uint32)(unsafe.Pointer(cookieOut)) = 109
		nativeEventAddRef(callbackSink)
		return nativeCOMSOK
	}
	nativeCOMUnadviseCall = func(function, connectionPoint, cookie uintptr) uintptr {
		if connectionPoint != pointPointer || cookie != 109 {
			t.Errorf("Unadvise point=%#x cookie=%d", connectionPoint, cookie)
		}
		close(enteredUnadvise)
		<-allowUnadvise
		nativeEventRelease(sinkPointer)
		return nativeCOMSOK
	}
	nativeCOMReleaseCall = func(function, pointer uintptr) {
		if pointer != pointPointer {
			t.Errorf("unexpected native Release pointer=%#x", pointer)
		}
		pointReleaseCalls.Add(1)
	}

	if err := sink.setApartment(apartment); err != nil {
		t.Fatalf("bind sink to source STA: %v", err)
	}
	var subscription *NativeAutomationEventSubscription
	if err := apartment.Do(func() error {
		var adviseErr error
		subscription, adviseErr = point.Advise(sinkPointer)
		return adviseErr
	}); err != nil {
		t.Fatalf("Advise on source STA: %v", err)
	}

	cleanupDone := make(chan error, 1)
	go func() {
		cleanupDone <- closeNativeAutomationEventSubscription(apartment, subscription, point, sink, "OnAtomicClose")
	}()
	select {
	case <-enteredUnadvise:
	case <-time.After(3 * time.Second):
		t.Fatal("Unadvise did not begin")
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- apartment.Close() }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		apartment.mu.Lock()
		closed := apartment.closed
		apartment.mu.Unlock()
		if closed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("STA Close did not publish its shutdown edge")
		}
		time.Sleep(time.Millisecond)
	}
	close(allowUnadvise)

	select {
	case err := <-cleanupDone:
		if err != nil {
			t.Fatalf("atomic event teardown: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("event teardown did not finish")
	}
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("STA Close: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("STA did not exit after draining accepted teardown")
	}
	if subscription.Cookie() != 0 || point.activeSubscriptions != 0 {
		t.Fatalf("subscription state cookie=%d active=%d", subscription.Cookie(), point.activeSubscriptions)
	}
	if !point.closed || point.pointer != 0 || sink.Pointer() != 0 || pointReleaseCalls.Load() != 1 {
		t.Fatalf("incomplete teardown pointClosed=%v point=%#x sink=%#x releases=%d",
			point.closed, point.pointer, sink.Pointer(), pointReleaseCalls.Load())
	}
}


// TestNativeAutomationEventSinkInvokeLeaseSurvivesConcurrentClose verifies that
// an in-flight COM Invoke pins the sink independently of its connection-point
// reference. Unadvise/Close may release the subscription's reference while the
// callback is blocked, but the native object and Go handler state must remain
// alive until Invoke has completed its callback and cleanup.
func TestNativeAutomationEventSinkInvokeLeaseSurvivesConcurrentClose(t *testing.T) {
	entered := make(chan struct{})
	resume := make(chan struct{})
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error {
		close(entered)
		<-resume
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	pointer := sink.Pointer()
	if pointer == 0 {
		t.Fatal("new event sink has a NULL pointer")
	}

	invokeResult := make(chan uintptr, 1)
	go func() {
		nullIID := nativeCOMGUID{}
		invokeResult <- nativeEventInvoke(pointer, 27, uintptr(unsafe.Pointer(&nullIID)), 0, 1, 0, 0, 0, 0)
	}()

	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("Invoke handler did not start")
	}

	if err := sink.Close(); err != nil {
		close(resume)
		t.Fatalf("close sink while Invoke is in flight: %v", err)
	}
	if state := nativeEventState(pointer); state == nil {
		close(resume)
		t.Fatal("in-flight Invoke did not retain the native sink state after Close")
	}

	close(resume)
	select {
	case hr := <-invokeResult:
		if hr != nativeCOMSOK {
			t.Fatalf("in-flight Invoke HRESULT=%#x, want S_OK", hr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight Invoke did not finish after handler resumed")
	}

	if state := nativeEventState(pointer); state != nil {
		t.Fatal("native sink state remained registered after the final Invoke lease was released")
	}
}


func TestNativeAutomationEventByRefCleanupQueueDeduplicatesWhileRetryIsInFlight(t *testing.T) {
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("pre-existing pending cleanup count=%d; want 0", got)
	}
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatal(err)
	}
	defer apartment.Close()

	entered := make(chan struct{})
	resume := make(chan struct{})
	var resumeOnce sync.Once
	defer resumeOnce.Do(func() { close(resume) })
	var calls atomic.Int32
	scope := &AutomationResourceScope{}
	if _, err := scope.Own(func() error {
		if calls.Add(1) == 1 {
			close(entered)
			<-resume
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reference := &nativeAutomationEventByRefReference{active: true, apartment: apartment}
	reference.retainScope(scope)
	enqueueNativeAutomationEventByRefCleanup(reference)
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 1 {
		t.Fatalf("queued cleanup count=%d; want 1", got)
	}

	retryDone := make(chan error, 1)
	go func() { retryDone <- RetryNativeAutomationEventByRefCleanup(apartment) }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup retry did not enter the resource release")
	}

	// The retry temporarily removes its item from the pending slice. A second
	// enqueue during that window must see the in-flight ownership marker and
	// must not create a stale duplicate if the active retry succeeds.
	enqueueNativeAutomationEventByRefCleanup(reference)
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("concurrent enqueue created pending duplicate while retry in flight: %d", got)
	}
	resumeOnce.Do(func() { close(resume) })

	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("retry cleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup retry did not finish")
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("resource release calls=%d; want exactly 1", got)
	}
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("successful retry left stale queued cleanup: %d", got)
	}
	if reference.active || reference.pointer != nil {
		t.Fatal("reference remained active after successful retry")
	}
}



func TestNativeAutomationEventByRefConcurrentCleanupRetriesShareInFlightWork(t *testing.T) {
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("pre-existing pending cleanup count=%d; want 0", got)
	}
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatal(err)
	}
	defer apartment.Close()

	entered := make(chan struct{})
	resume := make(chan struct{})
	var resumeOnce sync.Once
	defer resumeOnce.Do(func() { close(resume) })
	var calls atomic.Int32
	scope := &AutomationResourceScope{}
	if _, err := scope.Own(func() error {
		if calls.Add(1) == 1 {
			close(entered)
			<-resume
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	reference := &nativeAutomationEventByRefReference{active: true, apartment: apartment}
	reference.retainScope(scope)
	enqueueNativeAutomationEventByRefCleanup(reference)

	firstDone := make(chan error, 1)
	go func() { firstDone <- RetryNativeAutomationEventByRefCleanup(apartment) }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first cleanup retry did not enter the release callback")
	}

	secondDone := make(chan error, 1)
	go func() { secondDone <- RetryNativeAutomationEventByRefCleanup(apartment) }()
	// The second request is serialized behind the first on the owning STA;
	// it must not extract or execute the same reference a second time.
	if got := pendingNativeAutomationEventByRefCleanupCountForApartment(apartment); got != 1 {
		t.Fatalf("in-flight cleanup ownership count=%d; want exactly 1", got)
	}
	resumeOnce.Do(func() { close(resume) })

	for name, done := range map[string]<-chan error{"first": firstDone, "second": secondDone} {
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("%s cleanup retry: %v", name, err)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s cleanup retry did not finish", name)
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("resource release calls=%d; concurrent retry duplicated cleanup (want 1)", got)
	}
	if got := pendingNativeAutomationEventByRefCleanupCountForApartment(apartment); got != 0 {
		t.Fatalf("completed concurrent retries left cleanup ownership count=%d", got)
	}
	if reference.active || reference.pointer != nil {
		t.Fatal("reference remained active after concurrent cleanup retries")
	}
}

func TestNativeAutomationEventByRefCleanupQueueRetainsSingleRetryAfterConcurrentEnqueueAndFailure(t *testing.T) {
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("pre-existing pending cleanup count=%d; want 0", got)
	}
	apartment, err := NewNativeAutomationSTA()
	if err != nil {
		t.Fatal(err)
	}
	defer apartment.Close()

	entered := make(chan struct{})
	resume := make(chan struct{})
	var resumeOnce sync.Once
	defer resumeOnce.Do(func() { close(resume) })
	var calls atomic.Int32
	scope := &AutomationResourceScope{}
	if _, err := scope.Own(func() error {
		switch calls.Add(1) {
		case 1:
			close(entered)
			<-resume
			return errors.New("injected retry failure")
		default:
			return nil
		}
	}); err != nil {
		t.Fatal(err)
	}
	reference := &nativeAutomationEventByRefReference{active: true, apartment: apartment}
	reference.retainScope(scope)
	enqueueNativeAutomationEventByRefCleanup(reference)

	retryDone := make(chan error, 1)
	go func() { retryDone <- RetryNativeAutomationEventByRefCleanup(apartment) }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup retry did not enter the resource release")
	}
	enqueueNativeAutomationEventByRefCleanup(reference)
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("in-flight duplicate unexpectedly appeared in pending queue: %d", got)
	}
	resumeOnce.Do(func() { close(resume) })

	select {
	case err := <-retryDone:
		if err == nil || !strings.Contains(err.Error(), "injected retry failure") {
			t.Fatalf("first retry error=%v; want injected failure", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("failed cleanup retry did not finish")
	}
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 1 {
		t.Fatalf("failed in-flight retry should restore exactly one queue entry; got %d", got)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("first release attempts=%d; want 1", got)
	}

	if err := RetryNativeAutomationEventByRefCleanup(apartment); err != nil {
		t.Fatalf("second cleanup retry: %v", err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("total release attempts=%d; want 2", got)
	}
	if got := pendingNativeAutomationEventByRefCleanupCount(); got != 0 {
		t.Fatalf("successful second retry left queued cleanup: %d", got)
	}
}


func TestNativeAutomationEventSinkCloseRetainsOwnershipWhenReleaseFails(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	pointer := sink.Pointer()
	if pointer == 0 {
		t.Fatal("new sink has a NULL pointer")
	}

	originalRelease := nativeEventSinkOwnerReleaseCall
	injected := errors.New("injected sink owner Release failure")
	nativeEventSinkOwnerReleaseCall = func(uintptr) (uintptr, error) {
		return 0, injected
	}
	closeErr := sink.Close()
	nativeEventSinkOwnerReleaseCall = originalRelease
	if !errors.Is(closeErr, injected) {
		t.Fatalf("Close error=%v; want injected release failure", closeErr)
	}
	if sink.Pointer() != pointer {
		t.Fatalf("sink pointer after failed Close=%#x; want %#x", sink.Pointer(), pointer)
	}
	if nativeEventState(pointer) == nil {
		t.Fatal("failed Close discarded the native sink registry entry")
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if sink.Pointer() != 0 {
		t.Fatalf("sink pointer after successful Close=%#x; want 0", sink.Pointer())
	}
	if nativeEventState(pointer) != nil {
		t.Fatal("successful retry left native sink state registered")
	}
}


func TestNativeAutomationEventSinkConstructionRetainsPartialAllocationCleanup(t *testing.T) {
	originalAlloc, originalFree := nativeEventAllocCall, nativeEventFreeCall
	defer func() {
		nativeEventAllocCall, nativeEventFreeCall = originalAlloc, originalFree
	}()
	allocationErr := errors.New("injected event sink vtable allocation failure")
	cleanupErr := errors.New("injected event sink vtable VirtualFree failure")
	var allocations, frees atomic.Int32
	var allocatedObject, allocatedVTable unsafe.Pointer
	nativeEventAllocCall = func(size uintptr) (unsafe.Pointer, error) {
		switch allocations.Add(1) {
		case 1:
			pointer, err := originalAlloc(size)
			allocatedObject = pointer
			return pointer, err
		case 2:
			pointer, err := originalAlloc(size)
			allocatedVTable = pointer
			if err != nil { return pointer, err }
			// Model an allocator that returns a usable partial output and an
			// error together; construction must still reclaim both outputs.
			return pointer, allocationErr
		default:
			return nil, errors.New("unexpected extra allocation")
		}
	}
	var freed []unsafe.Pointer
	nativeEventFreeCall = func(pointer unsafe.Pointer) error {
		freed = append(freed, pointer)
		if pointer != allocatedObject && pointer != allocatedVTable {
			t.Errorf("cleanup pointer=%p is not one of the allocated outputs", pointer)
		}
		if frees.Add(1) == 1 { return cleanupErr }
		return originalFree(pointer)
	}

	_, err := newNativeAutomationEventSink(
		nativeCOMGUID{Data1: 0xA11CE004, Data2: 0x4322},
		func(NativeAutomationEventCall) error { return nil },
		nil,
		nil,
	)
	if !errors.Is(err, allocationErr) || !errors.Is(err, cleanupErr) {
		t.Fatalf("construction error=%v; want allocation and cleanup failures", err)
	}
	var retained *NativeAutomationEventSinkAllocationCleanupError
	if !errors.As(err, &retained) || retained.Cleanup == nil {
		t.Fatalf("construction error type=%T; want retained allocation cleanup error", err)
	}
	if allocations.Load() != 2 || frees.Load() != 1 || len(freed) != 1 || freed[0] != allocatedVTable {
		t.Fatalf("initial allocation/free attempts=%d/%d order=%v; want 2/1 with vtable first", allocations.Load(), frees.Load(), freed)
	}
	if err := retained.RetryCleanup(); err != nil { t.Fatalf("retry partial allocation cleanup: %v", err) }
	if allocations.Load() != 2 || frees.Load() != 3 || len(freed) != 3 || freed[1] != allocatedVTable || freed[2] != allocatedObject {
		t.Fatalf("attempts after retry allocation/free=%d/%d order=%v; want 2/3 with vtable retry then object", allocations.Load(), frees.Load(), freed)
	}
	if err := retained.RetryCleanup(); err != nil { t.Fatalf("idempotent cleanup retry: %v", err) }
	if frees.Load() != 3 { t.Fatalf("cleanup repeated completed VirtualFree: %d attempts", frees.Load()) }
}

func TestNativeAutomationEventSinkConstructionRetainsFirstPartialAllocation(t *testing.T) {
	originalAlloc, originalFree := nativeEventAllocCall, nativeEventFreeCall
	defer func() {
		nativeEventAllocCall, nativeEventFreeCall = originalAlloc, originalFree
	}()
	allocationErr := errors.New("injected first event sink allocation failure")
	cleanupErr := errors.New("injected first event sink allocation cleanup failure")
	var allocations, frees atomic.Int32
	var allocated unsafe.Pointer
	nativeEventAllocCall = func(size uintptr) (unsafe.Pointer, error) {
		allocations.Add(1)
		pointer, err := originalAlloc(size)
		allocated = pointer
		if err != nil { return pointer, err }
		return pointer, allocationErr
	}
	nativeEventFreeCall = func(pointer unsafe.Pointer) error {
		frees.Add(1)
		if pointer != allocated { t.Errorf("cleanup pointer=%p want first allocation %p", pointer, allocated) }
		if frees.Load() == 1 { return cleanupErr }
		return originalFree(pointer)
	}

	_, err := newNativeAutomationEventSink(
		nativeCOMGUID{Data1: 0xA11CE005, Data2: 0x4322},
		func(NativeAutomationEventCall) error { return nil },
		nil,
		nil,
	)
	if !errors.Is(err, allocationErr) || !errors.Is(err, cleanupErr) {
		t.Fatalf("construction error=%v; want allocation and cleanup failures", err)
	}
	var retained *NativeAutomationEventSinkAllocationCleanupError
	if !errors.As(err, &retained) || retained.Cleanup == nil {
		t.Fatalf("construction error type=%T; want retained allocation cleanup error", err)
	}
	if allocations.Load() != 1 || frees.Load() != 1 {
		t.Fatalf("initial allocation/free attempts=%d/%d; want 1/1", allocations.Load(), frees.Load())
	}
	if err := retained.RetryCleanup(); err != nil { t.Fatalf("retry first allocation cleanup: %v", err) }
	if allocations.Load() != 1 || frees.Load() != 2 {
		t.Fatalf("attempts after retry allocation/free=%d/%d; want 1/2", allocations.Load(), frees.Load())
	}
	if err := retained.RetryCleanup(); err != nil { t.Fatalf("idempotent cleanup retry: %v", err) }
	if frees.Load() != 2 { t.Fatalf("cleanup repeated completed VirtualFree: %d attempts", frees.Load()) }
}


func TestNativeAutomationEventSinkCallbackFinalReleaseCanRetryAfterOwnerClosed(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	pointer := sink.Pointer()
	state := nativeEventAcquireState(pointer)
	if state == nil { t.Fatal("could not acquire callback state pin") }

	originalFree := nativeEventFreeCall
	injected := errors.New("injected callback VirtualFree failure")
	var attempts atomic.Int32
	nativeEventFreeCall = func(storage unsafe.Pointer) error {
		if attempts.Add(1) == 1 { return injected }
		return originalFree(storage)
	}
	defer func() { nativeEventFreeCall = originalFree }()

	// Closing the owner drops its initial reference, but the simulated in-flight
	// callback still owns one pin and must perform the eventual final Release.
	if err := sink.Close(); err != nil { t.Fatalf("close owner with callback pin: %v", err) }
	if sink.Pointer() != 0 { t.Fatalf("closed owner exposed pointer %#x", sink.Pointer()) }
	if count := nativeEventRelease(pointer); count != 0 { t.Fatalf("callback final Release count=%d, want 0", count) }
	if nativeEventState(pointer) != state || state.refs.Load() != 0 {
		t.Fatal("failed callback final Release did not retain zero-reference state")
	}
	if got := attempts.Load(); got != 1 { t.Fatalf("VirtualFree attempts=%d, want 1 before explicit retry", got) }

	if err := RetryNativeAutomationEventSinkCleanup(); err != nil { t.Fatalf("retry callback-owned final cleanup: %v", err) }
	if nativeEventState(pointer) != nil { t.Fatal("successful callback cleanup retry left state registered") }
	if got := attempts.Load(); got != 3 { t.Fatalf("VirtualFree attempts=%d, want 3 (failed vtable, then vtable and object)", got) }
	if err := RetryNativeAutomationEventSinkCleanup(); err != nil { t.Fatalf("idempotent cleanup retry: %v", err) }
}

func TestNativeAutomationEventSinkFinalReleaseRetriesPartialVirtualFree(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	pointer := sink.Pointer()
	state := nativeEventState(pointer)
	if state == nil {
		t.Fatal("new sink has no native state")
	}

	originalFree := nativeEventFreeCall
	originalRelease := nativeEventSinkOwnerReleaseCall
	injected := errors.New("injected VirtualFree failure")
	var attempts atomic.Int32
	nativeEventFreeCall = func(storage unsafe.Pointer) error {
		// Free the vtable first, then fail the object free to retain the
		// intended partial state (vtable freed, object still allocated).
		if attempts.Add(1) == 2 {
			return injected
		}
		return originalFree(storage)
	}
	nativeEventSinkOwnerReleaseCall = nativeEventReleaseChecked
	defer func() {
		nativeEventFreeCall = originalFree
		nativeEventSinkOwnerReleaseCall = originalRelease
	}()

	if err := sink.Close(); !errors.Is(err, injected) {
		t.Fatalf("first Close error=%v; want injected VirtualFree failure", err)
	}
	if sink.Pointer() != 0 {
		t.Fatalf("sink exposed pointer after final Release began: %#x; want 0", sink.Pointer())
	}
	if sink.SupportsOutgoingInterface(NativeAutomationInterfaceID{}) {
		t.Fatal("partially freed sink still reports an outgoing interface")
	}
	if nativeEventState(pointer) != state {
		t.Fatal("partial final Release discarded retryable native state")
	}
	// A zero-reference object retained only for memory-cleanup retry is dead
	// from COM's perspective and must never be resurrected by AddRef/QI.
	if got := nativeEventAddRefCore(pointer); got != 0 {
		t.Fatalf("AddRef resurrected zero-reference sink and returned %d", got)
	}
	iid := nativeCOMIIDDispatch
	var queried uintptr = ^uintptr(0)
	if hr := nativeEventQueryInterfaceCore(pointer, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&queried))); hr != nativeCOMENoInterface {
		t.Fatalf("QueryInterface on zero-reference cleanup state HRESULT=%#x; want E_NOINTERFACE", hr)
	}
	if queried != 0 {
		t.Fatalf("QueryInterface on zero-reference cleanup state returned %#x; want NULL", queried)
	}
	if got := state.refs.Load(); got != 0 {
		t.Fatalf("rejected resurrection changed zero reference count to %d", got)
	}
	if !state.vtableFreed || state.objectFreed {
		t.Fatalf("partial free state: vtableFreed=%v objectFreed=%v; want true,false", state.vtableFreed, state.objectFreed)
	}

	if err := sink.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if sink.Pointer() != 0 {
		t.Fatalf("sink pointer after successful retry=%#x; want 0", sink.Pointer())
	}
	if nativeEventState(pointer) != nil {
		t.Fatal("successful final Release left native state registered")
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("VirtualFree attempts=%d; want 3 (one failure and two successful frees)", got)
	}
}

func TestNativeAutomationEventSinkCloseWaitsForTemporaryLeaseAndRetriesRelease(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	pointer, err := sink.AddRefPointer()
	if err != nil { t.Fatal(err) }
	if err := sink.Close(); err == nil {
		t.Fatal("Close succeeded while a temporary AddRefPointer lease was outstanding")
	}
	if sink.Pointer() != pointer {
		t.Fatalf("Close changed sink pointer while lease outstanding: %#x", sink.Pointer())
	}

	original := nativeEventSinkTemporaryReleaseCall
	injected := errors.New("injected temporary Release failure")
	nativeEventSinkTemporaryReleaseCall = func(uintptr) (uintptr, error) { return 0, injected }
	releaseErr := sink.ReleasePointer(pointer)
	nativeEventSinkTemporaryReleaseCall = original
	if !errors.Is(releaseErr, injected) {
		t.Fatalf("ReleasePointer error=%v; want injected failure", releaseErr)
	}
	if sink.outstandingReferences != 0 || len(sink.pendingReleases) != 1 {
		t.Fatalf("lease bookkeeping outstanding=%d pending=%d", sink.outstandingReferences, len(sink.pendingReleases))
	}
	if err := sink.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if nativeEventState(pointer) != nil {
		t.Fatal("successful Close retry left native sink registered")
	}
}

func TestNativeAutomationEventSinkCloseDrainsPendingReleasesIncrementally(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	first, err := sink.AddRefPointer()
	if err != nil { t.Fatal(err) }
	second, err := sink.AddRefPointer()
	if err != nil { t.Fatal(err) }
	if first != second { t.Fatal("AddRefPointer returned different interface pointers") }

	original := nativeEventSinkTemporaryReleaseCall
	var calls atomic.Int32
	injected := errors.New("injected second pending Release failure")
	nativeEventSinkTemporaryReleaseCall = func(pointer uintptr) (uintptr, error) {
		switch calls.Add(1) {
		case 1, 2, 4:
			return 0, injected
		default:
			return nativeEventReleaseChecked(pointer)
		}
	}
	if err := sink.ReleasePointer(first); !errors.Is(err, injected) { t.Fatalf("first ReleasePointer error=%v", err) }
	if err := sink.ReleasePointer(second); !errors.Is(err, injected) { t.Fatalf("second ReleasePointer error=%v", err) }
	if err := sink.Close(); !errors.Is(err, injected) {
		nativeEventSinkTemporaryReleaseCall = original
		t.Fatalf("first Close error=%v; want injected failure", err)
	}
	state := nativeEventState(first)
	if state == nil || state.refs.Load() != 2 {
		nativeEventSinkTemporaryReleaseCall = original
		t.Fatalf("after partial drain refs=%v; want 2", func() any { if state == nil { return "nil state" }; return state.refs.Load() }())
	}
	if len(sink.pendingReleases) != 1 {
		nativeEventSinkTemporaryReleaseCall = original
		t.Fatalf("pending releases after partial drain=%d; want 1", len(sink.pendingReleases))
	}
	nativeEventSinkTemporaryReleaseCall = original
	if err := sink.Close(); err != nil { t.Fatalf("second Close: %v", err) }
	if nativeEventState(first) != nil { t.Fatal("second Close left native sink registered") }
}


func TestNativeAutomationEventSinkRejectsDuplicateTemporaryRelease(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	pointer, err := sink.AddRefPointer()
	if err != nil { t.Fatal(err) }
	if err := sink.ReleasePointer(pointer); err != nil { t.Fatal(err) }
	if err := sink.ReleasePointer(pointer); err == nil {
		t.Fatal("duplicate ReleasePointer unexpectedly consumed another COM reference")
	}
	state := nativeEventState(pointer)
	if state == nil || state.refs.Load() != 1 {
		t.Fatalf("duplicate release changed COM refs; state=%v", state)
	}
	if err := sink.Close(); err != nil { t.Fatalf("Close: %v", err) }
	if nativeEventState(pointer) != nil { t.Fatal("Close left native sink registered") }
}


func TestNativeAutomationEventSinkRejectsForeignTemporaryRelease(t *testing.T) {
	owner, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	foreign, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil {
		_ = owner.Close()
		t.Fatal(err)
	}
	pointer, err := owner.AddRefPointer()
	if err != nil {
		_ = foreign.Close()
		_ = owner.Close()
		t.Fatal(err)
	}
	before := nativeEventState(pointer)
	if before == nil {
		_ = foreign.Close()
		_ = owner.Close()
		t.Fatal("owner sink state is missing before foreign release")
	}
	beforeRefs := before.refs.Load()

	if err := foreign.ReleasePointer(pointer); err == nil {
		_ = foreign.Close()
		_ = owner.ReleasePointer(pointer)
		_ = owner.Close()
		t.Fatal("foreign sink accepted a temporary reference owned by another sink")
	}
	after := nativeEventState(pointer)
	if after == nil || after.refs.Load() != beforeRefs {
		_ = foreign.Close()
		_ = owner.ReleasePointer(pointer)
		_ = owner.Close()
		t.Fatalf("foreign release changed owner COM refs: before=%d after=%v", beforeRefs, func() any {
			if after == nil { return "nil state" }
			return after.refs.Load()
		}())
	}
	if owner.outstandingReferences != 1 {
		_ = foreign.Close()
		_ = owner.ReleasePointer(pointer)
		_ = owner.Close()
		t.Fatalf("owner outstanding references=%d; want 1", owner.outstandingReferences)
	}
	if err := foreign.Close(); err != nil {
		_ = owner.ReleasePointer(pointer)
		_ = owner.Close()
		t.Fatalf("close foreign sink: %v", err)
	}
	if err := owner.ReleasePointer(pointer); err != nil {
		_ = owner.Close()
		t.Fatalf("release owner lease: %v", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("close owner sink: %v", err)
	}
	if nativeEventState(pointer) != nil {
		t.Fatal("owner sink state remained registered after balanced cleanup")
	}
}


func TestNativeAutomationEventSinkSerializesConcurrentTemporaryReleaseAndClose(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	pointer, err := sink.AddRefPointer()
	if err != nil {
		_ = sink.Close()
		t.Fatal(err)
	}

	original := nativeEventSinkTemporaryReleaseCall
	entered := make(chan struct{})
	resume := make(chan struct{})
	var resumeOnce sync.Once
	defer func() {
		resumeOnce.Do(func() { close(resume) })
		nativeEventSinkTemporaryReleaseCall = original
		_ = sink.Close()
	}()
	var calls atomic.Int32
	nativeEventSinkTemporaryReleaseCall = func(got uintptr) (uintptr, error) {
		if got != pointer { return 0, errors.New("unexpected temporary sink pointer") }
		if calls.Add(1) == 1 {
			close(entered)
			<-resume
		}
		return nativeEventReleaseChecked(got)
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- sink.ReleasePointer(pointer) }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first ReleasePointer did not enter the native release callback")
	}

	if err := sink.ReleasePointer(pointer); err == nil {
		t.Fatal("concurrent duplicate ReleasePointer unexpectedly succeeded")
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("native release callback calls=%d while first release is blocked; want 1", got)
	}
	if err := sink.Close(); err == nil {
		t.Fatal("Close succeeded while a temporary release callback was active")
	}
	if sink.Pointer() != pointer {
		t.Fatalf("Close changed sink pointer during active release: got %#x want %#x", sink.Pointer(), pointer)
	}

	resumeOnce.Do(func() { close(resume) })
	select {
	case err := <-firstDone:
		if err != nil { t.Fatalf("first ReleasePointer: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("first ReleasePointer did not finish after callback resumed")
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("native release callback calls=%d; want exactly 1", got)
	}
	nativeEventSinkTemporaryReleaseCall = original
	if err := sink.Close(); err != nil { t.Fatalf("Close after release completed: %v", err) }
	if nativeEventState(pointer) != nil {
		t.Fatal("native event sink remained registered after balanced release and Close")
	}
}


func TestNativeAutomationEventSinkLeaseIdentityPreventsCrossLeaseDoubleRelease(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	first, err := sink.AcquireLease()
	if err != nil { _ = sink.Close(); t.Fatal(err) }
	second, err := sink.AcquireLease()
	if err != nil { _ = first.Release(); _ = sink.Close(); t.Fatal(err) }
	defer func() { _ = first.Release(); _ = second.Release(); _ = sink.Close() }()
	pointer := first.Pointer()
	if pointer == 0 || second.Pointer() != pointer {
		_ = first.Release()
		_ = second.Release()
		_ = sink.Close()
		t.Fatal("two leases should expose the same live COM interface pointer")
	}
	state := nativeEventState(pointer)
	if state == nil || state.refs.Load() != 3 {
		_ = first.Release()
		_ = second.Release()
		_ = sink.Close()
		t.Fatalf("initial native reference count=%v; want 3", func() any {
			if state == nil { return "nil state" }
			return state.refs.Load()
		}())
	}
	if err := first.Release(); err != nil { t.Fatalf("first lease Release: %v", err) }
	if err := first.Release(); err == nil {
		t.Fatal("duplicate Release on the first lease unexpectedly succeeded")
	}
	state = nativeEventState(pointer)
	if state == nil || state.refs.Load() != 2 {
		t.Fatalf("duplicate first-lease Release consumed another lease: refs=%v; want 2", func() any {
			if state == nil { return "nil state" }
			return state.refs.Load()
		}())
	}
	if second.Pointer() != pointer {
		t.Fatal("releasing first lease invalidated the second lease")
	}
	if err := second.Release(); err != nil { t.Fatalf("second lease Release: %v", err) }
	if err := sink.Close(); err != nil { t.Fatalf("sink Close: %v", err) }
	if nativeEventState(pointer) != nil { t.Fatal("native sink remained registered after both leases and owner were released") }
}

func TestNativeAutomationEventSinkLeaseReleaseFailureTransfersRetryOwnershipToSink(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	lease, err := sink.AcquireLease()
	if err != nil { _ = sink.Close(); t.Fatal(err) }
	pointer := lease.Pointer()
	original := nativeEventSinkTemporaryReleaseCall
	defer func() { nativeEventSinkTemporaryReleaseCall = original; _ = sink.Close() }()
	injected := errors.New("injected lease Release failure")
	nativeEventSinkTemporaryReleaseCall = func(uintptr) (uintptr, error) { return 0, injected }
	releaseErr := lease.Release()
	nativeEventSinkTemporaryReleaseCall = original
	if !errors.Is(releaseErr, injected) { t.Fatalf("lease Release error=%v; want injected failure", releaseErr) }
	if lease.Pointer() != 0 { t.Fatal("lease still exposes pointer after ownership transferred to retry queue") }
	if err := lease.Release(); err == nil { t.Fatal("second lease Release unexpectedly succeeded") }
	if sink.outstandingReferences != 0 || len(sink.pendingReleases) != 1 {
		t.Fatalf("sink retry ownership outstanding=%d pending=%d; want 0 and 1", sink.outstandingReferences, len(sink.pendingReleases))
	}
	if err := sink.Close(); err != nil { t.Fatalf("Close retry: %v", err) }
	if nativeEventState(pointer) != nil { t.Fatal("native sink remained registered after retrying transferred lease") }
}


func TestNativeAutomationEventSinkLeaseConcurrentReleaseInvokesNativeReleaseOnce(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	lease, err := sink.AcquireLease()
	if err != nil { _ = sink.Close(); t.Fatal(err) }
	pointer := lease.Pointer()
	original := nativeEventSinkTemporaryReleaseCall
	entered := make(chan struct{})
	resume := make(chan struct{})
	var resumeOnce sync.Once
	var calls atomic.Int32
	nativeEventSinkTemporaryReleaseCall = func(got uintptr) (uintptr, error) {
		if got != pointer { return 0, errors.New("unexpected lease pointer") }
		if calls.Add(1) == 1 {
			close(entered)
			<-resume
		}
		return nativeEventReleaseChecked(got)
	}
	defer func() {
		resumeOnce.Do(func() { close(resume) })
		nativeEventSinkTemporaryReleaseCall = original
		_ = sink.Close()
	}()

	firstDone := make(chan error, 1)
	go func() { firstDone <- lease.Release() }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("lease Release did not enter native callback")
	}
	if err := lease.Release(); err == nil {
		t.Fatal("concurrent duplicate lease Release unexpectedly succeeded")
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("native Release callback calls=%d while first release is blocked; want 1", got)
	}
	if err := sink.Close(); err == nil {
		t.Fatal("Close succeeded while the lease native Release was active")
	}
	resumeOnce.Do(func() { close(resume) })
	select {
	case err := <-firstDone:
		if err != nil { t.Fatalf("first lease Release: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("lease Release did not finish after callback resumed")
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("native Release callback calls=%d; want exactly 1", got)
	}
	nativeEventSinkTemporaryReleaseCall = original
	if err := sink.Close(); err != nil { t.Fatalf("Close after lease Release: %v", err) }
	if nativeEventState(pointer) != nil { t.Fatal("native sink remained registered after lease release and Close") }
}


func TestNativeAutomationEventSinkCloseReservesSinkWhileRetryingPendingRelease(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	pointer, err := sink.AddRefPointer()
	if err != nil { _ = sink.Close(); t.Fatal(err) }

	original := nativeEventSinkTemporaryReleaseCall
	injected := errors.New("injected first temporary Release failure")
	var calls atomic.Int32
	entered, resume := make(chan struct{}), make(chan struct{})
	var resumeOnce sync.Once
	nativeEventSinkTemporaryReleaseCall = func(got uintptr) (uintptr, error) {
		if got != pointer { return 0, errors.New("unexpected pending Release pointer") }
		switch calls.Add(1) {
		case 1:
			return 0, injected
		case 2:
			close(entered)
			<-resume
			return nativeEventReleaseChecked(got)
		default:
			return nativeEventReleaseChecked(got)
		}
	}
	defer func() {
		resumeOnce.Do(func() { close(resume) })
		nativeEventSinkTemporaryReleaseCall = original
		_ = sink.Close()
	}()

	if err := sink.ReleasePointer(pointer); !errors.Is(err, injected) {
		t.Fatalf("initial ReleasePointer error=%v; want injected failure", err)
	}
	if len(sink.pendingReleases) != 1 || sink.outstandingReferences != 0 {
		t.Fatalf("pending ownership pending=%d outstanding=%d; want 1/0", len(sink.pendingReleases), sink.outstandingReferences)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- sink.Close() }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not enter pending Release retry")
	}

	if got := sink.Pointer(); got != 0 {
		t.Fatalf("Pointer during pending Release retry=%#x; want 0", got)
	}
	if _, err := sink.AddRefPointer(); err == nil {
		t.Fatal("AddRefPointer succeeded while Close was retrying a pending Release")
	}
	if err := sink.Close(); err == nil || !strings.Contains(err.Error(), "already in progress") {
		t.Fatalf("concurrent Close error=%v; want in-progress error", err)
	}

	resumeOnce.Do(func() { close(resume) })
	select {
	case err := <-closeDone:
		if err != nil { t.Fatalf("Close after pending Release retry: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not finish after pending Release retry resumed")
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("temporary Release attempts=%d; want failed attempt plus successful retry", got)
	}
	if nativeEventState(pointer) != nil {
		t.Fatal("native event sink remained registered after pending Release retry and Close")
	}
}


func TestNativeAutomationEventSinkReferenceCountOverflowIsRejected(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	pointer := sink.Pointer()
	state := nativeEventState(pointer)
	if state == nil {
		_ = sink.Close()
		t.Fatal("new event sink is absent from native registry")
	}
	state.refs.Store(^uint32(0))
	if got := nativeEventAddRefCore(pointer); got != 0 {
		state.refs.Store(1)
		_ = sink.Close()
		t.Fatalf("AddRef at saturated reference count returned %d; want 0", got)
	}
	iid := nativeCOMIIDUnknown
	var result uintptr = 0xfeed
	if hr := nativeEventQueryInterfaceCore(pointer, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&result))); hr != nativeCOMEFail {
		state.refs.Store(1)
		_ = sink.Close()
		t.Fatalf("QueryInterface at saturated reference count HRESULT=%#x; want E_FAIL", hr)
	}
	if result != 0 {
		state.refs.Store(1)
		_ = sink.Close()
		t.Fatalf("QueryInterface left result pointer %#x nonzero after rejecting overflow", result)
	}
	if got := state.refs.Load(); got != ^uint32(0) {
		state.refs.Store(1)
		_ = sink.Close()
		t.Fatalf("overflow rejection changed reference count to %d", got)
	}
	state.refs.Store(1)
	if err := sink.Close(); err != nil {
		t.Fatalf("Close after restoring test reference count: %v", err)
	}
	if nativeEventState(pointer) != nil {
		t.Fatal("native event sink remained registered after cleanup")
	}
}


func TestNativeAutomationEventSinkConcurrentCleanupRetriesSerializeFinalFree(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	pointer := sink.Pointer()
	state := nativeEventAcquireState(pointer)
	if state == nil { _ = sink.Close(); t.Fatal("could not acquire callback state pin") }

	originalFree := nativeEventFreeCall
	var attempts atomic.Int32
	entered, resume := make(chan struct{}), make(chan struct{})
	var resumeOnce sync.Once
	nativeEventFreeCall = func(storage unsafe.Pointer) error {
		switch attempts.Add(1) {
		case 1:
			// The final Release must return after a failed free so the
			// concurrent retry paths below can be started.
			return errors.New("injected initial final-free failure")
		case 2:
			close(entered)
			<-resume
		}
		return originalFree(storage)
	}
	defer func() {
		resumeOnce.Do(func() { close(resume) })
		nativeEventFreeCall = originalFree
		if nativeEventState(pointer) == state && state.refs.Load() == 0 {
			_ = RetryNativeAutomationEventSinkCleanup()
		}
	}()

	if err := sink.Close(); err != nil { t.Fatalf("close owner with callback pin: %v", err) }
	if count := nativeEventRelease(pointer); count != 0 { t.Fatalf("callback final Release count=%d; want 0", count) }
	if nativeEventState(pointer) != state || state.refs.Load() != 0 {
		t.Fatal("failed callback final Release did not retain zero-reference state")
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- RetryNativeAutomationEventSinkCleanup() }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first cleanup retry did not enter native free")
	}
	secondStarted := make(chan struct{})
	secondDone := make(chan error, 1)
	go func() {
		close(secondStarted)
		secondDone <- RetryNativeAutomationEventSinkCleanup()
	}()
	select {
	case <-secondStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("second cleanup retry did not start")
	}
	// Let the first retry complete while the second retry is either waiting
	// on the per-state mutex or about to take its snapshot. Both orderings
	// must be safe and must never free either allocation twice.
	resumeOnce.Do(func() { close(resume) })
	for name, done := range map[string]<-chan error{"first": firstDone, "second": secondDone} {
		select {
		case err := <-done:
			if err != nil { t.Fatalf("%s cleanup retry: %v", name, err) }
		case <-time.After(2 * time.Second):
			t.Fatalf("%s cleanup retry did not finish", name)
		}
	}
	if got := attempts.Load(); got != 3 {
		t.Fatalf("native free attempts=%d; want one failed free and exactly two successful frees", got)
	}
	if nativeEventState(pointer) != nil {
		t.Fatal("concurrent cleanup retries left native state registered")
	}
}

// TestNativeAutomationEventSinkConstructionRollsBackAfterSecondAllocationPanic
// verifies that a panic before the second allocator returns still rolls back
// the first allocation and retains any failed cleanup for retry.
func TestNativeAutomationEventSinkConstructionRollsBackAfterSecondAllocationPanic(t *testing.T) {
	originalAlloc, originalFree := nativeEventAllocCall, nativeEventFreeCall
	defer func() {
		nativeEventAllocCall, nativeEventFreeCall = originalAlloc, originalFree
	}()

	var allocations, frees atomic.Int32
	var allocatedObject unsafe.Pointer
	cleanupErr := errors.New("injected object VirtualFree failure after allocator panic")
	var freed []unsafe.Pointer

	nativeEventAllocCall = func(size uintptr) (unsafe.Pointer, error) {
		switch allocations.Add(1) {
		case 1:
			pointer, err := originalAlloc(size)
			allocatedObject = pointer
			return pointer, err
		case 2:
			panic("injected second allocation callback panic before returning output")
		default:
			return nil, errors.New("unexpected extra native event sink allocation")
		}
	}
	nativeEventFreeCall = func(pointer unsafe.Pointer) error {
		freed = append(freed, pointer)
		if pointer != allocatedObject {
			t.Errorf("cleanup pointer=%p; want first allocation %p", pointer, allocatedObject)
		}
		if frees.Add(1) == 1 {
			return cleanupErr
		}
		return originalFree(pointer)
	}

	_, err := newNativeAutomationEventSink(
		nativeCOMGUID{Data1: 0xA11CE006, Data2: 0x4322},
		func(NativeAutomationEventCall) error { return nil },
		nil,
		nil,
	)
	if err == nil || !strings.Contains(err.Error(), "injected second allocation callback panic before returning output") {
		t.Fatalf("construction error=%v; want second-allocation callback panic", err)
	}
	if !errors.Is(err, cleanupErr) {
		t.Fatalf("construction error=%v; want retained VirtualFree failure", err)
	}
	var retained *NativeAutomationEventSinkAllocationCleanupError
	if !errors.As(err, &retained) || retained.Cleanup == nil {
		t.Fatalf("construction error type=%T; want retryable allocation cleanup", err)
	}
	if allocations.Load() != 2 || frees.Load() != 1 || len(freed) != 1 || freed[0] != allocatedObject {
		t.Fatalf("initial allocations/frees=%d/%d order=%v; want 2/1 with first allocation cleanup", allocations.Load(), frees.Load(), freed)
	}
	if err := retained.RetryCleanup(); err != nil {
		t.Fatalf("retry partial allocation cleanup: %v", err)
	}
	if allocations.Load() != 2 || frees.Load() != 2 || len(freed) != 2 || freed[1] != allocatedObject {
		t.Fatalf("after retry allocations/frees=%d/%d order=%v; want 2/2 without reallocating", allocations.Load(), frees.Load(), freed)
	}
	if err := retained.RetryCleanup(); err != nil {
		t.Fatalf("idempotent cleanup retry: %v", err)
	}
	if frees.Load() != 2 {
		t.Fatalf("cleanup repeated completed VirtualFree: %d attempts", frees.Load())
	}
}



func TestNativeAutomationEventSinkRejectsAmbiguousNameIDMetadata(t *testing.T) {
	iid := NativeAutomationInterfaceID{Data1: 0xA11CE008, Data2: 0x4322}
	cases := []struct {
		name string
		nameIDs map[string]int32
	}{
		{name: "blank name", nameIDs: map[string]int32{" \t ": 1}},
		{name: "case-insensitive duplicate", nameIDs: map[string]int32{"Workbook_Open": 1, "workbook_open": 2}},
		{name: "trimmed duplicate", nameIDs: map[string]int32{"Cancel": 1, " Cancel ": 2}},
	}
	originalAlloc := nativeEventAllocCall
	defer func() { nativeEventAllocCall = originalAlloc }()
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			var allocations atomic.Int32
			nativeEventAllocCall = func(uintptr) (unsafe.Pointer, error) {
				allocations.Add(1)
				return nil, errors.New("allocation must not run for invalid metadata")
			}
			_, err := NewNativeAutomationEventSinkWithNameIDs(
				iid,
				func(NativeAutomationEventCall) error { return nil },
				test.nameIDs,
			)
			if err == nil {
				t.Fatal("invalid name metadata was accepted")
			}
			if allocations.Load() != 0 {
				t.Fatalf("native allocations=%d; metadata validation must precede allocation", allocations.Load())
			}
		})
	}
}


func TestNativeAutomationEventSinkMetadataOwnsCanonicalParameterSnapshot(t *testing.T) {
	iid := NativeAutomationInterfaceID{Data1: 0xA11CE009, Data2: 0x4322}
	members := []NativeAutomationEventMember{{
		Name: " Workbook_Open ",
		DISPID: 11,
		Parameters: []NativeAutomationEventParameter{{
			Name: " Cancel ",
			DISPID: 0,
			Direction: " OUT ",
			ByReference: true,
			HasDefault: true,
			Default: Long(7),
		}},
	}}
	sink, err := NewNativeAutomationEventSinkWithMetadata(iid, func(NativeAutomationEventCall) error { return nil }, members)
	if err != nil { t.Fatal(err) }
	defer sink.Close()
	// Construction must snapshot and canonicalize caller-owned metadata.
	members[0].Name = "Changed"
	members[0].DISPID = 99
	members[0].Parameters[0].Name = "ChangedParameter"
	members[0].Parameters[0].DISPID = 99
	members[0].Parameters[0].Direction = "in"
	members[0].Parameters[0].Default = Long(99)
	state := nativeEventState(sink.Pointer())
	if state == nil { t.Fatal("constructed sink has no registered metadata state") }
	if got := state.nameIDs["workbook_open"]; got != 11 { t.Fatalf("canonical member name maps to DISPID %d; want 11", got) }
	if _, exists := state.nameIDs["changed"]; exists { t.Fatal("caller mutation changed the sink's member-name index") }
	member, exists := state.members[11]
	if !exists { t.Fatal("original member metadata was not retained") }
	if member.Name != "Workbook_Open" || len(member.Parameters) != 1 { t.Fatalf("stored member metadata=%+v; want canonical member and one parameter", member) }
	parameter := member.Parameters[0]
	if parameter.Name != "Cancel" || parameter.DISPID != 0 || parameter.Direction != "out" || !parameter.ByReference { t.Fatalf("stored parameter metadata=%+v; want canonical independent snapshot", parameter) }
	if got, err := parameter.Default.Int64(); err != nil || got != 7 { t.Fatalf("stored parameter default=%v, err=%v; want 7", got, err) }
	arguments, err := member.Arguments(NativeAutomationEventCall{DISPID: 11, Arguments: []NativeAutomationEventArgument{{Value: Boolean(false), ByReference: true}}})
	if err != nil { t.Fatal(err) }
	if len(arguments) != 1 || arguments[0].Direction != "out" || !arguments[0].ByReference { t.Fatalf("adapted arguments=%+v; want ByRef [out] metadata", arguments) }
}


func TestNativeAutomationEventSinkSetApartmentRejectsClosingSink(t *testing.T) {
	sink, err := NewNativeAutomationEventSink(func(NativeAutomationEventCall) error { return nil })
	if err != nil { t.Fatal(err) }
	defer func() {
		sink.mu.Lock()
		sink.closing = false
		sink.mu.Unlock()
		if err := sink.Close(); err != nil { t.Errorf("close event sink: %v", err) }
	}()
	state := nativeEventState(sink.Pointer())
	if state == nil { t.Fatal("new event sink has no native state") }
	previousApartment := &NativeAutomationSTA{}
	state.apartment = previousApartment
	sink.mu.Lock()
	sink.closing = true
	sink.mu.Unlock()
	if err := sink.setApartment(nil); err == nil || !strings.Contains(err.Error(), "closing") {
		t.Fatalf("setApartment error=%v; want closing-state rejection", err)
	}
	if state.apartment != previousApartment { t.Fatal("setApartment mutated apartment while sink was closing") }
}
