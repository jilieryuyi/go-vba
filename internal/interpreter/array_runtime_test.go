package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"\n\t"github.com/jilieryuyi/go-vba/internal/token"
)

func TestFixedLengthStringArrayReDimPreserveAndEraseLifecycle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	source := `
Dim codes() As String * 2
ReDim codes(1 To 2)
codes(1) = "ABCDE"
codes(2) = "X"
ReDim Preserve codes(1 To 3)
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("ReDim Preserve fixed-length String array: %v", err)
	}
	for expression, want := range map[string]string{
		"codes(1)": "AB",
		"codes(2)": "X ",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatal(err)
		}
		actual, textErr := value.Text()
		if textErr != nil || actual != want {
			t.Fatalf("%s = %q, %v; want %q", expression, actual, textErr, want)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Erase codes")); err != nil {
		t.Fatalf("Erase fixed-length dynamic String array: %v", err)
	}
	array, err := ctx.Resolve("codes")
	if err != nil {
		t.Fatal(err)
	}
	if array.IsArrayAllocated() {
		t.Fatal("Erase must leave a dynamic String array unallocated")
	}
	defaultValue, err := array.ArrayElementDefault()
	if err != nil {
		t.Fatal(err)
	}
	if actual, textErr := defaultValue.Text(); textErr != nil || actual != "  " {
		t.Fatalf("array default after Erase = %q, %v; want two spaces", actual, textErr)
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim codes(5 To 5)")); err != nil {
		t.Fatalf("ReDim after Erase: %v", err)
	}
	zero, err := ctx.Evaluate(parseExpressionForContext("codes(5)"))
	if err != nil {
		t.Fatal(err)
	}
	if actual, textErr := zero.Text(); textErr != nil || actual != "  " {
		t.Fatalf("new element after ReDim = %q, %v; want two spaces", actual, textErr)
	}
}

func TestReDimMultidimensionalArrayPreserveAndErase(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	source := `
Dim values()
ReDim values(1 To 2, -1 To 0)
values(1, -1) = 10
values(1, 0) = 20
ReDim Preserve values(1 To 2, -1 To 2)
values(2, 2) = 30
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("values(1, -1)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := first.Int64(); number != 10 {
		t.Fatalf("first array value = %v, want 10", first)
	}
	last, err := ctx.Evaluate(parseExpressionForContext("values(2, 2)"))
	if err != nil {
		t.Fatal(err)
	}
	converted, err := runtime.Convert(last, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := converted.Int64(); number != 30 {
		t.Fatalf("new preserved dimension value = %v, want 30", last)
	}
	if err := ctx.Execute(parseStatementsForContext("Erase values")); err != nil {
		t.Fatal(err)
	}
	array, err := ctx.Resolve("values")
	if err != nil {
		t.Fatal(err)
	}
	if array.IsArrayAllocated() {
		t.Fatal("dynamic array should be unallocated after Erase")
	}
}

func TestFixedArrayEraseResetsElementsAndKeepsBounds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	source := `
Dim values(1 To 2) As Long
values(1) = 8
Erase values
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("values(1)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 0 {
		t.Fatalf("fixed array value after Erase = %v, want 0", value)
	}
}

func TestArrayElementAssignmentUsesDeclaredTypeAndLetSetRules(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	source := `
Dim numbers(0 To 1) As Long
numbers(0) = "7"
Dim values()
ReDim values(0 To 0)
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	number, err := ctx.Evaluate(parseExpressionForContext("numbers(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := number.Int64(); value != 7 {
		t.Fatalf("typed array element = %v, want Long 7", number)
	}

	objectValue := runtime.ObjectValue(&struct{ ID int }{ID: 1})
	if err := ctx.DeclareVariable("objectValue", objectValue); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Let values(0) = objectValue")); err == nil {
		t.Fatal("Let assignment must reject an object reference in an array element")
	}
	if err := ctx.Execute(parseStatementsForContext("Set values(0) = objectValue")); err != nil {
		t.Fatal(err)
	}
	stored, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if stored.Kind() != runtime.ObjectKind {
		t.Fatalf("array element kind = %s, want Object", stored.Kind())
	}
}


