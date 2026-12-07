package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestResumeLoopStatementTailHonorsResumeNextAndRunsOnDone(t *testing.T) {
	ctx := &EvaluationContext{}
	doneCalls := 0
	err := ctx.resumeLoopStatementTail(
		[]ast.Statement{&ast.ExitStatement{Target: ast.ExitFor}},
		[]ast.Statement{&ast.LabelStatement{Name: "Remaining"}},
		true,
		&goSubFrameCursor{},
		ast.ExitFor,
		nil,
		func() error {
			doneCalls++
			return nil
		},
	)
	if err != nil {
		t.Fatalf("resume remaining loop tail: %v", err)
	}
	if doneCalls != 1 {
		t.Fatalf("onDone calls = %d, want 1", doneCalls)
	}
}

func TestResumeLoopStatementTailConsumesMatchingExit(t *testing.T) {
	ctx := &EvaluationContext{}
	exitCalls := 0
	doneCalls := 0
	err := ctx.resumeLoopStatementTail(
		[]ast.Statement{&ast.ExitStatement{Target: ast.ExitFor}},
		nil,
		false,
		&goSubFrameCursor{},
		ast.ExitFor,
		func() error {
			exitCalls++
			return nil
		},
		func() error {
			doneCalls++
			return nil
		},
	)
	if err != nil {
		t.Fatalf("resume loop tail with Exit For: %v", err)
	}
	if exitCalls != 1 {
		t.Fatalf("onExit calls = %d, want 1", exitCalls)
	}
	if doneCalls != 0 {
		t.Fatalf("onDone calls = %d, want 0", doneCalls)
	}
}
