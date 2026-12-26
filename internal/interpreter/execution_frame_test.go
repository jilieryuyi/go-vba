package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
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

func TestCloneGoSubReturnFramesIsolatesSnapshots(t *testing.T) {
	originalStatements := []ast.Statement{&ast.LabelStatement{Name: "Original"}}
	originalLabels := map[string]int{"original": 0}
	original := []goSubReturnFrame{{
		statements: originalStatements,
		labels:     originalLabels,
		pc:         7,
	}}

	cloned := cloneGoSubReturnFrames(original)
	if len(cloned) != 1 {
		t.Fatalf("cloned frame count = %d, want 1", len(cloned))
	}
	cloned[0].pc = 99
	cloned[0].labels["original"] = 42
	cloned[0].labels["new"] = 1
	cloned[0].statements[0] = &ast.LabelStatement{Name: "Changed"}

	if original[0].pc != 7 {
		t.Fatalf("mutating cloned PC changed original PC to %d", original[0].pc)
	}
	if original[0].labels["original"] != 0 {
		t.Fatalf("mutating cloned labels changed original label index: %#v", original[0].labels)
	}
	if _, exists := original[0].labels["new"]; exists {
		t.Fatalf("new cloned label leaked into original namespace: %#v", original[0].labels)
	}
	if got := original[0].statements[0].(*ast.LabelStatement).Name; got != "Original" {
		t.Fatalf("mutating cloned statement slice changed original label to %q", got)
	}
}

func TestExecutionFrameRejectsDuplicateLabelsAcrossNestedStatementBlocks(t *testing.T) {
	label := func(name string) ast.Statement { return &ast.LabelStatement{Name: name} }
	tests := []struct {
		name string
		body ast.Statement
	}{
		{
			name: "If branches",
			body: &ast.IfStatement{Branches: []*ast.IfBranch{
				{Body: []ast.Statement{label("Shared")}},
				{Body: []ast.Statement{label("shared")}},
			}},
		},
		{
			name: "Select Case clauses",
			body: &ast.SelectStatement{Cases: []*ast.CaseClause{
				{Body: []ast.Statement{label("Shared")}},
				{Body: []ast.Statement{label("SHARED")}},
			}},
		},
		{name: "For body", body: &ast.ForStatement{Body: []ast.Statement{label("Shared")}}},
		{name: "For Each body", body: &ast.ForEachStatement{Body: []ast.Statement{label("Shared")}}},
		{name: "Do body", body: &ast.DoStatement{Body: []ast.Statement{label("Shared")}}},
		{name: "While body", body: &ast.WhileStatement{Body: []ast.Statement{label("Shared")}}},
		{name: "With body", body: &ast.WithStatement{Body: []ast.Statement{label("Shared")}}},
		{name: "Block body", body: &ast.BlockStatement{Statements: []ast.Statement{label("Shared")}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			frame := newExecutionFrame([]ast.Statement{
				label("Shared"),
				test.body,
			}, nil, nil)
			if err := frame.indexLabels(); err == nil {
				t.Fatal("expected duplicate label across lexical statement blocks")
			}
		})
	}
}

func TestExecutionFrameAcceptsDistinctLabelsAcrossNestedStatementBlocks(t *testing.T) {
	frame := newExecutionFrame([]ast.Statement{
		&ast.LabelStatement{Name: "Entry"},
		&ast.IfStatement{Branches: []*ast.IfBranch{
			{Body: []ast.Statement{&ast.LabelStatement{Name: "IfTarget"}}},
		}},
		&ast.ForEachStatement{Body: []ast.Statement{
			&ast.LabelStatement{Name: "EachTarget"},
		}},
	}, nil, nil)
	if err := frame.indexLabels(); err != nil {
		t.Fatalf("distinct nested labels must be accepted: %v", err)
	}
	if len(frame.labels) != 1 || frame.labels["entry"] != 0 {
		t.Fatalf("top-level executable label index = %#v, want only Entry at 0", frame.labels)
	}
}

