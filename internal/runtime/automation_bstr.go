package runtime

import (
	"fmt"
	"unicode/utf16"
)

// AutomationBSTR is the platform-neutral, length-aware representation of a
// COM BSTR payload. BSTR is a counted UTF-16 string: embedded NUL code units
// are valid and must not truncate the value. Units excludes any optional
// native trailing terminator; a Windows adapter allocates native storage
// with SysAllocStringLen and owns that allocation separately.
type AutomationBSTR struct {
	Units []uint16
}

// NewAutomationBSTR encodes a Go string as UTF-16 code units.
func NewAutomationBSTR(value string) AutomationBSTR {
	return AutomationBSTR{Units: utf16.Encode([]rune(value))}
}

// Clone returns an independent copy of the UTF-16 payload.
func cloneUTF16Units(units []uint16) []uint16 {
	if units == nil {
		return nil
	}
	cloned := make([]uint16, len(units))
	copy(cloned, units)
	return cloned
}

func (value AutomationBSTR) Clone() AutomationBSTR {
	return AutomationBSTR{Units: cloneUTF16Units(value.Units)}
}

// String decodes the full counted payload. Embedded NULs are preserved.
func (value AutomationBSTR) String() string {
	return string(utf16.Decode(value.Units))
}

// Len returns the number of UTF-16 code units, not Unicode code points or bytes.
func (value AutomationBSTR) Len() int {
	return len(value.Units)
}

// ValidateLength checks that the payload can be represented by the ULONG
// character count accepted by SysAllocStringLen on Windows.
func (value AutomationBSTR) ValidateLength() error {
	if uint64(len(value.Units)) > uint64(^uint32(0)) {
		return fmt.Errorf("BSTR length %d exceeds the native ULONG limit", len(value.Units))
	}
	return nil
}

// AutomationValueToBSTR extracts a VT_BSTR payload into a counted UTF-16
// representation. It rejects non-string values rather than coercing them.
func AutomationValueToBSTR(value AutomationValue) (AutomationBSTR, error) {
	if value.VARTYPE != AutomationVTBSTR {
		return AutomationBSTR{}, fmt.Errorf("expected VT_BSTR, got VARTYPE %#x", value.VARTYPE)
	}
	var result AutomationBSTR
	switch payload := value.Value.(type) {
	case AutomationBSTR:
		result = payload.Clone()
	case string: // Backward-compatible payload accepted from older adapters.
		result = NewAutomationBSTR(payload)
	default:
		return AutomationBSTR{}, fmt.Errorf("VT_BSTR payload has type %T", value.Value)
	}
	if err := result.ValidateLength(); err != nil {
		return AutomationBSTR{}, err
	}
	return result, nil
}

// BSTRToAutomationValue converts the complete counted UTF-16 payload to the
// portable string representation without scanning for a NUL terminator.
func BSTRToAutomationValue(value AutomationBSTR) AutomationValue {
	return AutomationValue{VARTYPE: AutomationVTBSTR, Value: value.Clone()}
}

// VariantToAutomationBSTR converts a VBA String Variant to counted UTF-16.
func VariantToAutomationBSTR(value Variant) (AutomationBSTR, error) {
	units, err := value.TextUTF16()
	if err != nil { return AutomationBSTR{}, err }
	result := AutomationBSTR{Units: units}
	if err := result.ValidateLength(); err != nil {
		return AutomationBSTR{}, err
	}
	return result, nil
}

// AutomationBSTRToVariant decodes a counted UTF-16 BSTR into a VBA String.
func AutomationBSTRToVariant(value AutomationBSTR) Variant {
	return StringFromUTF16(value.Units)
}
