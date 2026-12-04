package semantic

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/token"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

var (
	ErrNotConstantExpression  = errors.New("expression is not a compile-time constant")
	ErrConstantOverflow       = errors.New("constant expression overflows")
	ErrConstantDivisionByZero = errors.New("constant expression divides by zero")
)

// ConstantValue is the small value domain used by semantic constant evaluation.
// It is not a Variant implementation and does not replace runtime coercion.
type ConstantValue struct {
	Kind  ConstantValueKind
	Int   int64
	Float float64
	Text  string
	Bool  bool
}

type ConstantValueKind uint8

const (
	ConstantInvalid ConstantValueKind = iota
	ConstantInteger
	ConstantFloat
	ConstantString
	ConstantBoolean
	ConstantNull
	ConstantEmpty
)

func (v ConstantValue) numeric() (float64, bool) {
	switch v.Kind {
	case ConstantInteger:
		return float64(v.Int), true
	case ConstantFloat:
		return v.Float, true
	case ConstantBoolean:
		if v.Bool {
			return -1, true
		}
		return 0, true
	default:
		return 0, false
	}
}

// EvaluateConstantExpression evaluates a supported, side-effect-free subset
// of VBA constant expressions. Unsupported coercions/operators fail closed.
func EvaluateConstantExpression(expression ast.Expression, scope *Scope) (ConstantValue, error) {
	return evaluateConstantExpression(expression, scope, make(map[*Symbol]bool))
}

func evaluateConstantExpression(expression ast.Expression, scope *Scope, visiting map[*Symbol]bool) (ConstantValue, error) {
	switch node := expression.(type) {
	case *ast.LiteralExpression:
		return evaluateLiteral(node.Token)
	case *ast.ParenthesizedExpression:
		return evaluateConstantExpression(node.Inner, scope, visiting)
	case *ast.IdentifierExpression:
		if scope == nil {
			return ConstantValue{}, ErrNotConstantExpression
		}
		symbol, ok := scope.Lookup(node.Name)
		if !ok {
			return ConstantValue{}, ErrNotConstantExpression
		}
		return evaluateConstantSymbol(symbol, scope, visiting)
	case *ast.MemberExpression:
		receiver, ok := node.Receiver.(*ast.IdentifierExpression)
		if !ok || scope == nil {
			return ConstantValue{}, ErrNotConstantExpression
		}
		enum, enumOK := scope.Lookup(receiver.Name)
		if !enumOK {
			return ConstantValue{}, ErrNotConstantExpression
		}
		if enum.Kind == ExternalTypeSymbol && enum.ExternalType != nil && enum.ExternalType.Kind == typelib.KindEnum {
			for index := range enum.ExternalType.Members {
				member := &enum.ExternalType.Members[index]
				if member.Kind == typelib.MemberConstant && normalizeName(member.Name) == normalizeName(node.Name) {
					return externalConstantValue(member.Value)
				}
			}
			return ConstantValue{}, ErrNotConstantExpression
		}
		if enum.Kind != EnumSymbol {
			return ConstantValue{}, ErrNotConstantExpression
		}
		declaration, ok := enum.Node.(*ast.EnumDeclaration)
		if !ok || declaration == nil {
			return ConstantValue{}, ErrNotConstantExpression
		}
		for _, candidate := range declaration.Members {
			if candidate != nil && normalizeName(candidate.Name) == normalizeName(node.Name) {
				member := findEnumMemberSymbol(scope, declaration.Name, candidate)
				if member == nil {
					member = &Symbol{Name: candidate.Name, Kind: EnumMemberSymbol, Node: candidate, ContainerName: declaration.Name}
				}
				return evaluateConstantSymbol(member, scope, visiting)
			}
		}
		return ConstantValue{}, ErrNotConstantExpression
	case *ast.UnaryExpression:
		value, err := evaluateConstantExpression(node.Operand, scope, visiting)
		if err != nil {
			return ConstantValue{}, err
		}
		switch strings.ToLower(node.Operator.Lexeme) {
		case "+":
			if _, ok := value.numeric(); ok {
				return value, nil
			}
		case "-":
			if value.Kind == ConstantInteger {
				if value.Int == math.MinInt64 {
					return ConstantValue{}, ErrConstantOverflow
				}
				return ConstantValue{Kind: ConstantInteger, Int: -value.Int}, nil
			}
			if n, ok := value.numeric(); ok {
				return ConstantValue{Kind: ConstantFloat, Float: -n}, nil
			}
		case "not":
			if value.Kind == ConstantBoolean {
				return ConstantValue{Kind: ConstantBoolean, Bool: !value.Bool}, nil
			}
			if value.Kind == ConstantInteger {
				return ConstantValue{Kind: ConstantInteger, Int: ^value.Int}, nil
			}
		}
		return ConstantValue{}, ErrNotConstantExpression
	case *ast.BinaryExpression:
		left, err := evaluateConstantExpression(node.Left, scope, visiting)
		if err != nil {
			return ConstantValue{}, err
		}
		right, err := evaluateConstantExpression(node.Right, scope, visiting)
		if err != nil {
			return ConstantValue{}, err
		}
		return evaluateConstantBinary(left, right, node.Operator)
	default:
		return ConstantValue{}, ErrNotConstantExpression
	}
}

