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
