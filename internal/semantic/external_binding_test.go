package semantic

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func externalBindingFixture() *Symbol {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{AUTOMATION}", Version: "1.0", LCID: "0"},
		Name: "Automation",
		Types: []typelib.Type{{
			Name: "IWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Open", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				DISPID: 42, HasDISPID: true, ReturnType: "Long",
				Parameters: []typelib.Parameter{
					{Name: "fileName", Type: "String", Direction: typelib.DirectionIn},
					{Name: "mode", Type: "Long", Optional: true, HasDefault: true, Default: int64(1)},
					{Name: "locale", Type: "Long", IsLCID: true},
					{Name: "result", Type: "Long", Direction: typelib.DirectionOut, IsRetval: true},
				},
			}},
		}},
	}
	member := &library.Types[0].Members[0]
	return &Symbol{
		Name: member.Name, Kind: ExternalMemberSymbol,
		ExternalLibrary: library, ExternalType: &library.Types[0],
		ExternalMember: member,
	}
}

func TestBindExternalMemberCapturesDispatchSignature(t *testing.T) {
	symbol := externalBindingFixture()
	bound, err := BindExternalMember(symbol)
	if err != nil {
		t.Fatal(err)
	}
	if bound.Member.DISPID != 42 || !bound.Member.HasDISPID ||
		bound.Member.InvokeKind != typelib.InvokeMethod ||
		bound.LibraryName != "Automation" || bound.TypeName != "IWidget" {
		t.Fatalf("unexpected bound descriptor: %#v", bound)
	}
	wantTypeIdentity := symbol.ExternalType.Identity(symbol.ExternalLibrary.Identity)
	if bound.TypeIdentity.Key() != wantTypeIdentity.Key() {
		t.Fatalf("declaring type identity = %#v, want %#v", bound.TypeIdentity, wantTypeIdentity)
	}
	if bound.TypeIdentity.Library.Key() != bound.LibraryIdentity {
		t.Fatalf("declaring type library identity = %q, want %q", bound.TypeIdentity.Library.Key(), bound.LibraryIdentity)
	}
	// The descriptor owns its parameter slice and remains stable after the
	// source metadata is changed.
	symbol.ExternalMember.Parameters[0].Name = "changed"
	if bound.Member.Parameters[0].Name != "fileName" {
		t.Fatal("bound signature aliases source parameter slice")
	}
}

func TestBindExternalArgumentsSupportsNamedOptionalAndHiddenSlots(t *testing.T) {
	bound, err := BindExternalMember(externalBindingFixture())
	if err != nil {
		t.Fatal(err)
	}
	slots, err := bound.BindArguments([]ExternalArgument{
		{Name: "mode", Value: int64(3)},
		{Name: "fileName", Value: "report.xlsx"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 4 || slots[0].Value != "report.xlsx" || slots[0].Missing ||
		slots[1].Value != int64(3) || slots[1].Missing {
		t.Fatalf("bound source slots = %#v", slots)
	}
	if len(slots[0].SourceIndices) != 1 || slots[0].SourceIndices[0] != 1 ||
		len(slots[1].SourceIndices) != 1 || slots[1].SourceIndices[0] != 0 {
		t.Fatalf("named argument source mapping = %#v / %#v; want parameter 0 <- source 1, parameter 1 <- source 0", slots[0].SourceIndices, slots[1].SourceIndices)
	}
	if !slots[2].Parameter.IsLCID || !slots[3].Parameter.IsRetval {
		t.Fatalf("hidden Automation slots were lost: %#v", slots)
	}
	if slots[2].Missing || slots[3].Missing {
		t.Fatal("hidden Automation slots must not be represented as omitted Optional arguments")
	}
}

func TestBindExternalArgumentsDistinguishesOmittedOptionalFromEmpty(t *testing.T) {
	bound, err := BindExternalMember(externalBindingFixture())
	if err != nil {
		t.Fatal(err)
	}
	slots, err := bound.BindArguments([]ExternalArgument{{Value: "book.xlsx"}})
	if err != nil {
		t.Fatal(err)
	}
	if !slots[1].Missing || slots[1].Value != nil {
		t.Fatalf("omitted Optional slot = %#v; adapter must apply metadata default", slots[1])
	}
	// Explicit nil is still an explicitly supplied value, not Missing.
	slots, err = bound.BindArguments([]ExternalArgument{{Value: "book.xlsx"}, {Name: "mode", Value: nil}})
	if err != nil {
		t.Fatal(err)
	}
	if slots[1].Missing || slots[1].Value != nil {
		t.Fatalf("explicit nil slot = %#v", slots[1])
	}
}

func TestBindExternalArgumentsRejectsUnknownDuplicateAndMissing(t *testing.T) {
	bound, err := BindExternalMember(externalBindingFixture())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		args []ExternalArgument
	}{
		{name: "unknown", args: []ExternalArgument{{Value: "x"}, {Name: "other", Value: 1}}},
		{name: "duplicate", args: []ExternalArgument{{Value: "x"}, {Name: "FILENAME", Value: "y"}}},
		{name: "missing required", args: nil},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if _, err := bound.BindArguments(test.args); err == nil {
				t.Fatal("expected argument binding error")
			}
		})
	}
}

