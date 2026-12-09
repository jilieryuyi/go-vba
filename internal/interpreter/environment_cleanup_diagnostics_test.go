package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestCleanupDiagnosticsInventoriesEnvironmentScopeAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sharedStatic := NewEnvironment()
	moduleVariables := NewEnvironment()
	rootVariables := NewEnvironment()

	token, err := ctx.ensureEnvironmentCleanupToken(sharedStatic, cleanupOwnerEnvironment)
	if err != nil {
		t.Fatalf("register shared Static Environment: %v", err)
	}
	ctx.Variables = rootVariables
	ctx.modules["alpha"] = &moduleRuntime{
		variables: moduleVariables,
		staticLocals: map[string]*Environment{"procedure": sharedStatic},
	}
	ctx.staticLocals[nil] = sharedStatic

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.Environments) != 4 {
		t.Fatalf("Environment diagnostics count = %d, want root + module variables + two Static aliases: %+v",
			len(diagnostics.Environments), diagnostics.Environments)
	}
	byScope := make(map[string]CleanupEnvironmentDiagnostic)
	for _, item := range diagnostics.Environments {
		key := item.Scope
		if item.Scope == "module-static" || item.Scope == "context-static" {
			key += ":" + item.Name
		}
		byScope[key] = item
	}
	root, ok := byScope["root-variables:root"]
	if !ok || root.HasToken {
		t.Fatalf("root Environment diagnostic = %+v, want visible untracked scope", root)
	}
	module, ok := byScope["module-variables:alpha"]
	if !ok || module.HasToken {
		t.Fatalf("module Variables diagnostic = %+v, want visible untracked scope", module)
	}
	static, ok := byScope["module-static:alpha.procedure"]
	if !ok || !static.HasToken || !static.RegistryMatch || !static.TokenPending ||
		static.TokenID != token.ID() || static.TokenOwner != cleanupOwnerEnvironment || static.AliasCount != 2 {
		t.Fatalf("module Static diagnostic = %+v, want shared pending token and two aliases", static)
	}
	contextStatic, ok := byScope["context-static:<procedure>"]
	if !ok || contextStatic.TokenID != token.ID() || contextStatic.AliasCount != 2 {
		t.Fatalf("context Static alias diagnostic = %+v, want same Environment identity", contextStatic)
	}
	diagnostics.Environments[2].TokenOwner = "corrupted"
	next := ctx.CleanupDiagnostics()
	for _, item := range next.Environments {
		if item.TokenID == token.ID() && item.TokenOwner != cleanupOwnerEnvironment {
			t.Fatalf("mutating detached diagnostics changed live token owner: %+v", item)
		}
	}
}
