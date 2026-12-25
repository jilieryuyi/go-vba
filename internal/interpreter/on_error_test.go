package interpreter

import (
	"errors"
	"math/big"
	"strings"
	"testing"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestOnErrorResumeNextSkipsFailingStatement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	statements := parseStatementsForContext("On Error Resume Next\nmissing = 1\nresult = 42")
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	got, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	value, _ := got.Int64()
	if value != 42 {
		t.Fatalf("result = %d, want 42", value)
	}
}

func TestOnErrorResumeNextIsScopedToExecutionContextAndCanBeDisabled(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	statements := parseStatementsForContext("On Error Resume Next\nmissing = 1\nOn Error GoTo 0\notherMissing = 2")
	if err := ctx.Execute(statements); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("error after On Error GoTo 0 = %v, want unknown identifier", err)
	}
	if ctx.resumeState.resumeNext {
		t.Fatal("Resume Next mode should be disabled")
	}
}

func TestOnErrorResumeNextDoesNotSwallowControlFlowSignals(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	statements := []ast.Statement{
		&ast.OnErrorStatement{Mode: ast.OnErrorResumeNext},
		&ast.ExitStatement{Target: ast.ExitFor},
	}
	err := ctx.Execute(statements)
	var signal *controlFlowSignal
	if !errors.As(err, &signal) || signal.target != ast.ExitFor {
		t.Fatalf("control flow error = %v, want Exit For signal", err)
	}
}

func TestResumeStatementWithoutActiveErrorRaisesVBAError20(t *testing.T) {
	for _, source := range []string{"Resume", "Resume Next", "Resume Recovery"} {
		t.Run(source, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			statements := parseStatementsForContext(source)
			err := ctx.Execute(statements)
			var mapped *runtime.RuntimeError
			if !errors.As(err, &mapped) {
				t.Fatalf("error = %T (%v), want VBA RuntimeError", err, err)
			}
			if mapped.Number != 20 || mapped.Description != "Resume without error" {
				t.Fatalf("error = %+v, want VBA error 20", mapped)
			}
		})
	}
}

func TestOnErrorResumeNextCanHandleResumeWithoutActiveError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("capturedNumber", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	statements := parseStatementsForContext("On Error Resume Next\nResume Next\ncapturedNumber = Err.Number")
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("On Error Resume Next should handle runtime error 20: %v", err)
	}
	value, err := ctx.Variables.Get("capturedNumber")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 20 {
		t.Fatalf("Err.Number = %v, want 20", value)
	}
}

func TestGoToJumpsToCaseInsensitiveLabel(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	statements := parseStatementsForContext("GoTo Finish\nresult = 1\nfinish:\nresult = 42")
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	got, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	value, _ := got.Int64()
	if value != 42 {
		t.Fatalf("result = %d, want 42", value)
	}
}

func TestOnErrorGoToLabelAndResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	statements := parseStatementsForContext("On Error GoTo Handler\nmissing = 1\nGoTo Done\nhandler:\nResume Next\ndone:\nresult = 42")
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	got, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	value, _ := got.Int64()
	if value != 42 {
		t.Fatalf("result = %d, want 42", value)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler should be inactive after Resume Next")
	}
}

func TestOnErrorHandlerDoesNotReenterWhenHandlerFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	statements := parseStatementsForContext("On Error GoTo Handler\nmissing = 1\nGoTo Done\nHandler:\notherMissing = 2\nDone:")
	if err := ctx.Execute(statements); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("handler error = %v, want unknown identifier", err)
	}
}

func TestOuterErrorHandlerReceivesNestedBlockFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	statements := parseStatementsForContext("On Error GoTo Handler\nIf True Then\nmissing = 1\nEnd If\nGoTo Done\nHandler:\nResume Next\nDone:\nresult = 42")
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	got, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	value, _ := got.Int64()
	if value != 42 {
		t.Fatalf("result = %d, want 42", value)
	}
}

func TestResumeInsideNestedHandlerBlockReturnsToProcedureExecutionLoop(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"missingBeforeHandler = 1\n" +
			"result = 42\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"If True Then\nResume Next\nEnd If\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume inside a nested handler block should resume the procedure: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 42 {
		t.Fatalf("result = %v, %v; want 42", value, valueErr)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("procedure handler should be inactive after Resume Next")
	}
}


func TestResumeContinuationDoesNotMutateCallerASTBackingArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{"innerAfter": true, "middleAfter": true, "outerAfter": true} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	parsed := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"If True Then\n" +
			"If True Then\n" +
			"missingInsideNestedIf = 1\n" +
			"innerAfter = 11\n" +
			"End If\n" +
			"middleAfter = 22\n" +
			"End If\n" +
			"outerAfter = 33\n" +
			"GoTo Done\n" +
			"Handler:\nResume Next\n" +
			"Done:",
	)
	original := append([]ast.Statement(nil), parsed...)
	sentinel := &ast.LabelStatement{Name: "__caller_backing_array_sentinel"}
	backing := make([]ast.Statement, len(parsed), len(parsed)+4)
	copy(backing, parsed)
	backing = append(backing, sentinel, nil, nil, nil)

	if err := ctx.Execute(backing[:len(parsed)]); err != nil {
		t.Fatalf("Execute with nested Resume Next: %v", err)
	}
	for i := range original {
		if backing[i] != original[i] {
			t.Errorf("caller AST slot %d was overwritten by Resume continuation insertion", i)
		}
	}
	if backing[len(parsed)] != sentinel {
		t.Fatal("caller AST backing-array sentinel was overwritten")
	}
	for name, want := range map[string]int64{"innerAfter": 11, "middleAfter": 22, "outerAfter": 33} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, _ := value.Int64(); got != want {
			t.Errorf("%s = %d, want %d after Resume Next", name, got, want)
		}
	}
}

func TestOnErrorResumeNextContinuesInsideNestedBlocks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name := range map[string]bool{"innerAfter": true, "middleAfter": true, "outerAfter": true} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"If True Then\n" +
			"If True Then\n" +
			"missingInsideNestedIf = 1\n" +
			"innerAfter = 11\n" +
			"End If\n" +
			"middleAfter = 22\n" +
			"End If\n" +
			"outerAfter = 33\n" +
			"GoTo Done\n" +
			"Handler:\nResume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should continue through the nested block tail: %v", err)
	}
	for name, want := range map[string]int64{"innerAfter": 11, "middleAfter": 22, "outerAfter": 33} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if name == "quotient" {
			// Division of two Variant operands produces a Double in VBA,
			// even when the mathematical result is integral.
			if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
				t.Errorf("%s = %v, %v; want %g", name, value, valueErr, float64(want))
			}
			continue
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler should be inactive after nested Resume Next")
	}
}

func TestOnErrorResumeNextReentersHandlerForFailureInSavedContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"handlerCount": runtime.Long(0),
		"innerAfter": runtime.Long(0),
		"outerAfter": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"If True Then\n" +
			"missingFirst = 1\n" +
			"missingSecond = 2\n" +
			"innerAfter = 11\n" +
			"End If\n" +
			"outerAfter = 22\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCount = handlerCount + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("each failure in the resumed continuation should re-enter the handler: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 2,
		"innerAfter": 11,
		"outerAfter": 22,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler should be inactive after the final Resume Next")
	}
}

func TestOnErrorResumeLabelTransfersToNamedLabel(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	statements := parseStatementsForContext("On Error GoTo Handler\nmissing = 1\nGoTo Done\nHandler:\nResume Retry\nRetry:\nresult = 42\nDone:")
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	got, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	value, _ := got.Int64()
	if value != 42 {
		t.Fatalf("result = %d, want 42", value)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler should be inactive after Resume label")
	}
}

func TestOnErrorResumeRetriesFailingStatement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor":  runtime.Long(0),
		"result":   runtime.Long(0),
		"quotient": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	statements := parseStatementsForContext("On Error GoTo Handler\nquotient = 10 / divisor\nGoTo Done\nHandler:\ndivisor = 2\nResume\nDone:\nresult = quotient")
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	got, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	value, err := got.Float64()
	if err != nil {
		t.Fatalf("result kind/value: %v", err)
	}
	if value != 5 {
		t.Fatalf("result = %v, want 5", value)
	}
}

