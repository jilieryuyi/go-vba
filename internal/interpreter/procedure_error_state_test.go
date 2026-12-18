package interpreter

import (
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A failing callee does not roll back writes made through a ByRef argument.
// The caller's On Error Resume Next frame must also be restored before the
// failed call statement is handled.
func TestByRefScalarMutationSurvivesErrRaiseAndCallerResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("MutateThenRaise", ast.SubProcedure, []*ast.Parameter{
			{Name: "value", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
		}, nil, "value = value + 1\nErr.Raise 701, \"callee.source\", \"failure after mutation\""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"value": runtime.Long(10),
		"observed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext("On Error Resume Next\nMutateThenRaise value\nobserved = value")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle callee error: %v", err)
	}
	for name, want := range map[string]int64{"value": 11, "observed": 11} {
		got, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if number, _ := got.Int64(); number != want {
			t.Errorf("%s = %v, want %d", name, got, want)
		}
	}
	assertErrMetadata(t, ctx, 701, "failure after mutation", "callee.source")
	assertProcedureFrameRestored(t, ctx)
}

// The same contract applies when a ByRef array is forwarded through more
// than one procedure frame before the innermost procedure raises an error.
func TestByRefArrayMutationSurvivesNestedErrRaiseAndCallerResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	arrayParameter := func(name string) *ast.Parameter {
		return &ast.Parameter{
			Name: name, Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"},
			Dimensions: []*ast.ArrayBound{{}},
		}
	}
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("InnerMutateThenRaise", ast.SubProcedure, []*ast.Parameter{arrayParameter("items")}, nil,
			"items(0) = items(0) + 5\nErr.Raise 702, \"inner.source\", \"nested failure\""),
		procedure("ForwardArray", ast.SubProcedure, []*ast.Parameter{arrayParameter("items")}, nil,
			"InnerMutateThenRaise items"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	program := parseStatementsForContext(
		"Dim values() As Long\nReDim values(0 To 1)\nvalues(0) = 20\n" +
			"On Error Resume Next\nForwardArray values",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle nested callee error: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("values(0)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 25 {
		t.Fatalf("caller array element = %v, want 25", value)
	}
	assertErrMetadata(t, ctx, 702, "nested failure", "inner.source")
	assertProcedureFrameRestored(t, ctx)
}

func assertErrMetadata(t *testing.T, ctx *EvaluationContext, number int64, description, source string) {
	t.Helper()
	for member, want := range map[string]string{
		"Number": descriptionNumber(number),
		"Description": description,
		"Source": source,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + member))
		if err != nil {
			t.Fatalf("read Err.%s: %v", member, err)
		}
		if member == "Number" {
			got, _ := value.Int64()
			if got != number {
				t.Errorf("Err.Number = %d, want %d", got, number)
			}
			continue
		}
		got, _ := value.Text()
		if got != want {
			t.Errorf("Err.%s = %q, want %q", member, got, want)
		}
	}
}

func descriptionNumber(number int64) string { return fmt.Sprint(number) }

// assertErrClearedAfterResume applies the post-Resume contract: executing
// Resume resets the public Err properties while the most recently raised
// error stays observable through Error() without an argument.
func assertErrClearedAfterResume(t *testing.T, ctx *EvaluationContext, number int64, description string) {
	t.Helper()
	if ctx.errState.number != 0 || ctx.errState.description != "" || ctx.errState.source != "" {
		t.Errorf("Err public properties were not cleared by Resume: %+v", ctx.errState)
	}
	if int64(ctx.errState.lastRaisedNumber) != number || ctx.errState.lastRaisedDescription != description {
		t.Errorf("last raised error = (%d, %q), want (%d, %q)",
			ctx.errState.lastRaisedNumber, ctx.errState.lastRaisedDescription, number, description)
	}
}

func assertProcedureFrameRestored(t *testing.T, ctx *EvaluationContext) {
	t.Helper()
	assertProcedureFrameRestoredExpectingResumeNext(t, ctx, true)
}