func evaluateConstantSymbol(symbol *Symbol, scope *Scope, visiting map[*Symbol]bool) (ConstantValue, error) {
	if symbol == nil || visiting[symbol] {
		return ConstantValue{}, ErrNotConstantExpression
	}
	// Imported declarations must evaluate in their original module scope.
	// The consumer project sees only the exported symbol, while the constant
	// expression may legally depend on Private declarations beside it.
	if symbol.DeclarationScope != nil {
		scope = symbol.DeclarationScope
	}
	switch symbol.Kind {
	case ExternalMemberSymbol:
		if symbol.ExternalMember == nil || symbol.ExternalMember.Kind != typelib.MemberConstant {
			return ConstantValue{}, ErrNotConstantExpression
		}
		return externalConstantValue(symbol.ExternalMember.Value)
	case ConstantSymbol:
		declaration, ok := symbol.Node.(*ast.ConstantDeclaration)
		if !ok || declaration == nil || declaration.Value == nil {
			return ConstantValue{}, ErrNotConstantExpression
		}
		visiting[symbol] = true
		value, err := evaluateConstantExpression(declaration.Value, scope, visiting)
		delete(visiting, symbol)
		return value, err
	case EnumMemberSymbol:
		member, ok := symbol.Node.(*ast.EnumMember)
		if !ok || member == nil {
			return ConstantValue{}, ErrNotConstantExpression
		}
		if member.Value != nil {
			visiting[symbol] = true
			value, err := evaluateConstantExpression(member.Value, scope, visiting)
			delete(visiting, symbol)
			return value, err
		}
		enumSymbol, ok := scope.Lookup(symbol.ContainerName)
		if !ok {
			return ConstantValue{}, ErrNotConstantExpression
		}
		enum, ok := enumSymbol.Node.(*ast.EnumDeclaration)
		if !ok {
			return ConstantValue{}, ErrNotConstantExpression
		}
		ordinal := int64(0)
		for _, candidate := range enum.Members {
			if candidate == nil {
				continue
			}
			if candidate == member {
				return ConstantValue{Kind: ConstantInteger, Int: ordinal}, nil
			}
			if candidate.Value != nil {
				value, err := evaluateConstantExpression(candidate.Value, scope, visiting)
				if err != nil || value.Kind != ConstantInteger {
					return ConstantValue{}, ErrNotConstantExpression
				}
				ordinal = value.Int
			}
			if ordinal == math.MaxInt64 {
				return ConstantValue{}, ErrConstantOverflow
			}
			ordinal++
		}
	}
	return evaluateBuiltinConstant(symbol)
}

func evaluateBuiltinConstant(symbol *Symbol) (ConstantValue, error) {
	if symbol == nil || symbol.Kind != BuiltinSymbol {
		return ConstantValue{}, ErrNotConstantExpression
	}
	switch strings.ToLower(symbol.Name) {
	case "true":
		return ConstantValue{Kind: ConstantBoolean, Bool: true}, nil
	case "false":
		return ConstantValue{Kind: ConstantBoolean}, nil
	case "empty":
		return ConstantValue{Kind: ConstantEmpty}, nil
	case "null":
		return ConstantValue{Kind: ConstantNull}, nil
	case "vbcr":
		return ConstantValue{Kind: ConstantString, Text: "\r"}, nil
	case "vbcrlf":
		return ConstantValue{Kind: ConstantString, Text: "\r\n"}, nil
	case "vblf":
		return ConstantValue{Kind: ConstantString, Text: "\n"}, nil
	case "vbtab":
		return ConstantValue{Kind: ConstantString, Text: "\t"}, nil
	case "vbnullstring":
		return ConstantValue{Kind: ConstantString}, nil
	case "vbbinarycompare":
		return ConstantValue{Kind: ConstantInteger}, nil
	case "vbtextcompare":
		return ConstantValue{Kind: ConstantInteger, Int: 1}, nil
	case "vbobjecterror":
		return ConstantValue{Kind: ConstantInteger, Int: runtime.VBObjectError}, nil
	default:
		return ConstantValue{}, ErrNotConstantExpression
	}
}