func TestExecutionFrameTreatsNumericLabelsAsEqualAcrossNestedBlocks(t *testing.T) {
	frame := newExecutionFrame([]ast.Statement{
		&ast.LabelStatement{Name: "10", NumericLine: true},
		&ast.DoStatement{Body: []ast.Statement{
			&ast.LabelStatement{Name: "010", NumericLine: true},
		}},
	}, nil, nil)
	if err := frame.indexLabels(); err == nil {
		t.Fatal("numeric labels 10 and 010 must collide across nested statement blocks")
	}
}

func TestNestedBranchTargetDoesNotFlattenStatefulStatementBlocks(t *testing.T) {
	label := &ast.LabelStatement{Name: "Inside"}
	tests := []struct {
		name string
		body ast.Statement
	}{
		{name: "For", body: &ast.ForStatement{Body: []ast.Statement{label}}},
		{name: "For Each", body: &ast.ForEachStatement{Body: []ast.Statement{label}}},
		{name: "Do", body: &ast.DoStatement{Body: []ast.Statement{label}}},
		{name: "While", body: &ast.WhileStatement{Body: []ast.Statement{label}}},
		{name: "With", body: &ast.WithStatement{Body: []ast.Statement{label}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			statements := []ast.Statement{test.body, &ast.ExpressionStatement{}}
			if _, _, found := nestedBranchTarget(statements, "Inside"); found {
				t.Fatal("stateful statement block must not be flattened into the owning procedure frame")
			}
		})
	}
}

func TestNestedBranchTargetResolvesLabelInsideIf(t *testing.T) {
	label := &ast.LabelStatement{Name: "Recovery"}
	conditional := &ast.IfStatement{Branches: []*ast.IfBranch{
		{Body: []ast.Statement{label, &ast.ExpressionStatement{}}},
	}}
	procedureTail := &ast.ExpressionStatement{}
	statements := []ast.Statement{&ast.ExpressionStatement{}, conditional, procedureTail}

	index, tail, found := nestedBranchTarget(statements, "recovery")
	if !found {
		t.Fatal("expected nested If label to resolve in procedure statement stream")
	}
	if index != 1 {
		t.Fatalf("nested label owner index = %d, want 1", index)
	}
	if len(tail) != 2 || tail[0] != conditional.Branches[0].Body[1] || tail[1] != procedureTail {
		t.Fatalf("nested label continuation = %#v, want branch tail followed by procedure tail", tail)
	}
}

func TestFindStatefulBranchTargetPreservesLoopAndWithOwners(t *testing.T) {
	label := &ast.LabelStatement{Name: "Inside"}
	tests := []struct {
		name  string
		owner ast.Statement
	}{
		{name: "For", owner: &ast.ForStatement{Body: []ast.Statement{label}}},
		{name: "For Each", owner: &ast.ForEachStatement{Body: []ast.Statement{label}}},
		{name: "Do", owner: &ast.DoStatement{Body: []ast.Statement{label}}},
		{name: "While", owner: &ast.WhileStatement{Body: []ast.Statement{label}}},
		{name: "With", owner: &ast.WithStatement{Body: []ast.Statement{label}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			statements := []ast.Statement{&ast.ExpressionStatement{}, test.owner, &ast.ExpressionStatement{}}
			target, found := findStatefulBranchTarget(statements, "inside")
			if !found {
				t.Fatal("expected stateful nested label to be resolved")
			}
			if target.ownerIndex != 1 || target.owner != test.owner {
				t.Fatalf("owner = (%d, %T), want top-level statement 1 (%T)", target.ownerIndex, target.owner, test.owner)
			}
			if target.labelIndex != 0 || len(target.body) != 1 || target.body[0] != label {
				t.Fatalf("label location = index %d, body %#v", target.labelIndex, target.body)
			}
			if len(target.path) == 0 || target.path[0] != test.owner {
				t.Fatalf("lexical path does not begin at owner: %#v", target.path)
			}
		})
	}
}

