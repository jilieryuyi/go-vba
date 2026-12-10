package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Passing one nested UDT value simultaneously ByRef and ByVal must keep the
// writable alias and the isolated snapshot independent, including the dynamic
// array stored one UDT level below the parameter.
func TestNestedUDTDynamicArrayMixedByRefByValKeepsWritebackAndIsolation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	leafType := &ast.TypeReference{Name: "MixedArrayLeaf"}
	containerType := &ast.TypeReference{Name: "MixedArrayContainer"}
	module := &ast.Module{
		Name: "NestedUDTMixedDynamicArrayPassing",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "MixedArrayLeaf", Fields: []*ast.VariableDeclarator{
				{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
			}},
			&ast.UserTypeDeclaration{Name: "MixedArrayContainer", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: leafType},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: containerType},
				{Name: "observed", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("MutateMixedNestedArray", ast.SubProcedure, []*ast.Parameter{
				{Name: "target", Type: containerType, Passing: ast.ByRef},
				{Name: "snapshot", Type: containerType, Passing: ast.ByVal},
			}, nil,
				"target.Payload.Values(0) = target.Payload.Values(0) + 10\n"+
					"snapshot.Payload.Values(0) = snapshot.Payload.Values(0) + 100\n"+
					"observed = snapshot.Payload.Values(0)"),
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
		"MixedArrayLeaf", ctx.userTypeIdentity("MixedArrayLeaf"),
		map[string]runtime.Variant{"Values": values},
	)
	container := runtime.UserDefinedValueWithIdentity(
		"MixedArrayContainer", ctx.userTypeIdentity("MixedArrayContainer"),
		map[string]runtime.Variant{"Payload": leaf},
	)
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(container, ast.LetAssignment); err != nil {
		t.Fatalf("initialize source UDT: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("MutateMixedNestedArray source, source")); err != nil {
		t.Fatalf("invoke mixed ByRef/ByVal procedure: %v", err)
	}
	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	storedArray, err := payload.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	storedElement, err := storedArray.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := storedElement.Int64(); valueErr != nil || got != 17 {
		t.Fatalf("caller nested array element = %v, %v; want 17 (ByRef write-through only)", storedElement, valueErr)
	}

	observedCell, err := state.variables.findVariable("observed")
	if err != nil {
		t.Fatal(err)
	}
	observed, err := observedCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := observed.Int64(); valueErr != nil || got != 107 {
		t.Fatalf("callee snapshot observation = %v, %v; want 107", observed, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
