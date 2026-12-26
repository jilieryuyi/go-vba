package runtime

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
)

// Source: internal/runtime/errors_test.go
func TestErrorCatalogIncludesArgumentAndObjectErrors(t *testing.T) {
	cases := map[int]string{
		424: "ObjectRequired",
		429: "ActiveXComponentCantCreateObject",
		430: "ClassDoesNotSupportAutomation",
		438: "ObjectDoesNotSupportMember",
		440: "AutomationError",
		448: "NamedArgumentNotFound",
		458: "VariableUsesAutomationTypeNotSupported",
		449: "ArgumentNotOptional",
		450: "WrongNumberOfArguments",
	}
	for number, name := range cases {
		definition, ok := ErrorDefinitionFor(number)
		if !ok || definition.Name != name {
			t.Fatalf("ErrorDefinitionFor(%d) = %#v, %v; want %q", number, definition, ok, name)
		}
	}
}

func TestMapErrorClassifiesArgumentAndObjectCauses(t *testing.T) {
	cases := []struct {
		cause  error
		number int
	}{
		{ErrObjectRequired, ErrNumberObjectRequired},
		{ErrNamedArgumentNotFound, ErrNumberNamedArgumentNotFound},
		{ErrObjectDoesNotSupportMember, ErrNumberObjectDoesNotSupport},
		{ErrArgumentNotOptional, ErrNumberArgumentNotOptional},
		{ErrWrongNumberOfArguments, ErrNumberWrongNumberOfArguments},
	}
	for _, tc := range cases {
		mapped := MapError(tc.cause)
		if mapped.Number != tc.number {
			t.Errorf("MapError(%v).Number = %d, want %d", tc.cause, mapped.Number, tc.number)
		}
	}
}

func TestMapErrorHostNumberOverridesNestedRuntimeError(t *testing.T) {
	cause := &RuntimeError{Number: ErrNumberTypeMismatch, Description: "inner mismatch", Cause: ErrTypeMismatch}
	err := NewHostError(ErrNumberObjectRequired, "host requires object", "Document.Range", "host.chm", 17, cause)
	mapped := MapError(err)
	if mapped.Number != ErrNumberObjectRequired || mapped.Description != "host requires object" {
		t.Fatalf("host metadata did not override nested runtime error: %#v", mapped)
	}
	if mapped.Source != "Document.Range" || mapped.HelpFile != "host.chm" || mapped.HelpContext != 17 {
		t.Fatalf("host help/source metadata lost: %#v", mapped)
	}
	if !errors.Is(mapped, ErrTypeMismatch) {
		t.Fatal("nested cause chain was not preserved")
	}
}

func TestMapErrorHostWithoutNumberInheritsNestedRuntimeError(t *testing.T) {
	cause := &RuntimeError{Number: ErrNumberSubscriptOutOfRange, Description: "index outside bounds", Source: "Module.Read", Cause: errors.New("bounds")}
	err := NewHostError(0, "", "Host.Collection", "collection.chm", 9, cause)
	mapped := MapError(err)
	if mapped.Number != ErrNumberSubscriptOutOfRange || mapped.Description != "index outside bounds" {
		t.Fatalf("nested runtime classification was not retained: %#v", mapped)
	}
	if mapped.Source != "Host.Collection" || mapped.HelpFile != "collection.chm" || mapped.HelpContext != 9 {
		t.Fatalf("host context was not merged: %#v", mapped)
	}
}

func TestMapErrorCopiesCallStack(t *testing.T) {
	original := &RuntimeError{Number: 5, Description: "failure", CallStack: []ErrorFrame{{Procedure: "Run"}}}
	mapped := MapError(original)
	mapped.CallStack[0].Procedure = "Changed"
	if original.CallStack[0].Procedure != "Run" {
		t.Fatal("MapError must not share mutable call stack storage")
	}
}

func TestInvalidProcedureCallMapsToVBARuntimeErrorFive(t *testing.T) {
	definition, ok := ErrorDefinitionFor(5)
	if !ok || definition.Name != "InvalidProcedureCall" {
		t.Fatalf("ErrorDefinitionFor(5) = %#v, %v", definition, ok)
	}
	mapped := MapError(ErrInvalidProcedureCall)
	if mapped.Number != 5 || mapped.Description != "Invalid procedure call or argument" {
		t.Fatalf("MapError(ErrInvalidProcedureCall) = %#v", mapped)
	}
}

