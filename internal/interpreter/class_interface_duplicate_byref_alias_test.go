package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Replacing an interface reference through one of two aliased ByRef
// parameters must be immediately observable through the other parameter.
func TestDuplicateInterfaceByRefArgumentsShareReferenceReplacement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	contract := &ast.Module{Name: "ISharedByRefTarget", Kind: ast.ClassModule}
	first := &ast.Module{Name: "FirstSharedByRefTarget", Kind: ast.ClassModule, Implements: []string{"ISharedByRefTarget"}}
	second := &ast.Module{Name: "SecondSharedByRefTarget", Kind: ast.ClassModule, Implements: []string{"ISharedByRefTarget"}}
	helper := &ast.Module{
		Name: "SharedInterfaceByRefHelpers", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ReplaceAndObserveAlias",
				Parameters: []*ast.Parameter{
					{Name: "writer", Type: &ast.TypeReference{Name: "ISharedByRefTarget", IsObject: true}, Passing: ast.ByRef},
					{Name: "observer", Type: &ast.TypeReference{Name: "ISharedByRefTarget", IsObject: true}, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext(
					"Set writer = New SecondSharedByRefTarget\n" +
						"If observer Is writer Then\n" +
						"    Set observer = New FirstSharedByRefTarget\n" +
						"End If",
				),
			},
		},
	}
	if err := ctx.RegisterClassModules([]*ast.Module{contract, first, second}); err != nil {
		t.Fatalf("register interface classes: %v", err)
	}
	if err := ctx.RegisterModule(helper); err != nil {
		t.Fatalf("register helper module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim target As ISharedByRefTarget\nSet target = New FirstSharedByRefTarget",
	)); err != nil {
		t.Fatalf("initialize interface variable: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ReplaceAndObserveAlias target, target")); err != nil {
		t.Fatalf("invoke with duplicate interface ByRef arguments: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("target"))
	if err != nil {
		t.Fatalf("read caller interface variable: %v", err)
	}
	if got.Kind() != runtime.ObjectKind {
		t.Fatalf("caller variable kind = %s, want Object", got.Kind())
	}
	object, err := got.Object()
	if err != nil {
		t.Fatalf("read caller object: %v", err)
	}
	if name := object.VBATypeName(); name != "FirstSharedByRefTarget" {
		t.Fatalf("caller reference = %q, want FirstSharedByRefTarget; second alias must observe the first replacement", name)
	}
}
