package parser

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/token"
)

func parseStatements(t *testing.T, src string) []ast.Statement {
	t.Helper()
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	stmts, diags := New(tokens).ParseStatements()
	if len(diags) != 0 {
		t.Fatalf("parser diagnostics: %+v", diags)
	}
	return stmts
}

func TestParseAssignmentAndExpressionStatements(t *testing.T) {
	stmts := parseStatements(t, "x = 1\nx")
	if len(stmts) != 2 {
		t.Fatalf("got %d statements", len(stmts))
	}
	if _, ok := stmts[0].(*ast.AssignmentStatement); !ok {
		t.Fatalf("first = %#v", stmts[0])
	}
	if _, ok := stmts[1].(*ast.ExpressionStatement); !ok {
		t.Fatalf("second = %#v", stmts[1])
	}
}

func TestParseBlockIfElse(t *testing.T) {
	src := "If ready Then\n    result = 1\nElse\n    result = 0\nEnd If"
	stmts := parseStatements(t, src)
	if len(stmts) != 1 {
		t.Fatalf("got %d statements", len(stmts))
	}
	stmt, ok := stmts[0].(*ast.IfStatement)
	if !ok {
		t.Fatalf("statement = %#v", stmts[0])
	}
	if len(stmt.Branches) != 1 || len(stmt.Branches[0].Body) != 1 || len(stmt.ElseBody) != 1 {
		t.Fatalf("unexpected If structure: %#v", stmt)
	}
	if !stmt.Branches[0].GetSpan().IsValid() {
		t.Fatalf("If branch has invalid source span: %#v", stmt.Branches[0])
	}
}

func TestParseSingleLineIf(t *testing.T) {
	stmts := parseStatements(t, "If ready Then result = 1 Else result = 0")
	if len(stmts) != 1 {
		t.Fatalf("got %d statements", len(stmts))
	}
	stmt := stmts[0].(*ast.IfStatement)
	if len(stmt.Branches[0].Body) != 1 || len(stmt.ElseBody) != 1 {
		t.Fatalf("unexpected single-line If: %#v", stmt)
	}
}

func TestParseSingleLineIfMultipleColonSeparatedStatements(t *testing.T) {
	stmts := parseStatements(t, "If ready Then first = 1: second = 2 Else third = 3: fourth = 4")
	if len(stmts) != 1 {
		t.Fatalf("got %d top-level statements, want one If statement", len(stmts))
	}
	stmt, ok := stmts[0].(*ast.IfStatement)
	if !ok || len(stmt.Branches) != 1 {
		t.Fatalf("statement = %#v, want one-branch If", stmts[0])
	}
	if got := len(stmt.Branches[0].Body); got != 2 {
		t.Fatalf("Then body has %d statements, want 2: %#v", got, stmt.Branches[0].Body)
	}
	if got := len(stmt.ElseBody); got != 2 {
		t.Fatalf("Else body has %d statements, want 2: %#v", got, stmt.ElseBody)
	}
}

func TestParseSingleLineIfMultipleStatementsWithoutElse(t *testing.T) {
	stmts := parseStatements(t, "If ready Then first = 1: second = 2")
	if len(stmts) != 1 {
		t.Fatalf("got %d top-level statements, want one If statement", len(stmts))
	}
	stmt, ok := stmts[0].(*ast.IfStatement)
	if !ok || len(stmt.Branches) != 1 || len(stmt.Branches[0].Body) != 2 || len(stmt.ElseBody) != 0 {
		t.Fatalf("unexpected single-line If: %#v", stmts[0])
	}
}

func TestParseNestedSingleLineIfBindsElseToNearestIf(t *testing.T) {
	stmts := parseStatements(t, "If outer Then If inner Then first = 1 Else second = 2 Else third = 3")
	if len(stmts) != 1 {
		t.Fatalf("got %d top-level statements, want one If statement", len(stmts))
	}
	outer, ok := stmts[0].(*ast.IfStatement)
	if !ok || len(outer.Branches) != 1 || len(outer.Branches[0].Body) != 1 || len(outer.ElseBody) != 1 {
		t.Fatalf("unexpected outer If: %#v", stmts[0])
	}
	inner, ok := outer.Branches[0].Body[0].(*ast.IfStatement)
	if !ok || len(inner.ElseBody) != 1 || len(inner.Branches[0].Body) != 1 {
		t.Fatalf("unexpected nested If: %#v", outer.Branches[0].Body[0])
	}
}

func TestParseNestedIfInsideSingleLineElseBranch(t *testing.T) {
	stmts := parseStatements(t, "If outer Then first = 1 Else If inner Then second = 2 Else third = 3")
	if len(stmts) != 1 {
		t.Fatalf("got %d top-level statements, want one If statement", len(stmts))
	}
	outer, ok := stmts[0].(*ast.IfStatement)
	if !ok || len(outer.ElseBody) != 1 {
		t.Fatalf("unexpected outer If: %#v", stmts[0])
	}
	inner, ok := outer.ElseBody[0].(*ast.IfStatement)
	if !ok || len(inner.Branches[0].Body) != 1 || len(inner.ElseBody) != 1 {
		t.Fatalf("unexpected nested If in Else branch: %#v", outer.ElseBody[0])
	}
}

