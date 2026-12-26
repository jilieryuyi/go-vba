package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// ParamArray expressions are ordinary call arguments: each must be evaluated
// exactly once and in lexical source order before the values are packed.
func TestProcedureParamArrayEvaluatesExpressionsOnceInSourceOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	if err := ctx.DeclareVariable("counter", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ParamArrayEvaluationOrder",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("NextValue", ast.FunctionProcedure, nil, longType,
				"counter = counter + 1\nNextValue = counter"),
			procedure("Collect", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			}, longType, "Collect = values(0) * 100 + values(1) * 10 + values(2)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("Collect(NextValue(), NextValue(), NextValue())"))
	if err != nil {
		t.Fatalf("evaluate ParamArray call: %v", err)
	}
	if number, valueErr := got.Int64(); valueErr != nil || number != 123 {
		t.Fatalf("Collect(...) = %v (%v), want 123 (source order 1,2,3)", got, valueErr)
	}
	counter, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if number, valueErr := counter.Int64(); valueErr != nil || number != 3 {
		t.Fatalf("counter = %v (%v), want 3 (each expression exactly once)", counter, valueErr)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

// VBA permits comma placeholders in a ParamArray call to skip individual
// elements. The omitted position contributes no array element, while supplied
// expressions on either side still evaluate in source order.
func TestParamArrayOmittedPlaceholderSkipsElement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"sequence = sequence + 1\nNextValue = sequence"),
		procedure("Collect", ast.FunctionProcedure, []*ast.Parameter{
			{Name: "values", Passing: ast.ByVal, ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		}, &ast.TypeReference{Name: "Long"}, "Collect = UBound(values) + 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("Collect(NextValue(), , NextValue())"))
	if err != nil {
		t.Fatalf("ParamArray call with omitted element: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("ParamArray element count = %v (%v), want 2", value, valueErr)
	}
	sequence, err := ctx.Resolve("sequence")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := sequence.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("supplied argument expressions ran %v (%v), want exactly twice", sequence, valueErr)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// Project and Host invocation bridges use the same ParamArray placeholder
// semantics as source calls: an omitted position is skipped, not packed.
func TestProjectAndHostProcedureBridgesSkipOmittedParamArrayElements(t *testing.T) {
	newContext := func() *EvaluationContext {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		module := &ast.Module{
			Name: "ParamArrayBridge",
			Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				procedure("Collect", ast.FunctionProcedure, []*ast.Parameter{
					{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true},
				}, &ast.TypeReference{Name: "Long"}, "Collect = UBound(values) + 1"),
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("register module: %v", err)
		}
		return ctx
	}

	t.Run("project invocation", func(t *testing.T) {
		ctx := newContext()
		defer ctx.Close()
		result, err := ctx.InvokePublicProcedure("ParamArrayBridge", "Collect", []ProjectProcedureArgument{
			{Value: runtime.Long(7)},
			{Missing: true},
			{Value: runtime.Long(44)},
		})
		if err != nil {
			t.Fatalf("invoke project procedure: %v", err)
		}
		if got, valueErr := result.Int64(); valueErr != nil || got != 2 {
			t.Fatalf("ParamArray length = %v (%v), want 2", result, valueErr)
		}
	})

	t.Run("Host invocation", func(t *testing.T) {
		ctx := newContext()
		defer ctx.Close()
		result, _, err := ctx.InvokePublicProcedureWithHostArguments("ParamArrayBridge", "Collect", []HostCallArgument{
			{Value: runtime.Long(7)},
			{Value: runtime.Missing()},
			{Value: runtime.Long(44)},
		})
		if err != nil {
			t.Fatalf("invoke Host procedure: %v", err)
		}
		if got, valueErr := result.Int64(); valueErr != nil || got != 2 {
			t.Fatalf("ParamArray length = %v (%v), want 2", result, valueErr)
		}
	})
}

func TestProcedureParamArrayRejectsNamedParamArrayBeforeEvaluation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("counter", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ParamArrayNamedArguments",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"counter = counter + 1\nNextValue = counter"),
			procedure("Collect", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "head", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			}, &ast.TypeReference{Name: "Long"}, "Collect = head"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	// Assert the parser and registered declaration preserve the syntax that
	// the shared argument planner must reject. This distinguishes a stale or
	// malformed AST from a missed preflight in the source-call execution path.
	collect, ok := module.Declarations[1].(*ast.ProcedureDeclaration)
	if !ok || collect == nil {
		t.Fatalf("Collect declaration = %T, want *ast.ProcedureDeclaration", module.Declarations[1])
	}
	_, paramArrayIndex, signatureErr := validateProcedureParameters(collect.Parameters, true)
	if signatureErr != nil || paramArrayIndex != 1 {
		t.Fatalf("Collect ParamArray declaration index = %d (%v), want 1", paramArrayIndex, signatureErr)
	}
	expression := parseExpressionForContext("Collect(values:=NextValue())")
	call, ok := expression.(*ast.CallExpression)
	if !ok || call == nil || len(call.Arguments) != 1 || call.Arguments[0] == nil {
		t.Fatalf("parsed named ParamArray call = %#v, want one-argument call expression", expression)
	}
	if call.Arguments[0].Name != "values" {
		t.Fatalf("parsed argument name = %q, want values", call.Arguments[0].Name)
	}
	if _, err := ctx.Evaluate(call); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("named ParamArray slot call error = %v, want ErrUnsupportedArgument", err)
	}
	if _, _, err := ctx.InvokePublicProcedureWithHostArguments("ParamArrayNamedArguments", "Collect", []HostCallArgument{
		{Name: "values", Value: runtime.Long(1)},
	}); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("Host named ParamArray call error = %v, want ErrUnsupportedArgument", err)
	}
	counter, err := ctx.Resolve("counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := counter.Int64(); valueErr != nil || got != 0 {
		t.Fatalf("named argument expression ran before ParamArray call rejection: %v (%v)", counter, valueErr)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


func TestProcedureParamArrayRejectsNamedFixedArgumentsBeforeEvaluation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("counter", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ParamArrayNamedFixedArguments",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("NextValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"counter = counter + 1\nNextValue = counter"),
			procedure("Collect", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "head", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			}, &ast.TypeReference{Name: "Long"}, "Collect = head"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	// The fixed parameter name must be rejected just like the ParamArray name,
	// and rejection must happen before evaluating NextValue().
	expression := parseExpressionForContext("Collect(head:=NextValue())")
	call, ok := expression.(*ast.CallExpression)
	if !ok || call == nil || len(call.Arguments) != 1 || call.Arguments[0] == nil || call.Arguments[0].Name != "head" {
		t.Fatalf("parsed named fixed-parameter call = %#v, want head:= argument", expression)
	}
	if _, err := ctx.Evaluate(call); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("named fixed-parameter source call error = %v, want ErrUnsupportedArgument", err)
	}
	if _, _, err := ctx.InvokePublicProcedureWithHostArguments("ParamArrayNamedFixedArguments", "Collect", []HostCallArgument{
		{Name: "head", Value: runtime.Long(1)},
	}); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("named fixed-parameter Host call error = %v, want ErrUnsupportedArgument", err)
	}

	counter, err := ctx.Resolve("counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := counter.Int64(); valueErr != nil || got != 0 {
		t.Fatalf("named argument expression ran before ParamArray call rejection: %v (%v)", counter, valueErr)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


// A fixed positional parameter before ParamArray must not shift the meaning
// of an omitted ParamArray placeholder when calls enter through any bridge.
func TestParamArrayOmittedElementsAfterFixedArgumentAcrossInvocationBridges(t *testing.T) {
	newContext := func() *EvaluationContext {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		module := &ast.Module{
			Name: "ParamArrayFixedArgumentBridge",
			Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				procedure("CollectWithHead", ast.FunctionProcedure, []*ast.Parameter{
					{Name: "head", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
					{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true},
				}, &ast.TypeReference{Name: "Long"}, "CollectWithHead = head * 10 + UBound(values) + 1"),
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("register module: %v", err)
		}
		return ctx
	}
	assertResult := func(t *testing.T, result runtime.Variant) {
		t.Helper()
		if got, err := result.Int64(); err != nil || got != 71 {
			t.Fatalf("CollectWithHead result = %v (%v), want 71 (one supplied ParamArray element)", result, err)
		}
	}

	t.Run("source call", func(t *testing.T) {
		ctx := newContext()
		defer ctx.Close()
		result, err := ctx.Evaluate(parseExpressionForContext("CollectWithHead(7, , 44)"))
		if err != nil {
			t.Fatalf("evaluate source call: %v", err)
		}
		assertResult(t, result)
	})

	t.Run("project invocation", func(t *testing.T) {
		ctx := newContext()
		defer ctx.Close()
		result, err := ctx.InvokePublicProcedure("ParamArrayFixedArgumentBridge", "CollectWithHead", []ProjectProcedureArgument{
			{Value: runtime.Long(7)},
			{Missing: true},
			{Value: runtime.Long(44)},
		})
		if err != nil {
			t.Fatalf("invoke project procedure: %v", err)
		}
		assertResult(t, result)
	})

	t.Run("Host invocation", func(t *testing.T) {
		ctx := newContext()
		defer ctx.Close()
		result, _, err := ctx.InvokePublicProcedureWithHostArguments("ParamArrayFixedArgumentBridge", "CollectWithHead", []HostCallArgument{
			{Value: runtime.Long(7)},
			{Value: runtime.Missing()},
			{Value: runtime.Long(44)},
		})
		if err != nil {
			t.Fatalf("invoke Host procedure: %v", err)
		}
		assertResult(t, result)
	})
}
