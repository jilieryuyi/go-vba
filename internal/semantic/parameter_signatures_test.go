package semantic

import (
	"testing"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
	"strings"
)

// ---- Consolidated from parameter_defaults_test.go ----

func TestDiagnoseOptionalParameterDefaults(t *testing.T) {
	span := source.Span{Start: source.Position{Line: 2, Column: 20}, End: source.Position{Line: 2, Column: 30}}
	literal := &ast.LiteralExpression{NodeBase: ast.NodeBase{Span: span}, Token: token.Token{Kind: token.IntegerLiteral, Lexeme: "1"}}
	scope := NewScope("Module1", ModuleScope, nil)
	RegisterVBABuiltins(scope)
	enumMember := &ast.EnumMember{Name: "Fast"}
	enumDeclaration := &ast.EnumDeclaration{Name: "Mode", Members: []*ast.EnumMember{enumMember}}
	_ = scope.Declare(&Symbol{Name: "Mode", Kind: EnumSymbol, Node: enumDeclaration})
	_ = scope.Declare(&Symbol{Name: "Fast", Kind: EnumMemberSymbol, ContainerName: "Mode", Node: enumMember})
	_ = scope.Declare(&Symbol{Name: "DefaultSize", Kind: ConstantSymbol, Node: &ast.ConstantDeclaration{Name: "DefaultSize", Value: literal}})
	_ = scope.Declare(&Symbol{Name: "MutableValue", Kind: VariableSymbol})
	_ = scope.Declare(&Symbol{Name: "BadConstant", Kind: ConstantSymbol, Node: &ast.ConstantDeclaration{Name: "BadConstant", Value: &ast.IdentifierExpression{Name: "MutableValue"}}})
	_ = scope.Declare(&Symbol{Name: "CycleA", Kind: ConstantSymbol, Node: &ast.ConstantDeclaration{Name: "CycleA", Value: &ast.IdentifierExpression{Name: "CycleB"}}})
	_ = scope.Declare(&Symbol{Name: "CycleB", Kind: ConstantSymbol, Node: &ast.ConstantDeclaration{Name: "CycleB", Value: &ast.IdentifierExpression{Name: "CycleA"}}})

	cases := []struct {
		name       string
		expression ast.Expression
		want       bool
	}{
		{"literal", literal, false},
		{"constant reference", &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "DefaultSize"}, false},
		{"intrinsic constant", &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "vbCr"}, false},
		{"qualified enum constant", &ast.MemberExpression{NodeBase: ast.NodeBase{Span: span}, Receiver: &ast.IdentifierExpression{Name: "Mode"}, Name: "Fast"}, false},
		{"constant arithmetic", &ast.BinaryExpression{NodeBase: ast.NodeBase{Span: span}, Left: literal, Operator: token.Token{Kind: token.Plus, Lexeme: "+"}, Right: &ast.IdentifierExpression{Name: "DefaultSize"}}, false},
		{"variable reference", &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "MutableValue"}, true},
		{"constant with mutable dependency", &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "BadConstant"}, true},
		{"cyclic constants", &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "CycleA"}, true},
		{"unknown reference", &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "Missing"}, true},
		{"function call", &ast.CallExpression{NodeBase: ast.NodeBase{Span: span}}, true},
		{"member access", &ast.MemberExpression{NodeBase: ast.NodeBase{Span: span}}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			declaration := &ast.ProcedureDeclaration{Parameters: []*ast.Parameter{{Optional: true, Default: tc.expression}}}
			diagnostics := DiagnoseOptionalParameterDefaults(declaration, scope)
			if (len(diagnostics) != 0) != tc.want {
				t.Fatalf("diagnostics = %+v, want invalid=%v", diagnostics, tc.want)
			}
			for _, diagnostic := range diagnostics {
				if diagnostic.Code != "SEM026" || !diagnostic.Span.IsValid() {
					t.Fatalf("unexpected diagnostic: %+v", diagnostic)
				}
			}
		})
	}
}

