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


// A fixed-width ByRef parameter aliases caller storage, so accepting a
// differently-sized (or variable-length) String would silently change the
// caller's declared storage semantics. VBA requires a compatible ByRef type.
func TestStandardProcedureByRefFixedStringRejectsMismatchedWidth(t *testing.T) {
	tests := []struct {
		name        string
		declaration string
		argument    string
	}{
		{
			name:        "scalar fixed string",
			declaration: "Private value As String * 4",
			argument:    "value",
		},
		{
			name:        "fixed string array element",
			declaration: "Private values(0 To 1) As String * 4",
			argument:    "values(1)",
		},
		{
			name:        "variable length string",
			declaration: "Private value As String",
			argument:    "value",
		},
		{
			name:        "UDT fixed string field",
			declaration: "Private Type Record\nName As String * 4\nEnd Type\nPrivate record As Record",
			argument:    "record.Name",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			source := tc.declaration + "\n" +
				"Private Sub Assign(ByRef target As String * 5)\nLSet target = \"abc\"\nEnd Sub"
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			module, parseDiagnostics := parser.New(tokens).ParseModule("FixedStringByRefMismatch", ast.StandardModule)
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
			previousVariables, previousModule := ctx.Variables, ctx.currentModule
			ctx.Variables, ctx.currentModule = moduleState.variables, moduleState
			defer func() { ctx.Variables, ctx.currentModule = previousVariables, previousModule }()
			initial := tc.argument + " = \"keep\""
			if err := ctx.Execute(parseStatementsForContext(initial)); err != nil {
				t.Fatalf("initialize caller storage: %v", err)
			}
			err := ctx.Execute(parseStatementsForContext("Assign " + tc.argument))
			if !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("Execute error = %v; want ErrUnsupportedArgument", err)
			}
			name := tc.argument
			if tc.name == "fixed string array element" {
				name = "values"
			} else if tc.name == "UDT fixed string field" {
				name = "record"
			}
			got, getErr := moduleState.variables.Get(name)
			if getErr != nil {
				t.Fatalf("read caller storage: %v", getErr)
			}
			if name == "values" {
				got, getErr = got.ArrayAt([]int64{1})
				if getErr != nil {
					t.Fatalf("read array element: %v", getErr)
				}
			} else if name == "record" {
				got, getErr = got.Field("Name")
				if getErr != nil {
					t.Fatalf("read UDT field: %v", getErr)
				}
			}
			actual, textErr := got.Text()
			if textErr != nil {
				t.Fatalf("read caller string: %v", textErr)
			}
			if actual != "keep" && actual != "keep " {
				t.Fatalf("caller storage changed after rejected ByRef call: %q", actual)
			}
		})
	}
}


func TestStandardProcedureForwardedByRefFixedStringUDTArrayFieldPreservesWidth(t *testing.T) {
	module := executeFixedStringByRefModule(t, "ForwardedFixedStringByRefUDTArrayField",
		"Private Type Record\nName As String * 5\nEnd Type\nPrivate records(0 To 1) As Record\nPrivate source As String\n"+
			"Private Sub Assign(ByRef target As String * 5)\nRSet target = source\nEnd Sub\n"+
			"Private Sub Forward(ByRef target As String * 5)\nAssign target\nEnd Sub",
		"Forward records(1).Name")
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
	if err != nil || actual != "  abc" {
		t.Fatalf("records(1).Name = %q, %v; want %q after forwarded ByRef RSet", actual, err, "  abc")
	}
}


func TestStandardProcedureByRefFixedStringNestedUDTFieldPreservesWidth(t *testing.T) {
	module := executeFixedStringByRefModule(t, "FixedStringByRefNestedUDTField",
		"Private Type InnerRecord\nName As String * 5\nEnd Type\n"+
			"Private Type Record\nDetails As InnerRecord\nEnd Type\n"+
			"Private record As Record\nPrivate source As String\n"+
			"Private Sub Assign(ByRef target As String * 5)\nLSet target = source\nEnd Sub",
		"Assign record.Details.Name")
	record, err := module.variables.Get("record")
	if err != nil {
		t.Fatal(err)
	}
	details, err := record.Field("Details")
	if err != nil {
		t.Fatal(err)
	}
	got, err := details.Field("Name")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "abc  " {
		t.Fatalf("record.Details.Name = %q, %v; want %q", actual, err, "abc  ")
	}
}

func TestStandardProcedureByRefFixedStringLocalVariablePreservesWidth(t *testing.T) {
	module := executeFixedStringByRefModule(t, "FixedStringByRefLocal",
		"Private source As String\nPrivate result As String * 5\n"+
			"Private Sub Assign(ByRef target As String * 5)\nRSet target = source\nEnd Sub\n"+
			"Private Sub Run()\nDim localValue As String * 5\nAssign localValue\nresult = localValue\nEnd Sub",
		"Run")
	got, err := module.variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "  abc" {
		t.Fatalf("result = %q, %v; want %q after local ByRef RSet", actual, err, "  abc")
	}
}


