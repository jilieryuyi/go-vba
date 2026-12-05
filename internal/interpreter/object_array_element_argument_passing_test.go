package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Object array elements are assignable storage locations. ByRef must alias
// that element through nested calls, while ByVal must only replace its local
// parameter slot.
func TestObjectArrayElementByRefForwardingAndByValIsolation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ObjectArrayElementPassing",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ClearByRef",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = Nothing"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardClearByRef",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("ClearByRef target"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ClearByVal",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: "Object", IsObject: true},
					Passing: ast.ByVal,
				}},
				Body: parseStatementsForContext("Set target = Nothing"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedures: %v", err)
	}
	if err := ctx.DeclareVariable("firstObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("secondObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim items() As Object\n" +
			"ReDim items(0 To 1)\n" +
			"Set items(0) = firstObject\n" +
			"Set items(1) = secondObject",
	)); err != nil {
		t.Fatalf("initialize object array: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("ForwardClearByRef items(0)")); err != nil {
		t.Fatalf("forward ByRef object array element: %v", err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("items(0)"))
	if err != nil {
		t.Fatalf("read first array element after ByRef forwarding: %v", err)
	}
	if first.Kind() != runtime.NothingKind {
		t.Fatalf("items(0) kind = %s; want Nothing after nested ByRef replacement", first.Kind())
	}

	if err := ctx.Execute(parseStatementsForContext("ClearByVal items(1)")); err != nil {
		t.Fatalf("pass object array element ByVal: %v", err)
	}
	second, err := ctx.Evaluate(parseExpressionForContext("items(1)"))
	if err != nil {
		t.Fatalf("read second array element after ByVal call: %v", err)
	}
	if second.Kind() != runtime.ObjectKind {
		t.Fatalf("items(1) kind = %s; want Object because ByVal replacement must remain local", second.Kind())
	}
}