func TestParseLabelAndGoTo(t *testing.T) {
	stmts := parseStatements(t, "retry:\nGoTo retry")
	if len(stmts) != 2 {
		t.Fatalf("got %d statements", len(stmts))
	}
	if _, ok := stmts[0].(*ast.LabelStatement); !ok {
		t.Fatalf("first = %#v", stmts[0])
	}
	if jump, ok := stmts[1].(*ast.GoToStatement); !ok || jump.Label != "retry" {
		t.Fatalf("second = %#v", stmts[1])
	}
}

func TestParseUnparenthesizedProcedureCalls(t *testing.T) {
	for _, source := range []string{
		"Foo value",
		"Foo first, second",
		"Call Foo(value)",
		"Call Foo first, second",
		"Call Foo",
		"obj.Run value",
	} {
		statements := parseStatements(t, source)
		if len(statements) != 1 {
			t.Fatalf("%s: got %d statements, want 1", source, len(statements))
		}
		expression, ok := statements[0].(*ast.ExpressionStatement)
		if !ok {
			t.Fatalf("%s: statement = %T, want ExpressionStatement", source, statements[0])
		}
		call, ok := expression.Expression.(*ast.CallExpression)
		if !ok {
			t.Fatalf("%s: expression = %T, want CallExpression", source, expression.Expression)
		}
		if source == "Foo first, second" || source == "Call Foo first, second" {
			if len(call.Arguments) != 2 {
				t.Fatalf("%s: got %d arguments, want 2", source, len(call.Arguments))
			}
		}
	}
}

// An unparenthesized call may omit positional arguments, exactly like the
// parenthesized form. The omission must occupy its own slot so the binding
// plan keeps later arguments aligned with their declared parameters.
func TestParseUnparenthesizedCallPreservesOmittedArgumentPlaceholders(t *testing.T) {
	statements := parseStatements(t, "obj.Run counter, , 3, 4")
	expression, ok := statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement = %T, want ExpressionStatement", statements[0])
	}
	call, ok := expression.Expression.(*ast.CallExpression)
	if !ok {
		t.Fatalf("expression = %T, want CallExpression", expression.Expression)
	}
	if len(call.Arguments) != 4 {
		t.Fatalf("got %d arguments, want 4", len(call.Arguments))
	}
	if _, ok := call.Arguments[1].Value.(*ast.MissingExpression); !ok {
		t.Fatalf("argument 1 = %T, want MissingExpression placeholder", call.Arguments[1].Value)
	}
	for _, index := range []int{0, 2, 3} {
		if _, ok := call.Arguments[index].Value.(*ast.MissingExpression); ok {
			t.Fatalf("argument %d was unexpectedly treated as omitted", index)
		}
	}
}

func TestParseUnparenthesizedCallRejectsTrailingComma(t *testing.T) {	tokens, _ := lexer.New("Foo first,").Scan()
	statements, diagnostics := New(tokens).ParseStatements()
	if len(statements) != 0 || len(diagnostics) == 0 {
		t.Fatalf("statements=%#v diagnostics=%+v; expected syntax diagnostic", statements, diagnostics)
	}
}

func TestParseIdentifierExpressionIsNotMistakenForCall(t *testing.T) {
	statements := parseStatements(t, "value")
	if len(statements) != 1 {
		t.Fatalf("got %d statements, want 1", len(statements))
	}
	expression := statements[0].(*ast.ExpressionStatement).Expression
	if _, ok := expression.(*ast.IdentifierExpression); !ok {
		t.Fatalf("expression = %T, want IdentifierExpression", expression)
	}
}

func TestParseReDimAndEraseStatements(t *testing.T) {
	statements := parseStatements(t, "ReDim values(1 To 3, -2 To 2)\nReDim Preserve values(1 To 3, -2 To 4)\nErase values, cache")
	if len(statements) != 3 {
		t.Fatalf("got %d statements, want 3", len(statements))
	}
	first, ok := statements[0].(*ast.ReDimStatement)
	if !ok || first.Preserve || len(first.Targets) != 1 {
		t.Fatalf("first statement = %#v, want non-Preserve ReDim", statements[0])
	}
	if first.Targets[0].Name != "values" || len(first.Targets[0].Dimensions) != 2 {
		t.Fatalf("first ReDim target = %#v, want two dimensions", first.Targets[0])
	}
	if first.Targets[0].Dimensions[0].Lower == nil || first.Targets[0].Dimensions[1].Lower == nil {
		t.Fatalf("explicit lower bounds were not preserved: %#v", first.Targets[0].Dimensions)
	}
	second, ok := statements[1].(*ast.ReDimStatement)
	if !ok || !second.Preserve || len(second.Targets) != 1 {
		t.Fatalf("second statement = %#v, want ReDim Preserve", statements[1])
	}
	erase, ok := statements[2].(*ast.EraseStatement)
	if !ok || len(erase.Names) != 2 || erase.Names[0] != "values" || erase.Names[1] != "cache" {
		t.Fatalf("third statement = %#v, want Erase values, cache", statements[2])
	}
}

func TestReDimAndEraseParserRejectInvalidTargets(t *testing.T) {
	cases := []string{
		"ReDim",
		"ReDim values",
		"Erase",
		"Erase values,",
	}
	for _, source := range cases {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("statements=%#v diagnostics=%+v, want a syntax diagnostic", statements, diagnostics)
			}
		})
	}
}

