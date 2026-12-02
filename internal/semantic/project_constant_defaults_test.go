package semantic

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/token"
)

func integerConstant(value string) ast.Expression {
	return &ast.LiteralExpression{Token: token.Token{Kind: token.IntegerLiteral, Lexeme: value}}
}

func TestAnalyzeProjectSemanticsEvaluatesImportedConstantsInDeclaringModule(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	hidden := &ast.ConstantDeclaration{Name: "HiddenBase", Access: ast.PrivateAccess, Value: integerConstant("40")}
	exported := &ast.ConstantDeclaration{
		Name: "ExportedValue", Access: ast.PublicAccess,
		Value: &ast.BinaryExpression{
			Left:     &ast.IdentifierExpression{Name: "HiddenBase"},
			Operator: token.Token{Kind: token.Plus, Lexeme: "+"},
			Right:    integerConstant("2"),
		},
	}
	enum := &ast.EnumDeclaration{
		Name: "PublicMode", Access: ast.PublicAccess,
		Members: []*ast.EnumMember{{
			Name: "Fast",
			Value: &ast.BinaryExpression{
				Left:     &ast.IdentifierExpression{Name: "HiddenBase"},
				Operator: token.Token{Kind: token.Plus, Lexeme: "+"},
				Right:    integerConstant("3"),
			},
		}},
	}
	if _, err := library.AddModule(&ast.Module{
		Name: "PublicAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{hidden, exported, enum},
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
	defaults := &ast.ProcedureDeclaration{
		Name: "UseDefaults", Kind: ast.SubProcedure,
		Parameters: []*ast.Parameter{
			{Name: "value", Optional: true, Default: &ast.IdentifierExpression{Name: "ExportedValue"}},
			{Name: "mode", Optional: true, Default: &ast.MemberExpression{
				Receiver: &ast.IdentifierExpression{Name: "PublicMode"},
				Name:     "Fast",
			}},
		},
	}
	if _, err := consumer.AddModule(&ast.Module{
		Name: "ConsumerAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{defaults},
	}, "ConsumerAPI.bas"); err != nil {
		t.Fatal(err)
	}

	analysis, err := AnalyzeProjectSemantics(consumer)
	if err != nil {
		t.Fatal(err)
	}
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM026" || diagnostic.Code == "SEM027" || diagnostic.Code == "SEM028" || diagnostic.Code == "SEM029" {
			t.Fatalf("valid imported constant dependency produced diagnostic: %+v", diagnostic)
		}
	}
}

func TestAnalyzeProjectSemanticsDoesNotExportPrivateConstantDependencies(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.AddModule(&ast.Module{
		Name: "PublicAPI", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Name: "HiddenBase", Access: ast.PrivateAccess, Value: integerConstant("40")},
			&ast.ConstantDeclaration{Name: "ExportedValue", Access: ast.PublicAccess, Value: integerConstant("42")},
		},
	}, "PublicAPI.bas"); err != nil {
		t.Fatal(err)
	}
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "UsePrivate", Kind: ast.SubProcedure,
		Parameters: []*ast.Parameter{{Name: "value", Optional: true, Default: &ast.IdentifierExpression{Name: "HiddenBase"}}},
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
		}
	}
	if !found {
		t.Fatalf("private dependency must remain invisible to consumer; diagnostics=%+v", analysis.Diagnostics)
	}
}

func TestAnalyzeProjectSemanticsHonorsOptionPrivateForImportedConstants(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := library.AddModule(&ast.Module{
		Name: "PrivateAPI", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Private", Value: &ast.IdentifierExpression{Name: "Module"}}},
		Declarations: []ast.Declaration{
			&ast.ConstantDeclaration{Name: "ExportedValue", Access: ast.PublicAccess, Value: integerConstant("42")},
			&ast.EnumDeclaration{Name: "PublicMode", Access: ast.PublicAccess, Members: []*ast.EnumMember{{Name: "Fast"}}},
		},
	}, "PrivateAPI.bas"); err != nil {
		t.Fatal(err)
	}
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{
		Name: "UseHiddenAPI", Kind: ast.SubProcedure,
		Parameters: []*ast.Parameter{
			{Name: "value", Optional: true, Default: &ast.IdentifierExpression{Name: "ExportedValue"}},
			{Name: "mode", Optional: true, Default: &ast.MemberExpression{Receiver: &ast.IdentifierExpression{Name: "PublicMode"}, Name: "Fast"}},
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
	count := 0
	for _, diagnostic := range analysis.Diagnostics {
		if diagnostic.Code == "SEM026" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("Option Private Module must hide both exports; SEM026 count=%d diagnostics=%+v", count, analysis.Diagnostics)
	}
}
