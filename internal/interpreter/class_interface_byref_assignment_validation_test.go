package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A failed assignment inside a ByRef procedure must not leak an invalid
// concrete object into the caller's interface-typed variable.
func TestInterfaceTypedByRefRejectsNonImplementingReplacementWithoutWriteback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IByRefTarget", Kind: ast.ClassModule}
	valid := &ast.Module{
		Name: "ValidByRefTarget", Kind: ast.ClassModule,
		Implements: []string{"IByRefTarget"},
	}
	unrelated := &ast.Module{Name: "UnrelatedByRefTarget", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, valid, unrelated}); err != nil {
		t.Fatalf("register interface fixtures: %v", err)
	}

	helper := &ast.Module{
		Name: "InterfaceByRefFailureHelpers", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceWithUnrelated",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: "IByRefTarget", IsObject: true},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = New UnrelatedByRefTarget"),
			},
		},
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As IByRefTarget\nSet target = New ValidByRefTarget",
	)); err != nil {
		t.Fatalf("initialize caller interface variable: %v", err)
	}

	err := ctx.Execute(parseStatementsForContext("ReplaceWithUnrelated target"))
	if err == nil {
		t.Fatal("ByRef procedure accepted a non-implementing replacement")
	}

	value, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller variable after failed ByRef call: %v", err)
	}
	if value.Kind() != runtime.ObjectKind {
		t.Fatalf("caller variable kind = %s, want Object", value.Kind())
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read retained object: %v", err)
	}
	if got := objectTypeName(t, object); got != "ValidByRefTarget" {
		t.Fatalf("failed ByRef call changed caller reference to %q", got)
	}
}
