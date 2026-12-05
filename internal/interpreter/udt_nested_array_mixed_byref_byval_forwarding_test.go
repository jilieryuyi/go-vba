package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A nested UDT containing an array is passed simultaneously as ByRef and
// ByVal, then both parameters are forwarded through another procedure frame.
// The caller must observe only the ByRef mutation.
func TestMixedByRefAndByValNestedUDTArrayForwardingAcrossFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "MixedNestedUDTByRefByValForwarding",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				udtField("Count", "Long"),
				{Name: "Children", Type: udtType("LeafRecord"), IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: udtType("ContainerRecord"),
			}}},
			procedure("MutateInner", ast.SubProcedure, []*ast.Parameter{
				{Name: "target", Passing: ast.ByRef, Type: udtType("ContainerRecord")},
				{Name: "snapshot", Passing: ast.ByVal, Type: udtType("ContainerRecord")},
			}, nil, "target.Count = target.Count + 1: " +
				"target.Children(0).Value = target.Children(0).Value + 1: " +
				"snapshot.Count = snapshot.Count + 100: " +
				"snapshot.Children(0).Value = snapshot.Children(0).Value + 100"),
			procedure("ForwardMixed", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Passing: ast.ByRef, Type: udtType("ContainerRecord")},
				{Name: "copy", Passing: ast.ByVal, Type: udtType("ContainerRecord")},
			}, nil, "MutateInner left, copy"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"source.Count = 10\n" +
			"ReDim source.Children(0 To 0)\n" +
			"source.Children(0).Value = 20\n" +
			"ForwardMixed source, source",
	)); err != nil {
		t.Fatalf("forward mixed nested UDT parameters: %v", err)
	}

	source, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	count, err := source.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := count.Int64(); err != nil || got != 11 {
		t.Fatalf("caller Count = %v, %v; want 11 (ByRef write only)", count, err)
	}
	children, err := source.Field("Children")
	if err != nil {
		t.Fatal(err)
	}
	child, err := children.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, err := child.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 21 {
		t.Fatalf("caller Children(0).Value = %v, %v; want 21 (ByVal nested array mutation must not write back)", value, err)
	}
	assertProcedureFrameRestored(t, ctx)
}

// ByVal must clone nested arrays deeply at the parameter boundary. Mutating a
// nested array element in the callee must not mutate the caller's UDT value.
func TestByValNestedUDTArrayParameterDoesNotShareNestedArrayStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByValNestedUDTArrayStorageIsolation",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Children", Type: udtType("LeafRecord"), IsArray: true},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: udtType("ContainerRecord"),
			}}},
			procedure("MutateCopy", ast.SubProcedure, []*ast.Parameter{{
				Name: "item", Passing: ast.ByVal, Type: udtType("ContainerRecord"),
			}}, nil, "item.Children(0).Value = 99"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim source.Children(0 To 0)\n" +
			"source.Children(0).Value = 7\n" +
			"MutateCopy source",
	)); err != nil {
		t.Fatalf("invoke ByVal nested UDT array procedure: %v", err)
	}
	source, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	children, err := source.Field("Children")
	if err != nil {
		t.Fatal(err)
	}
	child, err := children.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, err := child.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 7 {
		t.Fatalf("caller Children(0).Value = %v, %v; want 7 after ByVal nested mutation", value, err)
	}
	assertProcedureFrameRestored(t, ctx)
}

var _ = runtime.Empty
