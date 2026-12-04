package interpreter

import (
	"errors"
	"strings"
	"testing"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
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


func TestClassTypedArrayLifecycleThroughVBAStatements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	typesModule := &ast.Module{
		Name: "ClassArrayTypes",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Color", Members: []*ast.EnumMember{{Name: "Red"}, {Name: "Blue"}}},
			&ast.UserTypeDeclaration{Name: "Point", Fields: []*ast.VariableDeclarator{{Name: "X", Type: &ast.TypeReference{Name: "Long"}}}},
		},
	}
	if err := ctx.RegisterModule(typesModule); err != nil {
		t.Fatalf("register shared types: %v", err)
	}
	enumType := &ast.TypeReference{Name: "Color"}
	udtType := &ast.TypeReference{Name: "Point"}
	classModule := &ast.Module{
		Name: "TypedArrayLifecycleHolder",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{
				{Name: "colors", Type: enumType, IsArray: true},
				{Name: "points", Type: udtType, IsArray: true},
				{Name: "fixedColors", Type: enumType, IsArray: true, Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("1")}}},
			}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "ResizeArrays", Body: parseStatementsForContext(
				"ReDim colors(-1 To 1)\nReDim points(-1 To 1)\n",
			)},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "GrowArrays", Body: parseStatementsForContext(
				"ReDim Preserve colors(-1 To 3)\nReDim Preserve points(-1 To 3)\n",
			)},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "ClearArrays", Body: parseStatementsForContext(
				"Erase colors\nErase points\nfixedColors(1) = 7\nErase fixedColors\n",
			)},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class module: %v", err)
	}
	instanceValue, err := ctx.Evaluate(parseExpressionForContext("New TypedArrayLifecycleHolder"))
	if err != nil {
		t.Fatalf("construct class instance: %v", err)
	}
	if err := ctx.DeclareVariable("holder", instanceValue); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"ResizeArrays", "GrowArrays"} {
		if err := ctx.Execute(parseStatementsForContext("holder." + method + "()")); err != nil {
			t.Fatalf("execute %s through VBA statements: %v", method, err)
		}
	}
	object, err := instanceValue.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	colorsCell, err := instance.arrayFieldCell("colors")
	if err != nil {
		t.Fatal(err)
	}
	pointsCell, err := instance.arrayFieldCell("points")
	if err != nil {
		t.Fatal(err)
	}
	assertEnumElement := func(stage string, cell *variable, index int64) {
		t.Helper()
		array, arrayErr := cell.currentValue()
		if arrayErr != nil {
			t.Fatalf("%s: read Enum array: %v", stage, arrayErr)
		}
		value, valueErr := array.ArrayAt([]int64{index})
		if valueErr != nil {
			t.Fatalf("%s: read Enum element: %v", stage, valueErr)
		}
		name, identity, ok := value.EnumType()
		if !ok || !strings.EqualFold(name, "Color") || identity != cell.declaredEnumIdentity {
			t.Fatalf("%s: Enum metadata = %q (%q, %v), want Color (%q)", stage, name, identity, ok, cell.declaredEnumIdentity)
		}
	}
	assertUDTElement := func(stage string, cell *variable, index int64) {
		t.Helper()
		array, arrayErr := cell.currentValue()
		if arrayErr != nil {
			t.Fatalf("%s: read UDT array: %v", stage, arrayErr)
		}
		value, valueErr := array.ArrayAt([]int64{index})
		if valueErr != nil {
			t.Fatalf("%s: read UDT element: %v", stage, valueErr)
		}
		name, nameErr := value.UserDefinedTypeName()
		identity, identityErr := value.UserDefinedTypeIdentity()
		wantIdentity := ctx.userTypeIdentity("Point")
		if nameErr != nil || identityErr != nil || !strings.EqualFold(name, "Point") || identity != wantIdentity {
			t.Fatalf("%s: UDT identity = %q (%q), errors=(%v,%v), want Point (%q)", stage, name, identity, nameErr, identityErr, wantIdentity)
		}
	}
	assertEnumElement("ReDim", colorsCell, -1)
	assertEnumElement("ReDim Preserve expansion", colorsCell, 3)
	assertUDTElement("ReDim", pointsCell, -1)
	assertUDTElement("ReDim Preserve expansion", pointsCell, 3)

	if err := ctx.Execute(parseStatementsForContext("holder.ClearArrays()")); err != nil {
		t.Fatalf("execute Erase statements: %v", err)
	}
	for name, cell := range map[string]*variable{"colors": colorsCell, "points": pointsCell} {
		array, arrayErr := cell.currentValue()
		if arrayErr != nil {
			t.Fatal(arrayErr)
		}
		bounds, boundsErr := array.ArrayBounds()
		if boundsErr != nil || len(bounds) != 0 {
			t.Fatalf("dynamic %s bounds after Erase = %v, err=%v; want unallocated", name, bounds, boundsErr)
		}
	}
	fixedCell, err := instance.arrayFieldCell("fixedColors")
	if err != nil {
		t.Fatal(err)
	}
	fixedArray, err := fixedCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	fixedBounds, err := fixedArray.ArrayBounds()
	if err != nil || len(fixedBounds) != 1 || fixedBounds[0].Lower != 0 || fixedBounds[0].Upper != 1 {
		t.Fatalf("fixed Enum array bounds after Erase = %v, err=%v; want 0 To 1", fixedBounds, err)
	}
	fixedElement, err := fixedArray.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := fixedElement.Int64(); numberErr != nil || number != 0 {
		t.Fatalf("fixed Enum element after Erase = %v, err=%v; want default 0", fixedElement, numberErr)
	}
	if enumName, enumIdentity, ok := fixedElement.EnumType(); !ok || !strings.EqualFold(enumName, "Color") || enumIdentity != fixedCell.declaredEnumIdentity {
		t.Fatalf("fixed Enum identity after Erase = %q (%q, %v)", enumName, enumIdentity, ok)
	}

	if err := ctx.Execute(parseStatementsForContext("holder.ResizeArrays()")); err != nil {
		t.Fatalf("ReDim after Erase through VBA statements: %v", err)
	}
	assertEnumElement("ReDim after Erase", colorsCell, -1)
	assertUDTElement("ReDim after Erase", pointsCell, -1)

	// Keep the runtime kind assertion explicit: UDT defaults must never
	// silently become Empty during the source-level lifecycle.
	newPoints, err := pointsCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	point, err := newPoints.ArrayAt([]int64{-1})
	if err != nil || point.Kind() != runtime.UserDefinedKind {
		t.Fatalf("new UDT element kind = %s, err=%v; want UserDefined", point.Kind(), err)
	}
}


