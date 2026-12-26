package interpreter

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"math/big"
	"unicode/utf16"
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
	case runtime.LongKind, runtime.SingleKind, runtime.ErrorKind:
		return 4, nil
	case runtime.DecimalKind:
		return 16, nil
	case runtime.LongLongKind, runtime.CurrencyKind, runtime.DoubleKind, runtime.DateKind:
		return 8, nil
	default:
		return 0, fmt.Errorf("VBA file I/O: unsupported scalar subtype %s", kind)
	}
}

// encodeVBAFileValue serializes a supported scalar using VBA-compatible
// little-endian widths. Variant containers, LongPtr, UDT, and host objects require
// additional format metadata and are rejected. Decimal uses its dedicated
// 16-byte representation. Strings use the mode-aware codec below.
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
	case runtime.ErrorKind:
		code, _ := value.ErrorCode()
		binary.LittleEndian.PutUint32(data, uint32(code))
	case runtime.DecimalKind:
		decimal, decimalErr := encodeVBAFileDecimal(value)
		if decimalErr != nil {
			return nil, decimalErr
		}
		copy(data, decimal)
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
		return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: short scalar buffer: got %d bytes, need %d: %w", len(data), size, io.ErrUnexpectedEOF)
	}
	data = data[:size]
	switch kind {
	case runtime.ByteKind:
		return runtime.Byte(data[0]), size, nil
	case runtime.BooleanKind:
		encoded := binary.LittleEndian.Uint16(data)
		switch encoded {
		case 0x0000:
			return runtime.Boolean(false), size, nil
		case 0xffff:
			return runtime.Boolean(true), size, nil
		default:
			return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: invalid Boolean encoding 0x%04x; expected 0x0000 or 0xffff", encoded)
		}
	case runtime.IntegerKind:
		return runtime.Integer(int16(binary.LittleEndian.Uint16(data))), size, nil
	case runtime.LongKind:
		return runtime.Long(int32(binary.LittleEndian.Uint32(data))), size, nil
	case runtime.ErrorKind:
		return runtime.ErrorValue(int32(binary.LittleEndian.Uint32(data))), size, nil
	case runtime.DecimalKind:
		value, err := decodeVBAFileDecimal(data)
		if err != nil {
			return runtime.Variant{}, 0, err
		}
		return value, size, nil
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
		if err != nil {
			return runtime.Variant{}, 0, err
		}
		return value, size, nil
	default:
		return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: unsupported scalar subtype %s", kind)
	}
}

// MS-VBAL recommends an implementation limit no greater than 2^16-10
// characters for variable-length strings. The ASCII file codec uses one byte
// per character, so this limit applies consistently to Binary and Random mode.
const maxVBAFileStringLength = 65526

// encodeVBAFileString is the compatibility wrapper for the invariant ASCII
// subset. Hosts that know their external ANSI encoding can use the codec-aware
// form without changing the wire-format implementation.
func encodeVBAFileString(value runtime.Variant, random bool) ([]byte, error) {
	return encodeVBAFileStringWithCodec(value, random, VBAASCIIFileTextCodec{})
}

// encodeVBAFileStringWithCodec follows Put's variable-length String rules.
// The codec must use a single byte per VBA character; this is required by the
// MS-VBAL file format's byte-length descriptors.
func encodeVBAFileStringWithCodec(value runtime.Variant, random bool, codec VBAFileTextCodec) ([]byte, error) {
	text, err := value.Text()
	if err != nil { return nil, err }
	if codec == nil { return nil, fmt.Errorf("VBA file I/O: text codec is nil") }
	encoded, err := codec.Encode(text)
	if err != nil { return nil, fmt.Errorf("VBA file I/O: ANSI encoding: %w", err) }
	// Binary strings have no length descriptor, so their byte width remains
	// tied to the destination's fixed VBA character width. For Random strings,
	// this implementation currently writes the encoded payload byte count in
	// the descriptor. MS-VBAL calls it the String length but does not explicitly
	// define the unit for multibyte host encodings; reference-runtime validation
	// remains required before treating this byte-count interpretation as final.
	if !random && len(encoded) != len(utf16.Encode([]rune(text))) {
		return nil, fmt.Errorf("VBA file I/O: Binary ANSI strings must encode each VBA character as exactly one byte")
	}
	if len(encoded) > maxVBAFileStringLength {
		return nil, fmt.Errorf("VBA file I/O: encoded string length %d exceeds supported maximum %d", len(encoded), maxVBAFileStringLength)
	}
	if !random { return encoded, nil }
	data := make([]byte, 2+len(encoded))
	binary.LittleEndian.PutUint16(data[:2], uint16(len(encoded)))
	copy(data[2:], encoded)
	return data, nil
}

