package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func procedure(name string, kind ast.ProcedureKind, parameters []*ast.Parameter, returnType *ast.TypeReference, body string) *ast.ProcedureDeclaration {
	return &ast.ProcedureDeclaration{
		Name: name, Kind: kind, Parameters: parameters, ReturnType: returnType,
		Body: parseStatementsForContext(body),
	}
}

func TestFunctionCallReturnsAssignedFunctionValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("DoubleIt", ast.FunctionProcedure,
			[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}}},
			&ast.TypeReference{Name: "Long"},
			"DoubleIt = value * 2"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("DoubleIt(21)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("function result = %d, want 42", got)
	}
}

func TestSubCallUsesIsolatedFrameAndCanUpdateModuleBinding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("total", runtime.Long(1)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("AddToTotal", ast.SubProcedure,
			[]*ast.Parameter{{Name: "amount", Passing: ast.ByVal}},
			nil,
			"Dim localOnly As Long\nlocalOnly = amount\ntotal = total + localOnly"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("AddToTotal(4)")); err != nil {
		t.Fatal(err)
	}
	total, _ := ctx.Variables.Get("total")
	if got, _ := total.Float64(); got != 5 {
		t.Fatalf("module total = %v, want 5", got)
	}
	if _, err := ctx.Variables.Get("localOnly"); !errors.Is(err, ErrUnknownVariable) {
		t.Fatalf("procedure local leaked into module scope: %v", err)
	}
}

func TestRecursiveFunctionUsesIndependentCallFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("Factorial", ast.FunctionProcedure,
			[]*ast.Parameter{{Name: "n", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}}},
			&ast.TypeReference{Name: "Long"},
			"If n <= 1 Then\n Factorial = 1\nElse\n Factorial = n * Factorial(n - 1)\nEnd If"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("Factorial(5)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 120 {
		t.Fatalf("Factorial(5) = %d, want 120", got)
	}
}

func TestProcedureCallRejectsUnsupportedParameterModes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NeedsByRef", ast.SubProcedure,
			[]*ast.Parameter{{Name: "value", Passing: ast.ByRef}}, nil, ""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	_, err := ctx.Evaluate(parseExpressionForContext("NeedsByRef(1)"))
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("ByRef call error = %v, want ErrUnsupportedArgument", err)
	}
}

func TestProcedureRegistrationRejectsDuplicateNamesAtomically(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("Work", ast.SubProcedure, nil, nil, ""),
		procedure("work", ast.SubProcedure, nil, nil, ""),
	}}
	if err := ctx.RegisterModule(module); !errors.Is(err, ErrDuplicateProcedure) {
		t.Fatalf("duplicate procedure registration error = %v", err)
	}
	if _, exists := ctx.procedures[normalizeIdentifier("Work")]; exists {
		t.Fatal("failed module registration left a partially registered procedure")
	}
}

func TestProcedureRegistrationDoesNotPartiallyCommitOnExistingName(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("Existing", ast.SubProcedure, nil, nil, ""),
	}}); err != nil {
		t.Fatal(err)
	}

	err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("NewProcedure", ast.SubProcedure, nil, nil, ""),
		procedure("existing", ast.SubProcedure, nil, nil, ""),
	}})
	if !errors.Is(err, ErrDuplicateProcedure) {
		t.Fatalf("duplicate procedure registration error = %v", err)
	}
	if _, exists := ctx.procedures[normalizeIdentifier("NewProcedure")]; exists {
		t.Fatal("failed module registration left NewProcedure registered")
	}
}

func TestByRefParameterWritesBackToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("value", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("Increment", ast.SubProcedure,
			[]*ast.Parameter{{Name: "item", Passing: ast.ByRef}},
			nil, "item = item + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Increment(value)")); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := got.Float64(); n != 5 {
		t.Fatalf("ByRef caller value = %v, want 5", n)
	}
}

func TestByValParameterDoesNotWriteBackToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("value", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("IncrementCopy", ast.SubProcedure,
			[]*ast.Parameter{{Name: "item", Passing: ast.ByVal}},
			nil, "item = item + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("IncrementCopy(value)")); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("value")
	if n, _ := got.Int64(); n != 4 {
		t.Fatalf("ByVal caller value = %v, want 4", n)
	}
}

func TestFixedLengthStringByValParameterNormalizesOnEntry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("EchoFixed", ast.FunctionProcedure,
			[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("3")}}},
			&ast.TypeReference{Name: "String"}, "EchoFixed = value"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	for expression, want := range map[string]string{
		"EchoFixed(\"ABCDE\")": "ABC",
		"EchoFixed(\"X\")":     "X  ",
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
		textValue, err := got.Text()
		if err != nil || textValue != want {
			t.Fatalf("%s = %q, %v; want %q", expression, textValue, err, want)
		}
	}
}

func TestFixedLengthStringByRefRequiresMatchingDeclaredLength(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "shortText", Type: &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("2")}},
		}},
		procedure("TouchFixed", ast.SubProcedure,
			[]*ast.Parameter{{Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("3")}}},
			nil, "value = \"abc\""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	_, err := ctx.Evaluate(parseExpressionForContext("TouchFixed(shortText)"))
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("ByRef fixed-length mismatch error = %v, want ErrUnsupportedArgument", err)
	}
}

func TestByRefCanBeForwardedThroughAnotherProcedure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("value", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("InnerIncrement", ast.SubProcedure,
			[]*ast.Parameter{{Name: "target", Passing: ast.ByRef}},
			nil, "target = target + 1"),
		procedure("ForwardIncrement", ast.SubProcedure,
			[]*ast.Parameter{{Name: "source", Passing: ast.ByRef}},
			nil, "InnerIncrement(source)"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardIncrement(value)")); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("value")
	if n, _ := got.Float64(); n != 11 {
		t.Fatalf("forwarded ByRef caller value = %v, want 11", n)
	}
}

func TestByRefRejectsNonVariableAndConstants(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("value", runtime.Long(1)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareConstant("fixed", runtime.Long(2)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("Touch", ast.SubProcedure,
			[]*ast.Parameter{{Name: "item", Passing: ast.ByRef}}, nil, "item = 3"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	for _, expression := range []string{"Touch(value + 1)", "Touch(fixed)"} {
		_, err := ctx.Evaluate(parseExpressionForContext(expression))
		if !errors.Is(err, ErrUnsupportedArgument) {
			t.Fatalf("%s error = %v, want ErrUnsupportedArgument", expression, err)
		}
	}
}

func TestByRefArgumentPreservesUnderlyingLValueResolutionError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("TouchUnknown", ast.SubProcedure,
			[]*ast.Parameter{{Name: "item", Passing: ast.ByRef}}, nil, "item = 3"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	_, err := ctx.Evaluate(parseExpressionForContext("TouchUnknown(unknownValue)"))
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("ByRef binding error = %v, want ErrUnsupportedArgument", err)
	}
	if !errors.Is(err, ErrUnknownVariable) {
		t.Fatalf("ByRef binding error = %v, want underlying ErrUnknownVariable to remain discoverable", err)
	}
}

func TestOptionalParameterUsesDeclaredDefault(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("AddOptional", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "left", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
			{Name: "right", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}, Optional: true, Default: parseExpressionForContext("7")},
		}, &ast.TypeReference{Name: "Long"}, "AddOptional = left + right"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("AddOptional(5)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 12 {
		t.Fatalf("optional default result = %d, want 12", got)
	}
}

func TestNamedArgumentsBindByParameterName(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("Subtract", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "left", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
			{Name: "right", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
		}, &ast.TypeReference{Name: "Long"}, "Subtract = left - right"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	call := &ast.CallExpression{
		Callee: &ast.IdentifierExpression{Name: "Subtract"},
		Arguments: []*ast.Argument{
			{Name: "right", Value: parseExpressionForContext("3")},
			{Name: "left", Value: parseExpressionForContext("10")},
		},
	}
	value, err := ctx.Evaluate(call)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 7 {
		t.Fatalf("named argument result = %d, want 7", got)
	}
}

func TestNamedArgumentsRejectUnknownAndDuplicateParameters(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("Pair", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "left", Passing: ast.ByVal},
			{Name: "right", Passing: ast.ByVal},
		}, nil, ""),
	}}); err != nil {
		t.Fatal(err)
	}
	cases := []*ast.CallExpression{
		{Callee: &ast.IdentifierExpression{Name: "Pair"}, Arguments: []*ast.Argument{
			{Name: "missing", Value: parseExpressionForContext("1")},
			{Name: "right", Value: parseExpressionForContext("2")},
		}},
		{Callee: &ast.IdentifierExpression{Name: "Pair"}, Arguments: []*ast.Argument{
			{Name: "left", Value: parseExpressionForContext("1")},
			{Name: "left", Value: parseExpressionForContext("2")},
		}},
	}
	for _, call := range cases {
		if _, err := ctx.Evaluate(call); !errors.Is(err, ErrUnsupportedArgument) {
			t.Fatalf("invalid named argument error = %v, want ErrUnsupportedArgument", err)
		}
	}
}

