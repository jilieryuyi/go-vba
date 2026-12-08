package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A lifecycle callback runs with teardownDepth > 0 so it can finish its
// existing VBA work. If that work constructs another instance, the original
// Close snapshot cannot include it; Close must retain the context for retry.
func TestEvaluationContextCloseRetainsInstanceCreatedByClassTerminate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var spawned runtime.Variant
	var spawnedTerminationCalls int
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "SpawnedDuringTeardown",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkSpawnedTermination()")},
		},
	}); err != nil {
		t.Fatalf("register spawned class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkSpawnedTermination", func([]runtime.Variant) (runtime.Variant, error) {
		spawnedTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("SpawnDuringTermination", func([]runtime.Variant) (runtime.Variant, error) {
		value, err := ctx.Evaluate(parseExpressionForContext("New SpawnedDuringTeardown"))
		if err != nil {
			return runtime.Empty(), err
		}
		spawned = value
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register spawn callback: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "SpawnerDuringTeardown",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("SpawnDuringTermination()")},
		},
	}); err != nil {
		t.Fatalf("register spawner class: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New SpawnerDuringTeardown")); err != nil {
		t.Fatalf("construct spawner: %v", err)
	}

	firstErr := ctx.Close()
	if firstErr == nil {
		t.Fatal("first Close succeeded despite a class instance created after teardown snapshot")
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context state after first Close: closed=%v closing=%v, want retryable", ctx.closed, ctx.closing)
	}
	if _, err := spawned.Object(); err != nil {
		t.Fatalf("spawned object was not captured: %v", err)
	}
	if spawnedTerminationCalls != 0 {
		t.Fatalf("spawned Class_Terminate ran during first Close = %d, want 0", spawnedTerminationCalls)
	}
	if len(ctx.classInstances) != 1 {
		t.Fatalf("retained instance registry size = %d, want 1", len(ctx.classInstances))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context state after retry: closed=%v closing=%v", ctx.closed, ctx.closing)
	}
	if spawnedTerminationCalls != 1 {
		t.Fatalf("spawned Class_Terminate calls = %d, want 1", spawnedTerminationCalls)
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("class instance registry after retry = %d, want 0", len(ctx.classInstances))
	}
}