// assertProcedureFrameRestoredWithoutHandler applies the same frame and scope
// contract for a caller that never installed an error handler. Such a caller
// expects the raised error to propagate and Resume Next to remain off.
func assertProcedureFrameRestoredWithoutHandler(t *testing.T, ctx *EvaluationContext) {
	t.Helper()
	assertProcedureFrameRestoredExpectingResumeNext(t, ctx, false)
}

// assertProcedureFrameRestoredWithErrorLabel applies the frame and scope
// contract for a caller whose named handler stayed installed while the frame
// unwound. Installing `On Error GoTo` retains the label, so it must survive.
func assertProcedureFrameRestoredWithErrorLabel(t *testing.T, ctx *EvaluationContext, label string) {
	t.Helper()
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Errorf("procedure frame leaked: callDepth=%d executeDepth=%d callStack=%#v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
	if ctx.Variables != ctx.rootVariables {
		t.Error("caller variable environment was not restored")
	}
	if ctx.resumeState.resumeNext || ctx.resumeState.errorLabel != label || ctx.resumeState.handlerActive {
		t.Errorf("caller error mode was not restored: ResumeNext=%t ErrorLabel=%q HandlerActive=%t",
			ctx.resumeState.resumeNext, ctx.resumeState.errorLabel, ctx.resumeState.handlerActive)
	}
}

func assertProcedureFrameRestoredExpectingResumeNext(t *testing.T, ctx *EvaluationContext, resumeNext bool) {
	t.Helper()
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Errorf("procedure frame leaked: callDepth=%d executeDepth=%d callStack=%#v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
	if ctx.Variables != ctx.rootVariables {
		t.Error("caller variable environment was not restored")
	}
	if ctx.resumeState.resumeNext != resumeNext || ctx.resumeState.errorLabel != "" || ctx.resumeState.handlerActive {
		t.Errorf("caller error mode was not restored: ResumeNext=%t ErrorLabel=%q HandlerActive=%t",
			ctx.resumeState.resumeNext, ctx.resumeState.errorLabel, ctx.resumeState.handlerActive)
	}
}


// A UDT value passed ByRef remains the caller's storage across multiple
// procedure frames. A runtime error must not discard a field mutation made
// before the error was raised.
func TestByRefUDTFieldMutationSurvivesNestedErrRaiseAndCallerResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefUDTError",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "Record",
				Fields: []*ast.VariableDeclarator{
					{Name: "Count", Type: &ast.TypeReference{Name: "Long"}},
				},
			},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "record", Type: &ast.TypeReference{Name: "Record"}},
			}},
			procedure("InnerUpdateThenRaise", ast.SubProcedure, []*ast.Parameter{
				{Name: "item", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}},
			}, nil, "item.Count = item.Count + 7\nErr.Raise 703, \"udt.inner\", \"UDT update failed\""),
			procedure("ForwardRecord", ast.SubProcedure, []*ast.Parameter{
				{Name: "source", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Record"}},
			}, nil, "InnerUpdateThenRaise source"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.ExecuteModule("ByRefUDTError", parseStatementsForContext(
		"record.Count = 30\nOn Error Resume Next\nForwardRecord record",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle nested UDT error: %v", err)
	}

	record, err := ctx.modules[normalizeIdentifier("ByRefUDTError")].variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	count, err := record.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := count.Int64(); got != 37 {
		t.Fatalf("caller record.Count = %v, want 37", count)
	}
	assertErrMetadata(t, ctx, 703, "UDT update failed", "udt.inner")
	assertProcedureFrameRestored(t, ctx)
}


// Variant fields inside UDT values preserve their ByRef alias when the callee
// raises after mutating an element of the array stored in that field.
func TestByRefVariantUDTFieldMutationSurvivesErrRaiseAndCallerResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefVariantUDTError",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: &ast.TypeReference{Name: "ContainerRecord"},
			}}},
			procedure("MutatePayloadThenRaise", ast.SubProcedure, []*ast.Parameter{{
				Name: "payload", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Variant"},
			}}, nil, "payload(0).Value = 888\nErr.Raise 704, \"variant.udt.inner\", \"Variant UDT update failed\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	leaf := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(20)},
	)
	payload, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, leaf)
	if err != nil {
		t.Fatal(err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	source, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if err := source.SetField("Payload", payload); err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(source, ast.LetAssignment); err != nil {
		t.Fatal(err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"On Error Resume Next\nMutatePayloadThenRaise source.Payload",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle Variant UDT error: %v", err)
	}
	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	storedPayload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	storedLeaf, err := storedPayload.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	storedValue, err := storedLeaf.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := storedValue.Int64(); err != nil || got != 888 {
		t.Fatalf("caller Variant UDT array element = %d, %v; want 888 after callee error", got, err)
	}
	assertErrMetadata(t, ctx, 704, "Variant UDT update failed", "variant.udt.inner")
	assertProcedureFrameRestored(t, ctx)
}


// A Variant UDT field forwarded through an intermediate ByRef procedure must
// still target the original caller storage when the innermost frame raises.
func TestByRefVariantUDTFieldMutationSurvivesForwardedErrRaise(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ByRefVariantUDTForwardedError",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "LeafRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: &ast.TypeReference{Name: "Long"}},
			}},
			&ast.UserTypeDeclaration{Name: "ContainerRecord", Fields: []*ast.VariableDeclarator{
				{Name: "Payload", Type: &ast.TypeReference{Name: "Variant"}},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "source", Type: &ast.TypeReference{Name: "ContainerRecord"},
			}}},
			procedure("InnerMutatePayloadThenRaise", ast.SubProcedure, []*ast.Parameter{{
				Name: "payload", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Variant"},
			}}, nil, "payload(0).Value = 901\nErr.Raise 705, \"variant.forward.inner\", \"forwarded Variant failure\""),
			procedure("ForwardPayload", ast.SubProcedure, []*ast.Parameter{{
				Name: "payload", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Variant"},
			}}, nil, "InnerMutatePayloadThenRaise payload"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	leaf := runtime.UserDefinedValueWithIdentity(
		"LeafRecord", ctx.userTypeIdentity("LeafRecord"),
		map[string]runtime.Variant{"Value": runtime.Long(20)},
	)
	payload, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, leaf)
	if err != nil {
		t.Fatal(err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	sourceCell, err := state.variables.findVariable("source")
	if err != nil {
		t.Fatal(err)
	}
	source, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if err := source.SetField("Payload", payload); err != nil {
		t.Fatal(err)
	}
	if err := sourceCell.assignValue(source, ast.LetAssignment); err != nil {
		t.Fatal(err)
	}

	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"On Error Resume Next\nForwardPayload source.Payload\nsource.Payload(0).Value = source.Payload(0).Value + 1",
	)); err != nil {
		t.Fatalf("caller Resume Next should handle forwarded Variant error and continue: %v", err)
	}
	stored, err := sourceCell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	storedPayload, err := stored.Field("Payload")
	if err != nil {
		t.Fatal(err)
	}
	storedLeaf, err := storedPayload.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	storedValue, err := storedLeaf.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := storedValue.Int64(); err != nil || got != 902 {
		t.Fatalf("caller Variant UDT array element = %d, %v; want 902 after forwarded error and caller continuation", got, err)
	}
	assertErrMetadata(t, ctx, 705, "forwarded Variant failure", "variant.forward.inner")
	assertProcedureFrameRestored(t, ctx)
}


