package typelib

import (
	"context"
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
	library.Types[0].Members = append(library.Types[0].Members, Member{Name: "open"})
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
	if err != nil || got != library {
		t.Fatalf("loaded=%p err=%v", got, err)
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
