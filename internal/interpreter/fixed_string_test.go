package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/fixed_string_array_test.go
func executeFixedStringArrayModule(t *testing.T, moduleName, declaration, statement, sourceValue string) runtime.Variant {
	t.Helper()
	source := declaration + "\nPrivate source As String"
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
	if err := moduleRuntime.variables.Assign("source", runtime.String(sourceValue), ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	previousVariables, previousModule := ctx.Variables, ctx.currentModule
	ctx.Variables, ctx.currentModule = moduleRuntime.variables, moduleRuntime
	defer func() { ctx.Variables, ctx.currentModule = previousVariables, previousModule }()
	if err := ctx.Execute(parseStatementsForContext(statement)); err != nil {
		t.Fatalf("execute %s: %v", statement, err)
	}
	value, err := moduleRuntime.variables.Get("values")
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestExecuteLSetAndRSetFixedLengthStringArrayElements(t *testing.T) {
	for _, tc := range []struct {
		name, statement, want string
	}{
		{name: "LSet", statement: "LSet values(0) = source", want: "abc  "},
		{name: "RSet", statement: "RSet values(1) = source", want: "  abc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := executeFixedStringArrayModule(t, "FixedStringArray"+tc.name,
				"Private values(0 To 1) As String * 5", tc.statement, "abc")
			got, err := values.ArrayAt([]int64{0})
			if err != nil {
				t.Fatalf("read array element: %v", err)
			}
			if tc.name == "RSet" {
				got, err = values.ArrayAt([]int64{1})
				if err != nil {
					t.Fatalf("read array element: %v", err)
				}
			}
			actual, err := got.Text()
			if err != nil || actual != tc.want {
				t.Fatalf("array element = %q, %v; want %q", actual, err, tc.want)
			}
		})
	}
}

func TestExecuteLSetAndRSetFixedLengthStringArrayElementWidthBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, statement, source, want string
		index                          int64
	}{
		{name: "LSet truncates right", statement: "LSet values(0) = source", source: "abcdef", want: "abcde", index: 0},
		{name: "RSet truncates left", statement: "RSet values(1) = source", source: "abcdef", want: "bcdef", index: 1},
		{name: "LSet exact width", statement: "LSet values(0) = source", source: "abcde", want: "abcde", index: 0},
		{name: "RSet exact width", statement: "RSet values(1) = source", source: "abcde", want: "abcde", index: 1},
		{name: "LSet empty source pads", statement: "LSet values(0) = source", source: "", want: "     ", index: 0},
		{name: "RSet empty source pads", statement: "RSet values(1) = source", source: "", want: "     ", index: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := executeFixedStringArrayModule(t, "FixedStringArrayWidthBoundary",
				"Private values(0 To 1) As String * 5", tc.statement, tc.source)
			got, err := values.ArrayAt([]int64{tc.index})
			if err != nil {
				t.Fatalf("read array element: %v", err)
			}
			actual, err := got.Text()
			if err != nil || actual != tc.want {
				t.Fatalf("array element = %q, %v; want %q", actual, err, tc.want)
			}
		})
	}
}

func TestExecuteLSetAndRSetFixedLengthStringMultidimensionalArrayBounds(t *testing.T) {
	for _, tc := range []struct {
		name, statement, want string
		index                 []int64
	}{
		{name: "LSet nonzero lower bounds", statement: "LSet values(2, -1) = source", want: "abc  ", index: []int64{2, -1}},
		{name: "RSet nonzero lower bounds", statement: "RSet values(3, 0) = source", want: "  abc", index: []int64{3, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := executeFixedStringArrayModule(t, "FixedStringArrayMultidimensional",
				"Private values(2 To 3, -1 To 0) As String * 5", tc.statement, "abc")
			got, err := values.ArrayAt(tc.index)
			if err != nil {
				t.Fatalf("read target element at %v: %v", tc.index, err)
			}
			actual, err := got.Text()
			if err != nil || actual != tc.want {
				t.Fatalf("target element = %q, %v; want %q", actual, err, tc.want)
			}

			untouched, err := values.ArrayAt([]int64{2, 0})
			if err != nil {
				t.Fatalf("read untouched element: %v", err)
			}
			untouchedText, err := untouched.Text()
			if err != nil || untouchedText != "     " {
				t.Fatalf("untouched element = %q, %v; want five spaces", untouchedText, err)
			}
		})
	}
}


func TestExecuteLSetAndRSetFixedLengthStringArrayElementsUseUTF16Width(t *testing.T) {
	for _, tc := range []struct {
		name, statement, source, want string
		index int64
	}{
		{name: "LSet supplementary character pads by UTF16 units", statement: "LSet values(0) = source", source: "😀", want: "😀 ", index: 0},
		{name: "RSet supplementary character pads by UTF16 units", statement: "RSet values(1) = source", source: "😀", want: " 😀", index: 1},
		{name: "LSet truncates after complete supplementary character", statement: "LSet values(0) = source", source: "A😀B", want: "A😀", index: 0},
		{name: "RSet truncates before complete supplementary character", statement: "RSet values(1) = source", source: "XA😀", want: "A😀", index: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := executeFixedStringArrayModule(t, "FixedStringArrayUTF16",
				"Private values(0 To 1) As String * 3", tc.statement, tc.source)
			got, err := values.ArrayAt([]int64{tc.index})
			if err != nil {
				t.Fatalf("read array element: %v", err)
			}
			actual, err := got.Text()
			if err != nil || actual != tc.want {
				t.Fatalf("array element = %q, %v; want %q", actual, err, tc.want)
			}
		})
	}
}

// Source: internal/interpreter/fixed_string_byref_test.go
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
		"Private value As String * 5\nPrivate snapshot As Variant\nPrivate source As String",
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
		"Private value As String * 5\nPrivate source As String\n"+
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

// Source: internal/interpreter/fixed_string_udt_array_test.go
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

// Source: internal/interpreter/fixed_string_udt_test.go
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
