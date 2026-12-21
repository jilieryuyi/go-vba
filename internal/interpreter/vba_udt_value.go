package interpreter

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"unicode/utf16"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// EncodeVBAUDTValue encodes a runtime UDT using an explicitly validated
// layout. The UDT's declared type name, when present, must match the layout.
func EncodeVBAUDTValue(layout VBAUDTLayout, value runtime.Variant) ([]byte, error) {
	return EncodeVBAUDTValueWithCodec(layout, value, VBAASCIIFileTextCodec{})
}

// EncodeVBAUDTValueWithCodec encodes a UDT using a host-selected ANSI codec.
func EncodeVBAUDTValueWithCodec(layout VBAUDTLayout, value runtime.Variant, codec VBAFileTextCodec) ([]byte, error) {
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
	if layout.TypeIdentity != "" {
		identity, identityErr := value.UserDefinedTypeIdentity()
		if identityErr != nil {
			return nil, identityErr
		}
		if identity != layout.TypeIdentity {
			return nil, fmt.Errorf("%w: VBA UDT layout %s requires declaration %s, got %s", ErrUDTTypeMismatch, layout.Name, layout.TypeIdentity, identity)
		}
	}
	fields, err := value.Fields()
	if err != nil {
		return nil, err
	}
	return layout.EncodeWithCodec(fields, codec)
}

// DecodeVBAUDTValue decodes one record into a typed runtime UDT value.
func DecodeVBAUDTValue(layout VBAUDTLayout, data []byte) (runtime.Variant, error) {
	return DecodeVBAUDTValueWithCodec(layout, data, VBAASCIIFileTextCodec{})
}

// DecodeVBAUDTValueWithCodec decodes a UDT using a host-selected ANSI codec.
func DecodeVBAUDTValueWithCodec(layout VBAUDTLayout, data []byte, codec VBAFileTextCodec) (runtime.Variant, error) {
	fields, err := layout.DecodeWithCodec(data, codec)
	if err != nil {
		return runtime.Variant{}, err
	}
	return newVBAUDTLayoutValue(layout, fields), nil
}


