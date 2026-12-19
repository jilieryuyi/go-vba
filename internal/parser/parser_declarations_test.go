package parser

import (
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"strings"
	"testing"
)

// Source: internal/parser/attribute_declarations_test.go
func TestParseModuleAttributes(t *testing.T) {
	src := "Attribute VB_Name = \"Module1\"\nAttribute VB_Description = \"Utilities\"\nAttribute Worker.VB_Description = \"Background worker\"\n"
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diagnostics := New(tokens).ParseModule("Module1", ast.StandardModule)
	if len(diagnostics) != 0 {
		t.Fatalf("parser diagnostics: %+v", diagnostics)
	}
	if len(module.Attributes) != 3 {
		t.Fatalf("got %d attributes", len(module.Attributes))
	}
	want := []string{"VB_Name", "VB_Description", "Worker.VB_Description"}
	for i, attribute := range module.Attributes {
		if attribute.Name != want[i] {
			t.Errorf("attribute[%d].Name = %q, want %q", i, attribute.Name, want[i])
		}
		if _, ok := attribute.Value.(*ast.LiteralExpression); !ok {
			t.Errorf("attribute[%d].Value type = %T, want literal", i, attribute.Value)
		}
	}
}

func TestAttributeMissingEqualsReportsDiagnosticAndRecovers(t *testing.T) {
	tokens, lexDiags := lexer.New("Attribute VB_Name \"Module1\"\nDim count As Long\n").Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diagnostics := New(tokens).ParseModule("Broken", ast.StandardModule)
	if len(diagnostics) == 0 {
		t.Fatal("expected Attribute syntax diagnostic")
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("expected parser to continue with following declaration, got %d", len(module.Declarations))
	}
}

// Source: internal/parser/declarations_test.go
func parseDeclaration(t *testing.T, src string) ast.Declaration {
	t.Helper()
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	decl, diags := New(tokens).ParseDeclaration()
	if len(diags) != 0 {
		t.Fatalf("parser diagnostics: %+v", diags)
	}
	if decl == nil {
		t.Fatal("declaration is nil")
	}
	return decl
}

func TestParseDimDeclarationWithMultipleVariables(t *testing.T) {
	decl := parseDeclaration(t, "Dim count As Long, title As String").(*ast.VariableDeclaration)
	if len(decl.Variables) != 2 {
		t.Fatalf("got %d variables", len(decl.Variables))
	}
	if decl.Variables[0].Name != "count" || decl.Variables[0].Type.Name != "Long" {
		t.Fatalf("unexpected first variable: %#v", decl.Variables[0])
	}
	if decl.Variables[1].Name != "title" || decl.Variables[1].Type.Name != "String" {
		t.Fatalf("unexpected second variable: %#v", decl.Variables[1])
	}
}

func TestParseAccessAndWithEvents(t *testing.T) {
	decl := parseDeclaration(t, "Private Dim WithEvents app As Object").(*ast.VariableDeclaration)
	if decl.Access != ast.PrivateAccess || !decl.IsWithEvents {
		t.Fatalf("unexpected declaration flags: %#v", decl)
	}
}

func TestParseStaticDeclaration(t *testing.T) {
	decl := parseDeclaration(t, "Static counter As Long").(*ast.VariableDeclaration)
	if !decl.IsStatic || len(decl.Variables) != 1 || decl.Variables[0].Name != "counter" {
		t.Fatalf("unexpected static declaration: %#v", decl)
	}
}

func TestParseArrayBounds(t *testing.T) {
	src := "Dim matrix(0 To 3, 1 To 5) As Double"
	decl := parseDeclaration(t, src).(*ast.VariableDeclaration)
	dims := decl.Variables[0].Dimensions
	if len(dims) != 2 || dims[0].Lower == nil || dims[1].Lower == nil {
		t.Fatalf("unexpected dimensions: %#v", dims)
	}
	wantEnd := strings.Index(src, "matrix(0 To 3, 1 To 5) As Double") + len("matrix(0 To 3, 1 To 5) As Double")
	if got := decl.Variables[0].GetSpan().End.Offset; got != wantEnd {
		t.Errorf("array declarator span ends at byte %d, want %d (after its As Double type)", got, wantEnd)
	}
}

func TestParseConstantDeclaration(t *testing.T) {
	decl := parseDeclaration(t, "Public Const MaxItems As Long = 100").(*ast.ConstantDeclaration)
	if decl.Access != ast.PublicAccess || decl.Name != "MaxItems" || decl.Type.Name != "Long" || decl.Value == nil {
		t.Fatalf("unexpected constant declaration: %#v", decl)
	}
}

func TestParseAsNewObjectVariable(t *testing.T) {
	decl := parseDeclaration(t, "Dim node As New TreeNode").(*ast.VariableDeclaration)
	if len(decl.Variables) != 1 {
		t.Fatalf("got %d variables", len(decl.Variables))
	}
	variable := decl.Variables[0]
	if !variable.IsAsNew || variable.Type == nil || variable.Type.Name != "TreeNode" {
		t.Fatalf("unexpected As New declarator: %#v", variable)
	}
}

