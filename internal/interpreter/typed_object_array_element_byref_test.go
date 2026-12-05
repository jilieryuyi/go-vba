package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A typed object-array element passed ByRef must retain the element's declared
// class constraint. An incompatible Set in the callee must fail without
// replacing the caller's array element.
func TestTypedObjectArrayElementByRefRejectsIncompatibleObjectAtomically(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	expectedClass := &ast.Module{
		Name: "ExpectedArrayElementObject",
		Kind: ast.ClassModule,
	}
	wrongClass := &ast.Module{
		Name: "WrongArrayElementObject",
		Kind: ast.ClassModule,
	}
	if err := ctx.RegisterClassModule(expectedClass); err != nil {
		t.Fatalf("register expected class: %v", err)
	}
	if err := ctx.RegisterClassModule(wrongClass); err != nil {
		t.Fatalf("register wrong class: %v", err)
	}
	module := &ast.Module{
		Name: "TypedObjectArrayElementByRef",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ReplaceWithWrongType",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: expectedClass.Name, IsObject: true},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = New WrongArrayElementObject"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardReplaceWithWrongType",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: &ast.TypeReference{Name: expectedClass.Name, IsObject: true},
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("ReplaceWithWrongType target"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedure module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"Dim items() As ExpectedArrayElementObject\n" +
			"ReDim items(0 To 0)\n" +
			"Set items(0) = New ExpectedArrayElementObject",
	)); err != nil {
		t.Fatalf("initialize typed object array: %v", err)
	}

	err := ctx.Execute(parseStatementsForContext("ForwardReplaceWithWrongType items(0)"))
	if !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("incompatible ByRef replacement error = %v, want ErrObjectTypeMismatch", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("items(0)"))
	if err != nil {
		t.Fatalf("read typed array element after rejected replacement: %v", err)
	}
	if got.Kind() != runtime.ObjectKind {
		t.Fatalf("items(0) kind = %s, want original Object after rejected replacement", got.Kind())
	}
	object, err := got.Object()
	if err != nil {
		t.Fatal(err)
	}
	typed, ok := object.(runtime.ObjectTypeProvider)
	if !ok || typed.VBATypeName() != expectedClass.Name {
		t.Fatalf("items(0) object type = %T (%v), want %s", object, ok, expectedClass.Name)
	}
}
