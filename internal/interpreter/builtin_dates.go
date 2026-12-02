package interpreter

import (
	"fmt"
	"strings"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

var vbaDateBase = time.Date(1899, time.December, 30, 0, 0, 0, 0, time.Local)

var vbaWeekdayNames = [...]string{
	"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday",
}

var vbaMonthNames = [...]string{
	"", "January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December",
}

func builtinDateTimeNow(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Now", arguments, 0, 0); err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Date(time.Now()), nil
}

func builtinDateOnly(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Date", arguments, 0, 0); err != nil {
		return runtime.Variant{}, err
	}
	now := time.Now()
	return runtime.Date(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())), nil
}

func builtinTimeOnly(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Time", arguments, 0, 0); err != nil {
		return runtime.Variant{}, err
	}
	now := time.Now()
	return runtime.Date(time.Date(vbaDateBase.Year(), vbaDateBase.Month(), vbaDateBase.Day(),
		now.Hour(), now.Minute(), now.Second(), now.Nanosecond(), now.Location())), nil
}

func builtinDateArgument(name string, value runtime.Variant) (time.Time, error) {
	converted, err := runtime.Convert(value, runtime.DateKind)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s: %w", name, err)
	}
	return converted.Time()
}

func builtinDatePart(name string, part func(time.Time) int) BuiltinFunction {
	return func(arguments []runtime.Variant) (runtime.Variant, error) {
		if err := requireBuiltinArity(name, arguments, 1, 1); err != nil {
			return runtime.Variant{}, err
		}
		date, err := builtinDateArgument(name, arguments[0])
		if err != nil {
			return runtime.Variant{}, err
		}
		return runtime.Long(int32(part(date))), nil
	}
}

func builtinFirstDay(name string, value int64) (time.Weekday, error) {
	// VBA vbUseSystem (0) currently falls back to Sunday because the
	// interpreter has no host-locale settings provider yet.
	if value == 0 {
		value = 1
	}
	if value < 1 || value > 7 {
		return 0, fmt.Errorf("%s: firstdayofweek must be between 0 and 7", name)
	}
	return time.Weekday(value - 1), nil
}

