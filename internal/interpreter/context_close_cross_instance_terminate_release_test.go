package interpreter

import (
	"errors"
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


func TestEvaluationContextCloseContainsCircularClassTerminateRelease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var instanceA, instanceB runtime.Variant
	releaseACalls, releaseBCalls := 0, 0

	if err := ctx.RegisterBuiltinFunction("ReleaseAFromB", func([]runtime.Variant) (runtime.Variant, error) {
		releaseACalls++
		return runtime.Empty(), ctx.ReleaseObject(instanceA)
	}); err != nil {
		t.Fatalf("register A release: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("ReleaseBFromA", func([]runtime.Variant) (runtime.Variant, error) {
		releaseBCalls++
		return runtime.Empty(), ctx.ReleaseObject(instanceB)
	}); err != nil {
		t.Fatalf("register B release: %v", err)
	}

	for _, item := range []struct {
		name string
		body string
	}{
		{name: "CycleA", body: "ReleaseBFromA()"},
		{name: "CycleB", body: "ReleaseAFromB()"},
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

	var err error
	instanceA, err = ctx.Evaluate(parseExpressionForContext("New CycleA"))
	if err != nil {
		t.Fatalf("construct A: %v", err)
	}
	instanceB, err = ctx.Evaluate(parseExpressionForContext("New CycleB"))
	if err != nil {
		t.Fatalf("construct B: %v", err)
	}

	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("Close error = %v, want circular disposal sentinel", closeErr)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after circular release = %d, want 0", got)
	}
	if ctx.closed {
		t.Fatal("context closed despite circular Class_Terminate diagnostic; expected retry boundary")
	}
	if releaseACalls != 1 || releaseBCalls != 1 {
		t.Fatalf("cross-release calls = A:%d B:%d, want 1/1", releaseACalls, releaseBCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after circular disposal diagnostic: %v", err)
	}
	if !ctx.closed {
		t.Fatal("context did not close after retry")
	}
	if releaseACalls != 1 || releaseBCalls != 1 {
		t.Fatalf("Class_Terminate callbacks replayed on retry: A:%d B:%d", releaseACalls, releaseBCalls)
	}
}
