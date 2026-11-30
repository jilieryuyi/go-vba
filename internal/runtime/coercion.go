package runtime

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

const (
	ErrNumberTypeMismatch  = 13
	ErrNumberObjectNotSet  = 91
	ErrNumberInvalidUseNull = 94
)

// RuntimeError represents a VBA-style trappable runtime error.
type RuntimeError struct {
	Number      int
	Description string
	Cause       error
}

func (e *RuntimeError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("VBA error %d: %s: %v", e.Number, e.Description, e.Cause)
	}
	return fmt.Sprintf("VBA error %d: %s", e.Number, e.Description)
}

func conversionError(number int, description string, cause error) error {
	return &RuntimeError{Number: number, Description: description, Cause: cause}
}

var (
	ErrTypeMismatch = errors.New("type mismatch")
	ErrOverflow     = errors.New("overflow")
	ErrInvalidUseNull = errors.New("invalid use of Null")
	ErrObjectNotSet = errors.New("object variable or With block variable not set")
)

// Convert performs an explicit, deterministic subset of VBA Variant coercion.
// It does not apply locale-sensitive parsing or implicit expression rules.
func Convert(value Variant, target Kind) (Variant, error) {
	if value.kind == target {
		return value.Clone(), nil
	}
	switch value.kind {
	case NullKind:
		return Variant{}, conversionError(ErrNumberInvalidUseNull, "Invalid use of Null", ErrInvalidUseNull)
	case NothingKind:
		return Variant{}, conversionError(ErrNumberObjectNotSet, "Object variable or With block variable not set", ErrObjectNotSet)
	case ErrorKind:
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
	case ObjectKind, ArrayKind, UserDefinedKind:
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
	}

	switch target {
	case StringKind:
		return convertString(value)
	case BooleanKind:
		return convertBoolean(value)
	case ByteKind, IntegerKind, LongKind, LongLongKind, LongPtrKind, SingleKind, DoubleKind, CurrencyKind, DecimalKind:
		return convertNumeric(value, target)
	default:
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
	}
}

func convertString(value Variant) (Variant, error) {
	switch value.kind {
	case EmptyKind:
		return String(""), nil
	case StringKind:
		return value.Clone(), nil
	case BooleanKind:
		if value.boolean {
			return String("True"), nil
		}
		return String("False"), nil
	case ByteKind:
		return String(strconv.FormatUint(value.unsigned, 10)), nil
	case IntegerKind, LongKind, LongLongKind, LongPtrKind:
		return String(strconv.FormatInt(value.signed, 10)), nil
	case SingleKind, DoubleKind:
		return String(strconv.FormatFloat(value.real, 'g', -1, 64)), nil
	case CurrencyKind:
		return String(formatCurrency(value.signed)), nil
	case DecimalKind:
		if value.decimal == nil {
			return Variant{}, ErrNilDecimal
		}
		return String(value.decimal.FloatString(decimalScale(value.decimal))), nil
	default:
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
	}
}

func convertBoolean(value Variant) (Variant, error) {
	switch value.kind {
	case EmptyKind:
		return Boolean(false), nil
	case BooleanKind:
		return value.Clone(), nil
	case StringKind:
		switch strings.ToLower(strings.TrimSpace(value.text)) {
		case "true":
			return Boolean(true), nil
		case "false":
			return Boolean(false), nil
		default:
			n, err := strconv.ParseFloat(strings.TrimSpace(value.text), 64)
			if err != nil {
				return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
			}
			return Boolean(n != 0), nil
		}
	default:
		n, err := numericFloat64(value)
		if err != nil {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
		}
		return Boolean(n != 0), nil
	}
}

