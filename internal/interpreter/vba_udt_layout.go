package interpreter

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// VBAUDTFieldLayout describes one field in declaration order. Offset is
// explicit because VBA UDT alignment is target/ABI-sensitive. String fields
// require an explicit fixed width and encoding; no host code page is inferred.
type VBAUDTFieldLayout struct {
	Name                    string
	Kind                    runtime.Kind
	Offset                  int
	Size                    int
	Encoding                string // "ASCII" for invariant text or "ANSI" for the EvaluationContext host codec
	Nested                  *VBAUDTLayout
	ArrayElementNested      *VBAUDTLayout
	ArrayBounds             []runtime.ArrayBound
	ElementKind             runtime.Kind
	ElementSize             int // required for StringKind array elements; zero for other fields
	EnumTypeName            string
	EnumTypeIdentity        string
	ElementEnumTypeName     string
	ElementEnumTypeIdentity string
}

// VBAUDTLayout is a validated byte layout for the supported UDT field subset.
// Fields remain in source declaration order while offsets define byte positions.
type VBAUDTLayout struct {
	Name         string
	TypeIdentity string // optional declaration identity; byte streams do not encode it
	Fields       []VBAUDTFieldLayout
	Size         int
}

// maxVBAUDTFixedStringLength is the MS-VBAL upper bound for String * n.
const maxVBAUDTFixedStringLength = 65526

