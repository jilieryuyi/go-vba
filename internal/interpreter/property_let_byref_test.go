package interpreter

import (
"errors"
"github.com/jilieryuyi/go-vba/internal/ast"
"github.com/jilieryuyi/go-vba/internal/runtime"
"github.com/jilieryuyi/go-vba/internal/semantic"
"testing"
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
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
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

func TestClassPropertyLetByRefUDTArrayRejectsForeignNestedIdentityBeforeMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	innerType := &ast.TypeReference{Name: "InnerRecord"}
	outerType := &ast.TypeReference{Name: "OuterRecord"}
	standard := &ast.Module{
		Name: "PropertyLetUDTArrayIdentitySource",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: innerType},
			}},
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: outerType, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("0")}},
			}}},
		},
	}
	if err := ctx.RegisterModule(standard); err != nil {
		t.Fatalf("register source module: %v", err)
	}
	classModule := &ast.Module{
		Name: "ByRefUDTArrayIdentityPropertyHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{},
	}
	classModule.Declarations = []ast.Declaration{
		&ast.ProcedureDeclaration{
			Kind: ast.PropertyLetProcedure,
			Name: "Items",
			Parameters: []*ast.Parameter{{
				Name: "newItems", Type: outerType, Passing: ast.ByRef,
				IsArray: true, Dimensions: []*ast.ArrayBound{{}},
			}},
			Body: parseStatementsForContext("newItems(0).Inner.Value = 777"),
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByRefUDTArrayIdentityPropertyHolder"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("holder", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(standard.Name, parseStatementsForContext("records(0).Inner.Value = 12")); err != nil {
		t.Fatalf("initialize source array: %v", err)
	}

	state := ctx.modules[normalizeIdentifier(standard.Name)]
	arrayCell, err := state.variables.findVariable("records")
	if err != nil {
		t.Fatalf("find source array cell: %v", err)
	}
	foreignInner := runtime.UserDefinedValueWithIdentity(
		"InnerRecord", "{FOREIGN-PROJECT}.innerrecord",
		map[string]runtime.Variant{"Value": runtime.Long(99)},
	)
	foreignOuter := runtime.UserDefinedValueWithIdentity(
		"OuterRecord", ctx.userTypeIdentity("OuterRecord"),
		map[string]runtime.Variant{"Inner": foreignInner},
	)
	corrupted := arrayCell.value.Clone()
	if err := corrupted.SetArrayAt([]int64{0}, foreignOuter); err != nil {
		t.Fatalf("inject foreign nested declaration: %v", err)
	}
	arrayCell.value = corrupted

	err = ctx.Execute(parseStatementsForContext("holder.Items = records"))
	if !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("Property Let with foreign nested UDT array error = %v, want ErrUDTTypeMismatch", err)
	}

	after, err := arrayCell.currentValue()
	if err != nil {
		t.Fatalf("read source array after rejected assignment: %v", err)
	}
	element, err := after.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read source array element: %v", err)
	}
	inner, err := element.Field("Inner")
	if err != nil {
		t.Fatalf("read nested UDT after rejected assignment: %v", err)
	}
	value, err := inner.Field("Value")
	if err != nil {
		t.Fatalf("read nested field after rejected assignment: %v", err)
	}
	got, err := value.Int64()
	if err != nil || got != 99 {
		t.Fatalf("source nested value after rejected Property Let = %v, %v; want unchanged 99 (setter body must not run)", value, err)
	}
}

