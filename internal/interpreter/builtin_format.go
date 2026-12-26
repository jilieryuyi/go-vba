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
func builtinFormat(args []runtime.Variant) (runtime.Variant, error) { return builtinFormatWithLocale(args, InvariantFormatLocale{}) }

func builtinFormatWithLocale(args []runtime.Variant, locale FormatLocaleProvider) (runtime.Variant, error) {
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
		return formatDateSectionWithLocale(args[0], format, locale)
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
	if len(sections) > 4 {
		return runtime.Variant{}, fmt.Errorf("Format: %w", runtime.ErrTypeMismatch)
	}
	section, conditional := selectNumericFormatSection(n, sections)
	section = stripFormatDirectives(section)
	return runtime.String(formatNumericSectionWithLocale(math.Abs(n), n < 0 && !conditional && len(sections) < 2, section, locale)), nil
}

func formatNumericSection(value float64, negative bool, section string) string { return formatNumericSectionWithLocale(value, negative, section, InvariantFormatLocale{}) }

func formatNumericSectionWithLocale(value float64, negative bool, section string, locale FormatLocaleProvider) string {
	if locale == nil { locale = InvariantFormatLocale{} }
	percent := countUnquotedFormatToken(section, '%')
	if percent > 0 {
		value *= math.Pow(100, float64(percent))
	}
	first, last := formatPlaceholderRange(section)
	if first < 0 {
		return unquoteFormatLiterals(section)
	}
	prefix, suffix := formatCurrencyLiteral(section[:first], locale), formatCurrencyLiteral(section[last+1:], locale)
	pattern := section[first : last+1]
	if result, ok := formatScientificPatternWithLocale(value, negative, prefix, suffix, pattern, locale); ok {
		return result
	}
	group := containsUnquotedFormatToken(pattern, ',')
	pattern = removeUnquotedFormatToken(pattern, ',')
	dot := indexUnquotedFormatToken(pattern, '.')
	integerPattern := pattern
	decimalPattern := ""
	if dot >= 0 {
		integerPattern = pattern[:dot]
		decimalPattern = pattern[dot+1:]
	}

	minInt := strings.Count(integerPattern, "0")
	minDec := strings.Count(decimalPattern, "0")
	maxDec := len(decimalPattern)
	if maxDec > 28 {
		maxDec = 28
	}
	// VBA's ordinary numeric Format patterns round midpoint values away
	// from zero. FormatFloat uses ties-to-even, so round at the requested
	// precision before rendering the fixed-point representation.
	scale := math.Pow10(maxDec)
	rounded := value
	if scale > 0 && !math.IsInf(value*scale, 0) {
		rounded = math.Round(value*scale) / scale
	}
	formatted := strconv.FormatFloat(rounded, 'f', maxDec, 64)
	numberParts := strings.SplitN(formatted, ".", 2)
	intPart := numberParts[0]
	for len(intPart) < minInt {
		intPart = "0" + intPart
	}
	if group {
		intPart = groupDigitsWithSeparator(intPart, locale.GroupingSeparator())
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
		result += locale.DecimalSeparator() + decPart
	}
	if negative {
		result = "-" + result
	}
	return prefix + result + suffix
}


// Format punctuation inside quoted or backslash-escaped literals is text,
// not a numeric formatting directive.
func countUnquotedFormatToken(value string, token byte) int {
	count := 0
	quoted := false
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '\\':
			if i+1 < len(value) {
				i++
			}
		case '"':
			if quoted && i+1 < len(value) && value[i+1] == '"' {
				i++
				continue
			}
			quoted = !quoted
		default:
			if !quoted && value[i] == token {
				count++
			}
		}
	}
	return count
}

func containsUnquotedFormatToken(value string, token byte) bool {
	return countUnquotedFormatToken(value, token) > 0
}

func indexUnquotedFormatToken(value string, token byte) int {
	quoted := false
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '\\':
			if i+1 < len(value) {
				i++
			}
		case '"':
			if quoted && i+1 < len(value) && value[i+1] == '"' {
				i++
				continue
			}
			quoted = !quoted
		default:
			if !quoted && value[i] == token {
				return i
			}
		}
	}
	return -1
}

