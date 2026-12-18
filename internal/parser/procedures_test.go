package parser

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
)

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