func TestClassArrayFieldsRollbackMultiTargetReDimAndEraseOnWriterFailure(t *testing.T) {
	newHolder := func(t *testing.T) (*EvaluationContext, *classInstance, *variable, *variable) {
		t.Helper()
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		classModule := &ast.Module{
			Name: "TransactionalArrayHolder",
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
					{Name: "firstValues", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
					{Name: "secondValues", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
				}},
				&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Initialize", Body: parseStatementsForContext(
					"ReDim firstValues(0 To 1), secondValues(4 To 5)\n" +
						"firstValues(0) = 51\nsecondValues(4) = 62",
				)},
			},
		}
		if err := ctx.RegisterClassModule(classModule); err != nil {
			t.Fatal(err)
		}
		instanceValue, err := ctx.Evaluate(parseExpressionForContext("New TransactionalArrayHolder"))
		if err != nil {
			t.Fatal(err)
		}
		if err := ctx.DeclareVariable("holder", instanceValue); err != nil {
			t.Fatal(err)
		}
		if err := ctx.Execute(parseStatementsForContext("holder.Initialize()")); err != nil {
			t.Fatal(err)
		}
		object, err := instanceValue.Object()
		if err != nil {
			t.Fatal(err)
		}
		instance := object.(*classInstance)
		first, err := instance.arrayFieldCell("firstValues")
		if err != nil {
			t.Fatal(err)
		}
		second, err := instance.arrayFieldCell("secondValues")
		if err != nil {
			t.Fatal(err)
		}
		return ctx, instance, first, second
	}
	assertOriginal := func(t *testing.T, first, second *variable) {
		t.Helper()
		for name, item := range map[string]*variable{"firstValues": first, "secondValues": second} {
			value, err := item.currentValue()
			if err != nil {
				t.Fatal(err)
			}
			bounds, err := value.ArrayBounds()
			if err != nil || len(bounds) != 1 {
				t.Fatalf("%s bounds = %v, err=%v", name, bounds, err)
			}
			want := runtime.ArrayBound{Lower: 0, Upper: 1}
			if name == "secondValues" {
				want = runtime.ArrayBound{Lower: 4, Upper: 5}
			}
			if bounds[0] != want {
				t.Fatalf("%s bounds = %v, want %#v", name, bounds, want)
			}
		}
		for name, item := range map[string]*variable{"firstValues": first, "secondValues": second} {
			value, err := item.currentValue()
			if err != nil {
				t.Fatal(err)
			}
			index, want := int64(0), int64(51)
			if name == "secondValues" {
				index, want = 4, 62
			}
			element, err := value.ArrayAt([]int64{index})
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := element.Int64(); got != want {
				t.Fatalf("%s(%d) = %v, want %d", name, index, element, want)
			}
		}
	}
	failSecondWriter := func(second *variable) {
		second.writeValue = func(runtime.Variant, ast.AssignmentKind) error {
			return errors.New("simulated class-field writer failure")
		}
	}

	t.Run("ReDim", func(t *testing.T) {
		ctx, _, first, second := newHolder(t)
		failSecondWriter(second)
		if err := ctx.Execute(parseStatementsForContext("ReDim holder.firstValues(0 To 3), holder.secondValues(4 To 7)")); err == nil {
			t.Fatal("expected class field writer failure")
		}
		assertOriginal(t, first, second)
	})
	t.Run("Erase", func(t *testing.T) {
		ctx, _, first, second := newHolder(t)
		failSecondWriter(second)
		if err := ctx.Execute(parseStatementsForContext("Erase holder.firstValues, holder.secondValues")); err == nil {
			t.Fatal("expected class field writer failure")
		}
		assertOriginal(t, first, second)
	})
}
