package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestRegisterExternalTypeLibraryRejectsInterfaceInheritanceCycleAtomically(t *testing.T) {
	identity := typelib.Identity{GUID: "{INTERFACE-INHERITANCE-CYCLE}", Version: "1.0", LCID: "0"}
	library := &typelib.Library{
		Identity: identity,
		Name: "InterfaceInheritanceCycle",
		Types: []typelib.Type{
			{Name: "IFirst", GUID: "{INTERFACE-CYCLE-FIRST}", Kind: typelib.KindInterface, BaseType: "ISecond"},
			{Name: "ISecond", GUID: "{INTERFACE-CYCLE-SECOND}", Kind: typelib.KindInterface, BaseType: "IFirst"},
		},
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	err := ctx.RegisterExternalTypeLibrary(library)
	if err == nil || !strings.Contains(err.Error(), "cyclic external object type inheritance") {
		t.Fatalf("registration error = %v, want interface inheritance cycle error", err)
	}
	if len(ctx.externalTypeDefinitionsByIdentity) != 0 || len(ctx.externalObjectBasesByIdentity) != 0 {
		t.Fatalf("rejected inheritance cycle leaked registry state: definitions=%d bases=%d",
			len(ctx.externalTypeDefinitionsByIdentity), len(ctx.externalObjectBasesByIdentity))
	}

	// The same library identity remains available after the failed transaction.
	retry := &typelib.Library{
		Identity: identity,
		Name: "InterfaceInheritanceCycle",
		Types: []typelib.Type{{
			Name: "IHealthy", GUID: "{INTERFACE-CYCLE-HEALTHY}", Kind: typelib.KindInterface,
		}},
	}
	if err := ctx.RegisterExternalTypeLibrary(retry); err != nil {
		t.Fatalf("register clean library after rejected inheritance cycle: %v", err)
	}
}
