package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassModuleNewAndPropertyGetLet(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "Counter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Value",
				ReturnType: longType,
				Body:       parseStatementsForContext("Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyLetProcedure,
				Name:       "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("mValue = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("New Counter"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := ctx.Evaluate(parseExpressionForContext("New Counter"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("a", first); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("b", second); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("a.Value = 41")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("a.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 41 {
		t.Fatalf("a.Value = %d, want 41", number)
	}
	value, err = ctx.Evaluate(parseExpressionForContext("b.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 0 {
		t.Fatalf("b.Value = %d, want independent default 0", number)
	}
}

func TestClassModulePropertySetUsesObjectReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "Holder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mObject", Type: &ast.TypeReference{Name: "Object", IsObject: true}}}},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Child",
				ReturnType: &ast.TypeReference{Name: "Object", IsObject: true},
				Body:       parseStatementsForContext("Set Child = mObject"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertySetProcedure,
				Name:       "Child",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: &ast.TypeReference{Name: "Object", IsObject: true}, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("Set mObject = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	child := runtime.ObjectValue(&testHostObject{})
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New Holder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Child = child")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := object.(*testHostObject); !ok {
		t.Fatalf("Child object type = %T, want *testHostObject", object)
	}
}