func TestVBAErrorNumberFromHRESULT(t *testing.T) {
	tests := []struct {
		name string
		value int64
		want int
		ok bool
	}{
		{name: "VBA facility overflow", value: -2146828282, want: 6, ok: true}, // 0x800A0006
		{name: "VBA facility type mismatch", value: -2146828267, want: 21, ok: true}, // 0x800A0015
		{name: "Automation type mismatch", value: -2147352571, want: 13, ok: true}, // 0x80020005
		{name: "Automation overflow", value: -2147352566, want: 6, ok: true}, // 0x8002000A
		{name: "COM interface unavailable", value: -2147467262, want: 430, ok: true}, // 0x80004002 E_NOINTERFACE
		{name: "COM class not registered", value: -2147221164, want: 429, ok: true}, // 0x80040154 REGDB_E_CLASSNOTREG
		{name: "Automation unknown interface", value: -2147352575, want: 430, ok: true}, // 0x80020001
		{name: "Automation bad variant type", value: -2147352568, want: 458, ok: true}, // 0x80020008
		{name: "Automation exception", value: -2147352567, want: 440, ok: true}, // 0x80020009
		{name: "unknown HRESULT", value: -2147221503, want: 0, ok: false}, // 0x80040001 (vbObjectError + 1)
		{name: "facility control with zero VBA number", value: -2146828288, want: 0, ok: false}, // 0x800A0000
		{name: "positive value", value: 6, want: 0, ok: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := VBAErrorNumberFromHRESULT(test.value)
			if got != test.want || ok != test.ok {
				t.Fatalf("VBAErrorNumberFromHRESULT(%d) = (%d, %v), want (%d, %v)", test.value, got, ok, test.want, test.ok)
			}
		})
	}
}

func TestMapErrorUsesPreservedHRESULTAtRuntimeBoundary(t *testing.T) {
	cause := errors.New("Automation dispatch rejected the argument")
	native := NewHRESULTError(int32(-2147352571), cause)
	mapped := MapError(native)
	if mapped.Number != 13 || mapped.Description != "Type mismatch" {
		t.Fatalf("MapError(HRESULT) = %#v, want VBA error 13", mapped)
	}
	if !errors.Is(mapped, cause) {
		t.Fatal("mapped HRESULT error did not preserve its native cause")
	}

	host := NewHostError(0, "", "Office.Range.Value", "office-help.chm", 23, native)
	mapped = MapError(host)
	if mapped.Number != 13 || mapped.Description != "Type mismatch" {
		t.Fatalf("MapError(HostError(HRESULT)) = %#v, want VBA error 13", mapped)
	}
	if mapped.Source != "Office.Range.Value" || mapped.HelpFile != "office-help.chm" || mapped.HelpContext != 23 {
		t.Fatalf("host metadata lost while mapping HRESULT: %#v", mapped)
	}

	// An explicit host-selected VBA number remains authoritative.
	override := NewHostError(91, "host-selected object error", "Office.Range", "", 0, native)
	mapped = MapError(override)
	if mapped.Number != 91 || mapped.Description != "host-selected object error" {
		t.Fatalf("explicit HostError metadata did not override HRESULT: %#v", mapped)
	}

	// Unknown HRESULTs remain application-defined and retain their cause.
	unknownCause := errors.New("unknown native failure")
	unknown := NewHRESULTError(int32(-2147221503), unknownCause)
	mapped = MapError(unknown)
	if mapped.Number != ErrNumberApplicationDefined || !errors.Is(mapped, unknownCause) {
		t.Fatalf("unknown HRESULT mapping = %#v; want application-defined with preserved cause", mapped)
	}
}

func TestMapErrorHostWrapperCopiesNestedCallStack(t *testing.T) {
	nested := &RuntimeError{
		Number: 13, Description: "Type mismatch",
		CallStack: []ErrorFrame{{Procedure: "Workbook.Open"}},
	}
	host := NewHostError(0, "host context", "Office.Adapter", "", 0, nested)
	mapped := MapError(host)
	if mapped == nil || len(mapped.CallStack) != 1 {
		t.Fatalf("MapError(host-wrapped RuntimeError) = %#v, want one call-stack frame", mapped)
	}
	mapped.CallStack[0].Procedure = "mutated by caller"
	if nested.CallStack[0].Procedure != "Workbook.Open" {
		t.Fatalf("mapping host-wrapped error mutated nested call stack: %#v", nested.CallStack)
	}
}

func TestMapErrorNestedHostWrappersMergeMetadataOuterWins(t *testing.T) {
	nested := &RuntimeError{
		Number: 13, Description: "Type mismatch", Source: "runtime.source",
		CallStack: []ErrorFrame{{Procedure: "Workbook.Open"}},
	}
	inner := NewHostError(701, "inner description", "inner.adapter", "inner.chm", 11, nested)
	outer := NewHostError(702, "", "outer.adapter", "", 0, inner)

	mapped := MapError(outer)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 702 || mapped.Description != "inner description" ||
		mapped.Source != "outer.adapter" || mapped.HelpFile != "inner.chm" || mapped.HelpContext != 11 {
		t.Fatalf("nested host metadata merge = %+v", mapped)
	}
	if len(mapped.CallStack) != 1 || mapped.CallStack[0].Procedure != "Workbook.Open" {
		t.Fatalf("nested call stack was not preserved: %+v", mapped.CallStack)
	}
	mapped.CallStack[0].Procedure = "changed"
	if nested.CallStack[0].Procedure != "Workbook.Open" {
		t.Fatalf("mapping nested host wrappers aliased original call stack: %+v", nested.CallStack)
	}
}

