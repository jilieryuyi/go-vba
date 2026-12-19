package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/property_let_byref_error_semantics_test.go
// A runtime error after a Property Let body has started does not roll back
// writes performed through true ByRef aliases. Binding failures are tested
// separately: this case distinguishes call setup from callee execution.
func TestPropertyLetByRefChangesRemainVisibleWhenSetterReturnsError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "FailingByRefPropertyLetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("index = index + 1\nnewValue = newValue + 2\nMissingSetterContinuation"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Property Let: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New FailingByRefPropertyLetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceValue", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}

	err = ctx.Execute(parseStatementsForContext("holder.Item(indexValue) = sourceValue"))
	if err == nil {
		t.Fatal("expected the setter's unresolved continuation call to fail")
	}
	for name, want := range map[string]int64{"indexValue": 5, "sourceValue": 12} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s after setter error: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d because completed ByRef writes are not rolled back", name, value, valueErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// Source: internal/interpreter/property_let_byref_test.go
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

// Source: internal/interpreter/property_let_byval_test.go
func TestClassPropertyLetByValValueParameterDoesNotWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByValPropertyLetHolder",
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
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("newValue = newValue + 1\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register ByVal Property Let: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByValPropertyLetHolder"))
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
		t.Fatalf("assign Property Let with ByVal value argument: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceValue"))
	if err != nil {
		t.Fatal(err)
	}
	sourceNumber, err := source.Int64()
	if err != nil || sourceNumber != 10 {
		t.Fatalf("sourceValue = %v, %v; want 10 because ByVal must not write back", source, err)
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


// Property Let must also evaluate a ByVal value expression once. This is the
// scalar counterpart to the Property Set object-value regression.
func TestPropertyLetByValValueExpressionEvaluatedOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "PropertyLetByValSingleEvaluation",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "calls", Type: longType},
				{Name: "sourceValue", Type: longType},
				{Name: "stored", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "NextValue",
				ReturnType: longType,
				Body: parseStatementsForContext("calls = calls + 1\nNextValue = sourceValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Body: parseStatementsForContext("Value = stored"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("newValue = newValue + 1\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New PropertyLetByValSingleEvaluation"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.sourceValue = 10")); err != nil {
		t.Fatalf("initialize source value: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = item.NextValue()")); err != nil {
		t.Fatalf("assign Property Let from function result: %v", err)
	}
	calls, err := ctx.Evaluate(parseExpressionForContext("item.calls"))
	if err != nil {
		t.Fatalf("read function call count: %v", err)
	}
	if got, intErr := calls.Int64(); intErr != nil || got != 1 {
		t.Fatalf("item.calls = %v, %v; want 1 because the ByVal value expression must be evaluated once", calls, intErr)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatalf("read stored Property Let value: %v", err)
	}
	if got, intErr := stored.Int64(); intErr != nil || got != 11 {
		t.Fatalf("item.Value = %v, %v; want 11 after mutating the ByVal parameter", stored, intErr)
	}
}


func TestClassPropertyLetByValNumericParameterUsesLetCoercion(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ByValNumericPropertyLetHolder",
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
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("newValue = 2.5\nstored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register numeric ByVal Property Let: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ByValNumericPropertyLetHolder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Value = 1")); err != nil {
		t.Fatalf("assign numeric ByVal Property Let: %v", err)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := stored.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("item.Value = %v, %v; want 2 after Long Let-coercion in ByVal parameter cell", stored, valueErr)
	}
}

