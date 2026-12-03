package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// vbaUDTFieldLayout describes one scalar field at an explicit byte offset.
// Offsets and total size are supplied by the VBA layout resolver; this codec
// never assumes Go struct alignment or field packing rules.
type vbaUDTFieldLayout struct {
	Name   string
	Kind   runtime.Kind
	Offset int
}

type vbaUDTLayout struct {
	TypeName string
	Size     int
	Fields   []vbaUDTFieldLayout
}

func validateVBAUDTLayout(layout vbaUDTLayout) error {
	if strings.TrimSpace(layout.TypeName) == "" {
		return fmt.Errorf("VBA file I/O: UDT layout has no type name")
	}
	if layout.Size < 1 {
		return fmt.Errorf("VBA file I/O: UDT %s has invalid record size %d", layout.TypeName, layout.Size)
	}
	if len(layout.Fields) == 0 {
		return fmt.Errorf("VBA file I/O: UDT %s has no fields", layout.TypeName)
	}
	occupied := make([]bool, layout.Size)
	seen := make(map[string]struct{}, len(layout.Fields))
	for _, field := range layout.Fields {
		name := strings.ToLower(strings.TrimSpace(field.Name))
		if name == "" {
			return fmt.Errorf("VBA file I/O: UDT %s contains an unnamed field", layout.TypeName)
		}
		if _, exists := seen[name]; exists {
			return fmt.Errorf("VBA file I/O: UDT %s contains duplicate field %s", layout.TypeName, field.Name)
		}
		seen[name] = struct{}{}
		width, err := vbaFileValueSize(field.Kind)
		if err != nil {
			return fmt.Errorf("VBA file I/O: UDT %s field %s: %w", layout.TypeName, field.Name, err)
		}
		if field.Offset < 0 || field.Offset > layout.Size-width {
			return fmt.Errorf("VBA file I/O: UDT %s field %s range %d..%d exceeds record size %d", layout.TypeName, field.Name, field.Offset, field.Offset+width, layout.Size)
		}
		for i := field.Offset; i < field.Offset+width; i++ {
			if occupied[i] {
				return fmt.Errorf("VBA file I/O: UDT %s field %s overlaps another field at byte %d", layout.TypeName, field.Name, i)
			}
			occupied[i] = true
		}
	}
	return nil
}

// encodeVBAFileUDT serializes declared scalar fields into the exact offsets
// supplied by the host's VBA layout resolver. Unoccupied bytes remain zero.
func encodeVBAFileUDT(value runtime.Variant, layout vbaUDTLayout) ([]byte, error) {
	if err := validateVBAUDTLayout(layout); err != nil {
		return nil, err
	}
	if value.Kind() != runtime.UserDefinedKind {
		return nil, fmt.Errorf("VBA file I/O: expected UDT %s, got %s", layout.TypeName, value.Kind())
	}
	name, err := value.UserDefinedTypeName()
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(name, layout.TypeName) {
		return nil, fmt.Errorf("VBA file I/O: UDT type mismatch: value is %s, layout is %s", name, layout.TypeName)
	}
	values, err := value.Fields()
	if err != nil {
		return nil, err
	}
	if len(values) != len(layout.Fields) {
		return nil, fmt.Errorf("VBA file I/O: UDT %s has %d values, layout declares %d fields", layout.TypeName, len(values), len(layout.Fields))
	}
	data := make([]byte, layout.Size)
	for _, field := range layout.Fields {
		fieldValue, ok := values[field.Name]
		if !ok {
			for name, candidate := range values {
				if strings.EqualFold(name, field.Name) {
					fieldValue, ok = candidate, true
					break
				}
			}
		}
		if !ok {
			return nil, fmt.Errorf("VBA file I/O: UDT %s is missing field %s", layout.TypeName, field.Name)
		}
		encoded, encodeErr := encodeVBAFileValue(fieldValue)
		if encodeErr != nil {
			return nil, fmt.Errorf("VBA file I/O: UDT %s field %s: %w", layout.TypeName, field.Name, encodeErr)
		}
		if fieldValue.Kind() != field.Kind {
			return nil, fmt.Errorf("VBA file I/O: UDT %s field %s has subtype %s; layout requires %s", layout.TypeName, field.Name, fieldValue.Kind(), field.Kind)
		}
		copy(data[field.Offset:field.Offset+len(encoded)], encoded)
	}
	return data, nil
}

// decodeVBAFileUDT decodes fields at explicit offsets while preserving the
// destination's declared UDT identity and field names.
func decodeVBAFileUDT(destination runtime.Variant, data []byte, layout vbaUDTLayout) (runtime.Variant, error) {
	if err := validateVBAUDTLayout(layout); err != nil {
		return runtime.Variant{}, err
	}
	if destination.Kind() != runtime.UserDefinedKind {
		return runtime.Variant{}, fmt.Errorf("VBA file I/O: expected destination UDT %s, got %s", layout.TypeName, destination.Kind())
	}
	name, err := destination.UserDefinedTypeName()
	if err != nil {
		return runtime.Variant{}, err
	}
	if !strings.EqualFold(name, layout.TypeName) {
		return runtime.Variant{}, fmt.Errorf("VBA file I/O: destination UDT type mismatch: value is %s, layout is %s", name, layout.TypeName)
	}
	if len(data) < layout.Size {
		return runtime.Variant{}, fmt.Errorf("VBA file I/O: UDT %s record is %d bytes; need %d", layout.TypeName, len(data), layout.Size)
	}
	updated := destination.Clone()
	for _, field := range layout.Fields {
		width, _ := vbaFileValueSize(field.Kind)
		value, consumed, decodeErr := decodeVBAFileValue(field.Kind, data[field.Offset:field.Offset+width])
		if decodeErr != nil {
			return runtime.Variant{}, fmt.Errorf("VBA file I/O: UDT %s field %s: %w", layout.TypeName, field.Name, decodeErr)
		}
		if consumed != width {
			return runtime.Variant{}, fmt.Errorf("VBA file I/O: UDT %s field %s consumed %d bytes; expected %d", layout.TypeName, field.Name, consumed, width)
		}
		if err := updated.SetField(field.Name, value); err != nil {
			return runtime.Variant{}, fmt.Errorf("VBA file I/O: UDT %s field %s: %w", layout.TypeName, field.Name, err)
		}
	}
	return updated, nil
}
