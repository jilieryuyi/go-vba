package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// EncodeVBAUDTValue encodes a runtime UDT using an explicitly validated
// layout. The UDT's declared type name, when present, must match the layout.
func EncodeVBAUDTValue(layout VBAUDTLayout, value runtime.Variant) ([]byte, error) {
	if value.Kind() != runtime.UserDefinedKind {
		return nil, fmt.Errorf("VBA UDT %s: got %s value, want UserDefined", layout.Name, value.Kind())
	}
	typeName, err := value.UserDefinedTypeName()
	if err != nil {
		return nil, err
	}
	if typeName != "" && !strings.EqualFold(typeName, layout.Name) {
		return nil, fmt.Errorf("VBA UDT layout %s cannot encode value of type %s", layout.Name, typeName)
	}
	fields, err := value.Fields()
	if err != nil {
		return nil, err
	}
	return layout.Encode(fields)
}

// DecodeVBAUDTValue decodes one record into a typed runtime UDT value.
func DecodeVBAUDTValue(layout VBAUDTLayout, data []byte) (runtime.Variant, error) {
	fields, err := layout.Decode(data)
	if err != nil {
		return runtime.Variant{}, err
	}
	return runtime.UserDefinedValue(layout.Name, fields), nil
}