func TestFindStatefulBranchTargetResolvesNestedConditionalInsideForEach(t *testing.T) {
	label := &ast.LabelStatement{Name: "NestedTarget"}
	conditional := &ast.IfStatement{Branches: []*ast.IfBranch{
		{Body: []ast.Statement{label, &ast.ExpressionStatement{}}},
	}}
	loop := &ast.ForEachStatement{Body: []ast.Statement{conditional}}
	target, found := findStatefulBranchTarget([]ast.Statement{loop}, "nestedtarget")
	if !found {
		t.Fatal("expected nested conditional label inside For Each to resolve")
	}
	if target.owner != loop || target.ownerIndex != 0 {
		t.Fatalf("stateful owner = %T at %d, want For Each at 0", target.owner, target.ownerIndex)
	}
	if len(target.path) != 2 || target.path[0] != loop || target.path[1] != conditional {
		t.Fatalf("lexical path = %#v, want For Each -> If", target.path)
	}
	if target.labelIndex != 0 || len(target.body) != 2 || target.body[0] != label {
		t.Fatalf("nested label position = %d in %#v", target.labelIndex, target.body)
	}
}

func TestFindStatefulBranchTargetDoesNotClaimOrdinaryConditionalBlocks(t *testing.T) {
	conditional := &ast.IfStatement{Branches: []*ast.IfBranch{
		{Body: []ast.Statement{&ast.LabelStatement{Name: "PlainTarget"}}},
	}}
	if _, found := findStatefulBranchTarget([]ast.Statement{conditional}, "PlainTarget"); found {
		t.Fatal("ordinary If blocks do not own loop/With runtime state")
	}
}

func TestFindStatefulBranchTargetFindsLoopNestedInConditional(t *testing.T) {
	label := &ast.LabelStatement{Name: "NestedLoopTarget"}
	loop := &ast.ForEachStatement{Body: []ast.Statement{label}}
	conditional := &ast.IfStatement{Branches: []*ast.IfBranch{
		{Body: []ast.Statement{loop}},
	}}
	target, found := findStatefulBranchTarget([]ast.Statement{conditional}, "NestedLoopTarget")
	if !found {
		t.Fatal("expected label in a loop nested inside If to resolve")
	}
	if target.owner != loop || target.ownerIndex != 0 {
		t.Fatalf("owner = %T at %d, want nested For Each at top-level index 0", target.owner, target.ownerIndex)
	}
	if len(target.path) != 2 || target.path[0] != conditional || target.path[1] != loop {
		t.Fatalf("lexical path = %#v, want If -> For Each", target.path)
	}
	if target.labelIndex != 0 || len(target.body) != 1 || target.body[0] != label {
		t.Fatalf("label location = index %d in %#v", target.labelIndex, target.body)
	}
}

func TestFindStatefulBranchTargetKeepsOutermostStatefulOwner(t *testing.T) {
	label := &ast.LabelStatement{Name: "DeepTarget"}
	innerLoop := &ast.WhileStatement{Body: []ast.Statement{label}}
	conditional := &ast.IfStatement{Branches: []*ast.IfBranch{
		{Body: []ast.Statement{innerLoop}},
	}}
	outerLoop := &ast.ForEachStatement{Body: []ast.Statement{conditional}}
	target, found := findStatefulBranchTarget([]ast.Statement{outerLoop}, "deeptarget")
	if !found {
		t.Fatal("expected deeply nested stateful label to resolve")
	}
	if target.owner != outerLoop || target.ownerIndex != 0 {
		t.Fatalf("owner = %T at %d, want outer For Each at 0", target.owner, target.ownerIndex)
	}
	if len(target.path) != 3 || target.path[0] != outerLoop || target.path[1] != conditional || target.path[2] != innerLoop {
		t.Fatalf("lexical path = %#v, want For Each -> If -> While", target.path)
	}
	if target.labelIndex != 0 || len(target.body) != 1 || target.body[0] != label {
		t.Fatalf("label location = index %d in %#v", target.labelIndex, target.body)
	}
}

