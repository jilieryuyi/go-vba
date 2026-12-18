package interpreter

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func identifier(name string) *ast.IdentifierExpression {
	return &ast.IdentifierExpression{Name: name}
}

func assignment(name, source string, kind ast.AssignmentKind) *ast.AssignmentStatement {
	return &ast.AssignmentStatement{
		Target: identifier(name),
		Value:  parseExpressionForContext(source),
		Kind:   kind,
	}
}

func parseExpressionForContext(source string) ast.Expression {
	tokens, diagnostics := lexer.New(source).Scan()
	if len(diagnostics) != 0 {
		panic(diagnostics)
	}
	expression, diagnostics := parser.New(tokens).ParseExpression()
	if len(diagnostics) != 0 {
		panic(diagnostics)
	}
	return expression
}

func TestEnvironmentUsesCaseInsensitiveNames(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("Total", runtime.Long(4), false); err != nil {
		t.Fatal(err)
	}
	if err := env.Assign("TOTAL", runtime.Long(9), ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	got, err := env.Get("total")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Int64(); value != 9 {
		t.Fatalf("value = %d, want 9", value)
	}
	if err := env.Declare("tOtAl", runtime.Empty(), false); !errors.Is(err, ErrDuplicateVariable) {
		t.Fatalf("duplicate declaration error = %v", err)
	}
}

func TestEnvironmentProtectsConstantsAndAssignmentKinds(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("Limit", runtime.Long(10), true); err != nil {
		t.Fatal(err)
	}
	if err := env.Assign("Limit", runtime.Long(11), ast.LetAssignment); !errors.Is(err, ErrConstantAssignment) {
		t.Fatalf("constant assignment error = %v", err)
	}
	if err := env.Declare("Value", runtime.Empty(), false); err != nil {
		t.Fatal(err)
	}
	if err := env.Assign("Value", runtime.ObjectValue(&struct{}{}), ast.LetAssignment); !errors.Is(err, ErrInvalidAssignment) {
		t.Fatalf("Let object assignment error = %v", err)
	}
	if err := env.Assign("Value", runtime.Long(1), ast.SetAssignment); !errors.Is(err, ErrInvalidAssignment) {
		t.Fatalf("Set scalar assignment error = %v", err)
	}
	if err := env.Assign("Value", runtime.ObjectValue(&struct{}{}), ast.SetAssignment); err != nil {
		t.Fatalf("Set object assignment: %v", err)
	}
	if err := env.Assign("Value", runtime.Nothing(), ast.SetAssignment); err != nil {
		t.Fatalf("Set Nothing assignment: %v", err)
	}
}

func TestEvaluationContextExecutesAssignmentsAndExpressions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("counter", runtime.Long(1)); err != nil {
		t.Fatal(err)
	}
	statements := []ast.Statement{
		assignment("COUNTER", "counter + 2", ast.LetAssignment),
		&ast.ExpressionStatement{Expression: parseExpressionForContext("counter = 3")},
	}
	if err := ctx.Execute(statements); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Variables.Get("Counter")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Float64(); value != 3 {
		t.Fatalf("counter = %v, want 3", value)
	}
}

func TestEvaluationContextOptionExplicitControlsImplicitVariables(t *testing.T) {
	implicit := NewEvaluationContext(semantic.ModuleOptions{})
	if _, err := implicit.Resolve("newName"); err != nil {
		t.Fatalf("implicit lookup: %v", err)
	}
	if _, err := implicit.Variables.Get("NEWNAME"); err != nil {
		t.Fatalf("implicit variable was not created: %v", err)
	}
	explicit := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if _, err := explicit.Resolve("missing"); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("Option Explicit lookup error = %v", err)
	}
	if err := explicit.Execute([]ast.Statement{assignment("missing", "1", ast.LetAssignment)}); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("Option Explicit assignment error = %v", err)
	}
}

func TestEvaluationContextExecutesNestedBlocks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	block := &ast.BlockStatement{Statements: []ast.Statement{
		assignment("x", "5", ast.LetAssignment),
		&ast.ExpressionStatement{Expression: parseExpressionForContext("x + 1")},
	}}
	if err := ctx.DeclareVariable("x", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteStatement(block); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteStatement(&ast.IfStatement{}); err != nil {
		t.Fatalf("empty If statement: %v", err)
	}
}

func parseStatementsForContext(source string) []ast.Statement {
	tokens, diagnostics := lexer.New(source).Scan()
	if len(diagnostics) != 0 {
		panic(diagnostics)
	}
	statements, diagnostics := parser.New(tokens).ParseStatements()
	if len(diagnostics) != 0 {
		panic(diagnostics)
	}
	return statements
}

func TestSelectStatementMatchesValuesAndCaseElse(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("score", runtime.Long(2)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("result", runtime.String("")); err != nil {
		t.Fatal(err)
	}
	statements := parseStatementsForContext("Select Case score\nCase 1, 2\n result = \"low\"\nCase Else\n result = \"other\"\nEnd Select")
	if err := ctx.Execute(statements); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("result")
	textValue, textErr := got.Text()
	if textErr != nil {
		t.Fatal(textErr)
	}
	if textValue != "low" {
		t.Fatalf("result = %q, want low", textValue)
	}
}

func TestSelectStatementMatchesInclusiveRange(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("score", runtime.Long(90))
	_ = ctx.DeclareVariable("result", runtime.String(""))
	statements := parseStatementsForContext("Select Case score\nCase 90 To 100\n result = \"high\"\nCase Else\n result = \"other\"\nEnd Select")
	if err := ctx.Execute(statements); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("result")
	textValue, textErr := got.Text()
	if textErr != nil {
		t.Fatal(textErr)
	}
	if textValue != "high" {
		t.Fatalf("result = %q, want high", textValue)
	}
}

func TestSelectStatementMatchesIsComparison(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("score", runtime.Long(75))
	_ = ctx.DeclareVariable("result", runtime.String(""))
	statements := parseStatementsForContext("Select Case score\nCase Is >= 60\n result = \"pass\"\nCase Else\n result = \"fail\"\nEnd Select")
	if err := ctx.Execute(statements); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("result")
	textValue, textErr := got.Text()
	if textErr != nil {
		t.Fatal(textErr)
	}
	if textValue != "pass" {
		t.Fatalf("result = %q, want pass", textValue)
	}
}

func TestSelectStatementUsesOptionCompareText(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Compare: semantic.CompareText, Explicit: true})
	_ = ctx.DeclareVariable("choice", runtime.String("ALPHA"))
	_ = ctx.DeclareVariable("result", runtime.Long(0))
	statements := parseStatementsForContext("Select Case choice\nCase \"alpha\"\n result = 1\nEnd Select")
	if err := ctx.Execute(statements); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("result")
	if value, _ := got.Int64(); value != 1 {
		t.Fatalf("result = %v, want 1", got)
	}
}