func TestBindExternalArgumentsCollectsParamArray(t *testing.T) {
	symbol := externalBindingFixture()
	symbol.ExternalMember.Parameters = []typelib.Parameter{
		{Name: "prefix", Type: "String"},
		{Name: "items", Type: "Variant", IsParamArray: true},
	}
	bound, err := BindExternalMember(symbol)
	if err != nil {
		t.Fatal(err)
	}
	slots, err := bound.BindArguments([]ExternalArgument{
		{Value: "p"},
		{Value: 1},
		{Value: 2},
		{Value: 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(slots[1].Variadic) != 3 || slots[1].Variadic[0] != 1 || slots[1].Variadic[2] != 3 {
		t.Fatalf("ParamArray values = %#v", slots[1].Variadic)
	}
	if len(slots[1].SourceIndices) != 3 || slots[1].SourceIndices[0] != 1 ||
		slots[1].SourceIndices[1] != 2 || slots[1].SourceIndices[2] != 3 {
		t.Fatalf("ParamArray source mapping = %#v; want [1 2 3]", slots[1].SourceIndices)
	}
}


func TestBindExternalMemberRejectsInconsistentAutomationMetadata(t *testing.T) {
	cases := []struct {
		name string
		edit func(*typelib.Member)
	}{
		{
			name: "method with property invoke kind",
			edit: func(member *typelib.Member) { member.InvokeKind = typelib.InvokePropertyGet },
		},
		{
			name: "property with method invoke kind",
			edit: func(member *typelib.Member) { member.Kind = typelib.MemberProperty },
		},
		{
			name: "ParamArray non Variant",
			edit: func(member *typelib.Member) {
				member.Parameters = []typelib.Parameter{{Name: "items", Type: "Long", IsParamArray: true}}
			},
		},
		{
			name: "default without Optional",
			edit: func(member *typelib.Member) {
				member.Parameters = []typelib.Parameter{{Name: "mode", Type: "Long", HasDefault: true, Default: int64(1)}}
			},
		},
		{
			name: "property setter assigned value ByRef",
			edit: func(member *typelib.Member) {
				member.Kind = typelib.MemberProperty
				member.InvokeKind = typelib.InvokePropertyPut
				member.Parameters = []typelib.Parameter{{Name: "value", Type: "Variant", ByReference: true}}
			},
		},
		{
			name: "property setter assigned value output-only",
			edit: func(member *typelib.Member) {
				member.Kind = typelib.MemberProperty
				member.InvokeKind = typelib.InvokePropertyPut
				member.Parameters = []typelib.Parameter{{Name: "value", Type: "Variant", Direction: typelib.DirectionOut, ByReference: true}}
			},
		},
		{
			name: "property setter assigned value input-output",
			edit: func(member *typelib.Member) {
				member.Kind = typelib.MemberProperty
				member.InvokeKind = typelib.InvokePropertyPutRef
				member.Parameters = []typelib.Parameter{{Name: "value", Type: "IDispatch", Direction: typelib.DirectionInOut, ByReference: true}}
			},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			symbol := externalBindingFixture()
			test.edit(symbol.ExternalMember)
			if _, err := BindExternalMember(symbol); err == nil {
				t.Fatal("expected metadata validation error")
			}
		})
	}
}


func TestBindExternalArgumentsRejectsPositionalAfterNamed(t *testing.T) {
	bound, err := BindExternalMember(externalBindingFixture())
	if err != nil {
		t.Fatal(err)
	}
	_, err = bound.BindArguments([]ExternalArgument{
		{Name: "fileName", Value: "book.xlsx"},
		{Value: int64(2)},
	})
	if err == nil {
		t.Fatal("expected positional argument after named argument to be rejected")
	}
}

func TestBindExternalArgumentsRejectsNamedParamArray(t *testing.T) {
	symbol := externalBindingFixture()
	symbol.ExternalMember.Parameters = []typelib.Parameter{
		{Name: "prefix", Type: "String"},
		{Name: "items", Type: "Variant", IsParamArray: true},
	}
	bound, err := BindExternalMember(symbol)
	if err != nil {
		t.Fatal(err)
	}
	_, err = bound.BindArguments([]ExternalArgument{
		{Value: "p"},
		{Name: "items", Value: []any{1, 2}},
	})
	if err == nil {
		t.Fatal("expected named ParamArray argument to be rejected")
	}
}

func TestBindArgumentsRejectsMissingForRequiredParameter(t *testing.T) {
	bound := &BoundExternalMember{Member: typelib.Member{
		Name: "Open", InvokeKind: typelib.InvokeMethod,
		Parameters: []typelib.Parameter{{Name: "path", Type: "String"}},
	}}
	_, err := bound.BindArguments([]ExternalArgument{{Value: "x", Missing: true}})
	if err == nil {
		t.Fatal("expected Missing for required parameter to be rejected")
	}
}

func TestBindArgumentsPreservesExplicitMissingForOptionalParameter(t *testing.T) {
	bound := &BoundExternalMember{Member: typelib.Member{
		Name: "Open", InvokeKind: typelib.InvokeMethod,
		Parameters: []typelib.Parameter{{Name: "mode", Type: "Long", Optional: true, ByReference: true}},
	}}
	callerStorage := new(int)
	*callerStorage = 42
	slots, err := bound.BindArguments([]ExternalArgument{{
		Value: "ignored", Missing: true, Reference: callerStorage,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 1 || !slots[0].Missing {
		t.Fatalf("optional Missing slot = %+v", slots)
	}
	if slots[0].Value != nil || slots[0].Reference != nil {
		t.Fatalf("omitted Optional argument retained caller payload/reference: %+v", slots[0])
	}
	if *callerStorage != 42 {
		t.Fatalf("caller storage changed during argument binding: %d", *callerStorage)
	}
}

func TestBindArgumentsPreservesExplicitOptionalByRefAlias(t *testing.T) {
	bound := &BoundExternalMember{Member: typelib.Member{
		Name: "Mutate", InvokeKind: typelib.InvokeMethod,
		Parameters: []typelib.Parameter{{Name: "value", Type: "Long", Optional: true, ByReference: true}},
	}}
	callerStorage := new(int)
	*callerStorage = 42

	slots, err := bound.BindArguments([]ExternalArgument{{
		Value: int64(7), Reference: callerStorage,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 1 || slots[0].Missing || slots[0].Value != int64(7) ||
		slots[0].Reference != callerStorage {
		t.Fatalf("explicit Optional ByRef alias was not preserved: %#v", slots)
	}
	*callerStorage = 99
	if *slots[0].Reference.(*int) != 99 {
		t.Fatal("bound explicit ByRef reference no longer aliases caller storage")
	}

	omitted, err := bound.BindArguments(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(omitted) != 1 || !omitted[0].Missing || omitted[0].Reference != nil ||
		len(omitted[0].SourceIndices) != 0 {
		t.Fatalf("omitted Optional ByRef slot should be local and unassigned: %#v", omitted)
	}
}

func TestBindExternalMemberRejectsMultipleRetvalParameters(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DUPLICATE-RETVAL}", Version: "1.0", LCID: "0"},
		Name: "DuplicateRetval",
		Types: []typelib.Type{{Name: "IConverter", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "Convert", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{
				{Name: "first", Type: "Long", Direction: typelib.DirectionOut, IsRetval: true},
				{Name: "second", Type: "Long", Direction: typelib.DirectionOut, IsRetval: true},
			},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &Symbol{Name: member.Name, Kind: ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if _, err := BindExternalMember(symbol); err == nil || !strings.Contains(err.Error(), "more than one retval") {
		t.Fatalf("binding error = %v, want duplicate retval rejection", err)
	}
}


func TestBindExternalMemberRejectsInvalidParameterDirection(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{INVALID-DIRECTION}", Version: "1.0", LCID: "0"},
		Name: "InvalidDirection",
	}
	typ := &typelib.Type{Name: "IExample", Kind: typelib.KindDispatch}
	member := &typelib.Member{
		Name: "Run", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
		Parameters: []typelib.Parameter{{Name: "value", Type: "Long", Direction: typelib.ParameterDirection("output"), ByReference: true}},
	}
	symbol := &Symbol{Kind: ExternalMemberSymbol, ExternalLibrary: library, ExternalType: typ, ExternalMember: member}
	if _, err := BindExternalMember(symbol); err == nil {
		t.Fatal("expected invalid parameter direction to be rejected during semantic binding")
	}
}

func TestBindExternalMemberAllowsUnspecifiedParameterDirection(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{UNSPECIFIED-DIRECTION}", Version: "1.0", LCID: "0"},
		Name: "UnspecifiedDirection",
	}
	typ := &typelib.Type{Name: "IExample", Kind: typelib.KindDispatch}
	member := &typelib.Member{
		Name: "Run", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
		Parameters: []typelib.Parameter{{Name: "value", Type: "Long"}},
	}
	symbol := &Symbol{Kind: ExternalMemberSymbol, ExternalLibrary: library, ExternalType: typ, ExternalMember: member}
	if _, err := BindExternalMember(symbol); err != nil {
		t.Fatalf("unspecified direction should remain compatible: %v", err)
	}
}


func TestBindExternalMemberValidatesPropertyAccessorKindsAndSetterValue(t *testing.T) {
	cases := []struct {
		name string
		invokeKind typelib.InvokeKind
		parameters []typelib.Parameter
	}{
		{
			name: "unknown property invoke kind",
			invokeKind: typelib.InvokeKind("property-delete"),
		},
		{
			name: "setter without value parameter",
			invokeKind: typelib.InvokePropertyPut,
			parameters: []typelib.Parameter{{Name: "locale", Type: "Long", IsLCID: true}},
		},
		{
			name: "setter ParamArray as value",
			invokeKind: typelib.InvokePropertyPutRef,
			parameters: []typelib.Parameter{{Name: "items", Type: "Variant", IsParamArray: true}},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			symbol := externalBindingFixture()
			symbol.ExternalMember.Kind = typelib.MemberProperty
			symbol.ExternalMember.InvokeKind = test.invokeKind
			symbol.ExternalMember.Parameters = append([]typelib.Parameter(nil), test.parameters...)
			if _, err := BindExternalMember(symbol); err == nil {
				t.Fatal("expected invalid property accessor metadata to be rejected")
			}
		})
	}
}

func TestBindExternalMemberAcceptsPropertyGetAndValueSetters(t *testing.T) {
	for _, invokeKind := range []typelib.InvokeKind{typelib.InvokePropertyGet, typelib.InvokePropertyPut, typelib.InvokePropertyPutRef} {
		t.Run(string(invokeKind), func(t *testing.T) {
			symbol := externalBindingFixture()
			symbol.ExternalMember.Kind = typelib.MemberProperty
			symbol.ExternalMember.InvokeKind = invokeKind
			if invokeKind == typelib.InvokePropertyPut || invokeKind == typelib.InvokePropertyPutRef {
				symbol.ExternalMember.Parameters = []typelib.Parameter{{Name: "value", Type: "Variant"}}
			} else {
				symbol.ExternalMember.Parameters = nil
			}
			if _, err := BindExternalMember(symbol); err != nil {
				t.Fatalf("valid %s accessor rejected: %v", invokeKind, err)
			}
		})
	}
}


func TestBindExternalMemberRejectsInvalidSetterValuePassingMode(t *testing.T) {
	cases := []struct {
		name string
		parameter typelib.Parameter
	}{
		{
			name: "optional assigned value",
			parameter: typelib.Parameter{Name: "rhs", Type: "Variant", Optional: true},
		},
		{
			name: "defaulted assigned value",
			parameter: typelib.Parameter{Name: "rhs", Type: "Variant", HasDefault: true},
		},
		{
			name: "byref assigned value",
			parameter: typelib.Parameter{Name: "rhs", Type: "Variant", ByReference: true},
		},
		{
			name: "out assigned value",
			parameter: typelib.Parameter{Name: "rhs", Type: "Variant", Direction: typelib.DirectionOut},
		},
		{
			name: "inout assigned value",
			parameter: typelib.Parameter{Name: "rhs", Type: "Variant", Direction: typelib.DirectionInOut},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			symbol := externalBindingFixture()
			symbol.ExternalMember.Kind = typelib.MemberProperty
			symbol.ExternalMember.InvokeKind = typelib.InvokePropertyPut
			symbol.ExternalMember.Parameters = []typelib.Parameter{test.parameter}
			if _, err := BindExternalMember(symbol); err == nil {
				t.Fatal("expected invalid assigned-value passing mode to be rejected")
			}
		})
	}
}

func TestBindExternalMemberAllowsInputAssignedValue(t *testing.T) {
	for _, direction := range []typelib.ParameterDirection{"", typelib.DirectionIn} {
		symbol := externalBindingFixture()
		symbol.ExternalMember.Kind = typelib.MemberProperty
		symbol.ExternalMember.InvokeKind = typelib.InvokePropertyPut
		symbol.ExternalMember.Parameters = []typelib.Parameter{{Name: "rhs", Type: "Variant", Direction: direction}}
		if _, err := BindExternalMember(symbol); err != nil {
			t.Fatalf("valid input setter parameter direction %q rejected: %v", direction, err)
		}
	}
}


func TestBindExternalArgumentsPreservesNamedArgumentOrigin(t *testing.T) {
	bound, err := BindExternalMember(externalBindingFixture())
	if err != nil { t.Fatal(err) }
	slots, err := bound.BindArguments([]ExternalArgument{
		{Name: "mode", Value: int64(2)},
		{Name: "fileName", Value: "report.docx"},
	})
	if err != nil { t.Fatal(err) }
	if !slots[0].Named || !slots[1].Named {
		t.Fatalf("named source arguments lost during signature binding: %#v", slots)
	}
	slots, err = bound.BindArguments([]ExternalArgument{{Value: "report.docx"}})
	if err != nil { t.Fatal(err) }
	if slots[0].Named {
		t.Fatalf("positional source argument marked named: %#v", slots[0])
	}
}


// TestBindExternalArgumentsSupportsPositionalThenNamedWithOptionalDefault
// locks down the legal mixed form: positional arguments may precede named
// arguments, while omitted Optional parameters retain their default metadata.
func TestBindExternalArgumentsSupportsPositionalThenNamedWithOptionalDefault(t *testing.T) {
	bound, err := BindExternalMember(externalBindingFixture())
	if err != nil {
		t.Fatal(err)
	}
	slots, err := bound.BindArguments([]ExternalArgument{
		{Value: "report.xlsx"},
		{Name: "mode", Value: int64(3)},
	})
	if err != nil {
		t.Fatalf("bind positional-then-named arguments: %v", err)
	}
	if len(slots) != 4 {
		t.Fatalf("got %d slots, want 4", len(slots))
	}
	if slots[0].Value != "report.xlsx" || slots[0].Missing || slots[0].Named {
		t.Fatalf("positional fileName slot = %#v", slots[0])
	}
	if slots[1].Value != int64(3) || slots[1].Missing || !slots[1].Named {
		t.Fatalf("named mode slot = %#v", slots[1])
	}
	if len(slots[0].SourceIndices) != 1 || slots[0].SourceIndices[0] != 0 ||
		len(slots[1].SourceIndices) != 1 || slots[1].SourceIndices[0] != 1 {
		t.Fatalf("source mapping = %#v / %#v", slots[0].SourceIndices, slots[1].SourceIndices)
	}

	omitted, err := bound.BindArguments([]ExternalArgument{{Value: "report.xlsx"}})
	if err != nil {
		t.Fatalf("bind omitted Optional default: %v", err)
	}
	if !omitted[1].Missing || !omitted[1].Parameter.Optional ||
		!omitted[1].Parameter.HasDefault || omitted[1].Parameter.Default != int64(1) {
		t.Fatalf("omitted Optional default metadata was lost: %#v", omitted[1])
	}
}