func TestCallerHandlerReceivesUnhandledNestedProcedureError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Name: "NestedErrors", Declarations: []ast.Declaration{
		procedure("FailingChild", ast.SubProcedure, nil, nil, "missing = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	statements := parseStatementsForContext("On Error GoTo Handler\nFailingChild\nresult = 10\nGoTo Done\nHandler:\nResume Next\nDone:\nresult = 42")
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("caller should handle child error: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("result = %v, want 42", value)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("caller handler should be inactive after Resume Next")
	}
}

func TestCalleeResumeNextDoesNotLeakIntoCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "LocalErrorMode", Declarations: []ast.Declaration{
		procedure("HandledChild", ast.SubProcedure, nil, nil, "On Error Resume Next\nmissingInChild = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	err := ctx.Execute(parseStatementsForContext("HandledChild\nmissingInCaller = 2"))
	if !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("caller error = %v, want ErrUnknownIdentifier; child Resume Next must not leak", err)
	}
	if ctx.resumeState.resumeNext {
		t.Fatal("callee Resume Next state leaked into caller")
	}
}

func TestCallerResumeNextHandlesUnhandledNestedProcedureError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Name: "ResumeNextChild", Declarations: []ast.Declaration{
		procedure("FailingChild", ast.SubProcedure, nil, nil, "missingInChild = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	statements := parseStatementsForContext("On Error Resume Next\nFailingChild\nresult = 42")
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("caller Resume Next should handle child error: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("result = %v, want 42", value)
	}
	if !ctx.resumeState.resumeNext {
		t.Fatal("caller Resume Next state should remain active after child returns")
	}
}

func TestErrorRaisedInsideCalleeHandlerPropagatesToCallerHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Name: "NestedHandlerFailure", Declarations: []ast.Declaration{
		procedure("ChildWithFailingHandler", ast.SubProcedure, nil, nil, "On Error GoTo ChildHandler\nmissingInChild = 1\nGoTo ChildDone\nChildHandler:\nmissingInChildHandler = 2\nChildDone:"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	statements := parseStatementsForContext("On Error GoTo CallerHandler\nChildWithFailingHandler\nGoTo Done\nCallerHandler:\nResume Next\nDone:\nresult = 42")
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("caller handler should receive error raised inside child handler: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("result = %v, want 42", value)
	}
}

func TestRuntimeErrorCapturesNestedProcedureCallStackAndSource(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "TraceModule", Declarations: []ast.Declaration{
		procedure("TopLevel", ast.SubProcedure, nil, nil, "MiddleLevel()"),
		procedure("MiddleLevel", ast.SubProcedure, nil, nil, "FailingLeaf()"),
		procedure("FailingLeaf", ast.SubProcedure, nil, nil, "missingTraceTarget = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	err := ctx.Execute(parseStatementsForContext("TopLevel()"))
	if err == nil {
		t.Fatal("expected nested procedure error")
	}
	var vbaErr *runtime.RuntimeError
	if !errors.As(err, &vbaErr) {
		t.Fatalf("error type = %T, want *runtime.RuntimeError: %v", err, err)
	}
	if vbaErr.Number != 5 {
		t.Fatalf("error number = %d, want generic VBA error 5", vbaErr.Number)
	}
	if vbaErr.Source != "FailingLeaf" {
		t.Fatalf("Err.Source = %q, want FailingLeaf", vbaErr.Source)
	}
	if !vbaErr.Location.IsValid() || vbaErr.Location.Start.Line != 1 {
		t.Fatalf("source location = %+v, want valid line 1 span", vbaErr.Location)
	}
	want := []string{"TopLevel", "MiddleLevel", "FailingLeaf"}
	if len(vbaErr.CallStack) != len(want) {
		t.Fatalf("call stack length = %d, want %d: %+v", len(vbaErr.CallStack), len(want), vbaErr.CallStack)
	}
	for i, name := range want {
		if vbaErr.CallStack[i].Procedure != name {
			t.Fatalf("call stack[%d] = %q, want %q", i, vbaErr.CallStack[i].Procedure, name)
		}
	}
	for i := 0; i < len(vbaErr.CallStack)-1; i++ {
		if !vbaErr.CallStack[i].CallSite.IsValid() {
			t.Fatalf("call stack[%d] missing call-site span: %+v", i, vbaErr.CallStack[i])
		}
	}
	if len(ctx.callStack) != 0 {
		t.Fatalf("call stack leaked after unwinding: %+v", ctx.callStack)
	}
}

func TestRuntimeErrorPreservesExplicitErrRaiseSourceAndNumberWithCallStack(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "RaisedErrors", Declarations: []ast.Declaration{
		procedure("RaiseFromChild", ast.SubProcedure, nil, nil, "Err.Raise 777, \"Custom.Source\", \"raised\""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	err := ctx.Execute(parseStatementsForContext("RaiseFromChild()"))
	var vbaErr *runtime.RuntimeError
	if !errors.As(err, &vbaErr) {
		t.Fatalf("error = %v, want RuntimeError", err)
	}
	if vbaErr.Number != 777 || vbaErr.Source != "Custom.Source" || vbaErr.Description != "raised" {
		t.Fatalf("explicit Err.Raise metadata changed: %+v", vbaErr)
	}
	if len(vbaErr.CallStack) != 1 || vbaErr.CallStack[0].Procedure != "RaiseFromChild" {
		t.Fatalf("call stack = %+v, want RaiseFromChild", vbaErr.CallStack)
	}
}

func TestUnknownProcedureMapsToErrNumber35DuringExecution(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("captured", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	statements := parseStatementsForContext("On Error Resume Next\nMissingProcedure()\ncaptured = Err.Number")
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	value, err := ctx.Variables.Get("captured")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 35 {
		t.Fatalf("Err.Number = %d, want 35", got)
	}
	if ctx.errState.number != 35 {
		t.Fatalf("errState.number = %d, want 35", ctx.errState.number)
	}
}

func TestUnknownProcedureReturnsMappedRuntimeError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	err := ctx.Execute(parseStatementsForContext("MissingProcedure()"))
	var mapped *runtime.RuntimeError
	if !errors.As(err, &mapped) {
		t.Fatalf("error = %T (%v), want RuntimeError", err, err)
	}
	if mapped.Number != 35 {
		t.Fatalf("runtime error number = %d, want 35", mapped.Number)
	}
	if mapped.Description != "Sub or Function not defined" {
		t.Fatalf("description = %q", mapped.Description)
	}
	if mapped.Source != "GoVBA" {
		t.Fatalf("source = %q, want GoVBA", mapped.Source)
	}
	if !errors.Is(mapped.Cause, ErrUnknownProcedure) {
		t.Fatalf("cause %v does not retain ErrUnknownProcedure", mapped.Cause)
	}
}

func TestProcedureDepthMapsToErrNumber28DuringExecution(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("captured", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Name: "DepthMapping", Declarations: []ast.Declaration{
		procedure("DepthTarget", ast.SubProcedure, nil, nil, ""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	ctx.callDepth = maxProcedureCallDepth
	statements := parseStatementsForContext("On Error Resume Next\nDepthTarget()\ncaptured = Err.Number")
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	value, err := ctx.Variables.Get("captured")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 28 {
		t.Fatalf("Err.Number = %d, want 28", got)
	}
}

func TestOnErrorResumeNextRecordsPropertyLetNotDefinedAs451(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "ReadOnlyForResumeNext",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("Value = 10"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	instance, err := ctx.Evaluate(parseExpressionForContext("New ReadOnlyForResumeNext"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("item", instance); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next\nitem.Value = 20")); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 451 {
		t.Fatalf("Err.Number = %d, want 451", number)
	}
}


func TestErrStateClearsAfterResumeNextInsideHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"captured": runtime.Long(0),
		"afterNumber": runtime.Long(-1),
		"afterDescription": runtime.String("not cleared"),
		"afterSource": runtime.String("not cleared"),
		"afterHelpFile": runtime.String("not cleared"),
		"afterHelpContext": runtime.Long(-1),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Err.Raise 777, \"Lifecycle.Test\", \"first failure\", \"lifecycle-help.chm\", 7770\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"captured = Err.Number\n" +
			"Resume Next\n" +
			"Done:\n" +
			"afterNumber = Err.Number\n" +
			"afterDescription = Err.Description\n" +
			"afterSource = Err.Source\n" +
			"afterHelpFile = Err.HelpFile\n" +
			"afterHelpContext = Err.HelpContext",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for name, want := range map[string]int64{
		"captured": 777,
		"afterNumber": 0,
		"afterHelpContext": 0,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Int64()
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s = %d, want %d", name, got, want)
		}
	}
	for name, want := range map[string]string{
		"afterDescription": "",
		"afterSource": "",
		"afterHelpFile": "",
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		got, err := value.Text()
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if ctx.errState.number != 0 || ctx.errState.description != "" ||
		ctx.errState.source != "" || ctx.errState.helpFile != "" ||
		ctx.errState.helpContext != 0 {
		t.Fatalf("Err public properties were not cleared by Resume Next: %+v", ctx.errState)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("Error()"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Text(); got != "first failure" {
		t.Fatalf("Error() = %q after Resume Next, want most recently raised description", got)
	}
}

func TestOnErrorGoToZeroInsideHandlerDisablesFurtherHandling(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	program := parseStatementsForContext("On Error GoTo Handler\nmissingBefore = 1\nGoTo Done\nHandler:\nOn Error GoTo 0\nmissingInsideHandler = 2\nDone:")
	err := ctx.Execute(program)
	if !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("error after On Error GoTo 0 in handler = %v, want ErrUnknownIdentifier", err)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler must be inactive after On Error GoTo 0")
	}
	if ctx.resumeState.errorLabel != "" || ctx.resumeState.resumeNext {
		t.Fatalf("error mode was not disabled: label=%q resumeNext=%v", ctx.resumeState.errorLabel, ctx.resumeState.resumeNext)
	}
}


func TestErrStateClearsOnOnErrorStatement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next\nErr.Raise 777, \"Before.OnError\", \"old error\"")); err != nil {
		t.Fatal(err)
	}
	if ctx.errState.number != 777 {
		t.Fatalf("Err.Number before new On Error statement = %d, want 777", ctx.errState.number)
	}
	if err := ctx.Execute(parseStatementsForContext("On Error GoTo 0")); err != nil {
		t.Fatal(err)
	}
	if ctx.errState.number != 0 || ctx.errState.description != "" || ctx.errState.source != "" {
		t.Fatalf("On Error GoTo 0 did not clear Err properties: %+v", ctx.errState)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("Error()"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Text(); got != "old error" {
		t.Fatalf("Error() after On Error GoTo 0 = %q, want last raised description", got)
	}
}


func TestErrStateClearsWhenProcedureExitsFromErrorHandler(t *testing.T) {
	for _, test := range []struct {
		name string
		kind ast.ProcedureKind
		body string
	}{
		{name: "Exit Sub", kind: ast.SubProcedure, body: "On Error GoTo Handler\nErr.Raise 778, \"Exit.Sub\", \"sub error\"\nExit Sub\nHandler:\nExit Sub"},
		{name: "Exit Function", kind: ast.FunctionProcedure, body: "On Error GoTo Handler\nErr.Raise 779, \"Exit.Function\", \"function error\"\nExit Function\nHandler:\nExit Function"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("captured", runtime.Long(int32(-1))); err != nil {
				t.Fatal(err)
			}
			var returnType *ast.TypeReference
			if test.kind == ast.FunctionProcedure {
				returnType = &ast.TypeReference{Name: "Long"}
			}
			module := &ast.Module{Name: "ExitHandler", Declarations: []ast.Declaration{
				procedure("ExitFromHandler", test.kind, nil, returnType, test.body),
			}}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext("ExitFromHandler()\ncaptured = Err.Number")); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			value, err := ctx.Variables.Get("captured")
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := value.Int64(); got != 0 {
				t.Fatalf("Err.Number after %s = %d, want 0", test.name, got)
			}
			if ctx.errState.description != "" || ctx.errState.source != "" {
				t.Fatalf("Err metadata after %s was not cleared: %+v", test.name, ctx.errState)
			}
		})
	}
}


func TestCallerHandlerReceivesErrorAfterNestedCalleeHandlesItsOwnError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Name: "NestedHandlerIsolation", Declarations: []ast.Declaration{
		procedure("HandledGrandchild", ast.SubProcedure, nil, nil,
			"On Error GoTo ChildHandler\nmissingInChild = 1\nGoTo ChildDone\nChildHandler:\nResume Next\nChildDone:"),
		procedure("MiddleCaller", ast.SubProcedure, nil, nil,
			"HandledGrandchild()\nmissingAfterChild = 2"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	statements := parseStatementsForContext(
		"On Error GoTo CallerHandler\nMiddleCaller()\nGoTo Done\nCallerHandler:\nResume Next\nDone:\nresult = 42",
	)
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("caller handler should remain armed across nested handled error: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("result = %v, want 42", value)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("caller handler should be inactive after its Resume Next")
	}

	if ctx.errState.number != 0 || ctx.errState.description != "" {
		t.Fatalf("Err properties after caller Resume Next = (%d, %q), want cleared", ctx.errState.number, ctx.errState.description)
	}
}

func TestCallerResumeNextHandlesErrorFromTwoLevelsDown(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Name: "DeepResumeNext", Declarations: []ast.Declaration{
		procedure("LeafFailure", ast.SubProcedure, nil, nil, "missingAtLeaf = 1"),
		procedure("MiddlePassThrough", ast.SubProcedure, nil, nil, "LeafFailure()"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next\nMiddlePassThrough()\nresult = 42")); err != nil {
		t.Fatalf("caller Resume Next should handle a two-level-deep failure: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("result = %v, want 42", value)
	}
	if !ctx.resumeState.resumeNext {
		t.Fatal("caller Resume Next mode should be restored after nested calls")
	}
	if ctx.errState.number == 0 || ctx.errState.description == "" {
		t.Fatalf("Err should retain the unhandled leaf error, got number=%d description=%q", ctx.errState.number, ctx.errState.description)
	}
}


func TestCallerResumeRetriesNestedProcedureCallStatement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Name: "ResumeAcrossCall", Declarations: []ast.Declaration{
		procedure("FailOnce", ast.SubProcedure, nil, nil,
			"Static attempts As Long\nattempts = attempts + 1\nIf attempts = 1 Then\nmissingOnFirstAttempt = 1\nEnd If"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo RetryCall\nFailOnce\nGoTo Done\nRetryCall:\nResume\nDone:\nresult = 42",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the original procedure-call statement: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("result = %v, want 42", value)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("caller handler should be inactive after retry succeeds")
	}
	if ctx.errState.number != 0 || ctx.errState.description != "" {
		t.Fatalf("Err properties after successful retry = (%d, %q), want cleared", ctx.errState.number, ctx.errState.description)
	}
}


func TestFileIOErrorsPopulateVBAErrStateUnderResumeNext(t *testing.T) {
	ctx, _ := newFileIOContext()
	for name, value := range map[string]runtime.Variant{
		"lineText":            runtime.String(""),
		"capturedNumber":      runtime.Long(0),
		"capturedDescription": runtime.String(""),
		"duplicateNumber":    runtime.Long(0),
		"badHandleNumber":    runtime.Long(0),
		"dummy":              runtime.Long(0),
	} {
		if err := ctx.Variables.Declare(name, value, false); err != nil {
			t.Fatal(err)
		}
	}
	source := "Open \"input.txt\" For Input As #1\n" +
		"Line Input #1, lineText\nLine Input #1, lineText\nLine Input #1, lineText\n" +
		"On Error Resume Next\nLine Input #1, lineText\n" +
		"capturedNumber = Err.Number\ncapturedDescription = Err.Description\n" +
		"Open \"other.txt\" For Output As #1\nduplicateNumber = Err.Number\n" +
		"dummy = EOF(99)\nbadHandleNumber = Err.Number\n"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for name, want := range map[string]int64{
		"capturedNumber":   62,
		"duplicateNumber": 55,
		"badHandleNumber": 52,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := value.Int64()
		if got != want {
			t.Errorf("%s = %d, want %d", name, got, want)
		}
	}
	description, err := ctx.Variables.Get("capturedDescription")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := description.Text(); got != "Input past end of file" {
		t.Fatalf("Err.Description = %q, want Input past end of file", got)
	}
}





func TestOnErrorResumeLabelClearsErrAndResolvesCaseInsensitively(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"capturedNumber": runtime.Long(0),
		"numberAfterResume": runtime.Long(int32(-1)),
		"descriptionAfterResume": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Err.Raise 781, \"Resume.Label.Test\", \"resume label lifecycle\"\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"capturedNumber = Err.Number\n" +
			"Resume retryPoint\n" +
			"RETRYPOINT:\n" +
			"numberAfterResume = Err.Number\n" +
			"descriptionAfterResume = Error()\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute Resume label flow: %v", err)
	}
	for name, want := range map[string]int64{
		"capturedNumber": 781,
		"numberAfterResume": 0,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	description, err := ctx.Variables.Get("descriptionAfterResume")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := description.Text(); valueErr != nil || got != "resume label lifecycle" {
		t.Fatalf("Error() after Resume label = %q, %v; want preserved last raised description", got, valueErr)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler must be inactive after Resume label")
	}
}


func TestCallerResumeNextPreservesNestedErrRaiseMetadata(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"capturedNumber": runtime.Long(0),
		"capturedSource": runtime.String(""),
		"capturedDescription": runtime.String(""),
		"lastRaisedDescription": runtime.String(""),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Name: "NestedErrMetadata", Declarations: []ast.Declaration{
		procedure("RaiseInChild", ast.SubProcedure, nil, nil,
			"Err.Raise 782, \"Nested.Child.Source\", \"nested procedure failure\""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"RaiseInChild()\n" +
			"capturedNumber = Err.Number\n" +
			"capturedSource = Err.Source\n" +
			"capturedDescription = Err.Description\n" +
			"lastRaisedDescription = Error()\n" +
			"continued = 42",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle nested Err.Raise: %v", err)
	}
	for name, want := range map[string]int64{
		"capturedNumber": 782,
		"continued": 42,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"capturedSource": "Nested.Child.Source",
		"capturedDescription": "nested procedure failure",
		"lastRaisedDescription": "nested procedure failure",
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	if !ctx.resumeState.resumeNext {
		t.Fatal("caller Resume Next mode should remain active after handling nested procedure failure")
	}
	if len(ctx.callStack) != 0 {
		t.Fatalf("nested call stack leaked after Resume Next: %+v", ctx.callStack)
	}
}


func TestExplicitErrRaiseInsideCalleeHandlerPreservesMetadataForCallerHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"capturedNumber": runtime.Long(0),
		"capturedSource": runtime.String(""),
		"capturedDescription": runtime.String(""),
		"lastRaisedDescription": runtime.String(""),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Name: "ExplicitNestedHandlerRaise", Declarations: []ast.Declaration{
		procedure("ChildWithExplicitHandlerRaise", ast.SubProcedure, nil, nil,
			"On Error GoTo ChildHandler\nmissingInChild = 1\nGoTo ChildDone\n"+
				"ChildHandler:\nErr.Raise 783, \"Child.Handler.Source\", \"explicit error from child handler\"\n"+
				"ChildDone:"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo CallerHandler\n"+
			"ChildWithExplicitHandlerRaise()\n"+
			"continued = 1\nGoTo Done\n"+
			"CallerHandler:\n"+
			"capturedNumber = Err.Number\n"+
			"capturedSource = Err.Source\n"+
			"capturedDescription = Err.Description\n"+
			"lastRaisedDescription = Error()\n"+
			"Resume Next\n"+
			"Done:\ncontinued = 42",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller handler should receive explicit Err.Raise from child handler: %v", err)
	}
	for name, want := range map[string]int64{"capturedNumber": 783, "continued": 42} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"capturedSource": "Child.Handler.Source",
		"capturedDescription": "explicit error from child handler",
		"lastRaisedDescription": "explicit error from child handler",
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("caller handler should be inactive after Resume Next")
	}
	if len(ctx.callStack) != 0 {
		t.Fatalf("call stack leaked after nested handler failure: %+v", ctx.callStack)
	}
}


func TestCalleeOnErrorGoToZeroDisablesOnlyCalleeHandlerAndPropagatesNextError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"capturedNumber": runtime.Long(0),
		"capturedSource": runtime.String(""),
		"capturedDescription": runtime.String(""),
		"result": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Name: "CalleeGoToZero", Declarations: []ast.Declaration{
		procedure("DisableLocalHandler", ast.SubProcedure, nil, nil,
			"On Error GoTo ChildHandler\n"+
				"missingBeforeDisable = 1\n"+
				"GoTo ChildDone\n"+
				"ChildHandler:\n"+
				"On Error GoTo 0\n"+
				"Err.Raise 784, \"After.GoToZero\", \"error after disabling local handler\"\n"+
				"ChildDone:"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo CallerHandler\n"+
			"DisableLocalHandler()\n"+
			"result = 1\nGoTo Done\n"+
			"CallerHandler:\n"+
			"capturedNumber = Err.Number\n"+
			"capturedSource = Err.Source\n"+
			"capturedDescription = Err.Description\n"+
			"Resume Next\n"+
			"Done:\nresult = 42",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller handler should receive error after callee disables its handler: %v", err)
	}
	for name, want := range map[string]int64{"capturedNumber": 784, "result": 42} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"capturedSource": "After.GoToZero",
		"capturedDescription": "error after disabling local handler",
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	// Resume Next clears the active error condition but keeps the On Error
	// GoTo policy for the rest of the procedure activation.
	if ctx.resumeState.handlerActive || ctx.resumeState.errorLabel != "CallerHandler" {
		t.Fatalf("handler state leaked after caller Resume Next: active=%v label=%q", ctx.resumeState.handlerActive, ctx.resumeState.errorLabel)
	}
	if len(ctx.callStack) != 0 {
		t.Fatalf("call stack leaked: %+v", ctx.callStack)
	}
}



func TestOnErrorGoToMinusOneClearsErrAndRetainsConfiguredHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"capturedNumber": runtime.Long(-1),
		"capturedDescription": runtime.String("not cleared"),
		"capturedSource": runtime.String("not cleared"),
		"capturedHelpFile": runtime.String("not cleared"),
		"capturedHelpContext": runtime.Long(-1),
		"capturedLastRaisedDescription": runtime.String(""),
		"handlerCount": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	statements := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Err.Raise 777, \"GoToMinusOne.Test\", \"initial failure\", \"protocol-help.chm\", 7770\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCount = handlerCount + 1\n" +
			"If handlerCount = 1 Then GoTo ResetAndRaise\n" +
			"Resume Next\n" +
			"ResetAndRaise:\n" +
			"On Error GoTo -1\n" +
			"capturedNumber = Err.Number\n" +
			"capturedDescription = Err.Description\n" +
			"capturedSource = Err.Source\n" +
			"capturedHelpFile = Err.HelpFile\n" +
			"capturedHelpContext = Err.HelpContext\n" +
			"capturedLastRaisedDescription = Error()\n" +
			"secondMissing = 2\n" +
			"Done:",
	)
	// GoTo -1 clears every public Err property but retains both the configured
	// handler and Error()'s historical description of the most recent Raise.
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("Execute On Error GoTo -1: %v", err)
	}
	for name, want := range map[string]int64{
		"capturedNumber": 0,
		"capturedHelpContext": 0,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"capturedDescription": "",
		"capturedSource": "",
		"capturedHelpFile": "",
		"capturedLastRaisedDescription": "initial failure",
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	handlerCount, err := ctx.Resolve("handlerCount")
	if err != nil {
		t.Fatal(err)
	}
	if got, countErr := handlerCount.Int64(); countErr != nil || got != 2 {
		t.Fatalf("handlerCount = %v, %v; want 2 because GoTo -1 retains the configured handler", handlerCount, countErr)
	}
	if ctx.resumeState.errorLabel != "Handler" || ctx.resumeState.handlerActive || ctx.resumeState.resumeNext {
		t.Fatalf("error policy after GoTo -1 = label %q, active=%t resumeNext=%t; want retained label with no active handler",
			ctx.resumeState.errorLabel, ctx.resumeState.handlerActive, ctx.resumeState.resumeNext)
	}
}

func TestOnErrorGoToMinusOneClearsLastDllErrorWithoutDisablingHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.errState = &errState{
		number: 4605,
		description: "native call failed",
		source: "Native.Api",
		helpFile: "native-help.chm",
		helpContext: 88,
		lastDllError: 1234,
		erl: 42,
		lastRaisedNumber: 4605,
		lastRaisedDescription: "native call failed",
	}
	ctx.resumeState.errorLabel = "Handler"
	ctx.resumeState.handlerActive = true

	if err := ctx.Execute(parseStatementsForContext("On Error GoTo -1")); err != nil {
		t.Fatalf("execute On Error GoTo -1: %v", err)
	}
	if got := ctx.errState.lastDllError; got != 0 {
		t.Fatalf("Err.LastDllError after On Error GoTo -1 = %d, want 0", got)
	}
	if ctx.errState.number != 0 || ctx.errState.description != "" ||
		ctx.errState.source != "" || ctx.errState.helpFile != "" ||
		ctx.errState.helpContext != 0 || ctx.errState.erl != 0 {
		t.Fatalf("public Err state was not fully reset: %+v", ctx.errState)
	}
	if ctx.errState.lastRaisedNumber != 4605 ||
		ctx.errState.lastRaisedDescription != "native call failed" {
		t.Fatalf("Error() history changed after On Error GoTo -1: %+v", ctx.errState)
	}
	if ctx.resumeState.errorLabel != "Handler" ||
		ctx.resumeState.handlerActive || ctx.resumeState.resumeNext {
		t.Fatalf("On Error GoTo -1 changed handler policy unexpectedly: %+v", ctx.resumeState)
	}
}

func TestOnErrorResumeRetriesNestedFaultWithoutRepeatingEarlierSideEffects(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"counter": runtime.Long(0),
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
		"afterInner": runtime.Long(0),
		"result": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"If True Then\n" +
			"counter = counter + 1\n" +
			"quotient = 10 / divisor\n" +
			"afterInner = counter + 100\n" +
			"End If\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Done:\n" +
			"result = counter",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the nested failing statement: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 1,
		"quotient": 5,
		"afterInner": 101,
		"result": 1,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestOnErrorResumeRetriesForBodyAndContinuesRemainingIterations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"quotient": runtime.Long(0),
		"total": runtime.Long(0),
		"result": runtime.Long(0),
		"i":      runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For i = 1 To 3\n" +
			"counter = counter + 1\n" +
			"quotient = 10 / divisor\n" +
			"total = total + i\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Done:\n" +
			"result = counter",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should continue the active For loop: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 3,
		"quotient": 5,
		"total": 6,
		"result": 3,
		"i": 4,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}

func TestOnErrorResumeNextSkipsFaultAndContinuesActiveForIteration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"total": runtime.Long(0),
		"result": runtime.Long(0),
		"i":      runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For i = 1 To 3\n" +
			"counter = counter + 1\n" +
			"total = total + 10 / divisor\n" +
			"total = total + i\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 2\n" +
			"Resume Next\n" +
			"Done:\n" +
			"result = counter",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should continue the active For loop: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 3,
		// The first iteration faults on "total = total + 10 / divisor".
		// Resume Next skips that statement, so iteration 1 contributes only
		// the trailing "total = total + i" (1). With divisor = 2 the remaining
		// iterations add 5 + 2 and 5 + 3, giving 1 + 7 + 8 = 16.
		"total": 16,
		"result": 3,
		"i": 4,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestOnErrorResumeContinuesDoLoopFromCurrentIteration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
			"divisor": runtime.Long(0), "count": runtime.Long(0), "total": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do While count < 3\n" +
			"count = count + 1\n" +
			"total = total + 10 / divisor\n" +
			"Loop\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should continue Do loop: %v", err)
	}
	for name, want := range map[string]int64{"count": 3, "total": 15} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}

func TestOnErrorResumeNextContinuesWhileWendLoop(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0), "count": runtime.Long(0), "total": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"While count < 3\n" +
			"count = count + 1\n" +
			"total = total + 10 / divisor\n" +
			"total = total + count\n" +
			"Wend\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 2\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should continue While/Wend loop: %v", err)
	}
	// Iteration 1 skips "total = total + 10 / divisor" via Resume Next and
	// contributes only its trailing "+ count" (1); iterations 2 and 3 add
	// 5 + 2 and 5 + 3, giving 1 + 7 + 8 = 16.
	for name, want := range map[string]int64{"count": 3, "total": 16} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestOnErrorResumeComposesNestedForLoopContinuations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"total": runtime.Long(0),
		"quotient": runtime.Long(0),
		"i": runtime.Long(0),
		"j": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For i = 1 To 2\n" +
			"For j = 1 To 2\n" +
			"counter = counter + 1\n" +
			"quotient = 10 / divisor\n" +
			"total = total + i * j\n" +
			"Next j\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should unwind and continue nested For loops: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 4, "total": 9, "quotient": 5, "i": 3, "j": 3,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestOnErrorResumeReentersHandlerForFaultDuringLoopContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"divisorA": runtime.Long(0),
		"divisorB": runtime.Long(0),
		"counter": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
		"total": runtime.Long(0),
		"i": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For i = 1 To 2\n" +
			"counter = counter + 1\n" +
			"total = total + 10 / divisorA\n" +
			"total = total + 10 / divisorB\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"If handlerCalls = 1 Then\n" +
			"divisorA = 2\n" +
			"Else\n" +
			"divisorB = 2\n" +
			"End If\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("second Resume should recover the second loop-body fault: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 2, "handlerCalls": 2, "total": 20, "i": 3,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler remained active after repeated Resume")
	}
}


func TestOnErrorResumeNextReentersHandlerForFaultDuringLoopContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"divisorA": runtime.Long(0),
		"divisorB": runtime.Long(0),
		"counter": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
		"total": runtime.Long(0),
		"i": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For i = 1 To 2\n" +
			"counter = counter + 1\n" +
			"total = total + 10 / divisorA\n" +
			"total = total + 10 / divisorB\n" +
			"total = total + i\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"If handlerCalls = 1 Then\n" +
			"divisorA = 2\n" +
			"Else\n" +
			"divisorB = 2\n" +
			"End If\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("second Resume Next should continue the loop: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 2, "handlerCalls": 2, "total": 13, "i": 3,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler remained active after repeated Resume Next")
	}
}

func TestOnErrorResumeComposesForAndWhileContinuations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"total": runtime.Long(0),
		"i": runtime.Long(0),
		"j": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For i = 1 To 2\n" +
			"While j < 2\n" +
			"j = j + 1\n" +
			"counter = counter + 1\n" +
			"total = total + 10 / divisor\n" +
			"total = total + i + j\n" +
			"Wend\n" +
			"j = 0\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should compose For and While continuations: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 4, "total": 32, "i": 3, "j": 0,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestOnErrorResumeComposesNestedForEachEnumerators(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	outer := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	inner := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.ObjectValue(outer),
		"innerItems": runtime.ObjectValue(inner),
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"total": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"outerItem", "innerItem"} {
		if err := ctx.DeclareVariable(name, runtime.Empty()); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each outerItem In outerItems\n" +
			"For Each innerItem In innerItems\n" +
			"counter = counter + 1\n" +
			"total = total + outerItem * innerItem / divisor\n" +
			"Next innerItem\n" +
			"Next outerItem\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should preserve both active For Each enumerators: %v", err)
	}
	for name, want := range map[string]int64{"counter": 4, "total": 9} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	// counter = 4 proves the body ran twice per outer element, so the outer
	// enumerator must be created once but the inner For Each is re-entered on
	// every outer iteration and therefore re-creates its enumerator. Only the
	// suspended-continuation machinery is expected to avoid recreating it.
	if outer.calls != 1 || inner.calls != 2 {
		t.Fatalf("enumerator factories called outer=%d inner=%d; want outer=1 inner=2", outer.calls, inner.calls)
	}
}


func TestOnErrorResumeComposesDoAndWhileContinuations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"total": runtime.Long(0),
		"i": runtime.Long(0),
		"j": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do While i < 2\n" +
			"i = i + 1\n" +
			"While j < 2\n" +
			"j = j + 1\n" +
			"counter = counter + 1\n" +
			"total = total + i * j / divisor\n" +
			"Wend\n" +
			"j = 0\n" +
			"Loop\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should compose Do and While continuations: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 4, "total": 9, "i": 2, "j": 0,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestOnErrorResumeLabelDiscardsActiveLoopContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"finished": runtime.Long(0),
		"total": runtime.Long(0),
		"i": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For i = 1 To 3\n" +
			"counter = counter + 1\n" +
			"total = 10 / divisor\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"Resume Done\n" +
			"Done:\n" +
			"finished = finished + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume label should jump out of the active loop: %v", err)
	}
	for name, want := range map[string]int64{"counter": 1, "finished": 1, "i": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("Resume label left a stale loop continuation")
	}
}


func TestOnErrorResumeRetriesWhilePreConditionBeforeExecutingBody(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"afterLoop": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"While 10 / divisor > 1\n" +
			"counter = counter + 1\n" +
			"divisor = 20\n" +
			"Wend\n" +
			"afterLoop = 1\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the failed While condition: %v", err)
	}
	for name, want := range map[string]int64{"counter": 1, "afterLoop": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}

func TestOnErrorResumeNextSkipsWhileAfterPreConditionFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
		"afterLoop": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"While 10 / divisor > 1\n" +
			"counter = counter + 1\n" +
			"Wend\n" +
			"afterLoop = 1\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should skip the failed While statement: %v", err)
	}
	for name, want := range map[string]int64{"counter": 0, "handlerCalls": 1, "afterLoop": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestOnErrorResumeRearmsWhileConditionAfterRepeatedFault(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"While 10 / divisor > 1\n" +
			"counter = counter + 1\n" +
			"divisor = 20\n" +
			"Wend\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"If handlerCalls = 2 Then\n" +
			"divisor = 2\n" +
			"Else\n" +
			"divisor = 0\n" +
			"End If\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("repeated condition fault should re-enter the handler: %v", err)
	}
	for name, want := range map[string]int64{"counter": 1, "handlerCalls": 2} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestOnErrorResumeRearmsDoPreConditionAfterRepeatedFault(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0), "counter": runtime.Long(0), "handlerCalls": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do While 10 / divisor > 1\n" +
			"counter = counter + 1\n" +
			"divisor = 20\n" +
			"Loop\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"If handlerCalls = 2 Then\n" +
			"divisor = 2\n" +
			"Else\n" +
			"divisor = 0\n" +
			"End If\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("repeated Do precondition fault should be recoverable: %v", err)
	}
	for name, want := range map[string]int64{"counter": 1, "handlerCalls": 2} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}

func TestOnErrorResumeRearmsDoPostConditionAfterRepeatedFault(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0), "counter": runtime.Long(0), "handlerCalls": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do\n" +
			"counter = counter + 1\n" +
			"If counter > 1 Then\n" +
			"divisor = 20\n" +
			"End If\n" +
			"Loop While 10 / divisor > 1\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"If handlerCalls = 2 Then\n" +
			"divisor = 2\n" +
			"Else\n" +
			"divisor = 0\n" +
			"End If\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("repeated Do postcondition fault should be recoverable: %v", err)
	}
	for name, want := range map[string]int64{"counter": 2, "handlerCalls": 2} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestOnErrorResumeComposesDoPostConditionInsideFor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
		"i": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For i = 1 To 2\n" +
			"Do\n" +
			"counter = counter + 1\n" +
			"If counter > 1 Then\n" +
			"divisor = 20\n" +
			"End If\n" +
			"Loop While 10 / divisor > 1\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should restore the inner Do postcondition before the outer For: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 3,
		"handlerCalls": 1,
		"i": 3,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("successful nested Do recovery left a stale loop continuation")
	}
}


func TestOnErrorResumeRetriesDoPreConditionInsideForEach(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	items := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(items),
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"Do While 10 / divisor > 1\n" +
			"counter = counter + 1\n" +
			"divisor = 20\n" +
			"Loop\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the inner Do precondition and preserve For Each: %v", err)
	}
	for name, want := range map[string]int64{"counter": 1, "handlerCalls": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if items.calls != 1 {
		t.Fatalf("For Each enumerator factory called %d times; want 1", items.calls)
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("successful nested Do recovery left a stale loop continuation")
	}
}

func TestOnErrorResumeNextSkipsDoPreConditionInsideForEach(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	items := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(items),
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"Do While 10 / divisor > 1\n" +
			"counter = counter + 1\n" +
			"Loop\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should skip only the failed inner Do and continue For Each: %v", err)
	}
	for name, want := range map[string]int64{"counter": 0, "handlerCalls": 2} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if items.calls != 1 {
		t.Fatalf("For Each enumerator factory called %d times; want 1", items.calls)
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("Resume Next left a stale loop continuation")
	}
}


func TestOnErrorResumeNextSkipsDoPostConditionInsideForEach(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	items := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(items),
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"Do\n" +
			"counter = counter + 1\n" +
			"Loop While 10 / divisor > 1\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should skip the failed Do postcondition and continue For Each: %v", err)
	}
	for name, want := range map[string]int64{"counter": 2, "handlerCalls": 2} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if items.calls != 1 {
		t.Fatalf("For Each enumerator factory called %d times; want 1", items.calls)
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("Resume Next left a stale loop continuation")
	}
}


