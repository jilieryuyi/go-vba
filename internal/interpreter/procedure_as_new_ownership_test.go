package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func registerAsNewProcedureFixture(t *testing.T, ctx *EvaluationContext) {
	t.Helper()
	child := &ast.Module{Name: "AsNewProcedureChild", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(child); err != nil {
		t.Fatalf("register child class: %v", err)
	}
}

func TestProcedureLocalAsNewIsReleasedWhenActivationEnds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerAsNewProcedureFixture(t, ctx)
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("CreateLocalChild", ast.SubProcedure, nil, nil,
			"Dim child As New AsNewProcedureChild\nSet child = child"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedure module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("CreateLocalChild()")); err != nil {
		t.Fatalf("invoke procedure: %v", err)
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("class instances after local activation: %d, want 0", len(ctx.classInstances))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func TestStaticLocalAsNewIsReleasedWhenContextCloses(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerAsNewProcedureFixture(t, ctx)
	module := &ast.Module{Declarations: []ast.Declaration{
		procedure("CreateStaticChild", ast.SubProcedure, nil, nil,
			"Static child As New AsNewProcedureChild\nSet child = child"),
	}}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register procedure module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("CreateStaticChild()")); err != nil {
		t.Fatalf("invoke procedure: %v", err)
	}
	if len(ctx.classInstances) != 1 {
		t.Fatalf("class instances after Static activation: %d, want 1", len(ctx.classInstances))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("class instances after context close: %d, want 0", len(ctx.classInstances))
	}
}

func TestFailedClassInitializationReleasesAsNewChild(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerAsNewProcedureFixture(t, ctx)
	parent := &ast.Module{
		Name: "AsNewFailureParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "Child", Type: &ast.TypeReference{Name: "AsNewProcedureChild", IsObject: true}, IsAsNew: true},
			}},
			&ast.ProcedureDeclaration{
				Name: "Class_Initialize",
				Kind: ast.SubProcedure,
				Body: parseStatementsForContext("Set Child = Child\nmissingVariable = 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(parent); err != nil {
		t.Fatalf("register parent class: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New AsNewFailureParent")); err == nil {
		t.Fatal("expected Class_Initialize failure")
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("class instances after failed construction: %d, want 0", len(ctx.classInstances))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