func TestSelectStatementStopsAfterFirstMatchingClause(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("choice", runtime.Long(1))
	_ = ctx.DeclareVariable("result", runtime.Long(0))
	statements := parseStatementsForContext("Select Case choice\nCase 1\n result = 10\nCase 1\n result = 20\nEnd Select")
	if err := ctx.Execute(statements); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("result")
	if value, _ := got.Int64(); value != 10 {
		t.Fatalf("result = %v, want 10", value)
	}
}

func TestSelectStatementPropagatesSelectorAndTestErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	statements := parseStatementsForContext("Select Case missing\nCase 1\nEnd Select")
	if err := ctx.Execute(statements); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("selector error = %v, want unknown identifier", err)
	}
	ctx = NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("choice", runtime.Long(1))
	statements = parseStatementsForContext("Select Case choice\nCase missing\nEnd Select")
	if err := ctx.Execute(statements); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("case test error = %v, want unknown identifier", err)
	}
}

func TestSelectStatementExecutesNestedSelect(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("outerValue", runtime.Long(1))
	_ = ctx.DeclareVariable("innerValue", runtime.Long(2))
	_ = ctx.DeclareVariable("result", runtime.Long(0))
	statements := parseStatementsForContext("Select Case outerValue\nCase 1\n Select Case innerValue\n Case 2\n result = 42\n End Select\nEnd Select")
	if err := ctx.Execute(statements); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("result")
	if value, _ := got.Int64(); value != 42 {
		t.Fatalf("result = %v, want 42", value)
	}
}

func TestIfStatementExecutesFirstMatchingBranch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"result", "hits"} {
		if err := ctx.DeclareVariable(name, runtime.Long(0)); err != nil {
			t.Fatal(err)
		}
	}
	statement := &ast.IfStatement{
		Branches: []*ast.IfBranch{
			{Condition: parseExpressionForContext("False"), Body: []ast.Statement{
				assignment("result", "1", ast.LetAssignment),
			}},
			{Condition: parseExpressionForContext("True"), Body: []ast.Statement{
				assignment("result", "2", ast.LetAssignment),
				assignment("hits", "1", ast.LetAssignment),
			}},
			{Condition: parseExpressionForContext("True"), Body: []ast.Statement{
				assignment("result", "3", ast.LetAssignment),
			}},
		},
		ElseBody: []ast.Statement{assignment("result", "4", ast.LetAssignment)},
	}
	if err := ctx.ExecuteStatement(statement); err != nil {
		t.Fatal(err)
	}
	result, _ := ctx.Variables.Get("result")
	if value, _ := result.Int64(); value != 2 {
		t.Fatalf("result = %d, want 2", value)
	}
	evaluated, _ := ctx.Variables.Get("hits")
	if value, _ := evaluated.Int64(); value != 1 {
		t.Fatalf("hits = %d, want 1", value)
	}
}

func TestIfStatementExecutesElseWhenNoBranchMatches(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	statement := &ast.IfStatement{
		Branches: []*ast.IfBranch{
			{Condition: parseExpressionForContext("False"), Body: []ast.Statement{
				assignment("result", "1", ast.LetAssignment),
			}},
			{Condition: parseExpressionForContext("0"), Body: []ast.Statement{
				assignment("result", "2", ast.LetAssignment),
			}},
		},
		ElseBody: []ast.Statement{assignment("result", "9", ast.LetAssignment)},
	}
	if err := ctx.ExecuteStatement(statement); err != nil {
		t.Fatal(err)
	}
	result, _ := ctx.Variables.Get("result")
	if value, _ := result.Int64(); value != 9 {
		t.Fatalf("result = %d, want 9", value)
	}
}

func TestIfStatementWithoutElseDoesNothingWhenNoBranchMatches(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	statement := &ast.IfStatement{Branches: []*ast.IfBranch{
		{Condition: parseExpressionForContext("False"), Body: []ast.Statement{
			assignment("result", "1", ast.LetAssignment),
		}},
	}}
	if err := ctx.ExecuteStatement(statement); err != nil {
		t.Fatal(err)
	}
	result, _ := ctx.Variables.Get("result")
	if value, _ := result.Int64(); value != 7 {
		t.Fatalf("result = %d, want unchanged value 7", value)
	}
}

func TestIfStatementPropagatesConditionErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	statement := &ast.IfStatement{Branches: []*ast.IfBranch{
		{Condition: parseExpressionForContext("missing = 1")},
	}}
	if err := ctx.ExecuteStatement(statement); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("condition error = %v, want unknown identifier", err)
	}
}

func TestIfStatementUsesVBAConditionCoercion(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	statement := &ast.IfStatement{
		Branches: []*ast.IfBranch{
			{Condition: parseExpressionForContext("2"), Body: []ast.Statement{
				assignment("result", "1", ast.LetAssignment),
			}},
		},
	}
	if err := ctx.ExecuteStatement(statement); err != nil {
		t.Fatal(err)
	}
	result, _ := ctx.Variables.Get("result")
	if value, _ := result.Int64(); value != 1 {
		t.Fatalf("result = %d, want 1", value)
	}
}

func TestIfStatementExecutesNestedIf(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	inner := &ast.IfStatement{
		Branches: []*ast.IfBranch{{Condition: parseExpressionForContext("True"), Body: []ast.Statement{
			assignment("result", "42", ast.LetAssignment),
		}}},
	}
	outer := &ast.IfStatement{
		Branches: []*ast.IfBranch{{Condition: parseExpressionForContext("True"), Body: []ast.Statement{inner}}},
	}
	if err := ctx.ExecuteStatement(outer); err != nil {
		t.Fatal(err)
	}
	result, _ := ctx.Variables.Get("result")
	if value, _ := result.Int64(); value != 42 {
		t.Fatalf("result = %d, want 42", value)
	}
}

