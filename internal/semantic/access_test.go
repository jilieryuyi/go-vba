package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
)

func TestEffectiveAccessUsesVBADeclarationDefaults(t *testing.T) {
	cases := []struct {
		name       string
		moduleKind ast.ModuleKind
		decl       ast.Declaration
		want       ast.AccessModifier
	}{
		{"module variable defaults private", ast.StandardModule, &ast.VariableDeclaration{}, ast.PrivateAccess},
		{"class variable defaults private", ast.ClassModule, &ast.VariableDeclaration{}, ast.PrivateAccess},
		{"module constant defaults private", ast.StandardModule, &ast.ConstantDeclaration{}, ast.PrivateAccess},
		{"procedure defaults public", ast.StandardModule, &ast.ProcedureDeclaration{}, ast.PublicAccess},
		{"class procedure defaults public", ast.ClassModule, &ast.ProcedureDeclaration{}, ast.PublicAccess},
		{"enum defaults public", ast.StandardModule, &ast.EnumDeclaration{}, ast.PublicAccess},
		{"UDT defaults public", ast.StandardModule, &ast.UserTypeDeclaration{}, ast.PublicAccess},
		{"event defaults public", ast.ClassModule, &ast.EventDeclaration{}, ast.PublicAccess},
		{"explicit private is retained", ast.StandardModule, &ast.ProcedureDeclaration{Access: ast.PrivateAccess}, ast.PrivateAccess},
		{"explicit friend is retained", ast.ClassModule, &ast.ProcedureDeclaration{Access: ast.FriendAccess}, ast.FriendAccess},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := EffectiveAccess(tc.moduleKind, tc.decl); got != tc.want {
				t.Fatalf("EffectiveAccess() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDiagnoseDeclarationAccessRestrictsFriend(t *testing.T) {
	cases := []struct {
		name    string
		module  *ast.Module
		wantErr int
	}{
		{
			name: "friend procedure in class module",
			module: &ast.Module{Kind: ast.ClassModule, Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Access: ast.FriendAccess, Name: "Internal"},
			}},
		},
		{
			name: "friend procedure in form module",
			module: &ast.Module{Kind: ast.FormModule, Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Access: ast.FriendAccess, Name: "Internal"},
			}},
		},
		{
			name: "friend procedure in standard module",
			module: &ast.Module{Kind: ast.StandardModule, Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Access: ast.FriendAccess, Name: "Internal"},
			}},
			wantErr: 1,
		},
		{
			name: "friend variable in class module",
			module: &ast.Module{Kind: ast.ClassModule, Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Access: ast.FriendAccess, Variables: []*ast.VariableDeclarator{{Name: "Internal"}}},
			}},
			wantErr: 1,
		},
		{
			name: "friend constant in class module",
			module: &ast.Module{Kind: ast.ClassModule, Declarations: []ast.Declaration{
				&ast.ConstantDeclaration{Access: ast.FriendAccess, Name: "Internal"},
			}},
			wantErr: 1,
		},
		{
			name: "public constant in class module",
			module: &ast.Module{Kind: ast.ClassModule, Declarations: []ast.Declaration{
				&ast.ConstantDeclaration{Access: ast.PublicAccess, Name: "Visible"},
			}},
			wantErr: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DiagnoseDeclarationAccess(tc.module)
			if len(got) != tc.wantErr {
				t.Fatalf("diagnostics = %d, want %d: %#v", len(got), tc.wantErr, got)
			}
			for _, diagnostic := range got {
				if diagnostic.Code != "SEM008" && diagnostic.Code != "SEM009" {
					t.Fatalf("unexpected diagnostic code = %q", diagnostic.Code)
				}
			}
		})
	}
}

func TestDefaultAccessAffectsCrossModuleResolution(t *testing.T) {
	model, _ := project.New("Access")
	_, _ = model.AddModule(&ast.Module{
		Name: "Library",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Name: "ImplicitPublic"},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "ImplicitPrivate"}}},
			&ast.ConstantDeclaration{Name: "PrivateConstant"},
		},
	}, "")
	_, _ = model.AddModule(&ast.Module{Name: "Client", Kind: ast.StandardModule}, "")
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	if symbol, err := scopes.ResolveUnqualified("Client", "ImplicitPublic"); err != nil || symbol == nil || symbol.Access != ast.PublicAccess {
		t.Fatalf("default-public procedure = %#v, %v", symbol, err)
	}
	for _, name := range []string{"ImplicitPrivate", "PrivateConstant"} {
		if symbol, err := scopes.ResolveUnqualified("Client", name); err != nil || symbol != nil {
			t.Errorf("default-private %s resolved as %#v, %v", name, symbol, err)
		}
	}
}

