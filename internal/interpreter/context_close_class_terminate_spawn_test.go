package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseRejectsInstanceCreationDuringClassTerminate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var creationErr error
	spawnCalls := 0

	if err := ctx.RegisterBuiltinFunction("TrySpawnClassDuringTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		spawnCalls++
		_, creationErr = ctx.Evaluate(parseExpressionForContext("New LateCloseInstance"))
		return runtime.Empty(), creationErr
	}); err != nil {
		t.Fatalf("register spawn callback: %v", err)
	}

	for _, item := range []struct {
		name string
		body string
	}{
		{name: "SpawnerClass", body: "TrySpawnClassDuringTerminate()"},
		{name: "LateCloseInstance", body: ""},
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
	if !errors.Is(firstErr, ErrEvaluationContextClosed) {
		t.Fatalf("first Close error = %v, want ErrEvaluationContextClosed from rejected construction", firstErr)
	}
	if !errors.Is(firstErr, ErrClassTerminateFailed) {
		t.Fatalf("first Close error = %v, want ErrClassTerminateFailed", firstErr)
	}
	if spawnCalls != 1 {
		t.Fatalf("spawn callback calls = %d, want 1", spawnCalls)
	}
	if !errors.Is(creationErr, ErrEvaluationContextClosed) {
		t.Fatalf("construction during Close error = %v, want ErrEvaluationContextClosed", creationErr)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after rejected construction = %d, want 0", got)
	}
	if ctx.closed {
		t.Fatal("context closed despite preserving the Class_Terminate diagnostic")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after one-shot Class_Terminate rejection: %v", err)
	}
	if !ctx.closed {
		t.Fatal("context did not close after retry")
	}
	if spawnCalls != 1 {
		t.Fatalf("Class_Terminate replayed on retry: spawn calls=%d", spawnCalls)
	}
	if err := ctx.ReleaseObject(spawner); err != nil {
		t.Fatalf("release disposed spawner: %v", err)
	}
}
