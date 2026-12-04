package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/project"
)

func parseQualifiedDefault(t *testing.T, sourceText string) ast.Expression {
	t.Helper()
	tokens, diagnostics := lexer.New(sourceText).Scan()
	if len(diagnostics) != 0 {
		t.Fatalf("lex %q: %+v", sourceText, diagnostics)
	}
	expression, diagnostics := parser.New(tokens).ParseExpression()
	if len(diagnostics) != 0 {
		t.Fatalf("parse %q: %+v", sourceText, diagnostics)
	}
	return expression
}

func TestOptionalDefaultsResolveQualifiedProjectConstantsAndEnums(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.AddModule(&ast.Module{
		Name: "PublicAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Name: "HiddenBase", Access: ast.PrivateAccess, Value: integerConstant("40")},
			&ast.ConstantDeclaration{Name: "ExportedValue", Access: ast.PublicAccess, Value: parseQualifiedDefault(t, "HiddenBase + 2")},
			&ast.EnumDeclaration{Name: "PublicMode", Access: ast.PublicAccess, Members: []*ast.EnumMember{
				{Name: "Fast", Value: parseQualifiedDefault(t, "HiddenBase + 3")},
				{Name: "Next"},
			}},
		},
	}, "PublicAPI.bas"); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "UseQualifiedDefaults", Kind: ast.SubProcedure,
		Parameters: []*ast.Parameter{
			{Name: "constant", Optional: true, Default: parseQualifiedDefault(t, "Lib.PublicAPI.ExportedValue + 1")},
			{Name: "enumValue", Optional: true, Default: parseQualifiedDefault(t, "Lib.PublicAPI.PublicMode.Fast")},
			{Name: "implicitEnum", Optional: true, Default: parseQualifiedDefault(t, "Lib.PublicAPI.PublicMode.Next")},
		},
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "ConsumerAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure},
	}, "ConsumerAPI.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range analysis.Diagnostics {
		switch diagnostic.Code {
		case "SEM026", "SEM027", "SEM028":
			t.Fatalf("valid qualified project default rejected: %+v", diagnostic)
		}
	}
}

func TestOptionalDefaultsQualifiedLookupHonorsExportBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options []*ast.OptionStatement
		want    int
	}{
		{name: "private member", want: 1},
		{
			name: "option private module",
			options: []*ast.OptionStatement{{
				Name: "Private", Value: &ast.IdentifierExpression{Name: "Module"},
			}},
			want: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			library, err := project.New("Library")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := library.AddModule(&ast.Module{
				Name: "PublicAPI", Kind: ast.StandardModule, Options: tc.options,
				Declarations: []ast.Declaration{
					&ast.ConstantDeclaration{Name: "Hidden", Access: ast.PrivateAccess, Value: integerConstant("7")},
					&ast.ConstantDeclaration{Name: "Visible", Access: ast.PublicAccess, Value: integerConstant("8")},
				},
			}, "PublicAPI.bas"); err != nil {
				t.Fatal(err)
			}
			consumer, err := project.New("Consumer")
			if err != nil {
				t.Fatal(err)
			}
			if err := consumer.AddProjectReference("Lib", library); err != nil {
				t.Fatal(err)
			}
			procedure := &ast.ProcedureDeclaration{
				Name: "Use", Kind: ast.SubProcedure,
				Parameters: []*ast.Parameter{{
					Name: "bad", Optional: true,
					Default: parseQualifiedDefault(t, "Lib.PublicAPI.Hidden"),
				}},
			}
			if _, err := consumer.AddModule(&ast.Module{
				Name: "ConsumerAPI", Kind: ast.StandardModule,
				Declarations: []ast.Declaration{procedure},
			}, "ConsumerAPI.bas"); err != nil {
				t.Fatal(err)
			}
			analysis, err := AnalyzeProjectSemantics(consumer)
			if err != nil {
				t.Fatal(err)
			}
			count := 0
			for _, diagnostic := range analysis.Diagnostics {
				if diagnostic.Code == "SEM026" {
					count++
				}
			}
			if count != tc.want {
				t.Fatalf("SEM026 count=%d, want %d; diagnostics=%+v", count, tc.want, analysis.Diagnostics)
			}
		})
	}
}