func TestOnErrorResumeRearmsDoPreConditionInsideForEachAfterRepeatedFault(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	items := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(items),
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
		"visited": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"visited = visited + item\n" +
			"Do While 10 / divisor > 1\n" +
			"counter = counter + 1\n" +
			"divisor = 20\n" +
			"Loop\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"If handlerCalls = 2 Then\n" +
			"divisor = 2\n" +
			"Else\n" +
			"divisor = 0\n" +
			"End If\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("repeated inner Do precondition faults should recover without restarting For Each: %v", err)
	}
	for name, want := range map[string]int64{"counter": 1, "handlerCalls": 2, "visited": 3} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if items.calls != 1 {
		t.Fatalf("For Each enumerator factory called %d times; want 1", items.calls)
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("repeated nested Do recovery left a stale loop continuation")
	}
}


func TestOnErrorResumeNextAfterRepeatedDoPreConditionFaultInsideForEach(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	items := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(items),
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
		"visited": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"visited = visited + item\n" +
			"Do While 10 / divisor > 1\n" +
			"counter = counter + 1\n" +
			"Loop\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"If handlerCalls = 1 Then\n" +
			"Resume\n" +
			"Else\n" +
			"Resume Next\n" +
			"End If\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should skip the repeatedly failing Do precondition and finish For Each: %v", err)
	}
	// Element 1 faults on the Do precondition, Resume retries it and faults
	// again, and the second entry takes Resume Next (2 handler calls).
	// Element 2 still evaluates the precondition with divisor = 0 and takes
	// Resume Next as well (1 more handler call), so the handler runs 3 times.
	for name, want := range map[string]int64{"counter": 0, "handlerCalls": 3, "visited": 3} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if items.calls != 1 {
		t.Fatalf("For Each enumerator factory called %d times; want 1", items.calls)
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("Resume Next after repeated Do fault left a stale loop continuation")
	}
}


func TestPushLoopContinuationComposesInnerBeforeOuter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var order []string
	ctx.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error {
		order = append(order, "inner")
		return nil
	})
	ctx.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error {
		order = append(order, "outer")
		return nil
	})
	if ctx.resumeState.loopContinuation == nil {
		t.Fatal("pushLoopContinuation did not register a continuation")
	}
	if err := ctx.resumeState.loopContinuation(false, nil); err != nil {
		t.Fatalf("running composed continuation: %v", err)
	}
	if len(order) != 2 || order[0] != "inner" || order[1] != "outer" {
		t.Fatalf("continuation order = %v; want [inner outer]", order)
	}
}


func TestPushLoopContinuationPreservesOuterAfterInnerRearmsOnFault(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var order []string
	innerCalls := 0
	outerCalls := 0
	var inner func(bool, *goSubFrameCursor) error
	inner = func(skipFault bool, cursor *goSubFrameCursor) error {
		innerCalls++
		order = append(order, "inner")
		if innerCalls == 1 {
			ctx.pushLoopContinuation(inner)
			return errors.New("inner continuation retry fault")
		}
		return nil
	}
	ctx.pushLoopContinuation(inner)
	ctx.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error {
		outerCalls++
		order = append(order, "outer")
		return nil
	})
	first := ctx.resumeState.loopContinuation
	ctx.resumeState.loopContinuation = nil
	if err := first(false, nil); err == nil || err.Error() != "inner continuation retry fault" {
		t.Fatalf("first continuation execution error = %v; want inner retry fault", err)
	}
	if outerCalls != 0 {
		t.Fatalf("outer continuation ran %d times before inner retry completed", outerCalls)
	}
	if ctx.resumeState.loopContinuation == nil {
		t.Fatal("inner retry fault lost the re-armed continuation chain")
	}
	second := ctx.resumeState.loopContinuation
	ctx.resumeState.loopContinuation = nil
	if err := second(false, nil); err != nil {
		t.Fatalf("second continuation execution: %v", err)
	}
	if innerCalls != 2 || outerCalls != 1 {
		t.Fatalf("inner calls = %d, outer calls = %d; want 2 and 1", innerCalls, outerCalls)
	}
	if len(order) != 3 || order[0] != "inner" || order[1] != "inner" || order[2] != "outer" {
		t.Fatalf("continuation order = %v; want [inner inner outer]", order)
	}
}

func TestPushLoopContinuationPreservesMiddleAndOuterAfterInnerRearms(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var order []string
	innerCalls, middleCalls, outerCalls := 0, 0, 0
	var inner func(bool, *goSubFrameCursor) error
	inner = func(skipFault bool, cursor *goSubFrameCursor) error {
		innerCalls++
		order = append(order, "inner")
		if innerCalls == 1 {
			ctx.pushLoopContinuation(inner)
			return errors.New("inner retry fault")
		}
		return nil
	}
	ctx.pushLoopContinuation(inner)
	ctx.pushLoopContinuation(func(bool, *goSubFrameCursor) error {
		middleCalls++
		order = append(order, "middle")
		return nil
	})
	ctx.pushLoopContinuation(func(bool, *goSubFrameCursor) error {
		outerCalls++
		order = append(order, "outer")
		return nil
	})

	first := ctx.resumeState.loopContinuation
	ctx.resumeState.loopContinuation = nil
	if err := first(false, nil); err == nil || err.Error() != "inner retry fault" {
		t.Fatalf("first execution error = %v; want inner retry fault", err)
	}
	if middleCalls != 0 || outerCalls != 0 {
		t.Fatalf("middle/outer ran before inner retry: middle=%d outer=%d", middleCalls, outerCalls)
	}
	second := ctx.resumeState.loopContinuation
	if second == nil {
		t.Fatal("re-armed continuation chain is nil")
	}
	ctx.resumeState.loopContinuation = nil
	if err := second(false, nil); err != nil {
		t.Fatalf("second execution: %v", err)
	}
	if innerCalls != 2 || middleCalls != 1 || outerCalls != 1 {
		t.Fatalf("calls inner=%d middle=%d outer=%d; want 2, 1, 1", innerCalls, middleCalls, outerCalls)
	}
	want := []string{"inner", "inner", "middle", "outer"}
	if len(order) != len(want) {
		t.Fatalf("order = %v; want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order = %v; want %v", order, want)
		}
	}
}



func TestPushLoopContinuationPropagatesResumeNextAfterRearm(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var skipValues []bool
	innerCalls := 0
	var inner func(bool, *goSubFrameCursor) error
	inner = func(skipFault bool, cursor *goSubFrameCursor) error {
		innerCalls++
		skipValues = append(skipValues, skipFault)
		if innerCalls == 1 {
			ctx.pushLoopContinuation(inner)
			return errors.New("inner retry fault")
		}
		return nil
	}
	ctx.pushLoopContinuation(inner)
	ctx.pushLoopContinuation(func(skipFault bool, cursor *goSubFrameCursor) error {
		skipValues = append(skipValues, skipFault)
		return nil
	})
	first := ctx.resumeState.loopContinuation
	ctx.resumeState.loopContinuation = nil
	if err := first(false, nil); err == nil {
		t.Fatal("first execution should fault")
	}
	second := ctx.resumeState.loopContinuation
	if second == nil {
		t.Fatal("re-armed continuation chain is nil")
	}
	ctx.resumeState.loopContinuation = nil
	if err := second(true, nil); err != nil {
		t.Fatalf("Resume Next continuation: %v", err)
	}
	want := []bool{false, true, true}
	if len(skipValues) != len(want) {
		t.Fatalf("skipFault values = %v; want %v", skipValues, want)
	}
	for i := range want {
		if skipValues[i] != want[i] {
			t.Fatalf("skipFault values = %v; want %v", skipValues, want)
		}
	}
}


func TestOnErrorHandlerCanBeReenabledAfterGoToZero(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"firstHandlerCount": runtime.Long(0),
		"secondHandlerCount": runtime.Long(0),
		"secondErrorNumber": runtime.Long(0),
		"continuedAfterSecond": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Name: "ReenabledErrorHandler", Declarations: []ast.Declaration{
		procedure("ReenableHandler", ast.SubProcedure, nil, nil,
			"On Error GoTo FirstFailed\nErr.Raise 713, \"first.source\", \"first failure\"\nExit Sub\n"+
				"FirstFailed:\nfirstHandlerCount = firstHandlerCount + 1\n"+
				"On Error GoTo 0\nOn Error GoTo SecondFailed\n"+
				"Err.Raise 714, \"second.source\", \"second failure\"\n"+
				"continuedAfterSecond = 1\nExit Sub\nSecondFailed:\nsecondHandlerCount = secondHandlerCount + 1\n"+
				"secondErrorNumber = Err.Number\nResume Next"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ReenableHandler")); err != nil {
		t.Fatalf("re-enabled handler should receive the second error: %v", err)
	}
	for name, want := range map[string]int64{
		"firstHandlerCount": 1,
		"secondHandlerCount": 1,
		"secondErrorNumber": 714,
		"continuedAfterSecond": 1,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.errorLabel != "" || ctx.resumeState.resumeNext {
		t.Errorf("procedure error state leaked after return: handlerActive=%t errorLabel=%q resumeNext=%t",
			ctx.resumeState.handlerActive, ctx.resumeState.errorLabel, ctx.resumeState.resumeNext)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Errorf("procedure frame leaked: callDepth=%d executeDepth=%d callStack=%#v", ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}


func TestOnErrorHandlerCanBeReenabledAfterGoToMinusOne(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"firstHandlerCount": runtime.Long(0),
		"secondHandlerCount": runtime.Long(0),
		"secondErrorNumber": runtime.Long(0),
		"continuedAfterSecond": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Name: "ReenabledErrorHandler", Declarations: []ast.Declaration{
		procedure("ReenableHandler", ast.SubProcedure, nil, nil,
			"On Error GoTo FirstFailed\nErr.Raise 713, \"first.source\", \"first failure\"\nExit Sub\n"+
				"FirstFailed:\nfirstHandlerCount = firstHandlerCount + 1\n"+
				"On Error GoTo -1\nOn Error GoTo SecondFailed\n"+
				"Err.Raise 714, \"second.source\", \"second failure\"\n"+
				"continuedAfterSecond = 1\nExit Sub\nSecondFailed:\nsecondHandlerCount = secondHandlerCount + 1\n"+
				"secondErrorNumber = Err.Number\nResume Next"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ReenableHandler")); err != nil {
		t.Fatalf("re-enabled handler should receive the second error: %v", err)
	}
	for name, want := range map[string]int64{
		"firstHandlerCount": 1,
		"secondHandlerCount": 1,
		"secondErrorNumber": 714,
		"continuedAfterSecond": 1,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.errorLabel != "" || ctx.resumeState.resumeNext {
		t.Errorf("procedure error state leaked after return: handlerActive=%t errorLabel=%q resumeNext=%t",
			ctx.resumeState.handlerActive, ctx.resumeState.errorLabel, ctx.resumeState.resumeNext)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Errorf("procedure frame leaked: callDepth=%d executeDepth=%d callStack=%#v", ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}


func TestNestedReenabledCalleeHandlerRestoresCallerHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"calleeFirstCount": runtime.Long(0),
		"calleeSecondCount": runtime.Long(0),
		"callerErrorNumber": runtime.Long(0),
		"calleeContinued": runtime.Long(0),
		"callerContinued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	loopContinuationCalled := false
	callerContinuation := []ast.Statement{&ast.LabelStatement{Name: "CallerResumeSentinel"}}
	callerRetry := []ast.Statement{&ast.LabelStatement{Name: "CallerResumeSentinel"}}
	ctx.resumeState = resumeExecutionState{
		index:             17,
		continuation:      callerContinuation,
		retryContinuation: callerRetry,
		loopContinuation: func(skipFault bool, cursor *goSubFrameCursor) error {
			loopContinuationCalled = skipFault
			return nil
		},
	}
	module := &ast.Module{Name: "NestedReenabledHandlers", Declarations: []ast.Declaration{
		procedure("CalleeReenablesHandler", ast.SubProcedure, nil, nil,
			"On Error GoTo FirstFailed\nErr.Raise 721, \"callee.first\", \"first callee failure\"\nExit Sub\n"+
				"FirstFailed:\ncalleeFirstCount = calleeFirstCount + 1\n"+
				"On Error GoTo 0\nOn Error GoTo SecondFailed\n"+
				"Err.Raise 722, \"callee.second\", \"second callee failure\"\n"+
				"calleeContinued = 1\nExit Sub\nSecondFailed:\ncalleeSecondCount = calleeSecondCount + 1\nResume Next"),
		procedure("CallerKeepsOwnHandler", ast.SubProcedure, nil, nil,
			"On Error GoTo CallerFailed\nCalleeReenablesHandler\n"+
				"Err.Raise 723, \"caller.source\", \"caller failure\"\n"+
				"callerContinued = 1\nExit Sub\nCallerFailed:\n"+
				"callerErrorNumber = Err.Number\nResume Next"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("CallerKeepsOwnHandler")); err != nil {
		t.Fatalf("callee re-enable must not replace caller handler: %v", err)
	}
	for name, want := range map[string]int64{
		"calleeFirstCount": 1,
		"calleeSecondCount": 1,
		"callerErrorNumber": 723,
		"calleeContinued": 1,
		"callerContinued": 1,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Errorf("procedure frame leaked: callDepth=%d executeDepth=%d callStack=%#v", ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.errorLabel != "" || ctx.resumeState.resumeNext {
		t.Errorf("root error state leaked: handlerActive=%t errorLabel=%q resumeNext=%t", ctx.resumeState.handlerActive, ctx.resumeState.errorLabel, ctx.resumeState.resumeNext)
	}
	if ctx.resumeState.index != 17 ||
		len(ctx.resumeState.continuation) != 1 || ctx.resumeState.continuation[0] != callerContinuation[0] ||
		len(ctx.resumeState.retryContinuation) != 1 || ctx.resumeState.retryContinuation[0] != callerRetry[0] ||
		ctx.resumeState.loopContinuation == nil {
		t.Fatalf("caller Resume state was not restored after nested procedure: %+v", ctx.resumeState)
	}
	if err := ctx.resumeState.loopContinuation(true, nil); err != nil || !loopContinuationCalled {
		t.Errorf("restored caller loop continuation = %v, called=%t", err, loopContinuationCalled)
	}
}


func TestGoToFromNestedBlockTargetsProcedureLabel(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"If True Then\n" +
			"If True Then\nGoTo Finish\nEnd If\n" +
			"result = 1\nEnd If\n" +
			"result = 2\nfinish:\nresult = 42",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested GoTo should transfer to procedure label: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("result = %v, want 42", value)
	}
}

func TestProcedureLabelsRejectCaseInsensitiveDuplicatesBeforeExecution(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"result = 1\nFinish:\nresult = 2\nfINISH:\nresult = 3",
	)
	err := ctx.Execute(program)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate label") {
		t.Fatalf("Execute error = %v, want duplicate-label error", err)
	}
	value, readErr := ctx.Variables.Get("result")
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got, _ := value.Int64(); got != 0 {
		t.Fatalf("result = %v; duplicate labels must be rejected before execution", value)
	}
}


func TestGoToFromNestedForBodyExitsLoopAndTargetsProcedureLabel(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"i", "visited"} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"For i = 1 To 3\n" +
			"If i = 2 Then\nGoTo Finished\nEnd If\n" +
			"visited = visited + 1\nNext i\n" +
			"Finished:\nvisited = visited + 10",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoTo from loop body: %v", err)
	}
	for name, want := range map[string]int64{"visited": 11, "i": 2} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != want {
			t.Errorf("%s = %v, want %d", name, value, want)
		}
	}
	if ctx.executeDepth != 0 {
		t.Errorf("executeDepth = %d after GoTo, want 0", ctx.executeDepth)
	}
}


func TestLoopExitCannotEscapeCalledProcedure(t *testing.T) {
	tests := []struct {
		name       string
		childBody  string
		callerBody string
	}{
		{
			name:       "Exit For",
			childBody:  "Exit For",
			callerBody: "For i = 1 To 2\nChildExit\nNext i",
		},
		{
			name:       "Exit Do",
			childBody:  "Exit Do",
			callerBody: "Do While True\nChildExit\nLoop",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("i", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			module := &ast.Module{Name: "LoopExitBoundary", Declarations: []ast.Declaration{
				procedure("ChildExit", ast.SubProcedure, nil, nil, test.childBody),
			}}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			err := ctx.Execute(parseStatementsForContext(test.callerBody))
			if !errors.Is(err, ErrInvalidExitTarget) {
				t.Fatalf("caller execution error = %v, want ErrInvalidExitTarget", err)
			}
			if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
				t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
			}
		})
	}
}


func TestProcedureExitSignalsCannotEscapeMismatchedProcedureKind(t *testing.T) {
	for _, target := range []string{"Exit Function", "Exit Property"} {
		t.Run(target, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "MismatchedProcedureExit", Declarations: []ast.Declaration{
				procedure("ChildExit", ast.SubProcedure, nil, nil, target),
			}}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatal(err)
			}
			err := ctx.Execute(parseStatementsForContext("ChildExit"))
			if !errors.Is(err, ErrInvalidExitTarget) {
				t.Fatalf("procedure execution error = %v, want ErrInvalidExitTarget", err)
			}
			if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
				t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
			}
		})
	}
}


func TestProcedureExitSignalKindMatrix(t *testing.T) {
	tests := []struct {
		name          string
		procedureKind ast.ProcedureKind
		statement     string
		wantError     bool
	}{
		{name: "Sub accepts Exit Sub", procedureKind: ast.SubProcedure, statement: "Exit Sub"},
		{name: "Function accepts Exit Function", procedureKind: ast.FunctionProcedure, statement: "Exit Function"},
		{name: "Property Get accepts Exit Property", procedureKind: ast.PropertyGetProcedure, statement: "Exit Property"},
		{name: "Property Let accepts Exit Property", procedureKind: ast.PropertyLetProcedure, statement: "Exit Property"},
		{name: "Property Set accepts Exit Property", procedureKind: ast.PropertySetProcedure, statement: "Exit Property"},
		{name: "Function rejects Exit Sub", procedureKind: ast.FunctionProcedure, statement: "Exit Sub", wantError: true},
		{name: "Function rejects Exit Property", procedureKind: ast.FunctionProcedure, statement: "Exit Property", wantError: true},
		{name: "Sub rejects Exit Function", procedureKind: ast.SubProcedure, statement: "Exit Function", wantError: true},
		{name: "Sub rejects Exit Property", procedureKind: ast.SubProcedure, statement: "Exit Property", wantError: true},
		{name: "Property Get rejects Exit Sub", procedureKind: ast.PropertyGetProcedure, statement: "Exit Sub", wantError: true},
		{name: "Property Get rejects Exit Function", procedureKind: ast.PropertyGetProcedure, statement: "Exit Function", wantError: true},
		{name: "Property Let rejects Exit Sub", procedureKind: ast.PropertyLetProcedure, statement: "Exit Sub", wantError: true},
		{name: "Property Let rejects Exit Function", procedureKind: ast.PropertyLetProcedure, statement: "Exit Function", wantError: true},
		{name: "Property Set rejects Exit Sub", procedureKind: ast.PropertySetProcedure, statement: "Exit Sub", wantError: true},
		{name: "Property Set rejects Exit Function", procedureKind: ast.PropertySetProcedure, statement: "Exit Function", wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			var returnType *ast.TypeReference
			if test.procedureKind == ast.FunctionProcedure || test.procedureKind == ast.PropertyGetProcedure {
				returnType = &ast.TypeReference{Name: "Long"}
			}
			var err error
			if test.procedureKind == ast.PropertyGetProcedure || test.procedureKind == ast.PropertyLetProcedure || test.procedureKind == ast.PropertySetProcedure {
				// Property accessors are invoked through an instance member:
				// Get by reading the property, Let/Set by assigning it.
				var parameters []*ast.Parameter
				invocation := "item.Value"
				if test.procedureKind == ast.PropertyLetProcedure || test.procedureKind == ast.PropertySetProcedure {
					valueType := &ast.TypeReference{Name: "Long"}
					invocation = "item.Value = 1"
					if test.procedureKind == ast.PropertySetProcedure {
						valueType = &ast.TypeReference{Name: "Object", IsObject: true}
						invocation = "Set item.Value = source"
					}
					parameters = []*ast.Parameter{{
						Name: "value", Type: valueType, Passing: ast.ByVal,
					}}
				}
				module := &ast.Module{Name: "ExitSignalMatrix", Kind: ast.ClassModule, Declarations: []ast.Declaration{
					procedure("Value", test.procedureKind, parameters, returnType, test.statement),
				}}
				if err = ctx.RegisterClassModule(module); err != nil {
					t.Fatalf("register class module: %v", err)
				}
				if test.procedureKind == ast.PropertySetProcedure {
					sourceModule := &ast.Module{Name: "ExitSignalMatrixSource", Kind: ast.ClassModule}
					if err = ctx.RegisterClassModule(sourceModule); err != nil {
						t.Fatalf("register Property Set source class: %v", err)
					}
					source, sourceErr := ctx.Evaluate(parseExpressionForContext("New ExitSignalMatrixSource"))
					if sourceErr != nil {
						t.Fatalf("create Property Set source object: %v", sourceErr)
					}
					if err = ctx.DeclareVariable("source", source); err != nil {
						t.Fatalf("declare Property Set source object: %v", err)
					}
				}
				instance, createErr := ctx.Evaluate(parseExpressionForContext("New ExitSignalMatrix"))
				if createErr != nil {
					t.Fatalf("create class instance: %v", createErr)
				}
				if err = ctx.DeclareVariable("item", instance); err != nil {
					t.Fatalf("declare class instance: %v", err)
				}
				if test.procedureKind == ast.PropertyGetProcedure {
					var value runtime.Variant
					value, err = ctx.Evaluate(parseExpressionForContext(invocation))
					if err == nil && !test.wantError {
						if got, valueErr := value.Int64(); valueErr != nil || got != 0 {
							t.Fatalf("Property Get return value = %v (conversion error %v), want default Long 0", value, valueErr)
						}
					}
				} else {
					err = ctx.Execute(parseStatementsForContext(invocation))
				}
			} else {
				module := &ast.Module{Name: "ExitSignalMatrix", Declarations: []ast.Declaration{
					procedure("CheckExit", test.procedureKind, nil, returnType, test.statement),
				}}
				if err = ctx.RegisterModule(module); err != nil {
					t.Fatalf("register module: %v", err)
				}
				err = ctx.Execute(parseStatementsForContext("CheckExit"))
			}
			if test.wantError {
				if !errors.Is(err, ErrInvalidExitTarget) {
					t.Fatalf("execution error = %v, want ErrInvalidExitTarget", err)
				}
			} else if err != nil {
				t.Fatalf("matching exit should be accepted: %v", err)
			}
			if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
				t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
			}
		})
	}
}

func TestResumeNextPreservesNestedForLoopContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"innerCount": runtime.Long(0),
		"outerCount": runtime.Long(0),
		"outerIndex": runtime.Long(0),
		"innerIndex": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For outerIndex = 1 To 2\n" +
			"  For innerIndex = 1 To 2\n" +
			"    If outerIndex = 1 And innerIndex = 1 Then\n" +
			"      missingInsideNestedFor = 1\n" +
			"    End If\n" +
			"    innerCount = innerCount + 1\n" +
			"  Next innerIndex\n" +
			"  outerCount = outerCount + 1\n" +
			"Next outerIndex\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should restore nested For continuations: %v", err)
	}

	for name, want := range map[string]int64{
		"innerCount": 4,
		"outerCount": 2,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler should be inactive after nested-loop Resume Next")
	}
}


