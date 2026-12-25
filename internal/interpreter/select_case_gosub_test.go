package interpreter

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/select_case_gosub_case_range_error_test.go
func TestResumeNextSkipsSelectWhenCaseRangeBoundFailsInsideGoSub(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ResumeNextSelectRangeInGoSub",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"workerBefore = workerBefore + 1\n"+
					"Select Case 2\n"+
					"Case 1 To 1 / 0\n"+
					"caseBody = caseBody + 1\n"+
					"Case Else\n"+
					"caseElse = caseElse + 1\n"+
					"End Select\n"+
					"workerAfter = workerAfter + 1\n"+
					"Return\n"+
					"Finished:\n"+
					"completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"workerBefore": runtime.Long(0),
		"workerAfter": runtime.Long(0),
		"caseBody": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Resume Next should skip Select after range-bound failure: %v", err)
	}
	for name, want := range map[string]int64{
		"workerBefore": 1,
		"workerAfter": 1,
		"caseBody": 0,
		"caseElse": 0,
		"afterGoSub": 1,
		"completed": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume Next handler state leaked after failed range bound")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("continuation state leaked after failed range bound: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// Source: internal/interpreter/select_case_gosub_case_test_error_test.go
func TestResumeNextSkipsSelectWhenCaseTestFailsInsideGoSub(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ResumeNextSelectCaseTestInGoSub",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"workerBefore = workerBefore + 1\n"+
					"Select Case 2\n"+
					"Case 1 / 0\n"+
					"caseBody = caseBody + 1\n"+
					"Case Else\n"+
					"caseElse = caseElse + 1\n"+
					"End Select\n"+
					"workerAfter = workerAfter + 1\n"+
					"Return\n"+
					"Finished:\n"+
					"completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"workerBefore": runtime.Long(0),
		"workerAfter": runtime.Long(0),
		"caseBody": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Resume Next should skip the failed Select Case statement: %v", err)
	}
	for name, want := range map[string]int64{
		"workerBefore": 1,
		"workerAfter": 1,
		"caseBody": 0,
		"caseElse": 0,
		"afterGoSub": 1,
		"completed": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume Next handler state leaked after failed Case test")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("continuation state leaked after failed Case test: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// Source: internal/interpreter/select_case_gosub_recovery_test.go
func TestNestedGoSubReturnsInOrderInsideSelectCase(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectNestedGoSub",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "trace", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "caseElse", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "afterSelect", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"Select Case 7\n"+
					"Case 7\n"+
					"GoSub OuterWorker\n"+
					"trace = trace * 10 + 6\n"+
					"Case Else\n"+
					"caseElse = caseElse + 1\n"+
					"End Select\n"+
					"GoTo Done\n"+
					"OuterWorker:\n"+
					"trace = trace * 10 + 1\n"+
					"GoSub InnerWorker\n"+
					"trace = trace * 10 + 4\n"+
					"Return\n"+
					"InnerWorker:\n"+
					"trace = trace * 10 + 2\n"+
					"Return\n"+
					"Done:\n"+
					"afterSelect = 41"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for name, want := range map[string]int64{
		"trace":  1246,
		"caseElse": 0,
		"afterSelect": 41,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectNestedGoSub." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("continuation state leaked after nested GoSub in Select Case: %+v", ctx.resumeState)
	}
}

func TestResumeNextInsideGoSubCalledFromSelectCasePreservesCaseContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectGoSubResumeNext",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "workerBefore", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "workerAfter", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "afterGoSub", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "afterSelect", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "caseElse", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "capturedError", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"Select Case 2\n"+
					"Case 2\n"+
					"GoSub Worker\n"+
					"afterGoSub = 17\n"+
					"Case Else\n"+
					"caseElse = 1\n"+
					"End Select\n"+
					"capturedError = Err.Number\n"+
					"afterSelect = 29\n"+
					"GoTo Done\n"+
					"Worker:\n"+
					"workerBefore = workerBefore + 1\n"+
					"missingInsideWorker = 1\n"+
					"workerAfter = workerAfter + 1\n"+
					"Return\n"+
					"Done:"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("Run with Resume Next: %v", err)
	}
	for name, want := range map[string]int64{
		"workerBefore": 1,
		"workerAfter":  1,
		"afterGoSub":   17,
		"afterSelect":  29,
		"caseElse":     0,
		"capturedError": 5,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectGoSubResumeNext." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
	errorValue, err := ctx.Evaluate(parseExpressionForContext("SelectGoSubResumeNext.capturedError"))
	if err != nil {
		t.Fatalf("evaluate capturedError: %v", err)
	}
	if number, numberErr := errorValue.Int64(); numberErr != nil || number == 0 {
		t.Fatalf("captured Err.Number = %v, %v; want a non-zero VBA error", errorValue, numberErr)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume Next handler state leaked after GoSub recovery")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("recovery state leaked after GoSub in Select Case: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// Source: internal/interpreter/select_case_gosub_resume_label_test.go
func TestSelectCaseGoSubErrorHandlerResumeLabelRestoresCaseContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	// The procedure must restore this pre-existing caller-owned error mode.
	ctx.resumeState.resumeNext = true
	module := &ast.Module{
		Name: "SelectGoSubResumeLabel",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"Select Case 3\n"+
					"Case 3\n"+
					"GoSub Worker\n"+
					"caseTail = caseTail + 1\n"+
					"Case Else\n"+
					"caseElse = caseElse + 1\n"+
					"End Select\n"+
					"afterSelect = 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"workerBefore = workerBefore + 1\n"+
					"Err.Raise 793, \"select.gosub.resume\", \"failure in selected Case GoSub\"\n"+
					"workerAfter = workerAfter + 1\n"+
					"Return\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"Resume Recovery\n"+
					"Recovery:\n"+
					"recoveryCount = recoveryCount + 1\n"+
					"Return\n"+
					"Finished:\n"+
					"completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"workerBefore": runtime.Long(0),
		"workerAfter": runtime.Long(0),
		"caseTail": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"afterSelect": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"recoveryCount": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Run with named Resume from GoSub error handler: %v", err)
	}
	for name, want := range map[string]int64{
		"workerBefore": 1,
		"workerAfter": 0,
		"caseTail": 1,
		"caseElse": 0,
		"afterSelect": 1,
		"handlerCount": 1,
		"recoveryCount": 1,
		"completed": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for member, want := range map[string]string{
		"Number": "0",
		"Description": "",
		"Source": "",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + member))
		if err != nil {
			t.Fatalf("read Err.%s: %v", member, err)
		}
		if member == "Number" {
			if got, valueErr := value.Int64(); valueErr != nil || got != 0 {
				t.Errorf("Err.Number = %v, %v; want 0 after named Resume", value, valueErr)
			}
			continue
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("Err.%s = %q, %v; want %q", member, got, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after named Resume")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("continuation state leaked after named Resume: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestored(t, ctx)
}

// Source: internal/interpreter/select_case_gosub_resume_retry_test.go
func TestSelectCaseGoSubErrorHandlerResumeRetriesFaultingStatement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	// This test also asserts caller error-mode restoration after the procedure
	// returns, so establish a non-default caller-owned mode before invocation.
	ctx.resumeState.resumeNext = true
	module := &ast.Module{
		Name: "SelectGoSubResumeRetry",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"Select Case 5\n"+
					"Case 5\n"+
					"GoSub Worker\n"+
					"caseTail = caseTail + 1\n"+
					"Case Else\n"+
					"caseElse = caseElse + 1\n"+
					"End Select\n"+
					"afterSelect = 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"workerBefore = workerBefore + 1\n"+
					"workerValue = 10 / divisor\n"+
					"workerAfter = workerAfter + 1\n"+
					"Return\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"divisor = 2\n"+
					"Resume\n"+
					"Finished:\n"+
					"completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"workerBefore": runtime.Long(0),
		"workerAfter": runtime.Long(0),
		"workerValue": runtime.Long(0),
		"divisor": runtime.Long(0),
		"caseTail": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"afterSelect": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Run with Resume retry from GoSub error handler: %v", err)
	}
	// The VBA / operator promotes its result to Double. DeclareVariable
	// seeds a Variant cell; it does not declare a Long-typed VBA variable, so
	// verify the numeric result without incorrectly requiring an integral
	// Variant subtype.
	workerValue, err := ctx.Resolve("workerValue")
	if err != nil {
		t.Fatalf("resolve workerValue: %v", err)
	}
	if got, valueErr := workerValue.Float64(); valueErr != nil || got != 5 {
		t.Errorf("workerValue = %v, %v; want numeric value 5", workerValue, valueErr)
	}
	for name, want := range map[string]int64{
		"workerBefore": 1,
		"workerAfter": 1,
		"divisor": 2,
		"caseTail": 1,
		"caseElse": 0,
		"afterSelect": 1,
		"handlerCount": 1,
		"completed": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after Resume retry")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("continuation state leaked after Resume retry: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestored(t, ctx)
}

// Source: internal/interpreter/select_case_gosub_selector_error_test.go
func TestResumeNextSkipsSelectWhenSelectorFailsInsideGoSub(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ResumeNextSelectSelectorInGoSub",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"workerBefore = workerBefore + 1\n"+
					"Select Case 1 / 0\n"+
					"Case 1\n"+
					"caseBody = caseBody + 1\n"+
					"Case Else\n"+
					"caseElse = caseElse + 1\n"+
					"End Select\n"+
					"workerAfter = workerAfter + 1\n"+
					"Return\n"+
					"Finished:\n"+
					"completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"workerBefore": runtime.Long(0),
		"workerAfter": runtime.Long(0),
		"caseBody": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Resume Next should skip Select after selector failure: %v", err)
	}
	for name, want := range map[string]int64{
		"workerBefore": 1,
		"workerAfter": 1,
		"caseBody": 0,
		"caseElse": 0,
		"afterGoSub": 1,
		"completed": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume Next handler state leaked after selector failure")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("continuation state leaked after selector failure: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// Source: internal/interpreter/select_case_gosub_selector_handler_test.go
func TestGoToHandlerResumeNextRestoresGoSubAfterSelectorFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	// Seed the caller-owned error mode so this test verifies restoration
	// across the procedure activation rather than expecting a zero value.
	ctx.resumeState.resumeNext = true
	module := &ast.Module{
		Name: "GoToHandlerSelectSelectorInGoSub",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"workerBefore = workerBefore + 1\n"+
					"Select Case 1 / 0\n"+
					"Case 1\n"+
					"caseBody = caseBody + 1\n"+
					"Case Else\n"+
					"caseElse = caseElse + 1\n"+
					"End Select\n"+
					"workerAfter = workerAfter + 1\n"+
					"Return\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"Resume Next\n"+
					"Finished:\n"+
					"completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"workerBefore": runtime.Long(0),
		"workerAfter": runtime.Long(0),
		"caseBody": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Resume Next from handler should recover selector failure: %v", err)
	}
	for name, want := range map[string]int64{
		"workerBefore": 1,
		"workerAfter": 1,
		"caseBody": 0,
		"caseElse": 0,
		"afterGoSub": 1,
		"handlerCount": 1,
		"completed": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler state leaked after Resume Next")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("continuation state leaked after Resume Next: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestored(t, ctx)
}

// Source: internal/interpreter/select_case_gosub_test.go
func TestGoSubReturnInsideSelectCaseResumesSelectedBody(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectGoSub",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "elseHits", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "after", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"Select Case 2\n"+
					"Case 2\n"+
					"GoSub Worker\n"+
					"hits = hits + 10\n"+
					"Case Else\n"+
					"elseHits = elseHits + 1\n"+
					"End Select\n"+
					"GoTo Done\n"+
					"Worker:\n"+
					"hits = hits + 1\n"+
					"Return\n"+
					"Done:\n"+
					"after = 42"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for name, want := range map[string]int64{"hits": 11, "elseHits": 0, "after": 42} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectGoSub." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
}

// Source: internal/interpreter/select_case_gosub_with_foreach_recovery_test.go
func TestResumeNextSelectFailureInsideGoSubPreservesWithAndForEach(t *testing.T) {
	target := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	collection := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ResumeNextSelectWithForEachGoSub",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"For Each item In items\n"+
					"  With target\n"+
					"    GoSub Worker\n"+
					"    afterReturn = afterReturn + 1\n"+
					"  End With\n"+
					"Next item\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"  workerVisits = workerVisits + 1\n"+
					"  Select Case item / divisor\n"+
					"  Case 1\n"+
					"    target.Value = target.Value + 10\n"+
					"    caseHits = caseHits + 1\n"+
					"  Case 2\n"+
					"    target.Value = target.Value + 20\n"+
					"    caseHits = caseHits + 1\n"+
					"  Case Else\n"+
					"    caseElse = caseElse + 1\n"+
					"  End Select\n"+
					"  workerTail = workerTail + 1\n"+
					"  Return\n"+
					"Failed:\n"+
					"  handlerVisits = handlerVisits + 1\n"+
					"  divisor = 1\n"+
					"  Resume Next\n"+
					"Finished:\n"+
					"  completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(target),
		"items": runtime.ObjectValue(collection),
		"item": runtime.Long(0),
		"divisor": runtime.Long(0),
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"handlerVisits": runtime.Long(0),
		"afterReturn": runtime.Long(0),
		"caseHits": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Resume Next after Select Case failure inside GoSub/With/For Each: %v", err)
	}
	value, err := target.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 20 {
		t.Errorf("target.Value = %v, %v; want 20 (first Select skipped, second iteration Case 2)", value, valueErr)
	}
	for name, want := range map[string]int64{
		"workerVisits": 2,
		"workerTail": 2,
		"handlerVisits": 1,
		"afterReturn": 2,
		"caseHits": 1,
		"caseElse": 0,
		"completed": 1,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.calls != 1 {
		t.Errorf("For Each enumerator calls = %d, want 1", collection.calls)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Errorf("With state leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("continuation state leaked: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}

// Source: internal/interpreter/select_case_gosub_with_foreach_retry_test.go
func TestResumeRetrySelectFailureInsideGoSubPreservesWithAndForEach(t *testing.T) {
	target := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	collection := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "ResumeRetrySelectWithForEachGoSub",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"For Each item In items\n"+
					"  With target\n"+
					"    GoSub Worker\n"+
					"    afterReturn = afterReturn + 1\n"+
					"  End With\n"+
					"Next item\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"  workerVisits = workerVisits + 1\n"+
					"  Select Case item / divisor\n"+
					"  Case 1\n"+
					"    target.Value = target.Value + 10\n"+
					"    caseHits = caseHits + 1\n"+
					"  Case 2\n"+
					"    target.Value = target.Value + 20\n"+
					"    caseHits = caseHits + 1\n"+
					"  Case Else\n"+
					"    caseElse = caseElse + 1\n"+
					"  End Select\n"+
					"  workerTail = workerTail + 1\n"+
					"  Return\n"+
					"Failed:\n"+
					"  handlerVisits = handlerVisits + 1\n"+
					"  divisor = 1\n"+
					"  Resume\n"+
					"Finished:\n"+
					"  completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"target": runtime.ObjectValue(target),
		"items": runtime.ObjectValue(collection),
		"item": runtime.Long(0),
		"divisor": runtime.Long(0),
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"handlerVisits": runtime.Long(0),
		"afterReturn": runtime.Long(0),
		"caseHits": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Resume retry after Select Case failure inside GoSub/With/For Each: %v", err)
	}
	value, err := target.ReadMember("value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 30 {
		t.Errorf("target.Value = %v, %v; want 30 (retried Case 1, then Case 2)", value, valueErr)
	}
	for name, want := range map[string]int64{
		"workerVisits": 2,
		"workerTail": 2,
		"handlerVisits": 1,
		"afterReturn": 2,
		"caseHits": 2,
		"caseElse": 0,
		"completed": 1,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if collection.calls != 1 {
		t.Errorf("For Each enumerator calls = %d, want 1", collection.calls)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Errorf("With state leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("continuation state leaked: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}