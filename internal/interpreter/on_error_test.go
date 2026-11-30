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
	if !ctx.resumeNext {
		t.Fatal("Resume Next mode should remain disabled")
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
