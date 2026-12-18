package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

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
