package interpreter

import (
	"strings"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type testFormatLocale struct {
	decimal  string
	grouping string
}

func (l testFormatLocale) DecimalSeparator() string { return l.decimal }
func (l testFormatLocale) GroupingSeparator() string { return l.grouping }
func (l testFormatLocale) MonthName(month time.Month, abbreviated bool) string {
	names := []string{"", "enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}
	name := names[int(month)]
	if abbreviated && len(name) >= 3 { return name[:3] }
	return name
}
func (l testFormatLocale) WeekdayName(day time.Weekday, abbreviated bool) string {
	names := []string{"domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"}
	name := names[int(day)]
	if abbreviated && len(name) >= 3 { return name[:3] }
	return name
}

func TestFormatUsesHostLocaleProvider(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetFormatLocaleProvider(testFormatLocale{decimal: ",", grouping: "."}); err != nil {
		t.Fatal(err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext(`Format(1234.5, "#,##0.00")`))
	if err != nil {
		t.Fatal(err)
	}
	text, err := got.Text()
	if err != nil || text != "1.234,50" {
		t.Fatalf("localized Format = %q, err=%v; want 1.234,50", text, err)
	}
	got, err = ctx.Evaluate(parseExpressionForContext(`Format(12345, "0.00E+00")`))
	if err != nil {
		t.Fatal(err)
	}
	text, err = got.Text()
	if err != nil || text != "1,23E+04" {
		t.Fatalf("localized scientific Format = %q, err=%v; want 1,23E+04", text, err)
	}
}

func TestFormatLocaleProviderRejectsInvalidAndNil(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.SetFormatLocaleProvider(nil); err == nil {
		t.Fatal("expected nil provider error")
	}
	if err := ctx.SetFormatLocaleProvider(testFormatLocale{decimal: ".", grouping: "."}); err == nil {
		t.Fatal("expected duplicate separator error")
	}
	ctx.callDepth = 1
	if err := ctx.SetFormatLocaleProvider(testFormatLocale{decimal: ",", grouping: "."}); err == nil {
		t.Fatal("expected provider mutation during execution to fail")
	}
}

func TestFormatNumericSubset(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	tests := []struct {
		expression string
		want       string
	}{
		{`Format(1234.5, "#,##0.00")`, "1,234.50"},
		{`Format(12.5, "0\%")`, "13%"},
		{`Format(0.125, "0.0%")`, "12.5%"},
		{`Format(-12.5, "0.0;(0.0);-")`, "(12.5)"},
		{`Format(0, "0.0;(0.0);zero")`, "zero"},
		{`Format(12.5, "")`, "12.5"},
	}
	for _, tc := range tests {
		got, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Errorf("%s: %v", tc.expression, err)
			continue
		}
		text, err := got.Text()
		if err != nil || text != tc.want {
			t.Errorf("%s = %q, want %q (err %v)", tc.expression, text, tc.want, err)
		}
	}
}

func TestFormatEscapedPercentIsLiteral(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	tests := []struct {
		expression string
		want       string
	}{
		{`Format(12.5, "0\%")`, "13%"},
		{`Format(0.125, "0.0%")`, "12.5%"},
	}
	for _, tc := range tests {
		got, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Errorf("%s: %v", tc.expression, err)
			continue
		}
		text, err := got.Text()
		if err != nil || text != tc.want {
			t.Errorf("%s = %q, err=%v; want %q", tc.expression, text, err, tc.want)
		}
	}
}

func TestFormatNullAndInvalidFormat(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	got, err := ctx.Evaluate(parseExpressionForContext(`Format(Null, "0.00")`))
	if err != nil || got.Kind() != runtime.NullKind {
		t.Fatalf("Format(Null) = %s, err=%v; want Null", got.Kind(), err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`Format(1, "0;0;0;0;0")`)); err == nil {
		t.Fatal("expected too-many-sections error")
	}
}

func TestFormatDateTimeTokens(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	tests := []struct {
		expression string
		want       string
	}{
		{`Format(CDate("2024-03-05 16:07:09"), "yyyy-mm-dd")`, "2024-03-05"},
		{`Format(CDate("2024-03-05 16:07:09"), "yyyy-mm-dd hh:mm:ss")`, "2024-03-05 16:07:09"},
		{`Format(CDate("2024-03-05 16:07:09"), "hh:nn:ss AM/PM")`, "04:07:09 PM"},
		{`Format(CDate("2024-03-05 16:07:09"), "h:mm AM/PM")`, "4:07 PM"},
		{`Format(CDate("2024-03-05 00:07:09"), "hh:mm:ss")`, "00:07:09"},
		{`Format(CDate("2024-03-05 00:07:09"), "hh:mm AM/PM")`, "12:07 AM"},
		{`Format(CDate("2024-03-05 16:07:09"), "mm:ss")`, "07:09"},
		{`Format(CDate("2024-03-05 00:02:03"), "dddd, mmmm d, yyyy")`, "Tuesday, March 5, 2024"},
		{`Format(CDate("2024-03-05"), "dd/mm/yy")`, "05/03/24"},
		{`Format(CDate("2024-03-05 16:07:09"))`, "2024-03-05 16:07:09"},
	}
	for _, tc := range tests {
		got, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Errorf("%s: %v", tc.expression, err)
			continue
		}
		text, err := got.Text()
		if err != nil || text != tc.want {
			t.Errorf("%s = %q, want %q (err %v)", tc.expression, text, tc.want, err)
		}
	}
}


