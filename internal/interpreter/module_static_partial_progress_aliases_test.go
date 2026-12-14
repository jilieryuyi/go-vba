package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A successful Environment may be registered under several module and
// context aliases while a later Environment fails to close. ResetAll must
// remove every alias of the successful Environment, retain every alias of
// the failed Environment, and remove the latter globally on retry.
func TestResetAllModuleStaticLocalsRemovesAllAliasesAfterPartialProgress(t *testing.T) {
	successState := &environmentOwnedObjectState{}
	failedState := &environmentOwnedObjectState{failNext: 1}
	successful := newCleanupTestEnvironment(t, successState)
	failed := newCleanupTestEnvironment(t, failedState)

	moduleA := &moduleRuntime{
		module: &ast.Module{Name: "A"},
		staticLocals: map[string]*Environment{
			"first": successful,
			"second": successful,
		},
	}
	moduleB := &moduleRuntime{
		module: &ast.Module{Name: "B"},
		staticLocals: map[string]*Environment{
			"first": failed,
			"second": failed,
		},
	}
	moduleC := &moduleRuntime{
		module: &ast.Module{Name: "C"},
		staticLocals: map[string]*Environment{
			"success-alias": successful,
			"failed-alias":  failed,
		},
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.modules["a"] = moduleA
	ctx.modules["b"] = moduleB
	ctx.modules["c"] = moduleC
	successProcedure := &ast.ProcedureDeclaration{Name: "SuccessfulContextStatic"}
	failedProcedure := &ast.ProcedureDeclaration{Name: "FailedContextStatic"}
	ctx.staticLocals[successProcedure] = successful
	ctx.staticLocals[failedProcedure] = failed
	ctx.staticLocalSequence[successProcedure] = 11
	ctx.staticLocalSequence[failedProcedure] = 19

	if err := ctx.ResetAllModuleStaticLocals(); err == nil {
		t.Fatal("first reset should report the injected later Environment failure")
	}

	if successState.releases != 1 {
		t.Fatalf("successful Environment releases after partial progress = %d, want 1", successState.releases)
	}
	if len(moduleA.staticLocals) != 0 {
		t.Fatalf("successful Environment aliases survived partial progress: A=%v", moduleA.staticLocals)
	}
	if _, exists := moduleC.staticLocals["success-alias"]; exists {
		t.Fatalf("successful Environment alias survived partial progress: C=%v", moduleC.staticLocals)
	}
	if _, exists := ctx.staticLocals[successProcedure]; exists {
		t.Fatal("successful context-level Static alias survived partial progress")
	}
	if _, exists := ctx.staticLocalSequence[successProcedure]; exists {
		t.Fatal("successful context-level Static registration sequence survived partial progress")
	}
	if sequence, exists := ctx.staticLocalSequence[failedProcedure]; !exists || sequence != 19 {
		t.Fatalf("failed context-level Static registration sequence = %d, %v; want retained sequence 19", sequence, exists)
	}
	if moduleB.staticLocals["first"] != failed || moduleB.staticLocals["second"] != failed ||
		moduleC.staticLocals["failed-alias"] != failed {
		t.Fatal("failed Environment lost one or more module aliases")
	}
	if ctx.staticLocals[failedProcedure] != failed {
		t.Fatal("failed Environment lost its context-level Static alias")
	}
	if failedState.releases != 0 {
		t.Fatalf("failed Environment successful releases before retry = %d, want 0", failedState.releases)
	}

	if err := ctx.ResetAllModuleStaticLocals(); err != nil {
		t.Fatalf("retry all Static resets: %v", err)
	}
	if len(moduleA.staticLocals) != 0 || len(moduleB.staticLocals) != 0 || len(moduleC.staticLocals) != 0 {
		t.Fatalf("module Static aliases remain after retry: A=%d B=%d C=%d",
			len(moduleA.staticLocals), len(moduleB.staticLocals), len(moduleC.staticLocals))
	}
	if len(ctx.staticLocals) != 0 {
		t.Fatalf("context-level Static aliases after retry = %d, want 0", len(ctx.staticLocals))
	}
	if len(ctx.staticLocalSequence) != 0 {
		t.Fatalf("context-level Static registration sequences after retry = %d, want 0", len(ctx.staticLocalSequence))
	}
	if failedState.releases != 1 || successState.releases != 1 {
		t.Fatalf("successful release counts after retry: successful=%d failed=%d, want 1/1",
			successState.releases, failedState.releases)
	}
}