func TestStandardProcedureForwardedByRefFixedStringLocalVariablePreservesWidth(t *testing.T) {
	module := executeFixedStringByRefModule(t, "ForwardedFixedStringByRefLocal",
		"Private source As String\nPrivate result As String * 5\n"+
			"Private Sub Assign(ByRef target As String * 5)\nRSet target = source\nEnd Sub\n"+
			"Private Sub Forward(ByRef target As String * 5)\nAssign target\nEnd Sub\n"+
			"Private Sub Run()\nDim localValue As String * 5\nForward localValue\nresult = localValue\nEnd Sub",
		"Run")
	got, err := module.variables.Get("result")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "  abc" {
		t.Fatalf("result = %q, %v; want %q after forwarded local ByRef RSet", actual, err, "  abc")
	}
}


func TestStandardProcedureByValFixedStringDoesNotWriteBack(t *testing.T) {
	module := executeFixedStringByRefModule(t, "FixedStringByValIsolation",
		"Private value As String * 5\nPrivate source As String\n"+
			"Private Sub Assign(ByVal target As String * 5)\nRSet target = source\nEnd Sub",
		"value = \"keep\": Assign value")
	got, err := module.variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "keep " {
		t.Fatalf("caller value = %q, %v; want unchanged fixed-width value %q after ByVal mutation", actual, err, "keep ")
	}
}


func TestStandardProcedureMixedByRefByValFixedStringSameArgumentIsIsolated(t *testing.T) {
	module := executeFixedStringByRefModule(t, "MixedFixedStringByRefByVal",
		"Private value As String * 5\nPrivate source As String\n"+
			"Private Sub Mutate(ByRef target As String * 5, ByVal snapshot As String * 5)\n"+
			"RSet target = source\nRSet snapshot = \"xyz\"\nEnd Sub",
		"value = \"keep\"\nMutate value, value")
	got, err := module.variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "  abc" {
		t.Fatalf("caller value = %q, %v; want ByRef write-back %q with ByVal alias isolated", actual, err, "  abc")
	}
}


func TestStandardProcedureMixedFixedStringArrayElementAliasesAndByValSnapshot(t *testing.T) {
	module := executeFixedStringByRefModule(t, "MixedFixedStringArrayElementAliases",
		"Private values(0 To 1) As String * 5\nPrivate source As String\n"+
			"Private Sub Mutate(ByRef first As String * 5, ByRef second As String * 5, ByVal snapshot As String * 5)\n"+
			"LSet first = source\nRSet second = \"xy\"\nRSet snapshot = \"zzzz\"\nEnd Sub",
		"Mutate values(1), values(1), values(1)")
	values, err := module.variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	got, err := values.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "   xy" {
		t.Fatalf("values(1) = %q, %v; want %q after aliased ByRef writes and isolated ByVal write", actual, err, "   xy")
	}
}

func TestStandardProcedureForwardedMixedFixedStringArrayElementAliasesAndByValSnapshot(t *testing.T) {
	module := executeFixedStringByRefModule(t, "ForwardedMixedFixedStringArrayElementAliases",
		"Private values(0 To 1) As String * 5\nPrivate source As String\n"+
			"Private Sub Mutate(ByRef first As String * 5, ByRef second As String * 5, ByVal snapshot As String * 5)\n"+
			"LSet first = source\nRSet second = \"xy\"\nRSet snapshot = \"zzzz\"\nEnd Sub\n"+
			"Private Sub Forward(ByRef first As String * 5, ByRef second As String * 5, ByVal snapshot As String * 5)\n"+
			"Mutate first, second, snapshot\nEnd Sub",
		"Forward values(1), values(1), values(1)")
	values, err := module.variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	got, err := values.ArrayAt([]int64{1})
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "   xy" {
		t.Fatalf("values(1) = %q, %v; want %q after forwarded aliased ByRef writes and isolated ByVal write", actual, err, "   xy")
	}
}


func TestStandardProcedureNamedMixedFixedStringByRefWithOmittedOptional(t *testing.T) {
	module := executeFixedStringByRefModule(t, "NamedMixedFixedStringByRefOptional",
		"Private value As String * 5\nPrivate source As String\n"+
			"Private Sub Mutate(ByRef first As String * 5, ByRef second As String * 5, Optional ByVal snapshot As String = \"seed\")\n"+
			"LSet first = source\nRSet second = \"xy\"\nsnapshot = \"local\"\nEnd Sub",
		"Mutate(second:=value, first:=value)")
	got, err := module.variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "   xy" {
		t.Fatalf("value = %q, %v; want %q after named aliased ByRef arguments and omitted Optional", actual, err, "   xy")
	}
}