func TestOnErrorGoToMinusOneAllowsSameHandlerToHandleNextError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"handlerCount": runtime.Long(0),
		"secondErrorNumber": runtime.Long(0),
		"secondErrorSource": runtime.String(""),
		"secondErrorDescription": runtime.String(""),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Name: "ResetActiveError", Declarations: []ast.Declaration{
		procedure("ResetAndReraise", ast.SubProcedure, nil, nil,
			"On Error GoTo Handler\n" +
				"Err.Raise 714, \"first.source\", \"first failure\"\n" +
				"Exit Sub\n" +
				"Handler:\n" +
				"handlerCount = handlerCount + 1\n" +
				"If handlerCount = 1 Then\n" +
				"On Error GoTo -1\n" +
				"Err.Raise 715, \"second.source\", \"second failure\"\n" +
				"GoTo Done\n" +
				"End If\n" +
				"secondErrorNumber = Err.Number\n" +
				"secondErrorSource = Err.Source\n" +
				"secondErrorDescription = Err.Description\n" +
				"Resume Next\n" +
				"Done:\n" +
				"continued = 1"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ResetAndReraise()")); err != nil {
		t.Fatalf("same handler should handle the error raised after GoTo -1: %v", err)
	}
	for name, want := range map[string]int64{
		"handlerCount": 2,
		"secondErrorNumber": 715,
		"continued": 1,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}

	for name, want := range map[string]string{
		"secondErrorSource": "second.source",
		"secondErrorDescription": "second failure",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}

	if ctx.errState.number != 0 || ctx.errState.description != "" {
		t.Fatalf("Err state after successful Resume Next = (%d, %q), want cleared",
			ctx.errState.number, ctx.errState.description)
	}
}


func TestOuterHandlerReceivesErrorRaisedByNestedActiveHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"middleHandlerCount": runtime.Long(0),
		"outerHandlerCount": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
		"capturedSource": runtime.String(""),
		"capturedDescription": runtime.String(""),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Name: "NestedActiveHandlerPropagation", Declarations: []ast.Declaration{
		procedure("FailingLeaf", ast.SubProcedure, nil, nil,
			"Err.Raise 784, \"Leaf.Source\", \"leaf failure\""),
		procedure("MiddleWithActiveHandler", ast.SubProcedure, nil, nil,
			"On Error GoTo MiddleHandler\n" +
				"FailingLeaf()\n" +
				"Exit Sub\n" +
				"MiddleHandler:\n" +
				"middleHandlerCount = middleHandlerCount + 1\n" +
				"Err.Raise 785, \"Middle.Handler.Source\", \"failure inside active middle handler\""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	program := parseStatementsForContext(
		"On Error GoTo OuterHandler\n" +
			"MiddleWithActiveHandler()\n" +
			"continued = 1\nGoTo Done\n" +
			"OuterHandler:\n" +
			"outerHandlerCount = outerHandlerCount + 1\n" +
			"capturedNumber = Err.Number\n" +
			"capturedSource = Err.Source\n" +
			"capturedDescription = Err.Description\n" +
			"Resume Next\n" +
			"Done:\ncontinued = 42",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("outer handler should receive the error raised by the active middle handler: %v", err)
	}
	for name, want := range map[string]int64{
		"middleHandlerCount": 1,
		"outerHandlerCount": 1,
		"capturedNumber": 785,
		"continued": 42,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"capturedSource": "Middle.Handler.Source",
		"capturedDescription": "failure inside active middle handler",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("outer handler should be inactive after Resume Next")
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame leaked: callDepth=%d executeDepth=%d callStack=%+v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}


func TestCallerResumeRetriesCallAfterNestedHandlerRaisesError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"outerHandlerCount": runtime.Long(0),
		"callerContinued": runtime.Long(0),
		"calleeAttempts": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
		"capturedSource": runtime.String(""),
		"capturedDescription": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Name: "RetryNestedHandlerFailure", Declarations: []ast.Declaration{
		procedure("CalleeWithRetryingHandler", ast.SubProcedure, nil, nil,
					"calleeAttempts = calleeAttempts + 1\n" +
				"On Error GoTo ChildHandler\n" +
				"Err.Raise 786, \"Leaf.Source\", \"leaf failure\"\n" +
				"Exit Sub\n" +
				"ChildHandler:\n" +
				"If calleeAttempts = 1 Then\n" +
				"Err.Raise 787, \"Child.Handler.Source\", \"first handler attempt fails\"\n" +
				"End If\n" +
				"Resume Next"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	program := parseStatementsForContext(
		"On Error GoTo OuterHandler\n" +
			"CalleeWithRetryingHandler()\n" +
			"callerContinued = 1\nGoTo Done\n" +
			"OuterHandler:\n" +
			"outerHandlerCount = outerHandlerCount + 1\n" +
			"capturedNumber = Err.Number\n" +
			"capturedSource = Err.Source\n" +
			"capturedDescription = Err.Description\n" +
			"Resume\n" +
			"Done:\ncallerContinued = 42",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume should retry the nested call after child handler failure: %v", err)
	}
	for name, want := range map[string]int64{
		"outerHandlerCount": 1,
		"callerContinued": 42,
		"calleeAttempts": 2,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"capturedSource": "Child.Handler.Source",
		"capturedDescription": "first handler attempt fails",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	value, err := ctx.Evaluate(parseExpressionForContext("capturedNumber"))
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 787 {
		t.Errorf("capturedNumber = %v, %v; want 787", value, valueErr)
	}
	// Resume clears the active error condition; the On Error GoTo policy stays
	// installed for the remainder of the procedure activation.
	if ctx.resumeState.handlerActive || ctx.resumeState.errorLabel != "OuterHandler" {
		t.Fatalf("caller error-handler state leaked after retry: %+v", ctx.resumeState)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame leaked: callDepth=%d executeDepth=%d callStack=%+v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}



func TestErrorStatementUsesErrRaiseNumberSemantics(t *testing.T) {
	tests := []struct {
		name        string
		source      string
		wantNumber  int
		wantDesc    string
	}{
		{name: "zero is a valid error number", source: "Error 0", wantNumber: 0, wantDesc: ""},
		{name: "built-in error", source: "Error 5", wantNumber: 5, wantDesc: "Invalid procedure call or argument"},
		{name: "first user error", source: "Error 513", wantNumber: 513, wantDesc: "Application-defined or object-defined error"},
		{name: "maximum error number", source: "Error 65535", wantNumber: 65535, wantDesc: "Application-defined or object-defined error"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			err := ctx.Execute(parseStatementsForContext(tc.source))
			var raised *runtime.RuntimeError
			if !errors.As(err, &raised) {
				t.Fatalf("execute %q error = %v, want RuntimeError", tc.source, err)
			}
			if raised.Number != tc.wantNumber || raised.Description != tc.wantDesc {
				t.Fatalf("raised error = (%d, %q), want (%d, %q)", raised.Number, raised.Description, tc.wantNumber, tc.wantDesc)
			}
			if ctx.errState.number != int32(tc.wantNumber) || ctx.errState.description != tc.wantDesc {
				t.Fatalf("Err state = (%d, %q), want (%d, %q)", ctx.errState.number, ctx.errState.description, tc.wantNumber, tc.wantDesc)
			}
		})
	}
}

func TestErrorStatementRejectsNumbersOutsideProtocolRange(t *testing.T) {
	for _, source := range []string{"Error -1", "Error 65536", "Error vbObjectError + 513"} {
		t.Run(source, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			err := ctx.Execute(parseStatementsForContext(source))
			var raised *runtime.RuntimeError
			if !errors.As(err, &raised) {
				t.Fatalf("execute %q error = %v, want RuntimeError", source, err)
			}
			if raised.Number != 5 || raised.Description != "Invalid procedure call or argument" {
				t.Fatalf("invalid Error number produced (%d, %q), want VBA error 5", raised.Number, raised.Description)
			}
		})
	}
}

func TestErrorStatementReusesErrRaiseOptionalMetadata(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.errState.source = "Existing.Component"
	ctx.errState.description = "existing description"
	ctx.errState.helpFile = "existing-help.chm"
	ctx.errState.helpContext = 314

	err := ctx.Execute(parseStatementsForContext("Error 700"))
	var raised *runtime.RuntimeError
	if !errors.As(err, &raised) {
		t.Fatalf("execute Error 700 = %v, want RuntimeError", err)
	}
	if raised.Number != 700 || raised.Description != "existing description" ||
		raised.Source != "Existing.Component" || raised.HelpFile != "existing-help.chm" ||
		raised.HelpContext != 314 {
		t.Fatalf("Error statement did not reuse Err.Raise metadata: %#v", raised)
	}
	if ctx.errState.number != 700 || ctx.errState.description != "existing description" ||
		ctx.errState.source != "Existing.Component" || ctx.errState.helpFile != "existing-help.chm" ||
		ctx.errState.helpContext != 314 {
		t.Fatalf("Err state after Error statement = %#v", ctx.errState)
	}
}


func TestResumeZeroLineLabelRetriesFaultingStatement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	source := "On Error GoTo Handler\nquotient = 10 / divisor\nGoTo Done\nHandler:\ndivisor = 2\nResume 0\nDone:"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("execute Resume 0 retry program: %v", err)
	}
	value, err := ctx.Variables.Get("quotient")
	if err != nil {
		t.Fatal(err)
	}
	// VBA division returns Double even when the quotient is integral.
	if got, valueErr := value.Float64(); valueErr != nil || got != 5 {
		t.Fatalf("quotient = %v, %v; want 5 after Resume 0 retries the faulting statement", got, valueErr)
	}
}


func TestNumericStatementLabelsResolveByValueAtRuntime(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			name: "GoTo",
			src:  "GoTo 010\nresult = 1\n10:\nresult = 42",
		},
		{
			name: "OnErrorGoTo",
			src:  "On Error GoTo 010\nmissing = 1\nGoTo Done\n10:\nresult = 42\nResume Next\nDone:",
		},
		{
			name: "Resume",
			src:  "On Error GoTo Handler\nmissing = 1\nGoTo Done\nHandler:\nResume 010\n10:\nresult = 42\nDone:",
		},
		{
			name: "GoSub",
			src:  "GoSub 010\nGoTo Done\n10:\nresult = 42\nReturn\nDone:",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext(test.src)); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			value, err := ctx.Variables.Get("result")
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := value.Int64(); got != 42 {
				t.Fatalf("result = %v, want 42", value)
			}
		})
	}
}


func TestComputedOnGoToAndOnGoSubUseOneBasedDestinationIndex(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			name: "On GoTo",
			src:  "On 2 GoTo First, Second\nresult = 1\nGoTo Done\nFirst:\nresult = 10\nGoTo Done\nSecond:\nresult = 42\nDone:",
		},
		{
			name: "On GoSub",
			src:  "On 2 GoSub First, Second\nGoTo Done\nFirst:\nresult = 10\nReturn\nSecond:\nresult = 42\nReturn\nDone:",
		},
		{
			name: "zero falls through",
			src:  "On 0 GoTo First, Second\nresult = 42\nGoTo Done\nFirst:\nresult = 1\nSecond:\nresult = 2\nDone:",
		},
		{
			name: "index beyond list falls through",
			src:  "On 3 GoTo First, Second\nresult = 42\nGoTo Done\nFirst:\nresult = 1\nSecond:\nresult = 2\nDone:",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext(test.src)); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			value, err := ctx.Variables.Get("result")
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := value.Int64(); got != 42 {
				t.Fatalf("result = %v, want 42", value)
			}
		})
	}
}

func TestComputedOnBranchAppliesIntegerLetCoercion(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			name: "bankers rounding selects second destination",
			src:  "On 1.5 GoTo First, Second\nresult = 1\nGoTo Done\nFirst:\nresult = 10\nGoTo Done\nSecond:\nresult = 42\nDone:",
		},
		{
			name: "numeric string selects second destination",
			src:  "On \"2\" GoTo First, Second\nresult = 1\nGoTo Done\nFirst:\nresult = 10\nGoTo Done\nSecond:\nresult = 42\nDone:",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext(test.src)); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			value, err := ctx.Variables.Get("result")
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := value.Int64(); got != 42 {
				t.Fatalf("result = %v, want 42", value)
			}
		})
	}
}

func TestComputedOnBranchDistinguishesIntegerOverflowFromInvalidIndex(t *testing.T) {
	tests := []struct {
		source string
		number int
	}{
		{source: "On -1 GoTo Target\nTarget:", number: 5},
		{source: "On 256 GoSub Target\nTarget:", number: 5},
		{source: "On -32769 GoTo Target\nTarget:", number: 6},
		{source: "On 32768 GoSub Target\nTarget:", number: 6},
	}
	for _, test := range tests {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		err := ctx.Execute(parseStatementsForContext(test.source))
		var raised *runtime.RuntimeError
		if !errors.As(err, &raised) || raised.Number != test.number {
			t.Fatalf("Execute(%q) error = %v, want VBA error %d", test.source, err, test.number)
		}
	}
}


func TestComputedOnBranchCoercesVariantSubtypesToInteger(t *testing.T) {
	decimal, err := runtime.Decimal(big.NewRat(3, 2))
	if err != nil {
		t.Fatal(err)
	}
	date, err := runtime.DateFromOADate(2)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		value runtime.Variant
	}{
		{name: "Decimal banker rounding", value: decimal},
		{name: "Date serial conversion", value: date},
		{name: "numeric String conversion", value: runtime.String("2")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("choice", test.value); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			source := "On choice GoTo First, Second\nresult = 1\nGoTo Done\nFirst:\nresult = 10\nGoTo Done\nSecond:\nresult = 42\nDone:"
			if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			value, err := ctx.Variables.Get("result")
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := value.Int64(); got != 42 {
				t.Fatalf("result = %v, want 42", value)
			}
		})
	}
}

func TestComputedOnBranchBooleanCoercionUsesVBATrueValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("choice", runtime.Boolean(true)); err != nil {
		t.Fatal(err)
	}
	err := ctx.Execute(parseStatementsForContext("On choice GoTo Target\nTarget:"))
	var raised *runtime.RuntimeError
	if !errors.As(err, &raised) || raised.Number != 5 {
		t.Fatalf("Execute error = %v, want VBA error 5 after True coerces to -1", err)
	}
}


func TestComputedOnBranchTransfersIntoNestedStatementBlocks(t *testing.T) {
	tests := []struct {
		name       string
		branch     string
		body       string
		wantTarget int64
		wantResult int64
		wantTail   int64
	}{
		{
			name:   "GoTo nested If and Select",
			branch: "On choice GoTo Inside",
			body: "result = 1\n" +
				"If False Then\n" +
				"  Select Case 0\n" +
				"  Case 1\n" +
				"    result = 2\n" +
				"    Inside:\n" +
				"    target = 7\n" +
				"  End Select\n" +
				"  tail = 8\n" +
				"End If\n" +
				"result = 42",
			wantTarget: 7, wantResult: 42, wantTail: 8,
		},
		{
			name:   "GoSub nested Select and Return",
			branch: "On choice GoSub Inside",
			body: "result = 1\n" +
				"If False Then\n" +
				"  Select Case 0\n" +
				"  Case 1\n" +
				"    result = 2\n" +
				"    Inside:\n" +
				"    target = 9\n" +
				"    Return\n" +
				"    target = 99\n" +
			"  End Select\n" +
			"End If\n" +
			"result = 43",
			wantTarget: 9, wantResult: 43,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			for name, initial := range map[string]runtime.Variant{
				"choice": runtime.Long(1),
				"target": runtime.Long(0),
				"result": runtime.Long(0),
				"tail":   runtime.Long(0),
			} {
				if err := ctx.DeclareVariable(name, initial); err != nil {
					t.Fatal(err)
				}
			}
			program := parseStatementsForContext(test.branch + "\n" + test.body)
			if err := ctx.Execute(program); err != nil {
				t.Fatalf("computed branch: %v", err)
			}
			for name, want := range map[string]int64{
				"target": test.wantTarget,
				"result": test.wantResult,
				"tail":   test.wantTail,
			} {
				value, err := ctx.Variables.Get(name)
				if err != nil {
					t.Fatal(err)
				}
				if got, valueErr := value.Int64(); valueErr != nil || got != want {
					t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
				}
			}
		})
	}
}


func TestComputedOnGoSubFromNestedBlockTargetsProcedureNestedLabel(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"choice": runtime.Long(1),
		"target": runtime.Long(0),
		"tail":   runtime.Long(0),
		"result": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"If True Then\n" +
			"  On choice GoSub Inside\n" +
			"  tail = 3\n" +
			"End If\n" +
			"result = 43\n" +
			"If False Then\n" +
			"  Select Case 0\n" +
			"  Case 1\n" +
			"    Inside:\n" +
			"    target = 9\n" +
			"    Return\n" +
			"  End Select\n" +
		"End If",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("computed GoSub from nested block: %v", err)
	}
	for name, want := range map[string]int64{
		"target": 9,
		"tail":   3,
		"result": 43,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}

// TestGoToIntoForBodyRunsTailThenRaisesErrorNinetyTwo verifies that a
// procedure-level jump may enter a loop body, but cannot reach its implicit
// Next without first executing the loop's initialization.
func TestGoToIntoForBodyRunsTailThenRaisesErrorNinetyTwo(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"i": runtime.Long(0), "visited": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"GoTo Inside\n" +
			"For i = 1 To 2\n" +
			"Inside:\n" +
			"visited = visited + 1\n" +
			"Next i\n",
	)
	err := ctx.Execute(program)
	if !errors.Is(err, ErrForLoopNotInitialized) {
		t.Fatalf("Execute error = %v, want ErrForLoopNotInitialized", err)
	}
	value, readErr := ctx.Variables.Get("visited")
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got, _ := value.Int64(); got != 1 {
		t.Fatalf("visited = %v, want 1 statement executed before the implicit Next", value)
	}
	if ctx.executeDepth != 0 {
		t.Fatalf("executeDepth = %d after error 92, want 0", ctx.executeDepth)
	}
}

func TestGoToIntoNestedForBodyRaisesErrorAtInnermostLoopBoundary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outer": runtime.Long(0), "inner": runtime.Long(0), "visited": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"GoTo Inside\n" +
			"For outer = 1 To 2\n" +
				" For inner = 1 To 2\n" +
				"Inside:\n" +
				" visited = visited + 1\n" +
				" Next inner\n" +
			"Next outer\n",
	)
	err := ctx.Execute(program)
	if !errors.Is(err, ErrForLoopNotInitialized) {
		t.Fatalf("Execute error = %v, want ErrForLoopNotInitialized", err)
	}
	value, readErr := ctx.Variables.Get("visited")
	if readErr != nil {
		t.Fatal(readErr)
	}
	if got, _ := value.Int64(); got != 1 {
		t.Fatalf("visited = %v, want 1 statement before the innermost implicit Next", value)
	}
}


// TestGoToIntoNestedMixedLoopsUsesInnermostLoopBoundary exercises error 92
// when a jump enters a stateful loop nested beneath another loop and a
// conditional block. The innermost loop owns the first implicit Next boundary.
func TestGoToIntoNestedMixedLoopsUsesInnermostLoopBoundary(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name: "inner For Each",
			source: "GoTo Inside\n" +
				"For outer = 1 To 2\n" +
				" For Each item In items\n" +
				"  If True Then\n" +
				"Inside:\n" +
				"   visited = visited + 1\n" +
				"  End If\n" +
				" Next item\n" +
				"Next outer\n",
		},
		{
			name: "inner For",
			source: "GoTo Inside\n" +
				"For Each item In items\n" +
				" For inner = 1 To 2\n" +
				"  If True Then\n" +
				"Inside:\n" +
				"   visited = visited + 1\n" +
				"  End If\n" +
				" Next inner\n" +
				"Next item\n",
		},
		{
			name: "nested Do does not hide outer For",
			source: "GoTo Inside\n" +
				"For outer = 1 To 2\n" +
				" Do\n" +
				"Inside:\n" +
				"  visited = visited + 1\n" +
				" Loop While False\n" +
				"Next outer\n",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("items", runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)})); err != nil {
				t.Fatal(err)
			}
			for name, value := range map[string]runtime.Variant{
				"outer": runtime.Long(0), "inner": runtime.Long(0),
				"item": runtime.Long(0), "visited": runtime.Long(0),
			} {
				if err := ctx.DeclareVariable(name, value); err != nil {
					t.Fatal(err)
				}
			}
			err := ctx.Execute(parseStatementsForContext(test.source))
			if !errors.Is(err, ErrForLoopNotInitialized) {
				t.Fatalf("Execute error = %v, want ErrForLoopNotInitialized", err)
			}
			value, readErr := ctx.Variables.Get("visited")
			if readErr != nil {
				t.Fatal(readErr)
			}
			if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
				t.Fatalf("visited = %v, %v; want 1 statement before the innermost implicit Next", value, valueErr)
			}
			if ctx.executeDepth != 0 {
				t.Fatalf("executeDepth = %d after error 92, want 0", ctx.executeDepth)
			}
		})
	}
}

func TestOnErrorResumePreservesGoToDoLoopEntryPhase(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"count": runtime.Long(0),
		"total": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
		"i": runtime.Long(1),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoTo Inside\n" +
			"For i = 1 To 2\n" +
			"Do While i = 0\n" +
			"Inside:\n" +
			"count = count + 1\n" +
			"total = total + 10 / divisor\n" +
			"i = 1\n" +
			"Loop\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"If handlerCalls = 1 Then\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Else\n" +
			"Resume Next\n" +
			"End If\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should preserve the transferred Do body phase: %v", err)
	}
	for name, want := range map[string]int64{
		"count": 1, "total": 10, "handlerCalls": 2,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("completed Resume path left a stale loop continuation")
	}
}

func TestOnErrorResumeNextPreservesGoToDoLoopEntryPhase(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"count": runtime.Long(0),
		"total": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
		"i": runtime.Long(1),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoTo Inside\n" +
			"For i = 1 To 2\n" +
			"Do While i = 0\n" +
			"Inside:\n" +
			"count = count + 1\n" +
			"total = total + 10 / divisor\n" +
			"i = 1\n" +
			"Loop\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should preserve the transferred Do body phase: %v", err)
	}
	for name, want := range map[string]int64{
		"count": 1, "total": 0, "handlerCalls": 2,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("completed Resume Next path left a stale loop continuation")
	}
}


