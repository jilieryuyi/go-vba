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


// SetFileTextCodec selects the host ANSI/code-page mapping used by VBA file
// statements. Configure it before executing file I/O; nil is rejected so a
// missing host policy cannot silently fall back to lossy conversion.
func (c *EvaluationContext) SetFileTextCodec(codec VBAFileTextCodec) error {
	if c == nil {
		return fmt.Errorf("VBA file I/O: evaluation context is nil")
	}
	if err := c.ensureOpen(); err != nil {
		return err
	}
	if codec == nil {
		return fmt.Errorf("VBA file I/O: text codec is nil")
	}
	c.fileTextCodecMu.Lock()
	c.fileTextCodec = codec
	c.fileTextCodecMu.Unlock()
	return nil
}

func (c *EvaluationContext) currentFileTextCodec() VBAFileTextCodec {
	if c == nil {
		return VBAASCIIFileTextCodec{}
	}
	c.fileTextCodecMu.RLock()
	codec := c.fileTextCodec
	c.fileTextCodecMu.RUnlock()
	if codec == nil {
		return VBAASCIIFileTextCodec{}
	}
	return codec
}