// Source: internal/parser/event_declarations_test.go
func TestParsePublicEventDeclaration(t *testing.T) {
	src := "Public Event Completed(ByVal result As Long, Optional message As String = \"\")\n"
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diagnostics := New(tokens).ParseModule("Events", ast.ClassModule)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %+v", diagnostics)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("got %d declarations", len(module.Declarations))
	}
	decl, ok := module.Declarations[0].(*ast.EventDeclaration)
	if !ok {
		t.Fatalf("declaration type = %T", module.Declarations[0])
	}
	if decl.Access != ast.PublicAccess || decl.Name != "Completed" || len(decl.Parameters) != 2 {
		t.Fatalf("unexpected event declaration: %#v", decl)
	}
	if decl.Parameters[0].Passing != ast.ByVal || decl.Parameters[0].Type.Name != "Long" ||
		!decl.Parameters[1].Optional || decl.Parameters[1].Default == nil {
		t.Fatalf("unexpected event parameters: %#v", decl.Parameters)
	}
}

func TestParsePrivateEventWithoutParameters(t *testing.T) {
	tokens, _ := lexer.New("Private Event Reset\n").Scan()
	module, diagnostics := New(tokens).ParseModule("Events", ast.ClassModule)
	if len(diagnostics) != 0 || len(module.Declarations) != 1 {
		t.Fatalf("module=%#v diagnostics=%+v", module, diagnostics)
	}
	decl, ok := module.Declarations[0].(*ast.EventDeclaration)
	if !ok || decl.Access != ast.PrivateAccess || decl.Name != "Reset" || len(decl.Parameters) != 0 {
		t.Fatalf("unexpected event: %#v", module.Declarations[0])
	}
}

// Source: internal/parser/external_declarations_test.go
func parseExternalModule(t *testing.T, input string) (*ast.Module, []string) {
	t.Helper()
	tokens, lexDiags := lexer.New(input).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diags := New(tokens).ParseModule("External", ast.StandardModule)
	messages := make([]string, len(diags))
	for i, d := range diags {
		messages[i] = d.Code + ": " + d.Message
	}
	return module, messages
}

func TestParseDeclarePtrSafeFunctionWithAlias(t *testing.T) {
	src := "Private Declare PtrSafe Function GetUserName Lib \"kernel32\" Alias \"GetUserNameW\" (ByVal buffer As String, ByRef size As Long) As Long\n"
	module, diagnostics := parseExternalModule(t, src)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %v", diagnostics)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("got %d declarations", len(module.Declarations))
	}
	decl, ok := module.Declarations[0].(*ast.ExternalDeclaration)
	if !ok {
		t.Fatalf("declaration type = %T", module.Declarations[0])
	}
	if decl.Access != ast.PrivateAccess || !decl.IsPtrSafe || !decl.IsFunction ||
		decl.Name != "GetUserName" || decl.Library != "kernel32" || decl.Alias != "GetUserNameW" {
		t.Fatalf("unexpected external declaration: %#v", decl)
	}
	if len(decl.Parameters) != 2 || decl.Parameters[0].Passing != ast.ByVal ||
		decl.Parameters[1].Passing != ast.ByRef || decl.ReturnType == nil || decl.ReturnType.Name != "Long" {
		t.Fatalf("unexpected external signature: %#v", decl)
	}
}

func TestParsePublicDeclareSubWithoutAlias(t *testing.T) {
	src := "Public Declare Sub Sleep Lib \"kernel32\" (ByVal milliseconds As Long)\n"
	module, diagnostics := parseExternalModule(t, src)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %v", diagnostics)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("got %d declarations", len(module.Declarations))
	}
	decl, ok := module.Declarations[0].(*ast.ExternalDeclaration)
	if !ok {
		t.Fatalf("declaration type = %T", module.Declarations[0])
	}
	if decl.Access != ast.PublicAccess || decl.IsFunction || decl.Name != "Sleep" ||
		decl.Library != "kernel32" || len(decl.Parameters) != 1 || decl.ReturnType != nil {
		t.Fatalf("unexpected Declare Sub: %#v", decl)
	}
}

func TestDeclareRequiresLibraryString(t *testing.T) {
	module, diagnostics := parseExternalModule(t, "Declare Function MissingLib() As Long\n")
	if len(module.Declarations) != 1 || len(diagnostics) == 0 {
		t.Fatalf("module=%#v diagnostics=%v", module, diagnostics)
	}
}

func TestDeclareSubRejectsReturnType(t *testing.T) {
	module, diagnostics := parseExternalModule(t, "Declare Sub Invalid Lib \"kernel32\"() As Long\n")
	if len(module.Declarations) != 1 || len(diagnostics) == 0 {
		t.Fatalf("module=%#v diagnostics=%v", module, diagnostics)
	}
}

// Source: internal/parser/structured_declarations_test.go
func parseModuleForStructuredTests(t *testing.T, src string) (*ast.Module, []string) {
	t.Helper()
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diags := New(tokens).ParseModule("Declarations", ast.StandardModule)
	messages := make([]string, len(diags))
	for i, d := range diags {
		messages[i] = d.Code + ": " + d.Message
	}
	return module, messages
}

