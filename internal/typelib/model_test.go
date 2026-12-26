package typelib

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func sampleLibrary() *Library {
	return &Library{
		Identity: Identity{GUID: "{LIB-GUID}", Version: "1.0", LCID: "0"},
		Name: "Example",
		Types: []Type{{
			Name: "IWidget", Kind: KindDispatch,
			Members: []Member{{
				Name: "Open", Kind: MemberMethod, ReturnType: "Long",
				Parameters: []Parameter{{Name: "fileName", Type: "String", Optional: true}},
			}},
		}},
	}
}

func TestLibraryValidateAndCaseInsensitiveLookup(t *testing.T) {
	library := sampleLibrary()
	if err := library.Validate(); err != nil {
		t.Fatal(err)
	}
	typ, ok := library.FindType("iwidget")
	if !ok {
		t.Fatal("type lookup failed")
	}
	member, ok := typ.FindMember("OPEN")
	if !ok || member.ReturnType != "Long" || len(member.Parameters) != 1 {
		t.Fatalf("member lookup = %#v, %v", member, ok)
	}
}

func TestLibraryRejectsDuplicateTypeAndMemberNames(t *testing.T) {
	library := sampleLibrary()
	library.Types = append(library.Types, Type{Name: "iwidget", Kind: KindInterface})
	if err := library.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate type") {
		t.Fatalf("duplicate type error = %v", err)
	}
	library = sampleLibrary()
	library.Types[0].Members = append(library.Types[0].Members, Member{Name: "open", Kind: MemberMethod})
	if err := library.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate member") {
		t.Fatalf("duplicate member error = %v", err)
	}
}

func TestRegistryRegistersAndLoadsByIdentity(t *testing.T) {
	registry := NewRegistry()
	library := sampleLibrary()
	if err := registry.Register(library); err != nil {
		t.Fatal(err)
	}
	got, err := registry.LoadTypeLibrary(context.Background(), Identity{
		GUID: "{lib-guid}", Version: "1.0", LCID: "0",
	})
	if err != nil || got == library || got.Identity.Key() != library.Identity.Key() {
		t.Fatalf("loaded=%p source=%p err=%v", got, library, err)
	}
}

func TestRegistryHonorsCanceledContextAndMissingIdentity(t *testing.T) {
	registry := NewRegistry()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := registry.LoadTypeLibrary(ctx, Identity{}); err == nil {
		t.Fatal("expected context cancellation")
	}
	if _, err := registry.LoadTypeLibrary(context.Background(), Identity{GUID: "{missing}"}); err == nil {
		t.Fatal("expected missing-library error")
	}
	if _, err := registry.LoadTypeLibrary(nil, Identity{}); err == nil {
		t.Fatal("expected nil-context error")
	}
}

func TestAutomationMemberPreservesDispatchAndParameterFlags(t *testing.T) {
	library := sampleLibrary()
	member := &library.Types[0].Members[0]
	member.InvokeKind = InvokeMethod
	member.DISPID = 42
	member.HasDISPID = true
	member.HelpString = "Opens a document"
	member.Parameters[0].Direction = DirectionInOut
	member.Parameters[0].ByReference = true
	member.Parameters[0].Optional = true
	member.Parameters[0].HasDefault = true
	member.Parameters[0].Default = "default.txt"
	if err := library.Validate(); err != nil {
		t.Fatal(err)
	}
	got, ok := library.FindType("IWidget")
	if !ok {
		t.Fatal("type lookup failed")
	}
	gotMember, ok := got.FindMember("Open")
	if !ok {
		t.Fatal("member lookup failed")
	}
	if !gotMember.HasDISPID || gotMember.DISPID != 42 || gotMember.InvokeKind != InvokeMethod {
		t.Fatalf("dispatch identity = %#v", gotMember)
	}
	parameter := gotMember.Parameters[0]
	if parameter.Direction != DirectionInOut || !parameter.ByReference ||
		!parameter.Optional || !parameter.HasDefault || parameter.Default != "default.txt" {
		t.Fatalf("parameter flags = %#v", parameter)
	}
}

func TestLibraryValidateRejectsInvalidAutomationMetadata(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Library)
		want string
	}{
		{
			name: "unknown type kind",
			edit: func(library *Library) { library.Types[0].Kind = TypeKind("unknown") },
			want: "invalid kind",
		},
		{
			name: "unknown member kind",
			edit: func(library *Library) { library.Types[0].Members[0].Kind = MemberKind("event") },
			want: "invalid kind",
		},
		{
			name: "unknown invoke kind",
			edit: func(library *Library) { library.Types[0].Members[0].InvokeKind = InvokeKind("invoke-unknown") },
			want: "invalid invoke kind",
		},
		{
			name: "optional parameter count below varargs sentinel",
			edit: func(library *Library) { library.Types[0].Members[0].OptionalParameterCount = -2 },
			want: "invalid optional parameter count",
		},
		{
			name: "optional parameter count exceeds signature",
			edit: func(library *Library) { library.Types[0].Members[0].OptionalParameterCount = 2 },
			want: "invalid optional parameter count",
		},
		{
			name: "unknown parameter direction",
			edit: func(library *Library) { library.Types[0].Members[0].Parameters[0].Direction = ParameterDirection("sideways") },
			want: "invalid direction",
		},
		{
			name: "multiple retval parameters",
			edit: func(library *Library) {
				first := library.Types[0].Members[0].Parameters[0]
				first.Direction = DirectionOut
				first.Optional = false
				first.IsRetval = true
				second := first
				second.Name = "secondResult"
				library.Types[0].Members[0].Parameters = []Parameter{first, second}
			},
			want: "more than one retval",
		},
		{
			name: "retval must be required out",
			edit: func(library *Library) {
				parameter := &library.Types[0].Members[0].Parameters[0]
				parameter.Direction = DirectionInOut
				parameter.IsRetval = true
			},
			want: "required [out]",
		},
		{
			name: "retval and lcid",
			edit: func(library *Library) {
				parameter := &library.Types[0].Members[0].Parameters[0]
				parameter.Direction = DirectionOut
				parameter.Optional = false
				parameter.IsRetval = true
				parameter.IsLCID = true
			},
			want: "both retval and LCID",
		},
		{
			name: "global member is not constant",
			edit: func(library *Library) { library.Constants = []Member{{Name: "Bad", Kind: MemberMethod}} },
			want: "not a constant",
		},
		{
			name: "duplicate global constant",
			edit: func(library *Library) {
				library.Constants = []Member{
					{Name: "Flag", Kind: MemberConstant},
					{Name: "flag", Kind: MemberConstant},
				}
			},
			want: "duplicate constant",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			library := sampleLibrary()
			test.edit(library)
			if err := library.Validate(); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("validation error = %v, want substring %q", err, test.want)
			}
		})
	}
}


func TestLibraryValidateAcceptsOptionalParameterCountBoundaries(t *testing.T) {
	for _, count := range []int16{-1, 0, 1} {
		t.Run(fmt.Sprintf("count_%d", count), func(t *testing.T) {
			library := sampleLibrary()
			library.Types[0].Members[0].OptionalParameterCount = count
			if err := library.Validate(); err != nil {
				t.Fatalf("optional parameter count %d rejected: %v", count, err)
			}
		})
	}
}

func TestLibraryValidateAcceptsDocumentedFunctionFlags(t *testing.T) {
	library := sampleLibrary()
	library.Types[0].Members[0].FunctionFlags = FuncFlagKnownMask
	if err := library.Validate(); err != nil {
		t.Fatalf("documented FUNCFLAGS mask rejected: %v", err)
	}
}