func TestOnErrorResumePreservesGoToWhileLoopEntryPhase(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"count": runtime.Long(0),
		"total": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
		"i": runtime.Long(1),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoTo Inside\n" +
			"For i = 1 To 2\n" +
			"While i = 0\n" +
			"Inside:\n" +
			"count = count + 1\n" +
			"total = total + 10 / divisor\n" +
			"i = 1\n" +
			"Wend\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"If handlerCalls = 1 Then\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Else\n" +
			"Resume Next\n" +
			"End If\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should preserve the transferred While body phase: %v", err)
	}
	for name, want := range map[string]int64{
		"count": 1, "total": 10, "handlerCalls": 2,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("completed Resume path left a stale loop continuation")
	}
}

func TestOnErrorResumeNextPreservesGoToWhileLoopEntryPhase(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"count": runtime.Long(0),
		"total": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
		"i": runtime.Long(1),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoTo Inside\n" +
			"For i = 1 To 2\n" +
			"While i = 0\n" +
			"Inside:\n" +
			"count = count + 1\n" +
			"total = total + 10 / divisor\n" +
			"i = 1\n" +
			"Wend\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should preserve the transferred While body phase: %v", err)
	}
	for name, want := range map[string]int64{
		"count": 1, "total": 0, "handlerCalls": 2,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("completed Resume Next path left a stale loop continuation")
	}
}

func TestOnErrorResumeRetriesDoPostConditionAfterGoToLabelEntry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0), "count": runtime.Long(0), "handlerCalls": runtime.Long(0), "i": runtime.Long(1),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoTo Inside\n" +
			"For i = 1 To 2\n" +
			"Do\n" +
			"Inside:\n" +
			"count = count + 1\n" +
			"If count > 1 Then\n" +
			"divisor = 20\n" +
			"End If\n" +
			"Loop While 10 / divisor > 1\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"If handlerCalls = 1 Then\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Else\n" +
			"Resume Next\n" +
			"End If\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the postcondition after GoTo entry: %v", err)
	}
	for name, want := range map[string]int64{"count": 2, "handlerCalls": 2} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("successful postcondition Resume left a stale loop continuation")
	}
}

func TestOnErrorResumeNextSkipsDoPostConditionAfterGoToLabelEntry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0), "count": runtime.Long(0), "handlerCalls": runtime.Long(0), "i": runtime.Long(1),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoTo Inside\n" +
			"For i = 1 To 2\n" +
			"Do\n" +
			"Inside:\n" +
			"count = count + 1\n" +
			"Loop While 10 / divisor > 1\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should skip the postcondition after GoTo entry: %v", err)
	}
	for name, want := range map[string]int64{"count": 1, "handlerCalls": 2} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("Resume Next postcondition path left a stale loop continuation")
	}
}

// TestOnErrorResumeNextPreservesGoSubReturnAddress verifies that a fault
// handled inside a GoSub routine resumes within that routine and that Return
// still transfers control to the original caller continuation.
func TestOnErrorResumeNextPreservesGoSubReturnAddress(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub Worker\n" +
			"result = result + 1\n" +
			"GoTo Done\n" +
			"Worker:\n" +
			"missing = 1\n" +
			"result = result + 10\n" +
			"Return\n" +
			"Handler:\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoSub fault recovery: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 11 {
		t.Fatalf("result = %v, %v; want 11 (10 in GoSub + 1 after Return)", value, valueErr)
	}
	if len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("GoSub return frames leaked: %d", len(ctx.resumeState.goSubFrames))
	}
	if ctx.executeDepth != 0 {
		t.Fatalf("executeDepth = %d after Resume Next in GoSub, want 0", ctx.executeDepth)
	}
}

 
// TestOnErrorResumeRetriesFaultingStatementInsideGoSub verifies that Resume
// retries the failed GoSub statement without losing the suspended Return
// address, then returns to the caller exactly once.
func TestOnErrorResumeRetriesFaultingStatementInsideGoSub(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
			"divisor": runtime.Long(0),
			"result":  runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub Worker\n" +
			"result = result + 1\n" +
			"GoTo Done\n" +
			"Worker:\n" +
			"result = result + 10 / divisor\n" +
			"Return\n" +
			"Handler:\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume retry inside GoSub: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Float64(); valueErr != nil || got != 6 {
		t.Fatalf("result = %v, %v; want 6 (10 / 2 + caller increment)", value, valueErr)
	}
	if len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("GoSub return frames leaked: %d", len(ctx.resumeState.goSubFrames))
	}
	if ctx.executeDepth != 0 {
		t.Fatalf("executeDepth = %d after Resume in GoSub, want 0", ctx.executeDepth)
	}
}

// TestOnErrorResumeRetriesNestedGoSubAndRestoresBothReturnAddresses verifies
// that Resume inside a nested GoSub preserves both suspended Return frames.
func TestOnErrorResumeRetriesNestedGoSubAndRestoresBothReturnAddresses(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"result":  runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub Outer\n" +
			"result = result + 1\n" +
			"GoTo Done\n" +
			"Outer:\n" +
			"GoSub Inner\n" +
			"result = result + 10\n" +
			"Return\n" +
			"Inner:\n" +
			"result = result + 10 / divisor\n" +
			"Return\n" +
			"Handler:\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume retry inside nested GoSub: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Float64(); valueErr != nil || got != 16 {
		t.Fatalf("result = %v, %v; want 16 (inner 5 + outer 10 + caller 1)", value, valueErr)
	}
	if got := len(ctx.resumeState.goSubFrames); got != 0 {
		t.Fatalf("GoSub return frames leaked: %d", got)
	}
	if ctx.executeDepth != 0 {
		t.Fatalf("executeDepth = %d after nested GoSub Resume, want 0", ctx.executeDepth)
	}
}

// TestOnErrorResumeNextContinuesNestedGoSubAndRestoresBothReturnAddresses
// verifies that Resume Next skips an inner fault while retaining both callers.
func TestOnErrorResumeNextContinuesNestedGoSubAndRestoresBothReturnAddresses(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub Outer\n" +
			"result = result + 1\n" +
			"GoTo Done\n" +
			"Outer:\n" +
			"GoSub Inner\n" +
			"result = result + 10\n" +
			"Return\n" +
			"Inner:\n" +
			"missing = 1\n" +
			"result = result + 2\n" +
			"Return\n" +
			"Handler:\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next inside nested GoSub: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 13 {
		t.Fatalf("result = %v, %v; want 13 (inner 2 + outer 10 + caller 1)", value, valueErr)
	}
	if got := len(ctx.resumeState.goSubFrames); got != 0 {
		t.Fatalf("GoSub return frames leaked: %d", got)
	}
	if ctx.executeDepth != 0 {
		t.Fatalf("executeDepth = %d after nested GoSub Resume Next, want 0", ctx.executeDepth)
	}
}

// TestOnErrorResumeNextRestoresNestedBlockInsideNestedGoSub verifies that
// Resume Next skips a fault in a nested block without losing either GoSub
// return address or the remainder of the Inner routine.
func TestOnErrorResumeNextRestoresNestedBlockInsideNestedGoSub(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub Outer\n" +
			"result = result + 1\n" +
			"GoTo Done\n" +
			"Outer:\n" +
			"GoSub Inner\n" +
			"result = result + 10\n" +
			"Return\n" +
			"Inner:\n" +
			"If True Then\n" +
			"missing = 1\n" +
			"result = result + 2\n" +
			"End If\n" +
			"result = result + 3\n" +
			"Return\n" +
			"Handler:\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next in nested block inside nested GoSub: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 16 {
		t.Fatalf("result = %v, %v; want 16 (inner block 2 + inner tail 3 + outer 10 + caller 1)", value, valueErr)
	}
	if got := len(ctx.resumeState.goSubFrames); got != 0 {
		t.Fatalf("GoSub return frames leaked: %d", got)
	}
	if ctx.executeDepth != 0 {
		t.Fatalf("executeDepth = %d after nested block Resume Next, want 0", ctx.executeDepth)
	}
}

// TestReturnWithoutGoSubInsideHandlerPropagatesToCaller verifies that an
// unmatched Return in a callee's active error handler raises VBA error 3 and
// is offered to the caller's handler rather than consuming a caller frame.
func TestReturnWithoutGoSubInsideHandlerPropagatesToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, initial := range map[string]runtime.Variant{
		"callerHandlerCount": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	module := &ast.Module{Name: "ReturnFromActiveHandler", Declarations: []ast.Declaration{
		procedure("CalleeWithReturnInHandler", ast.SubProcedure, nil, nil,
			"On Error GoTo ChildHandler\n"+
				"Err.Raise 788, \"callee.source\", \"initial failure\"\n"+
				"Exit Sub\n"+
				"ChildHandler:\n"+
				"Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	program := parseStatementsForContext(
		"On Error GoTo CallerHandler\n"+
			"CalleeWithReturnInHandler()\n"+
			"continued = 1\n"+
			"GoTo Done\n"+
			"CallerHandler:\n"+
			"callerHandlerCount = callerHandlerCount + 1\n"+
			"capturedNumber = Err.Number\n"+
			"Resume Next\n"+
			"Done:\n"+
			"continued = 42",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller handler should receive unmatched Return error: %v", err)
	}
	for name, want := range map[string]int64{
		"callerHandlerCount": 1,
		"capturedNumber": 3,
		"continued": 42,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(name))
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame leaked: callDepth=%d executeDepth=%d callStack=%+v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}


// TestGoSubTargetFallsThroughProcedureBodyWithoutImplicitReturn verifies that
// an ordinary statement label at the end of a procedure body falls through to
// procedure completion when reached by GoSub. It must not
// resume the statement following GoSub merely because the target has no Return.
func TestGoSubTargetFallsThroughProcedureBodyWithoutImplicitReturn(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Name: "GoSubProcedureEnd", Declarations: []ast.Declaration{
		procedure("Worker", ast.SubProcedure, nil, nil,
			"GoSub Finish\n"+
				"result = result + 1\n"+
				"Exit Sub\n"+
				"Finish:\n"+
				"result = result + 2"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	program := parseStatementsForContext(
		"Worker()\n"+
			"Worker()\n"+
			"result = result + 10",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute procedures whose GoSub target reaches procedure end: %v", err)
	}
	value, err := ctx.Resolve("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 14 {
		t.Fatalf("result = %v, %v; want 14 (two procedure-end exits add 2 each, then caller adds 10)", value, valueErr)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame leaked: callDepth=%d executeDepth=%d callStack=%+v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}


// TestGoSubToProcedureEndLabelCompletesProcedure verifies the distinct
// MS-VBAL rule for a GoSub target equal to the enclosing procedure's EndLabel:
// the procedure completes immediately instead of resuming after GoSub.
func TestGoSubToProcedureEndLabelCompletesProcedure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	worker := procedure("WorkerWithEndLabel", ast.SubProcedure, nil, nil,
		"GoSub ProcedureEnd\n"+
			"result = result + 1")
	worker.EndLabel = &ast.LabelStatement{Name: "ProcedureEnd"}
	module := &ast.Module{Name: "GoSubEndLabel", Declarations: []ast.Declaration{worker}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext(
		"WorkerWithEndLabel()\n"+
			"result = result + 10",
	)); err != nil {
		t.Fatalf("execute GoSub targeting procedure EndLabel: %v", err)
	}
	value, err := ctx.Resolve("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 10 {
		t.Fatalf("result = %v, %v; want 10 (EndLabel completes Worker before the post-GoSub assignment)", value, valueErr)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame leaked: callDepth=%d executeDepth=%d callStack=%+v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}

// TestProcedureEndLabelCompletesProcedureForEveryBranchForm protects the
// shared MS-VBAL rule: GoTo, On...GoTo, and GoSub targeting the enclosing
// procedure's EndLabel complete the procedure immediately.
func TestProcedureEndLabelCompletesProcedureForEveryBranchForm(t *testing.T) {
	tests := []struct {
		name   string
		branch string
	}{
		{name: "GoTo", branch: "GoTo ProcedureEnd"},
		{name: "On GoTo", branch: "On 1 GoTo ProcedureEnd"},
		{name: "GoSub", branch: "GoSub ProcedureEnd"},
		{name: "nested GoTo", branch: "If True Then\nGoTo ProcedureEnd\nEnd If"},
		{name: "nested On GoTo", branch: "If True Then\nOn 1 GoTo ProcedureEnd\nEnd If"},
		{name: "nested GoSub", branch: "If True Then\nGoSub ProcedureEnd\nEnd If"},
		{name: "nested On GoSub", branch: "If True Then\nOn 1 GoSub ProcedureEnd\nEnd If"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			worker := procedure("WorkerEndLabel_"+strings.ReplaceAll(test.name, " ", "_"), ast.SubProcedure, nil, nil,
				test.branch+"\n"+
					"result = result + 1")
			worker.EndLabel = &ast.LabelStatement{Name: "ProcedureEnd"}
			module := &ast.Module{Name: "EndLabelBranch_" + strings.ReplaceAll(test.name, " ", "_"), Declarations: []ast.Declaration{worker}}
			if err := ctx.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}

			call := worker.Name + "()\nresult = result + 10"
			if err := ctx.Execute(parseStatementsForContext(call)); err != nil {
				t.Fatalf("execute %s to procedure EndLabel: %v", test.name, err)
			}
			value, err := ctx.Resolve("result")
			if err != nil {
				t.Fatal(err)
			}
			if got, valueErr := value.Int64(); valueErr != nil || got != 10 {
				t.Fatalf("result = %v, %v; want 10 (procedure body must complete at EndLabel)", value, valueErr)
			}
			if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
				t.Fatalf("interpreter frame leaked: callDepth=%d executeDepth=%d callStack=%+v",
					ctx.callDepth, ctx.executeDepth, ctx.callStack)
			}
		})
	}
}

// TestProcedureEndLabelMustBeDistinctFromBodyLabels verifies the static
// uniqueness rule for an optional procedure EndLabel and every label in its
// procedure body. The duplicate is rejected before any body statement runs.
func TestProcedureEndLabelMustBeDistinctFromBodyLabels(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	worker := procedure("DuplicateEndLabel", ast.SubProcedure, nil, nil,
		"DuplicateLabel:\n"+
			"Return")
	worker.EndLabel = &ast.LabelStatement{Name: "DuplicateLabel"}
	module := &ast.Module{Name: "DuplicateProcedureEndLabel", Declarations: []ast.Declaration{worker}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	err := ctx.Execute(parseStatementsForContext("DuplicateEndLabel()"))
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate label") {
		t.Fatalf("duplicate procedure EndLabel error = %v; want duplicate-label validation error", err)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame leaked after invalid EndLabel: callDepth=%d executeDepth=%d callStack=%+v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}


// TestGoSubTargetMustBeDefinedStatically verifies the MS-VBAL static
// requirement even when the GoSub cannot be reached at runtime. The nested
// case also ensures label references are checked across lexical statement
// blocks rather than only in the top-level statement slice.
func TestGoSubTargetMustBeDefinedStatically(t *testing.T) {
	cases := []struct {
		name   string
		source string
	}{
		{
			name:   "unreachable top-level GoSub",
			source: "GoTo Done\nGoSub Missing\nDone:",
		},
		{
			name: "GoSub in nested If body",
			source: "If True Then\n" +
				"  GoSub Missing\n" +
				"End If\n" +
				"Done:",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			err := ctx.Execute(parseStatementsForContext(test.source))
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), "gosub label not found: missing") {
				t.Fatalf("Execute error = %v; want static missing-GoSub-label error", err)
			}
			if ctx.executeDepth != 0 {
				t.Fatalf("executeDepth = %d after static validation failure; want 0", ctx.executeDepth)
			}
		})
	}
}


// TestComputedOnGoSubTargetsMustBeDefinedStatically verifies that every
// destination in an On...GoSub label list resolves within the containing
// procedure, including destinations that the current selector cannot choose.
func TestComputedOnGoSubTargetsMustBeDefinedStatically(t *testing.T) {
	cases := []struct {
		name   string
		source string
	}{
		{
			name:   "unselected destination",
			source: "On 1 GoSub Present, Missing\nGoTo Done\nPresent:\nReturn\nDone:",
		},
		{
			name: "nested On GoSub",
			source: "If True Then\n" +
				"  On 1 GoSub Missing\n" +
				"End If\n" +
				"Done:",
		},
		{
			name: "unreachable On GoSub",
			source: "GoTo Done\nOn 1 GoSub Missing\nDone:",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			err := ctx.Execute(parseStatementsForContext(test.source))
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), "gosub label not found: missing") {
				t.Fatalf("Execute error = %v; want static missing computed-GoSub label error", err)
			}
			if ctx.executeDepth != 0 {
				t.Fatalf("executeDepth = %d after static validation failure; want 0", ctx.executeDepth)
			}
		})
	}
}


// TestProcedureBranchTargetsMustBeDefinedStatically covers the MS-VBAL
// exactly-one-label requirement for direct and computed GoTo statements.
func TestProcedureBranchTargetsMustBeDefinedStatically(t *testing.T) {
	cases := []struct {
		name   string
		source string
	}{
		{
			name:   "direct GoTo",
			source: "GoTo Missing\nPresent:",
		},
		{
			name:   "unselected On GoTo destination",
			source: "On 1 GoTo Present, Missing\nGoTo Done\nPresent:\nDone:",
		},
		{
			name: "nested On GoTo",
			source: "If True Then\n" +
				"  On 1 GoTo Missing\n" +
				"End If\n" +
				"Done:",
		},
		{
			name:   "unreachable direct GoTo",
			source: "GoTo Done\nGoTo Missing\nDone:",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			err := ctx.Execute(parseStatementsForContext(test.source))
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), "goto label not found: missing") {
				t.Fatalf("Execute error = %v; want static missing GoTo label error", err)
			}
			if ctx.executeDepth != 0 {
				t.Fatalf("executeDepth = %d after static validation failure; want 0", ctx.executeDepth)
			}
		})
	}
}


// TestOnErrorHandlerTargetMustBeDefinedStatically verifies the MS-VBAL
// procedure-level label requirement for On Error GoTo, including unreachable
// and nested handler declarations.
func TestOnErrorHandlerTargetMustBeDefinedStatically(t *testing.T) {
	cases := []struct {
		name   string
		source string
	}{
		{name: "missing handler", source: "On Error GoTo Missing\nGoTo Done\nDone:"},
		{
			name: "nested handler declaration",
			source: "If True Then\n" +
				"  On Error GoTo Missing\n" +
				"End If\n" +
				"Done:",
		},
		{name: "unreachable handler declaration", source: "GoTo Done\nOn Error GoTo Missing\nDone:"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			err := ctx.Execute(parseStatementsForContext(test.source))
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), "error-handler label not found: missing") {
				t.Fatalf("Execute error = %v; want static missing handler label error", err)
			}
			if ctx.executeDepth != 0 {
				t.Fatalf("executeDepth = %d after static validation failure; want 0", ctx.executeDepth)
			}
		})
	}
}


// TestResumeLabelTargetMustBeDefinedStatically verifies that Resume <label>
// is resolved in the containing procedure even when the Resume is unreachable
// or nested in a lexically contained statement block.
func TestResumeLabelTargetMustBeDefinedStatically(t *testing.T) {
	cases := []struct {
		name   string
		source string
	}{
		{
			name: "missing label in handler",
			source: "On Error GoTo Handler\nErr.Raise 5\nGoTo Done\n" +
				"Handler:\nResume Missing\nDone:",
		},
		{
			name: "nested Resume label",
			source: "On Error GoTo Handler\nErr.Raise 5\nGoTo Done\n" +
				"Handler:\nIf True Then\nResume Missing\nEnd If\nDone:",
		},
		{
			name: "unreachable Resume label",
			source: "GoTo Done\nResume Missing\nDone:",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			err := ctx.Execute(parseStatementsForContext(test.source))
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), "resume label not found: missing") {
				t.Fatalf("Execute error = %v; want static missing Resume label error", err)
			}
			if ctx.executeDepth != 0 {
				t.Fatalf("executeDepth = %d after static validation failure; want 0", ctx.executeDepth)
			}
		})
	}
}

// TestResumeCurrentAndNextDoNotRequireLabels protects the two Resume forms
// whose syntax has no named destination.
func TestResumeCurrentAndNextDoNotRequireLabels(t *testing.T) {
	t.Run("Resume retries without requiring a label", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		source := "On Error GoTo Handler\nErr.Raise 5\nGoTo Done\n" +
			"Handler:\nOn Error GoTo 0\nResume\nDone:"
		err := ctx.Execute(parseStatementsForContext(source))
		if err == nil || strings.Contains(strings.ToLower(err.Error()), "resume label not found") {
			t.Fatalf("Execute with Resume: error=%v; want the retried error, not a static label error", err)
		}
	})
	t.Run("Resume Next skips the faulting statement", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		source := "On Error GoTo Handler\nErr.Raise 5\nGoTo Done\nHandler:\nResume Next\nDone:"
		if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
			t.Fatalf("Execute with Resume Next: %v", err)
		}
	})
}