func TestLocalDeclarationExecutesDimAndTypedAssignments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	declaration := &ast.LocalDeclarationStatement{
		Declaration: &ast.VariableDeclaration{
			Variables: []*ast.VariableDeclarator{
				{Name: "count", Type: &ast.TypeReference{Name: "Long"}},
				{Name: "title", Type: &ast.TypeReference{Name: "String"}},
				{Name: "anything", Type: &ast.TypeReference{IsVariant: true}},
			},
		},
	}
	if err := ctx.ExecuteStatement(declaration); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteStatement(assignment("count", "12.6", ast.LetAssignment)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteStatement(assignment("title", "123", ast.LetAssignment)); err != nil {
		t.Fatal(err)
	}
	count, err := ctx.Variables.Get("COUNT")
	if err != nil {
		t.Fatal(err)
	}
	if count.Kind() != runtime.LongKind {
		t.Fatalf("count kind = %v, want Long", count.Kind())
	}
	if value, _ := count.Int64(); value != 13 {
		t.Fatalf("count = %d, want 13", value)
	}
	title, err := ctx.Variables.Get("title")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := title.Text(); value != "123" {
		t.Fatalf("title = %q, want 123", value)
	}
	anything, err := ctx.Variables.Get("anything")
	if err != nil {
		t.Fatal(err)
	}
	if anything.Kind() != runtime.EmptyKind {
		t.Fatalf("Variant default kind = %v, want Empty", anything.Kind())
	}
}

func TestLocalDeclarationExecutesConstAndRejectsReassignment(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	statement := &ast.LocalDeclarationStatement{
		Declaration: &ast.ConstantDeclaration{
			Name:  "Answer",
			Type:  &ast.TypeReference{Name: "Long"},
			Value: parseExpressionForContext("42.4"),
		},
	}
	if err := ctx.ExecuteStatement(statement); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Variables.Get("answer")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 42 {
		t.Fatalf("constant = %d, want 42", number)
	}
	if err := ctx.ExecuteStatement(assignment("answer", "43", ast.LetAssignment)); !errors.Is(err, ErrConstantAssignment) {
		t.Fatalf("constant assignment error = %v", err)
	}
}

func TestLocalDeclarationRejectsUnsupportedArraysAndTypes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	array := &ast.LocalDeclarationStatement{
		Declaration: &ast.VariableDeclaration{
			Variables: []*ast.VariableDeclarator{
				{Name: "items", Dimensions: []*ast.ArrayBound{{Upper: parseExpressionForContext("5")}}},
			},
		},
	}
	if err := ctx.ExecuteStatement(array); !errors.Is(err, ErrUnsupportedStatement) {
		t.Fatalf("array declaration error = %v", err)
	}
	unknown := &ast.LocalDeclarationStatement{
		Declaration: &ast.VariableDeclaration{
			Variables: []*ast.VariableDeclarator{
				{Name: "custom", Type: &ast.TypeReference{Name: "Customer"}},
			},
		},
	}
	if err := ctx.ExecuteStatement(unknown); err == nil {
		t.Fatal("expected unsupported user-defined type error")
	}
}

func TestForStatementExecutesForwardAndDefaultStep(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want int64
	}{
		{"explicit step", "For i = 1 To 5 Step 2\n total = total + i\nNext i", 9},
		{"default step", "For i = 1 To 4\n total = total + i\nNext", 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			_ = ctx.DeclareVariable("i", runtime.Long(0))
			_ = ctx.DeclareVariable("total", runtime.Long(0))
			if err := ctx.Execute(parseStatementsForContext(tc.src)); err != nil {
				t.Fatal(err)
			}
			got, _ := ctx.Variables.Get("total")
			value, _ := got.Float64()
			if int64(value) != tc.want {
				t.Fatalf("total = %v, want %d", value, tc.want)
			}
		})
	}
}

func TestForStatementExecutesNegativeStepAndZeroIterations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	_ = ctx.DeclareVariable("total", runtime.Long(0))
	if err := ctx.Execute(parseStatementsForContext("For i = 5 To 1 Step -2\n total = total + i\nNext")); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("total")
	value, _ := got.Float64()
	if value != 9 {
		t.Fatalf("negative-step total = %v, want 9", value)
	}

	ctx = NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	_ = ctx.DeclareVariable("total", runtime.Long(0))
	if err := ctx.Execute(parseStatementsForContext("For i = 5 To 1\n total = total + 1\nNext")); err != nil {
		t.Fatal(err)
	}
	got, _ = ctx.Variables.Get("total")
	value, _ = got.Float64()
	if value != 0 {
		t.Fatalf("zero-iteration total = %v, want 0", value)
	}
}

func TestForStatementSupportsExitForAndNestedLoops(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	_ = ctx.DeclareVariable("j", runtime.Long(0))
	_ = ctx.DeclareVariable("total", runtime.Long(0))
	src := "For i = 1 To 5\n For j = 1 To 5\n  total = total + 1\n  Exit For\n Next j\nNext i"
	if err := ctx.Execute(parseStatementsForContext(src)); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("total")
	value, _ := got.Float64()
	if value != 5 {
		t.Fatalf("nested Exit For total = %v, want 5", value)
	}
}

func TestForStatementRejectsZeroStepAndPropagatesExpressionErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	if err := ctx.Execute(parseStatementsForContext("For i = 1 To 3 Step 0\nNext")); !errors.Is(err, ErrInvalidForStep) {
		t.Fatalf("zero Step error = %v", err)
	}
	ctx = NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	if err := ctx.Execute(parseStatementsForContext("For i = missing To 3\nNext")); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("bound expression error = %v", err)
	}
}

func TestForStatementEvaluatesBoundsOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	_ = ctx.DeclareVariable("limit", runtime.Long(3))
	_ = ctx.DeclareVariable("count", runtime.Long(0))
	src := "For i = 1 To limit\n limit = 0\n count = count + 1\nNext"
	if err := ctx.Execute(parseStatementsForContext(src)); err != nil {
		t.Fatal(err)
	}
	count, _ := ctx.Variables.Get("count")
	value, _ := count.Float64()
	if value != 3 {
		t.Fatalf("count = %v, want 3 (To expression evaluated once)", value)
	}
}