func TestFindStatefulBranchTargetIgnoresTopLevelLabels(t *testing.T) {
	if _, found := findStatefulBranchTarget([]ast.Statement{&ast.LabelStatement{Name: "ProcedureTarget"}}, "ProcedureTarget"); found {
		t.Fatal("procedure-level labels are not stateful nested branch targets")
	}
}

func TestExecutionFrameClearsStaleLabelIndexWhenReindexingFails(t *testing.T) {
	frame := newExecutionFrame([]ast.Statement{
		&ast.LabelStatement{Name: "Entry"},
	}, nil, nil)
	if err := frame.indexLabels(); err != nil {
		t.Fatalf("initial label indexing: %v", err)
	}
	if _, ok := frame.labels["entry"]; !ok {
		t.Fatal("initial label index should contain Entry")
	}

	frame.statements = append(frame.statements,
		&ast.IfStatement{Branches: []*ast.IfBranch{
			{Body: []ast.Statement{&ast.LabelStatement{Name: "ENTRY"}}},
		}},
	)
	if err := frame.indexLabels(); err == nil {
		t.Fatal("expected duplicate nested label validation to fail")
	}
	if frame.labels != nil {
		t.Fatalf("failed re-index left stale executable labels: %#v", frame.labels)
	}
}

func TestFindStatefulBranchTargetTraversesEveryLexicalBlockKind(t *testing.T) {
	label := &ast.LabelStatement{Name: "Target"}
	selectBlock := &ast.SelectStatement{Cases: []*ast.CaseClause{
		{Body: []ast.Statement{&ast.BlockStatement{Statements: []ast.Statement{label}}}},
	}}
	conditional := &ast.IfStatement{ElseBody: []ast.Statement{selectBlock}}

	tests := []struct {
		name  string
		owner ast.Statement
	}{
		{name: "For", owner: &ast.ForStatement{Body: []ast.Statement{conditional}}},
		{name: "For Each", owner: &ast.ForEachStatement{Body: []ast.Statement{conditional}}},
		{name: "Do", owner: &ast.DoStatement{Body: []ast.Statement{conditional}}},
		{name: "While", owner: &ast.WhileStatement{Body: []ast.Statement{conditional}}},
		{name: "With", owner: &ast.WithStatement{Body: []ast.Statement{conditional}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			target, found := findStatefulBranchTarget([]ast.Statement{test.owner}, "target")
			if !found {
				t.Fatal("expected nested stateful label to resolve")
			}
			if target.owner != test.owner || target.ownerIndex != 0 {
				t.Fatalf("owner = %T at %d, want %T at 0", target.owner, target.ownerIndex, test.owner)
			}
			block := selectBlock.Cases[0].Body[0]
			wantPath := []ast.Statement{test.owner, conditional, selectBlock, block}
			if len(target.path) != len(wantPath) {
				t.Fatalf("lexical path length = %d, want %d: %#v", len(target.path), len(wantPath), target.path)
			}
			for i := range wantPath {
				if target.path[i] != wantPath[i] {
					t.Errorf("lexical path[%d] = %T (%p), want %T (%p)", i, target.path[i], target.path[i], wantPath[i], wantPath[i])
				}
			}
			if target.labelIndex != 0 {
				t.Fatalf("label index = %d, want 0", target.labelIndex)
			}
			if len(target.body) != 1 || target.body[0] != label {
				t.Fatalf("target body = %#v, want the label statement", target.body)
			}
		})
	}
}

