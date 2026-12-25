package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/select_case_error_propagation_test.go
func TestSelectCaseEvaluationErrorsDoNotExecuteBodies(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectEvaluationErrors",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("SelectorFailure", ast.SubProcedure, nil, nil,
				"Select Case 1 / 0\nCase Else\nhits = hits + 100\nEnd Select"),
			procedure("CaseTestFailure", ast.SubProcedure, nil, nil,
				"Select Case 2\nCase 1 / 0\nhits = hits + 10\nCase Else\nhits = hits + 100\nEnd Select"),
			procedure("RangeUpperFailure", ast.SubProcedure, nil, nil,
				"Select Case 2\nCase 1 To 1 / 0\nhits = hits + 10\nCase Else\nhits = hits + 100\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"SelectorFailure", "CaseTestFailure", "RangeUpperFailure"} {
		t.Run(name, func(t *testing.T) {
			if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(name + "()")); err == nil {
				t.Fatalf("%s: expected evaluation error", name)
			}
			value, err := ctx.Evaluate(parseExpressionForContext("SelectEvaluationErrors.hits"))
			if err != nil {
				t.Fatalf("read hits after %s: %v", name, err)
			}
			got, err := value.Int64()
			if err != nil || got != 0 {
				t.Fatalf("hits after %s = %d (%v), want 0", name, got, err)
			}
		})
	}
}

// Source: internal/interpreter/select_case_evaluation_order_test.go
func TestSelectCaseEvaluatesSelectorExactlyOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectSelectorOnce",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "selectorCalls", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "caseCalls", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("NextSelector", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"selectorCalls = selectorCalls + 1\nNextSelector = 2"),
			procedure("NextCaseValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"caseCalls = caseCalls + 1\nNextCaseValue = 2"),
			procedure("Run", ast.SubProcedure, nil, nil,
				"Select Case NextSelector()\nCase 1, NextCaseValue()\nhits = hits + 1\nCase Else\nhits = hits + 100\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]int64{
		"selectorCalls": 1,
		"caseCalls":     1,
		"hits":          1,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectSelectorOnce." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
}

func TestSelectCaseStopsEvaluatingTestsAfterMatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectTestShortCircuit",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "caseCalls", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("NextCaseValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"caseCalls = caseCalls + 1\nNextCaseValue = 2"),
			procedure("Run", ast.SubProcedure, nil, nil,
				"Select Case 2\nCase 2, NextCaseValue()\nhits = hits + 1\nCase Else\nhits = hits + 100\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int64{"caseCalls": 0, "hits": 1} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectTestShortCircuit." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
}

// Source: internal/interpreter/select_case_loop_control_test.go
func TestSelectCasePropagatesExitForFromSelectedBody(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectExitFor",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "i", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "result", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"For i = 1 To 3\n"+
					"Select Case i\n"+
					"Case 2\n"+
					"hits = hits + 1\n"+
					"Exit For\n"+
					"Case Else\n"+
					"result = result + 1\n"+
					"End Select\n"+
					"result = result + 10\n"+
					"Next i"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for name, want := range map[string]int64{"hits": 1, "result": 11, "i": 2} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectExitFor." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
}

// Source: internal/interpreter/select_case_nested_control_flow_test.go
func TestSelectCasePropagatesExitDoThroughNestedFor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectExitDo",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "i", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "j", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "innerTail", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "doTail", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "outerTail", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "after", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"For i = 1 To 2\n"+
					"Do While True\n"+
					"For j = 1 To 4\n"+
					"Select Case j\n"+
					"Case 2\n"+
					"hits = hits + 1\n"+
					"Exit Do\n"+
					"Case Else\n"+
					"innerTail = innerTail + 1\n"+
					"End Select\n"+
					"Next j\n"+
					"doTail = doTail + 1\n"+
					"Loop\n"+
					"outerTail = outerTail + 1\n"+
					"Next i\n"+
					"after = 53"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("Run: %v", err)
	}

	for name, want := range map[string]int64{
		"hits":      2,
		"innerTail": 2,
		"doTail":    0,
		"outerTail": 2,
		"after":     53,
		"i":         3,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectExitDo." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
}

func TestSelectCaseAndIfNestedControlFlow(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectIfNesting",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "elseHits", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"If True Then\n"+
					"Select Case 2\n"+
					"Case 2\n"+
					"If True Then\n"+
					"hits = hits + 1\n"+
					"End If\n"+
					"Case Else\n"+
					"elseHits = elseHits + 1\n"+
					"End Select\n"+
					"End If\n"+
					"Select Case 0\n"+
					"Case 1\n"+
					"hits = hits + 100\n"+
					"Case Else\n"+
					"If True Then\n"+
					"hits = hits + 10\n"+
					"End If\n"+
					"End Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for name, want := range map[string]int64{"hits": 11, "elseHits": 0} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectIfNesting." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
}