func TestDoLoopExecutesPreconditionWhileAndUntil(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		want         int64
	}{
		{"pre while", "Do While i < 3\n i = i + 1\nLoop", 3},
		{"pre until", "Do Until i = 3\n i = i + 1\nLoop", 3},
		{"pre false skips body", "Do While False\n i = i + 1\nLoop", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			_ = ctx.DeclareVariable("i", runtime.Long(0))
			if err := ctx.Execute(parseStatementsForContext(tc.source)); err != nil {
				t.Fatal(err)
			}
			got, _ := ctx.Variables.Get("i")
			value, _ := got.Float64()
			if int64(value) != tc.want {
				t.Fatalf("i = %v, want %d", value, tc.want)
			}
		})
	}
}

func TestDoLoopExecutesPostconditionWhileAndUntil(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		want         int64
	}{
		{"post while", "Do\n i = i + 1\nLoop While i < 3", 3},
		{"post until", "Do\n i = i + 1\nLoop Until i = 3", 3},
		{"post test executes body once", "Do\n i = i + 1\nLoop While False", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			_ = ctx.DeclareVariable("i", runtime.Long(0))
			if err := ctx.Execute(parseStatementsForContext(tc.source)); err != nil {
				t.Fatal(err)
			}
			got, _ := ctx.Variables.Get("i")
			value, _ := got.Float64()
			if int64(value) != tc.want {
				t.Fatalf("i = %v, want %d", value, tc.want)
			}
		})
	}
}

func TestDoLoopSupportsExitDoAndNestedLoops(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	source := "Do While i < 2\n Do\n  i = i + 1\n  Exit Do\n Loop\n i = i + 1\nLoop"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("i")
	value, _ := got.Float64()
	if value != 2 {
		t.Fatalf("nested Exit Do result = %v, want 2", value)
	}

	ctx = NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	if err := ctx.Execute(parseStatementsForContext("Do\n i = i + 1\n Exit Do\nLoop")); err != nil {
		t.Fatal(err)
	}
	got, _ = ctx.Variables.Get("i")
	value, _ = got.Float64()
	if value != 1 {
		t.Fatalf("unconditional Do result = %v, want 1", value)
	}
}

func TestDoLoopPropagatesConditionAndBodyErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.Execute(parseStatementsForContext("Do While missing\nLoop")); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("condition error = %v", err)
	}
	ctx = NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	if err := ctx.Execute(parseStatementsForContext("Do\n i = missing\nLoop While False")); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("body error = %v", err)
	}
}

func TestWhileWendExecutesUntilConditionIsFalse(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	source := "While i < 4\n i = i + 1\nWend"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("i")
	value, _ := got.Float64()
	if value != 4 {
		t.Fatalf("i = %v, want 4", value)
	}
}

func TestWhileWendSkipsBodyWhenConditionIsFalse(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	if err := ctx.Execute(parseStatementsForContext("While False\n i = i + 1\nWend")); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("i")
	value, _ := got.Float64()
	if value != 0 {
		t.Fatalf("i = %v, want 0", value)
	}
}

func TestWhileWendSupportsNestedLoops(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("outer", runtime.Long(0))
	_ = ctx.DeclareVariable("inner", runtime.Long(0))
	_ = ctx.DeclareVariable("total", runtime.Long(0))
	source := "While outer < 2\n outer = outer + 1\n inner = 0\n While inner < 3\n  inner = inner + 1\n  total = total + 1\n Wend\nWend"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("total")
	value, _ := got.Float64()
	if value != 6 {
		t.Fatalf("total = %v, want 6", value)
	}
}

func TestWhileWendPropagatesConditionAndBodyErrors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.Execute(parseStatementsForContext("While missing\nWend")); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("condition error = %v", err)
	}
	ctx = NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("ready", runtime.Boolean(true))
	if err := ctx.Execute(parseStatementsForContext("While ready\n value = missing\nWend")); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("body error = %v", err)
	}
}

func TestWhileWendDoesNotConsumeOtherLoopExitSignals(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	_ = ctx.DeclareVariable("i", runtime.Long(0))
	_ = ctx.DeclareVariable("j", runtime.Long(0))
	source := "For i = 1 To 2\n While True\n  j = j + 1\n  Exit For\n Wend\nNext i"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatal(err)
	}
	got, _ := ctx.Variables.Get("j")
	value, _ := got.Float64()
	if value != 1 {
		t.Fatalf("j = %v, want 1 (Exit For must pass through While)", value)
	}
}


func TestRegisterModuleRejectsUnknownProcedureSignatureTypes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "UnknownSignatureType",
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Consume",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "MissingRecord"},
					Passing: ast.ByVal,
				}},
			},
		},
	}
	if err := ctx.RegisterModule(module); err == nil || !strings.Contains(err.Error(), "MissingRecord") {
		t.Fatalf("RegisterModule error = %v, want unknown signature type MissingRecord", err)
	}
	if _, exists := ctx.modules["unknownsignaturetype"]; exists {
		t.Fatal("module with an invalid procedure signature was registered")
	}
}

func TestRegisterModuleAcceptsPrivateUDTInProcedureSignature(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "PrivateSignatureType",
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{
				Name: "LocalRecord",
				Fields: []*ast.VariableDeclarator{{
					Name: "Value",
					Type: &ast.TypeReference{Name: "Long"},
				}},
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Consume",
				Parameters: []*ast.Parameter{{
					Name: "value",
					Type: &ast.TypeReference{Name: "LocalRecord"},
					Passing: ast.ByVal,
				}},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule rejected a private module UDT in a procedure signature: %v", err)
	}
}


func TestRegisterModuleRejectsDuplicateEnumMembers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "DuplicateEnumMembers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{
				Name: "Color",
				Members: []*ast.EnumMember{{Name: "Red"}, {Name: "red"}},
			},
		},
	}
	if err := ctx.RegisterModule(module); err == nil || !strings.Contains(strings.ToLower(err.Error()), "duplicate member") {
		t.Fatalf("RegisterModule error = %v, want duplicate enum member", err)
	}
	if _, exists := ctx.modules["duplicateenummembers"]; exists {
		t.Fatal("module with duplicate enum members was registered")
	}
}

