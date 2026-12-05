package runtime

import (
	"fmt"
	"math/big"
	"time"
)

// AutomationVARTYPE values mirror the stable COM VARTYPE constants. The
// portable runtime intentionally does not import Windows headers.
type AutomationVARTYPE uint16

const (
	AutomationVTEmpty AutomationVARTYPE = 0
	AutomationVTNull AutomationVARTYPE = 1
	AutomationVTI2 AutomationVARTYPE = 2
	AutomationVTI4 AutomationVARTYPE = 3
	AutomationVTR4 AutomationVARTYPE = 4
	AutomationVTR8 AutomationVARTYPE = 5
	AutomationVTCurrency AutomationVARTYPE = 6
	AutomationVTDate AutomationVARTYPE = 7
	AutomationVTBSTR AutomationVARTYPE = 8
	AutomationVTDispatch AutomationVARTYPE = 9
	AutomationVTError AutomationVARTYPE = 10
	AutomationVTBool AutomationVARTYPE = 11
	AutomationVTVariant AutomationVARTYPE = 12
	AutomationVTDecimal AutomationVARTYPE = 14
	AutomationVTI1 AutomationVARTYPE = 16
	AutomationVTUI1 AutomationVARTYPE = 17
	AutomationVTUI2 AutomationVARTYPE = 18
	AutomationVTUI4 AutomationVARTYPE = 19
	AutomationVTI8 AutomationVARTYPE = 20
	AutomationVTUI8 AutomationVARTYPE = 21
	AutomationVTArray AutomationVARTYPE = 0x2000
	AutomationVTByRef AutomationVARTYPE = 0x4000
)

// AutomationValue is an owned, platform-neutral representation of the
// Automation VARIANT payload. Object values remain opaque host references;
// native adapters are responsible for AddRef/Release and BSTR allocation.
type AutomationValue struct {
	VARTYPE AutomationVARTYPE
	Value any
	Bounds []ArrayBound
}

// VariantToAutomationValue converts scalar and Variant-array values. It does
// not create native VARIANT memory and rejects VBA-only values that have no
// unambiguous Automation representation.
func VariantToAutomationValue(value Variant) (AutomationValue, error) {
	out := AutomationValue{}
	switch value.Kind() {
	case EmptyKind:
		out.VARTYPE = AutomationVTEmpty
	case NullKind:
		out.VARTYPE = AutomationVTNull
	case MissingKind:
		out.VARTYPE, out.Value = AutomationVTError, int32(-2147352572) // DISP_E_PARAMNOTFOUND
	case ErrorKind:
		code, _ := value.ErrorCode()
		out.VARTYPE, out.Value = AutomationVTError, code
	case BooleanKind:
		v, _ := value.Bool()
		out.VARTYPE, out.Value = AutomationVTBool, v
	case ByteKind:
		v, _ := value.Uint64()
		out.VARTYPE, out.Value = AutomationVTUI1, uint8(v)
	case IntegerKind:
		v, _ := value.Int64()
		out.VARTYPE, out.Value = AutomationVTI2, int16(v)
	case LongKind:
		v, _ := value.Int64()
		out.VARTYPE, out.Value = AutomationVTI4, int32(v)
	case LongLongKind:
		v, _ := value.Int64()
		out.VARTYPE, out.Value = AutomationVTI8, v
	case SingleKind:
		v, _ := value.Float64()
		out.VARTYPE, out.Value = AutomationVTR4, float32(v)
	case DoubleKind:
		v, _ := value.Float64()
		out.VARTYPE, out.Value = AutomationVTR8, v
	case CurrencyKind:
		v, _ := value.Int64()
		out.VARTYPE, out.Value = AutomationVTCurrency, v
	case DecimalKind:
		v, err := value.DecimalValue()
		if err != nil { return AutomationValue{}, err }
		out.VARTYPE, out.Value = AutomationVTDecimal, v.RatString()
	case DateKind:
		v, _ := value.Time()
		out.VARTYPE, out.Value = AutomationVTDate, v
	case StringKind:
		v, _ := value.Text()
		out.VARTYPE, out.Value = AutomationVTBSTR, v
	case ObjectKind:
		v, _ := value.Object()
		out.VARTYPE, out.Value = AutomationVTDispatch, v
	case NothingKind:
		out.VARTYPE = AutomationVTDispatch
	case ArrayKind:
		elements, err := value.Elements()
		if err != nil { return AutomationValue{}, err }
		out.VARTYPE = AutomationVTArray | AutomationVTVariant
		out.Bounds, err = value.ArrayBounds()
		if err != nil { return AutomationValue{}, err }
		items := make([]AutomationValue, len(elements))
		for i := range elements {
			items[i], err = variantToAutomationValue(elements[i], depth+1)
			if err != nil { return AutomationValue{}, fmt.Errorf("Automation array element %d: %w", i, err) }
		}
		out.Value = items
	default:
		return AutomationValue{}, fmt.Errorf("VBA subtype %d has no supported Automation representation", value.Kind())
	}
	if err := out.Validate(); err != nil {
		return AutomationValue{}, err
	}
	return out, nil
}

