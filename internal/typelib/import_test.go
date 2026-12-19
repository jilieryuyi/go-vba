package typelib

// ---- Consolidated from internal/typelib/import_test.go ----
import (
	"context"
	"strings"
	"testing"
)

func TestImportLibraryMapsFunctionAndImplementedTypeMetadata(t *testing.T) {
	descriptor := LibraryDescriptor{
		Identity: Identity{GUID: "{IMPORT-LIB}", Version: "1", LCID: "0"},
		Name: "Imported",
		Constants: []FunctionDescriptor{{
			Name: "vbAnswer", Kind: MemberConstant, Value: int64(42),
		}},
		Types: []TypeDescriptor{
			{
				Name: "IWidget", Kind: KindInterface, GUID: "{I-WIDGET}",
				Members: []FunctionDescriptor{{
					Name: "Open", Kind: MemberMethod, InvokeKind: InvokeMethod,
					DISPID: 7, HasDISPID: true, ReturnType: "Long",
					HelpString: "Open a widget",
					Parameters: []ParameterDescriptor{{
						Name: "path", Type: "String", Direction: DirectionIn,
						Optional: true, HasDefault: true, Default: "",
					}},
				}},
			},
			{
				Name: "Widget", Kind: KindCoClass,
				ImplementedTypes: []ImplementedTypeDescriptor{
					{Reference: TypeReference{Name: "IWidget"}, Flags: ImplTypeFlagDefault | ImplTypeFlagDefaultVTable},
					{Reference: TypeReference{Name: "IEvents"}, Flags: ImplTypeFlagSource | ImplTypeFlagRestricted},
				},
			},
			{Name: "IEvents", Kind: KindDispatch},
		},
	}
	library, err := ImportLibrary(descriptor)
	if err != nil {
		t.Fatalf("ImportLibrary: %v", err)
	}
	widget, ok := library.FindType("Widget")
	if !ok {
		t.Fatal("CoClass not imported")
	}
	if widget.DefaultInterface != "IWidget" || widget.DefaultInterfaceRef == nil {
		t.Fatalf("default interface = %#v / %#v", widget.DefaultInterface, widget.DefaultInterfaceRef)
	}
	if len(widget.ImplementedInterfaces) != 2 {
		t.Fatalf("implemented interfaces = %d, want 2", len(widget.ImplementedInterfaces))
	}
	if !widget.ImplementedInterfaces[0].Default || !widget.ImplementedInterfaces[0].DefaultVTable {
		t.Fatalf("default implementation flags lost: %#v", widget.ImplementedInterfaces[0])
	}
	if !widget.ImplementedInterfaces[1].Source || !widget.ImplementedInterfaces[1].Restricted {
		t.Fatalf("source/restricted flags lost: %#v", widget.ImplementedInterfaces[1])
	}
	if len(widget.SourceInterfaceRefs) != 1 || widget.SourceInterfaceRefs[0].Name != "IEvents" {
		t.Fatalf("source interface refs = %#v", widget.SourceInterfaceRefs)
	}
	if err := library.ValidateWithProvider(context.Background(), NewRegistry()); err != nil {
		t.Fatalf("validate imported library: %v", err)
	}
	if len(library.Constants) != 1 || library.Constants[0].Name != "vbAnswer" || library.Constants[0].Value != int64(42) {
		t.Fatalf("imported constants = %#v", library.Constants)
	}
	iface, _ := library.FindType("IWidget")
	member, ok := iface.FindMember("Open")
	if !ok || member.DISPID != 7 || member.ReturnType != "Long" || len(member.Parameters) != 1 {
		t.Fatalf("imported method = %#v, %v", member, ok)
	}
	if !member.Parameters[0].Optional || !member.Parameters[0].HasDefault || member.Parameters[0].Direction != DirectionIn {
		t.Fatalf("parameter flags lost: %#v", member.Parameters[0])
	}
}

