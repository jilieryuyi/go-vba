package interpreter

import (
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
	"time"
)

// Source: builtin_date_arithmetic_test.go
func TestVBADateAddBuiltins(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cases := []struct {
		expression string
		year       int
		month      time.Month
		day        int
		hour       int
	}{
		{"DateAdd(\"m\", 1, DateSerial(2024, 1, 31))", 2024, time.February, 29, 0},
		{"DateAdd(\"yyyy\", 1, DateSerial(2024, 2, 29))", 2025, time.February, 28, 0},
		{"DateAdd(\"q\", 1, DateSerial(2024, 1, 31))", 2024, time.April, 30, 0},
		{"DateAdd(\"d\", 1, DateSerial(2024, 12, 31))", 2025, time.January, 1, 0},
		{"DateAdd(\"ww\", 2, DateSerial(2024, 1, 1))", 2024, time.January, 15, 0},
		{"DateAdd(\"h\", 2, TimeSerial(22, 0, 0))", 1899, time.December, 31, 0},
	}
	for _, test := range cases {
		got := evaluateDateBuiltin(t, ctx, test.expression)
		if got.Year() != test.year || got.Month() != test.month || got.Day() != test.day || got.Hour() != test.hour {
			t.Errorf("%s = %v, want %04d-%02d-%02d %02d:00", test.expression, got, test.year, test.month, test.day, test.hour)
		}
	}
}

func TestVBADateDiffBuiltins(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cases := []struct {
		expression string
		want       int64
	}{
		{`DateDiff("yyyy", DateSerial(2023, 12, 31), DateSerial(2024, 1, 1))`, 1},
		{`DateDiff("q", DateSerial(2024, 3, 31), DateSerial(2024, 4, 1))`, 1},
		{`DateDiff("m", DateSerial(2024, 1, 31), DateSerial(2024, 2, 1))`, 1},
		{`DateDiff("d", DateSerial(2024, 1, 1), DateSerial(2024, 1, 31))`, 30},
		{`DateDiff("ww", DateSerial(2024, 3, 3), DateSerial(2024, 3, 4), 2)`, 1},
		{`DateDiff("w", DateSerial(2024, 3, 3), DateSerial(2024, 3, 4), 2)`, 1},
		{`DateDiff("w", DateSerial(2024, 3, 4), DateSerial(2024, 3, 3), 2)`, -1},
		{`DateDiff("w", DateSerial(2024, 3, 4), DateSerial(2024, 3, 10), 2)`, 0},
		{`DateDiff("h", TimeSerial(10, 59, 0), TimeSerial(12, 0, 0))`, 2},
		{`DateDiff("n", TimeSerial(10, 59, 0), TimeSerial(11, 1, 0))`, 2},
		{`DateDiff("s", TimeSerial(10, 0, 0), TimeSerial(10, 0, 5))`, 5},
		{`DateDiff("d", DateSerial(2024, 1, 31), DateSerial(2024, 1, 1))`, -30},
		{`DateDiff("ww", DateSerial(1899, 12, 30), DateSerial(1899, 12, 31))`, 1},
		{`DateDiff("ww", DateSerial(1899, 12, 31), DateSerial(1900, 1, 1))`, 0},
	}
	for _, test := range cases {
		if got := evaluateNumberBuiltin(t, ctx, test.expression); got != test.want {
			t.Errorf("%s = %d, want %d", test.expression, got, test.want)
		}
	}
}

func TestVBADatePartBuiltins(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cases := []struct {
		expression string
		want       int64
	}{
		{`DatePart("yyyy", DateSerial(2024, 2, 29))`, 2024},
		{`DatePart("q", DateSerial(2024, 5, 1))`, 2},
		{`DatePart("m", DateSerial(2024, 5, 1))`, 5},
		{`DatePart("y", DateSerial(2024, 12, 31))`, 366},
		{`DatePart("d", DateSerial(2024, 5, 1))`, 1},
		{`DatePart("w", DateSerial(2024, 3, 3), 2)`, 7},
		{`DatePart("ww", DateSerial(2024, 1, 1), 2, 2)`, 1},
		{`DatePart("ww", DateSerial(2025, 1, 1), 2, 2)`, 1},
		{`DatePart("ww", DateSerial(2025, 1, 1), 2, 3)`, 53},
		{`DatePart("h", TimeSerial(13, 14, 15))`, 13},
		{`DatePart("n", TimeSerial(13, 14, 15))`, 14},
		{`DatePart("s", TimeSerial(13, 14, 15))`, 15},
	}
	for _, test := range cases {
		if got := evaluateNumberBuiltin(t, ctx, test.expression); got != test.want {
			t.Errorf("%s = %d, want %d", test.expression, got, test.want)
		}
	}
}