func convertNumeric(value Variant, target Kind) (Variant, error) {
	if target == DecimalKind {
		r, err := numericRat(value)
		if err != nil {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
		}
		result, err := Decimal(r)
		if err != nil {
			return Variant{}, err
		}
		return result, nil
	}

	n, err := numericFloat64(value)
	if err != nil {
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
	}

	switch target {
	case DoubleKind:
		return Double(n), nil
	case SingleKind:
		f := float32(n)
		if math.IsInf(float64(f), 0) {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Overflow", ErrOverflow)
		}
		return Single(f), nil
	case CurrencyKind:
		scaled := math.RoundToEven(n * 10000)
		if math.IsInf(scaled, 0) || scaled > math.MaxInt64 || scaled < math.MinInt64 {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Overflow", ErrOverflow)
		}
		return Currency(int64(scaled)), nil
	case ByteKind, IntegerKind, LongKind, LongLongKind, LongPtrKind:
		rounded := math.RoundToEven(n)
		if rounded < minInteger(target) || rounded > maxInteger(target) {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Overflow", ErrOverflow)
		}
		i := int64(rounded)
		switch target {
		case ByteKind:
			return Byte(byte(i)), nil
		case IntegerKind:
			return Integer(int16(i)), nil
		case LongKind:
			return Long(int32(i)), nil
		case LongLongKind:
			return LongLong(i), nil
		default:
			return LongPtr(i), nil
		}
	default:
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
	}
}

func numericFloat64(value Variant) (float64, error) {
	switch value.kind {
	case EmptyKind:
		return 0, nil
	case BooleanKind:
		if value.boolean {
			return -1, nil
		}
		return 0, nil
	case ByteKind:
		return float64(value.unsigned), nil
	case IntegerKind, LongKind, LongLongKind, LongPtrKind:
		return float64(value.signed), nil
	case SingleKind, DoubleKind:
		return value.real, nil
	case CurrencyKind:
		return float64(value.signed) / 10000, nil
	case DecimalKind:
		if value.decimal == nil {
			return 0, ErrNilDecimal
		}
		f, _ := value.decimal.Float64()
		return f, nil
	case StringKind:
		s := strings.TrimSpace(value.text)
		if s == "" {
			return 0, ErrTypeMismatch
		}
		return strconv.ParseFloat(s, 64)
	default:
		return 0, ErrTypeMismatch
	}
}

func numericRat(value Variant) (*big.Rat, error) {
	switch value.kind {
	case EmptyKind:
		return new(big.Rat), nil
	case BooleanKind:
		if value.boolean {
			return big.NewRat(-1, 1), nil
		}
		return new(big.Rat), nil
	case ByteKind:
		return new(big.Rat).SetUint64(value.unsigned), nil
	case IntegerKind, LongKind, LongLongKind, LongPtrKind:
		return big.NewRat(value.signed, 1), nil
	case CurrencyKind:
		return big.NewRat(value.signed, 10000), nil
	case DecimalKind:
		if value.decimal == nil {
			return nil, ErrNilDecimal
		}
		return new(big.Rat).Set(value.decimal), nil
	case SingleKind, DoubleKind:
		if math.IsNaN(value.real) || math.IsInf(value.real, 0) {
			return nil, ErrTypeMismatch
		}
		return new(big.Rat).SetFloat64(value.real), nil
	case StringKind:
		r, ok := new(big.Rat).SetString(strings.TrimSpace(value.text))
		if !ok {
			return nil, ErrTypeMismatch
		}
		return r, nil
	default:
		return nil, ErrTypeMismatch
	}
}

func minInteger(kind Kind) float64 {
	switch kind {
	case ByteKind:
		return 0
	case IntegerKind:
		return math.MinInt16
	case LongKind:
		return math.MinInt32
	default:
		return math.MinInt64
	}
}

func maxInteger(kind Kind) float64 {
	switch kind {
	case ByteKind:
		return math.MaxUint8
	case IntegerKind:
		return math.MaxInt16
	case LongKind:
		return math.MaxInt32
	default:
		return math.MaxInt64
	}
}

func formatCurrency(scaled int64) string {
	sign := ""
	if scaled < 0 {
		sign = "-"
	}
	abs := uint64(scaled)
	if scaled < 0 {
		abs = uint64(-(scaled + 1)) + 1
	}
	return fmt.Sprintf("%s%d.%04d", sign, abs/10000, abs%10000)
}

func decimalScale(value *big.Rat) int {
	s := value.FloatString(28)
	if !strings.Contains(s, ".") {
		return 0
	}
	s = strings.TrimRight(s, "0")
	return len(s) - strings.IndexByte(s, '.') - 1
}