func TestOptionalVariantIsMissingWhenOmitted(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("CheckMissing", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByRef, Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, nil, "CheckMissing = IsMissing(value)"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("CheckMissing()"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Bool(); !got {
		t.Fatal("IsMissing must return True for an omitted Optional Variant")
	}
}

func TestMissingArgumentPlaceholderAndEmptyAreDistinct(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("CheckFirstMissing", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "first", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
			{Name: "second", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, nil, "CheckFirstMissing = IsMissing(first)"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		expression string
		want       bool
	}{
		{"CheckFirstMissing(, 2)", true},
		{"CheckFirstMissing(Empty, 2)", false},
		{"CheckFirstMissing(Null, 2)", false},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Fatalf("%s: %v", test.expression, err)
		}
		got, err := value.Bool()
		if err != nil || got != test.want {
			t.Fatalf("%s: IsMissing = %v, %v; want %v", test.expression, got, err, test.want)
		}
	}
}

func TestOptionalTypedParameterRequiresDefault(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("InvalidOptional", ast.SubProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Long"}},
		}, nil, ""),
	}}
	err := ctx.RegisterModule(module)
	if err == nil || !strings.Contains(err.Error(), "Optional parameter value without a default must be Variant") {
		t.Fatalf("typed Optional declaration error = %v, want declaration-time Optional diagnostic", err)
	}
	if _, exists := ctx.procedures[normalizeIdentifier("InvalidOptional")]; exists {
		t.Fatal("invalid Optional procedure was partially registered")
	}
}

func TestParamArrayPacksZeroAndMultipleArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("Collect", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "items", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, nil, "Collect = items"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		expression string
		want       []runtime.Kind
	}{
		{"Collect()", []runtime.Kind{}},
		{"Collect(\"only\")", []runtime.Kind{runtime.StringKind}},
		{"Collect(1, \"two\", True)", []runtime.Kind{runtime.LongKind, runtime.StringKind, runtime.BooleanKind}},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Fatalf("%s: %v", test.expression, err)
		}
		elements, err := value.Elements()
		if err != nil {
			t.Fatalf("%s: result kind = %s, want Array: %v", test.expression, value.Kind(), err)
		}
		if len(elements) != len(test.want) {
			t.Fatalf("%s: got %d elements, want %d", test.expression, len(elements), len(test.want))
		}
		for i, element := range elements {
			if element.Kind() != test.want[i] {
				t.Fatalf("%s: element %d kind = %s, want %s", test.expression, i, element.Kind(), test.want[i])
			}
		}
	}
}

func TestParamArrayMustBeFinalVariantByValParameter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("InvalidParamArray", ast.SubProcedure, []*ast.Parameter{
			{Name: "items", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
			{Name: "later", Passing: ast.ByVal},
		}, nil, ""),
	}}
	err := ctx.RegisterModule(module)
	if err == nil || !strings.Contains(err.Error(), "invalid ParamArray parameter items") {
		t.Fatalf("non-final ParamArray declaration error = %v, want invalid ParamArray diagnostic", err)
	}
	if _, exists := ctx.procedures[normalizeIdentifier("InvalidParamArray")]; exists {
		t.Fatal("invalid ParamArray declaration was partially registered")
	}
}

func TestUnparenthesizedSubCallsExecuteAndForwardByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("value", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("Increment", ast.SubProcedure, []*ast.Parameter{
			{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
		}, nil, "target = target + 1"),
		procedure("Forward", ast.SubProcedure, []*ast.Parameter{
			{Name: "item", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
		}, nil, "Increment item"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	statements := parseStatementsForContext("Forward value\nCall Increment(value)")
	if err := ctx.Execute(statements); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("value")
	if n, _ := got.Float64(); n != 12 {
		t.Fatalf("value = %v, want 12", n)
	}
}

func TestStaticLocalVariablePersistsAcrossProcedureCalls(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "StaticLocals",
		Declarations: []ast.Declaration{
			procedure("NextStatic", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Static count As Long\ncount = count + 1\nNextStatic = count"),
			procedure("NextDim", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Dim count As Long\ncount = count + 1\nNextDim = count"),
			procedure("NextStaticProcedure", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Dim count As Long\ncount = count + 1\nNextStaticProcedure = count"),
		},
	}
	module.Declarations[2].(*ast.ProcedureDeclaration).IsStatic = true
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		expression string
		want       int64
	}{
		{"NextStatic()", 1},
		{"NextStatic()", 2},
		{"NextDim()", 1},
		{"NextDim()", 1},
		{"NextStaticProcedure()", 1},
		{"NextStaticProcedure()", 2},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Fatalf("%s: %v", test.expression, err)
		}
		if number, _ := value.Int64(); number != test.want {
			t.Fatalf("%s = %v, want %d", test.expression, value, test.want)
		}
	}
}

func TestStaticLocalsAreIsolatedPerModuleAndClassInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	firstModule := &ast.Module{
		Name: "StaticFirst",
		Declarations: []ast.Declaration{
			procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Static count As Long\ncount = count + 1\nNextValue = count"),
		},
	}
	secondModule := &ast.Module{
		Name: "StaticSecond",
		Declarations: []ast.Declaration{
			procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Static count As Long\ncount = count + 1\nNextValue = count"),
		},
	}
	if err := ctx.RegisterModule(firstModule); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(secondModule); err != nil {
		t.Fatal(err)
	}
	for _, call := range []struct {
		expression string
		want       int64
	}{
		{"StaticFirst.NextValue()", 1},
		{"StaticSecond.NextValue()", 1},
		{"StaticFirst.NextValue()", 2},
		{"StaticSecond.NextValue()", 2},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(call.expression))
		if err != nil {
			t.Fatal(err)
		}
		if number, _ := value.Int64(); number != call.want {
			t.Fatalf("%s = %v, want %d", call.expression, value, call.want)
		}
	}

	classModule := &ast.Module{
		Name: "StaticCounter",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Static count As Long\ncount = count + 1\nNextValue = count"),
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	first, err := ctx.Evaluate(parseExpressionForContext("New StaticCounter"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := ctx.Evaluate(parseExpressionForContext("New StaticCounter"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("firstCounter", first); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("secondCounter", second); err != nil {
		t.Fatal(err)
	}
	for _, call := range []struct {
		expression string
		want       int64
	}{
		{"firstCounter.NextValue()", 1},
		{"secondCounter.NextValue()", 1},
		{"firstCounter.NextValue()", 2},
		{"secondCounter.NextValue()", 2},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(call.expression))
		if err != nil {
			t.Fatal(err)
		}
		if number, _ := value.Int64(); number != call.want {
			t.Fatalf("%s = %v, want %d", call.expression, value, call.want)
		}
	}

	firstObject, err := first.Object()
	if err != nil {
		t.Fatal(err)
	}
	firstInstance := firstObject.(*classInstance)
	if len(firstInstance.staticLocals) == 0 {
		t.Fatal("class instance should retain its Static local environment before release")
	}
	if err := ctx.ReleaseObject(first); err != nil {
		t.Fatal(err)
	}
	if len(firstInstance.staticLocals) != 0 {
		t.Fatal("released class instance must clear Static local storage")
	}
}

func TestResetModuleStaticLocalsRestartsProcedureStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "Resettable",
		Declarations: []ast.Declaration{
			procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Static count As Long\ncount = count + 1\nNextValue = count"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	for _, want := range []int64{1, 2} {
		value, err := ctx.Evaluate(parseExpressionForContext("Resettable.NextValue()"))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != want {
			t.Fatalf("NextValue() = %v, want %d", value, want)
		}
	}

	ctx.callDepth++
	resetErr := ctx.ResetModuleStaticLocals("resettable")
	ctx.callDepth--
	if !errors.Is(resetErr, ErrResetDuringExecution) {
		t.Fatalf("reset during procedure execution error = %v, want ErrResetDuringExecution", resetErr)
	}

	if err := ctx.ResetModuleStaticLocals("resettable"); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("Resettable.NextValue()"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 1 {
		t.Fatalf("NextValue() after reset = %v, want 1", value)
	}

	if err := ctx.ResetModuleStaticLocals("missing"); !errors.Is(err, ErrUnknownProcedure) {
		t.Fatalf("unknown module reset error = %v, want ErrUnknownProcedure", err)
	}
}

func TestResetAllModuleStaticLocalsResetsEveryStandardModule(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"FirstReset", "SecondReset"} {
		module := &ast.Module{
			Name: name,
			Declarations: []ast.Declaration{
				procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
					"Static count As Long\ncount = count + 1\nNextValue = count"),
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
	}

	for _, moduleName := range []string{"FirstReset", "SecondReset"} {
		for _, want := range []int64{1, 2} {
			value, err := ctx.Evaluate(parseExpressionForContext(moduleName + ".NextValue()"))
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := value.Int64(); got != want {
				t.Fatalf("%s.NextValue() = %v, want %d", moduleName, value, want)
			}
		}
	}

	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatal(err)
	}
	for _, moduleName := range []string{"FirstReset", "SecondReset"} {
		value, err := ctx.Evaluate(parseExpressionForContext(moduleName + ".NextValue()"))
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != 1 {
			t.Fatalf("%s.NextValue() after reset = %v, want 1", moduleName, value)
		}
	}
}

func TestProcedureArgumentFailuresMapToVBAErrorNumbers(t *testing.T) {
	tests := []struct {
		name       string
		parameters []*ast.Parameter
		arguments  []*ast.Argument
		wantNumber int
	}{
		{
			name:       "missing required argument",
			parameters: []*ast.Parameter{{Name: "value", Passing: ast.ByVal}},
			wantNumber: runtime.ErrNumberArgumentNotOptional,
		},
		{
			name:       "too many arguments",
			parameters: []*ast.Parameter{{Name: "value", Passing: ast.ByVal}},
			arguments: []*ast.Argument{
				{Value: parseExpressionForContext("1")},
				{Value: parseExpressionForContext("2")},
			},
			wantNumber: runtime.ErrNumberWrongNumberOfArguments,
		},
		{
			name:       "unknown named argument",
			parameters: []*ast.Parameter{{Name: "value", Passing: ast.ByVal}},
			arguments:  []*ast.Argument{{Name: "other", Value: parseExpressionForContext("1")}},
			wantNumber: runtime.ErrNumberNamedArgumentNotFound,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Declarations: []ast.Declaration{
				procedure("Accept", ast.SubProcedure, tc.parameters, nil, ""),
			}}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			_, err := ctx.Evaluate(&ast.CallExpression{
				Callee:    &ast.IdentifierExpression{Name: "Accept"},
				Arguments: tc.arguments,
			})
			if err == nil {
				t.Fatal("expected argument binding error")
			}
			mapped := runtime.MapError(err)
			if mapped.Number != tc.wantNumber {
				t.Fatalf("mapped VBA error = %d (%s), want %d; cause: %v", mapped.Number, mapped.Description, tc.wantNumber, err)
			}
		})
	}
}

func TestObjectParameterAndReturnTypesAreEnforced(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"ParameterExpected", "ParameterOther"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("ReplaceTyped", ast.SubProcedure,
			[]*ast.Parameter{{Name: "node", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "ParameterExpected"}}},
			nil, "Set node = New ParameterOther"),
		procedure("TakeTyped", ast.SubProcedure,
			[]*ast.Parameter{{Name: "node", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "ParameterExpected"}}},
			nil, ""),
		procedure("WrongTypedResult", ast.FunctionProcedure, nil,
			&ast.TypeReference{Name: "ParameterExpected"},
			"Set WrongTypedResult = New ParameterOther"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim node As ParameterExpected")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set node = New ParameterExpected")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("ReplaceTyped(node)")); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("ByRef object replacement error = %v, want ErrObjectTypeMismatch", err)
	}
	if err := ctx.Execute(parseStatementsForContext("TakeTyped(New ParameterOther)")); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("ByVal object argument error = %v, want ErrObjectTypeMismatch", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("WrongTypedResult()")); !errors.Is(err, ErrObjectTypeMismatch) {
		t.Fatalf("object function result error = %v, want ErrObjectTypeMismatch", err)
	}
}

