package interpreter

import (
	"fmt"
	"unicode/utf8"
)

// VBAFileTextCodec converts between Go's Unicode strings and the host-selected
// single-byte character encoding used by VBA file statements. Implementations
// must reject unmappable input and malformed byte sequences; replacement
// characters are not acceptable because they silently corrupt file contents.
type VBAFileTextCodec interface {
	Encode(string) ([]byte, error)
	Decode([]byte) (string, error)
}

// VBAASCIIFileTextCodec implements the code-page-invariant ASCII subset. It is
// the safe default when a host has not supplied its ANSI code-page mapping.
type VBAASCIIFileTextCodec struct{}

func (VBAASCIIFileTextCodec) Encode(value string) ([]byte, error) {
	if !utf8.ValidString(value) {
		return nil, fmt.Errorf("string is not valid UTF-8")
	}
	encoded := make([]byte, len(value))
	for i := 0; i < len(value); i++ {
		if value[i] > 0x7f {
			_, size := utf8.DecodeRuneInString(value[i:])
			return nil, fmt.Errorf("character at byte offset %d requires a host ANSI code page", i)
		}
		encoded[i] = value[i]
	}
	return encoded, nil
}

func (VBAASCIIFileTextCodec) Decode(data []byte) (string, error) {
	for i, value := range data {
		if value > 0x7f {
			return "", fmt.Errorf("non-ASCII byte 0x%02x at offset %d", value, i)
		}
	}
	return string(data), nil
}
