package interpreter

import (
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
