package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestInvalidResumeLabelPreservesPendingRecoveryState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.resumeState.handlerActive = true
	ctx.resumeState.index = 0

	pending := ast.Statement(&ast.OnErrorStatement{Mode: ast.OnErrorResumeNext})
	ctx.resumeState.continuation = []ast.Statement{pending}
	ctx.resumeState.retryContinuation = []ast.Statement{pending}
	ctx.resumeState.goSubFrames = []goSubReturnFrame{{statements: []ast.Statement{pending}, labels: map[string]int{"worker": 0}, pc: 1}}
	ctx.resumeState.withStack = []runtime.Variant{runtime.Long(42)}
	loopContinuationCalled := false
	ctx.resumeState.loopContinuation = func(bool, *goSubFrameCursor) error {
		loopContinuationCalled = true
		return nil
	}

	err := ctx.Execute(parseStatementsForContext("Resume MissingRecoveryTarget"))
	if err == nil || !strings.Contains(err.Error(), "resume label not found") {
		t.Fatalf("Execute error = %v, want missing Resume label error", err)
	}
	if len(ctx.resumeState.continuation) != 1 || ctx.resumeState.continuation[0] != pending {
		t.Fatal("invalid Resume label consumed the nested Resume Next continuation")
	}
	if len(ctx.resumeState.retryContinuation) != 1 || ctx.resumeState.retryContinuation[0] != pending {
		t.Fatal("invalid Resume label consumed the nested retry continuation")
	}
	if ctx.resumeState.loopContinuation == nil {
		t.Fatal("invalid Resume label consumed the active loop continuation")
	}
	if loopContinuationCalled {
		t.Fatal("invalid Resume label executed the pending loop continuation")
	}
	if len(ctx.resumeState.goSubFrames) != 1 || ctx.resumeState.goSubFrames[0].pc != 1 {
		t.Fatal("invalid Resume label consumed the suspended GoSub return frame")
	}
	if len(ctx.resumeState.withStack) != 1 {
		 t.Fatal("invalid Resume label consumed the saved With receiver stack")
	}
}

func TestValidResumeLabelDiscardsPendingLoopRecoveryState(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.resumeState.handlerActive = true
	ctx.resumeState.index = 0

	pending := ast.Statement(&ast.OnErrorStatement{Mode: ast.OnErrorResumeNext})
	ctx.resumeState.continuation = []ast.Statement{pending}
	ctx.resumeState.retryContinuation = []ast.Statement{pending}
	ctx.resumeState.goSubFrames = []goSubReturnFrame{{statements: []ast.Statement{pending}, labels: map[string]int{"worker": 0}, pc: 1}}
	ctx.resumeState.withStack = []runtime.Variant{runtime.Long(42)}
	loopContinuationCalled := false
	ctx.resumeState.loopContinuation = func(bool, *goSubFrameCursor) error {
		loopContinuationCalled = true
		return nil
	}

	if err := ctx.Execute(parseStatementsForContext("Resume RecoveryComplete\nRecoveryComplete:")); err != nil {
		t.Fatalf("Resume to a valid label: %v", err)
	}
	if len(ctx.resumeState.continuation) != 0 {
		t.Fatalf("Resume label retained %d nested continuation statements", len(ctx.resumeState.continuation))
	}
	if len(ctx.resumeState.retryContinuation) != 0 {
		t.Fatalf("Resume label retained %d retry continuation statements", len(ctx.resumeState.retryContinuation))
	}
	if ctx.resumeState.loopContinuation != nil {
		t.Fatal("Resume label retained a pending loop continuation")
	}
	if loopContinuationCalled {
		t.Fatal("Resume label executed a loop continuation instead of jumping to its target")
	}
	if ctx.resumeState.handlerActive {
		t.Fatal("successful Resume label left the error handler active")
	}
	if len(ctx.resumeState.goSubFrames) != 0 {
		t.Fatal("successful Resume label retained suspended GoSub return frames")
	}
	if len(ctx.resumeState.withStack) != 0 {
		t.Fatal("successful Resume label retained saved With receivers")
	}
}