func TestImportLibraryClonesExternalImplementationIdentity(t *testing.T) {
	external := Identity{GUID: "{EXTERNAL}", Version: "2", LCID: "0"}
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{LOCAL}", Version: "1", LCID: "0"},
		Name: "Local",
		References: []Identity{external},
		Types: []TypeDescriptor{{
			Name: "Widget", Kind: KindCoClass,
			ImplementedTypes: []ImplementedTypeDescriptor{{
				Reference: TypeReference{Name: "IExternal", Library: &external},
				Flags: ImplTypeFlagDefault,
			}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	external.GUID = "{MUTATED}"
	if got := library.Types[0].ImplementedInterfaces[0].Reference.Library.GUID; got != "{EXTERNAL}" {
		t.Fatalf("import retained caller-owned identity pointer: %q", got)
	}
	clone := library.Clone()
	clone.Types[0].ImplementedInterfaces[0].Reference.Library.GUID = "{CHANGED}"
	if got := library.Types[0].ImplementedInterfaces[0].Reference.Library.GUID; got != "{EXTERNAL}" {
		t.Fatalf("Library.Clone shares implemented-interface identity pointer: %q", got)
	}
}

func TestImportLibraryRejectsConflictingDefaultInterfaces(t *testing.T) {
	_, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{DUP}", Version: "1", LCID: "0"},
		Name: "Duplicate",
		Types: []TypeDescriptor{{
			Name: "Widget", Kind: KindCoClass,
			ImplementedTypes: []ImplementedTypeDescriptor{
				{Reference: TypeReference{Name: "IFirst"}, Flags: ImplTypeFlagDefault},
				{Reference: TypeReference{Name: "ISecond"}, Flags: ImplTypeFlagDefault},
			},
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "conflicting default interface descriptors") {
		t.Fatalf("error = %v, want multiple default interface error", err)
	}
}

func TestImportLibraryRejectsUndeclaredExternalImplementedInterface(t *testing.T) {
	external := Identity{GUID: "{NOT-DECLARED}", Version: "1", LCID: "0"}
	_, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{LOCAL}", Version: "1", LCID: "0"},
		Name: "Local",
		Types: []TypeDescriptor{{
			Name: "Widget", Kind: KindCoClass,
			ImplementedTypes: []ImplementedTypeDescriptor{{
				Reference: TypeReference{Name: "IExternal", Library: &external},
				Flags: ImplTypeFlagDefault,
			}},
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "undeclared type library") {
		t.Fatalf("error = %v, want undeclared external library error", err)
	}
}


func TestImportLibraryPreservesInterfaceInheritance(t *testing.T) {
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{INHERIT}", Version: "1", LCID: "0"},
		Name: "Inheritance",
		Types: []TypeDescriptor{
			{Name: "IBase", Kind: KindInterface},
			{
				Name: "IDerived", Kind: KindInterface,
				ImplementedTypes: []ImplementedTypeDescriptor{{
					Reference: TypeReference{Name: "IBase"},
					Flags: ImplTypeFlagRestricted,
				}},
			},
		},
	})
	if err != nil {
		t.Fatalf("ImportLibrary: %v", err)
	}
	derived, _ := library.FindType("IDerived")
	if len(derived.ImplementedInterfaces) != 1 ||
		derived.ImplementedInterfaces[0].Reference.Name != "IBase" ||
		!derived.ImplementedInterfaces[0].Restricted {
		t.Fatalf("interface inheritance descriptor = %#v", derived.ImplementedInterfaces)
	}
	if err := library.ValidateWithProvider(context.Background(), NewRegistry()); err != nil {
		t.Fatalf("validate interface inheritance: %v", err)
	}
}

func TestImportLibraryRejectsNonInterfaceImplementedTarget(t *testing.T) {
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{BAD-IMPL}", Version: "1", LCID: "0"},
		Name: "BadImplementation",
		Types: []TypeDescriptor{
			{Name: "TRecord", Kind: KindRecord},
			{
				Name: "Widget", Kind: KindCoClass,
				ImplementedTypes: []ImplementedTypeDescriptor{{
					Reference: TypeReference{Name: "TRecord"},
					Flags: ImplTypeFlagDefault,
				}},
			},
		},
	})
	if err != nil {
		t.Fatalf("structural import should retain target for provider-aware validation: %v", err)
	}
	if err := library.ValidateWithProvider(context.Background(), NewRegistry()); err == nil ||
		!strings.Contains(err.Error(), "want interface or dispatch") {
		t.Fatalf("validation error = %v, want non-interface target error", err)
	}
}


func TestImportLibraryRejectsUnknownImplTypeFlags(t *testing.T) {
	_, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{UNKNOWN-FLAG}", Version: "1", LCID: "0"},
		Name: "UnknownFlags",
		Types: []TypeDescriptor{{
			Name: "Widget", Kind: KindCoClass,
			ImplementedTypes: []ImplementedTypeDescriptor{{
				Reference: TypeReference{Name: "IWidget"},
				Flags: 0x10,
			}},
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "unknown IMPLTYPEFLAGS") {
		t.Fatalf("error = %v, want unknown implementation flags error", err)
	}
}


func TestImportLibraryMapsModuleAndTypeVariables(t *testing.T) {
	external := Identity{GUID: "{VARIABLE-REF}", Version: "1", LCID: "0"}
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{VARIABLES}", Version: "1", LCID: "0"},
		Name: "Variables",
		References: []Identity{external},
		Variables: []VariableDescriptor{
			{Name: "GlobalCount", Type: "Long", Kind: VariableStatic, Flags: 0x1},
			{Name: "GlobalName", Type: "String", Kind: VariableConstant, Value: "go", HasValue: true},
		},
		Types: []TypeDescriptor{{
			Name: "Widget", Kind: KindRecord,
			Variables: []VariableDescriptor{{
				Name: "Owner", Type: "IUser", TypeLibrary: &external,
				Kind: VariablePerInstance, Flags: 0x2,
			}},
		}},
	})
	if err != nil {
		t.Fatalf("ImportLibrary: %v", err)
	}
	if variable, ok := library.FindVariable("globalcount"); !ok || variable.Name != "GlobalCount" {
		t.Fatalf("module variable lookup = %#v, %v", variable, ok)
	}
	if len(library.Variables) != 2 || library.Variables[0].Name != "GlobalCount" ||
		library.Variables[0].Flags != 0x1 || !library.Variables[1].HasValue ||
		library.Variables[1].Value != "go" {
		t.Fatalf("module variables = %#v", library.Variables)
	}
	widget, _ := library.FindType("Widget")
	if variable, ok := widget.FindVariable("owner"); !ok || variable.Name != "Owner" {
		t.Fatalf("type variable lookup = %#v, %v", variable, ok)
	}
	if len(widget.Variables) != 1 || widget.Variables[0].TypeLibrary == nil ||
		widget.Variables[0].TypeLibrary.Key() != external.Key() {
		t.Fatalf("type variables = %#v", widget.Variables)
	}
	external.GUID = "{MUTATED}"
	if got := widget.Variables[0].TypeLibrary.GUID; got != "{VARIABLE-REF}" {
		t.Fatalf("import retained caller-owned type identity: %q", got)
	}
	clone := library.Clone()
	clone.Variables[0].Name = "Changed"
	clone.Types[0].Variables[0].TypeLibrary.GUID = "{CLONE-ONLY}"
	if library.Variables[0].Name != "GlobalCount" ||
		library.Types[0].Variables[0].TypeLibrary.GUID != "{VARIABLE-REF}" {
		t.Fatal("Library.Clone shares VARDESC variable data")
	}
}