func TestDynamicUDTArrayReDimPreserveAndEraseLifecycle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	module := &ast.Module{
		Name: "DynamicUDTArrayLifecycle",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Point",
				Fields: []*ast.VariableDeclarator{
					{Name: "X", Type: &ast.TypeReference{Name: "Long"}},
					{Name: "Y", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "points", Type: &ast.TypeReference{Name: "Point"}, IsArray: true},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule("DynamicUDTArrayLifecycle", parseStatementsForContext(`
ReDim points(-2 To 0)
points(-2).X = 10
points(-1).X = 20
points(0).Y = 30
ReDim Preserve points(-2 To 2)
`)); err != nil {
		t.Fatalf("ReDim Preserve UDT array: %v", err)
	}
	array, err := ctx.modules[normalizeIdentifier("DynamicUDTArrayLifecycle")].variables.Get("points")
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		index []int64
		field string
		want  int64
	}{
		{[]int64{-2}, "X", 10},
		{[]int64{-1}, "X", 20},
		{[]int64{0}, "Y", 30},
	} {
		item, itemErr := array.ArrayAt(check.index)
		if itemErr != nil {
			t.Fatal(itemErr)
		}
		value, fieldErr := item.Field(check.field)
		if fieldErr != nil {
			t.Fatal(fieldErr)
		}
		number, numberErr := value.Int64()
		if numberErr != nil || number != check.want {
			t.Fatalf("points(%d).%s = %v, %v; want %d", check.index[0], check.field, value, numberErr, check.want)
		}
	}
	bounds, err := array.ArrayBounds()
	if err != nil {
		t.Fatal(err)
	}
	if len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -2, Upper: 2}) {
		t.Fatalf("bounds after Preserve = %#v, want -2 To 2", bounds)
	}
	identityBefore, err := array.ArrayAt([]int64{-2})
	if err != nil {
		t.Fatal(err)
	}
	identity, err := identityBefore.UserDefinedTypeIdentity()
	if err != nil || identity == "" {
		t.Fatalf("UDT element identity = %q, %v; want non-empty", identity, err)
	}
	if err := ctx.ExecuteModule("DynamicUDTArrayLifecycle", parseStatementsForContext("Erase points")); err != nil {
		t.Fatalf("Erase dynamic UDT array: %v", err)
	}
	array, err = ctx.modules[normalizeIdentifier("DynamicUDTArrayLifecycle")].variables.Get("points")
	if err != nil {
		t.Fatal(err)
	}
	if array.IsArrayAllocated() {
		t.Fatal("dynamic UDT array must be unallocated after Erase")
	}
	if err := ctx.ExecuteModule("DynamicUDTArrayLifecycle", parseStatementsForContext("ReDim points(5 To 5)")); err != nil {
		t.Fatalf("ReDim after Erase: %v", err)
	}
	array, err = ctx.modules[normalizeIdentifier("DynamicUDTArrayLifecycle")].variables.Get("points")
	if err != nil {
		t.Fatal(err)
	}
	newElement, err := array.ArrayAt([]int64{5})
	if err != nil {
		t.Fatal(err)
	}
	newField, err := newElement.Field("X")
	if err != nil {
		t.Fatal(err)
	}
	newNumber, err := newField.Int64()
	if err != nil || newNumber != 0 {
		t.Fatalf("new UDT array element X = %d, %v; want 0", newNumber, err)
	}
	newIdentity, err := newElement.UserDefinedTypeIdentity()
	if err != nil || newIdentity != identity {
		t.Fatalf("new UDT element identity = %q, %v; want %q", newIdentity, err, identity)
	}
}


