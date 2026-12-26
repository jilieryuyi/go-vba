package interpreter

import (
	"errors"
	"math"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestCoreVBABuiltInFunctions(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	tests := []struct {
		expression string
		wantText   string
		wantNumber int64
		wantBool   bool
		kind       string
	}{
		{expression: "IsArray(Array(1, 2))", wantBool: true, kind: "bool"},
		{expression: "IsArray(42)", wantBool: false, kind: "bool"},
		{expression: "IsObject(Nothing)", wantBool: true, kind: "bool"},
		{expression: "IsEmpty(Empty)", wantBool: true, kind: "bool"},
		{expression: "IsNull(Null)", wantBool: true, kind: "bool"},
		{expression: "IsNumeric(\"123.5\")", wantBool: true, kind: "bool"},
		{expression: "IsNumeric(\"abc\")", wantBool: false, kind: "bool"},
		{expression: "TypeName(123)", wantText: "Long", kind: "text"},
		{expression: "TypeName(Null)", wantText: "Null", kind: "text"},
		{expression: "TypeName(Array(1, 2))", wantText: "Variant()", kind: "text"},
		{expression: "CStr(42)", wantText: "42", kind: "text"},
		{expression: "VarType(123)", wantNumber: 3, kind: "number"},
		{expression: "VarType(True)", wantNumber: 11, kind: "number"},
		{expression: "VarType(Array(1, 2))", wantNumber: 8204, kind: "number"},
		{expression: "CLng(\"41\")", wantNumber: 41, kind: "number"},
		{expression: "CInt(12)", wantNumber: 12, kind: "number"},
		{expression: "VarType(CByte(2))", wantNumber: 17, kind: "number"},
		{expression: "VarType(CDate(2))", wantNumber: 7, kind: "number"},
		{expression: "CBool(\"True\")", wantBool: true, kind: "bool"},
	}
	for _, test := range tests {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Errorf("%s: %v", test.expression, err)
			continue
		}
		switch test.kind {
		case "bool":
			got, err := value.Bool()
			if err != nil || got != test.wantBool {
				t.Errorf("%s = %v, want %v (err %v)", test.expression, got, test.wantBool, err)
			}
		case "text":
			got, err := value.Text()
			if err != nil || got != test.wantText {
				t.Errorf("%s = %q, want %q (err %v)", test.expression, got, test.wantText, err)
			}
		case "number":
			got, err := value.Int64()
			if err != nil || got != test.wantNumber {
				t.Errorf("%s = %d, want %d (err %v)", test.expression, got, test.wantNumber, err)
			}
		}
	}
}

func TestRegisterBuiltinFunction(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterBuiltinFunction("HostSum", func(arguments []runtime.Variant) (runtime.Variant, error) {
		var total int64
		for _, argument := range arguments {
			value, err := argument.Int64()
			if err != nil {
				return runtime.Variant{}, err
			}
			total += value
		}
		return runtime.Long(int32(total)), nil
	}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("hostsum(10, 20, 12)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("HostSum = %d, want 42", got)
	}
	if err := ctx.RegisterBuiltinFunction("HOSTSUM", func([]runtime.Variant) (runtime.Variant, error) {
		return runtime.Long(0), nil
	}); err == nil {
		t.Fatal("duplicate case-insensitive built-in registration should fail")
	}
}

func TestVBAStringAndMathBuiltins(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	tests := []struct {
		expression string
		wantText   string
		wantNumber float64
		kind       string
	}{
		{expression: "Len(\"你好，世界\")", wantNumber: 5, kind: "number"},
		{expression: "Left(\"abcdef\", 2)", wantText: "ab", kind: "text"},
		{expression: "Right(\"abcdef\", 2)", wantText: "ef", kind: "text"},
		{expression: "Mid(\"abcdef\", 2, 3)", wantText: "bcd", kind: "text"},
		{expression: "LCase(\"AbC\")", wantText: "abc", kind: "text"},
		{expression: "UCase(\"AbC\")", wantText: "ABC", kind: "text"},
		{expression: "Trim(\"  hello  \")", wantText: "hello", kind: "text"},
		{expression: "InStr(\"abcdef\", \"cd\")", wantNumber: 3, kind: "number"},
		{expression: "InStr(3, \"abcdef\", \"cd\")", wantNumber: 3, kind: "number"},
		{expression: "Replace(\"a-b-a\", \"a\", \"x\")", wantText: "x-b-x", kind: "text"},
		{expression: "Join(Split(\"a,b,c\", \",\"), \"-\")", wantText: "a-b-c", kind: "text"},
		{expression: "StrReverse(\"abc\")", wantText: "cba", kind: "text"},
		{expression: "Abs(-3)", wantNumber: 3, kind: "number"},
		{expression: "Sgn(-9)", wantNumber: -1, kind: "number"},
		{expression: "Int(-2.3)", wantNumber: -3, kind: "number"},
		{expression: "Fix(-2.3)", wantNumber: -2, kind: "number"},
		{expression: "Round(2.5)", wantNumber: 2, kind: "number"},
		{expression: "Round(3.5)", wantNumber: 4, kind: "number"},
		{expression: "Sqr(9)", wantNumber: 3, kind: "number"},
		{expression: "Exp(0)", wantNumber: 1, kind: "number"},
		{expression: "Log(1)", wantNumber: 0, kind: "number"},
	}
	for _, test := range tests {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Errorf("%s: %v", test.expression, err)
			continue
		}
		if test.kind == "text" {
			got, err := value.Text()
			if err != nil || got != test.wantText {
				t.Errorf("%s = %q, want %q (err %v)", test.expression, got, test.wantText, err)
			}
		} else {
			number, err := runtime.Convert(value, runtime.DoubleKind)
			if err != nil {
				t.Errorf("%s conversion: %v", test.expression, err)
				continue
			}
			got, _ := number.Float64()
			if math.Abs(got-test.wantNumber) > 1e-9 {
				t.Errorf("%s = %v, want %v", test.expression, got, test.wantNumber)
			}
		}
	}
}

func TestVBABuiltinArgumentValidation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, expression := range []string{`Left("abc", -1)`, `Mid("abc", 0)`, `Sqr(-1)`, `Round(1, 20)`, `InStr(0, "abc", "a")`} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s: expected error", expression)
		}
	}
}


func TestVBAUnicodeAndReverseStringBuiltins(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	tests := []struct { expression, wantText string; wantNumber int64; isText bool }{
		{expression: "AscW(\"A\")", wantNumber: 65},
		{expression: "AscW(\"中\")", wantNumber: 20013},
		{expression: "ChrW(65)", wantText: "A", isText: true},
		{expression: "ChrW(20013)", wantText: "中", isText: true},
		{expression: "InStrRev(\"ab-cd-ab\", \"ab\")", wantNumber: 7},
		{expression: "InStrRev(\"ab-cd-ab\", \"ab\", 5)", wantNumber: 1},
		{expression: "InStrRev(\"Ab-aB\", \"ab\", -1, 1)", wantNumber: 4},
	}
	for _, test := range tests {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil { t.Errorf("%s: %v", test.expression, err); continue }
		if test.isText {
			got, err := value.Text()
			if err != nil || got != test.wantText { t.Errorf("%s = %q, want %q (err %v)", test.expression, got, test.wantText, err) }
			continue
		}
		got, err := value.Int64()
		if err != nil || got != test.wantNumber { t.Errorf("%s = %d, want %d (err %v)", test.expression, got, test.wantNumber, err) }
	}
	for _, expression := range []string{`AscW("")`, `ChrW(65536)`, `InStrRev("abc", "a", -2)`} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil { t.Errorf("%s: expected error", expression) }
	}
}


func TestVBASpaceStringAndTrigonometricBuiltins(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	textCases := []struct { expression, want string }{
		{expression: "Space(3)", want: "   "},
		{expression: "Space(0)", want: ""},
		{expression: "String(4, \"x\")", want: "xxxx"},
		{expression: "String(3, 65)", want: "AAA"},
		{expression: "String(0, \"x\")", want: ""},
	}
	for _, test := range textCases {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil { t.Errorf("%s: %v", test.expression, err); continue }
		got, err := value.Text()
		if err != nil || got != test.want { t.Errorf("%s = %q, want %q (err %v)", test.expression, got, test.want, err) }
	}
	numberCases := []struct { expression string; want float64 }{
		{expression: "Atn(1)", want: math.Pi/4},
		{expression: "Cos(0)", want: 1},
		{expression: "Sin(0)", want: 0},
		{expression: "Tan(0)", want: 0},
	}
	for _, test := range numberCases {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil { t.Errorf("%s: %v", test.expression, err); continue }
		number, err := runtime.Convert(value, runtime.DoubleKind)
		if err != nil { t.Errorf("%s conversion: %v", test.expression, err); continue }
		got, _ := number.Float64()
		if math.Abs(got-test.want) > 1e-9 { t.Errorf("%s = %v, want %v", test.expression, got, test.want) }
	}
	for _, expression := range []string{`Space(-1)`, `String(-1, "x")`} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil { t.Errorf("%s: expected error", expression) }
	}
}


