package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func executeVariantTypedByRefCall(t *testing.T, call string) (*moduleRuntime, error) {
	t.Helper()
	source := "Private value As Variant\nPrivate observed As Integer\n" +
		"Private Sub Assign(ByRef target As Integer)\n" +
		"target = target + 1\nobserved = target\nEnd Sub"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("VariantTypedByRef", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", parseDiagnostics)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule: %v", err)
	}
	state := ctx.modules[normalizeIdentifier(module.Name)]
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = state.variables, state
	defer func() { ctx.Variables, ctx.currentModule = previousVariables, previousModule }()
	if err := ctx.Execute(parseStatementsForContext("value = 3.1415")); err != nil {
		t.Fatalf("initialize Variant: %v", err)
	}
	return state, ctx.Execute(parseStatementsForContext(call))
}

func TestTypedByRefRejectsVariantStorageWithoutExecutingCallee(t *testing.T) {
	module, err := executeVariantTypedByRefCall(t, "Assign value")
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("Execute error = %v; want ErrUnsupportedArgument", err)
	}
	value, getErr := module.variables.Get("value")
	if getErr != nil {
		t.Fatal(getErr)
	}
	number, numberErr := value.Number()
	if numberErr != nil || number != 3.1415 {
		t.Fatalf("caller Variant = %v, %v; want 3.1415", number, numberErr)
	}
	observed, getErr := module.variables.Get("observed")
	if getErr != nil {
		t.Fatal(getErr)
	}
	got, numberErr := observed.Number()
	if numberErr != nil || got != 0 {
		t.Fatalf("callee body ran before ByRef validation: observed = %v, %v", got, numberErr)
	}
}

func TestParenthesizedVariantTypedByRefUsesConvertedTemporary(t *testing.T) {
	module, err := executeVariantTypedByRefCall(t, "Assign (value)")
	if err != nil {
		t.Fatalf("parenthesized Variant call: %v", err)
	}
	value, getErr := module.variables.Get("value")
	if getErr != nil {
		t.Fatal(getErr)
	}
	number, numberErr := value.Number()
	if numberErr != nil || number != 3.1415 {
		t.Fatalf("caller Variant = %v, %v; want unchanged 3.1415", number, numberErr)
	}
	observed, getErr := module.variables.Get("observed")
	if getErr != nil {
		t.Fatal(getErr)
	}
	got, numberErr := observed.Number()
	if numberErr != nil || got != 4 {
		t.Fatalf("callee observed = %v, %v; want 4 after Variant-to-Integer conversion and increment", got, numberErr)
	}
}
