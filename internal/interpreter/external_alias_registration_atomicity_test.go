package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestRegisterExternalTypeLibraryQualifiedAliasFailureIsAtomic(t *testing.T) {
	libraryIdentity := typelib.Identity{GUID: "{ALIAS-ATOMIC-SOURCE}", Version: "1.0", LCID: "0"}
	missingIdentity := typelib.Identity{GUID: "{ALIAS-ATOMIC-MISSING}", Version: "1.0", LCID: "0"}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	invalid := &typelib.Library{
		Identity: libraryIdentity,
		Name:     "AliasAtomicSource",
		References: []typelib.Identity{missingIdentity},
		Types: []typelib.Type{
			{Name: "IStagedBeforeFailure", GUID: "{ALIAS-ATOMIC-STAGED}", Kind: typelib.KindInterface},
			{
				Name: "IBrokenAlias", Kind: typelib.KindAlias,
				BaseType: "IMissing", BaseTypeLibrary: &missingIdentity,
			},
		},
	}
	err := ctx.RegisterExternalTypeLibrary(invalid)
	if err == nil || !strings.Contains(err.Error(), "not registered") {
		t.Fatalf("registration error = %v, want missing qualified alias target", err)
	}

	// Reusing the same library and type identity must succeed. If registration
	// published the interface encountered before the invalid alias, this retry
	// would fail with a duplicate identity error.
	validRetry := &typelib.Library{
		Identity: libraryIdentity,
		Name:     "AliasAtomicSource",
		Types: []typelib.Type{
			{Name: "IStagedBeforeFailure", GUID: "{ALIAS-ATOMIC-STAGED}", Kind: typelib.KindInterface},
		},
	}
	if err := ctx.RegisterExternalTypeLibrary(validRetry); err != nil {
		t.Fatalf("valid retry after rejected registration: %v", err)
	}
}
