// Package interpreter evaluates VBA AST nodes using the independent runtime value model.
package interpreter

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/token"
)

var (
	ErrUnsupportedExpression = errors.New("unsupported VBA expression")
	ErrUnknownIdentifier     = errors.New("unknown VBA identifier")
	ErrUnsupportedCompare    = errors.New("Option Compare Database requires a host collation provider")
)

// readObjectMember reads a member of an opaque object on behalf of VBA source
// code. A class instance may be inside its own Class_Terminate callback, where
// the host-facing reader is intentionally gated by beginInvocation; the
// instance's own frame therefore takes the termination permit path.
func readObjectMember(object runtime.Object, name string) (runtime.Variant, error) {
	if instance, ok := object.(*classInstance); ok {
		return instance.readSourceMember(name)
	}
	reader, ok := object.(runtime.MemberReader)
	if !ok {
		return runtime.Variant{}, fmt.Errorf("%w: host object does not expose readable member %s", ErrUnsupportedExpression, name)
	}
	return reader.ReadMember(name)
}

// Resolver supplies values for identifiers. The evaluator never reaches into a
// project, module, Office object model, or host implementation directly.
type Resolver func(name string) (runtime.Variant, error)

// EvaluateExpression evaluates the supported expression AST subset. Binary
// operands are evaluated eagerly, matching VBA's non-short-circuit And/Or
// behavior. Module options are explicit so Option Compare cannot leak between
// modules or depend on global interpreter state.
func EvaluateExpression(expression ast.Expression, resolve Resolver, options semantic.ModuleOptions) (runtime.Variant, error) {
	return evaluateExpression(expression, resolve, options, nil, nil)
}

// EvaluateExpressionWithCall evaluates expressions and delegates procedure calls
// to the owning evaluation context, preserving recursive call support.
func EvaluateExpressionWithCall(expression ast.Expression, resolve Resolver, options semantic.ModuleOptions, call func(*ast.CallExpression) (runtime.Variant, error)) (runtime.Variant, error) {
	return EvaluateExpressionWithCallAndMember(expression, resolve, options, call, nil)
}

// EvaluateExpressionWithCallAndMember delegates calls and host/module member
// resolution to the owning evaluation context.
func EvaluateExpressionWithCallAndMember(
	expression ast.Expression,
	resolve Resolver,
	options semantic.ModuleOptions,
	call func(*ast.CallExpression) (runtime.Variant, error),
	member func(*ast.MemberExpression) (runtime.Variant, bool, error),
) (runtime.Variant, error) {
	return evaluateExpression(expression, resolve, options, call, member)
}