func TestMapErrorHostNumberOverrideRefreshesCanonicalDescription(t *testing.T) {
	nested := &RuntimeError{
		Number: 13, Description: "Type mismatch", Source: "runtime.source",
		CallStack: []ErrorFrame{{Procedure: "Document.Open"}},
	}
	host := NewHostError(91, "", "Office.Range", "", 0, nested)
	mapped := MapError(host)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 91 {
		t.Fatalf("mapped Number = %d, want 91", mapped.Number)
	}
	if mapped.Description != "Object variable or With block variable not set" {
		t.Fatalf("mapped Description = %q, want canonical description for error 91", mapped.Description)
	}
	if nested.Description != "Type mismatch" || nested.Number != 13 {
		t.Fatalf("mapping mutated nested RuntimeError: %+v", nested)
	}
}

func TestMapErrorUnknownHostNumberDoesNotKeepNestedDescription(t *testing.T) {
	nested := &RuntimeError{
		Number: 13, Description: "Type mismatch", Source: "runtime.source",
		CallStack: []ErrorFrame{{Procedure: "Document.Open"}},
	}
	mapped := MapError(NewHostError(70001, "", "Office.Adapter", "", 0, nested))
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 70001 {
		t.Fatalf("mapped Number = %d, want 70001", mapped.Number)
	}
	if mapped.Description != "" {
		t.Fatalf("mapped Description = %q, want empty rather than stale inner description", mapped.Description)
	}
	if mapped.Source != "Office.Adapter" {
		t.Fatalf("mapped Source = %q, want Office.Adapter", mapped.Source)
	}
	if len(mapped.CallStack) != 1 || mapped.CallStack[0].Procedure != "Document.Open" {
		t.Fatalf("mapped CallStack = %#v, want preserved nested frame", mapped.CallStack)
	}
}

func TestMapErrorResumeWithoutErrorUsesVBAError20(t *testing.T) {
	mapped := MapError(ErrResumeWithoutError)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 20 || mapped.Description != "Resume without error" {
		t.Fatalf("mapped Resume error = %+v, want VBA error 20", mapped)
	}
	if !errors.Is(mapped, ErrResumeWithoutError) {
		t.Fatalf("mapped error does not preserve ErrResumeWithoutError cause: %v", mapped)
	}
}

func TestMapErrorClassifiesAdditionalAutomationHRESULTs(t *testing.T) {
	tests := []struct {
		name   string
		value  int32
		number int
	}{
		{name: "unknown interface", value: int32(-2147352575), number: 430},
		{name: "bad variant type", value: int32(-2147352568), number: 458},
		{name: "Automation exception", value: int32(-2147352567), number: 440},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cause := errors.New("native Automation failure")
			mapped := MapError(NewHRESULTError(test.value, cause))
			if mapped == nil || mapped.Number != test.number {
				t.Fatalf("MapError(HRESULT 0x%08X) = %#v, want VBA error %d", uint32(test.value), mapped, test.number)
			}
			if !errors.Is(mapped, cause) {
				t.Fatalf("mapped error lost native cause: %v", mapped)
			}
		})
	}
}


func TestErrorCatalogIncludesCoreTrappableErrors(t *testing.T) {
	cases := map[int]struct {
		name, description string
	}{
		10: {"ArrayFixedOrLocked", "This array is fixed or temporarily locked"},
		14: {"OutOfStringSpace", "Out of string space"},
		16: {"ExpressionTooComplex", "Expression too complex"},
		17: {"CantPerformRequestedOperation", "Can't perform requested operation"},
		18: {"UserInterrupt", "User interrupt occurred"},
		47: {"TooManyDLLApplicationClients", "Too many DLL application clients"},
		48: {"ErrorLoadingDLL", "Error in loading DLL"},
		49: {"BadDLLCallingConvention", "Bad DLL calling convention"},
		51: {"InternalError", "Internal error"},
		57: {"DeviceIOError", "Device I/O error"},
		59: {"BadRecordLength", "Bad record length"},
		63: {"BadRecordNumber", "Bad record number"},
		67: {"TooManyFiles", "Too many files"},
		68: {"DeviceUnavailable", "Device unavailable"},
		71: {"DiskNotReady", "Disk not ready"},
		93: {"InvalidPatternString", "Invalid pattern string"},
		97: {"FriendProcedureWrongInstance", "Can't call Friend procedure on an object that is not an instance of the defining class"},
		98: {"PrivateObjectReference", "A property or method call cannot include a reference to a private object, either as an argument or as a return value"},
	}
	for number, want := range cases {
		definition, ok := ErrorDefinitionFor(number)
		if !ok {
			t.Errorf("ErrorDefinitionFor(%d) missing", number)
			continue
		}
		if definition.Number != number || definition.Name != want.name || definition.Description != want.description {
			t.Errorf("ErrorDefinitionFor(%d) = %#v, want name %q and description %q", number, definition, want.name, want.description)
		}
	}
}


func TestErrorCatalogIncludesReturnWithoutGoSub(t *testing.T) {
	definition, ok := ErrorDefinitionFor(3)
	if !ok {
		t.Fatal("ErrorDefinitionFor(3) not found")
	}
	if definition.Name != "ReturnWithoutGoSub" || definition.Description != "Return without GoSub" {
		t.Fatalf("ErrorDefinitionFor(3) = %#v, want ReturnWithoutGoSub", definition)
	}
}