func TestParseEnumDeclaration(t *testing.T) {
	src := "Public Enum Color\n    Red = 1\n    Green = 2\n    Blue\nEnd Enum\n"
	module, diagnostics := parseModuleForStructuredTests(t, src)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %v", diagnostics)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("got %d declarations", len(module.Declarations))
	}
	decl, ok := module.Declarations[0].(*ast.EnumDeclaration)
	if !ok {
		t.Fatalf("declaration type = %T", module.Declarations[0])
	}
	if decl.Name != "Color" || decl.Access != ast.PublicAccess || len(decl.Members) != 3 {
		t.Fatalf("unexpected enum: %#v", decl)
	}
	if decl.Members[0].Name != "Red" || decl.Members[0].Value == nil ||
		decl.Members[1].Name != "Green" || decl.Members[1].Value == nil ||
		decl.Members[2].Name != "Blue" || decl.Members[2].Value != nil {
		t.Fatalf("unexpected enum members: %#v", decl.Members)
	}
}

func TestParseUserDefinedTypeDeclaration(t *testing.T) {
	src := "Private Type Customer\n    Id As Long\n    Name As String * 12\n    Scores(0 To 2) As Double\nEnd Type\n"
	module, diagnostics := parseModuleForStructuredTests(t, src)
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %v", diagnostics)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("got %d declarations", len(module.Declarations))
	}
	decl, ok := module.Declarations[0].(*ast.UserTypeDeclaration)
	if !ok {
		t.Fatalf("declaration type = %T", module.Declarations[0])
	}
	if decl.Name != "Customer" || decl.Access != ast.PrivateAccess || len(decl.Fields) != 3 {
		t.Fatalf("unexpected user type: %#v", decl)
	}
	if decl.Fields[0].Name != "Id" || decl.Fields[0].Type.Name != "Long" ||
		decl.Fields[1].Name != "Name" || decl.Fields[1].Type.Name != "String" || decl.Fields[1].Type.FixedLength == nil {
		t.Fatalf("unexpected fields: %#v", decl.Fields)
	}
	if decl.Fields[2].Name != "Scores" || !decl.Fields[2].IsArray || len(decl.Fields[2].Dimensions) != 1 || decl.Fields[2].Type.Name != "Double" {
		t.Fatalf("unexpected array field: %#v", decl.Fields[2])
	}
	wantFieldEnd := strings.Index(src, "Scores(0 To 2) As Double") + len("Scores(0 To 2) As Double")
	if got := decl.Fields[2].GetSpan().End.Offset; got != wantFieldEnd {
		t.Errorf("array field span ends at byte %d, want %d (after its As Double type)", got, wantFieldEnd)
	}
	if decl.Fields[1].Type.FixedLength == nil {
		t.Fatal("fixed String length expression was not retained")
	}
}

func TestStructuredDeclarationRecoveryKeepsFollowingDeclaration(t *testing.T) {
	src := "Public Enum Broken\n    First =\nEnd Enum\nPrivate Type Valid\n    Value As Long\nEnd Type\n"
	module, diagnostics := parseModuleForStructuredTests(t, src)
	if len(diagnostics) == 0 {
		t.Fatal("expected diagnostic for malformed enum member")
	}
	if len(module.Declarations) != 2 {
		t.Fatalf("got %d declarations after recovery: %#v", len(module.Declarations), module.Declarations)
	}
	if decl, ok := module.Declarations[1].(*ast.UserTypeDeclaration); !ok || decl.Name != "Valid" {
		t.Fatalf("following declaration was not preserved: %#v", module.Declarations[1])
	}
}

func TestMissingEndEnumProducesDiagnostic(t *testing.T) {
	module, diagnostics := parseModuleForStructuredTests(t, "Enum State\n    Ready = 1\n")
	if len(module.Declarations) != 1 || len(diagnostics) == 0 {
		t.Fatalf("module=%#v diagnostics=%v", module, diagnostics)
	}
}

func TestParseFixedStringLengthMustBePresent(t *testing.T) {
	module, diagnostics := parseModuleForStructuredTests(t, "Type T\n Text As String * 24\nEnd Type\n")
	if len(diagnostics) != 0 {
		t.Fatalf("diagnostics: %v", diagnostics)
	}
	decl := module.Declarations[0].(*ast.UserTypeDeclaration)
	if decl.Fields[0].Type.FixedLength == nil {
		t.Fatal("fixed String length expression was not retained in AST")
	}
}

