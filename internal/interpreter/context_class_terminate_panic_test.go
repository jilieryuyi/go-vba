package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseContinuesAfterClassTerminatePanicAndRetriesInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	panicCause := errors.New("Class_Terminate adapter panic")
	goodTerminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("PanicTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		panic(panicCause)
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkGoodTermination", func([]runtime.Variant) (runtime.Variant, error) {
		goodTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "GoodTeardownProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkGoodTermination()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "PanicTeardownProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("PanicTerminate()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	goodValue, err := ctx.Evaluate(parseExpressionForContext("New GoodTeardownProbe"))
	if err != nil {
		t.Fatal(err)
	}
	badValue, err := ctx.Evaluate(parseExpressionForContext("New PanicTeardownProbe"))
	if err != nil {
		t.Fatal(err)
	}
	goodObject, _ := goodValue.Object()
	badObject, _ := badValue.Object()
	good := goodObject.(*classInstance)
	bad := badObject.(*classInstance)

	firstErr := ctx.Close()
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first Close error = %v, want original Class_Terminate panic cause", firstErr)
	}
	if goodTerminationCalls != 1 || !good.disposed {
		t.Fatalf("later instance was not disposed after earlier panic: calls=%d disposed=%v",
			goodTerminationCalls, good.disposed)
	}
	if bad.disposed || bad.terminationDone == false {
		t.Fatalf("panicking instance state: disposed=%v terminationDone=%v, want retained after one-shot termination",
			bad.disposed, bad.terminationDone)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context state after panic: closed=%v closing=%v, want retryable teardown",
			ctx.closed, ctx.closing)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !bad.disposed || !ctx.closed || ctx.closing {
		t.Fatalf("retry did not finish teardown: bad.disposed=%v closed=%v closing=%v",
			bad.disposed, ctx.closed, ctx.closing)
	}
	if goodTerminationCalls != 1 {
		t.Fatalf("successful Class_Terminate was repeated during retry: calls=%d, want 1", goodTerminationCalls)
	}
}
