package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestUDTFieldExpressionReadAndAssignment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	record := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Count": runtime.Long(4),
		"Name":  runtime.String("before"),
	})
	if err := ctx.DeclareVariable("record", record); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("record.Count = 9: record.Name = \"after\"")); err != nil {
		t.Fatalf("assign UDT fields: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("record.count"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := got.Int64(); n != 9 {
		t.Fatalf("record.Count = %d, want 9", n)
	}
	name, err := ctx.Evaluate(parseExpressionForContext("record.NAME"))
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := name.Text(); text != "after" {
		t.Fatalf("record.Name = %q, want after", text)
	}
}

func TestFixedLengthStringUDTFieldsAndArrayElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "FixedStringUDT",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{
					{Name: "Code", Type: &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("3")}},
					{Name: "Names", Type: &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("2")}, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("1"), Upper: parseExpressionForContext("2")}}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "record", Type: &ast.TypeReference{Name: "Record"}},
				{Name: "codes", Type: &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("2")}, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("1"), Upper: parseExpressionForContext("2")}}},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("FixedStringUDT", parseStatementsForContext(
		"record.Code = \"ABCDE\"\n" +
			"record.Names(1) = \"X\"\n" +
			"record.Names(2) = \"LONG\"\n" +
			"codes(1) = \"WIDE\"",
	)); err != nil {
		t.Fatalf("assign fixed-length UDT fields: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	record, err := state.variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	code, err := record.Field("Code")
	if err != nil {
		t.Fatal(err)
	}
	if actual, err := code.Text(); err != nil || actual != "ABC" {
		t.Fatalf("record.Code = %q, %v; want %q", actual, err, "ABC")
	}
	names, err := record.Field("Names")
	if err != nil {
		t.Fatal(err)
	}
	for index, want := range []string{"X ", "LO"} {
		element, err := names.ArrayAt([]int64{int64(index + 1)})
		if err != nil {
			t.Fatalf("record.Names(%d): %v", index+1, err)
		}
		if actual, err := element.Text(); err != nil || actual != want {
			t.Fatalf("record.Names(%d) = %q, %v; want %q", index+1, actual, err, want)
		}
	}
	codes, err := state.variables.Get("codes")
	if err != nil {
		t.Fatal(err)
	}
	first, err := codes.ArrayAt([]int64{1})
	if err != nil {
		t.Fatalf("codes(1): %v", err)
	}
	if actual, err := first.Text(); err != nil || actual != "WI" {
		t.Fatalf("codes(1) = %q, %v; want %q", actual, err, "WI")
	}
}

func TestNestedUDTFieldAssignmentWritesBackThroughParents(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	customer := runtime.UserDefinedValue("Customer", map[string]runtime.Variant{
		"Name": runtime.String("old"),
	})
	order := runtime.UserDefinedValue("Order", map[string]runtime.Variant{
		"Customer": customer,
	})
	if err := ctx.DeclareVariable("order", order); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("order.Customer.Name = \"new\"")); err != nil {
		t.Fatalf("nested assignment: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("order.customer.name"))
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Text(); value != "new" {
		t.Fatalf("nested field = %q, want new", value)
	}
}

func TestUDTFieldAssignmentRejectsSetAndUnknownField(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	value := runtime.UserDefinedValue("Record", map[string]runtime.Variant{"Count": runtime.Long(1)})
	if err := ctx.DeclareVariable("record", value); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set record.Count = Nothing")); err == nil {
		t.Fatal("expected Set assignment to UDT value field to fail")
	}
	if err := ctx.Execute(parseStatementsForContext("record.Missing = 2")); err == nil {
		t.Fatal("expected unknown UDT field assignment to fail")
	}
}

func TestUDTDynamicArrayFieldReDimPreserveEraseLifecycle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTArrayFields",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{
					{Name: "Items", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
				},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module with dynamic UDT array field: %v", err)
	}
	if err := ctx.DeclareVariable("record", runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Items": runtime.UnallocatedArrayWithDefault(runtime.Long(0)),
	})); err != nil {
		t.Fatal(err)
	}
	initial, err := ctx.Evaluate(parseExpressionForContext("record.Items"))
	if err != nil {
		t.Fatal(err)
	}
	if initial.IsArrayAllocated() {
		t.Fatal("UDT dynamic array field must begin unallocated")
	}
	source := `
ReDim record.Items(1 To 2)
record.Items(1) = 11
record.Items(2) = 22
ReDim Preserve record.Items(1 To 4)
record.Items(4) = 44
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("ReDim and Preserve UDT dynamic array field: %v", err)
	}
	for _, tc := range []struct {
		expression string
		want       int64
	}{
		{"record.Items(1)", 11},
		{"record.Items(2)", 22},
		{"record.Items(4)", 44},
		{"LBound(record.Items)", 1},
		{"UBound(record.Items)", 4},
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if evalErr != nil {
			t.Fatalf("%s: %v", tc.expression, evalErr)
		}
		number, convertErr := runtime.Convert(value, runtime.LongKind)
		if convertErr != nil {
			t.Fatalf("%s conversion: %v", tc.expression, convertErr)
		}
		got, _ := number.Int64()
		if got != tc.want {
			t.Fatalf("%s = %d, want %d", tc.expression, got, tc.want)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Erase record.Items")); err != nil {
		t.Fatalf("Erase UDT dynamic array field: %v", err)
	}
	erased, err := ctx.Evaluate(parseExpressionForContext("record.Items"))
	if err != nil {
		t.Fatal(err)
	}
	if erased.IsArrayAllocated() {
		t.Fatal("Erase must return UDT dynamic array field to unallocated state")
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim record.Items(0 To 1)\nrecord.Items(0) = 7")); err != nil {
		t.Fatalf("ReDim after Erase: %v", err)
	}
	reused, err := ctx.Evaluate(parseExpressionForContext("record.Items(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := reused.Int64(); got != 7 {
		t.Fatalf("reallocated UDT array field value = %v, want 7", reused)
	}
}

func TestUDTFixedArrayFieldRejectsReDimAndEraseResets(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTFixedArrayFields",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "FixedRecord",
				Fields: []*ast.VariableDeclarator{
					{
						Name: "Items", Type: &ast.TypeReference{Name: "Long"}, IsArray: true,
						Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("1"), Upper: parseExpressionForContext("2")}},
					},
				},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	fixedItems, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 2}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("record", runtime.UserDefinedValue("FixedRecord", map[string]runtime.Variant{
		"Items": fixedItems,
	})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("record.Items(1) = 9")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim record.Items(1 To 3)")); err == nil {
		t.Fatal("ReDim must reject a fixed UDT array field")
	}
	if err := ctx.Execute(parseStatementsForContext("Erase record.Items")); err != nil {
		t.Fatalf("Erase fixed UDT array field: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("record.Items(1)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 0 {
		t.Fatalf("fixed UDT array field after Erase = %v, want 0", value)
	}
}

func TestNestedUDTDynamicArrayFieldLifecycle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedUDTArrayFields",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "LineItem",
				Fields: []*ast.VariableDeclarator{
					{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
				},
			},
			&ast.UserTypeDeclaration{
				Name: "Invoice",
				Fields: []*ast.VariableDeclarator{
					{Name: "Item", Type: &ast.TypeReference{Name: "LineItem"}},
				},
			},
			&ast.VariableDeclaration{
				Variables: []*ast.VariableDeclarator{
					{Name: "invoice", Type: &ast.TypeReference{Name: "Invoice"}},
				},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register nested UDT declarations: %v", err)
	}
	lineItem := runtime.UserDefinedValue("LineItem", map[string]runtime.Variant{
		"Values": runtime.UnallocatedArrayWithDefault(runtime.Long(0)),
	})
	if err := ctx.DeclareVariable("invoice", runtime.UserDefinedValue("Invoice", map[string]runtime.Variant{
		"Item": lineItem,
	})); err != nil {
		t.Fatalf("declare invoice UDT value: %v", err)
	}

	initial, err := ctx.Evaluate(parseExpressionForContext("invoice.Item.Values"))
	if err != nil {
		t.Fatalf("read nested dynamic array field: %v", err)
	}
	if initial.IsArrayAllocated() {
		t.Fatal("nested dynamic UDT array field must begin unallocated")
	}

	source := `
