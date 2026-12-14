package runtime

import (
	"math"
	"math/big"
)

func propagateBinary(left, right Variant) (Variant, bool, error) {
	if left.kind == NullKind || right.kind == NullKind {
		return Null(), true, nil
	}
	if left.kind == ErrorKind {
		return left.Clone(), true, nil
	}
	if right.kind == ErrorKind {
		return right.Clone(), true, nil
	}
	if left.kind == NothingKind || right.kind == NothingKind {
		return Variant{}, true, conversionError(ErrNumberObjectNotSet, "Object variable or With block variable not set", ErrObjectNotSet)
	}
	return Variant{}, false, nil
}

func numericOperation(left, right Variant, op byte) (Variant, error) {
	a, err := numericRat(left)
	if err != nil {
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
	}
	b, err := numericRat(right)
	if err != nil {
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
	}
	if (op == '/' || op == '%' || op == 'd') && b.Sign() == 0 {
		return Variant{}, conversionError(ErrNumberDivisionByZero, "Division by zero", ErrDivisionByZero)
	}
	switch op {
	case '+':
		return numericResult(left, right, new(big.Rat).Add(a, b))
	case '-':
		return numericResult(left, right, new(big.Rat).Sub(a, b))
	case '*':
		return numericResult(left, right, new(big.Rat).Mul(a, b))
	case '/':
		f, _ := new(big.Rat).Quo(a, b).Float64()
		if math.IsInf(f, 0) {
			return Variant{}, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
		}
		return Double(f), nil
	case 'd', '%':
		x, err := roundRatToInt64(a)
		if err != nil {
			return Variant{}, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
		}
		y, err := roundRatToInt64(b)
		if err != nil {
			return Variant{}, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
		}
		if y == 0 {
			return Variant{}, conversionError(ErrNumberDivisionByZero, "Division by zero", ErrOverflow)
		}
		if op == 'd' {
			return LongLong(x / y), nil
		}
		return LongLong(x % y), nil
	case '^':
		af, _ := a.Float64()
		bf, _ := b.Float64()
		result := math.Pow(af, bf)
		if math.IsNaN(result) || math.IsInf(result, 0) {
			return Variant{}, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
		}
		return Double(result), nil
	default:
		return Variant{}, ErrTypeMismatch
	}
}

func numericResult(left, right Variant, result *big.Rat) (Variant, error) {
	if left.kind == DecimalKind || right.kind == DecimalKind {
		return Decimal(result)
	}
	if left.kind == CurrencyKind && right.kind == CurrencyKind {
		scaled := new(big.Rat).Mul(result, big.NewRat(10000, 1))
		n, err := roundRatToInt64(scaled)
		if err != nil {
			return Variant{}, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
		}
		return Currency(n), nil
	}
	if integral, ok, err := integralArithmeticResult(left, right, result); ok {
		return integral, err
	}
	f, _ := result.Float64()
	if math.IsInf(f, 0) {
		return Variant{}, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
	}
	return Double(f), nil
}

// Integral subtype promotion ranks for arithmetic results. VBA keeps the widest
// operand subtype and widens Byte results to Integer before evaluating overflow.
const (
	integralRankInteger  = 1
	integralRankLong     = 2
	integralRankLongLong = 3
)

func integralArithmeticRank(kind Kind) (int, bool) {
	switch kind {
	case ByteKind:
		return 0, true
	case IntegerKind:
		return integralRankInteger, true
	case LongKind:
		return integralRankLong, true
	case LongLongKind, LongPtrKind:
		return integralRankLongLong, true
	default:
		return 0, false
	}
}

func integralArithmeticKind(rank int) Kind {
	switch rank {
	case integralRankInteger:
		return IntegerKind
	case integralRankLong:
		return LongKind
	default:
		return LongLongKind
	}
}

// integralArithmeticResult applies the VBA integral arithmetic subtype rule:
// Byte/Integer operands produce an Integer result that widens to Long and then
// LongLong as needed, while Long and LongLong operands keep their own subtype.
// A result that does not fit LongLong is an Overflow error.
func integralArithmeticResult(left, right Variant, result *big.Rat) (Variant, bool, error) {
	leftRank, leftIntegral := integralArithmeticRank(left.kind)
	rightRank, rightIntegral := integralArithmeticRank(right.kind)
	if !leftIntegral || !rightIntegral {
		return Variant{}, false, nil
	}
	rank := leftRank
	if rightRank > rank {
		rank = rightRank
	}
	if rank < integralRankInteger {
		rank = integralRankInteger
	}
	value, err := roundRatToInt64(result)
	if err != nil {
		return Variant{}, true, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
	}
	for ; rank < integralRankLongLong; rank++ {
		if integerInRange(value, integralArithmeticKind(rank)) {
			return integralArithmeticVariant(rank, value), true, nil
		}
	}
	return LongLong(value), true, nil
}

func integralArithmeticVariant(rank int, value int64) Variant {
	switch rank {
	case integralRankInteger:
		return Integer(int16(value))
	case integralRankLong:
		return Long(int32(value))
	default:
		return LongLong(value)
	}
}

func Add(left, right Variant) (Variant, error) {
	if v, ok, err := propagateBinary(left, right); ok {
		return v, err
	}
	return numericOperation(left, right, '+')
}

func Sub(left, right Variant) (Variant, error) {
	if v, ok, err := propagateBinary(left, right); ok {
		return v, err
	}
	return numericOperation(left, right, '-')
}

func Mul(left, right Variant) (Variant, error) {
	if v, ok, err := propagateBinary(left, right); ok {
		return v, err
	}
	return numericOperation(left, right, '*')
}

func Div(left, right Variant) (Variant, error) {
	if v, ok, err := propagateBinary(left, right); ok {
		return v, err
	}
	return numericOperation(left, right, '/')
}

func IDiv(left, right Variant) (Variant, error) {
	if v, ok, err := propagateBinary(left, right); ok {
		return v, err
	}
	return numericOperation(left, right, 'd')
}

func Mod(left, right Variant) (Variant, error) {
	if v, ok, err := propagateBinary(left, right); ok {
		return v, err
	}
	return numericOperation(left, right, '%')
}

func Power(left, right Variant) (Variant, error) {
	if v, ok, err := propagateBinary(left, right); ok {
		return v, err
	}
	return numericOperation(left, right, '^')
}

func Concat(left, right Variant) (Variant, error) {
	if v, ok, err := propagateBinary(left, right); ok {
		return v, err
	}
	a, err := CStr(left)
	if err != nil {
		return Variant{}, err
	}
	b, err := CStr(right)
	if err != nil {
		return Variant{}, err
	}
	leftUnits, err := a.TextUTF16()
	if err != nil {
		return Variant{}, err
	}
	rightUnits, err := b.TextUTF16()
	if err != nil {
		return Variant{}, err
	}
	maxInt := int(^uint(0) >> 1)
	if len(rightUnits) > maxInt-len(leftUnits) {
		return Variant{}, ErrOverflow
	}
	joined := make([]uint16, 0, len(leftUnits)+len(rightUnits))
	joined = append(joined, leftUnits...)
	joined = append(joined, rightUnits...)
	return StringFromUTF16(joined), nil
}
