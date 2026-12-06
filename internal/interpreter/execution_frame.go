package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

// executionFrame is the owner of one Execute invocation's control-flow state.
// A nested Execute receives a distinct frame rather than sharing a PC or label
// namespace with its caller.
// goSubFrameCursor is an explicit, scoped handoff for a suspended GoSub stack.
// Continuation callbacks share the cursor so nested replay updates the remaining
// return frames instead of repeatedly reusing an obsolete snapshot.
type goSubFrameCursor struct {
	frames []goSubReturnFrame
}

type executionFrame struct {
	statements       []ast.Statement
	labels           map[string]int
	pc               int
	goSubReturnStack []goSubReturnFrame
	resumeState       *resumeExecutionState
}

// cloneStatementSlice isolates the mutable slice backing array while keeping\n// AST nodes shared. Parsed AST nodes are treated as immutable during execution.\nfunc cloneStatementSlice(statements []ast.Statement) []ast.Statement {\n\tif len(statements) == 0 {\n\t\treturn nil\n\t}\n\tcloned := make([]ast.Statement, len(statements))\n\tcopy(cloned, statements)\n\treturn cloned\n}\n\nfunc cloneGoSubReturnFrames(frames []goSubReturnFrame) []goSubReturnFrame {
	if len(frames) == 0 {
		return nil
	}
	cloned := make([]goSubReturnFrame, len(frames))
	for index, frame := range frames {
		cloned[index] = goSubReturnFrame{
			statements: cloneStatementSlice(frame.statements),
			labels:     cloneStatementLabels(frame.labels),
			pc:         frame.pc,
		}
	}
	return cloned
}

func newExecutionFrame(statements []ast.Statement, inheritedGoSubFrames []goSubReturnFrame, resumeState *resumeExecutionState) *executionFrame {
	return &executionFrame{
		statements:       cloneStatementSlice(statements),
		labels:           make(map[string]int),
		goSubReturnStack: cloneGoSubReturnFrames(inheritedGoSubFrames),
		resumeState:       resumeState,
	}
}

func (f *executionFrame) indexLabels() error {
	if f == nil {
		return fmt.Errorf("nil VBA execution frame")
	}
	for index, statement := range f.statements {
		label, ok := statement.(*ast.LabelStatement)
		if !ok || label == nil {
			continue
		}
		key := strings.ToLower(label.Name)
		if _, exists := f.labels[key]; exists {
			return fmt.Errorf("duplicate label %q", label.Name)
		}
		f.labels[key] = index
	}
	return nil
}
