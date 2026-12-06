package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestExecutionFrameOwnsStatementStreamAndGoSubStack(t *testing.T) {
	statements := []ast.Statement{
		&ast.LabelStatement{Name: "Entry"},
		&ast.LabelStatement{Name: "Worker"},
	}
	inherited := []goSubReturnFrame{{pc: 17}}
	frame := newExecutionFrame(statements, inherited, nil)

	statements[0] = &ast.LabelStatement{Name: "Replaced"}
	inherited[0].pc = 99
	inherited = append(inherited, goSubReturnFrame{pc: 100})

	if got := frame.statements[0].(*ast.LabelStatement).Name; got != "Entry" {
		t.Fatalf("frame statement changed with caller slice: %q", got)
	}
	if got := frame.goSubReturnStack[0].pc; got != 17 {
		t.Fatalf("frame GoSub stack changed with caller slice: %d", got)
	}
	if len(frame.goSubReturnStack) != 1 {
		t.Fatalf("frame GoSub stack length = %d, want 1", len(frame.goSubReturnStack))
	}
}

func TestExecutionFrameIndexesItsOwnCaseInsensitiveLabels(t *testing.T) {
	frame := newExecutionFrame([]ast.Statement{
		&ast.LabelStatement{Name: "Start"},
		&ast.LabelStatement{Name: "Worker"},
	}, nil, nil)
	if err := frame.indexLabels(); err != nil {
		t.Fatalf("index labels: %v", err)
	}
	if got := frame.labels["worker"]; got != 1 {
		t.Fatalf("worker label index = %d, want 1", got)
	}
	if _, ok := frame.labels["start"]; !ok {
		t.Fatal("label lookup should be case-insensitive")
	}
}

func TestExecutionFrameRejectsDuplicateLabels(t *testing.T) {
	frame := newExecutionFrame([]ast.Statement{
		&ast.LabelStatement{Name: "Again"},
		&ast.LabelStatement{Name: "AGAIN"},
	}, nil, nil)
	if err := frame.indexLabels(); err == nil {
		t.Fatal("expected duplicate label error")
	}
}

func TestExecutionFrameOwnsProcedureRecoveryStateReference(t *testing.T) {
	state := &resumeExecutionState{index: 4}
	frame := newExecutionFrame(nil, nil, state)

	if frame.resumeState != state {
		t.Fatal("execution frame must retain the procedure recovery state supplied at construction")
	}
	frame.resumeState.index = 9
	if state.index != 9 {
		t.Fatalf("recovery state index = %d, want shared procedure state value 9", state.index)
	}
}
