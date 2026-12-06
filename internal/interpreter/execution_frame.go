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

func cloneGoSubReturnFrames(frames []goSubReturnFrame) []goSubReturnFrame {
	if len(frames) == 0 {
		return nil
	}
	cloned := make([]goSubReturnFrame, len(frames))
	for index, frame := range frames {
		cloned[index] = goSubReturnFrame{
			statements: append([]ast.Statement(nil), frame.statements...),
			labels:     cloneStatementLabels(frame.labels),
			pc:         frame.pc,
		}
	}
	return cloned
}

func newExecutionFrame(statements []ast.Statement, inheritedGoSubFrames []goSubReturnFrame, resumeState *resumeExecutionState) *executionFrame {
	return &executionFrame{
		statements:       append([]ast.Statement(nil), statements...),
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