func TestRegisterModuleRejectsEnumMemberCollisionWithVariable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "EnumVariableCollision",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "State", Members: []*ast.EnumMember{{Name: "Ready"}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "ready",
				Type: &ast.TypeReference{Name: "Long"},
			}}},
		},
	}
	if err := ctx.RegisterModule(module); err == nil || !strings.Contains(strings.ToLower(err.Error()), "conflicts") {
		t.Fatalf("RegisterModule error = %v, want enum member/variable collision", err)
	}
	if _, exists := ctx.modules["enumvariablecollision"]; exists {
		t.Fatal("module with enum member/variable collision was registered")
	}
}



func TestRegisterModuleRejectsEnumMemberExternalProcedureCollision(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "EnumExternalCollision",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "State", Members: []*ast.EnumMember{{Name: "Ready"}}},
			&ast.ExternalDeclaration{Name: "Ready", Alias: "NativeReady"},
		},
	}
	if err := ctx.RegisterModule(module); err == nil || !strings.Contains(strings.ToLower(err.Error()), "external procedure") {
		t.Fatalf("RegisterModule error = %v, want external procedure collision", err)
	}
	if _, exists := ctx.modules["enumexternalcollision"]; exists {
		t.Fatal("module with an Enum/external procedure collision was registered")
	}
}

func TestRegisterModuleAllowsEnumMemberMatchingDeclareAlias(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "EnumExternalAlias",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "State", Members: []*ast.EnumMember{{Name: "Ready"}}},
			&ast.ExternalDeclaration{Name: "NativeReady", Alias: "Ready"},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule() error = %v, want Declare Alias to remain external metadata", err)
	}
}


func TestRegisterModuleRejectsEnumTypeNameCollisions(t *testing.T) {
	tests := []struct {
		name string
		declarations []ast.Declaration
	}{
		{
			name: "duplicate enum",
			declarations: []ast.Declaration{
				&ast.EnumDeclaration{Name: "State", Members: []*ast.EnumMember{{Name: "Ready"}}},
				&ast.EnumDeclaration{Name: "state", Members: []*ast.EnumMember{{Name: "Done"}}},
			},
		},
		{
			name: "enum and UDT",
			declarations: []ast.Declaration{
				&ast.UserTypeDeclaration{Name: "State", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: &ast.TypeReference{Name: "Long"}}}},
				&ast.EnumDeclaration{Name: "state", Members: []*ast.EnumMember{{Name: "Ready"}}},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{Name: "EnumTypeCollision", Kind: ast.StandardModule, Declarations: test.declarations}
			if err := ctx.RegisterModule(module); err == nil || !strings.Contains(strings.ToLower(err.Error()), "enum") {
				t.Fatalf("RegisterModule error = %v, want enum type collision", err)
			}
			if _, exists := ctx.modules["enumtypecollision"]; exists {
				t.Fatal("module with an Enum type collision was registered")
			}
		})
	}
}


func TestEvaluateQualifiedEnumMembers(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "EnumValues",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Name: "BaseValue", Value: parseExpressionForContext("4")},
			&ast.EnumDeclaration{
				Access: ast.PublicAccess,
				Name: "Color",
				Members: []*ast.EnumMember{
					{Name: "Red"},
					{Name: "Green"},
					{Name: "Blue", Value: parseExpressionForContext("BaseValue + 5")},
					{Name: "Yellow"},
				},
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		expression string
		want       int64
	}{
		{expression: "Color.Red", want: 0},
		{expression: "Color.Green", want: 1},
		{expression: "Color.Blue", want: 9},
		{expression: "Color.Yellow", want: 10},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Fatalf("Evaluate(%s): %v", test.expression, err)
		}
		actual, err := value.Int64()
		if err != nil || actual != test.want || value.Kind() != runtime.LongKind {
			t.Fatalf("Evaluate(%s) = %v (%s), want Long(%d), err=%v", test.expression, actual, value.Kind(), test.want, err)
		}
	}
}

func TestEvaluateQualifiedEnumMemberRejectsPrivateCrossModuleAccess(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	owner := &ast.Module{
		Name: "PrivateEnumOwner",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "SecretMode", Members: []*ast.EnumMember{{Name: "Hidden"}}},
		},
	}
	if err := ctx.RegisterModule(owner); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("SecretMode.Hidden")); !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("private Enum access error = %v, want unknown identifier", err)
	}
}


func TestEvaluateUnqualifiedPublicEnumMember(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "PublicEnumMembers",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Status", Members: []*ast.EnumMember{
				{Name: "Pending", Value: parseExpressionForContext("7")},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("Pending + 1"))
	if err != nil {
		t.Fatal(err)
	}
	actual, err := value.Int64()
	if err != nil || actual != 8 {
		t.Fatalf("Pending + 1 = %d, err=%v; want 8", actual, err)
	}
}

func TestEvaluateUnqualifiedAmbiguousPublicEnumMember(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, module := range []*ast.Module{
		{Name: "FirstEnum", Kind: ast.StandardModule, Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "FirstStatus", Members: []*ast.EnumMember{{Name: "Shared"}}},
		}},
		{Name: "SecondEnum", Kind: ast.StandardModule, Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "SecondStatus", Members: []*ast.EnumMember{{Name: "Shared"}}},
		}},
	} {
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("Shared")); !errors.Is(err, ErrAmbiguousIdentifier) {
		t.Fatalf("ambiguous Enum member error = %v, want ErrAmbiguousIdentifier", err)
	}
}


