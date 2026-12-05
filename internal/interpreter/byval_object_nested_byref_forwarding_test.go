package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A ByVal parameter owns a local reference slot. Forwarding that local slot
// ByRef must alias the local slot, not the original caller's variable.
func TestNestedByRefRebindingOfForwardedByValObjectKeepsCallerReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectClass := &ast.Module{
		Name: "ByValForwardedToByRefObject",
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
	objectParameter := func(name string, passing ast.ParameterPassingMode) *ast.Parameter {
		return &ast.Parameter{
			Name: name,
			Type: &ast.TypeReference{Name: "Object", IsObject: true},
			Passing: passing,
		}
	}
	helpers := &ast.Module{
		Name: "ByValForwardedToByRefHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ClearByRef",
				Parameters: []*ast.Parameter{objectParameter("value", ast.ByRef)},
				Body: parseStatementsForContext("Set value = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardByVal",
				Parameters: []*ast.Parameter{objectParameter("value", ast.ByVal)},
				Body: parseStatementsForContext(
					"ClearByRef value: value.Value = value.Value + 1",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(objectClass); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	if err := ctx.RegisterModule(helpers); err != nil {
		t.Fatalf("register helper module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As Object\n" +
			"Set target = New ByValForwardedToByRefObject\n" +
			"target.Value = 41",
	)); err != nil {
		t.Fatalf("initialize caller object: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardByVal target")); err != nil {
		t.Fatalf("forward ByVal local slot to nested ByRef procedure: %v", err)
	}

	target, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller reference: %v", err)
	}
	if target.Kind() != runtime.ObjectKind {
		t.Fatalf("caller target kind = %s, want Object; nested ByRef rebinding escaped the ByVal frame", target.Kind())
	}
	value, err := ctx.Evaluate(parseExpressionForContext("target.Value"))
	if err != nil {
		t.Fatalf("read shared object member: %v", err)
	}
	if number, numberErr := value.Int64(); numberErr != nil || number != 42 {
		t.Fatalf("caller target.Value = %v, %v; want 42 after outer mutation", value, numberErr)
	}
}
