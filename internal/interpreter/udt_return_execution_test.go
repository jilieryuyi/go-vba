package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestByValNestedUDTFunctionReturnIsIndependent(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	inner := &ast.UserTypeDeclaration{
		Name: "InnerRecord",
		Fields: []*ast.VariableDeclarator{
			{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
		},
	}
	outer := &ast.UserTypeDeclaration{
		Name: "OuterRecord",
		Fields: []*ast.VariableDeclarator{
			{Name: "Inner", Type: &ast.TypeReference{Name: "InnerRecord"}},
			{Name: "Label", Type: &ast.TypeReference{Name: "String"}},
		},
	}
	module := &ast.Module{
		Name: "UDTReturns",
		Declarations: []ast.Declaration{
			inner,
			outer,
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: &ast.TypeReference{Name: "OuterRecord"}},
				{Name: "result", Type: &ast.TypeReference{Name: "OuterRecord"}},
			}},
			procedure("CopyRecord", ast.FunctionProcedure,
				[]*ast.Parameter{{
					Name: "value", Passing: ast.ByVal,
					Type: &ast.TypeReference{Name: "OuterRecord"},
				}},
				&ast.TypeReference{Name: "OuterRecord"},
				"CopyRecord = value"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT module: %v", err)
	}

	if err := ctx.ExecuteModule("UDTReturns", parseStatementsForContext(`
source.Inner.Count = 12
source.Label = "original"
result = CopyRecord(source)
result.Inner.Count = 99
result.Label = "changed"
`)); err != nil {
		t.Fatalf("execute UDT copy/return chain: %v", err)
	}

	source, err := ctx.modules[normalizeIdentifier("UDTReturns")].variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	result, err := ctx.modules[normalizeIdentifier("UDTReturns")].variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}

	assertUDTLongField := func(value runtime.Variant, path []string, want int64) {
		t.Helper()
		for _, field := range path {
			value, err = value.Field(field)
			if err != nil {
				t.Fatalf("read UDT field %s: %v", field, err)
			}
		}
		got, convertErr := runtime.Convert(value, runtime.LongKind)
		if convertErr != nil {
			t.Fatalf("convert UDT field: %v", convertErr)
		}
		number, _ := got.Int64()
		if number != want {
			t.Fatalf("UDT field %v = %d, want %d", path, number, want)
		}
	}
	assertUDTLongField(source, []string{"Inner", "Count"}, 12)
	assertUDTLongField(result, []string{"Inner", "Count"}, 99)

	sourceIdentity, err := source.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	outerIdentity, err := result.UserDefinedTypeIdentity()
	if err != nil || outerIdentity != sourceIdentity {
		t.Fatalf("returned outer UDT identity = %q, err = %v; want %q", outerIdentity, err, sourceIdentity)
	}
	sourceInner, err := source.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	sourceInnerIdentity, err := sourceInner.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}

	sourceLabel, err := source.Field("Label")
	if err != nil {
		t.Fatal(err)
	}
	if label, _ := sourceLabel.Text(); label != "original" {
		t.Fatalf("source.Label = %q, want original", label)
	}
	resultLabel, err := result.Field("Label")
	if err != nil {
		t.Fatal(err)
	}
	if label, _ := resultLabel.Text(); label != "changed" {
		t.Fatalf("result.Label = %q, want changed", label)
	}

	typeName, err := result.UserDefinedTypeName()
	if err != nil || typeName != "OuterRecord" {
		t.Fatalf("result UDT type = %q, err = %v", typeName, err)
	}
	innerValue, err := result.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	innerIdentity, err := innerValue.UserDefinedTypeIdentity()
	if err != nil || innerIdentity != sourceInnerIdentity {
		t.Fatalf("returned nested UDT identity = %q, err = %v; want %q", innerIdentity, err, sourceInnerIdentity)
	}
}