func TestVBARndRandomizeStateAndArgumentSemantics(t *testing.T) {
	newContext := func() *EvaluationContext {
		return NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	}
	evaluate := func(t *testing.T, ctx *EvaluationContext, expression string) runtime.Variant {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
		return value
	}
	asFloat := func(t *testing.T, value runtime.Variant) float64 {
		t.Helper()
		converted, err := runtime.Convert(value, runtime.DoubleKind)
		if err != nil {
			t.Fatal(err)
		}
		result, err := converted.Float64()
		if err != nil {
			t.Fatal(err)
		}
		return result
	}

	first := newContext()
	evaluate(t, first, "Randomize(123)")
	a := asFloat(t, evaluate(t, first, "Rnd()"))
	if a < 0 || a >= 1 {
		t.Fatalf("Rnd() = %v, want [0, 1)", a)
	}
	repeated := asFloat(t, evaluate(t, first, "Rnd(0)"))
	if repeated != a {
		t.Fatalf("Rnd(0) = %v, want previous value %v", repeated, a)
	}
	next := asFloat(t, evaluate(t, first, "Rnd()"))
	if next == a {
		t.Fatalf("successive Rnd() values unexpectedly repeated: %v", a)
	}

	second := newContext()
	evaluate(t, second, "Randomize(123)")
	if got := asFloat(t, evaluate(t, second, "Rnd()")); got != a {
		t.Fatalf("same Randomize seed produced %v, want %v", got, a)
	}

	negativeA := newContext()
	negativeB := newContext()
	gotA := asFloat(t, evaluate(t, negativeA, "Rnd(-0.5)"))
	gotB := asFloat(t, evaluate(t, negativeB, "Rnd(-0.5)"))
	if gotA != gotB {
		t.Fatalf("Rnd with same negative seed differs: %v != %v", gotA, gotB)
	}
	if _, err := first.Evaluate(parseExpressionForContext("Rnd(1, 2)")); err == nil {
		t.Fatal("Rnd with too many arguments should fail")
	}
	if _, err := first.Evaluate(parseExpressionForContext("Randomize(1, 2)")); err == nil {
		t.Fatal("Randomize with too many arguments should fail")
	}
}


func TestExecuteRandomizeStatementResetsRndSequence(t *testing.T) {
	statementContext := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := statementContext.ExecuteStatement(&ast.RandomizeStatement{
		Seed: parseExpressionForContext("321"),
	}); err != nil {
		t.Fatalf("execute Randomize statement: %v", err)
	}
	statementValue, err := statementContext.Evaluate(parseExpressionForContext("Rnd()"))
	if err != nil {
		t.Fatal(err)
	}

	functionContext := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if _, err := functionContext.Evaluate(parseExpressionForContext("Randomize(321)")); err != nil {
		t.Fatal(err)
	}
	functionValue, err := functionContext.Evaluate(parseExpressionForContext("Rnd()"))
	if err != nil {
		t.Fatal(err)
	}
	statementNumber, _ := runtime.Convert(statementValue, runtime.DoubleKind)
	functionNumber, _ := runtime.Convert(functionValue, runtime.DoubleKind)
	a, _ := statementNumber.Float64()
	b, _ := functionNumber.Float64()
	if a != b {
		t.Fatalf("Randomize statement sequence = %v, function form = %v", a, b)
	}
}


func TestVBARadixStringAndValBuiltins(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	textCases := []struct { expression, want string }{
		{"Hex(255)", "FF"},
		{"Hex(16)", "10"},
		{"Hex(-1)", "FFFF"},
		{"Hex(CByte(255))", "FF"},
		{"Hex(CInt(-1))", "FFFF"},
		{"Oct(CInt(-1))", "177777"},
		{"Hex(CLngLng(-1))", "FFFFFFFFFFFFFFFF"},
		{"Oct(CLngLng(-1))", "1777777777777777777777"},
		{"Hex(-32768)", "FFFF8000"},
		{"Oct(-32768)", "37777700000"},
		{"Oct(8)", "10"},
		{"Oct(-1)", "177777"},
		{`Str(12.5)`, " 12.5"},
		{`Str(-12.5)`, "-12.5"},
		{`Str(0)`, " 0"},
		{`Str(123456789012345)`, " 123456789012345"},
		{`Str(1234567890123456)`, " 1.23456789012346E+15"},
		{`Str(0.0000123456789012345)`, " 0.0000123456789012345"},
		{`Str(CCur("1.2345"))`, " 1.2345"},
		{`Str(CCur("-1.2345"))`, "-1.2345"},
		{`Str(CDec("1234567890123456789012345678"))`, " 1.23456789012346E+27"},
		{`Str(CDec("0.1234567890123456789012345678"))`, " 0.123456789012346"},
		{`Str(CSng(1234567))`, " 1234567"},
		{`Str(CSng(12345678))`, " 1.234568E+7"},
		{`Str(CSng(1.23456789))`, " 1.234568"},
		{`Str(CSng(0.0000123456789))`, " 0.00001234568"},
	}
	for _, test := range textCases {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil { t.Errorf("%s: %v", test.expression, err); continue }
		got, err := value.Text()
		if err != nil || got != test.want { t.Errorf("%s = %q, want %q (err %v)", test.expression, got, test.want, err) }
	}
	numberCases := []struct { expression string; want float64 }{
		{`Val("  -12.5abc")`, -12.5},
		{`Val("    1615 198th Street N.E.")`, 1615198},
		{`Val(" 2 45 7")`, 2457},
		{`Val("24 and 57")`, 24},
		{`Val("")`, 0},
		{`Val("   ")`, 0},
		{`Val("2 45 7")`, 2457},
		{`Val("1	2")`, 12},
		{`Val("1,234.5")`, 1},
		{`Val("&hff")`, 255},
		{`Val("&o10")`, 8},
		{`Val("123.25xyz")`, 123.25},
		{`Val("&HFFtail")`, 255},
		{`Val("&HFFFF")`, -1},
		{`Val("&HFFFFFFFF")`, -1},
		{`Val("&O177777")`, -1},
		{`Val("&O10tail")`, 8},
		{`Val("&H8000")`, -32768},
		{`Val("&HFFFFFFFF")`, -1},
		{`Val("&H80000000")`, -2147483648},
		{`Val("&H8000000000000000")`, -9223372036854775808.0},
		{`Val("&HFFFFFFFFFFFFFFFF")`, -1},
		{`Val("&O1777777777777777777777")`, -1},
		{`Val("1.25E2rest")`, 125},
		{`Val("50%")`, 50},
		{`Val("12&")`, 12},
		{`Val("12^")`, 12},
		{`Val("12!")`, 12},
		{`Val("12#")`, 12},
		{`Val("12@")`, 12},
		{`Val("12$")`, 12},
		{`Val("%")`, 0},
		{`Val("-&H%")`, 0},
		{`Val("not numeric")`, 0},
		{`Val("1,234.5")`, 1},
	}
	for _, test := range numberCases {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil { t.Errorf("%s: %v", test.expression, err); continue }
		got, err := runtime.Convert(value, runtime.DoubleKind)
		if err != nil { t.Errorf("%s conversion: %v", test.expression, err); continue }
		number, _ := got.Float64()
		if math.Abs(number-test.want) > 1e-9 { t.Errorf("%s = %v, want %v", test.expression, number, test.want) }
	}
	for _, test := range []struct {
		input string
		end   int
		base  int
		ok    bool
	}{
		{input: "123.5E-2tail", end: 8, base: 10, ok: true},
		{input: "12E+tail", end: 2, base: 10, ok: true},
		{input: "-&HFFFF%", end: 7, base: 16, ok: true},
		{input: "&O178", end: 4, base: 8, ok: true},
		{input: "&H", ok: false},
		{input: "+", ok: false},
		{input: "word12", ok: false},
	} {
		prefix, ok := scanVBANumericPrefix(test.input)
		if ok != test.ok {
			t.Errorf("scanVBANumericPrefix(%q) ok = %v, want %v", test.input, ok, test.ok)
			continue
		}
		if ok && (prefix.end != test.end || prefix.base != test.base) {
			t.Errorf("scanVBANumericPrefix(%q) = {end:%d base:%d}, want {end:%d base:%d}", test.input, prefix.end, prefix.base, test.end, test.base)
		}
		if ok {
			got, err := parseVBANumericPrefixAt(test.input, prefix)
			if err != nil {
				t.Errorf("parseVBANumericPrefixAt(%q): %v", test.input, err)
			} else {
				want, wantErr := parseVBANumericPrefix(test.input)
				if wantErr != nil || got != want {
					t.Errorf("parseVBANumericPrefixAt(%q) = %v, %v; wrapper = %v, %v", test.input, got, err, want, wantErr)
				}
			}
		}
		if got := vbaNumericPrefixEnd(test.input); (ok && got != prefix.end) || (!ok && got != -1) {
			t.Errorf("vbaNumericPrefixEnd(%q) = %d, want shared scanner boundary", test.input, got)
		}
	}
	for _, expression := range []string{
		`Val("&H10000000000000000")`,
		`Val("&O20000000000000000000000")`,
		`Val("&H10000%")`,
		`Val("&H80000000%")`,
		`Val("&H100000000&")`,
	} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s: expected overflow/type mismatch", expression)
		}
	}
	if strconv.IntSize == 64 {
		value, err := ctx.Evaluate(parseExpressionForContext(`Val("&HFFFFFFFFFFFFFFFF^")`))
		if err != nil {
			t.Errorf("Val LongLong radix suffix: %v", err)
		} else {
			got, _ := runtime.Convert(value, runtime.DoubleKind)
			number, _ := got.Float64()
			if number != -1 {
				t.Errorf("Val LongLong radix suffix = %v, want -1", number)
			}
		}
	}
	for _, expression := range []string{`Val("50.5%")`, `Val("12.5&")`, `Val("12.5^")`, `Val("32768%")`, `Val("2147483648&")` } {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s: expected type mismatch", expression)
		}
	}
	for _, name := range []string{"Hex", "Oct"} {
		value, err := ctx.Evaluate(parseExpressionForContext(name + "(Empty)"))
		if err != nil { t.Errorf("%s(Empty): %v", name, err) } else if got, _ := value.Text(); got != "0" { t.Errorf("%s(Empty) = %q, want 0", name, got) }
		value, err = ctx.Evaluate(parseExpressionForContext(name + "(Null)"))
		if err != nil { t.Errorf("%s(Null): %v", name, err) } else if value.Kind() != runtime.NullKind { t.Errorf("%s(Null) kind = %v, want Null", name, value.Kind()) }
	}
	for _, expression := range []string{`Hex()`, `Oct(1, 2)`, `Str(1, 2)`, `Val()`} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil { t.Errorf("%s: expected arity error", expression) }
	}
}