// Source: internal/parser/module_test.go
func TestParseModuleOptionsDeclarationsAndProcedures(t *testing.T) {
	src := "Option Explicit\nOption Base 1\nPrivate count As Long\nPublic Const Limit As Long = 20\nPublic Sub Reset()\ncount = 0\nEnd Sub"
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diags := New(tokens).ParseModule("Module1", ast.StandardModule)
	if len(diags) != 0 {
		t.Fatalf("parser diagnostics: %+v", diags)
	}
	if module.Name != "Module1" || module.Kind != ast.StandardModule {
		t.Fatalf("unexpected module identity: %#v", module)
	}
	if len(module.Options) != 2 || module.Options[0].Name != "Explicit" || module.Options[1].Name != "Base" {
		t.Fatalf("unexpected options: %#v", module.Options)
	}
	if len(module.Declarations) != 3 {
		t.Fatalf("got %d declarations", len(module.Declarations))
	}
	if _, ok := module.Declarations[0].(*ast.VariableDeclaration); !ok {
		t.Fatalf("first declaration = %T, want variable", module.Declarations[0])
	}
	if _, ok := module.Declarations[1].(*ast.ConstantDeclaration); !ok {
		t.Fatalf("second declaration = %T, want constant", module.Declarations[1])
	}
	if proc, ok := module.Declarations[2].(*ast.ProcedureDeclaration); !ok || proc.Name != "Reset" {
		t.Fatalf("third declaration = %#v, want Reset procedure", module.Declarations[2])
	}
}

func TestParseStaticProcedure(t *testing.T) {
	tokens, _ := lexer.New("Static Function NextId() As Long\nEnd Function").Scan()
	proc, diags := New(tokens).ParseProcedureDeclaration()
	if len(diags) != 0 || proc == nil || !proc.IsStatic {
		t.Fatalf("proc=%#v diagnostics=%+v", proc, diags)
	}
}

func TestModuleReportsUnexpectedDeclarationToken(t *testing.T) {
	tokens, _ := lexer.New("nonsense\nDim value As Long").Scan()
	module, diags := New(tokens).ParseModule("Broken", ast.StandardModule)
	if module == nil || len(diags) == 0 {
		t.Fatalf("module=%#v diagnostics=%+v", module, diags)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("got %d declarations after recovery", len(module.Declarations))
	}
}

func TestParseProcedureLocalDeclarations(t *testing.T) {
	src := "Sub Work()\nDim count As Long, name As String\nStatic calls As Long\nConst Limit As Long = 10\ncount = count + 1\nEnd Sub"
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	proc, diags := New(tokens).ParseProcedureDeclaration()
	if len(diags) != 0 {
		t.Fatalf("parser diagnostics: %+v", diags)
	}
	if proc == nil || len(proc.Body) != 4 {
		t.Fatalf("procedure body = %#v", proc)
	}
	first, ok := proc.Body[0].(*ast.LocalDeclarationStatement)
	if !ok {
		t.Fatalf("first body node = %T, want local declaration", proc.Body[0])
	}
	vars, ok := first.Declaration.(*ast.VariableDeclaration)
	if !ok || len(vars.Variables) != 2 {
		t.Fatalf("Dim declaration = %#v", first.Declaration)
	}
	second := proc.Body[1].(*ast.LocalDeclarationStatement).Declaration.(*ast.VariableDeclaration)
	if !second.IsStatic || second.Variables[0].Name != "calls" {
		t.Fatalf("Static declaration = %#v", second)
	}
	third := proc.Body[2].(*ast.LocalDeclarationStatement).Declaration.(*ast.ConstantDeclaration)
	if third.Name != "Limit" {
		t.Fatalf("Const declaration = %#v", third)
	}
}

func TestParseModuleImplementsStatements(t *testing.T) {
	src := "Implements IReadable\nImplements IWritable\nPublic Sub Read()\nEnd Sub"
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diags := New(tokens).ParseModule("Document", ast.ClassModule)
	if len(diags) != 0 {
		t.Fatalf("parser diagnostics: %+v", diags)
	}
	if len(module.Implements) != 2 || module.Implements[0] != "IReadable" || module.Implements[1] != "IWritable" {
		t.Fatalf("Implements declarations = %#v", module.Implements)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("declarations = %d, want 1", len(module.Declarations))
	}
}

func TestParseModuleRejectsMissingImplementsTarget(t *testing.T) {
	tokens, _ := lexer.New("Implements\nDim value As Long").Scan()
	module, diags := New(tokens).ParseModule("Broken", ast.ClassModule)
	if module == nil || len(diags) == 0 {
		t.Fatalf("module=%#v diagnostics=%+v, want missing target diagnostic", module, diags)
	}
	if len(module.Declarations) != 1 {
		t.Fatalf("declarations after recovery = %d, want 1", len(module.Declarations))
	}
}

func TestParseModuleProjectQualifiedImplements(t *testing.T) {
	src := "Implements BridgeAlias.OwnerAlias.IReader\nPublic Sub Read()\nEnd Sub"
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	module, diags := New(tokens).ParseModule("ReaderAdapter", ast.ClassModule)
	if len(diags) != 0 {
		t.Fatalf("parser diagnostics: %+v", diags)
	}
	if len(module.Implements) != 1 || module.Implements[0] != "BridgeAlias.OwnerAlias.IReader" {
		t.Fatalf("qualified Implements = %#v", module.Implements)
	}
}

// Source: internal/parser/procedures_test.go
func parseProcedure(t *testing.T, src string) *ast.ProcedureDeclaration {
	t.Helper()
	tokens, lexDiags := lexer.New(src).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	proc, diags := New(tokens).ParseProcedureDeclaration()
	if len(diags) != 0 {
		t.Fatalf("parser diagnostics: %+v", diags)
	}
	if proc == nil {
		t.Fatal("procedure is nil")
	}
	return proc
}

