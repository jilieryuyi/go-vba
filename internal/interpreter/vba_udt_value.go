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


// PutFileUDTRecord serializes a typed UDT through its explicit layout and
// writes exactly one Random-mode record. The record length must match the
// declared layout size; implicit ABI padding is never guessed.
func (c *EvaluationContext) PutFileUDTRecord(number int, record int64, layout VBAUDTLayout, value runtime.Variant) error {
	if layout.Size < 1 {
		return fmt.Errorf("VBA UDT %s: invalid record size %d", layout.Name, layout.Size)
	}
	data, err := EncodeVBAUDTValue(layout, value)
	if err != nil {
		return err
	}
	if len(data) != layout.Size {
		return fmt.Errorf("VBA UDT %s: codec emitted %d bytes, layout declares %d", layout.Name, len(data), layout.Size)
	}
	return c.PutFileRecord(number, record, data)
}

// GetFileUDTRecord reads one Random-mode record into destination. Existing UDT
// and nested UDT identities are retained rather than replaced with anonymous
// values produced by the byte decoder.
func (c *EvaluationContext) GetFileUDTRecord(number int, record int64, layout VBAUDTLayout, destination runtime.Variant) (runtime.Variant, error) {
	data, err := c.GetFileRecord(number, record)
	if err != nil {
		return runtime.Variant{}, err
	}
	if len(data) != layout.Size {
		return runtime.Variant{}, fmt.Errorf("VBA UDT %s: Random record has %d bytes; layout requires exactly %d", layout.Name, len(data), layout.Size)
	}
	return decodeVBAUDTInto(layout, destination, data)
}

func decodeVBAUDTInto(layout VBAUDTLayout, destination runtime.Variant, data []byte) (runtime.Variant, error) {
	if destination.Kind() != runtime.UserDefinedKind {
		return runtime.Variant{}, fmt.Errorf("VBA UDT %s: destination has kind %s, want UserDefined", layout.Name, destination.Kind())
	}
	typeName, err := destination.UserDefinedTypeName()
	if err != nil {
		return runtime.Variant{}, err
	}
	if typeName != "" && !strings.EqualFold(typeName, layout.Name) {
		return runtime.Variant{}, fmt.Errorf("VBA UDT %s: destination type is %s", layout.Name, typeName)
	}
	fields, err := layout.Decode(data)
	if err != nil {
		return runtime.Variant{}, err
	}
	updated := destination.Clone()
	for _, field := range layout.Fields {
		value := fields[field.Name]
		if field.Nested != nil {
			current, fieldErr := destination.Field(field.Name)
			if fieldErr != nil {
				return runtime.Variant{}, fmt.Errorf("VBA UDT %s.%s: %w", layout.Name, field.Name, fieldErr)
			}
			value, fieldErr = decodeVBAUDTInto(*field.Nested, current, data[field.Offset:field.Offset+field.Size])
			if fieldErr != nil {
				return runtime.Variant{}, fmt.Errorf("VBA UDT %s.%s: %w", layout.Name, field.Name, fieldErr)
			}
		} else if field.ArrayElementNested != nil {
			current, fieldErr := destination.Field(field.Name)
			if fieldErr != nil {
				return runtime.Variant{}, fmt.Errorf("VBA UDT %s.%s: %w", layout.Name, field.Name, fieldErr)
			}
			value, fieldErr = decodeVBAUDTArrayInto(*field.ArrayElementNested, field.ArrayBounds, current, data[field.Offset:field.Offset+field.Size])
			if fieldErr != nil {
				return runtime.Variant{}, fmt.Errorf("VBA UDT %s.%s: %w", layout.Name, field.Name, fieldErr)
			}
		}
		if err := updated.SetField(field.Name, value); err != nil {
			return runtime.Variant{}, fmt.Errorf("VBA UDT %s.%s: %w", layout.Name, field.Name, err)
		}
	}
	return updated, nil
}

 
// decodeVBAUDTArrayInto updates a fixed array of nested UDT values in place
// from the destination's point of view: each decoded element is merged into
// its existing typed value so declaration identities survive Get #.
func decodeVBAUDTArrayInto(elementLayout VBAUDTLayout, expectedBounds []runtime.ArrayBound, destination runtime.Variant, data []byte) (runtime.Variant, error) {
	if destination.Kind() != runtime.ArrayKind {
		return runtime.Variant{}, fmt.Errorf("VBA UDT array: destination has kind %s, want Array", destination.Kind())
	}
	bounds, err := destination.ArrayBounds()
	if err != nil {
		return runtime.Variant{}, err
	}
	if len(bounds) == 0 {
		return runtime.Variant{}, fmt.Errorf("VBA UDT array: destination is unallocated")
	}
	if len(bounds) != len(expectedBounds) {
		return runtime.Variant{}, fmt.Errorf("VBA UDT array: destination has %d dimensions, layout requires %d", len(bounds), len(expectedBounds))
	}
	for dimension, bound := range expectedBounds {
		if bounds[dimension] != bound {
			return runtime.Variant{}, fmt.Errorf("VBA UDT array: destination dimension %d bounds %d To %d do not match layout bounds %d To %d", dimension+1, bounds[dimension].Lower, bounds[dimension].Upper, bound.Lower, bound.Upper)
		}
	}
	elements, err := destination.Elements()
	if err != nil {
		return runtime.Variant{}, err
	}
	if elementLayout.Size < 1 || len(elements) == 0 || len(elements) > len(data)/elementLayout.Size || len(data) != len(elements)*elementLayout.Size {
		return runtime.Variant{}, fmt.Errorf("VBA UDT array: payload size %d does not match %d elements of %d bytes", len(data), len(elements), elementLayout.Size)
	}
	updated := destination.Clone()
	for index, current := range elements {
		start := index * elementLayout.Size
		value, decodeErr := decodeVBAUDTInto(elementLayout, current, data[start:start+elementLayout.Size])
		if decodeErr != nil {
			return runtime.Variant{}, fmt.Errorf("element %d: %w", index, decodeErr)
		}
		if err := updated.SetElement(index, value); err != nil {
			return runtime.Variant{}, fmt.Errorf("element %d: %w", index, err)
		}
	}
	return updated, nil
}