func TestByValUDTParameterUsesDeepValueCopy(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByValUDTCopy",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
				udtField("Count", "Long"),
				{
					Name: "Values", Type: udtType("Long"), IsArray: true,
					Dimensions: []*ast.ArrayBound{{
						Lower: parseExpressionForContext("1"),
						Upper: parseExpressionForContext("2"),
					}},
				},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: udtType("Record")},
				{Name: "observed", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("MutateCopy", ast.SubProcedure,
				[]*ast.Parameter{{Name: "item", Passing: ast.ByVal, Type: udtType("Record")}},
				nil,
				"item.Count = 99: item.Values(1) = 77: observed = item.Count + item.Values(1)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("ByValUDTCopy", parseStatementsForContext(
		"source.Count = 10: source.Values(1) = 20: MutateCopy source")); err != nil {
		t.Fatalf("execute ByVal UDT procedure: %v", err)
	}
	source, err := ctx.modules["byvaludtcopy"].variables.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	count, _ := source.Field("Count")
	if got, _ := count.Int64(); got != 10 {
		t.Fatalf("caller UDT scalar field = %d, want 10", got)
	}
	values, _ := source.Field("Values")
	first, err := values.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := first.Int64(); got != 20 {
		t.Fatalf("caller UDT array element = %d, want 20", got)
	}
	observed, err := ctx.modules["byvaludtcopy"].variables.Get("observed")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := observed.Int64(); got != 176 {
		t.Fatalf("callee observed value = %d, want 176", got)
	}
}

func TestNestedUDTByValAndFunctionReturnAreIndependent(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedUDTValueFlow",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "InnerRecord", Fields: []*ast.VariableDeclarator{
				udtField("Count", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "OuterRecord", Fields: []*ast.VariableDeclarator{
				udtField("Inner", "InnerRecord"),
				{
					Name: "Values", Type: udtType("Long"), IsArray: true,
					Dimensions: []*ast.ArrayBound{{
						Lower: parseExpressionForContext("1"),
						Upper: parseExpressionForContext("2"),
					}},
				},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "source", Type: udtType("OuterRecord")},
				{Name: "result", Type: udtType("OuterRecord")},
			}},
			procedure("MakeOuter", ast.FunctionProcedure,
				[]*ast.Parameter{{Name: "seed", Passing: ast.ByVal, Type: udtType("OuterRecord")}},
				udtType("OuterRecord"),
				"seed.Inner.Count = 90: seed.Values(1) = 91: MakeOuter.Inner.Count = seed.Inner.Count + 5: MakeOuter.Values(1) = seed.Values(1) + 2"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule("NestedUDTValueFlow", parseStatementsForContext(
		"source.Inner.Count = 10: source.Values(1) = 20: result = MakeOuter(source)")); err != nil {
		t.Fatalf("execute nested UDT function value flow: %v", err)
	}
	state := ctx.modules["nestedudtvalueflow"].variables
	source, err := state.Get("source")
	if err != nil {
		t.Fatal(err)
	}
	result, err := state.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	assertField := func(owner runtime.Variant, path []string, want int64) {
		t.Helper()
		value := owner
		for _, field := range path {
			var fieldErr error
			value, fieldErr = value.Field(field)
			if fieldErr != nil {
				t.Fatalf("read %v: %v", path, fieldErr)
			}
		}
		got, convErr := value.Int64()
		if convErr != nil || got != want {
			t.Fatalf("field %v = %v (conversion error %v), want %d", path, value, convErr, want)
		}
	}
	assertField(source, []string{"Inner", "Count"}, 10)
	sourceValues, err := source.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	sourceFirst, err := sourceValues.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := sourceFirst.Int64(); got != 20 {
		t.Fatalf("caller array element = %v, want 20", sourceFirst)
	}
	assertField(result, []string{"Inner", "Count"}, 95)
	resultValues, err := result.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	resultFirst, err := resultValues.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := resultFirst.Int64(); got != 93 {
		t.Fatalf("function result array element = %v, want 93", resultFirst)
	}
	if err := ctx.ExecuteModule("NestedUDTValueFlow", parseStatementsForContext(
		"result.Inner.Count = 123: result.Values(1) = 124")); err != nil {
		t.Fatalf("mutate returned UDT: %v", err)
	}
	source, _ = state.Get("source")
	assertField(source, []string{"Inner", "Count"}, 10)
	sourceValues, _ = source.Field("Values")
	sourceFirst, err = sourceValues.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := sourceFirst.Int64(); got != 20 {
		t.Fatalf("mutating returned value changed caller array element to %v", sourceFirst)
	}
}

