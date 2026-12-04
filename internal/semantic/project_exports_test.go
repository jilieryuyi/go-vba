package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/token"
)

func TestBuildProjectExportViewFiltersAccessAndModuleOptions(t *testing.T) {
	model, _ := project.New("Library")
	_, _ = model.AddModule(&ast.Module{
		Name: "PublicAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "Run", Kind: ast.SubProcedure},
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{Name: "SharedValue"}}},
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "InternalValue"}}},
			&ast.ConstantDeclaration{Name: "DefaultPrivate"},
			&ast.ConstantDeclaration{Access: ast.PublicAccess, Name: "Version"},
		},
	}, "PublicAPI.bas")
	_, _ = model.AddModule(&ast.Module{
		Name: "HiddenAPI", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Private", Value: &ast.IdentifierExpression{Name: "Module"}}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "HiddenRun", Kind: ast.SubProcedure},
		},
	}, "HiddenAPI.bas")
	_, _ = model.AddModule(&ast.Module{
		Name: "Customer", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Create", Kind: ast.SubProcedure},
		},
	}, "Customer.cls")

	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	view, err := BuildProjectExportView(model, scopes)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Run", "SharedValue", "Version"} {
		if got := view.Lookup(name); len(got) != 1 {
			t.Errorf("export %q count = %d, want 1", name, len(got))
		}
	}
	for _, name := range []string{"InternalValue", "DefaultPrivate", "HiddenRun", "Create"} {
		if got := view.Lookup(name); len(got) != 0 {
			t.Errorf("non-exported %q unexpectedly exported: %#v", name, got)
		}
	}
}

func TestBuildProjectExportViewDoesNotChangeLocalPrivateModuleScope(t *testing.T) {
	model, _ := project.New("Library")
	_, _ = model.AddModule(&ast.Module{
		Name: "InternalAPI", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Private", Value: &ast.IdentifierExpression{Name: "Module"}}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "InternalRun", Kind: ast.SubProcedure},
		},
	}, "")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := scopes.ModuleMember("InternalAPI", "InternalRun"); !ok {
		t.Fatal("Option Private Module must not hide declarations inside the owning project")
	}
	view, err := BuildProjectExportView(model, scopes)
	if err != nil {
		t.Fatal(err)
	}
	if got := view.Lookup("InternalRun"); len(got) != 0 {
		t.Fatalf("Option Private Module export = %#v, want none", got)
	}
}

func TestBuildProjectExportViewRejectsNilInputs(t *testing.T) {
	model, _ := project.New("Library")
	if _, err := BuildProjectExportView(nil, nil); err != ErrNilProject {
		t.Fatalf("nil project error = %v", err)
	}
	if _, err := BuildProjectExportView(model, nil); err != ErrNilProjectScopes {
		t.Fatalf("nil scopes error = %v", err)
	}
}


func TestBuildProjectExportViewExportsOnlyExplicitlyExposedClasses(t *testing.T) {
	model, _ := project.New("ClassLibrary")
	_, _ = model.AddModule(&ast.Module{
		Name: "VisibleCustomer", Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "VB_Exposed", Value: &ast.LiteralExpression{Token: token.Token{Kind: token.Keyword, Lexeme: "True"}}}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "DisplayName", Kind: ast.FunctionProcedure},
		},
	}, "VisibleCustomer.cls")
	_, _ = model.AddModule(&ast.Module{
		Name: "InternalCustomer", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Name: "Secret", Kind: ast.FunctionProcedure},
		},
	}, "InternalCustomer.cls")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	view, err := BuildProjectExportView(model, scopes)
	if err != nil {
		t.Fatal(err)
	}
	visible := view.Lookup("VisibleCustomer")
	if len(visible) != 1 || visible[0].Kind != ClassSymbol {
		t.Fatalf("VisibleCustomer export = %#v, want one ClassSymbol", visible)
	}
	if hidden := view.Lookup("InternalCustomer"); len(hidden) != 0 {
		t.Fatalf("unexposed class unexpectedly exported: %#v", hidden)
	}
	if members := view.Lookup("DisplayName"); len(members) != 0 {
		t.Fatalf("class instance member was flattened into project exports: %#v", members)
	}
}
