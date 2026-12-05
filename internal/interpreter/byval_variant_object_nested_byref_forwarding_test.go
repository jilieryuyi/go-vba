package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A Variant containing an object reference is copied as a Variant value for
// ByVal, while the referenced object remains shared. Forwarding the local
// Variant slot ByRef must not let a nested Nothing assignment clear the caller.
func TestNestedByRefRebindingOfForwardedByValVariantObjectKeepsCallerReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectClass := &ast.Module{
		Name: "ByValVariantObject",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{{
					Name: "Value",
					Type: &ast.TypeReference{Name: "Long"},
				}},
			},
		},
	}
	variantParameter := func(name string, passing ast.PassingMode) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Passing: passing,
		}
	}
	helpers := &ast.Module{
		Name: "ByValVariantObjectHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateAndClearVariantByRef",
				Parameters: []*ast.Parameter{variantParameter("value", ast.ByRef)},
				Body: parseStatementsForContext("value.Value = value.Value + 1: Set value = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardVariantByVal",
				Parameters: []*ast.Parameter{
					variantParameter("value", ast.ByVal),
					{Name: "wasCleared", Type: &ast.TypeReference{Name: "Boolean"}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"MutateAndClearVariantByRef value\n" +
						"If value Is Nothing Then\n" +
						"    wasCleared = True\n" +
						"Else\n" +
						"    wasCleared = False\n" +
						"End If",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(objectClass); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register helpers: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim payload As Variant\n" +
			"Dim wasCleared As Boolean\n" +
			"Set payload = New ByValVariantObject\n" +
			"payload.Value = 41",
	)); err != nil {
		t.Fatalf("initialize caller Variant object: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardVariantByVal payload, wasCleared")); err != nil {
		t.Fatalf("forward ByVal Variant slot to nested ByRef: %v", err)
	}

	cleared, err := ctx.Evaluate(parseExpressionForContext("wasCleared"))
	if err != nil {
		t.Fatalf("read outer Variant slot result: %v", err)
	}
	if got, boolErr := cleared.Bool(); boolErr != nil || !got {
		t.Fatalf("outer Variant slot cleared = %v, %v; want True", got, boolErr)
	}

	payload, err := ctx.Evaluate(parseExpressionForContext("payload"))
	if err != nil {
		t.Fatalf("read caller Variant: %v", err)
	}
	if payload.Kind() != runtime.ObjectKind {
		t.Fatalf("caller payload kind = %s; want Object reference retained by Variant", payload.Kind())
	}
	value, err := ctx.Evaluate(parseExpressionForContext("payload.Value"))
	if err != nil {
		t.Fatalf("read shared object member through caller Variant: %v", err)
	}
	if number, numberErr := value.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("caller payload.Value = %v, %v; want 42 (shared object mutation, isolated Variant slot)", value, numberErr)
	}
}
