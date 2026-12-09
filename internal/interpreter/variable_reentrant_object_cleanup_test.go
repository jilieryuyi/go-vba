package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type reentrantVariableCleanupLease struct {
	close func() error
}

func (l *reentrantVariableCleanupLease) Close() error {
	if l == nil || l.close == nil {
		return nil
	}
	return l.close()
}

type reentrantVariableCleanupOwner struct {
	lease runtime.ObjectReferenceLease
}

func (o *reentrantVariableCleanupOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return o.lease, nil
}

func ownedCleanupVariant(t *testing.T, lease runtime.ObjectReferenceLease) runtime.Variant {
	t.Helper()
	value, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&reentrantVariableCleanupOwner{lease: lease}))
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferences: %v", err)
	}
	return value
}

func TestVariableRetryObjectCleanupPreservesReentrantRegistration(t *testing.T) {
	v := &variable{name: "reentrant"}
	outerCalls, nestedCalls := 0, 0
	nested := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		nestedCalls++
		return nil
	}})
	outer := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		outerCalls++
		if outerCalls == 1 {
			v.pendingObjectCleanup = append(v.pendingObjectCleanup, nested)
			return errors.New("transient outer release failure")
		}
		return nil
	}})
	v.pendingObjectCleanup = []runtime.Variant{outer}

	if err := v.retryObjectCleanup(); err == nil {
		t.Fatal("first retryObjectCleanup error = nil, want transient failure")
	}
	if got := len(v.pendingObjectCleanup); got != 2 {
		t.Fatalf("pending cleanup count after reentrant registration = %d, want 2", got)
	}
	if outerCalls != 1 || nestedCalls != 0 {
		t.Fatalf("first pass calls: outer=%d nested=%d, want 1 and 0", outerCalls, nestedCalls)
	}

	if err := v.retryObjectCleanup(); err != nil {
		t.Fatalf("second retryObjectCleanup: %v", err)
	}
	if len(v.pendingObjectCleanup) != 0 {
		t.Fatalf("pending cleanup count after retry = %d, want 0", len(v.pendingObjectCleanup))
	}
	if outerCalls != 2 || nestedCalls != 1 {
		t.Fatalf("final calls: outer=%d nested=%d, want 2 and 1", outerCalls, nestedCalls)
	}
}


func TestContextVariantCleanupRetainsDependencyTokenAcrossRetry(t *testing.T) {
	attempts := 0
	value := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		attempts++
		if attempts == 1 {
			return errors.New("transient Variant Release failure")
		}
		return nil
	}})
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.closeTemporaryVariants([]runtime.Variant{value}); err == nil {
		t.Fatal("closeTemporaryVariants error = nil, want transient Release failure")
	}
	if got := len(ctx.pendingVariantCleanup); got != 1 {
		t.Fatalf("pending Variant cleanups=%d, want 1", got)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 1 {
		t.Fatalf("pending Variant dependency tokens=%d, want 1", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retry: %v", err)
	}
	if attempts != 2 || len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("after retry: Release attempts=%d pending=%d, want 2 and 0", attempts, len(ctx.pendingVariantCleanup))
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerVariant); got != 0 {
		t.Fatalf("Variant dependency tokens after retry=%d, want 0", got)
	}
}


func TestContextLValueSnapshotCleanupRetainsDependencyTokenAcrossRetry(t *testing.T) {
	attempts := 0
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.Variables = nil
	value := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		attempts++
		if attempts == 1 {
			return errors.New("transient LValue snapshot Release failure")
		}
		return nil
	}})
	if _, err := ctx.retainLValueVariantSnapshots([]runtime.Variant{value}); err != nil {
		t.Fatalf("retainLValueVariantSnapshots: %v", err)
	}
	if got := len(ctx.pendingLValueCleanup); got != 1 {
		t.Fatalf("pending LValue cleanups=%d, want 1", got)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerLValue); got != 1 {
		t.Fatalf("pending LValue dependency tokens=%d, want 1", got)
	}
	if err := ctx.Close(); err == nil {
		t.Fatal("first Context.Close error = nil, want transient Release failure")
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerLValue); got != 1 {
		t.Fatalf("LValue dependency tokens after failed Close=%d, want 1", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close: %v", err)
	}
	if attempts != 2 || len(ctx.pendingLValueCleanup) != 0 {
		t.Fatalf("after retry: Release attempts=%d pending=%d, want 2 and 0", attempts, len(ctx.pendingLValueCleanup))
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerLValue); got != 0 {
		t.Fatalf("LValue dependency tokens after retry=%d, want 0", got)
	}
}


