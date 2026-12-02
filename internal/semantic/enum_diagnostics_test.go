package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/source"
)

func enumTestScope(t *testing.T, declaration *ast.EnumDeclaration) *Scope {
	t.Helper()
	scope := NewScope("M", ModuleScope, nil)
	RegisterVBABuiltins(scope)
	if err := scope.Declare(&Symbol{Name: declaration.Name, Kind: EnumSymbol, Node: declaration}); err != nil {
		t.Fatal(err)
	}
	for _, member := range declaration.Members {
		if member == nil {
			continue
		}
		if err := scope.Declare(&Symbol{Name: member.Name, Kind: EnumMemberSymbol, Node: member, ContainerName: declaration.Name}); err != nil {
			t.Fatal(err)
		}
	}
	return scope
}

func TestDiagnoseEnumValuesUsesLongRangeAndImplicitOrdinal(t *testing.T) {
	declaration := &ast.EnumDeclaration{Name: "Limits", Members: []*ast.EnumMember{
		{Name: "First"},
		{Name: "AtMax", Value: parseConstantTestExpression(t, "2147483647")},
		{Name: "PastMax"},
		{Name: "AtMin", Value: parseConstantTestExpression(t, "-2147483648")},
		{Name: "BelowMin", Value: parseConstantTestExpression(t, "-2147483649")},
		{Name: "Fraction", Value: parseConstantTestExpression(t, "1.5")},
		{Name: "Text", Value: parseConstantTestExpression(t, "\"1\"")},
	}}
	scope := enumTestScope(t, declaration)
	diagnostics := DiagnoseEnumValues(declaration, scope)
	if len(diagnostics) != 4 {
		t.Fatalf("diagnostics = %+v, want four invalid enum values", diagnostics)
	}
	for _, diagnostic := range diagnostics {
		if diagnostic.Code != "SEM029" {
			t.Fatalf("diagnostic = %+v, want SEM029", diagnostic)
		}
	}
	if diagnostics[0].Span != declaration.Members[2].GetSpan() ||
		diagnostics[1].Span != declaration.Members[4].GetSpan() ||
		diagnostics[2].Span != declaration.Members[5].GetSpan() ||
		diagnostics[3].Span != declaration.Members[6].GetSpan() {
		t.Fatalf("diagnostics should point to overflowing/fractional members: %+v", diagnostics)
	}
}

func TestDiagnoseEnumValuesRejectsQualifiedMemberCycles(t *testing.T) {
	declaration := &ast.EnumDeclaration{Name: "Mode", Members: []*ast.EnumMember{
		{Name: "A", Value: parseConstantTestExpression(t, "Mode.B")},
		{Name: "B", Value: parseConstantTestExpression(t, "Mode.A")},
	}}
	scope := enumTestScope(t, declaration)
	diagnostics := DiagnoseEnumValues(declaration, scope)
	if len(diagnostics) != 2 {
		t.Fatalf("diagnostics = %+v, want both cyclic members rejected", diagnostics)
	}
}

func TestAnalyzeProjectSemanticsDiagnosesInvalidEnumValue(t *testing.T) {
	model, err := project.New("EnumValidation")
	if err != nil {
		t.Fatal(err)
	}
	span := source.Span{Start: source.Position{Line: 4, Column: 1}, End: source.Position{Line: 4, Column: 12}}
	_, err = model.AddModule(&ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{NodeBase: ast.NodeBase{Span: span}, Name: "BadEnum", Members: []*ast.EnumMember{
				{NodeBase: ast.NodeBase{Span: span}, Name: "TooLarge", Value: parseConstantTestExpression(t, "2147483648")},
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
	if len(analysis.Diagnostics) != 1 || analysis.Diagnostics[0].Code != "SEM029" || analysis.Diagnostics[0].Span != span {
		t.Fatalf("diagnostics = %+v, want SEM029 at enum member span", analysis.Diagnostics)
	}
}
