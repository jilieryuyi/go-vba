package source

import "testing"

func TestDiagnosticValidation(t *testing.T) {
	span := Span{
		Start: Position{Offset: 0, Line: 1, Column: 1},
		End:   Position{Offset: 1, Line: 1, Column: 2},
	}
	d := Diagnostic{Code: "LEX001", Severity: SeverityError, Message: "unexpected character", Span: span}
	if !d.IsValid() {
		t.Fatal("expected complete diagnostic to be valid")
	}
	d.Code = ""
	if d.IsValid() {
		t.Fatal("diagnostic without a code must be invalid")
	}
}

func TestSeverityString(t *testing.T) {
	if SeverityWarning.String() != "warning" {
		t.Fatalf("unexpected severity string: %q", SeverityWarning.String())
	}
	if Severity(99).String() != "unknown" {
		t.Fatalf("unexpected unknown severity string: %q", Severity(99).String())
	}
}