func TestClassPropertyLetByRefMultidimensionalUDTArrayAfterPreserve(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	innerType := &ast.TypeReference{Name: "InnerRecord"}
	outerType := &ast.TypeReference{Name: "OuterRecord"}
	standard := &ast.Module{
		Name: "PropertyLetPreservedUDTArraySource",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Inner", Type: innerType},
			}},
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: outerType, IsArray: true,
			}}},
		},
	}
	if err := ctx.RegisterModule(standard); err != nil {
		t.Fatalf("register source module: %v", err)
	}
	classModule := &ast.Module{
		Name: "PreservedUDTArrayPropertyHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Items",
				Parameters: []*ast.Parameter{{
					Name: "newItems", Type: outerType, Passing: ast.ByRef,
					IsArray: true, Dimensions: []*ast.ArrayBound{{}, {}},
				}},
				Body: parseStatementsForContext(
					"newItems(0, 1).Inner.Value = newItems(0, 1).Inner.Value + 5\n" +
						"newItems(1, 3).Inner.Value = newItems(1, 3).Inner.Value + 5",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New PreservedUDTArrayPropertyHolder"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("holder", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(standard.Name, parseStatementsForContext(
		"ReDim records(0 To 1, 1 To 2)\n" +
			"records(0, 1).Inner.Value = 12\n" +
			"records(1, 2).Inner.Value = 20\n" +
			"ReDim Preserve records(0 To 1, 1 To 3)",
	)); err != nil {
		t.Fatalf("initialize and preserve multidimensional UDT array: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("holder.Items = records")); err != nil {
		t.Fatalf("pass preserved multidimensional UDT array through Property Let: %v", err)
	}

	for _, check := range []struct {
		expression string
		want       int64
	}{
		{expression: "records(0, 1).Inner.Value", want: 17},
		{expression: "records(1, 2).Inner.Value", want: 20},
		{expression: "records(1, 3).Inner.Value", want: 5},
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(check.expression))
		if err != nil {
			t.Fatalf("evaluate %s after Property Let: %v", check.expression, err)
		}
		number, err := got.Int64()
		if err != nil || number != check.want {
			t.Fatalf("%s = %v, %v; want %d", check.expression, got, err, check.want)
		}
	}
}


// Property Let's value parameter follows the same ByRef l-value rules as an
// ordinary procedure parameter, including a field nested in a Variant array.
func TestClassPropertyLetByRefVariantArrayNestedUDTFieldWritesBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "ByRefPropertyLetVariantArrayField",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("newValue = newValue + 3"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByRefPropertyLetVariantArrayField"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("holder", instance); err != nil {
		t.Fatal(err)
	}
	values := runtime.Array([]runtime.Variant{
		runtime.UserDefinedValue("Record", map[string]runtime.Variant{"Count": runtime.Long(14)}),
	})
	if err := ctx.DeclareVariable("values", values); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("holder.Value = values(0).Count")); err != nil {
		t.Fatalf("assign Property Let with nested UDT field ByRef: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("values(0).Count"))
	if err != nil {
		t.Fatalf("read caller nested field: %v", err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 17 {
		t.Fatalf("values(0).Count = %v, %v; want 17 after Property Let ByRef mutation", got, numberErr)
	}
}


// Parentheses around a ByRef Property Let value expression force a temporary
// value, matching the language's ordinary procedure-argument semantics.
func TestClassPropertyLetParenthesizedByRefValueDoesNotMutateCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "ParenthesizedPropertyLetByRef",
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
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ParenthesizedPropertyLetByRef"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("holder", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("holder.Value = (sourceValue)")); err != nil {
		t.Fatalf("assign Property Let with parenthesized ByRef actual: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceValue"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := source.Int64(); numberErr != nil || number != 10 {
		t.Fatalf("sourceValue = %v, %v; want 10 because parentheses force ByVal", source, numberErr)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("holder.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := stored.Int64(); numberErr != nil || number != 11 {
		t.Fatalf("holder.Value = %v, %v; want 11 from mutation of the temporary", stored, numberErr)
	}
}


func TestClassPropertyLetByRefNumericValueParameterUsesLetCoercion(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByRefNumericPropertyLetHolder",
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
				Body: parseStatementsForContext("newValue = 2.5\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register numeric ByRef Property Let: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByRefNumericPropertyLetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = 1")); err != nil {
		t.Fatalf("assign numeric ByRef Property Let: %v", err)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := stored.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("item.Value = %v, %v; want 2 after Long Let-coercion", stored, valueErr)
	}
}
