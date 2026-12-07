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
	withCell := &variable{}
	ctx.resumeState.withCellStack = []*variable{withCell}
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
	if len(ctx.resumeState.withCellStack) != 1 || ctx.resumeState.withCellStack[0] != withCell {
		t.Fatal("invalid Resume label consumed the saved With receiver cell stack")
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
	ctx.resumeState.withCellStack = []*variable{{}}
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


func TestResumeExecutionStateTakeRecoveryTransfersOneShotPayloadAtomically(t *testing.T) {
	statement := ast.Statement(&ast.LabelStatement{Name: "Pending"})
	cell := &variable{}
	loopCalled := false
	state := resumeExecutionState{
		resumeNext:        true,
		errorLabel:        "Handler",
		handlerActive:     true,
		index:             9,
		continuation:      []ast.Statement{statement},
		retryContinuation: []ast.Statement{statement},
		loopContinuation: func(bool, *goSubFrameCursor) error {
			loopCalled = true
			return nil
		},
		goSubFrames: []goSubReturnFrame{{
			statements: []ast.Statement{statement},
			labels:     map[string]int{"worker": 0},
			pc:         1,
		}},
		withStack:     []runtime.Variant{runtime.Long(42)},
		withCellStack: []*variable{cell},
	}

	recovery := state.takeRecovery()
	if len(recovery.continuation) != 1 || len(recovery.retryContinuation) != 1 ||
		recovery.loopContinuation == nil || len(recovery.goSubFrames) != 1 ||
		len(recovery.withStack) != 1 || len(recovery.withCellStack) != 1 {
		t.Fatalf("recovery snapshot lost pending state: %+v", recovery)
	}
	if recovery.index != 9 || recovery.goSubFrames[0].labels["worker"] != 0 ||
		recovery.goSubFrames[0].pc != 1 || recovery.withCellStack[0] != cell {
		t.Fatalf("recovery snapshot lost cursor metadata: %+v", recovery)
	}
	if len(state.continuation) != 0 || len(state.retryContinuation) != 0 ||
		state.loopContinuation != nil || len(state.goSubFrames) != 0 ||
		len(state.withStack) != 0 || len(state.withCellStack) != 0 {
		t.Fatalf("source retained one-shot recovery payload: %+v", state)
	}
	if !state.resumeNext || state.errorLabel != "Handler" ||
		!state.handlerActive || state.index != 9 {
		t.Fatalf("taking recovery changed procedure policy: %+v", state)
	}
	if err := recovery.loopContinuation(false, &goSubFrameCursor{}); err != nil {
		t.Fatalf("invoke transferred loop continuation: %v", err)
	}
	if !loopCalled {
		t.Fatal("transferred loop continuation was not preserved")
	}
}