func TestAnalyzeProjectSemanticsReportsInvalidFriend(t *testing.T) {
	model, _ := project.New("Access")
	_, _ = model.AddModule(&ast.Module{
		Name: "Standard",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Access: ast.FriendAccess, Name: "NotAllowed"},
		},
	}, "")
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Diagnostics) != 1 || analysis.Diagnostics[0].Code != "SEM008" {
		t.Fatalf("diagnostics = %#v, want one SEM008", analysis.Diagnostics)
	}
}

func TestDiagnosePropertyAccessorsRequireMatchingAccess(t *testing.T) {
	module := &ast.Module{
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{NodeBase: ast.NodeBase{Span: testSpan()}, Kind: ast.PropertyGetProcedure, Name: "Value"},
			&ast.ProcedureDeclaration{NodeBase: ast.NodeBase{Span: testSpan()}, Kind: ast.PropertyLetProcedure, Name: "Value", Access: ast.PrivateAccess},
			&ast.ProcedureDeclaration{NodeBase: ast.NodeBase{Span: testSpan()}, Kind: ast.PropertySetProcedure, Name: "Other", Access: ast.PrivateAccess},
		},
	}
	diagnostics := DiagnoseDeclarationAccess(module)
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics = %#v, want one SEM010", diagnostics)
	}
	if diagnostics[0].Code != "SEM010" {
		t.Fatalf("diagnostic code = %q, want SEM010", diagnostics[0].Code)
	}
}

func TestDiagnosePropertyAccessorsAcceptDefaultAndExplicitPublic(t *testing.T) {
	module := &ast.Module{
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Value"},
			&ast.ProcedureDeclaration{Kind: ast.PropertyLetProcedure, Name: "Value", Access: ast.PublicAccess},
		},
	}
	if diagnostics := DiagnoseDeclarationAccess(module); len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %#v, want none", diagnostics)
	}
}

func TestDiagnosePropertyAccessorsPreservesDeclarationOrder(t *testing.T) {
	module := &ast.Module{
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{NodeBase: ast.NodeBase{Span: testSpan()}, Kind: ast.PropertyGetProcedure, Name: "Zulu"},
			&ast.ProcedureDeclaration{NodeBase: ast.NodeBase{Span: testSpan()}, Kind: ast.PropertyLetProcedure, Name: "Zulu", Access: ast.PrivateAccess},
			&ast.ProcedureDeclaration{NodeBase: ast.NodeBase{Span: testSpan()}, Kind: ast.PropertyGetProcedure, Name: "Alpha"},
			&ast.ProcedureDeclaration{NodeBase: ast.NodeBase{Span: testSpan()}, Kind: ast.PropertyLetProcedure, Name: "Alpha", Access: ast.PrivateAccess},
		},
	}
	diagnostics := DiagnoseDeclarationAccess(module)
	if len(diagnostics) != 2 {
		t.Fatalf("diagnostics = %#v, want two SEM010 diagnostics", diagnostics)
	}
	if diagnostics[0].Message != "Property Get/Let/Set access levels must match: Zulu" ||
		diagnostics[1].Message != "Property Get/Let/Set access levels must match: Alpha" {
		t.Fatalf("diagnostics are not in declaration order: %#v", diagnostics)
	}
}

func TestAnalyzeProjectSemanticsIncludesPropertyAccessDiagnostics(t *testing.T) {
	model, _ := project.New("PropertyAccess")
	_, _ = model.AddModule(&ast.Module{
		Name: "Widget",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Value"},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Value", Access: ast.PrivateAccess,
				Parameters: []*ast.Parameter{{Name: "value"}},
			},
		},
	}, "")
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Diagnostics) != 1 || analysis.Diagnostics[0].Code != "SEM010" {
		t.Fatalf("diagnostics = %#v, want one SEM010", analysis.Diagnostics)
	}
}
