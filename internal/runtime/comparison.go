package runtime

import "math/big"

// ComparisonOperator identifies a VBA relational operator.
type ComparisonOperator uint8

const (
	CompareEqual ComparisonOperator = iota
	CompareNotEqual
	CompareLess
	CompareLessEqual
	CompareGreater
	CompareGreaterEqual
)

// CompareMode selects the string comparison policy. Text mode currently uses
// Unicode case folding; locale-specific collation remains a host policy.
type CompareMode uint8

const (
	CompareBinary CompareMode = iota
	CompareText
)

// CompareValues compares two scalar Variants and returns a Boolean Variant.
// Null propagates as Null; Error propagates unchanged; Nothing raises error 91.
func CompareValues(left, right Variant, op ComparisonOperator, mode CompareMode) (Variant, error) {
	if op > CompareGreaterEqual || mode > CompareText {
		return Variant{}, ErrTypeMismatch
	}
	if v, ok, err := propagateBinary(left, right); ok {
		return v, err
	}

	var ordering int
	if left.kind == StringKind && right.kind == StringKind {
		a, b := left.text, right.text
		if mode == CompareText {
			a, b = unicodeFoldKey(a), unicodeFoldKey(b)
		}
		switch {
		case a < b:
			ordering = -1
		case a > b:
			ordering = 1
		}
	} else if left.kind == DateKind && right.kind == DateKind {
		switch {
		case left.date.Before(right.date):
			ordering = -1
		case left.date.After(right.date):
			ordering = 1
		}
	} else {
		a, aErr := comparisonNumber(left)
		b, bErr := comparisonNumber(right)
		if aErr != nil || bErr != nil {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
		}
		ordering = a.Cmp(b)
	}

	var result bool
	switch op {
	case CompareEqual:
		result = ordering == 0
	case CompareNotEqual:
		result = ordering != 0
	case CompareLess:
		result = ordering < 0
	case CompareLessEqual:
		result = ordering <= 0
	case CompareGreater:
		result = ordering > 0
	case CompareGreaterEqual:
		result = ordering >= 0
	}
	return Boolean(result), nil
}

func comparisonNumber(value Variant) (*big.Rat, error) {
	if value.kind == DateKind {
		dateValue, err := DateToOADate(value)
		if err != nil {
			return nil, err
		}
		return new(big.Rat).SetFloat64(dateValue), nil
	}
	return numericRat(value)
}

// BinaryOperator is the runtime-level operation vocabulary shared by the
// evaluator and host-independent expression execution.
type BinaryOperator uint8

const (
	BinaryAdd BinaryOperator = iota
	BinarySubtract
	BinaryMultiply
	BinaryDivide
	BinaryIntegerDivide
	BinaryModulo
	BinaryPower
	BinaryConcat
	BinaryEqual
	BinaryNotEqual
	BinaryLess
	BinaryLessEqual
	BinaryGreater
	BinaryGreaterEqual
	BinaryAnd
	BinaryOr
	BinaryXor
	BinaryEqv
	BinaryImp
	BinaryIs
	BinaryLike
)

// EvalBinary dispatches an AST-level binary operation to the runtime primitive.
// Logical operators use the currently supported Boolean/integer subset.
func EvalBinary(op BinaryOperator, left, right Variant, mode CompareMode) (Variant, error) {
	switch op {
	case BinaryAdd:
		return Add(left, right)
	case BinarySubtract:
		return Sub(left, right)
	case BinaryMultiply:
		return Mul(left, right)
	case BinaryDivide:
		return Div(left, right)
	case BinaryIntegerDivide:
		return IDiv(left, right)
	case BinaryModulo:
		return Mod(left, right)
	case BinaryPower:
		return Power(left, right)
	case BinaryConcat:
		return Concat(left, right)
	case BinaryEqual:
		return CompareValues(left, right, CompareEqual, mode)
	case BinaryNotEqual:
		return CompareValues(left, right, CompareNotEqual, mode)
	case BinaryLess:
		return CompareValues(left, right, CompareLess, mode)
	case BinaryLessEqual:
		return CompareValues(left, right, CompareLessEqual, mode)
	case BinaryGreater:
		return CompareValues(left, right, CompareGreater, mode)
	case BinaryGreaterEqual:
		return CompareValues(left, right, CompareGreaterEqual, mode)
	case BinaryAnd:
		return LogicalBinary(LogicalAnd, left, right)
	case BinaryOr:
		return LogicalBinary(LogicalOr, left, right)
	case BinaryXor:
		return LogicalBinary(LogicalXor, left, right)
	case BinaryEqv:
		return LogicalBinary(LogicalEqv, left, right)
	case BinaryImp:
		return LogicalBinary(LogicalImp, left, right)
	case BinaryIs:
		return ObjectIs(left, right)
	case BinaryLike:
		return Like(left, right, mode)
	default:
		return Variant{}, ErrTypeMismatch
	}
}