func TestAnalyzeProjectSemanticsValidatesOptionalDefaultsAgainstConstants(t *testing.T) {
	model, err := project.New("OptionalDefaults")
	if err != nil {
		t.Fatal(err)
	}
	span := source.Span{Start: source.Position{Line: 3, Column: 20}, End: source.Position{Line: 3, Column: 30}}
	module := &ast.Module{Name: "Module1", Declarations: []ast.Declaration{
		&ast.ConstantDeclaration{Name: "DefaultSize", Value: &ast.LiteralExpression{}},
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "MutableValue"}}},
		&ast.EnumDeclaration{Name: "Mode", Members: []*ast.EnumMember{{Name: "Fast"}}},
		&ast.ProcedureDeclaration{Name: "Good", Parameters: []*ast.Parameter{{
			Name: "value", Optional: true, Default: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "DefaultSize"},
			NodeBase: ast.NodeBase{Span: span},
		}}},
		&ast.ProcedureDeclaration{Name: "EnumGood", Parameters: []*ast.Parameter{{Name: "value", Optional: true, Default: &ast.MemberExpression{NodeBase: ast.NodeBase{Span: span}, Receiver: &ast.IdentifierExpression{Name: "Mode"}, Name: "Fast"}, NodeBase: ast.NodeBase{Span: span}}}},
		&ast.ProcedureDeclaration{Name: "Bad", Parameters: []*ast.Parameter{{
			Name: "value", Optional: true, Default: &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: span}, Name: "MutableValue"},
			NodeBase: ast.NodeBase{Span: span},
		}}},
	}}
	if _, err := model.AddModule(module, "Module1.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM026" && diagnostic.Span.IsValid() {
			return
		}
	}
	t.Fatalf("expected SEM026 for variable default reference, got %+v", analysis.Diagnostics)
}

func TestDiagnoseOptionalParameterDefaultTypeConversion(t *testing.T) {
	scope := NewScope("M", ModuleScope, nil)
	RegisterVBABuiltins(scope)
	cases := []struct {
		name, expression, typeName string
		wantCode                   string
	}{
		{"byte in range", "255", "Byte", ""},
		{"byte overflow", "256", "Byte", "SEM028"},
		{"integer lower bound", "-32768", "Integer", ""},
		{"integer overflow", "32768", "Integer", "SEM028"},
		{"long overflow", "2147483648", "Long", "SEM028"},
		{"boolean numeric", "-1", "Boolean", ""},
		{"string literal", "\"hello\"", "String", ""},
		{"string to integer", "\"12\"", "Integer", ""},
		{"unsupported date", "1", "Date", "SEM028"},
		{"variant accepts null", "Null", "Variant", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expression := parseConstantTestExpression(t, tc.expression)
			parameter := &ast.Parameter{
				Optional: true, Default: expression,
				Type: &ast.TypeReference{Name: tc.typeName, IsVariant: tc.typeName == "Variant"},
			}
			diagnostics := DiagnoseOptionalParameterDefaults(&ast.ProcedureDeclaration{Parameters: []*ast.Parameter{parameter}}, scope)
			if tc.wantCode == "" && len(diagnostics) != 0 {
				t.Fatalf("unexpected diagnostics: %+v", diagnostics)
			}
			if tc.wantCode != "" {
				if len(diagnostics) != 1 || diagnostics[0].Code != tc.wantCode || !diagnostics[0].Span.IsValid() {
					t.Fatalf("diagnostics = %+v, want %s", diagnostics, tc.wantCode)
				}
			}
		})
	}
}

func TestDiagnoseOptionalParameterDefaultEvaluationFailure(t *testing.T) {
	scope := NewScope("M", ModuleScope, nil)
	expression := parseConstantTestExpression(t, "1 / 0")
	diagnostics := DiagnoseOptionalParameterDefaults(&ast.ProcedureDeclaration{
		Parameters: []*ast.Parameter{{Optional: true, Default: expression}},
	}, scope)
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM027" {
		t.Fatalf("diagnostics = %+v, want SEM027", diagnostics)
	}
}


// ---- Consolidated from parameter_signatures_test.go ----