func TestImportLibraryRejectsInvalidVariableDescriptors(t *testing.T) {
	_, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{BAD-VARIABLE}", Version: "1", LCID: "0"},
		Name: "BadVariable",
		Variables: []VariableDescriptor{{
			Name: "Broken", Type: "Long", Kind: "unknown",
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "invalid VARKIND") {
		t.Fatalf("error = %v, want invalid VARKIND", err)
	}
}


func TestValidateWithProviderResolvesExternalVariableTypes(t *testing.T) {
	external := sampleLibrary()
	external.Identity = Identity{GUID: "{VARIABLE-TARGET}", Version: "1", LCID: "0"}
	external.Types = []Type{{Name: "IUser", Kind: KindInterface}}
	registry := NewRegistry()
	if err := registry.Register(external); err != nil {
		t.Fatal(err)
	}
	identity := external.Identity
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{VARIABLE-OWNER}", Version: "1", LCID: "0"},
		Name: "VariableOwner",
		References: []Identity{identity},
		Variables: []VariableDescriptor{{
			Name: "CurrentUser", Type: "IUser", TypeLibrary: &identity,
			Kind: VariableStatic, Flags: VarFlagReadOnly,
		}},
	})
	if err != nil {
		t.Fatalf("ImportLibrary: %v", err)
	}
	if err := library.ValidateWithProvider(context.Background(), registry); err != nil {
		t.Fatalf("ValidateWithProvider: %v", err)
	}
	library.Variables[0].Type = "IMissing"
	if err := library.ValidateWithProvider(context.Background(), registry); err == nil ||
		!strings.Contains(err.Error(), "IMissing") {
		t.Fatalf("error = %v, want missing external variable type", err)
	}
}


func TestImportLibraryPreservesQualifiedAliasTarget(t *testing.T) {
	external := sampleLibrary()
	external.Identity = Identity{GUID: "{ALIAS-TARGET}", Version: "2", LCID: "0"}
	external.Types = []Type{{Name: "Color", Kind: KindEnum}}
	registry := NewRegistry()
	if err := registry.Register(external); err != nil {
		t.Fatal(err)
	}
	identity := external.Identity
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{ALIAS-OWNER}", Version: "1", LCID: "0"},
		Name: "AliasOwner",
		References: []Identity{identity},
		Types: []TypeDescriptor{{
			Name: "PaletteColor", Kind: KindAlias, BaseType: "Color",
			BaseTypeLibrary: &identity,
		}},
	})
	if err != nil {
		t.Fatalf("ImportLibrary: %v", err)
	}
	alias, ok := library.FindType("PaletteColor")
	if !ok || alias.BaseType != "Color" || alias.BaseTypeLibrary == nil ||
		alias.BaseTypeLibrary.Key() != identity.Key() {
		t.Fatalf("alias target metadata = %#v", alias)
	}
	if err := library.ValidateWithProvider(context.Background(), registry); err != nil {
		t.Fatalf("ValidateWithProvider: %v", err)
	}
	clone := library.Clone()
	clone.Types[0].BaseTypeLibrary.GUID = "{CLONE-ONLY}"
	if library.Types[0].BaseTypeLibrary.GUID != "{ALIAS-TARGET}" {
		t.Fatal("Library.Clone shares alias target identity")
	}
}


func TestImportLibraryPreservesFuncDescCallingAndFlagMetadata(t *testing.T) {
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{FUNCDESC-META}", Version: "1", LCID: "0"},
		Name: "FunctionMetadata",
		Types: []TypeDescriptor{{
			Name: "IInvoker", Kind: KindInterface,
			Members: []FunctionDescriptor{{
				Name: "Invoke", Kind: MemberMethod, InvokeKind: InvokeMethod,
				CallingConvention: CallConventionStdCall,
				CallingConventionCode: 4, HasCallingConventionCode: true,
				FunctionFlags: FuncFlagHidden | FuncFlagRestricted | FuncFlagBindable,
				OptionalParameterCount: -1,
				VTableOffset: 24, HasVTableOffset: true,
				Parameters: []ParameterDescriptor{{Name: "value", Type: "Long", Direction: DirectionIn}},
			}},
		}},
	})
	if err != nil {
		t.Fatalf("ImportLibrary: %v", err)
	}
	invoker, _ := library.FindType("IInvoker")
	member, ok := invoker.FindMember("Invoke")
	if !ok {
		t.Fatal("Invoke member not imported")
	}
	if member.CallingConvention != CallConventionStdCall ||
		!member.HasCallingConventionCode || member.CallingConventionCode != 4 ||
		member.FunctionFlags != FuncFlagHidden|FuncFlagRestricted|FuncFlagBindable ||
		member.OptionalParameterCount != -1 ||
		!member.HasVTableOffset || member.VTableOffset != 24 {
		t.Fatalf("FUNCDESC metadata lost: %#v", member)
	}
	if !member.Hidden || !member.Restricted {
		t.Fatalf("FUNCFLAGS visibility not reflected: hidden=%v restricted=%v", member.Hidden, member.Restricted)
	}
	clone := library.Clone()
	clonedMember, _ := clone.Types[0].FindMember("Invoke")
	if clonedMember.CallingConvention != member.CallingConvention ||
		clonedMember.CallingConventionCode != member.CallingConventionCode ||
		clonedMember.HasCallingConventionCode != member.HasCallingConventionCode ||
		clonedMember.FunctionFlags != member.FunctionFlags ||
		clonedMember.VTableOffset != member.VTableOffset {
		t.Fatalf("clone lost FUNCDESC metadata: %#v", clonedMember)
	}
}


func TestValidateRejectsInvalidFuncDescOptionalParameterCount(t *testing.T) {
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{BAD-OPTIONAL-COUNT}", Version: "1", LCID: "0"},
		Name: "BadOptionalCount",
		Types: []TypeDescriptor{{
			Name: "IExample", Kind: KindInterface,
			Members: []FunctionDescriptor{{
				Name: "Run", Kind: MemberMethod, InvokeKind: InvokeMethod,
				Parameters: []ParameterDescriptor{{Name: "arg", Type: "Long", Direction: DirectionIn}},
			}},
		}},
	})
	if err != nil {
		t.Fatalf("ImportLibrary: %v", err)
	}
	library.Types[0].Members[0].OptionalParameterCount = 2
	if err := library.Validate(); err == nil || !strings.Contains(err.Error(), "invalid optional parameter count") {
		t.Fatalf("Validate error = %v, want invalid optional parameter count", err)
	}
}


