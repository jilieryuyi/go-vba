package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func executeFixedStringByRefModule(t *testing.T, moduleName, source, call string) *moduleRuntime {
	t.Helper()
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
	moduleState := ctx.modules[normalizeIdentifier(module.Name)]
	if moduleState == nil {
		t.Fatal("module runtime missing")
	}
	if err := moduleState.variables.Assign("source", runtime.String("abc"), ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = moduleState.variables, moduleState
	defer func() { ctx.Variables, ctx.currentModule = previousVariables, previousModule }()
	if err := ctx.Execute(parseStatementsForContext(call)); err != nil {
		t.Fatalf("execute %s: %v", call, err)
	}
	return moduleState
}

func TestStandardProcedureByRefFixedStringArrayElementPreservesWidth(t *testing.T) {
	module := executeFixedStringByRefModule(t, "FixedStringByRefArray",
		"Private values(0 To 1) As String * 5\nPrivate source As String\n"+
			"Private Sub Assign(ByRef target As String * 5)\nLSet target = source\nEnd Sub",
		"Assign values(1)")
	values, err := module.variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	got, err := values.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "abc  " {
		t.Fatalf("values(1) = %q, %v; want %q", actual, err, "abc  ")
	}
}


func TestStandardProcedureByRefFixedStringUDTFieldPreservesWidth(t *testing.T) {
	module := executeFixedStringByRefModule(t, "FixedStringByRefUDTField",
		"Private Type Record\nName As String * 5\nEnd Type\nPrivate record As Record\nPrivate source As String\n"+
			"Private Sub Assign(ByRef target As String * 5)\nLSet target = source\nEnd Sub",
		"Assign record.Name")
	record, err := module.variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	got, err := record.Field("Name")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "abc  " {
		t.Fatalf("record.Name = %q, %v; want %q", actual, err, "abc  ")
	}
}

func TestStandardProcedureByRefFixedStringFieldOnUDTArrayElementPreservesWidth(t *testing.T) {
	module := executeFixedStringByRefModule(t, "FixedStringByRefUDTArrayField",
		"Private Type Record\nName As String * 5\nEnd Type\nPrivate records(0 To 1) As Record\nPrivate source As String\n"+
			"Private Sub Assign(ByRef target As String * 5)\nLSet target = source\nEnd Sub",
		"Assign records(1).Name")
	records, err := module.variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	record, err := records.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	got, err := record.Field("Name")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "abc  " {
		t.Fatalf("records(1).Name = %q, %v; want %q", actual, err, "abc  ")
	}
}


func TestStandardProcedureForwardedByRefFixedStringPreservesWidth(t *testing.T) {
	module := executeFixedStringByRefModule(t, "ForwardedFixedStringByRef",
		"Private values(0 To 1) As String * 5\nPrivate source As String\n"+
			"Private Sub Assign(ByRef target As String * 5)\nRSet target = source\nEnd Sub\n"+
			"Private Sub Forward(ByRef target As String * 5)\nAssign target\nEnd Sub",
		"Forward values(1)")
	values, err := module.variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	got, err := values.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "  abc" {
		t.Fatalf("values(1) = %q, %v; want %q after forwarded ByRef RSet", actual, err, "  abc")
	}
}
