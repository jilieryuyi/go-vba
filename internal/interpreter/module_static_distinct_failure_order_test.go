package interpreter

import (
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Distinct failed Static environments must each contribute one diagnostic,
// while aliases of each environment must not duplicate that diagnostic. The
// module/key ordering is stable so callers can compare and log failures.
func TestResetAllModuleStaticLocalsAggregatesDistinctFailuresInStableOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	firstState := &failOnceStaticCloseState{}
	secondState := &failOnceStaticCloseState{}

	firstEnvironment := NewEnvironment()
	if err := firstEnvironment.Declare("resource", runtime.ObjectValue(&failOnceStaticCloseObject{state: firstState}), false); err != nil {
		t.Fatal(err)
	}
	secondEnvironment := NewEnvironment()
	if err := secondEnvironment.Declare("resource", runtime.ObjectValue(&failOnceStaticCloseObject{state: secondState}), false); err != nil {
		t.Fatal(err)
	}

	moduleA := &moduleRuntime{
		module: &ast.Module{Name: "A"},
		staticLocals: map[string]*Environment{
			"first": firstEnvironment,
			"alias": firstEnvironment,
		},
	}
	moduleB := &moduleRuntime{
		module: &ast.Module{Name: "B"},
		staticLocals: map[string]*Environment{
			"second": secondEnvironment,
			"alias":  secondEnvironment,
		},
	}
	ctx.modules["b"] = moduleB
	ctx.modules["a"] = moduleA

	err := ctx.ResetAllModuleStaticLocals()
	if err == nil {
		t.Fatal("first reset should report both injected cleanup failures")
	}
	message := err.Error()
	firstDiagnostic := "reset Static locals A.alias"
	secondDiagnostic := "reset Static locals B.alias"
	firstIndex := strings.Index(message, firstDiagnostic)
	secondIndex := strings.Index(message, secondDiagnostic)
	if firstIndex < 0 || secondIndex < 0 || firstIndex >= secondIndex {
		t.Fatalf("diagnostics are missing or not in stable module order: %v", err)
	}
	const failure = "injected one-time Static close failure"
	if got := strings.Count(message, failure); got != 2 {
		t.Fatalf("distinct cleanup failures in diagnostic = %d, want 2: %v", got, err)
	}
	if firstState.closeCalls != 1 || secondState.closeCalls != 1 {
		t.Fatalf("first-pass close calls = %d/%d, want 1/1", firstState.closeCalls, secondState.closeCalls)
	}
	if len(moduleA.staticLocals) != 2 || len(moduleB.staticLocals) != 2 {
		t.Fatalf("failed environments lost aliases: A=%d B=%d", len(moduleA.staticLocals), len(moduleB.staticLocals))
	}

	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("retry all Static cleanup: %v", err)
	}
	if len(moduleA.staticLocals) != 0 || len(moduleB.staticLocals) != 0 {
		t.Fatalf("aliases remain after successful retry: A=%d B=%d", len(moduleA.staticLocals), len(moduleB.staticLocals))
	}
	if firstState.closeCalls != 2 || secondState.closeCalls != 2 {
		t.Fatalf("retry close calls = %d/%d, want 2/2", firstState.closeCalls, secondState.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