func TestMultiTargetReDimPreflightsEveryTargetBeforeMutation(t *testing.T) {
	t.Run("fixed array target", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.Execute(parseStatementsForContext(
			"Dim dynamicValues() As Long\n" +
				"Dim fixedValues(0 To 1) As Long",
		)); err != nil {
			t.Fatalf("declare arrays: %v", err)
		}
		err := ctx.Execute(parseStatementsForContext(
			"ReDim dynamicValues(0 To 2), fixedValues(0 To 2)",
		))
		if err == nil {
			t.Fatal("ReDim with a fixed array target must fail")
		}
		value, resolveErr := ctx.Resolve("dynamicValues")
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		if value.IsArrayAllocated() {
			t.Fatal("earlier dynamic array was allocated even though a later target failed")
		}
	})

	t.Run("invalid later bounds", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.Execute(parseStatementsForContext(
			"Dim firstValues() As Long\n" +
				"Dim secondValues() As Long",
		)); err != nil {
			t.Fatalf("declare arrays: %v", err)
		}
		err := ctx.Execute(parseStatementsForContext(
			"ReDim firstValues(0 To 2), secondValues(3 To 1)",
		))
		if err == nil {
			t.Fatal("ReDim with descending bounds must fail")
		}
		for _, name := range []string{"firstValues", "secondValues"} {
			value, resolveErr := ctx.Resolve(name)
			if resolveErr != nil {
				t.Fatal(resolveErr)
			}
			if value.IsArrayAllocated() {
				t.Fatalf("%s was allocated despite a later ReDim validation failure", name)
			}
		}
	})

	t.Run("valid targets commit together", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.Execute(parseStatementsForContext(
			"Dim firstValues() As Long\n" +
				"Dim secondValues() As Long",
		)); err != nil {
			t.Fatalf("declare arrays: %v", err)
		}
		if err := ctx.Execute(parseStatementsForContext(
			"ReDim firstValues(-1 To 1), secondValues(4 To 6)",
		)); err != nil {
			t.Fatalf("ReDim valid target list: %v", err)
		}
		for name, want := range map[string]runtime.ArrayBound{
			"firstValues":  {Lower: -1, Upper: 1},
			"secondValues": {Lower: 4, Upper: 6},
		} {
			value, resolveErr := ctx.Resolve(name)
			if resolveErr != nil {
				t.Fatal(resolveErr)
			}
			bounds, boundsErr := value.ArrayBounds()
			if boundsErr != nil || len(bounds) != 1 || bounds[0] != want {
				t.Fatalf("%s bounds = %v, err=%v; want %#v", name, bounds, boundsErr, want)
			}
		}
	})
}


func TestMultiTargetReDimPreserveAndDuplicateValidation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	source := `
Dim firstValues() As Long
Dim secondValues() As Long
ReDim firstValues(-1 To 1), secondValues(4 To 6)
firstValues(0) = 17
secondValues(5) = 29
ReDim Preserve firstValues(-1 To 3), secondValues(4 To 8)
`
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("multi-target ReDim Preserve: %v", err)
	}
	for expression, want := range map[string]int64{"firstValues(0)": 17, "secondValues(5)": 29} {
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != want {
			t.Fatalf("%s = %v, want %d", expression, value, want)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim firstValues(0 To 1), firstValues(2 To 3)")); err == nil {
		t.Fatal("duplicate target in one ReDim statement must fail")
	}
	boundsValue, err := ctx.Resolve("firstValues")
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := boundsValue.ArrayBounds()
	if err != nil || len(bounds) != 1 || bounds[0] != (runtime.ArrayBound{Lower: -1, Upper: 3}) {
		t.Fatalf("duplicate ReDim changed original bounds: %v, err=%v", bounds, err)
	}
}

