package interpreter

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// formatDateSection supports the common VBA date/time tokens with invariant names.
func formatDateSection(value runtime.Variant, format string) (runtime.Variant, error) {
	return formatDateSectionWithLocale(value, format, nil)
}

// formatDateSectionWithLocale uses optional host-provided month and weekday names.
func formatDateSectionWithLocale(value runtime.Variant, format string, locale FormatLocaleProvider) (runtime.Variant, error) {
	date, err := value.Time()
	if err != nil {
		return runtime.Variant{}, err
	}
	var out strings.Builder
	lowerFormat := strings.ToLower(format)
	use12Hour := containsUnquotedDateToken(lowerFormat, "am/pm") || containsUnquotedDateToken(lowerFormat, "a/p")
	for i := 0; i < len(format); {
		if format[i] == '"' {
			i++
			for i < len(format) {
				if format[i] == '"' {
					if i+1 < len(format) && format[i+1] == '"' {
						out.WriteByte('"')
						i += 2
						continue
					}
					i++
					break
				}
				out.WriteByte(format[i])
				i++
			}
			continue
		}
		if format[i] == '\\' && i+1 < len(format) {
			out.WriteByte(format[i+1])
			i += 2
			continue
		}
		remaining := format[i:]
		lower := strings.ToLower(remaining)
		if strings.HasPrefix(lower, "am/pm") {
			if date.Hour() < 12 {
				out.WriteString(formatMeridiem(locale, true, false))
			} else {
				out.WriteString(formatMeridiem(locale, false, false))
			}
			i += 5
			continue
		}
		if strings.HasPrefix(lower, "a/p") {
			if date.Hour() < 12 {
				out.WriteString(formatMeridiem(locale, true, true))
			} else {
				out.WriteString(formatMeridiem(locale, false, true))
			}
			i += 3
			continue
		}
		ch := format[i]
		if ch != 'd' && ch != 'D' && ch != 'm' && ch != 'M' &&
			ch != 'y' && ch != 'Y' && ch != 'h' && ch != 'H' &&
			ch != 'n' && ch != 'N' && ch != 's' && ch != 'S' {
			if ch == '/' {
				out.WriteString(formatDateSeparator(locale))
			} else if ch == ':' {
				out.WriteString(formatTimeSeparator(locale))
			} else {
				out.WriteByte(ch)
			}
			i++
			continue
		}
		j := i + 1
		for j < len(format) && strings.EqualFold(string(format[j]), string(ch)) {
			j++
		}
		count := j - i
		switch strings.ToLower(format[i:j]) {
		case "d":
			out.WriteString(itoa2(date.Day(), 1))
		case "dd":
			out.WriteString(itoa2(date.Day(), 2))
		case "ddd":
			out.WriteString(formatWeekdayName(date.Weekday(), true, locale))
		case "dddd":
			out.WriteString(formatWeekdayName(date.Weekday(), false, locale))
		case "m":
			if dateMinuteToken(format, i, j) {
				out.WriteString(itoa2(date.Minute(), 1))
			} else {
				out.WriteString(itoa2(int(date.Month()), 1))
			}
		case "mm":
			if dateMinuteToken(format, i, j) {
				out.WriteString(itoa2(date.Minute(), 2))
			} else {
				out.WriteString(itoa2(int(date.Month()), 2))
			}
		case "mmm":
			out.WriteString(formatMonthName(date.Month(), true, locale))
		case "mmmm":
			out.WriteString(formatMonthName(date.Month(), false, locale))
		case "yy":
			out.WriteString(itoa2(date.Year()%100, 2))
		case "yyyy":
			out.WriteString(itoa2(date.Year(), 4))
		case "h":
			out.WriteString(itoa2(formatHour(date.Hour(), use12Hour), 1))
		case "hh":
			out.WriteString(itoa2(formatHour(date.Hour(), use12Hour), 2))
		case "n":
			out.WriteString(itoa2(date.Minute(), 1))
		case "nn":
			out.WriteString(itoa2(date.Minute(), 2))
		case "s":
			out.WriteString(itoa2(date.Second(), 1))
		case "ss":
			out.WriteString(itoa2(date.Second(), 2))
		default:
			// Preserve unsupported token runs literally rather than silently
			// assigning them a potentially incorrect meaning.
			out.WriteString(format[i:j])
		}
		i += count
	}
	return runtime.String(out.String()), nil
}