// PutFileUDTRecord serializes a typed UDT through its explicit layout and
// writes exactly one Random-mode record. The record length must match the
// declared layout size; implicit ABI padding is never guessed.
func (c *EvaluationContext) PutFileUDTRecord(number int, record int64, layout VBAUDTLayout, value runtime.Variant) error {
	// Validate the file and fixed-record contract before encoding caller data.
	// Besides preserving VBA error precedence, this prevents host codecs from
	// running for a write that cannot possibly target a compatible record.
	file := c.openFile(number, "Put")
	if file == nil {
		return fmt.Errorf("%w: Put file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Put"); err != nil {
		return fmt.Errorf("Put file number %d: %w", number, err)
	}
	if file.mode != VBAFileRandom || file.recordLen < 1 {
		return fmt.Errorf("%w: Put UDT requires Random mode and a record length", ErrBadFileMode)
	}
	if layout.Size < 1 {
		return fmt.Errorf("VBA UDT %s: invalid record size %d", layout.Name, layout.Size)
	}
	if file.recordLen != int64(layout.Size) {
		return fmt.Errorf("VBA UDT %s: configured Random record length is %d bytes; layout requires exactly %d", layout.Name, file.recordLen, layout.Size)
	}
	if _, err := randomRecordOffset(record, file.recordLen); err != nil {
		return fmt.Errorf("Put: %w", err)
	}
	data, err := EncodeVBAUDTValueWithCodec(layout, value, c.currentFileTextCodec())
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
	// Validate the destination and fixed record contract before seeking or
	// reading. A malformed target must not consume a record or alter Get's
	// last-read/EOF bookkeeping.
	file := c.openFile(number, "Get")
	if file == nil {
		return runtime.Variant{}, fmt.Errorf("%w: Get file number %d is not open", ErrBadFileNumber, number)
	}
	if err := validateVBAFileOperation(file, "Get"); err != nil {
		return runtime.Variant{}, fmt.Errorf("Get file number %d: %w", number, err)
	}
	if file.mode != VBAFileRandom || file.recordLen < 1 {
		return runtime.Variant{}, fmt.Errorf("%w: Get requires Random mode and a record length", ErrBadFileMode)
	}
	if layout.Size < 1 {
		return runtime.Variant{}, fmt.Errorf("VBA UDT %s: invalid record size %d", layout.Name, layout.Size)
	}
	if file.recordLen != int64(layout.Size) {
		return runtime.Variant{}, fmt.Errorf("VBA UDT %s: configured Random record length is %d bytes; layout requires exactly %d", layout.Name, file.recordLen, layout.Size)
	}
	if _, err := randomRecordOffset(record, file.recordLen); err != nil {
		return runtime.Variant{}, fmt.Errorf("Get: %w", err)
	}
	codec := c.currentFileTextCodec()
	if err := validateVBAUDTDestinationShape(layout, destination); err != nil {
		return runtime.Variant{}, fmt.Errorf("VBA UDT %s: invalid Get destination: %w", layout.Name, err)
	}

	// A complete Random record may still fail UDT decoding (for example, an
	// invalid fixed-string byte sequence). Treat that as a failed typed Get:
	// restore the stream cursor and caller-visible Get bookkeeping rather than
	// consuming a record whose value was never produced.
	originalPosition, err := seekVBAStreamCurrent(file.stream)
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("Get UDT: save stream position: %w", err)
	}
	originalLastLoc := file.lastLoc
	originalIncomplete := file.lastGetIncomplete
	restoreFailedGet := func(cause error) error {
		restoreErr := seekVBAStreamStart(file.stream, originalPosition)
		// Get bookkeeping describes the last completed Get, not the failed
		// typed decode. Restore it even if a broken stream prevents cursor
		// restoration, and surface both failures to the caller.
		file.lastLoc = originalLastLoc
		file.lastGetIncomplete = originalIncomplete
		if restoreErr != nil {
			return fmt.Errorf("%w (also failed to restore stream position %d: %v)", cause, originalPosition, restoreErr)
		}
		return cause
	}

	data, err := c.GetFileRecord(number, record)
	if err != nil {
		return runtime.Variant{}, err
	}
	if len(data) != layout.Size {
		return runtime.Variant{}, restoreFailedGet(fmt.Errorf("VBA UDT %s: Random record has %d bytes; layout requires exactly %d", layout.Name, len(data), layout.Size))
	}
	decoded, err := decodeVBAUDTIntoWithCodec(layout, destination, data, codec)
	if err != nil {
		return runtime.Variant{}, restoreFailedGet(err)
	}
	return decoded, nil
}

// validateVBAUDTDestinationShape checks only the writable destination
// structure. Current scalar/enum/string values are deliberately not encoded:
// Get replaces them with values decoded from the record.
func validateVBAUDTDestinationShape(layout VBAUDTLayout, destination runtime.Variant) error {
	validated, err := validateVBAUDTLayoutSnapshot(layout, make(map[*VBAUDTLayout]bool))
	if err != nil {
		return err
	}
	return validateVBAUDTDestinationShapeSnapshot(validated, destination)
}

func validateVBAUDTDestinationEnum(value runtime.Variant, expectedName, expectedIdentity string) error {
	name, identity, ok := value.EnumType()
	if !ok || identity != expectedIdentity || !strings.EqualFold(name, expectedName) {
		return fmt.Errorf("%w: destination requires Enum %s (%s)", ErrUDTTypeMismatch, expectedName, expectedIdentity)
	}
	return nil
}

func validateVBAUDTDestinationEnumShape(value runtime.Variant, expectedName, expectedIdentity string) error {
	name, identity, isEnum := value.EnumType()
	if expectedIdentity == "" {
		if isEnum {
			return fmt.Errorf("%w: destination unexpectedly carries Enum %s (%s)", ErrUDTTypeMismatch, name, identity)
		}
		return nil
	}
	return validateVBAUDTDestinationEnum(value, expectedName, expectedIdentity)
}