// Source: internal/interpreter/select_case_relational_boundaries_test.go
// TestSelectCaseRelationalOperatorBoundaries completes the relational Case Is
// boundary matrix. The selector is deliberately placed on both sides of each
// threshold so strict and inclusive operators cannot accidentally collapse
// into one another.
func TestSelectCaseRelationalOperatorBoundaries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectRelationalBoundaries",
		Declarations: []ast.Declaration{
			procedure("GreaterTrue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 11\nCase Is > 10\nGreaterTrue = 1\nCase Else\nGreaterTrue = 2\nEnd Select"),
			procedure("GreaterFalseAtBoundary", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 10\nCase Is > 10\nGreaterFalseAtBoundary = 1\nCase Else\nGreaterFalseAtBoundary = 2\nEnd Select"),
			procedure("LessEqualTrueAtBoundary", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 10\nCase Is <= 10\nLessEqualTrueAtBoundary = 1\nCase Else\nLessEqualTrueAtBoundary = 2\nEnd Select"),
			procedure("NotEqualTrue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 9\nCase Is <> 10\nNotEqualTrue = 1\nCase Else\nNotEqualTrue = 2\nEnd Select"),
			procedure("NotEqualFalse", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 10\nCase Is <> 10\nNotEqualFalse = 1\nCase Else\nNotEqualFalse = 2\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		want int64
	}{
		{"GreaterTrue", 1},
		{"GreaterFalseAtBoundary", 2},
		{"LessEqualTrueAtBoundary", 1},
		{"NotEqualTrue", 1},
		{"NotEqualFalse", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value, err := ctx.Evaluate(parseExpressionForContext("SelectRelationalBoundaries." + tc.name + "()"))
			if err != nil {
				t.Fatalf("evaluate %s: %v", tc.name, err)
			}
			got, err := value.Int64()
			if err != nil || got != tc.want {
				t.Fatalf("%s = %d (%v), want %d", tc.name, got, err, tc.want)
			}
		})
	}
}

// Source: internal/interpreter/select_case_repeated_resume_erl_test.go
func TestRepeatedResumePreservesSelectCaseErlAcrossSelectorRetries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RepeatedResumeSelectCaseErl",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"100 Select Case 10 / divisor\n"+
					"Case 5\n"+
					"  caseHits = caseHits + 1\n"+
					"Case Else\n"+
					"  caseElse = caseElse + 1\n"+
					"End Select\n"+
					"GoTo Finished\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"If handlerCount = 1 Then\n"+
					"  firstErl = Err.Erl\n"+
					"  Resume\n"+
					"End If\n"+
					"secondErl = Err.Erl\n"+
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
		"divisor": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"firstErl": runtime.Long(0),
		"secondErl": runtime.Long(0),
		"caseHits": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("execute repeated Resume with Erl tracking: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 2,
		"firstErl": 100,
		"secondErl": 100,
		"caseHits": 1,
		"caseElse": 0,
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
		t.Fatal("error handler remained active after successful second Resume")
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: callDepth=%d executeDepth=%d callStack=%+v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}

// Source: internal/interpreter/select_case_repeated_resume_nested_scopes_test.go
func TestRepeatedResumeRetrySelectInsideGoSubPreservesNestedWithAndForEach(t *testing.T) {
	// Model a caller that already has On Error Resume Next enabled.
	// The procedure-local handler must restore this caller-owned mode.
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.resumeState.resumeNext = true
	outer := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(100)}}
	inner := &withTestObject{values: map[string]runtime.Variant{"value": runtime.Long(0)}}
	collection := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RepeatedResumeNestedWithForEach",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"For Each item In items\n"+
					"  With outerTarget\n"+
					"    With innerTarget\n"+
					"      GoSub Worker\n"+
					"      .Value = .Value + 1\n"+
					"    End With\n"+
					"    .Value = .Value + 10\n"+
					"  End With\n"+
					"Next item\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"  workerVisits = workerVisits + 1\n"+
					"  Select Case item / divisor\n"+
					"  Case 1\n"+
					"    innerTarget.Value = innerTarget.Value + 10\n"+
					"    caseHits = caseHits + 1\n"+
					"  Case 2\n"+
					"    innerTarget.Value = innerTarget.Value + 20\n"+
					"    caseHits = caseHits + 1\n"+
					"  Case Else\n"+
					"    caseElse = caseElse + 1\n"+
					"  End Select\n"+
					"  workerTail = workerTail + 1\n"+
					"  Return\n"+
					"Failed:\n"+
					"  handlerVisits = handlerVisits + 1\n"+
					"  If handlerVisits = 1 Then\n"+
					"    divisor = 0\n"+
					"  Else\n"+
					"    divisor = 1\n"+
					"  End If\n"+
					"  Resume\n"+
					"Finished:\n"+
					"  completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"outerTarget": runtime.ObjectValue(outer),
		"innerTarget": runtime.ObjectValue(inner),
		"items": runtime.ObjectValue(collection),
		"item": runtime.Long(0),
		"divisor": runtime.Long(0),
		"workerVisits": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"handlerVisits": runtime.Long(0),
		"caseHits": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Run with repeated Resume inside nested execution scopes: %v", err)
	}
	for name, pair := range map[string]struct {
		value *withTestObject
		want int64
	}{
		"outerTarget.Value": {outer, 120},
		"innerTarget.Value": {inner, 32},
	} {
		value, err := pair.value.ReadMember("value")
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != pair.want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, pair.want)
		}
	}
	for name, want := range map[string]int64{
		"workerVisits": 2,
		"workerTail": 2,
		"handlerVisits": 2,
		"caseHits": 2,
		"caseElse": 0,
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
	if collection.calls != 1 {
		t.Errorf("For Each enumerator calls = %d, want 1", collection.calls)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Errorf("With state leaked: values=%d cells=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after repeated Resume")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("continuation state leaked: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestored(t, ctx)
}

// Source: internal/interpreter/select_case_repeated_resume_retry_test.go
func TestSelectCaseResumeRetriesSelectorUntilHandlerRepairsState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	// Model a caller that already has On Error Resume Next enabled. The
	// procedure-local On Error GoTo/Resume sequence must not replace it.
	ctx.resumeState.resumeNext = true
	module := &ast.Module{
		Name: "SelectRepeatedResumeRetry",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"Select Case 10 / divisor\n"+
					"Case 5\n"+
					"caseHits = caseHits + 1\n"+
					"Case Else\n"+
					"caseElse = caseElse + 1\n"+
					"End Select\n"+
					"afterSelect = 1\n"+
					"GoTo Finished\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"If handlerCount = 1 Then\n"+
					"  divisor = 0\n"+
					"Else\n"+
					"  divisor = 2\n"+
					"End If\n"+
					"Resume\n"+
					"Finished:\n"+
					"completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"caseHits": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"afterSelect": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Run after repeated Resume retries: %v", err)
	}
	for name, want := range map[string]int64{
		"divisor": 2,
		"handlerCount": 2,
		"caseHits": 1,
		"caseElse": 0,
		"afterSelect": 1,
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
		t.Fatal("error handler state leaked after repeated Resume")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("recovery state leaked after repeated Resume: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestored(t, ctx)
}

// Source: internal/interpreter/select_case_repeated_resume_unrecoverable_test.go
func TestRepeatedResumeSecondSelectorFailurePreservesErrBeforeHandlerRaises(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	// Model a caller that already has On Error Resume Next enabled. The
	// procedure-local On Error GoTo/Resume sequence must not replace it.
	ctx.resumeState.resumeNext = true
	module := &ast.Module{
		Name: "RepeatedResumeUnrecoverableSelector",
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error GoTo Failed\n"+
					"Select Case 10 / divisor\n"+
					"Case 5\n"+
					"  caseHits = caseHits + 1\n"+
					"Case Else\n"+
					"  caseElse = caseElse + 1\n"+
					"End Select\n"+
					"GoTo Finished\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"If handlerCount = 1 Then\n"+
					"  divisor = 0\n"+
					"  Resume\n"+
					"End If\n"+
					"secondNumber = Err.Number\n"+
					"secondDescription = Err.Description\n"+
					"secondSource = Err.Source\n"+
					"Err.Raise 777, \"second.handler\", \"handler aborted after repeated selector failure\"\n"+
					"Finished:\n"+
					"completed = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"caseHits": runtime.Long(0),
		"caseElse": runtime.Long(0),
		"secondNumber": runtime.Long(0),
		"secondDescription": runtime.String(""),
		"secondSource": runtime.String(""),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	err := ctx.Execute(parseStatementsForContext("Run"))
	if err == nil {
		t.Fatal("expected the second handler's Err.Raise to escape")
	}
	var raised *runtime.RuntimeError
	if !errors.As(err, &raised) {
		t.Fatalf("execution error = %T %v, want RuntimeError", err, err)
	}
	if raised.Number != 777 {
		t.Errorf("escaped error number = %d, want 777", raised.Number)
	}

	for name, want := range map[string]int64{
		"handlerCount": 2,
		"secondNumber": runtime.ErrNumberDivisionByZero,
		"caseHits": 0,
		"caseElse": 0,
		"completed": 0,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"secondDescription": "Division by zero",
		"secondSource": "GoVBA",
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}

	if ctx.errState == nil {
		t.Fatal("Err state was lost after the escaping handler error")
	}
	if ctx.errState.number != 777 ||
		ctx.errState.description != "handler aborted after repeated selector failure" ||
		ctx.errState.source != "second.handler" {
		t.Errorf("final Err state = %+v; want the escaping second.handler error", ctx.errState)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler-active state leaked after the error escaped")
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("recovery state leaked after the error escaped: %+v", ctx.resumeState)
	}
	assertProcedureFrameRestored(t, ctx)
}

// Source: internal/interpreter/select_case_resume_next_test.go
func TestSelectCaseFailureWithResumeNextSkipsWholeStatement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectResumeNext",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "selectorCalls", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "afterSelect", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "capturedError", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("NextSelector", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"selectorCalls = selectorCalls + 1\nNextSelector = 2"),
			procedure("Run", ast.SubProcedure, nil, nil,
				"On Error Resume Next\n"+
					"Select Case NextSelector()\n"+
					"Case 1 / 0\n"+
					"hits = hits + 1\n"+
					"Case Else\n"+
					"hits = hits + 100\n"+
					"End Select\n"+
					"capturedError = Err.Number\n"+
					"afterSelect = 42"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatalf("Run with On Error Resume Next: %v", err)
	}

	for name, want := range map[string]int64{
		"selectorCalls": 1,
		"hits":          0,
		"afterSelect":   42,
		"capturedError": 11,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectResumeNext." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %d (%v), want %d", name, got, err, want)
		}
	}
}

