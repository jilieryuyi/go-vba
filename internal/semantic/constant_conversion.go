package semantic

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ConvertConstantToParameterType validates the supported compile-time
// conversion subset for an Optional parameter. It does not emulate
// locale-sensitive VBA conversions or unsupported Variant subtypes.
func ConvertConstantToParameterType(value ConstantValue, typeName string, isVariant bool) error {
	name := strings.ToLower(strings.TrimSpace(typeName))
	if isVariant || name == "" || name == "variant" {
		return nil
	}
	if value.Kind == ConstantNull || value.Kind == ConstantEmpty {
		return fmt.Errorf("Null/Empty cannot be converted by this constant-conversion subset to %s", typeName)
	}
	switch name {
	case "boolean":
		if _, ok := value.numeric(); ok || value.Kind == ConstantBoolean {
			return nil
		}
		if value.Kind == ConstantString {
			if _, err := strconv.ParseBool(strings.ToLower(value.Text)); err == nil {
				return nil
			}
		}
		return fmt.Errorf("constant value is not convertible to Boolean")
	case "byte", "integer", "long":
		n, ok := constantNumericForConversion(value)
		if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
			return fmt.Errorf("constant value is not a finite number")
		}
		rounded := math.RoundToEven(n)
		var min, max float64
		switch name {
		case "byte":
			min, max = 0, 255
		case "integer":
			min, max = -32768, 32767
		default:
			min, max = -2147483648, 2147483647
		}
		if rounded < min || rounded > max {
			return fmt.Errorf("constant value %v is outside the %s range", n, typeName)
		}
		return nil
	case "single":
		n, ok := constantNumericForConversion(value)
		if !ok || math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) > math.MaxFloat32 {
			return fmt.Errorf("constant value is outside the Single range")
		}
		return nil
	case "double":
		n, ok := constantNumericForConversion(value)
		if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
			return fmt.Errorf("constant value is not a finite Double")
		}
		return nil
	case "string":
		switch value.Kind {
		case ConstantString, ConstantInteger, ConstantFloat, ConstantBoolean:
			return nil
		default:
			return fmt.Errorf("constant value cannot be converted to String")
		}
	default:
		return fmt.Errorf("constant conversion to %s is not implemented", typeName)
	}
}

func constantNumericForConversion(value ConstantValue) (float64, bool) {
	if n, ok := value.numeric(); ok {
		return n, true
	}
	if value.Kind == ConstantString {
		n, err := strconv.ParseFloat(strings.TrimSpace(value.Text), 64)
		return n, err == nil
	}
	return 0, false
}
