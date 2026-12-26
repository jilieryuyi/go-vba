package interpreter

import (
	"fmt"
	"strings"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type vbaDateInterval string

const (
	intervalYear    vbaDateInterval = "yyyy"
	intervalQuarter vbaDateInterval = "q"
	intervalMonth   vbaDateInterval = "m"
	intervalDayYear vbaDateInterval = "y"
	intervalDay     vbaDateInterval = "d"
	intervalWeekday vbaDateInterval = "w"
	intervalWeek    vbaDateInterval = "ww"
	intervalHour    vbaDateInterval = "h"
	intervalMinute  vbaDateInterval = "n"
	intervalSecond  vbaDateInterval = "s"
)

func parseVBADateInterval(name string, value runtime.Variant) (vbaDateInterval, error) {
	text, err := builtinStringArgument(name, value)
	if err != nil {
		return "", err
	}
	interval := vbaDateInterval(strings.ToLower(strings.TrimSpace(text)))
	switch interval {
	case intervalYear, intervalQuarter, intervalMonth, intervalDayYear,
		intervalDay, intervalWeekday, intervalWeek, intervalHour,
		intervalMinute, intervalSecond:
		return interval, nil
	default:
		return "", fmt.Errorf("%s: unsupported interval %q", name, text)
	}
}

// vbaCivilDate strips host timezone semantics from a VBA Date value. OLE
// Automation dates represent civil date/time fields, not an absolute instant.
func vbaCivilDate(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), value.Hour(),
		value.Minute(), value.Second(), value.Nanosecond(), time.UTC)
}

func validateVBAResultDate(name string, value time.Time) (runtime.Variant, error) {
	if value.Year() < 100 || value.Year() > 9999 {
		return runtime.Variant{}, fmt.Errorf("%s: result date out of range", name)
	}
	return runtime.Date(value), nil
}

func addVBAMonths(date time.Time, months int64) (time.Time, error) {
	if months < -120000 || months > 120000 {
		return time.Time{}, fmt.Errorf("DateAdd: month interval out of range")
	}
	monthIndex := int64(date.Year())*12 + int64(date.Month()-1) + months
	year := monthIndex / 12
	month := monthIndex % 12
	if month < 0 {
		month += 12
		year--
	}
	if year < 100 || year > 9999 {
		return time.Time{}, fmt.Errorf("DateAdd: result date out of range")
	}
	first := time.Date(int(year), time.Month(month+1), 1, date.Hour(), date.Minute(), date.Second(), date.Nanosecond(), date.Location())
	lastDay := time.Date(int(year), time.Month(month+2), 0, 0, 0, 0, 0, date.Location()).Day()
	day := date.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(first.Year(), first.Month(), day, date.Hour(), date.Minute(), date.Second(), date.Nanosecond(), date.Location()), nil
}

func builtinDateAdd(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("DateAdd", arguments, 3, 3); err != nil {
		return runtime.Variant{}, err
	}
	interval, err := parseVBADateInterval("DateAdd", arguments[0])
	if err != nil {
		return runtime.Variant{}, err
	}
	number, err := builtinIntegerArgument("DateAdd", arguments[1])
	if err != nil {
		return runtime.Variant{}, err
	}
	date, err := builtinDateArgument("DateAdd", arguments[2])
	if err != nil {
		return runtime.Variant{}, err
	}
	date = vbaCivilDate(date)
	var result time.Time
	switch interval {
	case intervalYear:
		if number < -9900 || number > 9900 {
			return runtime.Variant{}, fmt.Errorf("DateAdd: year interval out of range")
		}
		result, err = addVBAMonths(date, number*12)
	case intervalQuarter:
		if number < -40000 || number > 40000 {
			return runtime.Variant{}, fmt.Errorf("DateAdd: quarter interval out of range")
		}
		result, err = addVBAMonths(date, number*3)
	case intervalMonth:
		result, err = addVBAMonths(date, number)
	case intervalDayYear, intervalDay, intervalWeekday:
		if number < -3652058 || number > 3652058 {
			return runtime.Variant{}, fmt.Errorf("DateAdd: day interval out of range")
		}
		result = date.AddDate(0, 0, int(number))
	case intervalWeek:
		if number < -521722 || number > 521722 {
			return runtime.Variant{}, fmt.Errorf("DateAdd: week interval out of range")
		}
		result = date.AddDate(0, 0, int(number*7))
	case intervalHour:
		if number < -87649400 || number > 87649400 {
			return runtime.Variant{}, fmt.Errorf("DateAdd: hour interval out of range")
		}
		result = date.AddDate(0, 0, int(number/24)).Add(time.Duration(number%24) * time.Hour)
	case intervalMinute:
		if number < -5258964000 || number > 5258964000 {
			return runtime.Variant{}, fmt.Errorf("DateAdd: minute interval out of range")
		}
		result = date.AddDate(0, 0, int(number/1440)).Add(time.Duration(number%1440) * time.Minute)
	case intervalSecond:
		if number < -315537897600 || number > 315537897600 {
			return runtime.Variant{}, fmt.Errorf("DateAdd: second interval out of range")
		}
		result = date.AddDate(0, 0, int(number/86400)).Add(time.Duration(number%86400) * time.Second)
	}
	if err != nil {
		return runtime.Variant{}, err
	}
	return validateVBAResultDate("DateAdd", result)
}