ReDim invoice.Item.Values(2 To 3)
invoice.Item.Values(2) = 12
invoice.Item.Values(3) = 13
ReDim Preserve invoice.Item.Values(2 To 5)
invoice.Item.Values(5) = 15
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("execute nested UDT array lifecycle: %v", err)
	}

	for _, tc := range []struct {
		expression string
		want       int64
	}{
		{"invoice.Item.Values(2)", 12},
		{"invoice.Item.Values(3)", 13},
		{"invoice.Item.Values(5)", 15},
		{"LBound(invoice.Item.Values)", 2},
		{"UBound(invoice.Item.Values)", 5},
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if evalErr != nil {
			t.Fatalf("%s: %v", tc.expression, evalErr)
		}
		number, convertErr := runtime.Convert(value, runtime.LongKind)
		if convertErr != nil {
			t.Fatalf("%s conversion: %v", tc.expression, convertErr)
		}
		got, convertErr := number.Int64()
		if convertErr != nil || got != tc.want {
			t.Fatalf("%s = %v, want %d (conversion error: %v)", tc.expression, value, tc.want, convertErr)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Erase invoice.Item.Values")); err != nil {
		t.Fatalf("erase nested dynamic array field: %v", err)
	}
	erased, err := ctx.Evaluate(parseExpressionForContext("invoice.Item.Values"))
	if err != nil {
		t.Fatalf("read erased nested array: %v", err)
	}
	if erased.IsArrayAllocated() {
		t.Fatal("Erase must return nested dynamic UDT array field to unallocated state")
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim invoice.Item.Values(0 To 1): invoice.Item.Values(0) = 7")); err != nil {
		t.Fatalf("reallocate nested dynamic array field: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("invoice.Item.Values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 7 {
		t.Fatalf("reallocated nested array element = %v, want 7", value)
	}
}

func TestNestedUDTDynamicMultidimensionalArrayPreserveLifecycle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedUDTMultiArrayFields",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Grid",
				Fields: []*ast.VariableDeclarator{
					{Name: "Cells", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
				},
			},
			&ast.UserTypeDeclaration{
				Name: "Document",
				Fields: []*ast.VariableDeclarator{
					{Name: "Grid", Type: &ast.TypeReference{Name: "Grid"}},
				},
			},
			&ast.VariableDeclaration{
				Variables: []*ast.VariableDeclarator{
					{Name: "doc", Type: &ast.TypeReference{Name: "Document"}},
				},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register nested UDT declarations: %v", err)
	}
	grid := runtime.UserDefinedValue("Grid", map[string]runtime.Variant{
		"Cells": runtime.UnallocatedArrayWithDefault(runtime.Long(0)),
	})
	if err := ctx.DeclareVariable("doc", runtime.UserDefinedValue("Document", map[string]runtime.Variant{
		"Grid": grid,
	})); err != nil {
		t.Fatalf("declare document UDT value: %v", err)
	}

	source := `
ReDim doc.Grid.Cells(1 To 2, -1 To 1)
doc.Grid.Cells(1, -1) = 11
doc.Grid.Cells(1, 1) = 12
doc.Grid.Cells(2, 0) = 20
ReDim Preserve doc.Grid.Cells(1 To 2, -1 To 3)
doc.Grid.Cells(2, 3) = 23
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("execute nested multidimensional Preserve: %v", err)
	}
	for _, tc := range []struct {
		expression string
		want       int64
	}{
		{"doc.Grid.Cells(1, -1)", 11},
		{"doc.Grid.Cells(1, 1)", 12},
		{"doc.Grid.Cells(2, 0)", 20},
		{"doc.Grid.Cells(2, 3)", 23},
		{"LBound(doc.Grid.Cells, 1)", 1},
		{"UBound(doc.Grid.Cells, 1)", 2},
		{"LBound(doc.Grid.Cells, 2)", -1},
		{"UBound(doc.Grid.Cells, 2)", 3},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Fatalf("%s: %v", tc.expression, err)
		}
		number, err := runtime.Convert(value, runtime.LongKind)
		if err != nil {
			t.Fatalf("%s conversion: %v", tc.expression, err)
		}
		got, _ := number.Int64()
		if got != tc.want {
			t.Fatalf("%s = %d, want %d", tc.expression, got, tc.want)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim Preserve doc.Grid.Cells(1 To 3, -1 To 3)")); err == nil {
		t.Fatal("Preserve must reject changing a non-final dimension through nested UDT fields")
	}
}

func TestNestedUDTDynamicArrayFieldPassedWholeByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "LineItem", Fields: []*ast.VariableDeclarator{
			{Name: "Values", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
		}},
		&ast.UserTypeDeclaration{Name: "Invoice", Fields: []*ast.VariableDeclarator{
			udtField("Item", "LineItem"),
		}},
		procedure("AddToArray", ast.SubProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}, Dimensions: []*ast.ArrayBound{{}}},
		}, nil, "values(0) = values(0) + 3"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register nested UDT and procedure declarations: %v", err)
	}
	lineItem := runtime.UserDefinedValue("LineItem", map[string]runtime.Variant{
		"Values": runtime.UnallocatedArrayWithDefault(runtime.Long(0)),
	})
	invoice := runtime.UserDefinedValue("Invoice", map[string]runtime.Variant{"Item": lineItem})
	if err := ctx.DeclareVariable("invoice", invoice); err != nil {
		t.Fatal(err)
	}
	source := "ReDim invoice.Item.Values(0 To 1)\ninvoice.Item.Values(0) = 7\nAddToArray invoice.Item.Values"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("pass nested UDT array field ByRef: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("invoice.Item.Values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := got.Int64(); n != 10 {
		t.Fatalf("nested UDT array field element = %v, want 10", got)
	}
}
