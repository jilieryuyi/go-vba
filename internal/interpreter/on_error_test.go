package interpreter

import (
	"errors"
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
	if ctx.resumeNext {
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

func TestResumeStatementIsParsedButNotExecutedWithoutLabelHandler(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	statements := parseStatementsForContext("Resume Next")
	if err := ctx.Execute(statements); !errors.Is(err, ErrUnsupportedStatement) {
		t.Fatalf("Resume Next error = %v, want unsupported statement", err)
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
	if ctx.handlerActive {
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
	if ctx.handlerActive {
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
	if ctx.handlerActive {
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
	if ctx.resumeNext {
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
	if !ctx.resumeNext {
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

func TestCallerResumeNextAndByRefStorageSurviveFailingNestedProcedure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("counter", runtime.Long(30)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("afterCall", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{Name: "ByRefFailureRecovery", Declarations: []ast.Declaration{
		procedure("IncrementThenFail", ast.SubProcedure, []*ast.Parameter{
			{Name: "target", Passing: ast.ByRef, Type: &ast.TypeReference{Name: "Long"}},
		}, nil, "target = target + 1\nErr.Raise 513, \"ByRefFailureRecovery\", \"child failed\""),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	initial, err := ctx.Variables.Get("counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := initial.Int64(); got != 30 {
		t.Fatalf("counter before call = %d, want 30", got)
	}
	statements := parseStatementsForContext("On Error Resume Next\nIncrementThenFail counter\nafterCall = Err.Number\ncounter = counter + 10")
	if err := ctx.Execute(statements); err != nil {
		t.Fatalf("caller Resume Next should recover from child failure: %v", err)
	}
	counter, err := ctx.Variables.Get("counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := counter.Int64(); got != 41 {
		t.Fatalf("ByRef storage after failing child and caller continuation = %d, want 41", got)
	}
	errorNumber, err := ctx.Variables.Get("afterCall")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := errorNumber.Int64(); got != 513 {
		t.Fatalf("Err.Number observed by caller = %d, want 513", got)
	}
	if !ctx.resumeNext {
		t.Fatal("caller Resume Next state should remain active after child returns")
	}
	if ctx.handlerActive {
		t.Fatal("callee error handler state leaked into caller")
	}
	if len(ctx.callStack) != 0 {
		t.Fatalf("call stack leaked after handled child failure: %+v", ctx.callStack)
	}
}
