package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// ByRef forwarding must preserve the caller's nested dynamic-array storage
// through an outer UDT -> inner UDT -> array field path.
func TestByRefNestedUDTArrayFieldMutationWritesBackAcrossFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	leafType := &ast.TypeReference{Name: "ByRefArrayLeaf"}
	containerType := &ast.TypeReference{Name: "ByRefArrayContainer"}
	module := &ast.Module{
		Name: "ByRefNestedUDTArrayWriteback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "ByRefArrayLeaf", Fields: []*ast.VariableDeclarator{
				{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
			}},
			&ast.UserTypeDeclaration{Name: "ByRefArrayContainer", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: leafType},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: containerType},
			}},
			procedure("MutateNestedArrayByRef", ast.SubProcedure, []*ast.Parameter{
				{Name: "record", Type: containerType, Passing: ast.ByRef},
			}, nil, "record.Payload.Values(0) = record.Payload.Values(0) + 10"),
			procedure("ForwardNestedArrayByRef", ast.SubProcedure, []*ast.Parameter{
				{Name: "item", Type: containerType, Passing: ast.ByRef},
			}, nil, "MutateNestedArrayByRef item"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	values, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 0}},
		runtime.Long(0),
	)
	if err != nil {
		t.Fatalf("construct nested array: %v", err)
	}
	if err := values.SetArrayAt([]int64{0}, runtime.Long(7)); err != nil {
		t.Fatalf("initialize nested array: %v", err)
	}
	leaf := runtime.UserDefinedValueWithIdentity(
		"ByRefArrayLeaf", ctx.userTypeIdentity("ByRefArrayLeaf"),
		map[string]runtime.Variant{"Values": values},
	)
	container := runtime.UserDefinedValueWithIdentity(
		"ByRefArrayContainer", ctx.userTypeIdentity("ByRefArrayContainer"),
		map[string]runtime.Variant{"Payload": leaf},
	)
	sourceCell, err := ctx.modules[normalizeIdentifier(module.Name)].variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(container, ast.LetAssignment); err != nil {
		t.Fatalf("initialize source UDT: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ForwardNestedArrayByRef source")); err != nil {
		t.Fatalf("forward ByRef nested array mutation: %v", err)
	}
	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	array, err := payload.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	element, err := array.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := element.Int64(); valueErr != nil || got != 17 {
		t.Fatalf("source.Payload.Values(0) = %v, %v; want 17 after ByRef forwarding", element, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