func TestParseResumeModes(t *testing.T) {
	for _, tc := range []struct {
		source string
		mode   ast.ResumeMode
		label  string
	}{
		{source: "Resume", mode: ast.ResumeCurrent},
		{source: "Resume Next", mode: ast.ResumeNextStatement},
		{source: "Resume Retry", mode: ast.ResumeLabel, label: "Retry"},
	} {
		statements := parseStatements(t, tc.source)
		if len(statements) != 1 {
			t.Fatalf("%q: got %d statements", tc.source, len(statements))
		}
		got, ok := statements[0].(*ast.ResumeStatement)
		if !ok || got.Mode != tc.mode || got.Label != tc.label {
			t.Fatalf("%q: got %#v, want mode=%d label=%q", tc.source, statements[0], tc.mode, tc.label)
		}
	}
}

func TestParseWidthFileStatement(t *testing.T) {
	statements := parseStatements(t, "Width #1, 120")
	if len(statements) != 1 {
		t.Fatalf("got %d statements, want 1", len(statements))
	}
	statement, ok := statements[0].(*ast.WidthFileStatement)
	if !ok {
		t.Fatalf("statement = %T, want WidthFileStatement", statements[0])
	}
	if statement.FileNumber == nil || statement.LineWidth == nil {
		t.Fatalf("Width statement operands missing: %#v", statement)
	}
	if !statement.GetSpan().IsValid() {
		t.Fatalf("Width statement has invalid span: %#v", statement.GetSpan())
	}
}

func TestWidthFileStatementRequiresMarkedFileNumberAndWidth(t *testing.T) {
	for _, source := range []string{"Width 1, 80", "Width #1", "Width #, 80", "Width #1,"} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("accepted invalid Width statement: statements=%#v diagnostics=%+v", statements, diagnostics)
			}
		})
	}
}

func TestParseResetFileStatement(t *testing.T) {
	statements := parseStatements(t, "Reset")
	if len(statements) != 1 {
		t.Fatalf("got %d statements, want 1", len(statements))
	}
	statement, ok := statements[0].(*ast.ResetFileStatement)
	if !ok {
		t.Fatalf("statement = %T, want ResetFileStatement", statements[0])
	}
	if !statement.GetSpan().IsValid() {
		t.Fatalf("Reset statement has invalid span: %#v", statement.GetSpan())
	}
}

func TestResetFileStatementRejectsOperands(t *testing.T) {
	for _, source := range []string{"Reset 1", "Reset #1", "Reset, 2"} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("accepted invalid Reset: statements=%#v diagnostics=%+v", statements, diagnostics)
			}
		})
	}
}

func TestParseOpenCloseFileStatements(t *testing.T) {
	statements := parseStatements(t, "Open \"input.txt\" For Input As #1\nOpen path For Binary Access Read Write As #FreeFile(0)\nClose #1, #2\nClose")
	if len(statements) != 4 {
		t.Fatalf("got %d statements, want 4", len(statements))
	}
	openInput, ok := statements[0].(*ast.OpenFileStatement)
	if !ok || openInput.Mode != ast.VBAFileInput || openInput.Access != ast.VBAFileRead {
		t.Fatalf("first statement = %#v", statements[0])
	}
	openBinary, ok := statements[1].(*ast.OpenFileStatement)
	if !ok || openBinary.Mode != ast.VBAFileBinary || openBinary.Access != ast.VBAFileReadWrite {
		t.Fatalf("second statement = %#v", statements[1])
	}
	closeSome, ok := statements[2].(*ast.CloseFileStatement)
	if !ok || closeSome.All || len(closeSome.FileNumbers) != 2 {
		t.Fatalf("third statement = %#v", statements[2])
	}
	closeAll, ok := statements[3].(*ast.CloseFileStatement)
	if !ok || !closeAll.All {
		t.Fatalf("fourth statement = %#v", statements[3])
	}
}

// MS-VBAL §5.4.5.1.1 defines file-number as either a marked (#expr)
// or unmarked expression. Keep both spellings covered in this single
// parser statement test file.
func TestParseUnmarkedFileNumbers(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   any
	}{
		{name: "Open", source: `Open "unmarked.txt" For Input As 1`, want: (*ast.OpenFileStatement)(nil)},
		{name: "Close", source: `Close 1, 2`, want: (*ast.CloseFileStatement)(nil)},
		{name: "Get", source: `Get 1, value`, want: (*ast.GetFileStatement)(nil)},
		{name: "Put", source: `Put 1, value`, want: (*ast.PutFileStatement)(nil)},
		{name: "Seek", source: `Seek 1, 2`, want: (*ast.SeekFileStatement)(nil)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			statements := parseStatements(t, test.source)
			if len(statements) != 1 {
				t.Fatalf("got %d statements, want 1", len(statements))
			}
			switch test.want.(type) {
			case *ast.OpenFileStatement:
				if _, ok := statements[0].(*ast.OpenFileStatement); !ok {
					t.Fatalf("statement = %T, want OpenFileStatement", statements[0])
				}
			case *ast.CloseFileStatement:
				if _, ok := statements[0].(*ast.CloseFileStatement); !ok {
					t.Fatalf("statement = %T, want CloseFileStatement", statements[0])
				}
			case *ast.GetFileStatement:
				if _, ok := statements[0].(*ast.GetFileStatement); !ok {
					t.Fatalf("statement = %T, want GetFileStatement", statements[0])
				}
			case *ast.PutFileStatement:
				if _, ok := statements[0].(*ast.PutFileStatement); !ok {
					t.Fatalf("statement = %T, want PutFileStatement", statements[0])
				}
			case *ast.SeekFileStatement:
				if _, ok := statements[0].(*ast.SeekFileStatement); !ok {
					t.Fatalf("statement = %T, want SeekFileStatement", statements[0])
				}
			}
		})
	}
}