func TestQualifiedOptionalDefaultsKeepProjectAliasesIsolated(t *testing.T) {
	first, err := project.New("FirstLibrary")
	if err != nil {
		t.Fatal(err)
	}
	second, err := project.New("SecondLibrary")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		model *project.Project
		value string
	}{{first, "11"}, {second, "22"}} {
		if _, err := item.model.AddModule(&ast.Module{
			Name: "API", Kind: ast.StandardModule,
			Declarations: []ast.Declaration{&ast.ConstantDeclaration{
				Name: "Value", Access: ast.PublicAccess, Value: integerConstant(item.value),
			}},
		}, "API.bas"); err != nil {
			t.Fatal(err)
		}
	}
	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("First", first); err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Second", second); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "Use", Kind: ast.SubProcedure,
		Parameters: []*ast.Parameter{
			{Name: "first", Optional: true, Default: parseQualifiedDefault(t, "First.API.Value")},
			{Name: "second", Optional: true, Default: parseQualifiedDefault(t, "Second.API.Value")},
			{Name: "missing", Optional: true, Default: parseQualifiedDefault(t, "First.Missing.Value")},
			{Name: "unknown", Optional: true, Default: parseQualifiedDefault(t, "First.API.DoesNotExist")},
		},
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "ConsumerAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure},
	}, "ConsumerAPI.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	scope, ok := analysis.Scopes.ModuleScope("ConsumerAPI")
	if !ok {
		t.Fatal("consumer module scope missing")
	}
	for _, tc := range []struct {
		expression string
		want       int64
	}{{"First.API.Value", 11}, {"Second.API.Value", 22}} {
		value, err := evaluateConstantExpressionWithReferences(parseQualifiedDefault(t, tc.expression), scope, analysis.References)
		if err != nil {
			t.Fatalf("%s: %v", tc.expression, err)
		}
		if value.Kind != ConstantInteger || value.Int != tc.want {
			t.Fatalf("%s = %+v, want %d", tc.expression, value, tc.want)
		}
	}
	invalid := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM026" {
			invalid++
		}
	}
	if invalid != 2 {
		t.Fatalf("unknown module/member should produce two SEM026 diagnostics, got %d: %+v", invalid, analysis.Diagnostics)
	}
}

func TestOptionalDefaultsResolveTransitiveProjectConstantDependencies(t *testing.T) {
	base, err := project.New("BaseLibrary")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := base.AddModule(&ast.Module{
		Name: "BaseAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Name: "BaseValue", Access: ast.PublicAccess, Value: integerConstant("20")},
		},
	}, "BaseAPI.bas"); err != nil {
		t.Fatal(err)
	}

	middle, err := project.New("MiddleLibrary")
	if err != nil {
		t.Fatal(err)
	}
	if err := middle.AddProjectReference("Base", base); err != nil {
		t.Fatal(err)
	}
	if _, err := middle.AddModule(&ast.Module{
		Name: "MiddleAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{
				Name: "Forwarded", Access: ast.PublicAccess,
				Value: parseQualifiedDefault(t, "Base.BaseAPI.BaseValue + 2"),
			},
			&ast.EnumDeclaration{
				Name: "ForwardedMode", Access: ast.PublicAccess,
				Members: []*ast.EnumMember{
					{Name: "First", Value: parseQualifiedDefault(t, "Base.BaseAPI.BaseValue + 3")},
					{Name: "Second"},
				},
			},
		},
	}, "MiddleAPI.bas"); err != nil {
		t.Fatal(err)
	}

	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Middle", middle); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "UseTransitiveDefaults", Kind: ast.SubProcedure,
		Parameters: []*ast.Parameter{
			{Name: "value", Optional: true, Default: parseQualifiedDefault(t, "Middle.MiddleAPI.Forwarded")},
			{Name: "enumValue", Optional: true, Default: parseQualifiedDefault(t, "Middle.MiddleAPI.ForwardedMode.First")},
			{Name: "implicitValue", Optional: true, Default: parseQualifiedDefault(t, "Middle.MiddleAPI.ForwardedMode.Second")},
		},
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "ConsumerAPI", Kind: ast.StandardModule, Declarations: []ast.Declaration{procedure},
	}, "ConsumerAPI.bas"); err != nil {
		t.Fatal(err)
	}

	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM026" || diagnostic.Code == "SEM027" || diagnostic.Code == "SEM028" {
			t.Fatalf("transitive project constant rejected: %+v", diagnostic)
		}
	}
	scope, ok := analysis.Scopes.ModuleScope("ConsumerAPI")
	if !ok {
		t.Fatal("consumer module scope missing")
	}
	for _, tc := range []struct {
		expression string
		want       int64
	}{
		{"Middle.MiddleAPI.Forwarded", 22},
		{"Middle.MiddleAPI.ForwardedMode.First", 23},
		{"Middle.MiddleAPI.ForwardedMode.Second", 24},
	} {
		value, err := evaluateConstantExpressionWithReferences(parseQualifiedDefault(t, tc.expression), scope, analysis.References)
		if err != nil {
			t.Fatalf("%s: %v", tc.expression, err)
		}
		if value.Kind != ConstantInteger || value.Int != tc.want {
			t.Fatalf("%s = %+v, want %d", tc.expression, value, tc.want)
		}
	}
}

