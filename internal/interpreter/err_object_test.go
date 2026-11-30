package interpreter

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestErrRaiseExposesNumberDescriptionAndSource(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("number", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("description", runtime.String("")); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("source", runtime.String("")); err != nil {
		t.Fatal(err)
	}
	program := parseStatementsForContext("On Error GoTo Handler\nErr.Raise 513, \"unit-test\", \"boom\"\nGoTo Done\nHandler:\nnumber = Err.Number\ndescription = Err.Description\nsource = Err.Source\nResume Next\nDone:")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for name, want := range map[string]string{
		"number":      "513",
		"description": "boom",
		"source":      "unit-test",
	} {
		got, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		textValue, err := runtime.CStr(got)
		if err != nil {
			t.Fatal(err)
		}
		value, _ := textValue.Text()
		if value != want {
			t.Fatalf("%s = %q, want %q", name, value, want)
		}
	}
}

func TestErrClearResetsStateAndErrPropertiesAreWritable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	program := parseStatementsForContext("Err.Number = 77\nErr.Description = \"manual\"\nErr.Source = \"test\"")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("assign Err properties: %v", err)
	}
	for name, want := range map[string]string{
		"Number":      "77",
		"Description": "manual",
		"Source":      "test",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "Number" {
			n, _ := value.Int64()
			if n != 77 {
				t.Fatalf("Err.Number = %d, want 77", n)
			}
		} else {
			text, _ := value.Text()
			if text != want {
				t.Fatalf("Err.%s = %q, want %q", name, text, want)
			}
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Err.Clear")); err != nil {
		t.Fatalf("Err.Clear: %v", err)
	}
	for _, name := range []string{"Number", "Description", "Source"} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "Number" {
			n, _ := value.Int64()
			if n != 0 {
				t.Fatalf("Err.Number = %d after Clear, want 0", n)
			}
		} else {
			text, _ := value.Text()
			if text != "" {
				t.Fatalf("Err.%s = %q after Clear, want empty", name, text)
			}
		}
	}
}

func TestErrStateIsIsolatedBetweenEvaluationContexts(t *testing.T) {
	first := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	second := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := first.Execute(parseStatementsForContext("On Error Resume Next\nmissing = 1")); err != nil {
		t.Fatal(err)
	}
	value, err := second.Evaluate(parseExpressionForContext("Err.Number"))
	if err != nil {
		t.Fatal(err)
	}
	number, _ := value.Int64()
	if number != 0 {
		t.Fatalf("second context Err.Number = %d, want 0", number)
	}
}

func TestErrCapturesRuntimeErrorNumberAndDescription(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("result", runtime.Double(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next\nresult = 1 / 0")); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	number, err := ctx.Evaluate(parseExpressionForContext("Err.Number"))
	if err != nil {
		t.Fatal(err)
	}
	gotNumber, _ := number.Int64()
	if gotNumber != runtime.ErrNumberDivisionByZero {
		t.Fatalf("Err.Number = %d, want %d", gotNumber, runtime.ErrNumberDivisionByZero)
	}
	description, err := ctx.Evaluate(parseExpressionForContext("Err.Description"))
	if err != nil {
		t.Fatal(err)
	}
	gotDescription, _ := description.Text()
	if gotDescription != "Division by zero" {
		t.Fatalf("Err.Description = %q, want Division by zero", gotDescription)
	}
}

func TestErrRaiseHelpMetadataAndReadOnlyLastDllError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	program := parseStatementsForContext("On Error GoTo Handler\nErr.Raise 700, \"host\", \"failed\", \"help.chm\", 42\nGoTo Done\nHandler:\nResume Next\nDone:")
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for name, want := range map[string]string{
		"HelpFile":     "help.chm",
		"HelpContext":  "42",
		"LastDllError": "0",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "HelpFile" {
			got, _ := value.Text()
			if got != want {
				t.Fatalf("Err.%s = %q, want %q", name, got, want)
			}
		} else {
			got, _ := value.Int64()
			if fmt.Sprint(got) != want {
				t.Fatalf("Err.%s = %d, want %s", name, got, want)
			}
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Err.HelpFile = \"manual.chm\"\nErr.HelpContext = 99")); err != nil {
		t.Fatalf("write help metadata: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Err.Clear")); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"HelpFile":    "",
		"HelpContext": "0",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "HelpFile" {
			got, _ := value.Text()
			if got != want {
				t.Fatalf("Err.%s after Clear = %q, want empty", name, got)
			}
		} else {
			got, _ := value.Int64()
			if got != 0 {
				t.Fatalf("Err.%s after Clear = %d, want 0", name, got)
			}
		}
	}
	if err := ctx.Execute(parseStatementsForContext("Err.LastDllError = 1")); err == nil {
		t.Fatal("Err.LastDllError assignment unexpectedly succeeded")
	}
}


func TestErrStateUsesHostErrorAdapter(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cause := errors.New("backing document is locked")
	ctx.recordRuntimeError(runtime.NewHostError(4605, "Document is locked", "Office.Document.Save", "office-help.chm", 88, cause))
	for name, want := range map[string]string{
		"Number": "4605", "Description": "Document is locked",
		"Source": "Office.Document.Save", "HelpFile": "office-help.chm", "HelpContext": "88",
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("Err." + name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "Description" || name == "Source" || name == "HelpFile" {
			got, _ := value.Text()
			if got != want {
				t.Fatalf("Err.%s = %q, want %q", name, got, want)
			}
		} else {
			got, _ := value.Int64()
			if fmt.Sprint(got) != want {
				t.Fatalf("Err.%s = %d, want %s", name, got, want)
			}
		}
	}
}