func TestParseOpenFileLockModes(t *testing.T) {
	tests := []struct {
		source string
		want   ast.VBAFileLock
	}{
		{`Open "shared.txt" For Output Shared As #1`, ast.VBAFileShared},
		{`Open "read.txt" For Binary Access Read Lock Read As #2`, ast.VBAFileLockRead},
		{`Open "write.txt" For Binary Access Write Lock Write As #3`, ast.VBAFileLockWrite},
		{`Open "both.txt" For Random Lock Read Write As #4`, ast.VBAFileLockReadWrite},
	}
	for _, test := range tests {
		stmt, ok := parseStatements(t, test.source)[0].(*ast.OpenFileStatement)
		if !ok || !stmt.LockSpecified || stmt.Lock != test.want {
			t.Errorf("%s: statement = %#v, want lock %d", test.source, stmt, test.want)
		}
	}
	stmt, ok := parseStatements(t, `Open "default.txt" For Input As #5`)[0].(*ast.OpenFileStatement)
	if !ok || stmt.LockSpecified || stmt.Lock != ast.VBAFileShared {
		t.Fatalf("omitted lock should preserve implicit Shared: %#v", stmt)
	}
}

func TestParseOpenAppendDefaultsToReadWriteAccess(t *testing.T) {
	stmt, ok := parseStatements(t, `Open "append.txt" For Append As #6`)[0].(*ast.OpenFileStatement)
	if !ok || stmt.Access != ast.VBAFileReadWrite {
		t.Fatalf("Append default access = %#v, want Read Write", stmt)
	}
}

func TestParseOpenRandomFileRecordLength(t *testing.T) {
	statements := parseStatements(t, "Open \"records.dat\" For Random As #3 Len = 16")
	stmt, ok := statements[0].(*ast.OpenFileStatement)
	if !ok || stmt.Mode != ast.VBAFileRandom || stmt.RecordLength == nil {
		t.Fatalf("Random Open statement = %#v", statements[0])
	}
}

func TestOpenFileParserRejectsIncompleteClauses(t *testing.T) {
	for _, source := range []string{
		"Open \"x\" Input As #1",
		"Open \"x\" For Unknown As #1",
		"Open \"x\" For Random As #1 Len",
		"Open \"x\" For Random As #1 Len =",
		"Open \"x\" For Input As #",
		"Open \"x\" For Input As",
		"Open \"x\" For Binary Lock As #1",
		"Open \"x\" For Binary Lock Execute As #1",
		"Close #1,",
		"Close ,",
	} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("statements=%#v diagnostics=%+v; expected parse error", statements, diagnostics)
			}
		})
	}
}

func TestParsePrintFileStatement(t *testing.T) {
	statements := parseStatements(t, "Print #1, \"hello\"; value, 42;")
	if len(statements) != 1 {
		t.Fatalf("got %d statements", len(statements))
	}
	stmt, ok := statements[0].(*ast.PrintFileStatement)
	if !ok || len(stmt.Items) != 3 || stmt.TrailingSeparator != token.Semicolon {
		t.Fatalf("Print statement = %#v", statements[0])
	}
}

func TestParseLineInputFileStatement(t *testing.T) {
	statements := parseStatements(t, "Line Input #1, lineText")
	stmt, ok := statements[0].(*ast.LineInputFileStatement)
	if !ok || stmt.Target == nil || stmt.FileNumber == nil {
		t.Fatalf("Line Input statement = %#v", statements[0])
	}
}

func TestParseWriteAndInputFileStatements(t *testing.T) {
	statements := parseStatements(t, "Write #1, name, age, active\nInput #1, name, age, active")
	if len(statements) != 2 {
		t.Fatalf("got %d statements", len(statements))
	}
	write, ok := statements[0].(*ast.WriteFileStatement)
	if !ok || len(write.Values) != 3 {
		t.Fatalf("Write # = %#v", statements[0])
	}
	input, ok := statements[1].(*ast.InputFileStatement)
	if !ok || len(input.Targets) != 3 {
		t.Fatalf("Input # = %#v", statements[1])
	}
}

func TestWriteInputParserRejectsMissingFields(t *testing.T) {
	for _, source := range []string{"Write #1,", "Input #1,", "Write #, 1"} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("accepted invalid source: %#v", statements)
			}
		})
	}
}