func dateAtMidnight(date time.Time) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
}

func dateWeekStart(date time.Time, firstDay time.Weekday) time.Time {
	day := (int(date.Weekday()) - int(firstDay) + 7) % 7
	return dateAtMidnight(date).AddDate(0, 0, -day)
}

// floorDiv returns mathematical floor(a/b) for b > 0. Go integer division
// truncates toward zero, which is not suitable for dates before the Unix epoch.
func floorDiv(a, b int64) int64 {
	q, r := a/b, a%b
	if r != 0 && a < 0 {
		q--
	}
	return q
}

func countWeekdayOccurrences(start, end time.Time, weekday time.Weekday) int64 {
	startDay, endDay := dateAtMidnight(start), dateAtMidnight(end)
	if !endDay.After(startDay) {
		return 0
	}
	offset := (int(weekday) - int(startDay.Weekday()) + 7) % 7
	if offset == 0 {
		offset = 7 // DateDiff excludes date1 and includes date2.
	}
	first := startDay.AddDate(0, 0, offset)
	if first.After(endDay) {
		return 0
	}
	days := (endDay.Unix() - first.Unix()) / 86400
	return days/7 + 1
}

func dateTimeBoundary(date time.Time, interval vbaDateInterval) time.Time {
	switch interval {
	case intervalHour:
		return time.Date(date.Year(), date.Month(), date.Day(), date.Hour(), 0, 0, 0, time.UTC)
	case intervalMinute:
		return time.Date(date.Year(), date.Month(), date.Day(), date.Hour(), date.Minute(), 0, 0, time.UTC)
	default:
		return time.Date(date.Year(), date.Month(), date.Day(), date.Hour(), date.Minute(), date.Second(), 0, time.UTC)
	}
}

func vbaFirstWeekStart(year int, firstDay time.Weekday, firstWeek int64) time.Time {
	jan1 := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	weekStart := dateWeekStart(jan1, firstDay)
	switch firstWeek {
	case 2: // vbFirstFourDays: the week containing at least four days in the new year.
		if int(jan1.Sub(weekStart).Hours()/24) > 3 {
			weekStart = weekStart.AddDate(0, 0, 7)
		}
	case 3: // vbFirstFullWeek: the first week begins on or after January 1.
		if weekStart.Before(jan1) {
			weekStart = weekStart.AddDate(0, 0, 7)
		}
	}
	return weekStart
}

func builtinFirstWeek(name string, value int64) (int64, error) {
	// vbUseSystem (0) maps to vbFirstJan1 until host locale settings exist.
	if value == 0 {
		value = 1
	}
	if value < 1 || value > 3 {
		return 0, fmt.Errorf("%s: firstweekofyear must be between 0 and 3", name)
	}
	return value, nil
}

func dateWeekNumber(date time.Time, firstDay time.Weekday, firstWeek int64) int {
	start := vbaFirstWeekStart(date.Year(), firstDay, firstWeek)
	if date.Before(start) {
		previous := vbaFirstWeekStart(date.Year()-1, firstDay, firstWeek)
		return int((dateWeekStart(date, firstDay).Unix()-previous.Unix())/604800) + 1
	}
	next := vbaFirstWeekStart(date.Year()+1, firstDay, firstWeek)
	if !date.Before(next) {
		return int((dateWeekStart(date, firstDay).Unix()-next.Unix())/604800) + 1
	}
	return int((dateWeekStart(date, firstDay).Unix()-dateWeekStart(start, firstDay).Unix())/604800) + 1
}

