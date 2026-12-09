package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseAllowsClassTerminateToReleaseAnotherSnapshotInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var target runtime.Variant
	targetTerminateCalls := 0
	releaseCalls := 0

	if err := ctx.RegisterBuiltinFunction("RecordTargetTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		targetTerminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register target terminator: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("ReleaseTargetInstance", func([]runtime.Variant) (runtime.Variant, error) {
		releaseCalls++
		return runtime.Empty(), ctx.ReleaseObject(target)
	}); err != nil {
		t.Fatalf("register cross-instance release: %v", err)
	}

	for _, item := range []struct {
		name string
		body string
	}{
		{name: "CloseTarget", body: "RecordTargetTerminate()"},
		{name: "CloseReleaser", body: "ReleaseTargetInstance()"},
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

	target, err := ctx.Evaluate(parseExpressionForContext("New CloseTarget"))
	if err != nil {
		t.Fatalf("construct target instance: %v", err)
	}
	releaser, err := ctx.Evaluate(parseExpressionForContext("New CloseReleaser"))
	if err != nil {
		t.Fatalf("construct releaser instance: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close with cross-instance Class_Terminate release: %v", err)
	}
	if targetTerminateCalls != 1 {
		t.Fatalf("target Class_Terminate calls = %d, want exactly one", targetTerminateCalls)
	}
	if releaseCalls != 1 {
		t.Fatalf("cross-instance ReleaseObject calls = %d, want exactly one", releaseCalls)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after Close = %d, want 0", got)
	}
	if !ctx.closed {
		t.Fatal("context did not close after cross-instance release")
	}
	if err := ctx.ReleaseObject(target); err != nil {
		t.Fatalf("releasing already-disposed target should be idempotent: %v", err)
	}
	if err := ctx.ReleaseObject(releaser); err != nil {
		t.Fatalf("releasing already-disposed releaser should be idempotent: %v", err)
	}
	if targetTerminateCalls != 1 || releaseCalls != 1 {
		t.Fatalf("Class_Terminate replayed after Close: target=%d release=%d", targetTerminateCalls, releaseCalls)
	}
}