func TestRegistryReturnsIsolatedStructuralSnapshots(t *testing.T) {
	registry := NewRegistry()
	source := sampleLibrary()
	if err := registry.Register(source); err != nil {
		t.Fatal(err)
	}

	// Mutating the source after registration must not alter the registered copy.
	source.Types[0].Name = "MutatedSource"
	source.Types[0].Members[0].Parameters[0].Name = "mutatedParameter"

	first, err := registry.LoadTypeLibrary(context.Background(), Identity{
		GUID: "{LIB-GUID}", Version: "1.0", LCID: "0",
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.Types[0].Name != "IWidget" || first.Types[0].Members[0].Parameters[0].Name != "fileName" {
		t.Fatalf("registered snapshot changed with source mutation: %#v", first)
	}

	// Mutating one loaded copy must not affect later loads.
	first.Types[0].Name = "MutatedRead"
	first.Types[0].Members[0].Parameters[0].Name = "mutatedReadParameter"
	second, err := registry.LoadTypeLibrary(context.Background(), Identity{
		GUID: "{LIB-GUID}", Version: "1.0", LCID: "0",
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.Types[0].Name != "IWidget" || second.Types[0].Members[0].Parameters[0].Name != "fileName" {
		t.Fatalf("loaded snapshot mutation leaked into registry: %#v", second)
	}
	if first == second {
		t.Fatal("registry returned the same library pointer to independent callers")
	}
}


func TestLibraryValidateSourceInterfaceMetadata(t *testing.T) {
	tests := []struct {
		name string
		types []Type
		wantErr bool
	}{
		{
			name: "source flag only on interfaces",
			types: []Type{{Name: "WidgetClass", Kind: KindCoClass, SourceInterface: true}},
			wantErr: true,
		},
		{
			name: "source list only on coclass",
			types: []Type{{Name: "IWidget", Kind: KindDispatch, SourceInterfaces: []string{"IWidgetEvents"}}},
			wantErr: true,
		},
		{
			name: "empty source name",
			types: []Type{{Name: "WidgetClass", Kind: KindCoClass, SourceInterfaces: []string{" "}}},
			wantErr: true,
		},
		{
			name: "duplicate source name",
			types: []Type{{Name: "WidgetClass", Kind: KindCoClass, SourceInterfaces: []string{"IEvents", "ievents"}}},
			wantErr: true,
		},
		{
			name: "valid source interface metadata",
			types: []Type{
				{Name: "IWidgetEvents", Kind: KindDispatch, SourceInterface: true},
				{Name: "WidgetClass", Kind: KindCoClass, SourceInterfaces: []string{"IWidgetEvents"}},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			library := &Library{
				Identity: Identity{GUID: "{SOURCE-METADATA-VALIDATION}", Version: "1.0", LCID: "0"},
				Name: "SourceMetadataValidation",
				Types: test.types,
			}
			err := library.Validate()
			if test.wantErr && err == nil {
				t.Fatal("expected validation error")
			}
			if !test.wantErr && err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}
}


func TestLibraryCloneCopiesSourceInterfaceLists(t *testing.T) {
	library := &Library{
		Name: "CloneSourceInterfaces",
		Identity: Identity{GUID: "{CLONE-SOURCE-INTERFACES}", Version: "1.0", LCID: "0"},
		Types: []Type{{Name: "WidgetClass", Kind: KindCoClass, SourceInterfaces: []string{"IWidgetEvents"}}},
	}
	clone := library.Clone()
	clone.Types[0].SourceInterfaces[0] = "Changed"
	if got := library.Types[0].SourceInterfaces[0]; got != "IWidgetEvents" {
		t.Fatalf("clone mutation changed original source interface: %q", got)
	}
}


func TestDefaultMemberMetadataSupportsPropertyAccessorFamily(t *testing.T) {
	library := &Library{
		Identity: Identity{GUID: "{DEFAULT-MEMBER}", Version: "1.0", LCID: "0"},
		Name: "DefaultMemberAutomation",
		Types: []Type{{
			Name: "ICollection", Kind: KindDispatch,
			Members: []Member{
				{Name: "Item", Kind: MemberProperty, InvokeKind: InvokePropertyGet, DISPID: 0, HasDISPID: true, DefaultMember: true, ReturnType: "Variant",
					Parameters: []Parameter{{Name: "index", Type: "Long"}}},
				{Name: "Item", Kind: MemberProperty, InvokeKind: InvokePropertyPut, DISPID: 0, HasDISPID: true, DefaultMember: true,
					Parameters: []Parameter{{Name: "index", Type: "Long"}, {Name: "rhs", Type: "Variant"}}},
				{Name: "Item", Kind: MemberProperty, InvokeKind: InvokePropertyPutRef, DISPID: 0, HasDISPID: true, DefaultMember: true,
					Parameters: []Parameter{{Name: "index", Type: "Long"}, {Name: "rhs", Type: "Object"}}},
				{Name: "Count", Kind: MemberProperty, InvokeKind: InvokePropertyGet, DISPID: 1, HasDISPID: true, ReturnType: "Long"},
			},
		}},
	}
	if err := library.Validate(); err != nil {
		t.Fatalf("valid default property accessor family rejected: %v", err)
	}
	typ, ok := library.FindType("icollection")
	if !ok {
		t.Fatal("type lookup failed")
	}
	for _, tc := range []struct {
		kind InvokeKind
		want string
	}{
		{InvokePropertyGet, "Item"},
		{InvokePropertyPut, "Item"},
		{InvokePropertyPutRef, "Item"},
	} {
		member, ok := typ.FindDefaultMember(tc.kind)
		if !ok || member.Name != tc.want || !member.DefaultMember {
			t.Fatalf("default %s accessor = %#v, %v", tc.kind, member, ok)
		}
	}
	if _, ok := typ.FindDefaultMember(InvokeMethod); ok {
		t.Fatal("property default must not be returned for method invocation")
	}
}

func TestTypeLibraryRejectsMultipleLogicalDefaultMembers(t *testing.T) {
	library := &Library{
		Identity: Identity{GUID: "{MULTIPLE-DEFAULTS}", Version: "1.0", LCID: "0"},
		Name: "MultipleDefaults",
		Types: []Type{{
			Name: "IInvalid", Kind: KindDispatch,
			Members: []Member{
				{Name: "Item", Kind: MemberProperty, InvokeKind: InvokePropertyGet, DefaultMember: true},
				{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyGet, DefaultMember: true},
			},
		}},
	}
	if err := library.Validate(); err == nil || !strings.Contains(err.Error(), "multiple default members") {
		t.Fatalf("expected multiple default member validation error, got %v", err)
	}
}

func TestTypeLibraryRejectsConstantAsDefaultMember(t *testing.T) {
	library := &Library{
		Identity: Identity{GUID: "{CONSTANT-DEFAULT}", Version: "1.0", LCID: "0"},
		Name: "ConstantDefault",
		Types: []Type{{
			Name: "IInvalid", Kind: KindDispatch,
			Members: []Member{{Name: "Answer", Kind: MemberConstant, DefaultMember: true}},
		}},
	}
	if err := library.Validate(); err == nil || !strings.Contains(err.Error(), "non-callable") {
		t.Fatalf("expected non-callable default member validation error, got %v", err)
	}
}


func TestLibraryValidateAllowsDirectionOnlyWritableSourceEventParameters(t *testing.T) {
	for _, direction := range []ParameterDirection{DirectionOut, DirectionInOut} {
		library := sampleLibrary()
		library.Types[0].SourceInterface = true
		parameter := &library.Types[0].Members[0].Parameters[0]
		parameter.Direction = direction
		parameter.ByReference = false
		if err := library.Validate(); err != nil {
			t.Fatalf("source event direction %q without redundant ByRef flag should validate: %v", direction, err)
		}
	}
}

func TestLibraryValidateRequiresByRefForOutputDirections(t *testing.T) {
	for _, direction := range []ParameterDirection{DirectionOut, DirectionInOut} {
		library := sampleLibrary()
		library.Types[0].Members[0].Parameters[0].Direction = direction
		library.Types[0].Members[0].Parameters[0].ByReference = false
		if err := library.Validate(); err == nil || !strings.Contains(err.Error(), "not ByRef") {
			t.Fatalf("direction %q validation error = %v, want ByRef requirement", direction, err)
		}
		library.Types[0].Members[0].Parameters[0].ByReference = true
		if err := library.Validate(); err != nil {
			t.Fatalf("direction %q with ByRef should validate: %v", direction, err)
		}
	}
}


func TestLibraryValidateAllowsRetvalDirectionFromParamFlags(t *testing.T) {
	library := sampleLibrary()
	parameter := &library.Types[0].Members[0].Parameters[0]
	parameter.Direction = ""
	parameter.Optional = false
	parameter.HasDefault = false
	parameter.IsParamArray = false
	parameter.IsRetval = true
	parameter.IsLCID = false
	parameter.ByReference = true
	parameter.ParamFlags = ParamFlagOut | ParamFlagRetval
	parameter.HasParamFlags = true
	parameter.ByReference = false
	if err := library.Validate(); err != nil {
		t.Fatalf("non-ByRef [out, retval] ABI slot should validate: %v", err)
	}
	parameter.ByReference = true
	if err := library.Validate(); err != nil {
		t.Fatalf("raw PARAMFLAGS retval should validate: %v", err)
	}

	parameter.ParamFlags = ParamFlagIn | ParamFlagRetval
	if err := library.Validate(); err == nil || !strings.Contains(err.Error(), "required [out]") {
		t.Fatalf("input retval validation error = %v, want required [out]", err)
	}
}


func TestLibraryValidatePreservesUnknownFunctionFlagBits(t *testing.T) {
	library := sampleLibrary()
	member := &library.Types[0].Members[0]
	member.FunctionFlags = 0x8000
	if err := library.Validate(); err != nil {
		t.Fatalf("unknown raw FUNCFLAGS rejected: %v", err)
	}
	if member.FunctionFlags != 0x8000 {
		t.Fatalf("unknown raw FUNCFLAGS changed to %#x", member.FunctionFlags)
	}
}

func TestLibraryValidateVariableFlagsPreserveUnknownBits(t *testing.T) {
	for _, tc := range []struct {
		name string
		flags uint16
		wantError string
	}{
		{name: "no flags"},
		{name: "all documented flags", flags: VarFlagKnownMask},
		{name: "immediate bind", flags: VarFlagImmediateBind},
		{name: "unknown reserved bit retained", flags: 0x2000},
		{name: "documented and unknown bits retained", flags: VarFlagReadOnly | 0x8000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, scope := range []string{"library", "type"} {
				t.Run(scope, func(t *testing.T) {
					library := sampleLibrary()
					variable := Variable{Name: "Value", Type: "Long", Kind: VariablePerInstance, Flags: tc.flags}
					if scope == "library" {
						library.Variables = []Variable{variable}
					} else {
						library.Types[0].Variables = []Variable{variable}
					}
					err := library.Validate()
					if tc.wantError == "" {
						if err != nil { t.Fatalf("documented VARFLAGS %#x rejected: %v", tc.flags, err) }
					} else if err == nil || !strings.Contains(err.Error(), tc.wantError) {
						t.Fatalf("VARFLAGS %#x error = %v, want %q", tc.flags, err, tc.wantError)
					}
				})
			}
		})
	}
}

func TestVariableExposesSemanticVARFLAGSWithoutLosingRaw(t *testing.T) {
	const rawFlags = VarFlagReadOnly | VarFlagBindable | VarFlagHidden | VarFlagImmediateBind | 0x8000
	variable := Variable{Name: "Value", Type: "Long", Kind: VariablePerInstance, Flags: rawFlags}

	if !variable.IsReadOnly() || !variable.IsBindable() || !variable.IsHidden() {
		t.Fatalf("documented VARFLAGS semantics were lost: %#v", variable)
	}
	if variable.IsSource() || variable.IsRestricted() || variable.IsDefaultBind() || variable.IsNonBrowsable() {
		t.Fatalf("unrelated semantic VARFLAGS were inferred: %#v", variable)
	}
	if !variable.HasFlag(0x8000) {
		t.Fatalf("unknown raw VARFLAGS bit was not queryable: %#v", variable)
	}
	if variable.Flags != rawFlags {
		t.Fatalf("raw VARFLAGS changed: got %#x want %#x", variable.Flags, rawFlags)
	}
}

func TestLibraryValidateParamFlagsPreserveUnknownBits(t *testing.T) {
	tests := []struct {
		name string
		flags uint16
		wantError string
	}{
		{name: "custom data flag is supported", flags: ParamFlagIn | ParamFlagHasCustData},
		{name: "unknown high bit retained", flags: ParamFlagIn | 0x0080},
		{name: "unknown reserved bits retained", flags: ParamFlagIn | 0x8000},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			library := sampleLibrary()
			parameter := &library.Types[0].Members[0].Parameters[0]
			parameter.Optional = false
			parameter.Direction = DirectionIn
			parameter.ParamFlags = tc.flags
			parameter.HasParamFlags = true
			if err := library.Validate(); tc.wantError == "" {
				if err != nil { t.Fatalf("supported flags %#x rejected: %v", tc.flags, err) }
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("flags %#x error = %v, want %q", tc.flags, err, tc.wantError)
			}
		})
	}
}

func TestLibraryValidateRequiresByRefWhenParamFlagsDeclareOutput(t *testing.T) {
	for _, flags := range []uint16{ParamFlagOut, ParamFlagIn | ParamFlagOut} {
		library := sampleLibrary()
		parameter := &library.Types[0].Members[0].Parameters[0]
		parameter.Direction = ""
		// Keep the convenience fields consistent with the raw flags so this
		// regression isolates the output-direction/ByRef invariant.
		parameter.Optional = false
		parameter.HasDefault = false
		parameter.IsRetval = false
		parameter.IsLCID = false
		parameter.IsParamArray = false
		parameter.ParamFlags = flags
		parameter.HasParamFlags = true
		parameter.ByReference = false
		if err := library.Validate(); err == nil || !strings.Contains(err.Error(), "not ByRef") {
			t.Errorf("PARAMFLAGS %#x validation error = %v, want ByRef requirement", flags, err)
		}
		parameter.ByReference = true
		if err := library.Validate(); err != nil {
			t.Errorf("PARAMFLAGS %#x with ByRef should validate: %v", flags, err)
		}
	}
}

func TestFindMemberByInvokeKindSeparatesPropertyAccessors(t *testing.T) {
	typ := &Type{Name: "IWidget", Kind: KindDispatch, Members: []Member{
		{Name: "Caption", Kind: MemberProperty, InvokeKind: InvokePropertyPut, DISPID: 7, HasDISPID: true},
		{Name: "Caption", Kind: MemberProperty, InvokeKind: InvokePropertyGet, DISPID: 7, HasDISPID: true},
		{Name: "Caption", Kind: MemberProperty, InvokeKind: InvokePropertyPutRef, DISPID: 7, HasDISPID: true},
	}}
	for _, kind := range []InvokeKind{InvokePropertyGet, InvokePropertyPut, InvokePropertyPutRef} {
		member, ok := typ.FindMemberByInvokeKind("caption", kind)
		if !ok || member.InvokeKind != kind || member.DISPID != 7 {
			t.Fatalf("lookup for %q = %#v, %v", kind, member, ok)
		}
	}
	if _, ok := typ.FindMemberByInvokeKind("Caption", InvokeKind("unknown")); ok {
		t.Fatal("invalid invoke kind must not match")
	}
	get, let, set := typ.FindPropertyAccessors("CAPTION")
	if get == nil || let == nil || set == nil ||
		get.InvokeKind != InvokePropertyGet || let.InvokeKind != InvokePropertyPut || set.InvokeKind != InvokePropertyPutRef {
		t.Fatalf("property accessors = get:%#v let:%#v set:%#v", get, let, set)
	}
}

func TestFindPropertyAccessorsReportsMissingAccessors(t *testing.T) {
	typ := &Type{Name: "IWidget", Kind: KindDispatch, Members: []Member{
		{Name: "Name", Kind: MemberProperty, InvokeKind: InvokePropertyGet},
	}}
	get, let, set := typ.FindPropertyAccessors("Name")
	if get == nil || let != nil || set != nil {
		t.Fatalf("unexpected partial accessors: get:%#v let:%#v set:%#v", get, let, set)
	}
	if get, let, set = (*Type)(nil).FindPropertyAccessors("Name"); get != nil || let != nil || set != nil {
		t.Fatalf("nil receiver should return nil accessors: %v %v %v", get, let, set)
	}
}


func TestTypeIdentityIsLibraryQualified(t *testing.T) {
	first := &Library{Identity: Identity{GUID: "{LIB-A}", Version: "1.0", LCID: "0"}, Types: []Type{
		{Name: "IShared", Kind: KindInterface, GUID: "{TYPE-SHARED}"},
	}}
	second := &Library{Identity: Identity{GUID: "{LIB-B}", Version: "1.0", LCID: "0"}, Types: []Type{
		{Name: "IShared", Kind: KindInterface, GUID: "{TYPE-SHARED}"},
	}}
	left, _ := first.FindType("IShared")
	right, _ := second.FindType("IShared")
	if left.Identity(first.Identity).Key() == right.Identity(second.Identity).Key() {
		t.Fatal("same-named types from different libraries must have distinct identities")
	}
}

func TestLibraryResolveTypeReferenceFollowsAliasChains(t *testing.T) {
	library := &Library{
		Identity: Identity{GUID: "{ALIAS-RESOLUTION}", Version: "1.0", LCID: "0"},
		Types: []Type{
			{Name: "IValue", Kind: KindInterface, GUID: "{I-VALUE}"},
			{Name: "ValueAlias", Kind: KindAlias, BaseType: "IValue"},
			{Name: "ValueAlias2", Kind: KindAlias, BaseType: "ValueAlias"},
		},
	}
	canonical, resolved, err := library.ResolveTypeReference("valuealias2")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := library.FindType("IValue")
	if resolved != want || canonical != want.Identity(library.Identity).Key() {
		t.Fatalf("resolved=(%q, %#v), want identity %q and target %#v", canonical, resolved, want.Identity(library.Identity).Key(), want)
	}
}

func TestLibraryResolveTypeReferenceBoundsAliasDepth(t *testing.T) {
	buildLibrary := func(aliasCount int) *Library {
		library := &Library{
			Identity: Identity{GUID: "{LOCAL-ALIAS-DEPTH}", Version: "1.0", LCID: "0"},
			Types: make([]Type, 0, aliasCount+1),
		}
		for index := 0; index < aliasCount; index++ {
			library.Types = append(library.Types, Type{
				Name: fmt.Sprintf("Alias%03d", index),
				Kind: KindAlias,
				BaseType: fmt.Sprintf("Alias%03d", index+1),
			})
		}
		library.Types = append(library.Types, Type{
			Name: fmt.Sprintf("Alias%03d", aliasCount),
			Kind: KindInterface,
			GUID: "{LOCAL-ALIAS-TARGET}",
		})
		return library
	}
	t.Run("maximum depth accepted", func(t *testing.T) {
		library := buildLibrary(maxTypeAliasResolutionDepth)
		_, resolved, err := library.ResolveTypeReference("Alias000")
		if err != nil {
			t.Fatalf("resolve alias chain at limit: %v", err)
		}
		if resolved == nil || resolved.Name != fmt.Sprintf("Alias%03d", maxTypeAliasResolutionDepth) {
			t.Fatalf("resolved type = %#v", resolved)
		}
	})
	t.Run("depth over limit rejected", func(t *testing.T) {
		library := buildLibrary(maxTypeAliasResolutionDepth + 1)
		_, _, err := library.ResolveTypeReference("Alias000")
		if err == nil || !strings.Contains(err.Error(), "exceeds maximum depth") {
			t.Fatalf("alias depth error = %v, want bounded-depth error", err)
		}
	})
}

func TestLibraryResolveTypeReferenceReportsAliasCyclesAndMissingTargets(t *testing.T) {
	library := &Library{
		Identity: Identity{GUID: "{ALIAS-CYCLE}", Version: "1.0", LCID: "0"},
		Types: []Type{
			{Name: "AliasA", Kind: KindAlias, BaseType: "AliasB"},
			{Name: "AliasB", Kind: KindAlias, BaseType: "AliasA"},
			{Name: "BrokenAlias", Kind: KindAlias},
		},
	}
	if _, _, err := library.ResolveTypeReference("AliasA"); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("cycle error = %v, want alias cycle", err)
	}
	if _, _, err := library.ResolveTypeReference("BrokenAlias"); err == nil || !strings.Contains(err.Error(), "no base type") {
		t.Fatalf("missing target error = %v, want missing base type", err)
	}
}

func TestPropertyGetLetTypeCompatibilityResolvesAliases(t *testing.T) {
	library := &Library{
		Identity: Identity{GUID: "{PROPERTY-ALIAS-TYPES}", Version: "1.0", LCID: "0"},
		Name: "PropertyAliasTypes",
		Types: []Type{
			{Name: "IValue", Kind: KindInterface, GUID: "{I-VALUE}"},
			{Name: "ValueAlias", Kind: KindAlias, BaseType: "IValue"},
			{Name: "IWidget", Kind: KindDispatch, Members: []Member{
				{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyGet, ReturnType: "IValue"},
				{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPut,
					Parameters: []Parameter{{Name: "rhs", Type: "ValueAlias"}}},
			}},
		},
	}
	if err := library.Validate(); err != nil {
		t.Fatalf("alias-equivalent Property Get/Let types rejected: %v", err)
	}
}

func TestLibraryValidatePropertyAccessorFamilyContracts(t *testing.T) {
	base := func() *Library {
		return &Library{
			Identity: Identity{GUID: "{PROPERTY-FAMILY-CONTRACT}", Version: "1.0", LCID: "0"},
			Name: "PropertyFamilyContract",
			Types: []Type{{
				Name: "IWidget", Kind: KindDispatch,
				Members: []Member{
					{Name: "Item", Kind: MemberProperty, InvokeKind: InvokePropertyGet, DISPID: 7, HasDISPID: true, ReturnType: "Variant",
						Parameters: []Parameter{{Name: "row", Type: "Long", Direction: DirectionIn}}},
					{Name: "Item", Kind: MemberProperty, InvokeKind: InvokePropertyPut, DISPID: 7, HasDISPID: true,
						Parameters: []Parameter{{Name: "row", Type: "Long", Direction: DirectionIn}, {Name: "rhs", Type: "Variant", Direction: DirectionIn}}},
					{Name: "Item", Kind: MemberProperty, InvokeKind: InvokePropertyPutRef, DISPID: 7, HasDISPID: true,
						Parameters: []Parameter{{Name: "row", Type: "Long", Direction: DirectionIn}, {Name: "rhs", Type: "Object", Direction: DirectionIn}}},
				},
			}},
		}
	}
	tests := []struct {
		name string
		edit func(*Library)
		want string
	}{
		{
			name: "valid get put putref family",
			edit: func(*Library) {},
		},
		{
			name: "DISPID mismatch",
			edit: func(library *Library) { library.Types[0].Members[2].DISPID = 8 },
			want: "different DISPIDs",
		},
		{
			name: "index count mismatch",
			edit: func(library *Library) { library.Types[0].Members[1].Parameters = library.Types[0].Members[1].Parameters[1:] },
			want: "incompatible index parameter contract",
		},
		{
			name: "index type mismatch",
			edit: func(library *Library) { library.Types[0].Members[2].Parameters[0].Type = "String" },
			want: "incompatible index parameter contract",
		},
		{
			name: "index parameter name mismatch",
			edit: func(library *Library) { library.Types[0].Members[2].Parameters[0].Name = "column" },
			want: "incompatible index parameter contract",
		},
		{
			name: "index parameter names are case insensitive",
			edit: func(library *Library) { library.Types[0].Members[2].Parameters[0].Name = "ROW" },
		},
		{
			name: "index direction mismatch",
			edit: func(library *Library) {
				index := &library.Types[0].Members[1].Parameters[0]
				index.Direction = DirectionInOut
				index.ByReference = true
			},
			want: "incompatible index parameter contract",
		},
		{
			name: "index optional mismatch",
			edit: func(library *Library) { library.Types[0].Members[2].Parameters[0].Optional = true },
			want: "incompatible index parameter contract",
		},
		{
			name: "put and putref value types may differ",
			edit: func(library *Library) {
				library.Types[0].Members[0].ReturnType = "Long"
				library.Types[0].Members[1].Parameters[1].Type = "Long"
				library.Types[0].Members[2].Parameters[1].Type = "Object"
			},
		},
		{
			name: "Property Let value type must match getter return type",
			edit: func(library *Library) {
				library.Types[0].Members[1].Parameters[1].Type = "Long"
			},
			want: "Property Get return type",
		},
		{
			name: "Property Let type comparison is case insensitive",
			edit: func(library *Library) {
				library.Types[0].Members[1].Parameters[1].Type = "variant"
			},
		},
		{
			name: "unknown getter type does not reject populated setter type",
			edit: func(library *Library) {
				library.Types[0].Members[0].ReturnType = ""
				library.Types[0].Members[1].Parameters[1].Type = "Long"
			},
		},
		{
			name: "Property Set reference type may differ from getter type",
			edit: func(library *Library) {
				library.Types[0].Members[2].Parameters[1].Type = "IWidget"
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			library := base()
			test.edit(library)
			err := library.Validate()
			if test.want == "" && err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
			if test.want != "" && (err == nil || !strings.Contains(err.Error(), test.want)) {
				t.Fatalf("validation error = %v, want substring %q", err, test.want)
			}
		})
	}
}


func TestLibraryValidateRejectsMalformedPropertyAccessorDescriptors(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Library)
		want string
	}{
		{
			name: "put without value parameter",
			edit: func(library *Library) {
				library.Types[0].Members = []Member{{
					Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPut,
				}}
			},
			want: "must declare a final value parameter",
		},
		{
			name: "property invoke kind on method",
			edit: func(library *Library) {
				library.Types[0].Members[0].InvokeKind = InvokePropertyGet
			},
			want: "but is not a property",
		},
		{
			name: "Property Let final value is output-only",
			edit: func(library *Library) {
				library.Types[0].Members = []Member{{
					Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPut,
					Parameters: []Parameter{{Name: "rhs", Type: "Variant", Direction: DirectionOut}},
				}}
			},
			want: "final value parameter must be input-only",
		},
		{
			name: "Property Set final value is retval",
			edit: func(library *Library) {
				library.Types[0].Members = []Member{{
					Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPutRef,
					Parameters: []Parameter{{Name: "rhs", Type: "Object", ParamFlags: ParamFlagIn | ParamFlagRetval, HasParamFlags: true}},
				}}
			},
			want: "final value parameter must be input-only",
		},
		{
			name: "Property Let final value is LCID metadata",
			edit: func(library *Library) {
				library.Types[0].Members = []Member{{
					Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPut,
					Parameters: []Parameter{{Name: "rhs", Type: "Long", ParamFlags: ParamFlagIn | ParamFlagLCID, HasParamFlags: true}},
				}}
			},
			want: "final value parameter must be input-only",
		},
		{
			name: "Property Let final value is optional",
			edit: func(library *Library) {
				library.Types[0].Members = []Member{{
					Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPut,
					Parameters: []Parameter{{Name: "rhs", Type: "Variant", Direction: DirectionIn, Optional: true}},
				}}
			},
			want: "final value parameter must be input-only and required",
		},
		{
			name: "Property Set final value has a default",
			edit: func(library *Library) {
				library.Types[0].Members = []Member{{
					Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPutRef,
					Parameters: []Parameter{{Name: "rhs", Type: "Object", Direction: DirectionIn, Optional: true, HasDefault: true, Default: "Nothing"}},
				}}
			},
			want: "final value parameter must be input-only and required",
		},
		{
			name: "Property Let final value is a ParamArray",
			edit: func(library *Library) {
				library.Types[0].Members = []Member{{
					Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPut,
					Parameters: []Parameter{{Name: "rhs", Type: "Variant", Direction: DirectionIn, IsParamArray: true}},
				}}
			},
			want: "final value parameter must be input-only and required",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			library := sampleLibrary()
			test.edit(library)
			if err := library.Validate(); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("validation error = %v, want substring %q", err, test.want)
			}
		})
	}
}