func TestVariableNestedObjectCleanupKeepsAllInFlightBatchesVisible(t *testing.T) {
	environment := NewEnvironment()
	v := &variable{name: "nested", ownerEnvironment: environment}
	environment.values = map[string]*variable{"nested": v}
	environment.order = []*variable{v}

	var outerCalls, nestedCalls int
	nested := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		nestedCalls++
		_, _, _, _, pending := environment.cloneCleanupStatus()
		if pending != 2 {
			t.Errorf("pending object cleanup inside nested Release = %d, want 2 (outer + nested)", pending)
		}
		if !v.hasPendingCleanupObligations() {
			t.Error("variable reported no cleanup obligations while nested and outer batches were in flight")
		}
		return nil
	}})
	outer := ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
		outerCalls++
		if outerCalls == 1 {
			v.pendingObjectCleanup = append(v.pendingObjectCleanup, nested)
			if err := v.retryObjectCleanup(); err != nil {
				return err
			}
			_, _, _, _, pending := environment.cloneCleanupStatus()
			if pending != 1 {
				t.Errorf("pending object cleanup after nested retry = %d, want outer batch only (1)", pending)
			}
		}
		return nil
	}})
	v.pendingObjectCleanup = []runtime.Variant{outer}

	if err := v.retryObjectCleanup(); err != nil {
		t.Fatalf("retryObjectCleanup with nested retry: %v", err)
	}
	if outerCalls != 1 || nestedCalls != 1 {
		t.Fatalf("Release calls: outer=%d nested=%d, want 1 and 1", outerCalls, nestedCalls)
	}
	if _, _, _, _, pending := environment.cloneCleanupStatus(); pending != 0 {
		t.Fatalf("pending object cleanup after nested retry = %d, want 0", pending)
	}
	if v.hasPendingCleanupObligations() {
		t.Fatal("variable retained cleanup obligations after both batches completed")
	}
}


type panicOnceVariableCleanupLease struct {
	attempts int
}

func (l *panicOnceVariableCleanupLease) Close() error {
	l.attempts++
	if l.attempts == 1 {
		panic("transient Release panic")
	}
	return nil
}

func TestVariableObjectCleanupPanicRemainsRetryableAndVisible(t *testing.T) {
	environment := NewEnvironment()
	lease := &panicOnceVariableCleanupLease{}
	value := ownedCleanupVariant(t, lease)
	cell := &variable{
		name:                 "panic-once",
		ownerEnvironment:     environment,
		pendingObjectCleanup: []runtime.Variant{value},
	}
	environment.values = map[string]*variable{"panic-once": cell}
	environment.order = []*variable{cell}

	if err := cell.retryObjectCleanup(); err == nil {
		t.Fatal("first retryObjectCleanup error = nil, want recovered Release panic")
	}
	if lease.attempts != 1 {
		t.Fatalf("Release attempts after panic = %d, want 1", lease.attempts)
	}
	if got := len(cell.pendingObjectCleanup); got != 1 {
		t.Fatalf("pending object cleanup after panic = %d, want 1", got)
	}
	if !cell.hasPendingCleanupObligations() {
		t.Fatal("variable lost cleanup obligation after Release panic")
	}
	if _, _, _, _, pending := environment.cloneCleanupStatus(); pending != 1 {
		t.Fatalf("diagnostic pending object cleanup after panic = %d, want 1", pending)
	}

	if err := cell.retryObjectCleanup(); err != nil {
		t.Fatalf("retryObjectCleanup after recovered panic: %v", err)
	}
	if lease.attempts != 2 || len(cell.pendingObjectCleanup) != 0 {
		t.Fatalf("after retry: Release attempts=%d pending=%d, want 2 and 0", lease.attempts, len(cell.pendingObjectCleanup))
	}
	if cell.hasPendingCleanupObligations() {
		t.Fatal("variable retained cleanup obligations after successful retry")
	}
}
