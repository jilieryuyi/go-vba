package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestSharedStaticCleanupFailureIsReportedOnceAcrossAliases(t *testing.T) {
	tests := []struct {
		name  string
		reset func(*EvaluationContext) error
	}{
		{
			name: "single module reset",
			reset: func(ctx *EvaluationContext) error {
				return ctx.ResetModuleStaticLocals("A")
			},
		},
		{
			name: "all modules reset",
			reset: func(ctx *EvaluationContext) error {
				return ctx.ResetAllModuleStaticLocals()
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			state := &failOnceStaticCloseState{}
			shared := NewEnvironment()
			if err := shared.Declare("resource", runtime.ObjectValue(&failOnceStaticCloseObject{state: state}), false); err != nil {
				t.Fatal(err)
			}

			first := &moduleRuntime{
				module: &ast.Module{Name: "A"},
				staticLocals: map[string]*Environment{
					"first": shared,
					"second": shared,
				},
			}
			second := &moduleRuntime{
				module: &ast.Module{Name: "B"},
				staticLocals: map[string]*Environment{"cross-module-alias": shared},
			}
			ctx.modules["a"] = first
			ctx.modules["b"] = second
			procedure := &ast.ProcedureDeclaration{Name: "SharedStatic"}
			ctx.staticLocals[procedure] = shared

			err := test.reset(ctx)
			if err == nil {
				t.Fatal("first reset should report the injected shared Environment failure")
			}
			const failure = "injected one-time Static close failure"
			if got := strings.Count(err.Error(), failure); got != 1 {
				t.Fatalf("shared cleanup failure appears %d times in diagnostics, want exactly once: %v", got, err)
			}
			if state.closeCalls != 1 {
				t.Fatalf("shared Environment close calls = %d, want 1", state.closeCalls)
			}
			if first.staticLocals["first"] != shared ||
				first.staticLocals["second"] != shared ||
				second.staticLocals["cross-module-alias"] != shared ||
				ctx.staticLocals[procedure] != shared {
				t.Fatal("failed shared Environment lost one or more aliases")
			}

			if err := test.reset(ctx); err != nil {
				t.Fatalf("retry shared Static cleanup: %v", err)
			}
			if state.closeCalls != 2 {
				t.Fatalf("shared Environment close calls after retry = %d, want 2", state.closeCalls)
			}
			if len(first.staticLocals) != 0 || len(second.staticLocals) != 0 {
				t.Fatalf("module aliases remain after retry: first=%d second=%d", len(first.staticLocals), len(second.staticLocals))
			}
			if _, exists := ctx.staticLocals[procedure]; exists {
				t.Fatal("context-level Static alias remains after retry")
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
		})
	}
}