func TestLibraryValidateChecksPutAndPutRefDISPIDWithoutGetter(t *testing.T) {
	library := &Library{
		Identity: Identity{GUID: "{PROPERTY-PUT-DISPID}", Version: "1.0", LCID: "0"},
		Name: "PropertyPutDISPID",
		Types: []Type{{
			Name: "IWidget", Kind: KindDispatch,
			Members: []Member{
				{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPut, DISPID: 3, HasDISPID: true,
					Parameters: []Parameter{{Name: "rhs", Type: "Variant"}}},
				{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPutRef, DISPID: 4, HasDISPID: true,
					Parameters: []Parameter{{Name: "rhs", Type: "Object"}}},
			},
		}},
	}
	if err := library.Validate(); err == nil || !strings.Contains(err.Error(), "different DISPIDs") {
		t.Fatalf("validation error = %v, want different DISPIDs", err)
	}
}


func TestResolveTypeReferenceAcrossDeclaredLibrary(t *testing.T) {
	libraryAID := Identity{GUID: "{LIB-A}", Version: "1.0", LCID: "0"}
	libraryBID := Identity{GUID: "{LIB-B}", Version: "2.0", LCID: "0"}
	libraryA := &Library{
		Identity: libraryAID, Name: "LibraryA",
		References: []Identity{libraryBID},
		Types: []Type{{
			Name: "ExternalValue", Kind: KindAlias, BaseType: "IExternal",
			BaseTypeLibrary: &libraryBID,
		}},
	}
	libraryB := &Library{
		Identity: libraryBID, Name: "LibraryB",
		Types: []Type{{Name: "IExternal", Kind: KindInterface, GUID: "{I-EXTERNAL}"}},
	}
	registry := NewRegistry()
	if err := registry.Register(libraryB); err != nil {
		t.Fatal(err)
	}
	if err := libraryA.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(libraryA); err != nil {
		t.Fatal(err)
	}
	resolved, err := libraryA.ResolveTypeReferenceWithProvider(context.Background(), registry, "ExternalValue")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := libraryB.FindType("IExternal")
	if resolved.Key() != want.Identity(libraryBID).Key() {
		t.Fatalf("resolved identity = %q, want %q", resolved.Key(), want.Identity(libraryBID).Key())
	}
}