// TestGoSubReturnAddressSurvivesProcedureCallWithNestedGoSub verifies that a
// GoSub suspended in the caller remains intact while a called procedure runs
// its own GoSub/Return sequence.
func TestGoSubReturnAddressSurvivesProcedureCallWithNestedGoSub(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Name: "GoSubAcrossProcedureCall", Declarations: []ast.Declaration{
		procedure("WorkerWithNestedGoSub", ast.SubProcedure, nil, nil,
			"GoSub InnerWorker\n"+
				"result = result + 1\n"+
				"Exit Sub\n"+
				"InnerWorker:\n"+
				"result = result + 10\n"+
				"Return"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	program := parseStatementsForContext(
		"GoSub OuterWorker\n"+
		"result = result + 100\n"+
		"GoTo Done\n"+
		"OuterWorker:\n"+
		"WorkerWithNestedGoSub()\n"+
		"result = result + 2\n"+
		"Return\n"+
		"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute caller GoSub across procedure-local GoSub: %v", err)
	}
	value, err := ctx.Resolve("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 113 {
		t.Fatalf("result = %v, %v; want 113 (procedure inner 10 + procedure tail 1 + caller GoSub tail 2 + caller continuation 100)", value, valueErr)
	}
	if len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("GoSub return frames leaked: %d", len(ctx.resumeState.goSubFrames))
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame leaked: callDepth=%d executeDepth=%d callStack=%+v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}


// TestReturnWithoutGoSubIsAResumableVBAError verifies that the dynamic
// Return-without-GoSub error is routed through the procedure's active error
// handler rather than escaping the execution loop as an untrappable error.
func TestReturnWithoutGoSubIsAResumableVBAError(t *testing.T) {
	t.Run("unhandled error maps to VBA error 3", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		err := ctx.Execute(parseStatementsForContext("Return"))
		var mapped *runtime.RuntimeError
		if !errors.As(err, &mapped) {
			t.Fatalf("Return error = %T (%v), want VBA RuntimeError", err, err)
		}
		if mapped.Number != 3 || mapped.Description != "Return without GoSub" {
			t.Fatalf("Return error = %+v, want VBA error 3", mapped)
		}
	})

	t.Run("On Error Resume Next handles error 3", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		if err := ctx.DeclareVariable("capturedNumber", runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
		program := parseStatementsForContext(
			"On Error Resume Next\n" +
				"Return\n" +
				"capturedNumber = Err.Number",
		)
		if err := ctx.Execute(program); err != nil {
			t.Fatalf("On Error Resume Next should handle Return without GoSub: %v", err)
		}
		value, err := ctx.Resolve("capturedNumber")
		if err != nil {
			t.Fatal(err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != 3 {
			t.Fatalf("Err.Number = %v, %v; want 3", value, valueErr)
		}
	})

	t.Run("On Error GoTo handler can Resume Next past Return", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
		for _, name := range []string{"handlerNumber", "continued"} {
			if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
		}
		program := parseStatementsForContext(
			"On Error GoTo Handler\n" +
				"Return\n" +
				"continued = 42\n" +
				"GoTo Done\n" +
				"Handler:\n" +
				"handlerNumber = Err.Number\n" +
				"Resume Next\n" +
				"Done:",
		)
		if err := ctx.Execute(program); err != nil {
			t.Fatalf("handler should Resume Next past Return without GoSub: %v", err)
		}
		for name, want := range map[string]int64{"handlerNumber": 3, "continued": 42} {
			value, err := ctx.Resolve(name)
			if err != nil {
				t.Fatal(err)
			}
			if got, valueErr := value.Int64(); valueErr != nil || got != want {
				t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
			}
		}
		if ctx.resumeState.handlerActive {
			t.Fatal("handler state leaked after Resume Next")
		}
	})
}


// A GoTo into a For Each body bypasses enumeration initialization. The
// implicit Next raises VBA error 92, which must still enter the active
// procedure-level On Error handler rather than escaping the execution loop.
func TestGoToIntoForEachReportsUninitializedLoopThroughOnError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(2), runtime.Long(3)}),
		"item": runtime.Empty(),
		"bodyCount": runtime.Long(0),
		"handlerNumber": runtime.Long(0),
		"afterGoTo": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoTo Inside\n" +
			"afterGoTo = 42\n" +
			"GoTo Done\n" +
			"For Each item In items\n" +
			"Inside:\n" +
			"  bodyCount = bodyCount + 1\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"  handlerNumber = Err.Number\n" +
			"  Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoTo into uninitialized For Each should be trappable: %v", err)
	}
	for name, want := range map[string]int64{
		"bodyCount": 1,
		"handlerNumber": 92,
		"afterGoTo": 42,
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
		t.Fatal("error handler state leaked after Resume Next")
	}
}


// TestGoSubIntoForBodyReportsUninitializedLoopThroughOnError verifies that a
// GoSub target inside a numeric For body does not initialize the loop. Falling
// through the implicit Next raises VBA error 92 and remains resumable; Resume
// Next must continue at the statement following GoSub, not replay the target.
func TestGoSubIntoForBodyReportsUninitializedLoopThroughOnError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"i": runtime.Long(0),
		"bodyCount": runtime.Long(0),
		"handlerNumber": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub Inside\n" +
			"afterGoSub = 42\n" +
			"GoTo Done\n" +
			"For i = 1 To 2\n" +
			"Inside:\n" +
			"  bodyCount = bodyCount + 1\n" +
			"Next i\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"  handlerNumber = Err.Number\n" +
			"  Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoSub into uninitialized For should be trappable: %v", err)
	}
	for name, want := range map[string]int64{
		"bodyCount": 1,
		"handlerNumber": 92,
		"afterGoSub": 42,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("GoSub return frames leaked after Resume Next: %d", len(ctx.resumeState.goSubFrames))
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after Resume Next")
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame leaked: callDepth=%d executeDepth=%d callStack=%+v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}


// TestGoSubIntoForEachBodyReportsUninitializedLoopThroughOnError is the
// For Each counterpart to the numeric For transfer test. A GoSub transfer
// must not fabricate an enumerator cursor when it enters the body directly.
func TestGoSubIntoForEachBodyReportsUninitializedLoopThroughOnError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items":         runtime.Array([]runtime.Variant{runtime.Long(2), runtime.Long(3)}),
		"item":          runtime.Empty(),
		"bodyCount":     runtime.Long(0),
		"handlerNumber": runtime.Long(0),
		"afterGoSub":    runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub Inside\n" +
			"afterGoSub = 42\n" +
			"GoTo Done\n" +
			"For Each item In items\n" +
			"Inside:\n" +
			"  bodyCount = bodyCount + 1\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"  handlerNumber = Err.Number\n" +
			"  Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoSub into uninitialized For Each should be trappable: %v", err)
	}
	for name, want := range map[string]int64{
		"bodyCount":     1,
		"handlerNumber": 92,
		"afterGoSub":    42,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("GoSub return frames leaked after Resume Next: %d", len(ctx.resumeState.goSubFrames))
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("error handler state leaked after Resume Next")
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame leaked: callDepth=%d executeDepth=%d callStack=%+v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}


// TestGoSubIntoNestedIfInsideForEachPreservesUninitializedBoundary ensures
// that resolving a label through an ordinary conditional does not lose the
// enclosing For Each owner or accidentally initialize its enumerator.
func TestGoSubIntoNestedIfInsideForEachPreservesUninitializedBoundary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items":         runtime.Array([]runtime.Variant{runtime.Long(1)}),
		"item":          runtime.Empty(),
		"bodyCount":     runtime.Long(0),
		"handlerNumber": runtime.Long(0),
		"afterGoSub":    runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub Inside\n" +
			"afterGoSub = 42\n" +
			"GoTo Done\n" +
			"For Each item In items\n" +
			"  If True Then\n" +
			"Inside:\n" +
			"    bodyCount = bodyCount + 1\n" +
			"  End If\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"  handlerNumber = Err.Number\n" +
			"  Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoSub into nested If inside uninitialized For Each: %v", err)
	}
	for name, want := range map[string]int64{
		"bodyCount":     1,
		"handlerNumber": 92,
		"afterGoSub":    42,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.resumeState.goSubFrames) != 0 || ctx.resumeState.handlerActive {
		t.Fatalf("recovery state leaked: GoSub frames=%d handlerActive=%t",
			len(ctx.resumeState.goSubFrames), ctx.resumeState.handlerActive)
	}
}


// TestGoSubIntoSelectCaseInsideForEachPreservesUninitializedBoundary verifies
// that a label nested in Select Case still retains the enclosing For Each
// boundary when a procedure-level GoSub enters the branch directly.
func TestGoSubIntoSelectCaseInsideForEachPreservesUninitializedBoundary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items":         runtime.Array([]runtime.Variant{runtime.Long(1)}),
		"item":          runtime.Empty(),
		"bodyCount":     runtime.Long(0),
		"handlerNumber": runtime.Long(0),
		"afterGoSub":    runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub Inside\n" +
			"afterGoSub = 42\n" +
			"GoTo Done\n" +
			"For Each item In items\n" +
			"  Select Case 1\n" +
			"  Case 1\n" +
			"Inside:\n" +
			"    bodyCount = bodyCount + 1\n" +
			"  End Select\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"  handlerNumber = Err.Number\n" +
			"  Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoSub into Select Case inside uninitialized For Each: %v", err)
	}
	for name, want := range map[string]int64{
		"bodyCount":     1,
		"handlerNumber": 92,
		"afterGoSub":    42,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.resumeState.goSubFrames) != 0 || ctx.resumeState.handlerActive {
		t.Fatalf("recovery state leaked: GoSub frames=%d handlerActive=%t",
			len(ctx.resumeState.goSubFrames), ctx.resumeState.handlerActive)
	}
}


// TestGoSubIntoDoInsideForEachPreservesLoopAndEnumeratorBoundaries checks
// that entering a nested Do body skips only its initial condition while still
// preserving the uninitialized outer For Each boundary.
func TestGoSubIntoDoInsideForEachPreservesLoopAndEnumeratorBoundaries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items":         runtime.Array([]runtime.Variant{runtime.Long(1)}),
		"item":          runtime.Empty(),
		"bodyCount":     runtime.Long(0),
		"handlerNumber": runtime.Long(0),
		"afterGoSub":    runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub Inside\n" +
			"afterGoSub = 42\n" +
			"GoTo Done\n" +
			"For Each item In items\n" +
			"  Do While False\n" +
			"Inside:\n" +
			"    bodyCount = bodyCount + 1\n" +
			"  Loop\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"  handlerNumber = Err.Number\n" +
			"  Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoSub into nested Do inside uninitialized For Each: %v", err)
	}
	for name, want := range map[string]int64{
		"bodyCount":     1,
		"handlerNumber": 92,
		"afterGoSub":    42,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.resumeState.goSubFrames) != 0 || ctx.resumeState.handlerActive {
		t.Fatalf("recovery state leaked: GoSub frames=%d handlerActive=%t",
			len(ctx.resumeState.goSubFrames), ctx.resumeState.handlerActive)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame leaked: callDepth=%d executeDepth=%d callStack=%+v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}


// TestGoSubIntoNestedForPreservesEveryUninitializedLoopBoundary verifies
// that entering an inner For inside an outer For Each retains both implicit
// Next failures and the statements between those loop boundaries.
func TestGoSubIntoNestedForPreservesEveryUninitializedLoopBoundary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items":         runtime.Array([]runtime.Variant{runtime.Long(1)}),
		"item":          runtime.Empty(),
		"i":             runtime.Long(0),
		"bodyCount":     runtime.Long(0),
		"outerTail":     runtime.Long(0),
		"handlerVisits": runtime.Long(0),
		"afterGoSub":    runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub Inside\n" +
			"afterGoSub = 42\n" +
			"GoTo Done\n" +
			"For Each item In items\n" +
			"  For i = 1 To 1\n" +
			"Inside:\n" +
			"    bodyCount = bodyCount + 1\n" +
			"  Next i\n" +
			"  outerTail = outerTail + 1\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"  handlerVisits = handlerVisits + 1\n" +
			"  Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("GoSub into nested For inside uninitialized For Each: %v", err)
	}
	for name, want := range map[string]int64{
		"bodyCount":     1,
		"handlerVisits": 2,
		"outerTail":     1,
		"afterGoSub":    42,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.resumeState.goSubFrames) != 0 || ctx.resumeState.handlerActive {
		t.Fatalf("recovery state leaked: GoSub frames=%d handlerActive=%t",
			len(ctx.resumeState.goSubFrames), ctx.resumeState.handlerActive)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame leaked: callDepth=%d executeDepth=%d callStack=%+v",
			ctx.callDepth, ctx.executeDepth, ctx.callStack)
	}
}

// Resume <line> uses the same numeric-value identity as GoTo/GoSub labels.
// A zero-padded reference must resolve to the equivalent numeric line label.
func TestResumeLabelResolvesZeroPaddedNumericLineAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"selected": runtime.Long(0),
		"errNumber": runtime.Long(-1),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Err.Raise 5\n" +
			"selected = 99\n" +
			"GoTo Finished\n" +
			"Handler:\n" +
			"Resume 010\n" +
			"10:\n" +
			"selected = 1\n" +
			"Finished:\n" +
			"errNumber = Err.Number",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume 010 should resolve numeric line label 10: %v", err)
	}
	for name, want := range map[string]int64{"selected": 1, "errNumber": 0} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume to numeric line label left the error handler active")
	}
	if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frames leaked: executeDepth=%d callStack=%d", ctx.executeDepth, len(ctx.callStack))
	}
}

// Error handlers may target labels nested in ordinary lexical blocks. Static
// label validation accepts these procedure-wide targets, so runtime dispatch
// must enter the containing block tail rather than looking only at top-level
// labels.
func TestOnErrorGoToResolvesHandlerInsideNestedIfBlock(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"beforeFault": runtime.Long(0),
		"handlerRuns": runtime.Long(0),
		"afterHandler": runtime.Long(0),
		"handlerError": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"beforeFault = 1\n" +
			"Err.Raise 5\n" +
			"afterHandler = 1\n" +
			"GoTo Finished\n" +
			"If True Then\n" +
			"Handler:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"handlerError = Err.Number\n" +
			"Resume Next\n" +
			"End If\n" +
			"Finished:\n" +
			"afterHandler = afterHandler + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("On Error GoTo nested handler: %v", err)
	}
	// Resume Next continues immediately after Err.Raise: it executes the
	// assignment, then the following GoTo reaches Finished and executes the
	// final increment as well.
	for name, want := range map[string]int64{
		"beforeFault": 1, "handlerRuns": 1, "handlerError": 5, "afterHandler": 2,
	} {
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("nested handler dispatch left handler active after Resume Next")
	}
	if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frames leaked: executeDepth=%d callStack=%d", ctx.executeDepth, len(ctx.callStack))
	}
}

func TestOnErrorGoToResolvesHandlerInsideWithBody(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"count": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("receiver", runtime.ObjectValue(object)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("handlerError", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Err.Raise 5\n" +
			"GoTo Finished\n" +
			"With receiver\n" +
			"Handler:\n" +
			".Count = .Count + 1\n" +
			"handlerError = Err.Number\n" +
			"Resume Next\n" +
			"End With\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("On Error GoTo handler inside With: %v", err)
	}
	value, err := object.ReadMember("count")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("With receiver Count = %v, %v; want 1", value, valueErr)
	}
	handlerError, err := ctx.Resolve("handlerError")
	if err != nil {
		t.Fatal(err)
	}
	if n, e := handlerError.Int64(); e != nil || n != 5 {
		t.Fatalf("handlerError = %v, %v; want 5", handlerError, e)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver leaked: stack=%d cellStack=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
}

func TestOnErrorGoToResolvesHandlerInsideUninitializedForOwners(t *testing.T) {
	tests := []struct {
		name string
		loop string
		setup map[string]runtime.Variant
	}{
		{
			name: "For",
			loop: "For i = 1 To 2\nHandler:\nhandlerRuns = handlerRuns + 1\nhandlerError = Err.Number\nResume Next\nNext i\n",
			setup: map[string]runtime.Variant{"i": runtime.Long(0)},
		},
		{
			name: "For Each",
			loop: "For Each item In items\nHandler:\nhandlerRuns = handlerRuns + 1\nhandlerError = Err.Number\nResume Next\nNext item\n",
			setup: map[string]runtime.Variant{
				"item": runtime.Empty(),
				"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			for name, value := range map[string]runtime.Variant{
				"handlerRuns": runtime.Long(0),
				"handlerError": runtime.Long(0),
			} {
				if err := ctx.DeclareVariable(name, value); err != nil {
					t.Fatal(err)
				}
			}
			for name, value := range tc.setup {
				if err := ctx.DeclareVariable(name, value); err != nil {
					t.Fatal(err)
				}
			}
			program := parseStatementsForContext(
				"On Error GoTo Handler\n" +
					"Err.Raise 5\n" +
					"GoTo Finished\n" +
					tc.loop +
					"Finished:",
			)
			if err := ctx.Execute(program); err != nil {
				t.Fatalf("On Error GoTo nested %s handler: %v", tc.name, err)
			}
			for name, want := range map[string]int64{"handlerRuns": 1, "handlerError": 5} {
				value, err := ctx.Resolve(name)
				if err != nil {
					t.Fatal(err)
				}
				if got, valueErr := value.Int64(); valueErr != nil || got != want {
					t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
				}
			}
			if ctx.resumeState.handlerActive {
				t.Fatal("Resume Next left the nested loop error handler active")
			}
			if ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
				t.Fatalf("execution frames leaked: executeDepth=%d callStack=%d", ctx.executeDepth, len(ctx.callStack))
			}
		})
	}
}

func TestOnErrorGoToForHandlerRetainsUninitializedNextBoundary(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"i": runtime.Long(0),
		"handlerRuns": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Err.Raise 5\n" +
			"GoTo Finished\n" +
			"For i = 1 To 2\n" +
			"Handler:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"Next i\n" +
			"Finished:",
	)
	err := ctx.Execute(program)
	if !errors.Is(err, runtime.ErrForLoopNotInitialized) {
		t.Fatalf("nested For error handler boundary = %v, want VBA error 92", err)
	}
	if value, resolveErr := ctx.Resolve("handlerRuns"); resolveErr != nil {
		t.Fatal(resolveErr)
	} else if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("handlerRuns = %v, %v; want 1", value, valueErr)
	}
}

func TestOnErrorGoToHandlerInsideForEachWithPreservesReceiver(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"count": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"receiver": runtime.ObjectValue(object),
		"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
		"item": runtime.Empty(),
		"handlerError": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Err.Raise 5\n" +
			"GoTo Finished\n" +
			"For Each item In items\n" +
			"  With receiver\n" +
			"Handler:\n" +
			"    .Count = .Count + 1\n" +
			"    handlerError = Err.Number\n" +
			"    Resume Next\n" +
			"  End With\n" +
			"Next item\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("On Error GoTo handler inside For Each/With: %v", err)
	}
	value, err := object.ReadMember("count")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("With receiver Count = %v, %v; want 1", value, valueErr)
	}
	handlerError, err := ctx.Resolve("handlerError")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := handlerError.Int64(); valueErr != nil || got != 5 {
		t.Fatalf("handlerError = %v, %v; want 5", handlerError, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver leaked: stack=%d cellStack=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume Next left the nested For Each handler active")
	}
}

func TestOnErrorGoToHandlerInsideForNestedInWithPreservesOuterReceiver(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{"count": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"receiver": runtime.ObjectValue(object),
		"i": runtime.Long(0),
		"handlerError": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Err.Raise 5\n" +
			"GoTo Finished\n" +
			"With receiver\n" +
			"  For i = 1 To 2\n" +
			"Handler:\n" +
			"    .Count = .Count + 1\n" +
			"    handlerError = Err.Number\n" +
			"    Resume Next\n" +
			"  Next i\n" +
			"End With\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("On Error GoTo handler inside For nested in With: %v", err)
	}
	value, err := object.ReadMember("count")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("With receiver Count = %v, %v; want 1", value, valueErr)
	}
	handlerError, err := ctx.Resolve("handlerError")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := handlerError.Int64(); valueErr != nil || got != 5 {
		t.Fatalf("handlerError = %v, %v; want 5", handlerError, valueErr)
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver leaked: stack=%d cellStack=%d", len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("Resume Next left the nested handler active")
	}
}

// Numeric statement labels are identified by their numeric value, not by
// their source spelling. Leading-zero aliases therefore collide just like
// case-insensitive identifier-label duplicates, including across nested
// statement blocks.
func TestProcedureLabelsRejectZeroPaddedNumericAliasesBeforeExecution(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name:   "top-level positive line number",
			source: "result = 1\n10:\nresult = 2\n010:\nresult = 3",
		},
		{
			name: "nested alias",
			source: "result = 1\nIf True Then\n"+
				"  0007:\n  result = 2\nEnd If\n"+
				"7:\nresult = 3",
		},
		{
			name:   "zero aliases",
			source: "result = 1\n000:\nresult = 2\n0:\nresult = 3",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
				t.Fatal(err)
			}
			err := ctx.Execute(parseStatementsForContext(tc.source))
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate label") {
				t.Fatalf("Execute error = %v; want duplicate numeric-label error", err)
			}
			value, readErr := ctx.Resolve("result")
			if readErr != nil {
				t.Fatal(readErr)
			}
			if got, valueErr := value.Int64(); valueErr != nil || got != 0 {
				t.Fatalf("result = %v (%v); duplicate labels must be rejected before execution", value, valueErr)
			}
			if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
				t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v",
					ctx.executeDepth, ctx.callDepth, ctx.callStack)
			}
		})
	}
}


// Plain Resume retries the exact statement that raised the error. The handler
// repairs the divisor before retrying, so the assignment succeeds once.
func TestOnErrorResumeRetriesFaultingStatement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"result": runtime.Long(0),
		"handlerRuns": runtime.Long(0),
		"handlerError": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"result = 10 / divisor\n" +
			"GoTo Finished\n" +
			"Failed:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"handlerError = Err.Number\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the failed assignment after handler repair: %v", err)
	}
	for name, want := range map[string]int64{
		"result": 5, "handlerRuns": 1, "handlerError": 11, "divisor": 2,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || len(ctx.resumeState.retryContinuation) != 0 ||
		len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume left recovery state active: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Plain Resume must restore the lexical continuation when the failed
// statement is nested in a structured statement block.
func TestOnErrorResumeRetriesFaultingStatementInsideNestedIf(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"result": runtime.Long(0),
		"handlerRuns": runtime.Long(0),
		"handlerError": runtime.Long(0),
		"afterBlock": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"If True Then\n" +
			"  result = 10 / divisor\n" +
			"  afterBlock = afterBlock + 1\n" +
			"End If\n" +
			"GoTo Finished\n" +
			"Failed:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"handlerError = Err.Number\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the failed nested assignment: %v", err)
	}
	for name, want := range map[string]int64{
		"result": 5, "handlerRuns": 1, "handlerError": 11,
		"divisor": 2, "afterBlock": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || len(ctx.resumeState.retryContinuation) != 0 ||
		len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume left recovery state active: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Plain Resume must re-enter a With body with the original receiver restored.
// The failing member assignment is retried after the handler repairs its input;
// the remainder of the body must then run exactly once.
func TestOnErrorResumeRetriesFaultingStatementInsideWith(t *testing.T) {
	object := &withTestObject{values: map[string]runtime.Variant{
		"count": runtime.Long(0),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"receiver":    runtime.ObjectValue(object),
		"divisor":     runtime.Long(0),
		"afterBlock":  runtime.Long(0),
		"handlerRuns": runtime.Long(0),
		"handlerError": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"With receiver\n" +
			"  .Count = 10 / divisor\n" +
			"  afterBlock = afterBlock + 1\n" +
			"End With\n" +
			"GoTo Finished\n" +
			"Failed:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"handlerError = Err.Number\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the failed With member assignment: %v", err)
	}
	count, err := object.ReadMember("count")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := count.Float64(); valueErr != nil || got != 5 {
		t.Errorf("receiver.Count = %v (%v); want 5", count, valueErr)
	}
	for name, want := range map[string]int64{
		"divisor": 2, "afterBlock": 1, "handlerRuns": 1, "handlerError": 11,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.withStack) != 0 || len(ctx.withCellStack) != 0 {
		t.Fatalf("With receiver leaked: stack=%d cellStack=%d",
			len(ctx.withStack), len(ctx.withCellStack))
	}
	if ctx.resumeState.handlerActive || len(ctx.resumeState.retryContinuation) != 0 ||
		len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume left recovery state active: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// A plain Resume from a handler must retry the failed statement in the
// current For body without restarting or skipping the active iteration.
func TestOnErrorResumeRetriesFaultingStatementInsideFor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0), "result": runtime.Long(0), "i": runtime.Long(0),
		"bodyCount": runtime.Long(0), "tailCount": runtime.Long(0),
		"handlerRuns": runtime.Long(0), "handlerError": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"For i = 1 To 2\n" +
			"  bodyCount = bodyCount + 1\n" +
			"  result = result + 10 / divisor\n" +
			"  tailCount = tailCount + 1\n" +
			"Next i\n" +
			"GoTo Finished\n" +
			"Failed:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"handlerError = Err.Number\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the failed statement in the active For body: %v", err)
	}
	for name, want := range map[string]int64{
		"divisor": 2, "result": 10, "bodyCount": 2, "tailCount": 2,
		"handlerRuns": 1, "handlerError": 11, "i": 3,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.retryContinuation) != 0 || len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume left recovery/loop state active: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Plain Resume inside For Each must retry the failed body statement while
// preserving the current element and enumerator position.
func TestOnErrorResumeRetriesFaultingStatementInsideForEach(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"items": runtime.Array([]runtime.Variant{runtime.Long(1), runtime.Long(2)}),
		"item": runtime.Empty(), "divisor": runtime.Long(0), "result": runtime.Long(0),
		"bodyCount": runtime.Long(0), "tailCount": runtime.Long(0),
		"handlerRuns": runtime.Long(0), "handlerError": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"For Each item In items\n" +
			"  bodyCount = bodyCount + 1\n" +
			"  result = result + 10 / divisor\n" +
			"  tailCount = tailCount + 1\n" +
			"Next item\n" +
			"GoTo Finished\n" +
			"Failed:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"handlerError = Err.Number\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the failed statement in the active For Each body: %v", err)
	}
	for name, want := range map[string]int64{
		"divisor": 2, "result": 10, "bodyCount": 2, "tailCount": 2,
		"handlerRuns": 1, "handlerError": 11,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.retryContinuation) != 0 || len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume left recovery/loop state active: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Do-loop precondition and postcondition Resume semantics are part of the On Error protocol.

func TestOnErrorResumeRetriesDoPreConditionBeforeExecutingBody(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(1),
		"counter": runtime.Long(0),
		"result":  runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do While 10 / divisor > 5\n" +
			"counter = counter + 1\n" +
			"divisor = 0\n" +
			"Loop\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 10\n" +
			"Resume\n" +
			"Done:\n" +
			"result = counter",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("result = %v, %v; want 1 (Resume must retry the precondition before body execution)", value, valueErr)
	}
}

func TestOnErrorResumeNextSkipsDoAfterPreConditionFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(1),
		"counter": runtime.Long(0),
		"result":  runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do While 10 / divisor > 5\n" +
			"counter = counter + 1\n" +
			"divisor = 0\n" +
			"Loop\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"Resume Next\n" +
			"Done:\n" +
			"result = counter",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("result = %v, %v; want 1 (Resume Next must not execute another iteration)", value, valueErr)
	}
}