// Error handlers belong to their procedure frames. A callee that handles its
// own error must not replace the caller's handler; the caller can still handle
// a later, independent error after the callee returns.
func TestNestedProcedureHandlersRestoreCallerHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedErrorHandlerFrames",
		Declarations: []ast.Declaration{
			procedure("CalleeHandlesError", ast.SubProcedure, nil, nil,
				"On Error GoTo CalleeFailed\nErr.Raise 709, \"callee.source\", \"callee failure\"\nExit Sub\nCalleeFailed:\ninnerNumber = Err.Number\nResume Next"),
			procedure("CallerHandlesLaterError", ast.SubProcedure, nil, nil,
				"On Error GoTo CallerFailed\nCalleeHandlesError\nErr.Raise 710, \"caller.source\", \"caller failure\"\nExit Sub\nCallerFailed:\nouterNumber = Err.Number\nResume Next"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"innerNumber": runtime.Long(0),
		"outerNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("CallerHandlesLaterError")); err != nil {
		t.Fatalf("nested procedure error handlers should complete: %v", err)
	}
	for name, want := range map[string]int64{"innerNumber": 709, "outerNumber": 710} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


// Err is shared by the project execution context, while On Error mode is
// restored per procedure frame. Clearing Err in a callee therefore clears the
// caller-visible Err properties without disabling the caller's handler.
func TestNestedProcedureErrClearAndGoToZeroHaveDistinctScopes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "NestedErrClearScopes",
		Declarations: []ast.Declaration{
			procedure("CalleeClearsErrAndDisablesHandler", ast.SubProcedure, nil, nil,
				"On Error GoTo CalleeFailed\nErr.Raise 711, \"callee.source\", \"callee failure\"\nAfterRaise:\nOn Error GoTo 0\nExit Sub\nCalleeFailed:\ninnerNumber = Err.Number\nErr.Clear\nResume Next"),
			procedure("CallerObservesClearAndHandlesError", ast.SubProcedure, nil, nil,
				"On Error GoTo CallerFailed\nCalleeClearsErrAndDisablesHandler\nobservedNumber = Err.Number\nobservedDescription = Err.Description\nobservedLastError = Error()\nErr.Raise 712, \"caller.source\", \"caller failure\"\nExit Sub\nCallerFailed:\nouterNumber = Err.Number\nResume Next"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"innerNumber": runtime.Long(0),
		"observedNumber": runtime.Long(int32(-1)),
		"observedDescription": runtime.String("not cleared"),
		"observedLastError": runtime.String(""),
		"outerNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("CallerObservesClearAndHandlesError")); err != nil {
		t.Fatalf("nested Err lifecycle should complete: %v", err)
	}
	for name, want := range map[string]int64{
		"innerNumber": 711,
		"observedNumber": 0,
		"outerNumber": 712,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"observedDescription": "",
		"observedLastError": "callee failure",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


// An unhandled error in a leaf procedure must unwind through intermediate
// procedures until it reaches the first caller frame with an enabled handler.
func TestCallerGoToHandlerReceivesUnhandledErrorFromNestedCallee(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "DeepGoToHandler", Declarations: []ast.Declaration{
		procedure("DeepLeafFailure", ast.SubProcedure, nil, nil,
			"Err.Raise 713, \"deep.leaf\", \"deep failure\""),
		procedure("MiddlePassesFailure", ast.SubProcedure, nil, nil,
			"DeepLeafFailure"),
		procedure("CallerHandlesDeepFailure", ast.SubProcedure, nil, nil,
			"On Error GoTo CallerFailed\nMiddlePassesFailure\nafterCall = 1\nExit Sub\nCallerFailed:\nouterNumber = Err.Number\nouterSource = Err.Source\nouterDescription = Err.Description\nResume Next"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"afterCall": runtime.Long(0),
		"outerNumber": runtime.Long(0),
		"outerSource": runtime.String(""),
		"outerDescription": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("CallerHandlesDeepFailure")); err != nil {
		t.Fatalf("caller GoTo handler should receive the nested error: %v", err)
	}
	for name, want := range map[string]int64{"outerNumber": 713, "afterCall": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"outerSource": "deep.leaf",
		"outerDescription": "deep failure",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// An error raised while a procedure's handler is active cannot be handled
// recursively by that same handler; it must propagate to the caller.
func TestErrorRaisedInsideActiveHandlerPropagatesOutward(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ActiveHandlerRaise", Declarations: []ast.Declaration{
		procedure("RaiseAgainInsideHandler", ast.SubProcedure, nil, nil,
			"On Error GoTo Handler\nErr.Raise 714, \"first.error\", \"first failure\"\nExit Sub\nHandler:\nErr.Raise 715, \"handler.error\", \"handler failure\""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	err := ctx.Execute(parseStatementsForContext("RaiseAgainInsideHandler"))
	mapped := MapExecutionError(err)
	if mapped == nil || mapped.Number != 715 || mapped.Source != "handler.error" ||
		mapped.Description != "handler failure" {
		t.Fatalf("error escaping active handler = %#v (raw %v), want error 715 from handler body", mapped, err)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler-active state leaked after procedure unwound")
	}
	if ctx.errState.number != 715 || ctx.errState.description != "handler failure" {
		t.Fatalf("Err after active-handler failure = (%d, %q), want (715, handler failure)",
			ctx.errState.number, ctx.errState.description)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


// VBA searches outward when an error occurs inside an active handler: the
// active handler cannot re-enter, but an enabled, inactive caller handler can.
func TestErrorInsideActiveMiddleHandlerSkipsToInactiveOuterHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ActiveHandlerUnwind", Declarations: []ast.Declaration{
		procedure("ActiveHandlerLeafFailure", ast.SubProcedure, nil, nil,
			"Err.Raise 716, \"leaf.from.active.handler\", \"leaf failure\""),
		procedure("MiddleHandlerCallsFailingLeaf", ast.SubProcedure, nil, nil,
			"On Error GoTo MiddleFailed\nErr.Raise 715, \"middle.initial\", \"middle initial failure\"\nExit Sub\nMiddleFailed:\nmiddleNumber = Err.Number\nActiveHandlerLeafFailure\nResume Next"),
		procedure("OuterHandlerCatchesPastActiveMiddle", ast.SubProcedure, nil, nil,
			"On Error GoTo OuterFailed\nMiddleHandlerCallsFailingLeaf\nafterNestedCall = 1\nExit Sub\nOuterFailed:\nouterNumber = Err.Number\nouterSource = Err.Source\nouterDescription = Err.Description\nResume Next"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"middleNumber": runtime.Long(0),
		"outerNumber": runtime.Long(0),
		"outerSource": runtime.String(""),
		"outerDescription": runtime.String(""),
		"afterNestedCall": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("OuterHandlerCatchesPastActiveMiddle")); err != nil {
		t.Fatalf("outer inactive handler should receive error past active middle handler: %v", err)
	}
	for name, want := range map[string]int64{
		"middleNumber": 715,
		"outerNumber": 716,
		"afterNestedCall": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"outerSource": "leaf.from.active.handler",
		"outerDescription": "leaf failure",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


// Err.Raise inherits omitted optional metadata from the current Err object.
// When invoked inside an active callee handler, the new error must propagate
// outward with the inherited Source/Description/HelpFile/HelpContext intact.
func TestErrRaiseInActiveCalleeHandlerPreservesOmittedMetadataToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "RaiseMetadataPropagation", Declarations: []ast.Declaration{
		procedure("CalleeReraisesWithOmittedMetadata", ast.SubProcedure, nil, nil,
			"On Error GoTo CalleeFailed\nErr.Raise 717, \"origin.project.component\", \"original failure\", \"origin-help.chm\", 7170\nExit Sub\nCalleeFailed:\nErr.Raise 718"),
		procedure("CallerCapturesReraisedMetadata", ast.SubProcedure, nil, nil,
			"On Error GoTo CallerFailed\nCalleeReraisesWithOmittedMetadata\nafterReraise = 1\nExit Sub\nCallerFailed:\nouterNumber = Err.Number\nouterSource = Err.Source\nouterDescription = Err.Description\nouterHelpFile = Err.HelpFile\nouterHelpContext = Err.HelpContext\nResume Next"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"outerNumber": runtime.Long(0),
		"outerSource": runtime.String(""),
		"outerDescription": runtime.String(""),
		"outerHelpFile": runtime.String(""),
		"outerHelpContext": runtime.Long(0),
		"afterReraise": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("CallerCapturesReraisedMetadata")); err != nil {
		t.Fatalf("caller should handle the reraised error: %v", err)
	}
	for name, want := range map[string]int64{
		"outerNumber": 718,
		"outerHelpContext": 7170,
		"afterReraise": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"outerSource": "origin.project.component",
		"outerDescription": "original failure",
		"outerHelpFile": "origin-help.chm",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


func TestErrorStatementRaisesIntrinsicVBAErrorAndPopulatesErr(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	program := parseStatementsForContext("On Error Resume Next\nError 91\nafterError = 1")
	if err := ctx.DeclareVariable("afterError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should handle Error statement: %v", err)
	}
	assertErrMetadata(t, ctx, 91, "Object variable or With block variable not set", "GoVBA")
	value, err := ctx.Evaluate(parseExpressionForContext("afterError"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 1 {
		t.Fatalf("afterError = %v, want 1 (execution should continue)", value)
	}
}

func TestErrorStatementRejectsZeroNumber(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	err := ctx.Execute(parseStatementsForContext("Error 0"))
	if err == nil {
		t.Fatal("Error 0 should fail because zero does not identify a runtime error")
	}
}

// A procedure owns temporary Resume state. Entering and leaving a callee must
// not consume or replace a caller's suspended statement, retry, or loop
// continuation, even when the callee configures and handles its own error.
func TestCalleeRestoresCallersPendingResumeContinuations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ResumeContinuationIsolation", Declarations: []ast.Declaration{
		procedure("CalleeHandlesItsOwnError", ast.SubProcedure, nil, nil,
			"On Error Resume Next\nErr.Raise 719, \"callee\", \"handled locally\"\ncalleeContinued = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.DeclareVariable("calleeContinued", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	pending := ast.Statement(&ast.OnErrorStatement{Mode: ast.OnErrorResumeNext})
	ctx.resumeState.continuation = []ast.Statement{pending}
	ctx.resumeState.retryContinuation = []ast.Statement{pending}
	loopContinuationCalls := 0
	ctx.resumeState.loopContinuation = func(skipFault bool, cursor *goSubFrameCursor) error {
		loopContinuationCalls++
		if !skipFault {
			t.Error("restored caller loop continuation received skipFault=false")
		}
		return nil
	}

	if err := ctx.Execute(parseStatementsForContext("CalleeHandlesItsOwnError")); err != nil {
		t.Fatalf("callee should handle its own error and return: %v", err)
	}
	if len(ctx.resumeState.continuation) != 1 || ctx.resumeState.continuation[0] != pending {
		t.Fatal("callee consumed or replaced caller's pending statement continuation")
	}
	if len(ctx.resumeState.retryContinuation) != 1 || ctx.resumeState.retryContinuation[0] != pending {
		t.Fatal("callee consumed or replaced caller's pending retry continuation")
	}
	if ctx.resumeState.loopContinuation == nil {
		t.Fatal("callee consumed caller's pending loop continuation")
	}
	if loopContinuationCalls != 0 {
		t.Fatalf("callee invoked caller's suspended loop continuation %d times", loopContinuationCalls)
	}
	if ctx.resumeState.resumeNext || ctx.resumeState.errorLabel != "" || ctx.resumeState.handlerActive {
		t.Fatalf("callee error mode leaked into caller: ResumeNext=%t ErrorLabel=%q HandlerActive=%t",
			ctx.resumeState.resumeNext, ctx.resumeState.errorLabel, ctx.resumeState.handlerActive)
	}
	if err := ctx.resumeState.loopContinuation(true, nil); err != nil {
		t.Fatalf("invoke restored caller loop continuation: %v", err)
	}
	if loopContinuationCalls != 1 {
		t.Fatalf("restored caller loop continuation calls = %d, want 1", loopContinuationCalls)
	}
}


func TestExitSubFromActiveErrorHandlerRestoresProcedureAndCallerState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ExitSubFromHandler", Declarations: []ast.Declaration{
		procedure("HandleAndExitSub", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\nErr.Raise 720, \"handler.exit\", \"stop in handler\"\nafterRaise = 1\nExit Sub\nFailed:\nhandlerReached = handlerReached + 1\nExit Sub"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"handlerReached": runtime.Long(0),
		"afterRaise": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next\nHandleAndExitSub\ncallerContinued = 1")); err != nil {
		t.Fatalf("Exit Sub from active error handler: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerReached": 1,
		"afterRaise": 0,
		"callerContinued": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertProcedureFrameRestored(t, ctx)
}

func TestExitFunctionFromActiveErrorHandlerPreservesAssignedReturnValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ExitFunctionFromHandler", Declarations: []ast.Declaration{
		procedure("HandleAndExitFunction", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
			"HandleAndExitFunction = 721\nOn Error GoTo Failed\nErr.Raise 722, \"handler.exit\", \"return from handler\"\nHandleAndExitFunction = -1\nExit Function\nFailed:\nhandlerReached = handlerReached + 1\nExit Function"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.DeclareVariable("handlerReached", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("HandleAndExitFunction()"))
	if err != nil {
		t.Fatalf("Exit Function from active error handler: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 721 {
		t.Errorf("function result = %v, %v; want 721", value, valueErr)
	}
	reached, err := ctx.Resolve("handlerReached")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := reached.Int64(); valueErr != nil || got != 1 {
		t.Errorf("handlerReached = %v, %v; want 1", reached, valueErr)
	}
	assertProcedureFrameRestored(t, ctx)
}


// Clearing Err in a caller's handler must not lose the suspended failed-call
// continuation or the callee's original error metadata retained by Error().
func TestCallerGoToHandlerClearsErrAfterNestedCalleeFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "CallerClearsNestedFailure", Declarations: []ast.Declaration{
		procedure("DeepLeafRaises", ast.SubProcedure, nil, nil,
			"Err.Raise 723, \"deep.clear.leaf\", \"deep failure before clear\""),
		procedure("MiddleForwardsFailure", ast.SubProcedure, nil, nil,
			"DeepLeafRaises"),
		procedure("CallerClearsAndContinues", ast.SubProcedure, nil, nil,
			"On Error GoTo Failed\nMiddleForwardsFailure\nafterCall = afterCall + 1\nExit Sub\nFailed:\ncapturedNumber = Err.Number\ncapturedSource = Err.Source\ncapturedDescription = Err.Description\nErr.Clear\nResume Next"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"afterCall": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
		"capturedSource": runtime.String(""),
		"capturedDescription": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("CallerClearsAndContinues")); err != nil {
		t.Fatalf("caller should Resume Next after clearing nested callee error: %v", err)
	}
	for name, want := range map[string]int64{
		"afterCall": 1,
		"capturedNumber": 723,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"capturedSource": "deep.clear.leaf",
		"capturedDescription": "deep failure before clear",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	if ctx.errState.number != 0 || ctx.errState.description != "" || ctx.errState.source != "" {
		t.Errorf("Err.Clear/Resume Next left public Err properties populated: %+v", ctx.errState)
	}
	if got := ctx.errState.lastRaisedNumber; got != 723 {
		t.Errorf("last raised error number = %d, want 723 after Err.Clear", got)
	}
	if got := ctx.errState.lastRaisedDescription; got != "deep failure before clear" {
		t.Errorf("last raised description = %q, want original nested error", got)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


// Each recursive activation clears its handled Err state, but the parent
// activation must retain its own handler and handle its later independent
// error after the child returns.
func TestRecursiveProcedureErrClearPreservesParentHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveErrClearHandlerFrames",
		Declarations: []ast.Declaration{
			procedure("RecurseClearAndRaise", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil,
				"On Error GoTo Failed\n"+
					"If depth > 1 Then RecurseClearAndRaise depth - 1\n"+
					"Err.Raise 724 + depth, \"recursive.clear.source\", \"failure at this activation\"\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handledCount = handledCount + 1\n"+
					"lastNumber = Err.Number\n"+
					"Err.Clear\n"+
					"lastPublicNumber = Err.Number\n"+
					"lastError = Error()\n"+
					"Resume Next"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"handledCount": runtime.Long(0),
		"lastNumber": runtime.Long(0),
		"lastPublicNumber": runtime.Long(-1),
		"lastError": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("RecurseClearAndRaise 3")); err != nil {
		t.Fatalf("recursive activations should clear Err and retain parent handlers: %v", err)
	}
	for name, want := range map[string]int64{
		"handledCount": 3,
		"lastNumber": 727,
		"lastPublicNumber": 0,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	value, err := ctx.Resolve("lastError")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Text(); valueErr != nil || got != "failure at this activation" {
		t.Errorf("Error() after Err.Clear = %q, %v; want retained last error", got, valueErr)
	}
	if ctx.errState.number != 0 || ctx.errState.description != "" || ctx.errState.source != "" {
		t.Errorf("recursive Err.Clear left public Err properties populated: %+v", ctx.errState)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}