func TestResolveTypeReferenceRejectsUndeclaredAndMissingExternalTargets(t *testing.T) {
	libraryBID := Identity{GUID: "{LIB-B}", Version: "1.0", LCID: "0"}
	library := &Library{
		Identity: Identity{GUID: "{LIB-A}", Version: "1.0", LCID: "0"}, Name: "LibraryA",
		Types: []Type{{Name: "ExternalValue", Kind: KindAlias, BaseType: "Missing", BaseTypeLibrary: &libraryBID}},
	}
	if err := library.Validate(); err == nil || !strings.Contains(err.Error(), "undeclared base type library") {
		t.Fatalf("validation error = %v, want undeclared reference", err)
	}
	library.References = []Identity{libraryBID}
	if err := library.Validate(); err != nil {
		t.Fatal(err)
	}
	registry := NewRegistry()
	if err := registry.Register(&Library{Identity: libraryBID, Name: "LibraryB"}); err != nil {
		t.Fatal(err)
	}
	if _, err := library.ResolveTypeReferenceWithProvider(context.Background(), registry, "ExternalValue"); err == nil || !strings.Contains(err.Error(), "target") {
		t.Fatalf("resolution error = %v, want missing external target", err)
	}
}

func TestResolveTypeReferenceDetectsCrossLibraryAliasCycles(t *testing.T) {
	libraryAID := Identity{GUID: "{CYCLE-A}", Version: "1.0", LCID: "0"}
	libraryBID := Identity{GUID: "{CYCLE-B}", Version: "1.0", LCID: "0"}
	libraryA := &Library{
		Identity: libraryAID, Name: "CycleA", References: []Identity{libraryBID},
		Types: []Type{{Name: "AliasA", Kind: KindAlias, BaseType: "AliasB", BaseTypeLibrary: &libraryBID}},
	}
	libraryB := &Library{
		Identity: libraryBID, Name: "CycleB", References: []Identity{libraryAID},
		Types: []Type{{Name: "AliasB", Kind: KindAlias, BaseType: "AliasA", BaseTypeLibrary: &libraryAID}},
	}
	registry := NewRegistry()
	if err := registry.Register(libraryB); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(libraryA); err != nil {
		t.Fatal(err)
	}
	if _, err := libraryA.ResolveTypeReferenceWithProvider(context.Background(), registry, "AliasA"); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("resolution error = %v, want cross-library cycle", err)
	}
}

