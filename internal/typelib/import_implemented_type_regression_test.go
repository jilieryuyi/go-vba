package typelib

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