func TestVBAStrSpecialVariantSemantics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	value, err := ctx.builtinStr([]runtime.Variant{runtime.Null()})
	if err != nil {
		t.Fatalf("Str(Null): %v", err)
	}
	if value.Kind() != runtime.NullKind {
		t.Fatalf("Str(Null) kind = %v, want Null", value.Kind())
	}

	value, err = ctx.builtinStr([]runtime.Variant{runtime.ErrorValue(13)})
	if err != nil {
		t.Fatalf("Str(Error): %v", err)
	}
	got, err := value.Text()
	if err != nil || got != "Error 13" {
		t.Fatalf("Str(Error 13) = %q, %v; want Error 13", got, err)
	}

	date := runtime.Date(time.Date(2026, time.December, 2, 8, 9, 10, 0, time.UTC))
	value, err = ctx.builtinStr([]runtime.Variant{date})
	if err != nil {
		t.Fatalf("Str(Date): %v", err)
	}
	got, err = value.Text()
	if err != nil || got != "2026-12-02 08:09:10" {
		t.Fatalf("Str(Date) = %q, %v; want 2026-12-02 08:09:10", got, err)
	}
}


type testDateStringLocale struct{}

func (testDateStringLocale) DecimalSeparator() string { return "." }
func (testDateStringLocale) GroupingSeparator() string { return "," }
func (testDateStringLocale) FormatDateString(value time.Time) string {
	if value.Year() == 1899 && value.Month() == time.December && value.Day() == 30 {
		return value.Format("3:04:05 PM")
	}
	return value.Format("1/2/2006 3:04:05 PM")
}

func TestVBAStrDateUsesHostLocaleAndLongTimeForTimeOnlyValues(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.SetFormatLocaleProvider(testDateStringLocale{}); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		date time.Time
		want string
	}{
		{name: "date time", date: time.Date(2026, time.December, 2, 8, 9, 10, 0, time.UTC), want: "12/2/2026 8:09:10 AM"},
		{name: "time only", date: time.Date(1899, time.December, 30, 8, 9, 10, 0, time.UTC), want: "8:09:10 AM"},
	}
	for _, tc := range cases {
		value, err := ctx.builtinStr([]runtime.Variant{runtime.Date(tc.date)})
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		got, err := value.Text()
		if err != nil || got != tc.want {
			t.Errorf("%s = %q, want %q (err %v)", tc.name, got, tc.want, err)
		}
	}
}

func TestVBAStrDateInvariantTimeOnlyFormat(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	value, err := ctx.builtinStr([]runtime.Variant{runtime.Date(time.Date(1899, time.December, 30, 8, 9, 10, 0, time.UTC))})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := value.Text()
	if got != "08:09:10" {
		t.Fatalf("Str(time-only Date) = %q, want %q", got, "08:09:10")
	}
}


func TestVBAValSuffixesValidateTargetTypeButReturnDouble(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cases := []struct {
		expression string
		want       float64
	}{
		{expression: `Val("12%tail")`, want: 12},
		{expression: `Val("12&tail")`, want: 12},
		{expression: `Val("12!tail")`, want: 12},
		{expression: `Val("12#tail")`, want: 12},
		{expression: `Val("12@tail")`, want: 12},
		{expression: `Val("12$tail")`, want: 12},
		{expression: `Val("&HFFFF%")`, want: -1},
	}
	for _, tc := range cases {
		value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Errorf("%s: %v", tc.expression, err)
			continue
		}
		if value.Kind() != runtime.DoubleKind {
			t.Errorf("%s returned kind %v, want Double", tc.expression, value.Kind())
			continue
		}
		got, err := value.Float64()
		if err != nil || got != tc.want {
			t.Errorf("%s = %v, want %v (err %v)", tc.expression, got, tc.want, err)
		}
	}
}

func TestVBAValSuffixRejectsTargetTypeOverflow(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, expression := range []string{
		`Val("1E100!")`,
		`Val("1E100@")`,
	} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s: expected target-type overflow", expression)
		}
	}
}

// TestVBAValSuffixKindsRespectHostIntegerWidth exercises the 32-bit host rule
// without requiring the test suite itself to run on a 32-bit machine.
func TestVBAValSuffixKindsRespectHostIntegerWidth(t *testing.T) {
	cases := []struct {
		name    string
		suffix  byte
		intSize int
		want    runtime.Kind
		ok      bool
	}{
		{name: "LongLong on 64-bit", suffix: '^', intSize: 64, want: runtime.LongLongKind, ok: true},
		{name: "LongLong unavailable on 32-bit", suffix: '^', intSize: 32, ok: false},
		{name: "Integer independent of host width", suffix: '%', intSize: 32, want: runtime.IntegerKind, ok: true},
		{name: "Long independent of host width", suffix: '&', intSize: 32, want: runtime.LongKind, ok: true},
		{name: "Currency independent of host width", suffix: '@', intSize: 32, want: runtime.CurrencyKind, ok: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := vbaValSuffixKindForIntSize(tc.suffix, tc.intSize)
			if ok != tc.ok || (ok && got != tc.want) {
				t.Fatalf("vbaValSuffixKindForIntSize(%q, %d) = (%v, %v), want (%v, %v)", tc.suffix, tc.intSize, got, ok, tc.want, tc.ok)
			}
		})
	}
}
func TestBuiltinLenBUsesUTF16AndDeclaredUDTLayout(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	textValue, err := ctx.Evaluate(parseExpressionForContext(`LenB("A😀")`))
	if err != nil { t.Fatal(err) }
	textBytes, _ := textValue.Int64()
	if textBytes != 6 { t.Fatalf("LenB UTF-16 bytes = %d, want 6", textBytes) }
	numericValue, err := ctx.Evaluate(parseExpressionForContext("LenB(CLng(1))"))
	if err != nil { t.Fatal(err) }
	numericBytes, _ := numericValue.Int64()
	if numericBytes != 4 { t.Fatalf("LenB(Long) = %d, want 4", numericBytes) }
	module := &ast.Module{Name: "LenBTypes", Declarations: []ast.Declaration{
		&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{udtField("Value", "Long")}},
	}}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	layout, err := ctx.BuildVBAUDTLayout("LenBTypes", "Record", VBAUDTLayoutProfile{StructAlignment: 4, FieldAlignment: map[runtime.Kind]int{runtime.LongKind: 4}})
	if err != nil { t.Fatal(err) }
	if err := ctx.RegisterVBAUDTLayout(layout); err != nil { t.Fatal(err) }
	udt := runtime.UserDefinedValueWithIdentity("Record", layout.TypeIdentity, map[string]runtime.Variant{"Value": runtime.Long(42)})
	length, err := ctx.builtinLenB([]runtime.Variant{udt})
	if err != nil { t.Fatal(err) }
	lengthBytes, _ := length.Int64()
	if lengthBytes != int64(layout.Size) { t.Fatalf("LenB(UDT) = %d, want %d", lengthBytes, layout.Size) }
}

func TestBuiltinLenBRejectsUnregisteredUDTIdentity(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	value := runtime.UserDefinedValueWithIdentity("Record", "foreign.record", map[string]runtime.Variant{"Value": runtime.Long(1)})
	if _, err := ctx.builtinLenB([]runtime.Variant{value}); err == nil { t.Fatal("LenB accepted UDT without matching registered layout") }
}


func TestStrCompHonorsExplicitAndModuleCompareModes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Compare: semantic.CompareBinary})
	cases := []struct {
		expression string
		want       int64
	}{
		{`StrComp("Alpha", "alpha", 0)`, -1},
		{`StrComp("Alpha", "alpha", 1)`, 0},
		{`StrComp("alpha", "Alpha", 0)`, 1},
		{`StrComp("alpha", "Alpha", 1)`, 0},
	}
	for _, tc := range cases {
		value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil {
			t.Errorf("%s: %v", tc.expression, err)
			continue
		}
		got, err := value.Int64()
		if err != nil || got != tc.want {
			t.Errorf("%s = %d, %v; want %d", tc.expression, got, err, tc.want)
		}
	}
	nullValue, err := ctx.Evaluate(parseExpressionForContext(`StrComp(Null, "x")`))
	if err != nil || nullValue.Kind() != runtime.NullKind {
		t.Fatalf("StrComp with Null = %v, %v; want Null", nullValue, err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`StrComp("a", "A", 2)`)); err == nil {
		t.Fatal("explicit Database compare must require a host collation provider")
	}
}

