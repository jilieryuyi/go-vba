package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestResetModuleStaticLocalsKeepsContextAliasesUntilSharedCleanupSucceeds(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	shared := newCleanupTestEnvironment(t, state)
	module := &moduleRuntime{
		module: &ast.Module{Name: "ModuleStaticAliasProbe"},
		staticLocals: map[string]*Environment{"worker": shared},
	}
	procedure := &ast.ProcedureDeclaration{Name: "StandaloneStatic"}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.modules["modulestaticaliasprobe"] = module
	ctx.staticLocals[procedure] = shared
	ctx.staticLocalSequence[procedure] = 41

	if err := ctx.ResetModuleStaticLocals("ModuleStaticAliasProbe"); err == nil {
		t.Fatal("first reset should report the shared Environment cleanup failure")
	}
	if module.staticLocals["worker"] != shared {
		t.Fatal("failed module Static alias was removed")
	}
	if ctx.staticLocals[procedure] != shared {
		t.Fatal("failed context-level Static alias was removed")
	}
	if sequence := ctx.staticLocalSequence[procedure]; sequence != 41 {
		t.Fatalf("failed context-level Static alias sequence = %d, want original 41", sequence)
	}
	if state.releases != 0 {
		t.Fatalf("successful releases before retry = %d, want 0", state.releases)
	}

	if err := ctx.ResetModuleStaticLocals("ModuleStaticAliasProbe"); err != nil {
		t.Fatalf("retry module Static reset: %v", err)
	}
	if len(module.staticLocals) != 0 {
		t.Fatalf("module Static aliases after retry = %d, want 0", len(module.staticLocals))
	}
	if _, exists := ctx.staticLocals[procedure]; exists {
		t.Fatal("context-level Static alias remained after shared Environment cleanup succeeded")
	}
	if _, exists := ctx.staticLocalSequence[procedure]; exists {
		t.Fatal("context-level Static registration sequence remained after shared Environment cleanup succeeded")
	}
	if state.releases != 1 {
		t.Fatalf("shared Environment successful releases = %d, want exactly 1", state.releases)
	}
}

func TestResetModuleStaticLocalsRemovesContextStaticAliasOnImmediateSuccess(t *testing.T) {
	state := &environmentOwnedObjectState{}
	shared := newCleanupTestEnvironment(t, state)
	module := &moduleRuntime{
		module: &ast.Module{Name: "ImmediateAliasProbe"},
		staticLocals: map[string]*Environment{"worker": shared},
	}
	procedure := &ast.ProcedureDeclaration{Name: "StandaloneStatic"}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.modules["immediatealiasprobe"] = module
	ctx.staticLocals[procedure] = shared
	ctx.staticLocalSequence[procedure] = 9

	if err := ctx.ResetModuleStaticLocals("ImmediateAliasProbe"); err != nil {
		t.Fatalf("reset shared Static Environment: %v", err)
	}
	if len(module.staticLocals) != 0 {
		t.Fatalf("module Static aliases after reset = %d, want 0", len(module.staticLocals))
	}
	if _, exists := ctx.staticLocals[procedure]; exists {
		t.Fatal("context-level Static alias remained after successful reset")
	}
	if _, exists := ctx.staticLocalSequence[procedure]; exists {
		t.Fatal("context-level Static registration sequence remained after successful reset")
	}
	if state.releases != 1 {
		t.Fatalf("shared Environment successful releases = %d, want exactly 1", state.releases)
	}
}