func removeUnquotedFormatToken(value string, token byte) string {
	var out strings.Builder
	quoted := false
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '\\':
			out.WriteByte(value[i])
			if i+1 < len(value) {
				i++
				out.WriteByte(value[i])
			}
		case '"':
			out.WriteByte(value[i])
			if quoted && i+1 < len(value) && value[i+1] == '"' {
				i++
				out.WriteByte(value[i])
			} else {
				quoted = !quoted
			}
		default:
			if quoted || value[i] != token {
				out.WriteByte(value[i])
			}
		}
	}
	return out.String()
}

func groupDigits(value string) string { return groupDigitsWithSeparator(value, ",") }

func groupDigitsWithSeparator(value, separator string) string {
	if separator == "" { return value }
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
		b.WriteString(separator)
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


type numericFormatCondition struct {
	operator string
	value    float64
}

func selectNumericFormatSection(value float64, sections []string) (string, bool) {
	conditional := false
	fallback := ""
	for _, raw := range sections {
		section := strings.TrimSpace(raw)
		condition, rest, ok := leadingFormatCondition(section)
		if !ok {
			if fallback == "" {
				fallback = section
			}
			continue
		}
		conditional = true
		if condition.matches(value) {
			return rest, true
		}
	}
	if conditional {
		return fallback, true
	}
	index := 0
	if value < 0 && len(sections) >= 2 {
		index = 1
	} else if value == 0 && len(sections) >= 3 {
		index = 2
	}
	return sections[index], false
}

func leadingFormatCondition(section string) (numericFormatCondition, string, bool) {
	remaining := strings.TrimSpace(section)
	for strings.HasPrefix(remaining, "[") {
		end := strings.IndexByte(remaining, ']')
		if end < 0 {
			return numericFormatCondition{}, section, false
		}
		body := strings.TrimSpace(remaining[1:end])
		operators := []string{">=", "<=", "<>", ">", "<", "="}
		for _, operator := range operators {
			if strings.HasPrefix(body, operator) {
				n, err := strconv.ParseFloat(strings.TrimSpace(body[len(operator):]), 64)
				if err != nil {
					return numericFormatCondition{}, section, false
				}
				return numericFormatCondition{operator: operator, value: n}, strings.TrimSpace(remaining[end+1:]), true
			}
		}
		if !isFormatColorDirective(body) {
			break
		}
		remaining = strings.TrimSpace(remaining[end+1:])
	}
	return numericFormatCondition{}, section, false
}

func (c numericFormatCondition) matches(value float64) bool {
	switch c.operator {
	case ">=":
		return value >= c.value
	case "<=":
		return value <= c.value
	case "<>":
		return value != c.value
	case ">":
		return value > c.value
	case "<":
		return value < c.value
	case "=":
		return value == c.value
	default:
		return false
	}
}

func stripFormatDirectives(section string) string {
	var out strings.Builder
	quoted := false
	for i := 0; i < len(section); i++ {
		switch section[i] {
		case '\\':
			out.WriteByte(section[i])
			if i+1 < len(section) {
				i++
				out.WriteByte(section[i])
			}
		case '"':
			out.WriteByte(section[i])
			if quoted && i+1 < len(section) && section[i+1] == '"' {
				i++
				out.WriteByte(section[i])
			} else {
				quoted = !quoted
			}
		case '[':
			if !quoted {
				end := strings.IndexByte(section[i+1:], ']')
				if end >= 0 {
					body := strings.TrimSpace(section[i+1 : i+1+end])
					if isFormatColorDirective(body) || isFormatConditionDirective(body) {
						i += end + 1
						continue
					}
				}
			}
			out.WriteByte(section[i])
		default:
			out.WriteByte(section[i])
		}
	}
	return out.String()
}

func isFormatConditionDirective(body string) bool {
	_, _, ok := leadingFormatCondition("[" + body + "]0")
	return ok
}

func isFormatColorDirective(body string) bool {
	lower := strings.ToLower(strings.TrimSpace(body))
	switch lower {
	case "black", "blue", "cyan", "green", "magenta", "red", "white", "yellow":
		return true
	}
	if strings.HasPrefix(lower, "color ") {
		n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(lower, "color ")))
		return err == nil && n >= 1 && n <= 56
	}
	return false
}


