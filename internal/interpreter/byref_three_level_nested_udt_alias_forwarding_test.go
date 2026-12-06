package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A nested UDT scalar passed twice ByRef must retain one shared storage
// identity while the aliases are forwarded through multiple procedure frames.
func TestThreeLevelForwardedDuplicateByRefNestedUDTFieldAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ThreeLevelNestedUDTAliasForwarding",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "LeafRecord"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: &ast.TypeReference{Name: "ContainerRecord"}},
			}},
			procedure("MutateAtThirdLevel", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: longType, Passing: ast.ByRef},
				{Name: "right", Type: longType, Passing: ast.ByRef},
			}, nil, "left = left + 1\nright = right + 10"),
			procedure("ForwardAtSecondLevel", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: longType, Passing: ast.ByRef},
				{Name: "right", Type: longType, Passing: ast.ByRef},
			}, nil, "MutateAtThirdLevel left, right"),
			procedure("ForwardAtFirstLevel", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: longType, Passing: ast.ByRef},
				{Name: "right", Type: longType, Passing: ast.ByRef},
			}, nil, "ForwardAtSecondLevel left, right"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	initial := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(0)},
	)
	container := runtime.UserDefinedValueWithIdentity(
		"ContainerRecord", ctx.userTypeIdentity("ContainerRecord"),
		map[string]runtime.Variant{"Payload": initial},
	)
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(container, ast.LetAssignment); err != nil {
		t.Fatalf("initialize source: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"ForwardAtFirstLevel source.Payload.Value, source.Payload.Value",
	)); err != nil {
		t.Fatalf("forward duplicate nested UDT ByRef aliases: %v", err)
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
	if got, valueErr := value.Int64(); valueErr != nil || got != 11 {
		t.Fatalf("source.Payload.Value = %v (%v), want 11 after writes through both forwarded aliases", value, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
