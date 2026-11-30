package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
)

func propertyParameter(name, typeName string) *ast.Parameter {
	return &ast.Parameter{Name: name, Type: &ast.TypeReference{Name: typeName}, Passing: ast.ByRef}
}

func TestDiagnosePropertySignaturesAcceptsMatchingAccessors(t *testing.T) {
	module := &ast.Module{Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{
			Name: "Item", Kind: ast.PropertyGetProcedure,
			Parameters: []*ast.Parameter{propertyParameter("index", "Long")},
			ReturnType: &ast.TypeReference{Name: "String"},
		},
		&ast.ProcedureDeclaration{
			Name: "Item", Kind: ast.PropertyLetProcedure,
			Parameters: []*ast.Parameter{
				propertyParameter("index", "Long"),
				propertyParameter("value", "String"),
			},
		},
	}}
	if diagnostics := DiagnosePropertySignatures(module); len(diagnostics) != 0 {
		t.Fatalf("matching property accessors produced diagnostics: %#v", diagnostics)
	}
}

func TestDiagnosePropertySignaturesReportsParameterAndValueMismatches(t *testing.T) {
	tests := []struct {
		name string
		get  *ast.ProcedureDeclaration
		set  *ast.ProcedureDeclaration
		code string
	}{
		{
			name: "index count",
			get: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyGetProcedure,
				Parameters: []*ast.Parameter{propertyParameter("row", "Long")},
				ReturnType: &ast.TypeReference{Name: "String"},
			},
			set: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyLetProcedure,
				Parameters: []*ast.Parameter{propertyParameter("value", "String")},
			},
			code: "SEM017",
		},
		{
			name: "index type",
			get: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyGetProcedure,
				Parameters: []*ast.Parameter{propertyParameter("row", "Long")},
				ReturnType: &ast.TypeReference{Name: "String"},
			},
			set: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyLetProcedure,
				Parameters: []*ast.Parameter{
					propertyParameter("row", "String"),
					propertyParameter("value", "String"),
				},
			},
			code: "SEM018",
		},
		{
			name: "value type",
			get: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyGetProcedure,
				ReturnType: &ast.TypeReference{Name: "String"},
			},
			set: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertySetProcedure,
				Parameters: []*ast.Parameter{propertyParameter("value", "Object")},
			},
			code: "SEM019",
		},
		{
			name: "missing value",
			get: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyGetProcedure,
				ReturnType: &ast.TypeReference{Name: "String"},
			},
			set: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyLetProcedure,
			},
			code: "SEM017",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			module := &ast.Module{Declarations: []ast.Declaration{tc.get, tc.set}}
			diagnostics := DiagnosePropertySignatures(module)
			if len(diagnostics) != 1 || diagnostics[0].Code != tc.code {
				t.Fatalf("diagnostics = %#v, want one %s", diagnostics, tc.code)
			}
		})
	}
}

func TestAnalyzeProjectSemanticsIncludesPropertySignatureDiagnostics(t *testing.T) {
	model, _ := project.New("Properties")
	_, err := model.AddModule(&ast.Module{
		Name: "Main", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Name: "Value", Kind: ast.PropertyGetProcedure,
				ReturnType: &ast.TypeReference{Name: "Long"},
			},
			&ast.ProcedureDeclaration{
				Name: "Value", Kind: ast.PropertyLetProcedure,
				Parameters: []*ast.Parameter{propertyParameter("value", "String")},
			},
		},
	}, "Main.cls")
	if err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Diagnostics) != 1 || analysis.Diagnostics[0].Code != "SEM019" {
		t.Fatalf("diagnostics = %#v, want one SEM019", analysis.Diagnostics)
	}
}