// formatScientificPattern handles VBA-style E+/E- exponent placeholders.
func formatScientificPattern(value float64, negative bool, prefix, suffix, pattern string) (string, bool) { return formatScientificPatternWithLocale(value, negative, prefix, suffix, pattern, InvariantFormatLocale{}) }

func formatScientificPatternWithLocale(value float64, negative bool, prefix, suffix, pattern string, locale FormatLocaleProvider) (string, bool) {
	index := indexUnquotedFormatToken(pattern, 'E')
	if index < 0 {
		index = indexUnquotedFormatToken(pattern, 'e')
	}
	if index < 0 {
		return "", false
	}
	mantissaPattern := pattern[:index]
	exponentPattern := pattern[index+1:]
	if len(exponentPattern) == 0 || (exponentPattern[0] != '+' && exponentPattern[0] != '-') {
		return "", false
	}
	exponentDigits := 0
	for i := 1; i < len(exponentPattern); i++ {
		if exponentPattern[i] == '\\' {
			return "", false
		}
		if exponentPattern[i] == '0' || exponentPattern[i] == '#' {
			exponentDigits++
		} else {
			return "", false
		}
	}
	if exponentDigits == 0 {
		return "", false
	}
	decimalPattern := ""
	if dot := indexUnquotedFormatToken(mantissaPattern, '.'); dot >= 0 {
		decimalPattern = mantissaPattern[dot+1:]
	}
	decimals := len(decimalPattern)
	if decimals > 28 {
		decimals = 28
	}
	if value == 0 {
		return prefix + "0" + func() string {
			if decimals == 0 { return "" }
			return locale.DecimalSeparator() + strings.Repeat("0", decimals)
		}() + "E" + exponentPattern[0:1] + strings.Repeat("0", exponentDigits) + suffix, true
	}
	exponent := int(math.Floor(math.Log10(value)))
	mantissaValue := value / math.Pow10(exponent)
	scale := math.Pow10(decimals)
	// Normalize the mantissa before rounding. Directly formatting the original
	// binary float can move decimal midpoint values across the tie boundary.
	// VBA's ordinary scientific formats use ties-to-even; percent-scaled
	// scientific formats retain the established half-up behavior.
	rounding := math.RoundToEven
	if countUnquotedFormatToken(suffix, '%') > 0 {
		rounding = math.Round
	}
	rounded := rounding(mantissaValue*scale) / scale
	if rounded >= 10 {
		exponent++
		rounded = 1
	}
	mantissa := strconv.FormatFloat(rounded, 'f', decimals, 64)
	if strings.Contains(decimalPattern, "#") {
		for strings.HasSuffix(mantissa, "0") && strings.Contains(mantissa, ".") {
			mantissa = strings.TrimSuffix(mantissa, "0")
		}
		if strings.HasSuffix(mantissa, ".") {
			mantissa = strings.TrimSuffix(mantissa, ".")
		}
	}
	mantissa = strings.ReplaceAll(mantissa, ".", locale.DecimalSeparator())
	sign := "+"
	if exponent < 0 {
		sign = "-"
	} else if exponentPattern[0] == '-' {
		sign = ""
	}
	digits := strconv.Itoa(int(math.Abs(float64(exponent))))
	for len(digits) < exponentDigits {
		digits = "0" + digits
	}
	if negative {
		mantissa = "-" + mantissa
	}
	return prefix + mantissa + "E" + sign + digits + suffix, true
}

func formatCurrencyLiteral(value string, locale FormatLocaleProvider) string {
	provider, ok := locale.(FormatCurrencyLocaleProvider)
	if !ok || provider.CurrencySymbol() == "" {
		return unquoteFormatLiterals(value)
	}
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
		case '$':
			if quoted {
				out.WriteByte('$')
			} else {
				out.WriteString(provider.CurrencySymbol())
			}
		default:
			out.WriteByte(value[i])
		}
	}
	return out.String()
}
