package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestInvalidResumeLabelPreservesPendingRecoveryState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.handlerActive = true
	ctx.resumeIndex = 0

	pending := ast.Statement(&ast.OnErrorStatement{Mode: ast.OnErrorResumeNext})
	ctx.resumeContinuation = []ast.Statement{pending}
	ctx.resumeRetryContinuation = []ast.Statement{pending}
	loopContinuationCalled := false
	ctx.resumeLoopContinuation = func(bool) error {
		loopContinuationCalled = true
		return nil
	}

	err := ctx.Execute(parseStatementsForContext("Resume MissingRecoveryTarget"))
	if err == nil || !strings.Contains(err.Error(), "resume label not found") {
		t.Fatalf("Execute error = %v, want missing Resume label error", err)
	}
	if len(ctx.resumeContinuation) != 1 || ctx.resumeContinuation[0] != pending {
		t.Fatal("invalid Resume label consumed the nested Resume Next continuation")
	}
	if len(ctx.resumeRetryContinuation) != 1 || ctx.resumeRetryContinuation[0] != pending {
		t.Fatal("invalid Resume label consumed the nested retry continuation")
	}
	if ctx.resumeLoopContinuation == nil {
		t.Fatal("invalid Resume label consumed the active loop continuation")
	}
	if loopContinuationCalled {
		t.Fatal("invalid Resume label executed the pending loop continuation")
	}
}

func TestValidResumeLabelDiscardsPendingLoopRecoveryState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.handlerActive = true
	ctx.resumeIndex = 0

	pending := ast.Statement(&ast.OnErrorStatement{Mode: ast.OnErrorResumeNext})
	ctx.resumeContinuation = []ast.Statement{pending}
	ctx.resumeRetryContinuation = []ast.Statement{pending}
	loopContinuationCalled := false
	ctx.resumeLoopContinuation = func(bool) error {
		loopContinuationCalled = true
		return nil
	}

	if err := ctx.Execute(parseStatementsForContext("Resume RecoveryComplete\nRecoveryComplete:")); err != nil {
		t.Fatalf("Resume to a valid label: %v", err)
	}
	if len(ctx.resumeContinuation) != 0 {
		t.Fatalf("Resume label retained %d nested continuation statements", len(ctx.resumeContinuation))
	}
	if len(ctx.resumeRetryContinuation) != 0 {
		t.Fatalf("Resume label retained %d retry continuation statements", len(ctx.resumeRetryContinuation))
	}
	if ctx.resumeLoopContinuation != nil {
		t.Fatal("Resume label retained a pending loop continuation")
	}
	if loopContinuationCalled {
		t.Fatal("Resume label executed a loop continuation instead of jumping to its target")
	}
	if ctx.handlerActive {
		t.Fatal("successful Resume label left the error handler active")
	}
}