func TestDiagnoseParameterSignaturesForHostConstructedAST(t *testing.T) {
	span := source.Span{Start: source.Position{Line: 3, Column: 5}, End: source.Position{Line: 3, Column: 18}}
	longType := &ast.TypeReference{Name: "Long"}
	variantType := &ast.TypeReference{Name: "Variant", IsVariant: true}
	cases := []struct {
		name       string
		parameters []*ast.Parameter
		want       string
	}{
		{"required after optional", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, Optional: true, Type: variantType}, {NodeBase: ast.NodeBase{Span: span}, Type: longType}}, "SEM023"},
		{"ParamArray with Optional", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, Optional: true, Type: variantType}, {NodeBase: ast.NodeBase{Span: span}, ParamArray: true, IsArray: true, Type: variantType}}, "SEM018"},
		{"ParamArray not final", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, ParamArray: true, IsArray: true, Type: variantType}, {NodeBase: ast.NodeBase{Span: span}, Type: longType}}, "SEM019"},
		{"ParamArray wrong type", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, ParamArray: true, IsArray: true, Type: longType}}, "SEM020"},
		{"ParamArray missing suffix", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, ParamArray: true, Type: variantType, Passing: ast.ByVal}}, "SEM021"},
		{"ParamArray with explicit dimensions", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, ParamArray: true, IsArray: true, Dimensions: []*ast.ArrayBound{{}}, Type: variantType, Passing: ast.ByVal}}, "SEM021"},
		{"ParamArray with explicit rank", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, ParamArray: true, IsArray: true, ArrayRank: 2, Type: variantType, Passing: ast.ByVal}}, "SEM021"},
		{"ParamArray not ByVal", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, ParamArray: true, IsArray: true, Type: variantType, Passing: ast.ByRef}}, "SEM029"},
		{"Optional non-Variant without default", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, Optional: true, Type: longType}}, "SEM024"},
		{"default without Optional", []*ast.Parameter{{NodeBase: ast.NodeBase{Span: span}, Type: longType, Default: &ast.LiteralExpression{}}}, "SEM025"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diagnostics := DiagnoseParameterSignatures(&ast.ProcedureDeclaration{Parameters: tc.parameters})
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == tc.want {
					if !diagnostic.Span.IsValid() {
						t.Fatalf("invalid diagnostic span: %+v", diagnostic)
					}
					return
				}
			}
			t.Fatalf("missing %s diagnostic: %+v", tc.want, diagnostics)
		})
	}
}

func TestAnalyzeProjectSemanticsValidatesHostConstructedProcedureParameters(t *testing.T) {
	model, err := project.New("HostAST")
	if err != nil {
		t.Fatal(err)
	}
	span := source.Span{Start: source.Position{Line: 1, Column: 10}, End: source.Position{Line: 1, Column: 25}}
	module := &ast.Module{Name: "Module1", Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Name: "Run", Parameters: []*ast.Parameter{
			{NodeBase: ast.NodeBase{Span: span}, Name: "value", Optional: true, Type: &ast.TypeReference{Name: "Long"}},
		}},
	}}
	if _, err := model.AddModule(module, "Module1.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM024" && diagnostic.Span.IsValid() {
			return
		}
	}
	t.Fatalf("expected SEM024 with source span, got %+v", analysis.Diagnostics)
}

func TestDiagnoseParameterSignaturesAcceptsValidForms(t *testing.T) {
	variant := &ast.TypeReference{Name: "Variant", IsVariant: true}
	long := &ast.TypeReference{Name: "Long"}
	cases := [][]*ast.Parameter{
		{{Optional: true, Type: variant}, {Optional: true, Type: long, Default: &ast.LiteralExpression{}}},
		{{Type: long}, {ParamArray: true, IsArray: true, Type: variant, Passing: ast.ByVal}},
		{{Optional: true, Type: variant}},
	}
	for i, parameters := range cases {
		if diagnostics := DiagnoseParameterSignatures(&ast.ProcedureDeclaration{Parameters: parameters}); len(diagnostics) != 0 {
			t.Fatalf("case %d diagnostics: %+v", i, diagnostics)
		}
	}
}




func TestDiagnoseParameterSignaturesAcceptsPropertyParamArrayIndex(t *testing.T) {
	variant := &ast.TypeReference{Name: "Variant", IsVariant: true}
	cases := []*ast.ProcedureDeclaration{
		{Kind: ast.PropertyGetProcedure, Parameters: []*ast.Parameter{{ParamArray: true, IsArray: true, Type: variant, Passing: ast.ByVal}}},
		{Kind: ast.PropertyLetProcedure, Parameters: []*ast.Parameter{{ParamArray: true, IsArray: true, Type: variant, Passing: ast.ByVal}, {Name: "value", Type: &ast.TypeReference{Name: "Long"}}}},
		{Kind: ast.PropertySetProcedure, Parameters: []*ast.Parameter{{ParamArray: true, IsArray: true, Type: variant, Passing: ast.ByVal}, {Name: "value", Type: &ast.TypeReference{Name: "Object", IsObject: true}}}},
	}
	for _, declaration := range cases {
		for _, diagnostic := range DiagnoseParameterSignatures(declaration) {
			if diagnostic.Code == "SEM019" || diagnostic.Code == "SEM031" {
				t.Fatalf("property kind %v rejected valid index ParamArray: %+v", declaration.Kind, diagnostic)
			}
		}
	}
}