// TestValidateProcedureLabelTargetsResolvesNumericAliasesAndNestedTargets
// covers the procedure-wide static target namespace for every label-bearing
// transfer. Numeric statement labels use their integer value as identity, so
// a reference spelled "010" must resolve to the definition "10" even when
// that definition is nested in a stateful statement body.
func TestValidateProcedureLabelTargetsResolvesNumericAliasesAndNestedTargets(t *testing.T) {
	nestedDefinition := &ast.ForEachStatement{Body: []ast.Statement{
		&ast.LabelStatement{Name: "10", NumericLine: true},
	}}
	tests := []struct {
		name       string
		statements []ast.Statement
	}{
		{
			name: "GoTo",
			statements: []ast.Statement{
				&ast.GoToStatement{Label: "010"},
				nestedDefinition,
			},
		},
		{
			name: "GoSub",
			statements: []ast.Statement{
				&ast.GoSubStatement{Label: "010"},
				nestedDefinition,
			},
		},
		{
			name: "computed GoTo",
			statements: []ast.Statement{
				&ast.OnBranchStatement{Labels: []string{"010"}, GoSub: false},
				nestedDefinition,
			},
		},
		{
			name: "computed GoSub",
			statements: []ast.Statement{
				&ast.OnBranchStatement{Labels: []string{"010"}, GoSub: true},
				nestedDefinition,
			},
		},
		{
			name: "On Error GoTo",
			statements: []ast.Statement{
				&ast.OnErrorStatement{Mode: ast.OnErrorGoToLabel, Label: "010"},
				nestedDefinition,
			},
		},
		{
			name: "Resume label",
			statements: []ast.Statement{
				&ast.ResumeStatement{Mode: ast.ResumeLabel, Label: "010"},
				nestedDefinition,
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := validateProcedureLabelTargets(test.statements); err != nil {
				t.Fatalf("numeric alias must resolve to nested line label: %v", err)
			}
		})
	}
}



// Numeric line labels are identified by their numeric value, not their
// source spelling. Definitions such as 10 and 010 therefore collide even
// when they occur in different lexical statement blocks.
func TestExecutionFrameRejectsDuplicateNumericLabelAliases(t *testing.T) {
	tests := []struct {
		name       string
		statements []ast.Statement
	}{
		{
			name: "top-level aliases",
			statements: []ast.Statement{
				&ast.LabelStatement{Name: "10", NumericLine: true},
				&ast.LabelStatement{Name: "010", NumericLine: true},
			},
		},
		{
			name: "nested alias",
			statements: []ast.Statement{
				&ast.LabelStatement{Name: "10", NumericLine: true},
				&ast.IfStatement{Branches: []*ast.IfBranch{{
					Body: []ast.Statement{&ast.LabelStatement{Name: "010", NumericLine: true}},
				}}},
			},
		},
		{
			name: "aliases beyond int64",
			statements: []ast.Statement{
				&ast.LabelStatement{Name: "9223372036854775808", NumericLine: true},
				&ast.LabelStatement{Name: "09223372036854775808", NumericLine: true},
			},
		},
		{
			name: "reverse nested alias",
			statements: []ast.Statement{
				&ast.IfStatement{Branches: []*ast.IfBranch{{
					Body: []ast.Statement{&ast.LabelStatement{Name: "010", NumericLine: true}},
				}}},
				&ast.LabelStatement{Name: "10", NumericLine: true},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			frame := newExecutionFrame(test.statements, nil, nil)
			if err := frame.indexLabels(); err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate label") {
				t.Fatalf("indexLabels() error = %v; want duplicate numeric-label error", err)
			}
			if frame.labels != nil {
				t.Fatalf("failed label indexing retained executable labels: %#v", frame.labels)
			}
		})
	}
}

func TestValidateProcedureLabelTargetsRejectsMissingTargetsInEveryBranchForm(t *testing.T) {
	tests := []struct {
		name      string
		statement ast.Statement
	}{
		{name: "GoTo", statement: &ast.GoToStatement{Label: "Missing"}},
		{name: "GoSub", statement: &ast.GoSubStatement{Label: "Missing"}},
		{name: "On GoTo", statement: &ast.OnBranchStatement{Labels: []string{"Missing"}}},
		{name: "On GoSub", statement: &ast.OnBranchStatement{GoSub: true, Labels: []string{"Missing"}}},
		{name: "On Error GoTo", statement: &ast.OnErrorStatement{Mode: ast.OnErrorGoToLabel, Label: "Missing"}},
		{name: "Resume label", statement: &ast.ResumeStatement{Mode: ast.ResumeLabel, Label: "Missing"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// The invalid reference is deliberately unreachable: static procedure
			// validation must not depend on which branch happens to execute.
			statements := []ast.Statement{
				&ast.IfStatement{Branches: []*ast.IfBranch{
					{Condition: nil, Body: []ast.Statement{test.statement}},
				}},
				&ast.LabelStatement{Name: "Existing"},
			}
			frame := newExecutionFrame(statements, nil, nil)
			if err := frame.indexLabels(); err != nil {
				t.Fatalf("index labels: %v", err)
			}
			var validationErr error
			if _, isResume := test.statement.(*ast.ResumeStatement); isResume {
				// Named Resume targets are checked after normal completion so a
				// reachable Resume without an active error still raises VBA error
				// 20 before attempting to resolve its optional label.
				validationErr = validateProcedureResumeLabelTargets(frame.statements)
			} else {
				validationErr = validateProcedureLabelTargets(frame.statements)
			}
			if validationErr == nil {
				t.Fatal("expected missing branch target to be rejected by its validation phase")
			}
		})
	}
}

