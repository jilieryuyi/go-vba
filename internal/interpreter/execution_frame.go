package interpreter

import (
	"fmt"
	"strconv"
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
	// swappedScope reports that this frame is currently running a GoSub
	// target's statement stream borrowed from an enclosing procedure frame.
	// The frame's lexical body is suspended on goSubReturnStack; its pc and
	// labels describe the borrowed stream instead.
	swappedScope bool
}

// cloneStatementSlice isolates the mutable slice backing array while keeping
// AST nodes shared. Parsed AST nodes are treated as immutable during execution.
func cloneStatementSlice(statements []ast.Statement) []ast.Statement {
	if len(statements) == 0 {
		return nil
	}
	cloned := make([]ast.Statement, len(statements))
	copy(cloned, statements)
	return cloned
}

func cloneGoSubReturnFrames(frames []goSubReturnFrame) []goSubReturnFrame {
	if len(frames) == 0 {
		return nil
	}
	cloned := make([]goSubReturnFrame, len(frames))
	for index, frame := range frames {
		cloned[index] = goSubReturnFrame{
			statements:   cloneStatementSlice(frame.statements),
			labels:       cloneStatementLabels(frame.labels),
			pc:           frame.pc,
			swappedScope: frame.swappedScope,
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
		key := statementLabelKey(label.Name)
		if _, exists := f.labels[key]; exists {
			return fmt.Errorf("duplicate label %q", label.Name)
		}
		f.labels[key] = index
	}
	return nil
}

// nestedBranchTarget locates a label inside a lexical statement block owned
// by a top-level statement. It returns the remaining statement stream from
// immediately after the label through the end of the containing procedure
// block. If/Select conditions and selectors are bypassed when entering a
// nested block, as required by MS-VBAL statement-block transfer semantics.
func nestedBranchTarget(statements []ast.Statement, label string) (int, []ast.Statement, bool) {
	key := statementLabelKey(label)
	for index, statement := range statements {
		var bodies [][]ast.Statement
		switch node := statement.(type) {
		case *ast.IfStatement:
			if node != nil {
				for _, branch := range node.Branches {
					if branch != nil {
						bodies = append(bodies, branch.Body)
					}
				}
				bodies = append(bodies, node.ElseBody)
			}
		case *ast.SelectStatement:
			if node != nil {
				for _, clause := range node.Cases {
					if clause != nil {
						bodies = append(bodies, clause.Body)
					}
				}
			}
		case *ast.BlockStatement:
			if node != nil {
				bodies = append(bodies, node.Statements)
			}
		}
		for _, body := range bodies {
			if tail, found := statementBlockTailAtLabel(body, key); found {
				return index, append(tail, statements[index+1:]...), true
			}
		}
	}
	return 0, nil, false
}

// statementBlockTailAtLabel returns the remaining statements after a nested
// label, preserving the tails of every enclosing lexical statement block.
func statementBlockTailAtLabel(statements []ast.Statement, key string) ([]ast.Statement, bool) {
	for index, statement := range statements {
		if label, ok := statement.(*ast.LabelStatement); ok && label != nil &&
			statementLabelKey(label.Name) == key {
			return cloneStatementSlice(statements[index+1:]), true
		}
		var bodies [][]ast.Statement
		switch node := statement.(type) {
		case *ast.IfStatement:
			if node != nil {
				for _, branch := range node.Branches {
					if branch != nil {
						bodies = append(bodies, branch.Body)
					}
				}
				bodies = append(bodies, node.ElseBody)
			}
		case *ast.SelectStatement:
			if node != nil {
				for _, clause := range node.Cases {
					if clause != nil {
						bodies = append(bodies, clause.Body)
					}
				}
			}
		case *ast.BlockStatement:
			if node != nil {
				bodies = append(bodies, node.Statements)
			}
		}
		for _, body := range bodies {
			if tail, found := statementBlockTailAtLabel(body, key); found {
				return append(tail, statements[index+1:]...), true
			}
		}
	}
	return nil, false
}

// spliceStatementTail replaces the statement that owns a nested target
// with the target's remaining lexical statement stream. Executing the flattened
// stream in the owning frame preserves GoSub Return addresses and resumes the
// enclosing procedure after the containing statement block completes.
func spliceStatementTail(statements []ast.Statement, index int, tail []ast.Statement) []ast.Statement {
	if index < 0 {
		return cloneStatementSlice(statements)
	}
	if index > len(statements) {
		index = len(statements)
	}
	result := make([]ast.Statement, 0, index+len(tail))
	result = append(result, statements[:index]...)
	result = append(result, tail...)
	return result
}

// takeRecovery transfers the suspended recovery payload out of a procedure
// activation as one operation. Error policy, handler status, and the fault
// index remain on the activation; only one-shot continuation data is cleared.
func (s *resumeExecutionState) takeRecovery() resumeExecutionState {
	if s == nil {
		return resumeExecutionState{}
	}
	recovery := resumeExecutionState{
		index:             s.index,
		continuation:      s.continuation,
		retryContinuation: s.retryContinuation,
		loopContinuation: s.loopContinuation,
		goSubFrames:       s.goSubFrames,
		withStack:         s.withStack,
		withCellStack:     s.withCellStack,
	}
	s.continuation = nil
	s.retryContinuation = nil
	s.loopContinuation = nil
	s.goSubFrames = nil
	s.withStack = nil
	s.withCellStack = nil
	return recovery
}


// statementLabelKey gives numeric labels value identity (so 10 and 010
// resolve to the same statement) while VBA identifier labels remain
// case-insensitive.
func statementLabelKey(name string) string {
	if name != "" {
		numeric := true
		for _, char := range name {
			if char < '0' || char > '9' {
				numeric = false
				break
			}
		}
		if numeric {
			if value, err := strconv.ParseInt(name, 10, 64); err == nil {
				return "#" + strconv.FormatInt(value, 10)
			}
		}
	}
	return strings.ToLower(name)
}