func TestDiagnoseParameterSignaturesRejectsParamArrayInPropertyValuePosition(t *testing.T) {
	declaration := &ast.ProcedureDeclaration{
		Kind: ast.PropertyLetProcedure,
		Parameters: []*ast.Parameter{
			{ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
			{ParamArray: true, IsArray: true, Type: &ast.TypeReference{Name: "Variant", IsVariant: true}},
		},
	}
	found := false
	for _, diagnostic := range DiagnoseParameterSignatures(declaration) {
		if diagnostic.Code == "SEM019" { found = true }
	}
	if !found { t.Fatal("expected SEM019 for ParamArray in Property Let value position") }
}




// ---- Consolidated from property_signatures_test.go ----

func propertyParameter(name, typeName string) *ast.Parameter {
	return &ast.Parameter{Name: name, Type: &ast.TypeReference{Name: typeName}, Passing: ast.ByRef}
}

func propertyLiteral(value string) ast.Expression {
	return &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: value}}
}

func TestDiagnosePropertySignaturesAcceptsMatchingAccessors(t *testing.T) {
	module := &ast.Module{Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{
			Name: "Item", Kind: ast.PropertyGetProcedure,
			Parameters: []*ast.Parameter{propertyParameter("index", "Long")},
			ReturnType: &ast.TypeReference{Name: "String"},
		},
		&ast.ProcedureDeclaration{
			Name: "Item", Kind: ast.PropertyLetProcedure,
			Parameters: []*ast.Parameter{
				propertyParameter("index", "Long"),
				propertyParameter("value", "String"),
			},
		},
	}}
	if diagnostics := DiagnosePropertySignatures(module); len(diagnostics) != 0 {
		t.Fatalf("matching property accessors produced diagnostics: %#v", diagnostics)
	}
}

func TestDiagnosePropertySignaturesRejectsIndexMetadataDrift(t *testing.T) {
	tests := []struct {
		name string
		get  *ast.Parameter
		put  *ast.Parameter
	}{
		{name: "parameter name", get: propertyParameter("row", "Long"), put: propertyParameter("column", "Long")},
		{name: "array flag", get: &ast.Parameter{Name: "index", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef}, put: &ast.Parameter{Name: "index", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true}},
		{name: "array rank", get: &ast.Parameter{Name: "index", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{}}}, put: &ast.Parameter{Name: "index", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, Dimensions: []*ast.ArrayBound{{}, {}}}},
		{name: "explicit array rank", get: &ast.Parameter{Name: "index", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, ArrayRank: 2}, put: &ast.Parameter{Name: "index", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef, IsArray: true, ArrayRank: 3}},
		{name: "ParamArray metadata", get: &ast.Parameter{Name: "indexes", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, ParamArray: true, IsArray: true}, put: &ast.Parameter{Name: "indexes", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, IsArray: true}},
		{name: "parameter mechanism", get: &ast.Parameter{Name: "index", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef}, put: &ast.Parameter{Name: "index", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal}},
		{name: "fixed length type metadata", get: &ast.Parameter{Name: "index", Type: &ast.TypeReference{Name: "String", FixedLength: propertyLiteral("4")}, Passing: ast.ByRef}, put: &ast.Parameter{Name: "index", Type: &ast.TypeReference{Name: "String", FixedLength: propertyLiteral("8")}, Passing: ast.ByRef}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			getter := &ast.ProcedureDeclaration{Name: "Item", Kind: ast.PropertyGetProcedure, Parameters: []*ast.Parameter{test.get}, ReturnType: &ast.TypeReference{Name: "String"}}
			setter := &ast.ProcedureDeclaration{Name: "Item", Kind: ast.PropertyLetProcedure, Parameters: []*ast.Parameter{test.put, propertyParameter("value", "String")}}
			diagnostics := DiagnosePropertySignatures(&ast.Module{Declarations: []ast.Declaration{getter, setter}})
			if len(diagnostics) != 1 || diagnostics[0].Code != "SEM018" {
				t.Fatalf("diagnostics = %#v, want one SEM018", diagnostics)
			}
		})
	}
}

