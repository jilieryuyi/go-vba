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
	cloned.withCellStack[0] = nil
	if original.withCellStack[0] != cell {
		t.Fatal("With cell stack aliases the original")
	}

	// AST nodes themselves are intentionally shared: execution treats parsed
	// syntax nodes as immutable, while only the owning slices are snapshotted.
	if cloned.remaining[0] != retryStatement {
		t.Fatal("unexpected AST node identity change")
	}
}

func TestResumeContinuationErrorCloneHandlesNilReceiver(t *testing.T) {
	var continuation *resumeContinuationError
	if continuation.clone() != nil {
		t.Fatal("nil continuation clone must remain nil")
	}
}
