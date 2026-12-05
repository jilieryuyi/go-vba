package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Repeated ByRef arguments must remain aliases even when a ByVal snapshot of
// the same nested UDT field is present in the call.
func TestNestedUDTFieldByRefAliasesRemainLiveBesideByValSnapshot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "NestedUDTFieldMixedAliasSnapshot",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "SnapshotLeaf", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "SnapshotContainer", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "SnapshotLeaf"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: &ast.TypeReference{Name: "SnapshotContainer"}},
				{Name: "observedSnapshot", Type: longType},
			}},
			procedure("MutateMixedNestedAliases", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
				{Name: "snapshot", Type: longType, Passing: ast.ByVal},
			}, nil, "first = first + 1\nsnapshot = snapshot + 100\nobservedSnapshot = snapshot\nsecond = first + second"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	leaf := runtime.UserDefinedValueWithIdentity(
		"SnapshotLeaf", ctx.userTypeIdentity("SnapshotLeaf"),
		map[string]runtime.Variant{"Value": runtime.Long(2)},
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
		t.Fatalf("initialize nested UDT: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"MutateMixedNestedAliases source.Payload.Value, source.Payload.Value, source.Payload.Value",
	)); err != nil {
		t.Fatalf("invoke mixed nested UDT aliases: %v", err)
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
	if got, valueErr := value.Int64(); valueErr != nil || got != 6 {
		t.Fatalf("source.Payload.Value = %v, %v; want 6 after aliased writes", value, valueErr)
	}

	snapshotCell, err := state.variables.findVariable("observedSnapshot")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := snapshotCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if got, snapshotErr := snapshot.Int64(); snapshotErr != nil || got != 102 {
		t.Fatalf("observedSnapshot = %v, %v; want 102 from the isolated ByVal copy", snapshot, snapshotErr)
	}
}