func TestImportLibraryPreservesParamDescFlags(t *testing.T) {
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{PARAMDESC-FLAGS}", Version: "1", LCID: "0"},
		Name: "ParameterFlags",
		Types: []TypeDescriptor{{
			Name: "IParameterFlags", Kind: KindInterface,
			Members: []FunctionDescriptor{{
				Name: "Configure", Kind: MemberMethod, InvokeKind: InvokeMethod,
				Parameters: []ParameterDescriptor{
					{
						Name: "value", Type: "Long",
						ParamFlags: ParamFlagIn | ParamFlagOut | ParamFlagOptional | ParamFlagHasDefault,
						HasParamFlags: true, ByReference: true, Default: int32(42),
					},
					{
						Name: "locale", Type: "Long",
						ParamFlags: ParamFlagLCID | ParamFlagHasCustData | 0x8000,
						HasParamFlags: true,
					},
					{
						Name: "result", Type: "Long", ByReference: true,
						ParamFlags: ParamFlagOut | ParamFlagRetval,
						HasParamFlags: true,
					},
				},
			}},
		}},
	})
	if err != nil {
		t.Fatalf("ImportLibrary: %v", err)
	}
	typ, _ := library.FindType("IParameterFlags")
	member, ok := typ.FindMember("Configure")
	if !ok || len(member.Parameters) != 3 {
		t.Fatalf("Configure parameters not imported: %#v", member)
	}
	value := member.Parameters[0]
	if value.ParamFlags != ParamFlagIn|ParamFlagOut|ParamFlagOptional|ParamFlagHasDefault ||
		!value.HasParamFlags || value.Direction != DirectionInOut ||
		!value.Optional || !value.HasDefault || value.Default != int32(42) || !value.ByReference {
		t.Fatalf("input/output/default PARAMDESC flags not mapped: %#v", value)
	}
	locale := member.Parameters[1]
	if locale.ParamFlags != ParamFlagLCID|ParamFlagHasCustData|0x8000 ||
		!locale.HasParamFlags || !locale.IsLCID || locale.IsRetval {
		t.Fatalf("LCID/custom-data PARAMDESC flags not preserved: %#v", locale)
	}
	result := member.Parameters[2]
	if !result.IsRetval || result.Direction != DirectionOut || !result.ByReference {
		t.Fatalf("retval PARAMDESC flags not preserved: %#v", result)
	}
	clone := library.Clone()
	cloned, _ := clone.Types[0].FindMember("Configure")
	if cloned.Parameters[0].ParamFlags != value.ParamFlags ||
		!cloned.Parameters[0].HasParamFlags ||
		cloned.Parameters[1].ParamFlags != locale.ParamFlags ||
		cloned.Parameters[2].ParamFlags != result.ParamFlags {
		t.Fatalf("clone lost PARAMDESC flags: %#v", cloned.Parameters)
	}
}


func TestImportLibraryGroupsPropertyGetAndLetAccessors(t *testing.T) {
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{PROPERTY-ACCESSORS}", Version: "1", LCID: "0"},
		Name: "PropertyAccessors",
		Types: []TypeDescriptor{{
			Name: "IProperties", Kind: KindInterface,
			Members: []FunctionDescriptor{
				{
					Name: "Item", Kind: MemberProperty, InvokeKind: InvokePropertyGet,
					DISPID: 7, HasDISPID: true, ReturnType: "Long",
					Parameters: []ParameterDescriptor{{Name: "index", Type: "Long", Direction: DirectionIn}},
				},
				{
					Name: "Item", Kind: MemberProperty, InvokeKind: InvokePropertyPut,
					DISPID: 7, HasDISPID: true,
					Parameters: []ParameterDescriptor{
						{Name: "index", Type: "Long", Direction: DirectionIn},
						{Name: "value", Type: "Long", Direction: DirectionIn},
					},
				},
			},
		}},
	})
	if err != nil {
		t.Fatalf("ImportLibrary: %v", err)
	}
	typ, _ := library.FindType("IProperties")
	get, let, set := typ.FindPropertyAccessors("item")
	if get == nil || let == nil || set != nil {
		t.Fatalf("property accessor family = get:%v let:%v set:%v", get != nil, let != nil, set != nil)
	}
}

func TestImportLibraryRejectsInvalidPropertyAccessorFamilies(t *testing.T) {
	base := TypeDescriptor{
		Name: "IProperties", Kind: KindInterface,
		Members: []FunctionDescriptor{
			{
				Name: "Item", Kind: MemberProperty, InvokeKind: InvokePropertyGet,
				DISPID: 7, HasDISPID: true, ReturnType: "Long",
			},
			{
				Name: "Item", Kind: MemberProperty, InvokeKind: InvokePropertyPut,
				DISPID: 8, HasDISPID: true,
				Parameters: []ParameterDescriptor{{Name: "value", Type: "Long", Direction: DirectionIn}},
			},
		},
	}
	if _, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{PROPERTY-DISPID-MISMATCH}", Version: "1", LCID: "0"},
		Name: "PropertyDISPIDMismatch", Types: []TypeDescriptor{base},
	}); err == nil || !strings.Contains(err.Error(), "different DISPIDs") {
		t.Fatalf("DISPID mismatch error = %v", err)
	}

	duplicate := base
	duplicate.Members = append(append([]FunctionDescriptor(nil), base.Members...), base.Members[0])
	if _, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{PROPERTY-DUPLICATE-GET}", Version: "1", LCID: "0"},
		Name: "DuplicatePropertyGet", Types: []TypeDescriptor{duplicate},
	}); err == nil || !strings.Contains(err.Error(), "more than one Property Get") {
		t.Fatalf("duplicate Property Get error = %v", err)
	}
}