func TestParseGetPutSeekFileStatements(t *testing.T) {
	statements := parseStatements(t, "Get #1, buffer\nGet #1, 2, buffer\nGet #1,, buffer\nPut #1, value\nPut #1, 2, value\nPut #1,, value\nSeek #1, 12")
	if len(statements) != 7 {
		t.Fatalf("got %d statements, want 7", len(statements))
	}
	get := statements[0].(*ast.GetFileStatement)
	if get.RecordNumber != nil || get.Target == nil {
		t.Fatalf("unexpected Get without record number: %#v", get)
	}
	get = statements[1].(*ast.GetFileStatement)
	if get.RecordNumber == nil || get.Target == nil {
		t.Fatalf("unexpected Get with record number: %#v", get)
	}
	get = statements[2].(*ast.GetFileStatement)
	if get.RecordNumber != nil || get.Target == nil {
		t.Fatalf("unexpected Get with omitted record number: %#v", get)
	}
	put := statements[3].(*ast.PutFileStatement)
	if put.RecordNumber != nil || put.Value == nil {
		t.Fatalf("unexpected Put without record number: %#v", put)
	}
	put = statements[4].(*ast.PutFileStatement)
	if put.RecordNumber == nil || put.Value == nil {
		t.Fatalf("unexpected Put with record number: %#v", put)
	}
	put = statements[5].(*ast.PutFileStatement)
	if put.RecordNumber != nil || put.Value == nil {
		t.Fatalf("unexpected Put with omitted record number: %#v", put)
	}
	if _, ok := statements[6].(*ast.SeekFileStatement); !ok {
		t.Fatalf("last statement = %T, want SeekFileStatement", statements[6])
	}
}

func TestGetPutSeekParserRejectsMissingOperands(t *testing.T) {
	for _, source := range []string{"Get #1,", "Get #1,,", "Put #1,", "Put #1,,", "Seek #1,"} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("statements=%#v diagnostics=%+v, want syntax diagnostic", statements, diagnostics)
			}
		})
	}
}

func TestParseReDimAndEraseUDTArrayFieldTargets(t *testing.T) {
	statements := parseStatements(t, "ReDim record.Items(0 To 2)\nReDim Preserve record.Items(0 To 4)\nErase record.Items")
	if len(statements) != 3 {
		t.Fatalf("got %d statements, want 3", len(statements))
	}
	redim, ok := statements[0].(*ast.ReDimStatement)
	if !ok || len(redim.Targets) != 1 || redim.Targets[0].Target == nil {
		t.Fatalf("ReDim target = %#v", statements[0])
	}
	member, ok := redim.Targets[0].Target.(*ast.MemberExpression)
	if !ok || member.Name != "Items" {
		t.Fatalf("ReDim member target = %#v", redim.Targets[0].Target)
	}
	preserve, ok := statements[1].(*ast.ReDimStatement)
	if !ok || !preserve.Preserve || preserve.Targets[0].Target == nil {
		t.Fatalf("ReDim Preserve target = %#v", statements[1])
	}
	erase, ok := statements[2].(*ast.EraseStatement)
	if !ok || len(erase.Targets) != 1 {
		t.Fatalf("Erase target = %#v", statements[2])
	}
	if _, ok := erase.Targets[0].(*ast.MemberExpression); !ok {
		t.Fatalf("Erase member target = %#v", erase.Targets[0])
	}
}


func TestParseRandomizeStatementWithAndWithoutSeed(t *testing.T) {
	statements := parseStatements(t, "Randomize 42\nRandomize")
	if len(statements) != 2 {
		t.Fatalf("got %d statements, want 2", len(statements))
	}
	withSeed, ok := statements[0].(*ast.RandomizeStatement)
	if !ok || withSeed.Seed == nil {
		t.Fatalf("first statement = %#v, want Randomize with seed", statements[0])
	}
	withoutSeed, ok := statements[1].(*ast.RandomizeStatement)
	if !ok || withoutSeed.Seed != nil {
		t.Fatalf("second statement = %#v, want Randomize without seed", statements[1])
	}
}


func TestParseOpenWithoutModeDefaultsToRandom(t *testing.T) {
	for _, source := range []string{
		`Open "records.dat" As #1`,
		`Open "records.dat" Shared As #2`,
		`Open "records.dat" Access Read Write As #3`,
	} {
		statements := parseStatements(t, source)
		if len(statements) != 1 {
			t.Fatalf("%q: got %d statements, want 1", source, len(statements))
		}
		open, ok := statements[0].(*ast.OpenFileStatement)
		if !ok {
			t.Fatalf("%q: statement = %T, want OpenFileStatement", source, statements[0])
		}
		if open.Mode != ast.VBAFileRandom {
			t.Errorf("%q: mode = %d, want Random", source, open.Mode)
		}
		if open.Access != ast.VBAFileReadWrite {
			t.Errorf("%q: access = %d, want ReadWrite", source, open.Access)
		}
	}
}


func TestParseLockUnlockFileStatements(t *testing.T) {
	cases := []struct {
		source string
		lock bool
		rangePresent bool
		startPresent bool
		endPresent bool
	}{
		{source: "Lock #1", lock: true},
		{source: "Lock #1, 7", lock: true, rangePresent: true, startPresent: true, endPresent: true},
		{source: "Lock 1, 3 To 9", lock: true, rangePresent: true, startPresent: true, endPresent: true},
		{source: "Lock #1, To 9", lock: true, rangePresent: true, endPresent: true},
		{source: "Unlock #2", lock: false},
		{source: "Unlock #2, 4 To 6", lock: false, rangePresent: true, startPresent: true, endPresent: true},
	}
	for _, tc := range cases {
		statements := parseStatements(t, tc.source)
		if len(statements) != 1 {
			t.Fatalf("%q: got %d statements", tc.source, len(statements))
		}
		var fileNumber ast.Expression
		var recordRange *ast.FileRecordRange
		if tc.lock {
			stmt, ok := statements[0].(*ast.LockFileStatement)
			if !ok { t.Fatalf("%q: got %T, want LockFileStatement", tc.source, statements[0]) }
			fileNumber, recordRange = stmt.FileNumber, stmt.Range
		} else {
			stmt, ok := statements[0].(*ast.UnlockFileStatement)
			if !ok { t.Fatalf("%q: got %T, want UnlockFileStatement", tc.source, statements[0]) }
			fileNumber, recordRange = stmt.FileNumber, stmt.Range
		}
		if fileNumber == nil || (recordRange != nil) != tc.rangePresent {
			t.Fatalf("%q: malformed file number/range: %#v", tc.source, statements[0])
		}
		if recordRange != nil && ((recordRange.Start != nil) != tc.startPresent || (recordRange.End != nil) != tc.endPresent) {
			t.Fatalf("%q: range = %#v", tc.source, recordRange)
		}
	}
}