func TestParseSubProcedure(t *testing.T) {
	proc := parseProcedure(t, "Public Sub Reset()\nvalue = 0\nEnd Sub")
	if proc.Name != "Reset" || proc.Kind != ast.SubProcedure || proc.Access != ast.PublicAccess {
		t.Fatalf("unexpected procedure: %#v", proc)
	}
	if len(proc.Body) != 1 {
		t.Fatalf("got %d body statements", len(proc.Body))
	}
}

func TestParseFunctionParametersAndReturnType(t *testing.T) {
	src := "Private Function Sum(ByVal left As Long, Optional ByRef right As Long = 2) As Long\nSum = left + right\nEnd Function"
	proc := parseProcedure(t, src)
	if proc.Kind != ast.FunctionProcedure || proc.Access != ast.PrivateAccess || proc.Name != "Sum" {
		t.Fatalf("unexpected procedure: %#v", proc)
	}
	if len(proc.Parameters) != 2 {
		t.Fatalf("got %d parameters", len(proc.Parameters))
	}
	if proc.Parameters[0].Passing != ast.ByVal || proc.Parameters[0].Type.Name != "Long" {
		t.Fatalf("unexpected first parameter: %#v", proc.Parameters[0])
	}
	if !proc.Parameters[1].Optional || proc.Parameters[1].Passing != ast.ByRef || proc.Parameters[1].Default == nil {
		t.Fatalf("unexpected second parameter: %#v", proc.Parameters[1])
	}
	if proc.ReturnType == nil || proc.ReturnType.Name != "Long" {
		t.Fatalf("unexpected return type: %#v", proc.ReturnType)
	}
}

func TestParameterArraySuffixIsIncludedInSourceSpan(t *testing.T) {
	src := "Sub Run(items())\nEnd Sub"
	procedure := parseProcedure(t, src)
	if len(procedure.Parameters) != 1 {
		t.Fatalf("got %d parameters", len(procedure.Parameters))
	}
	wantEnd := strings.Index(src, "items()") + len("items()")
	if got := procedure.Parameters[0].GetSpan().End.Offset; got != wantEnd {
		t.Errorf("array parameter span ends at byte %d, want %d (after empty array suffix)", got, wantEnd)
	}
}

func TestParsePropertyGet(t *testing.T) {
	proc := parseProcedure(t, "Public Property Get Count() As Long\nCount = 1\nEnd Property")
	if proc.Kind != ast.PropertyGetProcedure || proc.Name != "Count" || proc.ReturnType == nil {
		t.Fatalf("unexpected property: %#v", proc)
	}
}

func TestProcedureTerminatorMustMatch(t *testing.T) {
	tokens, _ := lexer.New("Sub Run()\nEnd Function").Scan()
	_, diags := New(tokens).ParseProcedureDeclaration()
	if len(diags) == 0 {
		t.Fatal("expected mismatched terminator diagnostic")
	}
}

func TestParsePropertyLetAndSet(t *testing.T) {
	for _, tc := range []struct {
		source string
		kind   ast.ProcedureKind
	}{
		{"Public Property Let Name(ByVal value As String)\nEnd Property", ast.PropertyLetProcedure},
		{"Public Property Set Item(ByVal value As Object)\nEnd Property", ast.PropertySetProcedure},
	} {
		proc := parseProcedure(t, tc.source)
		if proc.Kind != tc.kind {
			t.Fatalf("source %q: got kind %v, want %v", tc.source, proc.Kind, tc.kind)
		}
	}
}

func TestParseStaticProcedureModifier(t *testing.T) {
	for _, source := range []string{
		"Static Sub CountCalls()\nDim total As Long\nEnd Sub",
		"Static Function CountCalls() As Long\nDim total As Long\nCountCalls = total\nEnd Function",
	} {
		procedure := parseProcedure(t, source)
		if !procedure.IsStatic {
			t.Fatalf("Static modifier was not preserved for %q: %#v", source, procedure)
		}
	}
}

func TestProcedureParameterListDiagnostics(t *testing.T) {
	cases := []struct {
		name   string
		source string
		code   string
	}{
		{"optional followed by required", "Sub Run(Optional first As Variant, second As Long)\nEnd Sub", diagPAR214},
		{"ParamArray combined with Optional", "Sub Run(Optional first As Variant, ParamArray rest() As Variant)\nEnd Sub", diagPAR210},
		{"ParamArray not final", "Sub Run(ParamArray rest() As Variant, last As Long)\nEnd Sub", diagPAR211},
		{"ParamArray wrong element type", "Sub Run(ParamArray rest() As Long)\nEnd Sub", diagPAR212},
		{"ParamArray requires array suffix", "Sub Run(ParamArray rest As Variant)\nEnd Sub", diagPAR213},
		{"Optional typed parameter without default", "Sub Run(Optional value As Long)\nEnd Sub", diagPAR215},
		{"default without Optional", "Sub Run(value As Long = 1)\nEnd Sub", diagPAR216},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tokens, lexDiags := lexer.New(tc.source).Scan()
			if len(lexDiags) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiags)
			}
			proc, diags := New(tokens).ParseProcedureDeclaration()
			if proc == nil {
				t.Fatal("procedure is nil")
			}
			found := false
			for _, diagnostic := range diags {
				if diagnostic.Code == tc.code {
					found = true
					if !diagnostic.Span.IsValid() {
						t.Fatalf("diagnostic has invalid source span: %+v", diagnostic)
					}
				}
			}
			if !found {
				t.Fatalf("missing diagnostic %s; got %+v", tc.code, diags)
			}
		})
	}
}

