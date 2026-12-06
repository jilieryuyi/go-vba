package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestHostMemberCallClosesArgumentsAndTransfersIndependentResult(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	argument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: state}))
	if err != nil {
		t.Fatalf("clone argument: %v", err)
	}

	result, err := ctx.invokeHostMemberCall([]runtime.Variant{argument}, func() (runtime.Variant, error) {
		// Simulate a Host method returning the same COM object passed as input.
		return argument, nil
	})
	if err != nil {
		t.Fatalf("invoke Host member: %v", err)
	}
	if state.clones != 2 {
		t.Fatalf("independent reference count = %d, want 2 (argument + returned result)", state.clones)
	}
	if state.releases != 1 {
		t.Fatalf("argument/result alias releases before caller consumes result = %d, want 1", state.releases)
	}
	if _, err := result.Object(); err != nil {
		t.Fatalf("returned object invalidated by argument cleanup: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(result); err != nil {
		t.Fatalf("close returned result: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("final Release count = %d, want 2", state.releases)
	}
}

func TestHostMemberCallClosesArgumentsWhenAdapterReturnsError(t *testing.T) {
	state := &environmentOwnedObjectState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	argument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: state}))
	if err != nil {
		t.Fatal(err)
	}

	_, err = ctx.invokeHostMemberCall([]runtime.Variant{argument}, func() (runtime.Variant, error) {
		return runtime.Variant{}, ErrUnsupportedMember
	})
	if err != ErrUnsupportedMember {
		t.Fatalf("invocation error = %v, want ErrUnsupportedMember", err)
	}
	if state.releases != 1 {
		t.Fatalf("argument Release count = %d, want 1", state.releases)
	}
}

func TestHostMemberCallRetainsFailedArgumentCleanupAcrossPanic(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	argument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: state}))
	if err != nil {
		t.Fatal(err)
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = ctx.invokeHostMemberCall([]runtime.Variant{argument}, func() (runtime.Variant, error) {
			panic("host invocation panic")
		})
	}()
	if recovered != "host invocation panic" {
		t.Fatalf("panic value = %#v, want original Host panic", recovered)
	}
	if len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("pending temporary cleanup entries = %d, want 1", len(ctx.pendingVariantCleanup))
	}
	if state.releases != 0 {
		t.Fatalf("successful Releases before retry = %d, want 0", state.releases)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close retry: %v", err)
	}
	if len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("pending temporary cleanup entries after Close = %d, want 0", len(ctx.pendingVariantCleanup))
	}
	if state.releases != 1 {
		t.Fatalf("final Release count = %d, want 1", state.releases)
	}
}

func TestHostMemberCallReportsReleaseFailureAndContextCloseRetries(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	argument, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&environmentOwnedObject{state: state}))
	if err != nil {
		t.Fatal(err)
	}

	_, err = ctx.invokeHostMemberCall([]runtime.Variant{argument}, func() (runtime.Variant, error) {
		return runtime.Long(42), nil
	})
	if err == nil {
		t.Fatal("expected temporary argument Release failure")
	}
	if len(ctx.pendingVariantCleanup) == 0 {
		t.Fatal("failed temporary argument cleanup was not retained")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close retry: %v", err)
	}
	if len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("pending temporary cleanup entries after Close = %d, want 0", len(ctx.pendingVariantCleanup))
	}
	if state.releases != 1 {
		t.Fatalf("final Release count = %d, want 1", state.releases)
	}
}
