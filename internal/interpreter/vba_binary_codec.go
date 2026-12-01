package interpreter

import (
	"encoding/binary"
	"fmt"
	"math"
	"unicode/utf8"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// vbaFileValueSize returns the byte width of the explicitly supported scalar
// VBA file representations. Widths are part of the VBA format contract, not
// Go's in-memory layout.
func vbaFileValueSize(kind runtime.Kind) (int, error) {
	switch kind {
	case runtime.ByteKind:
		return 1, nil
	case runtime.IntegerKind, runtime.BooleanKind:
		return 2, nil
	case runtime.LongKind, runtime.SingleKind:
		return 4, nil
	case runtime.LongLongKind, runtime.CurrencyKind, runtime.DoubleKind, runtime.DateKind:
		return 8, nil
	default:
		return 0, fmt.Errorf("VBA file I/O: unsupported scalar subtype %s", kind)
	}
}

// encodeVBAFileValue serializes a supported scalar using VBA-compatible
// little-endian widths. Variant containers, LongPtr, Decimal, UDT, and host objects require additional
// format metadata and are rejected. Strings use the mode-aware codec below.
func encodeVBAFileValue(value runtime.Variant) ([]byte, error) {
	size, err := vbaFileValueSize(value.Kind())
	if err != nil {
		return nil, err
	}
	data := make([]byte, size)
	switch value.Kind() {
	case runtime.ByteKind:
		n, _ := value.Uint64()
		data[0] = byte(n)
	case runtime.BooleanKind:
		b, _ := value.Bool()
		if b {
			binary.LittleEndian.PutUint16(data, 0xffff)
		}
	case runtime.IntegerKind:
		n, _ := value.Int64()
		binary.LittleEndian.PutUint16(data, uint16(int16(n)))
	case runtime.LongKind:
		n, _ := value.Int64()
		binary.LittleEndian.PutUint32(data, uint32(int32(n)))
	case runtime.LongLongKind, runtime.CurrencyKind:
		n, _ := value.Int64()
		binary.LittleEndian.PutUint64(data, uint64(n))
	case runtime.SingleKind:
		n, _ := value.Float64()
		binary.LittleEndian.PutUint32(data, math.Float32bits(float32(n)))
	case runtime.DoubleKind:
		n, _ := value.Float64()
		binary.LittleEndian.PutUint64(data, math.Float64bits(n))
	case runtime.DateKind:
		serial, err := runtime.DateToOADate(value)
		if err != nil {
			return nil, err
		}
		binary.LittleEndian.PutUint64(data, math.Float64bits(serial))
	}
	return data, nil
}

// decodeVBAFileValue decodes one supported scalar from the beginning of data
// and reports the number of bytes consumed.
func decodeVBAFileValue(kind runtime.Kind, data []byte) (runtime.Variant, int, error) {
	size, err := vbaFileValueSize(kind)
	if err != nil {
		return runtime.Variant{}, 0, err
	}
	if len(data) < size {
		return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: short scalar buffer: got %d bytes, need %d", len(data), size)
	}
	data = data[:size]
	switch kind {
	case runtime.ByteKind:
		return runtime.Byte(data[0]), size, nil
	case runtime.BooleanKind:
		return runtime.Boolean(binary.LittleEndian.Uint16(data) != 0), size, nil
	case runtime.IntegerKind:
		return runtime.Integer(int16(binary.LittleEndian.Uint16(data))), size, nil
	case runtime.LongKind:
		return runtime.Long(int32(binary.LittleEndian.Uint32(data))), size, nil
	case runtime.LongLongKind:
		return runtime.LongLong(int64(binary.LittleEndian.Uint64(data))), size, nil
	case runtime.CurrencyKind:
		return runtime.Currency(int64(binary.LittleEndian.Uint64(data))), size, nil
	case runtime.SingleKind:
		return runtime.Single(math.Float32frombits(binary.LittleEndian.Uint32(data))), size, nil
	case runtime.DoubleKind:
		return runtime.Double(math.Float64frombits(binary.LittleEndian.Uint64(data))), size, nil
	case runtime.DateKind:
		serial := math.Float64frombits(binary.LittleEndian.Uint64(data))
		value, err := runtime.DateFromOADate(serial)
		return value, size, err
	default:
		return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: unsupported scalar subtype %s", kind)
	}
}

const maxVBAFileStringLength = 65534

// validateVBAFileANSI currently accepts the ASCII subset, which is invariant
// across Windows ANSI code pages. Non-ASCII conversion requires an explicit
// host code-page policy and is intentionally rejected rather than guessed.
func validateVBAFileANSI(value string) error {
	if !utf8.ValidString(value) {
		return fmt.Errorf("VBA file I/O: string is not valid UTF-8")
	}
	for i := 0; i < len(value); i++ {
		if value[i] > 0x7f {
			return fmt.Errorf("VBA file I/O: non-ASCII string requires an explicit Windows ANSI code page")
		}
	}
	return nil
}

// encodeVBAFileString follows Put's variable-length String rules for the
// supported ASCII subset: Binary has no prefix; Random has a 16-bit length.
func encodeVBAFileString(value runtime.Variant, random bool) ([]byte, error) {
	text, err := value.Text()
	if err != nil {
		return nil, err
	}
	if err := validateVBAFileANSI(text); err != nil {
		return nil, err
	}
	if len(text) > maxVBAFileStringLength {
		return nil, fmt.Errorf("VBA file I/O: string length %d exceeds supported maximum %d", len(text), maxVBAFileStringLength)
	}
	if !random {
		return []byte(text), nil
	}
	data := make([]byte, 2+len(text))
	binary.LittleEndian.PutUint16(data[:2], uint16(len(text)))
	copy(data[2:], text)
	return data, nil
}

// decodeVBAFileString reads a Random length-prefixed string, or a Binary
// string whose byte count is determined by the existing destination length.
func decodeVBAFileString(destination runtime.Variant, data []byte, random bool) (runtime.Variant, error) {
	current, err := destination.Text()
	if err != nil {
		return runtime.Variant{}, err
	}
	length := len(current)
	offset := 0
	if random {
		if len(data) < 2 {
			return runtime.Variant{}, fmt.Errorf("VBA file I/O: short Random string descriptor")
		}
		length = int(binary.LittleEndian.Uint16(data[:2]))
		offset = 2
		if length == 0xffff {
			return runtime.Variant{}, fmt.Errorf("VBA file I/O: extended-length strings are not supported")
		}
	}
	if length > len(data)-offset {
		return runtime.Variant{}, fmt.Errorf("VBA file I/O: short string data: got %d bytes, need %d", len(data)-offset, length)
	}
	value := string(data[offset : offset+length])
	if err := validateVBAFileANSI(value); err != nil {
		return runtime.Variant{}, err
	}
	return runtime.String(value), nil
}

// encodeVBAFileArray serializes an allocated homogeneous array in the runtime's
// row-major element order. Bounds are retained by the destination on decode;
// they do not add bytes to this deliberately limited payload representation.
func encodeVBAFileArray(value runtime.Variant) ([]byte, error) {
	bounds, err := value.ArrayBounds()
	if err != nil {
		return nil, err
	}
	if len(bounds) == 0 {
		return nil, fmt.Errorf("VBA file I/O: unallocated arrays cannot be serialized")
	}
	elements, err := value.Elements()
	if err != nil {
		return nil, err
	}
	if len(elements) == 0 {
		return nil, fmt.Errorf("VBA file I/O: empty arrays cannot be serialized")
	}
	firstKind := elements[0].Kind()
	encoded := make([]byte, 0)
	for index, element := range elements {
		if element.Kind() != firstKind {
			return nil, fmt.Errorf("VBA file I/O: array element %d has subtype %s; expected homogeneous %s array", index, element.Kind(), firstKind)
		}
		part, encodeErr := encodeVBAFileValue(element)
		if encodeErr != nil {
			return nil, fmt.Errorf("VBA file I/O: array element %d: %w", index, encodeErr)
		}
		encoded = append(encoded, part...)
	}
	return encoded, nil
}

// decodeVBAFileArray preserves all destination bounds and its element subtype,
// replacing row-major elements from a consecutive scalar byte sequence.
func decodeVBAFileArray(destination runtime.Variant, data []byte) (runtime.Variant, error) {
	bounds, err := destination.ArrayBounds()
	if err != nil {
		return runtime.Variant{}, err
	}
	if len(bounds) == 0 {
		return runtime.Variant{}, fmt.Errorf("VBA file I/O: unallocated arrays cannot be deserialized")
	}
	elements, err := destination.Elements()
	if err != nil {
		return runtime.Variant{}, err
	}
	if len(elements) == 0 {
		return runtime.Variant{}, fmt.Errorf("VBA file I/O: empty arrays cannot be deserialized")
	}
	updated := destination.Clone()
	offset := 0
	for index, element := range elements {
		value, consumed, decodeErr := decodeVBAFileValue(element.Kind(), data[offset:])
		if decodeErr != nil {
			return runtime.Variant{}, fmt.Errorf("VBA file I/O: array element %d: %w", index, decodeErr)
		}
		if err := updated.SetElement(index, value); err != nil {
			return runtime.Variant{}, err
		}
		offset += consumed
	}
	return updated, nil
}