func TestLockUnlockParserRejectsIncompleteRanges(t *testing.T) {
	for _, source := range []string{"Lock", "Unlock #", "Lock #1,", "Unlock #1, To", "Lock #1, 2 To", } {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 { t.Fatalf("lexer diagnostics: %+v", lexDiagnostics) }
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("accepted invalid source: statements=%#v diagnostics=%+v", statements, diagnostics)
			}
		})
	}
}


func TestParseNameFileStatement(t *testing.T) {
	statements := parseStatements(t, `Name "old.txt" As "new.txt"`)
	if len(statements) != 1 {
		t.Fatalf("got %d statements, want 1", len(statements))
	}
	statement, ok := statements[0].(*ast.RenameFileStatement)
	if !ok {
		t.Fatalf("statement = %T, want RenameFileStatement", statements[0])
	}
	if statement.OldPath == nil || statement.NewPath == nil {
		t.Fatalf("Name statement paths missing: %#v", statement)
	}
}

func TestParseNameFileStatementRejectsMissingAsOrDestination(t *testing.T) {
	for _, source := range []string{`Name "old.txt"`, `Name "old.txt" "new.txt"`, `Name As "new.txt"`, `Name "old.txt" As`} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(statements) != 0 || len(diagnostics) == 0 {
				t.Fatalf("accepted malformed Name statement: statements=%#v diagnostics=%+v", statements, diagnostics)
			}
		})
	}
}


func TestParseErrorStatement(t *testing.T) {
	statements := parseStatements(t, "Error 91")
	if len(statements) != 1 {
		t.Fatalf("got %d statements, want 1", len(statements))
	}
	statement, ok := statements[0].(*ast.ErrorStatement)
	if !ok {
		t.Fatalf("statement = %T, want *ast.ErrorStatement", statements[0])
	}
	literal, ok := statement.Number.(*ast.LiteralExpression)
	if !ok || literal.Token.Lexeme != "91" {
		t.Fatalf("Error number = %#v, want literal 91", statement.Number)
	}
	if !statement.GetSpan().IsValid() {
		t.Fatalf("Error statement has invalid source span: %#v", statement)
	}
}

func TestParseErrorStatementRequiresNumber(t *testing.T) {
	tokens, lexDiagnostics := lexer.New("Error").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	statements, diagnostics := New(tokens).ParseStatements()
	if len(statements) != 0 {
		t.Fatalf("got %d statements, want none", len(statements))
	}
	if len(diagnostics) == 0 {
		t.Fatal("expected diagnostic for missing Error number")
	}
}

func TestParseOnErrorGoToMinusOneAsResetMode(t *testing.T) {
	statements := parseStatements(t, "On Error GoTo -1\nOn Error GoTo 0")
	if len(statements) != 2 {
		t.Fatalf("got %d statements, want 2", len(statements))
	}
	reset, ok := statements[0].(*ast.OnErrorStatement)
	if !ok || reset.Mode != ast.OnErrorReset {
		t.Fatalf("first statement = %#v, want OnErrorReset", statements[0])
	}
	disable, ok := statements[1].(*ast.OnErrorStatement)
	if !ok || disable.Mode != ast.OnErrorDisable {
		t.Fatalf("second statement = %#v, want OnErrorDisable", statements[1])
	}
}


func TestParseLSetStatement(t *testing.T) {
	statements := parseStatements(t, "LSet destination = source")
	if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
	stmt, ok := statements[0].(*ast.LSetStatement)
	if !ok { t.Fatalf("statement = %T, want *ast.LSetStatement", statements[0]) }
	target, ok := stmt.Target.(*ast.IdentifierExpression)
	if !ok || target.Name != "destination" { t.Fatalf("LSet target = %#v", stmt.Target) }
	value, ok := stmt.Value.(*ast.IdentifierExpression)
	if !ok || value.Name != "source" { t.Fatalf("LSet value = %#v", stmt.Value) }
	if !stmt.GetSpan().IsValid() { t.Fatalf("invalid span: %#v", stmt.GetSpan()) }
}

func TestParseLSetMemberTarget(t *testing.T) {
	statements := parseStatements(t, "LSet record.Point = source.Point")
	if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
	stmt, ok := statements[0].(*ast.LSetStatement)
	if !ok { t.Fatalf("statement = %T, want *ast.LSetStatement", statements[0]) }
	if _, ok := stmt.Target.(*ast.MemberExpression); !ok { t.Fatalf("target = %T", stmt.Target) }
	if _, ok := stmt.Value.(*ast.MemberExpression); !ok { t.Fatalf("value = %T", stmt.Value) }
}


