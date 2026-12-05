package typelib

import (
	"fmt"
	"math"
)

// VariantKind identifies a portable Automation VARIANT payload category.
// The representation deliberately avoids platform-specific COM types.
type VariantKind string

const (
	VariantEmpty    VariantKind = "empty"
	VariantNull     VariantKind = "null"
	VariantMissing  VariantKind = "missing"
	VariantBool     VariantKind = "bool"
	VariantI1       VariantKind = "i1"
	VariantI2       VariantKind = "i2"
	VariantI4       VariantKind = "i4"
	VariantI8       VariantKind = "i8"
	VariantUI1      VariantKind = "ui1"
	VariantUI2      VariantKind = "ui2"
	VariantUI4      VariantKind = "ui4"
	VariantUI8      VariantKind = "ui8"
	VariantR4       VariantKind = "r4"
	VariantR8       VariantKind = "r8"
	VariantCurrency VariantKind = "currency"
	VariantDecimal  VariantKind = "decimal"
	VariantDate     VariantKind = "date"
	VariantBSTR     VariantKind = "bstr"
	VariantError    VariantKind = "error"
	VariantArray    VariantKind = "array"
)

// ArrayBound describes one SAFEARRAY dimension. LowerBound is signed because
// Automation arrays may use non-zero and negative lower bounds.
type ArrayBound struct {
	LowerBound int32
	Length     uint32
}

// AutomationValue is a lossless, platform-neutral representation of selected
// Automation VARIANT values. Currency and Decimal use canonical decimal text
// to avoid binary floating-point rounding. Date stores the OLE DATE number.
// Arrays are flattened in Automation's element order and retain every bound.
type AutomationValue struct {
	Kind       VariantKind
	Bool       bool
	Int64      int64
	Uint64     uint64
	Float64    float64
	Text       string
	ErrorCode  int32
	Bounds     []ArrayBound
	Elements   []AutomationValue
}

// Validate checks the payload fields relevant to the selected VARIANT kind.
func (v AutomationValue) Validate() error {
	switch v.Kind {
	case VariantEmpty, VariantNull, VariantMissing:
		if v.Bool || v.Int64 != 0 || v.Uint64 != 0 || v.Float64 != 0 ||
			v.Text != "" || v.ErrorCode != 0 || len(v.Bounds) != 0 || len(v.Elements) != 0 {
			return fmt.Errorf("variant %q must not carry a payload", v.Kind)
		}
	case VariantBool:
		if hasNumericOrTextPayload(v) {
			return fmt.Errorf("variant bool carries an unrelated payload")
		}
	case VariantI1, VariantI2, VariantI4, VariantI8:
		if v.Uint64 != 0 || v.Float64 != 0 || v.Text != "" || v.ErrorCode != 0 || v.Bool || len(v.Bounds) != 0 || len(v.Elements) != 0 {
			return fmt.Errorf("variant %q carries an unrelated payload", v.Kind)
		}
		if v.Kind == VariantI1 && (v.Int64 < -128 || v.Int64 > 127) ||
			v.Kind == VariantI2 && (v.Int64 < -32768 || v.Int64 > 32767) ||
			v.Kind == VariantI4 && (v.Int64 < -2147483648 || v.Int64 > 2147483647) {
			return fmt.Errorf("variant %q integer is out of range", v.Kind)
		}
	case VariantUI1, VariantUI2, VariantUI4, VariantUI8:
		if v.Int64 != 0 || v.Float64 != 0 || v.Text != "" || v.ErrorCode != 0 || v.Bool || len(v.Bounds) != 0 || len(v.Elements) != 0 {
			return fmt.Errorf("variant %q carries an unrelated payload", v.Kind)
		}
		if v.Kind == VariantUI1 && v.Uint64 > 255 ||
			v.Kind == VariantUI2 && v.Uint64 > 65535 ||
			v.Kind == VariantUI4 && v.Uint64 > 4294967295 {
			return fmt.Errorf("variant %q integer is out of range", v.Kind)
		}
	case VariantR4, VariantR8, VariantDate:
		if v.Int64 != 0 || v.Uint64 != 0 || v.Text != "" || v.ErrorCode != 0 || v.Bool || len(v.Bounds) != 0 || len(v.Elements) != 0 {
			return fmt.Errorf("variant %q carries an unrelated payload", v.Kind)
		}
		if v.Kind == VariantR4 && (v.Float64 > math.MaxFloat32 || v.Float64 < -math.MaxFloat32 ||
			float64(float32(v.Float64)) != v.Float64) {
			return fmt.Errorf("variant r4 value is not exactly representable as float32")
		}
	case VariantCurrency, VariantDecimal, VariantBSTR:
		if v.Int64 != 0 || v.Uint64 != 0 || v.Float64 != 0 || v.ErrorCode != 0 || v.Bool || len(v.Bounds) != 0 || len(v.Elements) != 0 {
			return fmt.Errorf("variant %q carries an unrelated payload", v.Kind)
		}
		if v.Kind != VariantBSTR && v.Text == "" {
			return fmt.Errorf("variant %q requires canonical decimal text", v.Kind)
		}
	case VariantError:
		if v.Int64 != 0 || v.Uint64 != 0 || v.Float64 != 0 || v.Text != "" || v.Bool || len(v.Bounds) != 0 || len(v.Elements) != 0 {
			return fmt.Errorf("variant error carries an unrelated payload")
		}
	case VariantArray:
		if v.Bool || v.Int64 != 0 || v.Uint64 != 0 || v.Float64 != 0 || v.Text != "" || v.ErrorCode != 0 {
			return fmt.Errorf("variant array carries an unrelated scalar payload")
		}
		if len(v.Bounds) == 0 {
			return fmt.Errorf("variant array must declare at least one dimension")
		}
		count := uint64(1)
		for _, bound := range v.Bounds {
			if bound.Length > 0 && int64(bound.LowerBound)+int64(bound.Length)-1 > int64(1<<31 - 1) {
				return fmt.Errorf("variant array upper bound overflows int32")
			}
			if bound.Length > 0 && count > ^uint64(0)/uint64(bound.Length) {
				return fmt.Errorf("variant array element count overflows uint64")
			}
			count *= uint64(bound.Length)
			if count > uint64(^uint(0)>>1) {
				return fmt.Errorf("variant array element count overflows int")
			}
		}
		if count != uint64(len(v.Elements)) {
			return fmt.Errorf("variant array bounds describe %d elements, got %d", count, len(v.Elements))
		}
		for i := range v.Elements {
			if err := v.Elements[i].Validate(); err != nil {
				return fmt.Errorf("variant array element %d: %w", i, err)
			}
		}
	default:
		return fmt.Errorf("unsupported Automation VARIANT kind %q", v.Kind)
	}
	return nil
}

func hasNumericOrTextPayload(v AutomationValue) bool {
	return v.Int64 != 0 || v.Uint64 != 0 || v.Float64 != 0 ||
		v.Text != "" || v.ErrorCode != 0 || len(v.Bounds) != 0 || len(v.Elements) != 0
}