func TestEvaluateUnqualifiedPrivateEnumMemberInOwningModule(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "PrivateEnumLocal",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Name: "InternalState", Members: []*ast.EnumMember{{Name: "InternalReady", Value: parseExpressionForContext("12")}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	ctx.currentModule = ctx.modules["privateenumlocal"]
	value, err := ctx.Evaluate(parseExpressionForContext("InternalReady"))
	if err != nil {
		t.Fatal(err)
	}
	actual, err := value.Int64()
	if err != nil || actual != 12 {
		t.Fatalf("InternalReady = %d, err=%v; want 12", actual, err)
	}
}


func TestRegisterModuleSupportsEnumTypedVariables(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "EnumTypedStorage",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{Access: ast.PublicAccess, Name: "Color", Members: []*ast.EnumMember{{Name: "Red"}, {Name: "Green"}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "selectedColor", Type: &ast.TypeReference{Name: "Color"}},
			}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule(): %v", err)
	}
	cell, err := ctx.modules["enumtypedstorage"].variables.findVariable("selectedColor")
	if err != nil {
		t.Fatal(err)
	}
	if cell.declaredKind != runtime.LongKind || !cell.hasDeclaredKind {
		t.Fatalf("Enum variable declared kind = %v (typed=%v), want Long", cell.declaredKind, cell.hasDeclaredKind)
	}
	if !strings.EqualFold(cell.declaredEnumType, "Color") || cell.declaredEnumIdentity == "" {
		t.Fatalf("Enum variable identity = %q (%q), want Color with a declaration identity", cell.declaredEnumType, cell.declaredEnumIdentity)
	}
	value, err := cell.currentValue()
	if err != nil {
		t.Fatal(err)
	}
	if value.Kind() != runtime.LongKind {
		t.Fatalf("Enum variable default kind = %v, want Long", value.Kind())
	}
	if err := cell.assignValue(runtime.Integer(3), ast.LetAssignment); err != nil {
		t.Fatalf("assign integer to Enum variable: %v", err)
	}
	value, _ = cell.currentValue()
	if number, _ := value.Int64(); number != 3 || value.Kind() != runtime.LongKind {
		t.Fatalf("Enum variable after assignment = %v (%v), want Long(3)", number, value.Kind())
	}
}

func TestPrivateEnumTypedVariablesKeepDistinctDeclarationIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"FirstPrivateEnum", "SecondPrivateEnum"} {
		module := &ast.Module{
			Name: name,
			Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.EnumDeclaration{Name: "Mode", Members: []*ast.EnumMember{{Name: "Off"}, {Name: "On"}}},
				&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
					{Name: "currentMode", Type: &ast.TypeReference{Name: "Mode"}},
				}},
			},
		}
		if err := ctx.RegisterModule(module); err != nil {
			t.Fatalf("RegisterModule(%s): %v", name, err)
		}
	}
	first, _ := ctx.modules["firstprivateenum"].variables.findVariable("currentMode")
	second, _ := ctx.modules["secondprivateenum"].variables.findVariable("currentMode")
	if first == nil || second == nil || first.declaredEnumIdentity == "" || second.declaredEnumIdentity == "" {
		t.Fatal("expected both Enum variables to retain declaration identities")
	}
	if first.declaredEnumIdentity == second.declaredEnumIdentity {
		t.Fatalf("same-named Private Enums share identity %q", first.declaredEnumIdentity)
	}
}


func TestExecuteLSetUDTStatementReinterpretsBytes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	sourceLayout, err := NewVBAUDTLayout("Packed", []VBAUDTFieldLayout{{Name: "Bits", Kind: runtime.LongKind, Offset: 0}})
	if err != nil { t.Fatal(err) }
	sourceLayout.TypeIdentity = "Project:Module:Packed"
	destinationLayout, err := NewVBAUDTLayout("Pair", []VBAUDTFieldLayout{
		{Name: "Low", Kind: runtime.IntegerKind, Offset: 0},
		{Name: "High", Kind: runtime.IntegerKind, Offset: 2},
	})
	if err != nil { t.Fatal(err) }
	destinationLayout.TypeIdentity = "Project:Module:Pair"
	if err := ctx.RegisterVBAUDTLayout(sourceLayout); err != nil { t.Fatal(err) }
	if err := ctx.RegisterVBAUDTLayout(destinationLayout); err != nil { t.Fatal(err) }
	source := runtime.UserDefinedValueWithIdentity("Packed", sourceLayout.TypeIdentity, map[string]runtime.Variant{"Bits": runtime.Long(int32(0x00020001))})
	destination := runtime.UserDefinedValueWithIdentity("Pair", destinationLayout.TypeIdentity, map[string]runtime.Variant{
		"Low": runtime.Integer(0), "High": runtime.Integer(0),
	})
	if err := ctx.Variables.DeclareUserDefinedType("source", source, "Packed", sourceLayout.TypeIdentity, false); err != nil { t.Fatal(err) }
	if err := ctx.Variables.DeclareUserDefinedType("destination", destination, "Pair", destinationLayout.TypeIdentity, false); err != nil { t.Fatal(err) }
	tokens, lexDiagnostics := lexer.New("LSet destination = source").Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
	if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
	if err := ctx.ExecuteStatement(statements[0]); err != nil { t.Fatalf("execute LSet: %v", err) }
	got, err := ctx.Variables.Get("destination")
	if err != nil { t.Fatal(err) }
	for field, want := range map[string]int64{"Low": 1, "High": 2} {
		value, fieldErr := got.Field(field)
		if fieldErr != nil { t.Fatal(fieldErr) }
		actual, intErr := value.Int64()
		if intErr != nil || actual != want { t.Fatalf("%s = %d, %v; want %d", field, actual, intErr, want) }
	}
	identity, err := got.UserDefinedTypeIdentity()
	if err != nil || identity != destinationLayout.TypeIdentity { t.Fatalf("destination identity = %q, %v", identity, err) }
}


func TestExecuteLSetFixedLengthStringFromVBASource(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.Variables.Declare("destination", runtime.String("xxxxx"), false); err != nil { t.Fatal(err) }
	if err := ctx.Variables.Declare("source", runtime.String("abc"), false); err != nil { t.Fatal(err) }
	ctx.Variables.values[normalizeIdentifier("destination")].fixedStringLength = 5
	tokens, lexDiagnostics := lexer.New("LSet destination = source").Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
	if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
	if err := ctx.ExecuteStatement(statements[0]); err != nil { t.Fatalf("execute LSet: %v", err) }
	got, err := ctx.Variables.Get("destination")
	if err != nil { t.Fatal(err) }
	actual, err := got.Text()
	if err != nil || actual != "abc  " { t.Fatalf("destination = %q, %v; want %q", actual, err, "abc  ") }
}


