package runtime

import (
	"math"
	"time"
)

const (
	oaMillisecondsPerDay = 86400000
	oaMinSerial          = -657435.0
	oaMaxSerial          = 2958466.0
)

var oaEpoch = time.Date(1899, time.December, 30, 0, 0, 0, 0, time.UTC)

// DateFromOADate converts an OLE Automation serial into a timezone-neutral
// civil date represented with UTC as a storage convention. The fractional
// part is interpreted as a time of day, including for negative serials.
func DateFromOADate(serial float64) (Variant, error) {
	if math.IsNaN(serial) || math.IsInf(serial, 0) || serial <= oaMinSerial || serial >= oaMaxSerial+1 {
		return Variant{}, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
	}

	// The open lower OA bound is immediately before the first supported
	// civil date. Values within half a millisecond of that bound round to
	// the minimum civil millisecond, rather than carrying the negative
	// fractional day into the following date.
	if serial-oaMinSerial < 0.5/oaMillisecondsPerDay {
		return Date(time.Date(100, time.January, 1, 0, 0, 0, 0, time.UTC)), nil
	}

	day := math.Trunc(serial)
	fraction := math.Abs(serial - day)
	milliseconds := int64(math.Round(fraction * oaMillisecondsPerDay))
	if milliseconds >= oaMillisecondsPerDay {
		day++
		milliseconds = 0
	}

	date := oaEpoch.AddDate(0, 0, int(day)).Add(time.Duration(milliseconds) * time.Millisecond)
	if date.Year() < 100 || date.Year() > 9999 {
		return Variant{}, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
	}
	return Date(date), nil
}

// DateToOADate converts the civil components of a Date to an OLE Automation
// serial. A Date has no timezone semantics; its location is deliberately
// ignored and the wall-clock fields are used as stored.
func DateToOADate(value Variant) (float64, error) {
	date, err := value.Time()
	if err != nil {
		return 0, err
	}
	if date.Year() < 100 || date.Year() > 9999 {
		return 0, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
	}

	civil := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	days := civil.Unix()/86400 - oaEpoch.Unix()/86400
	milliseconds := int64(date.Hour())*3600000 + int64(date.Minute())*60000 +
		int64(date.Second())*1000 + int64(date.Nanosecond())/int64(time.Millisecond)
	fraction := float64(milliseconds) / oaMillisecondsPerDay

	serial := float64(days)
	if days < 0 {
		serial -= fraction
	} else {
		serial += fraction
	}
	if serial < oaMinSerial || serial >= oaMaxSerial+1 {
		return 0, conversionError(ErrNumberOverflow, "Overflow", ErrOverflow)
	}
	return serial, nil
}

func parseCDateText(value string) (Variant, error) {
	// Accept slash-separated dates only when the ordering is unambiguous.
	// VBA date literals commonly use M/D/YYYY; values such as 1/1/1900
	// are unambiguous, while 02/03/2024 must not silently pick a locale.
	var slashDate time.Time
	slashDateFound := false
	for _, layout := range []string{"1/2/2006", "2/1/2006"} {
		parsed, err := time.ParseInLocation(layout, value, time.UTC)
		if err != nil {
			continue
		}
		if slashDateFound && !parsed.Equal(slashDate) {
			return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
		}
		slashDate, slashDateFound = parsed, true
	}
	if slashDateFound {
		return Date(slashDate), nil
	}
	layouts := []string{
		"2006-01-02",
		"2006-01-02 15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02T15:04",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04:05.999999999",
	}
	// VBA/OLE Date values can represent a time without a calendar date.
	// Such values use the OLE epoch date (1899-12-30).
	timeLayouts := []string{"15:04", "15:04:05", "15:04:05.999999999"}
	for _, layout := range timeLayouts {
		if parsed, err := time.ParseInLocation(layout, value, time.UTC); err == nil {
			return Date(time.Date(oaEpoch.Year(), oaEpoch.Month(), oaEpoch.Day(), parsed.Hour(), parsed.Minute(), parsed.Second(), parsed.Nanosecond(), time.UTC)), nil
		}
	}
	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, value, time.UTC); err == nil {
			return Date(parsed), nil
		}
	}
	return Variant{}, conversionError(ErrNumberTypeMismatch, "Type mismatch", ErrTypeMismatch)
}
