package runtime

// LogicalOperator identifies VBA's non-short-circuit logical/bitwise operators.
type LogicalOperator uint8

const (
	LogicalAnd LogicalOperator = iota
	LogicalOr
	LogicalXor
	LogicalEqv
	LogicalImp
)

// UnaryOperator identifies runtime unary operations.
type UnaryOperator uint8

const (
	UnaryNot UnaryOperator = iota
)

// logicalInteger converts only the deterministic integral subset. VBA Boolean
// uses -1 for True and 0 for False; floating, Decimal, Currency and String
// coercions are deliberately deferred until reference behavior is verified.
func logicalInteger(v Variant) (int64, error) {
	switch v.kind {
	case BooleanKind:
		if v.boolean {
			return -1, nil
		}
		return 0, nil
	case ByteKind:
		return int64(v.unsigned), nil
	case IntegerKind, LongKind, LongLongKind, LongPtrKind:
		return v.signed, nil
	default:
		return 0, ErrTypeMismatch
	}
}

func propagateLogical(left, right Variant) (Variant, bool, error) {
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

// LogicalBinary evaluates And, Or, Xor, Eqv or Imp. These are eager
// operators, not Go-style short-circuit operators. Boolean-only inputs
// produce Boolean; integral inputs use signed 64-bit bitwise semantics.
func LogicalBinary(op LogicalOperator, left, right Variant) (Variant, error) {
	if op > LogicalImp {
		return Variant{}, ErrTypeMismatch
	}
	if v, ok, err := propagateLogical(left, right); ok {
		return v, err
	}

	a, err := logicalInteger(left)
	if err != nil {
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
	}
	b, err := logicalInteger(right)
	if err != nil {
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
	}

	var result int64
	switch op {
	case LogicalAnd:
		result = a & b
	case LogicalOr:
		result = a | b
	case LogicalXor:
		result = a ^ b
	case LogicalEqv:
		result = ^(a ^ b)
	case LogicalImp:
		result = (^a) | b
	}
	if left.kind == BooleanKind && right.kind == BooleanKind {
		return Boolean(result != 0), nil
	}
	return LongLong(result), nil
}

// EvalUnary dispatches supported unary runtime operations.
func EvalUnary(op UnaryOperator, value Variant) (Variant, error) {
	if op != UnaryNot {
		return Variant{}, ErrTypeMismatch
	}
	switch value.kind {
	case NullKind:
		return Null(), nil
	case ErrorKind:
		return value.Clone(), nil
	case NothingKind:
		return Variant{}, conversionError(ErrNumberObjectNotSet, "Object variable or With block variable not set", ErrObjectNotSet)
	}
	n, err := logicalInteger(value)
	if err != nil {
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
	}
	if value.kind == BooleanKind {
		return Boolean(!value.boolean), nil
	}
	return LongLong(^n), nil
}