func TestUDTFunctionReturnRejectsWrongDeclaredType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTReturnTypeGuard",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "FirstRecord",
				Fields: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.UserTypeDeclaration{
				Name: "SecondRecord",
				Fields: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "wrong", Type: &ast.TypeReference{Name: "SecondRecord"}},
			}},
			procedure("BuildFirst", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "FirstRecord"},
				"BuildFirst = wrong"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT return guard module: %v", err)
	}
	err := ctx.ExecuteModule("UDTReturnTypeGuard", parseStatementsForContext("BuildFirst()"))
	if err == nil {
		t.Fatal("expected assignment of a different UDT type to fail")
	}
}

func TestVariantFunctionReturnsUDTArrayAndPreservesNestedIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	innerType := &ast.TypeReference{Name: "InnerRecord"}
	outerType := &ast.TypeReference{Name: "OuterRecord"}
	module := &ast.Module{
		Name: "VariantUDTArrayFunctionReturn",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: innerType},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "records", Type: outerType, IsArray: true},
				{Name: "result", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			procedure("GetRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant"},
				"GetRecords = records"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim records(0 To 0)\n" +
			"records(0).Inner.Value = 41\n" +
			"result = GetRecords()\n" +
			"result(0).Inner.Value = 73",
	)); err != nil {
		t.Fatalf("execute Variant function array return: %v", err)
	}
	result, err := ctx.modules[normalizeIdentifier(module.Name)].variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	element, err := result.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read returned UDT array element: %v", err)
	}
	inner, err := element.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	value, err := inner.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	got, err := value.Int64()
	if err != nil || got != 73 {
		t.Fatalf("returned nested value = %v, %v; want 73", value, err)
	}
}


func TestVariantFunctionArrayReturnCanBePassedToByValArrayParameter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "VariantArrayReturnArgument",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records",
				Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			}}},
			procedure("GetRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant", IsVariant: true},
				"GetRecords = records"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"records = Array(11, 22)",
	)); err != nil {
		t.Fatalf("initialize returned array: %v", err)
	}
	returned, err := ctx.Evaluate(parseExpressionForContext("GetRecords()"))
	if err != nil {
		t.Fatalf("evaluate array-returning function: %v", err)
	}
	if returned.Kind() != runtime.ArrayKind || !returned.IsArrayAllocated() {
		t.Fatalf("function result = %s, allocated=%t; want allocated array", returned.Kind(), returned.IsArrayAllocated())
	}
	consumer := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateReturnedArray",
		Parameters: []*ast.Parameter{{
			Name: "items",
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Passing: ast.ByVal,
			IsArray: true,
		}},
		Body: parseStatementsForContext("items(0) = 99"),
	}
	if _, err := ctx.invokeProcedureDeclaration(consumer, nil, []procedureArgument{{value: returned}}); err != nil {
		t.Fatalf("pass function result to ByVal array parameter: %v", err)
	}
	first, err := returned.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := first.Int64(); valueErr != nil || got != 11 {
		t.Fatalf("ByVal parameter mutation changed function result element to %v, %v; want 11", first, valueErr)
	}
}

func TestVariantFunctionArrayReturnCanBeAssignedThenPassedByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "VariantArrayReturnByRef",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "records", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
				{Name: "result", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
			}},
			procedure("GetRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant", IsVariant: true},
				"GetRecords = records"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"records = Array(11, 22)\nresult = GetRecords()",
	)); err != nil {
		t.Fatalf("assign function array result: %v", err)
	}
	moduleContext := ctx.modules[normalizeIdentifier(module.Name)]
	cell, err := moduleContext.variables.findVariable("result")
	if err != nil {
		t.Fatal(err)
	}
	value, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	consumer := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateReturnedArrayByRef",
		Parameters: []*ast.Parameter{{
			Name: "items",
			Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Passing: ast.ByRef,
			IsArray: true,
		}},
		Body: parseStatementsForContext("items(1) = 77"),
	}
	if _, err := ctx.invokeProcedureDeclaration(consumer, nil, []procedureArgument{{
		cell: cell, value: value,
	}}); err != nil {
		t.Fatalf("pass assigned function result to ByRef array parameter: %v", err)
	}
	got, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	element, err := got.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := element.Int64(); numberErr != nil || number != 77 {
		t.Fatalf("ByRef mutation of returned array element = %v, %v; want 77", element, numberErr)
	}
}

