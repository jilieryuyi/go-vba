package typelib

import (
	"fmt"
	"math"
	"math/big"
	"strings"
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
	VariantVariant  VariantKind = "variant"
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
	// ElementKind is the SAFEARRAY element VARTYPE; VariantVariant means
	// each element is a VARIANT and may contain a different value kind.
	ElementKind VariantKind
	Elements   []AutomationValue
	// ByRef marks a VT_BYREF modifier on the underlying VARIANT type.
	// ReferenceID identifies the shared reference cell within one invocation.
	ByRef       bool
	ReferenceID string
	Referent    *AutomationValue
	// Inner stores the contained value for VT_VARIANT.
	Inner       *AutomationValue
}

// Validate checks the payload fields relevant to the selected VARIANT kind.
func (v AutomationValue) Validate() error {
	return v.validateDepth(0)
}

func (v AutomationValue) validateDepth(depth int) error {
	if depth > 128 {
		return fmt.Errorf("Automation VARIANT nesting exceeds 128 levels")
	}
	if v.ByRef {
		if v.ReferenceID == "" || v.Referent == nil {
			return fmt.Errorf("VT_BYREF requires a reference ID and referent")
		}
		if v.Inner != nil || v.ElementKind != "" || v.Bool || v.Int64 != 0 || v.Uint64 != 0 || v.Float64 != 0 ||
			v.Text != "" || v.ErrorCode != 0 || len(v.Bounds) != 0 || len(v.Elements) != 0 {
			return fmt.Errorf("VT_BYREF wrapper must not carry an inline payload")
		}
		if v.Referent.Kind != v.Kind || v.Referent.ByRef {
			return fmt.Errorf("VT_BYREF referent kind must match the base kind and cannot itself be by-reference")
		}
		return v.Referent.validateDepth(depth + 1)
	}
	if v.ReferenceID != "" || v.Referent != nil {
		return fmt.Errorf("reference metadata requires VT_BYREF")
	}
	if v.Kind != VariantArray && v.ElementKind != "" {
		return fmt.Errorf("SAFEARRAY element kind is only valid for array values")
	}
	if v.Kind != VariantVariant && v.Inner != nil {
		return fmt.Errorf("nested value is only valid for VT_VARIANT")
	}
	switch v.Kind {
	case VariantEmpty, VariantNull, VariantMissing:
		if v.Inner != nil || v.ElementKind != "" || v.Bool || v.Int64 != 0 || v.Uint64 != 0 || v.Float64 != 0 ||
			v.Text != "" || v.ErrorCode != 0 || len(v.Bounds) != 0 || len(v.Elements) != 0 {
			return fmt.Errorf("variant %q must not carry a payload", v.Kind)
		}
	case VariantBool:
		if v.Inner != nil || hasNumericOrTextPayload(v) {
			return fmt.Errorf("variant bool carries an unrelated payload")
		}
	case VariantI1, VariantI2, VariantI4, VariantI8:
		if v.Inner != nil || v.Uint64 != 0 || v.Float64 != 0 || v.Text != "" || v.ErrorCode != 0 || v.Bool || len(v.Bounds) != 0 || len(v.Elements) != 0 {
			return fmt.Errorf("variant %q carries an unrelated payload", v.Kind)
		}
		if v.Kind == VariantI1 && (v.Int64 < -128 || v.Int64 > 127) ||
			v.Kind == VariantI2 && (v.Int64 < -32768 || v.Int64 > 32767) ||
			v.Kind == VariantI4 && (v.Int64 < -2147483648 || v.Int64 > 2147483647) {
			return fmt.Errorf("variant %q integer is out of range", v.Kind)
		}
	case VariantUI1, VariantUI2, VariantUI4, VariantUI8:
		if v.Inner != nil || v.Int64 != 0 || v.Float64 != 0 || v.Text != "" || v.ErrorCode != 0 || v.Bool || len(v.Bounds) != 0 || len(v.Elements) != 0 {
			return fmt.Errorf("variant %q carries an unrelated payload", v.Kind)
		}
		if v.Kind == VariantUI1 && v.Uint64 > 255 ||
			v.Kind == VariantUI2 && v.Uint64 > 65535 ||
			v.Kind == VariantUI4 && v.Uint64 > 4294967295 {
			return fmt.Errorf("variant %q integer is out of range", v.Kind)
		}
	case VariantR4, VariantR8, VariantDate:
		if v.Inner != nil || v.Int64 != 0 || v.Uint64 != 0 || v.Text != "" || v.ErrorCode != 0 || v.Bool || len(v.Bounds) != 0 || len(v.Elements) != 0 {
			return fmt.Errorf("variant %q carries an unrelated payload", v.Kind)
		}
		if math.IsNaN(v.Float64) || math.IsInf(v.Float64, 0) {
			return fmt.Errorf("variant %q requires a finite floating-point value", v.Kind)
		}
		if v.Kind == VariantDate && (v.Float64 < -657434 || v.Float64 > 2958466) {
			return fmt.Errorf("OLE DATE value is outside the supported calendar range")
		}
		if v.Kind == VariantR4 && (v.Float64 > math.MaxFloat32 || v.Float64 < -math.MaxFloat32 ||
			float64(float32(v.Float64)) != v.Float64) {
			return fmt.Errorf("variant r4 value is not exactly representable as float32")
		}
	case VariantCurrency, VariantDecimal, VariantBSTR:
		if v.Inner != nil || v.Int64 != 0 || v.Uint64 != 0 || v.Float64 != 0 || v.ErrorCode != 0 || v.Bool || len(v.Bounds) != 0 || len(v.Elements) != 0 {
			return fmt.Errorf("variant %q carries an unrelated payload", v.Kind)
		}
		if v.Kind == VariantCurrency {
			if err := validateCurrencyText(v.Text); err != nil {
				return fmt.Errorf("variant currency: %w", err)
			}
		}
		if v.Kind == VariantDecimal {
			if err := validateDecimalText(v.Text); err != nil {
				return fmt.Errorf("variant decimal: %w", err)
			}
		}
	case VariantError:
		if v.Inner != nil || v.Int64 != 0 || v.Uint64 != 0 || v.Float64 != 0 || v.Text != "" || v.Bool || len(v.Bounds) != 0 || len(v.Elements) != 0 {
			return fmt.Errorf("variant error carries an unrelated payload")
		}
	case VariantArray:
		if v.ElementKind == "" {
			return fmt.Errorf("variant array must declare its element kind")
		}
		switch v.ElementKind {
		case VariantBool, VariantI1, VariantI2, VariantI4, VariantI8,
			VariantUI1, VariantUI2, VariantUI4, VariantUI8,
			VariantR4, VariantR8, VariantCurrency, VariantDecimal,
			VariantDate, VariantBSTR, VariantError, VariantVariant:
		default:
			return fmt.Errorf("variant array has unsupported element kind %q", v.ElementKind)
		}
		if v.Inner != nil || v.Bool || v.Int64 != 0 || v.Uint64 != 0 || v.Float64 != 0 || v.Text != "" || v.ErrorCode != 0 {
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
			if v.ElementKind != VariantVariant && v.Elements[i].Kind != v.ElementKind {
				return fmt.Errorf("variant array element %d has kind %q, want %q", i, v.Elements[i].Kind, v.ElementKind)
			}
			if err := v.Elements[i].validateDepth(depth + 1); err != nil {
				return fmt.Errorf("variant array element %d: %w", i, err)
			}
		}
	case VariantVariant:
		if v.Inner == nil {
			return fmt.Errorf("VT_VARIANT requires an inner value")
		}
		if v.Bool || v.Int64 != 0 || v.Uint64 != 0 || v.Float64 != 0 ||
			v.Text != "" || v.ErrorCode != 0 || len(v.Bounds) != 0 || len(v.Elements) != 0 {
			return fmt.Errorf("VT_VARIANT wrapper must not carry an inline payload")
		}
		if err := v.Inner.validateDepth(depth + 1); err != nil {
			return fmt.Errorf("nested VT_VARIANT: %w", err)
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


// validateDecimalParts parses a plain base-10 decimal without exponent
// notation and returns its sign, integer coefficient, and fractional scale.
func validateDecimalParts(value string) (negative bool, coefficient *big.Int, scale int, err error) {
	if value == "" {
		return false, nil, 0, fmt.Errorf("decimal text is empty")
	}
	remaining := value
	if remaining[0] == '-' {
		negative = true
		remaining = remaining[1:]
	} else if remaining[0] == '+' {
		return false, nil, 0, fmt.Errorf("leading plus sign is not canonical")
	}
	if remaining == "" {
		return false, nil, 0, fmt.Errorf("decimal has no digits")
	}
	parts := strings.Split(remaining, ".")
	if len(parts) > 2 || parts[0] == "" {
		return false, nil, 0, fmt.Errorf("invalid decimal syntax %q", value)
	}
	if len(parts[0]) > 1 && parts[0][0] == '0' {
		return false, nil, 0, fmt.Errorf("decimal has a leading zero")
	}
	for _, part := range parts {
		if part == "" && len(parts) == 2 {
			return false, nil, 0, fmt.Errorf("decimal point must be followed by fractional digits")
		}
		for _, digit := range part {
			if digit < '0' || digit > '9' {
				return false, nil, 0, fmt.Errorf("invalid decimal digit in %q", value)
			}
		}
	}
	if len(parts) == 2 {
		scale = len(parts[1])
	}
	digits := parts[0]
	if len(parts) == 2 {
		digits += parts[1]
	}
	coefficient = new(big.Int)
	if _, ok := coefficient.SetString(digits, 10); !ok {
		return false, nil, 0, fmt.Errorf("invalid decimal coefficient")
	}
	return negative, coefficient, scale, nil
}

func validateCurrencyText(value string) error {
	negative, coefficient, scale, err := validateDecimalParts(value)
	if err != nil {
		return err
	}
	if scale > 4 {
		return fmt.Errorf("scale %d exceeds Currency's four fractional digits", scale)
	}
	coefficient.Mul(coefficient, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(4-scale)), nil))
	limit := new(big.Int).SetUint64(1<<63 - 1)
	if negative {
		limit.SetUint64(1 << 63)
	}
	if coefficient.Cmp(limit) > 0 {
		return fmt.Errorf("value is outside the signed 64-bit Currency range")
	}
	return nil
}

func validateDecimalText(value string) error {
	_, coefficient, scale, err := validateDecimalParts(value)
	if err != nil {
		return err
	}
	if scale > 28 {
		return fmt.Errorf("scale %d exceeds Decimal's 28 fractional digits", scale)
	}
	limit := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 96), big.NewInt(1))
	if coefficient.Cmp(limit) > 0 {
		return fmt.Errorf("coefficient exceeds Decimal's 96-bit range")
	}
	return nil
}