func TestLibraryCloneCopiesAliasLibraryIdentity(t *testing.T) {
	reference := Identity{GUID: "{LIB-B}", Version: "1.0", LCID: "0"}
	library := &Library{
		Identity: Identity{GUID: "{LIB-A}", Version: "1.0", LCID: "0"}, Name: "LibraryA",
		References: []Identity{reference},
		Types: []Type{{Name: "Alias", Kind: KindAlias, BaseType: "IExternal", BaseTypeLibrary: &reference}},
	}
	clone := library.Clone()
	if clone.Types[0].BaseTypeLibrary == library.Types[0].BaseTypeLibrary {
		t.Fatal("clone shares BaseTypeLibrary pointer")
	}
	clone.Types[0].BaseTypeLibrary.GUID = "{MUTATED}"
	if library.Types[0].BaseTypeLibrary.GUID != "{LIB-B}" {
		t.Fatal("mutating clone changed original alias reference")
	}
	clone.References[0].GUID = "{MUTATED}"
	if library.References[0].GUID != "{LIB-B}" {
		t.Fatal("mutating clone changed original library references")
	}
}


func TestValidateWithProviderResolvesCrossLibraryPropertyLetTypes(t *testing.T) {
	libraryBID := Identity{GUID: "{VALIDATE-B}", Version: "1.0", LCID: "0"}
	libraryB := &Library{
		Identity: libraryBID, Name: "TypesB",
		Types: []Type{
			{Name: "IAlpha", Kind: KindInterface, GUID: "{I-ALPHA}"},
			{Name: "IBeta", Kind: KindInterface, GUID: "{I-BETA}"},
		},
	}
	registry := NewRegistry()
	if err := registry.Register(libraryB); err != nil {
		t.Fatal(err)
	}
	newLibrary := func(getAlias, putAlias string) *Library {
		return &Library{
			Identity: Identity{GUID: "{VALIDATE-A}", Version: "1.0", LCID: "0"},
			Name: "TypesA", References: []Identity{libraryBID},
			Types: []Type{
				{Name: "AlphaAlias", Kind: KindAlias, BaseType: "IAlpha", BaseTypeLibrary: &libraryBID},
				{Name: "BetaAlias", Kind: KindAlias, BaseType: "IBeta", BaseTypeLibrary: &libraryBID},
				{Name: "IWidget", Kind: KindDispatch, Members: []Member{
					{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyGet, ReturnType: getAlias},
					{Name: "Value", Kind: MemberProperty, InvokeKind: InvokePropertyPut, Parameters: []Parameter{{Name: "rhs", Type: putAlias}}},
				}},
			},
		}
	}
	if err := newLibrary("AlphaAlias", "AlphaAlias").ValidateWithProvider(context.Background(), registry); err != nil {
		t.Fatalf("matching cross-library Property Get/Let types rejected: %v", err)
	}
	if err := newLibrary("AlphaAlias", "BetaAlias").ValidateWithProvider(context.Background(), registry); err == nil || !strings.Contains(err.Error(), "differs") {
		t.Fatalf("mismatched cross-library Property Get/Let types error = %v", err)
	}
}

