package typelib

import (
	"context"
	"strings"
	"testing"
)

type resolverProviderFunc func(context.Context, Identity) (*Library, error)

func (f resolverProviderFunc) LoadTypeLibrary(ctx context.Context, identity Identity) (*Library, error) {
	return f(ctx, identity)
}

func TestResolveTypeReferenceRejectsInvalidProviderSnapshots(t *testing.T) {
	dependencyID := Identity{GUID: "{RESOLVER-DEPENDENCY}", Version: "1", LCID: "0"}
	wrongID := Identity{GUID: "{RESOLVER-WRONG}", Version: "1", LCID: "0"}
	target := graphTestLibrary(dependencyID.GUID)
	target.Types = []Type{{Name: "IService", Kind: KindInterface, GUID: "{RESOLVER-I-SERVICE}"}}

	tests := []struct {
		name    string
		resolve func(*Library, Provider) error
	}{
		{
			name: "qualified member type",
			resolve: func(root *Library, provider Provider) error {
				_, err := root.ResolveTypeReferenceInLibrary(context.Background(), provider, &dependencyID, "IService")
				return err
			},
		},
		{
			name: "external alias target",
			resolve: func(root *Library, provider Provider) error {
				_, err := root.ResolveTypeReferenceWithProvider(context.Background(), provider, "ServiceAlias")
				return err
			},
		},
	}

	for _, test := range tests {
		for _, providerCase := range []struct {
			name     string
			provider Provider
			want     string
		}{
			{
				name: "nil snapshot",
				provider: resolverProviderFunc(func(context.Context, Identity) (*Library, error) {
					return nil, nil
				}),
				want: "nil type library",
			},
			{
				name: "identity substitution",
				provider: resolverProviderFunc(func(context.Context, Identity) (*Library, error) {
					return graphTestLibrary(wrongID.GUID), nil
				}),
				want: "mismatched identity",
			},
		} {
			t.Run(test.name+"/"+providerCase.name, func(t *testing.T) {
				root := graphTestLibrary("{RESOLVER-ROOT}", dependencyID)
				root.Types = []Type{{
					Name: "ServiceAlias", Kind: KindAlias, BaseType: "IService",
					BaseTypeLibrary: &dependencyID,
				}}
				err := test.resolve(root, providerCase.provider)
				if err == nil || !strings.Contains(err.Error(), providerCase.want) {
					t.Fatalf("resolution error = %v, want substring %q", err, providerCase.want)
				}
			})
		}
	}

	// A correctly identified snapshot remains resolvable through both paths.
	root := graphTestLibrary("{RESOLVER-ROOT}", dependencyID)
	root.Types = []Type{{
		Name: "ServiceAlias", Kind: KindAlias, BaseType: "IService",
		BaseTypeLibrary: &dependencyID,
	}}
	provider := resolverProviderFunc(func(context.Context, Identity) (*Library, error) {
		return target.Clone(), nil
	})
	if _, err := root.ResolveTypeReferenceWithProvider(context.Background(), provider, "ServiceAlias"); err != nil {
		t.Fatalf("valid external alias resolution: %v", err)
	}
	if _, err := root.ResolveTypeReferenceInLibrary(context.Background(), provider, &dependencyID, "IService"); err != nil {
		t.Fatalf("valid qualified type resolution: %v", err)
	}
}