func TestStrCompUsesActiveModuleOptionCompare(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Compare: semantic.CompareBinary})
	module := &ast.Module{
		Name: "TextStringCompare",
		Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Compare", Value: parseExpressionForContext("Text")}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure, Name: "CompareStrings",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext(`CompareStrings = StrComp("Alpha", "alpha")`),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("TextStringCompare.CompareStrings()"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 0 {
		t.Fatalf("module Option Compare Text StrComp = %d, want 0", got)
	}
	// The module call must not change the root's Binary comparison default.
	root, err := ctx.Evaluate(parseExpressionForContext(`StrComp("Alpha", "alpha")`))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := root.Int64(); got == 0 {
		t.Fatal("root StrComp inherited module's Text comparison mode")
	}
}


func TestStringSearchAndReplaceInheritModuleCompare(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Compare: semantic.CompareBinary})
	module := &ast.Module{
		Name: "TextSearchModule",
		Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Compare", Value: parseExpressionForContext("Text")}},
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.FunctionProcedure, Name: "FindForward", ReturnType: &ast.TypeReference{Name: "Long"}, Body: parseStatementsForContext(`FindForward = InStr("aBcAb", "AB")`)},
			&ast.ProcedureDeclaration{Kind: ast.FunctionProcedure, Name: "FindReverse", ReturnType: &ast.TypeReference{Name: "Long"}, Body: parseStatementsForContext(`FindReverse = InStrRev("aBcAb", "AB")`)},
			&ast.ProcedureDeclaration{Kind: ast.FunctionProcedure, Name: "ReplaceText", ReturnType: &ast.TypeReference{Name: "String"}, Body: parseStatementsForContext(`ReplaceText = Replace("aBcAb", "AB", "x")`)},
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatal(err) }
	for _, tc := range []struct{name string; want int64}{
		{"FindForward", 1}, {"FindReverse", 4},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext("TextSearchModule."+tc.name+"()"))
		if err != nil { t.Errorf("%s: %v", tc.name, err); continue }
		if got, _ := value.Int64(); got != tc.want { t.Errorf("%s = %d, want %d", tc.name, got, tc.want) }
	}
	replaced, err := ctx.Evaluate(parseExpressionForContext("TextSearchModule.ReplaceText()"))
	if err != nil { t.Fatal(err) }
	if got, _ := replaced.Text(); got != "xcx" { t.Fatalf("ReplaceText = %q, want %q", got, "xcx") }

	// Explicit compare arguments override the module's Option Compare Text.
	binary, err := ctx.Evaluate(parseExpressionForContext(`InStr(1, "aBcAb", "AB", 0)`))
	if err != nil { t.Fatal(err) }
	if got, _ := binary.Int64(); got != 0 { t.Fatalf("explicit binary InStr = %d, want 0", got) }
	if _, err := ctx.Evaluate(parseExpressionForContext(`InStr("abc", "a", 2)`)); err == nil {
		t.Fatal("InStr database compare must require host collation")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`Replace("abc", "a", "x", 1, -1, 2)`)); err == nil {
		t.Fatal("Replace database compare must require host collation")
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`Replace("abc", "a", "x", 1, -1, 0, 99)`)); err == nil {
		t.Fatal("Replace must reject more than six arguments")
	}
}


func TestVBAIIfIntrinsicAndEagerEvaluation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cases := []struct {
		expression string
		wantText   string
		wantNumber int64
		wantKind   runtime.Kind
		text       bool
		checkKind  bool
	}{
		{expression: `IIf(True, "selected", "other")`, wantText: "selected", text: true},
		{expression: `IIf(False, "other", "selected")`, wantText: "selected", text: true},
		{expression: `IIf(1 = 1, 42, 99)`, wantNumber: 42},
		{expression: `IIf(1 = 2, 42, 99)`, wantNumber: 99},
		{expression: `IIf(True, Null, Empty)`, wantKind: runtime.NullKind, checkKind: true},
	}
	for _, test := range cases {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Errorf("%s: %v", test.expression, err)
			continue
		}
		if test.checkKind {
			if got := value.Kind(); got != test.wantKind {
				t.Errorf("%s kind = %s, want %s", test.expression, got, test.wantKind)
			}
			continue
		}
		if test.text {
			got, err := value.Text()
			if err != nil || got != test.wantText {
				t.Errorf("%s = %q, want %q (err %v)", test.expression, got, test.wantText, err)
			}
			continue
		}
		got, err := value.Int64()
		if err != nil || got != test.wantNumber {
			t.Errorf("%s = %d, want %d (err %v)", test.expression, got, test.wantNumber, err)
		}
	}

	// VBA IIf is not a short-circuit conditional: both result expressions
	// are evaluated before the function chooses one of them.
	if _, err := ctx.Evaluate(parseExpressionForContext(`IIf(True, 1, 1 / 0)`)); err == nil {
		t.Fatal("IIf must evaluate the unselected result expression")
	}
	for _, expression := range []string{`IIf(True, 1)`, `IIf(True, 1, 2, 3)`} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s: expected arity error", expression)
		}
	}
}


func TestVBAChooseIntrinsic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cases := []struct {
		expression string
		want       string
		kind       runtime.Kind
	}{
		{expression: `Choose(1, "one", "two", "three")`, want: "one", kind: runtime.StringKind},
		{expression: `Choose(2, "one", "two", "three")`, want: "two", kind: runtime.StringKind},
		{expression: `Choose(3, "one", "two", "three")`, want: "three", kind: runtime.StringKind},
		{expression: `Choose(0, "one", "two")`, kind: runtime.NullKind},
		{expression: `Choose(3, "one", "two")`, kind: runtime.NullKind},
		{expression: `Choose(1, Null, "two")`, kind: runtime.NullKind},
	}
	for _, test := range cases {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Errorf("%s: %v", test.expression, err)
			continue
		}
		if value.Kind() != test.kind {
			t.Errorf("%s kind = %v, want %v", test.expression, value.Kind(), test.kind)
			continue
		}
		if test.kind == runtime.StringKind {
			got, err := value.Text()
			if err != nil || got != test.want {
				t.Errorf("%s = %q, want %q (err %v)", test.expression, got, test.want, err)
			}
		}
	}
	for _, expression := range []string{`Choose()`, `Choose(1)`} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s: expected arity error", expression)
		}
	}
	// Like other VBA function calls, all choice expressions are evaluated
	// before Choose selects one; an error in an unselected choice is observable.
	if _, err := ctx.Evaluate(parseExpressionForContext(`Choose(1, "selected", 1 / 0)`)); err == nil {
		t.Fatal("Choose must evaluate the unselected choice expression")
	}
}


func TestVBASwitchIntrinsic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cases := []struct {
		expression string
		want       string
		kind       runtime.Kind
	}{
		{expression: `Switch(True, "first", True, "second")`, want: "first", kind: runtime.StringKind},
		{expression: `Switch(False, "first", 1 = 1, "second")`, want: "second", kind: runtime.StringKind},
		{expression: `Switch(False, "first", False, "second")`, kind: runtime.NullKind},
		{expression: `Switch(True, Null)`, kind: runtime.NullKind},
	}
	for _, test := range cases {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Errorf("%s: %v", test.expression, err)
			continue
		}
		if value.Kind() != test.kind {
			t.Errorf("%s kind = %v, want %v", test.expression, value.Kind(), test.kind)
			continue
		}
		if test.kind == runtime.StringKind {
			got, err := value.Text()
			if err != nil || got != test.want {
				t.Errorf("%s = %q, want %q (err %v)", test.expression, got, test.want, err)
			}
		}
	}
	for _, expression := range []string{`Switch()`, `Switch(True)`, `Switch(True, 1, False)`} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s: expected pair/arity error", expression)
		}
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`Switch(True, "selected", False, 1 / 0)`)); err == nil {
		t.Fatal("Switch must evaluate later test/value arguments before selecting")
	}
}


func TestRegisteredInterpreterBuiltinsAreInSemanticCatalog(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if len(ctx.builtinFunctions) == 0 {
		t.Fatal("expected interpreter built-ins to be registered")
	}
	for name := range ctx.builtinFunctions {
		if !semantic.IsVBABuiltin(name) {
			t.Errorf("interpreter registers %q but semantic built-in catalog does not recognize it", name)
		}
	}
}


func TestVBAByteStringIntrinsics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, test := range []struct {
		expression string
		want       int64
	}{
		{expression: "AscB(\"A\")", want: 65},
		{expression: "AscB(\"中\")", want: 45},
		{expression: "AscB(\"ÿ\")", want: 255},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Errorf("%s: %v", test.expression, err)
			continue
		}
		got, err := value.Int64()
		if err != nil || got != test.want {
			t.Errorf("%s = %d, want %d (err %v)", test.expression, got, test.want, err)
		}
	}

	for _, test := range []struct {
		expression string
		want       string
	}{
		{expression: "ChrB(0)", want: "\x00"},
		{expression: "ChrB(65)", want: "A"},
		{expression: "ChrB(255)", want: "ÿ"},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Errorf("%s: %v", test.expression, err)
			continue
		}
		got, err := value.Text()
		if err != nil || got != test.want {
			t.Errorf("%s = %q, want %q (err %v)", test.expression, got, test.want, err)
		}
	}
	for _, expression := range []string{`AscB("")`, "ChrB(-1)", "ChrB(256)"} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s should fail", expression)
		}
	}
}