func TestDiagnosePropertySignaturesReportsParameterAndValueMismatches(t *testing.T) {
	tests := []struct {
		name string
		get  *ast.ProcedureDeclaration
		set  *ast.ProcedureDeclaration
		code string
	}{
		{
			name: "index count",
			get: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyGetProcedure,
				Parameters: []*ast.Parameter{propertyParameter("row", "Long")},
				ReturnType: &ast.TypeReference{Name: "String"},
			},
			set: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyLetProcedure,
				Parameters: []*ast.Parameter{propertyParameter("value", "String")},
			},
			code: "SEM017",
		},
		{
			name: "index type",
			get: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyGetProcedure,
				Parameters: []*ast.Parameter{propertyParameter("row", "Long")},
				ReturnType: &ast.TypeReference{Name: "String"},
			},
			set: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyLetProcedure,
				Parameters: []*ast.Parameter{
					propertyParameter("row", "String"),
					propertyParameter("value", "String"),
				},
			},
			code: "SEM018",
		},
		{
			name: "missing value",
			get: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyGetProcedure,
				ReturnType: &ast.TypeReference{Name: "String"},
			},
			set: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyLetProcedure,
			},
			code: "SEM017",
		},
		{
			name: "missing value",
			get: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyGetProcedure,
				ReturnType: &ast.TypeReference{Name: "String"},
			},
			set: &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyLetProcedure,
			},
			code: "SEM017",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			module := &ast.Module{Declarations: []ast.Declaration{tc.get, tc.set}}
			diagnostics := DiagnosePropertySignatures(module)
			if len(diagnostics) != 1 || diagnostics[0].Code != tc.code {
				t.Fatalf("diagnostics = %#v, want one %s", diagnostics, tc.code)
			}
		})
	}
}

func TestAnalyzeProjectSemanticsIncludesPropertySignatureDiagnostics(t *testing.T) {
	model, _ := project.New("Properties")
	_, err := model.AddModule(&ast.Module{
		Name: "Main", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Name: "Value", Kind: ast.PropertyGetProcedure,
				ReturnType: &ast.TypeReference{Name: "Long"},
			},
			&ast.ProcedureDeclaration{
				Name: "Value", Kind: ast.PropertyLetProcedure,
				Parameters: []*ast.Parameter{propertyParameter("value", "String")},
			},
		},
	}, "Main.cls")
	if err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(model)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Diagnostics) != 1 || analysis.Diagnostics[0].Code != "SEM019" {
		t.Fatalf("diagnostics = %#v, want one SEM019", analysis.Diagnostics)
	}
}


func TestDiagnosePropertySignaturesRejectsInvalidSetterValueParameters(t *testing.T) {
	longType := &ast.TypeReference{Name: "Long"}
	tests := []struct {
		name string
		parameter *ast.Parameter
		wantCode string
	}{
		{
			name: "Optional value",
			parameter: &ast.Parameter{Name: "value", Type: longType, Passing: ast.ByVal, Optional: true},
			wantCode: "SEM026",
		},
		{
			name: "ParamArray value",
			parameter: &ast.Parameter{Name: "value", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true},
			wantCode: "SEM027",
		},
		{
			name: "default value",
			parameter: &ast.Parameter{Name: "value", Type: longType, Passing: ast.ByVal, Optional: true, Default: propertyLiteral("1")},
			wantCode: "SEM028",
		},
		{
			name: "ByVal array value",
			parameter: &ast.Parameter{Name: "value", Type: longType, Passing: ast.ByVal, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
			wantCode: "SEM029",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setter := &ast.ProcedureDeclaration{
				Name: "Item", Kind: ast.PropertyLetProcedure,
				Parameters: []*ast.Parameter{test.parameter},
			}
			diagnostics := DiagnosePropertySignatures(&ast.Module{Declarations: []ast.Declaration{setter}})
			found := false
			for _, diagnostic := range diagnostics {
				if diagnostic.Code == test.wantCode {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("diagnostics = %#v, want %s", diagnostics, test.wantCode)
			}
		})
	}
}

func TestDiagnosePropertySignaturesAcceptsByRefArraySetterValue(t *testing.T) {
	setter := &ast.ProcedureDeclaration{
		Name: "Items", Kind: ast.PropertyLetProcedure,
		Parameters: []*ast.Parameter{{
			Name: "values", Type: &ast.TypeReference{Name: "Long"},
			Passing: ast.ByRef, IsArray: true,
			Dimensions: []*ast.ArrayBound{{}},
		}},
	}
	if diagnostics := DiagnosePropertySignatures(&ast.Module{Declarations: []ast.Declaration{setter}}); len(diagnostics) != 0 {
		t.Fatalf("valid ByRef array setter produced diagnostics: %#v", diagnostics)
	}
}


func TestDiagnosePropertySignaturesHandlesNilSetterValueParameter(t *testing.T) {
	getter := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertyGetProcedure,
		ReturnType: &ast.TypeReference{Name: "String"},
	}
	setter := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertyLetProcedure,
		Parameters: []*ast.Parameter{nil},
	}
	diagnostics := DiagnosePropertySignatures(&ast.Module{Declarations: []ast.Declaration{getter, setter}})
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM026" {
		t.Fatalf("diagnostics = %#v, want one SEM026 without panic", diagnostics)
	}
}