func builtinWeekday(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("Weekday", arguments, 1, 2); err != nil {
		return runtime.Variant{}, err
	}
	date, err := builtinDateArgument("Weekday", arguments[0])
	if err != nil {
		return runtime.Variant{}, err
	}
	first := int64(1)
	if len(arguments) == 2 {
		first, err = builtinIntegerArgument("Weekday", arguments[1])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	firstDay, err := builtinFirstDay("Weekday", first)
	if err != nil {
		return runtime.Variant{}, err
	}
	day := (int(date.Weekday())-int(firstDay)+7)%7 + 1
	return runtime.Long(int32(day)), nil
}

func builtinMonthName(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("MonthName", arguments, 1, 2); err != nil {
		return runtime.Variant{}, err
	}
	month, err := builtinIntegerArgument("MonthName", arguments[0])
	if err != nil {
		return runtime.Variant{}, err
	}
	if month < 1 || month > 12 {
		return runtime.Variant{}, fmt.Errorf("MonthName: month must be between 1 and 12")
	}
	abbreviate := false
	if len(arguments) == 2 {
		value, convErr := runtime.Convert(arguments[1], runtime.BooleanKind)
		if convErr != nil {
			return runtime.Variant{}, convErr
		}
		abbreviate, _ = value.Bool()
	}
	name := vbaMonthNames[month]
	if abbreviate {
		name = name[:3]
	}
	return runtime.String(name), nil
}

func builtinWeekdayName(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("WeekdayName", arguments, 1, 3); err != nil {
		return runtime.Variant{}, err
	}
	weekday, err := builtinIntegerArgument("WeekdayName", arguments[0])
	if err != nil {
		return runtime.Variant{}, err
	}
	if weekday < 1 || weekday > 7 {
		return runtime.Variant{}, fmt.Errorf("WeekdayName: weekday must be between 1 and 7")
	}
	abbreviate := false
	if len(arguments) > 1 {
		value, convErr := runtime.Convert(arguments[1], runtime.BooleanKind)
		if convErr != nil {
			return runtime.Variant{}, convErr
		}
		abbreviate, _ = value.Bool()
	}
	first := int64(1)
	if len(arguments) > 2 {
		first, err = builtinIntegerArgument("WeekdayName", arguments[2])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	firstDay, err := builtinFirstDay("WeekdayName", first)
	if err != nil {
		return runtime.Variant{}, err
	}
	actual := (int(firstDay) + int(weekday) - 1) % 7
	name := vbaWeekdayNames[actual]
	if abbreviate {
		name = name[:3]
	}
	return runtime.String(name), nil
}

func builtinDateSerial(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("DateSerial", arguments, 3, 3); err != nil {
		return runtime.Variant{}, err
	}
	year, err := builtinIntegerArgument("DateSerial", arguments[0])
	if err != nil {
		return runtime.Variant{}, err
	}
	month, err := builtinIntegerArgument("DateSerial", arguments[1])
	if err != nil {
		return runtime.Variant{}, err
	}
	day, err := builtinIntegerArgument("DateSerial", arguments[2])
	if err != nil {
		return runtime.Variant{}, err
	}
	if year >= 0 && year <= 29 {
		year += 2000
	} else if year >= 30 && year <= 99 {
		year += 1900
	}
	if year < 100 || year > 9999 {
		return runtime.Variant{}, fmt.Errorf("DateSerial: year out of range")
	}
	if month < -32768 || month > 32767 || day < -32768 || day > 32767 {
		return runtime.Variant{}, fmt.Errorf("DateSerial: month or day component out of range")
	}
	// time.Date deliberately normalizes out-of-range month/day components,
	// matching DateSerial's calendar rollover behavior.
	result := time.Date(int(year), time.Month(month), int(day), 0, 0, 0, 0, time.Local)
	if result.Year() < 100 || result.Year() > 9999 {
		return runtime.Variant{}, fmt.Errorf("DateSerial: normalized date out of range")
	}
	return runtime.Date(result), nil
}

func builtinTimeSerial(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("TimeSerial", arguments, 3, 3); err != nil {
		return runtime.Variant{}, err
	}
	parts := [3]int64{}
	for i := range arguments {
		value, err := builtinIntegerArgument("TimeSerial", arguments[i])
		if err != nil {
			return runtime.Variant{}, err
		}
		if value < -32768 || value > 32767 {
			return runtime.Variant{}, fmt.Errorf("TimeSerial: component out of range")
		}
		parts[i] = value
	}
	result := time.Date(vbaDateBase.Year(), vbaDateBase.Month(), vbaDateBase.Day(),
		int(parts[0]), int(parts[1]), int(parts[2]), 0, time.Local)
	return runtime.Date(result), nil
}

func builtinDateValue(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("DateValue", arguments, 1, 1); err != nil {
		return runtime.Variant{}, err
	}
	date, err := builtinDateOrTimeArgument("DateValue", arguments[0], nil, true)
	if err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Date(time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, date.Location())), nil
}

func builtinTimeValue(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("TimeValue", arguments, 1, 1); err != nil {
		return runtime.Variant{}, err
	}
	date, err := builtinDateOrTimeArgument("TimeValue", arguments[0], nil, false)
	if err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Date(time.Date(vbaDateBase.Year(), vbaDateBase.Month(), vbaDateBase.Day(),
		date.Hour(), date.Minute(), date.Second(), date.Nanosecond(), date.Location())), nil
}


func builtinDateOrTimeArgument(name string, value runtime.Variant, provider DateParseLocaleProvider, dateOnly bool) (time.Time, error) {
	if value.Kind() != runtime.StringKind { return builtinDateArgument(name, value) }
	text, err := value.Text()
	if err != nil { return time.Time{}, fmt.Errorf("%s: %w", name, err) }
	text = strings.TrimSpace(text)
	if provider == nil { provider = InvariantFormatLocale{} }
	layouts := provider.DateTimeLayouts()
	if dateOnly { layouts = append(append([]string(nil), provider.DateLayouts()...), layouts...) } else { layouts = append(append([]string(nil), provider.TimeLayouts()...), layouts...) }
	for _, layout := range layouts { if layout == "" { continue }; parsed, parseErr := time.ParseInLocation(layout, text, time.Local); if parseErr == nil { return parsed, nil } }
	return time.Time{}, fmt.Errorf("%s: cannot parse date/time %q", name, text)
}

func (c *EvaluationContext) builtinDateValue(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("DateValue", arguments, 1, 1); err != nil { return runtime.Variant{}, err }
	var provider DateParseLocaleProvider
	if value, ok := c.formatLocale.(DateParseLocaleProvider); ok { provider = value }
	date, err := builtinDateOrTimeArgument("DateValue", arguments[0], provider, true)
	if err != nil { return runtime.Variant{}, err }
	return runtime.Date(time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, date.Location())), nil
}

func (c *EvaluationContext) builtinTimeValue(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("TimeValue", arguments, 1, 1); err != nil { return runtime.Variant{}, err }
	var provider DateParseLocaleProvider
	if value, ok := c.formatLocale.(DateParseLocaleProvider); ok { provider = value }
	date, err := builtinDateOrTimeArgument("TimeValue", arguments[0], provider, false)
	if err != nil { return runtime.Variant{}, err }
	return runtime.Date(time.Date(vbaDateBase.Year(), vbaDateBase.Month(), vbaDateBase.Day(), date.Hour(), date.Minute(), date.Second(), date.Nanosecond(), date.Location())), nil
}