// AutomationValueToVariant converts the portable representation back into a
// VBA Variant. Arrays must be VT_ARRAY|VT_VARIANT; typed SAFEARRAY conversion
// is intentionally left to a future native adapter extension.
func AutomationValueToVariant(value AutomationValue) (Variant, error) {
	if value.VARTYPE&AutomationVTByRef != 0 {
		return Variant{}, fmt.Errorf("ByRef Automation values require an explicit reference adapter")
	}
	if err := value.Validate(); err != nil {
		return Variant{}, err
	}
	if value.VARTYPE&AutomationVTArray != 0 {
		if value.VARTYPE != AutomationVTArray|AutomationVTVariant {
			return Variant{}, fmt.Errorf("unsupported Automation SAFEARRAY VARTYPE %#x", value.VARTYPE)
		}
		items, ok := value.Value.([]AutomationValue)
		if !ok { return Variant{}, fmt.Errorf("Automation SAFEARRAY payload has type %T", value.Value) }
		converted := make([]Variant, len(items))
		for i := range items {
			var err error
			converted[i], err = AutomationValueToVariant(items[i])
			if err != nil { return Variant{}, fmt.Errorf("Automation array element %d: %w", i, err) }
		}
		if len(value.Bounds) == 0 {
			if len(converted) != 0 { return Variant{}, fmt.Errorf("Automation array has elements but no bounds") }
			return UnallocatedArray(), nil
		}
		count, err := arrayElementCount(value.Bounds)
		if err != nil { return Variant{}, err }
		if count != len(converted) { return Variant{}, fmt.Errorf("Automation array bounds describe %d elements, payload has %d", count, len(converted)) }
		return Variant{kind: ArrayKind, array: converted, arrayBounds: append([]ArrayBound(nil), value.Bounds...), arrayDefault: variantPointer(Empty())}, nil
	}
	switch value.VARTYPE {
	case AutomationVTEmpty: return Empty(), nil
	case AutomationVTNull: return Null(), nil
	case AutomationVTError:
		v, ok := value.Value.(int32); if !ok { return Variant{}, fmt.Errorf("VT_ERROR payload has type %T", value.Value) }
		if v == -2147352572 { return Missing(), nil }
		return ErrorValue(v), nil
	case AutomationVTBool:
		v, ok := value.Value.(bool); if !ok { return Variant{}, fmt.Errorf("VT_BOOL payload has type %T", value.Value) }; return Boolean(v), nil
	case AutomationVTUI1:
		v, ok := value.Value.(uint8); if !ok { return Variant{}, fmt.Errorf("VT_UI1 payload has type %T", value.Value) }; return Byte(v), nil
	case AutomationVTI2:
		v, ok := value.Value.(int16); if !ok { return Variant{}, fmt.Errorf("VT_I2 payload has type %T", value.Value) }; return Integer(v), nil
	case AutomationVTI4:
		v, ok := value.Value.(int32); if !ok { return Variant{}, fmt.Errorf("VT_I4 payload has type %T", value.Value) }; return Long(v), nil
	case AutomationVTI8:
		v, ok := value.Value.(int64); if !ok { return Variant{}, fmt.Errorf("VT_I8 payload has type %T", value.Value) }; return LongLong(v), nil
	case AutomationVTR4:
		v, ok := value.Value.(float32); if !ok { return Variant{}, fmt.Errorf("VT_R4 payload has type %T", value.Value) }; return Single(v), nil
	case AutomationVTR8:
		v, ok := value.Value.(float64); if !ok { return Variant{}, fmt.Errorf("VT_R8 payload has type %T", value.Value) }; return Double(v), nil
	case AutomationVTCurrency:
		v, ok := value.Value.(int64); if !ok { return Variant{}, fmt.Errorf("VT_CY payload has type %T", value.Value) }; return Currency(v), nil
	case AutomationVTDecimal:
		s, ok := value.Value.(string); if !ok { return Variant{}, fmt.Errorf("VT_DECIMAL payload has type %T", value.Value) }
		r, ok := new(big.Rat).SetString(s); if !ok { return Variant{}, fmt.Errorf("invalid VT_DECIMAL payload %q", s) }; return Decimal(r)
	case AutomationVTDate:
		v, ok := value.Value.(time.Time); if !ok { return Variant{}, fmt.Errorf("VT_DATE payload has type %T", value.Value) }; return Date(v), nil
	case AutomationVTBSTR:
		v, ok := value.Value.(string); if !ok { return Variant{}, fmt.Errorf("VT_BSTR payload has type %T", value.Value) }; return String(v), nil
	case AutomationVTDispatch:
		if value.Value == nil { return Nothing(), nil }
		v, ok := value.Value.(Object); if !ok { return Variant{}, fmt.Errorf("VT_DISPATCH payload has type %T", value.Value) }; return ObjectValue(v), nil
	default:
		return Variant{}, fmt.Errorf("unsupported Automation VARTYPE %#x", value.VARTYPE)
	}
}
