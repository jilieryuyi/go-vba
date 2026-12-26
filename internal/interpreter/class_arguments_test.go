package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassMethodByRefAndOptionalDefaultArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "ArgumentService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Increment",
				Parameters: []*ast.Parameter{
					{Name: "target", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("target = target + 1"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.FunctionProcedure,
				Name:       "DefaultValue",
				ReturnType: longType,
				Parameters: []*ast.Parameter{
					{Name: "amount", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("3")},
				},
				Body: parseStatementsForContext("DefaultValue = amount"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	service, err := ctx.Evaluate(parseExpressionForContext("New ArgumentService"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", service); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(9)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("service.Increment counter")); err != nil {
		t.Fatal(err)
	}
	counter, err := ctx.Resolve("counter")
	if err != nil {
		t.Fatal(err)
	}
	converted, err := runtime.CDbl(counter)
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := converted.Float64(); number != 10 {
		t.Fatalf("ByRef counter = %v, want 10", counter)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("service.DefaultValue()"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := result.Int64(); number != 3 {
		t.Fatalf("Optional default result = %v, want 3", result)
	}
	named, err := ctx.Evaluate(parseExpressionForContext("service.DefaultValue(amount:=8)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := named.Int64(); number != 8 {
		t.Fatalf("named class member argument result = %v, want 8", named)
	}
}

func TestClassMethodArgumentFailuresMapToVBAErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "ArgumentErrors",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind:       ast.SubProcedure,
				Name:       "Accept",
				Parameters: []*ast.Parameter{{Name: "value", Passing: ast.ByVal}},
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	object, err := ctx.Evaluate(parseExpressionForContext("New ArgumentErrors"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("target", object); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		expression string
		number     int
	}{
		{"target.Accept()", runtime.ErrNumberArgumentNotOptional},
		{"target.Accept(1, 2)", runtime.ErrNumberWrongNumberOfArguments},
		{"target.Accept(other:=1)", runtime.ErrNumberNamedArgumentNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.expression, func(t *testing.T) {
			_, callErr := ctx.Evaluate(parseExpressionForContext(tc.expression))
			if callErr == nil {
				t.Fatal("expected argument binding error")
			}
			if got := runtime.MapError(callErr).Number; got != tc.number {
				t.Fatalf("VBA error number = %d, want %d; error: %v", got, tc.number, callErr)
			}
		})
	}
}

func TestClassPropertyLetOptionalIndexDefaultsBeforeValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "OptionalIndexedProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Value",
				ReturnType: longType,
				Body:       parseStatementsForContext("Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("2")},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = index + newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	item, err := ctx.Evaluate(parseExpressionForContext("New OptionalIndexedProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", item); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		statement string
		want      int64
	}{
		{"item.Item = 5", 7},
		{"item.Item(3) = 5", 8},
	}
	for _, tc := range cases {
		if err := ctx.Execute(parseStatementsForContext(tc.statement)); err != nil {
			t.Fatalf("%s: %v", tc.statement, err)
		}
		value, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Int64()
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Fatalf("%s produced %d, want %d", tc.statement, got, tc.want)
		}
	}
}

func TestClassPropertySetOptionalIndexDefaultsBeforeObjectValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	classModule := &ast.Module{
		Name: "OptionalIndexedObjectProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
				{Name: "mIndex", Type: longType},
				{Name: "mObject", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Index",
				ReturnType: longType,
				Body:       parseStatementsForContext("Index = mIndex"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Item",
				ReturnType: objectType,
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("4")},
				},
				Body:       parseStatementsForContext("mIndex = index\nSet Item = mObject"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertySetProcedure,
				Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("4")},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mIndex = index\nSet mObject = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	item, err := ctx.Evaluate(parseExpressionForContext("New OptionalIndexedObjectProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", item); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(&testHostObject{})); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		statement string
		want      int64
	}{
		{"Set item.Item = child", 4},
		{"Set item.Item(8) = child", 8},
	}
	for _, tc := range cases {
		if err := ctx.Execute(parseStatementsForContext(tc.statement)); err != nil {
			t.Fatalf("%s: %v", tc.statement, err)
		}
		value, err := ctx.Evaluate(parseExpressionForContext("item.Index"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Int64()
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Fatalf("%s produced index %d, want %d", tc.statement, got, tc.want)
		}
	}
}

func TestClassIndexedPropertyNamedArgumentsAndByRefWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "NamedByRefProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType, Body: parseStatementsForContext("Value = mValue")},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByRef},
					{Name: "column", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("2")},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("row = row + 1\nmValue = row + column + newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	object, err := ctx.Evaluate(parseExpressionForContext("New NamedByRefProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", object); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("rowIndex", runtime.Long(3)); err != nil {
		t.Fatal(err)
	}
	before, err := ctx.Resolve("rowIndex")
	if err != nil {
		t.Fatal(err)
	}
	if n, convErr := before.Int64(); convErr != nil || n != 3 {
		t.Fatalf("initial ByRef row index = %v (kind %v, conversion %v), want 3", before, before.Kind(), convErr)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Item(column:=4, row:=rowIndex) = 5")); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := got.Int64(); n != 13 {
		t.Fatalf("property value = %d, want 13", n)
	}
	row, err := ctx.Resolve("rowIndex")
	if err != nil {
		t.Fatal(err)
	}
	convertedRow, err := runtime.Convert(row, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	n, convErr := convertedRow.Int64()
	if convErr != nil || n != 4 {
		t.Fatalf("ByRef row index = %v (kind %v, conversion %v), want 4", row, row.Kind(), convErr)
	}
}

func TestClassIndexedPropertySetNamedArgumentsAndByRefWriteBack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	classModule := &ast.Module{
		Name: "NamedByRefObjectProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
				{Name: "mIndex", Type: longType},
				{Name: "mObject", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Index",
				ReturnType: longType, Body: parseStatementsForContext("Index = mIndex"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Child",
				ReturnType: objectType, Body: parseStatementsForContext("Set Child = mObject"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByRef},
					{Name: "column", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("2")},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("row = row + 1\nmIndex = row + column\nSet mObject = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	object, err := ctx.Evaluate(parseExpressionForContext("New NamedByRefObjectProperty"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", object); err != nil {
		t.Fatal(err)
	}
	childObject := &testHostObject{}
	child := runtime.ObjectValue(childObject)
	if err := ctx.DeclareVariable("child", child); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("rowIndex", runtime.Long(3)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set item.Item(column:=4, row:=rowIndex) = child")); err != nil {
		t.Fatal(err)
	}
	row, err := ctx.Resolve("rowIndex")
	if err != nil {
		t.Fatal(err)
	}
	convertedRow, err := runtime.Convert(row, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if n, convErr := convertedRow.Int64(); convErr != nil || n != 4 {
		t.Fatalf("Property Set ByRef row index = %v, want 4 (conversion error: %v)", row, convErr)
	}
	index, err := ctx.Evaluate(parseExpressionForContext("item.Index"))
	if err != nil {
		t.Fatal(err)
	}
	if n, convErr := index.Int64(); convErr != nil || n != 8 {
		t.Fatalf("Property Set index = %v, want 8 (conversion error: %v)", index, convErr)
	}
	storedChild, err := ctx.Evaluate(parseExpressionForContext("item.Child"))
	if err != nil {
		t.Fatal(err)
	}
	storedObject, err := storedChild.Object()
	if err != nil {
		t.Fatal(err)
	}
	if storedObject != childObject {
		t.Fatalf("Property Set stored object %T, want original child %T", storedObject, childObject)
	}
}

func TestHostClassInvocationSupportsOptionalDefaultsAndParamArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	classModule := &ast.Module{
		Name: "HostInvocationArguments",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "DefaultValue",
				Parameters: []*ast.Parameter{{
					Name: "amount", Type: longType, Passing: ast.ByVal,
					Optional: true, Default: parseExpressionForContext("7"),
				}},
				ReturnType: longType,
				Body: parseStatementsForContext("DefaultValue = amount"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "Sum",
				Parameters: []*ast.Parameter{{
					Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true,
				}},
				ReturnType: longType,
				Body: parseStatementsForContext("Sum = values(0) + values(1) + values(2)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostInvocationArguments"))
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

	defaultValue, err := instance.InvokeMember("DefaultValue", nil)
	if err != nil {
		t.Fatalf("invoke Optional member without argument: %v", err)
	}
	if got, _ := defaultValue.Int64(); got != 7 {
		t.Fatalf("Optional default result = %d, want 7", got)
	}

	sum, err := instance.InvokeMember("Sum", []runtime.Variant{
		runtime.Long(2), runtime.Long(3), runtime.Long(4),
	})
	if err != nil {
		t.Fatalf("invoke ParamArray member: %v", err)
	}
	if got, _ := sum.Int64(); got != 9 {
		t.Fatalf("ParamArray result = %d, want 9", got)
	}
}

func TestHostClassInvocationPreservesEmptyParamArrayAndMissingOptional(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	classModule := &ast.Module{
		Name: "HostInvocationEmptyArguments",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "Collect",
				Parameters: []*ast.Parameter{{
					Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true,
				}},
				ReturnType: variantType,
				Body: parseStatementsForContext("Collect = values"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "EchoOptional",
				Parameters: []*ast.Parameter{{
					Name: "value", Type: variantType, Passing: ast.ByVal, Optional: true,
				}},
				ReturnType: variantType,
				Body: parseStatementsForContext("EchoOptional = value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostInvocationEmptyArguments"))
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

	collected, err := instance.InvokeMember("Collect", nil)
	if err != nil {
		t.Fatalf("invoke empty ParamArray: %v", err)
	}
	if collected.Kind() != runtime.ArrayKind {
		t.Fatalf("empty ParamArray result kind = %v, want Array", collected.Kind())
	}
	bounds, err := collected.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0].Lower != 0 || bounds[0].Upper != -1 {
		t.Fatalf("empty ParamArray bounds = %#v, want bounds 0 To -1", bounds)
	}

	missing, err := instance.InvokeMember("EchoOptional", nil)
	if err != nil {
		t.Fatalf("invoke Optional Variant without a default: %v", err)
	}
	if missing.Kind() != runtime.MissingKind {
		t.Fatalf("omitted Optional Variant kind = %v, want Missing", missing.Kind())
	}
}

func TestHostClassInvocationReturnsByRefWriteBackValues(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "HostWriteBackService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Mutate",
				Parameters: []*ast.Parameter{
					{Name: "target", Type: longType, Passing: ast.ByRef},
					{Name: "copy", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("target = target + copy\ncopy = 999"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "MutateThenFail",
				Parameters: []*ast.Parameter{{Name: "target", Type: longType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("target = 99\nunknownName = 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostWriteBackService"))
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

	result, updated, err := instance.InvokeMemberWithWriteBack("Mutate", []runtime.Variant{
		runtime.Long(10), runtime.Long(5),
	})
	if err != nil {
		t.Fatalf("InvokeMemberWithWriteBack: %v", err)
	}
	if result.Kind() != runtime.EmptyKind {
		t.Fatalf("Sub result kind = %v, want Empty", result.Kind())
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d, want 2", len(updated))
	}
	if got, _ := updated[0].Int64(); got != 15 {
		t.Fatalf("ByRef write-back = %d, want 15", got)
	}
	if got, _ := updated[1].Int64(); got != 5 {
		t.Fatalf("ByVal argument changed to %d, want original value 5", got)
	}

	_, failedValues, callErr := instance.InvokeMemberWithWriteBack("MutateThenFail", []runtime.Variant{runtime.Long(12)})
	if callErr == nil {
		t.Fatal("expected procedure failure")
	}
	if len(failedValues) != 1 {
		t.Fatalf("failed call returned %d arguments, want 1", len(failedValues))
	}
	if got, _ := failedValues[0].Int64(); got != 12 {
		t.Fatalf("failed call exposed partial ByRef write-back %d, want original 12", got)
	}
}

func TestHostClassInvocationSupportsNamedOptionalAndByRefArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "NamedHostArguments",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Adjust",
				Parameters: []*ast.Parameter{
					{Name: "amount", Type: longType, Passing: ast.ByRef},
					{Name: "increment", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("2")},
				},
				Body: parseStatementsForContext("amount = amount + increment"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New NamedHostArguments"))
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

	_, updated, err := instance.InvokeMemberWithNamedArguments("Adjust", []HostCallArgument{
		{Name: "increment", Value: runtime.Long(5)},
		{Name: "amount", Value: runtime.Long(10)},
	})
	if err != nil {
		t.Fatalf("InvokeMemberWithNamedArguments: %v", err)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d, want 2", len(updated))
	}
	if got, _ := updated[0].Value.Int64(); got != 5 {
		t.Fatalf("named ByVal increment = %d, want 5", got)
	}
	if got, _ := updated[1].Value.Int64(); got != 15 {
		t.Fatalf("named ByRef amount = %d, want 15", got)
	}

	_, defaulted, err := instance.InvokeMemberWithNamedArguments("Adjust", []HostCallArgument{
		{Name: "amount", Value: runtime.Long(7)},
	})
	if err != nil {
		t.Fatalf("invoke with omitted Optional argument: %v", err)
	}
	if got, _ := defaulted[0].Value.Int64(); got != 9 {
		t.Fatalf("omitted Optional ByRef argument = %d, want 9 (7 + default 2)", got)
	}
}

func TestHostClassSupportsNamedPropertyLetArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "NamedHostProperty",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = newValue + index"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: longType, Body: parseStatementsForContext("Value = mValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New NamedHostProperty"))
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
	hostObject, err := HostObjectFromVariant(value)
	if err != nil {
		t.Fatalf("obtain HostObject contract: %v", err)
	}
	if hostObject.VBATypeName() != "NamedHostProperty" {
		t.Fatalf("HostObject VBA type = %q", hostObject.VBATypeName())
	}
	if _, err := instance.AssignPropertyWithNamedArguments("Item", []HostCallArgument{
		{Name: "newValue", Value: runtime.Long(40)},
		{Name: "index", Value: runtime.Long(2)},
	}, ast.LetAssignment); err != nil {
		t.Fatalf("named host Property Let: %v", err)
	}
	got, err := instance.ReadMember("Value")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := got.Int64(); number != 42 {
		t.Fatalf("property value = %d, want 42", number)
	}
}

func TestHostObjectFromVariantRejectsNonObjects(t *testing.T) {
	if _, err := HostObjectFromVariant(runtime.Long(1)); err == nil {
		t.Fatal("expected non-object Variant to be rejected")
	}
	if _, err := HostObjectFromVariant(runtime.Nothing()); err == nil {
		t.Fatal("expected Nothing to be rejected")
	}
}

func TestHostObjectDefaultMemberUsesUnifiedInvocationContract(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "HostDefaultItem",
		Kind: ast.ClassModule,
		Attributes: []*ast.Attribute{{Name: "Item.VB_UserMemId", Value: parseExpressionForContext("0")}},
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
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
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = newValue + index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostDefaultItem"))
	if err != nil {
		t.Fatal(err)
	}
	hostObject, err := HostObjectFromVariant(value)
	if err != nil {
		t.Fatal(err)
	}
	if name, err := hostObject.DefaultMemberName(); err != nil || name != "Item" {
		t.Fatalf("default member = %q, err = %v; want Item", name, err)
	}
	updated, err := hostObject.AssignDefaultPropertyWithNamedArguments([]HostCallArgument{
		{Name: "newValue", Value: runtime.Long(40)},
		{Name: "index", Value: runtime.Long(2)},
	}, ast.LetAssignment)
	if err != nil {
		t.Fatalf("assign default property: %v", err)
	}
	if len(updated) != 2 {
		t.Fatalf("default property write-back length = %d, want 2", len(updated))
	}
	result, _, err := hostObject.InvokeDefaultMemberWithNamedArguments([]HostCallArgument{
		{Name: "index", Value: runtime.Long(2)},
	})
	if err != nil {
		t.Fatalf("invoke default property: %v", err)
	}
	if number, _ := result.Int64(); number != 44 {
		t.Fatalf("default property result = %d, want 44", number)
	}
}


func TestClassMethodArgumentExpressionsEvaluateInSourceOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ClassArgumentEvaluationOrder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "sequenceCounter", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Sequence", ReturnType: longType,
				Body: parseStatementsForContext("Sequence = sequenceCounter"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "NextValue", ReturnType: longType,
				Body: parseStatementsForContext("sequenceCounter = sequenceCounter + 1\nNextValue = sequenceCounter"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "Combine", ReturnType: longType,
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByVal},
					{Name: "second", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Combine = first * 10 + second"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	object, err := ctx.Evaluate(parseExpressionForContext("New ClassArgumentEvaluationOrder"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", object); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("service.Combine(second:=service.NextValue(), first:=service.NextValue())"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := value.Int64(); convErr != nil || got != 21 {
		t.Fatalf("named class method result = %v, %v; want 21", value, convErr)
	}
	sequence, err := ctx.Evaluate(parseExpressionForContext("service.Sequence"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := sequence.Int64(); convErr != nil || got != 2 {
		t.Fatalf("class argument side effects = %v, %v; want 2", sequence, convErr)
	}
}

func TestInvalidClassMethodArgumentShapeDoesNotEvaluateEarlierArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "ClassArgumentPreflight",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "sequenceCounter", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyGetProcedure, Name: "Sequence", ReturnType: longType,
				Body: parseStatementsForContext("Sequence = sequenceCounter"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "NextValue", ReturnType: longType,
				Body: parseStatementsForContext("sequenceCounter = sequenceCounter + 1\nNextValue = sequenceCounter"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Accept",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByVal},
					{Name: "second", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("0")},
				},
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatal(err)
	}
	object, err := ctx.Evaluate(parseExpressionForContext("New ClassArgumentPreflight"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", object); err != nil {
		t.Fatal(err)
	}

	for _, expression := range []string{
		"service.Accept(service.NextValue(), unknown:=1)",
		"service.Accept(first:=1, service.NextValue())",
		"service.Accept(first:=1, FIRST:=2)",
	} {
		t.Run(expression, func(t *testing.T) {
			if _, callErr := ctx.Evaluate(parseExpressionForContext(expression)); callErr == nil {
				t.Fatalf("%s: expected argument binding error", expression)
			}
			sequence, evalErr := ctx.Evaluate(parseExpressionForContext("service.Sequence"))
			if evalErr != nil {
				t.Fatal(evalErr)
			}
			if got, convErr := sequence.Int64(); convErr != nil || got != 0 {
				t.Fatalf("%s evaluated an earlier argument: sequence = %v, %v; want 0", expression, sequence, convErr)
			}
		})
	}
}


func TestClassMethodOptionalDefaultUsesInstanceScope(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("DefaultValue", runtime.Long(99)); err != nil {
		t.Fatal(err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalDefaultInstanceScope",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "DefaultValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("DefaultValue = 7"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "ReadDefault",
				Parameters: []*ast.Parameter{{
					Name: "value", Type: longType, Passing: ast.ByVal,
					Optional: true, Default: parseExpressionForContext("DefaultValue"),
				}},
				ReturnType: longType,
				Body: parseStatementsForContext("ReadDefault = value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil {
		t.Fatalf("register class: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalDefaultInstanceScope"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("item.ReadDefault()"))
	if err != nil {
		t.Fatalf("invoke class method with omitted Optional argument: %v", err)
	}
	converted, err := runtime.Convert(value, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := converted.Int64(); got != 7 {
		t.Fatalf("class Optional default resolved in caller scope = %d, want instance field value 7", got)
	}
}


func TestClassOptionalDefaultResolvesInstanceFieldInsteadOfCallerShadow(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "OptionalDefaultArithmeticScope",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Access: ast.PrivateAccess,
				Variables: []*ast.VariableDeclarator{{Name: "seed", Type: longType}},
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("seed = 40"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "DefaultValue",
				ReturnType: longType,
				Parameters: []*ast.Parameter{{
					Name: "fallback", Type: longType, Passing: ast.ByVal,
					Optional: true, Default: parseExpressionForContext("seed + 2"),
				}},
				Body: parseStatementsForContext("DefaultValue = fallback"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalDefaultArithmeticScope"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("seed", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}

	result, err := ctx.Evaluate(parseExpressionForContext("service.DefaultValue()"))
	if err != nil {
		t.Fatalf("invoke class method with omitted Optional: %v", err)
	}
	if got, err := result.Int64(); err != nil || got != 42 {
		t.Fatalf("class Optional default = %v, %v; want instance field value 42", result, err)
	}
	callerSeed, err := ctx.Resolve("seed")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := callerSeed.Int64(); err != nil || got != 7 {
		t.Fatalf("caller seed = %v, %v; want 7", callerSeed, err)
	}
}


func TestClassOptionalDefaultRestoresInstanceAfterNestedMethodCall(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "OptionalDefaultNestedClassScope",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{
				Name: "seed", Type: longType,
			}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "SetSeed",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("seed = value"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "ReadSeed",
				ReturnType: longType, Body: parseStatementsForContext("ReadSeed = seed"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "DefaultValue",
				Parameters: []*ast.Parameter{{
					Name: "fallback", Type: longType, Passing: ast.ByVal,
					Optional: true, Default: parseExpressionForContext("ReadSeed() + seed"),
				}},
				ReturnType: longType,
				Body: parseStatementsForContext("DefaultValue = fallback"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "FailingDefault",
				Parameters: []*ast.Parameter{{
					Name: "fallback", Type: longType, Passing: ast.ByVal,
					Optional: true, Default: parseExpressionForContext("ReadSeed() / 0"),
				}},
				ReturnType: longType,
				Body: parseStatementsForContext("FailingDefault = fallback"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalDefaultNestedClassScope"))
	if err != nil {
		t.Fatalf("create class instance: %v", err)
	}
	if err := ctx.DeclareVariable("service", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("seed", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("service.SetSeed 40")); err != nil {
		t.Fatalf("initialize instance field: %v", err)
	}

	result, err := ctx.Evaluate(parseExpressionForContext("service.DefaultValue()"))
	if err != nil {
		t.Fatalf("evaluate class Optional default after nested method call: %v", err)
	}
	if got, convErr := runtime.Convert(result, runtime.LongKind); convErr != nil {
		t.Fatal(convErr)
	} else if number, _ := got.Int64(); number != 80 {
		t.Fatalf("class Optional default = %v, want 80 (instance field 40 evaluated after nested method)", result)
	}
	callerSeed, err := ctx.Resolve("seed")
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := callerSeed.Int64(); convErr != nil || got != 7 {
		t.Fatalf("caller seed after class Optional default = %v, %v; want 7", callerSeed, convErr)
	}

	explicit, err := ctx.Evaluate(parseExpressionForContext("service.DefaultValue(9)"))
	if err != nil {
		t.Fatalf("call class method with explicit Optional argument: %v", err)
	}
	if got, convErr := explicit.Int64(); convErr != nil || got != 9 {
		t.Fatalf("explicit class Optional argument = %v, %v; want 9", explicit, convErr)
	}

	if _, err := ctx.Evaluate(parseExpressionForContext("service.FailingDefault()")); err == nil {
		t.Fatal("expected Optional default evaluation to fail on division by zero")
	}
	if ctx.Variables != ctx.rootVariables || ctx.currentModule != nil || ctx.currentObject.Kind() != runtime.NothingKind {
		t.Fatalf("class Optional default error leaked execution frame: variablesRoot=%v module=%v currentObject=%s",
			ctx.Variables == ctx.rootVariables, ctx.currentModule, ctx.currentObject.Kind())
	}
	callerSeed, err = ctx.Resolve("seed")
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := callerSeed.Int64(); convErr != nil || got != 7 {
		t.Fatalf("caller seed after failed Optional default = %v, %v; want 7", callerSeed, convErr)
	}
}


func TestClassPropertySetterSharedPlannerRejectsPositionalAfterNamedBeforeMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "SetterPlannerPreflight",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value", ReturnType: longType, Body: parseStatementsForContext("Value = stored")},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "row", Type: longType, Passing: ast.ByVal},
					{Name: "column", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("2")},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("stored = row + column + newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	object, err := ctx.Evaluate(parseExpressionForContext("New SetterPlannerPreflight"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", object); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("item.Item(1, 2) = 99")); err != nil {
		t.Fatal(err)
	}
	before, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := before.Int64(); got != 102 {
		t.Fatalf("initial property value = %v, want 102", before)
	}

	err = ctx.Execute(parseStatementsForContext("item.Item(column:=5, 7) = 8"))
	if err == nil {
		t.Fatal("expected positional-after-named property index to fail")
	}
	after, readErr := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got, _ := after.Int64(); got != 102 {
		t.Fatalf("property value changed before invalid binding was rejected: %v", after)
	}
}


func TestImplicitPropertyGetUsesSharedOptionalArgumentBinder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "ImplicitGetterBinding",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: longType,
				Parameters: []*ast.Parameter{
					{Name: "fallback", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("42")},
				},
				Body: parseStatementsForContext("Value = fallback"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	object, err := ctx.Evaluate(parseExpressionForContext("New ImplicitGetterBinding"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", object); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("item.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("implicit Property Get value = %v, want 42", value)
	}
}