func evaluateExpression(
	expression ast.Expression,
	resolve Resolver,
	options semantic.ModuleOptions,
	call func(*ast.CallExpression) (runtime.Variant, error),
	member func(*ast.MemberExpression) (runtime.Variant, bool, error),
) (runtime.Variant, error) {
	if expression == nil {
		return runtime.Variant{}, ErrUnsupportedExpression
	}

	switch node := expression.(type) {
	case *ast.ParenthesizedExpression:
		return evaluateExpression(node.Inner, resolve, options, call, member)
	case *ast.LiteralExpression:
		return evaluateLiteral(node.Token)
	case *ast.MissingExpression:
		return runtime.Missing(), nil
	case *ast.NewExpression:
		if resolve == nil {
			return runtime.Variant{}, fmt.Errorf("%w: New %s requires an evaluation context", ErrUnsupportedExpression, node.TypeName)
		}
		lookup := "__new_class__:" + node.TypeName
		if strings.TrimSpace(node.ProjectIdentity) != "" {
			lookup = "__new_class_identity__:" + node.ProjectIdentity + "\x00" + node.TypeName
		} else if strings.Contains(node.TypeName, ".") {
			// The final component is the Class Module name; preceding
			// components are project-reference aliases.
			lookup = "__new_class_reference__:" + strings.ReplaceAll(node.TypeName, ".", "\x00")
		}
		value, err := resolve(lookup)
		if err != nil {
			return runtime.Variant{}, err
		}
		return value, nil
	case *ast.IdentifierExpression:
		if resolve == nil {
			return runtime.Variant{}, fmt.Errorf("%w: %s", ErrUnknownIdentifier, node.Name)
		}
		value, err := resolve(node.Name)
		if err != nil {
			return runtime.Variant{}, err
		}
		return value.Clone(), nil
	case *ast.UnaryExpression:
		value, err := evaluateExpression(node.Operand, resolve, options, call, member)
		if err != nil {
			return runtime.Variant{}, err
		}
		switch {
		case node.Operator.Kind == token.Plus:
			return value, nil
		case node.Operator.Kind == token.Minus:
			return runtime.Sub(runtime.Long(0), value)
		case node.Operator.Kind == token.Keyword && strings.EqualFold(node.Operator.Lexeme, "not"):
			return runtime.EvalUnary(runtime.UnaryNot, value)
		default:
			return runtime.Variant{}, fmt.Errorf("%w: unary operator %q", ErrUnsupportedExpression, node.Operator.Lexeme)
		}
	case *ast.CallExpression:
		if call == nil {
			return runtime.Variant{}, fmt.Errorf("%w: procedure call requires an evaluation context", ErrUnsupportedExpression)
		}
		return call(node)
	case *ast.IndexExpression:
		if node.Target == nil || len(node.Indices) == 0 {
			return runtime.Variant{}, fmt.Errorf("%w: array index requires a target and at least one subscript", ErrUnsupportedExpression)
		}
		array, err := evaluateExpression(node.Target, resolve, options, call, member)
		if err != nil {
			return runtime.Variant{}, err
		}
		indices, err := evaluateArrayIndexExpressions(node.Indices, func(expression ast.Expression) (runtime.Variant, error) {
			return evaluateExpression(expression, resolve, options, call, member)
		})
		if err != nil {
			return runtime.Variant{}, errors.Join(err, closeOwnedObjectReferencesSafely(array))
		}
		value, err := array.ArrayAt(indices)
		arrayCloseErr := closeOwnedObjectReferencesSafely(array)
		if err != nil {
			return runtime.Variant{}, errors.Join(fmt.Errorf("array index: %w", err), arrayCloseErr)
		}
		if arrayCloseErr != nil {
			return runtime.Variant{}, errors.Join(closeOwnedObjectReferencesSafely(value), arrayCloseErr)
		}
		return value, nil
	case *ast.MemberExpression:
		if member != nil {
			value, handled, err := member(node)
			if err != nil || handled {
				return value, err
			}
		}
		if node.Receiver == nil {
			return runtime.Variant{}, fmt.Errorf("%w: unqualified member %s requires a With receiver", ErrUnsupportedExpression, node.Name)
		}
		receiver, err := evaluateExpression(node.Receiver, resolve, options, call, member)
		if err != nil {
			return runtime.Variant{}, err
		}
		if receiver.Kind() == runtime.UserDefinedKind {
			value, fieldErr := receiver.Field(node.Name)
			if fieldErr != nil {
				return runtime.Variant{}, fmt.Errorf("UDT member %s: %w", node.Name, fieldErr)
			}
			return value, nil
		}
		object, err := receiver.Object()
		if err != nil {
			return runtime.Variant{}, fmt.Errorf("%w: member receiver %s is not an object", ErrUnsupportedExpression, node.Name)
		}
		value, err := readObjectMember(object, node.Name)
		if err != nil {
			return runtime.Variant{}, err
		}
		// A class Property Get returns an independently owned object-reference
		// graph that this expression now owns. Detaching it would discard the
		// ownership metadata and leak every reference it acquired, so only
		// borrowed reads are cloned to detach them from their storage.
		if runtime.HasOwnedObjectReferences(value) {
			return value, nil
		}
		return value.Clone(), nil
	case *ast.BinaryExpression:
		left, err := evaluateExpression(node.Left, resolve, options, call, member)
		if err != nil {
			return runtime.Variant{}, err
		}
		// VBA logical operators are eager: evaluate the right operand even when
		// the left operand alone would determine a Boolean result.
		right, err := evaluateExpression(node.Right, resolve, options, call, member)
		if err != nil {
			return runtime.Variant{}, err
		}
		op, err := mapBinaryOperator(node.Operator)
		if err != nil {
			return runtime.Variant{}, err
		}
		mode := runtime.CompareBinary
		if (op >= runtime.BinaryEqual && op <= runtime.BinaryGreaterEqual) || op == runtime.BinaryLike {
			mode, err = runtimeCompareMode(options.Compare)
			if err != nil {
				return runtime.Variant{}, err
			}
		}
		return runtime.EvalBinary(op, left, right, mode)
	default:
		return runtime.Variant{}, fmt.Errorf("%w: %T", ErrUnsupportedExpression, expression)
	}
}

func runtimeCompareMode(mode semantic.CompareMode) (runtime.CompareMode, error) {
	switch mode {
	case semantic.CompareBinary:
		return runtime.CompareBinary, nil
	case semantic.CompareText:
		return runtime.CompareText, nil
	case semantic.CompareDatabase:
		return runtime.CompareBinary, ErrUnsupportedCompare
	default:
		return runtime.CompareBinary, fmt.Errorf("invalid Option Compare mode %d", mode)
	}
}

