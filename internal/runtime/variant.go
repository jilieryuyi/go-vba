// Package runtime implements VBA language values without depending on an Office host.
package runtime

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"time"
)

// Kind is the runtime subtype tag carried by a Variant value.
type Kind uint8

const (
	EmptyKind Kind = iota
	NullKind
	NothingKind
	ErrorKind
	BooleanKind
	ByteKind
	IntegerKind
	LongKind
	LongLongKind
	LongPtrKind
	SingleKind
	DoubleKind
	CurrencyKind
	DecimalKind
	DateKind
	StringKind
	ObjectKind
	ArrayKind
	UserDefinedKind
	MissingKind
)

var (
	ErrKindMismatch  = errors.New("VBA Variant subtype mismatch")
	ErrNotComparable = errors.New("VBA value is not comparable")
	ErrNilDecimal    = errors.New("Decimal value is nil")
)

// Object is deliberately opaque to the language runtime. A Host Adapter may
// provide an implementation, but the core does not know Office object types.
type Object interface{}

// Variant is a tagged VBA value. Its fields are private so constructors and
// accessors preserve the relationship between Kind and payload.
type Variant struct {
	kind     Kind
	boolean  bool
	signed   int64
	unsigned uint64
	real     float64
	text     string
	date     time.Time
	decimal  *big.Rat
	object   Object
	array    []Variant
	fields   map[string]Variant
	errCode  int32
}

// Empty returns the default, uninitialized Variant value.
func Empty() Variant { return Variant{kind: EmptyKind} }

// Null returns the database-style Null value. It is distinct from Empty.
func Null() Variant { return Variant{kind: NullKind} }

// Nothing returns the unassigned object-reference value.
func Nothing() Variant { return Variant{kind: NothingKind} }

// Missing represents an omitted Optional Variant argument. It is an internal
// argument sentinel and is distinct from Empty, Null, and Nothing.
func Missing() Variant { return Variant{kind: MissingKind} }

// ErrorValue constructs a CVErr-style value while retaining its numeric code.
func ErrorValue(code int32) Variant { return Variant{kind: ErrorKind, errCode: code} }

func Boolean(v bool) Variant   { return Variant{kind: BooleanKind, boolean: v} }
func Byte(v byte) Variant      { return Variant{kind: ByteKind, unsigned: uint64(v)} }
func Integer(v int16) Variant  { return Variant{kind: IntegerKind, signed: int64(v)} }
func Long(v int32) Variant     { return Variant{kind: LongKind, signed: int64(v)} }
func LongLong(v int64) Variant { return Variant{kind: LongLongKind, signed: v} }
func LongPtr(v int64) Variant  { return Variant{kind: LongPtrKind, signed: v} }
func Single(v float32) Variant { return Variant{kind: SingleKind, real: float64(v)} }
func Double(v float64) Variant { return Variant{kind: DoubleKind, real: v} }

// Currency stores the exact VBA Currency scaled integer (four decimal places).
func Currency(v int64) Variant { return Variant{kind: CurrencyKind, signed: v} }

func Decimal(v *big.Rat) (Variant, error) {
	if v == nil {
		return Variant{}, ErrNilDecimal
	}
	normalized, err := normalizeDecimal(v)
	if err != nil {
		return Variant{}, err
	}
	return Variant{kind: DecimalKind, decimal: normalized}, nil
}

func Date(v time.Time) Variant { return Variant{kind: DateKind, date: v} }
func String(v string) Variant  { return Variant{kind: StringKind, text: v} }
func ObjectValue(v Object) Variant {
	if v == nil {
		return Nothing()
	}
	value := reflect.ValueOf(v)
	if value.Kind() == reflect.Ptr && value.IsNil() {
		return Nothing()
	}
	return Variant{kind: ObjectKind, object: v}
}
func Array(v []Variant) Variant {
	out := make([]Variant, len(v))
	for i := range v {
		out[i] = v[i].Clone()
	}
	return Variant{kind: ArrayKind, array: out}
}
func UserDefined(fields map[string]Variant) Variant {
	out := make(map[string]Variant, len(fields))
	for k, v := range fields {
		out[k] = v.Clone()
	}
	return Variant{kind: UserDefinedKind, fields: out}
}

func (v Variant) Kind() Kind { return v.kind }

func (v Variant) ErrorCode() (int32, error) {
	if v.kind != ErrorKind {
		return 0, ErrKindMismatch
	}
	return v.errCode, nil
}

func (v Variant) Bool() (bool, error) {
	if v.kind != BooleanKind {
		return false, ErrKindMismatch
	}
	return v.boolean, nil
}

func (v Variant) Int64() (int64, error) {
	switch v.kind {
	case IntegerKind, LongKind, LongLongKind, LongPtrKind, CurrencyKind:
		return v.signed, nil
	default:
		return 0, ErrKindMismatch
	}
}

