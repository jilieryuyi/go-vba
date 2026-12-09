package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassInitializeFailureHasTypedErrorAndDoesNotRunTerminate(t *testing.T) {
	tests := []struct {
		name       string
		panicValue any
		returnErr  error
	}{
		{name: "returned error", returnErr: errors.New("initializer returned failure")},
		{name: "panic", panicValue: "initializer panic"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			terminateCalls := 0
			if err := ctx.RegisterBuiltinFunction("FailInitialization", func([]runtime.Variant) (runtime.Variant, error) {
				if test.panicValue != nil {
					panic(test.panicValue)
				}
				return runtime.Empty(), test.returnErr
			}); err != nil {
				t.Fatal(err)
			}
			if err := ctx.RegisterBuiltinFunction("MarkUnexpectedTerminate", func([]runtime.Variant) (runtime.Variant, error) {
				terminateCalls++
				return runtime.Empty(), nil
			}); err != nil {
				t.Fatal(err)
			}
			if err := ctx.RegisterClassModule(&ast.Module{
				Name: "InitializationFailureContract",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
						Body: parseStatementsForContext("FailInitialization()")},
					&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
						Body: parseStatementsForContext("MarkUnexpectedTerminate()")},
				},
			}); err != nil {
				t.Fatal(err)
			}

			_, err := ctx.Evaluate(parseExpressionForContext("New InitializationFailureContract"))
			if !errors.Is(err, ErrClassInitializeFailed) {
				t.Fatalf("construction error = %v, want ErrClassInitializeFailed", err)
			}
			if test.returnErr != nil && !errors.Is(err, test.returnErr) {
				t.Fatalf("construction error = %v, want original initializer error in chain", err)
			}
			if test.panicValue != nil && !strings.Contains(err.Error(), "Class_Initialize panicked") {
				t.Fatalf("construction error = %v, want contained panic detail", err)
			}
			if terminateCalls != 0 {
				t.Fatalf("Class_Terminate calls after failed initialization = %d, want 0", terminateCalls)
			}
			if got := len(ctx.snapshotClassInstances()); got != 0 {
				t.Fatalf("fully rolled-back failed construction left %d registered instances", got)
			}
			if closeErr := ctx.Close(); closeErr != nil {
				t.Fatalf("close context after failed construction: %v", closeErr)
			}
		})
	}
}
