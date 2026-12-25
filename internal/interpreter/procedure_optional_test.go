package interpreter

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/procedure_optional_byref_accessor_nested_error_test.go
// Optional ByRef defaults must remain accessor-local when a nested procedure
// mutates the argument and raises. Explicit caller variables must retain their
// alias and expose the mutation even though the caller handles the error.
func TestOptionalByRefAccessorNestedMutationBeforeErrorRespectsStorageBoundary(t *testing.T) {
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}

	tests := []struct {
		name       string
		kind       ast.ProcedureKind
		property   string
		callOmit   string
		callSupplied string
		parameters []*ast.Parameter
	}{
		{
			name: "Property Get", kind: ast.PropertyGetProcedure, property: "Value",
			callOmit: "observed = item.Value", callSupplied: "observed = item.Value(callerValue)",
			parameters: []*ast.Parameter{{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef}},
		},
		{
			name: "Property Let", kind: ast.PropertyLetProcedure, property: "Value",
			callOmit: "item.Value = 1", callSupplied: "item.Value(callerValue) = 1",
			parameters: []*ast.Parameter{
				{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
				{Name: "newValue", Type: longType, Passing: ast.ByVal},
			},
		},
		{
			name: "Property Set", kind: ast.PropertySetProcedure, property: "Child",
			callOmit: "Set item.Child = child", callSupplied: "Set item.Child(index:=callerValue) = child",
			parameters: []*ast.Parameter{
				{Name: "index", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef},
				{Name: "newValue", Type: objectType, Passing: ast.ByVal},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			var returnType *ast.TypeReference
			if tt.kind == ast.PropertyGetProcedure { returnType = variantType }
			module := &ast.Module{
				Name: "OptionalByRefAccessorNestedError",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "capturedState", Type: variantType}}},
					&ast.ProcedureDeclaration{
						Kind: ast.SubProcedure, Name: "MutateForwardedThenRaise",
						Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
						Body: parseStatementsForContext("target = target + 1\ncapturedState = target\nErr.Raise 721, \"nested.optional.byref.accessor\", \"nested mutation then failure\""),
					},
					&ast.ProcedureDeclaration{
						Kind: tt.kind, Name: tt.property, Parameters: tt.parameters,
						ReturnType: returnType,
						Body: parseStatementsForContext("MutateForwardedThenRaise index\n" + func() string {
							if tt.kind == ast.PropertyGetProcedure { return tt.property + " = capturedState" }
							return ""
						}()),
					},
					&ast.ProcedureDeclaration{
						Kind: ast.PropertyGetProcedure, Name: "Captured", ReturnType: variantType,
						Body: parseStatementsForContext("Captured = capturedState"),
					},
				},
			}
			if err := ctx.RegisterClassModule(module); err != nil { t.Fatalf("register class: %v", err) }
			instance, err := ctx.Evaluate(parseExpressionForContext("New OptionalByRefAccessorNestedError"))
			if err != nil { t.Fatal(err) }
			if err := ctx.DeclareVariable("item", instance); err != nil { t.Fatal(err) }
			if err := ctx.DeclareVariable("callerValue", runtime.Long(30)); err != nil { t.Fatal(err) }
			for _, name := range []string{"observed", "omittedCaptured", "callerAfterOmitted", "suppliedCaptured"} {
				if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil { t.Fatal(err) }
			}
			if err := ctx.DeclareVariable("child", runtime.ObjectValue(&testHostObject{})); err != nil { t.Fatal(err) }

			source := "On Error Resume Next\n" + tt.callOmit + "\nomittedCaptured = item.Captured\ncallerAfterOmitted = callerValue\n" +
				tt.callSupplied + "\nsuppliedCaptured = item.Captured"
			if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
				t.Fatalf("caller Resume Next should handle both accessor errors: %v", err)
			}

			assertLong := func(name string, want int64) {
				t.Helper()
				value, readErr := ctx.Evaluate(parseExpressionForContext(name))
				if readErr != nil { t.Fatalf("read %s: %v", name, readErr) }
				if got, convErr := value.Int64(); convErr != nil || got != want {
					t.Errorf("%s = %v (%v), want %d", name, value, convErr, want)
				}
			}
			assertLong("omittedCaptured", 11)
			assertLong("callerAfterOmitted", 30)
			assertLong("suppliedCaptured", 31)
			assertLong("callerValue", 31)
			assertErrMetadata(t, ctx, 721, "nested mutation then failure", "nested.optional.byref.accessor")
			assertProcedureFrameRestored(t, ctx)
		})
	}
}


