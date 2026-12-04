package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassPropertyLetByRefValueParameterWritesBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefPropertyLetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("newValue = newValue + 1\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register ByRef Property Let: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByRefPropertyLetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = sourceValue")); err != nil {
		t.Fatalf("assign Property Let with ByRef value argument: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceValue"))
	if err != nil {
		t.Fatal(err)
	}
	sourceNumber, err := source.Int64()
	if err != nil || sourceNumber != 11 {
		t.Fatalf("sourceValue = %v, %v; want 11 after ByRef write-back", source, err)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatal(err)
	}
	storedNumber, err := stored.Int64()
	if err != nil || storedNumber != 11 {
		t.Fatalf("item.Value = %v, %v; want 11", stored, err)
	}
}

func TestClassPropertyLetByRefUDTArrayParameterWritesBackNestedFields(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	innerType := &ast.TypeReference{Name: "InnerRecord"}
	outerType := &ast.TypeReference{Name: "OuterRecord"}
	standard := &ast.Module{
		Name: "PropertyLetUDTArraySource",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: innerType},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: outerType, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
			}}},
		},
	}
	if err := ctx.RegisterModule(standard); err != nil {
		t.Fatalf("register source module: %v", err)
	}

	classModule := &ast.Module{
		Name: "ByRefUDTArrayPropertyHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Items",
				Parameters: []*ast.Parameter{{
					Name: "newItems", Type: outerType, Passing: ast.ByRef,
					IsArray: true, Dimensions: []*ast.ArrayBound{{}},
				}},
				Body: parseStatementsForContext("newItems(0).Inner.Value = newItems(0).Inner.Value + 5"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByRefUDTArrayPropertyHolder"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("holder", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(standard.Name, parseStatementsForContext("records(0).Inner.Value = 12")); err != nil {
		t.Fatalf("initialize source array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Items = records")); err != nil {
		t.Fatalf("invoke Property Let with ByRef UDT array: %v", err)
	}

	got, err := ctx.Evaluate(parseExpressionForContext("records(0).Inner.Value"))
	if err != nil {
		t.Fatalf("read caller nested field after Property Let: %v", err)
	}
	number, err := got.Int64()
	if err != nil || number != 17 {
		t.Fatalf("records(0).Inner.Value = %v, %v; want 17 after ByRef write-back", got, err)
	}
}