func TestOnErrorResumeRetriesDoPostConditionWithoutRepeatingBody(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"result":  runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do\n" +
			"counter = counter + 1\n" +
			"Loop Until 10 / divisor > 0\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:\n" +
			"result = counter",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("result = %v, %v; want 1 (body must not repeat during Resume)", value, valueErr)
	}
}

func TestOnErrorResumeNextSkipsDoPostConditionAndLeavesLoop(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"result":  runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"Do\n" +
			"counter = counter + 1\n" +
			"Loop Until 10 / divisor > 0\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"Resume Next\n" +
			"Done:\n" +
			"result = counter",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	value, err := ctx.Variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("result = %v, %v; want 1 (Resume Next must not start another iteration)", value, valueErr)
	}
}


// A plain Resume in a Do While body retries only the failing statement;
// it must not restart the iteration or repeat prior body side effects.
func TestOnErrorResumeRetriesFaultingStatementInsideDoWhile(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0), "counter": runtime.Long(0),
		"result": runtime.Long(0), "bodyCount": runtime.Long(0),
		"tailCount": runtime.Long(0), "handlerRuns": runtime.Long(0),
		"handlerError": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"Do While counter < 2\n" +
			"  counter = counter + 1\n" +
			"  bodyCount = bodyCount + 1\n" +
			"  result = result + 10 / divisor\n" +
			"  tailCount = tailCount + 1\n" +
			"Loop\n" +
			"GoTo Finished\n" +
			"Failed:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"handlerError = Err.Number\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the failed statement in the active Do While body: %v", err)
	}
	for name, want := range map[string]int64{
		"divisor": 2, "counter": 2, "result": 10, "bodyCount": 2,
		"tailCount": 2, "handlerRuns": 1, "handlerError": 11,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.retryContinuation) != 0 || len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume left recovery/loop state active: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// A body fault in a post-test Do Loop must resume at the failed statement;
// the postcondition is evaluated only after the retried body completes.
func TestOnErrorResumeRetriesFaultingStatementInsideDoUntil(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0), "counter": runtime.Long(0),
		"result": runtime.Long(0), "bodyCount": runtime.Long(0),
		"tailCount": runtime.Long(0), "handlerRuns": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"Do\n" +
			"  counter = counter + 1\n" +
			"  bodyCount = bodyCount + 1\n" +
			"  result = result + 10 / divisor\n" +
			"  tailCount = tailCount + 1\n" +
			"Loop Until counter >= 2\n" +
			"GoTo Finished\n" +
			"Failed:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the failed statement in the post-test Do Loop body: %v", err)
	}
	for name, want := range map[string]int64{
		"divisor": 2, "counter": 2, "result": 10, "bodyCount": 2,
		"tailCount": 2, "handlerRuns": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.retryContinuation) != 0 || len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume left recovery/loop state active: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// A pre-test Do Until condition is a retryable statement in its own right.
// Plain Resume must reevaluate that condition before entering the body.
func TestOnErrorResumeRetriesDoUntilPreConditionBeforeExecutingBody(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0), "counter": runtime.Long(0),
		"result": runtime.Long(0), "handlerRuns": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"Do Until 10 / divisor > 5\n" +
			"  counter = counter + 1\n" +
			"  divisor = 1\n" +
			"Loop\n" +
			"GoTo Finished\n" +
			"Failed:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"divisor = 10\n" +
			"Resume\n" +
			"Finished:\n" +
			"result = counter",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the Do Until precondition: %v", err)
	}
	for name, want := range map[string]int64{"counter": 1, "result": 1, "divisor": 1, "handlerRuns": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.retryContinuation) != 0 || len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume left recovery/loop state active: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}

// A post-test Do While condition fault must be retried without re-running
// the body that already completed before the condition was evaluated.
func TestOnErrorResumeRetriesDoWhilePostConditionWithoutRepeatingBody(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0), "counter": runtime.Long(0),
		"bodyCount": runtime.Long(0), "tailCount": runtime.Long(0),
		"handlerRuns": runtime.Long(0), "result": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"Do\n" +
			"  counter = counter + 1\n" +
			"  bodyCount = bodyCount + 1\n" +
			"  tailCount = tailCount + 1\n" +
			"  If counter = 2 Then divisor = -1\n" +
			"Loop While 10 / divisor > 0\n" +
			"GoTo Finished\n" +
			"Failed:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Finished:\n" +
			"result = counter",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the Do While postcondition: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 2, "bodyCount": 2, "tailCount": 2,
		"handlerRuns": 1, "divisor": -1, "result": 2,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.retryContinuation) != 0 || len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume left recovery/loop state active: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Resume Next after a post-test Do While condition fault skips the failed
// condition and exits the loop; it must not start another body iteration.
func TestOnErrorResumeNextSkipsDoWhilePostConditionAndLeavesLoop(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0), "counter": runtime.Long(0),
		"bodyCount": runtime.Long(0), "tailCount": runtime.Long(0),
		"handlerRuns": runtime.Long(0), "result": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"Do\n" +
			"  counter = counter + 1\n" +
			"  bodyCount = bodyCount + 1\n" +
			"  tailCount = tailCount + 1\n" +
			"Loop While 10 / divisor > 0\n" +
			"GoTo Finished\n" +
			"Failed:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"Resume Next\n" +
			"Finished:\n" +
			"result = counter",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should skip the failed Do While postcondition: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 1, "bodyCount": 1, "tailCount": 1,
		"handlerRuns": 1, "divisor": 0, "result": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.retryContinuation) != 0 || len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume Next left recovery/loop state active: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Resume Next after a post-test Do Until condition fault skips the failed
// condition and exits the loop; it must not start another body iteration.
func TestOnErrorResumeNextSkipsDoUntilPostConditionAndLeavesLoop(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0), "counter": runtime.Long(0),
		"bodyCount": runtime.Long(0), "tailCount": runtime.Long(0),
		"handlerRuns": runtime.Long(0), "result": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"Do\n" +
			"  counter = counter + 1\n" +
			"  bodyCount = bodyCount + 1\n" +
			"  tailCount = tailCount + 1\n" +
			"Loop Until 10 / divisor > 0\n" +
			"GoTo Finished\n" +
			"Failed:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"Resume Next\n" +
			"Finished:\n" +
			"result = counter",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should skip the failed Do Until postcondition: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 1, "bodyCount": 1, "tailCount": 1,
		"handlerRuns": 1, "divisor": 0, "result": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.retryContinuation) != 0 || len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume Next left recovery/loop state active: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Resume Next after a pre-test Do Until condition fault skips the condition
// and leaves the loop without executing its body.
func TestOnErrorResumeNextSkipsDoUntilPreConditionAndLeavesLoop(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0), "counter": runtime.Long(0),
		"bodyCount": runtime.Long(0), "handlerRuns": runtime.Long(0),
		"result": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"Do Until 10 / divisor > 0\n" +
			"  counter = counter + 1\n" +
			"  bodyCount = bodyCount + 1\n" +
			"Loop\n" +
			"GoTo Finished\n" +
			"Failed:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"Resume Next\n" +
			"Finished:\n" +
			"result = counter",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should skip the failed Do Until precondition: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 0, "bodyCount": 0, "handlerRuns": 1,
		"divisor": 0, "result": 0,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.retryContinuation) != 0 || len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume Next left recovery/loop state active: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Resume Next after a pre-test Do While condition fault skips the condition
// and leaves the loop without executing its body.
func TestOnErrorResumeNextSkipsDoWhilePreConditionAndLeavesLoop(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0), "counter": runtime.Long(0),
		"bodyCount": runtime.Long(0), "handlerRuns": runtime.Long(0),
		"result": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"Do While 10 / divisor > 0\n" +
			"  counter = counter + 1\n" +
			"  bodyCount = bodyCount + 1\n" +
			"Loop\n" +
			"GoTo Finished\n" +
			"Failed:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"Resume Next\n" +
			"Finished:\n" +
			"result = counter",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should skip the failed Do While precondition: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 0, "bodyCount": 0, "handlerRuns": 1,
		"divisor": 0, "result": 0,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v); want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.retryContinuation) != 0 || len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume Next left recovery/loop state active: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Resume retries a faulting Do Until precondition inside For Each without
