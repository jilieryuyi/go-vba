package interpreter

import (
	"encoding/binary"
	"fmt"
	"unicode/utf16"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// vbaVariantTypeDescriptors are the MS-VBAL VarType descriptors used by Put
// and Get when the variable's declared type is Variant. The first descriptor
// byte stores the hexadecimal MS-VBAL descriptor value (for example, Error
// is 0x10 and Boolean is 0x11), followed by a zero high byte.
var vbaVariantTypeDescriptors = map[runtime.Kind]uint16{
	runtime.EmptyKind:    0x0000,
	runtime.NullKind:     0x0001,
	runtime.IntegerKind:  0x0002,
	runtime.LongKind:     0x0003,
	runtime.SingleKind:   0x0004,
	runtime.DoubleKind:   0x0005,
	runtime.CurrencyKind: 0x0006,
	runtime.DateKind:     0x0007,
	runtime.StringKind:   0x0008,
	runtime.ErrorKind:    0x0010,
	runtime.BooleanKind:  0x0011,
	runtime.ByteKind:     0x0012,
	runtime.DecimalKind:  0x0014,
	runtime.LongLongKind: 0x0020,
}

var vbaVariantDescriptorKinds = func() map[uint16]runtime.Kind {
	out := make(map[uint16]runtime.Kind, len(vbaVariantTypeDescriptors))
	for kind, descriptor := range vbaVariantTypeDescriptors {
		out[descriptor] = kind
	}
	return out
}()

// encodeVBAFileVariant writes the two-byte VarType descriptor required for a
// scalar variable declared As Variant, followed by the subtype's ordinary file
// data. Arrays are serialized by the array path: Put permits a Variant array
// variable, but not a scalar Variant whose current value is an array. Object,
// UDT and unsupported scalar payloads remain explicitly rejected.
func encodeVBAFileVariant(value runtime.Variant, random bool) ([]byte, error) {
	return encodeVBAFileVariantWithCodec(value, random, VBAASCIIFileTextCodec{})
}

func encodeVBAFileVariantWithCodec(value runtime.Variant, random bool, codec VBAFileTextCodec) ([]byte, error) {
	descriptor, ok := vbaVariantTypeDescriptors[value.Kind()]
	if !ok {
		return nil, fmt.Errorf("VBA file I/O: unsupported Variant subtype %s", value.Kind())
	}
	var payload []byte
	var err error
	switch value.Kind() {
	case runtime.EmptyKind, runtime.NullKind:
		payload = nil
	case runtime.StringKind:
		payload, err = encodeVBAFileStringWithCodec(value, random, codec)
	default:
		payload, err = encodeVBAFileValue(value)
	}
	if err != nil {
		return nil, err
	}
	data := make([]byte, 2+len(payload))
	binary.LittleEndian.PutUint16(data[:2], descriptor)
	copy(data[2:], payload)
	return data, nil
}

// decodeVBAFileVariant reads a declared-Variant value. Variant String payloads
// follow the mode-specific MS-VBAL table: Random has a 16-bit length prefix,
// while Binary omits it.
func decodeVBAFileVariant(destination runtime.Variant, data []byte, random bool) (runtime.Variant, int, error) {
	return decodeVBAFileVariantWithCodec(destination, data, random, VBAASCIIFileTextCodec{})
}

func decodeVBAFileVariantWithCodec(destination runtime.Variant, data []byte, random bool, codec VBAFileTextCodec) (runtime.Variant, int, error) {
	if len(data) < 2 {
		return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: short Variant type descriptor")
	}
	descriptor := binary.LittleEndian.Uint16(data[:2])
	kind, ok := vbaVariantDescriptorKinds[descriptor]
	if !ok {
		return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: unknown Variant type descriptor 0x%04x", descriptor)
	}
	payload := data[2:]
	switch kind {
	case runtime.EmptyKind:
		return runtime.Empty(), 2, nil
	case runtime.NullKind:
		return runtime.Null(), 2, nil
	case runtime.StringKind:
		stringDestination := destination
		if random {
			stringDestination = runtime.String("")
		} else if destination.Kind() != runtime.StringKind {
			return runtime.Variant{}, 0, fmt.Errorf("VBA file I/O: Binary Variant String Get requires a String destination to determine the payload width")
		}
		value, err := decodeVBAFileStringWithCodec(stringDestination, payload, random, codec)
		if err != nil {
			return runtime.Variant{}, 0, err
		}
		text, _ := value.Text()
		consumed := 2 + len(utf16.Encode([]rune(text)))
		if random {
			consumed += 2
		}
		return value, consumed, nil
	default:
		value, consumed, err := decodeVBAFileValue(kind, payload)
		if err != nil {
			return runtime.Variant{}, 0, err
		}
		return value, 2 + consumed, nil
	}
}