func TestExecuteRSetFixedLengthStringFromVBASource(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.Variables.Declare("destination", runtime.String("xxxxx"), false); err != nil { t.Fatal(err) }
	if err := ctx.Variables.Declare("source", runtime.String("abc"), false); err != nil { t.Fatal(err) }
	ctx.Variables.values[normalizeIdentifier("destination")].fixedStringLength = 5
	tokens, lexDiagnostics := lexer.New("RSet destination = source").Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
	statements, parseDiagnostics := parser.New(tokens).ParseStatements()
	if len(parseDiagnostics) != 0 { t.Fatalf("parser diagnostics: %+v", parseDiagnostics) }
	if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
	if err := ctx.ExecuteStatement(statements[0]); err != nil { t.Fatalf("execute RSet: %v", err) }
	got, err := ctx.Variables.Get("destination")
	if err != nil { t.Fatal(err) }
	actual, err := got.Text()
	if err != nil || actual != "  abc" { t.Fatalf("destination = %q, %v; want %q", actual, err, "  abc") }
}


func TestExecuteFixedLengthStringLSetAndRSetFromModuleDeclarations(t *testing.T) {
	for _, tc := range []struct {
		name, statement, want string
	}{
		{name: "LSet", statement: "LSet destination = source", want: "abc  "},
		{name: "RSet", statement: "RSet destination = source", want: "  abc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "Private destination As String * 5\nPrivate source As String\n"
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 { t.Fatalf("module lexer diagnostics: %+v", lexDiagnostics) }
			module, parseDiagnostics := parser.New(tokens).ParseModule("FixedStringModule", ast.StandardModule)
			if len(parseDiagnostics) != 0 { t.Fatalf("module parser diagnostics: %+v", parseDiagnostics) }

			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.RegisterModule(module); err != nil { t.Fatalf("RegisterModule: %v", err) }
			moduleRuntime := ctx.modules[normalizeIdentifier(module.Name)]
			if moduleRuntime == nil { t.Fatal("registered module runtime is missing") }
			destination, err := moduleRuntime.variables.findVariable("destination")
			if err != nil { t.Fatal(err) }
			if destination.fixedStringLength != 5 {
				t.Fatalf("module destination fixed length = %d, want 5", destination.fixedStringLength)
			}
			if err := moduleRuntime.variables.Assign("source", runtime.String("abc"), ast.LetAssignment); err != nil { t.Fatal(err) }

			previousVariables, previousModule := ctx.Variables, ctx.currentModule
			ctx.Variables, ctx.currentModule = moduleRuntime.variables, moduleRuntime
			defer func() { ctx.Variables, ctx.currentModule = previousVariables, previousModule }()

			statementTokens, statementLexDiagnostics := lexer.New(tc.statement).Scan()
			if len(statementLexDiagnostics) != 0 { t.Fatalf("statement lexer diagnostics: %+v", statementLexDiagnostics) }
			statements, statementParseDiagnostics := parser.New(statementTokens).ParseStatements()
			if len(statementParseDiagnostics) != 0 { t.Fatalf("statement parser diagnostics: %+v", statementParseDiagnostics) }
			if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
			if err := ctx.ExecuteStatement(statements[0]); err != nil { t.Fatalf("execute %s: %v", tc.name, err) }
			got, err := moduleRuntime.variables.Get("destination")
			if err != nil { t.Fatal(err) }
			actual, err := got.Text()
			if err != nil || actual != tc.want { t.Fatalf("destination = %q, %v; want %q", actual, err, tc.want) }
		})
	}
}


func TestExecuteFixedLengthStringAssignmentFromLocalDeclaration(t *testing.T) {
	for _, tc := range []struct{name, statement, want string}{
		{name:"LSet", statement:"LSet destination = source", want:"abc  "},
		{name:"RSet", statement:"RSet destination = source", want:"  abc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
			declarations := parseStatementsForContext("Dim destination As String * 5\nDim source As String")
			for _, declaration := range declarations {
				if err:=ctx.ExecuteStatement(declaration); err!=nil { t.Fatalf("execute declaration: %v",err) }
			}
			cell,err:=ctx.Variables.findVariable("destination")
			if err!=nil { t.Fatal(err) }
			if cell.fixedStringLength!=5 { t.Fatalf("fixed length=%d, want 5",cell.fixedStringLength) }
			if err:=ctx.Variables.Assign("source",runtime.String("abc"),ast.LetAssignment);err!=nil { t.Fatal(err) }
			if err:=ctx.Execute(parseStatementsForContext(tc.statement));err!=nil { t.Fatalf("execute %s: %v",tc.name,err) }
			got,err:=ctx.Variables.Get("destination");if err!=nil {t.Fatal(err)}
			actual,err:=got.Text();if err!=nil||actual!=tc.want {t.Fatalf("destination=%q, %v; want %q",actual,err,tc.want)}
		})
	}
}

func TestExecuteRSetUDTFixedLengthStringField(t *testing.T) {
	moduleSource := "Private Type Record\nName As String * 5\nEnd Type\nPrivate record As Record\nPrivate source As String"
	tokens,lexDiagnostics:=lexer.New(moduleSource).Scan()
	if len(lexDiagnostics)!=0 { t.Fatalf("module lexer diagnostics: %+v",lexDiagnostics) }
	module,parseDiagnostics:=parser.New(tokens).ParseModule("FixedStringUDT",ast.StandardModule)
	if len(parseDiagnostics)!=0 { t.Fatalf("module parser diagnostics: %+v",parseDiagnostics) }
	ctx:=NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
	if err:=ctx.RegisterModule(module);err!=nil { t.Fatalf("RegisterModule: %v",err) }
	moduleRuntime:=ctx.modules[normalizeIdentifier(module.Name)]
	if moduleRuntime==nil {t.Fatal("module runtime missing")}
	if err:=moduleRuntime.variables.Assign("source",runtime.String("abc"),ast.LetAssignment);err!=nil {t.Fatal(err)}
	previousVariables,previousModule:=ctx.Variables,ctx.currentModule
	ctx.Variables,ctx.currentModule=moduleRuntime.variables,moduleRuntime
	defer func(){ctx.Variables,ctx.currentModule=previousVariables,previousModule}()
	if err:=ctx.Execute(parseStatementsForContext("RSet record.Name = source"));err!=nil {t.Fatalf("execute RSet on UDT field: %v",err)}
	record,err:=moduleRuntime.variables.Get("record");if err!=nil {t.Fatal(err)}
	value,err:=record.Field("Name");if err!=nil {t.Fatal(err)}
	actual,err:=value.Text();if err!=nil||actual!="  abc" {t.Fatalf("record.Name=%q, %v; want %q",actual,err,"  abc")}
}