func dateMinuteToken(format string, start, end int) bool {
	before := strings.ToLower(format[:start])
	after := strings.ToLower(format[end:])
	lastHour := strings.LastIndex(before, "h")
	lastDateToken := strings.LastIndexAny(before, "dy")
	nextSecond := strings.Index(after, "s")
	nextDateToken := strings.IndexAny(after, "dy")
	isClockContext := nextSecond >= 0 && (nextDateToken < 0 || nextSecond < nextDateToken)
	return (lastHour >= 0 && lastHour > lastDateToken) || isClockContext
}

func formatHour(hour int, use12Hour bool) int {
	if !use12Hour {
		return hour
	}
	h := hour % 12
	if h == 0 {
		return 12
	}
	return h
}

func itoa2(value, width int) string {
	result := strconv.Itoa(value)
	for len(result) < width {
		result = "0" + result
	}
	return result
}

func formatDateDefault(value runtime.Variant) (runtime.Variant, error) {
	date, err := value.Time()
	if err != nil {
		return runtime.Variant{}, err
	}
	return runtime.String(date.Format("2006-01-02 15:04:05")), nil
}

func formatMonthName(month time.Month, abbreviated bool, locale FormatLocaleProvider) string {
	if provider, ok := locale.(FormatDateLocaleProvider); ok {
		if name := provider.MonthName(month, abbreviated); name != "" { return name }
	}
	name := month.String()
	if abbreviated && len(name) >= 3 { return name[:3] }
	return name
}

func formatWeekdayName(day time.Weekday, abbreviated bool, locale FormatLocaleProvider) string {
	if provider, ok := locale.(FormatDateLocaleProvider); ok {
		if name := provider.WeekdayName(day, abbreviated); name != "" { return name }
	}
	name := day.String()
	if abbreviated && len(name) >= 3 { return name[:3] }
	return name
}

func formatDateSeparator(locale FormatLocaleProvider) string {
	if provider, ok := locale.(FormatDatePunctuationProvider); ok && provider.DateSeparator() != "" {
		return provider.DateSeparator()
	}
	return "/"
}

func formatTimeSeparator(locale FormatLocaleProvider) string {
	if provider, ok := locale.(FormatDatePunctuationProvider); ok && provider.TimeSeparator() != "" {
		return provider.TimeSeparator()
	}
	return ":"
}

func formatMeridiem(locale FormatLocaleProvider, am, abbreviated bool) string {
	value := "PM"
	if am { value = "AM" }
	if provider, ok := locale.(FormatDatePunctuationProvider); ok {
		if am && provider.AMDesignator() != "" { value = provider.AMDesignator() }
		if !am && provider.PMDesignator() != "" { value = provider.PMDesignator() }
	}
	if abbreviated {
		r, _ := utf8.DecodeRuneInString(value)
		if r != utf8.RuneError { return string(r) }
	}
	return value
}

func containsUnquotedDateToken(format, token string) bool {
	quoted := false
	for i := 0; i < len(format); {
		switch format[i] {
		case '\\':
			i += 2
			if i > len(format) { i = len(format) }
		case '"':
			if quoted && i+1 < len(format) && format[i+1] == '"' {
				i += 2
				continue
			}
			quoted = !quoted
			i++
		default:
			if !quoted && strings.HasPrefix(format[i:], token) {
				return true
			}
			i++
		}
	}
	return false
}
