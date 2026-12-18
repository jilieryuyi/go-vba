package runtime

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/jilieryuyi/go-vba/internal/source"
)

const (
	ErrNumberApplicationDefined     = 5
	ErrNumberSubscriptOutOfRange    = 9
	ErrNumberDivisionByZero         = 11
	ErrNumberTypeMismatch           = 13
	ErrNumberOverflow               = 6
	ErrNumberObjectNotSet           = 91
	ErrNumberInvalidUseNull         = 94
	ErrNumberObjectRequired         = 424
	ErrNumberObjectDoesNotSupport   = 438
	ErrNumberNamedArgumentNotFound  = 448
	ErrNumberArgumentNotOptional    = 449
	ErrNumberWrongNumberOfArguments = 450
	ErrNumberInvalidPatternString = 93
)

// ErrorFrame describes one active VBA procedure invocation.
type ErrorFrame struct {
	Module    string
	Procedure string
	CallSite  source.Span
}

// RuntimeError represents a VBA-style trappable runtime error.
type RuntimeError struct {
	Number      int
	Description string
	Source      string
	// SourceExplicit records that Source was supplied by the raiser rather
	// than left absent. VBA distinguishes an omitted Source (fall back to the
	// project identity) from an explicitly empty one (stays empty), and an
	// empty string alone cannot carry that difference.
	SourceExplicit bool
	HelpFile       string
	HelpContext    int
	Cause          error
	Location       source.Span
	CallStack      []ErrorFrame
	// Erl records the numeric VBA line label of the statement that raised the
	// error. The deepest frame owns it: enclosing frames only observe their own
	// call site, so a line already attached to the error stays authoritative
	// while the error unwinds outward.
	Erl int
}

// WithExecutionContext enriches an error with the active VBA source location
// and procedure stack. Existing VBA error metadata is preserved. Plain Go
// errors are wrapped as the generic VBA application-defined error (5).
func WithExecutionContext(err error, location source.Span, frames []ErrorFrame) error {
	if err == nil {
		return nil
	}
	var existing *RuntimeError
	if errors.As(err, &existing) {
		copy := *existing
		if !copy.Location.IsValid() && location.IsValid() {
			copy.Location = location
		}
		if len(copy.CallStack) == 0 && len(frames) > 0 {
			copy.CallStack = append([]ErrorFrame(nil), frames...)
		}
		if copy.Source == "" && !copy.SourceExplicit && len(copy.CallStack) > 0 {
			copy.Source = copy.CallStack[len(copy.CallStack)-1].Procedure
		}
		return &copy
	}
	wrapped := &RuntimeError{
		Number: 5, Description: err.Error(), Cause: err,
		Location: location, CallStack: append([]ErrorFrame(nil), frames...),
	}
	if len(wrapped.CallStack) > 0 {
		wrapped.Source = wrapped.CallStack[len(wrapped.CallStack)-1].Procedure
	}
	return wrapped
}

func (e *RuntimeError) Error() string {
	if e.Cause != nil {
		if e.Source != "" {
			return fmt.Sprintf("VBA error %d: %s (%s): %v", e.Number, e.Description, e.Source, e.Cause)
		}
		return fmt.Sprintf("VBA error %d: %s: %v", e.Number, e.Description, e.Cause)
	}
	if e.Source != "" {
		return fmt.Sprintf("VBA error %d: %s (%s)", e.Number, e.Description, e.Source)
	}
	return fmt.Sprintf("VBA error %d: %s", e.Number, e.Description)
}

// Unwrap exposes the underlying language/runtime cause to errors.Is and errors.As
// while retaining the VBA error number and description at the API boundary.
func (e *RuntimeError) Unwrap() error {
	return e.Cause
}

func conversionError(number int, description string, cause error) error {
	return &RuntimeError{Number: number, Description: description, Cause: cause}
}

