package interpreter

import (
	"fmt"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func (c *EvaluationContext) evaluateArrayArguments(arguments []*ast.Argument) ([]int64, error) {
	if len(arguments) == 0 {
		return nil, fmt.Errorf("%w: array access requires at least one subscript", ErrUnsupportedArgument)
	}
	indices := make([]int64, len(arguments))
	for i, argument := range arguments {
		if argument == nil || argument.Value == nil || argument.Name != "" {
			return nil, fmt.Errorf("%w: array subscript %d must be positional", ErrUnsupportedArgument, i+1)
		}
		value, err := c.Evaluate(argument.Value)
		if err != nil {
			return nil, err
		}
		converted, err := runtime.Convert(value, runtime.LongKind)
		if err != nil {
			return nil, err
		}
		indices[i], err = converted.Int64()
		if err != nil {
			return nil, err
		}
	}
	return indices, nil
}

func (c *EvaluationContext) evaluateArrayBounds(dimensions []*ast.ArrayBound) ([]runtime.ArrayBound, error) {
	if len(dimensions) == 0 {
		return nil, fmt.Errorf("%w: array bounds are empty", ErrUnsupportedStatement)
	}
	bounds := make([]runtime.ArrayBound, len(dimensions))
	for i, dimension := range dimensions {
		if dimension == nil || dimension.Upper == nil {
			return nil, fmt.Errorf("%w: invalid array dimension %d", ErrUnsupportedStatement, i+1)
		}
		lower := int64(c.Options.Base)
		if dimension.Lower != nil {
			value, err := c.Evaluate(dimension.Lower)
			if err != nil {
				return nil, err
			}
			converted, err := runtime.Convert(value, runtime.LongKind)
			if err != nil {
				return nil, err
			}
			lower, err = converted.Int64()
			if err != nil {
				return nil, err
			}
		}
		value, err := c.Evaluate(dimension.Upper)
		if err != nil {
			return nil, err
		}
		converted, err := runtime.Convert(value, runtime.LongKind)
		if err != nil {
			return nil, err
		}
		upper, err := converted.Int64()
		if err != nil {
			return nil, err
		}
		bounds[i] = runtime.ArrayBound{Lower: lower, Upper: upper}
	}
	return bounds, nil
}

func (c *EvaluationContext) executeReDim(statement *ast.ReDimStatement) error {
	if statement == nil || len(statement.Targets) == 0 {
		return ErrUnsupportedStatement
	}
	for _, target := range statement.Targets {
		if target == nil {
			return ErrUnsupportedStatement
		}
		cell, err := c.Variables.findVariable(target.Name)
		if err != nil {
			return err
		}
		if cell.arrayFixed {
			return fmt.Errorf("%w: ReDim cannot resize fixed array %s", ErrInvalidAssignment, target.Name)
		}
		current, err := cell.currentValue()
		if err != nil {
			return err
		}
		if current.Kind() != runtime.ArrayKind {
			return fmt.Errorf("%w: ReDim target %s is not an array", ErrInvalidAssignment, target.Name)
		}
		bounds, err := c.evaluateArrayBounds(target.Dimensions)
		if err != nil {
			return err
		}
		resized, err := current.ReDim(bounds, statement.Preserve)
		if err != nil {
			return fmt.Errorf("ReDim %s: %w", target.Name, err)
		}
		if err := cell.assignValue(resized, ast.LetAssignment); err != nil {
			return err
		}
	}
	return nil
}

func (c *EvaluationContext) executeErase(statement *ast.EraseStatement) error {
	if statement == nil || len(statement.Names) == 0 {
		return ErrUnsupportedStatement
	}
	for _, name := range statement.Names {
		cell, err := c.Variables.findVariable(name)
		if err != nil {
			return err
		}
		current, err := cell.currentValue()
		if err != nil {
			return err
		}
		if current.Kind() != runtime.ArrayKind {
			return fmt.Errorf("%w: Erase target %s is not an array", ErrInvalidAssignment, name)
		}
		cleared, err := current.EraseArray(cell.arrayFixed)
		if err != nil {
			return err
		}
		if err := cell.assignValue(cleared, ast.LetAssignment); err != nil {
			return err
		}
	}
	return nil
}