func TestProcedureParameterListAcceptsValidOptionalAndParamArrayForms(t *testing.T) {
	for _, src := range []string{
		"Sub Run(Optional first As Variant, Optional second As Long = 2)\nEnd Sub",
		"Sub Run(first As Long, ParamArray rest() As Variant)\nEnd Sub",
		"Sub Run(Optional first As Variant)\nEnd Sub",
	} {
		tokens, lexDiags := lexer.New(src).Scan()
		if len(lexDiags) != 0 {
			t.Fatalf("%q: lexer diagnostics: %+v", src, lexDiags)
		}
		proc, diags := New(tokens).ParseProcedureDeclaration()
		if proc == nil || len(diags) != 0 {
			t.Fatalf("%q: proc=%#v diagnostics=%+v", src, proc, diags)
		}
	}
}


func TestOptionalParameterDefaultMustBeConstantExpression(t *testing.T) {
	cases := []struct {
		name   string
		source string
		code   string
	}{
		{name: "function call", source: "Sub Run(Optional value As Variant = Now())\nEnd Sub", code: diagPAR217},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tokens, lexDiags := lexer.New(tc.source).Scan()
			if len(lexDiags) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiags)
			}
			procedure, diagnostics := New(tokens).ParseProcedureDeclaration()
			if procedure == nil {
				t.Fatal("procedure is nil")
			}
			found := false
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == tc.code {
					found = true
					if !diagnostic.Span.IsValid() {
						t.Fatalf("invalid diagnostic span: %+v", diagnostic)
					}
				}
			}
			if !found {
				t.Fatalf("missing diagnostic %s; got %+v", tc.code, diagnostics)
			}
		})
	}
}

func TestOptionalParameterDefaultAcceptsConstantExpressions(t *testing.T) {
	for _, source := range []string{
		"Sub Run(Optional value As Long = 1 + 2 * 3)\nEnd Sub",
		"Sub Run(Optional value As Variant = (True))\nEnd Sub",
		"Sub Run(Optional value As Long = DefaultCount)\nEnd Sub",
	} {
		tokens, lexDiags := lexer.New(source).Scan()
		if len(lexDiags) != 0 {
			t.Fatalf("%q: lexer diagnostics: %+v", source, lexDiags)
		}
		procedure, diagnostics := New(tokens).ParseProcedureDeclaration()
		if procedure == nil || len(diagnostics) != 0 {
			t.Fatalf("%q: procedure=%#v diagnostics=%+v", source, procedure, diagnostics)
		}
	}
}


func TestOptionalParameterDefaultAcceptsQualifiedEnumCandidate(t *testing.T) {
	source := "Sub Run(Optional mode As Long = ExecutionMode.Fast)\nEnd Sub"
	tokens, lexDiags := lexer.New(source).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	procedure, diagnostics := New(tokens).ParseProcedureDeclaration()
	if procedure == nil || len(diagnostics) != 0 {
		t.Fatalf("procedure=%#v diagnostics=%+v", procedure, diagnostics)
	}
}

func TestParseProjectQualifiedTypeReferences(t *testing.T) {
	procedure := parseProcedure(t, "Public Function Load(ByVal item As BridgeAlias.OwnerAlias.Types.Widget) As Library.Widget\nEnd Function")
	parameterType := procedure.Parameters[0].Type
	if parameterType == nil || parameterType.Name != "Widget" || parameterType.ModuleName != "Types" {
		t.Fatalf("unexpected multi-hop parameter type: %#v", parameterType)
	}
	if len(parameterType.ProjectAliases) != 2 || parameterType.ProjectAliases[0] != "BridgeAlias" || parameterType.ProjectAliases[1] != "OwnerAlias" {
		t.Fatalf("parameter project path = %#v", parameterType.ProjectAliases)
	}
	returnType := procedure.ReturnType
	if returnType == nil || returnType.Name != "Widget" || returnType.ModuleName != "" {
		t.Fatalf("unexpected class shorthand return type: %#v", returnType)
	}
	if len(returnType.ProjectAliases) != 1 || returnType.ProjectAliases[0] != "Library" {
		t.Fatalf("return project path = %#v", returnType.ProjectAliases)
	}
	if !returnType.GetSpan().IsValid() || !parameterType.GetSpan().IsValid() {
		t.Fatal("qualified type references must preserve valid source spans")
	}
}

