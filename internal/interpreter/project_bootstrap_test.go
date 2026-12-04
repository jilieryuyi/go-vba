package interpreter

import (
	"errors"
	"strings"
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


func TestNewEvaluationContextFromProjectPreflightsAllReferenceGraphsBeforeJoining(t *testing.T) {
	firstProject, _ := project.New("FirstLibrary")
	secondProject, _ := project.New("SecondLibrary")
	consumer, _ := project.New("Consumer")
	if err := consumer.AddProjectReference("First", firstProject); err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Second", secondProject); err != nil {
		t.Fatal(err)
	}

	firstContext := NewEvaluationContext(semantic.ModuleOptions{})
	secondContext := NewEvaluationContext(semantic.ModuleOptions{})
	if err := secondContext.RegisterModule(&ast.Module{Name: "Api", Kind: ast.StandardModule,
		Declarations: []ast.Declaration{procedure("Touch", ast.FunctionProcedure, nil, &ast.TypeReference{Name: "Long"}, "Touch = 1")},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := secondContext.Evaluate(parseExpressionForContext("Api.Touch()")); err != nil {
		t.Fatal(err)
	}
	firstCoordinator := firstContext.projectExecution
	secondCoordinator := secondContext.projectExecution
	ctx, analysis, err := NewEvaluationContextFromProject(consumer, map[string]*EvaluationContext{
		"First": firstContext,
		"Second": secondContext,
	})
	if err == nil || ctx != nil || analysis == nil {
		t.Fatalf("context=%v analysis=%v err=%v; want frozen reference graph failure", ctx, analysis != nil, err)
	}
	if firstContext.projectExecution != firstCoordinator {
		t.Fatal("first referenced context was rebound before later reference preflight failed")
	}
	if secondContext.projectExecution != secondCoordinator {
		t.Fatal("frozen second referenced context coordinator changed")
	}
}


func TestNewEvaluationContextFromProjectRejectsAmbiguousRuntimeAliases(t *testing.T) {
	library, err := project.New("Library")
	if err != nil {
		t.Fatal(err)
	}
	consumer, err := project.New("Consumer")
	if err != nil {
		t.Fatal(err)
	}
	if err := consumer.AddProjectReference("Lib", library); err != nil {
		t.Fatal(err)
	}

	first := NewEvaluationContext(semantic.ModuleOptions{})
	second := NewEvaluationContext(semantic.ModuleOptions{})
	firstCoordinator := first.projectExecution
	secondCoordinator := second.projectExecution

	ctx, analysis, err := NewEvaluationContextFromProject(consumer, map[string]*EvaluationContext{
		"Lib": first,
		"lib": second,
	})
	if err == nil || ctx != nil || analysis == nil {
		t.Fatalf("context=%v analysis=%v err=%v; want ambiguous alias failure", ctx, analysis != nil, err)
	}
	if !strings.Contains(err.Error(), "duplicate case-insensitive alias") {
		t.Fatalf("error = %v, want duplicate case-insensitive alias diagnostic", err)
	}
	if first.projectExecution != firstCoordinator || second.projectExecution != secondCoordinator {
		t.Fatal("ambiguous aliases must be rejected before mutating referenced execution graphs")
	}
}