func TestValidateProcedureLabelTargetsAcceptsTargetsAcrossNestedBlockKinds(t *testing.T) {
	tests := []struct {
		name string
		wrap func(ast.Statement) ast.Statement
	}{
		{name: "If", wrap: func(s ast.Statement) ast.Statement {
			return &ast.IfStatement{Branches: []*ast.IfBranch{{Body: []ast.Statement{s}}}}
		}},
		{name: "Select Case", wrap: func(s ast.Statement) ast.Statement {
			return &ast.SelectStatement{Cases: []*ast.CaseClause{{Body: []ast.Statement{s}}}}
		}},
		{name: "For", wrap: func(s ast.Statement) ast.Statement {
			return &ast.ForStatement{Body: []ast.Statement{s}}
		}},
		{name: "For Each", wrap: func(s ast.Statement) ast.Statement {
			return &ast.ForEachStatement{Body: []ast.Statement{s}}
		}},
		{name: "Do", wrap: func(s ast.Statement) ast.Statement {
			return &ast.DoStatement{Body: []ast.Statement{s}}
		}},
		{name: "While", wrap: func(s ast.Statement) ast.Statement {
			return &ast.WhileStatement{Body: []ast.Statement{s}}
		}},
		{name: "With", wrap: func(s ast.Statement) ast.Statement {
			return &ast.WithStatement{Body: []ast.Statement{s}}
		}},
		{name: "Block", wrap: func(s ast.Statement) ast.Statement {
			return &ast.BlockStatement{Statements: []ast.Statement{s}}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			statements := []ast.Statement{
				test.wrap(&ast.LabelStatement{Name: "NestedTarget"}),
				&ast.GoToStatement{Label: "nestedtarget"},
				&ast.GoSubStatement{Label: "NestedTarget"},
				&ast.OnBranchStatement{Labels: []string{"NESTEDTARGET"}},
				&ast.OnBranchStatement{GoSub: true, Labels: []string{"NestedTarget"}},
				&ast.OnErrorStatement{Mode: ast.OnErrorGoToLabel, Label: "nestedtarget"},
				&ast.ResumeStatement{Mode: ast.ResumeLabel, Label: "NESTEDTARGET"},
			}
			frame := newExecutionFrame(statements, nil, nil)
			if err := frame.indexLabels(); err != nil {
				t.Fatalf("index labels: %v", err)
			}
			if err := validateProcedureLabelTargets(frame.statements); err != nil {
				t.Fatalf("nested target should resolve case-insensitively: %v", err)
			}
		})
	}
}


func TestExecuteValidatesUnreachableBranchTargetsBeforeRunningProcedure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("sideEffect", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext(
		"sideEffect = 1\n" +
			"If False Then\n" +
			"GoTo MissingTarget\n" +
			"End If",
	)
	if err := ctx.Execute(program); err == nil {
		t.Fatal("expected missing label in unreachable branch to fail static validation")
	}
	value, err := ctx.Variables.Get("sideEffect")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 0 {
		t.Fatalf("sideEffect = %v, %v; want 0 because validation precedes execution", value, valueErr)
	}
}
