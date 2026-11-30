package interpreter

import (
	"errors"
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
		Value: parseExpressionForContext(source),
		Kind: kind,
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

func TestEnvironmentUsesCaseInsensitiveNamesAndCopiesValues(t *testing.T) {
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

func TestEvaluationContextExecutesNestedBlocksAndPropagatesErrors(t *testing.T) {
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
	if err := ctx.ExecuteStatement(&ast.IfStatement{}); !errors.Is(err, ErrUnsupportedStatement) {
		t.Fatalf("unsupported statement error = %v", err)
	}
}