func TestFormatSectionScannerRespectsQuotedAndEscapedSemicolons(t *testing.T) {
	format := `0;"negative; amount";"zero; amount"`
	sections := splitFormatSections(format)
	if len(sections) != 3 {
		t.Fatalf("splitFormatSections returned %d sections: %#v", len(sections), sections)
	}
	if got := unquoteFormatLiterals(sections[1]); got != "negative; amount" {
		t.Fatalf("negative literal = %q", got)
	}
	if got := unquoteFormatLiterals(sections[2]); got != "zero; amount" {
		t.Fatalf("zero literal = %q", got)
	}
	if got := splitFormatSections(`0\;kg;0`); len(got) != 2 || got[0] != `0\;kg` {
		t.Fatalf("escaped semicolon split = %#v", got)
	}
	if got := formatNumericSection(12, false, `"value; "0.0`); got != "value; 12.0" {
		t.Fatalf("quoted prefix format = %q", got)
	}
	if got := formatNumericSection(12, false, `"v2 "0.0" kg"`); got != "v2 12.0 kg" {
		t.Fatalf("literal digits or suffix format = %q", got)
	}
}


func TestFormatDateQuotedLiteralsAndEscapes(t *testing.T) {
	value := runtime.Date(time.Date(2024, time.March, 5, 16, 7, 9, 0, time.UTC))
	got, err := formatDateSection(value, `yyyy "said ""hello""" hh\:mm`)
	if err != nil {
		t.Fatal(err)
	}
	text, err := got.Text()
	if err != nil {
		t.Fatal(err)
	}
	if text != `2024 said "hello" 16:07` {
		t.Fatalf("formatted date literal = %q", text)
	}
}

func TestFormatConditionalAndColorDirectives(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	tests := []struct {
		expression string
		want       string
	}{
		{"Format(125, \"[>=100]0.0;[<100]0.00\")", "125.0"},
		{"Format(12.5, \"[>=100]0.0;[<100]0.00\")", "12.50"},
		{"Format(12.5, \"[Red]0.00\")", "12.50"},
		{"Format(12.5, \"[Color 10]0.0\")", "12.5"},
		{"Format(-12.5, \"0.0;(0.0);zero;fourth\")", "(12.5)"},
	}
	for _, tc := range tests {
		got, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Errorf("%s: %v", tc.expression, err)
			continue
		}
		text, err := got.Text()
		if err != nil || text != tc.want {
			t.Errorf("%s = %q, want %q (err %v)", tc.expression, text, tc.want, err)
		}
	}
}

