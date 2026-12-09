package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestPanickingClassInitializeRetainsNestedInstanceForContextTeardown(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var childTerminationCalls int
	if err := ctx.RegisterBuiltinFunction("MarkPanicNestedChildTermination", func([]runtime.Variant) (runtime.Variant, error) {
		childTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register child terminator marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "NestedChildFromPanickingInitialize",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkPanicNestedChildTermination()")},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("CreateNestedChildThenPanic", func([]runtime.Variant) (runtime.Variant, error) {
		if _, err := ctx.Evaluate(parseExpressionForContext("New NestedChildFromPanickingInitialize")); err != nil {
			return runtime.Empty(), err
		}
		panic("outer initializer panic")
	}); err != nil {
		t.Fatalf("register panicking initializer callback: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "OuterPanickingInitialization",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("CreateNestedChildThenPanic()")},
		},
	}); err != nil {
		t.Fatalf("register outer class: %v", err)
	}

	_, constructionErr := ctx.Evaluate(parseExpressionForContext("New OuterPanickingInitialization"))
	if !errors.Is(constructionErr, ErrClassInitializeFailed) {
		t.Fatalf("construction error = %v, want ErrClassInitializeFailed", constructionErr)
	}
	if constructionErr == nil || !strings.Contains(constructionErr.Error(), "outer initializer panic") {
		t.Fatalf("construction error = %v, want panic detail", constructionErr)
	}
	instances := ctx.snapshotClassInstances()
	if len(instances) != 1 {
		t.Fatalf("registered instances after failed outer construction = %d, want only nested child", len(instances))
	}
	if instances[0].className() != "NestedChildFromPanickingInitialize" {
		t.Fatalf("retained instance = %s, want NestedChildFromPanickingInitialize", instances[0].className())
	}
	if instances[0].isDisposed() {
		t.Fatal("nested child was disposed by failed parent's rollback")
	}
	if childTerminationCalls != 0 {
		t.Fatalf("nested child terminator ran before context teardown = %d, want 0", childTerminationCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after panicking nested construction: %v", err)
	}
	if childTerminationCalls != 1 {
		t.Fatalf("nested child Class_Terminate calls = %d, want exactly 1", childTerminationCalls)
	}
	if got := len(ctx.snapshotClassInstances()); got != 0 {
		t.Fatalf("registered class instances after context teardown = %d, want 0", got)
	}
}