func TestImportLibraryRejectsPropertyValueTypeLibraryMismatch(t *testing.T) {
	leftLibrary := Identity{GUID: "{WIDGET-LIB-A}", Version: "1", LCID: "0"}
	rightLibrary := Identity{GUID: "{WIDGET-LIB-B}", Version: "1", LCID: "0"}
	_, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{PROPERTY-EXTERNAL-TYPE}", Version: "1", LCID: "0"},
		Name: "ExternalPropertyTypes",
		References: []Identity{leftLibrary, rightLibrary},
		Types: []TypeDescriptor{{
			Name: "IProperties", Kind: KindInterface,
			Members: []FunctionDescriptor{
				{
					Name: "Current", Kind: MemberProperty, InvokeKind: InvokePropertyGet,
					ReturnType: "Widget", ReturnTypeLibrary: &leftLibrary,
				},
				{
					Name: "Current", Kind: MemberProperty, InvokeKind: InvokePropertyPut,
					Parameters: []ParameterDescriptor{{
						Name: "value", Type: "Widget", TypeLibrary: &rightLibrary,
						Direction: DirectionIn,
					}},
				},
			},
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "Property Get return type") {
		t.Fatalf("external property value type mismatch error = %v", err)
	}
}


func TestImportLibraryRejectsPropertyIndexTypeLibraryMismatch(t *testing.T) {
	leftLibrary := Identity{GUID: "{INDEX-LIB-A}", Version: "1", LCID: "0"}
	rightLibrary := Identity{GUID: "{INDEX-LIB-B}", Version: "1", LCID: "0"}
	_, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{PROPERTY-INDEX-IDENTITY}", Version: "1", LCID: "0"},
		Name: "ExternalPropertyIndexTypes",
		References: []Identity{leftLibrary, rightLibrary},
		Types: []TypeDescriptor{{
			Name: "IProperties", Kind: KindInterface,
			Members: []FunctionDescriptor{
				{
					Name: "Item", Kind: MemberProperty, InvokeKind: InvokePropertyGet,
					ReturnType: "Long",
					Parameters: []ParameterDescriptor{{
						Name: "index", Type: "Widget", TypeLibrary: &leftLibrary,
						Direction: DirectionIn,
					}},
				},
				{
					Name: "Item", Kind: MemberProperty, InvokeKind: InvokePropertyPut,
					Parameters: []ParameterDescriptor{
						{Name: "index", Type: "Widget", TypeLibrary: &rightLibrary, Direction: DirectionIn},
						{Name: "value", Type: "Long", Direction: DirectionIn},
					},
				},
			},
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "incompatible index parameter contract") {
		t.Fatalf("external index type mismatch error = %v", err)
	}
}


func TestImportLibraryPreservesExplicitParameterSemanticsWithoutParamFlags(t *testing.T) {
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{PARAM-SEMANTICS}", Version: "1", LCID: "0"},
		Name: "ParameterSemantics",
		Types: []TypeDescriptor{{
			Name: "IParameters", Kind: KindInterface,
			Members: []FunctionDescriptor{{
				Name: "Execute", Kind: MemberMethod, InvokeKind: InvokeMethod,
				Parameters: []ParameterDescriptor{
					{
						Name: "values", Type: "Variant", Direction: DirectionIn,
						ByReference: true, IsParamArray: true,
					},
					{
						Name: "optionalValue", Type: "Variant", Direction: DirectionIn,
						Optional: true, HasDefault: true, Default: nil,
					},
					{
						Name: "flagsPresentButEmpty", Type: "Long", Direction: DirectionIn,
						HasParamFlags: true, ParamFlags: 0,
					},
				},
			}},
		}},
	})
	if err != nil {
		t.Fatalf("ImportLibrary: %v", err)
	}
	typ, _ := library.FindType("IParameters")
	member, ok := typ.FindMember("Execute")
	if !ok || len(member.Parameters) != 3 {
		t.Fatalf("Execute parameters = %#v", member)
	}
	values := member.Parameters[0]
	if !values.ByReference || !values.IsParamArray || values.HasParamFlags {
		t.Fatalf("explicit ParamArray/ByRef semantics lost: %#v", values)
	}
	optional := member.Parameters[1]
	if !optional.Optional || !optional.HasDefault || optional.Default != nil || optional.HasParamFlags {
		t.Fatalf("nil default presence or explicit optional metadata lost: %#v", optional)
	}
	empty := member.Parameters[2]
	if !empty.HasParamFlags || empty.ParamFlags != 0 {
		t.Fatalf("present zero PARAMFLAGS bitset lost: %#v", empty)
	}
	clone := library.Clone()
	cloned, _ := clone.Types[0].FindMember("Execute")
	for i := range member.Parameters {
		if cloned.Parameters[i] != member.Parameters[i] {
			t.Fatalf("clone changed parameter %d: got %#v want %#v", i, cloned.Parameters[i], member.Parameters[i])
		}
	}
}

func TestImportLibraryPreservesLibraryAndTypeVisibilityMetadata(t *testing.T) {
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{VISIBILITY-META}", Version: "3", LCID: "1033"},
		Name: "VisibilityMetadata", Major: 3, Minor: 7, LCID: "1033",
		Types: []TypeDescriptor{{
			Name: "IHidden", Kind: KindDispatch, GUID: "{I-HIDDEN}",
			Hidden: true, Restricted: true,
			Members: []FunctionDescriptor{{
				Name: "DefaultAction", Kind: MemberMethod, InvokeKind: InvokeMethod,
				DefaultMember: true, Hidden: true, Restricted: true,
				FunctionFlags: FuncFlagHidden | FuncFlagRestricted,
			}},
		}},
	})
	if err != nil {
		t.Fatalf("ImportLibrary: %v", err)
	}
	if library.Major != 3 || library.Minor != 7 || library.LCID != "1033" {
		t.Fatalf("library version/LCID metadata lost: %#v", library)
	}
	typ, _ := library.FindType("IHidden")
	if !typ.Hidden || !typ.Restricted || typ.GUID != "{I-HIDDEN}" {
		t.Fatalf("type visibility metadata lost: %#v", typ)
	}
	member, ok := typ.FindMember("DefaultAction")
	if !ok || !member.DefaultMember || !member.Hidden || !member.Restricted {
		t.Fatalf("member visibility/default metadata lost: %#v", member)
	}
	clone := library.Clone()
	clonedType, _ := clone.FindType("IHidden")
	clonedMember, _ := clonedType.FindMember("DefaultAction")
	if !clonedType.Hidden || !clonedType.Restricted ||
		!clonedMember.DefaultMember || !clonedMember.Hidden || !clonedMember.Restricted {
		t.Fatalf("clone lost visibility/default metadata: type=%#v member=%#v", clonedType, clonedMember)
	}
}