func TestFormatConditionFallbackAndOperators(t *testing.T) {
	condition, rest, ok := leadingFormatCondition("[<>0]0.00")
	if !ok || rest != "0.00" {
		t.Fatalf("condition parse = %#v, %q, %v", condition, rest, ok)
	}
	for _, tc := range []struct {
		value float64
		want  bool
	}{{0, false}, {1, true}, {-1, true}} {
		if got := condition.matches(tc.value); got != tc.want {
			t.Errorf("condition matches(%v) = %v, want %v", tc.value, got, tc.want)
		}
	}
	section, conditional := selectNumericFormatSection(7, []string{"[>10]0", "0.0"})
	if !conditional || section != "0.0" {
		t.Fatalf("fallback section = %q, conditional=%v", section, conditional)
	}
}

func TestFormatColorBeforeCondition(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	got, err := ctx.Evaluate(parseExpressionForContext("Format(125, \"[Red][>=100]0.0;[Blue][<100]0.00\")"))
	if err != nil {
		t.Fatal(err)
	}
	text, err := got.Text()
	if err != nil || text != "125.0" {
		t.Fatalf("conditional colored format = %q, err=%v", text, err)
	}
}


func TestFormatScientificIgnoresQuotedAndEscapedExponentMarkers(t *testing.T) {
	for _, pattern := range []string{`"E"0.0`, `0\E+00`, `0"."0`} {
		if got, ok := formatScientificPattern(12, false, "", "", pattern); ok {
			t.Errorf("formatScientificPattern(%q) = %q, true; want no scientific match", pattern, got)
		}
	}
	if got, ok := formatScientificPattern(12, false, "", "", `0"."0E+00`); !ok || got != "1E+01" {
		t.Errorf("quoted decimal separator scientific pattern = %q, %v; want 1E+01, true", got, ok)
	}
}


func TestFormatScientificNumericPatterns(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	tests := []struct {
		expression string
		want string
	}{
		{"Format(12345, \"0.00E+00\")", "1.23E+04"},
		{"Format(0.00125, \"0.0E+0\")", "1.2E-3"},
		{"Format(12345, \"0.00E-00\")", "1.23E04"},
		{"Format(-12345, \"0.00E+00\")", "-1.23E+04"},
		{"Format(0.125, \"0.0E+00%\")", "1.3E+01%"},
	}
	for _, tc := range tests {
		got, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Errorf("%s: %v", tc.expression, err)
			continue
		}
		text, err := got.Text()
		if err != nil || text != tc.want {
			t.Errorf("%s = %q, want %q (err %v)", tc.expression, text, tc.want, err)
		}
	}
}

func TestFormatDateUsesHostLocaleNames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetFormatLocaleProvider(testFormatLocale{decimal: ",", grouping: "."}); err != nil { t.Fatal(err) }
	got, err := ctx.Evaluate(parseExpressionForContext(`Format(CDate("2024-03-05 16:07:09"), "dddd, mmmm d, yyyy (mmm/ddd)")`))
	if err != nil { t.Fatal(err) }
	text, err := got.Text()
	if err != nil || text != "martes, marzo 5, 2024 (mar/mar)" {
		t.Fatalf("localized date Format = %q, err=%v; want martes, marzo 5, 2024 (mar/mar)", text, err)
	}
}

func TestFormatDateNumericOnlyLocaleFallsBackToEnglishNames(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetFormatLocaleProvider(testFormatLocaleNumericOnly{decimal: ",", grouping: "."}); err != nil { t.Fatal(err) }
	got, err := ctx.Evaluate(parseExpressionForContext(`Format(CDate("2024-03-05"), "dddd, mmmm")`))
	if err != nil { t.Fatal(err) }
	text, _ := got.Text()
	if text != "Tuesday, March" { t.Fatalf("date name fallback = %q; want Tuesday, March", text) }
}