func TestParseProjectQualifiedTypeReferenceRejectsMissingSegment(t *testing.T) {
	tokens, lexDiagnostics := lexer.New("Sub Run(ByVal value As Library.)\nEnd Sub").Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
	}
	procedure, diagnostics := New(tokens).ParseProcedureDeclaration()
	if procedure == nil || len(diagnostics) == 0 {
		t.Fatalf("expected a parser diagnostic for incomplete qualified type, procedure=%#v diagnostics=%+v", procedure, diagnostics)
	}
}



func TestProcedureErrorHandlerLabelsMustBeDefinedInContainingProcedure(t *testing.T) {
	for _, source := range []string{
		"Sub Broken()\nOn Error GoTo Missing\nEnd Sub",
		"Sub Broken()\nOn Error GoTo 100\nEnd Sub",
		"Sub Broken()\nOn Error GoTo Handler\nResume Missing\nHandler:\nEnd Sub",
	} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiags := lexer.New(source).Scan()
			if len(lexDiags) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiags)
			}
			_, diagnostics := New(tokens).ParseProcedureDeclaration()
			if len(diagnostics) == 0 {
				t.Fatal("expected undefined procedure-scoped error label diagnostic")
			}
			found := false
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == diagPAR251 {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("diagnostics = %+v, want %s", diagnostics, diagPAR251)
			}
		})
	}
}

func TestProcedureErrorHandlerCanReferenceNestedLabel(t *testing.T) {
	source := "Sub Valid()\nOn Error GoTo Handler\nIf True Then\nHandler:\nEnd If\nEnd Sub"
	proc := parseProcedure(t, source)
	if len(proc.Body) < 2 {
		t.Fatalf("procedure body = %#v", proc.Body)
	}
}

func TestProcedureLabelsAreUniqueAcrossNestedBlocks(t *testing.T) {
	for _, source := range []string{
		"Sub Broken()\nHandler:\nIf True Then\nhandler:\nEnd If\nEnd Sub",
		"Sub Broken()\n10\nIf True Then\n010\nEnd If\nEnd Sub",
	} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiags := lexer.New(source).Scan()
			if len(lexDiags) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiags)
			}
			_, diagnostics := New(tokens).ParseProcedureDeclaration()
			found := false
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == diagPAR250 {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("diagnostics = %+v, want %s", diagnostics, diagPAR250)
			}
		})
	}
}


func TestProcedureNumericStatementLabelRange(t *testing.T) {
	source := "Sub Broken()\n2147483648\nEnd Sub"
	tokens, lexDiags := lexer.New(source).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	_, diagnostics := New(tokens).ParseProcedureDeclaration()
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == diagPAR252 {
			return
		}
	}
	t.Fatalf("diagnostics = %+v, want %s for out-of-range numeric label", diagnostics, diagPAR252)
}


func TestProcedureGoToAndGoSubLabelsMustBeDefinedInContainingProcedure(t *testing.T) {
	for _, source := range []string{
		"Sub Broken()\nGoTo Missing\nEnd Sub",
		"Sub Broken()\nGoSub Missing\nEnd Sub",
		"Sub Broken()\nGoTo 100\nEnd Sub",
	} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiags := lexer.New(source).Scan()
			if len(lexDiags) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiags)
			}
			_, diagnostics := New(tokens).ParseProcedureDeclaration()
			found := false
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == diagPAR253 {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("diagnostics = %+v, want %s", diagnostics, diagPAR253)
			}
		})
	}
}

func TestProcedureGoToCanReferenceNestedAndNumericallyEquivalentLabels(t *testing.T) {
	for _, source := range []string{
		"Sub Valid()\nGoTo Handler\nIf True Then\nHandler:\nEnd If\nEnd Sub",
		"Sub Valid()\nGoTo 010\nIf True Then\n10\nEnd If\nEnd Sub",
	} {
		t.Run(source, func(t *testing.T) {
			_ = parseProcedure(t, source)
		})
	}
}


func TestProcedureComputedOnBranchTargetsMustBeDefined(t *testing.T) {
	for _, source := range []string{
		"Sub Broken()\nOn choice GoTo First, Missing\nFirst:\nEnd Sub",
		"Sub Broken()\nOn choice GoSub Missing\nEnd Sub",
	} {
		t.Run(source, func(t *testing.T) {
			tokens, lexDiags := lexer.New(source).Scan()
			if len(lexDiags) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiags)
			}
			_, diagnostics := New(tokens).ParseProcedureDeclaration()
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == diagPAR253 {
					return
				}
			}
			t.Fatalf("diagnostics = %+v, want %s", diagnostics, diagPAR253)
		})
	}
}


func TestProcedureEndLabelIsRetainedAndMayBeBranchTarget(t *testing.T) {
	proc := parseProcedure(t, "Sub Finish()\nGoTo Done\nDone: End Sub")
	if proc.EndLabel == nil || proc.EndLabel.Name != "Done" {
		t.Fatalf("end label = %#v, want Done", proc.EndLabel)
	}
	if len(proc.Body) != 1 {
		t.Fatalf("body has %d statements, want only GoTo", len(proc.Body))
	}
}