// reacquiring or losing the active enumerator.
func TestOnErrorResumeRetriesDoUntilPreConditionInsideForEach(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	items := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(items),
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"Do Until 10 / divisor < 1\n" +
			"counter = counter + 1\n" +
			"divisor = 20\n" +
			"Loop\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the inner Do Until precondition and preserve For Each: %v", err)
	}
	for name, want := range map[string]int64{"counter": 1, "handlerCalls": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if items.calls != 1 {
		t.Fatalf("For Each enumerator factory called %d times; want 1", items.calls)
	}
	if ctx.resumeState.loopContinuation != nil || len(ctx.resumeState.retryContinuation) != 0 ||
		len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("successful nested Do Until recovery left stale continuation state: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Resume Next skips a faulting Do Until precondition inside For Each while
// retaining the enumerator and advancing to the next element.
func TestOnErrorResumeNextSkipsDoUntilPreConditionInsideForEach(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	items := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(items),
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
		"visited": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"visited = visited + item\n" +
			"Do Until 10 / divisor < 1\n" +
			"counter = counter + 1\n" +
			"Loop\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should skip the failed Do Until precondition and continue For Each: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 0, "handlerCalls": 2, "visited": 3,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if items.calls != 1 {
		t.Fatalf("For Each enumerator factory called %d times; want 1", items.calls)
	}
	if ctx.resumeState.loopContinuation != nil || len(ctx.resumeState.retryContinuation) != 0 ||
		len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume Next left stale loop/recovery continuation state: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Resume retries a failed Do Until postcondition inside For Each without
// repeating the body or restarting the collection enumerator.
func TestOnErrorResumeRetriesDoUntilPostConditionInsideForEach(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	items := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(items),
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
		"visited": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"visited = visited + item\n" +
			"Do\n" +
			"counter = counter + 1\n" +
			"Loop Until 10 / divisor > 0\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"divisor = 1\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the failed Do Until postcondition inside For Each: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 2, "handlerCalls": 1, "visited": 3,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if items.calls != 1 {
		t.Fatalf("For Each enumerator factory called %d times; want 1", items.calls)
	}
	if ctx.resumeState.loopContinuation != nil || len(ctx.resumeState.retryContinuation) != 0 ||
		len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("successful nested Do Until postcondition recovery left stale continuation state: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Resume Next skips a faulting Do Until postcondition inside For Each,
// completing the current element and continuing with the next one.
func TestOnErrorResumeNextSkipsDoUntilPostConditionInsideForEach(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	items := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(items),
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"handlerCalls": runtime.Long(0),
		"visited": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"visited = visited + item\n" +
			"Do\n" +
			"counter = counter + 1\n" +
			"Loop Until 10 / divisor > 0\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerCalls = handlerCalls + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should skip the failed Do Until postcondition and continue For Each: %v", err)
	}
	for name, want := range map[string]int64{
		"counter": 2, "handlerCalls": 2, "visited": 3,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if items.calls != 1 {
		t.Fatalf("For Each enumerator factory called %d times; want 1", items.calls)
	}
	if ctx.resumeState.loopContinuation != nil || len(ctx.resumeState.retryContinuation) != 0 ||
		len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume Next left stale loop/recovery continuation state: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Resume Label must discard a suspended For Each continuation and leave the
// collection loop entirely, rather than advancing to another element.
func TestOnErrorResumeLabelExitsForEachAndDiscardsEnumeratorContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	items := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(items),
		"counter": runtime.Long(0),
		"finished": runtime.Long(0),
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"counter = counter + 1\n" +
			"quotient = 10 / divisor\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"Resume Done\n" +
			"Done:\n" +
			"finished = finished + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume label should exit the active For Each: %v", err)
	}
	for name, want := range map[string]int64{"counter": 1, "finished": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if items.calls != 1 {
		t.Fatalf("For Each enumerator factory called %d times; want 1", items.calls)
	}
	if ctx.resumeState.loopContinuation != nil || len(ctx.resumeState.retryContinuation) != 0 ||
		len(ctx.resumeState.continuation) != 0 || len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("Resume label left stale continuation state: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Resume Label from a nested For Each body exits every active collection
// loop and discards both suspended enumerator continuations.
func TestOnErrorResumeLabelExitsNestedForEachLoops(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	outer := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	inner := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3)}}
	for name, value := range map[string]runtime.Variant{
		"outerItems": runtime.ObjectValue(outer),
		"innerItems": runtime.ObjectValue(inner),
		"outerCount": runtime.Long(0),
		"innerCount": runtime.Long(0),
		"finished": runtime.Long(0),
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	for _, name := range []string{"outerItem", "innerItem"} {
		if err := ctx.DeclareVariable(name, runtime.Empty()); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each outerItem In outerItems\n" +
			"outerCount = outerCount + 1\n" +
			"For Each innerItem In innerItems\n" +
			"innerCount = innerCount + 1\n" +
			"quotient = 10 / divisor\n" +
			"Next innerItem\n" +
			"Next outerItem\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"Resume Done\n" +
			"Done:\n" +
			"finished = finished + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume label should exit both nested For Each loops: %v", err)
	}
	for name, want := range map[string]int64{
		"outerCount": 1, "innerCount": 1, "finished": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if outer.calls != 1 || inner.calls != 1 {
		t.Fatalf("enumerator factories called outer=%d inner=%d; want 1 each", outer.calls, inner.calls)
	}
	if ctx.resumeState.loopContinuation != nil || len(ctx.resumeState.retryContinuation) != 0 ||
		len(ctx.resumeState.continuation) != 0 || len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("Resume label left stale continuation state: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Resume Label from a faulting GoSub abandons both its Return frame and the
// enclosing For Each continuation when the target is outside both constructs.
func TestOnErrorResumeLabelExitsForEachAndAbandonsGoSub(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	items := &testForEachCollection{values: []runtime.Variant{runtime.Long(1), runtime.Long(2)}}
	for name, value := range map[string]runtime.Variant{
		"items": runtime.ObjectValue(items),
		"visited": runtime.Long(0),
		"result": runtime.Long(0),
		"finished": runtime.Long(0),
		"divisor": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.DeclareVariable("item", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"For Each item In items\n" +
			"visited = visited + 1\n" +
			"GoSub Worker\n" +
			"Next item\n" +
			"GoTo Done\n" +
			"Worker:\n" +
			"result = result + 10 / divisor\n" +
			"Return\n" +
			"Handler:\n" +
			"Resume Done\n" +
			"Done:\n" +
			"finished = finished + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume label should abandon GoSub and For Each: %v", err)
	}
	for name, want := range map[string]int64{"visited": 1, "result": 0, "finished": 1} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if items.calls != 1 {
		t.Fatalf("enumerator factory called %d times; want 1", items.calls)
	}
	if len(ctx.resumeState.goSubFrames) != 0 || ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.retryContinuation) != 0 || len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume label left stale GoSub/loop continuation state: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Resume Next after an error inside a GoSub must continue in the GoSub
// statement stream; Return must then restore the suspended caller cursor.
func TestOnErrorResumeNextContinuesGoSubAndReturnsToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"workerAfter": runtime.Long(0),
		"callerAfter": runtime.Long(0),
		"finished":    runtime.Long(0),
		"handlerRuns": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub Worker\n" +
			"callerAfter = callerAfter + 1\n" +
			"GoTo Done\n" +
			"Worker:\n" +
			"missingInWorker = 1\n" +
			"workerAfter = workerAfter + 1\n" +
			"Return\n" +
			"Handler:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"Resume Next\n" +
			"Done:\n" +
			"finished = finished + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should continue the GoSub and Return to its caller: %v", err)
	}
	for name, want := range map[string]int64{
		"workerAfter": 1,
		"callerAfter": 1,
		"handlerRuns": 1,
		"finished":    1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("GoSub return frames leaked after Resume Next: %+v", ctx.resumeState.goSubFrames)
	}
	if ctx.resumeState.handlerActive || len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 || ctx.resumeState.loopContinuation != nil {
		t.Fatalf("Resume Next left stale recovery state: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Resume (without Next) retries the faulting statement in the borrowed GoSub
// stream. The GoSub Return continuation must survive handler dispatch and
// restore the caller's exact statement cursor after the retry succeeds.
func TestOnErrorResumeRetriesFaultInsideGoSubAndReturnsToCaller(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor":      runtime.Long(0),
		"workerBefore": runtime.Long(0),
		"workerAfter":  runtime.Long(0),
		"callerAfter":  runtime.Long(0),
		"handlerRuns":  runtime.Long(0),
		"handlerError": runtime.Long(0),
		"errorAfter":   runtime.Long(-1),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub Worker\n" +
			"callerAfter = callerAfter + 1\n" +
			"GoTo Done\n" +
			"Worker:\n" +
			"workerBefore = workerBefore + 1\n" +
			"workerAfter = workerAfter + 10 / divisor\n" +
			"Return\n" +
			"Handler:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"handlerError = Err.Number\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Done:\n" +
			"errorAfter = Err.Number",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the failed GoSub statement: %v", err)
	}
	for name, want := range map[string]int64{
		"workerBefore": 1,
		"workerAfter":  5,
		"callerAfter":  1,
		"handlerRuns":  1,
		"handlerError": 11,
		"errorAfter":   0,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if name == "workerAfter" {
			// VBA's / operator returns Double, even for an integral quotient.
			if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
				t.Errorf("%s = %v, %v; want numeric value %d", name, value, valueErr, want)
			}
			continue
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.resumeState.goSubFrames) != 0 || ctx.resumeState.handlerActive ||
		len(ctx.resumeState.continuation) != 0 || len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil {
		t.Fatalf("Resume left stale procedure recovery state: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Resume Next from a fault in a nested GoSub must preserve both Return
// continuations: first return to the outer worker, then to the original caller.
func TestOnErrorResumeNextContinuesNestedGoSubs(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outerBefore": runtime.Long(0),
		"outerAfter":  runtime.Long(0),
		"innerAfter":  runtime.Long(0),
		"callerAfter": runtime.Long(0),
		"handlerRuns": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub OuterWorker\n" +
			"callerAfter = callerAfter + 1\n" +
			"GoTo Done\n" +
			"OuterWorker:\n" +
			"outerBefore = outerBefore + 1\n" +
			"GoSub InnerWorker\n" +
			"outerAfter = outerAfter + 1\n" +
			"Return\n" +
			"InnerWorker:\n" +
			"missingInInnerWorker = 1\n" +
			"innerAfter = innerAfter + 1\n" +
			"Return\n" +
			"Handler:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should unwind nested GoSub calls in order: %v", err)
	}
	for name, want := range map[string]int64{
		"outerBefore": 1,
		"outerAfter":  1,
		"innerAfter":  1,
		"callerAfter": 1,
		"handlerRuns": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("nested GoSub frames leaked: %+v", ctx.resumeState.goSubFrames)
	}
	if ctx.resumeState.handlerActive || len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 || ctx.resumeState.loopContinuation != nil {
		t.Fatalf("nested Resume Next left stale recovery state: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Err.Clear resets the public Err object, but it does not end the active
// error-handler invocation or permit that same handler to re-enter.
func TestErrClearDoesNotRearmActiveErrorHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("handlerRuns", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"missingBeforeHandler = 1\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"Err.Clear\n" +
			"missingInsideHandler = 2\n" +
			"Done:",
	)
	err := ctx.Execute(program)
	if !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("second error in active handler = %v, want ErrUnknownIdentifier", err)
	}
	value, resolveErr := ctx.Resolve("handlerRuns")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("handlerRuns = %v, %v; want 1 (Err.Clear must not re-enter handler)", value, valueErr)
	}
	if !ctx.resumeState.handlerActive {
		t.Fatal("handler should remain active after Err.Clear and an unhandled handler error")
	}
	if ctx.resumeState.errorLabel != "Handler" {
		t.Fatalf("configured handler label = %q, want Handler", ctx.resumeState.errorLabel)
	}
}


// Err.Clear only resets Err's public fields; Resume Next must still consume
// the saved fault location and continue the suspended nested statement stream.
func TestErrClearPreservesActiveResumeNextContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"before": runtime.Long(0),
		"after": runtime.Long(0),
		"finished": runtime.Long(0),
		"capturedNumber": runtime.Long(-1),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"before = before + 1\n" +
			"If True Then\n" +
			"Err.Raise 789, \"Nested.Block\", \"nested failure\"\n" +
			"after = after + 1\n" +
			"End If\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"capturedNumber = Err.Number\n" +
			"Err.Clear\n" +
			"Resume Next\n" +
			"Done:\n" +
			"finished = finished + 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Err.Clear must not destroy the pending Resume Next continuation: %v", err)
	}
	for name, want := range map[string]int64{
		"before": 1, "after": 1, "finished": 1, "capturedNumber": 789,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.errState.number != 0 || ctx.errState.description != "" ||
		ctx.errState.source != "" {
		t.Fatalf("Err.Clear/Resume Next should leave public Err fields clear: %+v", ctx.errState)
	}
	if ctx.resumeState.handlerActive || len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 || ctx.resumeState.loopContinuation != nil {
		t.Fatalf("Resume Next left stale recovery state after Err.Clear: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Err.Clear must not discard Resume's saved retry target. The original failing
// statement is retried with the handler's corrected input, without replaying
// side effects that occurred before the fault.
func TestErrClearPreservesResumeRetryContinuation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
		"before": runtime.Long(0),
		"after": runtime.Long(0),
		"handlerRuns": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"before = before + 1\n" +
			"quotient = 12 / divisor\n" +
			"after = after + 1\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"capturedNumber = Err.Number\n" +
			"divisor = 3\n" +
			"Err.Clear\n" +
			"Resume\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Err.Clear must preserve Resume retry target: %v", err)
	}
	for name, want := range map[string]int64{
		"before": 1,
		"quotient": 4,
		"after": 1,
		"handlerRuns": 1,
		"capturedNumber": 11,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if name == "quotient" {
			// VBA's / operator produces Double even when the quotient is integral.
			if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
				t.Errorf("%s = %v, %v; want numeric value %d", name, value, valueErr, want)
			}
			continue
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.errState.number != 0 || ctx.errState.description != "" ||
		ctx.errState.source != "" {
		t.Fatalf("Err.Clear/Resume should leave public Err fields clear: %+v", ctx.errState)
	}
	if ctx.resumeState.handlerActive || len(ctx.resumeState.retryContinuation) != 0 ||
		len(ctx.resumeState.continuation) != 0 || ctx.resumeState.loopContinuation != nil {
		t.Fatalf("Resume left stale recovery state after Err.Clear: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Resume Label from a nested GoSub must abandon only the inner GoSub frame
// when the target is still inside the outer GoSub, preserving its Return
// address so execution can finish the outer routine and return to its caller.
func TestOnErrorResumeLabelUnwindsInnerGoSubAndRestoresOuterReturn(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outerBefore": runtime.Long(0),
		"innerAfter": runtime.Long(0),
		"outerAfter": runtime.Long(0),
		"callerAfter": runtime.Long(0),
		"handlerRuns": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub OuterWorker\n" +
			"callerAfter = callerAfter + 1\n" +
			"GoTo Done\n" +
			"OuterWorker:\n" +
			"outerBefore = outerBefore + 1\n" +
			"GoSub InnerWorker\n" +
			"OuterContinue:\n" +
			"outerAfter = outerAfter + 1\n" +
			"Return\n" +
			"InnerWorker:\n" +
			"missingInInnerWorker = 1\n" +
			"innerAfter = innerAfter + 1\n" +
			"Return\n" +
			"Handler:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"Resume OuterContinue\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume label should unwind inner GoSub and return through outer GoSub: %v", err)
	}
	for name, want := range map[string]int64{
		"outerBefore": 1,
		"innerAfter": 0,
		"outerAfter": 1,
		"callerAfter": 1,
		"handlerRuns": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if len(ctx.resumeState.goSubFrames) != 0 || ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.continuation) != 0 || len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("Resume label left stale continuation state: %+v", ctx.resumeState)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("handler should be inactive after Resume label")
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Err.Clear inside a handler must preserve Resume Next's continuation even
// when the fault occurred in the innermost of multiple active GoSubs.
func TestErrClearPreservesResumeNextAcrossNestedGoSubs(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outerBefore": runtime.Long(0),
		"outerAfter": runtime.Long(0),
		"innerBefore": runtime.Long(0),
		"innerAfter": runtime.Long(0),
		"callerAfter": runtime.Long(0),
		"handlerRuns": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub OuterWorker\n" +
			"callerAfter = callerAfter + 1\n" +
			"GoTo Done\n" +
			"OuterWorker:\n" +
			"outerBefore = outerBefore + 1\n" +
			"GoSub InnerWorker\n" +
			"outerAfter = outerAfter + 1\n" +
			"Return\n" +
			"InnerWorker:\n" +
			"innerBefore = innerBefore + 1\n" +
			"Err.Raise 796, \"Nested.GoSub\", \"inner GoSub failure\"\n" +
			"innerAfter = innerAfter + 1\n" +
			"Return\n" +
			"Handler:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"capturedNumber = Err.Number\n" +
			"Err.Clear\n" +
			"Resume Next\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Err.Clear must preserve nested GoSub Resume Next: %v", err)
	}
	for name, want := range map[string]int64{
		"outerBefore": 1,
		"outerAfter": 1,
		"innerBefore": 1,
		"innerAfter": 1,
		"callerAfter": 1,
		"handlerRuns": 1,
		"capturedNumber": 796,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.errState.number != 0 || ctx.errState.description != "" ||
		ctx.errState.source != "" {
		t.Fatalf("Err.Clear/Resume Next left public Err fields populated: %+v", ctx.errState)
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil ||
		ctx.resumeState.handlerActive {
		t.Fatalf("nested GoSub recovery state leaked: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// Err.Clear must clear the public Err object without consuming the saved
// GoSub/continuation snapshot needed by Resume <label>.
func TestErrClearPreservesResumeLabelAcrossNestedGoSubs(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"outerBefore": runtime.Long(0),
		"outerAfter": runtime.Long(0),
		"innerBefore": runtime.Long(0),
		"innerAfter": runtime.Long(0),
		"callerAfter": runtime.Long(0),
		"handlerRuns": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
		"recoveryRuns": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"GoSub OuterWorker\n" +
			"callerAfter = callerAfter + 1\n" +
			"GoTo Done\n" +
			"OuterWorker:\n" +
			"outerBefore = outerBefore + 1\n" +
			"GoSub InnerWorker\n" +
			"OuterContinue:\n" +
			"outerAfter = outerAfter + 1\n" +
			"Return\n" +
			"InnerWorker:\n" +
			"innerBefore = innerBefore + 1\n" +
			"Err.Raise 797, \"Nested.GoSub.ResumeLabel\", \"inner GoSub failure\"\n" +
			"innerAfter = innerAfter + 1\n" +
			"Return\n" +
			"Handler:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"capturedNumber = Err.Number\n" +
			"Err.Clear\n" +
			"Resume Recovery\n" +
			"Recovery:\n" +
			"recoveryRuns = recoveryRuns + 1\n" +
			"Return\n" +
			"Done:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Err.Clear must preserve nested GoSub Resume label: %v", err)
	}
	for name, want := range map[string]int64{
		"outerBefore": 1,
		"outerAfter": 1,
		"innerBefore": 1,
		"innerAfter": 0,
		"callerAfter": 1,
		"handlerRuns": 1,
		"capturedNumber": 797,
		"recoveryRuns": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.errState.number != 0 || ctx.errState.description != "" ||
		ctx.errState.source != "" {
		t.Fatalf("Err.Clear/Resume label left public Err fields populated: %+v", ctx.errState)
	}
	if len(ctx.resumeState.goSubFrames) != 0 ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		ctx.resumeState.loopContinuation != nil ||
		ctx.resumeState.handlerActive {
		t.Fatalf("nested GoSub Resume label state leaked: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// TestOnErrorResumeRetriesFaultingStatementInsideWhile verifies that bare
// Resume retries the exact failing statement in an active pre-test While
// loop, without replaying earlier body effects or losing the loop continuation.
func TestOnErrorResumeRetriesFaultingStatementInsideWhile(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"result": runtime.Long(0),
		"bodyCount": runtime.Long(0),
		"tailCount": runtime.Long(0),
		"handlerRuns": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"While counter < 2\n" +
			"  counter = counter + 1\n" +
			"  bodyCount = bodyCount + 1\n" +
			"  result = result + 10 / divisor\n" +
			"  tailCount = tailCount + 1\n" +
			"Wend\n" +
			"GoTo Finished\n" +
			"Failed:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"capturedNumber = Err.Number\n" +
			"divisor = 2\n" +
			"Resume\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume should retry the failing statement in the active While body: %v", err)
	}
	for name, want := range map[string]int64{
		"divisor": 2,
		"counter": 2,
		"result": 10,
		"bodyCount": 2,
		"tailCount": 2,
		"handlerRuns": 1,
		"capturedNumber": 11,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if name == "result" {
			// VBA's floating-point division operator promotes the expression
			// to Double, including when the recovered result is an integer.
			if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
				t.Errorf("%s = %v, %v; want numeric value %d", name, value, valueErr, want)
			}
			continue
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.retryContinuation) != 0 || len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("Resume left recovery/loop state active: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// TestOnErrorResumeNextSkipsFaultingStatementInsideWhile verifies that
// Resume Next skips only the failed body statement and retains the active
// While/Wend continuation for the following statements and iterations.
func TestOnErrorResumeNextSkipsFaultingStatementInsideWhile(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"counter": runtime.Long(0),
		"prefixCount": runtime.Long(0),
		"faultResult": runtime.Long(0),
		"tailTotal": runtime.Long(0),
		"handlerRuns": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error GoTo Failed\n" +
			"While counter < 3\n" +
			"  counter = counter + 1\n" +
			"  prefixCount = prefixCount + 1\n" +
			"  faultResult = faultResult + 10 / divisor\n" +
			"  tailTotal = tailTotal + counter\n" +
			"Wend\n" +
			"GoTo Finished\n" +
			"Failed:\n" +
			"handlerRuns = handlerRuns + 1\n" +
			"capturedNumber = Err.Number\n" +
			"divisor = 2\n" +
			"Resume Next\n" +
			"Finished:",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Resume Next should skip only the failed While body statement: %v", err)
	}
	for name, want := range map[string]int64{
		"divisor": 2,
		"counter": 3,
		"prefixCount": 3,
		"faultResult": 10,
		"tailTotal": 6,
		"handlerRuns": 1,
		"capturedNumber": 11,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if name == "faultResult" {
			// The expression contains VBA's floating-point division operator,
			// so a successful assignment may promote the destination value to
			// Double even when its numeric result is zero.
			if got, valueErr := value.Float64(); valueErr != nil || got != float64(want) {
				t.Errorf("%s = %v, %v; want numeric value %d", name, value, valueErr, want)
			}
			continue
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive || ctx.resumeState.loopContinuation != nil ||
		len(ctx.resumeState.retryContinuation) != 0 || len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("Resume Next left recovery/loop state active: %+v", ctx.resumeState)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution frame leaked: executeDepth=%d callDepth=%d callStack=%#v",
			ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
}


// ---- Consolidated error-handler regression tests ----
// ---- Consolidated from internal/interpreter/recursive_byref_error_propagation_test.go ----

// Every recursive activation mutates the same ByRef cell. The deepest
// activation then raises an unhandled error; caller Resume Next must receive
// it without rolling back any completed mutation from the recursive chain.
func TestRecursiveByRefMutationsSurviveForwardedErrorAndCallerResumeNext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "RecursiveByRefErrorPropagation",
		Declarations: []ast.Declaration{
			procedure("IncrementRecursive", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"value = value + 1\n"+
					"If depth > 1 Then IncrementRecursive value, depth - 1\n"+
					"If depth = 1 Then Err.Raise 5, \"recursive.worker\", \"deepest activation failed\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"value": runtime.Long(0),
		"afterCall": runtime.Long(int32(-1)),
		"capturedNumber": runtime.Long(0),
		"capturedSource": runtime.String(""),
		"capturedDescription": runtime.String(""),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n"+
			"IncrementRecursive value, 3\n"+
			"capturedNumber = Err.Number\n"+
			"capturedSource = Err.Source\n"+
			"capturedDescription = Err.Description\n"+
			"afterCall = value\n"+
			"continued = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should handle the recursive error: %v", err)
	}

	for name, want := range map[string]int64{
		"value": 3,
		"afterCall": 3,
		"capturedNumber": 5,
		"continued": 1,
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
		"capturedSource": "recursive.worker",
		"capturedDescription": "deepest activation failed",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 5, "deepest activation failed", "recursive.worker")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after recursive error")
	}
}


// ---- Consolidated from internal/interpreter/recursive_callee_err_erl_propagation_test.go ----

func TestErrErlPreservesDeepestCalleeLineAcrossRecursiveFrames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveCalleeErrErl",
		Declarations: []ast.Declaration{
			procedure("RaiseOnNumberedLeafLine", ast.SubProcedure, nil, nil,
				"100 Err.Raise 751, \"recursive.leaf\", \"deepest activation failure\""),
			procedure("WalkRecursiveErrErl", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal,
			}}, nil,
				"On Error GoTo Failed\n"+
					"If depth > 1 Then WalkRecursiveErrErl depth - 1\n"+
					"If depth = 1 Then On Error GoTo 0\n"+
					"GoSub Worker\n"+
					"afterGoSub = afterGoSub + 1\n"+
					"GoTo Finished\n"+
					"Worker:\n"+
					"200 RaiseOnNumberedLeafLine\n"+
					"workerTail = workerTail + 1\n"+
					"Return\n"+
					"Failed:\n"+
					"observedDepth = depth\n"+
					"observedErl = Err.Erl\n"+
					"observedNumber = Err.Number\n"+
					"Resume Next\n"+
					"Finished:\n"+
					"completed = completed + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"observedDepth": runtime.Long(0),
		"observedErl": runtime.Long(0),
		"observedNumber": runtime.Long(0),
		"afterGoSub": runtime.Long(0),
		"workerTail": runtime.Long(0),
		"completed": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	if err := ctx.Execute(parseStatementsForContext("WalkRecursiveErrErl 3")); err != nil {
		t.Fatalf("execute recursive Err.Erl propagation: %v", err)
	}
	for name, want := range map[string]int64{
		"observedDepth":  3,
		"observedErl":    100,
		"observedNumber": 751,
		"afterGoSub":     2,
		"workerTail":     2,
		"completed":      2,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
	if ctx.resumeState.handlerActive ||
		len(ctx.resumeState.continuation) != 0 ||
		len(ctx.resumeState.retryContinuation) != 0 ||
		len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatalf("recursive error recovery state leaked: %+v", ctx.resumeState)
	}
}


// ---- Consolidated from internal/interpreter/recursive_duplicate_byref_error_unwind_test.go ----

// Two ByRef parameters alias the same caller cell at every recursive level.
// Writes through either formal must remain visible through the other formal
// and through the caller, even when the deepest activation raises an error.
func TestRecursiveDuplicateByRefAliasesRemainSharedAcrossErrorUnwind(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "RecursiveDuplicateByRefAlias",
		Declarations: []ast.Declaration{
			procedure("MutateAliasedRecursive", ast.SubProcedure, []*ast.Parameter{
				{Name: "left", Type: longType, Passing: ast.ByRef},
				{Name: "right", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"left = left + 1\n"+
					"right = right + 10\n"+
					"observedAlias = left\n"+
					"If depth > 1 Then MutateAliasedRecursive left, right, depth - 1\n"+
					"If depth = 1 Then Err.Raise 6, \"alias.deepest\", \"aliased recursive failure\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"value": runtime.Long(0),
		"observedAlias": runtime.Long(int32(-1)),
		"afterCall": runtime.Long(int32(-1)),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error Resume Next\n"+
			"MutateAliasedRecursive value, value, 3\n"+
			"afterCall = value\n"+
			"continued = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should receive deepest alias error: %v", err)
	}
	for name, want := range map[string]int64{
		"value": 33,
		"observedAlias": 33,
		"afterCall": 33,
		"continued": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 6, "aliased recursive failure", "alias.deepest")
	assertProcedureFrameRestored(t, ctx)
}


// ---- Consolidated from internal/interpreter/recursive_err_clear_handler_scope_test.go ----

// Err is shared across recursive activations, but each activation's enabled
// handler remains local. A child may clear Err and resume without disabling
// the parent's handler.
func TestRecursiveErrClearDoesNotDisableParentErrorHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveErrClear",
		Declarations: []ast.Declaration{
			procedure("RecurseClearAndRaise", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil,
				"On Error GoTo Failed\n"+
					"If depth > 1 Then RecurseClearAndRaise depth - 1\n"+
					"Err.Raise 730 + depth, \"recursive.clear\", \"activation failure\"\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handledCount = handledCount + 1\n"+
					"lastNumber = Err.Number\n"+
					"Err.Clear\n"+
					"Resume Next"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"handledCount": runtime.Long(0),
		"lastNumber": runtime.Long(0),
		"observedErr": runtime.Long(int32(-1)),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RecurseClearAndRaise 3\nobservedErr = Err.Number")); err != nil {
		t.Fatalf("recursive Err.Clear and handler restoration: %v", err)
	}
	for name, want := range map[string]int64{
		"handledCount": 3,
		"lastNumber": 733,
		"observedErr": 0,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


// ---- Consolidated from internal/interpreter/recursive_error_handler_frame_test.go ----

// Every recursive activation installs its own error handler. After a child
// handles its error and returns, the parent must still have its original
// handler enabled for the parent's independent failure.
func TestRecursiveProcedureActivationsKeepErrorHandlersIsolated(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveErrorHandlerFrames",
		Declarations: []ast.Declaration{
			procedure("RecurseAndRaise", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil,
				"On Error GoTo Failed\n"+
					"If depth > 1 Then RecurseAndRaise depth - 1\n"+
					"Err.Raise 720 + depth, \"recursive.source\", \"failure at this activation\"\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handledCount = handledCount + 1\n"+
					"lastNumber = Err.Number\n"+
					"Resume Next"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"handledCount": runtime.Long(0),
		"lastNumber": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("RecurseAndRaise 3")); err != nil {
		t.Fatalf("recursive procedure should handle each activation's error: %v", err)
	}
	for name, want := range map[string]int64{
		"handledCount": 3,
		"lastNumber": 723,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


// ---- Consolidated from internal/interpreter/recursive_handler_secondary_raise_test.go ----

// Every recursive activation has an independent enabled handler. The deepest
// activation raises a primary error; each handler raises a new error in turn.
// The next parent activation must catch that new error exactly once, until the
// outermost activation propagates the final error to the host.
func TestRecursiveHandlersEscalateSecondaryErrorsOneActivationAtATime(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "RecursiveHandlerSecondaryRaise",
		Declarations: []ast.Declaration{
			procedure("RecurseAndEscalate", ast.SubProcedure, []*ast.Parameter{{
				Name: "depth",
				Type: &ast.TypeReference{Name: "Long"},
				Passing: ast.ByVal,
			}}, nil,
				"On Error GoTo Failed\n"+
					"beforeChild = beforeChild + 1\n"+
					"If depth > 1 Then RecurseAndEscalate depth - 1\n"+
					"If depth = 1 Then Err.Raise 740, \"deepest.origin\", \"primary recursive failure\"\n"+
					"Exit Sub\n"+
					"Failed:\n"+
					"handlerCount = handlerCount + 1\n"+
					"lastHandlerDepth = depth\n"+
					"handlerTail = handlerTail + 1\n"+
					"Err.Raise 750 + depth, \"handler.depth\", \"secondary failure from activation\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"beforeChild": runtime.Long(0),
		"handlerCount": runtime.Long(0),
		"lastHandlerDepth": runtime.Long(0),
		"handlerTail": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	err := ctx.Execute(parseStatementsForContext("RecurseAndEscalate 3"))
	if err == nil {
		count, _ := ctx.Resolve("handlerCount")
		depth, _ := ctx.Resolve("lastHandlerDepth")
		t.Fatalf("outermost activation swallowed its handler's secondary error: handlerCount=%v lastHandlerDepth=%v Err=%#v",
			count, depth, ctx.errState)
	}
	var runtimeErr *runtime.RuntimeError
	if !errors.As(err, &runtimeErr) {
		t.Fatalf("Execute error = %T %v, want RuntimeError", err, err)
	}
	if runtimeErr.Number != 753 || runtimeErr.Source != "handler.depth" ||
		runtimeErr.Description != "secondary failure from activation" {
		t.Fatalf("propagated error = %#v; want outermost secondary error 753", runtimeErr)
	}

	for name, want := range map[string]int64{
		"beforeChild": 3,
		"handlerCount": 3,
		"lastHandlerDepth": 3,
		"handlerTail": 3,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	if ctx.errState.number != 753 || ctx.errState.source != "handler.depth" ||
		ctx.errState.description != "secondary failure from activation" {
		t.Fatalf("Err state = %#v; want final recursive handler error 753", ctx.errState)
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("recursive handler activation leaked after final propagation")
	}
	assertProcedureFrameRestoredWithoutHandler(t, ctx)
}


// ---- Consolidated from internal/interpreter/recursive_mixed_byref_temporary_error_test.go ----

// Parenthesized actual arguments force a temporary even when the formal is
// ByRef. Across recursion, the first formal must keep the caller alias while
// each second formal receives a fresh value copy; a deepest error must not
// merge those temporary writes back into caller storage.
func TestRecursiveMixedByRefAndParenthesizedByRefTemporaryStayIsolatedOnError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "RecursiveMixedByRefTemporaryIsolation",
		Declarations: []ast.Declaration{
			procedure("MutateMixedRecursive", ast.SubProcedure, []*ast.Parameter{
				{Name: "shared", Type: longType, Passing: ast.ByRef},
				{Name: "temporary", Type: longType, Passing: ast.ByRef},
				{Name: "depth", Type: longType, Passing: ast.ByVal},
			}, nil,
				"shared = shared + 1\n"+
					"temporary = temporary + 10\n"+
					"lastTemporary = temporary\n"+
					"If depth > 1 Then MutateMixedRecursive shared, (temporary), depth - 1\n"+
					"If depth = 1 Then Err.Raise 7, \"mixed.alias.deepest\", \"recursive temporary boundary\""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register recursive procedure: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"value": runtime.Long(0),
		"lastTemporary": runtime.Long(int32(-1)),
		"afterCall": runtime.Long(int32(-1)),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	program := parseStatementsForContext(
		"On Error Resume Next\n"+
			"MutateMixedRecursive value, (value), 3\n"+
			"afterCall = value\n"+
			"continued = 1",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("caller Resume Next should receive deepest recursive error: %v", err)
	}
	for name, want := range map[string]int64{
		"value": 3,
		"lastTemporary": 30,
		"afterCall": 3,
		"continued": 1,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	assertErrMetadata(t, ctx, 7, "recursive temporary boundary", "mixed.alias.deepest")
	assertProcedureFrameRestored(t, ctx)
	if ctx.resumeState.handlerActive {
		t.Fatal("caller Resume Next handler state leaked after recursive unwind")
	}
}
