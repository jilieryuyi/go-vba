package runtime

import (
	"math/big"
	"unicode"
	"unicode/utf16"
)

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
// Null propagates as Null; standard Error pairs compare by code; Nothing raises error 91.
func CompareValues(left, right Variant, op ComparisonOperator, mode CompareMode) (Variant, error) {
	if op > CompareGreaterEqual || mode > CompareText {
		return Variant{}, ErrTypeMismatch
	}
	// MS-VBAL 3.0 §5.6.9.5 compares two standard Error values by
	// their numeric error codes. A single Error operand (or an
	// implementation-defined error code) is not a comparable scalar.
	if left.kind == ErrorKind || right.kind == ErrorKind {
		// A single Error operand propagates through the comparison, matching
		// the runtime's other binary operators. Only an Error/Error pair is
		// compared by its standard VBA error code.
		if left.kind != ErrorKind || right.kind != ErrorKind {
			if left.kind == ErrorKind {
				return left.Clone(), nil
			}
			return right.Clone(), nil
		}
		leftCode, leftErr := left.ErrorCode()
		rightCode, rightErr := right.ErrorCode()
		if leftErr != nil || rightErr != nil || leftCode < 0 || leftCode > 65535 || rightCode < 0 || rightCode > 65535 {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
		}
		return comparisonResult(intCompare(int64(leftCode), int64(rightCode)), op), nil
	}
	if left.kind == NullKind || right.kind == NullKind {
		return Null(), nil
	}
	if v, ok, err := propagateBinary(left, right); ok {
		return v, err
	}

	var ordering int
	if left.kind == StringKind && right.kind == StringKind {
		a, err := left.TextUTF16()
		if err != nil {
			return Variant{}, err
		}
		b, err := right.TextUTF16()
		if err != nil {
			return Variant{}, err
		}
		if mode == CompareText {
			a, b = foldUTF16ForCompare(a), foldUTF16ForCompare(b)
		}
		ordering = compareUTF16ForCompare(a, b)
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

func intCompare(left, right int64) int {
	if left < right {
		return -1
	}
	if left > right {
		return 1
	}
	return 0
}

func comparisonResult(ordering int, op ComparisonOperator) Variant {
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
	return Boolean(result)
}

func compareUTF16ForCompare(left, right []uint16) int {
	limit := len(left)
	if len(right) < limit {
		limit = len(right)
	}
	for i := 0; i < limit; i++ {
		if left[i] < right[i] {
			return -1
		}
		if left[i] > right[i] {
			return 1
		}
	}
	if len(left) < len(right) {
		return -1
	}
	if len(left) > len(right) {
		return 1
	}
	return 0
}

// foldUTF16ForCompare applies Unicode simple-fold equivalence to scalar values
// while leaving unpaired UTF-16 surrogates untouched.
func foldUTF16ForCompare(units []uint16) []uint16 {
	result := make([]uint16, 0, len(units))
	for i := 0; i < len(units); {
		var r rune
		width := 1
		if units[i] >= 0xD800 && units[i] <= 0xDBFF && i+1 < len(units) && units[i+1] >= 0xDC00 && units[i+1] <= 0xDFFF {
			r = utf16.DecodeRune(rune(units[i]), rune(units[i+1]))
			width = 2
		} else if units[i] >= 0xD800 && units[i] <= 0xDFFF {
			result = append(result, units[i])
			i++
			continue
		} else {
			r = rune(units[i])
		}
		minimum := r
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			if next < minimum {
				minimum = next
			}
		}
		result = append(result, utf16.Encode([]rune{minimum})...)
		i += width
	}
	return result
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