func TestImportLibraryNormalizesAndValidatesParameterFlags(t *testing.T) {
	library, err := ImportLibrary(LibraryDescriptor{
		Identity: Identity{GUID: "{PARAM-FLAGS}", Version: "1", LCID: "0"},
		Name: "ParameterFlags",
		Types: []TypeDescriptor{{
			Name: "IAutomation", Kind: KindInterface,
			Members: []FunctionDescriptor{{
				Name: "Transform", Kind: MemberMethod, InvokeKind: InvokeMethod,
				Parameters: []ParameterDescriptor{
					{
						Name: "value", Type: "Variant", ByReference: true,
						ParamFlags: ParamFlagIn | ParamFlagOut, HasParamFlags: true,
					},
					{
						Name: "caption", Type: "String", ByReference: true,
						ParamFlags: ParamFlagIn | ParamFlagOptional | ParamFlagHasDefault,
						HasParamFlags: true, Default: "untitled",
					},
					{
						Name: "result", Type: "Long", ByReference: true,
						ParamFlags: ParamFlagOut | ParamFlagRetval, HasParamFlags: true,
					},
					{
						Name: "locale", Type: "Long",
						ParamFlags: ParamFlagIn | ParamFlagLCID, HasParamFlags: true,
					},
				},
			}},
		}},
	})
	if err != nil {
		t.Fatalf("ImportLibrary: %v", err)
	}
	member, ok := library.Types[0].FindMember("Transform")
	if !ok { t.Fatal("Transform member missing") }
	parameters := member.Parameters
	if parameters[0].Direction != DirectionInOut || !parameters[0].ByReference {
		t.Fatalf("in/out parameter normalization = %#v", parameters[0])
	}
	if parameters[1].Direction != DirectionIn || !parameters[1].Optional ||
		!parameters[1].HasDefault || parameters[1].Default != "untitled" {
		t.Fatalf("optional/default parameter normalization = %#v", parameters[1])
	}
	if parameters[2].Direction != DirectionOut || !parameters[2].IsRetval {
		t.Fatalf("retval parameter normalization = %#v", parameters[2])
	}
	if parameters[3].Direction != DirectionIn || !parameters[3].IsLCID {
		t.Fatalf("LCID parameter normalization = %#v", parameters[3])
	}

	parameters[0].Direction = DirectionIn
	member.Parameters = parameters
	if err := library.Validate(); err == nil || !strings.Contains(err.Error(), "conflicts with PARAMFLAGS direction") {
		t.Fatalf("Validate error = %v, want PARAMFLAGS direction conflict", err)
	}
}


// ---- Consolidated from internal/typelib/import_implemented_type_regression_test.go ----
import "testing"

// ImportLibrary must preserve both the normalized CoClass shortcuts and the
// complete IMPLTYPEFLAGS relationships used by later binding/dispatch stages.
func TestImportLibraryProjectsImplementedTypeFlagsAndQualifiedInterfaces(t *testing.T) {
    dependency := Identity{GUID:"{IMPORT-EVENTS}", Version:"2.0", LCID:"1033"}
    owner := Identity{GUID:"{IMPORT-COCLASS}", Version:"1.0", LCID:"0"}
    imported, err := ImportLibrary(LibraryDescriptor{
        Identity: owner,
        Name: "HostObjects",
        References: []Identity{dependency},
        Types: []TypeDescriptor{
            {Name:"IPrimary", Kind:KindInterface},
            {Name:"IEvents", Kind:KindDispatch},
            {Name:"IOutgoing", Kind:KindInterface, SourceInterface:true},
            {Name:"Widget", Kind:KindCoClass, ImplementedTypes: []ImplementedTypeDescriptor{
                {Reference:TypeReference{Name:"IPrimary"}, Flags:ImplTypeFlagDefault|ImplTypeFlagDefaultVTable},
                {Reference:TypeReference{Name:"IEvents", Library:&dependency}, Flags:ImplTypeFlagSource|ImplTypeFlagRestricted},
            }},
        },
    })
    if err != nil { t.Fatalf("ImportLibrary: %v", err) }

    primary, ok := imported.FindType("Widget")
    if !ok { t.Fatal("Widget missing") }
    if primary.DefaultInterface != "IPrimary" || primary.DefaultInterfaceRef == nil ||
        primary.DefaultInterfaceRef.Name != "IPrimary" || primary.DefaultInterfaceRef.Library != nil {
        t.Fatalf("default interface projection = %#v / %#v", primary.DefaultInterface, primary.DefaultInterfaceRef)
    }
    if len(primary.SourceInterfaces) != 1 || primary.SourceInterfaces[0] != "IEvents" ||
        len(primary.SourceInterfaceRefs) != 1 || primary.SourceInterfaceRefs[0].Name != "IEvents" ||
        primary.SourceInterfaceRefs[0].Library == nil ||
        primary.SourceInterfaceRefs[0].Library.Key() != dependency.Key() {
        t.Fatalf("source interface projection = %#v / %#v", primary.SourceInterfaces, primary.SourceInterfaceRefs)
    }
    if len(primary.ImplementedInterfaces) != 2 {
        t.Fatalf("implemented interfaces = %d, want 2", len(primary.ImplementedInterfaces))
    }
    if got := primary.ImplementedInterfaces[0]; !got.Default || !got.DefaultVTable || got.Source || got.Restricted {
        t.Fatalf("default relationship flags = %#v", got)
    }
    if got := primary.ImplementedInterfaces[1]; got.Default || got.DefaultVTable || !got.Source || !got.Restricted ||
        got.Reference.Library == nil || got.Reference.Library.Key() != dependency.Key() {
        t.Fatalf("source relationship flags = %#v", got)
    }

    outgoing, ok := imported.FindType("IOutgoing")
    if !ok || !outgoing.SourceInterface {
        t.Fatalf("TYPEATTR source-interface flag was lost: %#v", outgoing)
    }
    if err := imported.Validate(); err != nil {
        t.Fatalf("imported library validation: %v", err)
    }
}

// Conflicting default-interface declarations must fail instead of selecting
// whichever metadata representation happened to be processed last.
func TestImportLibraryRejectsConflictingDefaultInterfaceSources(t *testing.T) {
    _, err := ImportLibrary(LibraryDescriptor{
        Identity: Identity{GUID:"{IMPORT-CONFLICT}", Version:"1", LCID:"0"},
        Types: []TypeDescriptor{{
            Name:"Widget", Kind:KindCoClass,
            DefaultInterface:&TypeReference{Name:"IFirst"},
            ImplementedTypes: []ImplementedTypeDescriptor{{
                Reference:TypeReference{Name:"ISecond"}, Flags:ImplTypeFlagDefault,
            }},
        }},
    })
    if err == nil {
        t.Fatal("conflicting default-interface metadata must fail")
    }
}