func TestVBADatePartWeekUsesCivilDateAcrossTimeZones(t *testing.T) {
	// The same VBA civil date must produce the same week number regardless
	// of the host offset carried by the Go time.Time value.
	local := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.FixedZone("UTC+08", 8*60*60))
	got, err := builtinDatePartFunction([]runtime.Variant{
		runtime.String("ww"), runtime.Date(local), runtime.Long(2), runtime.Long(2),
	})
	if err != nil {
		t.Fatalf("DatePart with local-zone date: %v", err)
	}
	week, _ := got.Int64()
	if week != 1 {
		t.Fatalf("DatePart(ww, 2024-01-01, vbMonday, vbFirstFourDays) = %d, want 1", week)
	}
}

func TestVBADateArithmeticRejectsInvalidIntervalsAndOptions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	tests := []struct {
		name string
		args []runtime.Variant
	}{
		{name: "DateAdd", args: []runtime.Variant{runtime.String("invalid"), runtime.Long(1), runtime.Date(time.Now())}},
		{name: "DateDiff", args: []runtime.Variant{runtime.String("invalid"), runtime.Date(time.Now()), runtime.Date(time.Now())}},
		{name: "DateDiff", args: []runtime.Variant{runtime.String("d"), runtime.Date(time.Now()), runtime.Date(time.Now()), runtime.Long(8)}},
		{name: "DateDiff", args: []runtime.Variant{runtime.String("d"), runtime.Date(time.Now()), runtime.Date(time.Now()), runtime.Long(1), runtime.Long(4)}},
		{name: "DatePart", args: []runtime.Variant{runtime.String("invalid"), runtime.Date(time.Now())}},
		{name: "DatePart", args: []runtime.Variant{runtime.String("ww"), runtime.Date(time.Now()), runtime.Long(1), runtime.Long(4)}},
	}
	for _, test := range tests {
		function := ctx.builtinFunctions[normalizeIdentifier(test.name)]
		if function == nil {
			t.Fatalf("missing built-in %s", test.name)
		}
		if _, err := function(test.args); err == nil {
			t.Errorf("%s: expected validation error", test.name)
		}
	}
}

func TestVBADateArithmeticIgnoresHostDSTTransitions(t *testing.T) {
	location, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skipf("timezone database unavailable: %v", err)
	}
	start := time.Date(2024, time.March, 10, 1, 30, 0, 0, location)
	end := time.Date(2024, time.March, 10, 3, 30, 0, 0, location)

	added, err := builtinDateAdd([]runtime.Variant{
		runtime.String("h"), runtime.Long(1), runtime.Date(start),
	})
	if err != nil {
		t.Fatalf("DateAdd across DST: %v", err)
	}
	addedTime, _ := added.Time()
	if addedTime.Year() != 2024 || addedTime.Month() != time.March ||
		addedTime.Day() != 10 || addedTime.Hour() != 2 || addedTime.Minute() != 30 {
		t.Fatalf("DateAdd across DST = %v, want civil time 2024-03-10 02:30", addedTime)
	}

	diff, err := builtinDateDiff([]runtime.Variant{
		runtime.String("h"), runtime.Date(start), runtime.Date(end),
	})
	if err != nil {
		t.Fatalf("DateDiff across DST: %v", err)
	}
	hours, _ := diff.Int64()
	if hours != 2 {
		t.Fatalf("DateDiff across DST = %d hours, want 2 civil hours", hours)
	}
}

func TestVBADateAddRoundsFractionalIntervals(t *testing.T) {
	base := runtime.Date(time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC))
	for _, test := range []struct {
		number float64
		want   int
	}{
		{number: 0.5, want: 0},
		{number: 1.5, want: 2},
		{number: 2.5, want: 2},
		{number: -1.5, want: -2},
	} {
		got, err := builtinDateAdd([]runtime.Variant{
			runtime.String("d"), runtime.Double(test.number), base,
		})
		if err != nil {
			t.Fatalf("DateAdd(%v): %v", test.number, err)
		}
		date, _ := got.Time()
		want := time.Date(2024, time.January, 1+test.want, 0, 0, 0, 0, time.UTC)
		if date.Year() != want.Year() || date.Month() != want.Month() || date.Day() != want.Day() {
			t.Errorf("DateAdd(%v) = %v, want %v", test.number, date, want)
		}
	}
}

// Source: builtin_dates_test.go
func evaluateDateBuiltin(t *testing.T, ctx *EvaluationContext, expression string) time.Time {
	t.Helper()
	value, err := ctx.Evaluate(parseExpressionForContext(expression))
	if err != nil {
		t.Fatalf("%s: %v", expression, err)
	}
	date, err := value.Time()
	if err != nil {
		t.Fatalf("%s returned %s, want Date", expression, value.Kind())
	}
	return date
}