func TestMapErrorClassifiesReturnWithoutGoSubAsErrorThree(t *testing.T) {
	mapped := MapError(ErrReturnWithoutGoSub)
	if mapped == nil || mapped.Number != 3 || mapped.Description != "Return without GoSub" {
		t.Fatalf("MapError(ErrReturnWithoutGoSub) = %#v, want VBA error 3", mapped)
	}
}

func TestForLoopNotInitializedMapsToVBARuntimeErrorNinetyTwo(t *testing.T) {
	definition, ok := ErrorDefinitionFor(92)
	if !ok {
		t.Fatal("VBA error catalog does not define error 92")
	}
	if definition.Name != "ForLoopNotInitialized" || definition.Description != "For loop not initialized" {
		t.Fatalf("error 92 definition = %+v, want canonical ForLoopNotInitialized definition", definition)
	}

	mapped := MapError(ErrForLoopNotInitialized)
	if mapped == nil {
		t.Fatal("MapError returned nil for ErrForLoopNotInitialized")
	}
	if mapped.Number != 92 || mapped.Description != definition.Description {
		t.Fatalf("MapError(ErrForLoopNotInitialized) = %+v, want VBA error 92", mapped)
	}
	if !errors.Is(mapped, ErrForLoopNotInitialized) {
		t.Fatalf("mapped error lost ErrForLoopNotInitialized cause: %v", mapped)
	}
}

// Source: internal/runtime/errors_control_flow_test.go
func TestMapErrorClassifiesControlFlowAndProcedureErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "return without GoSub", err: ErrReturnWithoutGoSub, want: 3},
		{name: "out of stack space", err: ErrOutOfStackSpace, want: 28},
		{name: "undefined procedure", err: ErrSubFunctionNotDefined, want: 35},
		{name: "uninitialized For loop", err: ErrForLoopNotInitialized, want: 92},
		{name: "missing Property Let", err: ErrPropertyLetNotDefined, want: 451},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mapped := MapError(test.err)
			if mapped == nil {
				t.Fatal("MapError returned nil")
			}
			if mapped.Number != test.want {
				t.Fatalf("error number = %d, want %d", mapped.Number, test.want)
			}
			definition, ok := ErrorDefinitionFor(test.want)
			if !ok {
				t.Fatalf("error %d is missing from the VBA catalog", test.want)
			}
			if mapped.Description != definition.Description {
				t.Fatalf("description = %q, want %q", mapped.Description, definition.Description)
			}
		})
	}
}

func TestVBAErrorCatalogContainsControlFlowDefinitions(t *testing.T) {
	for _, number := range []int{3, 7, 28, 35, 92, 451} {
		definition, ok := ErrorDefinitionFor(number)
		if !ok {
			t.Errorf("VBA error %d is missing", number)
			continue
		}
		if definition.Number != number || definition.Name == "" || definition.Description == "" {
			t.Errorf("VBA error %d has incomplete definition: %#v", number, definition)
		}
	}
}

// Source: internal/runtime/errors_noncomparable_wrapper_test.go
type sliceBackedError []string

func (e sliceBackedError) Error() string { return fmt.Sprint([]string(e)) }

func TestMapErrorWrappedHostWithNonComparableOuterError(t *testing.T) {
	outer := sliceBackedError{"adapter", "failure"}
	host := NewHostError(91, "object not set", "Office.Range", "", 0, errors.New("host cause"))
	err := errors.Join(outer, fmt.Errorf("host boundary: %w", host))

	mapped := MapError(err)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 91 {
		t.Fatalf("mapped number = %d, want 91", mapped.Number)
	}
	if !errors.Is(mapped, host.(*HostError).Cause) {
		t.Fatal("host cause was lost")
	}
	// A slice-backed value is not comparable, so errors.Is can never match it.
	// Verify discoverability by type instead: errors.As walks the same chain.
	var gotOuter sliceBackedError
	if !errors.As(mapped, &gotOuter) {
		t.Fatal("non-comparable outer error was lost")
	}
}


func TestMapErrorWrappedHostWithoutCauseAndNonComparableOuterError(t *testing.T) {
	outer := sliceBackedError{"adapter", "context"}
	host := NewHostError(70001, "host-defined failure", "Office.Adapter", "", 0, nil)
	err := errors.Join(outer, fmt.Errorf("operation context: %w", host))

	mapped := MapError(err)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 70001 || mapped.Description != "host-defined failure" {
		t.Fatalf("mapped host metadata = %#v", mapped)
	}
	if !errors.As(mapped, new(sliceBackedError)) {
		t.Fatal("non-comparable outer wrapper was lost")
	}
	if !errors.Is(mapped, host.(*HostError)) {
		t.Fatal("wrapped HostError was lost")
	}
}