func TestImportLibraryNormalizesKnownCallingConventionCodes(t *testing.T) {
    cases := []struct {
        code int32
        want CallingConvention
    }{
        {0, CallConventionFastCall},
        {1, CallConventionCDecl},
        {2, CallConventionPascal},
        {3, CallConventionMacro},
        {4, CallConventionStdCall},
        {5, CallConventionFPFastCall},
        {6, CallConventionSysCall},
        {7, CallConventionMPW},
        {8, CallConventionMPWCDecl},
        {9, CallConventionPPC},
    }
    for _, tc := range cases {
        library, err := ImportLibrary(LibraryDescriptor{
            Identity: Identity{GUID:"{CALLCONV}", Version:"1", LCID:"0"}, Name:"CallConvLib",
            Types: []TypeDescriptor{{
                Name:"IAutomation", Kind:KindInterface,
                Members: []FunctionDescriptor{{
                    Name:"Invoke", Kind:MemberMethod, InvokeKind:InvokeMethod,
                    CallingConventionCode:tc.code, HasCallingConventionCode:true,
                }},
            }},
        })
        if err != nil { t.Fatalf("code %d: ImportLibrary: %v", tc.code, err) }
        typ, _ := library.FindType("IAutomation")
        member, _ := typ.FindMember("Invoke")
        if member.CallingConvention != tc.want || !member.HasCallingConventionCode ||
            member.CallingConventionCode != tc.code {
            t.Fatalf("code %d: convention=%q raw=%d present=%v; want %q",
                tc.code, member.CallingConvention, member.CallingConventionCode,
                member.HasCallingConventionCode, tc.want)
        }
    }
}

func TestImportLibraryPreservesExplicitAndUnknownCallingConventionMetadata(t *testing.T) {
    library, err := ImportLibrary(LibraryDescriptor{
        Identity: Identity{GUID:"{CALLCONV-OVERRIDE}", Version:"1", LCID:"0"}, Name:"CallConvOverrideLib",
        Types: []TypeDescriptor{{
            Name:"IAutomation", Kind:KindInterface,
            Members: []FunctionDescriptor{
                {Name:"Explicit", Kind:MemberMethod, InvokeKind:InvokeMethod,
                    CallingConvention:CallConventionStdCall, CallingConventionCode:1, HasCallingConventionCode:true},
                {Name:"Future", Kind:MemberMethod, InvokeKind:InvokeMethod,
                    CallingConventionCode:99, HasCallingConventionCode:true},
            },
        }},
    })
    if err != nil { t.Fatalf("ImportLibrary: %v", err) }
    typ, _ := library.FindType("IAutomation")
    explicit, _ := typ.FindMember("Explicit")
    future, _ := typ.FindMember("Future")
    if explicit.CallingConvention != CallConventionStdCall {
        t.Fatalf("explicit convention overwritten: %q", explicit.CallingConvention)
    }
    if future.CallingConvention != "" || !future.HasCallingConventionCode || future.CallingConventionCode != 99 {
        t.Fatalf("unknown raw convention not preserved: %#v", future)
    }
}


func TestVariableExposesSemanticVARFLAGSWithoutLosingRawBits(t *testing.T) {
    flags := VarFlagReadOnly | VarFlagSource | VarFlagBindable |
        VarFlagHidden | VarFlagRestricted | VarFlagDefaultBind |
        VarFlagNonBrowsable | 0x8000
    library, err := ImportLibrary(LibraryDescriptor{
        Identity: Identity{GUID:"{VARFLAGS-HELPERS}", Version:"1", LCID:"0"},
        Name:"VariableFlags",
        Variables: []VariableDescriptor{{
            Name:"GlobalObject", Type:"IDispatch", Kind:VariableDispatch,
            Flags:flags,
        }},
        Types: []TypeDescriptor{{
            Name:"TRecord", Kind:KindRecord,
            Variables: []VariableDescriptor{{
                Name:"ReadOnlyField", Type:"Long", Kind:VariablePerInstance,
                Flags:VarFlagReadOnly | VarFlagHidden,
            }},
        }},
    })
    if err != nil { t.Fatalf("ImportLibrary: %v", err) }

    variable, ok := library.FindVariable("globalobject")
    if !ok { t.Fatal("module VARDESC not imported") }
    if variable.Flags != flags || !variable.HasFlag(0x8000) ||
        !variable.IsReadOnly() || !variable.IsSource() ||
        !variable.IsBindable() || !variable.IsHidden() ||
        !variable.IsRestricted() || !variable.IsDefaultBind() ||
        !variable.IsNonBrowsable() {
        t.Fatalf("VARFLAGS projection/raw-bit preservation = %#v", variable)
    }
    if variable.HasFlag(VarFlagImmediateBind) {
        t.Fatal("absent VARFLAGS bit reported as present")
    }

    record, _ := library.FindType("TRecord")
    field, ok := record.FindVariable("readonlyfield")
    if !ok || !field.IsReadOnly() || !field.IsHidden() ||
        field.IsSource() || field.IsBindable() {
        t.Fatalf("type-level VARDESC flags = %#v", field)
    }

    clone := library.Clone()
    cloned, _ := clone.FindVariable("GlobalObject")
    if cloned.Flags != flags || !cloned.IsReadOnly() || !cloned.IsNonBrowsable() {
        t.Fatalf("clone lost raw/semantic VARFLAGS: %#v", cloned)
    }
}


// ---- Consolidated from internal/typelib/import_metadata_regression_test.go ----
import (
	"context"
	"testing"
)