func TestProcedureEndLabelMustBeDistinctFromBodyLabels(t *testing.T) {
	source := "Sub Broken()\nDone:\nDone: End Sub"
	tokens, lexDiags := lexer.New(source).Scan()
	if len(lexDiags) != 0 {
		t.Fatalf("lexer diagnostics: %+v", lexDiags)
	}
	_, diagnostics := New(tokens).ParseProcedureDeclaration()
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == diagPAR250 {
			return
		}
	}
	t.Fatalf("diagnostics = %+v, want %s", diagnostics, diagPAR250)
}


func TestProcedureEndLabelResolvesEveryBranchOperand(t *testing.T) {
	source := "Sub Finish()\n" +
		"GoTo Done\n" +
		"GoSub Done\n" +
		"On choice GoTo Done\n" +
		"On choice GoSub Done\n" +
		"On Error GoTo Done\n" +
		"Resume Done\n" +
		"Done: End Sub"
	procedure := parseProcedure(t, source)
	if procedure.EndLabel == nil || procedure.EndLabel.Name != "Done" {
		t.Fatalf("procedure end label = %#v, want Done", procedure.EndLabel)
	}
}


// ParamArray is implicitly passed ByVal in VBA syntax; unlike ordinary
// parameters, neither explicit ByVal nor ByRef may accompany the modifier.
func TestParamArrayRejectsExplicitPassingModifiers(t *testing.T) {
	cases := []struct {
		name string
		source string
	}{
		{name: "explicit ByVal before ParamArray", source: "Sub Run(ByVal ParamArray values() As Variant)\nEnd Sub"},
		{name: "explicit ByRef before ParamArray", source: "Sub Run(ByRef ParamArray values() As Variant)\nEnd Sub"},
		{name: "explicit ByVal after ParamArray", source: "Sub Run(ParamArray ByVal values() As Variant)\nEnd Sub"},
		{name: "explicit ByRef after ParamArray", source: "Sub Run(ParamArray ByRef values() As Variant)\nEnd Sub"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tokens, lexDiagnostics := lexer.New(tc.source).Scan()
			if len(lexDiagnostics) != 0 {
				t.Fatalf("lexer diagnostics: %+v", lexDiagnostics)
			}
			procedure, diagnostics := New(tokens).ParseProcedureDeclaration()
			if procedure == nil {
				t.Fatal("procedure is nil")
			}
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == diagPAR218 {
					if !diagnostic.Span.IsValid() {
						t.Fatalf("invalid diagnostic span: %+v", diagnostic)
					}
					return
				}
			}
			t.Fatalf("diagnostics = %+v, want %s", diagnostics, diagPAR218)
		})
	}
}

func TestParamArrayWithoutExplicitPassingModifierRemainsValid(t *testing.T) {
	procedure := parseProcedure(t, "Sub Run(ParamArray values() As Variant)\nEnd Sub")
	if len(procedure.Parameters) != 1 {
		t.Fatalf("parameters = %#v, want one ParamArray", procedure.Parameters)
	}
	parameter := procedure.Parameters[0]
	if !parameter.ParamArray || parameter.Passing != ast.ByVal {
		t.Fatalf("ParamArray parameter = %#v, want implicit ByVal", parameter)
	}
}


func TestParamArrayRejectsOptionalModifier(t *testing.T) {
	for _, source := range []string{
		"Sub Run(Optional ParamArray values() As Variant)\nEnd Sub",
		"Sub Run(ParamArray Optional values() As Variant)\nEnd Sub",
	} {
		tokens, lexDiagnostics := lexer.New(source).Scan()
		if len(lexDiagnostics) != 0 {
			t.Fatalf("%q: lexer diagnostics: %+v", source, lexDiagnostics)
		}
		procedure, diagnostics := New(tokens).ParseProcedureDeclaration()
		if procedure == nil {
			t.Fatalf("%q: procedure is nil", source)
		}
		found := false
		for _, diagnostic := range diagnostics {
			if diagnostic.Code == diagPAR219 {
				found = true
				if !diagnostic.Span.IsValid() {
					t.Fatalf("%q: invalid diagnostic span: %+v", source, diagnostic)
				}
			}
		}
		if !found {
			t.Fatalf("%q: diagnostics = %+v, want %s", source, diagnostics, diagPAR219)
		}
	}
}




func TestPropertyAccessorsAcceptParamArrayIndexLists(t *testing.T) {
	for _, source := range []string{
		"Property Get Item(ParamArray indexes() As Variant) As Long\nEnd Property",
		"Property Let Item(ParamArray indexes() As Variant, value As Long)\nEnd Property",
		"Property Set Item(ParamArray indexes() As Variant, value As Object)\nEnd Property",
	} {
		tokens, lexDiagnostics := lexer.New(source).Scan()
		if len(lexDiagnostics) != 0 {
			t.Fatalf("%q: lexer diagnostics: %+v", source, lexDiagnostics)
		}
		procedure, diagnostics := New(tokens).ParseProcedureDeclaration()
		if procedure == nil {
			t.Fatalf("%q: procedure is nil", source)
		}
		for _, diagnostic := range diagnostics {
			if diagnostic.Code == diagPAR211 || diagnostic.Code == diagPAR220 {
				t.Fatalf("%q: unexpected ParamArray rejection: %+v", source, diagnostic)
			}
		}
	}
}