func TestUDTDeclaredTypeConstraintsCoverAssignmentsParametersAndReturns(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UDTTypeConstraints",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "RecordA", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "RecordB", Fields: []*ast.VariableDeclarator{
				udtField("Value", "Long"),
			}},
			&ast.UserTypeDeclaration{Name: "Container", Fields: []*ast.VariableDeclarator{
				udtField("Item", "RecordA"),
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "a", Type: udtType("RecordA")},
				{Name: "b", Type: udtType("RecordB")},
				{Name: "holder", Type: udtType("Container")},
			}},
			procedure("AcceptA", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: udtType("RecordA")}},
				nil, ""),
			procedure("AcceptAByRef", ast.SubProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByRef, Type: udtType("RecordA")}},
				nil, ""),
			procedure("CopyA", ast.FunctionProcedure,
				[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: udtType("RecordA")}},
				udtType("RecordA"), "CopyA = value"),
			procedure("WrongResult", ast.FunctionProcedure, nil,
				udtType("RecordA"), "WrongResult = b"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	state := ctx.modules["udttypeconstraints"].variables
	tests := []struct {
		name string
		run  func() error
	}{
		{
			name: "module variable assignment",
			run: func() error {
				return ctx.ExecuteModule("UDTTypeConstraints", parseStatementsForContext("a = b"))
			},
		},
		{
			name: "nested UDT field assignment",
			run: func() error {
				return ctx.ExecuteModule("UDTTypeConstraints", parseStatementsForContext("holder.Item = b"))
			},
		},
		{
			name: "ByVal parameter",
			run: func() error {
				return ctx.ExecuteModule("UDTTypeConstraints", parseStatementsForContext("AcceptA b"))
			},
		},
		{
			name: "ByRef parameter",
			run: func() error {
				return ctx.ExecuteModule("UDTTypeConstraints", parseStatementsForContext("AcceptAByRef b"))
			},
		},
		{
			name: "Function return assignment",
			run: func() error {
				_, err := ctx.Evaluate(parseExpressionForContext("WrongResult()"))
				return err
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run()
			if !errors.Is(err, ErrUDTTypeMismatch) {
				t.Fatalf("error = %v, want ErrUDTTypeMismatch", err)
			}
		})
	}
	// A correctly typed Function result remains assignable and preserves its
	// UDT identity through the caller's declared storage cell.
	if err := ctx.ExecuteModule("UDTTypeConstraints", parseStatementsForContext("a = CopyA(a)")); err != nil {
		t.Fatalf("assign matching UDT function result: %v", err)
	}
	value, err := state.Get("a")
	if err != nil {
		t.Fatal(err)
	}
	if name, err := value.UserDefinedTypeName(); err != nil || !strings.EqualFold(name, "RecordA") {
		t.Fatalf("assigned UDT type = %q, %v; want RecordA", name, err)
	}
}

func TestUDTArrayElementPreservesDeclaredTypeForAssignmentAndByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	recordA := runtime.UserDefinedValue("RecordA", map[string]runtime.Variant{"Value": runtime.Long(1)})
	recordB := runtime.UserDefinedValue("RecordB", map[string]runtime.Variant{"Value": runtime.Long(2)})
	module := &ast.Module{Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "RecordA", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
		&ast.UserTypeDeclaration{Name: "RecordB", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
		procedure("AcceptA", ast.SubProcedure, []*ast.Parameter{
			{Name: "item", Passing: ast.ByRef, Type: udtType("RecordA")},
		}, nil, ""),
		procedure("AcceptB", ast.SubProcedure, []*ast.Parameter{
			{Name: "item", Passing: ast.ByRef, Type: udtType("RecordB")},
		}, nil, ""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register UDT procedures: %v", err)
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, recordA)
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.Variables.Declare("items", array, false); err != nil {
		t.Fatal(err)
	}
	base, err := ctx.Variables.findVariable("items")
	if err != nil {
		t.Fatal(err)
	}
	base.arrayDeclared = true
	base.arrayElementDefault = recordA.Clone()

	if _, err := ctx.Evaluate(parseExpressionForContext("AcceptA(items(0))")); err != nil {
		t.Fatalf("same-type UDT array element ByRef: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("AcceptB(items(0))")); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("different-type UDT array element ByRef error = %v, want ErrUDTTypeMismatch", err)
	}
	element, err := ctx.arrayElementCellFromBase("items", base, []*ast.Argument{{
		Value: parseExpressionForContext("0"),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := element.assignValue(recordB, ast.LetAssignment); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("different-type UDT array element assignment error = %v, want ErrUDTTypeMismatch", err)
	}
	if err := element.assignValue(recordA, ast.LetAssignment); err != nil {
		t.Fatalf("same-type UDT array element assignment: %v", err)
	}
}

func TestByRefFixedLengthStringArrayRequiresMatchingElementWidth(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	stringType := func(length string) *ast.TypeReference {
		return &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext(length)}
	}
	arrayDecl := func(name, length string) *ast.VariableDeclarator {
		return &ast.VariableDeclarator{
			Name: name, Type: stringType(length), IsArray: true,
			Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("1"), Upper: parseExpressionForContext("2")}},
		}
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		// The call is issued from the context's project scope, outside the
		// owning module. Expose these fixture arrays explicitly; omitted module
		// variable access is Private by VBA semantics.
		&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
			arrayDecl("codes3", "3"), arrayDecl("codes2", "2"),
		}},
		procedure("WriteFixedArray", ast.SubProcedure, []*ast.Parameter{
			{Name: "items", Passing: ast.ByRef, Type: stringType("3"), IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
		}, nil, "items(1) = \"ABCDE\""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("WriteFixedArray(codes3)")); err != nil {
		t.Fatalf("matching fixed-width array should bind: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("codes3(1)"))
	if err != nil {
		t.Fatal(err)
	}
	if actual, _ := got.Text(); actual != "ABC" {
		t.Fatalf("ByRef fixed-width array element = %q, want ABC", actual)
	}
	_, err = ctx.Evaluate(parseExpressionForContext("WriteFixedArray(codes2)"))
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("mismatched fixed-width array error = %v, want ErrUnsupportedArgument", err)
	}
}

func TestByRefArrayParameterSharesWholeArrayStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("MutateArray", ast.SubProcedure, []*ast.Parameter{
			{Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}, Dimensions: []*ast.ArrayBound{{}}},
		}, nil, "items(0) = items(0) + 5"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim values() As Long\nReDim values(0 To 1)\nvalues(0) = 7\nMutateArray values")); err != nil {
		t.Fatalf("pass and mutate whole dynamic array ByRef: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 12 {
		t.Fatalf("caller array element = %v, want 12", value)
	}
}

func TestByRefArrayParameterEnforcesArrayAndElementType(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	recordA := runtime.UserDefinedValue("RecordA", map[string]runtime.Variant{"Value": runtime.Long(1)})
	recordB := runtime.UserDefinedValue("RecordB", map[string]runtime.Variant{"Value": runtime.Long(2)})
	module := &ast.Module{Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "RecordA", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
		&ast.UserTypeDeclaration{Name: "RecordB", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
		procedure("ChangeRecord", ast.SubProcedure, []*ast.Parameter{
			{Name: "item", Passing: ast.ByRef, Type: udtType("RecordA")},
		}, nil, "item.Value = 9"),
		procedure("AcceptRecordAArray", ast.SubProcedure, []*ast.Parameter{
			{Name: "items", Passing: ast.ByRef, Type: udtType("RecordA"), Dimensions: []*ast.ArrayBound{{}}},
		}, nil, "ChangeRecord items(0)"),
		procedure("AcceptScalar", ast.SubProcedure, []*ast.Parameter{
			{Name: "item", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
		}, nil, ""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	arrayA, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, recordA)
	if err != nil {
		t.Fatal(err)
	}
	arrayB, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, recordB)
	if err != nil {
		t.Fatal(err)
	}
	for name, item := range map[string]runtime.Variant{"recordsA": arrayA, "recordsB": arrayB} {
		if err := ctx.Variables.Declare(name, item, false); err != nil {
			t.Fatal(err)
		}
		cell, err := ctx.Variables.findVariable(name)
		if err != nil {
			t.Fatal(err)
		}
		cell.arrayDeclared = true
		cell.arrayElementDefault = recordA.Clone()
		if name == "recordsB" {
			cell.arrayElementDefault = recordB.Clone()
		}
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("AcceptRecordAArray(recordsA)")); err != nil {
		t.Fatalf("same UDT array type should bind: %v", err)
	}
	updated, err := ctx.Evaluate(parseExpressionForContext("recordsA(0)"))
	if err != nil {
		t.Fatalf("read UDT array element after nested ByRef call: %v", err)
	}
	field, err := updated.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := field.Int64(); got != 9 {
		t.Fatalf("UDT array element field = %v, want 9", field)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("AcceptRecordAArray(recordsB)")); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("different UDT array element type error = %v, want ErrUDTTypeMismatch", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("AcceptScalar(recordsA)")); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("array passed to scalar ByRef error = %v, want ErrUnsupportedArgument", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("AcceptRecordAArray(1)")); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("scalar passed to array ByRef error = %v, want ErrUnsupportedArgument", err)
	}
}

func TestFixedLengthStringFunctionAndPropertyGetResults(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	fixedType := &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("3")}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("FixedResult", ast.FunctionProcedure, nil, fixedType, "FixedResult = \"X\""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	classModule := &ast.Module{Name: "FixedLengthPropertyOwner", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "FixedProperty", ReturnType: fixedType, Body: parseStatementsForContext("FixedProperty = \"ABCDE\"")},
	}}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New FixedLengthPropertyOwner"))
	if err != nil { t.Fatalf("create property owner: %v", err) }
	if err := ctx.DeclareVariable("fixed", instance); err != nil { t.Fatal(err) }
	for expression, want := range map[string]string{
		"FixedResult()": "X  ",
		"fixed.FixedProperty": "ABC",
	} {
		got, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil { t.Fatalf("%s: %v", expression, err) }
		actual, err := got.Text()
		if err != nil || actual != want { t.Fatalf("%s = %q, %v; want %q", expression, actual, err, want) }
	}
}