func validateVBAUDTDestinationShapeSnapshot(layout VBAUDTLayout, destination runtime.Variant) error {
	if destination.Kind() != runtime.UserDefinedKind {
		return fmt.Errorf("destination has kind %s, want UserDefined", destination.Kind())
	}
	typeName, err := destination.UserDefinedTypeName()
	if err != nil {
		return err
	}
	if typeName != "" && !strings.EqualFold(typeName, layout.Name) {
		return fmt.Errorf("destination type is %s", typeName)
	}
	if layout.TypeIdentity != "" {
		identity, identityErr := destination.UserDefinedTypeIdentity()
		if identityErr != nil {
			return identityErr
		}
		if identity != layout.TypeIdentity {
			return fmt.Errorf("%w: destination requires declaration %s, got %s", ErrUDTTypeMismatch, layout.TypeIdentity, identity)
		}
	}
	destinationFields, fieldsErr := destination.Fields()
	if fieldsErr != nil {
		return fieldsErr
	}
	if len(destinationFields) != len(layout.Fields) {
		return fmt.Errorf("destination has %d fields, layout requires exactly %d", len(destinationFields), len(layout.Fields))
	}
	for _, field := range layout.Fields {
		current, fieldErr := destination.Field(field.Name)
		if fieldErr != nil {
			return fmt.Errorf("%s: %w", field.Name, fieldErr)
		}
		if field.Nested != nil {
			if fieldErr := validateVBAUDTDestinationShapeSnapshot(*field.Nested, current); fieldErr != nil {
				return fmt.Errorf("%s: %w", field.Name, fieldErr)
			}
			continue
		}
		if field.Kind != runtime.ArrayKind {
			if current.Kind() != field.Kind {
				return fmt.Errorf("%s: destination has kind %s, want %s", field.Name, current.Kind(), field.Kind)
			}
			if field.Kind == runtime.LongKind {
				if err := validateVBAUDTDestinationEnumShape(current, field.EnumTypeName, field.EnumTypeIdentity); err != nil {
					return fmt.Errorf("%s: %w", field.Name, err)
				}
			}
			continue
		}
		if current.Kind() != runtime.ArrayKind {
			return fmt.Errorf("%s: destination has kind %s, want Array", field.Name, current.Kind())
		}
		bounds, boundsErr := current.ArrayBounds()
		if boundsErr != nil {
			return fmt.Errorf("%s: %w", field.Name, boundsErr)
		}
		if len(bounds) != len(field.ArrayBounds) {
			return fmt.Errorf("%s: destination has %d dimensions, layout requires %d", field.Name, len(bounds), len(field.ArrayBounds))
		}
		for dimension, expected := range field.ArrayBounds {
			if bounds[dimension] != expected {
				return fmt.Errorf("%s: destination dimension %d bounds %d To %d do not match layout bounds %d To %d", field.Name, dimension+1, bounds[dimension].Lower, bounds[dimension].Upper, expected.Lower, expected.Upper)
			}
		}
		defaultValue, defaultErr := current.ArrayElementDefault()
		if defaultErr != nil {
			return fmt.Errorf("%s default element: %w", field.Name, defaultErr)
		}
		if field.ArrayElementNested != nil {
			if defaultErr := validateVBAUDTDestinationShapeSnapshot(*field.ArrayElementNested, defaultValue); defaultErr != nil {
				return fmt.Errorf("%s default element: %w", field.Name, defaultErr)
			}
		} else {
			if defaultValue.Kind() != field.ElementKind {
				return fmt.Errorf("%s default element: destination has kind %s, want %s", field.Name, defaultValue.Kind(), field.ElementKind)
			}
			if field.ElementKind == runtime.LongKind {
				if defaultErr := validateVBAUDTDestinationEnumShape(defaultValue, field.ElementEnumTypeName, field.ElementEnumTypeIdentity); defaultErr != nil {
					return fmt.Errorf("%s default element: %w", field.Name, defaultErr)
				}
			}
		}
		elements, elementsErr := current.Elements()
		if elementsErr != nil {
			return fmt.Errorf("%s: %w", field.Name, elementsErr)
		}
		for index, element := range elements {
			if field.ArrayElementNested != nil {
				if elementErr := validateVBAUDTDestinationShapeSnapshot(*field.ArrayElementNested, element); elementErr != nil {
					return fmt.Errorf("%s element %d: %w", field.Name, index, elementErr)
				}
				continue
			}
			if element.Kind() != field.ElementKind {
				return fmt.Errorf("%s element %d: destination has kind %s, want %s", field.Name, index, element.Kind(), field.ElementKind)
			}
			if field.ElementKind == runtime.LongKind {
				if err := validateVBAUDTDestinationEnumShape(element, field.ElementEnumTypeName, field.ElementEnumTypeIdentity); err != nil {
					return fmt.Errorf("%s element %d: %w", field.Name, index, err)
				}
			}
		}
	}
	return nil
}