func TestDiagnosePropertySignaturesRejectsDuplicateAccessors(t *testing.T) {
	baseGetter := func() *ast.ProcedureDeclaration {
		return &ast.ProcedureDeclaration{
			Name: "Item", Kind: ast.PropertyGetProcedure,
			ReturnType: &ast.TypeReference{Name: "String"},
		}
	}
	baseLet := func() *ast.ProcedureDeclaration {
		return &ast.ProcedureDeclaration{
			Name: "Item", Kind: ast.PropertyLetProcedure,
			Parameters: []*ast.Parameter{propertyParameter("value", "String")},
		}
	}
	baseSet := func() *ast.ProcedureDeclaration {
		return &ast.ProcedureDeclaration{
			Name: "Item", Kind: ast.PropertySetProcedure,
			Parameters: []*ast.Parameter{propertyParameter("value", "Object")},
		}
	}
	tests := []struct {
		name string
		declarations []ast.Declaration
		wantMessage string
	}{
		{name: "duplicate Get", declarations: []ast.Declaration{baseGetter(), baseGetter()}, wantMessage: "more than one Get accessor"},
		{name: "duplicate Let", declarations: []ast.Declaration{baseLet(), baseLet()}, wantMessage: "more than one Let accessor"},
		{name: "duplicate Set", declarations: []ast.Declaration{baseSet(), baseSet()}, wantMessage: "more than one Set accessor"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			diagnostics := DiagnosePropertySignatures(&ast.Module{Declarations: test.declarations})
			if len(diagnostics) != 1 || diagnostics[0].Code != "SEM030" {
				t.Fatalf("diagnostics = %#v, want one SEM030", diagnostics)
			}
			if !strings.Contains(diagnostics[0].Message, test.wantMessage) {
				t.Fatalf("diagnostic message = %q, want %q", diagnostics[0].Message, test.wantMessage)
			}
		})
	}
}


func TestDiagnosePropertySignaturesKeepsFirstAccessorAfterDuplicate(t *testing.T) {
	getter := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertyGetProcedure,
		ReturnType: &ast.TypeReference{Name: "String"},
	}
	duplicateGetter := &ast.ProcedureDeclaration{
		Name: "item", Kind: ast.PropertyGetProcedure,
		ReturnType: &ast.TypeReference{Name: "Long"},
	}
	setter := &ast.ProcedureDeclaration{
		Name: "ITEM", Kind: ast.PropertyLetProcedure,
		Parameters: []*ast.Parameter{propertyParameter("value", "String")},
	}
	diagnostics := DiagnosePropertySignatures(&ast.Module{Declarations: []ast.Declaration{
		getter, duplicateGetter, setter,
	}})
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM030" {
		t.Fatalf("diagnostics = %#v, want only duplicate-accessor SEM030; first accessor must remain authoritative", diagnostics)
	}
}


func TestDiagnosePropertySignaturesAllowsSetValueTypeToDifferFromGet(t *testing.T) {
	getter := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertyGetProcedure,
		ReturnType: &ast.TypeReference{Name: "Variant", IsVariant: true},
	}
	setter := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertySetProcedure,
		Parameters: []*ast.Parameter{propertyParameter("value", "Object")},
	}
	if diagnostics := DiagnosePropertySignatures(&ast.Module{Declarations: []ast.Declaration{getter, setter}}); len(diagnostics) != 0 {
		t.Fatalf("valid Property Set with distinct object value type produced diagnostics: %#v", diagnostics)
	}
}