func evaluateLiteral(literal token.Token) (ConstantValue, error) {
	if literal.Kind == token.Keyword {
		switch strings.ToLower(literal.Lexeme) {
		case "true":
			return ConstantValue{Kind: ConstantBoolean, Bool: true}, nil
		case "false":
			return ConstantValue{Kind: ConstantBoolean}, nil
		case "empty":
			return ConstantValue{Kind: ConstantEmpty}, nil
		case "null", "nothing":
			return ConstantValue{Kind: ConstantNull}, nil
		}
	}
	switch literal.Kind {
	case token.IntegerLiteral:
		raw := strings.ReplaceAll(literal.Lexeme, "_", "")
		base := 10
		if len(raw) > 2 && raw[0] == '&' {
			switch raw[1] {
			case 'H', 'h':
				base, raw = 16, raw[2:]
			case 'O', 'o':
				base, raw = 8, raw[2:]
			}
		}
		value, err := strconv.ParseInt(raw, base, 64)
		if err != nil {
			return ConstantValue{}, fmt.Errorf("%w: %s", ErrNotConstantExpression, literal.Lexeme)
		}
		return ConstantValue{Kind: ConstantInteger, Int: value}, nil
	case token.FloatingLiteral:
		value, err := strconv.ParseFloat(literal.Lexeme, 64)
		if err != nil {
			return ConstantValue{}, ErrNotConstantExpression
		}
		return ConstantValue{Kind: ConstantFloat, Float: value}, nil
	case token.StringLiteral:
		if len(literal.Lexeme) < 2 {
			return ConstantValue{}, ErrNotConstantExpression
		}
		text := strings.ReplaceAll(literal.Lexeme[1:len(literal.Lexeme)-1], "\"\"", "\"")
		return ConstantValue{Kind: ConstantString, Text: text}, nil
	default:
		return ConstantValue{}, ErrNotConstantExpression
	}
}

func evaluateConstantBinary(left, right ConstantValue, operator token.Token) (ConstantValue, error) {
	op := strings.ToLower(operator.Lexeme)
	if op == "&" {
		l, lok := constantString(left)
		r, rok := constantString(right)
		if lok && rok {
			return ConstantValue{Kind: ConstantString, Text: l + r}, nil
		}
		return ConstantValue{}, ErrNotConstantExpression
	}
	if op == "=" || op == "<>" || op == "<" || op == "<=" || op == ">" || op == ">=" {
		cmp, ok := compareConstant(left, right)
		if !ok {
			return ConstantValue{}, ErrNotConstantExpression
		}
		result := false
		switch op {
		case "=":
			result = cmp == 0
		case "<>":
			result = cmp != 0
		case "<":
			result = cmp < 0
		case "<=":
			result = cmp <= 0
		case ">":
			result = cmp > 0
		case ">=":
			result = cmp >= 0
		}
		return ConstantValue{Kind: ConstantBoolean, Bool: result}, nil
	}
	if left.Kind == ConstantBoolean && right.Kind == ConstantBoolean {
		a, b := int64(0), int64(0)
		if left.Bool {
			a = -1
		}
		if right.Bool {
			b = -1
		}
		switch op {
		case "and":
			return ConstantValue{Kind: ConstantBoolean, Bool: a&b != 0}, nil
		case "or":
			return ConstantValue{Kind: ConstantBoolean, Bool: a|b != 0}, nil
		case "xor":
			return ConstantValue{Kind: ConstantBoolean, Bool: a^b != 0}, nil
		}
	}
	if left.Kind == ConstantInteger && right.Kind == ConstantInteger {
		a, b := left.Int, right.Int
		switch op {
		case "+":
			if (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b) {
				return ConstantValue{}, ErrConstantOverflow
			}
			return ConstantValue{Kind: ConstantInteger, Int: a + b}, nil
		case "-":
			if (b < 0 && a > math.MaxInt64+b) || (b > 0 && a < math.MinInt64+b) {
				return ConstantValue{}, ErrConstantOverflow
			}
			return ConstantValue{Kind: ConstantInteger, Int: a - b}, nil
		case "*":
			if b != 0 && a != 0 && (a == math.MinInt64 && b == -1 || b == math.MinInt64 && a == -1 || a*b/b != a) {
				return ConstantValue{}, ErrConstantOverflow
			}
			return ConstantValue{Kind: ConstantInteger, Int: a * b}, nil
		case "\\":
			if b == 0 {
				return ConstantValue{}, ErrConstantDivisionByZero
			}
			if a == math.MinInt64 && b == -1 {
				return ConstantValue{}, ErrConstantOverflow
			}
			return ConstantValue{Kind: ConstantInteger, Int: a / b}, nil
		case "mod":
			if b == 0 {
				return ConstantValue{}, ErrConstantDivisionByZero
			}
			return ConstantValue{Kind: ConstantInteger, Int: a % b}, nil
		case "and":
			return ConstantValue{Kind: ConstantInteger, Int: a & b}, nil
		case "or":
			return ConstantValue{Kind: ConstantInteger, Int: a | b}, nil
		case "xor":
			return ConstantValue{Kind: ConstantInteger, Int: a ^ b}, nil
		}
	}
	a, aok := left.numeric()
	b, bok := right.numeric()
	if aok && bok {
		switch op {
		case "+":
			return ConstantValue{Kind: ConstantFloat, Float: a + b}, nil
		case "-":
			return ConstantValue{Kind: ConstantFloat, Float: a - b}, nil
		case "*":
			return ConstantValue{Kind: ConstantFloat, Float: a * b}, nil
		case "/":
			if b == 0 {
				return ConstantValue{}, ErrConstantDivisionByZero
			}
			return ConstantValue{Kind: ConstantFloat, Float: a / b}, nil
		case "^":
			return ConstantValue{Kind: ConstantFloat, Float: math.Pow(a, b)}, nil
		}
	}
	return ConstantValue{}, ErrNotConstantExpression
}

