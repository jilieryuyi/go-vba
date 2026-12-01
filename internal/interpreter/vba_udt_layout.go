package interpreter

import (
	"fmt"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// VBAUDTFieldLayout describes one field in declaration order. Offset is
// explicit because VBA UDT alignment is target/ABI-sensitive. String fields
// require an explicit fixed width and encoding; no host code page is inferred.
type VBAUDTFieldLayout struct {
	Name     string
	Kind     runtime.Kind
	Offset   int
	Size     int
	Encoding string // currently "ASCII" for fixed-width String fields
}

// VBAUDTLayout is a validated byte layout for the supported UDT field subset.
// Fields remain in source declaration order while offsets define byte positions.
type VBAUDTLayout struct {
	Name   string
	Fields []VBAUDTFieldLayout
	Size   int
}

// NewVBAUDTLayout validates an explicit UDT layout. Gaps are zero-filled;
// overlaps, duplicate names, and variable-width/host-dependent fields are rejected.
// StringKind is accepted only with a positive Size and Encoding == "ASCII".
func NewVBAUDTLayout(name string, fields []VBAUDTFieldLayout) (VBAUDTLayout, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return VBAUDTLayout{}, fmt.Errorf("VBA UDT: type name cannot be empty")
	}
	if len(fields) == 0 {
		return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s: layout must contain at least one field", name)
	}

	layout := VBAUDTLayout{Name: name, Fields: make([]VBAUDTFieldLayout, len(fields))}
	names := make(map[string]struct{}, len(fields))
	occupied := make([]bool, 0)
	for i, field := range fields {
		field.Name = strings.TrimSpace(field.Name)
		if field.Name == "" {
			return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s: field %d has an empty name", name, i+1)
		}
		key := strings.ToLower(field.Name)
		if _, exists := names[key]; exists {
			return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s: duplicate field name %q", name, field.Name)
		}
		names[key] = struct{}{}
		if field.Offset < 0 {
			return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: negative offset", name, field.Name)
		}
		width := 0
		if field.Kind == runtime.StringKind {
			if field.Size < 1 {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: fixed String requires a positive byte width", name, field.Name)
			}
			if field.Encoding != "ASCII" {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: fixed String requires explicit Encoding \"ASCII\"", name, field.Name)
			}
			width = field.Size
		} else {
			if field.Encoding != "" {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: Encoding is only valid for fixed String fields", name, field.Name)
			}
			var err error
			width, err = vbaFileValueSize(field.Kind)
			if err != nil {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: %w", name, field.Name, err)
			}
			if field.Size != 0 && field.Size != width {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: declared width %d does not match %s width %d", name, field.Name, field.Size, field.Kind, width)
			}
			field.Size = width
		}
		if field.Offset > int(^uint(0)>>1)-width {
			return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: field end overflows int", name, field.Name)
		}
		end := field.Offset + width
		if end > len(occupied) {
			occupied = append(occupied, make([]bool, end-len(occupied))...)
		}
		for pos := field.Offset; pos < end; pos++ {
			if occupied[pos] {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: overlaps another field at byte offset %d", name, field.Name, pos)
			}
			occupied[pos] = true
		}
		layout.Fields[i] = field
		if end > layout.Size {
			layout.Size = end
		}
	}
	return layout, nil
}