func decodeVBAUDTInto(layout VBAUDTLayout, destination runtime.Variant, data []byte) (runtime.Variant, error) {
	return decodeVBAUDTIntoWithCodec(layout, destination, data, VBAASCIIFileTextCodec{})
}

func decodeVBAUDTIntoWithCodec(layout VBAUDTLayout, destination runtime.Variant, data []byte, codec VBAFileTextCodec) (runtime.Variant, error) {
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
	if layout.TypeIdentity != "" {
		identity, identityErr := destination.UserDefinedTypeIdentity()
		if identityErr != nil {
			return runtime.Variant{}, identityErr
		}
		if identity != layout.TypeIdentity {
			return runtime.Variant{}, fmt.Errorf("%w: VBA UDT %s destination requires declaration %s, got %s", ErrUDTTypeMismatch, layout.Name, layout.TypeIdentity, identity)
		}
	}
	fields, err := layout.DecodeWithCodec(data, codec)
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
			value, fieldErr = decodeVBAUDTIntoWithCodec(*field.Nested, current, data[field.Offset:field.Offset+field.Size], codec)
			if fieldErr != nil {
				return runtime.Variant{}, fmt.Errorf("VBA UDT %s.%s: %w", layout.Name, field.Name, fieldErr)
			}
		} else if field.ArrayElementNested != nil {
			current, fieldErr := destination.Field(field.Name)
			if fieldErr != nil {
				return runtime.Variant{}, fmt.Errorf("VBA UDT %s.%s: %w", layout.Name, field.Name, fieldErr)
			}
			value, fieldErr = decodeVBAUDTArrayIntoWithCodec(*field.ArrayElementNested, field.ArrayBounds, current, data[field.Offset:field.Offset+field.Size], codec)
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
	return decodeVBAUDTArrayIntoWithCodec(elementLayout, expectedBounds, destination, data, VBAASCIIFileTextCodec{})
}

func decodeVBAUDTArrayIntoWithCodec(elementLayout VBAUDTLayout, expectedBounds []runtime.ArrayBound, destination runtime.Variant, data []byte, codec VBAFileTextCodec) (runtime.Variant, error) {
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
		value, decodeErr := decodeVBAUDTIntoWithCodec(elementLayout, current, data[start:start+elementLayout.Size], codec)
		if decodeErr != nil {
			return runtime.Variant{}, fmt.Errorf("element %d: %w", index, decodeErr)
		}
		if err := updated.SetElement(index, value); err != nil {
			return runtime.Variant{}, fmt.Errorf("element %d: %w", index, err)
		}
	}
	return updated, nil
}

 
// encodeVBAFileUDTArray serializes a fixed, allocated VBA array whose elements
// are UDT values. Array bounds are not written to the file; the declaration
// supplies the shape, while each element uses its registered explicit layout.
func encodeVBAFileUDTArray(layout VBAUDTLayout, array runtime.Variant) ([]byte, error) {
	return encodeVBAFileUDTArrayWithCodec(layout, array, VBAASCIIFileTextCodec{})
}

func encodeVBAFileUDTArrayWithCodec(layout VBAUDTLayout, array runtime.Variant, codec VBAFileTextCodec) ([]byte, error) {
	if array.Kind() != runtime.ArrayKind || !array.IsArrayAllocated() {
		return nil, fmt.Errorf("VBA UDT array %s: expected an allocated array", layout.Name)
	}
	elements, err := array.Elements()
	if err != nil {
		return nil, err
	}
	if len(elements) == 0 || layout.Size < 1 {
		return nil, fmt.Errorf("VBA UDT array %s: empty array or invalid element layout", layout.Name)
	}
	if len(elements) > int(^uint(0)>>1)/layout.Size {
		return nil, fmt.Errorf("VBA UDT array %s: byte length overflows int", layout.Name)
	}
	data := make([]byte, 0, len(elements)*layout.Size)
	for index, element := range elements {
		encoded, encodeErr := EncodeVBAUDTValueWithCodec(layout, element, codec)
		if encodeErr != nil {
			return nil, fmt.Errorf("VBA UDT array %s element %d: %w", layout.Name, index, encodeErr)
		}
		if len(encoded) != layout.Size {
			return nil, fmt.Errorf("VBA UDT array %s element %d: codec emitted %d bytes, layout declares %d", layout.Name, index, len(encoded), layout.Size)
		}
		data = append(data, encoded...)
	}
	return data, nil
}

