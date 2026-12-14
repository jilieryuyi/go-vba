package typelib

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
