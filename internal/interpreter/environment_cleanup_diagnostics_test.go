package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func findEnvironmentDiagnostic(diagnostics CleanupDiagnostics, scope, name string) (CleanupEnvironmentDiagnostic, bool) {
	for _, item := range diagnostics.Environments {
		if item.Scope == scope && item.Name == name {
			return item, true
		}
	}
	return CleanupEnvironmentDiagnostic{}, false
}
func TestCleanupDiagnosticsInventoriesEnvironmentScopeAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sharedStatic := NewEnvironment()
	moduleVariables := NewEnvironment()
	rootVariables := NewEnvironment()

	token, err := ctx.ensureEnvironmentCleanupToken(sharedStatic, cleanupOwnerEnvironment)
	if err != nil {
		t.Fatalf("register shared Static Environment: %v", err)
	}
	ctx.Variables = NewEnvironment()
	ctx.rootVariables = rootVariables
	ctx.modules["alpha"] = &moduleRuntime{
		variables: moduleVariables,
		staticLocals: map[string]*Environment{"procedure": sharedStatic},
	}
	ctx.staticLocals[nil] = sharedStatic

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.Environments) != 5 {
		t.Fatalf("Environment diagnostics count = %d, want context + root + module variables + two Static aliases: %+v",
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
	root, ok := byScope["root-variables"]
	if !ok || root.HasToken {
		t.Fatalf("root Environment diagnostic = %+v, want visible untracked scope", root)
	}
	current, ok := byScope["context-variables"]
	if !ok || current.HasToken {
		t.Fatalf("current Variables diagnostic = %+v, want visible untracked scope", current)
	}
	module, ok := byScope["module-variables"]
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
	for i := range diagnostics.Environments {
		if diagnostics.Environments[i].TokenID == token.ID() {
			diagnostics.Environments[i].TokenOwner = "corrupted"
		}
	}
	next := ctx.CleanupDiagnostics()
	for _, item := range next.Environments {
		if item.TokenID == token.ID() && item.TokenOwner != cleanupOwnerEnvironment {
			t.Fatalf("mutating detached diagnostics changed live token owner: %+v", item)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestCleanupDiagnosticsMarksForeignRegistryEnvironmentToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	foreignContext := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	environment := NewEnvironment()
	localEnvironment := NewEnvironment()

	localToken, err := ctx.ensureEnvironmentCleanupToken(localEnvironment, cleanupOwnerEnvironment)
	if err != nil {
		t.Fatalf("register local Environment token: %v", err)
	}
	token, err := foreignContext.ensureEnvironmentCleanupToken(environment, cleanupOwnerEnvironment)
	if err != nil {
		t.Fatalf("register foreign Environment token: %v", err)
	}
	if token.ID() != localToken.ID() {
		t.Fatalf("test requires colliding Registry-local IDs: local=%d foreign=%d", localToken.ID(), token.ID())
	}
	ctx.staticLocals[nil] = environment

	diagnostics := ctx.CleanupDiagnostics()
	item, ok := findEnvironmentDiagnostic(diagnostics, "context-static", "<procedure>")
	if !ok {
		t.Fatalf("registered Environment is missing from the inventory: %+v", diagnostics.Environments)
	}
	if !item.HasToken || item.TokenID != token.ID() {
		t.Fatalf("foreign token identity not reported: %+v", item)
	}
	if item.RegistryMatch || item.TokenPending {
		t.Fatalf("foreign Registry token was accepted as local pending dependency: %+v", item)
	}
	if err := foreignContext.closeTrackedEnvironment(environment); err != nil {
		t.Fatalf("release foreign Environment token: %v", err)
	}
	if err := ctx.closeTrackedEnvironment(localEnvironment); err != nil {
		t.Fatalf("release local Environment token: %v", err)
	}
	delete(ctx.staticLocals, nil)
	if err := foreignContext.Close(); err != nil {
		t.Fatalf("close foreign token owner: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close local context: %v", err)
	}
}

func TestCleanupDiagnosticsMarksAttachedCompletedEnvironmentToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	environment := NewEnvironment()
	token, err := ctx.ensureEnvironmentCleanupToken(environment, cleanupOwnerEnvironment)
	if err != nil {
		t.Fatalf("register Environment token: %v", err)
	}
	if !token.Complete() {
		t.Fatal("complete Environment token")
	}
	ctx.staticLocals[nil] = environment

	diagnostics := ctx.CleanupDiagnostics()
	item, ok := findEnvironmentDiagnostic(diagnostics, "context-static", "<procedure>")
	if !ok {
		t.Fatalf("registered Environment is missing from the inventory: %+v", diagnostics.Environments)
	}
	if !item.HasToken || !item.RegistryMatch {
		t.Fatalf("completed but still attached token identity = %+v", item)
	}
	if item.TokenPending {
		t.Fatalf("completed token reported pending: %+v", item)
	}
	if item.TokenOwner != "" {
		t.Fatalf("completed token retained owner %q: %+v", item.TokenOwner, item)
	}
	if len(diagnostics.PendingDependencies) != 0 {
		t.Fatalf("pending dependencies = %d, want 0", len(diagnostics.PendingDependencies))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestCleanupDiagnosticsInventoriesLexicalParentChain(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	root := NewEnvironment()
	middle := NewChildEnvironment(root)
	leaf := NewChildEnvironment(middle)
	ctx.Variables = leaf
	ctx.rootVariables = root

	diagnostics := ctx.CleanupDiagnostics()
	parents := make(map[string]CleanupEnvironmentDiagnostic)
	for _, item := range diagnostics.Environments {
		if item.Scope == "environment-parent" {
			parents[item.Name] = item
		}
	}
	if len(parents) != 2 {
		t.Fatalf("parent Environment diagnostics = %d, want 2: %+v", len(parents), diagnostics.Environments)
	}
	first, ok := parents["context-variables:current/parent[1]"]
	if !ok || first.AliasCount != 1 {
		t.Fatalf("middle parent diagnostic = %+v, want one discovered reference", first)
	}
	second, ok := parents["context-variables:current/parent[2]"]
	if !ok || second.AliasCount != 2 {
		t.Fatalf("root parent diagnostic = %+v, want parent-chain and root-slot aliases", second)
	}
	var rootSlot CleanupEnvironmentDiagnostic
	for _, item := range diagnostics.Environments {
		if item.Scope == "root-variables" {
			rootSlot = item
		}
	}
	if rootSlot.AliasCount != 2 {
		t.Fatalf("project root alias count = %d, want 2: %+v", rootSlot.AliasCount, rootSlot)
	}
	// Teardown requires every lexical scope to be released before its parent.
	// The intermediate scope is only reachable through the parent chain, so the
	// test releases the chain explicitly before closing the context.
	if err := leaf.Close(); err != nil {
		t.Fatalf("close leaf Environment: %v", err)
	}
	if err := middle.Close(); err != nil {
		t.Fatalf("close middle Environment: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestCleanupDiagnosticsOrdersContextStaticSlotsDeterministically(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sub := &ast.ProcedureDeclaration{Name: "Value", Kind: ast.SubProcedure}
	get := &ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyGetProcedure}
	let := &ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyLetProcedure}

	// Register in an order deliberately different from ProcedureKind order.
	letEnvironment := NewEnvironment()
	nilEnvironment := NewEnvironment()
	subEnvironment := NewEnvironment()
	getEnvironment := NewEnvironment()
	letToken, err := ctx.ensureEnvironmentCleanupToken(letEnvironment, cleanupOwnerEnvironment)
	if err != nil {
		t.Fatal(err)
	}
	nilToken, err := ctx.ensureEnvironmentCleanupToken(nilEnvironment, cleanupOwnerEnvironment)
	if err != nil { t.Fatal(err) }
	subToken, err := ctx.ensureEnvironmentCleanupToken(subEnvironment, cleanupOwnerEnvironment)
	if err != nil { t.Fatal(err) }
	getToken, err := ctx.ensureEnvironmentCleanupToken(getEnvironment, cleanupOwnerEnvironment)
	if err != nil { t.Fatal(err) }

	ctx.staticLocals[let] = letEnvironment
	ctx.staticLocals[nil] = nilEnvironment
	ctx.staticLocals[sub] = subEnvironment
	ctx.staticLocals[get] = getEnvironment

	wantIDs := []uint64{subToken.ID(), getToken.ID(), letToken.ID(), nilToken.ID()}
	for attempt := 0; attempt < 20; attempt++ {
		var gotIDs []uint64
		for _, item := range ctx.CleanupDiagnostics().Environments {
			if item.Scope == "context-static" {
				gotIDs = append(gotIDs, item.TokenID)
			}
		}
		if len(gotIDs) != len(wantIDs) {
			t.Fatalf("context Static token order = %v, want %v", gotIDs, wantIDs)
		}
		for i := range wantIDs {
			if gotIDs[i] != wantIDs[i] {
				t.Fatalf("context Static token order = %v, want ProcedureKind order %v", gotIDs, wantIDs)
			}
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestCleanupDiagnosticsOrdersModuleStaticSlotsByModuleAndProcedureName(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	zetaZulu := NewEnvironment()
	zetaAlpha := NewEnvironment()
	alphaOmega := NewEnvironment()
	alphaBeta := NewEnvironment()
	ctx.modules["zeta"] = &moduleRuntime{
		staticLocals: map[string]*Environment{
			"zulu": zetaZulu,
			"alpha": zetaAlpha,
		},
	}
	ctx.modules["alpha"] = &moduleRuntime{
		staticLocals: map[string]*Environment{
			"omega": alphaOmega,
			"beta": alphaBeta,
		},
	}

	want := []string{"alpha.beta", "alpha.omega", "zeta.alpha", "zeta.zulu"}
	for attempt := 0; attempt < 20; attempt++ {
		var got []string
		for _, item := range ctx.CleanupDiagnostics().Environments {
			if item.Scope == "module-static" {
				got = append(got, item.Name)
			}
		}
		if len(got) != len(want) {
			t.Fatalf("module Static diagnostic entries = %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("module Static diagnostic order = %v, want %v", got, want)
			}
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	for name, module := range ctx.modules {
		if module == nil {
			continue
		}
		if len(module.staticLocals) != 0 {
			t.Fatalf("module %s retained Static aliases after Context.Close: %v", name, module.staticLocals)
		}
	}
	for name, environment := range map[string]*Environment{
		"alpha.beta": alphaBeta,
		"alpha.omega": alphaOmega,
		"zeta.alpha": zetaAlpha,
		"zeta.zulu": zetaZulu,
	} {
		if !environment.closeComplete.Load() {
			t.Fatalf("module Static Environment %s was not closed by Context.Close", name)
		}
	}
}