func evaluateTextBuiltin(t *testing.T, ctx *EvaluationContext, expression string) string {
	t.Helper()
	value, err := ctx.Evaluate(parseExpressionForContext(expression))
	if err != nil {
		t.Fatalf("%s: %v", expression, err)
	}
	text, err := value.Text()
	if err != nil {
		t.Fatalf("%s returned %s, want String", expression, value.Kind())
	}
	return text
}

func evaluateNumberBuiltin(t *testing.T, ctx *EvaluationContext, expression string) int64 {
	t.Helper()
	value, err := ctx.Evaluate(parseExpressionForContext(expression))
	if err != nil {
		t.Fatalf("%s: %v", expression, err)
	}
	number, err := value.Int64()
	if err != nil {
		t.Fatalf("%s returned %s, want integer", expression, value.Kind())
	}
	return number
}

func TestVBADateSerialAndComponentBuiltins(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	leap := evaluateDateBuiltin(t, ctx, "DateSerial(24, 2, 29)")
	if leap.Year() != 2024 || leap.Month() != time.February || leap.Day() != 29 {
		t.Fatalf("DateSerial(24, 2, 29) = %v, want 2024-02-29", leap)
	}
	legacy := evaluateDateBuiltin(t, ctx, "DateSerial(30, 1, 1)")
	if legacy.Year() != 1930 || legacy.Month() != time.January || legacy.Day() != 1 {
		t.Fatalf("DateSerial(30, 1, 1) = %v, want 1930-01-01", legacy)
	}
	normalized := evaluateDateBuiltin(t, ctx, "DateSerial(2024, 13, 1)")
	if normalized.Year() != 2025 || normalized.Month() != time.January || normalized.Day() != 1 {
		t.Fatalf("DateSerial month normalization = %v, want 2025-01-01", normalized)
	}
	if got := evaluateNumberBuiltin(t, ctx, "Year(DateSerial(2024, 2, 29))"); got != 2024 {
		t.Fatalf("Year = %d, want 2024", got)
	}
	if got := evaluateNumberBuiltin(t, ctx, "Month(DateSerial(2024, 2, 29))"); got != 2 {
		t.Fatalf("Month = %d, want 2", got)
	}
	if got := evaluateNumberBuiltin(t, ctx, "Day(DateSerial(2024, 2, 29))"); got != 29 {
		t.Fatalf("Day = %d, want 29", got)
	}
}

func TestVBATimeSerialAndDateTimeExtractionBuiltins(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	value := evaluateDateBuiltin(t, ctx, "TimeSerial(25, 61, 61)")
	if value.Hour() != 2 || value.Minute() != 2 || value.Second() != 1 {
		t.Fatalf("TimeSerial normalization = %v, want 02:02:01", value)
	}
	if got := evaluateNumberBuiltin(t, ctx, "Hour(TimeSerial(25, 61, 61))"); got != 2 {
		t.Fatalf("Hour = %d, want 2", got)
	}
	if got := evaluateNumberBuiltin(t, ctx, "Minute(TimeSerial(25, 61, 61))"); got != 2 {
		t.Fatalf("Minute = %d, want 2", got)
	}
	if got := evaluateNumberBuiltin(t, ctx, "Second(TimeSerial(25, 61, 61))"); got != 1 {
		t.Fatalf("Second = %d, want 1", got)
	}
	dateOnly := evaluateDateBuiltin(t, ctx, "DateValue(TimeSerial(12, 34, 56))")
	if dateOnly.Hour() != 0 || dateOnly.Minute() != 0 || dateOnly.Second() != 0 {
		t.Fatalf("DateValue did not remove time: %v", dateOnly)
	}
	timeOnly := evaluateDateBuiltin(t, ctx, "TimeValue(DateSerial(2024, 5, 6))")
	if timeOnly.Year() != 1899 || timeOnly.Month() != time.December || timeOnly.Day() != 30 {
		t.Fatalf("TimeValue base date = %v, want 1899-12-30", timeOnly)
	}
}

func TestVBAWeekdayAndNameBuiltins(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if got := evaluateNumberBuiltin(t, ctx, "Weekday(DateSerial(2024, 3, 3))"); got != 1 {
		t.Fatalf("Sunday-based Weekday = %d, want 1", got)
	}
	if got := evaluateNumberBuiltin(t, ctx, "Weekday(DateSerial(2024, 3, 3), 2)"); got != 7 {
		t.Fatalf("Monday-based Weekday = %d, want 7", got)
	}
	if got := evaluateTextBuiltin(t, ctx, "MonthName(2)"); got != "February" {
		t.Fatalf("MonthName = %q, want February", got)
	}
	if got := evaluateTextBuiltin(t, ctx, "MonthName(2, True)"); got != "Feb" {
		t.Fatalf("abbreviated MonthName = %q, want Feb", got)
	}
	if got := evaluateTextBuiltin(t, ctx, "WeekdayName(1)"); got != "Sunday" {
		t.Fatalf("WeekdayName = %q, want Sunday", got)
	}
	if got := evaluateTextBuiltin(t, ctx, "WeekdayName(1, True, 2)"); got != "Mon" {
		t.Fatalf("Monday-first WeekdayName = %q, want Mon", got)
	}
}

