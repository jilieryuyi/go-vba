package runtime

import (
	"errors"
	"testing"
)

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