func TestVBAArrayIntrinsicUsesModuleOptionBase(t *testing.T) {
	for _, test := range []struct {
		base int
		wantLower int64
	}{
		{base: 0, wantLower: 0},
		{base: 1, wantLower: 1},
	} {
		ctx := NewEvaluationContext(semantic.ModuleOptions{Base: test.base})
		value, err := ctx.Evaluate(parseExpressionForContext(`Array("alpha", 42)`))
		if err != nil {
			t.Fatalf("Option Base %d: %v", test.base, err)
		}
		bounds, err := value.ArrayBounds()
		if err != nil || len(bounds) != 1 || bounds[0].Lower != test.wantLower || bounds[0].Upper != test.wantLower+1 {
			t.Fatalf("Option Base %d bounds = %#v (err %v)", test.base, bounds, err)
		}
		first, err := value.ArrayAt([]int64{test.wantLower})
		if err != nil {
			t.Fatal(err)
		}
		text, err := first.Text()
		if err != nil || text != "alpha" {
			t.Fatalf("first Array element = %q (err %v)", text, err)
		}
		second, err := value.ArrayAt([]int64{test.wantLower + 1})
		if err != nil {
			t.Fatal(err)
		}
		number, err := second.Int64()
		if err != nil || number != 42 {
			t.Fatalf("second Array element = %d (err %v)", number, err)
		}
	}
}

func TestVBAArrayIntrinsicEmptyArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Base: 1})
	value, err := ctx.Evaluate(parseExpressionForContext(`Array()`))
	if err != nil {
		t.Fatal(err)
	}
	if value.Kind() != runtime.ArrayKind {
		t.Fatalf("Array() kind = %v, want Array", value.Kind())
	}
	bounds, err := value.ArrayBounds()
	if err != nil || len(bounds) != 1 || bounds[0].Lower != 1 || bounds[0].Upper != 0 {
		t.Fatalf("Array() bounds = %#v (err %v)", bounds, err)
	}
}

func TestVBALBoundAndUBoundIntrinsics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Base: 1})
	for _, test := range []struct {
		expression string
		want int64
	}{
		{expression: `LBound(Array("a", "b"))`, want: 1},
		{expression: `UBound(Array("a", "b"))`, want: 2},
		{expression: `LBound(Array("a", "b"), 1)`, want: 1},
		{expression: `UBound(Array("a", "b"), 1)`, want: 2},
		{expression: `LBound(Array())`, want: 1},
		{expression: `UBound(Array())`, want: 0},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Errorf("%s: %v", test.expression, err)
			continue
		}
		got, err := value.Int64()
		if err != nil || got != test.want {
			t.Errorf("%s = %d, want %d (err %v)", test.expression, got, test.want, err)
		}
	}
	for _, expression := range []string{
		`LBound(1)`, `UBound("not an array")`,
		`LBound(Array(1), 0)`, `UBound(Array(1), 2)`,
		`LBound()`, `UBound(Array(1), 1, 2)`,
	} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s should fail", expression)
		}
	}
}


func TestVBAFilterIntrinsic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Base: 1})
	cases := []struct {
		expression string
		want       []string
	}{
		{expression: `Filter(Array("apple", "pear", "apricot"), "ap")`, want: []string{"apple", "apricot"}},
		{expression: `Filter(Array("apple", "pear", "apricot"), "ap", False)`, want: []string{"pear"}},
		{expression: `Filter(Array("Apple", "pear", "APRICOT"), "ap", True, 1)`, want: []string{"Apple", "APRICOT"}},
		{expression: `Filter(Array("Apple", "pear"), "ap", True, 0)`, want: []string{}},
		{expression: `Filter(Array("a", "b"), "")`, want: []string{"a", "b"}},
		{expression: `Filter(Array(), "x")`, want: []string{}},
	}
	for _, test := range cases {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Errorf("%s: %v", test.expression, err)
			continue
		}
		if value.Kind() != runtime.ArrayKind {
			t.Errorf("%s returned kind %v, want Array", test.expression, value.Kind())
			continue
		}
		bounds, err := value.ArrayBounds()
		if err != nil || len(bounds) != 1 || bounds[0].Lower != 0 || bounds[0].Upper != int64(len(test.want)-1) {
			t.Errorf("%s bounds = %#v (err %v), want [0, %d]", test.expression, bounds, err, len(test.want)-1)
			continue
		}
		for i, want := range test.want {
			got, atErr := value.ArrayAt([]int64{int64(i)})
			if atErr != nil {
				t.Errorf("%s element %d: %v", test.expression, i, atErr)
				continue
			}
			text, textErr := got.Text()
			if textErr != nil || text != want {
				t.Errorf("%s element %d = %q (err %v), want %q", test.expression, i, text, textErr, want)
			}
		}
	}
	for _, expression := range []string{
		`Filter(1, "x")`, `Filter(Array(1, 2), "1")`,
		`Filter(Array("a"), "a", True, 2)`, `Filter(Array("a"), "a", True, "bad")`,
		`Filter(Array("a"), "a", "not a boolean")`, `Filter()`,
	} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s should fail", expression)
		}
	}
}

func TestVBAFilterUsesModuleCompareOptionWhenRequested(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Base: 1, Compare: semantic.CompareText})
	value, err := ctx.Evaluate(parseExpressionForContext(`Filter(Array("Apple", "pear", "APRICOT"), "ap", True, -1)`))
	if err != nil {
		t.Fatal(err)
	}
	bounds, err := value.ArrayBounds()
	if err != nil || len(bounds) != 1 || bounds[0].Lower != 0 || bounds[0].Upper != 1 {
		t.Fatalf("Filter result bounds = %#v (err %v), want [0, 1]", bounds, err)
	}
	for i, want := range []string{"Apple", "APRICOT"} {
		got, atErr := value.ArrayAt([]int64{int64(i)})
		if atErr != nil { t.Fatal(atErr) }
		text, textErr := got.Text()
		if textErr != nil || text != want { t.Errorf("Filter result[%d] = %q (err %v), want %q", i, text, textErr, want) }
	}
	if _, err := ctx.Evaluate(parseExpressionForContext(`Filter(Array("a"), "a", True, 2)`)); err != ErrUnsupportedCompare {
		t.Errorf("database compare error = %v, want ErrUnsupportedCompare", err)
	}
}

func TestVBAFilterHandlesMaximumArraySubscript(t *testing.T) {
	maximum := int64(^uint64(0) >> 1)
	source := runtime.ArrayWithLowerBound([]runtime.Variant{runtime.String("match")}, maximum)
	filtered, err := builtinFilter([]runtime.Variant{source, runtime.String("match")}, semantic.CompareBinary)
	if err != nil { t.Fatal(err) }
	values, err := filtered.Elements()
	if err != nil || len(values) != 1 { t.Fatalf("Filter result length = %d (err %v), want 1", len(values), err) }
	got, err := values[0].Text()
	if err != nil || got != "match" { t.Fatalf("Filter result = %q (err %v), want match", got, err) }
}

func TestVBASplitHonorsTextCompareAndLimit(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	cases := []struct { expression, want string }{
		{`Join(Split("aXbxc", "x", -1, 1), "|")`, "a|b|c"},
		{`Join(Split("aXbxc", "x", 2, 1), "|")`, "a|bxc"},
		{`Join(Split("aXbxc", "x", 0, 1), "|")`, ""},
		{`Join(Split("aſbSc", "s", -1, 1), "|")`, "a|b|c"},
		{`Join(Split("aXbXc", "x", -1, 0), "|")`, "aXbXc"},
	}
	for _, tc := range cases {
		value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil { t.Errorf("%s: %v", tc.expression, err); continue }
		got, err := value.Text()
		if err != nil || got != tc.want { t.Errorf("%s = %q (err %v), want %q", tc.expression, got, err, tc.want) }
	}
}

func TestVBABoundIntrinsicsRejectLongOverflow(t *testing.T) {
	cases := []struct { name string; source runtime.Variant; upper bool }{
		{name: "LBound above Long", source: runtime.ArrayWithLowerBound([]runtime.Variant{runtime.Integer(1)}, 1<<31), upper: false},
		{name: "UBound above Long", source: runtime.ArrayWithLowerBound([]runtime.Variant{runtime.Integer(1), runtime.Integer(2)}, (1<<31)-1), upper: true},
		{name: "LBound below Long", source: runtime.ArrayWithLowerBound([]runtime.Variant{runtime.Integer(1)}, -(1<<31)-1), upper: false},
	}
	for _, tc := range cases {
		name := "LBound"; if tc.upper { name = "UBound" }
		_, err := builtinArrayBound(name, []runtime.Variant{tc.source}, tc.upper)
		if !errors.Is(err, runtime.ErrOverflow) { t.Errorf("%s: error = %v, want ErrOverflow", tc.name, err) }
	}
}


