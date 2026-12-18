package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func executeFixedStringUDTModule(t *testing.T, moduleName, source, statement string) runtime.Variant {
	t.Helper()
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("module lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule(moduleName, ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("module parser diagnostics: %+v", parseDiagnostics)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("RegisterModule: %v", err)
	}
	moduleRuntime := ctx.modules[normalizeIdentifier(module.Name)]
	if moduleRuntime == nil {
		t.Fatal("module runtime missing")
	}
	if err := moduleRuntime.variables.Assign("source", runtime.String("abc"), ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = moduleRuntime.variables, moduleRuntime
	defer func() { ctx.Variables, ctx.currentModule = previousVariables, previousModule }()
	if err := ctx.Execute(parseStatementsForContext(statement)); err != nil {
		t.Fatalf("execute %s: %v", statement, err)
	}
	record, err := moduleRuntime.variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	return record
}

func assertFixedStringField(t *testing.T, value runtime.Variant, field, want string) {
	t.Helper()
	got, err := value.Field(field)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != want {
		t.Fatalf("%s = %q, %v; want %q", field, actual, err, want)
	}
}

func TestExecuteLSetUDTFixedLengthStringField(t *testing.T) {
	record := executeFixedStringUDTModule(t, "FixedStringUDTLSet",
		"Private Type Record\nName As String * 5\nEnd Type\nPrivate record As Record\nPrivate source As String",
		"LSet record.Name = source")
	assertFixedStringField(t, record, "Name", "abc  ")
}

func TestExecuteLSetNestedUDTFixedLengthStringField(t *testing.T) {
	record := executeFixedStringUDTModule(t, "NestedFixedStringUDTLSet",
		"Private Type InnerRecord\nName As String * 5\nEnd Type\nPrivate Type Record\nDetails As InnerRecord\nEnd Type\nPrivate record As Record\nPrivate source As String",
		"LSet record.Details.Name = source")
	details, err := record.Field("Details")
	if err != nil {
		t.Fatal(err)
	}
	assertFixedStringField(t, details, "Name", "abc  ")
}


func TestNormalizeFixedLengthStringUsesUTF16CodeUnits(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		width  int
		want   string
	}{
		{name: "supplementary character counts as two units", input: "😀", width: 3, want: "😀 "},
		{name: "truncate after complete supplementary character", input: "A😀B", width: 3, want: "A😀"},
		{name: "pad after supplementary character", input: "A😀", width: 4, want: "A😀 "},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeFixedLengthString(runtime.String(tc.input), tc.width)
			if err != nil {
				t.Fatalf("normalizeFixedLengthString: %v", err)
			}
			actual, err := got.Text()
			if err != nil {
				t.Fatalf("Text: %v", err)
			}
			if actual != tc.want {
				t.Fatalf("normalized value = %q; want %q", actual, tc.want)
			}
		})
	}
}


// A Variant receives the value of a fixed-width UDT field without inheriting
// the field's declared width. Writing it back must normalize against the
// destination field declaration again.
func TestExecuteFixedLengthUDTFieldVariantRoundTripReappliesWidth(t *testing.T) {
	record := executeFixedStringUDTModule(t, "FixedStringUDTFieldVariantRoundTrip",
		"Private Type Record\nName As String * 5\nEnd Type\n"+
			"Private record As Record\nPrivate source As String\nPrivate snapshot As Variant",
		"record.Name = source\nsnapshot = record.Name\nsnapshot = \"xy\"\nrecord.Name = snapshot")
	assertFixedStringField(t, record, "Name", "xy   ")
}