func (v Variant) Uint64() (uint64, error) {
	if v.kind != ByteKind {
		return 0, ErrKindMismatch
	}
	return v.unsigned, nil
}

func (v Variant) Float64() (float64, error) {
	if v.kind != SingleKind && v.kind != DoubleKind {
		return 0, ErrKindMismatch
	}
	return v.real, nil
}

func (v Variant) DecimalValue() (*big.Rat, error) {
	if v.kind != DecimalKind {
		return nil, ErrKindMismatch
	}
	if v.decimal == nil {
		return nil, ErrNilDecimal
	}
	return new(big.Rat).Set(v.decimal), nil
}

func (v Variant) Time() (time.Time, error) {
	if v.kind != DateKind {
		return time.Time{}, ErrKindMismatch
	}
	return v.date, nil
}

func (v Variant) Text() (string, error) {
	if v.kind != StringKind {
		return "", ErrKindMismatch
	}
	return v.text, nil
}

func (v Variant) Object() (Object, error) {
	if v.kind != ObjectKind {
		return nil, ErrKindMismatch
	}
	return v.object, nil
}

// Element returns a copy of a zero-based Variant array element.
func (v Variant) Element(index int) (Variant, error) {
	if v.kind != ArrayKind {
		return Variant{}, ErrKindMismatch
	}
	if index < 0 || index >= len(v.array) {
		return Variant{}, fmt.Errorf("VBA array index %d is out of range", index)
	}
	return v.array[index].Clone(), nil
}

// SetElement updates a zero-based Variant array element in place.
func (v *Variant) SetElement(index int, value Variant) error {
	if v == nil || v.kind != ArrayKind {
		return ErrKindMismatch
	}
	if index < 0 || index >= len(v.array) {
		return fmt.Errorf("VBA array index %d is out of range", index)
	}
	v.array[index] = value.Clone()
	return nil
}

func (v Variant) Elements() ([]Variant, error) {
	if v.kind != ArrayKind {
		return nil, ErrKindMismatch
	}
	out := make([]Variant, len(v.array))
	for i := range v.array {
		out[i] = v.array[i].Clone()
	}
	return out, nil
}

func (v Variant) Fields() (map[string]Variant, error) {
	if v.kind != UserDefinedKind {
		return nil, ErrKindMismatch
	}
	out := make(map[string]Variant, len(v.fields))
	for k, value := range v.fields {
		out[k] = value.Clone()
	}
	return out, nil
}

// Clone copies mutable language-owned payloads. Host objects retain identity.
func (v Variant) Clone() Variant {
	out := v
	if v.decimal != nil {
		out.decimal = new(big.Rat).Set(v.decimal)
	}
	if v.array != nil {
		out.array = make([]Variant, len(v.array))
		for i := range v.array {
			out.array[i] = v.array[i].Clone()
		}
	}
	if v.fields != nil {
		out.fields = make(map[string]Variant, len(v.fields))
		for k, value := range v.fields {
			out.fields[k] = value.Clone()
		}
	}
	return out
}

// Equal compares scalar values of the same subtype. Composite and object
// values are intentionally excluded until VBA identity/UDT comparison rules
// are implemented by the relevant runtime operations.
func (v Variant) Equal(other Variant) (bool, error) {
	if v.kind != other.kind {
		return false, nil
	}
	switch v.kind {
	case EmptyKind, NullKind, NothingKind, MissingKind:
		return true, nil
	case ErrorKind:
		return v.errCode == other.errCode, nil
	case BooleanKind:
		return v.boolean == other.boolean, nil
	case ByteKind:
		return v.unsigned == other.unsigned, nil
	case IntegerKind, LongKind, LongLongKind, LongPtrKind, CurrencyKind:
		return v.signed == other.signed, nil
	case SingleKind, DoubleKind:
		if math.IsNaN(v.real) || math.IsNaN(other.real) {
			return false, nil
		}
		return v.real == other.real, nil
	case DecimalKind:
		if v.decimal == nil || other.decimal == nil {
			return false, ErrNilDecimal
		}
		return v.decimal.Cmp(other.decimal) == 0, nil
	case DateKind:
		return v.date.Equal(other.date), nil
	case StringKind:
		return v.text == other.text, nil
	default:
		return false, ErrNotComparable
	}
}

func (k Kind) String() string {
	names := [...]string{"Empty", "Null", "Nothing", "Error", "Boolean", "Byte", "Integer", "Long", "LongLong", "LongPtr", "Single", "Double", "Currency", "Decimal", "Date", "String", "Object", "Array", "UserDefined", "Missing"}
	if int(k) >= len(names) {
		return fmt.Sprintf("Kind(%d)", k)
	}
	return names[k]
}