// decodeVBAFileString reads a Random length-prefixed string, or a Binary
// string whose byte count is determined by the existing destination length.
func decodeVBAFileString(destination runtime.Variant, data []byte, random bool) (runtime.Variant, error) {
	return decodeVBAFileStringWithCodec(destination, data, random, VBAASCIIFileTextCodec{})
}

// decodeVBAFileStringWithCodec decodes a Random String using this implementation's
// current byte-count descriptor interpretation; multibyte compatibility remains
// subject to reference-runtime validation.
func decodeVBAFileStringWithCodec(destination runtime.Variant, data []byte, random bool, codec VBAFileTextCodec) (runtime.Variant, error) {
	current, err := destination.Text()
	if err != nil { return runtime.Variant{}, err }
	length := len(utf16.Encode([]rune(current)))
	offset := 0
	if random {
		if len(data) < 2 { return runtime.Variant{}, fmt.Errorf("VBA file I/O: short Random string descriptor") }
		length = int(binary.LittleEndian.Uint16(data[:2]))
		if length == 0xffff { return runtime.Variant{}, fmt.Errorf("VBA file I/O: Random String 0xffff length marker is reserved and not supported") }
		offset = 2
	}
	if length > maxVBAFileStringLength { return runtime.Variant{}, fmt.Errorf("VBA file I/O: string length %d exceeds supported maximum %d", length, maxVBAFileStringLength) }
	if length > len(data)-offset { return runtime.Variant{}, fmt.Errorf("VBA file I/O: short string data: got %d bytes, need %d", len(data)-offset, length) }
	if codec == nil { return runtime.Variant{}, fmt.Errorf("VBA file I/O: text codec is nil") }
	value, err := codec.Decode(data[offset:offset+length])
	if err != nil { return runtime.Variant{}, fmt.Errorf("VBA file I/O: ANSI decoding: %w", err) }
	if !utf8.ValidString(value) { return runtime.Variant{}, fmt.Errorf("VBA file I/O: ANSI codec returned invalid UTF-8") }
	if !random && len(utf16.Encode([]rune(value))) != length {
		return runtime.Variant{}, fmt.Errorf("VBA file I/O: ANSI codec decoded %d characters from %d Binary bytes", len(utf16.Encode([]rune(value))), length)
	}
	return runtime.String(value), nil
}

// encodeVBAFileArray serializes an allocated homogeneous array in the runtime's
// row-major element order. Bounds are retained by the destination on decode;
// they do not add bytes to this deliberately limited payload representation.
func encodeVBAFileArray(value runtime.Variant) ([]byte, error) {
	return encodeVBAFileArrayWithCodec(value, VBAASCIIFileTextCodec{})
}

func encodeVBAFileArrayWithCodec(value runtime.Variant, codec VBAFileTextCodec) ([]byte, error) {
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
		var part []byte
		var encodeErr error
		if firstKind == runtime.StringKind {
			// Binary-mode top-level array elements are not UDT members, so
			// variable-length Strings are written without Random length prefixes.
			part, encodeErr = encodeVBAFileStringWithCodec(element, false, codec)
		} else {
			part, encodeErr = encodeVBAFileValue(element)
		}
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
	return decodeVBAFileArrayWithCodec(destination, data, VBAASCIIFileTextCodec{})
}

