package interpreter

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// VBAFileTextCodec converts between Go's Unicode strings and the host-selected
// external character encoding used by VBA file statements. Implementations
// may use single-byte or multibyte encodings, and must reject unmappable input and malformed byte sequences; replacement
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
			return nil, fmt.Errorf("non-ASCII character at byte offset %d requires a host ANSI code page", i)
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


// VBAWindows1252FileTextCodec is an explicit Windows-1252 adapter for hosts
// whose active ANSI code page is 1252. It is never selected automatically:
// callers must choose it only when the host's code-page policy is known.
type VBAWindows1252FileTextCodec struct{}

var windows1252HighRunes = [32]rune{
	'€', 0, '‚', 'ƒ', '„', '…', '†', '‡',
	'ˆ', '‰', 'Š', '‹', 'Œ', 0, 'Ž', 0,
	0, '‘', '’', '“', '”', '•', '–', '—',
	'˜', '™', 'š', '›', 'œ', 0, 'ž', 'Ÿ',
}

func (VBAWindows1252FileTextCodec) Encode(value string) ([]byte, error) {
	if !utf8.ValidString(value) {
		return nil, fmt.Errorf("string is not valid UTF-8")
	}
	encoded := make([]byte, 0, len(value))
	for _, r := range value {
		switch {
		case r <= 0x7f, r >= 0xa0 && r <= 0xff:
			encoded = append(encoded, byte(r))
		default:
			found := false
			for i, candidate := range windows1252HighRunes {
				if candidate != 0 && candidate == r {
					encoded = append(encoded, byte(0x80+i))
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("character %U is not representable in Windows-1252", r)
			}
		}
	}
	return encoded, nil
}

func (VBAWindows1252FileTextCodec) Decode(data []byte) (string, error) {
	var decoded strings.Builder
	for offset, value := range data {
		if value >= 0x80 && value <= 0x9f {
			r := windows1252HighRunes[int(value-0x80)]
			if r == 0 {
				return "", fmt.Errorf("undefined Windows-1252 byte 0x%02x at offset %d", value, offset)
			}
			decoded.WriteRune(r)
			continue
		}
		decoded.WriteRune(rune(value))
	}
	return decoded.String(), nil
}


// VBAWindows1251FileTextCodec is an explicit Windows-1251 adapter for hosts
// whose active ANSI code page is 1251. It is opt-in and is never inferred from
// the operating system or locale.
type VBAWindows1251FileTextCodec struct{}

var windows1251HighRunes = [128]rune{
	'Ђ', 'Ѓ', '‚', 'ѓ', '„', '…', '†', '‡',
	'€', '‰', 'Љ', '‹', 'Њ', 'Ќ', 'Ћ', 'Џ',
	'ђ', '‘', '’', '“', '”', '•', '–', '—',
	0, '™', 'љ', '›', 'њ', 'ќ', 'ћ', 'џ',
	'\u00a0', 'Ў', 'ў', 'Ј', '¤', 'Ґ', '¦', '§',
	'Ё', '©', 'Є', '«', '¬', '\u00ad', '®', 'Ї',
	'°', '±', 'І', 'і', 'ґ', 'µ', '¶', '·',
	'ё', '№', 'є', '»', 'ј', 'Ѕ', 'ѕ', 'ї',
	'А', 'Б', 'В', 'Г', 'Д', 'Е', 'Ж', 'З',
	'И', 'Й', 'К', 'Л', 'М', 'Н', 'О', 'П',
	'Р', 'С', 'Т', 'У', 'Ф', 'Х', 'Ц', 'Ч',
	'Ш', 'Щ', 'Ъ', 'Ы', 'Ь', 'Э', 'Ю', 'Я',
	'а', 'б', 'в', 'г', 'д', 'е', 'ж', 'з',
	'и', 'й', 'к', 'л', 'м', 'н', 'о', 'п',
	'р', 'с', 'т', 'у', 'ф', 'х', 'ц', 'ч',
	'ш', 'щ', 'ъ', 'ы', 'ь', 'э', 'ю', 'я',
}

func (VBAWindows1251FileTextCodec) Encode(value string) ([]byte, error) {
	if !utf8.ValidString(value) {
		return nil, fmt.Errorf("string is not valid UTF-8")
	}
	encoded := make([]byte, 0, len(value))
	for _, r := range value {
		switch {
		case r <= 0x7f:
			encoded = append(encoded, byte(r))
		default:
			found := false
			for i, candidate := range windows1251HighRunes {
				if candidate != 0 && candidate == r {
					encoded = append(encoded, byte(0x80+i))
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("character %U is not representable in Windows-1251", r)
			}
		}
	}
	return encoded, nil
}

func (VBAWindows1251FileTextCodec) Decode(data []byte) (string, error) {
	var decoded strings.Builder
	for offset, value := range data {
		if value >= 0x80 {
			r := windows1251HighRunes[int(value-0x80)]
			if r == 0 {
				return "", fmt.Errorf("undefined Windows-1251 byte 0x%02x at offset %d", value, offset)
			}
			decoded.WriteRune(r)
			continue
		}
		decoded.WriteRune(rune(value))
	}
	return decoded.String(), nil
}

// VBAWindows1250FileTextCodec is an explicit Windows-1250 (Central European)
// adapter. It is opt-in and is never inferred from the operating system or
// locale; hosts must select it only when their ANSI code-page policy is known.
type VBAWindows1250FileTextCodec struct{}

var windows1250HighRunes = [128]rune{
	'€', 0, '‚', 0, '„', '…', '†', '‡',
	0, '‰', 'Š', '‹', 'Ś', 'Ť', 'Ž', 'Ź',
	0, '‘', '’', '“', '”', '•', '–', '—',
	0, '™', 'š', '›', 'ś', 'ť', 'ž', 'ź',
	'\u00a0', 'ˇ', '˘', 'Ł', '¤', 'Ą', '¦', '§',
	'¨', '©', 'Ş', '«', '¬', '\u00ad', '®', 'Ż',
	'°', '±', '˛', 'ł', '´', 'µ', '¶', '·',
	'¸', 'ą', 'ş', '»', 'Ľ', '˝', 'ľ', 'ż',
	'Ŕ', 'Á', 'Â', 'Ă', 'Ä', 'Ĺ', 'Ć', 'Ç',
	'Č', 'É', 'Ę', 'Ë', 'Ě', 'Í', 'Î', 'Ď',
	'Đ', 'Ń', 'Ň', 'Ó', 'Ô', 'Ő', 'Ö', '×',
	'Ř', 'Ů', 'Ú', 'Ű', 'Ü', 'Ý', 'Ţ', 'ß',
	'ŕ', 'á', 'â', 'ă', 'ä', 'ĺ', 'ć', 'ç',
	'č', 'é', 'ę', 'ë', 'ě', 'í', 'î', 'ď',
	'đ', 'ń', 'ň', 'ó', 'ô', 'ő', 'ö', '÷',
	'ř', 'ů', 'ú', 'ű', 'ü', 'ý', 'ţ', '˙',
}

func (VBAWindows1250FileTextCodec) Encode(value string) ([]byte, error) {
	if !utf8.ValidString(value) {
		return nil, fmt.Errorf("string is not valid UTF-8")
	}
	encoded := make([]byte, 0, len(value))
	for _, r := range value {
		if r <= 0x7f {
			encoded = append(encoded, byte(r))
			continue
		}
		found := false
		for i, candidate := range windows1250HighRunes {
			if candidate != 0 && candidate == r {
				encoded = append(encoded, byte(0x80+i))
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("character %U is not representable in Windows-1250", r)
		}
	}
	return encoded, nil
}

func (VBAWindows1250FileTextCodec) Decode(data []byte) (string, error) {
	var decoded strings.Builder
	for offset, value := range data {
		if value >= 0x80 {
			r := windows1250HighRunes[int(value-0x80)]
			if r == 0 {
				return "", fmt.Errorf("undefined Windows-1250 byte 0x%02x at offset %d", value, offset)
			}
			decoded.WriteRune(r)
			continue
		}
		decoded.WriteRune(rune(value))
	}
	return decoded.String(), nil
}



// Windows single-byte code pages share the ASCII range and map bytes 0x80-0xff
// through a host-selected 128-entry table. A zero table entry denotes an
// undefined byte and is rejected rather than replaced.
func encodeWindowsSingleByte(value, codePage string, high [128]rune) ([]byte, error) {
	if !utf8.ValidString(value) {
		return nil, fmt.Errorf("string is not valid UTF-8")
	}
	encoded := make([]byte, 0, len(value))
	for _, r := range value {
		if r <= 0x7f {
			encoded = append(encoded, byte(r))
			continue
		}
		found := false
		for i, candidate := range high {
			if candidate != 0 && candidate == r {
				encoded = append(encoded, byte(0x80+i))
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("character %U is not representable in Windows-%s", r, codePage)
		}
	}
	return encoded, nil
}

func decodeWindowsSingleByte(data []byte, codePage string, high [128]rune) (string, error) {
	var decoded strings.Builder
	for offset, value := range data {
		if value >= 0x80 {
			r := high[int(value-0x80)]
			if r == 0 {
				return "", fmt.Errorf("undefined Windows-%s byte 0x%02x at offset %d", codePage, value, offset)
			}
			decoded.WriteRune(r)
			continue
		}
		decoded.WriteRune(rune(value))
	}
	return decoded.String(), nil
}

// VBAWindows1253FileTextCodec is an explicit Windows-1253 (Greek) adapter.
// It is opt-in and is never inferred from the process locale.
type VBAWindows1253FileTextCodec struct{}

var windows1253HighRunes = [128]rune{
	'€', 0, '‚', 'ƒ', '„', '…', '†', '‡',
	0, '‰', 0, '‹', 0, 0, 0, 0,
	0, '‘', '’', '“', '”', '•', '–', '—',
	0, '™', 0, '›', 0, 0, 0, 0,
	' ', '΅', 'Ά', '£', '¤', '¥', '¦', '§',
	'¨', '©', 0, '«', '¬', '­', '®', '―',
	'°', '±', '²', '³', '΄', 'µ', '¶', '·',
	'Έ', 'Ή', 'Ί', '»', 'Ό', '½', 'Ύ', 'Ώ',
	'ΐ', 'Α', 'Β', 'Γ', 'Δ', 'Ε', 'Ζ', 'Η',
	'Θ', 'Ι', 'Κ', 'Λ', 'Μ', 'Ν', 'Ξ', 'Ο',
	'Π', 'Ρ', 0, 'Σ', 'Τ', 'Υ', 'Φ', 'Χ',
	'Ψ', 'Ω', 'Ϊ', 'Ϋ', 'ά', 'έ', 'ή', 'ί',
	'ΰ', 'α', 'β', 'γ', 'δ', 'ε', 'ζ', 'η',
	'θ', 'ι', 'κ', 'λ', 'μ', 'ν', 'ξ', 'ο',
	'π', 'ρ', 'ς', 'σ', 'τ', 'υ', 'φ', 'χ',
	'ψ', 'ω', 'ϊ', 'ϋ', 'ό', 'ύ', 'ώ', 0,
}

func (VBAWindows1253FileTextCodec) Encode(value string) ([]byte, error) {
	return encodeWindowsSingleByte(value, "1253", windows1253HighRunes)
}
func (VBAWindows1253FileTextCodec) Decode(data []byte) (string, error) {
	return decodeWindowsSingleByte(data, "1253", windows1253HighRunes)
}

// VBAWindows1254FileTextCodec is an explicit Windows-1254 (Turkish) adapter.
// It is opt-in and is never inferred from the process locale.
type VBAWindows1254FileTextCodec struct{}

var windows1254HighRunes = [128]rune{
	'€', 0, '‚', 'ƒ', '„', '…', '†', '‡',
	'ˆ', '‰', 'Š', '‹', 'Œ', 0, 0, 0,
	0, '‘', '’', '“', '”', '•', '–', '—',
	'˜', '™', 'š', '›', 'œ', 0, 0, 'Ÿ',
	' ', '¡', '¢', '£', '¤', '¥', '¦', '§',
	'¨', '©', 'ª', '«', '¬', '­', '®', '¯',
	'°', '±', '²', '³', '´', 'µ', '¶', '·',
	'¸', '¹', 'º', '»', '¼', '½', '¾', '¿',
	'À', 'Á', 'Â', 'Ã', 'Ä', 'Å', 'Æ', 'Ç',
	'È', 'É', 'Ê', 'Ë', 'Ì', 'Í', 'Î', 'Ï',
	'Ğ', 'Ñ', 'Ò', 'Ó', 'Ô', 'Õ', 'Ö', '×',
	'Ø', 'Ù', 'Ú', 'Û', 'Ü', 'İ', 'Ş', 'ß',
	'à', 'á', 'â', 'ã', 'ä', 'å', 'æ', 'ç',
	'è', 'é', 'ê', 'ë', 'ì', 'í', 'î', 'ï',
	'ğ', 'ñ', 'ò', 'ó', 'ô', 'õ', 'ö', '÷',
	'ø', 'ù', 'ú', 'û', 'ü', 'ı', 'ş', 'ÿ',
}

func (VBAWindows1254FileTextCodec) Encode(value string) ([]byte, error) {
	return encodeWindowsSingleByte(value, "1254", windows1254HighRunes)
}
func (VBAWindows1254FileTextCodec) Decode(data []byte) (string, error) {
	return decodeWindowsSingleByte(data, "1254", windows1254HighRunes)
}

// VBAWindows1257FileTextCodec is an explicit Windows-1257 (Baltic) adapter.
// It is opt-in and is never inferred from the process locale.
type VBAWindows1257FileTextCodec struct{}

var windows1257HighRunes = [128]rune{
	'€', 0, '‚', 0, '„', '…', '†', '‡',
	0, '‰', 0, '‹', 0, '¨', 'ˇ', '¸',
	0, '‘', '’', '“', '”', '•', '–', '—',
	0, '™', 0, '›', 0, '¯', '˛', 0,
	' ', 0, '¢', '£', '¤', 0, '¦', '§',
	'Ø', '©', 'Ŗ', '«', '¬', '­', '®', 'Æ',
	'°', '±', '²', '³', '´', 'µ', '¶', '·',
	'ø', '¹', 'ŗ', '»', '¼', '½', '¾', 'æ',
	'Ą', 'Į', 'Ā', 'Ć', 'Ä', 'Å', 'Ę', 'Ē',
	'Č', 'É', 'Ź', 'Ė', 'Ģ', 'Ķ', 'Ī', 'Ļ',
	'Š', 'Ń', 'Ņ', 'Ó', 'Ō', 'Õ', 'Ö', '×',
	'Ų', 'Ł', 'Ś', 'Ū', 'Ü', 'Ż', 'Ž', 'ß',
	'ą', 'į', 'ā', 'ć', 'ä', 'å', 'ę', 'ē',
	'č', 'é', 'ź', 'ė', 'ģ', 'ķ', 'ī', 'ļ',
	'š', 'ń', 'ņ', 'ó', 'ō', 'õ', 'ö', '÷',
	'ų', 'ł', 'ś', 'ū', 'ü', 'ż', 'ž', '˙',
}

func (VBAWindows1257FileTextCodec) Encode(value string) ([]byte, error) {
	return encodeWindowsSingleByte(value, "1257", windows1257HighRunes)
}
func (VBAWindows1257FileTextCodec) Decode(data []byte) (string, error) {
	return decodeWindowsSingleByte(data, "1257", windows1257HighRunes)
}
