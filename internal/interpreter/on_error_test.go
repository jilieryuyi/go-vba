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
	value, _ := got.Int64()
	if value != 5 {
		divisor, _ := ctx.Variables.Get("divisor")
		quotient, _ := ctx.Variables.Get("quotient")
		d, _ := divisor.Int64()
		q, _ := quotient.Int64()
		manualErr := ctx.Execute(parseStatementsForContext("quotient = 10 / divisor"))
		quotient, _ = ctx.Variables.Get("quotient")
		qAfterManual, _ := quotient.Int64()
		t.Fatalf("result = %d, want 5 (divisor=%d quotient=%d manualRetry=%d err=%v resumeIndex=%d handlerActive=%t)", value, d, q, qAfterManual, manualErr, ctx.resumeIndex, ctx.handlerActive)
	}
}
