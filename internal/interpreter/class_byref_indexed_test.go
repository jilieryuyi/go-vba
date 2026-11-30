package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassMethodByRefIndexedProperty(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	valueClass := &ast.Module{
		Name: "IndexedValue",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access:     ast.PublicAccess,
				Kind:       ast.PropertyGetProcedure,
				Name:       "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType,
				Body:       parseStatementsForContext("Item = mValue + index"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.PropertyLetProcedure,
				Name:   "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = value - index"),
			},
		},
	}
	serviceClass := &ast.Module{
		Name: "IndexedRefService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.SubProcedure,
				Name:   "Increment",
				Parameters: []*ast.Parameter{
					{Name: "target", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("target = target + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(valueClass); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(serviceClass); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New IndexedValue"))
	if err != nil {
		t.Fatal(err)
	}
	service, err := ctx.Evaluate(parseExpressionForContext("New IndexedRefService"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("value", value); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", service); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("service.Increment(value.Item(2))")); err != nil {
		t.Fatal(err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("value.Item(2)"))
	if err != nil {
		t.Fatal(err)
	}
	converted, err := runtime.Convert(result, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := converted.Int64(); number != 1 {
		t.Fatalf("ByRef indexed property write-back = %v, want 1", result)
	}
}