func TestByValVariantArrayUsesIsolatedCopy(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("MutateVariantArray", ast.SubProcedure, []*ast.Parameter{
			{Name: "payload", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Variant"}},
		}, nil, "payload(0) = 99"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{0}, runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Variables.DeclareVariant("payload", array, false); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("MutateVariantArray payload")); err != nil {
		t.Fatalf("pass Variant array ByVal: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("payload(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := got.Int64(); n != 7 {
		t.Fatalf("caller Variant array element = %v, want unchanged value 7", got)
	}
	declaredVariant, err := ctx.Variables.IsDeclaredVariant("payload")
	if err != nil {
		t.Fatal(err)
	}
	if !declaredVariant {
		t.Fatal("caller variable should retain Variant declaration metadata")
	}
}

func TestByValVariantArrayDeepCopiesNestedUDTValues(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ByValVariantNestedUDT", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{
			Name: "Record",
			Fields: []*ast.VariableDeclarator{{
				Name: "Count", Type: &ast.TypeReference{Name: "Long"},
			}},
		},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
			Name: "record", Type: &ast.TypeReference{Name: "Record"},
		}}},
		procedure("MutateVariantArray", ast.SubProcedure, []*ast.Parameter{{
			Name: "payload", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Variant"},
		}}, nil, "payload(0).Count = 99"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	if err := ctx.ExecuteModule("ByValVariantNestedUDT", parseStatementsForContext("record.Count = 7")); err != nil {
		t.Fatal(err)
	}
	record, err := ctx.modules[normalizeIdentifier("ByValVariantNestedUDT")].variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Empty())
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{0}, record); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Variables.DeclareVariant("payload", array, false); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("MutateVariantArray payload")); err != nil {
		t.Fatalf("pass Variant array with nested UDT ByVal: %v", err)
	}
	gotArray, err := ctx.Evaluate(parseExpressionForContext("payload"))
	if err != nil {
		t.Fatal(err)
	}
	gotRecord, err := gotArray.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	count, err := gotRecord.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := count.Int64(); got != 7 {
		t.Fatalf("caller nested UDT field = %v, want unchanged value 7", count)
	}
}

