package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestRegisterExternalTypeLibraryRejectsSameLibraryAliasCycle(t *testing.T) {
	identity := typelib.Identity{GUID: "{REGISTER-ALIAS-CYCLE-LOCAL}", Version: "1.0", LCID: "0"}
	library := &typelib.Library{
		Identity: identity,
		Name: "RegisterAliasCycleLocal",
		Types: []typelib.Type{
			{Name: "IFirstAlias", Kind: typelib.KindAlias, BaseType: "ISecondAlias"},
			{Name: "ISecondAlias", Kind: typelib.KindAlias, BaseType: "IFirstAlias"},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	err := ctx.RegisterExternalTypeLibrary(library)
	if err == nil || !strings.Contains(err.Error(), "cyclic Type Library Alias") {
		t.Fatalf("registration error = %v, want same-library Alias cycle error", err)
	}
	if len(ctx.externalTypeReferencesByIdentity) != 0 {
		t.Fatalf("failed same-library Alias cycle published %d type references", len(ctx.externalTypeReferencesByIdentity))
	}
}

func TestRegisterExternalTypeLibraryAllowsIntrinsicAliasTarget(t *testing.T) {
	identity := typelib.Identity{GUID: "{REGISTER-ALIAS-INTRINSIC}", Version: "1.0", LCID: "0"}
	library := &typelib.Library{
		Identity: identity,
		Name: "RegisterAliasIntrinsic",
		Types: []typelib.Type{{
			Name: "TFileOffset", Kind: typelib.KindAlias, BaseType: "Long",
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register alias to intrinsic Automation type Long: %v", err)
	}
	registered := ctx.externalTypeReferencesByIdentity[(typelib.TypeIdentity{
		Library: identity, Name: "TFileOffset", Kind: typelib.KindAlias,
	}).Key()]
	if registered.Name != "TFileOffset" || registered.BaseType != "Long" {
		t.Fatalf("registered intrinsic Alias = %#v, want TFileOffset As Long", registered)
	}
}
