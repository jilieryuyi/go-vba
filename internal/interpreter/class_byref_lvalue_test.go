package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassByRefWritesBackToPropertyAndArrayElement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	boxClass := &ast.Module{
		Name: "ReferenceBox",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: longType,
				Body:       parseStatementsForContext("Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("mValue = value"),
			},
		},
	}
	serviceClass := &ast.Module{
		Name: "ReferenceService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Increment",
				Parameters: []*ast.Parameter{{Name: "target", Type: longType, Passing: ast.ByRef}},
				Body:       parseStatementsForContext("target = target + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(boxClass); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(serviceClass); err != nil {
		t.Fatal(err)
	}
	box, err := ctx.Evaluate(parseExpressionForContext("New ReferenceBox"))
	if err != nil {
		t.Fatal(err)
	}
	service, err := ctx.Evaluate(parseExpressionForContext("New ReferenceService"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("box", box); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", service); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("service.Increment(box.Value)")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("box.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 1 {
		t.Fatalf("ByRef property write-back = %v, want 1", value)
	}
	items := runtime.Array([]runtime.Variant{runtime.Long(10)})
	if err := ctx.DeclareVariable("items", items); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("service.Increment(items(0))")); err != nil {
		t.Fatal(err)
	}
	updated, err := ctx.Resolve("items")
	if err != nil {
		t.Fatal(err)
	}
	elements, err := updated.Elements()
	if err != nil {
		t.Fatal(err)
	}
	converted, err := runtime.Convert(elements[0], runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := converted.Int64(); number != 11 {
		t.Fatalf("ByRef array element write-back = %v, want 11", elements[0])
	}
}

func TestClassMethodParamArrayBindsToVariantArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "ParamArrayService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "SumThree",
				Parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true}},
				ReturnType: longType,
				Body:       parseStatementsForContext("SumThree = values(0) + values(1) + values(2)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	service, err := ctx.Evaluate(parseExpressionForContext("New ParamArrayService"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", service); err != nil {
		t.Fatal(err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("service.SumThree(2, 3, 4)"))
	if err != nil {
		t.Fatal(err)
	}
	converted, err := runtime.Convert(result, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := converted.Int64(); number != 9 {
		t.Fatalf("ParamArray result = %v, want 9", converted)
	}
}

func TestHostClassMethodByRefPreservesFixedStringMetadata(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	stringType := &ast.TypeReference{Name: "String"}
	fixedStringType := &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("2")}
	classModule := &ast.Module{
		Name: "HostByRefFixedString",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: stringType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Capture",
				Parameters: []*ast.Parameter{{Name: "value", Type: fixedStringType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("mValue = value"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: stringType,
				Body: parseStatementsForContext("Value = mValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostByRefFixedString"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class instance type = %T", object)
	}
	if _, err := instance.InvokeMember("Capture", []runtime.Variant{runtime.String("ABCDE")}); err != nil {
		t.Fatalf("host class method invocation: %v", err)
	}
	got, err := instance.ReadMember("Value")
	if err != nil {
		t.Fatal(err)
	}
	text, err := got.Text()
	if err != nil {
		t.Fatal(err)
	}
	if text != "AB" {
		t.Fatalf("ByRef class method argument = %q, want %q", text, "AB")
	}
}

func TestClassMethodByRefForwardsAliasedArrayElementArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	serviceClass := &ast.Module{
		Name: "AliasedArrayElementService",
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
		},
	}
	if err := ctx.RegisterClassModule(serviceClass); err != nil {
		t.Fatalf("register service class: %v", err)
	}
	service, err := ctx.Evaluate(parseExpressionForContext("New AliasedArrayElementService"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", service); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("items", runtime.Array([]runtime.Variant{runtime.Long(2)})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("service.ForwardAliases(items(0), items(0))")); err != nil {
		t.Fatalf("forward aliased array-element arguments: %v", err)
	}
	items, err := ctx.Resolve("items")
	if err != nil {
		t.Fatal(err)
	}
	element, err := items.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := element.Int64(); numberErr != nil || number != 6 {
		t.Fatalf("array element = %v, %v; want 6 after both ByRef aliases observe each other's writes", element, numberErr)
	}
}