func mapBinaryOperator(operator token.Token) (runtime.BinaryOperator, error) {
	if operator.Kind == token.Keyword {
		switch strings.ToLower(operator.Lexeme) {
		case "and":
			return runtime.BinaryAnd, nil
		case "or":
			return runtime.BinaryOr, nil
		case "xor":
			return runtime.BinaryXor, nil
		case "eqv":
			return runtime.BinaryEqv, nil
		case "imp":
			return runtime.BinaryImp, nil
		case "is":
			return runtime.BinaryIs, nil
		case "mod":
			return runtime.BinaryModulo, nil
		case "like":
			return runtime.BinaryLike, nil
		}
	}
	switch operator.Kind {
	case token.Plus:
		return runtime.BinaryAdd, nil
	case token.Minus:
		return runtime.BinarySubtract, nil
	case token.Star:
		return runtime.BinaryMultiply, nil
	case token.Slash:
		return runtime.BinaryDivide, nil
	case token.Backslash:
		return runtime.BinaryIntegerDivide, nil
	case token.Caret:
		return runtime.BinaryPower, nil
	case token.Ampersand:
		return runtime.BinaryConcat, nil
	case token.Equal:
		return runtime.BinaryEqual, nil
	case token.NotEqual:
		return runtime.BinaryNotEqual, nil
	case token.Less:
		return runtime.BinaryLess, nil
	case token.LessEqual:
		return runtime.BinaryLessEqual, nil
	case token.Greater:
		return runtime.BinaryGreater, nil
	case token.GreaterEqual:
		return runtime.BinaryGreaterEqual, nil
	default:
		return 0, fmt.Errorf("%w: binary operator %q", ErrUnsupportedExpression, operator.Lexeme)
	}
}

func evaluateLiteral(value token.Token) (runtime.Variant, error) {
	switch value.Kind {
	case token.StringLiteral:
		if len(value.Lexeme) < 2 || value.Lexeme[0] != '"' || value.Lexeme[len(value.Lexeme)-1] != '"' {
			return runtime.Variant{}, fmt.Errorf("invalid string literal %q", value.Lexeme)
		}
		return runtime.String(strings.ReplaceAll(value.Lexeme[1:len(value.Lexeme)-1], "\"\"", "\"")), nil
	case token.DateLiteral:
		return runtime.CDate(runtime.String(strings.Trim(value.Lexeme, "#")))
	case token.FloatingLiteral:
		text := strings.TrimRight(value.Lexeme, "!#")
		number, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return runtime.Variant{}, fmt.Errorf("invalid floating literal %q: %w", value.Lexeme, err)
		}
		return runtime.Double(number), nil
	case token.IntegerLiteral:
		return evaluateIntegerLiteral(value.Lexeme)
	case token.Keyword:
		switch strings.ToLower(value.Lexeme) {
		case "true":
			return runtime.Boolean(true), nil
		case "false":
			return runtime.Boolean(false), nil
		case "nothing":
			return runtime.Nothing(), nil
		case "empty":
			return runtime.Empty(), nil
		case "null":
			return runtime.Null(), nil
		}
	}
	return runtime.Variant{}, fmt.Errorf("%w: literal %q", ErrUnsupportedExpression, value.Lexeme)
}

func evaluateIntegerLiteral(source string) (runtime.Variant, error) {
	text := strings.ReplaceAll(source, "_", "")
	// VBA type-declaration characters: % Integer, & Long, ^ LongLong,
	// # Double, ! Single, @ Currency. The lexer emits a numeric literal for
	// every one of them, so the suffix decides the value kind here.
	if suffix := text[len(text)-1]; len(text) > 1 && (suffix == '#' || suffix == '!' || suffix == '@') {
		number, err := strconv.ParseFloat(text[:len(text)-1], 64)
		if err != nil {
			return runtime.Variant{}, fmt.Errorf("invalid floating literal %q: %w", source, err)
		}
		if suffix == '!' {
			return runtime.Single(float32(number)), nil
		}
		if suffix == '@' {
			return runtime.Currency(int64(number * 10000)), nil
		}
		return runtime.Double(number), nil
	}
	text = strings.TrimRight(text, "%&^")
	base := 10
	digits := text
	if len(text) > 2 && text[0] == '&' {
		switch text[1] {
		case 'H', 'h':
			base, digits = 16, text[2:]
		case 'O', 'o':
			base, digits = 8, text[2:]
		}
	}
	number, err := strconv.ParseInt(digits, base, 64)
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("invalid integer literal %q: %w", source, err)
	}
	if number >= -2147483648 && number <= 2147483647 {
		return runtime.Long(int32(number)), nil
	}
	return runtime.LongLong(number), nil
}