// Source: internal/interpreter/select_case_test.go
func TestSelectCaseUsesDeclaringModuleOptionCompare(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Compare: semantic.CompareBinary})
	booleanType := &ast.TypeReference{Name: "Boolean"}

	textModule := optionCompareModule("TextSelect", "Text",
		procedure("ValueMatch", ast.FunctionProcedure, nil, booleanType,
			"Select Case \"Alpha\"\nCase \"alpha\"\nValueMatch = True\nCase Else\nValueMatch = False\nEnd Select"),
		procedure("IsMatch", ast.FunctionProcedure, nil, booleanType,
			"Select Case \"Alpha\"\nCase Is = \"alpha\"\nIsMatch = True\nCase Else\nIsMatch = False\nEnd Select"),
	)
	binaryModule := optionCompareModule("BinarySelect", "Binary",
		procedure("ValueMatch", ast.FunctionProcedure, nil, booleanType,
			"Select Case \"Alpha\"\nCase \"alpha\"\nValueMatch = True\nCase Else\nValueMatch = False\nEnd Select"),
		procedure("IsMatch", ast.FunctionProcedure, nil, booleanType,
			"Select Case \"Alpha\"\nCase Is = \"alpha\"\nIsMatch = True\nCase Else\nIsMatch = False\nEnd Select"),
	)
	for _, module := range []*ast.Module{textModule, binaryModule} {
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("register %s: %v", module.Name, err)
		}
	}

	for _, tc := range []struct {
		expression string
		want       bool
	}{
		{"TextSelect.ValueMatch()", true},
		{"TextSelect.IsMatch()", true},
		{"BinarySelect.ValueMatch()", false},
		{"BinarySelect.IsMatch()", false},
		{"TextSelect.ValueMatch()", true},
		{"BinarySelect.ValueMatch()", false},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Fatalf("evaluate %s: %v", tc.expression, err)
		}
		got, err := value.Bool()
		if err != nil || got != tc.want {
			t.Errorf("%s = %v (%v), want %v", tc.expression, got, err, tc.want)
		}
	}

	if ctx.Options.Compare != semantic.CompareBinary {
		t.Fatalf("context default Compare = %v, want Binary", ctx.Options.Compare)
	}
}