func TestVBAAllowsWholeArrayByValParameterWithIsolatedCopy(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("MutateArrayCopy", ast.SubProcedure, []*ast.Parameter{
			{Name: "items", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}, Dimensions: []*ast.ArrayBound{{}}},
		}, nil, "items(0) = 99"),
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Long(1))
	if err != nil { t.Fatal(err) }
	if err := ctx.Variables.Declare("items", array, false); err != nil { t.Fatal(err) }
	cell, err := ctx.Variables.findVariable("items")
	if err != nil { t.Fatal(err) }
	cell.arrayDeclared = true
	cell.arrayElementDefault = runtime.Long(0)
	if _, err := ctx.Evaluate(parseExpressionForContext("MutateArrayCopy(items)")); err != nil {
		t.Fatalf("whole array ByVal call: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("items(0)"))
	if err != nil { t.Fatal(err) }
	if value, _ := got.Int64(); value != 1 {
		t.Fatalf("caller array element = %v, want unchanged value 1 after ByVal callee mutation", got)
	}
}

func TestParenthesizedByRefArgumentForcesValueCopy(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("Increment", ast.SubProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
		}, nil, "value = value + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("number", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Increment ((number))")); err != nil {
		t.Fatalf("forced ByVal call: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("number"))
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := got.Int64(); n != 10 {
		t.Fatalf("caller value after parenthesized call = %v, want 10", got)
	}
	if err := ctx.Execute(parseStatementsForContext("Increment number")); err != nil {
		t.Fatalf("ordinary ByRef call: %v", err)
	}
	got, err = ctx.Evaluate(parseExpressionForContext("number"))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := got.Float64(); err != nil || n != 11 {
		t.Fatalf("caller value after ordinary ByRef call = %v (numeric value %v, error %v), want 11", got, n, err)
	}
}

func TestCallKeywordPreservesForcedByValAndOrdinaryByRef(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("Increment", ast.SubProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
		}, nil, "value = value + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("number", runtime.Long(10)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Call Increment((number))")); err != nil {
		t.Fatalf("Call with parenthesized ByRef argument: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("number"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 10 {
		t.Fatalf("caller value after forced ByVal Call = %v, want 10", value)
	}

	if err := ctx.Execute(parseStatementsForContext("Call Increment(number)")); err != nil {
		t.Fatalf("Call with ordinary ByRef argument: %v", err)
	}
	value, err = ctx.Evaluate(parseExpressionForContext("number"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Float64(); err != nil || got != 11 {
		t.Fatalf("caller value after ordinary ByRef Call = %v (numeric value %v, error %v), want 11", value, got, err)
	}
}

func TestByValVariantMultidimensionalArrayReDimPreserveIsIsolated(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("MutateAndResize", ast.SubProcedure, []*ast.Parameter{
			{Name: "payload", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Variant"}},
		}, nil, "payload(1, 2) = 99: ReDim Preserve payload(0 To 1, 0 To 3): observedValue = payload(1, 2): observedUpper = UBound(payload, 2)"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("observedValue", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("observedUpper", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{
		{Lower: 0, Upper: 1},
		{Lower: 0, Upper: 2},
	}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{1, 2}, runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Variables.DeclareVariant("payload", array, false); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("MutateAndResize payload")); err != nil {
		t.Fatalf("pass, mutate and ReDim Preserve Variant array ByVal: %v", err)
	}
	observed, err := ctx.Evaluate(parseExpressionForContext("observedValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := observed.Int64(); got != 99 {
		t.Fatalf("callee observed element = %v, want 99", observed)
	}
	upper, err := ctx.Evaluate(parseExpressionForContext("observedUpper"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := upper.Int64(); got != 3 {
		t.Fatalf("callee second-dimension upper bound = %v, want 3", upper)
	}

	callerValue, err := ctx.Evaluate(parseExpressionForContext("payload(1, 2)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := callerValue.Int64(); got != 7 {
		t.Fatalf("caller array element = %v, want unchanged value 7", callerValue)
	}
	callerUpper, err := ctx.Evaluate(parseExpressionForContext("UBound(payload, 2)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := callerUpper.Int64(); got != 2 {
		t.Fatalf("caller second-dimension upper bound = %v, want unchanged bound 2", callerUpper)
	}
}

func TestByRefArrayParameterForwardsThroughMultipleProcedures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("IncrementArrayElement", ast.SubProcedure, []*ast.Parameter{
			{Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}, Dimensions: []*ast.ArrayBound{{}}},
		}, nil, "items(0) = items(0) + 1"),
		procedure("ForwardArray", ast.SubProcedure, []*ast.Parameter{
			{Name: "items", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}, Dimensions: []*ast.ArrayBound{{}}},
		}, nil, "IncrementArrayElement items"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim values() As Long: ReDim values(0 To 1): values(0) = 40: ForwardArray values")); err != nil {
		t.Fatalf("forward ByRef array through two procedure frames: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 41 {
		t.Fatalf("caller array element after nested ByRef forwarding = %v, want 41", value)
	}
}

func TestByValUDTClonesValueFieldsAndPreservesNestedObjectIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	items := runtime.NewCollection()
	record := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Count": runtime.Long(3),
		"Items": runtime.ObjectValue(items),
	})
	if err := ctx.DeclareVariable("record", record); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("MutateRecordCopy", ast.SubProcedure,
			[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}}},
			nil,
			"value.Count = value.Count + 1\nvalue.Items.Add 42"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("MutateRecordCopy record")); err != nil {
		t.Fatalf("invoke ByVal UDT procedure: %v", err)
	}

	count, err := ctx.Evaluate(parseExpressionForContext("record.Count"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := count.Int64(); got != 3 {
		t.Fatalf("caller UDT scalar field = %d, want isolated value 3", got)
	}
	itemCount, err := ctx.Evaluate(parseExpressionForContext("record.Items.Count"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := itemCount.Int64(); got != 1 {
		t.Fatalf("nested host Collection.Count = %d, want shared object mutation 1", got)
	}
}

func TestByValTypedUDTCopiesNestedArrayStorage(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "Items", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
		}},
		procedure("MutateTypedRecord", ast.SubProcedure,
			[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Record"}}},
			nil,
			"value.Count = value.Count + 1\nvalue.Items(0) = value.Items(0) + 10"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register typed UDT and procedure: %v", err)
	}
	items, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := items.SetArrayAt([]int64{0}, runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	record := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Count": runtime.Long(2),
		"Items": items,
	})
	if err := ctx.DeclareVariable("record", record); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("MutateTypedRecord record")); err != nil {
		t.Fatalf("invoke ByVal typed UDT procedure: %v", err)
	}
	for _, tc := range []struct {
		expression string
		want       int64
	}{
		{"record.Count", 2},
		{"record.Items(0)", 5},
	} {
		got, evalErr := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if evalErr != nil {
			t.Fatalf("%s: %v", tc.expression, evalErr)
		}
		if n, _ := got.Int64(); n != tc.want {
			t.Fatalf("%s = %v, want %d (ByVal must isolate nested array storage)", tc.expression, got, tc.want)
		}
	}
}

func TestByValTypedUDTDeepCopiesNestedUDTArrayElements(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ByValNestedUDTArray", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Point", Fields: []*ast.VariableDeclarator{
			{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
		}},
		&ast.UserTypeDeclaration{Name: "Drawing", Fields: []*ast.VariableDeclarator{
			{Name: "Points", Type: &ast.TypeReference{Name: "Point"}, IsArray: true,
				Dimensions: []*ast.ArrayBound{{Lower: parseExpressionForContext("0"), Upper: parseExpressionForContext("1")}}},
		}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "drawing", Type: &ast.TypeReference{Name: "Drawing"}},
		}},
		procedure("MutateDrawing", ast.SubProcedure,
			[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Drawing"}}},
			nil, "value.Points(0).Count = 90: value.Points(1).Count = 91"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register nested UDT declarations: %v", err)
	}
	if err := ctx.ExecuteModule("ByValNestedUDTArray", parseStatementsForContext(`
drawing.Points(0).Count = 5
drawing.Points(1).Count = 6
MutateDrawing drawing
`)); err != nil {
		t.Fatalf("invoke ByVal nested UDT array procedure: %v", err)
	}
	moduleState := ctx.modules[normalizeIdentifier(module.Name)]
	if moduleState == nil || moduleState.variables == nil {
		t.Fatal("registered module variable environment is unavailable")
	}
	drawing, err := moduleState.variables.Get("drawing")
	if err != nil {
		t.Fatalf("read caller drawing: %v", err)
	}
	points, err := drawing.Field("Points")
	if err != nil {
		t.Fatalf("read caller drawing.Points: %v", err)
	}
	for _, tc := range []struct {
		index int64
		want int64
	}{
		{0, 5},
		{1, 6},
	} {
		point, readErr := points.ArrayAt([]int64{tc.index})
		if readErr != nil {
			t.Fatalf("drawing.Points(%d): %v", tc.index, readErr)
		}
		got, readErr := point.Field("Count")
		if readErr != nil {
			t.Fatalf("drawing.Points(%d).Count: %v", tc.index, readErr)
		}
		if n, valueErr := got.Int64(); valueErr != nil || n != tc.want {
			t.Fatalf("drawing.Points(%d).Count = %v, %v; want %d; nested UDT array elements must be isolated by ByVal", tc.index, got, valueErr, tc.want)
		}
	}
}

func TestMixedByValAndByRefTypedUDTParametersKeepIndependentSemantics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
		}},
		procedure("MutateBoth", ast.SubProcedure, []*ast.Parameter{
			{Name: "copy", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Record"}},
			{Name: "reference", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}},
		}, nil, "copy.Count = copy.Count + 10\nreference.Count = reference.Count + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register mixed ByVal/ByRef UDT procedure: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim record As Record\nrecord.Count = 5")); err != nil {
		t.Fatalf("declare typed UDT caller variable: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("MutateBoth record, record")); err != nil {
		t.Fatalf("invoke mixed ByVal/ByRef UDT procedure: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("record.Count"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 6 {
		t.Fatalf("caller UDT Count = %v, want 6 (ByVal write must stay local; ByRef write must commit)", value)
	}
}

func TestByValTypedUDTForwardingThroughMultipleProceduresIsolatedAtEachFrame(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
			{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
			{Name: "Items", Type: &ast.TypeReference{Name: "Long"}, IsArray: true},
		}},
		procedure("InnerMutateRecord", ast.SubProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Record"}},
		}, nil, "value.Count = value.Count + 100\nvalue.Items(0) = value.Items(0) + 100"),
		procedure("OuterForwardRecord", ast.SubProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Record"}},
		}, nil, "InnerMutateRecord value\nobservedCount = value.Count\nobservedItem = value.Items(0)"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register nested ByVal UDT procedures: %v", err)
	}
	items, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := items.SetArrayAt([]int64{0}, runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("record", runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Count": runtime.Long(3), "Items": items,
	})); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"observedCount", "observedItem"} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("OuterForwardRecord record")); err != nil {
		t.Fatalf("forward typed UDT through two ByVal frames: %v", err)
	}
	for _, tc := range []struct {
		expression string
		want       int64
	}{
		{"record.Count", 3},
		{"record.Items(0)", 7},
		{"observedCount", 3},
		{"observedItem", 7},
	} {
		value, evalErr := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if evalErr != nil {
			t.Fatalf("%s: %v", tc.expression, evalErr)
		}
		if got, _ := value.Int64(); got != tc.want {
			t.Fatalf("%s = %v, want %d; nested ByVal frame must not mutate its caller", tc.expression, value, tc.want)
		}
	}
}

func TestParamArrayIsExclusiveWithOptionalAndOptionalParametersMustBeTrailing(t *testing.T) {
	cases := []struct {
		name       string
		parameters []*ast.Parameter
		wantError  string
	}{
		{
			name: "ParamArray cannot follow Optional",
			wantError: "ParamArray",
			parameters: []*ast.Parameter{
				{Name: "prefix", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
				{Name: "items", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
			},
		},
		{
			name: "required parameter cannot follow Optional",
			wantError: "parameter second follows an Optional parameter but is not Optional",
			parameters: []*ast.Parameter{
				{Name: "first", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
				{Name: "second", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
				procedure("Invalid", ast.FunctionProcedure, tc.parameters, nil, "Invalid = 0"),
			}})
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("invalid parameter declaration error = %v, want message containing %q", err, tc.wantError)
			}
			if _, exists := ctx.procedures[normalizeIdentifier("Invalid")]; exists {
				t.Fatal("invalid procedure signature was partially registered")
			}
		})
	}
}

func TestIsMissingDistinguishesParamArrayAndExplicitNull(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(&ast.Module{Declarations: []ast.Declaration{
		procedure("CheckItems", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "items", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, nil, "CheckItems = IsMissing(items)"),
		procedure("CheckOptional", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByVal, Optional: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, nil, "CheckOptional = IsMissing(value)"),
	}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		expression string
		want       bool
	}{
		{"CheckItems()", false},
		{"CheckItems(Null)", false},
		{"CheckOptional()", true},
		{"CheckOptional(Null)", false},
		{"CheckOptional(Empty)", false},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Fatalf("%s: %v", tc.expression, err)
		}
		got, err := value.Bool()
		if err != nil || got != tc.want {
			t.Fatalf("%s: IsMissing = %v, %v; want %v", tc.expression, got, err, tc.want)
		}
	}
}

