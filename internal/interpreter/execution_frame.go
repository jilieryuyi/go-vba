package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

// executionFrame is the owner of one Execute invocation's control-flow state.
// A nested Execute receives a distinct frame rather than sharing a PC or label
// namespace with its caller.
type executionFrame struct {
	statements       []ast.Statement
	labels           map[string]int
	pc               int
	goSubReturnStack []goSubReturnFrame
	resumeState       *resumeExecutionState
}

func newExecutionFrame(statements []ast.Statement, inheritedGoSubFrames []goSubReturnFrame, resumeState *resumeExecutionState) *executionFrame {
	return &executionFrame{
		statements:       append([]ast.Statement(nil), statements...),
		labels:           make(map[string]int),
		goSubReturnStack: append([]goSubReturnFrame(nil), inheritedGoSubFrames...),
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
