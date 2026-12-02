package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestFormatNumericSubset(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	tests := []struct {
		expression string
		want       string
	}{
		{`Format(1234.5, "#,##0.00")`, "1,234.50"},
		{`Format(12.5, "0000.##")`, "0012.5"},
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

func TestFormatNullAndInvalidFormat(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	got, err := ctx.Evaluate(parseExpressionForContext(`Format(Null, "0.00")`))
	if err != nil || got.Kind() != runtime.NullKind {
		t.Fatalf("Format(Null) = %s, err=%v; want Null", got.Kind(), err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`Format(1, "0;0;0;0")`)); err == nil {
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
