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

func TestEvaluationContextCloseRetriesCrossInstanceWithEventsCleanupWithoutReplayingTerminate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	targetTerminateCalls := 0
	ownerTerminateCalls := 0
	releaseTargetCalls := 0
	var targetReleaseErr error
	var target runtime.Variant

	if err := ctx.RegisterBuiltinFunction("ReleaseTargetWithPendingEvents", func([]runtime.Variant) (runtime.Variant, error) {
		releaseTargetCalls++
		targetReleaseErr = ctx.ReleaseObject(target)
		// The VBA/Host callback may handle a failed nested release and allow
		// Class_Terminate to finish. Context.Close's immutable snapshot must
		// still revisit the retained target instance and retry its obligation.
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register cross-instance release: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkCrossInstanceTargetTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		targetTerminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register target termination marker: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkCrossInstanceOwnerTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		ownerTerminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register owner termination marker: %v", err)
	}

	for _, item := range []struct {
		name string
		body string
	}{
		{name: "CrossInstanceEventTarget", body: "MarkCrossInstanceTargetTerminate()"},
		{name: "CrossInstanceEventOwner", body: "ReleaseTargetWithPendingEvents()\nMarkCrossInstanceOwnerTerminate()"},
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
	target, err = ctx.Evaluate(parseExpressionForContext("New CrossInstanceEventTarget"))
	if err != nil {
		t.Fatalf("construct target: %v", err)
	}
	owner, err := ctx.Evaluate(parseExpressionForContext("New CrossInstanceEventOwner"))
	if err != nil {
		t.Fatalf("construct owner: %v", err)
	}
	targetObject, err := target.Object()
	if err != nil {
		t.Fatalf("read target object: %v", err)
	}
	targetInstance := targetObject.(*classInstance)

	unsubscribeCause := errors.New("cross-instance target unsubscribe failed once")
	unsubscribeCalls := 0
	targetInstance.withEventsMu.Lock()
	targetInstance.withEventsUnsubs = map[string][]func(){
		"source": {
			func() {
				unsubscribeCalls++
				if unsubscribeCalls == 1 {
					panic(unsubscribeCause)
				}
			},
		},
	}
	targetInstance.withEventsMu.Unlock()
	targetInstance.eventMu.Lock()
	targetInstance.withEventsGeneration = map[string]uint64{"source": 1}
	targetInstance.eventMu.Unlock()

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should recover nested cleanup through its snapshot: %v", err)
	}
	if !errors.Is(targetReleaseErr, unsubscribeCause) {
		t.Fatalf("nested target release error = %v, want original unsubscribe failure", targetReleaseErr)
	}
	if releaseTargetCalls != 1 || targetTerminateCalls != 1 || ownerTerminateCalls != 1 {
		t.Fatalf("termination/release calls: release=%d target=%d owner=%d, want 1/1/1",
			releaseTargetCalls, targetTerminateCalls, ownerTerminateCalls)
	}
	if unsubscribeCalls != 2 {
		t.Fatalf("target unsubscribe attempts = %d, want failed nested attempt plus successful snapshot retry (2)", unsubscribeCalls)
	}
	if !targetInstance.isDisposed() {
		t.Fatal("target instance was not disposed by the later context snapshot entry")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after snapshot retry = %d, want 0", got)
	}
	if !ctx.closed {
		t.Fatal("context did not close after snapshot recovered nested cleanup")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("idempotent Close after successful teardown: %v", err)
	}
	if releaseTargetCalls != 1 || targetTerminateCalls != 1 || ownerTerminateCalls != 1 {
		t.Fatalf("Class_Terminate or nested release replayed on Close retry: release=%d target=%d owner=%d",
			releaseTargetCalls, targetTerminateCalls, ownerTerminateCalls)
	}
	if unsubscribeCalls != 2 {
		t.Fatalf("target unsubscribe replayed after successful snapshot retry: calls=%d, want 2", unsubscribeCalls)
	}
	if err := ctx.ReleaseObject(owner); err != nil {
		t.Fatalf("release already-disposed owner: %v", err)
	}
	if err := ctx.ReleaseObject(target); err != nil {
		t.Fatalf("release already-disposed target: %v", err)
	}
}