// decodeVBAFileUDTArrayInto restores each element into its existing typed
// destination. This keeps declaration identity for every array element.
func decodeVBAFileUDTArrayInto(layout VBAUDTLayout, destination runtime.Variant, data []byte) (runtime.Variant, error) {
	return decodeVBAFileUDTArrayIntoWithCodec(layout, destination, data, VBAASCIIFileTextCodec{})
}

func decodeVBAFileUDTArrayIntoWithCodec(layout VBAUDTLayout, destination runtime.Variant, data []byte, codec VBAFileTextCodec) (runtime.Variant, error) {
	if destination.Kind() != runtime.ArrayKind || !destination.IsArrayAllocated() {
		return runtime.Variant{}, fmt.Errorf("VBA UDT array %s: destination must be allocated", layout.Name)
	}
	if layout.Size < 1 || len(data)%layout.Size != 0 {
		return runtime.Variant{}, fmt.Errorf("VBA UDT array %s: payload length %d is not a multiple of element size %d", layout.Name, len(data), layout.Size)
	}
	elements, err := destination.Elements()
	if err != nil {
		return runtime.Variant{}, err
	}
	if len(elements) != len(data)/layout.Size {
		return runtime.Variant{}, fmt.Errorf("VBA UDT array %s: payload contains %d elements; destination contains %d", layout.Name, len(data)/layout.Size, len(elements))
	}
	bounds, err := destination.ArrayBounds()
	if err != nil {
		return runtime.Variant{}, err
	}
	indices := make([]int64, len(bounds))
	for dimension, bound := range bounds {
		if bound.Upper < bound.Lower {
			return runtime.Variant{}, fmt.Errorf("VBA UDT array %s: invalid destination bound %d To %d", layout.Name, bound.Lower, bound.Upper)
		}
		indices[dimension] = bound.Lower
	}
	result := destination.Clone()
	for i, element := range elements {
		start := i * layout.Size
		decoded, decodeErr := decodeVBAUDTIntoWithCodec(layout, element, data[start:start+layout.Size], codec)
		if decodeErr != nil {
			return runtime.Variant{}, fmt.Errorf("VBA UDT array %s element %d: %w", layout.Name, i, decodeErr)
		}
		if err := result.SetArrayAt(indices, decoded); err != nil {
			return runtime.Variant{}, fmt.Errorf("VBA UDT array %s element %d: %w", layout.Name, i, err)
		}
		for dimension := len(bounds)-1; dimension >= 0; dimension-- {
			indices[dimension]++
			if indices[dimension] <= bounds[dimension].Upper {
				break
			}
			indices[dimension] = bounds[dimension].Lower
		}
	}
	return result, nil
}


// encodeVBAFileDynamicUDTArray writes the same rank/bounds descriptor used by
// homogeneous dynamic arrays, followed by fixed-layout UDT element bytes.
func encodeVBAFileDynamicUDTArray(layout VBAUDTLayout, array runtime.Variant) ([]byte, error) {
	return encodeVBAFileDynamicUDTArrayWithCodec(layout, array, VBAASCIIFileTextCodec{})
}

func encodeVBAFileDynamicUDTArrayWithCodec(layout VBAUDTLayout, array runtime.Variant, codec VBAFileTextCodec) ([]byte, error) {
	bounds, err := array.ArrayBounds()
	if err != nil {
		return nil, err
	}
	if len(bounds) == 0 || len(bounds) > 60 {
		return nil, fmt.Errorf("VBA UDT dynamic array: expected 1 to 60 allocated dimensions")
	}
	if layout.Size < 1 {
		return nil, fmt.Errorf("VBA UDT dynamic array %s: invalid element size", layout.Name)
	}
	elements, err := array.Elements()
	if err != nil {
		return nil, err
	}
	if len(elements) == 0 || len(elements) > (int(^uint(0)>>1)-2-8*len(bounds))/layout.Size {
		return nil, fmt.Errorf("VBA UDT dynamic array %s: invalid or overflowing element count", layout.Name)
	}

	descriptor := make([]byte, 2+8*len(bounds))
	binary.LittleEndian.PutUint16(descriptor[:2], uint16(len(bounds)))
	for i, bound := range bounds {
		if bound.Lower < math.MinInt32 || bound.Lower > math.MaxInt32 ||
			bound.Upper < math.MinInt32 || bound.Upper > math.MaxInt32 {
			return nil, fmt.Errorf("VBA UDT dynamic array %s: dimension %d bounds exceed VBA Long", layout.Name, i+1)
		}
		count := bound.Upper - bound.Lower + 1
		if count <= 0 || count > int64(^uint32(0)) {
			return nil, fmt.Errorf("VBA UDT dynamic array %s: invalid dimension %d size", layout.Name, i+1)
		}
		offset := 2 + i*8
		binary.LittleEndian.PutUint32(descriptor[offset:offset+4], uint32(count))
		binary.LittleEndian.PutUint32(descriptor[offset+4:offset+8], uint32(int32(bound.Lower)))
	}

	payload, err := encodeVBAFileUDTArrayWithCodec(layout, array, codec)
	if err != nil {
		return nil, err
	}
	return append(descriptor, payload...), nil
}