var (
	ErrTypeMismatch               = errors.New("type mismatch")
	ErrOverflow                   = errors.New("overflow")
	ErrInvalidUseNull             = errors.New("invalid use of Null")
	ErrObjectNotSet               = errors.New("object variable or With block variable not set")
	ErrDivisionByZero             = errors.New("division by zero")
	ErrObjectRequired             = errors.New("object required")
	ErrObjectDoesNotSupportMember = errors.New("object does not support this property or method")
	ErrArgumentNotOptional        = errors.New("argument not optional")
	ErrNamedArgumentNotFound      = errors.New("named argument not found")
	ErrWrongNumberOfArguments     = errors.New("wrong number of arguments")
	ErrInvalidPatternString       = errors.New("invalid pattern string")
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
	case DateKind:
		return convertDate(value)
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

// LetCoerceNumeric applies the MS-VBAL numeric Let-assignment conversion
// table. It is intentionally separate from Convert: Convert models explicit
// conversion functions, while this entry point validates the source value
// category and the finite-value requirement of floating/fixed-point Let coercion.
func LetCoerceNumeric(value Variant, target Kind) (Variant, error) {
	switch value.kind {
	case ByteKind, IntegerKind, LongKind, LongLongKind, LongPtrKind, SingleKind, DoubleKind, CurrencyKind, DecimalKind:
	default:
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
	}
	switch target {
	case ByteKind, IntegerKind, LongKind, LongLongKind, LongPtrKind, SingleKind, DoubleKind, CurrencyKind, DecimalKind:
	default:
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
	}
	if value.kind == SingleKind || value.kind == DoubleKind {
		if math.IsNaN(value.real) || math.IsInf(value.real, 0) {
			return Variant{}, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
		}
	}
	// MS-VBAL requires the source value to be within the destination's
	// magnitude range before rounding. Checking only the rounded result would
	// incorrectly accept (for example) 32767.4 as an Integer or a value just
	// above MaxSingle when it rounds back to MaxSingle.
	r, err := numericRat(value)
	if err != nil {
		return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
	}
	if err := checkNumericLetRange(r, target); err != nil {
		return Variant{}, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
	}
	return Convert(value, target)
}

func checkNumericLetRange(value *big.Rat, target Kind) error {
	if value == nil {
		return ErrTypeMismatch
	}
	var min, max *big.Rat
	intRange := func(low, high int64) {
		min, max = new(big.Rat).SetInt64(low), new(big.Rat).SetInt64(high)
	}
	switch target {
	case ByteKind:
		intRange(0, math.MaxUint8)
	case IntegerKind:
		intRange(math.MinInt16, math.MaxInt16)
	case LongKind:
		intRange(math.MinInt32, math.MaxInt32)
	case LongLongKind, LongPtrKind:
		intRange(math.MinInt64, math.MaxInt64)
	case SingleKind:
		limit := new(big.Rat).SetFloat64(float64(math.MaxFloat32))
		min, max = new(big.Rat).Neg(new(big.Rat).Set(limit)), limit
	case DoubleKind:
		limit := new(big.Rat).SetFloat64(math.MaxFloat64)
		min, max = new(big.Rat).Neg(new(big.Rat).Set(limit)), limit
	case CurrencyKind:
		min = big.NewRat(math.MinInt64, 10000)
		max = big.NewRat(math.MaxInt64, 10000)
	case DecimalKind:
		limit := new(big.Rat).SetInt(maxDecimalCoefficient)
		min, max = new(big.Rat).Neg(new(big.Rat).Set(limit)), limit
	default:
		return ErrTypeMismatch
	}
	if value.Cmp(min) < 0 || value.Cmp(max) > 0 {
		return ErrOverflow
	}
	return nil
}

// stringForCoercion converts a BSTR to a Go string only when its UTF-16
 // payload contains valid surrogate pairs. Parsing invalid UTF-16 through
 // utf16.Decode would silently replace isolated surrogates with U+FFFD.
func stringForCoercion(value Variant) (string, error) {
	units, err := value.TextUTF16()
	if err != nil {
		return "", err
	}
	runes := make([]rune, 0, len(units))
	for i := 0; i < len(units); i++ {
		unit := units[i]
		switch {
		case unit >= 0xD800 && unit <= 0xDBFF:
			if i+1 >= len(units) || units[i+1] < 0xDC00 || units[i+1] > 0xDFFF {
				return "", ErrTypeMismatch
			}
			runes = append(runes, utf16.DecodeRune(rune(unit), rune(units[i+1])))
			i++
		case unit >= 0xDC00 && unit <= 0xDFFF:
			return "", ErrTypeMismatch
		default:
			runes = append(runes, rune(unit))
		}
	}
	return string(runes), nil
}

func convertDate(value Variant) (Variant, error) {
	switch value.kind {
	case EmptyKind:
		return DateFromOADate(0)
	case StringKind:
		text, err := stringForCoercion(value)
		if err != nil {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
		}
		return parseCDateText(strings.TrimSpace(text))
	default:
		n, err := numericFloat64(value)
		if err != nil {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
		}
		return DateFromOADate(n)
	}
}

func convertString(value Variant) (Variant, error) {
	switch value.kind {
	case EmptyKind:
		return String(""), nil
	case StringKind:
		return value.Clone(), nil
	case DateKind:
		date, err := value.Time()
		if err != nil {
			return Variant{}, err
		}
		return String(date.Format("2006-01-02 15:04:05")), nil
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
		text, err := stringForCoercion(value)
		if err != nil {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
		}
		text = strings.TrimSpace(text)
		switch strings.ToLower(text) {
		case "true":
			return Boolean(true), nil
		case "false":
			return Boolean(false), nil
		default:
			n, err := strconv.ParseFloat(text, 64)
			if err != nil {
				return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
			}
			if math.IsNaN(n) || math.IsInf(n, 0) {
				return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
			}
			return Boolean(n != 0), nil
		}
	default:
		n, err := numericFloat64(value)
		if err != nil {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
		}
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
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

	if target == CurrencyKind {
		r, err := numericRat(value)
		if err != nil {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
		}
		r.Mul(r, big.NewRat(10000, 1))
		integer, err := roundRatToInt64(r)
		if err != nil {
			return Variant{}, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
		}
		return Currency(integer), nil
	}

	if target == ByteKind || target == IntegerKind || target == LongKind || target == LongLongKind || target == LongPtrKind {
		r, err := numericRat(value)
		if err != nil {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
		}
		integer, err := roundRatToInt64(r)
		if err != nil || !integerInRange(integer, target) {
			return Variant{}, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
		}
		switch target {
		case ByteKind:
			return Byte(byte(integer)), nil
		case IntegerKind:
			return Integer(int16(integer)), nil
		case LongKind:
			return Long(int32(integer)), nil
		case LongLongKind:
			return LongLong(integer), nil
		default:
			return LongPtr(integer), nil
		}
	}

	if target == SingleKind {
		r, err := numericRat(value)
		if err != nil {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", err)
		}
		f, _ := r.Float32()
		if math.IsInf(float64(f), 0) {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Overflow", ErrOverflow)
		}
		return Single(f), nil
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
	case DateKind:
		return DateToOADate(value)
	case CurrencyKind:
		return float64(value.signed) / 10000, nil
	case DecimalKind:
		if value.decimal == nil {
			return 0, ErrNilDecimal
		}
		f, _ := value.decimal.Float64()
		return f, nil
	case StringKind:
		text, err := stringForCoercion(value)
		if err != nil {
			return 0, err
		}
		s := strings.TrimSpace(text)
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
	case DateKind:
		serial, err := DateToOADate(value)
		if err != nil {
			return nil, err
		}
		return new(big.Rat).SetFloat64(serial), nil
	case SingleKind, DoubleKind:
		if math.IsNaN(value.real) || math.IsInf(value.real, 0) {
			return nil, ErrTypeMismatch
		}
		return new(big.Rat).SetFloat64(value.real), nil
	case StringKind:
		text, err := stringForCoercion(value)
		if err != nil {
			return nil, err
		}
		r, ok := new(big.Rat).SetString(strings.TrimSpace(text))
		if !ok {
			return nil, ErrTypeMismatch
		}
		return r, nil
	default:
		return nil, ErrTypeMismatch
	}
}

func roundRatToInt64(value *big.Rat) (int64, error) {
	if value == nil {
		return 0, ErrTypeMismatch
	}
	numerator := new(big.Int).Set(value.Num())
	denominator := new(big.Int).Set(value.Denom())
	negative := numerator.Sign() < 0
	if negative {
		numerator.Abs(numerator)
	}
	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(numerator, denominator, remainder)
	doubledRemainder := new(big.Int).Lsh(remainder, 1)
	comparison := doubledRemainder.Cmp(denominator)
	if comparison > 0 || (comparison == 0 && quotient.Bit(0) == 1) {
		quotient.Add(quotient, big.NewInt(1))
	}
	if negative {
		quotient.Neg(quotient)
	}
	if !quotient.IsInt64() {
		return 0, ErrOverflow
	}
	return quotient.Int64(), nil
}

func integerInRange(value int64, target Kind) bool {
	switch target {
	case ByteKind:
		return value >= 0 && value <= math.MaxUint8
	case IntegerKind:
		return value >= math.MinInt16 && value <= math.MaxInt16
	case LongKind:
		return value >= math.MinInt32 && value <= math.MaxInt32
	default:
		return true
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

func CBool(value Variant) (Variant, error)   { return Convert(value, BooleanKind) }
func CByte(value Variant) (Variant, error)   { return Convert(value, ByteKind) }
func CInt(value Variant) (Variant, error)    { return Convert(value, IntegerKind) }
func CLng(value Variant) (Variant, error)    { return Convert(value, LongKind) }
func CLngLng(value Variant) (Variant, error) { return Convert(value, LongLongKind) }
func CLngPtr(value Variant) (Variant, error) { return Convert(value, LongPtrKind) }
func CSng(value Variant) (Variant, error)    { return Convert(value, SingleKind) }
func CDbl(value Variant) (Variant, error)    { return Convert(value, DoubleKind) }
func CCur(value Variant) (Variant, error)    { return Convert(value, CurrencyKind) }
func CDec(value Variant) (Variant, error)    { return Convert(value, DecimalKind) }
func CStr(value Variant) (Variant, error)    { return Convert(value, StringKind) }
func CDate(value Variant) (Variant, error)   { return Convert(value, DateKind) }