func TestVBATextSearchPreservesOriginalUnicodeByteOffsets(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Compare: semantic.CompareText})
	cases := []struct { expression string; wantText string; wantNumber int64; text bool }{
		{expression: `Replace("aKb", "k", "X", 1, -1, 1)`, wantText: "aXb", text: true},
		{expression: `InStr(1, "aKb", "k", 1)`, wantNumber: 2},
		{expression: `InStrRev("aKbK", "k", -1, 1)`, wantNumber: 4},
	}
	for _, tc := range cases {
		value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil { t.Errorf("%s: %v", tc.expression, err); continue }
		if tc.text {
			got, err := value.Text()
			if err != nil || got != tc.wantText { t.Errorf("%s = %q, want %q (err %v)", tc.expression, got, tc.wantText, err) }
		} else {
			got, err := value.Int64()
			if err != nil || got != tc.wantNumber { t.Errorf("%s = %d, want %d (err %v)", tc.expression, got, tc.wantNumber, err) }
		}
	}
}


func TestVBAReplaceEmptyFindAndZeroCountAreNoOps(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true, Compare: semantic.CompareText})
	for _, expression := range []string{
		`Replace("abc", "", "x")`,
		`Replace("abc", "b", "x", 1, 0, 1)`,
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil { t.Fatalf("%s: %v", expression, err) }
		got, err := value.Text()
		if err != nil || got != "abc" { t.Fatalf("%s = %q, want unchanged abc (err %v)", expression, got, err) }
	}
}


func TestVBALenCountsUTF16CodeUnits(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	for _, tc := range []struct { expression string; want int64 }{
		{expression: `Len("A")`, want: 1},
		{expression: `Len("😀")`, want: 2},
		{expression: `Len("A😀B")`, want: 4},
		{expression: `LenB("😀")`, want: 4},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil { t.Fatalf("%s: %v", tc.expression, err) }
		got, err := value.Int64()
		if err != nil || got != tc.want { t.Errorf("%s = %d (err %v), want %d", tc.expression, got, err, tc.want) }
	}
}

func TestVBAInStrAcceptsTextCompareAndUnicodeFold(t *testing.T) {
	cases := []struct { options semantic.ModuleOptions; expression string; want int64 }{
		{options: semantic.ModuleOptions{}, expression: `InStr(1, "aKb", "k", 1)`, want: 2},
		{options: semantic.ModuleOptions{Compare: semantic.CompareText}, expression: `InStr("aKb", "k")`, want: 2},
	}
	for _, tc := range cases {
		ctx := NewEvaluationContext(tc.options)
		value, err := ctx.Evaluate(parseExpressionForContext(tc.expression))
		if err != nil { t.Fatalf("%s: %v", tc.expression, err) }
		got, err := value.Int64()
		if err != nil || got != tc.want { t.Errorf("%s = %d (err %v), want %d", tc.expression, got, err, tc.want) }
	}
}


func TestVBAMidLeftRightUseUTF16CodeUnitsLosslessly(t *testing.T) {
	source := runtime.String("A😀B")
	cases := []struct {
		name string
		fn func([]runtime.Variant) (runtime.Variant, error)
		args []runtime.Variant
		want []uint16
	}{
		{name: "Left splits pair", fn: builtinLeft, args: []runtime.Variant{source, runtime.Long(2)}, want: []uint16{'A', 0xD83D}},
		{name: "Right returns low surrogate", fn: builtinRight, args: []runtime.Variant{source, runtime.Long(2)}, want: []uint16{0xDE00, 'B'}},
		{name: "Mid high surrogate", fn: builtinMid, args: []runtime.Variant{source, runtime.Long(2), runtime.Long(1)}, want: []uint16{0xD83D}},
		{name: "Mid low surrogate", fn: builtinMid, args: []runtime.Variant{source, runtime.Long(3), runtime.Long(1)}, want: []uint16{0xDE00}},
		{name: "Mid complete pair", fn: builtinMid, args: []runtime.Variant{source, runtime.Long(2), runtime.Long(2)}, want: []uint16{0xD83D, 0xDE00}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.fn(tc.args)
			if err != nil { t.Fatal(err) }
			units, err := got.TextUTF16()
			if err != nil { t.Fatal(err) }
			if !reflect.DeepEqual(units, tc.want) { t.Fatalf("UTF-16 units = %#v, want %#v", units, tc.want) }
		})
	}
}


func TestVBAAscWChrWPreserveSurrogateCodeUnits(t *testing.T) {
	high, err := builtinChrW([]runtime.Variant{runtime.Long(int32(0xD83D))})
	if err != nil { t.Fatal(err) }
	units, err := high.TextUTF16()
	if err != nil { t.Fatal(err) }
	if !reflect.DeepEqual(units, []uint16{0xD83D}) { t.Fatalf("ChrW high surrogate = %#v", units) }
	low, err := builtinChrW([]runtime.Variant{runtime.Long(int32(0xDE00))})
	if err != nil { t.Fatal(err) }
	lowUnits, err := low.TextUTF16()
	if err != nil { t.Fatal(err) }
	if !reflect.DeepEqual(lowUnits, []uint16{0xDE00}) { t.Fatalf("ChrW low surrogate = %#v", lowUnits) }

	asc, err := builtinAscW([]runtime.Variant{high})
	if err != nil { t.Fatal(err) }
	got, err := asc.Int64()
	if err != nil || got != -10179 { t.Fatalf("AscW(high) = %d (err %v)", got, err) }
}


func TestVBAInStrUsesUTF16Positions(t *testing.T) {
	haystack := runtime.String("A😀B")
	got, err := builtinInStr([]runtime.Variant{haystack, runtime.String("B")}, semantic.CompareBinary)
	if err != nil { t.Fatal(err) }
	position, err := got.Int64()
	if err != nil || position != 4 { t.Fatalf("InStr position=%d err=%v, want 4", position, err) }

	got, err = builtinInStr([]runtime.Variant{haystack, runtime.String("😀")}, semantic.CompareBinary)
	if err != nil { t.Fatal(err) }
	position, err = got.Int64()
	if err != nil || position != 2 { t.Fatalf("InStr emoji position=%d err=%v, want 2", position, err) }
}

func TestVBAInStrRevUsesUTF16Positions(t *testing.T) {
	haystack := runtime.String("A😀B😀")
	got, err := builtinInStrRev([]runtime.Variant{haystack, runtime.String("😀")}, semantic.CompareBinary)
	if err != nil { t.Fatal(err) }
	position, err := got.Int64()
	if err != nil || position != 5 { t.Fatalf("InStrRev position=%d err=%v, want 5", position, err) }
}

func TestVBAStrReverseAndByteFunctionsPreserveUTF16(t *testing.T) {
	reversed, err := builtinStrReverse([]runtime.Variant{runtime.String("A😀")})
	if err != nil { t.Fatal(err) }
	units, err := reversed.TextUTF16()
	if err != nil { t.Fatal(err) }
	want := []uint16{0xDE00, 0xD83D, 'A'}
	if !reflect.DeepEqual(units, want) { t.Fatalf("StrReverse units=%#v want %#v", units, want) }

	char, err := builtinChrB([]runtime.Variant{runtime.Long(int32(0x3D))})
	if err != nil { t.Fatal(err) }
	charUnits, err := char.TextUTF16()
	if err != nil { t.Fatal(err) }
	if !reflect.DeepEqual(charUnits, []uint16{0x003D}) { t.Fatalf("ChrB units=%#v", charUnits) }

	byteValue, err := builtinAscB([]runtime.Variant{runtime.StringFromUTF16([]uint16{0xD83D})})
	if err != nil { t.Fatal(err) }
	got, err := byteValue.Int64()
	if err != nil || got != 0x3D { t.Fatalf("AscB=%d err=%v want 61", got, err) }
}


func TestVBAReplacePreservesUTF16CodeUnits(t *testing.T) {
	source := runtime.StringFromUTF16([]uint16{'A', 0xD83D, 0xDE00, 'B'})
	got, err := builtinReplace([]runtime.Variant{
		source,
		runtime.StringFromUTF16([]uint16{0xDE00}),
		runtime.String("X"),
	}, semantic.CompareBinary)
	if err != nil { t.Fatal(err) }
	units, err := got.TextUTF16()
	if err != nil { t.Fatal(err) }
	want := []uint16{'A', 0xD83D, 'X', 'B'}
	if !reflect.DeepEqual(units, want) { t.Fatalf("Replace units=%#v want %#v", units, want) }
}


func TestVBASplitJoinPreserveExactUTF16Payload(t *testing.T) {
	source := runtime.StringFromUTF16([]uint16{'A', 0xD83D, 0xDE00, ',', 0xD800, 'B'})
	parts, err := builtinSplit([]runtime.Variant{source, runtime.String(",")})
	if err != nil {
		t.Fatal(err)
	}
	values, err := parts.Elements()
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 2 {
		t.Fatalf("Split produced %d elements, want 2", len(values))
	}
	first, err := values[0].TextUTF16()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, []uint16{'A', 0xD83D, 0xDE00}) {
		t.Fatalf("first split part=%#v", first)
	}
	second, err := values[1].TextUTF16()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(second, []uint16{0xD800, 'B'}) {
		t.Fatalf("second split part=%#v", second)
	}
	joined, err := builtinJoin([]runtime.Variant{parts, runtime.String("|")})
	if err != nil {
		t.Fatal(err)
	}
	joinedUnits, err := joined.TextUTF16()
	if err != nil {
		t.Fatal(err)
	}
	want := []uint16{'A', 0xD83D, 0xDE00, '|', 0xD800, 'B'}
	if !reflect.DeepEqual(joinedUnits, want) {
		t.Fatalf("Join units=%#v want %#v", joinedUnits, want)
	}
}