func TestSelectCaseRangeAndComparisonBoundaries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectBoundaries",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "result", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("RangeLow", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 10\nCase 11 To 20\nRangeLow = 1\nCase Else\nRangeLow = 2\nEnd Select"),
			procedure("RangeLowerInclusive", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 10\nCase 10 To 20\nRangeLowerInclusive = 1\nCase Else\nRangeLowerInclusive = 2\nEnd Select"),
			procedure("RangeUpperInclusive", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 20\nCase 10 To 20\nRangeUpperInclusive = 1\nCase Else\nRangeUpperInclusive = 2\nEnd Select"),
			procedure("IsGreaterEqual", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 10\nCase Is >= 10\nIsGreaterEqual = 1\nCase Else\nIsGreaterEqual = 2\nEnd Select"),
			procedure("IsLess", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 10\nCase Is < 10\nIsLess = 1\nCase Else\nIsLess = 2\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		expression string
		want       int64
	}{
		{"SelectBoundaries.RangeLow()", 2},
		{"SelectBoundaries.RangeLowerInclusive()", 1},
		{"SelectBoundaries.RangeUpperInclusive()", 1},
		{"SelectBoundaries.IsGreaterEqual()", 1},
		{"SelectBoundaries.IsLess()", 2},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Fatalf("evaluate %s: %v", tc.expression, err)
		}
		got, err := value.Int64()
		if err != nil || got != tc.want {
			t.Errorf("%s = %d (%v), want %d", tc.expression, got, err, tc.want)
		}
	}
}

func TestSelectCaseExecutesOnlyFirstMatchingClause(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectFirstMatch",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("Run", ast.SubProcedure, nil, nil,
				"Select Case 2\nCase 1, 2\nhits = hits + 1\nCase Is >= 2\nhits = hits + 10\nCase Else\nhits = hits + 100\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("SelectFirstMatch.hits"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 1 {
		t.Fatalf("hits = %v (%v), want 1 (only first matching Case body)", value, err)
	}
}