func TestParseRSetStatement(t *testing.T) {
	statements := parseStatements(t, "RSet destination = source")
	if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
	stmt, ok := statements[0].(*ast.RSetStatement)
	if !ok { t.Fatalf("statement = %T, want *ast.RSetStatement", statements[0]) }
	if _, ok := stmt.Target.(*ast.IdentifierExpression); !ok { t.Fatalf("target = %T", stmt.Target) }
	if _, ok := stmt.Value.(*ast.IdentifierExpression); !ok { t.Fatalf("value = %T", stmt.Value) }
	if !stmt.GetSpan().IsValid() { t.Fatalf("invalid RSet span: %#v", stmt.GetSpan()) }
}

func TestParseRSetMemberTarget(t *testing.T) {
	statements := parseStatements(t, "RSet record.Name = source.Name")
	if len(statements) != 1 { t.Fatalf("got %d statements, want 1", len(statements)) }
	stmt, ok := statements[0].(*ast.RSetStatement)
	if !ok { t.Fatalf("statement = %T, want *ast.RSetStatement", statements[0]) }
	if _, ok := stmt.Target.(*ast.MemberExpression); !ok { t.Fatalf("target = %T", stmt.Target) }
	if _, ok := stmt.Value.(*ast.MemberExpression); !ok { t.Fatalf("value = %T", stmt.Value) }
}


func TestParseNumericLineLabels(t *testing.T) {
	for _, tc := range []struct {
		source string
		number string
	}{
		{source: "10 Print \"hello\"", number: "10"},
		{source: "200: x = 1", number: "200"},
		{source: "400\nPrint \"standalone label\"", number: "400"},
	} {
		statements := parseStatements(t, tc.source)
		if len(statements) != 2 {
			t.Fatalf("%q: got %d statements, want numeric label and statement", tc.source, len(statements))
		}
		label, ok := statements[0].(*ast.LabelStatement)
		if !ok || !label.NumericLine || label.Name != tc.number {
			t.Fatalf("%q: first statement = %#v, want numeric line label %s", tc.source, statements[0], tc.number)
		}
		if got := statements[1].(ast.ErlLineNode).GetErlLine(); got == 0 {
			t.Fatalf("%q: following statement ErlLine = 0, want numeric label", tc.source)
		}
	}
}

func TestParseNumericLineLabelRange(t *testing.T) {
	for _, tc := range []struct {
		name string
		line string
		want int32
	}{
		{name: "zero", line: "0", want: 0},
		{name: "maximum", line: "2147483647", want: 2147483647},
		{name: "maximum with leading zeroes", line: "0002147483647", want: 2147483647},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tokens, lexDiags := lexer.New(tc.line + ": Print 1").Scan()
			if len(lexDiags) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiags)
			}
			statements, diagnostics := New(tokens).ParseStatements()
			if len(diagnostics) != 0 {
				t.Fatalf("parser diagnostics: %+v", diagnostics)
			}
			if len(statements) != 2 {
				t.Fatalf("got %d statements, want label and statement", len(statements))
			}
			if got := statements[1].(ast.ErlLineNode).GetErlLine(); got != tc.want {
				t.Fatalf("ErlLine = %d, want %d", got, tc.want)
			}
		})
	}
	for _, line := range []string{"2147483648", "4294967296", "999999999999999999999999999999"} {
		t.Run("out of range "+line, func(t *testing.T) {
			tokens, lexDiags := lexer.New(line + ": Print 1").Scan()
			if len(lexDiags) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiags)
			}
			_, diagnostics := New(tokens).ParseStatements()
			found := false
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == diagPAR286 {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("parser diagnostics = %+v, want %s", diagnostics, diagPAR286)
			}
		})
	}
}

func TestParseIdentifierLabelIsNotNumericLine(t *testing.T) {
	statements := parseStatements(t, "retry:\nPrint \"again\"")
	if len(statements) != 2 {
		t.Fatalf("got %d statements, want 2", len(statements))
	}
	label, ok := statements[0].(*ast.LabelStatement)
	if !ok || label.NumericLine || label.Name != "retry" {
		t.Fatalf("label = %#v, want non-numeric retry label", statements[0])
	}
}


func TestParseNestedStatementsInheritOuterNumericLine(t *testing.T) {
	statements := parseStatements(t, "100 If True Then\nErr.Raise 5\nEnd If")
	if len(statements) != 2 {
		t.Fatalf("got %d statements, want label and If", len(statements))
	}
	ifStatement, ok := statements[1].(*ast.IfStatement)
	if !ok || len(ifStatement.Branches) != 1 || len(ifStatement.Branches[0].Body) != 1 {
		t.Fatalf("If statement = %#v", statements[1])
	}
	if got := ifStatement.Branches[0].Body[0].(ast.ErlLineNode).GetErlLine(); got != 100 {
		t.Fatalf("nested statement ErlLine = %d, want inherited line 100", got)
	}
}


func TestParseGoToNumericLineLabel(t *testing.T) {
	statements := parseStatements(t, "GoTo 100\n100 Print \"target\"")
	if len(statements) != 3 {
		t.Fatalf("got %d statements, want GoTo, numeric label, and target statement", len(statements))
	}
	jump, ok := statements[0].(*ast.GoToStatement)
	if !ok || jump.Label != "100" {
		t.Fatalf("first statement = %#v, want GoTo 100", statements[0])
	}
	label, ok := statements[1].(*ast.LabelStatement)
	if !ok || !label.NumericLine || label.Name != "100" {
		t.Fatalf("second statement = %#v, want numeric label 100", statements[1])
	}
}