func TestValidateWithProviderChecksPropertySetObjectType(t *testing.T) {
	libraryBID := Identity{GUID: "{SET-TYPES-B}", Version: "1.0", LCID: "0"}
	libraryB := &Library{
		Identity: libraryBID, Name: "SetTypesB",
		Types: []Type{
			{Name: "IChild", Kind: KindInterface, GUID: "{I-CHILD}"},
			{Name: "TRecord", Kind: KindRecord, GUID: "{T-RECORD}"},
		},
	}
	registry := NewRegistry()
	if err := registry.Register(libraryB); err != nil {
		t.Fatal(err)
	}
	newLibrary := func(valueType string) *Library {
		return &Library{
			Identity: Identity{GUID: "{SET-TYPES-A}", Version: "1.0", LCID: "0"},
			Name: "SetTypesA", References: []Identity{libraryBID},
			Types: []Type{
				{Name: "ChildAlias", Kind: KindAlias, BaseType: valueType, BaseTypeLibrary: &libraryBID},
				{Name: "IParent", Kind: KindDispatch, Members: []Member{{
					Name: "Child", Kind: MemberProperty, InvokeKind: InvokePropertyPutRef,
					Parameters: []Parameter{{Name: "rhs", Type: "ChildAlias"}},
				}}},
			},
		}
	}
	if err := newLibrary("IChild").ValidateWithProvider(context.Background(), registry); err != nil {
		t.Fatalf("interface Property Set type rejected: %v", err)
	}
	if err := newLibrary("TRecord").ValidateWithProvider(context.Background(), registry); err == nil || !strings.Contains(err.Error(), "non-object type") {
		t.Fatalf("record Property Set type error = %v", err)
	}
}

func TestValidateWithProviderHonorsCanceledContext(t *testing.T) {
	library := sampleLibrary()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := library.ValidateWithProvider(ctx, NewRegistry()); err == nil {
		t.Fatal("expected canceled-context error")
	}
}


func TestValidateWithProviderResolvesQualifiedMethodTypes(t *testing.T) {
	externalID := Identity{GUID: "{METHOD-TYPES-B}", Version: "1.0", LCID: "0"}
	external := &Library{
		Identity: externalID, Name: "MethodTypes",
		Types: []Type{
			{Name: "IRequest", Kind: KindInterface, GUID: "{I-REQUEST}"},
			{Name: "IResponse", Kind: KindDispatch, GUID: "{I-RESPONSE}"},
		},
	}
	registry := NewRegistry()
	if err := registry.Register(external); err != nil {
		t.Fatal(err)
	}
	library := &Library{
		Identity: Identity{GUID: "{METHOD-TYPES-A}", Version: "1.0", LCID: "0"},
		Name: "MethodHost", References: []Identity{externalID},
		Types: []Type{{Name: "IHost", Kind: KindDispatch, Members: []Member{{
			Name: "Execute", Kind: MemberMethod, ReturnType: "IResponse",
			ReturnTypeLibrary: &externalID,
			Parameters: []Parameter{{Name: "request", Type: "IRequest", TypeLibrary: &externalID}},
		}}}},
	}
	if err := library.ValidateWithProvider(context.Background(), registry); err != nil {
		t.Fatalf("qualified method signature rejected: %v", err)
	}
	library.Types[0].Members[0].ReturnType = "MissingResponse"
	if err := library.ValidateWithProvider(context.Background(), registry); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("missing return type error = %v", err)
	}
	library.Types[0].Members[0].ReturnType = "IResponse"
	library.Types[0].Members[0].Parameters[0].TypeLibrary = nil
	if err := library.ValidateWithProvider(context.Background(), registry); err != nil {
		t.Fatalf("unqualified intrinsic/local parameter should remain valid: %v", err)
	}
}

func TestValidateRejectsUndeclaredMemberTypeLibraries(t *testing.T) {
	externalID := Identity{GUID: "{UNDECLARED-MEMBER}", Version: "1.0", LCID: "0"}
	library := &Library{
		Identity: Identity{GUID: "{MEMBER-HOST}", Version: "1.0", LCID: "0"},
		Name: "Host",
		Types: []Type{{Name: "IHost", Kind: KindDispatch, Members: []Member{{
			Name: "Call", Kind: MemberMethod, ReturnType: "IExternal",
			ReturnTypeLibrary: &externalID,
		}}}},
	}
	if err := library.Validate(); err == nil || !strings.Contains(err.Error(), "undeclared return type library") {
		t.Fatalf("validation error = %v, want undeclared member type library", err)
	}
}

func TestLibraryCloneCopiesMemberTypeLibraryIdentities(t *testing.T) {
	externalID := Identity{GUID: "{CLONE-MEMBER}", Version: "1.0", LCID: "0"}
	library := &Library{
		Identity: Identity{GUID: "{CLONE-HOST}", Version: "1.0", LCID: "0"}, Name: "Host",
		References: []Identity{externalID},
		Types: []Type{{Name: "IHost", Kind: KindDispatch, Members: []Member{{
			Name: "Call", Kind: MemberMethod, ReturnType: "IResult",
			ReturnTypeLibrary: &externalID,
			Parameters: []Parameter{{Name: "input", Type: "IInput", TypeLibrary: &externalID}},
		}}}},
	}
	clone := library.Clone()
	member := &clone.Types[0].Members[0]
	member.ReturnTypeLibrary.GUID = "{CHANGED-RETURN}"
	member.Parameters[0].TypeLibrary.GUID = "{CHANGED-PARAM}"
	if library.Types[0].Members[0].ReturnTypeLibrary.GUID != "{CLONE-MEMBER}" ||
		library.Types[0].Members[0].Parameters[0].TypeLibrary.GUID != "{CLONE-MEMBER}" {
		t.Fatal("mutating cloned member references changed original library")
	}
}


