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
