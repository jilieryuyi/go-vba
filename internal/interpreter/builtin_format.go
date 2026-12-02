package interpreter

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// builtinFormat implements a deliberately bounded, locale-invariant subset of
// VBA Format: numeric placeholders (0/#), decimal places, grouping, percent,
// and positive/negative/zero sections. Locale policy belongs to the host layer.
func builtinFormat(args []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Format", args, 1, 2); err != nil {
		return runtime.Variant{}, err
	}
	if args[0].Kind() == runtime.NullKind {
		return runtime.Null(), nil
	}
	if args[0].Kind() == runtime.DateKind {
		if len(args) == 1 {
			return formatDateDefault(args[0])
		}
		format, err := builtinStringArgument("Format", args[1])
		if err != nil {
			return runtime.Variant{}, err
		}
		if format == "" {
			return formatDateDefault(args[0])
		}
		return formatDateSection(args[0], format)
	}
	value, err := runtime.Convert(args[0], runtime.DoubleKind)
	if err != nil {
		return runtime.Variant{}, fmt.Errorf("Format: %w", err)
	}
	n, err := value.Float64()
	if err != nil {
		return runtime.Variant{}, err
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return runtime.Variant{}, fmt.Errorf("Format: %w", runtime.ErrTypeMismatch)
	}
	if len(args) == 1 {
		return runtime.Convert(args[0], runtime.StringKind)
	}
	format, err := builtinStringArgument("Format", args[1])
	if err != nil {
		return runtime.Variant{}, err
	}
	if format == "" {
		return runtime.Convert(args[0], runtime.StringKind)
	}
	sections := splitFormatSections(format)
	if len(sections) > 3 {
		return runtime.Variant{}, fmt.Errorf("Format: %w", runtime.ErrTypeMismatch)
	}
	section := sections[0]
	abs := math.Abs(n)
	if n < 0 && len(sections) >= 2 {
		section = sections[1]
	} else if n == 0 && len(sections) == 3 {
		section = sections[2]
	}
	return runtime.String(formatNumericSection(abs, n < 0 && len(sections) < 2, section)), nil
}

func formatNumericSection(value float64, negative bool, section string) string {
	percent := strings.Count(section, "%")
	if percent > 0 {
		value *= math.Pow(100, float64(percent))
	}
	first, last := formatPlaceholderRange(section)
	if first < 0 {
		return section
	}
	prefix, suffix := unquoteFormatLiterals(section[:first]), unquoteFormatLiterals(section[last+1:])
	pattern := section[first : last+1]
	group := strings.Contains(pattern, ",")
	pattern = strings.ReplaceAll(pattern, ",", "")
	parts := strings.SplitN(pattern, ".", 2)
	integerPattern := parts[0]
	decimalPattern := ""
	if len(parts) == 2 {
		decimalPattern = parts[1]
	}
	minInt := strings.Count(integerPattern, "0")
	minDec := strings.Count(decimalPattern, "0")
	maxDec := len(decimalPattern)
	if maxDec > 28 {
		maxDec = 28
	}
	formatted := strconv.FormatFloat(value, 'f', maxDec, 64)
	numberParts := strings.SplitN(formatted, ".", 2)
	intPart := numberParts[0]
	for len(intPart) < minInt {
		intPart = "0" + intPart
	}
	if group {
		intPart = groupDigits(intPart)
	}
	decPart := ""
	if len(numberParts) == 2 {
		decPart = numberParts[1]
	}
	for len(decPart) > minDec && len(decPart) > 0 && decPart[len(decPart)-1] == '0' {
		decPart = decPart[:len(decPart)-1]
	}
	if len(decPart) < minDec {
		decPart += strings.Repeat("0", minDec-len(decPart))
	}
	result := intPart
	if decPart != "" {
		result += "." + decPart
	}
	if negative {
		result = "-" + result
	}
	return prefix + result + suffix
}

func groupDigits(value string) string {
	if len(value) <= 3 {
		return value
	}
	var b strings.Builder
	first := len(value) % 3
	if first == 0 {
		first = 3
	}
	b.WriteString(value[:first])
	for i := first; i < len(value); i += 3 {
		b.WriteByte(',')
		b.WriteString(value[i : i+3])
	}
	return b.String()
}


// splitFormatSections separates VBA Format sections without splitting quoted
// literals or escaped semicolons. A semicolon is structural only outside a
// quoted literal and when it is not escaped with a backslash.
func splitFormatSections(format string) []string {
	sections := make([]string, 0, 3)
	start := 0
	quoted := false
	for i := 0; i < len(format); i++ {
		switch format[i] {
		case '\\':
			if i+1 < len(format) {
				i++
			}
		case '"':
			if quoted && i+1 < len(format) && format[i+1] == '"' {
				i++
				continue
			}
			quoted = !quoted
		case ';':
			if !quoted {
				sections = append(sections, format[start:i])
				start = i + 1
			}
		}
	}
	sections = append(sections, format[start:])
	return sections
}

// unquoteFormatLiterals removes VBA literal delimiters while preserving
// doubled quotes and backslash-escaped characters.
func unquoteFormatLiterals(value string) string {
	var out strings.Builder
	quoted := false
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '\\':
			if i+1 < len(value) {
				i++
				out.WriteByte(value[i])
			} else {
				out.WriteByte(value[i])
			}
		case '"':
			if quoted && i+1 < len(value) && value[i+1] == '"' {
				out.WriteByte('"')
				i++
				continue
			}
			quoted = !quoted
		default:
			out.WriteByte(value[i])
		}
	}
	return out.String()
}


// formatPlaceholderRange locates numeric placeholders outside quoted and
// escaped literals so digits in a prefix/suffix are never treated as digits
// in the numeric pattern.
func formatPlaceholderRange(section string) (int, int) {
	first, last := -1, -1
	quoted := false
	for i := 0; i < len(section); i++ {
		switch section[i] {
		case '\\':
			if i+1 < len(section) {
				i++
			}
		case '"':
			if quoted && i+1 < len(section) && section[i+1] == '"' {
				i++
				continue
			}
			quoted = !quoted
		case '0', '#':
			if !quoted {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
	}
	return first, last
}
