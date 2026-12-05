package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// ByVal UDT parameters must receive an independent value snapshot: mutating a
// nested field in the callee must not mutate the caller's UDT storage.
func TestByValUDTParameterNestedFieldMutationDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	containerType := &ast.TypeReference{Name: "SnapshotContainer"}
	module := &ast.Module{
		Name: "ByValUDTNestedFieldIsolation",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "SnapshotLeaf", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "SnapshotContainer", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "SnapshotLeaf"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: containerType},
				{Name: "observed", Type: longType},
			}},
			procedure("MutateSnapshot", ast.SubProcedure, []*ast.Parameter{
				{Name: "record", Type: containerType, Passing: ast.ByVal},
			}, nil, "record.Payload.Value = record.Payload.Value + 100\nobserved = record.Payload.Value"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	leaf := runtime.UserDefinedValueWithIdentity(
		"SnapshotLeaf", ctx.userTypeIdentity("SnapshotLeaf"),
		map[string]runtime.Variant{"Value": runtime.Long(7)},
	)
	container := runtime.UserDefinedValueWithIdentity(
		"SnapshotContainer", ctx.userTypeIdentity("SnapshotContainer"),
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

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("MutateSnapshot source")); err != nil {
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
	value, err := payload.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 7 {
		t.Fatalf("source.Payload.Value = %v, %v; want caller value 7 unchanged", value, valueErr)
	}

	observedCell, err := state.variables.findVariable("observed")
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
}
