package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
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
	number, numberErr := value.Float64()
	if numberErr != nil || number != 3.1415 {
		t.Fatalf("caller Variant = %v, %v; want 3.1415", number, numberErr)
	}
	observed, getErr := module.variables.Get("observed")
	if getErr != nil {
		t.Fatal(getErr)
	}
	got, numberErr := observed.Float64()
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
	number, numberErr := value.Float64()
	if numberErr != nil || number != 3.1415 {
		t.Fatalf("caller Variant = %v, %v; want unchanged 3.1415", number, numberErr)
	}
	observed, getErr := module.variables.Get("observed")
	if getErr != nil {
		t.Fatal(getErr)
	}
	got, numberErr := observed.Float64()
	if numberErr != nil || got != 4 {
		t.Fatalf("callee observed = %v, %v; want 4 after Variant-to-Integer conversion and increment", got, numberErr)
	}
}


func TestVariantByRefRejectsFixedLengthStringStorageWithoutExecutingCallee(t *testing.T) {
	source := "Private value As String * 5\nPrivate observed As String\n" +
		"Private Sub Assign(ByRef target As Variant)\n" +
		"target = \"changed\"\nobserved = \"ran\"\nEnd Sub"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("FixedStringVariantByRef", ast.StandardModule)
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
	if err := ctx.Execute(parseStatementsForContext("value = \"keep\"")); err != nil {
		t.Fatalf("initialize fixed String: %v", err)
	}
	err := ctx.Execute(parseStatementsForContext("Assign value"))
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("Execute error = %v; want ErrUnsupportedArgument", err)
	}
	value, getErr := state.variables.Get("value")
	if getErr != nil {
		t.Fatal(getErr)
	}
	actual, textErr := value.Text()
	if textErr != nil || actual != "keep " {
		t.Fatalf("caller fixed String = %q, %v; want unchanged padded value %q", actual, textErr, "keep ")
	}
	observed, getErr := state.variables.Get("observed")
	if getErr != nil {
		t.Fatal(getErr)
	}
	observedText, textErr := observed.Text()
	if textErr != nil || observedText != "" {
		t.Fatalf("callee body ran before ByRef validation: observed = %q, %v; want empty", observedText, textErr)
	}
}


func executeFixedStringStorageVariantByRefCall(t *testing.T, moduleName, declaration, initialization, call string) (*moduleRuntime, error) {
	t.Helper()
	source := declaration + "\nPrivate observed As String\n" +
		"Private Sub Assign(ByRef target As Variant)\n" +
		"target = \"changed\"\nobserved = \"ran\"\nEnd Sub"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule(moduleName, ast.StandardModule)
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
	if err := ctx.Execute(parseStatementsForContext(initialization)); err != nil {
		t.Fatalf("initialize fixed String storage: %v", err)
	}
	return state, ctx.Execute(parseStatementsForContext(call))
}

func TestVariantByRefRejectsFixedLengthStringArrayElementStorage(t *testing.T) {
	module, err := executeFixedStringStorageVariantByRefCall(t,
		"FixedStringArrayVariantByRef",
		"Private values(0 To 1) As String * 5",
		"values(1) = \"keep\"",
		"Assign values(1)")
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("Execute error = %v; want ErrUnsupportedArgument", err)
	}
	values, getErr := module.variables.Get("values")
	if getErr != nil {
		t.Fatal(getErr)
	}
	value, getErr := values.ArrayAt([]int64{1})
	if getErr != nil {
		t.Fatal(getErr)
	}
	actual, textErr := value.Text()
	if textErr != nil || actual != "keep " {
		t.Fatalf("caller fixed String array element = %q, %v; want unchanged padded value %q", actual, textErr, "keep ")
	}
	observed, getErr := module.variables.Get("observed")
	if getErr != nil {
		t.Fatal(getErr)
	}
	observedText, textErr := observed.Text()
	if textErr != nil || observedText != "" {
		t.Fatalf("callee body ran before ByRef validation: observed = %q, %v; want empty", observedText, textErr)
	}
}

func TestVariantByRefRejectsFixedLengthStringUDTFieldStorage(t *testing.T) {
	module, err := executeFixedStringStorageVariantByRefCall(t,
		"FixedStringUDTVariantByRef",
		"Private Type Record\nName As String * 5\nEnd Type\nPrivate record As Record",
		"record.Name = \"keep\"",
		"Assign record.Name")
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("Execute error = %v; want ErrUnsupportedArgument", err)
	}
	record, getErr := module.variables.Get("record")
	if getErr != nil {
		t.Fatal(getErr)
	}
	value, getErr := record.Field("Name")
	if getErr != nil {
		t.Fatal(getErr)
	}
	actual, textErr := value.Text()
	if textErr != nil || actual != "keep " {
		t.Fatalf("caller fixed String UDT field = %q, %v; want unchanged padded value %q", actual, textErr, "keep ")
	}
	observed, getErr := module.variables.Get("observed")
	if getErr != nil {
		t.Fatal(getErr)
	}
	observedText, textErr := observed.Text()
	if textErr != nil || observedText != "" {
		t.Fatalf("callee body ran before ByRef validation: observed = %q, %v; want empty", observedText, textErr)
	}
}
