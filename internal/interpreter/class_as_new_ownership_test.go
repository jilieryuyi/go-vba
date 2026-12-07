package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassAsNewFieldIsOwnedByParentEnvironment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	childModule := &ast.Module{
		Name: "AsNewChild",
		Kind: ast.ClassModule,
	}
	if err := ctx.RegisterClassModule(childModule); err != nil {
		t.Fatalf("register child class: %v", err)
	}

	parentModule := &ast.Module{
		Name: "AsNewParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{
					Name:    "Child",
					Type:    &ast.TypeReference{Name: "AsNewChild", IsObject: true},
					IsAsNew: true,
				},
			}},
		},
	}
	if err := ctx.RegisterClassModule(parentModule); err != nil {
		t.Fatalf("register parent class: %v", err)
	}

	parentValue, err := ctx.Evaluate(parseExpressionForContext("New AsNewParent"))
	if err != nil {
		t.Fatalf("construct parent: %v", err)
	}
	if err := ctx.DeclareVariable("parent", parentValue); err != nil {
		t.Fatalf("declare parent variable: %v", err)
	}
	childValue, err := ctx.Evaluate(parseExpressionForContext("parent.Child"))
	if err != nil {
		t.Fatalf("read lazy As New child: %v", err)
	}
	childObject, err := childValue.Object()
	if err != nil {
		t.Fatalf("read child object: %v", err)
	}
	childInstance, ok := childObject.(*classInstance)
	if !ok {
		t.Fatalf("As New child type = %T, want *classInstance", childObject)
	}
	if childInstance.isDisposed() {
		t.Fatal("As New child was disposed before parent teardown")
	}
	parentObject, err := parentValue.Object()
	if err != nil {
		t.Fatalf("read parent object: %v", err)
	}
	parentInstance := parentObject.(*classInstance)
	if err := parentInstance.fields.Assign("Child", runtime.Nothing(), ast.SetAssignment); err != nil {
		t.Fatalf("assign Nothing to As New field: %v", err)
	}
	if !childInstance.isDisposed() {
		t.Fatal("assigning Nothing did not release the previous As New child")
	}
	recreatedValue, err := parentInstance.fields.Get("Child")
	if err != nil {
		t.Fatalf("recreate As New child after Nothing: %v", err)
	}
	recreatedObject, err := recreatedValue.Object()
	if err != nil {
		t.Fatalf("read recreated child object: %v", err)
	}
	recreatedInstance := recreatedObject.(*classInstance)
	if recreatedInstance == childInstance || recreatedInstance.isDisposed() {
		t.Fatal("As New field did not create a fresh live child after Nothing")
	}

	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("release parent: %v", err)
	}
	if !recreatedInstance.isDisposed() {
		t.Fatal("parent teardown did not release its lazily-created As New child")
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("registered class instances after parent teardown = %d, want 0", len(ctx.classInstances))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}

}