func TestDiagnosePropertySignaturesRejectsNonObjectSetValueType(t *testing.T) {
	setter := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertySetProcedure,
		Parameters: []*ast.Parameter{propertyParameter("value", "Long")},
	}
	diagnostics := DiagnosePropertySignatures(&ast.Module{Declarations: []ast.Declaration{setter}})
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM032" {
		t.Fatalf("diagnostics = %#v, want one SEM032", diagnostics)
	}
}

func TestDiagnosePropertySignaturesAcceptsClassSetValueTypeWithScopes(t *testing.T) {
	model, err := project.New("PropertySetTypes")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.AddModule(&ast.Module{Name: "Widget", Kind: ast.ClassModule}, "Widget.cls"); err != nil {
		t.Fatal(err)
	}
	scopes, err := BuildProjectScopes(model)
	if err != nil {
		t.Fatal(err)
	}
	setter := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertySetProcedure,
		Parameters: []*ast.Parameter{propertyParameter("value", "Widget")},
	}
	if diagnostics := DiagnosePropertySignatures(&ast.Module{Declarations: []ast.Declaration{setter}}, scopes); len(diagnostics) != 0 {
		t.Fatalf("class-valued Property Set produced diagnostics: %#v", diagnostics)
	}
}


func TestDiagnosePropertySignaturesDistinguishesQualifiedIndexTypes(t *testing.T) {
	getter := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertyGetProcedure,
		Parameters: []*ast.Parameter{{
			Name: "index", Type: &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"LibraryA"}},
			Passing: ast.ByRef,
		}},
		ReturnType: &ast.TypeReference{Name: "String"},
	}
	setter := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertyLetProcedure,
		Parameters: []*ast.Parameter{
			{Name: "index", Type: &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"LibraryB"}}, Passing: ast.ByRef},
			propertyParameter("value", "String"),
		},
	}
	diagnostics := DiagnosePropertySignatures(&ast.Module{Declarations: []ast.Declaration{getter, setter}})
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM018" {
		t.Fatalf("diagnostics = %#v, want one SEM018 for different qualified index types", diagnostics)
	}
}

func TestDiagnosePropertySignaturesDistinguishesQualifiedLetValueTypes(t *testing.T) {
	getter := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertyGetProcedure,
		ReturnType: &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"LibraryA"}},
	}
	setter := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertyLetProcedure,
		Parameters: []*ast.Parameter{{
			Name: "value", Type: &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"LibraryB"}},
			Passing: ast.ByRef,
		}},
	}
	diagnostics := DiagnosePropertySignatures(&ast.Module{Declarations: []ast.Declaration{getter, setter}})
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM019" {
		t.Fatalf("diagnostics = %#v, want one SEM019 for different qualified value types", diagnostics)
	}
}

func TestSameTypeReferenceComparesQualifiedModulePath(t *testing.T) {
	left := &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"Library"}, ModuleName: "Models"}
	right := &ast.TypeReference{Name: "Widget", ProjectAliases: []string{"Library"}, ModuleName: "Contracts"}
	if sameTypeReference(left, right) {
		t.Fatal("different module-qualified types must not compare equal")
	}
}


func TestDiagnosePropertySignaturesReportsNonPropertyNameConflict(t *testing.T) {
	module := &ast.Module{Declarations: []ast.Declaration{
		&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "Item"}}},
		&ast.ProcedureDeclaration{Name: "item", Kind: ast.PropertyGetProcedure, ReturnType: &ast.TypeReference{Name: "String"}},
	}}
	diagnostics := DiagnosePropertySignatures(module)
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM033" {
		t.Fatalf("diagnostics = %#v, want one SEM033 for property/variable name conflict", diagnostics)
	}
}


func TestDiagnosePropertySignaturesReportsEnumMemberNameConflict(t *testing.T) {
	module := &ast.Module{Declarations: []ast.Declaration{
		&ast.EnumDeclaration{Name: "Modes", Members: []*ast.EnumMember{{Name: "Item"}}},
		&ast.ProcedureDeclaration{Name: "item", Kind: ast.PropertyGetProcedure, ReturnType: &ast.TypeReference{Name: "String"}},
	}}
	diagnostics := DiagnosePropertySignatures(module)
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM033" {
		t.Fatalf("diagnostics = %#v, want one SEM033 for property/enum-member name conflict", diagnostics)
	}
}

