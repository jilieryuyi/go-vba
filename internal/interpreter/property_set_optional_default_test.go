package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassPropertySetOptionalIndexDefaultIsApplied(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "OptionalSetIndexHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "storedObject", Type: objectType},
				{Name: "storedIndex", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("5"), Passing: ast.ByVal},
				},
				ReturnType: objectType,
				Body: parseStatementsForContext("Set Child = storedObject"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Optional: true, Default: parseExpressionForContext("5"), Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("storedIndex = index\nSet storedObject = newValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "StoredIndex",
				ReturnType: longType,
				Body: parseStatementsForContext("StoredIndex = storedIndex"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Get/Set with Optional default index: %v", err)
	}
	child := runtime.ObjectValue(&testHostObject{})
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New OptionalSetIndexHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set holder.Child = child")); err != nil {
		t.Fatalf("assign while omitting Property Set Optional index: %v", err)
	}
	// The host API can express an omitted optional slot explicitly with Missing.
	// It must apply the declaration default just like an entirely omitted slot.
	holderObject, err := holder.Object()
	if err != nil {
		t.Fatal(err)
	}
	holderInstance, ok := holderObject.(*classInstance)
	if !ok {
		t.Fatalf("holder instance type = %T", holderObject)
	}
	if err := holderInstance.SetMemberWithArguments("Child", []runtime.Variant{runtime.Missing()}, child); err != nil {
		t.Fatalf("host Property Set with Missing Optional index: %v", err)
	}
	indexValue, err := ctx.Evaluate(parseExpressionForContext("holder.StoredIndex()"))
	if err != nil {
		t.Fatalf("read index captured by Property Set: %v", err)
	}
	index, err := indexValue.Int64()
	if err != nil || index != 5 {
		t.Fatalf("stored index = %v, %v; want default 5", indexValue, err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("holder.Child"))
	if err != nil {
		t.Fatalf("read object through Property Get: %v", err)
	}
	object, err := got.Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := object.(*testHostObject); !ok {
		t.Fatalf("Property Get returned %T, want *testHostObject", object)
	}
}