func TestSelectCaseEvaluatesSelectorOnceAndStopsEvaluatingLaterClauses(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectEvaluationOrder",
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PublicAccess, Variables: []*ast.VariableDeclarator{
				{Name: "selectorCalls", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "caseCalls", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "hits", Type: &ast.TypeReference{Name: "Long"}},
			}},
			procedure("NextSelector", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"selectorCalls = selectorCalls + 1\nNextSelector = 2"),
			procedure("NextCaseValue", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"caseCalls = caseCalls + 1\nNextCaseValue = 2"),
			procedure("Run", ast.SubProcedure, nil, nil,
				"Select Case NextSelector()\nCase 2\nhits = hits + 1\nCase Is = NextCaseValue()\nhits = hits + 10\nCase Else\nhits = hits + 100\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("Run()")); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int64{
		"selectorCalls": 1,
		"caseCalls":     0,
		"hits":          1,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("SelectEvaluationOrder." + name))
		if err != nil {
			t.Fatalf("evaluate %s: %v", name, err)
		}
		if got, err := value.Int64(); err != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, err, want)
		}
	}
}

func TestSelectCaseReversedRangeDoesNotMatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectReversedRange",
		Declarations: []ast.Declaration{
			procedure("Run", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 5\nCase 10 To 1\nRun = 1\nCase Else\nRun = 2\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("SelectReversedRange.Run()"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := value.Int64(); err != nil || got != 2 {
		t.Fatalf("Run() = %v (%v), want 2 for reversed range", value, err)
	}
}

// Source: internal/interpreter/select_case_variant_comparison_test.go
func TestSelectCaseUsesVariantNumericComparisonRules(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "SelectVariantNumeric",
		Declarations: []ast.Declaration{
			procedure("LongMatchesDouble", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case 4\nCase 4#\nLongMatchesDouble = 1\nCase Else\nLongMatchesDouble = 0\nEnd Select"),
			procedure("BooleanMatchesNumeric", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case True\nCase -1\nBooleanMatchesNumeric = 1\nCase Else\nBooleanMatchesNumeric = 0\nEnd Select"),
			procedure("EmptyMatchesZero", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"},
				"Select Case Empty\nCase 0\nEmptyMatchesZero = 1\nCase Else\nEmptyMatchesZero = 0\nEnd Select"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int64{
		"LongMatchesDouble":   1,
		"BooleanMatchesNumeric": 1,
		"EmptyMatchesZero":    1,
	} {
		t.Run(name, func(t *testing.T) {
			value, err := ctx.Evaluate(parseExpressionForContext("SelectVariantNumeric." + name + "()"))
			if err != nil {
				t.Fatalf("evaluate %s: %v", name, err)
			}
			got, err := value.Int64()
			if err != nil || got != want {
				t.Fatalf("%s = %d (%v), want %d", name, got, err, want)
			}
		})
	}
}