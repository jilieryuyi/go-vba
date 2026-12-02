package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestFormatNumericSubset(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	tests := []struct{ expression, want string }{
		{`Format(1234.5, "#,##0.00")`, "1,234.50"},
		{`Format(12.5, "0000.##")`, "0012.5"},
		{`Format(0.125, "0.0%")`, "12.5%"},
		{`Format(-12.5, "0.0;(0.0);-")`, "(12.5)"},
		{`Format(0, "0.0;(0.0);zero")`, "zero"},
		{`Format(12.5, "")`, "12.5"},
	}
	for _, tc := range tests {
		got, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil { t.Errorf("%s: %v", tc.expression, err); continue }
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