// Source: internal/runtime/errors_wrapped_host_test.go
func TestMapErrorPreservesWrappersOutsideHostError(t *testing.T) {
	outerCause := errors.New("outer adapter sentinel")
	hostCause := errors.New("host transport failure")
	host := NewHostError(91, "host object failure", "Office.Range", "", 0, hostCause)
	wrapped := fmt.Errorf("dispatch boundary: %w", host)
	wrapped = fmt.Errorf("request boundary: %w", errors.Join(outerCause, wrapped))

	mapped := MapError(wrapped)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 91 || mapped.Description != "host object failure" {
		t.Fatalf("mapped host metadata = %#v", mapped)
	}
	for _, cause := range []error{outerCause, hostCause} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped error chain does not preserve %v", cause)
		}
	}
	var gotHost *HostError
	if !errors.As(mapped, &gotHost) {
		t.Fatal("mapped wrapped error chain does not expose the original HostError")
	}
	if gotHost.Description != "host object failure" || gotHost.Source != "Office.Range" {
		t.Errorf("errors.As HostError = %#v, want original host metadata", gotHost)
	}
}

func TestMapErrorPreservesOuterWrapperAroundHostWithoutCause(t *testing.T) {
	sentinel := errors.New("adapter sentinel")
	host := NewHostError(0, "adapter supplied description", "Office.Workbook", "", 0, nil)
	mapped := MapError(fmt.Errorf("adapter context: %w", errors.Join(sentinel, host)))
	if mapped == nil || mapped.Description != "adapter supplied description" {
		t.Fatalf("mapped error = %#v", mapped)
	}
	if !errors.Is(mapped, sentinel) {
		t.Fatal("outer adapter sentinel was lost from the mapped cause chain")
	}
}


func TestMapErrorPreservesDirectHostErrorTypeAndCause(t *testing.T) {
	providerSentinel := errors.New("provider diagnostic")
	host := &HostError{
		Number: 438,
		Description: "host member failure",
		Source: "Office.Range.Value",
		HelpFile: "office-help.chm",
		HelpContext: 4380,
		Cause: providerSentinel,
	}
	mapped := MapError(host)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	var gotHost *HostError
	if !errors.As(mapped, &gotHost) {
		t.Fatalf("mapped error chain does not expose original *HostError: %T %v", mapped, mapped)
	}
	if gotHost != host {
		t.Fatalf("errors.As returned HostError %p, want original %p", gotHost, host)
	}
	if !errors.Is(mapped, providerSentinel) {
		t.Fatal("mapped error chain does not preserve provider cause")
	}
	if mapped.Cause == nil || mapped.Cause.Error() != providerSentinel.Error() {
		t.Fatalf("mapped Cause = %v, want original provider cause %q", mapped.Cause, providerSentinel.Error())
	}
	if mapped.Number != host.Number || mapped.Description != host.Description ||
		mapped.Source != host.Source || mapped.HelpFile != host.HelpFile || mapped.HelpContext != host.HelpContext {
		t.Fatalf("mapped VBA metadata = %#v, want HostError metadata", mapped)
	}
}


func TestMapErrorPreservesNestedHostErrorMetadataAndCauseChain(t *testing.T) {
	providerSentinel := errors.New("inner provider sentinel")
	inner := &HostError{
		Number: 438,
		Description: "inner dispatch failure",
		Source: "Office.Range.Value",
		HelpFile: "inner.chm",
		HelpContext: 4380,
		Cause: providerSentinel,
	}
	outer := &HostError{
		Number: 91,
		Description: "outer object failure",
		Source: "Office.Workbook",
		HelpFile: "outer.chm",
		HelpContext: 9100,
		Cause: fmt.Errorf("adapter invocation: %w", inner),
	}

	mapped := MapError(outer)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 91 || mapped.Description != "outer object failure" ||
		mapped.Source != "Office.Workbook" || mapped.HelpFile != "outer.chm" ||
		mapped.HelpContext != 9100 {
		t.Fatalf("outer HostError metadata was not given precedence: %#v", mapped)
	}
	var gotOuter *HostError
	if !errors.As(mapped, &gotOuter) || gotOuter != outer {
		t.Fatalf("outer HostError not discoverable: got %#v", gotOuter)
	}
	var gotInner *HostError
	if !errors.As(errors.Unwrap(gotOuter), &gotInner) || gotInner != inner {
		t.Fatalf("inner HostError not discoverable through outer cause: got %#v", gotInner)
	}
	if !errors.Is(mapped, providerSentinel) {
		t.Fatal("nested provider sentinel was lost")
	}
}

func TestMapErrorPreservesEveryHostErrorInJoinedCauses(t *testing.T) {
	firstCause := errors.New("first provider sentinel")
	secondCause := errors.New("second provider sentinel")
	first := &HostError{Number: 438, Description: "first host failure", Source: "Office.Range", Cause: firstCause}
	second := &HostError{Number: 91, Description: "second host failure", Source: "Office.Workbook", Cause: secondCause}

	mapped := MapError(errors.Join(first, second))
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != first.Number || mapped.Description != first.Description || mapped.Source != first.Source {
		t.Fatalf("first HostError should supply primary VBA metadata: %#v", mapped)
	}
	var gotFirst *HostError
	if !errors.As(mapped, &gotFirst) || gotFirst != first {
		t.Fatalf("first HostError not discoverable: %#v", gotFirst)
	}
	joined, ok := mapped.Cause.(interface{ Unwrap() []error })
	if !ok {
		t.Fatalf("mapped cause = %T, want joined multi-error", mapped.Cause)
	}
	causes := joined.Unwrap()
	if len(causes) != 2 {
		t.Fatalf("joined causes = %d, want 2", len(causes))
	}
	var gotSecond *HostError
	if !errors.As(causes[1], &gotSecond) || gotSecond != second {
		t.Fatalf("second HostError = %#v, want original %#v", gotSecond, second)
	}
	for _, sentinel := range []error{firstCause, secondCause} {
		if !errors.Is(mapped, sentinel) {
			t.Errorf("joined provider sentinel %v was lost", sentinel)
		}
	}
}


