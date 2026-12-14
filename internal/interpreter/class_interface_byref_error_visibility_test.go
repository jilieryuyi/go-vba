package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// VBA ByRef parameters alias caller storage. A later procedure error does not
// roll back a valid reference replacement that has already executed.
func TestInterfaceTypedByRefReplacementRemainsVisibleAfterLaterError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IByRefAfterError", Kind: ast.ClassModule}
	first := &ast.Module{
		Name: "FirstByRefAfterError", Kind: ast.ClassModule,
		Implements: []string{"IByRefAfterError"},
	}
	second := &ast.Module{
		Name: "SecondByRefAfterError", Kind: ast.ClassModule,
		Implements: []string{"IByRefAfterError"},
	}
	helper := &ast.Module{
		Name: "ByRefAfterErrorHelpers", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceThenFail",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: "IByRefAfterError", IsObject: true},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = New SecondByRefAfterError\nMissingAfterReplacement"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, first, second}); err != nil {
		t.Fatalf("register interface classes: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As IByRefAfterError\nSet target = New FirstByRefAfterError",
	)); err != nil {
		t.Fatalf("initialize interface variable: %v", err)
	}

	err := ctx.Execute(parseStatementsForContext("ReplaceThenFail target"))
	if err == nil {
		t.Fatal("expected procedure to fail after replacing ByRef target")
	}
	value, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller variable after procedure error: %v", err)
	}
	if value.Kind() != runtime.ObjectKind {
		t.Fatalf("caller variable kind = %s, want Object", value.Kind())
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read retained object: %v", err)
	}
	if got := objectTypeName(t, object); got != "SecondByRefAfterError" {
		t.Fatalf("caller reference = %q, want replacement SecondByRefAfterError despite later error", got)
	}
}