func TestMultiTargetErasePreflightsAllTargets(t *testing.T) {
	t.Run("later non-array target leaves earlier array unchanged", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.Execute(parseStatementsForContext(`
Dim firstValues() As Long
Dim notAnArray As Long
ReDim firstValues(2 To 3)
firstValues(2) = 41
notAnArray = 9
`)); err != nil {
			t.Fatalf("setup: %v", err)
		}
		if err := ctx.Execute(parseStatementsForContext("Erase firstValues, notAnArray")); err == nil {
			t.Fatal("Erase must reject a non-array later target")
		}
		value, err := ctx.Evaluate(parseExpressionForContext("firstValues(2)"))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != 41 {
			t.Fatalf("firstValues(2) = %v after failed Erase, want 41", value)
		}
	})

	t.Run("valid dynamic and fixed arrays erase together", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.Execute(parseStatementsForContext(`
Dim dynamicValues() As Long
Dim fixedValues(1 To 2) As Long
ReDim dynamicValues(-2 To 0)
dynamicValues(-2) = 5
fixedValues(1) = 8
Erase dynamicValues, fixedValues
`)); err != nil {
			t.Fatalf("multi-target Erase: %v", err)
		}
		dynamic, err := ctx.Resolve("dynamicValues")
		if err != nil {
			t.Fatal(err)
		}
		if dynamic.IsArrayAllocated() {
			t.Fatal("dynamic array should be unallocated after Erase")
		}
		fixed, err := ctx.Evaluate(parseExpressionForContext("fixedValues(1)"))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := fixed.Int64(); got != 0 {
			t.Fatalf("fixedValues(1) = %v after Erase, want 0", fixed)
		}
	})

	t.Run("duplicate target rejected without mutation", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.Execute(parseStatementsForContext("Dim values() As Long: ReDim values(0 To 1): values(0) = 12")); err != nil {
			t.Fatal(err)
		}
		if err := ctx.Execute(parseStatementsForContext("Erase values, values")); err == nil {
			t.Fatal("duplicate Erase target must fail")
		}
		value, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != 12 {
			t.Fatalf("values(0) = %v after duplicate Erase, want 12", value)
		}
	})
}


func TestMultiTargetReDimRollsBackEarlierCellWhenLaterWriterFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.Execute(parseStatementsForContext(`
Dim firstValues() As Long
Dim secondValues() As Long
ReDim firstValues(0 To 1), secondValues(4 To 5)
firstValues(0) = 11
secondValues(4) = 22
`)); err != nil {
		t.Fatalf("setup: %v", err)
	}
	second, err := ctx.Variables.findVariable("secondValues")
	if err != nil {
		t.Fatal(err)
	}
	second.writeValue = func(runtime.Variant, ast.AssignmentKind) error {
		return errors.New("simulated host write failure")
	}
	if err := ctx.Execute(parseStatementsForContext("ReDim firstValues(0 To 3), secondValues(4 To 7)")); err == nil {
		t.Fatal("expected second target writer failure")
	}
	for name, want := range map[string]runtime.ArrayBound{
		"firstValues":  {Lower: 0, Upper: 1},
		"secondValues": {Lower: 4, Upper: 5},
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		bounds, boundsErr := value.ArrayBounds()
		if boundsErr != nil || len(bounds) != 1 || bounds[0] != want {
			t.Fatalf("%s bounds after failed commit = %v, err=%v; want %#v", name, bounds, boundsErr, want)
		}
	}
	for expression, want := range map[string]int64{"firstValues(0)": 11, "secondValues(4)": 22} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(expression))
		if evalErr != nil {
			t.Fatal(evalErr)
		}
		if got, _ := value.Int64(); got != want {
			t.Fatalf("%s = %v after failed commit, want %d", expression, value, want)
		}
	}
}

func TestMultiTargetEraseRollsBackEarlierCellWhenLaterWriterFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.Execute(parseStatementsForContext(`
Dim firstValues() As Long
Dim secondValues() As Long
ReDim firstValues(0 To 1), secondValues(4 To 5)
firstValues(0) = 31
secondValues(4) = 42
`)); err != nil {
		t.Fatalf("setup: %v", err)
	}
	second, err := ctx.Variables.findVariable("secondValues")
	if err != nil {
		t.Fatal(err)
	}
	second.writeValue = func(runtime.Variant, ast.AssignmentKind) error {
		return errors.New("simulated host write failure")
	}
	if err := ctx.Execute(parseStatementsForContext("Erase firstValues, secondValues")); err == nil {
		t.Fatal("expected second target writer failure")
	}
	for name, want := range map[string]runtime.ArrayBound{
		"firstValues":  {Lower: 0, Upper: 1},
		"secondValues": {Lower: 4, Upper: 5},
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		bounds, boundsErr := value.ArrayBounds()
		if boundsErr != nil || len(bounds) != 1 || bounds[0] != want {
			t.Fatalf("%s bounds after failed Erase = %v, err=%v; want %#v", name, bounds, boundsErr, want)
		}
	}
	for expression, want := range map[string]int64{"firstValues(0)": 31, "secondValues(4)": 42} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(expression))
		if evalErr != nil {
			t.Fatal(evalErr)
		}
		if got, _ := value.Int64(); got != want {
			t.Fatalf("%s = %v after failed Erase, want %d", expression, value, want)
		}
	}
}