func TestMapErrorKnownPrimaryFailureWinsOverLaterCleanupHostError(t *testing.T) {
	cleanupCause := errors.New("cleanup close failure")
	cleanup := NewHostError(440, "cleanup automation failure", "Office.Close", "", 0, cleanupCause)
	joined := errors.Join(
		fmt.Errorf("procedure execution: %w", ErrReturnWithoutGoSub),
		fmt.Errorf("deferred cleanup: %w", cleanup),
	)

	mapped := MapError(joined)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 3 || mapped.Description != "Return without GoSub" {
		t.Fatalf("primary error = (%d, %q), want VBA error 3", mapped.Number, mapped.Description)
	}
	if !errors.Is(mapped, ErrReturnWithoutGoSub) || !errors.Is(mapped, cleanupCause) {
		t.Fatalf("mapped cause chain lost primary or cleanup failure: %v", mapped)
	}
	var gotCleanup *HostError
	if !errors.As(mapped, &gotCleanup) || gotCleanup.Number != 440 || gotCleanup.Source != "Office.Close" {
		t.Fatalf("cleanup HostError not retained: %#v", gotCleanup)
	}
}

func TestMapErrorUnclassifiedFirstJoinBranchDoesNotHideTypedHostError(t *testing.T) {
	adapterDiagnostic := errors.New("adapter supplied context without VBA classification")
	host := NewHostError(91, "object not set", "Office.Range.Value", "", 0, errors.New("provider failure"))
	mapped := MapError(errors.Join(adapterDiagnostic, host))
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 91 || mapped.Description != "object not set" || mapped.Source != "Office.Range.Value" {
		t.Fatalf("typed HostError metadata was not retained: %#v", mapped)
	}
	if !errors.Is(mapped, adapterDiagnostic) {
		t.Fatal("outer adapter diagnostic was lost from cause chain")
	}
}


func TestMapErrorNestedJoinKeepsPrimaryRuntimeErrorAndAllCleanupCauses(t *testing.T) {
	primaryCause := errors.New("procedure body failure")
	firstCleanupCause := errors.New("rollback failure")
	secondCleanupCause := errors.New("close failure")
	primary := &RuntimeError{
		Number:      35,
		Description: "Sub or Function not defined",
		Source:      "Module1.Worker",
		Cause:       primaryCause,
		CallStack:   []ErrorFrame{{}},
	}
	rollback := NewHostError(440, "rollback automation failure", "Office.Transaction.Rollback", "", 0, firstCleanupCause)
	closeErr := NewHostError(91, "close object failure", "Office.Range.Close", "", 0, secondCleanupCause)

	// The operation error is nested under both a join and a single-error
	// wrapper. Cleanup failures are retained, but must not replace error 35.
	inner := errors.Join(fmt.Errorf("execution wrapper: %w", primary), rollback)
	outer := fmt.Errorf("evaluation teardown: %w", errors.Join(inner, closeErr))

	mapped := MapError(outer)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 35 || mapped.Description != primary.Description || mapped.Source != primary.Source {
		t.Fatalf("primary runtime metadata = %#v, want error 35 from procedure execution", mapped)
	}
	for _, cause := range []error{primaryCause, firstCleanupCause, secondCleanupCause} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped cause chain lost %v", cause)
		}
	}
	// errors.As returns only the first *HostError in the chain, so verify each
	// cleanup failure by identity instead.
	if !errors.Is(mapped, rollback) {
		t.Fatal("rollback HostError not retained")
	}
	if !errors.Is(mapped, closeErr) {
		t.Fatal("close HostError not retained")
	}

	// RuntimeError values are copied at the mapping boundary. Mutating the
	// returned stack must not mutate the error object supplied by the caller.
	originalFrame := primary.CallStack[0]
	mapped.CallStack[0] = ErrorFrame{}
	if !reflect.DeepEqual(primary.CallStack[0], originalFrame) {
		t.Fatal("mapped CallStack aliases the original RuntimeError")
	}
}