func TestSelectStatementEvaluatesSelectorOnceAndStopsAtFirstMatchingTest(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	selectorCalls := 0
	testCalls := make([]int64, 0, 4)
	if err := ctx.RegisterBuiltinFunction("SelectorValue", func([]runtime.Variant) (runtime.Variant, error) {
		selectorCalls++
		return runtime.Long(2), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterBuiltinFunction("CaseValue", func(arguments []runtime.Variant) (runtime.Variant, error) {
		if len(arguments) != 1 {
			t.Fatalf("CaseValue received %d arguments, want one", len(arguments))
		}
		value, err := arguments[0].Int64()
		if err != nil {
			return runtime.Variant{}, err
		}
		testCalls = append(testCalls, value)
		return runtime.Long(int32(value)), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("result", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	program := parseStatementsForContext(
		"Select Case SelectorValue()\n" +
			"Case CaseValue(1), CaseValue(2), CaseValue(3)\n" +
			" result = 42\n" +
			"Case CaseValue(4)\n" +
			" result = 99\n" +
			"Case Else\n" +
			" result = -1\n" +
			"End Select",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute Select Case: %v", err)
	}
	if selectorCalls != 1 {
		t.Fatalf("selector evaluated %d times, want exactly once", selectorCalls)
	}
	if len(testCalls) != 2 || testCalls[0] != 1 || testCalls[1] != 2 {
		t.Fatalf("evaluated Case tests = %v, want [1 2] only", testCalls)
	}
	result, err := ctx.Resolve("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := result.Int64(); valueErr != nil || got != 42 {
		t.Fatalf("result = %v, %v; want 42", result, valueErr)
	}
}


func TestVBADefaultButton4RuntimeConstantValueAndShadowing(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	got, err := ctx.Resolve("vbDefaultButton4")
	if err != nil {
		t.Fatalf("Resolve(vbDefaultButton4): %v", err)
	}
	if value, err := got.Int64(); err != nil || value != 768 {
		t.Fatalf("vbDefaultButton4 = %v, %v; want 768", got, err)
	}
	if err := ctx.DeclareVariable("vbDefaultButton4", runtime.Long(42)); err != nil {
		t.Fatal(err)
	}
	got, err = ctx.Resolve("VBDEFAULTBUTTON4")
	if err != nil {
		t.Fatalf("Resolve shadowed vbDefaultButton4: %v", err)
	}
	if value, err := got.Int64(); err != nil || value != 42 {
		t.Fatalf("shadowed vbDefaultButton4 = %v, %v; want 42", got, err)
	}
}


func TestTypedNumericLetAssignmentUsesMSVBAL30Coercion(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.ExecuteStatement(&ast.LocalDeclarationStatement{
		Declaration: &ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
			{Name: "rounded", Type: &ast.TypeReference{Name: "Long"}},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		expression string
		want int64
	}{{"2.5", 2}, {"3.5", 4}} {
		if err := ctx.ExecuteStatement(assignment("rounded", tc.expression, ast.LetAssignment)); err != nil {
			t.Fatalf("assign %s: %v", tc.expression, err)
		}
		got, err := ctx.Variables.Get("rounded")
		if err != nil {
			t.Fatal(err)
		}
		if value, _ := got.Int64(); value != tc.want {
			t.Errorf("rounded after %s = %d, want %d", tc.expression, value, tc.want)
		}
	}

	if err := ctx.Variables.DeclareTyped("floating", runtime.Double(0), runtime.DoubleKind, false); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Variables.Assign("floating", runtime.Double(math.Inf(1)), ast.LetAssignment); !errors.Is(err, runtime.ErrOverflow) {
		t.Fatalf("assign +Inf to typed Double error = %v, want Overflow", err)
	}
}


func TestTypedNumericLetAssignmentCoercesUDTField(t *testing.T) {
	moduleSource := "Private Type Record\nCount As Long\nEnd Type\nPrivate record As Record"
	tokens, lexDiagnostics := lexer.New(moduleSource).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("module lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("NumericUDTField", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("module parser diagnostics: %+v", parseDiagnostics)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule: %v", err)
	}
	moduleRuntime := ctx.modules[normalizeIdentifier(module.Name)]
	if moduleRuntime == nil {
		t.Fatal("module runtime missing")
	}
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = moduleRuntime.variables, moduleRuntime
	defer func() { ctx.Variables, ctx.currentModule = previousVariables, previousModule }()
	if err := ctx.Execute(parseStatementsForContext("record.Count = 2.5")); err != nil {
		t.Fatalf("assign numeric UDT field: %v", err)
	}
	record, err := moduleRuntime.variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	value, err := record.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("record.Count = %d, %v; want 2", got, valueErr)
	}
	if err := ctx.Execute(parseStatementsForContext("record.Count = 3.5")); err != nil {
		t.Fatalf("assign second numeric UDT field: %v", err)
	}
	record, err = moduleRuntime.variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	value, err = record.Field("Count")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 4 {
		t.Fatalf("record.Count = %d, %v; want 4", got, valueErr)
	}
}


func TestTypedNumericLetAssignmentCoercesArrayElements(t *testing.T) {
	moduleSource := "Private counts() As Long"
	tokens, lexDiagnostics := lexer.New(moduleSource).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("module lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("NumericArrayElement", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("module parser diagnostics: %+v", parseDiagnostics)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule: %v", err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim counts(0 To 1)\ncounts(0) = 2.5\ncounts(1) = 3.5",
	)); err != nil {
		t.Fatalf("assign typed numeric array elements: %v", err)
	}
	for index, item := range []struct {
		expression string
		want       int64
	}{{"counts(0)", 2}, {"counts(1)", 4}} {
		value, err := ctx.Evaluate(parseExpressionForContext(item.expression))
		if err != nil {
			t.Fatalf("read counts(%d): %v", index, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != item.want {
			t.Fatalf("%s = %d, %v; want %d", item.expression, got, valueErr, item.want)
		}
	}
}