// decodeVBAFileDynamicUDTArray reconstructs the dynamic array bounds from the
// record descriptor and merges each element into a value carrying the declared
// UDT identity. The descriptor is interpreter metadata for this supported
// Random-mode representation, not a claim of byte-for-byte Office ABI parity.
func decodeVBAFileDynamicUDTArray(layout VBAUDTLayout, elementDefault runtime.Variant, data []byte) (runtime.Variant, error) {
	return decodeVBAFileDynamicUDTArrayWithCodec(layout, elementDefault, data, VBAASCIIFileTextCodec{})
}

func decodeVBAFileDynamicUDTArrayWithCodec(layout VBAUDTLayout, elementDefault runtime.Variant, data []byte, codec VBAFileTextCodec) (runtime.Variant, error) {
	if len(data) < 2 {
		return runtime.Variant{}, fmt.Errorf("VBA UDT dynamic array: short descriptor")
	}
	rank := int(binary.LittleEndian.Uint16(data[:2]))
	if rank < 1 || rank > 60 {
		return runtime.Variant{}, fmt.Errorf("VBA UDT dynamic array: invalid rank %d", rank)
	}
	descriptorSize := 2 + 8*rank
	if len(data) < descriptorSize {
		return runtime.Variant{}, fmt.Errorf("VBA UDT dynamic array: short descriptor")
	}

	bounds := make([]runtime.ArrayBound, rank)
	for i := 0; i < rank; i++ {
		offset := 2 + i*8
		count := uint64(binary.LittleEndian.Uint32(data[offset : offset+4]))
		lower := int64(int32(binary.LittleEndian.Uint32(data[offset+4 : offset+8])))
		if count == 0 || count > uint64(^uint32(0)) {
			return runtime.Variant{}, fmt.Errorf("VBA UDT dynamic array: invalid dimension %d size", i+1)
		}
		upper := lower + int64(count) - 1
		if upper > math.MaxInt32 {
			return runtime.Variant{}, fmt.Errorf("VBA UDT dynamic array: dimension %d upper bound overflows VBA Long", i+1)
		}
		bounds[i] = runtime.ArrayBound{Lower: lower, Upper: upper}
	}

	payload := data[descriptorSize:]
	if layout.Size < 1 {
		return runtime.Variant{}, fmt.Errorf("VBA UDT dynamic array %s: invalid element size", layout.Name)
	}
	elementCount := uint64(1)
	for dimension, bound := range bounds {
		count := uint64(bound.Upper-bound.Lower) + 1
		if count == 0 || elementCount > uint64(^uint(0)>>1)/count {
			return runtime.Variant{}, fmt.Errorf("VBA UDT dynamic array %s: element count overflows at dimension %d", layout.Name, dimension+1)
		}
		elementCount *= count
	}
	if elementCount > uint64(^uint(0)>>1)/uint64(layout.Size) {
		return runtime.Variant{}, fmt.Errorf("VBA UDT dynamic array %s: payload size overflows", layout.Name)
	}
	expectedPayloadSize := int(elementCount) * layout.Size
	if len(payload) < expectedPayloadSize {
		return runtime.Variant{}, fmt.Errorf("VBA UDT dynamic array %s: payload has %d bytes; need at least %d", layout.Name, len(payload), expectedPayloadSize)
	}
	// Random records can contain trailing padding after the descriptor and
	// typed elements. Only the descriptor-derived payload belongs to the array.
	payload = payload[:expectedPayloadSize]

	array, err := runtime.ArrayWithBounds(bounds, elementDefault)
	if err != nil {
		return runtime.Variant{}, err
	}
	elements, err := array.Elements()
	if err != nil {
		return runtime.Variant{}, err
	}
	if len(elements) != int(elementCount) {
		return runtime.Variant{}, fmt.Errorf("VBA UDT dynamic array %s: descriptor describes %d elements but runtime allocated %d", layout.Name, elementCount, len(elements))
	}
	for i, current := range elements {
		start := i * layout.Size
		value, decodeErr := decodeVBAUDTIntoWithCodec(layout, current, payload[start:start+layout.Size], codec)
		if decodeErr != nil {
			return runtime.Variant{}, fmt.Errorf("VBA UDT dynamic array %s element %d: %w", layout.Name, i, decodeErr)
		}
		if err := array.SetElement(i, value); err != nil {
			return runtime.Variant{}, err
		}
	}
	return array, nil
}