func TestDiagnosePropertySignaturesDoesNotInventEventNameConflict(t *testing.T) {
	module := &ast.Module{Declarations: []ast.Declaration{
		&ast.EventDeclaration{Name: "Item"},
		&ast.ProcedureDeclaration{Name: "item", Kind: ast.PropertyGetProcedure, ReturnType: &ast.TypeReference{Name: "String"}},
	}}
	if diagnostics := DiagnosePropertySignatures(module); len(diagnostics) != 0 {
		t.Fatalf("diagnostics = %#v, event names are not listed as Property name conflicts by the VBA language specification", diagnostics)
	}
}


func TestDiagnosePropertySignaturesAllowsOptionalIndexDefaultsToDiffer(t *testing.T) {
	getter := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertyGetProcedure,
		Parameters: []*ast.Parameter{{Name: "index", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Optional: true, Default: propertyLiteral("1")}},
		ReturnType: &ast.TypeReference{Name: "String"},
	}
	setter := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertyLetProcedure,
		Parameters: []*ast.Parameter{
			{Name: "index", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Optional: true, Default: propertyLiteral("2")},
			propertyParameter("value", "String"),
		},
	}
	if diagnostics := DiagnosePropertySignatures(&ast.Module{Declarations: []ast.Declaration{getter, setter}}); len(diagnostics) != 0 {
		t.Fatalf("different Optional defaults are permitted by MS-VBAL: %#v", diagnostics)
	}
}

func TestDiagnosePropertySignaturesMatchesParamArrayIndexAcrossAccessors(t *testing.T) {
	paramArray := func() *ast.Parameter {
		return &ast.Parameter{Name: "indexes", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, ParamArray: true, IsArray: true}
	}
	getter := &ast.ProcedureDeclaration{Name: "Item", Kind: ast.PropertyGetProcedure, Parameters: []*ast.Parameter{paramArray()}, ReturnType: &ast.TypeReference{Name: "Long"}}
	setter := &ast.ProcedureDeclaration{Name: "Item", Kind: ast.PropertyLetProcedure, Parameters: []*ast.Parameter{paramArray(), propertyParameter("value", "Long")}}
	if diagnostics := DiagnosePropertySignatures(&ast.Module{Declarations: []ast.Declaration{getter, setter}}); len(diagnostics) != 0 {
		t.Fatalf("matching ParamArray index signatures produced diagnostics: %#v", diagnostics)
	}
}


// Property Let and Set accessors share one index-parameter contract. The
// required value parameter is excluded from that comparison, and optional
// index defaults may differ between the accessors under MS-VBAL 5.3.1.7.
func TestDiagnosePropertySignaturesComparesLetAndSetIndexContracts(t *testing.T) {
	param := func(passing ast.PassingMode, defaultValue string) *ast.Parameter {
		return &ast.Parameter{
			Name: "index", Type: &ast.TypeReference{Name: "Variant", IsVariant: true},
			Passing: passing, Optional: true, Default: propertyLiteral(defaultValue),
		}
	}
	let := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertyLetProcedure,
		Parameters: []*ast.Parameter{param(ast.ByRef, "1"), propertyParameter("value", "Variant")},
	}
	set := &ast.ProcedureDeclaration{
		Name: "Item", Kind: ast.PropertySetProcedure,
		Parameters: []*ast.Parameter{param(ast.ByRef, "2"), propertyParameter("value", "Object")},
	}
	if diagnostics := DiagnosePropertySignatures(&ast.Module{Declarations: []ast.Declaration{let, set}}); len(diagnostics) != 0 {
		t.Fatalf("equivalent Let/Set index contracts with different optional defaults produced diagnostics: %#v", diagnostics)
	}

	set.Parameters[0].Passing = ast.ByVal
	diagnostics := DiagnosePropertySignatures(&ast.Module{Declarations: []ast.Declaration{let, set}})
	if len(diagnostics) != 1 || diagnostics[0].Code != "SEM018" {
		t.Fatalf("Let/Set parameter-mechanism mismatch diagnostics = %#v, want one SEM018", diagnostics)
	}
}