func TestParseGoSubAndReturn(t *testing.T) {
	statements := parseStatements(t, "GoSub 100\nGoTo Done\n100 Print \"subroutine\"\nReturn\nDone:")
	if len(statements) != 6 {
		t.Fatalf("got %d statements, want GoSub, GoTo, label, Print, Return, label", len(statements))
	}
	goSub, ok := statements[0].(*ast.GoSubStatement)
	if !ok || goSub.Label != "100" {
		t.Fatalf("first statement = %#v, want GoSub 100", statements[0])
	}
	if _, ok := statements[4].(*ast.ReturnStatement); !ok {
		t.Fatalf("fifth statement = %#v, want Return", statements[4])
	}
}






func TestParseResumeZeroLineLabelMeansResumeCurrent(t *testing.T) {
	for _, source := range []string{"Resume 0", "Resume 00"} {
		t.Run(source, func(t *testing.T) {
			statements := parseStatements(t, source)
			if len(statements) != 1 {
				t.Fatalf("got %d statements, want 1", len(statements))
			}
			resume, ok := statements[0].(*ast.ResumeStatement)
			if !ok {
				t.Fatalf("statement = %T, want ResumeStatement", statements[0])
			}
			if resume.Mode != ast.ResumeCurrent || resume.Label != "" {
				t.Fatalf("Resume AST = mode %d label %q, want ResumeCurrent without label", resume.Mode, resume.Label)
			}
		})
	}
}

func TestParseOnErrorGoToZeroLineNumberDisablesHandler(t *testing.T) {
	for _, source := range []string{"On Error GoTo 0", "On Error GoTo 00"} {
		t.Run(source, func(t *testing.T) {
			statements := parseStatements(t, source)
			if len(statements) != 1 {
				t.Fatalf("got %d statements, want 1", len(statements))
			}
			onError, ok := statements[0].(*ast.OnErrorStatement)
			if !ok {
				t.Fatalf("statement = %T, want OnErrorStatement", statements[0])
			}
			if onError.Mode != ast.OnErrorDisable {
				t.Fatalf("On Error AST mode = %d, want OnErrorDisable", onError.Mode)
			}
		})
	}
}


func TestParseComputedOnGoToAndOnGoSub(t *testing.T) {
	for _, test := range []struct {
		source string
		goSub  bool
	}{
		{source: "On choice GoTo First, Second"},
		{source: "On choice GoSub First, 010", goSub: true},
	} {
		statements := parseStatements(t, test.source)
		if len(statements) != 1 {
			t.Fatalf("%q: got %d statements, want 1", test.source, len(statements))
		}
		branch, ok := statements[0].(*ast.OnBranchStatement)
		if !ok {
			t.Fatalf("%q: got %T, want OnBranchStatement", test.source, statements[0])
		}
		if branch.GoSub != test.goSub || len(branch.Labels) != 2 {
			t.Fatalf("%q: branch = %#v", test.source, branch)
		}
	}
}


// TestParseOutOfRangeNumericLineLabelRecoversAtNextPhysicalLine verifies
// that rejecting an invalid numeric line label discards only its physical
// statement and does not lose the next valid statement or leak the bad line
// number into subsequent ErlLine metadata.
func TestParseOutOfRangeNumericLineLabelRecoversAtNextPhysicalLine(t *testing.T) {
	source := "2147483648: Print 1\nPrint 2"
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}

	statements, diagnostics := New(tokens).ParseStatements()
	if len(statements) != 1 {
		t.Fatalf("got %d statements, want only the valid statement after the rejected label", len(statements))
	}
	foundRangeDiagnostic := false
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == diagPAR286 {
			foundRangeDiagnostic = true
			break
		}
	}
	if !foundRangeDiagnostic {
		t.Fatalf("parser diagnostics = %+v, want %s", diagnostics, diagPAR286)
	}
	line, ok := statements[0].(ast.ErlLineNode)
	if !ok {
		t.Fatalf("recovered statement %T does not expose ErlLine metadata", statements[0])
	}
	if got := line.GetErlLine(); got != 0 {
		t.Fatalf("recovered statement ErlLine = %d, want 0 after rejected label", got)
	}
}


// On Error GoTo -1 is a numeric reset operand; equivalent decimal spellings
// with leading zeroes must select the same reset mode.
func TestParseOnErrorGoToMinusOneAcceptsZeroPaddedOperand(t *testing.T) {
	for _, source := range []string{"On Error GoTo -1", "On Error GoTo -01", "On Error GoTo -0001"} {
		t.Run(source, func(t *testing.T) {
			statements := parseStatements(t, source)
			if len(statements) != 1 {
				t.Fatalf("got %d statements, want 1", len(statements))
			}
			statement, ok := statements[0].(*ast.OnErrorStatement)
			if !ok {
				t.Fatalf("statement = %T, want *ast.OnErrorStatement", statements[0])
			}
			if statement.Mode != ast.OnErrorReset {
				t.Fatalf("mode = %v, want OnErrorReset", statement.Mode)
			}
		})
	}
}
