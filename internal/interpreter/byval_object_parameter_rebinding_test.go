package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// ByVal object parameters copy the object reference into a local parameter
// slot. Rebinding that slot must not replace the caller's reference.
func TestByValObjectParameterRebindingDoesNotReplaceCallerReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "IByValObject", Kind: ast.ClassModule}
	original := &ast.Module{Name: "ByValOriginalObject", Kind: ast.ClassModule, Implements: []string{"IByValObject"}}
	replacement := &ast.Module{Name: "ByValReplacementObject", Kind: ast.ClassModule, Implements: []string{"IByValObject"}}
	helper := &ast.Module{
		Name: "ByValObjectParameterHelpers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "RebindLocalObject",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "IByValObject", IsObject: true},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("Set value = New ByValReplacementObject"),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, original, replacement}); err != nil {
		t.Fatalf("register classes: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As IByValObject\n" +
			"Set target = New ByValOriginalObject",
	)); err != nil {
		t.Fatalf("initialize caller object: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("RebindLocalObject target")); err != nil {
		t.Fatalf("invoke ByVal object procedure: %v", err)
	}

	got, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller object variable: %v", err)
	}
	if got.Kind() != runtime.ObjectKind {
		t.Fatalf("caller variable kind = %s, want Object", got.Kind())
	}
	object, err := got.Object()
	if err != nil {
		t.Fatalf("read caller object: %v", err)
	}
	// A variable declared As IByValObject holds an interface projection. The
	// projection forwards the concrete instance's VBA type name.
	typed, ok := object.(runtime.ObjectTypeProvider)
	if !ok {
		t.Fatalf("caller object type = %T, want a VBA type provider", object)
	}
	if name := typed.VBATypeName(); name != "ByValOriginalObject" {
		t.Fatalf("caller reference = %q, want original object; ByVal local rebinding leaked to caller", name)
	}
}