// Encode serializes field values into the validated UDT byte layout. Field
// lookup is case-insensitive; omitted fields are rejected rather than silently
// emitting a zero value. Explicit gaps remain zero-filled.
func (layout VBAUDTLayout) Encode(values map[string]runtime.Variant) ([]byte, error) {
	if layout.Size < 1 || len(layout.Fields) == 0 {
		return nil, fmt.Errorf("VBA UDT: invalid or empty layout")
	}
	byName := make(map[string]runtime.Variant, len(values))
	for name, value := range values {
		key := strings.ToLower(strings.TrimSpace(name))
		if key == "" {
			return nil, fmt.Errorf("VBA UDT: value map contains an empty field name")
		}
		if _, exists := byName[key]; exists {
			return nil, fmt.Errorf("VBA UDT: duplicate value for field %q", name)
		}
		byName[key] = value
	}
	data := make([]byte, layout.Size)
	for _, field := range layout.Fields {
		value, ok := byName[strings.ToLower(field.Name)]
		if !ok {
			return nil, fmt.Errorf("VBA UDT %s: missing value for field %q", layout.Name, field.Name)
		}
		if value.Kind() != field.Kind {
			return nil, fmt.Errorf("VBA UDT %s.%s: got %s, want %s", layout.Name, field.Name, value.Kind(), field.Kind)
		}
		var encoded []byte
		var err error
		if field.Kind == runtime.StringKind {
			textValue, textErr := value.Text()
			if textErr != nil {
				return nil, fmt.Errorf("VBA UDT %s.%s: %w", layout.Name, field.Name, textErr)
			}
			encoded, err = encodeVBAUDTFixedString(textValue, field.Size)
		} else {
			encoded, err = encodeVBAFileValue(value)
		}
		if err != nil {
			return nil, fmt.Errorf("VBA UDT %s.%s: %w", layout.Name, field.Name, err)
		}
		if len(encoded) != field.Size {
			return nil, fmt.Errorf("VBA UDT %s.%s: codec emitted %d bytes, layout requires %d", layout.Name, field.Name, len(encoded), field.Size)
		}
		copy(data[field.Offset:field.Offset+field.Size], encoded)
	}
	return data, nil
}

// Decode reads the supported scalar fields from one UDT byte record. Extra
// trailing bytes are ignored so callers can pass a larger Random record.
func (layout VBAUDTLayout) Decode(data []byte) (map[string]runtime.Variant, error) {
	if layout.Size < 1 || len(layout.Fields) == 0 {
		return nil, fmt.Errorf("VBA UDT: invalid or empty layout")
	}
	if len(data) < layout.Size {
		return nil, fmt.Errorf("VBA UDT %s: short record: got %d bytes, need %d", layout.Name, len(data), layout.Size)
	}
	values := make(map[string]runtime.Variant, len(layout.Fields))
	for _, field := range layout.Fields {
		end := field.Offset + field.Size
		var value runtime.Variant
		var consumed int
		var err error
		if field.Kind == runtime.StringKind {
			value = runtime.String(strings.TrimRight(string(data[field.Offset:end]), " "))
			consumed = field.Size
		} else {
			value, consumed, err = decodeVBAFileValue(field.Kind, data[field.Offset:end])
		}
		if err != nil {
			return nil, fmt.Errorf("VBA UDT %s.%s: %w", layout.Name, field.Name, err)
		}
		if consumed != field.Size {
			return nil, fmt.Errorf("VBA UDT %s.%s: decoded %d bytes, want %d", layout.Name, field.Name, consumed, field.Size)
		}
		values[field.Name] = value
	}
	return values, nil
}

// encodeVBAUDTFixedString implements the deliberately narrow ASCII fixed-field
// policy. Values are space-padded to the declared byte width; overlong and
// non-ASCII values are rejected rather than truncated or code-page converted.
func encodeVBAUDTFixedString(value string, width int) ([]byte, error) {
	if width < 1 {
		return nil, fmt.Errorf("fixed String width must be positive")
	}
	if len(value) > width {
		return nil, fmt.Errorf("String requires %d bytes; fixed field width is %d", len(value), width)
	}
	for i := 0; i < len(value); i++ {
		if value[i] > 0x7f {
			return nil, fmt.Errorf("fixed String contains non-ASCII byte at offset %d", i)
		}
	}
	encoded := make([]byte, width)
	for i := range encoded {
		encoded[i] = ' '
	}
	copy(encoded, value)
	return encoded, nil
}
