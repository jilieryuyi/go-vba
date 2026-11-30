package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassModuleArrayFieldsHaveIndependentInstanceStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "ArrayHolder",
		Kind: ast.ClassModule,
		Options: []*ast.OptionStatement{
			{Name: "Base", Value: parseExpressionForContext("1")},
		},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{
					{Name: "values", Type: longType, IsArray: true},
					{
						Name: "fixedValues", Type: longType, IsArray: true,
						Dimensions: []*ast.ArrayBound{
							{Lower: parseExpressionForContext("1"), Upper: parseExpressionForContext("2")},
							{Lower: parseExpressionForContext("-1"), Upper: parseExpressionForContext("1")},
						},
					},
					{Name: "baseValues", Type: longType, IsArray: true, Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("2")}}},
				},
			},
			&ast.VariableDeclaration{
				Access: ast.PublicAccess,
				Variables: []*ast.VariableDeclarator{
					{Name: "PublicItems", Type: longType, IsArray: true},
				},
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InitializeArrays",
				Body: parseStatementsForContext(
					"ReDim values(1 To 2)\n" +
						"values(1) = 10\n" +
						"values(2) = 20\n" +
						"fixedValues(2, 1) = 41\n" +
						"baseValues(2) = 13",
				),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.SubProcedure,
				Name:       "SetValue",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}, {Name: "value", Type: longType, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("values(index) = value"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "ReadValue",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType,
				Body:       parseStatementsForContext("ReadValue = values(index)"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "ReadFixed",
				ReturnType: longType,
				Body:       parseStatementsForContext("ReadFixed = fixedValues(2, 1)"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "ReadBase",
				ReturnType: longType,
				Body:       parseStatementsForContext("ReadBase = LBound(baseValues)"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "EraseAndResize",
				Body: parseStatementsForContext(
					"Erase values\n" +
						"ReDim values(0 To 1)\n" +
						"values(0) = 30",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InitializePublicItems",
				Body: parseStatementsForContext("ReDim PublicItems(1 To 2)\nPublicItems(1) = 7"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	mutator := &ast.Module{
		Name: "ArrayFieldMutator",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind:       ast.SubProcedure,
				Name:       "Increment",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByRef}},
				Body:       parseStatementsForContext("value = value + 1"),
			},
		},
	}
	if err := ctx.RegisterModule(mutator); err != nil {
		t.Fatal(err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("New ArrayHolder"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := ctx.Evaluate(parseExpressionForContext("New ArrayHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("first", first); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("second", second); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"first.InitializeArrays()\n" +
			"second.InitializeArrays()\n" +
			"first.SetValue(1, 99)",
	)); err != nil {
		t.Fatal(err)
	}
	firstValue, err := ctx.Evaluate(parseExpressionForContext("first.ReadValue(1)"))
	if err != nil {
		t.Fatal(err)
	}
	secondValue, err := ctx.Evaluate(parseExpressionForContext("second.ReadValue(1)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := firstValue.Int64(); number != 99 {
		t.Fatalf("first instance array value = %v, want 99", firstValue)
	}
	if number, _ := secondValue.Int64(); number != 10 {
		t.Fatalf("second instance array value = %v, want 10", secondValue)
	}
	fixedValue, err := ctx.Evaluate(parseExpressionForContext("first.ReadFixed()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := fixedValue.Int64(); number != 41 {
		t.Fatalf("fixed multi-dimensional class array value = %v, want 41", fixedValue)
	}
	baseValue, err := ctx.Evaluate(parseExpressionForContext("first.ReadBase()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := baseValue.Int64(); number != 1 {
		t.Fatalf("class module Option Base lower bound = %v, want 1", baseValue)
	}
	if err := ctx.Execute(parseStatementsForContext("first.EraseAndResize()")); err != nil {
		t.Fatal(err)
	}
	resizedValue, err := ctx.Evaluate(parseExpressionForContext("first.ReadValue(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := resizedValue.Int64(); number != 30 {
		t.Fatalf("class dynamic array after Erase/ReDim = %v, want 30", resizedValue)
	}
	resized, err := ctx.Evaluate(parseExpressionForContext("first.values(0)"))
	if err == nil {
		t.Fatalf("Private class array field must not be readable from outside: %v", resized)
	}
	publicInit := parseStatementsForContext("first.InitializePublicItems()")
	if err := ctx.Execute(publicInit); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("first.PublicItems(1) = 77")); err != nil {
		t.Fatal(err)
	}
	publicValue, err := ctx.Evaluate(parseExpressionForContext("first.PublicItems(1)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := publicValue.Int64(); number != 77 {
		t.Fatalf("Public class array field value = %v, want 77", publicValue)
	}
	if err := ctx.Execute(parseStatementsForContext("ArrayFieldMutator.Increment first.PublicItems(1)")); err != nil {
		t.Fatal(err)
	}
	publicValue, err = ctx.Evaluate(parseExpressionForContext("first.PublicItems(1)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := publicValue.Int64(); number != 78 {
		t.Fatalf("ByRef class array field element = %v, want 78", publicValue)
	}
}
