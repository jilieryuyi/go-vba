package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Err.Clear resets the public Err object, but Error() retains the last raised
// error description. A later error must replace that retained description.
func TestErrClearThenLaterHandledErrorReplacesLastErrorDescription(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"firstResult": runtime.Double(0),
		"firstNumber": runtime.Long(0),
		"firstDescription": runtime.String(""),
		"firstLastError": runtime.String(""),
		"clearedNumber": runtime.Long(-1),
		"lastErrorAfterClear": runtime.String(""),
		"secondNumber": runtime.Long(0),
		"secondDescription": runtime.String(""),
		"lastErrorAfterSecond": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"On Error Resume Next\n" +
			"firstResult = 1 / 0\n" +
			"firstNumber = Err.Number\n" +
			"firstDescription = Err.Description\n" +
			"firstLastError = Error()\n" +
			"Err.Clear\n" +
			"clearedNumber = Err.Number\n" +
			"lastErrorAfterClear = Error()\n" +
			"Err.Raise 777, \"lifecycle.second\", \"second failure\"\n" +
			"secondNumber = Err.Number\n" +
			"secondDescription = Err.Description\n" +
			"lastErrorAfterSecond = Error()",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("execute Err lifecycle sequence: %v", err)
	}

	for name, want := range map[string]int64{
		"firstNumber":  runtime.ErrNumberDivisionByZero,
		"clearedNumber": 0,
		"secondNumber": 777,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}

	for name, want := range map[string]string{
		"firstDescription": "Division by zero",
		"firstLastError": "Division by zero",
		"lastErrorAfterClear": "Division by zero",
		"secondDescription": "second failure",
		"lastErrorAfterSecond": "second failure",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
		}
	}

	if ctx.resumeState.handlerActive {
		t.Fatal("On Error Resume Next left the handler active")
	}
}