func TestFixedLengthStringArrayElementByRefRetainsWidthAndCallerIsolation(t *testing.T) {
	for _, mode := range []struct {
		name string
		passing ast.PassingMode
		wantCallerChange bool
	}{
		{name: "ByRef", passing: ast.ByRef, wantCallerChange: true},
		{name: "ByVal", passing: ast.ByVal, wantCallerChange: false},
	} {
		t.Run(mode.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.Execute(parseStatementsForContext(`
Dim codes() As String * 2
ReDim codes(4 To 4)
codes(4) = "A"
`)); err != nil {
				t.Fatalf("declare fixed-length String array: %v", err)
			}
			procedure := &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ReplaceCode",
				Parameters: []*ast.Parameter{{
					Name: "code", Type: &ast.TypeReference{Name: "String"},
					Passing: mode.passing,
				}},
				Body: parseStatementsForContext(`code = "WXYZ"`),
			}
			if err := ctx.RegisterModule(&ast.Module{Name: "FixedStringArrayMutator", Declarations: []ast.Declaration{procedure}}); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext("FixedStringArrayMutator.ReplaceCode codes(4)")); err != nil {
				t.Fatalf("%s call with array element: %v", mode.name, err)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("codes(4)"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := value.Text()
			if err != nil {
				t.Fatal(err)
			}
			want := "A "
			if mode.wantCallerChange {
				want = "WX"
			}
			if got != want {
				t.Fatalf("%s caller element = %q, want %q", mode.name, got, want)
			}
		})
	}
}

func TestFixedLengthStringArrayElementByRefPreserveKeepsNormalizedValues(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.Execute(parseStatementsForContext(`
Dim codes() As String * 3
ReDim codes(-1 To 0)
codes(-1) = "AB"
codes(0) = "LONG"
`)); err != nil {
		t.Fatalf("initialize fixed-length array: %v", err)
	}
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure, Name: "Append",
		Parameters: []*ast.Parameter{{
			Name: "code", Type: &ast.TypeReference{Name: "String"}, Passing: ast.ByRef,
		}},
		Body: parseStatementsForContext(`code = code & "Z"`),
	}
	if err := ctx.RegisterModule(&ast.Module{Name: "FixedStringArrayPreserver", Declarations: []ast.Declaration{procedure}}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("FixedStringArrayPreserver.Append codes(-1)\nReDim Preserve codes(-1 To 2)")); err != nil {
		t.Fatalf("ByRef update and ReDim Preserve: %v", err)
	}
	for expression, want := range map[string]string{"codes(-1)": "ABZ", "codes(0)": "LON"} {
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Text()
		if err != nil || got != want {
			t.Fatalf("%s = %q, %v; want %q", expression, got, err, want)
		}
	}
	newValue, err := ctx.Evaluate(parseExpressionForContext("codes(2)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := newValue.Text(); err != nil || got != "   " {
		t.Fatalf("new preserved element = %q, %v; want three spaces", got, err)
	}
}


