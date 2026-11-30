package semantic

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
)

func TestResolveTypeReferenceIntrinsicAndVariantTypes(t *testing.T) {
	model, _ := project.New("Types")
	_, _ = model.AddModule(&ast.Module{Name: "Main", Kind: ast.StandardModule}, "Main.bas")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Long", "String", "Date", "Decimal"} {
		got, err := scopes.ResolveTypeReference("Main", &ast.TypeReference{Name: name})
		if err != nil || got.Kind != IntrinsicType {
			t.Errorf("%s = %#v, %v; want intrinsic", name, got, err)
		}
	}
	got, err := scopes.ResolveTypeReference("Main", &ast.TypeReference{IsVariant: true})
	if err != nil || got.Kind != VariantType {
		t.Fatalf("Variant = %#v, %v", got, err)
	}
	got, err = scopes.ResolveTypeReference("Main", &ast.TypeReference{Name: "Object", IsObject: true})
	if err != nil || got.Kind != ObjectType {
		t.Fatalf("Object = %#v, %v", got, err)
	}
}

func TestResolveTypeReferenceProjectDeclarationsAndVisibility(t *testing.T) {
	model, _ := project.New("Types")
	_, _ = model.AddModule(&ast.Module{
		Name: "Definitions", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Color"},
			&ast.UserTypeDeclaration{Access: ast.PublicAccess, Name: "Point"},
			&ast.UserTypeDeclaration{Access: ast.PrivateAccess, Name: "InternalPoint"},
		},
	}, "Definitions.bas")
	_, _ = model.AddModule(&ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
	}, "Customer.cls")
	_, _ = model.AddModule(&ast.Module{Name: "Consumer", Kind: ast.StandardModule}, "Consumer.bas")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		kind TypeKind
	}{
		{"Color", EnumType},
		{"Point", UserDefinedType},
		{"Customer", ClassInstanceType},
	}
	for _, tc := range cases {
		got, err := scopes.ResolveTypeReference("Consumer", &ast.TypeReference{Name: tc.name})
		if err != nil || got.Kind != tc.kind {
			t.Errorf("%s = %#v, %v; want kind %v", tc.name, got, err, tc.kind)
		}
	}
	if _, err := scopes.ResolveTypeReference("Consumer", &ast.TypeReference{Name: "InternalPoint"}); !errors.Is(err, ErrUnknownType) {
		t.Fatalf("private UDT from another module error = %v, want unknown type", err)
	}
	if _, err := scopes.ResolveTypeReference("Definitions", &ast.TypeReference{Name: "InternalPoint"}); err != nil {
		t.Fatalf("private UDT in declaring module should resolve: %v", err)
	}
}

func TestResolveTypeReferenceRejectsAmbiguousAndNonTypeNames(t *testing.T) {
	model, _ := project.New("Types")
	for _, moduleName := range []string{"First", "Second"} {
		_, _ = model.AddModule(&ast.Module{
			Name: moduleName, Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "State"},
				&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "DoWork", Kind: ast.SubProcedure},
			},
		}, moduleName+".bas")
	}
	_, _ = model.AddModule(&ast.Module{Name: "Consumer", Kind: ast.StandardModule}, "Consumer.bas")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scopes.ResolveTypeReference("Consumer", &ast.TypeReference{Name: "State"}); !errors.Is(err, ErrAmbiguousType) {
		t.Fatalf("ambiguous type error = %v, want ErrAmbiguousType", err)
	}
	if _, err := scopes.ResolveTypeReference("Consumer", &ast.TypeReference{Name: "DoWork"}); !errors.Is(err, ErrInvalidTypeTarget) {
		t.Fatalf("procedure as type error = %v, want ErrInvalidTypeTarget", err)
	}
	if _, err := scopes.ResolveTypeReference("Consumer", &ast.TypeReference{Name: "MissingType"}); !errors.Is(err, ErrUnknownType) {
		t.Fatalf("unknown type error = %v, want ErrUnknownType", err)
	}
}

func TestAnalyzeProjectSemanticsReportsUnknownTypeWithoutOptionExplicit(t *testing.T) {
	model, _ := project.New("Consumer")
	unknown := &ast.TypeReference{
		NodeBase: ast.NodeBase{Span: testSpan()},
		Name:     "MissingRecord",
	}
	_, err := model.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "value", Type: unknown},
			}},
		},
	}, "Main.bas")
	if err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %#v, want one type diagnostic", analysis.Diagnostics)
	}
	diagnostic := analysis.Diagnostics[0]
	if diagnostic.Code != "SEM014" {
		t.Fatalf("diagnostic code = %q, want SEM014", diagnostic.Code)
	}
	if diagnostic.Span != unknown.GetSpan() {
		t.Fatalf("diagnostic span = %#v, want type reference span %#v", diagnostic.Span, unknown.GetSpan())
	}
}