// This regression keeps the host-neutral importer contract explicit: metadata
// read from TYPEATTR/FUNCDESC/PARAMDESC/IMPLTYPEFLAGS must survive import and
// snapshot cloning without retaining caller-owned identity pointers.
func TestImportLibraryPreservesAutomationSignatureMetadataAndCloneIsolation(t *testing.T) {
	owner := Identity{GUID: "{IMPORT-OWNER}", Version: "1.2", LCID: "0"}
	dependency := Identity{GUID: "{IMPORT-DEPENDENCY}", Version: "3.4", LCID: "1033"}

	descriptor := LibraryDescriptor{
		Identity: owner,
		Name:     "ImportedAutomation",
		Major:    1,
		Minor:    2,
		LCID:     "0",
		References: []Identity{dependency},
		Types: []TypeDescriptor{
			{
				Name: "IExternal", Kind: KindDispatch, GUID: "{I-EXTERNAL}",
			},
			{
				Name: "IService", Kind: KindInterface, GUID: "{I-SERVICE}",
				Members: []FunctionDescriptor{{
					Name: "Execute", Kind: MemberMethod, InvokeKind: InvokeMethod,
					CallingConventionCode: 4, HasCallingConventionCode: true,
					FunctionFlags: FuncFlagHidden | FuncFlagRestricted,
					OptionalParameterCount: 1,
					VTableOffset: 24, HasVTableOffset: true,
					DISPID: 17, HasDISPID: true,
					ReturnType: "IExternal", ReturnTypeLibrary: &dependency,
					Parameters: []ParameterDescriptor{{
						Name: "request", Type: "IExternal", TypeLibrary: &dependency,
						Direction: DirectionInOut, ByReference: true,
						ParamFlags: ParamFlagIn | ParamFlagOut,
						HasParamFlags: true,
					}, {
						Name: "locale", Type: "Long",
						Direction: DirectionIn, Optional: true,
						ParamFlags: ParamFlagIn | ParamFlagOptional,
						HasParamFlags: true,
					}},
				}},
			},
			{
				Name: "Service", Kind: KindCoClass,
				ImplementedTypes: []ImplementedTypeDescriptor{{
					Reference: TypeReference{Name: "IService"},
					Flags: ImplTypeFlagDefault | ImplTypeFlagDefaultVTable,
				}, {
					Reference: TypeReference{Name: "IExternal", Library: &dependency},
					Flags: ImplTypeFlagSource | ImplTypeFlagRestricted,
				}},
			},
		},
	}

	library, err := ImportLibrary(descriptor)
	if err != nil {
		t.Fatalf("ImportLibrary: %v", err)
	}
	service, ok := library.FindType("IService")
	if !ok {
		t.Fatal("IService missing")
	}
	member, ok := service.FindMember("Execute")
	if !ok {
		t.Fatal("Execute missing")
	}
	if member.CallingConventionCode != 4 || !member.HasCallingConventionCode ||
		member.FunctionFlags != FuncFlagHidden|FuncFlagRestricted ||
		member.OptionalParameterCount != 1 ||
		member.VTableOffset != 24 || !member.HasVTableOffset ||
		member.DISPID != 17 || !member.HasDISPID {
		t.Fatalf("function metadata was not preserved: %#v", member)
	}
	if member.ReturnTypeLibrary == nil || member.ReturnTypeLibrary.Key() != dependency.Key() {
		t.Fatalf("return type library = %#v", member.ReturnTypeLibrary)
	}
	if len(member.Parameters) != 2 {
		t.Fatalf("parameters = %d, want 2", len(member.Parameters))
	}
	if got := member.Parameters[0]; got.Direction != DirectionInOut ||
		!got.HasParamFlags || got.ParamFlags != ParamFlagIn|ParamFlagOut ||
		got.TypeLibrary == nil || got.TypeLibrary.Key() != dependency.Key() {
		t.Fatalf("ByRef direction/type identity metadata = %#v", got)
	}
	if got := member.Parameters[1]; !got.Optional || !got.HasParamFlags ||
		got.ParamFlags != ParamFlagIn|ParamFlagOptional {
		t.Fatalf("optional parameter metadata = %#v", got)
	}

	coclass, ok := library.FindType("Service")
	if !ok || len(coclass.ImplementedInterfaces) != 2 ||
		!coclass.ImplementedInterfaces[0].Default ||
		!coclass.ImplementedInterfaces[0].DefaultVTable ||
		!coclass.ImplementedInterfaces[1].Source ||
		!coclass.ImplementedInterfaces[1].Restricted {
		t.Fatalf("implemented type metadata = %#v", coclass)
	}
	if err := library.Validate(); err != nil {
		t.Fatalf("imported snapshot validation: %v", err)
	}
	if err := library.ValidateWithProvider(context.Background(), NewRegistry()); err == nil {
		t.Fatal("provider-aware validation should require the declared dependency")
	}

	// ImportLibrary and Clone must detach all pointer-backed identity metadata
	// from both the caller's descriptor and subsequent snapshots.
	dependency.GUID = "{MUTATED-CALLER}"
	descriptor.Types[1].Members[0].ReturnTypeLibrary.GUID = "{MUTATED-DESCRIPTOR}"
	descriptor.Types[1].Members[0].Parameters[0].TypeLibrary.GUID = "{MUTATED-PARAM}"
	descriptor.Types[2].ImplementedTypes[1].Reference.Library.GUID = "{MUTATED-IMPL}"

	clone := library.Clone()
	clone.Types[1].Members[0].ReturnTypeLibrary.GUID = "{MUTATED-CLONE}"
	clone.Types[1].Members[0].Parameters[0].TypeLibrary.GUID = "{MUTATED-CLONE-PARAM}"
	clone.Types[2].ImplementedInterfaces[1].Reference.Library.GUID = "{MUTATED-CLONE-IMPL}"

	if got := library.Types[1].Members[0].ReturnTypeLibrary.GUID; got != "{IMPORT-DEPENDENCY}" {
		t.Fatalf("return identity mutated through an alias: %q", got)
	}
	if got := library.Types[1].Members[0].Parameters[0].TypeLibrary.GUID; got != "{IMPORT-DEPENDENCY}" {
		t.Fatalf("parameter identity mutated through an alias: %q", got)
	}
	if got := library.Types[2].ImplementedInterfaces[1].Reference.Library.GUID; got != "{IMPORT-DEPENDENCY}" {
		t.Fatalf("implemented type identity mutated through an alias: %q", got)
	}
}