func TestNormalizeFixedLengthStringPreservesUTF16Surrogates(t *testing.T) {
	source := runtime.StringFromUTF16([]uint16{'A', 0xD800, 'B'})
	got, err := normalizeFixedLengthString(source, 4)
	if err != nil {
		t.Fatal(err)
	}
	units, err := got.TextUTF16()
	if err != nil {
		t.Fatal(err)
	}
	want := []uint16{'A', 0xD800, 'B', ' '}
	if len(units) != len(want) {
		t.Fatalf("units=%#v want %#v", units, want)
	}
	for i := range want {
		if units[i] != want[i] {
			t.Fatalf("units=%#v want %#v", units, want)
		}
	}
}

func TestStandardProcedureByRefFixedStringMultidimensionalArrayElementPreservesWidth(t *testing.T) {
	module := executeFixedStringByRefModule(t, "FixedStringByRefMultidimensionalArray",
		"Private values(2 To 3, -1 To 0) As String * 5\nPrivate source As String\n"+
			"Private Sub Assign(ByRef target As String * 5)\nRSet target = source\nEnd Sub",
		"Assign values(3, 0)")
	values, err := module.variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	got, err := values.ArrayAt([]int64{3, 0})
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "  abc" {
		t.Fatalf("values(3, 0) = %q, %v; want %q after ByRef RSet", actual, err, "  abc")
	}
	untouched, err := values.ArrayAt([]int64{2, -1})
	if err != nil {
		t.Fatal(err)
	}
	untouchedText, err := untouched.Text()
	if err != nil || untouchedText != "     " {
		t.Fatalf("values(2, -1) = %q, %v; want five spaces", untouchedText, err)
	}
}


// Parentheses around an argument expression force a value argument in VBA,
// even when the receiving parameter is declared ByRef. Mutations inside the
// procedure must therefore not write through to fixed-width caller storage.
func TestStandardProcedureParenthesizedByRefFixedStringDoesNotWriteBack(t *testing.T) {
	module := executeFixedStringByRefModule(t, "ParenthesizedFixedStringByRef",
		"Private value As String * 5\nPrivate source As String\n"+
			"Private Sub Assign(ByRef target As String * 5)\nRSet target = source\nEnd Sub",
		"value = \"keep\": Assign (value)")
	got, err := module.variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "keep " {
		t.Fatalf("caller value = %q, %v; want unchanged fixed-width value %q after parenthesized ByRef argument", actual, err, "keep ")
	}
}


// Parenthesized value semantics must survive another procedure boundary:
// Forward aliases the caller, but its parenthesized forwarding expression
// deliberately breaks that alias before Assign mutates its ByRef parameter.
func TestStandardProcedureForwardedParenthesizedByRefFixedStringDoesNotWriteBack(t *testing.T) {
	module := executeFixedStringByRefModule(t, "ForwardedParenthesizedFixedStringByRef",
		"Private value As String * 5\nPrivate source As String\n"+
			"Private Sub Assign(ByRef target As String * 5)\nRSet target = source\nEnd Sub\n"+
			"Private Sub Forward(ByRef target As String * 5)\nAssign (target)\nEnd Sub",
		"value = \"keep\": Forward value")
	got, err := module.variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "keep " {
		t.Fatalf("caller value = %q, %v; want unchanged fixed-width value %q after parenthesized forwarding", actual, err, "keep ")
	}
}


// Variant stores the String value, not the caller's fixed-width storage
// metadata. Width is enforced again only when the value is assigned back to a
// fixed-length String destination.
func TestFixedStringVariantRoundTripReappliesDestinationWidth(t *testing.T) {
	module := executeFixedStringByRefModule(t, "FixedStringVariantRoundTrip",
		"Private value As String * 5\nPrivate snapshot As Variant",
		"value = \"abc\"\nsnapshot = value\nsnapshot = \"xy\"\nvalue = snapshot")
	got, err := module.variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "xy   " {
		t.Fatalf("fixed String value = %q, %v; want Variant round-trip to reapply width as %q", actual, err, "xy   ")
	}
	variant, err := module.variables.Get("snapshot")
	if err != nil {
		t.Fatal(err)
	}
	variantText, err := variant.Text()
	if err != nil || variantText != "xy" {
		t.Fatalf("Variant snapshot = %q, %v; want unpadded value %q", variantText, err, "xy")
	}
}

// A ByVal Variant parameter receives the value of a fixed-length String, not
// an alias to the caller's fixed-width storage.
func TestStandardProcedureByValVariantFromFixedStringDoesNotWriteBack(t *testing.T) {
	module := executeFixedStringByRefModule(t, "FixedStringByValVariant",
		"Private value As String * 5\n"+
			"Private Sub Mutate(ByVal target As Variant)\ntarget = \"changed\"\nEnd Sub",
		"value = \"keep\": Mutate value")
	got, err := module.variables.Get("value")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := got.Text()
	if err != nil || actual != "keep " {
		t.Fatalf("caller fixed String = %q, %v; want unchanged value %q after ByVal Variant mutation", actual, err, "keep ")
	}
}