func TestOptionalDefaultsRejectTransitiveProjectConstantCycle(t *testing.T) {
	projectA, err := project.New("ProjectA")
	if err != nil {
		t.Fatal(err)
	}
	projectB, err := project.New("ProjectB")
	if err != nil {
		t.Fatal(err)
	}
	if err := projectA.AddProjectReference("B", projectB); err != nil {
		t.Fatal(err)
	}
	if err := projectB.AddProjectReference("A", projectA); err != nil {
		t.Fatal(err)
	}
	if _, err := projectA.AddModule(&ast.Module{
		Name: "AAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{
				Name: "ValueA", Access: ast.PublicAccess,
				Value: parseQualifiedDefault(t, "B.BAPI.ValueB + 1"),
			},
		},
	}, "AAPI.bas"); err != nil {
		t.Fatal(err)
	}
	if _, err := projectB.AddModule(&ast.Module{
		Name: "BAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{
				Name: "ValueB", Access: ast.PublicAccess,
				Value: parseQualifiedDefault(t, "A.AAPI.ValueA + 1"),
			},
		},
	}, "BAPI.bas"); err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("A", projectA); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "UseCyclicDefault", Kind: ast.SubProcedure,
		Parameters: []*ast.Parameter{{
			Name: "value", Optional: true,
			Default: parseQualifiedDefault(t, "A.AAPI.ValueA"),
		}},
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "ConsumerAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure},
	}, "ConsumerAPI.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM026" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected SEM026 for transitive project constant cycle, got %+v", analysis.Diagnostics)
	}
}

func TestOptionalDefaultsRejectMixedCrossProjectConstantEnumCycle(t *testing.T) {
	projectA, err := project.New("ProjectA")
	if err != nil {
		t.Fatal(err)
	}
	projectB, err := project.New("ProjectB")
	if err != nil {
		t.Fatal(err)
	}
	if err := projectA.AddProjectReference("B", projectB); err != nil {
		t.Fatal(err)
	}
	if err := projectB.AddProjectReference("A", projectA); err != nil {
		t.Fatal(err)
	}
	if _, err := projectA.AddModule(&ast.Module{
		Name: "AAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{
				Name: "ValueA", Access: ast.PublicAccess,
				Value: parseQualifiedDefault(t, "B.BAPI.Mode.Value + 1"),
			},
		},
	}, "AAPI.bas"); err != nil {
		t.Fatal(err)
	}
	if _, err := projectB.AddModule(&ast.Module{
		Name: "BAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.EnumDeclaration{
				Name: "Mode", Access: ast.PublicAccess,
				Members: []*ast.EnumMember{{
					Name: "Value", Value: parseQualifiedDefault(t, "A.AAPI.ValueA + 1"),
				}},
			},
		},
	}, "BAPI.bas"); err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("A", projectA); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "UseMixedCycle", Kind: ast.SubProcedure,
		Parameters: []*ast.Parameter{{
			Name: "value", Optional: true,
			Default: parseQualifiedDefault(t, "A.AAPI.ValueA"),
		}},
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "ConsumerAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure},
	}, "ConsumerAPI.bas"); err != nil {
		t.Fatal(err)
	}
	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM026" {
			return
		}
	}
	t.Fatalf("expected SEM026 for Const -> Enum -> Const cycle, got %+v", analysis.Diagnostics)
}


