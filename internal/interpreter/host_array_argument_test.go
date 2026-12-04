package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestValidateHostArrayArgumentMetadataForVariantParameter(t *testing.T) {
	context := &EvaluationContext{}
	parameter := &ast.Parameter{
		Name: "values",
		Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
		IsArray: true,
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: []runtime.ArrayBound{{Lower: -1, Upper: 3}, {Lower: 1, Upper: 2}},
	}
	if err := context.validateHostArrayArgumentMetadata(parameter, metadata); err != nil {
		t.Fatalf("valid dynamic Variant array metadata rejected: %v", err)
	}
}

func TestValidateHostArrayArgumentMetadataRejectsNonArrayParameter(t *testing.T) {
	context := &EvaluationContext{}
	parameter := &ast.Parameter{Name: "value", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}}
	err := context.validateHostArrayArgumentMetadata(parameter, runtime.ArrayArgumentMetadata{ElementDefault: runtime.Empty()})
	if err == nil {
		t.Fatal("expected non-array parameter rejection")
	}
}

func TestValidateHostArrayArgumentMetadataChecksDeclaredRank(t *testing.T) {
	context := &EvaluationContext{}
	parameter := &ast.Parameter{
		Name: "values",
		Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
		IsArray: true,
		Dimensions: []*ast.ArrayBound{
			{Lower: nil, Upper: nil},
			{Lower: nil, Upper: nil},
		},
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 4}},
		Fixed: true,
	}
	if err := context.validateHostArrayArgumentMetadata(parameter, metadata); err == nil {
		t.Fatal("expected array rank mismatch")
	}
}

func TestValidateHostArrayArgumentMetadataRejectsFixedArrayForDynamicParameter(t *testing.T) {
	context := &EvaluationContext{}
	parameter := &ast.Parameter{
		Name: "values",
		Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
		IsArray: true,
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Fixed: true,
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 4}},
	}
	if err := context.validateHostArrayArgumentMetadata(parameter, metadata); err == nil {
		t.Fatal("expected fixed/dynamic declaration mismatch")
	}
}