func TestVBADateBuiltinArgumentValidation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	date := runtime.Date(time.Date(2024, time.January, 1, 0, 0, 0, 0, time.Local))
	tests := []struct {
		name string
		args []runtime.Variant
	}{
		{name: "Now", args: []runtime.Variant{runtime.Long(1)}},
		{name: "Date", args: []runtime.Variant{runtime.Long(1)}},
		{name: "Time", args: []runtime.Variant{runtime.Long(1)}},
		{name: "DateSerial", args: []runtime.Variant{runtime.Long(2024), runtime.Long(1)}},
		{name: "TimeSerial", args: []runtime.Variant{runtime.Long(1), runtime.Long(2), runtime.Long(3), runtime.Long(4)}},
		{name: "Weekday", args: []runtime.Variant{date, runtime.Long(8)}},
		{name: "MonthName", args: []runtime.Variant{runtime.Long(13)}},
		{name: "WeekdayName", args: []runtime.Variant{runtime.Long(0)}},
		{name: "DateSerial", args: []runtime.Variant{runtime.Long(10000), runtime.Long(1), runtime.Long(1)}},
		{name: "DateSerial", args: []runtime.Variant{runtime.Long(2024), runtime.Long(32768), runtime.Long(1)}},
	}
	for _, test := range tests {
		function := ctx.builtinFunctions[normalizeIdentifier(test.name)]
		if function == nil {
			t.Fatalf("missing built-in %s", test.name)
		}
		if _, err := function(test.args); err == nil {
			t.Errorf("%s: expected argument error", test.name)
		}
	}
}


type testDateParseLocale struct{}
func (testDateParseLocale) DecimalSeparator() string { return "." }
func (testDateParseLocale) GroupingSeparator() string { return "," }
func (testDateParseLocale) DateLayouts() []string { return []string{"02.01.2006"} }
func (testDateParseLocale) TimeLayouts() []string { return []string{"15:04"} }
func (testDateParseLocale) DateTimeLayouts() []string { return []string{"02.01.2006 15:04"} }

func TestVBADateValueAndTimeValueParseInvariantStrings(t *testing.T) {
 ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
 date := evaluateDateBuiltin(t,ctx,"DateValue(\"2024-05-06\")")
 if date.Year()!=2024 || date.Month()!=time.May || date.Day()!=6 || date.Hour()!=0 { t.Fatalf("DateValue ISO = %v",date) }
 date = evaluateDateBuiltin(t,ctx,"DateValue(\"1/2/2024\")")
 if date.Month()!=time.January || date.Day()!=2 { t.Fatalf("DateValue slash = %v",date) }
 value := evaluateDateBuiltin(t,ctx,"TimeValue(\"15:04:05\")")
 if value.Hour()!=15 || value.Minute()!=4 || value.Second()!=5 { t.Fatalf("TimeValue = %v",value) }
}
func TestVBADateValueAndTimeValueUseHostParseLocale(t *testing.T) {
 ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
 if err:=ctx.SetFormatLocaleProvider(testDateParseLocale{}); err!=nil { t.Fatal(err) }
 date:=evaluateDateBuiltin(t,ctx,"DateValue(\"31.12.2024\")")
 if date.Year()!=2024 || date.Month()!=time.December || date.Day()!=31 { t.Fatalf("localized date = %v",date) }
 value:=evaluateDateBuiltin(t,ctx,"TimeValue(\"17:26\")")
 if value.Hour()!=17 || value.Minute()!=26 { t.Fatalf("localized time = %v",value) }
 date=evaluateDateBuiltin(t,ctx,"DateValue(\"31.12.2024 17:26\")")
 if date.Day()!=31 || date.Hour()!=0 { t.Fatalf("localized datetime = %v",date) }
}
func TestVBADateValueRejectsUnconfiguredAmbiguousFormats(t *testing.T) {
 ctx:=NewEvaluationContext(semantic.ModuleOptions{Explicit:true})
 if _,err:=ctx.Evaluate(parseExpressionForContext("DateValue(\"31.12.2024\")")); err==nil { t.Fatal("expected unsupported invariant date layout to fail") }
}