package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/project"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestNewEvaluationContextFromProjectPreservesIdentityOrderOptionsAndReferences(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	library.GUID = "{LIBRARY-GUID}"
	if _, err := library.AddModule(&ast.Module{Name: "Api", Kind: ast.StandardModule, Declarations: []ast.Declaration{
		procedure("Answer", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Answer = 42"),
	}}, "Api.bas"); err != nil {
		t.Fatal(err)
	}
	libraryContext, analysis, err := NewEvaluationContextFromProject(library, nil)
	if err != nil {
		t.Fatalf("bootstrap library project: %v", err)
	}
	if analysis == nil || libraryContext.projectIdentity != library.Identity() {
		t.Fatalf("analysis=%v identity=%q, want %q", analysis != nil, libraryContext.projectIdentity, library.Identity())
	}

	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	consumer.GUID = "{CONSUMER-GUID}"
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	first := &ast.Module{Name: "First", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{
			procedure("Run", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Run = Lib.Api.Answer()"),
		},
	}
	second := &ast.Module{Name: "Second", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Compare", Value: &ast.IdentifierExpression{Name: "Text"}}},
	}
	if _, err := consumer.AddModule(first, "First.bas"); err != nil {
		t.Fatal(err)
	}
	if _, err := consumer.AddModule(second, "Second.bas"); err != nil {
		t.Fatal(err)
	}

	ctx, analysis, err := NewEvaluationContextFromProject(consumer, map[string]*EvaluationContext{"lib": libraryContext})
	if err != nil {
		t.Fatalf("bootstrap consumer project: %v", err)
	}
	if analysis == nil || ctx.projectIdentity != consumer.Identity() {
		t.Fatalf("analysis=%v identity=%q, want %q", analysis != nil, ctx.projectIdentity, consumer.Identity())
	}
	if len(ctx.modules) != 2 || ctx.modules["first"] == nil || ctx.modules["second"] == nil {
		t.Fatalf("registered module keys = %#v", ctx.modules)
	}
	if ctx.modules["first"].module != first || ctx.modules["second"].module != second {
		t.Fatal("project module order/AST identity was not preserved")
	}
	if !ctx.modules["first"].options.Explicit || ctx.modules["second"].options.Compare != semantic.CompareText {
		t.Fatalf("module options were not preserved: first=%+v second=%+v", ctx.modules["first"].options, ctx.modules["second"].options)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("First.Run()"))
	if err != nil {
		t.Fatalf("execute bootstrapped project reference call: %v", err)
	}
	if got, _ := result.Int64(); got != 42 {
		t.Fatalf("project reference result = %d, want 42", got)
	}
}

func TestNewEvaluationContextFromProjectRequiresRuntimeContextsForProjectReferences(t *testing.T) {
	library, _ := project.New("Library")
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}
	ctx, analysis, err := NewEvaluationContextFromProject(consumer, nil)
	if err == nil || ctx != nil || analysis == nil {
		t.Fatalf("context=%v analysis=%v err=%v; want missing-reference failure", ctx, analysis != nil, err)
	}
}

func TestNewEvaluationContextFromProjectRejectsSemanticErrorsBeforePublishing(t *testing.T) {
	model, _ := project.New("Invalid")
	module := &ast.Module{
		Name: "Main", Kind: ast.StandardModule,
		Options: []*ast.OptionStatement{{Name: "Explicit"}},
		Declarations: []ast.Declaration{
			procedure("Run", ast.SubProcedure, nil, nil, "missingName = 1"),
		},
	}
	if _, err := model.AddModule(module, "Main.bas"); err != nil {
		t.Fatal(err)
	}
	ctx, analysis, err := NewEvaluationContextFromProject(model, nil)
	if ctx != nil || analysis == nil {
		t.Fatalf("context=%v analysis=%v, want no context and retained analysis", ctx, analysis != nil)
	}
	var validation *semantic.ProjectValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ProjectValidationError", err)
	}
}