func TestValidateWithProviderResolvesCoClassInterfaceReferences(t *testing.T) {
	externalID := Identity{GUID: "{COCLASS-INTERFACES}", Version: "1.0", LCID: "0"}
	external := &Library{
		Identity: externalID, Name: "Interfaces",
		Types: []Type{
			{Name: "IWidget", Kind: KindInterface, GUID: "{I-WIDGET}"},
			{Name: "IWidgetEvents", Kind: KindDispatch, GUID: "{I-WIDGET-EVENTS}"},
			{Name: "WidgetRecord", Kind: KindRecord, GUID: "{WIDGET-RECORD}"},
		},
	}
	registry := NewRegistry()
	if err := registry.Register(external); err != nil {
		t.Fatal(err)
	}
	library := &Library{
		Identity: Identity{GUID: "{COCLASS-HOST}", Version: "1.0", LCID: "0"},
		Name: "WidgetHost", References: []Identity{externalID},
		Types: []Type{{
			Name: "Widget", Kind: KindCoClass,
			DefaultInterface: "IWidget",
			DefaultInterfaceRef: &TypeReference{Name: "IWidget", Library: &externalID},
			SourceInterfaceRefs: []TypeReference{{Name: "IWidgetEvents", Library: &externalID}},
		}},
	}
	if err := library.ValidateWithProvider(context.Background(), registry); err != nil {
		t.Fatalf("valid CoClass interface references rejected: %v", err)
	}
	library.Types[0].DefaultInterfaceRef.Name = "WidgetRecord"
	library.Types[0].DefaultInterface = "WidgetRecord"
	if err := library.ValidateWithProvider(context.Background(), registry); err == nil || !strings.Contains(err.Error(), "want interface or dispatch") {
		t.Fatalf("record default interface error = %v", err)
	}
}

func TestValidateWithProviderRejectsMissingCoClassSourceInterface(t *testing.T) {
	externalID := Identity{GUID: "{COCLASS-SOURCE-MISSING}", Version: "1.0", LCID: "0"}
	external := &Library{
		Identity: externalID, Name: "Interfaces",
		Types: []Type{{Name: "IWidget", Kind: KindInterface}},
	}
	registry := NewRegistry()
	if err := registry.Register(external); err != nil {
		t.Fatal(err)
	}
	library := &Library{
		Identity: Identity{GUID: "{COCLASS-SOURCE-HOST}", Version: "1.0", LCID: "0"},
		Name: "Host", References: []Identity{externalID},
		Types: []Type{{Name: "Widget", Kind: KindCoClass, SourceInterfaceRefs: []TypeReference{{Name: "INotThere", Library: &externalID}}}},
	}
	if err := library.ValidateWithProvider(context.Background(), registry); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("missing source interface error = %v", err)
	}
}

func TestLibraryCloneCopiesCoClassInterfaceReferences(t *testing.T) {
	externalID := Identity{GUID: "{COCLASS-CLONE}", Version: "1.0", LCID: "0"}
	library := &Library{
		Identity: Identity{GUID: "{COCLASS-CLONE-HOST}", Version: "1.0", LCID: "0"},
		Name: "Host", References: []Identity{externalID},
		Types: []Type{{Name: "Widget", Kind: KindCoClass,
			DefaultInterfaceRef: &TypeReference{Name: "IWidget", Library: &externalID},
			SourceInterfaceRefs: []TypeReference{{Name: "IWidgetEvents", Library: &externalID}},
		}},
	}
	clone := library.Clone()
	clone.Types[0].DefaultInterfaceRef.Library.GUID = "{CHANGED-DEFAULT}"
	clone.Types[0].SourceInterfaceRefs[0].Library.GUID = "{CHANGED-SOURCE}"
	if library.Types[0].DefaultInterfaceRef.Library.GUID != "{COCLASS-CLONE}" ||
		library.Types[0].SourceInterfaceRefs[0].Library.GUID != "{COCLASS-CLONE}" {
		t.Fatal("mutating cloned CoClass references changed original library")
	}
}


func TestValidateWithProviderResolvesPropertyIndexAliases(t *testing.T) {
	externalID := Identity{GUID: "{PROPERTY-INDEX-LIB}", Version: "1.0", LCID: "0"}
	external := &Library{
		Identity: externalID, Name: "PropertyIndexTypes",
		Types: []Type{
			{Name: "IRow", Kind: KindInterface, GUID: "{I-ROW}"},
			{Name: "IColumn", Kind: KindInterface, GUID: "{I-COLUMN}"},
		},
	}
	registry := NewRegistry()
	if err := registry.Register(external); err != nil {
		t.Fatal(err)
	}
	newLibrary := func(putIndexType string) *Library {
		return &Library{
			Identity: Identity{GUID: "{PROPERTY-INDEX-HOST}", Version: "1.0", LCID: "0"},
			Name: "PropertyIndexHost", References: []Identity{externalID},
			Types: []Type{
				{Name: "RowAlias", Kind: KindAlias, BaseType: "IRow", BaseTypeLibrary: &externalID},
				{Name: "ColumnAlias", Kind: KindAlias, BaseType: "IColumn", BaseTypeLibrary: &externalID},
				{Name: "IGrid", Kind: KindDispatch, Members: []Member{
					{
						Name: "Cell", Kind: MemberProperty, InvokeKind: InvokePropertyGet,
						ReturnType: "Long",
						Parameters: []Parameter{{Name: "row", Type: "RowAlias", Direction: DirectionIn}},
					},
					{
						Name: "Cell", Kind: MemberProperty, InvokeKind: InvokePropertyPut,
						Parameters: []Parameter{
							{Name: "row", Type: putIndexType, Direction: DirectionIn},
							{Name: "value", Type: "Long", Direction: DirectionIn},
						},
					},
				}},
			},
		}
	}
	if err := newLibrary("RowAlias").ValidateWithProvider(context.Background(), registry); err != nil {
		t.Fatalf("same resolved index alias rejected: %v", err)
	}
	if err := newLibrary("ColumnAlias").ValidateWithProvider(context.Background(), registry); err == nil ||
		!strings.Contains(err.Error(), "incompatible resolved index parameter") {
		t.Fatalf("different resolved index aliases error = %v", err)
	}
}


func TestLibraryCloneDeepCopiesAutomationValuePayloads(t *testing.T) {
	nested := AutomationValue{
		Kind: VariantVariant,
		Inner: &AutomationValue{
			Kind: VariantArray, ElementKind: VariantVariant,
			Bounds: []ArrayBound{{LowerBound: -1, Length: 1}},
			Elements: []AutomationValue{{
				Kind: VariantVariant,
				Inner: &AutomationValue{Kind: VariantBSTR, Text: "original"},
			}},
		},
	}
	library := &Library{
		Identity: Identity{GUID: "{CLONE-AUTOMATION}", Version: "1", LCID: "0"},
		Name: "CloneAutomation",
		Constants: []Member{{Name: "Global", Kind: MemberConstant, Value: nested}},
		Variables: []Variable{{Name: "GlobalValue", Type: "Variant", Value: nested}},
		Types: []Type{{
			Name: "IClone", Kind: KindInterface,
			Members: []Member{{
				Name: "Echo", Kind: MemberMethod,
				Value: nested,
				Parameters: []Parameter{{Name: "value", Type: "Variant", Default: nested}},
			}},
		}},
	}
	clone := library.Clone()
	clone.Constants[0].Value.(AutomationValue).Inner.Elements[0].Inner.Text = "changed-global"
	clone.Variables[0].Value.(AutomationValue).Inner.Bounds[0].LowerBound = 99
	clone.Types[0].Members[0].Value.(AutomationValue).Inner.Elements[0].Inner.Text = "changed-member"
	clone.Types[0].Members[0].Parameters[0].Default.(AutomationValue).Inner.Elements[0].Inner.Text = "changed-default"

	if got := library.Constants[0].Value.(AutomationValue).Inner.Elements[0].Inner.Text; got != "original" {
		t.Fatalf("global constant payload mutated through clone: %q", got)
	}
	if got := library.Variables[0].Value.(AutomationValue).Inner.Bounds[0].LowerBound; got != -1 {
		t.Fatalf("variable bounds mutated through clone: %d", got)
	}
	if got := library.Types[0].Members[0].Value.(AutomationValue).Inner.Elements[0].Inner.Text; got != "original" {
		t.Fatalf("member payload mutated through clone: %q", got)
	}
	if got := library.Types[0].Members[0].Parameters[0].Default.(AutomationValue).Inner.Elements[0].Inner.Text; got != "original" {
		t.Fatalf("parameter default mutated through clone: %q", got)
	}
}


