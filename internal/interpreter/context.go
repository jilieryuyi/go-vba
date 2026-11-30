package interpreter

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var ErrUnsupportedStatement = errors.New("unsupported VBA statement")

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

func (c *EvaluationContext) declareLocal(declaration ast.Declaration) error {
	switch node := declaration.(type) {
	case *ast.VariableDeclaration:
		if node.IsWithEvents {
			return fmt.Errorf("%w: WithEvents declaration", ErrUnsupportedStatement)
		}
		for _, item := range node.Variables {
			if item == nil {
				continue
			}
			if len(item.Dimensions) != 0 {
				return fmt.Errorf("%w: array declaration %s", ErrUnsupportedStatement, item.Name)
			}
			initial, kind, typed, err := variableDefault(item.Type)
			if err != nil {
				return fmt.Errorf("declare %s: %w", item.Name, err)
			}
			if typed {
				if err := c.Variables.DeclareTyped(item.Name, initial, kind, false); err != nil {
					return err
				}
			} else if err := c.Variables.Declare(item.Name, initial, false); err != nil {
				return err
			}
		}
		return nil
	case *ast.ConstantDeclaration:
		value, err := c.Evaluate(node.Value)
		if err != nil {
			return err
		}
		if node.Type != nil {
			_, kind, typed, typeErr := variableDefault(node.Type)
			if typeErr != nil {
				return typeErr
			}
			if typed {
				value, err = runtime.Convert(value, kind)
				if err != nil {
					return err
				}
			}
		}
		return c.Variables.Declare(node.Name, value, true)
	default:
		return fmt.Errorf("%w: declaration %T", ErrUnsupportedStatement, declaration)
	}
}

func variableDefault(reference *ast.TypeReference) (runtime.Variant, runtime.Kind, bool, error) {
	if reference == nil || reference.IsVariant {
		return runtime.Empty(), runtime.EmptyKind, false, nil
	}
	if reference.IsObject {
		return runtime.Nothing(), runtime.NothingKind, false, nil
	}
	switch strings.ToLower(reference.Name) {
	case "variant":
		return runtime.Empty(), runtime.EmptyKind, false, nil
	case "object":
		return runtime.Nothing(), runtime.NothingKind, false, nil
	case "boolean":
		return runtime.Boolean(false), runtime.BooleanKind, true, nil
	case "byte":
		return runtime.Byte(0), runtime.ByteKind, true, nil
	case "integer":
		return runtime.Integer(0), runtime.IntegerKind, true, nil
	case "long":
		return runtime.Long(0), runtime.LongKind, true, nil
	case "longlong":
		return runtime.LongLong(0), runtime.LongLongKind, true, nil
	case "longptr":
		return runtime.LongPtr(0), runtime.LongPtrKind, true, nil
	case "single":
		return runtime.Single(0), runtime.SingleKind, true, nil
	case "double":
		return runtime.Double(0), runtime.DoubleKind, true, nil
	case "currency":
		return runtime.Currency(0), runtime.CurrencyKind, true, nil
	case "date":
		return runtime.Date(time.Time{}), runtime.DateKind, true, nil
	case "string":
		return runtime.String(""), runtime.StringKind, true, nil
	case "decimal":
		value, err := runtime.CDec(runtime.Long(0))
		return value, runtime.DecimalKind, true, err
	default:
		return runtime.Variant{}, 0, false, fmt.Errorf("unsupported declaration type %q", reference.Name)
	}
}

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
	case *ast.LocalDeclarationStatement:
		return c.declareLocal(node.Declaration)
	case *ast.IfStatement:
		for _, branch := range node.Branches {
			if branch == nil {
				continue
			}
			condition, err := c.Evaluate(branch.Condition)
			if err != nil {
				return err
			}
			condition, err = runtime.CBool(condition)
			if err != nil {
				return err
			}
			matched, err := condition.Bool()
			if err != nil {
				return err
			}
			if matched {
				return c.Execute(branch.Body)
			}
		}
		return c.Execute(node.ElseBody)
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
