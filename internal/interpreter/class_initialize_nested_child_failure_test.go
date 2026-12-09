package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestNestedClassInitializeFailureRollsBackBothConstructors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	childCause := errors.New("nested child initialization failed")
	var childTerminateCalls, outerTerminateCalls int
	if err := ctx.RegisterBuiltinFunction("FailNestedChildInitialize", func([]runtime.Variant) (runtime.Variant, error) {
		return runtime.Empty(), childCause
	}); err != nil {
		t.Fatalf("register child failure callback: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkNestedFailureChildTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		childTerminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register child terminate marker: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkNestedFailureOuterTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		outerTerminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register outer terminate marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ChildWithFailingInitialize",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("FailNestedChildInitialize()")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkNestedFailureChildTerminate()")},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("ConstructFailingNestedChild", func([]runtime.Variant) (runtime.Variant, error) {
		_, err := ctx.Evaluate(parseExpressionForContext("New ChildWithFailingInitialize"))
		return runtime.Empty(), err
	}); err != nil {
		t.Fatalf("register nested constructor callback: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "OuterWithFailingNestedChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("ConstructFailingNestedChild()")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkNestedFailureOuterTerminate()")},
		},
	}); err != nil {
		t.Fatalf("register outer class: %v", err)
	}

	_, err := ctx.Evaluate(parseExpressionForContext("New OuterWithFailingNestedChild"))
	if !errors.Is(err, ErrClassInitializeFailed) {
		t.Fatalf("construction error = %v, want ErrClassInitializeFailed", err)
	}
	if !errors.Is(err, childCause) {
		t.Fatalf("construction error = %v, want nested child cause preserved", err)
	}
	if got := len(ctx.snapshotClassInstances()); got != 0 {
		t.Fatalf("registered instances after nested constructor rollback = %d, want 0", got)
	}
	if childTerminateCalls != 0 {
		t.Fatalf("failed child Class_Terminate calls = %d, want 0", childTerminateCalls)
	}
	if outerTerminateCalls != 0 {
		t.Fatalf("failed outer Class_Terminate calls = %d, want 0", outerTerminateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after nested constructor failure: %v", err)
	}
}
