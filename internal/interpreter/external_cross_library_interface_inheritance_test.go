package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestRegisterExternalTypeLibrariesResolvesQualifiedInterfaceBase(t *testing.T) {
	baseIdentity := typelib.Identity{GUID: "{CROSS-BASE-LIBRARY}", Version: "1.0", LCID: "0"}
	derivedIdentity := typelib.Identity{GUID: "{CROSS-DERIVED-LIBRARY}", Version: "1.0", LCID: "0"}
	base := &typelib.Library{
		Identity: baseIdentity,
		Name: "CrossBaseLibrary",
		Types: []typelib.Type{{
			Name: "IBase", GUID: "{CROSS-BASE-IID}", Kind: typelib.KindInterface,
		}},
	}
	derived := &typelib.Library{
		Identity: derivedIdentity,
		Name: "CrossDerivedLibrary",
		References: []typelib.Identity{baseIdentity},
		Types: []typelib.Type{{
			Name: "IDerived", GUID: "{CROSS-DERIVED-IID}", Kind: typelib.KindInterface,
			BaseType: "IBase", BaseTypeLibrary: &baseIdentity,
		}},
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.registerExternalTypeLibraries([]*typelib.Library{base, derived}); err != nil {
		t.Fatalf("register qualified cross-library interface inheritance: %v", err)
	}
	derivedKey := (typelib.TypeIdentity{
		Library: derivedIdentity, GUID: "{CROSS-DERIVED-IID}", Name: "IDerived", Kind: typelib.KindInterface,
	}).Key()
	baseKey := (typelib.TypeIdentity{
		Library: baseIdentity, GUID: "{CROSS-BASE-IID}", Name: "IBase", Kind: typelib.KindInterface,
	}).Key()
	if got := ctx.externalObjectBasesByIdentity[derivedKey]; got != baseKey {
		t.Fatalf("registered base identity = %q, want %q", got, baseKey)
	}
}

func TestRegisterExternalTypeLibrariesRejectsCrossLibraryInterfaceInheritanceCycleAtomically(t *testing.T) {
	firstIdentity := typelib.Identity{GUID: "{CROSS-CYCLE-FIRST}", Version: "1.0", LCID: "0"}
	secondIdentity := typelib.Identity{GUID: "{CROSS-CYCLE-SECOND}", Version: "1.0", LCID: "0"}
	first := &typelib.Library{
		Identity: firstIdentity,
		Name: "CrossCycleFirst",
		References: []typelib.Identity{secondIdentity},
		Types: []typelib.Type{{
			Name: "IFirst", GUID: "{CROSS-CYCLE-FIRST-IID}", Kind: typelib.KindInterface,
			BaseType: "ISecond", BaseTypeLibrary: &secondIdentity,
		}},
	}
	second := &typelib.Library{
		Identity: secondIdentity,
		Name: "CrossCycleSecond",
		References: []typelib.Identity{firstIdentity},
		Types: []typelib.Type{{
			Name: "ISecond", GUID: "{CROSS-CYCLE-SECOND-IID}", Kind: typelib.KindInterface,
			BaseType: "IFirst", BaseTypeLibrary: &firstIdentity,
		}},
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	err := ctx.registerExternalTypeLibraries([]*typelib.Library{first, second})
	if err == nil || !strings.Contains(err.Error(), "cyclic external object type inheritance") {
		t.Fatalf("registration error = %v, want cross-library inheritance cycle error", err)
	}
	if len(ctx.externalTypeDefinitionsByIdentity) != 0 || len(ctx.externalObjectBasesByIdentity) != 0 {
		t.Fatalf("rejected cross-library inheritance cycle leaked registry state: definitions=%d bases=%d",
			len(ctx.externalTypeDefinitionsByIdentity), len(ctx.externalObjectBasesByIdentity))
	}
}
