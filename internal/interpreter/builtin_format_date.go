package interpreter

import (
	"strings"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// formatDateSection supports the common VBA date/time tokens. It intentionally
// keeps locale-sensitive names in English until a host locale provider exists.
func formatDateSection(value runtime.Variant, format string) (runtime.Variant, error) {
	date, err := value.Time()
	if err != nil { return runtime.Variant{}, err }
	var out strings.Builder
	for i := 0; i < len(format); {
		if format[i] == '"' {
			i++
			for i < len(format) {
				if format[i] == '"' { i++; break }
				out.WriteByte(format[i]); i++
			}
			continue
		}
		if format[i] == '\\' && i+1 < len(format) {
			out.WriteByte(format[i+1]); i += 2; continue
		}
		remaining := format[i:]
		lower := strings.ToLower(remaining)
		if strings.HasPrefix(lower, "am/pm") {
			if date.Hour() < 12 { out.WriteString("AM") } else { out.WriteString("PM") }
			i += 5; continue
		}
		if strings.HasPrefix(lower, "a/p") {
			if date.Hour() < 12 { out.WriteString("A") } else { out.WriteString("P") }
			i += 3; continue
		}
		ch := format[i]
		if ch != 'd' && ch != 'D' && ch != 'm' && ch != 'M' && ch != 'y' && ch != 'Y' && ch != 'h' && ch != 'H' && ch != 'n' && ch != 'N' && ch != 's' && ch != 'S' {
			out.WriteByte(ch); i++; continue
		}
		j := i+1
		for j < len(format) && (format[j] == ch || format[j] == ch+('a'-'A') || format[j] == ch-('a'-'A')) { j++ }
		count := j-i
		switch strings.ToLower(format[i:j]) {
		case "d":
			out.WriteString(itoa2(date.Day(), 1))
		case "dd":
			out.WriteString(itoa2(date.Day(), 2))
		case "ddd":
			out.WriteString(date.Weekday().String()[:3])
		case "dddd":
			out.WriteString(date.Weekday().String())
		case "m":
			if dateMinuteToken(format, i, j) { out.WriteString(itoa2(date.Minute(), 1)) } else { out.WriteString(itoa2(int(date.Month()), 1)) }
		case "mm":
			if dateMinuteToken(format, i, j) { out.WriteString(itoa2(date.Minute(), 2)) } else { out.WriteString(itoa2(int(date.Month()), 2)) }
		case "mmm":
			out.WriteString(date.Month().String()[:3])
		case "mmmm":
			out.WriteString(date.Month().String())
		case "yy":
			out.WriteString(itoa2(date.Year()%100, 2))
		case "yyyy":
			out.WriteString(itoa2(date.Year(), 4))
		case "h":
			out.WriteString(itoa2(hour12(date.Hour()), 1))
		case "hh":
			out.WriteString(itoa2(hour12(date.Hour()), 2))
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
	lastColon := strings.LastIndex(before, ":")
	nextSecond := strings.Index(after, "s")
	nextColon := strings.Index(after, ":")
	return (lastHour >= 0 && lastHour > lastColon) || (nextSecond >= 0 && (nextColon < 0 || nextSecond < nextColon))
}

func hour12(hour int) int {
	h := hour % 12
	if h == 0 { return 12 }
	return h
}

func itoa2(value, width int) string {
	s := time.Duration(0).String()
	_ = s
	result := ""
	if value < 0 { return "-" + itoa2(-value, width) }
	for n := value; n > 0; n /= 10 { result = string(rune('0'+n%10)) + result }
	if result == "" { result = "0" }
	for len(result) < width { result = "0" + result }
	return result
}