func TestOptionalByRefDefaultBindsLocalTypedValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("UseDefault", ast.FunctionProcedure, []*ast.Parameter{{
			Name: "value", Passing: ast.ByRef, Optional: true,
			Type:    &ast.TypeReference{Name: "Long"},
			Default: parseExpressionForContext("7"),
		}}, &ast.TypeReference{Name: "Long"}, "value = value + 1\nUseDefault = value"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("UseDefault()"))
	if err != nil {
		t.Fatalf("invoke with omitted Optional ByRef default: %v", err)
	}
	if n, _ := got.Int64(); n != 8 {
		t.Fatalf("callee local value after mutation = %v, want 8", got)
	}
}

func TestOptionalByRefDefaultUsesDeclaredTypeConversion(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("UseDefault", ast.FunctionProcedure, []*ast.Parameter{{
			Name: "value", Passing: ast.ByRef, Optional: true,
			Type:    &ast.TypeReference{Name: "Long"},
			Default: parseExpressionForContext("7.8"),
		}}, &ast.TypeReference{Name: "Long"}, "UseDefault = value"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("UseDefault()"))
	if err != nil {
		t.Fatalf("invoke with typed Optional default: %v", err)
	}
	if n, _ := got.Int64(); n != 8 {
		t.Fatalf("typed default result = %v, want converted Long 8", got)
	}
}

