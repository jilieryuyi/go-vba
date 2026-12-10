package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A ByVal UDT snapshot must recursively isolate dynamic arrays nested inside
// another UDT. Scalar-only nested-field tests do not exercise array storage
// replacement and element mutation through the staged UDT copy.
func TestByValUDTParameterNestedArrayFieldMutationDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	leafType := &ast.TypeReference{Name: "SnapshotArrayLeaf"}
	containerType := &ast.TypeReference{Name: "SnapshotArrayContainer"}
	module := &ast.Module{
		Name: "ByValUDTNestedArrayFieldIsolation",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "SnapshotArrayLeaf", Fields: []*ast.VariableDeclarator{
				{Name: "Values", Type: longType, IsArray: true},
			}},
			&ast.UserTypeDeclaration{Name: "SnapshotArrayContainer", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: leafType},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: containerType},
				{Name: "observed", Type: longType},
			}},
			procedure("MutateNestedArraySnapshot", ast.SubProcedure, []*ast.Parameter{
				{Name: "record", Type: containerType, Passing: ast.ByVal},
			}, nil, "record.Payload.Values(0) = record.Payload.Values(0) + 100\nobserved = record.Payload.Values(0)"),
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
		"SnapshotArrayLeaf", ctx.userTypeIdentity("SnapshotArrayLeaf"),
		map[string]runtime.Variant{"Values": values},
	)
	container := runtime.UserDefinedValueWithIdentity(
		"SnapshotArrayContainer", ctx.userTypeIdentity("SnapshotArrayContainer"),
		map[string]runtime.Variant{"Payload": leaf},
	)
	sourceCell, err := ctx.modules[normalizeIdentifier(module.Name)].variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(container, ast.LetAssignment); err != nil {
		t.Fatalf("initialize source UDT: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("MutateNestedArraySnapshot source")); err != nil {
		t.Fatalf("invoke ByVal UDT mutator: %v", err)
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
	if got, valueErr := storedElement.Int64(); valueErr != nil || got != 7 {
		t.Fatalf("source.Payload.Values(0) = %v, %v; want caller value 7 unchanged", storedElement, valueErr)
	}

	observedCell, err := ctx.modules[normalizeIdentifier(module.Name)].variables.findVariable("observed")
	if err != nil {
		t.Fatal(err)
	}
	observed, err := observedCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if got, observedErr := observed.Int64(); observedErr != nil || got != 107 {
		t.Fatalf("observed = %v, %v; want callee-local snapshot value 107", observed, observedErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
