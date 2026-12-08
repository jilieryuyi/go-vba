package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestRegisterExternalTypeLibrariesQualifiedAliasFailureIsAtomicAcrossLibraries(t *testing.T) {
	targetIdentity := typelib.Identity{GUID: "{ALIAS-MULTI-TARGET}", Version: "1.0", LCID: "0"}
	sourceIdentity := typelib.Identity{GUID: "{ALIAS-MULTI-SOURCE}", Version: "1.0", LCID: "0"}
	missingIdentity := typelib.Identity{GUID: "{ALIAS-MULTI-MISSING}", Version: "1.0", LCID: "0"}

	target := &typelib.Library{
		Identity: targetIdentity,
		Name:     "AliasMultiTarget",
		Types: []typelib.Type{{
			Name: "IStagedTarget", GUID: "{ALIAS-MULTI-STAGED}", Kind: typelib.KindInterface,
		}},
	}
	source := &typelib.Library{
		Identity:   sourceIdentity,
		Name:       "AliasMultiSource",
		References: []typelib.Identity{targetIdentity, missingIdentity},
		Types: []typelib.Type{{
			Name: "IBrokenAlias", Kind: typelib.KindAlias,
			BaseType: "IMissing", BaseTypeLibrary: &missingIdentity,
		}},
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	err := ctx.registerExternalTypeLibraries([]*typelib.Library{target, source})
	if err == nil || !strings.Contains(err.Error(), "not registered") {
		t.Fatalf("multi-library registration error = %v, want missing qualified alias target", err)
	}

	// The first library was valid and appeared before the failing source
	// library. It must not have been published by the rejected transaction.
	if err := ctx.RegisterExternalTypeLibrary(target); err != nil {
		t.Fatalf("register first library after rejected multi-library transaction: %v", err)
	}
}