func constantString(value ConstantValue) (string, bool) {
	switch value.Kind {
	case ConstantString:
		return value.Text, true
	case ConstantInteger:
		return strconv.FormatInt(value.Int, 10), true
	case ConstantFloat:
		return strconv.FormatFloat(value.Float, 'g', -1, 64), true
	case ConstantBoolean:
		if value.Bool {
			return "True", true
		}
		return "False", true
	}
	return "", false
}

func compareConstant(a, b ConstantValue) (int, bool) {
	if a.Kind == ConstantString && b.Kind == ConstantString {
		return strings.Compare(a.Text, b.Text), true
	}
	x, xok := a.numeric()
	y, yok := b.numeric()
	if !xok || !yok {
		return 0, false
	}
	if x < y {
		return -1, true
	}
	if x > y {
		return 1, true
	}
	return 0, true
}

// findEnumMemberSymbol returns the indexed symbol for an enum AST member.
// Reusing the stable symbol pointer is important for detecting cycles that
// travel through qualified Enum.Member references.
func findEnumMemberSymbol(scope *Scope, enumName string, member *ast.EnumMember) *Symbol {
	for current := scope; current != nil; current = current.Parent {
		for _, symbol := range current.LocalSymbols() {
			if symbol != nil && symbol.Kind == EnumMemberSymbol &&
				symbol.Node == member &&
				normalizeName(symbol.ContainerName) == normalizeName(enumName) {
				return symbol
			}
		}
	}
	return nil
}

 
// externalConstantValue converts the scalar payloads used by normalized type
// libraries into the semantic constant domain. Unsupported host payloads fail
// closed rather than being stringified or guessed.
func externalConstantValue(value any) (ConstantValue, error) {
	switch item := value.(type) {
	case int:
		return ConstantValue{Kind: ConstantInteger, Int: int64(item)}, nil
	case int8:
		return ConstantValue{Kind: ConstantInteger, Int: int64(item)}, nil
	case int16:
		return ConstantValue{Kind: ConstantInteger, Int: int64(item)}, nil
	case int32:
		return ConstantValue{Kind: ConstantInteger, Int: int64(item)}, nil
	case int64:
		return ConstantValue{Kind: ConstantInteger, Int: item}, nil
	case uint:
		if uint64(item) > math.MaxInt64 { return ConstantValue{}, ErrConstantOverflow }
		return ConstantValue{Kind: ConstantInteger, Int: int64(item)}, nil
	case uint8:
		return ConstantValue{Kind: ConstantInteger, Int: int64(item)}, nil
	case uint16:
		return ConstantValue{Kind: ConstantInteger, Int: int64(item)}, nil
	case uint32:
		return ConstantValue{Kind: ConstantInteger, Int: int64(item)}, nil
	case uint64:
		if item > math.MaxInt64 { return ConstantValue{}, ErrConstantOverflow }
		return ConstantValue{Kind: ConstantInteger, Int: int64(item)}, nil
	case float32:
		return ConstantValue{Kind: ConstantFloat, Float: float64(item)}, nil
	case float64:
		return ConstantValue{Kind: ConstantFloat, Float: item}, nil
	case string:
		return ConstantValue{Kind: ConstantString, Text: item}, nil
	case bool:
		return ConstantValue{Kind: ConstantBoolean, Bool: item}, nil
	default:
		return ConstantValue{}, fmt.Errorf("%w: unsupported external constant payload %T", ErrNotConstantExpression, value)
	}
}
