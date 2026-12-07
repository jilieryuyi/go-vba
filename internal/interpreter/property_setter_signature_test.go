package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestValidatePropertySetterSignature(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}

	tests := []struct {
		name       string
		procedure  *ast.ProcedureDeclaration
		wantError  bool
		wantIndexes int
	}{
		{
			name: "valid scalar setter",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
			wantIndexes: 1,
		},
		{
			name: "valid optional Variant index",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Passing: ast.ByVal, Optional: true},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
			},
			wantIndexes: 1,
		},
		{
			name: "required index follows Optional index",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "optionalIndex", Type: variantType, Passing: ast.ByVal, Optional: true},
					{Name: "requiredIndex", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
			wantError: true,
		},
		{
			name: "ParamArray index is not supported",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "indices", Type: variantType, Passing: ast.ByVal, ParamArray: true},
					{Name: "newValue", Type: variantType, Passing: ast.ByVal},
				},
			},
			wantError: true,
		},
		{
			name: "invalid value passing mode",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: variantType, Passing: ast.PassingMode(2)},
				},
			},
			wantError: true,
		},
		{
			name: "Optional value parameter",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: longType, Passing: ast.ByVal, Optional: true},
				},
			},
			wantError: true,
		},
		{
			name: "ByVal array value parameter",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: longType, Passing: ast.ByVal, IsArray: true},
				},
			},
			wantError: true,
		},
		{
			name: "empty value parameter name",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: " ", Type: longType, Passing: ast.ByVal},
				},
			},
			wantError: true,
		},
		{
			name: "default expression on required value parameter",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: longType, Passing: ast.ByVal, Default: parseExpressionForContext("1")},
				},
			},
			wantError: true,
		},
		{
			name: "wrong procedure kind",
			procedure: &ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "NotASetter",
				Parameters: []*ast.Parameter{
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
			},
			wantError: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			indexes, value, err := validatePropertySetterSignature(test.procedure)
			if (err != nil) != test.wantError {
				t.Fatalf("validatePropertySetterSignature() error = %v, wantError %v", err, test.wantError)
			}
			if test.wantError {
				return
			}
			if len(indexes) != test.wantIndexes {
				t.Fatalf("index parameter count = %d, want %d", len(indexes), test.wantIndexes)
			}
			if value == nil || value.Name != "newValue" {
				t.Fatalf("value parameter = %#v, want newValue", value)
			}
		})
	}
}

func TestValidatePropertySetterSignatureRejectsNilAndMissingValue(t *testing.T) {
	if _, _, err := validatePropertySetterSignature(nil); err == nil {
		t.Fatal("expected nil setter to be rejected")
	}
	if _, _, err := validatePropertySetterSignature(&ast.ProcedureDeclaration{
		Kind: ast.PropertySetProcedure,
		Name: "Empty",
	}); err == nil {
		t.Fatal("expected setter without a value parameter to be rejected")
	}
}


func TestValidatePropertySetterSignatureRejectsDuplicateIndexAndValueName(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.PropertyLetProcedure,
		Name: "Item",
		Parameters: []*ast.Parameter{
			{Name: "index", Type: longType, Passing: ast.ByVal},
			{Name: "INDEX", Type: longType, Passing: ast.ByVal},
		},
	}
	if _, _, err := validatePropertySetterSignature(procedure); err == nil {
		t.Fatal("expected duplicate index/value parameter name to be rejected")
	}
}