// LSetVBAUDTValue performs the byte-oriented core of VBA LSet for two
// explicitly laid-out UDT declarations. The layouts must have identical
// storage sizes; this conservative contract avoids guessing ABI padding or
// silently truncating a record when the declarations have different sizes.
// Source bytes are interpreted using the destination layout, while the
// destination's declared UDT identity is retained.
func LSetVBAUDTValue(destinationLayout VBAUDTLayout, destination runtime.Variant, sourceLayout VBAUDTLayout, source runtime.Variant) (runtime.Variant, error) {
	if destinationLayout.Size < 1 || sourceLayout.Size < 1 {
		return runtime.Variant{}, fmt.Errorf("VBA LSet: both UDT layouts must have a positive size")
	}
	if destinationLayout.Size != sourceLayout.Size {
		return runtime.Variant{}, fmt.Errorf("VBA LSet: source layout %s is %d bytes; destination layout %s is %d bytes", sourceLayout.Name, sourceLayout.Size, destinationLayout.Name, destinationLayout.Size)
	}
	data, err := EncodeVBAUDTValue(sourceLayout, source)
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("VBA LSet source: %w", err)
	}
	if len(data) != destinationLayout.Size {
		return runtime.Variant{}, fmt.Errorf("VBA LSet: source codec emitted %d bytes; destination requires %d", len(data), destinationLayout.Size)
	}
	return decodeVBAUDTInto(destinationLayout, destination, data)
}


// LSetVBAStringValue applies fixed-length VBA LSet semantics to a String
// destination: the source is left-aligned, truncated to the declared UTF-16
// code-unit length, or padded on the right with U+0020 spaces.
func LSetVBAStringValue(destination, source runtime.Variant, fixedLength int) (runtime.Variant, error) {
	if destination.Kind() != runtime.StringKind || source.Kind() != runtime.StringKind {
		return runtime.Variant{}, fmt.Errorf("VBA LSet: string assignment requires String source and destination")
	}
	if fixedLength < 1 {
		return runtime.Variant{}, fmt.Errorf("VBA LSet: fixed string length must be positive")
	}
	text, err := source.Text()
	if err != nil {
		return runtime.Variant{}, err
	}
	units := utf16.Encode([]rune(text))
	if len(units) > fixedLength {
		units = units[:fixedLength]
	}
	for len(units) < fixedLength {
		units = append(units, uint16(' '))
	}
	return runtime.String(string(utf16.Decode(units))), nil
}


// RSetVBAStringValue applies right-aligned fixed-length VBA String assignment.
// Width and truncation are measured in UTF-16 code units.
func RSetVBAStringValue(destination, source runtime.Variant, fixedLength int) (runtime.Variant, error) {
	if destination.Kind() != runtime.StringKind || source.Kind() != runtime.StringKind {
		return runtime.Variant{}, fmt.Errorf("VBA RSet: string assignment requires String source and destination")
	}
	if fixedLength < 1 {
		return runtime.Variant{}, fmt.Errorf("VBA RSet: fixed string length must be positive")
	}
	text, err := source.Text()
	if err != nil {
		return runtime.Variant{}, err
	}
	units := utf16.Encode([]rune(text))
	if len(units) > fixedLength {
		units = units[len(units)-fixedLength:]
	}
	if len(units) < fixedLength {
		padding := make([]uint16, fixedLength-len(units))
		for i := range padding {
			padding[i] = uint16(' ')
		}
		units = append(padding, units...)
	}
	return runtime.String(string(utf16.Decode(units))), nil
}