// NewVBAUDTLayout validates an explicit UDT layout. Gaps are zero-filled;
// overlaps, duplicate names, and variable-width fields are rejected.
// StringKind is accepted only with a positive Size and Encoding "ASCII" or "ANSI".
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
		if field.Nested != nil {
			if field.Kind != runtime.UserDefinedKind || field.Nested.Size < 1 || field.Nested.Name == "" {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: nested layout requires UserDefinedKind and a valid child layout", name, field.Name)
			}
			// Snapshot nested metadata so later mutations to the caller's child
			// layout cannot silently change this already-validated parent.
			nested, cloneErr := cloneVBAUDTLayout(field.Nested, make(map[*VBAUDTLayout]bool))
			if cloneErr != nil {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: %w", name, field.Name, cloneErr)
			}
			field.Nested = &nested
			if field.Size != 0 && field.Size != field.Nested.Size {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: nested layout size %d does not match declared size %d", name, field.Name, field.Nested.Size, field.Size)
			}
			if field.Encoding != "" || len(field.ArrayBounds) != 0 || field.ElementKind != runtime.EmptyKind || field.ArrayElementNested != nil || field.ElementSize != 0 {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: nested field has incompatible metadata", name, field.Name)
			}
			width = field.Nested.Size
			field.Size = width
		} else if field.Kind == runtime.ArrayKind {
			if (field.ElementEnumTypeName == "") != (field.ElementEnumTypeIdentity == "") || (field.ElementEnumTypeName != "" && field.ElementKind != runtime.LongKind) {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: Enum array metadata requires Long elements and both name and identity", name, field.Name)
			}
			if field.EnumTypeName != "" || field.EnumTypeIdentity != "" {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: scalar Enum metadata cannot be used on an array", name, field.Name)
			}
			if len(field.ArrayBounds) == 0 || field.ElementKind == runtime.EmptyKind || field.ElementKind == runtime.ArrayKind {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: fixed array requires bounds and a supported scalar or nested UDT ElementKind", name, field.Name)
			}
			elementWidth := 0
			if field.ElementKind == runtime.StringKind {
				if field.ArrayElementNested != nil || field.ElementSize < 1 || field.ElementSize > maxVBAUDTFixedStringLength || field.Encoding != "ASCII" && field.Encoding != "ANSI" {
					return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: fixed String array elements require ElementSize 1..%d and Encoding \"ASCII\" or \"ANSI\"", name, field.Name, maxVBAUDTFixedStringLength)
				}
				elementWidth = field.ElementSize
			} else if field.ElementKind == runtime.UserDefinedKind {
				if field.ElementSize != 0 || field.Encoding != "" {
					return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: nested UDT array cannot specify ElementSize or Encoding", name, field.Name)
				}
				if field.ArrayElementNested == nil || field.ArrayElementNested.Size < 1 || field.ArrayElementNested.Name == "" {
					return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: nested UDT array requires a valid element layout", name, field.Name)
				}
				nested, cloneErr := cloneVBAUDTLayout(field.ArrayElementNested, make(map[*VBAUDTLayout]bool))
				if cloneErr != nil {
					return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: %w", name, field.Name, cloneErr)
				}
				field.ArrayElementNested = &nested
				elementWidth = nested.Size
			} else {
				if field.ArrayElementNested != nil || field.ElementSize != 0 || field.Encoding != "" {
					return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: scalar array cannot specify nested layout, ElementSize, or Encoding", name, field.Name)
				}
				var err error
				elementWidth, err = vbaFileValueSize(field.ElementKind)
				if err != nil {
					return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: unsupported array element kind: %w", name, field.Name, err)
				}
			}
			// Fixed VBA arrays have at least one and at most 60 dimensions,
			// and every declared bound is a signed 32-bit VBA Long. Apply the
			// same declaration constraints used by the stream UDT codec before
			// computing the aggregate byte width.
			validatedBounds, boundsErr := validateVBAUDTStreamArrayBounds(field.ArrayBounds)
			if boundsErr != nil {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: %w", name, field.Name, boundsErr)
			}
			field.ArrayBounds = validatedBounds
			count := 1
			for _, bound := range field.ArrayBounds {
				if bound.Upper < bound.Lower {
					return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: invalid array bounds %d To %d", name, field.Name, bound.Lower, bound.Upper)
				}
				// Compare the inclusive span before adding one. For the full
				// MinInt64..MaxInt64 range, span+1 would wrap uint64 to zero.
				maxLength := uint64(1<<24) / uint64(count)
				span := uint64(bound.Upper) - uint64(bound.Lower)
				if span >= maxLength {
					return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: array element count exceeds the supported limit", name, field.Name)
				}
				length := span + 1
				count *= int(length)
			}
			if count > (1<<24)/elementWidth {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: array byte width overflows int", name, field.Name)
			}
			width = count * elementWidth
			if field.Size != 0 && field.Size != width {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: fixed array width %d does not match declared size %d", name, field.Name, width, field.Size)
			}
			field.Size = width
			field.ArrayBounds = append([]runtime.ArrayBound(nil), field.ArrayBounds...)
		} else if field.Kind == runtime.StringKind {
			if field.Nested != nil || field.ArrayElementNested != nil || len(field.ArrayBounds) != 0 || field.ElementKind != runtime.EmptyKind || field.ElementSize != 0 {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: fixed String has incompatible composite metadata", name, field.Name)
			}
			if field.Size < 1 {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: fixed String requires a positive byte width", name, field.Name)
			}
			if field.Size > maxVBAUDTFixedStringLength {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: fixed String width %d exceeds the VBA limit of %d", name, field.Name, field.Size, maxVBAUDTFixedStringLength)
			}
			if field.Encoding != "ASCII" && field.Encoding != "ANSI" {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: fixed String requires explicit Encoding \"ASCII\" or \"ANSI\"", name, field.Name)
			}
			width = field.Size
		} else {
			if (field.EnumTypeName == "") != (field.EnumTypeIdentity == "") || (field.EnumTypeName != "" && field.Kind != runtime.LongKind) {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: Enum metadata requires Long storage and both name and identity", name, field.Name)
			}
			if field.ElementEnumTypeName != "" || field.ElementEnumTypeIdentity != "" {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: array Enum metadata cannot be used on a scalar", name, field.Name)
			}
			if field.Nested != nil || field.ArrayElementNested != nil || len(field.ArrayBounds) != 0 || field.ElementKind != runtime.EmptyKind || field.ElementSize != 0 {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: scalar field has incompatible composite metadata", name, field.Name)
			}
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
		// Keep externally supplied layouts bounded before allocating the byte map.
		// This is also the maximum supported Random record size in this codec.
		if end > 1<<24 {
			return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: record size %d exceeds the %d-byte limit", name, field.Name, end, 1<<24)
		}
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

// cloneVBAUDTLayout makes a recursive snapshot and rejects by-value cycles.
func cloneVBAUDTLayout(layout *VBAUDTLayout, active map[*VBAUDTLayout]bool) (VBAUDTLayout, error) {
	if layout == nil {
		return VBAUDTLayout{}, fmt.Errorf("nested layout is nil")
	}
	if active[layout] {
		return VBAUDTLayout{}, fmt.Errorf("recursive nested layout %q is not supported", layout.Name)
	}
	active[layout] = true
	defer delete(active, layout)

	cloned := VBAUDTLayout{Name: layout.Name, TypeIdentity: layout.TypeIdentity, Size: layout.Size, Fields: make([]VBAUDTFieldLayout, len(layout.Fields))}
	for i, field := range layout.Fields {
		field.ArrayBounds = append([]runtime.ArrayBound(nil), field.ArrayBounds...)
		if field.Nested != nil {
			nested, err := cloneVBAUDTLayout(field.Nested, active)
			if err != nil {
				return VBAUDTLayout{}, err
			}
			field.Nested = &nested
		}
		if field.ArrayElementNested != nil {
			nested, err := cloneVBAUDTLayout(field.ArrayElementNested, active)
			if err != nil {
				return VBAUDTLayout{}, err
			}
			field.ArrayElementNested = &nested
		}
		cloned.Fields[i] = field
	}
	return cloned, nil
}

// validateVBAUDTLayoutSnapshot revalidates public layout metadata at each codec
// boundary. VBAUDTLayout is intentionally a value type with exported fields;
// callers can mutate it after construction, so constructor validation alone
// cannot protect later byte slicing and copying. Aggregate tail padding is
// preserved when it is larger than the final occupied field.
func validateVBAUDTLayoutSnapshot(layout VBAUDTLayout, active map[*VBAUDTLayout]bool) (VBAUDTLayout, error) {
	if layout.Size < 1 || layout.Size > 1<<24 {
		return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s: invalid record size %d", layout.Name, layout.Size)
	}
	for i := range layout.Fields {
		field := &layout.Fields[i]
		if field.Nested != nil {
			if active[field.Nested] {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: recursive nested layout", layout.Name, field.Name)
			}
			active[field.Nested] = true
			child, err := validateVBAUDTLayoutSnapshot(*field.Nested, active)
			delete(active, field.Nested)
			if err != nil {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: %w", layout.Name, field.Name, err)
			}
			field.Nested = &child
		}
		if field.ArrayElementNested != nil {
			if active[field.ArrayElementNested] {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s: recursive nested array element layout", layout.Name, field.Name)
			}
			active[field.ArrayElementNested] = true
			child, err := validateVBAUDTLayoutSnapshot(*field.ArrayElementNested, active)
			delete(active, field.ArrayElementNested)
			if err != nil {
				return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s.%s array element: %w", layout.Name, field.Name, err)
			}
			field.ArrayElementNested = &child
		}
	}
	validated, err := NewVBAUDTLayout(layout.Name, layout.Fields)
	if err != nil {
		return VBAUDTLayout{}, err
	}
	if layout.Size < validated.Size {
		return VBAUDTLayout{}, fmt.Errorf("VBA UDT %s: declared record size %d is smaller than occupied field extent %d", layout.Name, layout.Size, validated.Size)
	}
	validated.Size = layout.Size
	validated.TypeIdentity = layout.TypeIdentity
	return validated, nil
}

// Encode serializes field values into the validated UDT byte layout. Field
// lookup is case-insensitive; omitted fields are rejected rather than silently
// emitting a zero value. Explicit gaps remain zero-filled.
func (layout VBAUDTLayout) Encode(values map[string]runtime.Variant) ([]byte, error) {
	return layout.EncodeWithCodec(values, VBAASCIIFileTextCodec{})
}

// EncodeWithCodec serializes a UDT using the host-selected single-byte ANSI
// codec for fixed String fields and String array elements.
func (layout VBAUDTLayout) EncodeWithCodec(values map[string]runtime.Variant, codec VBAFileTextCodec) ([]byte, error) {
	var err error
	layout, err = validateVBAUDTLayoutSnapshot(layout, make(map[*VBAUDTLayout]bool))
	if err != nil {
		return nil, err
	}
	if len(layout.Fields) == 0 {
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
	known := make(map[string]struct{}, len(layout.Fields))
	for _, field := range layout.Fields {
		known[strings.ToLower(field.Name)] = struct{}{}
	}
	for name := range byName {
		if _, exists := known[name]; !exists {
			return nil, fmt.Errorf("VBA UDT %s: unknown field %q", layout.Name, name)
		}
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
		if field.EnumTypeIdentity != "" {
			if err := validateVBAUDTEnumValue(value, field.EnumTypeName, field.EnumTypeIdentity); err != nil {
				return nil, fmt.Errorf("VBA UDT %s.%s: %w", layout.Name, field.Name, err)
			}
		}
		var encoded []byte
		var err error
		fieldCodec := codec
		if field.Kind == runtime.StringKind || (field.Kind == runtime.ArrayKind && field.ElementKind == runtime.StringKind) {
			fieldCodec = VBAASCIIFileTextCodec{}
			if field.Encoding == "ANSI" {
				if codec == nil {
					return nil, fmt.Errorf("VBA UDT %s.%s: host ANSI codec is nil", layout.Name, field.Name)
				}
				fieldCodec = codec
			}
		}
		if field.Nested != nil {
			if err := validateVBAUDTValueIdentity(value, *field.Nested); err != nil {
				return nil, fmt.Errorf("VBA UDT %s.%s: %w", layout.Name, field.Name, err)
			}
			childValues := make(map[string]runtime.Variant, len(field.Nested.Fields))
			for _, childField := range field.Nested.Fields {
				childValue, fieldErr := value.Field(childField.Name)
				if fieldErr != nil {
					return nil, fmt.Errorf("VBA UDT %s.%s.%s: %w", layout.Name, field.Name, childField.Name, fieldErr)
				}
				childValues[childField.Name] = childValue
			}
			encoded, err = field.Nested.EncodeWithCodec(childValues, codec)
		} else if field.Kind == runtime.ArrayKind {
			encoded, err = encodeVBAUDTFixedArrayWithCodec(value, field, fieldCodec)
		} else if field.Kind == runtime.StringKind {
			textValue, textErr := value.Text()
			if textErr != nil {
				return nil, fmt.Errorf("VBA UDT %s.%s: %w", layout.Name, field.Name, textErr)
			}
			encoded, err = encodeVBAUDTFixedStringWithCodec(textValue, field.Size, fieldCodec)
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
	return layout.DecodeWithCodec(data, VBAASCIIFileTextCodec{})
}

// DecodeWithCodec deserializes a UDT using the host-selected single-byte ANSI
// codec for fixed String fields and String array elements.
func (layout VBAUDTLayout) DecodeWithCodec(data []byte, codec VBAFileTextCodec) (map[string]runtime.Variant, error) {
	var err error
	layout, err = validateVBAUDTLayoutSnapshot(layout, make(map[*VBAUDTLayout]bool))
	if err != nil {
		return nil, err
	}
	if len(layout.Fields) == 0 {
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
		fieldCodec := codec
		if field.Kind == runtime.StringKind || (field.Kind == runtime.ArrayKind && field.ElementKind == runtime.StringKind) {
			fieldCodec = VBAASCIIFileTextCodec{}
			if field.Encoding == "ANSI" {
				if codec == nil {
					return nil, fmt.Errorf("VBA UDT %s.%s: host ANSI codec is nil", layout.Name, field.Name)
				}
				fieldCodec = codec
			}
		}
		if field.Nested != nil {
			var child map[string]runtime.Variant
			child, err = field.Nested.DecodeWithCodec(data[field.Offset:end], codec)
			if err == nil {
				value = newVBAUDTLayoutValue(*field.Nested, child)
				consumed = field.Size
			}
		} else if field.Kind == runtime.ArrayKind {
			value, err = decodeVBAUDTFixedArrayWithCodec(data[field.Offset:end], field, fieldCodec)
			consumed = field.Size
		} else if field.Kind == runtime.StringKind {
			// A fixed-length VBA String retains its full declared width.
			// Padding bytes are part of the value (Len(field) reports the fixed length).
			value, err = decodeVBAUDTFixedStringWithCodec(data[field.Offset:end], fieldCodec)
			consumed = field.Size
		} else {
			value, consumed, err = decodeVBAFileValue(field.Kind, data[field.Offset:end])
			if err == nil && field.EnumTypeIdentity != "" {
				value, err = value.WithEnumType(field.EnumTypeName, field.EnumTypeIdentity)
			}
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

// decodeVBAUDTFixedString decodes the explicitly supported ASCII subset.
// Other bytes require an implementation-specific ANSI code-page mapping.
func decodeVBAUDTFixedString(data []byte) (runtime.Variant, error) {
	return decodeVBAUDTFixedStringWithCodec(data, VBAASCIIFileTextCodec{})
}

func decodeVBAUDTFixedStringWithCodec(data []byte, codec VBAFileTextCodec) (runtime.Variant, error) {
	if codec == nil {
		return runtime.Variant{}, fmt.Errorf("fixed String: text codec is nil")
	}
	value, err := codec.Decode(data)
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("fixed String ANSI decoding: %w", err)
	}
	if !utf8.ValidString(value) {
		return runtime.Variant{}, fmt.Errorf("fixed String ANSI codec returned invalid UTF-8")
	}
	// Fixed-width fields currently require one decoded UTF-16 code unit per
	// stored byte. Whether a reference runtime permits DBCS fixed Strings needs
	// separate byte-level conformance evidence.
	if len(utf16.Encode([]rune(value))) != len(data) {
		return runtime.Variant{}, fmt.Errorf("fixed String ANSI codec decoded %d UTF-16 code units from %d bytes", len(utf16.Encode([]rune(value))), len(data))
	}
	return runtime.String(value), nil
}

// encodeVBAUDTFixedString implements fixed-length VBA String assignment for
// the supported ASCII file-encoding subset. Values are truncated to the
// declared byte width or space-padded when shorter.
func encodeVBAUDTFixedString(value string, width int) ([]byte, error) {
	return encodeVBAUDTFixedStringWithCodec(value, width, VBAASCIIFileTextCodec{})
}

func encodeVBAUDTFixedStringWithCodec(value string, width int, codec VBAFileTextCodec) ([]byte, error) {
	if width < 1 {
		return nil, fmt.Errorf("fixed String width must be positive")
	}
	if codec == nil {
		return nil, fmt.Errorf("fixed String: text codec is nil")
	}
	// Fixed String width is measured in VBA characters (UTF-16 code units),
	// not UTF-8 bytes. The current on-disk implementation additionally requires
	// one ANSI byte per code unit; multibyte fixed-String framing is not yet
	// established against a reference VBA runtime. Truncate only at complete
	// Unicode scalar boundaries.
	var bounded strings.Builder
	units := 0
	for _, r := range value {
		n := len(utf16.Encode([]rune{r}))
		if units+n > width {
			break
		}
		bounded.WriteRune(r)
		units += n
	}
	encodedValue, err := codec.Encode(bounded.String())
	if err != nil {
		return nil, fmt.Errorf("fixed String encoding: %w", err)
	}
	if len(encodedValue) != units {
		return nil, fmt.Errorf("fixed String ANSI codec emitted %d bytes for %d UTF-16 code units", len(encodedValue), units)
	}
	if len(encodedValue) > width {
		return nil, fmt.Errorf("fixed String ANSI payload exceeds declared width %d", width)
	}
	encoded := make([]byte, width)
	for i := range encoded {
		encoded[i] = ' '
	}
	copy(encoded, encodedValue)
	return encoded, nil
}

// encodeVBAUDTStreamFixedString applies the declaration-size bound before
// delegating to the common fixed-length assignment encoder.
func encodeVBAUDTStreamFixedString(value string, width int) ([]byte, error) {
	if width < 1 || width > maxVBAUDTFixedStringLength {
		return nil, fmt.Errorf("fixed String width must be in the range 1..%d", maxVBAUDTFixedStringLength)
	}
	return encodeVBAUDTFixedString(value, width)
}

// encodeVBAUDTFixedArray serializes an allocated fixed-bound array in the
// runtime's row-major order. Dynamic/unallocated arrays are not file records.
func encodeVBAUDTFixedArray(value runtime.Variant, field VBAUDTFieldLayout) ([]byte, error) {
	return encodeVBAUDTFixedArrayWithCodec(value, field, VBAASCIIFileTextCodec{})
}

func encodeVBAUDTFixedArrayWithCodec(value runtime.Variant, field VBAUDTFieldLayout, codec VBAFileTextCodec) ([]byte, error) {
	if !value.IsArrayAllocated() {
		return nil, fmt.Errorf("dynamic or unallocated arrays have no supported fixed-record representation")
	}
	bounds, err := value.ArrayBounds()
	if err != nil {
		return nil, err
	}
	if len(bounds) != len(field.ArrayBounds) {
		return nil, fmt.Errorf("array dimension count %d does not match layout dimension count %d", len(bounds), len(field.ArrayBounds))
	}
	for i := range bounds {
		if bounds[i] != field.ArrayBounds[i] {
			return nil, fmt.Errorf("array bound at dimension %d is %d To %d, want %d To %d", i+1, bounds[i].Lower, bounds[i].Upper, field.ArrayBounds[i].Lower, field.ArrayBounds[i].Upper)
		}
	}
	width := 0
	if field.ArrayElementNested != nil {
		width = field.ArrayElementNested.Size
	} else if field.ElementKind == runtime.StringKind {
		width = field.ElementSize
	} else {
		var err error
		width, err = vbaFileValueSize(field.ElementKind)
		if err != nil {
			return nil, err
		}
	}
	count := field.Size / width
	encoded := make([]byte, 0, field.Size)
	for flat := 0; flat < count; flat++ {
		indices := fixedArrayIndices(flat, bounds)
		element, elementErr := value.ArrayAt(indices)
		if elementErr != nil {
			return nil, elementErr
		}
		if element.Kind() != field.ElementKind {
			return nil, fmt.Errorf("array element %d has kind %s, want %s", flat, element.Kind(), field.ElementKind)
		}
		if field.ElementEnumTypeIdentity != "" {
			if err := validateVBAUDTEnumValue(element, field.ElementEnumTypeName, field.ElementEnumTypeIdentity); err != nil {
				return nil, fmt.Errorf("array element %d: %w", flat, err)
			}
		}
		var part []byte
		if field.ArrayElementNested != nil {
			if err := validateVBAUDTValueIdentity(element, *field.ArrayElementNested); err != nil {
				return nil, fmt.Errorf("array element %d: %w", flat, err)
			}
			childValues := make(map[string]runtime.Variant, len(field.ArrayElementNested.Fields))
			for _, childField := range field.ArrayElementNested.Fields {
				childValue, fieldErr := element.Field(childField.Name)
				if fieldErr != nil {
					return nil, fieldErr
				}
				childValues[childField.Name] = childValue
			}
			part, err = field.ArrayElementNested.EncodeWithCodec(childValues, codec)
		} else if field.ElementKind == runtime.StringKind {
			var textValue string
			textValue, err = element.Text()
			if err == nil {
				part, err = encodeVBAUDTFixedStringWithCodec(textValue, field.ElementSize, codec)
			}
		} else {
			part, err = encodeVBAFileValue(element)
		}
		if err != nil {
			return nil, err
		}
		encoded = append(encoded, part...)
	}
	return encoded, nil
}

func decodeVBAUDTFixedArray(data []byte, field VBAUDTFieldLayout) (runtime.Variant, error) {
	return decodeVBAUDTFixedArrayWithCodec(data, field, VBAASCIIFileTextCodec{})
}

func decodeVBAUDTFixedArrayWithCodec(data []byte, field VBAUDTFieldLayout, codec VBAFileTextCodec) (runtime.Variant, error) {
	width := 0
	if field.ArrayElementNested != nil {
		width = field.ArrayElementNested.Size
	} else if field.ElementKind == runtime.StringKind {
		width = field.ElementSize
	} else {
		var err error
		width, err = vbaFileValueSize(field.ElementKind)
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	if width < 1 || len(data) != field.Size || field.Size%width != 0 {
		return runtime.Variant{}, fmt.Errorf("array record width %d is incompatible with element width %d", len(data), width)
	}
	values := make([]runtime.Variant, 0, field.Size/width)
	for offset := 0; offset < len(data); offset += width {
		var value runtime.Variant
		if field.ArrayElementNested != nil {
			child, decodeErr := field.ArrayElementNested.DecodeWithCodec(data[offset : offset+width], codec)
			if decodeErr != nil {
				return runtime.Variant{}, decodeErr
			}
			value = newVBAUDTLayoutValue(*field.ArrayElementNested, child)
		} else if field.ElementKind == runtime.StringKind {
			var decodeErr error
			value, decodeErr = decodeVBAUDTFixedStringWithCodec(data[offset : offset+width], codec)
			if decodeErr != nil {
				return runtime.Variant{}, fmt.Errorf("array element %d: %w", offset/width, decodeErr)
			}
		} else {
			var consumed int
			var decodeErr error
			value, consumed, decodeErr = decodeVBAFileValue(field.ElementKind, data[offset:offset+width])
			if decodeErr != nil {
				return runtime.Variant{}, decodeErr
			}
			if consumed != width {
				return runtime.Variant{}, fmt.Errorf("array element codec consumed %d bytes, want %d", consumed, width)
			}
			if decodeErr == nil && field.ElementEnumTypeIdentity != "" {
				value, decodeErr = value.WithEnumType(field.ElementEnumTypeName, field.ElementEnumTypeIdentity)
			}
			if decodeErr != nil {
				return runtime.Variant{}, decodeErr
			}
		}
		values = append(values, value)
	}
	// A fixed array retains its declared element type after decoding.
	// Using Empty as the array default would preserve per-element metadata
	// initially but allow later assignments to replace Enum/UDT elements with
	// unrelated values. Every fixed bound has at least one element.
	if len(values) == 0 {
		return runtime.Variant{}, fmt.Errorf("fixed array layout contains no elements")
	}
	array, err := runtime.ArrayWithBounds(field.ArrayBounds, values[0])
	if err != nil {
		return runtime.Variant{}, err
	}
	for flat, value := range values {
		if err := array.SetArrayAt(fixedArrayIndices(flat, field.ArrayBounds), value); err != nil {
			return runtime.Variant{}, err
		}
	}
	return array, nil
}

func fixedArrayIndices(flat int, bounds []runtime.ArrayBound) []int64 {
	indices := make([]int64, len(bounds))
	remaining := flat
	for i := len(bounds) - 1; i >= 0; i-- {
		length := int(bounds[i].Upper - bounds[i].Lower + 1)
		indices[i] = bounds[i].Lower + int64(remaining%length)
		remaining /= length
	}
	return indices
}


// newVBAUDTLayoutValue restores declaration identity when the layout carries
// one. The binary record itself contains field bytes, not VBA type metadata.
func newVBAUDTLayoutValue(layout VBAUDTLayout, fields map[string]runtime.Variant) runtime.Variant {
	if layout.TypeIdentity != "" {
		return runtime.UserDefinedValueWithIdentity(layout.Name, layout.TypeIdentity, fields)
	}
	return runtime.UserDefinedValue(layout.Name, fields)
}

func validateVBAUDTValueIdentity(value runtime.Variant, layout VBAUDTLayout) error {
	name, err := value.UserDefinedTypeName()
	if err != nil || !strings.EqualFold(name, layout.Name) {
		return fmt.Errorf("nested value type %q does not match %q", name, layout.Name)
	}
	identity, err := value.UserDefinedTypeIdentity()
	if err != nil {
		return err
	}
	if layout.TypeIdentity != "" && identity != layout.TypeIdentity {
		return fmt.Errorf("nested value declaration identity %q does not match %q", identity, layout.TypeIdentity)
	}
	return nil
}

func validateVBAUDTEnumValue(value runtime.Variant, name, identity string) error {
	gotName, gotIdentity, tagged := value.EnumType()
	if !tagged || gotIdentity != identity || !strings.EqualFold(gotName, name) {
		return fmt.Errorf("Enum value identity mismatch: got %q (%q), want %q (%q)", gotName, gotIdentity, name, identity)
	}
	return nil
}


// VBAUDTStreamField describes a UDT member in declaration order for the
// sequential Random-record codec. Unlike VBAUDTFieldLayout, it has no Offset:
// members are emitted back-to-back and therefore never acquire host-struct
// alignment or implicit padding.
type VBAUDTStreamField struct {
	Name            string
	Kind            runtime.Kind
	Variant         bool
	DynamicArray    bool
	FixedArray      bool
	ArrayBounds     []runtime.ArrayBound
	ElementKind     runtime.Kind
	ElementSize     int
	FixedStringSize int // byte width for a fixed-length String member; zero means variable-length String
	Encoding        string // "ASCII" for invariant text or "ANSI" for the host codec
	ElementNested   *VBAUDTStreamLayout
	Nested          *VBAUDTStreamLayout
	EnumName        string
	EnumID          string
	ElementEnumName string
	ElementEnumID   string
}

// VBAUDTStreamLayout is a declaration-ordered UDT codec. It is intentionally
// separate from VBAUDTLayout: the latter models explicit fixed offsets and
// remains the API for fixed-size records.
type VBAUDTStreamLayout struct {
	Name         string
	TypeIdentity string
	Fields       []VBAUDTStreamField
}

// NewVBAUDTStreamLayout validates and snapshots a sequential UDT declaration.
// The stream layout supports declaration-order scalar, string, Variant,
// nested UDT, and explicitly described array members.
func NewVBAUDTStreamLayout(name string, fields []VBAUDTStreamField) (VBAUDTStreamLayout, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(fields) == 0 {
		return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream: type name and at least one field are required")
	}
	out := VBAUDTStreamLayout{Name: name, Fields: make([]VBAUDTStreamField, len(fields))}
	seen := make(map[string]bool, len(fields))
	for i, field := range fields {
		field.Name = strings.TrimSpace(field.Name)
		key := strings.ToLower(field.Name)
		if key == "" || seen[key] {
			return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s: empty or duplicate field name %q", name, field.Name)
		}
		seen[key] = true
		if field.ElementEnumName != "" || field.ElementEnumID != "" {
			if field.Kind != runtime.ArrayKind || (!field.FixedArray && !field.DynamicArray) || field.ElementKind != runtime.LongKind || (field.ElementEnumName == "") != (field.ElementEnumID == "") {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: Enum element metadata requires a fixed Long array and name plus identity", name, field.Name)
			}
		}
		if field.Variant {
			if field.Kind != runtime.EmptyKind || field.DynamicArray || field.FixedArray || len(field.ArrayBounds) != 0 || field.ElementKind != runtime.EmptyKind || field.ElementSize != 0 || field.FixedStringSize != 0 || field.Encoding != "" || field.ElementNested != nil || field.Nested != nil || field.EnumName != "" || field.EnumID != "" {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: Variant member has incompatible metadata", name, field.Name)
			}
		} else if field.DynamicArray {
			if field.Kind != runtime.ArrayKind || field.FixedArray || len(field.ArrayBounds) != 0 || field.FixedStringSize != 0 || field.Nested != nil || field.ElementKind == runtime.ArrayKind || field.EnumName != "" || field.EnumID != "" { return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: dynamic array requires ArrayKind and a supported element kind", name, field.Name) }
			if field.ElementKind == runtime.StringKind {
				if field.ElementSize < 0 || field.ElementSize > maxVBAUDTFixedStringLength || (field.Encoding != "" && field.Encoding != "ASCII" && field.Encoding != "ANSI") || (field.ElementSize > 0 && field.Encoding == "") {
					return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: String array elements require a valid optional Encoding, and fixed-width elements require a width in 1..%d", name, field.Name, maxVBAUDTFixedStringLength)
				}
			} else if field.ElementSize != 0 || field.Encoding != "" {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: element width/encoding metadata requires StringKind", name, field.Name)
			}
			if field.ElementKind == runtime.UserDefinedKind {
				if field.ElementSize != 0 || field.Encoding != "" {
					return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: UDT array elements cannot specify element width or encoding", name, field.Name)
				}
				if field.ElementNested == nil { return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: UDT array elements require ElementNested", name, field.Name) }
				child, err := cloneVBAUDTStreamLayout(field.ElementNested, make(map[*VBAUDTStreamLayout]bool))
				if err != nil { return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: %w", name, field.Name, err) }
				field.ElementNested = &child
			} else {
				if field.ElementNested != nil { return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: ElementNested requires UserDefinedKind", name, field.Name) }
				if field.ElementKind != runtime.EmptyKind && field.ElementKind != runtime.StringKind { if _, err := vbaFileValueSize(field.ElementKind); err != nil { return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: %w", name, field.Name, err) } }
			}
		} else if field.FixedArray {
			if field.Kind != runtime.ArrayKind || field.DynamicArray || len(field.ArrayBounds) == 0 || field.ElementKind == runtime.ArrayKind || field.Nested != nil || field.FixedStringSize != 0 || field.EnumName != "" || field.EnumID != "" {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: fixed array requires ArrayKind, bounds, and a supported element kind", name, field.Name)
			}
			checkedBounds, boundsErr := validateVBAUDTStreamArrayBounds(field.ArrayBounds)
			if boundsErr != nil {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: %w", name, field.Name, boundsErr)
			}
			field.ArrayBounds = checkedBounds
			if field.ElementKind == runtime.UserDefinedKind {
				if field.ElementSize != 0 || field.Encoding != "" || field.ElementNested == nil {
					return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: UDT array elements require ElementNested and no ElementSize", name, field.Name)
				}
				child, err := cloneVBAUDTStreamLayout(field.ElementNested, make(map[*VBAUDTStreamLayout]bool))
				if err != nil { return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: %w", name, field.Name, err) }
				field.ElementNested = &child
				field.ArrayBounds, err = validateVBAUDTStreamArrayBounds(field.ArrayBounds)
				if err != nil { return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: %w", name, field.Name, err) }
			} else if field.ElementKind == runtime.EmptyKind {
				if field.ElementNested != nil || field.ElementSize != 0 || field.Encoding != "" {
					return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: Variant array elements cannot specify nested layout or element width", name, field.Name)
				}
			} else {
				if field.ElementNested != nil { return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: ElementNested requires UserDefinedKind", name, field.Name) }
				if (field.ElementEnumName == "") != (field.ElementEnumID == "") || (field.ElementEnumName != "" && field.ElementKind != runtime.LongKind) {
					return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: Enum element metadata requires Long storage and name plus identity", name, field.Name)
				}
				if field.ElementKind == runtime.StringKind {
					if field.Encoding != "ASCII" && field.Encoding != "ANSI" { return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: fixed String array requires Encoding ASCII or ANSI", name, field.Name) }
				} else if field.Encoding != "" {
					return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: Encoding requires StringKind elements", name, field.Name)
				}
				fixed := VBAUDTFieldLayout{Name: field.Name, Kind: runtime.ArrayKind, ArrayBounds: field.ArrayBounds, ElementKind: field.ElementKind, ElementSize: field.ElementSize, Encoding: field.Encoding, ElementEnumTypeName: field.ElementEnumName, ElementEnumTypeIdentity: field.ElementEnumID}
				checked, err := NewVBAUDTLayout(name, []VBAUDTFieldLayout{fixed})
				if err != nil { return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: %w", name, field.Name, err) }
				field.ArrayBounds = append([]runtime.ArrayBound(nil), checked.Fields[0].ArrayBounds...)
				field.ElementSize = checked.Fields[0].ElementSize
			}
		} else if field.Nested != nil {
			if field.Kind != runtime.UserDefinedKind || field.ElementNested != nil || field.FixedArray || field.DynamicArray || len(field.ArrayBounds) != 0 || field.ElementKind != runtime.EmptyKind || field.ElementSize != 0 || field.FixedStringSize != 0 || field.Encoding != "" || field.EnumName != "" || field.EnumID != "" {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: nested member requires UserDefinedKind", name, field.Name)
			}
			child, err := cloneVBAUDTStreamLayout(field.Nested, make(map[*VBAUDTStreamLayout]bool))
			if err != nil { return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: %w", name, field.Name, err) }
			field.Nested = &child
		} else if field.Kind == runtime.StringKind {
			if field.DynamicArray || field.FixedArray || len(field.ArrayBounds) != 0 || field.ElementKind != runtime.EmptyKind || field.ElementSize != 0 || field.ElementNested != nil {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: String has incompatible array metadata", name, field.Name)
			}
			if field.EnumName != "" || field.EnumID != "" {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: String cannot carry Enum metadata", name, field.Name)
			}
			if field.FixedStringSize < 0 || field.FixedStringSize > maxVBAUDTFixedStringLength {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: fixed String width must be in the range 0..%d", name, field.Name, maxVBAUDTFixedStringLength)
			}
			if field.FixedStringSize == 0 && field.Encoding != "" {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: Encoding requires a fixed-length String", name, field.Name)
			}
			if field.FixedStringSize > 0 && field.Encoding != "ASCII" && field.Encoding != "ANSI" {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: fixed-length String requires Encoding \"ASCII\"", name, field.Name)
			}
		} else {
			if field.FixedStringSize != 0 || field.Encoding != "" {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: fixed String metadata requires StringKind", name, field.Name)
			}
			if field.ElementKind != runtime.EmptyKind || field.ElementSize != 0 || len(field.ArrayBounds) != 0 {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: array element metadata requires an array member", name, field.Name)
			}
			if field.ElementNested != nil { return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: ElementNested requires a fixed UDT array", name, field.Name) }
			if (field.EnumName == "") != (field.EnumID == "") || (field.EnumName != "" && field.Kind != runtime.LongKind) {
				return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: Enum metadata requires Long storage and name plus identity", name, field.Name)
			}
			if _, err := vbaFileValueSize(field.Kind); err != nil { return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s.%s: %w", name, field.Name, err) }
		}
		if len(field.ArrayBounds) != 0 { field.ArrayBounds = append([]runtime.ArrayBound(nil), field.ArrayBounds...) }
		out.Fields[i] = field
	}
	return out, nil
}

func cloneVBAUDTStreamLayout(layout *VBAUDTStreamLayout, visiting map[*VBAUDTStreamLayout]bool) (VBAUDTStreamLayout, error) {
	if layout == nil || strings.TrimSpace(layout.Name) == "" || len(layout.Fields) == 0 { return VBAUDTStreamLayout{}, fmt.Errorf("invalid nested stream layout") }
	name := strings.TrimSpace(layout.Name)
	if visiting[layout] { return VBAUDTStreamLayout{}, fmt.Errorf("recursive UDT stream layout") }
	visiting[layout] = true
	defer delete(visiting, layout)
	fields := make([]VBAUDTStreamField, len(layout.Fields))
	seen := make(map[string]bool, len(layout.Fields))
	for i, field := range layout.Fields {
		field.Name = strings.TrimSpace(field.Name)
		key := strings.ToLower(field.Name)
		if key == "" || seen[key] {
			return VBAUDTStreamLayout{}, fmt.Errorf("VBA UDT stream %s: empty or duplicate field name %q", layout.Name, field.Name)
		}
		seen[key] = true
		fields[i] = field
		if field.Nested != nil {
			child, err := cloneVBAUDTStreamLayout(field.Nested, visiting)
			if err != nil { return VBAUDTStreamLayout{}, err }
			fields[i].Nested = &child
		}
		if field.ElementNested != nil {
			child, err := cloneVBAUDTStreamLayout(field.ElementNested, visiting)
			if err != nil { return VBAUDTStreamLayout{}, err }
			fields[i].ElementNested = &child
		}
		// Revalidate the current field after recursively validating its nested
		// declarations. Use a shallow valid placeholder for nested references:
		// the child has already been fully checked above, and cloning it again
		// here would repeat the entire subtree at every nesting level.
		validationLayout := VBAUDTStreamLayout{
			Name: "__VBAUDTMetadataValidation",
			Fields: []VBAUDTStreamField{{Name: "Value", Kind: runtime.LongKind}},
		}
		validationField := fields[i]
		if validationField.Nested != nil {
			validationField.Nested = &validationLayout
		}
		if validationField.ElementNested != nil {
			validationField.ElementNested = &validationLayout
		}
		if _, err := NewVBAUDTStreamLayout(name, []VBAUDTStreamField{validationField}); err != nil {
			return VBAUDTStreamLayout{}, fmt.Errorf("nested UDT %s.%s: %w", layout.Name, field.Name, err)
		}
		if len(fields[i].ArrayBounds) != 0 {
			fields[i].ArrayBounds = append([]runtime.ArrayBound(nil), fields[i].ArrayBounds...)
		}
	}
	return VBAUDTStreamLayout{Name: name, TypeIdentity: layout.TypeIdentity, Fields: fields}, nil
}

// EncodeRandom serializes the UDT members in declaration order. Variable
// Strings and Variant members use their Random Put descriptors.
func (layout VBAUDTStreamLayout) EncodeRandom(values map[string]runtime.Variant) ([]byte, error) {
	return layout.EncodeRandomWithCodec(values, VBAASCIIFileTextCodec{})
}

func (layout VBAUDTStreamLayout) EncodeRandomWithCodec(values map[string]runtime.Variant, codec VBAFileTextCodec) ([]byte, error) {
	validated, err := NewVBAUDTStreamLayout(layout.Name, layout.Fields)
	if err != nil { return nil, err }
	validated.TypeIdentity = layout.TypeIdentity
	byName := make(map[string]runtime.Variant, len(values))
	for name, value := range values {
		key := strings.ToLower(strings.TrimSpace(name))
		if key == "" { return nil, fmt.Errorf("VBA UDT stream %s: empty value field name", layout.Name) }
		if _, exists := byName[key]; exists { return nil, fmt.Errorf("VBA UDT stream %s: duplicate value for %q", layout.Name, name) }
		byName[key] = value
	}
	if len(byName) != len(validated.Fields) { return nil, fmt.Errorf("VBA UDT stream %s: got %d values for %d fields", layout.Name, len(byName), len(validated.Fields)) }
	encoded := make([]byte, 0)
	for _, field := range validated.Fields {
		value, ok := byName[strings.ToLower(field.Name)]
		if !ok { return nil, fmt.Errorf("VBA UDT stream %s: missing field %q", layout.Name, field.Name) }
		var part []byte
		if field.Variant {
			part, err = encodeVBAFileVariantWithCodec(value, true, codec)
		} else if field.Nested != nil {
			if value.Kind() != runtime.UserDefinedKind { return nil, fmt.Errorf("VBA UDT stream %s.%s: got %s, want UserDefined", layout.Name, field.Name, value.Kind()) }
			if err = validateVBAUDTValueIdentity(value, VBAUDTLayout{Name: field.Nested.Name, TypeIdentity: field.Nested.TypeIdentity}); err == nil {
				childValues, fieldErr := value.Fields()
				if fieldErr != nil { err = fieldErr } else { part, err = field.Nested.EncodeRandomWithCodec(childValues, codec) }
			}
		} else if field.FixedArray && field.ElementNested != nil {
			part, err = encodeVBAUDTStreamNestedArrayWithCodec(value, field, codec)
		} else if field.FixedArray {
			if value.Kind() != runtime.ArrayKind {
				err = fmt.Errorf("got %s, want Array", value.Kind())
			} else if field.ElementKind == runtime.EmptyKind {
				part, err = encodeVBAUDTStreamFixedVariantArrayWithCodec(value, field, codec)
			} else {
				fixed, layoutErr := NewVBAUDTLayout(layout.Name, []VBAUDTFieldLayout{{Name: field.Name, Kind: runtime.ArrayKind, ArrayBounds: field.ArrayBounds, ElementKind: field.ElementKind, ElementSize: field.ElementSize, Encoding: field.Encoding, ElementEnumTypeName: field.ElementEnumName, ElementEnumTypeIdentity: field.ElementEnumID}})
				if layoutErr != nil { err = layoutErr } else { part, err = encodeVBAUDTFixedArrayWithCodec(value, fixed.Fields[0], streamFieldCodec(field.Encoding, codec)) }
			}
		} else if field.DynamicArray && field.ElementNested != nil {
			part, err = encodeVBAUDTStreamDynamicNestedArrayWithCodec(value, field, codec)
		} else if field.DynamicArray && field.ElementKind == runtime.EmptyKind {
			part, err = encodeVBAUDTStreamDynamicVariantArrayWithCodec(value, field, codec)
		} else if field.DynamicArray {
			if value.Kind() != runtime.ArrayKind {
				err = fmt.Errorf("got %s, want Array", value.Kind())
			} else {
				if field.ElementEnumID != "" {
					var elements []runtime.Variant
					elements, err = value.Elements()
					for i, element := range elements {
						if err != nil { break }
						if err = validateVBAUDTEnumValue(element, field.ElementEnumName, field.ElementEnumID); err != nil {
							err = fmt.Errorf("array element %d: %w", i, err)
							break
						}
					}
				}
				if err == nil { part, err = encodeVBAFileDynamicArrayWithCodec(value, field.ElementKind, field.ElementSize, streamFieldCodec(field.Encoding, codec)) }
			}
		} else if value.Kind() != field.Kind {
			err = fmt.Errorf("got %s, want %s", value.Kind(), field.Kind)
		} else if field.Kind == runtime.StringKind {
			if field.FixedStringSize > 0 {
				var textValue string
				textValue, err = value.Text()
				if err == nil { part, err = encodeVBAUDTFixedStringWithCodec(textValue, field.FixedStringSize, streamFieldCodec(field.Encoding, codec)) }
			} else {
				part, err = encodeVBAFileStringWithCodec(value, true, codec)
			}
		} else {
			if field.EnumID != "" { err = validateVBAUDTEnumValue(value, field.EnumName, field.EnumID) }
			if err == nil { part, err = encodeVBAFileValue(value) }
		}
		if err != nil { return nil, fmt.Errorf("VBA UDT stream %s.%s: %w", layout.Name, field.Name, err) }
		encoded = append(encoded, part...)
	}
	return encoded, nil
}

// DecodeRandom decodes one sequential UDT value and returns the exact number
// of bytes consumed, allowing the caller to retain following record data.
func (layout VBAUDTStreamLayout) DecodeRandom(data []byte) (map[string]runtime.Variant, int, error) {
	return layout.DecodeRandomWithCodec(data, VBAASCIIFileTextCodec{})
}

// vbaUDTStreamLayoutRequiresAtomicDecode reports whether a UDT contains a
// dynamic array or a fixed Variant array at any nesting depth. These composite
// payloads can consume a recognized descriptor or element prefix before
// rejecting a malformed member, so their enclosing UDT must roll back as one
// decode transaction rather than treating io.ErrUnexpectedEOF as physical
// end-of-record truncation.
func vbaUDTStreamLayoutRequiresAtomicDecode(layout VBAUDTStreamLayout) bool {
	visited := make(map[*VBAUDTStreamLayout]bool)
	var visit func(*VBAUDTStreamLayout) bool
	visit = func(current *VBAUDTStreamLayout) bool {
		if current == nil || visited[current] {
			return false
		}
		visited[current] = true
		for i := range current.Fields {
			field := &current.Fields[i]
			if field.DynamicArray || (field.FixedArray && field.ElementKind == runtime.EmptyKind) {
				return true
			}
			if visit(field.Nested) || visit(field.ElementNested) {
				return true
			}
		}
		return false
	}
	return visit(&layout)
}


// vbaUDTStreamLayoutHasPrefixComposite identifies fixed-layout records whose
// complete array or nested members form a meaningful prefix before a later
// scalar reaches physical EOF. Plain scalar-only layouts remain fully atomic.
func vbaUDTStreamLayoutHasPrefixComposite(layout VBAUDTStreamLayout) bool {
	visited := make(map[*VBAUDTStreamLayout]bool)
	var visit func(*VBAUDTStreamLayout) bool
	visit = func(current *VBAUDTStreamLayout) bool {
		if current == nil || visited[current] { return false }
		visited[current] = true
		for i := range current.Fields {
			field := &current.Fields[i]
			if field.Nested != nil || field.ElementNested != nil || field.FixedArray { return true }
			if visit(field.Nested) || visit(field.ElementNested) { return true }
		}
		return false
	}
	return visit(&layout)
}

func (layout VBAUDTStreamLayout) DecodeRandomWithCodec(data []byte, codec VBAFileTextCodec) (map[string]runtime.Variant, int, error) {
	return layout.decodeWithCodec(data, codec, false)
}

// decodeWithCodec keeps scalar malformed-payload failures atomic. Binary UDT
// reads additionally retain a complete fixed-layout prefix when a later
// composite member reaches physical EOF, so the file layer can advance its
// cursor to the physical boundary without publishing a partial destination.
func (layout VBAUDTStreamLayout) decodeWithCodec(data []byte, codec VBAFileTextCodec, binaryPrefix bool) (map[string]runtime.Variant, int, error) {
	validated, err := NewVBAUDTStreamLayout(layout.Name, layout.Fields)
	if err != nil { return nil, 0, err }
	validated.TypeIdentity = layout.TypeIdentity
	values := make(map[string]runtime.Variant, len(validated.Fields))
	offset := 0
	for _, field := range validated.Fields {
		if offset > len(data) { return nil, 0, fmt.Errorf("VBA UDT stream %s.%s: invalid stream offset", layout.Name, field.Name) }
		remaining := data[offset:]
		var value runtime.Variant
		var consumed int
		if field.Variant {
			value, consumed, err = decodeVBAFileVariantWithCodec(runtime.Empty(), remaining, true, codec)
		} else if field.Nested != nil {
			var child map[string]runtime.Variant
			child, consumed, err = field.Nested.DecodeRandomWithCodec(remaining, codec)
			if err == nil { value = newVBAUDTLayoutValue(VBAUDTLayout{Name: field.Nested.Name, TypeIdentity: field.Nested.TypeIdentity}, child) }
		} else if field.FixedArray && field.ElementNested != nil {
			value, consumed, err = decodeVBAUDTStreamNestedArrayWithCodec(remaining, field, codec)
		} else if field.FixedArray && field.ElementKind == runtime.EmptyKind {
			value, consumed, err = decodeVBAUDTStreamFixedVariantArrayWithCodec(remaining, field, codec)
		} else if field.FixedArray {
			fixed, layoutErr := NewVBAUDTLayout(layout.Name, []VBAUDTFieldLayout{{Name: field.Name, Kind: runtime.ArrayKind, ArrayBounds: field.ArrayBounds, ElementKind: field.ElementKind, ElementSize: field.ElementSize, Encoding: field.Encoding, ElementEnumTypeName: field.ElementEnumName, ElementEnumTypeIdentity: field.ElementEnumID}})
			if layoutErr != nil { err = layoutErr } else if len(remaining) < fixed.Fields[0].Size { err = fmt.Errorf("short fixed array: got %d bytes, need %d", len(remaining), fixed.Fields[0].Size) } else { value, err = decodeVBAUDTFixedArrayWithCodec(remaining[:fixed.Fields[0].Size], fixed.Fields[0], streamFieldCodec(field.Encoding, codec)); consumed = fixed.Fields[0].Size }
		} else if field.DynamicArray && field.ElementNested != nil {
			value, consumed, err = decodeVBAUDTStreamDynamicNestedArrayWithCodec(remaining, field, codec)
		} else if field.DynamicArray && field.ElementKind == runtime.EmptyKind {
			value, consumed, err = decodeVBAUDTStreamDynamicVariantArrayWithCodec(remaining, field, codec)
		} else if field.DynamicArray {
			var defaultValue runtime.Variant
			defaultValue, err = vbaUDTStreamArrayDefault(field.ElementKind)
			if err == nil && field.ElementEnumID != "" { defaultValue, err = defaultValue.WithEnumType(field.ElementEnumName, field.ElementEnumID) }
			if err == nil { value, consumed, err = decodeVBAFileDynamicArrayWithConsumedAndFixedStringSizeWithCodec(defaultValue, remaining, field.ElementSize, streamFieldCodec(field.Encoding, codec)) }
		} else if field.Kind == runtime.StringKind {
			if field.FixedStringSize > 0 {
				if len(remaining) < field.FixedStringSize {
					err = fmt.Errorf("short fixed String payload: got %d bytes, need %d", len(remaining), field.FixedStringSize)
				} else {
					value, err = decodeVBAUDTFixedStringWithCodec(remaining[:field.FixedStringSize], streamFieldCodec(field.Encoding, codec))
					if err == nil { consumed = field.FixedStringSize }
				}
			} else if len(remaining) < 2 { err = fmt.Errorf("short String length descriptor") } else {
				length := int(binary.LittleEndian.Uint16(remaining[:2]))
				if length == 0xffff { err = fmt.Errorf("extended-length String is not supported") } else if length > maxVBAFileStringLength { err = fmt.Errorf("String length %d exceeds supported maximum %d", length, maxVBAFileStringLength) } else if len(remaining) < 2+length { err = fmt.Errorf("short String payload: got %d bytes, need %d", len(remaining)-2, length) } else {
					var decoded runtime.Variant
					decoded, err = decodeVBAFileStringWithCodec(runtime.String(strings.Repeat("?", length)), remaining[:2+length], true, codec)
					if err == nil { value = decoded; consumed = 2+length }
				}
			}
		} else {
			value, consumed, err = decodeVBAFileValue(field.Kind, remaining)
			if err == nil && field.EnumID != "" { value, err = value.WithEnumType(field.EnumName, field.EnumID) }
		}
		if err != nil {
			wrappedErr := fmt.Errorf("VBA UDT stream %s.%s: %w", layout.Name, field.Name, err)
			if binaryPrefix && errors.Is(err, io.ErrUnexpectedEOF) && consumed == 0 && offset > 0 &&
				!vbaUDTStreamLayoutRequiresAtomicDecode(validated) && vbaUDTStreamLayoutHasPrefixComposite(validated) {
				return nil, offset, wrappedErr
			}
			return nil, 0, wrappedErr
		}
		if consumed < 1 || consumed > len(remaining) { return nil, 0, fmt.Errorf("VBA UDT stream %s.%s: invalid consumed length %d", layout.Name, field.Name, consumed) }
		values[field.Name] = value
		offset += consumed
	}
	return values, offset, nil
}


func streamFieldCodec(encoding string, codec VBAFileTextCodec) VBAFileTextCodec {
	if encoding == "ANSI" {
		return codec
	}
	return VBAASCIIFileTextCodec{}
}

func vbaUDTStreamArrayDefault(kind runtime.Kind) (runtime.Variant, error) {
	switch kind {
	case runtime.EmptyKind:
		return runtime.Empty(), nil // Variant elements
	case runtime.StringKind:
		return runtime.String(""), nil
	case runtime.ByteKind:
		return runtime.Byte(0), nil
	case runtime.IntegerKind:
		return runtime.Integer(0), nil
	case runtime.LongKind:
		return runtime.Long(0), nil
	case runtime.LongLongKind:
		return runtime.LongLong(0), nil
	case runtime.BooleanKind:
		return runtime.Boolean(false), nil
	case runtime.SingleKind:
		return runtime.Single(0), nil
	case runtime.DoubleKind:
		return runtime.Double(0), nil
	case runtime.CurrencyKind:
		return runtime.Currency(0), nil
	case runtime.DateKind:
		return runtime.Date(time.Time{}), nil
	case runtime.ErrorKind:
		return runtime.ErrorValue(0), nil
	case runtime.DecimalKind:
		return runtime.Decimal(new(big.Rat))
	default:
		return runtime.Variant{}, fmt.Errorf("unsupported dynamic array element kind %s", kind)
	}
}


func validateVBAUDTStreamArrayBounds(bounds []runtime.ArrayBound) ([]runtime.ArrayBound, error) {
	if len(bounds) == 0 || len(bounds) > 60 { return nil, fmt.Errorf("fixed array requires between 1 and 60 dimensions") }
	copyBounds := append([]runtime.ArrayBound(nil), bounds...)
	count := 1
	for i, bound := range copyBounds {
		if bound.Lower < math.MinInt32 || bound.Lower > math.MaxInt32 || bound.Upper < math.MinInt32 || bound.Upper > math.MaxInt32 {
			return nil, fmt.Errorf("array bounds at dimension %d do not fit VBA Long", i+1)
		}
		if bound.Upper < bound.Lower { return nil, fmt.Errorf("invalid array bounds at dimension %d", i+1) }
		span := uint64(bound.Upper)-uint64(bound.Lower)
		if span >= uint64(1<<24)/uint64(count) { return nil, fmt.Errorf("array element count exceeds supported limit") }
		count *= int(span+1)
	}
	return copyBounds, nil
}

// encodeVBAUDTStreamFixedVariantArray serializes a fixed-bound Variant array.
// Each element carries its own Random Put type descriptor.
func encodeVBAUDTStreamFixedVariantArray(value runtime.Variant, field VBAUDTStreamField) ([]byte, error) {
	return encodeVBAUDTStreamFixedVariantArrayWithCodec(value, field, VBAASCIIFileTextCodec{})
}

func encodeVBAUDTStreamFixedVariantArrayWithCodec(value runtime.Variant, field VBAUDTStreamField, codec VBAFileTextCodec) ([]byte, error) {
	if !value.IsArrayAllocated() { return nil, fmt.Errorf("fixed Variant array requires an allocated Array value") }
	bounds, err := value.ArrayBounds()
	if err != nil { return nil, err }
	if len(bounds) != len(field.ArrayBounds) { return nil, fmt.Errorf("array dimension count %d does not match layout dimension count %d", len(bounds), len(field.ArrayBounds)) }
	count := 1
	for i, bound := range bounds {
		if bound != field.ArrayBounds[i] { return nil, fmt.Errorf("array bound at dimension %d does not match layout", i+1) }
		count *= int(bound.Upper-bound.Lower+1)
	}
	out := make([]byte, 0)
	for flat := 0; flat < count; flat++ {
		element, elementErr := value.ArrayAt(fixedArrayIndices(flat, bounds))
		if elementErr != nil { return nil, elementErr }
		part, encodeErr := encodeVBAFileVariantWithCodec(element, true, codec)
		if encodeErr != nil { return nil, fmt.Errorf("array element %d: %w", flat, encodeErr) }
		out = append(out, part...)
	}
	return out, nil
}

// decodeVBAUDTStreamFixedVariantArray consumes exactly the declared number of
// Variant elements; each element's descriptor determines its payload width.
func decodeVBAUDTStreamFixedVariantArray(data []byte, field VBAUDTStreamField) (runtime.Variant, int, error) {
	return decodeVBAUDTStreamFixedVariantArrayWithCodec(data, field, VBAASCIIFileTextCodec{})
}

func decodeVBAUDTStreamFixedVariantArrayWithCodec(data []byte, field VBAUDTStreamField, codec VBAFileTextCodec) (runtime.Variant, int, error) {
	bounds, err := validateVBAUDTStreamArrayBounds(field.ArrayBounds)
	if err != nil { return runtime.Variant{}, 0, err }
	count := 1
	for _, bound := range bounds { count *= int(bound.Upper-bound.Lower+1) }
	if count > len(data)/2 { return runtime.Variant{}, 0, fmt.Errorf("fixed Variant array payload too short for %d descriptors", count) }
	values := make([]runtime.Variant, 0, count)
	offset := 0
	for i := 0; i < count; i++ {
		value, consumed, decodeErr := decodeVBAFileVariantWithCodec(runtime.Empty(), data[offset:], true, codec)
		if decodeErr != nil { return runtime.Variant{}, 0, fmt.Errorf("array element %d: %w", i, decodeErr) }
		if consumed < 2 || consumed > len(data)-offset { return runtime.Variant{}, 0, fmt.Errorf("array element %d has invalid consumed length %d", i, consumed) }
		values = append(values, value)
		offset += consumed
	}
	if len(values) == 0 { return runtime.Variant{}, 0, fmt.Errorf("fixed Variant array contains no elements") }
	array, err := runtime.ArrayWithBounds(bounds, values[0])
	if err != nil { return runtime.Variant{}, 0, err }
	for i, value := range values {
		if err := array.SetArrayAt(fixedArrayIndices(i, bounds), value); err != nil { return runtime.Variant{}, 0, err }
	}
	return array, offset, nil
}

// encodeVBAUDTStreamDynamicVariantArray serializes a dynamic Variant array.
// The array descriptor carries rank, element counts, and lower bounds; each
// element then carries its own Variant descriptor and payload.
func encodeVBAUDTStreamDynamicVariantArray(value runtime.Variant, field VBAUDTStreamField) ([]byte, error) {
	return encodeVBAUDTStreamDynamicVariantArrayWithCodec(value, field, VBAASCIIFileTextCodec{})
}

func encodeVBAUDTStreamDynamicVariantArrayWithCodec(value runtime.Variant, field VBAUDTStreamField, codec VBAFileTextCodec) ([]byte, error) {
	if value.Kind() != runtime.ArrayKind || !value.IsArrayAllocated() {
		return nil, fmt.Errorf("dynamic Variant array requires an allocated Array value")
	}
	bounds, err := value.ArrayBounds()
	if err != nil { return nil, err }
	bounds, err = validateVBAUDTStreamArrayBounds(bounds)
	if err != nil { return nil, err }
	elements, err := value.Elements()
	if err != nil { return nil, err }
	descriptor := make([]byte, 2+8*len(bounds))
	binary.LittleEndian.PutUint16(descriptor[:2], uint16(len(bounds)))
	for i, bound := range bounds {
		count := uint64(bound.Upper-bound.Lower) + 1
		offset := 2+i*8
		binary.LittleEndian.PutUint32(descriptor[offset:offset+4], uint32(count))
		binary.LittleEndian.PutUint32(descriptor[offset+4:offset+8], uint32(int32(bound.Lower)))
	}
	out := descriptor
	for i, element := range elements {
		part, encodeErr := encodeVBAFileVariantWithCodec(element, true, codec)
		if encodeErr != nil { return nil, fmt.Errorf("array element %d: %w", i, encodeErr) }
		out = append(out, part...)
	}
	return out, nil
}

// decodeVBAUDTStreamDynamicVariantArray decodes a dynamic Variant array whose
// elements are individually typed by their on-stream Variant descriptors.
func decodeVBAUDTStreamDynamicVariantArray(data []byte, field VBAUDTStreamField) (runtime.Variant, int, error) {
	return decodeVBAUDTStreamDynamicVariantArrayWithCodec(data, field, VBAASCIIFileTextCodec{})
}

func decodeVBAUDTStreamDynamicVariantArrayWithCodec(data []byte, field VBAUDTStreamField, codec VBAFileTextCodec) (runtime.Variant, int, error) {
	if len(data) < 2 { return runtime.Variant{}, 0, fmt.Errorf("short dynamic Variant array descriptor") }
	rank := int(binary.LittleEndian.Uint16(data[:2]))
	if rank < 1 || rank > 60 { return runtime.Variant{}, 0, fmt.Errorf("invalid dynamic Variant array rank %d", rank) }
	descriptorSize := 2+8*rank
	if len(data) < descriptorSize { return runtime.Variant{}, 0, fmt.Errorf("short dynamic Variant array descriptor: got %d bytes, need %d", len(data), descriptorSize) }
	bounds := make([]runtime.ArrayBound, rank)
	for i := 0; i < rank; i++ {
		pos := 2+i*8
		count := uint64(binary.LittleEndian.Uint32(data[pos:pos+4]))
		lower := int64(int32(binary.LittleEndian.Uint32(data[pos+4:pos+8])))
		if count == 0 { return runtime.Variant{}, 0, fmt.Errorf("invalid dynamic Variant array dimension %d size %d", i+1, count) }
		upper := lower+int64(count)-1
		if upper > math.MaxInt32 { return runtime.Variant{}, 0, fmt.Errorf("dynamic Variant array dimension %d upper bound overflows VBA Long", i+1) }
		bounds[i] = runtime.ArrayBound{Lower: lower, Upper: upper}
	}
	bounds, err := validateVBAUDTStreamArrayBounds(bounds)
	if err != nil { return runtime.Variant{}, 0, err }
	count := 1
	for _, bound := range bounds { count *= int(bound.Upper-bound.Lower+1) }
	if count > (len(data)-descriptorSize)/2 {
		return runtime.Variant{}, 0, fmt.Errorf("dynamic Variant array payload too short for %d element descriptors", count)
	}
	values := make([]runtime.Variant, 0, count)
	offset := descriptorSize
	for i := 0; i < count; i++ {
		value, consumed, decodeErr := decodeVBAFileVariantWithCodec(runtime.Empty(), data[offset:], true, codec)
		if decodeErr != nil { return runtime.Variant{}, 0, fmt.Errorf("array element %d: %w", i, decodeErr) }
		if consumed < 2 || consumed > len(data)-offset { return runtime.Variant{}, 0, fmt.Errorf("array element %d has invalid consumed length %d", i, consumed) }
		values = append(values, value)
		offset += consumed
	}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Empty())
	if err != nil { return runtime.Variant{}, 0, err }
	for i, value := range values {
		if err := array.SetArrayAt(fixedArrayIndices(i, bounds), value); err != nil { return runtime.Variant{}, 0, fmt.Errorf("array element %d: %w", i, err) }
	}
	return array, offset, nil
}

func encodeVBAUDTStreamNestedArray(value runtime.Variant, field VBAUDTStreamField) ([]byte, error) {
	return encodeVBAUDTStreamNestedArrayWithCodec(value, field, VBAASCIIFileTextCodec{})
}

func encodeVBAUDTStreamNestedArrayWithCodec(value runtime.Variant, field VBAUDTStreamField, codec VBAFileTextCodec) ([]byte, error) {
	if value.Kind() != runtime.ArrayKind || !value.IsArrayAllocated() { return nil, fmt.Errorf("nested fixed array requires an allocated Array value") }
	bounds, err := value.ArrayBounds()
	if err != nil { return nil, err }
	if len(bounds) != len(field.ArrayBounds) { return nil, fmt.Errorf("array dimension count %d does not match layout dimension count %d", len(bounds), len(field.ArrayBounds)) }
	for i := range bounds { if bounds[i] != field.ArrayBounds[i] { return nil, fmt.Errorf("array bound at dimension %d does not match layout", i+1) } }
	count := 1
	for _, b := range bounds { count *= int(b.Upper-b.Lower+1) }
	out := make([]byte, 0)
	for flat:=0; flat<count; flat++ {
		element, e := value.ArrayAt(fixedArrayIndices(flat,bounds)); if e != nil { return nil,e }
		if element.Kind()!=runtime.UserDefinedKind { return nil,fmt.Errorf("array element %d has kind %s, want UserDefined",flat,element.Kind()) }
		if e=validateVBAUDTValueIdentity(element,VBAUDTLayout{Name:field.ElementNested.Name,TypeIdentity:field.ElementNested.TypeIdentity}); e!=nil { return nil,fmt.Errorf("array element %d: %w",flat,e) }
		fields,e:=element.Fields(); if e!=nil{return nil,e}
		part,e:=field.ElementNested.EncodeRandomWithCodec(fields, codec); if e!=nil{return nil,fmt.Errorf("array element %d: %w",flat,e)}
		out=append(out,part...)
	}
	return out,nil
}

func decodeVBAUDTStreamNestedArray(data []byte, field VBAUDTStreamField) (runtime.Variant,int,error) {
	return decodeVBAUDTStreamNestedArrayWithCodec(data, field, VBAASCIIFileTextCodec{})
}

func decodeVBAUDTStreamNestedArrayWithCodec(data []byte, field VBAUDTStreamField, codec VBAFileTextCodec) (runtime.Variant,int,error) {
	bounds,err:=validateVBAUDTStreamArrayBounds(field.ArrayBounds); if err!=nil{return runtime.Variant{},0,err}
	count:=1; for _,b:=range bounds { count*=int(b.Upper-b.Lower+1) }
	// Every encoded UDT element consumes at least one byte. Reject impossible
	// payloads before allocating a slice sized from untrusted array bounds.
	if count > len(data) {
		return runtime.Variant{}, 0, fmt.Errorf("nested fixed UDT array payload too short for %d elements", count)
	}
	values:=make([]runtime.Variant,0,count); offset:=0
	for i:=0;i<count;i++ {
		if offset>len(data){return runtime.Variant{},0,fmt.Errorf("invalid nested array offset")}
		child,consumed,e:=field.ElementNested.DecodeRandomWithCodec(data[offset:], codec); if e!=nil{return runtime.Variant{},0,fmt.Errorf("array element %d: %w",i,e)}
		if consumed<1 || consumed>len(data)-offset{return runtime.Variant{},0,fmt.Errorf("array element %d has invalid consumed length %d",i,consumed)}
		values=append(values,newVBAUDTLayoutValue(VBAUDTLayout{Name:field.ElementNested.Name,TypeIdentity:field.ElementNested.TypeIdentity},child))
		offset+=consumed
	}
	if len(values)==0{return runtime.Variant{},0,fmt.Errorf("fixed nested array contains no elements")}
	array,err:=runtime.ArrayWithBounds(bounds,values[0]); if err!=nil{return runtime.Variant{},0,err}
	for i,v:=range values { if err:=array.SetArrayAt(fixedArrayIndices(i,bounds),v); err!=nil{return runtime.Variant{},0,err} }
	return array,offset,nil
}


func encodeVBAUDTStreamDynamicNestedArray(value runtime.Variant, field VBAUDTStreamField) ([]byte, error) {
	return encodeVBAUDTStreamDynamicNestedArrayWithCodec(value, field, VBAASCIIFileTextCodec{})
}

func encodeVBAUDTStreamDynamicNestedArrayWithCodec(value runtime.Variant, field VBAUDTStreamField, codec VBAFileTextCodec) ([]byte, error) {
	if value.Kind() != runtime.ArrayKind || !value.IsArrayAllocated() { return nil, fmt.Errorf("nested dynamic array requires an allocated Array value") }
	bounds, err := value.ArrayBounds()
	if err != nil { return nil, err }
	bounds, err = validateVBAUDTStreamArrayBounds(bounds)
	if err != nil { return nil, err }
	elements, err := value.Elements()
	if err != nil { return nil, err }
	descriptor := make([]byte, 2+8*len(bounds))
	binary.LittleEndian.PutUint16(descriptor[:2], uint16(len(bounds)))
	for i, bound := range bounds {
		if bound.Lower < math.MinInt32 || bound.Lower > math.MaxInt32 || bound.Upper < math.MinInt32 || bound.Upper > math.MaxInt32 { return nil, fmt.Errorf("dimension %d bounds do not fit VBA Long", i+1) }
		count := bound.Upper-bound.Lower+1
		offset := 2+i*8
		binary.LittleEndian.PutUint32(descriptor[offset:offset+4], uint32(count))
		binary.LittleEndian.PutUint32(descriptor[offset+4:offset+8], uint32(int32(bound.Lower)))
	}
	out := descriptor
	for i, element := range elements {
		if element.Kind()!=runtime.UserDefinedKind { return nil,fmt.Errorf("array element %d has kind %s, want UserDefined",i,element.Kind()) }
		if err:=validateVBAUDTValueIdentity(element,VBAUDTLayout{Name:field.ElementNested.Name,TypeIdentity:field.ElementNested.TypeIdentity}); err!=nil{return nil,fmt.Errorf("array element %d: %w",i,err)}
		fields,err:=element.Fields();if err!=nil{return nil,err}
		part,err:=field.ElementNested.EncodeRandomWithCodec(fields, codec);if err!=nil{return nil,fmt.Errorf("array element %d: %w",i,err)}
		out=append(out,part...)
	}
	return out,nil
}

func decodeVBAUDTStreamDynamicNestedArray(data []byte, field VBAUDTStreamField) (runtime.Variant,int,error) {
	return decodeVBAUDTStreamDynamicNestedArrayWithCodec(data, field, VBAASCIIFileTextCodec{})
}

func decodeVBAUDTStreamDynamicNestedArrayWithCodec(data []byte, field VBAUDTStreamField, codec VBAFileTextCodec) (runtime.Variant,int,error) {
	if len(data)<2{return runtime.Variant{},0,fmt.Errorf("short dynamic array descriptor")}
	rank:=int(binary.LittleEndian.Uint16(data[:2]))
	if rank<1||rank>60{return runtime.Variant{},0,fmt.Errorf("invalid dynamic array rank %d",rank)}
	descSize:=2+8*rank
	if len(data)<descSize{return runtime.Variant{},0,fmt.Errorf("short dynamic array descriptor: got %d bytes, need %d",len(data),descSize)}
	bounds:=make([]runtime.ArrayBound,rank)
	for i:=0;i<rank;i++{
		pos:=2+i*8
		count:=uint64(binary.LittleEndian.Uint32(data[pos:pos+4]))
		lower:=int64(int32(binary.LittleEndian.Uint32(data[pos+4:pos+8])))
		if count == 0 {
			return runtime.Variant{}, 0, fmt.Errorf("invalid dynamic array dimension %d size %d", i+1, count)
		}
		upper:=lower+int64(count)-1
		if upper>math.MaxInt32{return runtime.Variant{},0,fmt.Errorf("dynamic array dimension %d upper bound overflows VBA Long",i+1)}
		bounds[i]=runtime.ArrayBound{Lower:lower,Upper:upper}
	}
	bounds,err:=validateVBAUDTStreamArrayBounds(bounds);if err!=nil{return runtime.Variant{},0,err}
	count:=1;for _,b:=range bounds{count*=int(b.Upper-b.Lower+1)}
	if count>len(data)-descSize{return runtime.Variant{},0,fmt.Errorf("dynamic UDT array payload too short for %d elements",count)}
	values:=make([]runtime.Variant,0,count);offset:=descSize
	for i:=0;i<count;i++{
		child,consumed,e:=field.ElementNested.DecodeRandomWithCodec(data[offset:], codec)
		if e!=nil{return runtime.Variant{},0,fmt.Errorf("array element %d: %w",i,e)}
		if consumed<1||consumed>len(data)-offset{return runtime.Variant{},0,fmt.Errorf("array element %d has invalid consumed length %d",i,consumed)}
		values=append(values,newVBAUDTLayoutValue(VBAUDTLayout{Name:field.ElementNested.Name,TypeIdentity:field.ElementNested.TypeIdentity},child))
		offset+=consumed
	}
	if len(values)==0{return runtime.Variant{},0,fmt.Errorf("dynamic UDT array contains no elements")}
	array,err:=runtime.ArrayWithBounds(bounds,values[0]);if err!=nil{return runtime.Variant{},0,err}
	for i,v:=range values{if err:=array.SetArrayAt(fixedArrayIndices(i,bounds),v);err!=nil{return runtime.Variant{},0,err}}
	return array,offset,nil
}


// EncodeBinary serializes a UDT for Binary-mode Put. MS-VBAL specifies that
// Binary mode inherits the Random UDT member representation: member values
// are emitted individually without inter-member padding, and UDT-contained
// variable Strings and dynamic arrays retain their Random descriptors. The
// Binary-mode exceptions apply to top-level Strings and arrays, not UDT members.
func (layout VBAUDTStreamLayout) EncodeBinary(values map[string]runtime.Variant) ([]byte, error) {
	return layout.EncodeBinaryWithCodec(values, VBAASCIIFileTextCodec{})
}

func (layout VBAUDTStreamLayout) EncodeBinaryWithCodec(values map[string]runtime.Variant, codec VBAFileTextCodec) ([]byte, error) {
	return layout.EncodeRandomWithCodec(values, codec)
}

// DecodeBinary decodes one Binary-mode UDT value and reports its exact length.
// The UDT member grammar is identical to Random mode; callers manage the
// enclosing file's byte position and do not apply Random record padding here.
func (layout VBAUDTStreamLayout) DecodeBinary(data []byte) (map[string]runtime.Variant, int, error) {
	return layout.DecodeBinaryWithCodec(data, VBAASCIIFileTextCodec{})
}

func (layout VBAUDTStreamLayout) DecodeBinaryWithCodec(data []byte, codec VBAFileTextCodec) (map[string]runtime.Variant, int, error) {
	return layout.decodeWithCodec(data, codec, true)
}
