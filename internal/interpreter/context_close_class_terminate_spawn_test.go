package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseRetainsInstanceSpawnedByClassTerminate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var spawned runtime.Variant
	spawnCalls, spawnedTerminateCalls := 0, 0

	if err := ctx.RegisterBuiltinFunction("SpawnClassDuringTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		spawnCalls++
		value, err := ctx.Evaluate(parseExpressionForContext("New LateCloseInstance"))
		if err != nil {
			return runtime.Empty(), err
		}
		spawned = value
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register spawn callback: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("RecordLateTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		spawnedTerminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register late terminator: %v", err)
	}

	for _, item := range []struct {
		name string
		body string
	}{
		{name: "SpawnerClass", body: "SpawnClassDuringTerminate()"},
		{name: "LateCloseInstance", body: "RecordLateTerminate()"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{
					Kind: ast.SubProcedure,
					Name: "Class_Terminate",
					Body: parseStatementsForContext(item.body),
				},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}
	spawner, err := ctx.Evaluate(parseExpressionForContext("New SpawnerClass"))
	if err != nil {
		t.Fatalf("construct spawner: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("first Close error = %v, want ErrClassInstanceCleanupPending", firstErr)
	}
	if spawnCalls != 1 {
		t.Fatalf("spawn callback calls = %d, want 1", spawnCalls)
	}
	if spawned.Kind() == runtime.EmptyKind {
		t.Fatal("Class_Terminate did not publish the spawned instance")
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after first Close = %d, want newly spawned instance only", got)
	}
	if ctx.closed {
		t.Fatal("context closed while Class_Terminate-spawned instance remained registered")
	}
	spawnedObject, err := spawned.Object()
	if err != nil {
		t.Fatalf("read spawned instance: %v", err)
	}
	if spawnedObject.(*classInstance).isDisposed() {
		t.Fatal("new instance was unexpectedly disposed during the original snapshot pass")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close did not dispose spawned instance: %v", err)
	}
	if !spawnedObject.(*classInstance).isDisposed() {
		t.Fatal("spawned instance was not disposed by the fresh Close snapshot")
	}
	if spawnedTerminateCalls != 1 {
		t.Fatalf("spawned Class_Terminate calls = %d, want exactly one", spawnedTerminateCalls)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after retry = %d, want 0", got)
	}
	if !ctx.closed {
		t.Fatal("context did not close after spawned instance cleanup")
	}
	if err := ctx.ReleaseObject(spawner); err != nil {
		t.Fatalf("release disposed spawner: %v", err)
	}
}
