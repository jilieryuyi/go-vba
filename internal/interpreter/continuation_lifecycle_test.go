package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestResumeContinuationErrorCloneOwnsRecoverySnapshots(t *testing.T) {
	cause := errors.New("nested failure")
	remainingStatement := &ast.BlockStatement{}
	retryStatement := &ast.BlockStatement{}
	goSubStatement := &ast.BlockStatement{}
	cell := &variable{}

	original := &resumeContinuationError{
		cause:     cause,
		line:      42,
		remaining: []ast.Statement{remainingStatement},
		retry:     []ast.Statement{retryStatement},
		goSubFrames: []goSubReturnFrame{{
			statements: []ast.Statement{goSubStatement},
			labels:     map[string]int{"return": 7},
			pc:         8,
		}},
		withCellStack: []*variable{cell},
	}

	cloned := original.clone()
	if cloned == original {
		t.Fatal("clone returned the original continuation")
	}
	if cloned.cause != cause || cloned.line != original.line {
		t.Fatal("clone did not preserve immutable error metadata")
	}
	if cloned.remaining[0] != original.remaining[0] {
		t.Fatal("clone should preserve immutable AST node identity")
	}

	cloned.remaining[0] = retryStatement
	if original.remaining[0] != remainingStatement {
		t.Fatal("remaining statement slice aliases the original")
	}
	cloned.retry[0] = remainingStatement
	if original.retry[0] != retryStatement {
		t.Fatal("retry statement slice aliases the original")
	}
	cloned.goSubFrames[0].statements[0] = remainingStatement
	if original.goSubFrames[0].statements[0] != goSubStatement {
		t.Fatal("GoSub statement slice aliases the original")
	}
	cloned.goSubFrames[0].labels["return"] = 99
	if original.goSubFrames[0].labels["return"] != 7 {
		t.Fatal("GoSub label map aliases the original")
	}
	cloned.goSubFrames[0].pc = 123
	if original.goSubFrames[0].pc != 8 {
		t.Fatal("GoSub program counter changed through the cloned frame")
	}
	cloned.withCellStack[0] = nil
	if original.withCellStack[0] != cell {
		t.Fatal("With cell stack aliases the original")
	}

}

func TestResumeContinuationErrorCloneHandlesNilReceiver(t *testing.T) {
	var continuation *resumeContinuationError
	if continuation.clone() != nil {
		t.Fatal("nil continuation clone must remain nil")
	}
}