type testFormatLocaleNumericOnly struct { decimal, grouping string }
func (l testFormatLocaleNumericOnly) DecimalSeparator() string { return l.decimal }
func (l testFormatLocaleNumericOnly) GroupingSeparator() string { return l.grouping }

type testFormatRegionalLocale struct { testFormatLocale }
func (testFormatRegionalLocale) DateSeparator() string { return "." }
func (testFormatRegionalLocale) TimeSeparator() string { return "h" }
func (testFormatRegionalLocale) AMDesignator() string { return "a.m." }
func (testFormatRegionalLocale) PMDesignator() string { return "p.m." }

func TestFormatDateUsesHostPunctuationAndMeridiem(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetFormatLocaleProvider(testFormatRegionalLocale{testFormatLocale{decimal: ",", grouping: "."}}); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		expression string
		want       string
	}{
		{`Format(CDate("2024-03-05 16:07:09"), "dd/mm/yyyy hh:nn:ss AM/PM")`, "05.03.2024 04h07h09 p.m."},
		{`Format(CDate("2024-03-05 00:07:09"), "a/p")`, "a"},
		{`Format(CDate("2024-03-05 16:07:09"), "dd\/mm\:hh")`, "05/03:16"},
	}
	for _, tc := range tests {
		got, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Errorf("%s: %v", tc.expression, err)
			continue
		}
		text, err := got.Text()
		if err != nil || text != tc.want {
			t.Errorf("%s = %q, err=%v; want %q", tc.expression, text, err, tc.want)
		}
	}
}

func TestContainsUnquotedDateToken(t *testing.T) {
	for _, tc := range []struct { format string; want bool }{
		{`hh:mm AM/PM`, true},
		{`hh:mm "AM/PM"`, false},
		{`hh:mm \A\M\/\P\M`, false},
		{`"a/p" hh:mm`, false},
	} {
		if got := containsUnquotedDateToken(strings.ToLower(tc.format), "am/pm") || containsUnquotedDateToken(strings.ToLower(tc.format), "a/p"); got != tc.want {
			t.Errorf("containsUnquotedDateToken(%q) = %v, want %v", tc.format, got, tc.want)
		}
	}
}

type testFormatCurrencyLocale struct { testFormatLocale; symbol string }
func (l testFormatCurrencyLocale) CurrencySymbol() string { return l.symbol }

func TestFormatUsesHostCurrencySymbol(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetFormatLocaleProvider(testFormatCurrencyLocale{
		testFormatLocale: testFormatLocale{decimal: ",", grouping: "."},
		symbol: "€",
	}); err != nil { t.Fatal(err) }
	tests := []struct { expression, want string }{
		{`Format(1234.5, "$#,##0.00")`, "€1.234,50"},
		{`Format(1234.5, """$""#,##0.00")`, "$1.234,50"},
		{`Format(-1234.5, "$#,##0.00;($#,##0.00)")`, "(€1.234,50)"},
		{`Format(1234.5, "0.00$")`, "1234,50€"},
		{`Format(1234.5, "\$#,##0.00")`, "$1.234,50"},
	}
	for _, tc := range tests {
		got, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil { t.Errorf("%s: %v", tc.expression, err); continue }
		text, err := got.Text()
		if err != nil || text != tc.want { t.Errorf("%s = %q, err=%v; want %q", tc.expression, text, err, tc.want) }
	}
}

func TestFormatCurrencyWithoutCurrencyExtensionKeepsDollar(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetFormatLocaleProvider(testFormatLocale{decimal: ",", grouping: "."}); err != nil { t.Fatal(err) }
	got, err := ctx.Evaluate(parseExpressionForContext(`Format(12.5, "$0.00")`))
	if err != nil { t.Fatal(err) }
	text, _ := got.Text()
	if text != "$12,50" { t.Fatalf("currency fallback = %q; want $12,50", text) }
}
