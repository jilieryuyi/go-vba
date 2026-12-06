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
	if number, _ := converted.Int64(); number != 3 {
		t.Fatalf("ByRef indexed property write-back = %v, want 3", result)
	}
}

// Two independently resolved indexed-property l-values that designate the
// same receiver/member/index must behave as aliases when forwarded through
// another procedure frame. Each proxy read must observe writes performed
// through the other proxy.
func TestClassMethodByRefForwardsAliasedIndexedPropertyArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	valueClass := &ast.Module{
		Name: "AliasedIndexedValue",
			Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType,
				Body: parseStatementsForContext("Item = mValue + index"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = value - index"),
			},
		},
	}
	serviceClass := &ast.Module{
		Name: "AliasedIndexedValueService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "MutateAliases",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = first + second"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "ForwardAliases",
				Parameters: []*ast.Parameter{
					{Name: "left", Type: longType, Passing: ast.ByRef},
					{Name: "right", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("MutateAliases left, right"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "ForwardOuterAliases",
				Parameters: []*ast.Parameter{
					{Name: "outerLeft", Type: longType, Passing: ast.ByRef},
					{Name: "outerRight", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("ForwardAliases outerLeft, outerRight"),
			},
		},
	}
	if err := ctx.RegisterClassModule(valueClass); err != nil {
		t.Fatalf("register indexed value class: %v", err)
	}
	if err := ctx.RegisterClassModule(serviceClass); err != nil {
		t.Fatalf("register service class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New AliasedIndexedValue"))
	if err != nil {
		t.Fatal(err)
	}
	service, err := ctx.Evaluate(parseExpressionForContext("New AliasedIndexedValueService"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("value", value); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", service); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("service.ForwardOuterAliases(value.Item(2), value.Item(2))")); err != nil {
		t.Fatalf("forward aliased indexed-property arguments: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("value.Item(2)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 6 {
		t.Fatalf("indexed property value = %v, %v; want 6 after both ByRef aliases observe each other's writes", got, numberErr)
	}
}
