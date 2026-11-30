package interpreter

import (
	"errors"
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var ErrUnsupportedStatement = errors.New("unsupported VBA statement")

// EvaluationContext owns the module options and the active procedure
// environment for one execution. It deliberately has no Office dependencies.
type EvaluationContext struct {
	Options   semantic.ModuleOptions
	Variables *Environment
}

func NewEvaluationContext(options semantic.ModuleOptions) *EvaluationContext {
	return &EvaluationContext{Options: options, Variables: NewEnvironment()}
}

func (c *EvaluationContext) DeclareVariable(name string, initial runtime.Variant) error {
	if c == nil {
		return ErrInvalidAssignment
	}
	return c.Variables.Declare(name, initial, false)
}

func (c *EvaluationContext) DeclareConstant(name string, value runtime.Variant) error {
	if c == nil {
		return ErrInvalidAssignment
	}
	return c.Variables.Declare(name, value, true)
}

// Resolve implements the expression Resolver contract. Without Option
// Explicit, an unresolved identifier is materialized as an Empty Variant.
func (c *EvaluationContext) Resolve(name string) (runtime.Variant, error) {
	if c == nil || c.Variables == nil {
		return runtime.Variant{}, ErrUnknownVariable
	}
	value, err := c.Variables.Get(name)
	if err == nil {
		return value, nil
	}
	if !errors.Is(err, ErrUnknownVariable) || c.Options.Explicit {
		return runtime.Variant{}, fmt.Errorf("%w: %s", ErrUnknownIdentifier, name)
	}
	if declareErr := c.Variables.Declare(name, runtime.Empty(), false); declareErr != nil {
		return runtime.Variant{}, declareErr
	}
	return runtime.Empty(), nil
}

func (c *EvaluationContext) Evaluate(expression ast.Expression) (runtime.Variant, error) {
	if c == nil {
		return runtime.Variant{}, ErrUnknownVariable
	}
	return EvaluateExpression(expression, c.Resolve, c.Options)
}

func (c *EvaluationContext) assign(name string, value runtime.Variant, kind ast.AssignmentKind) error {
	_, err := c.Variables.Get(name)
	if errors.Is(err, ErrUnknownVariable) {
		if c.Options.Explicit {
			return fmt.Errorf("%w: %s", ErrUnknownIdentifier, name)
		}
		if declareErr := c.Variables.Declare(name, runtime.Empty(), false); declareErr != nil {
			return declareErr
		}
	} else if err != nil {
		return err
	}
	return c.Variables.Assign(name, value, kind)
}

// ExecuteStatement runs the currently supported statement subset:
// assignment, expression statements, and nested blocks.
func (c *EvaluationContext) ExecuteStatement(statement ast.Statement) error {
	if c == nil || statement == nil {
		return ErrUnsupportedStatement
	}
	switch node := statement.(type) {
	case *ast.BlockStatement:
		for _, child := range node.Statements {
			if err := c.ExecuteStatement(child); err != nil {
				return err
			}
		}
		return nil
	case *ast.ExpressionStatement:
		_, err := c.Evaluate(node.Expression)
		return err
	case *ast.AssignmentStatement:
		target, ok := node.Target.(*ast.IdentifierExpression)
		if !ok || target == nil {
			return fmt.Errorf("%w: assignment target %T", ErrInvalidAssignment, node.Target)
		}
		value, err := c.Evaluate(node.Value)
		if err != nil {
			return err
		}
		return c.assign(target.Name, value, node.Kind)
	default:
		return fmt.Errorf("%w: %T", ErrUnsupportedStatement, statement)
	}
}

func (c *EvaluationContext) Execute(statements []ast.Statement) error {
	for _, statement := range statements {
		if err := c.ExecuteStatement(statement); err != nil {
			return err
		}
	}
	return nil
}
