package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func executeFixedStringUDTArrayStatement(t *testing.T, moduleName, sourceCode, statement string) *Environment {
	t.Helper()
	tokens, lexDiagnostics := lexer.New(sourceCode).Scan()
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
	return moduleRuntime.variables
}

func TestExecuteLSetFixedLengthStringArrayInsideUDT(t *testing.T) {
	variables := executeFixedStringUDTArrayStatement(t, "FixedStringArrayInsideUDT",
		"Private Type Record\nValues(0 To 1) As String * 5\nEnd Type\nPrivate record As Record\nPrivate source As String",
		"LSet record.Values(1) = source")
	record, err := variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	values, err := record.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	got, err := values.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "abc  " {
		t.Fatalf("record.Values(1) = %q, %v; want %q", actual, err, "abc  ")
	}
}

func TestExecuteLSetFixedLengthStringFieldOnUDTArrayElement(t *testing.T) {
	variables := executeFixedStringUDTArrayStatement(t, "FixedStringFieldOnUDTArray",
		"Private Type Record\nName As String * 5\nEnd Type\nPrivate records(0 To 1) As Record\nPrivate source As String",
		"LSet records(1).Name = source")
	records, err := variables.Get("records")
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


func TestExecuteRSetFixedLengthStringArrayInsideUDT(t *testing.T) {
	variables := executeFixedStringUDTArrayStatement(t, "RSetFixedStringArrayInsideUDT",
		"Private Type Record\nValues(0 To 1) As String * 5\nEnd Type\nPrivate record As Record\nPrivate source As String",
		"RSet record.Values(1) = source")
	record, err := variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	values, err := record.Field("Values")
	if err != nil {
		t.Fatal(err)
	}
	got, err := values.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "  abc" {
		t.Fatalf("record.Values(1) = %q, %v; want %q", actual, err, "  abc")
	}
}

func TestExecuteRSetFixedLengthStringFieldOnUDTArrayElement(t *testing.T) {
	variables := executeFixedStringUDTArrayStatement(t, "RSetFixedStringFieldOnUDTArray",
		"Private Type Record\nName As String * 5\nEnd Type\nPrivate records(0 To 1) As Record\nPrivate source As String",
		"RSet records(1).Name = source")
	records, err := variables.Get("records")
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
	if err != nil || actual != "  abc" {
		t.Fatalf("records(1).Name = %q, %v; want %q", actual, err, "  abc")
	}
}


// Variant snapshots a fixed-width array element as a plain String value;
// assigning it back must apply the element's declared width again.
func TestExecuteFixedLengthStringArrayElementVariantRoundTripReappliesWidth(t *testing.T) {
	variables := executeFixedStringUDTArrayStatement(t, "FixedStringArrayVariantRoundTrip",
		"Private values(0 To 1) As String * 5\nPrivate source As String\nPrivate snapshot As Variant",
		"values(1) = source\nsnapshot = values(1)\nsnapshot = \"xy\"\nvalues(1) = snapshot")
	values, err := variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	element, err := values.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	actual, err := element.Text()
	if err != nil || actual != "xy   " {
		t.Fatalf("values(1) = %q, %v; want Variant round-trip to reapply width as %q", actual, err, "xy   ")
	}
	snapshot, err := variables.Get("snapshot")
	if err != nil {
		t.Fatal(err)
	}
	snapshotText, err := snapshot.Text()
	if err != nil || snapshotText != "xy" {
		t.Fatalf("snapshot = %q, %v; want unpadded Variant value %q", snapshotText, err, "xy")
	}
}

// The same Variant boundary applies when the fixed-width destination is a
// field reached through a UDT array element.
func TestExecuteFixedLengthUDTArrayElementFieldVariantRoundTripReappliesWidth(t *testing.T) {
	variables := executeFixedStringUDTArrayStatement(t, "FixedStringUDTArrayFieldVariantRoundTrip",
		"Private Type Record\nName As String * 5\nEnd Type\n"+
			"Private records(0 To 1) As Record\nPrivate source As String\nPrivate snapshot As Variant",
		"records(1).Name = source\nsnapshot = records(1).Name\nsnapshot = \"xy\"\nrecords(1).Name = snapshot")
	records, err := variables.Get("records")
	if err != nil {
		t.Fatal(err)
	}
	record, err := records.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	field, err := record.Field("Name")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := field.Text()
	if err != nil || actual != "xy   " {
		t.Fatalf("records(1).Name = %q, %v; want Variant round-trip to reapply width as %q", actual, err, "xy   ")
	}
}
