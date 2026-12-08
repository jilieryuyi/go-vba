package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Property Get follows the same Optional Variant ByRef default rule as Let
// and Set: omitted defaults are local, supplied variables remain aliased.
func TestPropertyGetOptionalByRefVariantDefaultIsLocalAndSuppliedValueAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	module := &ast.Module{
		Name: "OptionalByRefVariantDefaultPropertyGet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{
					Name: "index", Type: variantType, Optional: true,
					Default: parseExpressionForContext("10"), Passing: ast.ByRef,
				}},
				ReturnType: variantType,
				Body: parseStatementsForContext("index = index + 1\nValue = index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefVariantDefaultPropertyGet"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(20)); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatalf("invoke Property Get with omitted Optional Variant default: %v", err)
	}
	if got, convErr := value.Int64(); convErr != nil || got != 11 {
		t.Fatalf("omitted default result = %v (%v), want 11", value, convErr)
	}
	caller, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 20 {
		t.Fatalf("caller index after omitted default = %v (%v), want unchanged 20", caller, convErr)
	}

	value, err = ctx.Evaluate(parseExpressionForContext("item.Value(indexValue)"))
	if err != nil {
		t.Fatalf("invoke Property Get with supplied Optional ByRef Variant: %v", err)
	}
	if got, convErr := value.Int64(); convErr != nil || got != 21 {
		t.Fatalf("supplied ByRef result = %v (%v), want 21", value, convErr)
	}
	caller, err = ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 21 {
		t.Fatalf("caller index after supplied ByRef = %v (%v), want 21", caller, convErr)
	}
}
