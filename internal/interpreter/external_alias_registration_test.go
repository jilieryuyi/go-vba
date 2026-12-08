package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestRegisterExternalTypeLibrariesAcceptsDeclaredQualifiedAliasTarget(t *testing.T) {
	sourceIdentity := typelib.Identity{GUID: "{ALIAS-REG-SOURCE}", Version: "1.0", LCID: "0"}
	targetIdentity := typelib.Identity{GUID: "{ALIAS-REG-TARGET}", Version: "2.0", LCID: "0"}
	source := &typelib.Library{
		Identity: sourceIdentity,
		Name: "AliasSource",
		References: []typelib.Identity{targetIdentity},
		Types: []typelib.Type{{
			Name: "IChildAlias", Kind: typelib.KindAlias,
			BaseType: "IChild", BaseTypeLibrary: &targetIdentity,
		}},
	}
	target := &typelib.Library{
		Identity: targetIdentity,
		Name: "AliasTarget",
		Types: []typelib.Type{{Name: "IChild", GUID: "{ALIAS-REG-IID}", Kind: typelib.KindInterface}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.registerExternalTypeLibraries([]*typelib.Library{source, target}); err != nil {
		t.Fatalf("register libraries with a declared qualified alias target: %v", err)
	}
}

func TestRegisterExternalTypeLibraryRejectsUndeclaredQualifiedAliasTarget(t *testing.T) {
	sourceIdentity := typelib.Identity{GUID: "{ALIAS-REG-BAD-SOURCE}", Version: "1.0", LCID: "0"}
	targetIdentity := typelib.Identity{GUID: "{ALIAS-REG-BAD-TARGET}", Version: "1.0", LCID: "0"}
	source := &typelib.Library{
		Identity: sourceIdentity,
		Name: "AliasBadSource",
		Types: []typelib.Type{{
			Name: "IChildAlias", Kind: typelib.KindAlias,
			BaseType: "IChild", BaseTypeLibrary: &targetIdentity,
		}},
	}
	target := &typelib.Library{
		Identity: targetIdentity,
		Name: "AliasBadTarget",
		Types: []typelib.Type{{Name: "IChild", GUID: "{ALIAS-REG-BAD-IID}", Kind: typelib.KindInterface}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	err := ctx.registerExternalTypeLibraries([]*typelib.Library{source, target})
	if err == nil || !strings.Contains(err.Error(), "not referenced") {
		t.Fatalf("registration error = %v, want undeclared library reference rejection", err)
	}
}

func TestRegisterExternalTypeLibraryRejectsMissingQualifiedAliasTarget(t *testing.T) {
	sourceIdentity := typelib.Identity{GUID: "{ALIAS-REG-MISSING-SOURCE}", Version: "1.0", LCID: "0"}
	targetIdentity := typelib.Identity{GUID: "{ALIAS-REG-MISSING-TARGET}", Version: "1.0", LCID: "0"}
	source := &typelib.Library{
		Identity: sourceIdentity,
		Name: "AliasMissingSource",
		References: []typelib.Identity{targetIdentity},
		Types: []typelib.Type{{
			Name: "IChildAlias", Kind: typelib.KindAlias,
			BaseType: "IChild", BaseTypeLibrary: &targetIdentity,
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	err := ctx.RegisterExternalTypeLibrary(source)
	if err == nil || !strings.Contains(err.Error(), "not registered") {
		t.Fatalf("registration error = %v, want missing target rejection", err)
	}
}