func builtinDateDiff(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("DateDiff", arguments, 3, 5); err != nil {
		return runtime.Variant{}, err
	}
	interval, err := parseVBADateInterval("DateDiff", arguments[0])
	if err != nil {
		return runtime.Variant{}, err
	}
	date1, err := builtinDateArgument("DateDiff", arguments[1])
	if err != nil {
		return runtime.Variant{}, err
	}
	date2, err := builtinDateArgument("DateDiff", arguments[2])
	if err != nil {
		return runtime.Variant{}, err
	}
	date1, date2 = vbaCivilDate(date1), vbaCivilDate(date2)
	firstDayValue, firstWeekValue := int64(1), int64(1)
	if len(arguments) > 3 {
		firstDayValue, err = builtinIntegerArgument("DateDiff", arguments[3])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	if len(arguments) > 4 {
		firstWeekValue, err = builtinIntegerArgument("DateDiff", arguments[4])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	firstDay, err := builtinFirstDay("DateDiff", firstDayValue)
	if err != nil {
		return runtime.Variant{}, err
	}
	if _, err = builtinFirstWeek("DateDiff", firstWeekValue); err != nil {
		return runtime.Variant{}, err
	}
	var difference int64
	switch interval {
	case intervalYear:
		difference = int64(date2.Year() - date1.Year())
	case intervalQuarter:
		q1 := int64(date1.Year()*4 + (int(date1.Month())-1)/3)
		q2 := int64(date2.Year()*4 + (int(date2.Month())-1)/3)
		difference = q2 - q1
	case intervalMonth:
		difference = int64(date2.Year()*12+int(date2.Month())) - int64(date1.Year()*12+int(date1.Month()))
	case intervalDayYear, intervalDay:
		difference = dateAtMidnight(date2).Unix()/86400 - dateAtMidnight(date1).Unix()/86400
	case intervalWeekday:
		if date2.After(date1) {
			difference = countWeekdayOccurrences(date1, date2, firstDay)
		} else if date1.After(date2) {
			difference = -countWeekdayOccurrences(date2, date1, firstDay)
		}
	case intervalWeek:
		difference = floorDiv(dateWeekStart(date2, firstDay).Unix()/86400, 7) -
			floorDiv(dateWeekStart(date1, firstDay).Unix()/86400, 7)
	case intervalHour:
		difference = dateTimeBoundary(date2, intervalHour).Unix()/3600 - dateTimeBoundary(date1, intervalHour).Unix()/3600
	case intervalMinute:
		difference = dateTimeBoundary(date2, intervalMinute).Unix()/60 - dateTimeBoundary(date1, intervalMinute).Unix()/60
	case intervalSecond:
		difference = dateTimeBoundary(date2, intervalSecond).Unix() - dateTimeBoundary(date1, intervalSecond).Unix()
	}
	if difference < -2147483648 || difference > 2147483647 {
		return runtime.Variant{}, fmt.Errorf("DateDiff: result out of Long range")
	}
	return runtime.Long(int32(difference)), nil
}

func builtinDatePartFunction(arguments []runtime.Variant) (runtime.Variant, error) {
	if err := requireBuiltinArity("DatePart", arguments, 2, 4); err != nil {
		return runtime.Variant{}, err
	}
	interval, err := parseVBADateInterval("DatePart", arguments[0])
	if err != nil {
		return runtime.Variant{}, err
	}
	date, err := builtinDateArgument("DatePart", arguments[1])
	if err != nil {
		return runtime.Variant{}, err
	}
	// VBA Date values carry civil date/time fields. Normalize away the
	// host location before week-boundary comparisons so local offsets cannot
	// shift a date across midnight or into the previous calendar week.
	date = vbaCivilDate(date)
	firstDayValue, firstWeekValue := int64(1), int64(1)
	if len(arguments) > 2 {
		firstDayValue, err = builtinIntegerArgument("DatePart", arguments[2])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	if len(arguments) > 3 {
		firstWeekValue, err = builtinIntegerArgument("DatePart", arguments[3])
		if err != nil {
			return runtime.Variant{}, err
		}
	}
	firstDay, err := builtinFirstDay("DatePart", firstDayValue)
	if err != nil {
		return runtime.Variant{}, err
	}
	firstWeek, err := builtinFirstWeek("DatePart", firstWeekValue)
	if err != nil {
		return runtime.Variant{}, err
	}
	var result int
	switch interval {
	case intervalYear:
		result = date.Year()
	case intervalQuarter:
		result = (int(date.Month())-1)/3 + 1
	case intervalMonth:
		result = int(date.Month())
	case intervalDayYear:
		result = date.YearDay()
	case intervalDay:
		result = date.Day()
	case intervalWeekday:
		result = (int(date.Weekday())-int(firstDay)+7)%7 + 1
	case intervalWeek:
		result = dateWeekNumber(date, firstDay, firstWeek)
	case intervalHour:
		result = date.Hour()
	case intervalMinute:
		result = date.Minute()
	case intervalSecond:
		result = date.Second()
	}
	return runtime.Long(int32(result)), nil
}