// An intermediate procedure's own handler must receive a nested failure
// without losing the forwarded Optional ByRef storage identity.
func TestOptionalByRefNestedMutationUsesIntermediateErrorHandler(t *testing.T) {
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	module := &ast.Module{
		Name: "OptionalByRefIntermediateHandler",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "captured", Type: variantType},
				{Name: "handledNumber", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "afterCall", Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "MutateForwardedThenRaise",
				Parameters: []*ast.Parameter{{Name: "target", Type: variantType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("target = target + 1\ncaptured = target\nErr.Raise 722, \"nested.optional.byref.intermediate\", \"intermediate handler test\""),
			},
			procedure("ReadCaptured", ast.FunctionProcedure, nil, variantType, "ReadCaptured = captured"),
			procedure("ReadHandledNumber", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "ReadHandledNumber = handledNumber"),
			procedure("ReadAfterCall", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "ReadAfterCall = afterCall"),
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "ForwardOptionalByRef",
				Parameters: []*ast.Parameter{{Name: "value", Type: variantType, Optional: true, Default: parseExpressionForContext("10"), Passing: ast.ByRef}},
				Body: parseStatementsForContext("On Error GoTo Handler\nMutateForwardedThenRaise value\nafterCall = afterCall + 1\nExit Sub\nHandler:\nhandledNumber = Err.Number\nResume Next"),
			},
		},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	if err := ctx.DeclareVariable("callerValue", runtime.Long(30)); err != nil { t.Fatal(err) }
	// The caller owns Resume Next before entering the intermediate procedure;
	// its handler must be restored after both nested failures are consumed.
	ctx.resumeState.resumeNext = true

	if err := ctx.Execute(parseStatementsForContext("ForwardOptionalByRef\nForwardOptionalByRef callerValue")); err != nil {
		t.Fatalf("intermediate handlers should consume both nested errors: %v", err)
	}
	assertLong := func(name string, want int64) {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil { t.Fatalf("read %s: %v", name, err) }
		if got, convErr := value.Int64(); convErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, convErr, want)
		}
	}
	capturedValue, capturedErr := ctx.Evaluate(parseExpressionForContext("ReadCaptured()"))
	if capturedErr != nil { t.Fatalf("read captured through module accessor: %v", capturedErr) }
	if got, convErr := capturedValue.Int64(); convErr != nil || got != 31 { t.Fatalf("captured = %v (%v), want 31", capturedValue, convErr) }
	assertLong("callerValue", 31)
	for _, check := range []struct {
		name string
		want int64
	}{
		{name: "ReadHandledNumber()", want: 722},
		{name: "ReadAfterCall()", want: 2},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(check.name))
		if err != nil {
			t.Fatalf("read module state through %s: %v", check.name, err)
		}
		if got, convErr := value.Int64(); convErr != nil || got != check.want {
			t.Errorf("%s = %v (%v), want %d", check.name, value, convErr, check.want)
		}
	}
	assertProcedureFrameRestored(t, ctx)
}

// Source: internal/interpreter/procedure_optional_byref_nested_error_test.go
// A defaulted Optional ByRef argument owns callee-local storage. Mutations
// forwarded through another ByRef frame survive an error, but must not escape
// into caller storage. When the same parameter is explicitly supplied, the
// nested mutation must reach the caller's original variable.
func TestOptionalByRefNestedMutationBeforeErrorRespectsStorageBoundary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "OptionalByRefNestedError",
		Declarations: []ast.Declaration{
			procedure("MutateForwardedThenRaise", ast.SubProcedure, []*ast.Parameter{
				{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
			}, nil, "target = target + 1\nErr.Raise 721, \"nested.optional.byref\", \"nested mutation then failure\""),
			procedure("ForwardOptionalByRef", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Passing: ast.ByRef, Optional: true, Default: parseExpressionForContext("10"), Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
			}, nil, "MutateForwardedThenRaise value"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.DeclareVariable("callerValue", runtime.Long(30)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("observed", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"ForwardOptionalByRef\n" +
			"observed = callerValue\n" +
			"ForwardOptionalByRef callerValue\n" +
			"observed = callerValue",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle both nested errors: %v", err)
	}

	for name, want := range map[string]int64{"callerValue": 31, "observed": 31} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, convErr := value.Int64(); convErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, convErr, want)
		}
	}
	assertErrMetadata(t, ctx, 721, "nested mutation then failure", "nested.optional.byref")
	assertProcedureFrameRestored(t, ctx)
}