// A Variant-returning function may return a typed UDT array. Passing that
// result directly to a strongly typed ByVal array parameter must preserve the
// element declaration identity while keeping the caller's array independent.
func TestVariantFunctionUDTArrayReturnCanBePassedToByValUDTArrayParameter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	recordType := &ast.TypeReference{Name: "TransferRecord"}
	module := &ast.Module{
		Name: "VariantUDTArrayByValBoundary",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "TransferRecord",
				Fields: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "records", Type: recordType, IsArray: true},
			}},
			procedure("GetRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant", IsVariant: true},
				"GetRecords = records"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT array module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim records(3 To 3)\nrecords(3).Value = 41",
	)); err != nil {
		t.Fatalf("initialize source UDT array: %v", err)
	}

	returned, err := ctx.Evaluate(parseExpressionForContext("GetRecords()"))
	if err != nil {
		t.Fatalf("evaluate Variant UDT array return: %v", err)
	}
	if returned.Kind() != runtime.ArrayKind || !returned.IsArrayAllocated() {
		t.Fatalf("function result = %s, allocated=%t; want allocated UDT array", returned.Kind(), returned.IsArrayAllocated())
	}

	consumer := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateTypedRecords",
		Parameters: []*ast.Parameter{{
			Name: "items",
			Type: &ast.TypeReference{Name: "TransferRecord"},
			Passing: ast.ByVal,
			IsArray: true,
		}},
		Body: parseStatementsForContext("items(3).Value = 99"),
	}
	if _, err := ctx.invokeProcedureDeclaration(consumer, nil, []procedureArgument{{value: returned}}); err != nil {
		t.Fatalf("pass Variant function result to typed ByVal UDT array parameter: %v", err)
	}

	element, err := returned.ArrayAt([]int64{3})
	if err != nil {
		t.Fatalf("read returned UDT array element: %v", err)
	}
	identity, err := element.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatalf("read returned UDT identity: %v", err)
	}
	wantIdentity := ctx.userTypeIdentity("TransferRecord")
	if identity != wantIdentity {
		t.Fatalf("returned UDT identity = %q, want %q", identity, wantIdentity)
	}
	value, err := element.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 41 {
		t.Fatalf("ByVal parameter mutation changed returned UDT value to %v, %v; want 41", value, valueErr)
	}
}

// Assigning a Variant-returned UDT array to a typed UDT array must retain its
// declared element identity so it can subsequently cross a typed ByRef call.
func TestVariantFunctionUDTArrayReturnCanBeAssignedThenPassedByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "VariantUDTArrayByRefBoundary",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "TransferRecord",
				Fields: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "records", Type: &ast.TypeReference{Name: "TransferRecord"}, IsArray: true},
				{Name: "result", Type: &ast.TypeReference{Name: "TransferRecord"}, IsArray: true},
			}},
			procedure("GetRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant", IsVariant: true},
				"GetRecords = records"),
			procedure("IncrementRecords", ast.SubProcedure,
				[]*ast.Parameter{{
					Name: "items", Type: &ast.TypeReference{Name: "TransferRecord"},
					Passing: ast.ByRef, IsArray: true,
					Dimensions: []*ast.ArrayBound{{}},
				}}, nil, "items(5).Value = items(5).Value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim records(5 To 5)\nrecords(5).Value = 18\nresult = GetRecords()\nIncrementRecords result",
	)); err != nil {
		t.Fatalf("execute Variant UDT array return/ByRef chain: %v", err)
	}

	state := ctx.modules[normalizeIdentifier(module.Name)]
	result, err := state.variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	element, err := result.ArrayAt([]int64{5})
	if err != nil {
		t.Fatalf("read ByRef-mutated UDT array element: %v", err)
	}
	identity, err := element.UserDefinedTypeIdentity()
	if err != nil {
		t.Fatal(err)
	}
	if want := ctx.userTypeIdentity("TransferRecord"); identity != want {
		t.Fatalf("ByRef UDT element identity = %q, want %q", identity, want)
	}
	value, err := element.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 19 {
		t.Fatalf("ByRef UDT array element value = %v, %v; want 19", value, valueErr)
	}

	records, err := state.variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	sourceElement, err := records.ArrayAt([]int64{5})
	if err != nil {
		t.Fatal(err)
	}
	sourceValue, err := sourceElement.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := sourceValue.Int64(); valueErr != nil || got != 18 {
		t.Fatalf("ByRef mutation escaped assigned array and changed source to %v, %v; want 18", sourceValue, valueErr)
	}
}