func decodeVBAFileArrayWithCodec(destination runtime.Variant, data []byte, codec VBAFileTextCodec) (runtime.Variant, error) {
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
		if offset > len(data) {
			return runtime.Variant{}, fmt.Errorf("VBA file I/O: short array buffer: consumed %d of %d bytes", offset, len(data))
		}
		var value runtime.Variant
		var consumed int
		var decodeErr error
		if element.Kind() == runtime.StringKind {
			// The destination String's current length determines how many
			// Binary-mode bytes belong to this array element.
			value, decodeErr = decodeVBAFileStringWithCodec(element, data[offset:], false, codec)
			if decodeErr == nil {
				current, _ := element.Text()
				consumed = len(utf16.Encode([]rune(current)))
			}
		} else {
			value, consumed, decodeErr = decodeVBAFileValue(element.Kind(), data[offset:])
		}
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


// encodeVBAFileVariantArrayElements writes a top-level Variant array for
// Binary mode. Unlike a dynamic array embedded in a UDT, a top-level array
// has no dimension descriptor; each element retains its Variant type
// descriptor. Binary Variant strings have no length prefix.
// encodeVBAFileVariantArrayElements writes a top-level Variant array. The
// array has no dimension descriptor; each element retains its own descriptor.
// Random-mode String payloads carry a two-byte length prefix, Binary strings do not.
func encodeVBAFileVariantArrayElements(value runtime.Variant, random bool) ([]byte, error) {
	return encodeVBAFileVariantArrayElementsWithCodec(value, random, VBAASCIIFileTextCodec{})
}

func encodeVBAFileVariantArrayElementsWithCodec(value runtime.Variant, random bool, codec VBAFileTextCodec) ([]byte, error) {
	elements, err := value.Elements()
	if err != nil { return nil, err }
	if len(elements) == 0 { return nil, fmt.Errorf("VBA file I/O: empty arrays cannot be serialized") }
	data := make([]byte, 0)
	for index, element := range elements {
		part, encodeErr := encodeVBAFileVariantWithCodec(element, random, codec)
		if encodeErr != nil { return nil, fmt.Errorf("VBA file I/O: Variant array element %d: %w", index, encodeErr) }
		data = append(data, part...)
	}
	return data, nil
}

// decodeVBAFileVariantArrayInto decodes sequential Variant descriptors and
// payloads while preserving the destination array's bounds.
func decodeVBAFileVariantArrayInto(destination runtime.Variant, data []byte, random bool) (runtime.Variant, error) {
	return decodeVBAFileVariantArrayIntoWithCodec(destination, data, random, VBAASCIIFileTextCodec{})
}

func decodeVBAFileVariantArrayIntoWithCodec(destination runtime.Variant, data []byte, random bool, codec VBAFileTextCodec) (runtime.Variant, error) {
	elements, err := destination.Elements()
	if err != nil { return runtime.Variant{}, err }
	if len(elements) == 0 { return runtime.Variant{}, fmt.Errorf("VBA file I/O: empty arrays cannot be deserialized") }
	updated := destination.Clone()
	offset := 0
	for index, element := range elements {
		if offset >= len(data) { return runtime.Variant{}, fmt.Errorf("VBA file I/O: missing Variant array element %d", index) }
		value, consumed, decodeErr := decodeVBAFileVariantWithCodec(element, data[offset:], random, codec)
		if decodeErr != nil { return runtime.Variant{}, fmt.Errorf("VBA file I/O: Variant array element %d: %w", index, decodeErr) }
		if consumed <= 0 || consumed > len(data)-offset { return runtime.Variant{}, fmt.Errorf("VBA file I/O: invalid Variant array element %d width %d", index, consumed) }
		if setErr := updated.SetElement(index, value); setErr != nil { return runtime.Variant{}, setErr }
		offset += consumed
	}
	return updated, nil
}

// encodeVBAFileDecimal writes the 16-byte MS-OAUT DECIMAL structure used by
// the MS-VBAL Put statement: reserved, scale, sign, Hi32, and Lo64.
// encodeVBAFileDynamicArray writes the Random-mode dynamic-array descriptor
// (rank, then element count and lower bound for each dimension) followed by
// the homogeneous scalar element data.
func encodeVBAFileDynamicArray(value runtime.Variant, elementKind runtime.Kind) ([]byte, error) {
	return encodeVBAFileDynamicArrayWithFixedStringSize(value, elementKind, 0)
}

// encodeVBAFileDynamicArrayWithFixedStringSize writes a dynamic-array
// descriptor followed by homogeneous elements. A non-zero fixedStringSize
// selects String*n elements, which have no per-element length descriptor.
func encodeVBAFileDynamicArrayWithFixedStringSize(value runtime.Variant, elementKind runtime.Kind, fixedStringSize int) ([]byte, error) {
	return encodeVBAFileDynamicArrayWithCodec(value, elementKind, fixedStringSize, VBAASCIIFileTextCodec{})
}

func encodeVBAFileDynamicArrayWithCodec(value runtime.Variant, elementKind runtime.Kind, fixedStringSize int, codec VBAFileTextCodec) ([]byte, error) {
	if fixedStringSize < 0 || fixedStringSize > maxVBAUDTFixedStringLength || (fixedStringSize > 0 && elementKind != runtime.StringKind) {
		return nil, fmt.Errorf("VBA file I/O: invalid fixed String array element width %d for %s", fixedStringSize, elementKind)
	}
	bounds, err := value.ArrayBounds()
	if err != nil {
		return nil, err
	}
	if len(bounds) == 0 || len(bounds) > 60 {
		return nil, fmt.Errorf("VBA file I/O: dynamic array must have between 1 and 60 allocated dimensions")
	}
	variantElements := elementKind == runtime.EmptyKind
	if elementKind != runtime.StringKind && !variantElements {
		if _, err := vbaFileValueSize(elementKind); err != nil {
			return nil, fmt.Errorf("VBA file I/O: unsupported dynamic array element type %s", elementKind)
		}
	}
	elements, err := value.Elements()
	if err != nil {
		return nil, err
	}
	// Validate the complete descriptor before serializing any element. Besides
	// avoiding wasted work for invalid VBA Long bounds, checking the product
	// against the actual element slice prevents integer overflow for high-rank
	// arrays and detects inconsistent array metadata.
	elementCount := uint64(1)
	for i, bound := range bounds {
		if bound.Lower < math.MinInt32 || bound.Lower > math.MaxInt32 ||
			bound.Upper < math.MinInt32 || bound.Upper > math.MaxInt32 {
			return nil, fmt.Errorf("VBA file I/O: dynamic array dimension %d bounds do not fit VBA Long", i+1)
		}
		count := uint64(bound.Upper-bound.Lower) + 1
		if bound.Upper < bound.Lower || count == 0 || count > uint64(^uint32(0)) {
			return nil, fmt.Errorf("VBA file I/O: dynamic array dimension %d has an invalid size", i+1)
		}
		if elementCount > uint64(len(elements))/count {
			return nil, fmt.Errorf("VBA file I/O: dynamic array descriptor element count exceeds allocated elements")
		}
		elementCount *= count
	}
	if elementCount != uint64(len(elements)) {
		return nil, fmt.Errorf("VBA file I/O: dynamic array descriptor describes %d elements, but array contains %d", elementCount, len(elements))
	}
	data := make([]byte, 0)
	for i, element := range elements {
		if !variantElements && element.Kind() != elementKind {
			return nil, fmt.Errorf("VBA file I/O: dynamic array element %d has subtype %s; declared element type is %s", i, element.Kind(), elementKind)
		}
		var part []byte
		switch {
		case variantElements:
			part, err = encodeVBAFileVariantWithCodec(element, true, codec)
		case elementKind == runtime.StringKind && fixedStringSize > 0:
			var textValue string
			textValue, err = element.Text()
			if err == nil {
				part, err = encodeVBAUDTFixedStringWithCodec(textValue, fixedStringSize, codec)
			}
		case elementKind == runtime.StringKind:
			part, err = encodeVBAFileStringWithCodec(element, true, codec)
		default:
			part, err = encodeVBAFileValue(element)
		}
		if err != nil {
			return nil, fmt.Errorf("VBA file I/O: dynamic array element %d: %w", i, err)
		}
		data = append(data, part...)
	}
	descriptor := make([]byte, 2+8*len(bounds))
	binary.LittleEndian.PutUint16(descriptor[:2], uint16(len(bounds)))
	for i, bound := range bounds {
		count := uint32(bound.Upper-bound.Lower) + 1
		offset := 2 + i*8
		binary.LittleEndian.PutUint32(descriptor[offset:offset+4], count)
		binary.LittleEndian.PutUint32(descriptor[offset+4:offset+8], uint32(int32(bound.Lower)))
	}
	return append(descriptor, data...), nil
}

// decodeVBAFileDynamicArray reads the Random-mode descriptor and reconstructs
// the dynamic array's rank, sizes, lower bounds, and homogeneous scalar data.
// Trailing bytes are record padding and are intentionally ignored.
// decodeVBAFileDynamicArray is the Random-record convenience wrapper. The
// consumed-byte-aware form is used when the payload is followed by another
// field in a containing record; this wrapper intentionally tolerates padding.
func decodeVBAFileDynamicArray(elementDefault runtime.Variant, data []byte) (runtime.Variant, error) {
	value, _, err := decodeVBAFileDynamicArrayWithConsumed(elementDefault, data)
	return value, err
}

func decodeVBAFileDynamicArrayWithCodec(elementDefault runtime.Variant, data []byte, codec VBAFileTextCodec) (runtime.Variant, error) {
	value, _, err := decodeVBAFileDynamicArrayWithConsumedAndFixedStringSizeWithCodec(elementDefault, data, 0, codec)
	return value, err
}

func decodeVBAFileDynamicArrayWithConsumed(elementDefault runtime.Variant, data []byte) (runtime.Variant, int, error) {
	return decodeVBAFileDynamicArrayWithConsumedAndFixedStringSize(elementDefault, data, 0)
}

func decodeVBAFileDynamicArrayWithConsumedAndFixedStringSize(elementDefault runtime.Variant, data []byte, fixedStringSize int) (runtime.Variant, int, error) {
	return decodeVBAFileDynamicArrayWithConsumedAndFixedStringSizeWithCodec(elementDefault, data, fixedStringSize, VBAASCIIFileTextCodec{})
}

func decodeVBAFileDynamicArrayWithConsumedAndFixedStringSizeWithCodec(elementDefault runtime.Variant, data []byte, fixedStringSize int, codec VBAFileTextCodec) (runtime.Variant, int, error) {
	elementKind := elementDefault.Kind()
	if fixedStringSize < 0 || fixedStringSize > maxVBAUDTFixedStringLength || (fixedStringSize > 0 && elementKind != runtime.StringKind) {
		return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: invalid fixed String array element width %d for %s", fixedStringSize, elementKind)
	}
	if len(data) < 2 {
		return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: short dynamic array descriptor")
	}
	rank := int(binary.LittleEndian.Uint16(data[:2]))
	if rank < 1 || rank > 60 {
		return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: invalid dynamic array rank %d", rank)
	}
	descriptorSize := 2 + 8*rank
	if len(data) < descriptorSize {
		return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: short dynamic array descriptor: got %d bytes, need %d", len(data), descriptorSize)
	}
	bounds := make([]runtime.ArrayBound, rank)
	for i := 0; i < rank; i++ {
		offset := 2 + i*8
		count := uint64(binary.LittleEndian.Uint32(data[offset : offset+4]))
		lower := int64(int32(binary.LittleEndian.Uint32(data[offset+4 : offset+8])))
		if count == 0 || count > uint64(^uint32(0)) {
			return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: invalid dynamic array dimension %d size %d", i+1, count)
		}
		upper := lower + int64(count) - 1
		if upper > math.MaxInt32 {
			return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: dynamic array dimension %d upper bound overflows VBA Long", i+1)
		}
		bounds[i] = runtime.ArrayBound{Lower: lower, Upper: upper}
	}
	minimumElementSize := 2 // Variant descriptors and Random strings.
	if fixedStringSize > 0 {
		minimumElementSize = fixedStringSize
	} else if elementKind != runtime.StringKind && elementKind != runtime.EmptyKind {
		size, sizeErr := vbaFileValueSize(elementKind)
		if sizeErr != nil {
			return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: unsupported dynamic array element type %s", elementKind)
		}
		minimumElementSize = size
	}
	elementCount := uint64(1)
	for i, bound := range bounds {
		count := uint64(bound.Upper-bound.Lower) + 1
		if count == 0 || elementCount > math.MaxUint64/count {
			return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: dynamic array element count overflows at dimension %d", i+1)
		}
		elementCount *= count
	}
	available := len(data) - descriptorSize
	if elementCount > uint64(available/minimumElementSize) {
		return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: dynamic array payload is too short for %d elements", elementCount)
	}
	array, err := runtime.ArrayWithBounds(bounds, elementDefault)
	if err != nil {
		return runtime.Variant{}, 0, err
	}
	elements, err := array.Elements()
	if err != nil {
		return runtime.Variant{}, 0, err
	}
	offset := descriptorSize
	variantElements := elementKind == runtime.EmptyKind
	for i := range elements {
		if offset > len(data) {
			return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: dynamic array payload ended after %d elements", i)
		}
		var value runtime.Variant
		var consumed int
		var decodeErr error
		switch {
		case variantElements:
			value, consumed, decodeErr = decodeVBAFileVariantWithCodec(runtime.Empty(), data[offset:], true, codec)
		case elementKind == runtime.StringKind && fixedStringSize > 0:
			if len(data)-offset < fixedStringSize {
				decodeErr = fmt.Errorf("short fixed String array element: got %d bytes, need %d", len(data)-offset, fixedStringSize)
			} else {
				value, decodeErr = decodeVBAUDTFixedStringWithCodec(data[offset:offset+fixedStringSize], codec)
				if decodeErr == nil {
					consumed = fixedStringSize
				}
			}
		case elementKind == runtime.StringKind:
			value, decodeErr = decodeVBAFileStringWithCodec(elementDefault, data[offset:], true, codec)
			if decodeErr == nil {
				text, textErr := value.Text()
				if textErr != nil {
					return runtime.Variant{}, 0, textErr
				}
				consumed = 2 + len(utf16.Encode([]rune(text)))
			}
		default:
			value, consumed, decodeErr = decodeVBAFileValue(elementKind, data[offset:])
		}
		if decodeErr != nil {
			return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: dynamic array element %d: %w", i, decodeErr)
		}
		if err := array.SetElement(i, value); err != nil {
			return runtime.Variant{}, 0, err
		}
		offset += consumed
	}
	return array, offset, nil
}

func encodeVBAFileDecimal(value runtime.Variant) ([]byte, error) {
	rational, err := value.DecimalValue()
	if err != nil {
		return nil, err
	}
	scale := -1
	var coefficient *big.Int
	power := big.NewInt(1)
	for candidate := 0; candidate <= 28; candidate++ {
		scaled := new(big.Rat).Mul(rational, new(big.Rat).SetInt(power))
		if scaled.IsInt() {
			scale = candidate
			coefficient = new(big.Int).Set(scaled.Num())
			break
		}
		power.Mul(power, big.NewInt(10))
	}
	if scale < 0 {
		return nil, fmt.Errorf("VBA file I/O: Decimal cannot be represented with a scale from 0 to 28")
	}
	sign := byte(0)
	if coefficient.Sign() < 0 {
		sign = 0x80
		coefficient.Abs(coefficient)
	}
	if coefficient.BitLen() > 96 {
		return nil, fmt.Errorf("VBA file I/O: Decimal coefficient exceeds 96 bits")
	}
	mask := new(big.Int).SetUint64(^uint64(0))
	lo := new(big.Int).And(new(big.Int).Set(coefficient), mask).Uint64()
	hi := new(big.Int).Rsh(new(big.Int).Set(coefficient), 64).Uint64()
	data := make([]byte, 16)
	data[2] = byte(scale)
	data[3] = sign
	binary.LittleEndian.PutUint32(data[4:8], uint32(hi))
	binary.LittleEndian.PutUint64(data[8:16], lo)
	return data, nil
}

// decodeVBAFileDecimal validates and decodes the 16-byte MS-OAUT DECIMAL
// payload into the runtime's exact rational Decimal representation.
func decodeVBAFileDecimal(data []byte) (runtime.Variant, error) {
	if len(data) < 16 {
		return runtime.Variant{}, fmt.Errorf("VBA file I/O: short Decimal payload: got %d bytes, need 16", len(data))
	}
	if data[0] != 0 || data[1] != 0 {
		return runtime.Variant{}, fmt.Errorf("VBA file I/O: invalid Decimal reserved field 0x%04x", binary.LittleEndian.Uint16(data[:2]))
	}
	scale, sign := data[2], data[3]
	if scale > 28 {
		return runtime.Variant{}, fmt.Errorf("VBA file I/O: invalid Decimal scale %d", scale)
	}
	if sign != 0 && sign != 0x80 {
		return runtime.Variant{}, fmt.Errorf("VBA file I/O: invalid Decimal sign 0x%02x", sign)
	}
	hi := binary.LittleEndian.Uint32(data[4:8])
	lo := binary.LittleEndian.Uint64(data[8:16])
	coefficient := new(big.Int).SetUint64(uint64(hi))
	coefficient.Lsh(coefficient, 64)
	coefficient.Or(coefficient, new(big.Int).SetUint64(lo))
	if sign == 0x80 {
		coefficient.Neg(coefficient)
	}
	denominator := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
	return runtime.Decimal(new(big.Rat).SetFrac(coefficient, denominator))
}