func TestExplicitIndexExpressionResolvesUDTArrayFieldLValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Base: 1})
	module := &ast.Module{
		Name: "ExplicitUDTArrayFieldIndex",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "LeafRecord",
				Fields: []*ast.VariableDeclarator{{
					Name: "Values",
					Type: &ast.TypeReference{Name: "Long"},
					IsArray: true,
					Dimensions: []*ast.ArrayBound{
						{
							Lower: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1"}},
							Upper: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1"}},
						},
						{
							Lower: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "-1"}},
							Upper: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "0"}},
						},
					},
				}},
			},
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{{
					Name: "Payload",
					Type: &ast.TypeReference{Name: "LeafRecord"},
				}},
			},
			&ast.VariableDeclaration{
				Variables: []*ast.VariableDeclarator{{
					Name: "record",
					Type: &ast.TypeReference{Name: "Record"},
				}},
			},
			&ast.ProcedureDeclaration{
				Name: "SetSecond",
				Kind: ast.SubProcedure,
				Parameters: []*ast.Parameter{{
					Name: "target",
					Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Record"},
				}, {
					Name: "other",
					Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Record"},
				}},
				Body: []ast.Statement{
					&ast.AssignmentStatement{
						Target: &ast.IndexExpression{
							Target: &ast.MemberExpression{
								Receiver: &ast.MemberExpression{
									Receiver: &ast.IdentifierExpression{Name: "target"},
									Name: "Payload",
								},
								Name: "Values",
						},
							Indices: []ast.Expression{
								&ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1"}},
								&ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "0"}},
							},
						},
						Value: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "92"}},
						Kind: ast.LetAssignment,
					},
					&ast.AssignmentStatement{
						Target: &ast.IndexExpression{
							Target: &ast.MemberExpression{
								Receiver: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "other"}, Name: "Payload"},
								Name: "Values",
							},
							Indices: []ast.Expression{
							&ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1"}},
							&ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "0"}},
						},
						},
						Value: &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "93"}},
						Kind: ast.LetAssignment,
					},
				},
			},
			&ast.ProcedureDeclaration{
				Name: "ForwardThird",
				Kind: ast.SubProcedure,
				Parameters: []*ast.Parameter{{
					Name: "outer",
					Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Record"},
				}, {
					Name: "outerAlias",
					Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Record"},
				}},
				Body: parseStatementsForContext("ForwardSecond outer, outerAlias"),
			},
			&ast.ProcedureDeclaration{
				Name: "ForwardSecond",
				Kind: ast.SubProcedure,
				Parameters: []*ast.Parameter{{
					Name: "forwarded",
					Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Record"},
				}, {
					Name: "forwardedAlias",
					Passing: ast.ByRef,
					Type: &ast.TypeReference{Name: "Record"},
				}},
				Body: parseStatementsForContext("SetSecond forwarded, forwardedAlias"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	expression := &ast.IndexExpression{
		Target: &ast.MemberExpression{
			Receiver: &ast.MemberExpression{
				Receiver: &ast.IdentifierExpression{Name: "record"},
				Name: "Payload",
			},
			Name: "Values",
		},
		Indices: []ast.Expression{
			&ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1"}},
			&ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "0"}},
		},
	}
	cell, err := ctx.resolveLValue(expression)
	if err != nil {
		t.Fatalf("resolve explicit UDT array field lvalue: %v", err)
	}
	if err := cell.assignValue(runtime.Long(91), ast.LetAssignment); err != nil {
		t.Fatalf("assign UDT array field element: %v", err)
	}
	value, err := ctx.Evaluate(expression)
	if err != nil {
		t.Fatalf("read explicit UDT array field index: %v", err)
	}
	if number, _ := value.Int64(); number != 91 {
		t.Fatalf("record.Payload.Values(1, 0) = %v, want 91", value)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ForwardThird record, record")); err != nil {
		t.Fatalf("invoke ByRef procedure with explicit indexed UDT field target: %v", err)
	}
	value, err = ctx.Evaluate(parseExpressionForContext("record.Payload.Values(1, 0)"))
	if err != nil {
		t.Fatalf("read ByRef-updated UDT array field: %v", err)
	}
	if number, _ := value.Int64(); number != 93 {
		t.Fatalf("record.Payload.Values(1, 0) after ByRef procedure = %v, want 93", value)
	}
}
