package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/token"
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
	// procedureStatements/procedureLabels preserve the original procedure-wide
	// label namespace while an error handler or GoSub rewrites the active stream.
	// Named Resume targets are resolved against this immutable entry snapshot.
	procedureStatements []ast.Statement
	procedureLabels map[string]int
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

// goSubFramesAtResumeLabel drops the GoSub activation whose suspended return
// address is exactly the requested Resume label. The enclosing GoSub frames
// remain active, so a subsequent Return still reaches the correct caller.
func goSubFramesAtResumeLabel(frames []goSubReturnFrame, label string) []goSubReturnFrame {
	key := statementLabelKey(label)
	for index := len(frames) - 1; index >= 0; index-- {
		frame := frames[index]
		target, ok := frame.labels[key]
		if !ok {
			// Nested lexical labels resume at the owning top-level statement.
			target, _, ok = nestedBranchTarget(frame.statements, label)
		}
		if ok && frame.pc == target {
			return cloneGoSubReturnFrames(frames[:index])
		}
	}
	return cloneGoSubReturnFrames(frames)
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
	// Never leave a stale executable label index behind when re-indexing a
	// mutated statement stream fails validation.
	f.labels = nil
	// MS-VBAL requires labels to be unique across the procedure's complete
	// lexical statement-block tree, not merely within the current flat stream.
	// Keep the executable top-level index separate: nested labels are resolved
	// with their owning statement block by nestedBranchTarget.
	seen := make(map[string]string)
	var validate func([]ast.Statement) error
	validate = func(statements []ast.Statement) error {
		for _, statement := range statements {
			if label, ok := statement.(*ast.LabelStatement); ok && label != nil {
				key := statementLabelKey(label.Name)
				if previous, exists := seen[key]; exists {
					return fmt.Errorf("duplicate label %q (already defined as %q)", label.Name, previous)
				}
				seen[key] = label.Name
			}
			for _, body := range nestedStatementBodies(statement) {
				if err := validate(body); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := validate(f.statements); err != nil {
		return err
	}
	f.labels = make(map[string]int)
	for index, statement := range f.statements {
		label, ok := statement.(*ast.LabelStatement)
		if !ok || label == nil {
			continue
		}
		f.labels[statementLabelKey(label.Name)] = index
	}
	return nil
}


// validateProcedureLabelTargets enforces the MS-VBAL static requirement
// that each GoTo, GoSub, On...GoTo, and On...GoSub destination has exactly
// one matching label in the containing procedure. indexLabels has already
// rejected duplicate definitions across the complete lexical statement tree,
// so this pass only needs to reject missing targets.
func validateProcedureLabelTargets(statements []ast.Statement) error {
	var visit func([]ast.Statement) error
	visit = func(current []ast.Statement) error {
		for _, statement := range current {
			switch node := statement.(type) {
			case *ast.GoToStatement:
				if node != nil && !statementLabelExists(statements, node.Label) {
					return fmt.Errorf("goto label not found: %s", node.Label)
				}
			case *ast.GoSubStatement:
				if node != nil && !statementLabelExists(statements, node.Label) {
					return fmt.Errorf("gosub label not found: %s", node.Label)
				}
			case *ast.OnBranchStatement:
				if node != nil {
					kind := "goto"
					if node.GoSub {
						kind = "gosub"
					}
					for _, label := range node.Labels {
						if !statementLabelExists(statements, label) {
							return fmt.Errorf("%s label not found: %s", kind, label)
						}
					}
				}
			case *ast.OnErrorStatement:
				if node != nil && node.Mode == ast.OnErrorGoToLabel &&
					!statementLabelExists(statements, node.Label) {
					return fmt.Errorf("error-handler label not found: %s", node.Label)
				}
			// Named Resume targets are checked after normal completion, not in
			// this preflight pass: a reachable inactive Resume must raise VBA
			// error 20 before any label lookup.
			}
			for _, body := range nestedStatementBodies(statement) {
				if err := visit(body); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visit(statements)
}

// validateProcedureResumeLabelTargets checks named Resume destinations only
// after a statement stream completes normally. A reachable Resume must first
// enforce its runtime active-error precondition (VBA error 20); deferring this
// static completeness check preserves that precedence while still rejecting
// missing labels in unreachable Resume statements.
func validateProcedureResumeLabelTargets(statements []ast.Statement) error {
	var visit func([]ast.Statement) error
	visit = func(current []ast.Statement) error {
		for _, statement := range current {
			if node, ok := statement.(*ast.ResumeStatement); ok && node != nil &&
				node.Mode == ast.ResumeLabel && !statementLabelExists(statements, node.Label) {
				return fmt.Errorf("resume label not found: %s", node.Label)
			}
			for _, body := range nestedStatementBodies(statement) {
				if err := visit(body); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visit(statements)
}

func statementLabelExists(statements []ast.Statement, label string) bool {
	key := statementLabelKey(label)
	for _, statement := range statements {
		if definition, ok := statement.(*ast.LabelStatement); ok && definition != nil &&
			statementLabelKey(definition.Name) == key {
			return true
		}
		for _, body := range nestedStatementBodies(statement) {
			if statementLabelExists(body, label) {
				return true
			}
		}
	}
	return false
}

// nestedStatementBodies enumerates every lexical statement block represented
// by the AST. Keep this traversal centralized so label validation cannot
// silently omit a newly supported structured statement.
func nestedStatementBodies(statement ast.Statement) [][]ast.Statement {
	switch node := statement.(type) {
	case *ast.IfStatement:
		if node == nil {
			return nil
		}
		bodies := make([][]ast.Statement, 0, len(node.Branches)+1)
		for _, branch := range node.Branches {
			if branch != nil {
				bodies = append(bodies, branch.Body)
			}
		}
		return append(bodies, node.ElseBody)
	case *ast.SelectStatement:
		if node == nil {
			return nil
		}
		bodies := make([][]ast.Statement, 0, len(node.Cases))
		for _, clause := range node.Cases {
			if clause != nil {
				bodies = append(bodies, clause.Body)
			}
		}
		return bodies
	case *ast.ForStatement:
		if node != nil {
			return [][]ast.Statement{node.Body}
		}
	case *ast.ForEachStatement:
		if node != nil {
			return [][]ast.Statement{node.Body}
		}
	case *ast.DoStatement:
		if node != nil {
			return [][]ast.Statement{node.Body}
		}
	case *ast.WhileStatement:
		if node != nil {
			return [][]ast.Statement{node.Body}
		}
	case *ast.WithStatement:
		if node != nil {
			return [][]ast.Statement{node.Body}
		}
	case *ast.BlockStatement:
		if node != nil {
			return [][]ast.Statement{node.Statements}
		}
	}
	return nil
}

// statefulBranchTarget describes a label nested in a construct whose runtime
// state cannot be reconstructed by splicing its body into the procedure stream.
// ownerIndex identifies the top-level statement to suspend; path records the
// lexical route from that statement to the block containing the label.
type statefulBranchTarget struct {
	ownerIndex int
	owner      ast.Statement
	path       []ast.Statement
	body       []ast.Statement
	labelIndex int
}

// findStatefulBranchTarget resolves labels inside loop and With bodies without
// pretending those bodies are ordinary blocks. The result is metadata only:
// callers must enter the owner through a construct-aware continuation, not
// flatten the returned body into an executionFrame.
func findStatefulBranchTarget(statements []ast.Statement, label string) (statefulBranchTarget, bool) {
	key := statementLabelKey(label)
	var walk func([]ast.Statement, int, ast.Statement, []ast.Statement) (statefulBranchTarget, bool)
	walk = func(current []ast.Statement, rootIndex int, owner ast.Statement, path []ast.Statement) (statefulBranchTarget, bool) {
		for index, statement := range current {
			if candidate, ok := statement.(*ast.LabelStatement); ok && candidate != nil && owner != nil && statementLabelKey(candidate.Name) == key {
				return statefulBranchTarget{ownerIndex: rootIndex, owner: owner, path: append([]ast.Statement(nil), path...), body: cloneStatementSlice(current), labelIndex: index}, true
			}
			for _, body := range nestedStatementBodies(statement) {
				nextOwner := owner
				if nextOwner == nil && isStatefulStatementBlock(statement) {
					nextOwner = statement
				}
				nextPath := append(append([]ast.Statement(nil), path...), statement)
				if found, ok := walk(body, rootIndex, nextOwner, nextPath); ok {
					return found, true
				}
			}
		}
		return statefulBranchTarget{}, false
	}
	for index, statement := range statements {
		if found, ok := walk([]ast.Statement{statement}, index, nil, nil); ok {
			return found, true
		}
	}
	return statefulBranchTarget{}, false
}

func isStatefulStatementBlock(statement ast.Statement) bool {
	switch statement.(type) {
	case *ast.ForStatement, *ast.ForEachStatement, *ast.DoStatement, *ast.WhileStatement, *ast.WithStatement:
		return true
	default:
		return false
	}
}

// nestedBranchTarget locates a label inside a lexical statement block owned
// by a top-level statement. It returns the remaining statement stream from
// immediately after the label through the end of the containing procedure
// block. If/Select conditions and selectors are bypassed when entering a
// nested block, as required by MS-VBAL statement-block transfer semantics.
func nestedBranchTarget(statements []ast.Statement, label string) (int, []ast.Statement, bool) {
	key := statementLabelKey(label)
	var walk func([]ast.Statement) ([]ast.Statement, bool)
	walk = func(current []ast.Statement) ([]ast.Statement, bool) {
		for index, statement := range current {
			if definition, ok := statement.(*ast.LabelStatement); ok && definition != nil &&
				statementLabelKey(definition.Name) == key {
				return cloneStatementSlice(current[index+1:]), true
			}
			// Stateful owners (For/For Each/Do/While/With) must be
			// resolved by findStatefulBranchTarget. Flattening one here
			// bypasses its initializer/iterator/condition semantics and, for
			// For and For Each, loses the synthetic error-92 boundary used by
			// GoSub and Resume transfers.
			if isStatefulStatementBlock(statement) {
				continue
			}
			for _, body := range nestedStatementBodies(statement) {
				if tail, found := walk(body); found {
					// Preserve the lexical tail after each ordinary nested
					// statement, then let the caller append the procedure tail.
					return append(tail, cloneStatementSlice(current[index+1:])...), true
				}
			}
		}
		return nil, false
	}
	for rootIndex, statement := range statements {
		if tail, found := walk([]ast.Statement{statement}); found {
			return rootIndex, append(tail, cloneStatementSlice(statements[rootIndex+1:])...), true
		}
	}
	return 0, nil, false
}

// statefulLoopBodyTailAtLabel returns the loop-body continuation after a
// procedure-level GoTo enters a stateful loop. Unlike the ordinary branch
// helper, it keeps nested With statements intact so their receiver is
// evaluated and pushed for the duration of the transferred body.

// procedureGoSubStatefulTargetTail preserves the stateful owner of a
// procedure-level GoSub target. Entering a For/For Each body skips
// initialization, so the synthetic tail must reach every implicit Next
// boundary and raise VBA error 92 before any caller restoration is attempted.
func procedureGoSubStatefulTargetTail(target statefulBranchTarget, label string, restoreCallerAfterBoundary bool) ([]ast.Statement, bool) {
	if target.owner == nil {
		return nil, false
	}
	// Keep the outermost stateful owner. The recursive tail builder inserts
	// an error-92 boundary for every skipped For/For Each initializer, from
	// the innermost loop outward, while preserving the statements between
	// those boundaries. Selecting only the innermost For loses outer loop
	// tails and their own uninitialized-iterator checks.
	tail, found := statefulLoopBodyTailAtLabel([]ast.Statement{target.owner}, statementLabelKey(label))
	if !found {
		return nil, false
	}
	// A direct top-level GoSub transfer into an uninitialized For/For Each
	// body resumes at its suspended caller after Resume Next passes the final
	// synthetic error-92 boundary. Procedure activations deliberately retain
	// their procedure-stream continuation semantics instead. Put the marker
	// after all nested boundaries so every skipped initializer is reported.
	if restoreCallerAfterBoundary {
		tail = append(tail, &ast.ReturnStatement{})
	}
	return tail, true
}

// uninitializedForBoundary models the implicit Next failure after a GoSub
// enters a For/For Each body without executing that loop's initializer.
func uninitializedForBoundary() ast.Statement {
	return &ast.ErrorStatement{
		Number:    &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "92"}},
		Synthetic: true,
	}
}

func statefulLoopBodyTailAtLabel(statements []ast.Statement, key string) ([]ast.Statement, bool) {
	for index, statement := range statements {
		if label, ok := statement.(*ast.LabelStatement); ok && label != nil &&
			statementLabelKey(label.Name) == key {
			return cloneStatementSlice(statements[index+1:]), true
		}

		var nested [][]ast.Statement
		switch node := statement.(type) {
		case *ast.IfStatement:
			if node != nil {
				for _, branch := range node.Branches {
					if branch != nil {
						nested = append(nested, branch.Body)
					}
				}
				nested = append(nested, node.ElseBody)
			}
		case *ast.SelectStatement:
			if node != nil {
				for _, clause := range node.Cases {
					if clause != nil {
						nested = append(nested, clause.Body)
					}
				}
			}
		case *ast.BlockStatement:
			if node != nil {
				nested = append(nested, node.Statements)
			}
		case *ast.ForStatement:
			if node != nil {
				// GoSub enters the lexical body without executing the For
				// initializer. Keep the target tail raw so Return can restore
				// the suspended caller before the implicit Next boundary.
				if tail, found := statefulLoopBodyTailAtLabel(node.Body, key); found {
					tail = append(tail, uninitializedForBoundary())
					return append(tail, cloneStatementSlice(statements[index+1:])...), true
				}
			}
		case *ast.ForEachStatement:
			if node != nil {
				// As with numeric For, do not acquire an enumerator when a
				// GoSub target is entered directly inside the loop body.
				if tail, found := statefulLoopBodyTailAtLabel(node.Body, key); found {
					tail = append(tail, uninitializedForBoundary())
					return append(tail, cloneStatementSlice(statements[index+1:])...), true
				}
			}
		case *ast.DoStatement:
			if node != nil {
				if tail, found := statefulLoopBodyTailAtLabel(node.Body, key); found {
					trimmed := *node
					trimmed.Body = tail
					trimmed.SkipInitialCondition = true
					return append([]ast.Statement{&trimmed}, cloneStatementSlice(statements[index+1:])...), true
				}
			}
		case *ast.WhileStatement:
			if node != nil {
				if tail, found := statefulLoopBodyTailAtLabel(node.Body, key); found {
					trimmed := *node
					trimmed.Body = tail
					trimmed.SkipInitialCondition = true
					return append([]ast.Statement{&trimmed}, cloneStatementSlice(statements[index+1:])...), true
				}
			}
		case *ast.WithStatement:
			if node != nil {
				if tail, found := statefulLoopBodyTailAtLabel(node.Body, key); found {
					trimmed := *node
					trimmed.Body = tail
					return append([]ast.Statement{&trimmed}, cloneStatementSlice(statements[index+1:])...), true
				}
			}
		}

		for _, body := range nested {
			if tail, found := statefulLoopBodyTailAtLabel(body, key); found {
				return append(tail, cloneStatementSlice(statements[index+1:])...), true
			}
		}
	}
	return nil, false
}

// statementBlockTailAtLabel returns the remaining statements after a nested
// label, preserving the tails of every enclosing lexical statement block.
func statementBlockTailAtLabel(statements []ast.Statement, key string) ([]ast.Statement, bool) {
	for index, statement := range statements {
		if label, ok := statement.(*ast.LabelStatement); ok && label != nil &&
			statementLabelKey(label.Name) == key {
			return cloneStatementSlice(statements[index+1:]), true
		}
		for _, body := range nestedStatementBodies(statement) {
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
		goSubReturnOnResumeNext: s.goSubReturnOnResumeNext,
		withStack:         s.withStack,
		withCellStack:     s.withCellStack,
	}
	s.continuation = nil
	s.retryContinuation = nil
	s.loopContinuation = nil
	s.goSubFrames = nil
	s.goSubReturnOnResumeNext = false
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
			value := strings.TrimLeft(name, "0")
			if value == "" {
				value = "0"
			}
			return "#" + value
		}
	}
	return strings.ToLower(name)
}
