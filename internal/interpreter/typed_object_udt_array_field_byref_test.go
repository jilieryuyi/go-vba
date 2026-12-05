package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestTypedObjectUDTArrayFieldElementByRefPreservesDeclaration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	expectedClass := &ast.Module{Name: "ExpectedUDTArrayFieldObject", Kind: ast.ClassModule}
	wrongClass := &ast.Module{Name: "WrongUDTArrayFieldObject", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(expectedClass); err != nil {
		t.Fatalf("register expected class: %v", err)
	}
	if err := ctx.RegisterClassModule(wrongClass); err != nil {
		t.Fatalf("register wrong class: %v", err)
	}

	objectType := &ast.TypeReference{Name: expectedClass.Name}
	module := &ast.Module{
		Name: "TypedObjectUDTArrayFieldByRef",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "ObjectArrayContainer",
				Fields: []*ast.VariableDeclarator{{
					Name: "Items", Type: objectType, IsArray: true,
				}},
			},
			&ast.UserTypeDeclaration{
				Name: "OuterContainer",
				Fields: []*ast.VariableDeclarator{{
					Name: "Inner", Type: &ast.TypeReference{Name: "ObjectArrayContainer"},
				}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: &ast.TypeReference{Name: "OuterContainer"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ReplaceUDTArrayFieldElement",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: objectType,
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("Set target = New WrongUDTArrayFieldObject"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardUDTArrayFieldElement",
				Parameters: []*ast.Parameter{{
					Name: "target",
					Type: objectType,
					Passing: ast.ByRef,
				}},
				Body: parseStatementsForContext("ReplaceUDTArrayFieldElement target"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim source.Inner.Items(0 To 0)\n" +
			"Set source.Inner.Items(0) = New ExpectedUDTArrayFieldObject",
	)); err != nil {
		t.Fatalf("initialize typed UDT object array field: %v", err)
	}

	err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ForwardUDTArrayFieldElement source.Inner.Items(0)",
	))
	if !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("incompatible forwarded ByRef replacement error = %v, want ErrObjectTypeMismatch", err)
	}

	got, err := ctx.Evaluate(parseExpressionForContext("source.Inner.Items(0)"))
	if err != nil {
		t.Fatalf("read UDT object array field element: %v", err)
	}
	if got.Kind() != runtime.ObjectKind {
		t.Fatalf("source.Inner.Items(0) kind = %s, want Object", got.Kind())
	}
	object, err := got.Object()
	if err != nil {
		t.Fatal(err)
	}
	typed, ok := object.(runtime.ObjectTypeProvider)
	if !ok || typed.VBATypeName() != expectedClass.Name {
		t.Fatalf("source.Inner.Items(0) object type = %T (%v), want %s", object, ok, expectedClass.Name)
	}
}