// Variant return and assignment must preserve the bounds and nested declaration
// identities of a multidimensional UDT array, while producing an independent
// destination array value.
func TestVariantFunctionMultidimensionalNestedUDTArrayReturnPreservesShapeAndIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "VariantMultiDimNestedUDTReturn",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "InnerRecord",
				Fields: []*ast.VariableDeclarator{
					{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.UserTypeDeclaration{
				Name: "OuterRecord",
				Fields: []*ast.VariableDeclarator{
					{Name: "Inner", Type: &ast.TypeReference{Name: "InnerRecord"}},
					{Name: "Label", Type: &ast.TypeReference{Name: "String"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: &ast.TypeReference{Name: "OuterRecord"}, IsArray: true},
				{Name: "target", Type: &ast.TypeReference{Name: "OuterRecord"}, IsArray: true},
			}},
			procedure("BuildRecords", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Variant", IsVariant: true},
				"BuildRecords = source"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register nested UDT array module: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim source(2 To 3, 4 To 5)\nsource(3, 5).Inner.Value = 73\nsource(3, 5).Label = \"source\"\ntarget = BuildRecords()",
	)); err != nil {
		t.Fatalf("initialize and assign Variant-returned multidimensional array: %v", err)
	}

	state := ctx.modules[normalizeIdentifier(module.Name)]
	source, err := state.variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	target, err := state.variables.Get("target")
	if err != nil {
		t.Fatal(err)
	}
	for _, index := range [][]int64{{2, 4}, {3, 5}} {
		sourceElement, sourceErr := source.ArrayAt(index)
		targetElement, targetErr := target.ArrayAt(index)
		if sourceErr != nil || targetErr != nil {
			t.Fatalf("read source/target element at %v: %v / %v", index, sourceErr, targetErr)
		}
		sourceIdentity, sourceErr := sourceElement.UserDefinedTypeIdentity()
		targetIdentity, targetErr := targetElement.UserDefinedTypeIdentity()
		wantOuter := ctx.userTypeIdentity("OuterRecord")
		if sourceErr != nil || targetErr != nil || sourceIdentity != wantOuter || targetIdentity != wantOuter {
			t.Fatalf("outer identities at %v = %q (%v), %q (%v); want %q", index, sourceIdentity, sourceErr, targetIdentity, targetErr, wantOuter)
		}
	}
	targetElement, err := target.ArrayAt([]int64{3, 5})
	if err != nil {
		t.Fatal(err)
	}
	inner, err := targetElement.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	if got, innerErr := inner.UserDefinedTypeIdentity(); innerErr != nil || got != ctx.userTypeIdentity("InnerRecord") {
		t.Fatalf("nested UDT identity = %q, %v; want %q", got, innerErr, ctx.userTypeIdentity("InnerRecord"))
	}
	value, err := inner.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 73 {
		t.Fatalf("nested value = %v, %v; want 73", value, valueErr)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"target(3, 5).Inner.Value = 99\ntarget(3, 5).Label = \"target\"",
	)); err != nil {
		t.Fatalf("mutate assigned target array: %v", err)
	}
	sourceElement, err := source.ArrayAt([]int64{3, 5})
	if err != nil {
		t.Fatal(err)
	}
	sourceInner, err := sourceElement.Field("Inner")
	if err != nil {
		t.Fatal(err)
	}
	sourceValue, err := sourceInner.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := sourceValue.Int64(); valueErr != nil || got != 73 {
		t.Fatalf("target mutation changed source nested value to %v, %v; want 73", sourceValue, valueErr)
	}
	sourceLabel, err := sourceElement.Field("Label")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := sourceLabel.Text(); got != "source" {
		t.Fatalf("target mutation changed source label to %q; want source", got)
	}
}
