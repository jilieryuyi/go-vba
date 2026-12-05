package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// ByVal copies an object reference, not the referenced instance. Mutating a
// member through the local parameter must affect the shared instance, while
// rebinding the local parameter must leave the caller's variable untouched.
func TestByValObjectParameterSharesInstanceMutationsButNotReferenceRebinding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectClass := &ast.Module{
		Name: "ByValMutableObject",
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
	helper := &ast.Module{
		Name: "ByValObjectMutationHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateThenReleaseLocalReference",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext(
					"value.Value = value.Value + 1: Set value = Nothing",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(objectClass); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As Object\n" +
			"Set target = New ByValMutableObject\n" +
			"target.Value = 41",
	)); err != nil {
		t.Fatalf("initialize caller object: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"MutateThenReleaseLocalReference target",
	)); err != nil {
		t.Fatalf("invoke ByVal object procedure: %v", err)
	}

	target, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller object variable: %v", err)
	}
	if target.Kind() != runtime.ObjectKind {
		t.Fatalf("caller target kind = %s, want Object; ByVal local rebinding leaked", target.Kind())
	}
	value, err := ctx.Evaluate(parseExpressionForContext("target.Value"))
	if err != nil {
		t.Fatalf("read mutated object member: %v", err)
	}
	number, err := value.Int64()
	if err != nil || number != 42 {
		t.Fatalf("caller target.Value = %v, %v; want 42 (shared instance mutation)", value, err)
	}
}
