package interpreter

import (
	"encoding/binary"
	"fmt"
	"math"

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
// little-endian widths. Strings, Variant containers, LongPtr, Decimal, UDT,
// and host objects require additional format metadata and are rejected.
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