func TestQualifiedEnumMembersKeepDeclaringProjectIdentityAndValues(t *testing.T) {
	newLibrary := func(name, guid, start string) *project.Project {
		t.Helper()
		library, err := project.New(name)
		if err != nil {
			t.Fatal(err)
		}
		library.GUID = guid
		if _, err := library.AddModule(&ast.Module{
			Name: "API", Kind: ast.StandardModule,
			Declarations: []ast.Declaration{
				&ast.EnumDeclaration{
					Name: "Mode", Access: ast.PublicAccess,
					Members: []*ast.EnumMember{
						{Name: "Value", Value: integerConstant(start)},
						{Name: "Next"},
					},
				},
			},
		}, "API.bas"); err != nil {
			t.Fatal(err)
		}
		return library
	}

	first := newLibrary("FirstLibrary", "{FIRST-ENUM-LIB}", "11")
	second := newLibrary("SecondLibrary", "{SECOND-ENUM-LIB}", "21")
	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("First", first); err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Second", second); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "UseEnums", Kind: ast.SubProcedure,
		Parameters: []*ast.Parameter{
			{Name: "first", Optional: true, Default: parseQualifiedDefault(t, "First.API.Mode.Value")},
			{Name: "firstNext", Optional: true, Default: parseQualifiedDefault(t, "First.API.Mode.Next")},
			{Name: "second", Optional: true, Default: parseQualifiedDefault(t, "Second.API.Mode.Value")},
			{Name: "secondNext", Optional: true, Default: parseQualifiedDefault(t, "Second.API.Mode.Next")},
		},
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "ConsumerAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure},
	}, "ConsumerAPI.bas"); err != nil {
		t.Fatal(err)
	}

	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM026" || diagnostic.Code == "SEM027" || diagnostic.Code == "SEM028" {
			t.Fatalf("valid qualified enum member rejected: %+v", diagnostic)
		}
	}
	scope, ok := analysis.Scopes.ModuleScope("ConsumerAPI")
	if !ok {
		t.Fatal("consumer module scope missing")
	}

	for _, tc := range []struct {
		expression string
		identity   string
		want       int64
	}{
		{"First.API.Mode.Value", first.Identity(), 11},
		{"First.API.Mode.Next", first.Identity(), 12},
		{"Second.API.Mode.Value", second.Identity(), 21},
		{"Second.API.Mode.Next", second.Identity(), 22},
	} {
		expression := parseQualifiedDefault(t, tc.expression)
		symbol, ok := resolveQualifiedConstantExpression(expression, analysis.References)
		if !ok || symbol == nil || symbol.Kind != EnumMemberSymbol {
			t.Fatalf("%s did not resolve to an EnumMemberSymbol: %#v", tc.expression, symbol)
		}
		if symbol.ProjectIdentity != tc.identity {
			t.Fatalf("%s resolved project identity = %q, want %q", tc.expression, symbol.ProjectIdentity, tc.identity)
		}
		value, err := evaluateConstantExpressionWithReferences(expression, scope, analysis.References)
		if err != nil {
			t.Fatalf("%s: %v", tc.expression, err)
		}
		if value.Kind != ConstantInteger || value.Int != tc.want {
			t.Fatalf("%s = %+v, want %d", tc.expression, value, tc.want)
		}
	}
}
