package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestTypedObjectUDTArrayFieldWholeAssignmentValidatesElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	expectedClass := &ast.Module{Name: "ExpectedWholeArrayFieldObject", Kind: ast.ClassModule}
	wrongClass := &ast.Module{Name: "WrongWholeArrayFieldObject", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModules([]*ast.Module{expectedClass, wrongClass}); err != nil {
		t.Fatalf("register object classes: %v", err)
	}

	expectedType := &ast.TypeReference{Name: expectedClass.Name}
	wrongType := &ast.TypeReference{Name: wrongClass.Name}
	module := &ast.Module{
		Name: "TypedObjectUDTArrayFieldWholeAssignment",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "WholeArrayObjectContainer",
				Fields: []*ast.VariableDeclarator{{
					Name: "Items", Type: expectedType, IsArray: true,
				}},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: &ast.TypeReference{Name: "WholeArrayObjectContainer"}},
				{Name: "wrongItems", Type: wrongType, IsArray: true},
				{Name: "validItems", Type: expectedType, IsArray: true},
			}},
		},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim source.Items(0 To 0)\n"+
			"Set source.Items(0) = New ExpectedWholeArrayFieldObject\n"+
			"ReDim wrongItems(0 To 0)\n"+
			"Set wrongItems(0) = New WrongWholeArrayFieldObject\n"+
			"ReDim validItems(0 To 0)\n"+
			"Set validItems(0) = New ExpectedWholeArrayFieldObject",
	)); err != nil {
		t.Fatalf("initialize object arrays: %v", err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("source.Items = wrongItems")); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("whole-array assignment with incompatible element error = %v, want ErrObjectTypeMismatch", err)
	}
	retained, err := ctx.Evaluate(parseExpressionForContext("source.Items(0)"))
	if err != nil {
		t.Fatalf("read retained UDT array field element: %v", err)
	}
	if retained.Kind() != runtime.ObjectKind {
		t.Fatalf("retained element kind = %s, want Object", retained.Kind())
	}
	object, err := retained.Object()
	if err != nil {
		t.Fatal(err)
	}
	if typed, ok := object.(runtime.ObjectTypeProvider); !ok || typed.VBATypeName() != expectedClass.Name {
		t.Fatalf("failed aggregate assignment mutated original element: %T, want %s", object, expectedClass.Name)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("source.Items = validItems")); err != nil {
		t.Fatalf("whole-array assignment with compatible elements: %v", err)
	}
	assigned, err := ctx.Evaluate(parseExpressionForContext("source.Items(0)"))
	if err != nil {
		t.Fatalf("read assigned UDT array field element: %v", err)
	}
	assignedObject, err := assigned.Object()
	if err != nil {
		t.Fatal(err)
	}
	if typed, ok := assignedObject.(runtime.ObjectTypeProvider); !ok || typed.VBATypeName() != expectedClass.Name {
		t.Fatalf("assigned element type = %T, want %s", assignedObject, expectedClass.Name)
	}
}
