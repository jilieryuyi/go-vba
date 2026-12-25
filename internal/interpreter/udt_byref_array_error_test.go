package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A Variant field in a UDT can carry a UDT array through multiple ByRef
// procedure frames. If the innermost frame writes one valid element and then
// indexes past the upper bound, the completed write must remain visible,
// Err must report Subscript out of range, and the caller frame must be restored.
func TestByRefVariantUDTArrayMutationSurvivesForwardedSubscriptError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	module := &ast.Module{
		Name: "ByRefVariantUDTSubscriptError",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: variantType},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: &ast.TypeReference{Name: "ContainerRecord"},
			}}},
			procedure("InnerMutateThenIndexPastEnd", ast.SubProcedure, []*ast.Parameter{{
				Name: "payload", Passing: ast.ByRef, Type: variantType,
			}}, nil, "payload(0).Value = 888\npayload(1).Value = 999"),
			procedure("ForwardPayload", ast.SubProcedure, []*ast.Parameter{{
				Name: "payload", Passing: ast.ByRef, Type: variantType,
			}}, nil, "InnerMutateThenIndexPastEnd payload"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	leaf := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(20)},
	)
	payload, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, leaf)
	if err != nil {
		t.Fatal(err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	source, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if err := source.SetField("Payload", payload); err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(source, ast.LetAssignment); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"On Error Resume Next\nForwardPayload source.Payload\n" +
			"source.Payload(0).Value = source.Payload(0).Value + 1",
	)
	if err := ctx.ExecuteModule(module.Name, program); err != nil {
		t.Fatalf("caller Resume Next should handle forwarded subscript error: %v", err)
	}

	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	storedPayload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	storedLeaf, err := storedPayload.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	storedValue, err := storedLeaf.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := storedValue.Int64(); err != nil || got != 889 {
		t.Fatalf("caller Variant UDT array element = %d, %v; want 889 after partial write and caller continuation", got, err)
	}

	assertErrMetadata(t, ctx, 9, "Subscript out of range", "InnerMutateThenIndexPastEnd")
	assertProcedureFrameRestored(t, ctx)
}
