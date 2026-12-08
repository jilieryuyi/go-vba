package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestRegisterExternalTypeLibraryAcceptsQualifiedAliasToPreviouslyRegisteredLibrary(t *testing.T) {
	targetIdentity := typelib.Identity{GUID: "{ALIAS-PRIOR-TARGET}", Version: "1.0", LCID: "0"}
	sourceIdentity := typelib.Identity{GUID: "{ALIAS-PRIOR-SOURCE}", Version: "1.0", LCID: "0"}

	target := &typelib.Library{
		Identity: targetIdentity,
		Name:     "AliasPriorTarget",
		Types: []typelib.Type{{
			Name: "IPriorInterface", GUID: "{ALIAS-PRIOR-IID}", Kind: typelib.KindInterface,
		}},
	}
	source := &typelib.Library{
		Identity:   sourceIdentity,
		Name:       "AliasPriorSource",
		References: []typelib.Identity{targetIdentity},
		Types: []typelib.Type{{
			Name: "IPriorAlias", Kind: typelib.KindAlias,
			BaseType: "IPriorInterface", BaseTypeLibrary: &targetIdentity,
		}},
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(target); err != nil {
		t.Fatalf("register target library: %v", err)
	}
	if err := ctx.RegisterExternalTypeLibrary(source); err != nil {
		t.Fatalf("register alias library referencing previously registered target: %v", err)
	}
}