// Source: internal/interpreter/property_let_optional_byref_accessor_handler_test.go
// A Property Let accessor owns its error handler. A nested procedure mutates
// the forwarded Optional Variant ByRef argument and raises; Resume Next must
// continue in the accessor, without leaking its handler into the caller.
func TestPropertyLetOptionalByRefAccessorOwnHandlerPreservesStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "PropertyLetOptionalByRefAccessorHandler",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "mCaptured", Type: variantType},
				{Name: "mHandledNumber", Type: longType},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "MutateThenRaise",
				Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
				Body: parseStatementsForContext(
					"target = target + 1\nmCaptured = target\n" +
						"Err.Raise 723, \"property.let.nested\", \"nested mutation failed\"",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext(
					"On Error GoTo Handler\n" +
						"MutateThenRaise index\n" +
						"mCaptured = index\n" +
						"GoTo Done\n" +
						"Handler:\nmHandledNumber = Err.Number\nResume Next\n" +
						"Done:",
				),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Captured", ReturnType: variantType,
				Body: parseStatementsForContext("Captured = mCaptured"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "HandledNumber", ReturnType: longType,
				Body: parseStatementsForContext("HandledNumber = mHandledNumber"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New PropertyLetOptionalByRefAccessorHandler"))
	if err != nil {
		t.Fatalf("create class: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("callerValue", runtime.Long(30)); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"observed": runtime.Long(0),
		"mCapturedAfterOmitted": runtime.Long(0),
		"callerAfterOmitted": runtime.Long(0),
		"mCapturedAfterSupplied": runtime.Long(0),
		"handlerAfterCall": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"item.Value = 1\n" +
			"mCapturedAfterOmitted = item.Captured\n" +
			"callerAfterOmitted = callerValue\n" +
			"handlerAfterCall = item.HandledNumber\n" +
			"item.Value(callerValue) = 1\n" +
			"mCapturedAfterSupplied = item.Captured\n" +
			"handlerAfterCall = item.HandledNumber",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("accessor-local handler should consume nested failures: %v", err)
	}

	for name, want := range map[string]int64{
		"mCapturedAfterOmitted": 11,
		"callerAfterOmitted": 30,
		"mCapturedAfterSupplied": 31,
		"callerValue": 31,
		"handlerAfterCall": 723,
	} {
		value, readErr := ctx.Evaluate(parseExpressionForContext(name))
		if readErr != nil {
			t.Fatalf("read %s: %v", name, readErr)
		}
		if got, convErr := value.Int64(); convErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, convErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("Property Let handler state leaked into caller")
	}
}

// Source: internal/interpreter/property_let_optional_byref_nested_forwarding_test.go
// A defaulted Optional ByRef parameter has local storage, and forwarding it
// through another ByRef procedure must preserve that local boundary. A
// supplied argument, in contrast, must continue to reach caller storage.
func TestPropertyLetOptionalByRefDefaultNestedForwardingRespectsStorageBoundary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalByRefNestedForwarding",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mCaptured", Type: variantType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Advance",
				Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("target = target + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Advance index\nmCaptured = index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Captured",
				ReturnType: variantType,
				Body: parseStatementsForContext("Captured = mCaptured"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefNestedForwarding"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("callerIndex", runtime.Long(30)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("item.Value = 1")); err != nil {
		t.Fatalf("invoke with omitted default: %v", err)
	}
	mCaptured, err := ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 11 {
		t.Fatalf("mCaptured omitted default after nested ByRef forwarding = %v (%v), want 11", mCaptured, convErr)
	}
	caller, err := ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 30 {
		t.Fatalf("callerIndex after omitted default forwarding = %v (%v), want unchanged 30", caller, convErr)
	}

	if err := ctx.Execute(parseStatementsForContext("item.Value(index:=callerIndex) = 1")); err != nil {
		t.Fatalf("invoke with supplied ByRef variable: %v", err)
	}
	caller, err = ctx.Evaluate(parseExpressionForContext("callerIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 31 {
		t.Fatalf("callerIndex after supplied nested ByRef forwarding = %v (%v), want 31", caller, convErr)
	}
	mCaptured, err = ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 31 {
		t.Fatalf("mCaptured supplied value after nested ByRef forwarding = %v (%v), want 31", mCaptured, convErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// Source: internal/interpreter/property_let_optional_byref_variant_default_test.go
// A declared Optional Variant default is a local callee value even when the
// parameter is ByRef. A supplied argument must retain normal ByRef aliasing.
func TestPropertyLetOptionalByRefVariantDefaultIsLocalAndSuppliedValueAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalByRefVariantDefaultPropertyLet",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mCaptured", Type: variantType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("index = index + 1\nmCaptured = index"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "Captured",
				ReturnType: variantType,
				Body: parseStatementsForContext("Captured = mCaptured"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefVariantDefaultPropertyLet"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(20)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("item.Value = 1")); err != nil {
		t.Fatalf("invoke Property Let with omitted Optional Variant default: %v", err)
	}
	mCaptured, err := ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 11 {
		t.Fatalf("mCaptured omitted default = %v (%v), want 11", mCaptured, convErr)
	}
	caller, err := ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 20 {
		t.Fatalf("caller index after omitted default = %v (%v), want unchanged 20", caller, convErr)
	}

	if err := ctx.Execute(parseStatementsForContext("item.Value(index:=indexValue) = 1")); err != nil {
		t.Fatalf("invoke Property Let with supplied Optional ByRef Variant: %v", err)
	}
	caller, err = ctx.Evaluate(parseExpressionForContext("indexValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := caller.Int64(); convErr != nil || got != 21 {
		t.Fatalf("caller index after supplied ByRef = %v (%v), want 21", caller, convErr)
	}
	mCaptured, err = ctx.Evaluate(parseExpressionForContext("item.Captured"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := mCaptured.Int64(); convErr != nil || got != 21 {
		t.Fatalf("mCaptured supplied ByRef value = %v (%v), want 21", mCaptured, convErr)
	}
}

// Source: internal/interpreter/property_let_optional_byref_variant_missing_test.go
// Property Let must preserve the Missing sentinel for an omitted Optional
// Variant ByRef index. Explicit Empty and Nothing are supplied values, not
// omission, and must therefore make IsMissing return False.
func TestPropertyLetOptionalByRefVariantPreservesMissingState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	booleanType := &ast.TypeReference{Name: "Boolean"}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalByRefVariantPropertyLetMissing",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "omitted", Type: booleanType,
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure,
				Name: "WasOmitted",
				ReturnType: booleanType,
				Body: parseStatementsForContext("WasOmitted = omitted"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Value",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: variantType, Optional: true, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("omitted = IsMissing(index)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register Optional ByRef Variant Property Let: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefVariantPropertyLetMissing"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("emptyValue", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("nothingValue", runtime.Nothing()); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		stmt string
		want bool
	}{
		{name: "omitted", stmt: "item.Value = 1", want: true},
		{name: "named omitted placeholder", stmt: "item.Value(index:=) = 1", want: true},
		{name: "explicit Empty", stmt: "item.Value(index:=emptyValue) = 1", want: false},
		{name: "explicit Nothing", stmt: "item.Value(index:=nothingValue) = 1", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ctx.Execute(parseStatementsForContext(tc.stmt)); err != nil {
				t.Fatalf("%s: %v", tc.stmt, err)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("item.WasOmitted"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := value.Bool()
			if err != nil || got != tc.want {
				t.Fatalf("WasOmitted = %v (%v), want %v", got, err, tc.want)
			}
		})
	}
}

// Source: internal/interpreter/property_let_set_resume_next_byref_integration_test.go
// Caller Resume Next must catch both value and object property setter errors.
// Completed ByRef writes inside each accessor remain visible, while execution
// advances to the next caller statement and does not leak accessor frames.
func TestPropertyLetAndSetByRefErrorsFlowThroughCallerResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant"}
	forwarders := &ast.Module{
		Name: "PropertyLetSetResumeNextForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateLetArgumentsThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "index", Type: longType, Passing: ast.ByRef},
				{Name: "newValue", Type: variantType, Passing: ast.ByRef},
			}, nil,
				"index = index + 1\n"+
					"newValue = newValue + 2\n"+
					"Err.Raise 781, \"property.let.resume.next\", \"Property Let failed\""),
			procedure("MutateSetArgumentsThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "index", Type: longType, Passing: ast.ByRef},
				{Name: "newValue", Type: variantType, Passing: ast.ByRef},
			}, nil,
				"index = index + 1\n"+
					"Set newValue = Nothing\n"+
					"Err.Raise 782, \"property.set.resume.next\", \"Property Set failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register ByRef forwarders: %v", err)
	}
	module := &ast.Module{
		Name: "PropertyLetSetResumeNextHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("MutateLetArgumentsThenFail index, newValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: variantType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("MutateSetArgumentsThenFail index, newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New PropertyLetSetResumeNextHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]runtime.Variant{
		"letIndex": runtime.Long(10),
		"letValue": runtime.Long(20),
		"setIndex": runtime.Long(30),
		"sourceObject": runtime.ObjectValue(&testHostObject{}),
		"afterLet": runtime.Long(0),
		"afterSet": runtime.Long(0),
		"letErr": runtime.Long(0),
		"setErr": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"holder.Item(letIndex) = letValue\n" +
			"letErr = Err.Number\n" +
			"afterLet = afterLet + 1\n" +
			"Set holder.Child(setIndex) = sourceObject\n" +
			"setErr = Err.Number\n" +
			"afterSet = afterSet + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle Property Let and Set failures: %v", err)
	}

	for name, want := range map[string]int64{
		"letIndex": 11,
		"letValue": 22,
		"setIndex": 31,
		"letErr": 781,
		"setErr": 782,
		"afterLet": 1,
		"afterSet": 1,
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(name))
		if evalErr != nil {
			t.Fatalf("read %s: %v", name, evalErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	source, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	if source.Kind() != runtime.NothingKind {
		t.Errorf("sourceObject kind = %s; want Nothing after completed Property Set ByRef write", source.Kind())
	}
	assertErrMetadata(t, ctx, 782, "Property Set failed", "property.set.resume.next")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after Property Let/Set failures")
	}
}


// Duplicate caller locations must remain one alias even when the property
// accessor forwards them through another procedure frame before raising.
func TestPropertyLetNestedForwardingPreservesDuplicateByRefAliasOnResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	forwarders := &ast.Module{
		Name: "DuplicatePropertyLetForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateDuplicateIndicesThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil,
				"first = first + 1\n"+
					"second = second + 10\n"+
					"Err.Raise 783, \"property.let.duplicate.alias\", \"Duplicate alias setter failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register duplicate-alias forwarder: %v", err)
	}
	class := &ast.Module{
		Name: "DuplicatePropertyLetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("MutateDuplicateIndicesThenFail first, second"),
			},
		},
	}
	if err := ctx.RegisterClassModule(class); err != nil {
		t.Fatalf("register Property Let class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New DuplicatePropertyLetHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"holder.Item(sharedIndex, sharedIndex) = 1\n"+
			"capturedError = Err.Number\n"+
			"sharedIndex = sharedIndex + 100",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle duplicate-alias forwarded setter error: %v", err)
	}
	shared, err := ctx.Evaluate(parseExpressionForContext("sharedIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := shared.Int64(); valueErr != nil || got != 116 {
		t.Fatalf("sharedIndex = %v (%v), want 116; both forwarded formals must alias the same caller cell before caller continuation", shared, valueErr)
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 783 {
		t.Fatalf("capturedError = %v (%v), want 783", captured, valueErr)
	}
	assertErrMetadata(t, ctx, 783, "Duplicate alias setter failed", "property.let.duplicate.alias")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after duplicate-alias Property Let failure")
	}
}


// Property Set's implicit assigned-object parameter is ByVal in this
// signature. Duplicate indexed ByRef arguments must still alias through a
// nested call, while the assigned object remains isolated from that alias
// forwarding and the caller's Resume Next handles the raised error.
func TestPropertySetNestedDuplicateByRefIndicesResumeNextKeepsAssignedObjectIsolated(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	forwarders := &ast.Module{
		Name: "DuplicatePropertySetForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateDuplicateSetIndicesThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil,
				"first = first + 1\n"+
					"second = second + 10\n"+
					"Err.Raise 784, \"property.set.duplicate.alias\", \"Duplicate alias Property Set failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register duplicate-alias Property Set forwarder: %v", err)
	}
	class := &ast.Module{
		Name: "DuplicatePropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("MutateDuplicateSetIndicesThenFail first, second"),
			},
		},
	}
	if err := ctx.RegisterClassModule(class); err != nil {
		t.Fatalf("register Property Set class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New DuplicatePropertySetHolder"))
	if err != nil {
		t.Fatalf("create Property Set holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	sourceObject := &testHostObject{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(sourceObject)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"Set holder.Child(sharedIndex, sharedIndex) = sourceObject\n"+
			"capturedError = Err.Number\n"+
			"sharedIndex = sharedIndex + 100",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle duplicate-alias Property Set error: %v", err)
	}
	shared, err := ctx.Evaluate(parseExpressionForContext("sharedIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := shared.Int64(); valueErr != nil || got != 116 {
		t.Fatalf("sharedIndex = %v (%v), want 116 after both indexed ByRef aliases and caller continuation", shared, valueErr)
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 784 {
		t.Fatalf("capturedError = %v (%v), want 784", captured, valueErr)
	}
	assigned, err := ctx.Evaluate(parseExpressionForContext("sourceObject"))
	if err != nil {
		t.Fatal(err)
	}
	actual, valueErr := assigned.Object()
	if valueErr != nil || actual != sourceObject {
		t.Fatalf("sourceObject identity = %v (%v), want original object %p; implicit Property Set value is ByVal", actual, valueErr, sourceObject)
	}
	assertErrMetadata(t, ctx, 784, "Duplicate alias Property Set failed", "property.set.duplicate.alias")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after duplicate-alias Property Set failure")
	}
}


// Parentheses around the first indexed actual force a temporary slot. The
// second actual remains a true ByRef alias; nested forwarding must preserve
// that distinction rather than accidentally merging the two locations.
func TestPropertySetNestedParenthesizedAndTrueByRefSlotsStayDistinctOnResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	forwarders := &ast.Module{
		Name: "ParenthesizedPropertySetForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateParenthesizedAndAliasedThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "temporary", Type: longType, Passing: ast.ByRef},
				{Name: "actual", Type: longType, Passing: ast.ByRef},
			}, nil,
				"temporary = temporary + 1\n"+
					"actual = actual + 10\n"+
					"Err.Raise 785, \"property.set.parenthesized.alias\", \"Parenthesized alias boundary failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register parenthesized Property Set forwarder: %v", err)
	}
	class := &ast.Module{
		Name: "ParenthesizedPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "temporary", Type: longType, Passing: ast.ByRef},
					{Name: "actual", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("MutateParenthesizedAndAliasedThenFail temporary, actual"),
			},
		},
	}
	if err := ctx.RegisterClassModule(class); err != nil {
		t.Fatalf("register Property Set class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New ParenthesizedPropertySetHolder"))
	if err != nil {
		t.Fatalf("create Property Set holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"Set holder.Child((sharedIndex), sharedIndex) = sourceObject\n"+
			"capturedError = Err.Number\n"+
			"sharedIndex = sharedIndex + 100",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle parenthesized Property Set error: %v", err)
	}
	shared, err := ctx.Evaluate(parseExpressionForContext("sharedIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := shared.Int64(); valueErr != nil || got != 115 {
		t.Fatalf("sharedIndex = %v (%v), want 115; only the unparenthesized second actual may write through", shared, valueErr)
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 785 {
		t.Fatalf("capturedError = %v (%v), want 785", captured, valueErr)
	}
	assertErrMetadata(t, ctx, 785, "Parenthesized alias boundary failed", "property.set.parenthesized.alias")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after parenthesized Property Set failure")
	}
}


// Named arguments reorder the accessor's formal mapping, and the accessor
// reorders them again while forwarding. Both actuals intentionally identify
// the same caller cell; name-based binding must not split that alias.
func TestPropertySetNestedNamedReorderedDuplicateByRefAliasesResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	forwarders := &ast.Module{
		Name: "NamedReorderedPropertySetForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateNamedDuplicateIndicesThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil,
				"first = first + 1\n"+
					"second = second + 10\n"+
					"Err.Raise 786, \"property.set.named.alias\", \"Named reordered alias failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register named-reordered forwarder: %v", err)
	}
	class := &ast.Module{
		Name: "NamedReorderedPropertySetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Child",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("MutateNamedDuplicateIndicesThenFail(second:=second, first:=first)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(class); err != nil {
		t.Fatalf("register Property Set class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New NamedReorderedPropertySetHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"Set holder.Child(second:=sharedIndex, first:=sharedIndex) = sourceObject\n"+
			"capturedError = Err.Number\n"+
			"sharedIndex = sharedIndex + 100",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle named-reordered Property Set failure: %v", err)
	}
	shared, err := ctx.Evaluate(parseExpressionForContext("sharedIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := shared.Int64(); valueErr != nil || got != 116 {
		t.Fatalf("sharedIndex = %v (%v), want 116 after named/reordered alias forwarding", shared, valueErr)
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 786 {
		t.Fatalf("capturedError = %v (%v), want 786", captured, valueErr)
	}
	assertErrMetadata(t, ctx, 786, "Named reordered alias failed", "property.set.named.alias")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after named-reordered Property Set failure")
	}
}


// Property Let has a distinct setter dispatch path from Property Set. Keep
// its parenthesized temporary separate from the true caller ByRef cell even
// after named arguments are reordered through another procedure frame.
func TestPropertyLetNestedNamedParenthesizedAndTrueByRefSlotsStayDistinctOnResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	forwarders := &ast.Module{
		Name: "NamedParenthesizedPropertyLetForwarders",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateNamedLetIndicesThenFail", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: longType, Passing: ast.ByRef},
				{Name: "second", Type: longType, Passing: ast.ByRef},
			}, nil,
				"first = first + 1\n"+
					"second = second + 10\n"+
					"Err.Raise 787, \"property.let.named.parenthesized\", \"Named parenthesized Let failed\""),
		},
	}
	if err := ctx.RegisterModule(forwarders); err != nil {
		t.Fatalf("register named Property Let forwarder: %v", err)
	}
	class := &ast.Module{
		Name: "NamedParenthesizedPropertyLetHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("MutateNamedLetIndicesThenFail(second:=second, first:=first)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(class); err != nil {
		t.Fatalf("register Property Let class: %v", err)
	}
	holder, err := ctx.Evaluate(parseExpressionForContext("New NamedParenthesizedPropertyLetHolder"))
	if err != nil {
		t.Fatalf("create holder: %v", err)
	}
	if err := ctx.DeclareVariable("holder", holder); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n"+
			"holder.Item(second:=(sharedIndex), first:=sharedIndex) = 1\n"+
			"capturedError = Err.Number\n"+
			"sharedIndex = sharedIndex + 100",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle named Property Let failure: %v", err)
	}
	shared, err := ctx.Evaluate(parseExpressionForContext("sharedIndex"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := shared.Int64(); valueErr != nil || got != 106 {
		t.Fatalf("sharedIndex = %v (%v), want 106; parenthesized temporary must not write through", shared, valueErr)
	}
	captured, err := ctx.Evaluate(parseExpressionForContext("capturedError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := captured.Int64(); valueErr != nil || got != 787 {
		t.Fatalf("capturedError = %v (%v), want 787", captured, valueErr)
	}
	assertErrMetadata(t, ctx, 787, "Named parenthesized Let failed", "property.let.named.parenthesized")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after named Property Let failure")
	}
}
