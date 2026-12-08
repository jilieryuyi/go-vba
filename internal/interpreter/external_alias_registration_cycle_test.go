package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestRegisterExternalTypeLibrariesRejectsCrossLibraryAliasCycleAtomically(t *testing.T) {
	firstIdentity := typelib.Identity{GUID: "{REGISTER-ALIAS-CYCLE-FIRST}", Version: "1.0", LCID: "0"}
	secondIdentity := typelib.Identity{GUID: "{REGISTER-ALIAS-CYCLE-SECOND}", Version: "1.0", LCID: "0"}
	first := &typelib.Library{
		Identity: firstIdentity,
		Name: "RegisterAliasCycleFirst",
		References: []typelib.Identity{secondIdentity},
		Types: []typelib.Type{{
			Name: "IFirstAlias", Kind: typelib.KindAlias, BaseType: "ISecondAlias",
			BaseTypeLibrary: &secondIdentity,
		}},
	}
	second := &typelib.Library{
		Identity: secondIdentity,
		Name: "RegisterAliasCycleSecond",
		References: []typelib.Identity{firstIdentity},
		Types: []typelib.Type{{
			Name: "ISecondAlias", Kind: typelib.KindAlias, BaseType: "IFirstAlias",
			BaseTypeLibrary: &firstIdentity,
		}},
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	err := ctx.registerExternalTypeLibraries([]*typelib.Library{first, second})
	if err == nil || !strings.Contains(err.Error(), "cyclic Type Library Alias") {
		t.Fatalf("registration error = %v, want cross-library Alias cycle error", err)
	}
	if len(ctx.externalTypeReferencesByIdentity) != 0 || len(ctx.externalTypeNamesByLibrary) != 0 {
		t.Fatalf("rejected Alias cycle leaked registry state: references=%d names=%d",
			len(ctx.externalTypeReferencesByIdentity), len(ctx.externalTypeNamesByLibrary))
	}

	// A clean declaration using the first identity can still be registered,
	// proving the failed two-library transaction did not reserve it.
	retry := &typelib.Library{
		Identity: firstIdentity,
		Name: "RegisterAliasCycleFirst",
		Types: []typelib.Type{{
			Name: "IHealthyInterface", GUID: "{REGISTER-ALIAS-CYCLE-HEALTHY-IID}", Kind: typelib.KindInterface,
		}},
	}
	if err := ctx.RegisterExternalTypeLibrary(retry); err != nil {
		t.Fatalf("register clean library after rejected Alias cycle: %v", err)
	}
}
