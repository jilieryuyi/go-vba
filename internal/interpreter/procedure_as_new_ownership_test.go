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