func TestVBAStringFunctionPreservesNumericSurrogateUnit(t *testing.T) {
	got, err := builtinStringRepeat([]runtime.Variant{runtime.Long(3), runtime.Long(int32(0xD800))})
	if err != nil {
		t.Fatal(err)
	}
	units, err := got.TextUTF16()
	if err != nil {
		t.Fatal(err)
	}
	want := []uint16{0xD800, 0xD800, 0xD800}
	if !reflect.DeepEqual(units, want) {
		t.Fatalf("String units=%#v want %#v", units, want)
	}
}

func TestVBATrimPreservesIsolatedSurrogates(t *testing.T) {
	source := runtime.StringFromUTF16([]uint16{' ', '\t', 0xD800, 'X', 0xDC00, '\n'})
	got, err := builtinTrim(0)([]runtime.Variant{source})
	if err != nil {
		t.Fatal(err)
	}
	units, err := got.TextUTF16()
	if err != nil {
		t.Fatal(err)
	}
	want := []uint16{0xD800, 'X', 0xDC00}
	if !reflect.DeepEqual(units, want) {
		t.Fatalf("Trim units=%#v want %#v", units, want)
	}
}

func TestVBAFilterPreservesOriginalStringPayload(t *testing.T) {
	source := runtime.Array([]runtime.Variant{
		runtime.StringFromUTF16([]uint16{'A', 0xD800, 'B'}),
		runtime.StringFromUTF16([]uint16{'C', 0xDC00, 'D'}),
	})
	filtered, err := builtinFilter([]runtime.Variant{source, runtime.String("B")}, semantic.CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	values, err := filtered.Elements()
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 1 {
		t.Fatalf("Filter returned %d values, want 1", len(values))
	}
	units, err := values[0].TextUTF16()
	if err != nil {
		t.Fatal(err)
	}
	want := []uint16{'A', 0xD800, 'B'}
	if !reflect.DeepEqual(units, want) {
		t.Fatalf("Filter payload=%#v want %#v", units, want)
	}
}

func TestVBACaseFunctionsPreserveUnpairedSurrogates(t *testing.T) {
	source := runtime.StringFromUTF16([]uint16{'a', 0xD800, 'Z', 0xDC00})
	for _, tc := range []struct {
		name string
		fn   BuiltinFunction
		want []uint16
	}{
		{name: "LCase", fn: builtinCase(false), want: []uint16{'a', 0xD800, 'z', 0xDC00}},
		{name: "UCase", fn: builtinCase(true), want: []uint16{'A', 0xD800, 'Z', 0xDC00}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.fn([]runtime.Variant{source})
			if err != nil {
				t.Fatal(err)
			}
			units, err := got.TextUTF16()
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(units, tc.want) {
				t.Fatalf("units=%#v want %#v", units, tc.want)
			}
		})
	}
}

func TestVBAStrCompUsesUTF16BinaryOrdering(t *testing.T) {
	left := runtime.StringFromUTF16([]uint16{0xD800})
	right := runtime.StringFromUTF16([]uint16{0xD801})
	got, err := builtinStrComp([]runtime.Variant{left, right, runtime.Long(0)}, semantic.CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	value, err := got.Int64()
	if err != nil {
		t.Fatal(err)
	}
	if value >= 0 {
		t.Fatalf("StrComp result=%d, want negative ordering", value)
	}
}

func TestVBAStrCompTextModeCaseFoldPreservesSurrogates(t *testing.T) {
	left := runtime.StringFromUTF16([]uint16{'A', 0xD800})
	right := runtime.StringFromUTF16([]uint16{'a', 0xD800})
	got, err := builtinStrComp([]runtime.Variant{left, right, runtime.Long(1)}, semantic.CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	value, err := got.Int64()
	if err != nil {
		t.Fatal(err)
	}
	if value != 0 {
		t.Fatalf("text StrComp result=%d, want 0", value)
	}
}

func TestVBAUTF16TextSearchDoesNotMergeDifferentLoneSurrogates(t *testing.T) {
	haystack := runtime.StringFromUTF16([]uint16{'x', 0xD800, 'y'})
	needle := runtime.StringFromUTF16([]uint16{0xD801})
	got, err := builtinInStr([]runtime.Variant{runtime.Long(1), haystack, needle, runtime.Long(1)}, semantic.CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	position, err := got.Int64()
	if err != nil {
		t.Fatal(err)
	}
	if position != 0 {
		t.Fatalf("InStr text comparison returned %d, want 0", position)
	}
}

func TestVBAStrCompTextModeUsesUnicodeSimpleFold(t *testing.T) {
	left := runtime.String("Σ")
	right := runtime.String("ς")
	got, err := builtinStrComp([]runtime.Variant{left, right, runtime.Long(1)}, semantic.CompareBinary)
	if err != nil {
		t.Fatal(err)
	}
	value, err := got.Int64()
	if err != nil {
		t.Fatal(err)
	}
	if value != 0 {
		t.Fatalf("StrComp(Σ, ς, vbTextCompare)=%d, want 0", value)
	}
}


// Error follows MS-VBAL 6.1.2.3.1.15: ErrorNumber is Let-coerced to
// Long; values above 65535 raise Overflow and the complete signed Long range
// is accepted, with unknown negative HRESULTs using the application-defined fallback.
// and an omitted argument uses the most recently raised error (not Err.Number).
func TestVBAErrorFunctionProtocolCases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	textCases := []struct {
		expression string
		want       string
	}{
		{expression: "Error()", want: ""},
		{expression: "Error$()", want: ""},
		{expression: "Error(0)", want: ""},
		{expression: "Error(11)", want: "Division by zero"},
		{expression: "Error$(11)", want: "Division by zero"},
		{expression: "Error(\"11\")", want: "Division by zero"},
		{expression: "Error(10.5)", want: "This array is fixed or temporarily locked"},
		{expression: "Error(11.5)", want: "Application-defined or object-defined error"},
		{expression: "Error(65535)", want: "Application-defined or object-defined error"},
		{expression: "Error(-2147221503)", want: "Application-defined or object-defined error"},
		{expression: "Error(-2147221504)", want: "Application-defined or object-defined error"},
		{expression: "Error(-2147155969)", want: "Application-defined or object-defined error"},
		{expression: "Error(-2147483648)", want: "Application-defined or object-defined error"},
		{expression: "Error(-2147352500)", want: "Application-defined or object-defined error"},
		{expression: "Error(-1)", want: "Application-defined or object-defined error"},
	}
	for _, test := range textCases {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Errorf("%s: %v", test.expression, err)
			continue
		}
		got, err := value.Text()
		if err != nil || got != test.want {
			t.Errorf("%s = %q, want %q (err %v)", test.expression, got, test.want, err)
		}
	}

	// Values outside the signed Long range, above the documented positive
	// error-number limit, or invalid in type/arity remain rejected.
	for _, expression := range []string{
		"Error(65536)", "Error(2147483648)", "Error(-2147483649)",
		"Error(\"not a number\")", "Error(Null)", "Error(1, 2)",
	} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s: expected an error", expression)
		}
	}

	if err := ctx.DeclareVariable("result", runtime.Double(0)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("On Error Resume Next\nresult = 1 / 0")); err != nil {
		t.Fatalf("record runtime error: %v", err)
	}
	for _, expression := range []string{"Error()", "Error$()", "Err.Description"} {
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
		got, err := value.Text()
		if err != nil || got != "Division by zero" {
			t.Errorf("%s = %q, want %q (err %v)", expression, got, "Division by zero", err)
		}
	}

}


// CVErr accepts the complete unsigned 16-bit error-number range and rejects
// values outside that range or an invalid argument count.
func TestVBACVErrBuiltinProtocolCases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	for _, number := range []int32{0, 1, 32767, 65535} {
		if _, err := ctx.builtinCVErr([]runtime.Variant{runtime.Long(number)}); err != nil {
			t.Errorf("CVErr(%d): %v", number, err)
		}
	}
	for _, args := range [][]runtime.Variant{
		nil,
		{runtime.Long(-1)},
		{runtime.Long(65536)},
		{runtime.Long(1), runtime.Long(2)},
	} {
		if _, err := ctx.builtinCVErr(args); err == nil {
			t.Errorf("CVErr(%v): expected argument validation error", args)
		}
	}
}