func TestMapErrorPrimaryHostErrorWinsOverLaterRuntimeCleanupError(t *testing.T) {
	operationCause := errors.New("Office document save failed")
	cleanupCause := errors.New("VBA teardown failed")
	primary := NewHostError(4605, "Document is locked", "Office.Document.Save", "office-help.chm", 88, operationCause)
	cleanup := &RuntimeError{
		Number:      91,
		Description: "Object variable or With block variable not set",
		Source:      "Module1.Cleanup",
		Cause:       cleanupCause,
	}
	joined := fmt.Errorf("evaluation boundary: %w", errors.Join(
		fmt.Errorf("host operation: %w", primary),
		fmt.Errorf("deferred cleanup: %w", cleanup),
	))

	mapped := MapError(joined)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 4605 || mapped.Description != "Document is locked" ||
		mapped.Source != "Office.Document.Save" || mapped.HelpFile != "office-help.chm" ||
		mapped.HelpContext != 88 {
		t.Fatalf("primary HostError metadata = %#v, want operation error 4605", mapped)
	}
	for _, cause := range []error{operationCause, cleanupCause} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped error chain lost %v", cause)
		}
	}
	var gotPrimary *HostError
	if !errors.As(mapped, &gotPrimary) || gotPrimary.Number != 4605 {
		t.Fatalf("primary HostError not discoverable: %#v", gotPrimary)
	}
	// errors.As stops at the first *RuntimeError in the chain, so verify the
	// cleanup failure by identity instead.
	if !errors.Is(mapped, cleanup) {
		t.Fatal("cleanup RuntimeError not discoverable")
	}
}


func TestMapErrorUnclassifiedPrimaryDiagnosticDoesNotHideTypedRuntimeCleanupError(t *testing.T) {
	operationDiagnostic := errors.New("adapter returned an unclassified operation diagnostic")
	cleanupCause := errors.New("cleanup procedure failed")
	cleanup := &RuntimeError{
		Number:      91,
		Description: "Object variable or With block variable not set",
		Source:      "Module1.Cleanup",
		Cause:       cleanupCause,
		CallStack:   []ErrorFrame{{}},
	}
	joined := fmt.Errorf("evaluation teardown: %w", errors.Join(
		fmt.Errorf("operation adapter: %w", operationDiagnostic),
		fmt.Errorf("cleanup adapter: %w", cleanup),
	))

	mapped := MapError(joined)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 91 || mapped.Description != cleanup.Description || mapped.Source != cleanup.Source {
		t.Fatalf("typed cleanup RuntimeError metadata = %#v, want VBA error 91", mapped)
	}
	for _, cause := range []error{operationDiagnostic, cleanupCause} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped error chain lost %v", cause)
		}
	}
	var gotRuntime *RuntimeError
	if !errors.As(mapped, &gotRuntime) || gotRuntime.Number != 91 {
		t.Fatalf("typed cleanup RuntimeError not discoverable: %#v", gotRuntime)
	}
}


func TestMapErrorRecognizedAutomationHRESULT440RemainsPrimaryOverCleanupHostError(t *testing.T) {
	operationCause := errors.New("IDispatch operation raised DISP_E_EXCEPTION")
	cleanupCause := errors.New("cleanup object release failed")
	operation := NewHRESULTError(int32(-2147352567), operationCause)
	cleanup := NewHostError(91, "cleanup object not set", "Office.Range.Close", "", 0, cleanupCause)

	joined := fmt.Errorf("evaluation teardown: %w", errors.Join(
		fmt.Errorf("host invocation: %w", operation),
		fmt.Errorf("deferred cleanup: %w", cleanup),
	))
	mapped := MapError(joined)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 440 || mapped.Description != "Automation error" {
		t.Fatalf("primary HRESULT mapping = (%d, %q), want VBA Automation error 440", mapped.Number, mapped.Description)
	}
	for _, cause := range []error{operationCause, cleanupCause} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped cause chain lost %v", cause)
		}
	}
	var gotCleanup *HostError
	if !errors.As(mapped, &gotCleanup) || gotCleanup.Number != 91 {
		t.Fatalf("cleanup HostError not retained: %#v", gotCleanup)
	}
}

// Source: internal/runtime/errors_wrapped_runtime_test.go
type nonComparableRuntimeWrapper []string

func (e nonComparableRuntimeWrapper) Error() string { return fmt.Sprint([]string(e)) }

func TestMapErrorPreservesWrappersAroundRuntimeError(t *testing.T) {
	outer := errors.New("outer adapter context")
	innerCause := errors.New("runtime cause")
	original := &RuntimeError{
		Number: 13,
		Description: "Type mismatch",
		Cause: innerCause,
		CallStack: []ErrorFrame{{Procedure: "Workbook.Save"}},
	}
	wrapped := fmt.Errorf("dispatch operation: %w", original)
	err := errors.Join(outer, wrapped)

	mapped := MapError(err)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != 13 || mapped.Description != "Type mismatch" {
		t.Fatalf("mapped metadata = %#v", mapped)
	}
	for _, cause := range []error{outer, innerCause} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped error chain does not preserve %v", cause)
		}
	}
	mapped.CallStack[0].Procedure = "changed"
	if original.CallStack[0].Procedure != "Workbook.Save" {
		t.Fatal("MapError shared the original call-stack backing array")
	}
}

func TestMapErrorPreservesNonComparableWrapperAroundRuntimeError(t *testing.T) {
	outer := nonComparableRuntimeWrapper{"adapter", "context"}
	original := &RuntimeError{Number: 91, Description: "Object variable not set"}
	err := errors.Join(outer, fmt.Errorf("runtime boundary: %w", original))

	mapped := MapError(err)
	if mapped == nil || mapped.Number != 91 {
		t.Fatalf("mapped error = %#v", mapped)
	}
	if !errors.As(mapped, new(nonComparableRuntimeWrapper)) {
		t.Fatal("non-comparable outer wrapper was lost")
	}
}


