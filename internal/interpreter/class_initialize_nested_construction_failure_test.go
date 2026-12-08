package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestFailedClassInitializeRetainsNestedInstanceForContextTeardown(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	initCause := errors.New("outer initialization failed")
	var childTerminationCalls int
	if err := ctx.RegisterBuiltinFunction("MarkNestedChildTermination", func([]runtime.Variant) (runtime.Variant, error) {
		childTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register child terminator marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "NestedChildFromInitialize",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkNestedChildTermination()")},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("CreateNestedChildThenFail", func([]runtime.Variant) (runtime.Variant, error) {
		if _, err := ctx.Evaluate(parseExpressionForContext("New NestedChildFromInitialize")); err != nil {
			return runtime.Empty(), err
		}
		return runtime.Empty(), initCause
	}); err != nil {
		t.Fatalf("register failing initializer callback: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "OuterInitializationFailure",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("CreateNestedChildThenFail()")},
		},
	}); err != nil {
		t.Fatalf("register outer class: %v", err)
	}

	_, constructionErr := ctx.Evaluate(parseExpressionForContext("New OuterInitializationFailure"))
	if !errors.Is(constructionErr, initCause) {
		t.Fatalf("construction error = %v, want original initializer error", constructionErr)
	}
	if len(ctx.classInstances) != 1 {
		t.Fatalf("registered instances after failed outer construction = %d, want only nested child", len(ctx.classInstances))
	}
	child := ctx.classInstances[0]
	if child.className() != "NestedChildFromInitialize" {
		t.Fatalf("retained instance = %s, want NestedChildFromInitialize", child.className())
	}
	if child.disposed {
		t.Fatal("nested child was disposed as part of the failed parent's rollback")
	}
	if childTerminationCalls != 0 {
		t.Fatalf("child terminator ran before context teardown = %d, want 0", childTerminationCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after failed nested construction: %v", err)
	}
	if !ctx.closed || len(ctx.classInstances) != 0 {
		t.Fatalf("context teardown incomplete: closed=%v registered=%d", ctx.closed, len(ctx.classInstances))
	}
	if childTerminationCalls != 1 {
		t.Fatalf("nested child Class_Terminate calls = %d, want exactly 1", childTerminationCalls)
	}
}