// Source: internal/interpreter/procedure_optional_default_binding_error_frame_test.go
// Optional defaults are evaluated after explicit arguments have been bound,
// but still before entering the callee frame. A failing default must therefore
// leave explicit ByRef cells untouched and restore the caller's environment.
func TestOptionalDefaultEvaluationErrorDoesNotEnterCalleeOrLeakFrame(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "OptionalDefaultBindingFailure",
		Declarations: []ast.Declaration{
			procedure("FailOptionalDefault", ast.FunctionProcedure, nil,
				&ast.TypeReference{Name: "Long"},
				"Err.Raise 717, \"optional.default\", \"optional default failed\""),
			procedure("MutateWithOptionalDefault", ast.SubProcedure, []*ast.Parameter{
				{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
				{Name: "delta", Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("FailOptionalDefault()"), Type: &ast.TypeReference{Name: "Long"}},
			}, nil, "target = target + delta"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedures: %v", err)
	}
	if err := ctx.DeclareVariable("target", runtime.Long(50)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("observed", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"MutateWithOptionalDefault target\n" +
			"observed = target",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle Optional default error: %v", err)
	}
	for name, want := range map[string]int64{"target": 50, "observed": 50} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d (callee body must not run)", name, got, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 717, "optional default failed", "optional.default")
	assertProcedureFrameRestored(t, ctx)
}

// Source: internal/interpreter/procedure_optional_default_evaluation_order_test.go
// Explicit expressions run in source order before omitted defaults are
// evaluated. Defaults then run once each in declaration order, even when the
// only explicit argument is named and targets a later parameter.
func TestOptionalDefaultsEvaluateAfterExplicitArgumentsInDeclarationOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.resumeState.resumeNext = true
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "OptionalDefaultEvaluationOrder",
		Declarations: []ast.Declaration{
			procedure("NextDefaultValue", ast.FunctionProcedure, nil, longType,
				"sequence = sequence + 1\nNextDefaultValue = sequence"),
			procedure("CombineDefaults", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "explicitValue", Type: longType, Passing: ast.ByVal},
				{Name: "first", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("NextDefaultValue()")},
				{Name: "second", Type: longType, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("NextDefaultValue()")},
			}, longType, "CombineDefaults = first * 100 + second * 10 + explicitValue"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("CombineDefaults(explicitValue:=NextDefaultValue())"))
	if err != nil {
		t.Fatalf("evaluate call: %v", err)
	}
	if got, convErr := value.Int64(); convErr != nil || got != 231 {
		t.Fatalf("result = %v (%v), want 231 (explicit=1, first default=2, second default=3)", value, convErr)
	}
	sequence, err := ctx.Evaluate(parseExpressionForContext("sequence"))
	if err != nil {
		t.Fatal(err)
	}
	if got, convErr := sequence.Int64(); convErr != nil || got != 3 {
		t.Fatalf("sequence = %v (%v), want 3; each expression must execute exactly once", sequence, convErr)
	}
	assertProcedureFrameRestored(t, ctx)
}

// Source: internal/interpreter/procedure_optional_default_partial_failure_test.go
// Argument/default evaluation is not transactional: side effects completed
// before a later default raises an error remain observable, while the callee
// itself is never entered and its ByRef target remains unchanged.
func TestLaterOptionalDefaultFailurePreservesEarlierEvaluationSideEffects(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sequence", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "OptionalDefaultPartialFailure",
		Declarations: []ast.Declaration{
			procedure("NextEvaluation", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"sequence = sequence + 1\nNextEvaluation = sequence"),
			procedure("FailLaterDefault", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Err.Raise 719, \"optional.default.later\", \"later default failed\""),
			procedure("MutateAfterDefaults", ast.SubProcedure, []*ast.Parameter{
				{Name: "target", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "explicitValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("NextEvaluation()")},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal, Optional: true, Default: parseExpressionForContext("FailLaterDefault()")},
			}, nil, "target = explicitValue + first + second"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.DeclareVariable("target", runtime.Long(50)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"MutateAfterDefaults target, NextEvaluation()\n",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle later default failure: %v", err)
	}

	for name, want := range map[string]int64{"target": 50, "sequence": 2} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, convErr := value.Int64(); convErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, convErr, want)
		}
	}
	assertErrMetadata(t, ctx, 719, "later default failed", "optional.default.later")
	assertProcedureFrameRestored(t, ctx)
}

// Source: internal/interpreter/procedure_optional_paramarray_integration_test.go
// Ordinary procedures and Property Get share the same Optional/ParamArray
// binding contract. Keep the source-call path covered independently.
func TestProcedureOptionalOmissionBeforeParamArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	module := &ast.Module{
		Name: "ProcedureOptionalParamArray",
		Declarations: []ast.Declaration{
			procedure("CollectValues", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "offset", Type: longType, Optional: true, Default: parseExpressionForContext("7"), Passing: ast.ByVal},
				{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			}, longType, "CollectValues = offset + values(0) + values(1)"),
			procedure("DefaultWithEmptyValues", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "offset", Type: longType, Optional: true, Default: parseExpressionForContext("11"), Passing: ast.ByVal},
				{Name: "values", Type: variantType, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			}, longType, "DefaultWithEmptyValues = offset"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	got, err := ctx.Evaluate(parseExpressionForContext("CollectValues(, 20, 30)"))
	if err != nil {
		t.Fatalf("call with omitted Optional before ParamArray: %v", err)
	}
	if number, valueErr := got.Int64(); valueErr != nil || number != 57 {
		t.Fatalf("CollectValues(, 20, 30) = %v (%v), want 57", got, valueErr)
	}

	empty, err := ctx.Evaluate(parseExpressionForContext("DefaultWithEmptyValues()"))
	if err != nil {
		t.Fatalf("call with empty ParamArray: %v", err)
	}
	if number, valueErr := empty.Int64(); valueErr != nil || number != 11 {
		t.Fatalf("DefaultWithEmptyValues() = %v (%v), want 11", empty, valueErr)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// Source: internal/interpreter/procedure_optional_variant_missing_byref_forwarding_test.go
// An Optional Variant without a default starts as Missing, but it still owns
// local storage when omitted. Forwarding it ByRef must preserve that storage
// identity without accidentally creating an alias to any caller variable.
func TestOptionalVariantMissingStorageSurvivesNestedByRefForwarding(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	booleanType := &ast.TypeReference{Name: "Boolean"}
	module := &ast.Module{
		Name: "OptionalMissingByRefForwarding",
		Declarations: []ast.Declaration{
			procedure("ReplaceForwardedValue", ast.SubProcedure, []*ast.Parameter{
				{Name: "target", Type: variantType, Passing: ast.ByRef},
			}, nil, "target = 42"),
			procedure("ForwardOptionalMissing", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: variantType, Passing: ast.ByRef, Optional: true},
			}, nil,
				"missingBefore = IsMissing(value)\n"+
					"ReplaceForwardedValue value\n"+
					"missingAfter = IsMissing(value)\n"+
					"forwardedValue = value"),
			procedure("ObserveOptionalMissing", ast.FunctionProcedure, []*ast.Parameter{
				{Name: "value", Type: variantType, Passing: ast.ByRef, Optional: true},
			}, booleanType, "ObserveOptionalMissing = IsMissing(value)"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.DeclareVariable("missingBefore", runtime.Boolean(false)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("missingAfter", runtime.Boolean(false)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("forwardedValue", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("callerValue", runtime.Long(30)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"ForwardOptionalMissing",
	)); err != nil {
		t.Fatalf("execute nested Optional ByRef calls: %v", err)
	}

	for name, want := range map[string]bool{"missingBefore": true, "missingAfter": false} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, boolErr := value.Bool(); boolErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %v", name, got, boolErr, want)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardOptionalMissing value:=")); err != nil {
		t.Fatalf("execute named-omitted Optional ByRef call: %v", err)
	}
	for name, want := range map[string]bool{"missingBefore": true, "missingAfter": false} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatalf("read %s after named omission: %v", name, err)
		}
		if got, boolErr := value.Bool(); boolErr != nil || got != want {
			t.Errorf("%s after named omission = %v (%v), want %v", name, got, boolErr, want)
		}
	}
	forwarded, err := ctx.Evaluate(parseExpressionForContext("forwardedValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := forwarded.Int64(); valueErr != nil || got != 42 {
		t.Fatalf("forwardedValue = %v (%v), want 42 after nested ByRef mutation", forwarded, valueErr)
	}
	callerValue, err := ctx.Evaluate(parseExpressionForContext("callerValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := callerValue.Int64(); valueErr != nil || got != 30 {
		t.Fatalf("callerValue = %v (%v), want 30 after omitted Optional forwarding", callerValue, valueErr)
	}
	if err := ctx.Execute(parseStatementsForContext("ForwardOptionalMissing callerValue")); err != nil {
		t.Fatalf("forward explicitly supplied ByRef variable: %v", err)
	}
	callerValue, err = ctx.Evaluate(parseExpressionForContext("callerValue"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := callerValue.Int64(); valueErr != nil || got != 42 {
		t.Fatalf("callerValue = %v (%v), want 42 after explicitly supplied ByRef forwarding", callerValue, valueErr)
	}

	omitted, err := ctx.Evaluate(parseExpressionForContext("ObserveOptionalMissing()"))
	if err != nil {
		t.Fatalf("observe omitted Optional Variant: %v", err)
	}
	if got, boolErr := omitted.Bool(); boolErr != nil || !got {
		t.Fatalf("omitted Optional Variant IsMissing = %v (%v), want true", got, boolErr)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}