// TestVBACVErrAndErrorBuiltins covers the public Error and CVErr intrinsic
// boundaries without creating a separate test file for this builtin module.
func TestVBACVErrAndErrorBuiltins(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})

	for _, number := range []int64{0, 1, 32767, 65535} {
		value, err := ctx.builtinCVErr([]runtime.Variant{runtime.Long(int32(number))})
		if err != nil {
			t.Fatalf("CVErr(%d): %v", number, err)
		}
		if value.Kind() != runtime.ErrorKind {
			t.Errorf("CVErr(%d) kind = %s, want Error", number, value.Kind())
		}
		code, err := value.ErrorCode()
		if err != nil || int64(code) != number {
			t.Errorf("CVErr(%d) code = %d, %v; want %d", number, code, err, number)
		}
	}

	for _, argument := range []runtime.Variant{
		runtime.Long(-1),
		runtime.Long(65536),
		runtime.String("not an error number"),
	} {
		if _, err := ctx.builtinCVErr([]runtime.Variant{argument}); err == nil {
			t.Errorf("CVErr(%v) should reject an out-of-range or nonnumeric value", argument)
		}
	}

	for _, test := range []struct {
		number int32
		want   string
	}{
		{number: 0, want: ""},
		{number: 1004, want: "Application-defined or object-defined error"},
		{number: 65535, want: "Application-defined or object-defined error"},
	} {
		value, err := ctx.builtinError([]runtime.Variant{runtime.Long(test.number)})
		if err != nil {
			t.Fatalf("Error(%d): %v", test.number, err)
		}
		got, err := value.Text()
		if err != nil || got != test.want {
			t.Errorf("Error(%d) = %q, %v; want %q", test.number, got, err, test.want)
		}
	}

	if value, err := ctx.builtinError(nil); err != nil {
		t.Fatalf("Error() without a current error: %v", err)
	} else if got, textErr := value.Text(); textErr != nil || got != "" {
		t.Errorf("Error() without a current error = %q, %v; want empty string", got, textErr)
	}
	if _, err := ctx.builtinError([]runtime.Variant{runtime.Long(1), runtime.Long(2)}); err == nil {
		t.Fatal("Error with more than one argument should fail")
	}

	// Known Automation HRESULTs resolve to their corresponding VBA errors;
	// unknown negative values retain the application-defined fallback.
	for _, test := range []struct {
		hresult int32
		want string
	}{
		{-2147352571, "Type mismatch"}, // DISP_E_TYPEMISMATCH -> 13
		{-2147352566, "Overflow"},      // DISP_E_OVERFLOW -> 6
		{-2147352567, "Automation error"}, // DISP_E_EXCEPTION -> 440
		{-2147483648, "Application-defined or object-defined error"},
	} {
		value, err := ctx.builtinError([]runtime.Variant{runtime.Long(test.hresult)})
		if err != nil {
			t.Errorf("Error(%d): %v", test.hresult, err)
			continue
		}
		got, textErr := value.Text()
		if textErr != nil || got != test.want {
			t.Errorf("Error(%d) = %q, %v; want %q", test.hresult, got, textErr, test.want)
		}
	}

	for _, arguments := range [][]runtime.Variant{
		nil,
		{runtime.Long(1), runtime.Long(2)},
	} {
		if _, err := ctx.builtinCVErr(arguments); err == nil {
			t.Errorf("CVErr with %d arguments should fail", len(arguments))
		}
	}
}


func TestVBAMacIDBuiltin(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, test := range []struct {
		expression string
		want       int64
	}{
		{expression: `MacID("TEXT")`, want: 0x54455854},
		{expression: `MacID("OBIN")`, want: 0x4f42494e},
		{expression: `MacID("XLS8")`, want: 0x584c5338},
	} {
		value, err := ctx.Evaluate(parseExpressionForContext(test.expression))
		if err != nil {
			t.Errorf("%s: %v", test.expression, err)
			continue
		}
		if value.Kind() != runtime.LongKind {
			t.Errorf("%s kind = %s, want Long", test.expression, value.Kind())
		}
		if got, err := value.Int64(); err != nil || got != test.want {
			t.Errorf("%s = %d, want %d (err %v)", test.expression, got, test.want, err)
		}
	}
	for _, expression := range []string{
		`MacID("")`,
		`MacID("ABC")`,
		`MacID("ABCDE")`,
		`MacID("中ABC")`,
		`MacID("TEXT", "OBIN")`,
		`MacID()`,
	} {
		if _, err := ctx.Evaluate(parseExpressionForContext(expression)); err == nil {
			t.Errorf("%s: expected validation error", expression)
		}
	}
}


func TestVBAMacIDPreservesAllFourByteValues(t *testing.T) {
	// MacID packs the four input bytes directly; it must not impose a
	// printable-ASCII restriction or reinterpret the high bit as a rune.
	input := runtime.String(string([]byte{0x00, 0x7f, 0x80, 0xff}))
	value, err := builtinMacID([]runtime.Variant{input})
	if err != nil {
		t.Fatalf("MacID four-byte value: %v", err)
	}
	if value.Kind() != runtime.LongKind {
		t.Fatalf("MacID kind = %s, want Long", value.Kind())
	}
	got, err := value.Int64()
	if err != nil {
		t.Fatal(err)
	}
	const want int64 = 0x007f80ff
	if got != want {
		t.Fatalf("MacID packed value = %#x, want %#x", got, want)
	}

	negative, err := builtinMacID([]runtime.Variant{runtime.String(string([]byte{0xff, 'A', 'B', 'C'}))})
	if err != nil {
		t.Fatalf("MacID high-bit signature: %v", err)
	}
	negativeValue, err := negative.Int64()
	if err != nil {
		t.Fatal(err)
	}
	negativeBits := uint32(0xff414243)
	wantNegative := int64(int32(negativeBits))
	if negativeValue != wantNegative {
		t.Fatalf("MacID high-bit signature = %d, want signed Long %d", negativeValue, wantNegative)
	}
}


func TestVBAMacIDAcceptsEverySingleByteAtEveryPosition(t *testing.T) {
	// The OSType payload is four raw bytes. Exhaust each byte value at each
	// position so future text/rune normalization cannot silently narrow the
	// accepted byte domain or change the big-endian packing order.
	for position := 0; position < 4; position++ {
		for value := 0; value <= 0xff; value++ {
			input := []byte{0x11, 0x22, 0x33, 0x44}
			input[position] = byte(value)
			got, err := builtinMacID([]runtime.Variant{runtime.String(string(input))})
			if err != nil {
				t.Fatalf("position %d byte 0x%02x: %v", position, value, err)
			}
			wantBits := uint32(input[0])<<24 | uint32(input[1])<<16 | uint32(input[2])<<8 | uint32(input[3])
			want := int64(int32(wantBits))
			actual, err := got.Int64()
			if err != nil || got.Kind() != runtime.LongKind || actual != want {
				t.Fatalf("position %d byte 0x%02x: kind=%s value=%d err=%v; want signed Long %d",
					position, value, got.Kind(), actual, err, want)
			}
		}
	}
}


type arrayBuiltinReferenceState struct {
	clones   int
	releases int
}

type arrayBuiltinObjectReference struct {
	state  *arrayBuiltinReferenceState
	closed bool
}

func (r *arrayBuiltinObjectReference) CloneAutomationObjectReference() (runtime.Object, error) {
	r.state.clones++
	return &arrayBuiltinObjectReference{state: r.state}, nil
}

func (r *arrayBuiltinObjectReference) Close() error {
	if !r.closed {
		r.closed = true
		r.state.releases++
	}
	return nil
}

func TestArrayBuiltinReleasesEarlierObjectArgumentsWhenLaterEvaluationFails(t *testing.T) {
	state := &arrayBuiltinReferenceState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(&arrayBuiltinObjectReference{state: state})); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("Array(obj, MissingArrayArgument())")); err == nil {
		t.Fatal("Array with an invalid later argument unexpectedly succeeded")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("object reference clone/release mismatch after failed Array evaluation: clones=%d releases=%d", state.clones, state.releases)
	}
}

func TestArrayBuiltinPreflightsAllArgumentsBeforeEvaluation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	calls := 0
	if err := ctx.RegisterBuiltinFunction("ArraySideEffect", func([]runtime.Variant) (runtime.Variant, error) {
		calls++
		return runtime.Long(1), nil
	}); err != nil {
		t.Fatal(err)
	}
	_, err := ctx.Evaluate(parseExpressionForContext("Array(ArraySideEffect(), named:=2)"))
	if err == nil {
		t.Fatal("Array with a named argument unexpectedly succeeded")
	}
	if calls != 0 {
		t.Fatalf("earlier argument evaluations = %d, want 0 for malformed argument list", calls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatal(err)
	}
}



func TestArrayBuiltinTransfersSuccessfulObjectArgumentsToResult(t *testing.T) {
	state := &arrayBuiltinReferenceState{}
	source := &arrayBuiltinObjectReference{state: state}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(source)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("Array(obj)"))
	if err != nil {
		t.Fatalf("evaluate Array: %v", err)
	}
	if value.Kind() != runtime.ArrayKind {
		t.Fatalf("Array result kind = %s, want Array", value.Kind())
	}
	element, err := value.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read Array result element: %v", err)
	}
	object, err := element.Object()
	closeElementErr := runtime.CloseOwnedObjectReferences(element)
	if err != nil || object == source || closeElementErr != nil {
		t.Fatalf("Array result element = %p, object err=%v, close err=%v; want an independently retained object reference", object, err, closeElementErr)
	}
	if state.clones < 2 {
		t.Fatalf("object reference clone count before result cleanup = %d, want environment and Array ownership clones", state.clones)
	}
	if !runtime.HasOwnedObjectReferences(value) {
		t.Fatalf("Array result did not retain the evaluated object's ownership (clones=%d releases=%d)", state.clones, state.releases)
	}
	if err := runtime.CloseOwnedObjectReferences(value); err != nil {
		t.Fatalf("close Array result: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.clones != state.releases {
		t.Fatalf("object reference clone/release mismatch after successful Array evaluation: clones=%d releases=%d", state.clones, state.releases)
	}
}