func TestMapErrorPrefersPrimaryRuntimeErrorOverJoinedCleanupHostError(t *testing.T) {
	primaryCause := errors.New("original VBA evaluation cause")
	cleanupCause := errors.New("Office adapter Close failed")
	primary := &RuntimeError{
		Number: 728,
		Description: "primary VBA failure",
		CallStack: []ErrorFrame{{Procedure: "Workbook.Save"}},
		Cause: primaryCause,
	}
	cleanup := &HostError{
		Number: 91,
		Description: "cleanup object failure",
		Source: "Office.Workbook.Close",
		Cause: cleanupCause,
	}

	// This mirrors HostArgumentTransactionError: primary first, followed by
	// cleanup failures. An outer adapter wrapper must not change precedence.
	err := fmt.Errorf("Host transaction boundary: %w", errors.Join(primary, cleanup))
	mapped := MapError(err)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != primary.Number || mapped.Description != primary.Description {
		t.Fatalf("mapped metadata = (%d, %q), want primary VBA metadata (%d, %q)",
			mapped.Number, mapped.Description, primary.Number, primary.Description)
	}
	if len(mapped.CallStack) != 1 || mapped.CallStack[0].Procedure != "Workbook.Save" {
		t.Fatalf("primary call stack = %#v, want original VBA frame", mapped.CallStack)
	}
	for _, cause := range []error{primaryCause, cleanupCause, primary, cleanup} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped error chain lost cause %v", cause)
		}
	}
	var gotHost *HostError
	if !errors.As(mapped, &gotHost) || gotHost != cleanup {
		t.Fatalf("cleanup HostError should remain inspectable: got %#v", gotHost)
	}
}


func TestMapErrorKeepsPrimaryRuntimeErrorAcrossMultipleNestedCleanupErrors(t *testing.T) {
	primaryCause := errors.New("VBA calculation failed")
	rollbackCause := errors.New("Host Rollback failed")
	closeCause := errors.New("Host Close failed")
	primary := &RuntimeError{
		Number: 6,
		Description: "Overflow",
		Source: "Module.Calculate",
		Cause: primaryCause,
	}
	rollback := &HostError{
		Number: 91,
		Description: "rollback cleanup failure",
		Source: "Office.Transaction.Rollback",
		Cause: rollbackCause,
	}
	closeFailure := &HostError{
		Number: 440,
		Description: "close cleanup failure",
		Source: "Office.Transaction.Close",
		Cause: closeCause,
	}

	// Exercise both a non-comparable error value and nested joined cleanup
	// branches before mapping the primary VBA error.
	outer := nonComparableRuntimeWrapper{"adapter", "dispatch"}
	err := fmt.Errorf("transaction boundary: %w", errors.Join(
		outer,
		fmt.Errorf("primary invocation: %w", primary),
		errors.Join(rollback, closeFailure),
	))
	mapped := MapError(err)
	if mapped == nil {
		t.Fatal("MapError returned nil")
	}
	if mapped.Number != primary.Number || mapped.Description != primary.Description ||
		mapped.Source != primary.Source {
		t.Fatalf("mapped metadata = %#v; want primary RuntimeError metadata", mapped)
	}
	// A slice-backed value is not comparable, so errors.Is can never match it.
	for _, cause := range []error{primary, primaryCause, rollback, rollbackCause, closeFailure, closeCause} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped error chain lost cause %v", cause)
		}
	}
	if !errors.As(mapped, new(nonComparableRuntimeWrapper)) {
		t.Error("mapped error chain lost the non-comparable adapter wrapper")
	}
	var gotRollback *HostError
	if !errors.As(mapped, &gotRollback) || gotRollback != rollback {
		t.Errorf("first cleanup HostError should remain discoverable: %#v", gotRollback)
	}
	if !errors.Is(mapped, closeFailure) {
		t.Error("later Close HostError is not discoverable through the joined cause tree")
	}
}

func TestMapErrorWrappedHostErrorKeepsProviderCauseTextAndOuterChain(t *testing.T) {
	providerCause := errors.New("directory is not empty")
	host := NewHostError(75, "Path/File access error", "Test.FileSystem.RemoveDir", "", 0, providerCause)
	wrapped := fmt.Errorf("RmDir %q: %w", "folder", host)

	mapped := MapError(wrapped)
	if mapped == nil || mapped.Number != 75 || mapped.Description != "Path/File access error" {
		t.Fatalf("MapError(wrapped HostError) = %#v, want provider VBA 75 metadata", mapped)
	}
	if mapped.Cause == nil || mapped.Cause.Error() != providerCause.Error() {
		t.Fatalf("mapped Cause.Error() = %v, want provider cause %q", mapped.Cause, providerCause)
	}
	if !errors.Is(mapped, providerCause) {
		t.Fatal("mapped error lost provider cause from the unwrap chain")
	}
	var gotHost *HostError
	if !errors.As(mapped, &gotHost) || gotHost != host {
		t.Fatalf("mapped error lost wrapped HostError metadata: %#v", gotHost)
	}
}

