package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Passing the same object variable as both ByVal and ByRef must create two
// different parameter-storage contracts: rebinding the ByVal slot is local,
// while the ByRef slot remains an alias to the caller's variable.
func TestStandardProcedureMixedByValByRefObjectArgumentsKeepSlotsIndependent(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectClass := &ast.Module{
		Name: "MixedPassingObject",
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
	module := &ast.Module{
		Name: "MixedObjectArgumentHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ReleaseLocalAndMutateAlias",
				Parameters: []*ast.Parameter{
					{
						Name: "localCopy",
						Type: &ast.TypeReference{Name: "Object", IsObject: true},
						Passing: ast.ByVal,
					},
					{
						Name: "callerAlias",
						Type: &ast.TypeReference{Name: "Object", IsObject: true},
						Passing: ast.ByRef,
					},
				},
				Body: parseStatementsForContext(
					"Set localCopy = Nothing: callerAlias.Value = callerAlias.Value + 1",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(objectClass); err != nil {
		t.Fatalf("register object class: %v", err)
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register helper module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As Object\n" +
			"Set target = New MixedPassingObject\n" +
			"target.Value = 70",
	)); err != nil {
		t.Fatalf("initialize caller object: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"ReleaseLocalAndMutateAlias target, target",
	)); err != nil {
		t.Fatalf("invoke mixed ByVal/ByRef procedure: %v", err)
	}

	target, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller reference: %v", err)
	}
	if target.Kind() != runtime.ObjectKind {
		t.Fatalf("caller target kind = %s, want Object; ByVal rebinding leaked into caller", target.Kind())
	}
	value, err := ctx.Evaluate(parseExpressionForContext("target.Value"))
	if err != nil {
		t.Fatalf("read shared object member: %v", err)
	}
	if number, numberErr := value.Int64(); numberErr != nil || number != 71 {
		t.Fatalf("caller target.Value = %v, %v; want 71 after mutation through the ByRef alias", value, numberErr)
	}
}