func TestIdentityKeyNormalizesGUIDBracesAndCase(t *testing.T) {
	withBraces := Identity{GUID: " {A1B2-C3D4} ", Version: "1.0", LCID: "0"}
	withoutBraces := Identity{GUID: "a1b2-c3d4", Version: "1.0", LCID: "0"}
	if withBraces.Key() != withoutBraces.Key() {
		t.Fatalf("equivalent GUID keys differ: %q != %q", withBraces.Key(), withoutBraces.Key())
	}
	if withBraces.Key() == (Identity{GUID: "{A1B2-C3D4}", Version: "2.0", LCID: "0"}).Key() {
		t.Fatal("different type library versions must remain distinct")
	}
	if withBraces.Key() == (Identity{GUID: "{A1B2-C3D4}", Version: "1.0", LCID: "1033"}).Key() {
		t.Fatal("different LCIDs must remain distinct")
	}
}

func TestRegistryLoadsIdentityWithoutGUIDBraces(t *testing.T) {
	registry := NewRegistry()
	library := sampleLibrary()
	if err := registry.Register(library); err != nil {
		t.Fatal(err)
	}
	got, err := registry.LoadTypeLibrary(context.Background(), Identity{
		GUID: "lib-guid", Version: "1.0", LCID: "0",
	})
	if err != nil {
		t.Fatalf("load with unbraced GUID: %v", err)
	}
	if got.Name != library.Name {
		t.Fatalf("loaded library = %q, want %q", got.Name, library.Name)
	}
}


func TestTypeIdentityKeyNormalizesGUIDBracesAndCase(t *testing.T) {
	library := Identity{GUID: "{TYPE-IDENTITY-LIB}", Version: "1.0", LCID: "0"}
	braced := TypeIdentity{Library: library, GUID: " {A1B2-C3D4} "}
	plain := TypeIdentity{Library: library, GUID: "a1b2-c3d4"}
	if braced.Key() != plain.Key() {
		t.Fatalf("equivalent type GUID keys differ: %q != %q", braced.Key(), plain.Key())
	}
	if braced.Key() == (TypeIdentity{Library: library, GUID: "{A1B2-C3D5}"}).Key() {
		t.Fatal("different type GUIDs must remain distinct")
	}
}

func TestTypeIdentityFallbackRemainsLibraryQualified(t *testing.T) {
	first := TypeIdentity{
		Library: Identity{GUID: "{TYPE-LIB-A}", Version: "1.0", LCID: "0"},
		Name: "IWidget", Kind: KindInterface,
	}
	second := TypeIdentity{
		Library: Identity{GUID: "{TYPE-LIB-B}", Version: "1.0", LCID: "0"},
		Name: "IWidget", Kind: KindInterface,
	}
	if first.Key() == second.Key() {
		t.Fatal("same-named types from different libraries must remain distinct")
	}
}


func TestResolveEnumValueFollowsLocalAliasesAndUsesCaseInsensitiveNames(t *testing.T) {
	library := sampleLibrary()
	library.Types = append(library.Types,
		Type{Name: "Color", Kind: KindEnum, Members: []Member{
			{Name: "Red", Kind: MemberConstant, Value: int64(1)},
			{Name: "Blue", Kind: MemberConstant, Value: int64(2)},
		}},
		Type{Name: "PaletteColor", Kind: KindAlias, BaseType: "Color"},
	)
	value, err := library.ResolveEnumValue("palettecolor", "BLUE")
	if err != nil {
		t.Fatalf("resolve enum alias member: %v", err)
	}
	if value != int64(2) {
		t.Fatalf("enum value = %#v, want int64(2)", value)
	}
}

func TestResolveEnumValueRejectsInvalidTargetsAndMembers(t *testing.T) {
	library := sampleLibrary()
	library.Types = append(library.Types,
		Type{Name: "Color", Kind: KindEnum, Members: []Member{
			{Name: "MissingValue", Kind: MemberConstant},
		}},
	)
	for _, test := range []struct {
		name, enumName, memberName string
	}{
		{name: "non enum", enumName: "IWidget", memberName: "Open"},
		{name: "missing member", enumName: "Color", memberName: "Green"},
		{name: "missing value", enumName: "Color", memberName: "MissingValue"},
		{name: "missing type", enumName: "UnknownEnum", memberName: "Green"},
		{name: "empty member", enumName: "Color", memberName: " "},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := library.ResolveEnumValue(test.enumName, test.memberName); err == nil {
				t.Fatal("expected enum resolution error")
			}
		})
	}
}

func TestLibraryValidateAllowsDefaultSourceAlongsideDefaultImplementedInterface(t *testing.T) {
	library := &Library{
		Identity: Identity{GUID: "{DEFAULT-AND-SOURCE-DEFAULT}", Version: "1.0", LCID: "0"},
		Name: "DefaultAndSourceDefault",
		Types: []Type{
			{Name: "IPrimary", Kind: KindInterface},
			{Name: "IEvents", Kind: KindDispatch},
			{
				Name: "AutomationObject",
				Kind: KindCoClass,
				ImplementedInterfaces: []ImplementedInterface{
					{Reference: TypeReference{Name: "IPrimary"}, Default: true},
					{Reference: TypeReference{Name: "IEvents"}, Default: true, Source: true},
				},
			},
		},
	}

	if err := library.Validate(); err != nil {
		t.Fatalf("validate CoClass with independent default and default source interfaces: %v", err)
	}
}

func TestLibraryValidateRejectsQualifiedDefaultInterfaceIdentityMismatch(t *testing.T) {
	external := Identity{GUID: "{EXTERNAL-DEFAULT-LIB}", Version: "1.0", LCID: "0"}
	library := &Library{
		Identity: Identity{GUID: "{LOCAL-DEFAULT-LIB}", Version: "1.0", LCID: "0"},
		Name: "LocalDefaultLibrary",
		References: []Identity{external},
		Types: []Type{
			{Name: "IShared", Kind: KindInterface},
			{
				Name: "AutomationObject",
				Kind: KindCoClass,
				ImplementedInterfaces: []ImplementedInterface{{
					Reference: TypeReference{Name: "IShared"},
					Default: true,
				}},
				DefaultInterfaceRef: &TypeReference{Name: "IShared", Library: &external},
			},
		},
	}

	if err := library.Validate(); err == nil || !strings.Contains(err.Error(), "conflicts with default interface reference") {
		t.Fatalf("validation error = %v, want qualified default identity conflict", err)
	}
}


func TestProviderResolvesQualifiedSelfReferencesWithoutExternalDeclaration(t *testing.T) {
	identity := Identity{GUID: "{SELF-REFERENCE}", Version: "1.0", LCID: "0"}
	library := &Library{
		Identity: identity,
		Name: "SelfReference",
		Types: []Type{
			{Name: "IBase", Kind: KindDispatch, Members: []Member{
				{Name: "BaseChanged", Kind: MemberMethod, InvokeKind: InvokeMethod},
			}},
			{Name: "IWidget", Kind: KindDispatch, ImplementedInterfaces: []ImplementedInterface{
				{Reference: TypeReference{Name: "IBase", Library: &identity}},
			}, Members: []Member{
				{Name: "Changed", Kind: MemberMethod, InvokeKind: InvokeMethod},
			}},
			{Name: "WidgetClass", Kind: KindCoClass, ImplementedInterfaces: []ImplementedInterface{
				{Reference: TypeReference{Name: "IWidget", Library: &identity}, Source: true, Default: true},
			}},
		},
	}

	members, err := library.ResolveInterfaceMembersWithProvider(context.Background(), nil,
		TypeReference{Name: "IWidget", Library: &identity})
	if err != nil {
		t.Fatalf("resolve qualified local interface members: %v", err)
	}
	if len(members) != 2 || members[0].Member.Name != "Changed" || members[1].Member.Name != "BaseChanged" {
		t.Fatalf("qualified local interface members = %+v", members)
	}

	interfaces, err := library.ResolveCoClassInterfacesWithProvider(context.Background(), nil, "WidgetClass")
	if err != nil {
		t.Fatalf("resolve CoClass with qualified local interface: %v", err)
	}
	if len(interfaces.Sources) != 1 || interfaces.Sources[0].Name != "IWidget" ||
		len(interfaces.DefaultSources) != 1 || interfaces.DefaultSources[0].Name != "IWidget" {
		t.Fatalf("resolved CoClass source interfaces = %+v", interfaces)
	}
}