func TestRecursiveProcedureFramesKeepIndependentErrorHandlers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "RecursiveErrorFrames", Declarations: []ast.Declaration{
		procedure("RecursiveHandler", ast.FunctionProcedure,
			[]*ast.Parameter{{Name: "n", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}}},
			&ast.TypeReference{Name: "Long"},
			"If n = 0 Then\n" +
				"  On Error Resume Next\n" +
				"  Err.Raise 720, \"recursive.leaf\", \"leaf handled locally\"\n" +
				"  RecursiveHandler = Err.Number\n" +
				"Else\n" +
				"  On Error GoTo Failed\n" +
				"  RecursiveHandler = RecursiveHandler(n - 1)\n" +
				"  Exit Function\n" +
				"Failed:\n" +
				"  RecursiveHandler = Err.Number\n" +
				"  Resume Next\n" +
				"End If"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("RecursiveHandler(5)"))
	if err != nil {
		t.Fatalf("recursive procedure with frame-local handlers: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 720 {
		t.Fatalf("RecursiveHandler(5) = %v, %v; want 720", value, valueErr)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("recursive procedure frames leaked: callDepth=%d executeDepth=%d callStack=%#v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
	if ctx.resumeState.resumeNext || ctx.resumeState.errorLabel != "" || ctx.resumeState.handlerActive {
		t.Fatalf("recursive handler mode leaked to project scope: ResumeNext=%t ErrorLabel=%q HandlerActive=%t",
			ctx.resumeState.resumeNext, ctx.resumeState.errorLabel, ctx.resumeState.handlerActive)
	}
}


func TestParamArrayCanBePassedAsSingleVariantArrayArgument(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("ReadFirst", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "ReadFirst = values(0)"),
		procedure("ForwardItems", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "items", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "ForwardItems = ReadFirst(items)"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("ForwardItems(17, 23)"))
	if err != nil {
		t.Fatalf("pass ParamArray value as one Variant array argument: %v", err)
	}
	converted, err := runtime.Convert(got, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := converted.Int64(); value != 17 {
		t.Fatalf("forwarded ParamArray first element = %d, want 17", value)
	}
}


func TestParamArrayPassedToByValVariantIsolatedFromCallerMutation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("OverwriteFirst", ast.SubProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, nil, "values(0) = 99"),
		procedure("MutateParamArray", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "items", Passing: ast.ByVal, ParamArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "OverwriteFirst items\nMutateParamArray = items(0)"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("MutateParamArray(17, 23)"))
	if err != nil {
		t.Fatalf("mutate forwarded ByVal Variant array: %v", err)
	}
	converted, err := runtime.Convert(got, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := converted.Int64(); value != 17 {
		t.Fatalf("caller ParamArray element after callee mutation = %d, want isolated original 17", value)
	}
}


func TestExitFunctionInsideForEachAndNestedWithRestoresProcedureFrame(t *testing.T) {
	outer := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	inner := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	collection := &testForEachCollection{values: []runtime.Variant{
		runtime.Long(1), runtime.Long(2), runtime.Long(3),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outerObject": runtime.ObjectValue(outer),
		"innerObject": runtime.ObjectValue(inner),
		"items": runtime.ObjectValue(collection),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	module := &ast.Module{Name: "ExitFunctionNestedScopes", Declarations: []ast.Declaration{
		procedure("LeaveFunction", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"LeaveFunction = 99\n"+
				"Dim item As Long\n"+
				"For Each item In items\n"+
				"  With outerObject\n"+
				"    .Value = .Value + item\n"+
				"    With innerObject\n"+
				"      .Value = .Value + item\n"+
				"      If item = 2 Then Exit Function\n"+
				"    End With\n"+
				"  End With\n"+
				"Next item\n"+
				"LeaveFunction = -1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	// Seed the root caller frame directly: top-level Execute scopes its own
	// error mode and restores it on return, so it cannot establish a mode for
	// the subsequent Evaluate call.
	ctx.resumeState.resumeNext = true

	value, err := ctx.Evaluate(parseExpressionForContext("LeaveFunction()"))
	if err != nil {
		t.Fatalf("Exit Function from nested With in For Each: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 99 {
		t.Fatalf("LeaveFunction() = %v, %v; want 99", value, valueErr)
	}
	for name, object := range map[string]*withTestObject{"outer": outer, "inner": inner} {
		member, readErr := object.ReadMember("value")
		if readErr != nil {
			t.Fatal(readErr)
		}
		if got, valueErr := member.Int64(); valueErr != nil || got != 3 {
			t.Errorf("%s.Value = %v, %v; want 3", name, member, valueErr)
		}
	}
	if collection.calls != 1 {
		t.Errorf("VBAForEach calls = %d, want 1", collection.calls)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Errorf("With stacks leaked after Exit Function: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	assertProcedureFrameRestored(t, ctx)
}

func TestExitSubInsideDoAndNestedWithRestoresProcedureFrame(t *testing.T) {
	outer := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	inner := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outerObject": runtime.ObjectValue(outer),
		"innerObject": runtime.ObjectValue(inner),
		"bodyCount": runtime.Long(0),
		"afterCount": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Name: "ExitSubNestedScopes", Declarations: []ast.Declaration{
		procedure("LeaveSub", ast.SubProcedure, nil, nil,
			"Do While True\n"+
				"  bodyCount = bodyCount + 1\n"+
				"  With outerObject\n"+
				"    .Value = .Value + 1\n"+
				"    With innerObject\n"+
				"      .Value = .Value + 1\n"+
				"      Exit Sub\n"+
				"    End With\n"+
				"  End With\n"+
				"Loop\n"+
				"afterCount = afterCount + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("LeaveSub")); err != nil {
		t.Fatalf("Exit Sub from nested With in Do: %v", err)
	}
	for name, object := range map[string]*withTestObject{"outer": outer, "inner": inner} {
		member, readErr := object.ReadMember("value")
		if readErr != nil {
			t.Fatal(readErr)
		}
		if got, valueErr := member.Int64(); valueErr != nil || got != 1 {
			t.Errorf("%s.Value = %v, %v; want 1", name, member, valueErr)
		}
	}
	for name, want := range map[string]int64{"bodyCount": 1, "afterCount": 0} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Errorf("With stacks leaked after Exit Sub: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


func TestFunctionReturnTransfersCOMOwnershipBeforeFrameCleanup(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("source", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("EchoObject", ast.FunctionProcedure,
			[]*ast.Parameter{{Name: "item", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Object"}}},
			&ast.TypeReference{Name: "Object"},
			"Set EchoObject = item"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register function: %v", err)
	}

	result, err := ctx.Evaluate(parseExpressionForContext("EchoObject(source)"))
	if err != nil {
		t.Fatalf("call object-returning function: %v", err)
	}
	if result.Kind() != runtime.ObjectKind {
		t.Fatalf("function result kind = %s, want Object", result.Kind())
	}
	if state.clones != 4 {
		t.Fatalf("COM AddRef count after call = %d, want 4 (caller slot, ByVal parameter, return slot, returned owner)", state.clones)
	}
	if state.releases != 2 {
		t.Fatalf("COM Release count after call = %d, want 2 (ByVal parameter and return slot)", state.releases)
	}
	if _, err := result.Object(); err != nil {
		t.Fatalf("returned COM object was released with its frame: %v", err)
	}

	if err := runtime.CloseOwnedObjectReferences(result); err != nil {
		t.Fatalf("release returned result: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close caller context: %v", err)
	}
	if state.releases != 4 {
		t.Fatalf("final COM Release count = %d, want 4", state.releases)
	}
}

func TestProcedureFrameCleanupDoesNotReleaseBorrowedByRefObject(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("source", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("TouchObject", ast.SubProcedure,
			[]*ast.Parameter{{Name: "item", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Object"}}},
			nil, ""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedure: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("TouchObject source")); err != nil {
		t.Fatalf("call ByRef procedure: %v", err)
	}
	if state.releases != 0 {
		t.Fatalf("procedure frame released borrowed ByRef object: %d", state.releases)
	}
	if _, err := ctx.Variables.Get("source"); err != nil {
		t.Fatalf("caller object became unavailable after ByRef call: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close caller context: %v", err)
	}
	if state.releases != 1 {
		t.Fatalf("caller environment Release count = %d, want 1", state.releases)
	}
}


func TestRecursiveFunctionSeparatesActivationLocalsFromStaticLocals(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "RecursiveStaticStateModule", Declarations: []ast.Declaration{
		procedure("RecursiveStaticState", ast.FunctionProcedure,
			[]*ast.Parameter{{Name: "n", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Long"}}},
			&ast.TypeReference{Name: "Long"},
			"Static counter As Long\nDim localCount As Long\ncounter = counter + 1\nlocalCount = localCount + 1\nIf n = 0 Then\n RecursiveStaticState = counter * 100 + localCount\nElse\n RecursiveStaticState = RecursiveStaticState(n - 1) + counter * 10 + localCount\nEnd If"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	first, err := ctx.Evaluate(parseExpressionForContext("RecursiveStaticState(2)"))
	if err != nil {
		t.Fatalf("first recursive invocation: %v", err)
	}
	if got, _ := first.Int64(); got != 363 {
		t.Fatalf("first recursive result = %v, want 363 (shared Static counter, isolated Dim locals)", got)
	}

	second, err := ctx.Evaluate(parseExpressionForContext("RecursiveStaticState(1)"))
	if err != nil {
		t.Fatalf("second recursive invocation: %v", err)
	}
	if got, _ := second.Int64(); got != 552 {
		t.Fatalf("second recursive result = %v, want 552 (Static counter persists across calls)", got)
	}

	state := ctx.modules[normalizeIdentifier(module.Name)]
	staticEnvironment := state.staticLocals[normalizeIdentifier("RecursiveStaticState")]
	if staticEnvironment == nil {
		t.Fatal("recursive procedure did not retain its Static-local environment")
	}
	if got, err := staticEnvironment.Get("counter"); err != nil {
		t.Fatalf("read persistent Static counter: %v", err)
	} else if n, _ := got.Int64(); n != 5 {
		t.Fatalf("persistent Static counter = %d, want 5", n)
	}
	if _, err := staticEnvironment.Get("localCount"); !errors.Is(err, ErrUnknownVariable) {
		t.Fatalf("activation-local Dim variable leaked into Static environment: %v", err)
	}
	if ctx.callDepth != 0 || len(ctx.callStack) != 0 || ctx.projectExecution.depth() != 0 {
		t.Fatalf("recursive calls leaked execution frames: depth=%d stack=%d projectDepth=%d",
			ctx.callDepth, len(ctx.callStack), ctx.projectExecution.depth())
	}
}


func TestProcedureEndLabelCompletesProcedureForEveryBranchTransfer(t *testing.T) {
	cases := []struct {
		name string
		body string
		choice runtime.Variant
		hasChoice bool
	}{
		{name: "GoTo", body: "GoTo Done\nresult = 1"},
		{name: "GoSub", body: "GoSub Done\nresult = 1"},
		{name: "Resume label", body: "On Error GoTo Handler\nmissing = 1\nGoTo Done\nHandler:\nResume Done\nresult = 1"},
		{name: "computed On GoTo", body: "On choice GoTo Done\nresult = 1", choice: runtime.Long(1), hasChoice: true},
		{name: "computed On GoSub", body: "On choice GoSub Done\nresult = 1", choice: runtime.Long(1), hasChoice: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			if tc.hasChoice {
				if err := ctx.DeclareVariable("choice", tc.choice); err != nil {
					t.Fatal(err)
				}
			}
			proc := procedure("Finish", ast.SubProcedure, nil, nil, tc.body)
			proc.EndLabel = &ast.LabelStatement{Name: "Done"}
			module := &ast.Module{Name: "ProcedureEndLabel", Declarations: []ast.Declaration{proc}}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext("Finish\nresult = 42")); err != nil {
				t.Fatalf("execute caller after procedure end-label transfer: %v", err)
			}
			value, err := ctx.Variables.Get("result")
			if err != nil {
				t.Fatal(err)
			}
			if got, valueErr := value.Int64(); valueErr != nil || got != 42 {
				t.Fatalf("caller result = %v, %v; want 42 after procedure completion", value, valueErr)
			}
		})
	}
}


// TestParsedProcedureEndLabelIsRegisteredAsARuntimeBranchTarget exercises the
// complete lexer -> parser -> module registration -> interpreter path. The
// lower-level runtime test above constructs EndLabel directly; this guards
// against losing the parsed terminator label while registering a procedure.
func TestParsedProcedureEndLabelIsRegisteredAsARuntimeBranchTarget(t *testing.T) {
	source := "Sub Finish()\nGoTo Done\nresult = 1\nDone: End Sub"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("ParsedProcedureEndLabel", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("module has %d declarations, want one procedure", len(module.Declarations))
	}
	proc, ok := module.Declarations[0].(*ast.ProcedureDeclaration)
	if !ok || proc.EndLabel == nil || proc.EndLabel.Name != "Done" {
		t.Fatalf("parsed procedure = %#v, want EndLabel Done", module.Declarations[0])
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register parsed module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Finish\nresult = 42")); err != nil {
		t.Fatalf("execute caller after parsed end-label transfer: %v", err)
	}
	value, err := ctx.Resolve("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 42 {
		t.Fatalf("caller result = %v, %v; want 42 after procedure completion", value, valueErr)
	}
}

func TestByValNumericParameterUsesLetCoercionRangeBeforeRounding(t *testing.T) {
	cases := []struct {
		name       string
		typeName   string
		expression string
		wantErr    bool
		want       int64
	}{
		{name: "Long upper bound", typeName: "Long", expression: "EchoLong(2147483647.0)", want: 2147483647},
		{name: "Long above upper bound before rounding", typeName: "Long", expression: "EchoLong(2147483647.1)", wantErr: true},
		{name: "Integer upper bound", typeName: "Integer", expression: "EchoInteger(32767.0)", want: 32767},
		{name: "Integer above upper bound before rounding", typeName: "Integer", expression: "EchoInteger(32767.4)", wantErr: true},
		{name: "Integer lower bound below range before rounding", typeName: "Integer", expression: "EchoInteger(-32768.4)", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			procedureName := "Echo" + tc.typeName
			module := &ast.Module{Declarations: []ast.Declaration{
				procedure(procedureName, ast.FunctionProcedure,
					[]*ast.Parameter{{Name: "value", Passing: ast.ByVal, Type: &ast.TypeReference{Name: tc.typeName}}},
					&ast.TypeReference{Name: tc.typeName}, procedureName+" = value"),
			}}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}

			got, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("%s succeeded, want VBA Overflow (error 6)", tc.expression)
				}
				var runtimeErr *runtime.RuntimeError
				if !errors.As(err, &runtimeErr) || runtimeErr.Number != runtime.ErrNumberOverflow {
					t.Fatalf("%s error = %v, want VBA error %d", tc.expression, err, runtime.ErrNumberOverflow)
				}
				return
			}
			if err != nil {
				t.Fatalf("%s: %v", tc.expression, err)
			}
			if value, valueErr := got.Int64(); valueErr != nil || value != tc.want {
				t.Fatalf("%s result = %d, %v; want %d", tc.expression, value, valueErr, tc.want)
			}
		})
	}
}

