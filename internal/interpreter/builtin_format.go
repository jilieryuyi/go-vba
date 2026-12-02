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
		if len(args) == 1 { return runtime.Convert(args[0], runtime.StringKind) }
		format, err := builtinStringArgument("Format", args[1])
		if err != nil { return runtime.Variant{}, err }
		if format == "" { return runtime.Convert(args[0], runtime.StringKind) }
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
		result, err := runtime.Convert(args[0], runtime.StringKind)
		if err != nil { return runtime.Variant{}, err }
		return result, nil
	}
	format, err := builtinStringArgument("Format", args[1])
	if err != nil { return runtime.Variant{}, err }
	if format == "" {
		result, err := runtime.Convert(args[0], runtime.StringKind)
		if err != nil { return runtime.Variant{}, err }
		return result, nil
	}
	sections := strings.Split(format, ";")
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
	if percent > 0 { value *= math.Pow(100, float64(percent)) }
	first := strings.IndexAny(section, "0#")
	last := strings.LastIndexAny(section, "0#")
	if first < 0 { return section }
	prefix, suffix := section[:first], section[last+1:]
	pattern := section[first:last+1]
	group := strings.Contains(pattern, ",")
	pattern = strings.ReplaceAll(pattern, ",", "")
	parts := strings.SplitN(pattern, ".", 2)
	integerPattern := parts[0]
	decimalPattern := ""
	if len(parts) == 2 { decimalPattern = parts[1] }
	minInt := strings.Count(integerPattern, "0")
	minDec := strings.Count(decimalPattern, "0")
	maxDec := len(decimalPattern)
	if maxDec > 28 { maxDec = 28 }
	formatted := strconv.FormatFloat(value, 'f', maxDec, 64)
	numberParts := strings.SplitN(formatted, ".", 2)
	intPart := numberParts[0]
	for len(intPart) < minInt { intPart = "0" + intPart }
	if group { intPart = groupDigits(intPart) }
	decPart := ""
	if len(numberParts) == 2 { decPart = numberParts[1] }
	for len(decPart) > minDec && len(decPart) > 0 && decPart[len(decPart)-1] == '0' {
		decPart = decPart[:len(decPart)-1]
	}
	if len(decPart) < minDec { decPart += strings.Repeat("0", minDec-len(decPart)) }
	result := intPart
	if decPart != "" { result += "." + decPart }
	if negative { result = "-" + result }
	return prefix + result + suffix
}

func groupDigits(value string) string {
	if len(value) <= 3 { return value }
	var b strings.Builder
	first := len(value) % 3
	if first == 0 { first = 3 }
	b.WriteString(value[:first])
	for i := first; i < len(value); i += 3 {
		b.WriteByte(',')
		b.WriteString(value[i:i+3])
	}
	return b.String()
}
