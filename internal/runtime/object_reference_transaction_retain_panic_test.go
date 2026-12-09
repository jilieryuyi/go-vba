package runtime

import (
	"errors"
	"testing"
)

type retainPanicRollbackLease struct {
	calls    int
	panicNil bool
}

func (l *retainPanicRollbackLease) Close() error {
	l.calls++
	if l.calls == 1 {
		if l.panicNil {
			panic(nil)
		}
		panic(errors.New("injected rollback release panic after retain panic"))
	}
	return nil
}

type retainPanicRollbackOwner struct {
	lease ObjectReferenceLease
	panicValue any
	panicNil   bool
}

func (o *retainPanicRollbackOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	if o.panicNil {
		panic(nil)
	}
	if o.panicValue != nil {
		panic(o.panicValue)
	}
	return o.lease, nil
}

func TestCloneOwnedObjectReferencesPreservesRetainPanicAndRollbackCleanup(t *testing.T) {
	retainPanic := errors.New("injected RetainObjectReference panic")
	lease := &retainPanicRollbackLease{}
	source := UserDefinedValueWithIdentity("RetainPanicRecord", "retain-panic-rollback-v1", map[string]Variant{
		"Alpha": ObjectValue(&retainPanicRollbackOwner{lease: lease}),
		"Beta":  ObjectValue(&retainPanicRollbackOwner{panicValue: retainPanic}),
	})

	var recoveredValue any
	func() {
		defer func() {
			recoveredValue = recover()
		}()
		_, _ = CloneOwnedObjectReferences(source)
	}()
	if recoveredValue == nil {
		t.Fatal("CloneOwnedObjectReferences did not propagate RetainObjectReference panic")
	}
	recoveredErr, ok := recoveredValue.(error)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want error preserving original panic", recoveredValue, recoveredValue)
	}
	if !errors.Is(recoveredErr, retainPanic) {
		t.Fatalf("recovered panic %v does not preserve original Retain panic", recoveredErr)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(recoveredErr, &pending) {
		t.Fatalf("recovered panic %v does not expose pending rollback cleanup", recoveredErr)
	}
	if lease.calls != 1 {
		t.Fatalf("rollback Release calls = %d, want one panicking attempt", lease.calls)
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("retry rollback cleanup retained from panic path: %v", err)
	}
	if lease.calls != 2 {
		t.Fatalf("Release calls after retry = %d, want 2", lease.calls)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("idempotent rollback retry: %v", err)
	}
	if lease.calls != 2 {
		t.Fatalf("Release calls after idempotent retry = %d, want 2", lease.calls)
	}
}


func TestCloneOwnedObjectReferencesRollsBackAfterRetainPanicNil(t *testing.T) {
	lease := &retainPanicRollbackLease{}
	source := Array([]Variant{
		ObjectValue(&retainPanicRollbackOwner{lease: lease}),
		ObjectValue(&retainPanicRollbackOwner{panicNil: true}),
	})

	var recoveredValue any
	didPanic := false
	func() {
		completed := false
		defer func() {
			if !completed {
				didPanic = true
				recoveredValue = recover()
			}
		}()
		_, _ = CloneOwnedObjectReferences(source)
		completed = true
	}()
	if !didPanic {
		t.Fatal("CloneOwnedObjectReferences did not propagate panic(nil)")
	}
	if recoveredValue == nil {
		t.Fatal("panic(nil) plus rollback failure did not preserve pending cleanup error")
	}
	recoveredErr, ok := recoveredValue.(error)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want error exposing rollback cleanup", recoveredValue, recoveredValue)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(recoveredErr, &pending) {
		t.Fatalf("recovered panic %v does not expose pending rollback cleanup", recoveredErr)
	}
	if lease.calls != 1 {
		t.Fatalf("rollback Release calls after panic(nil) = %d, want 1", lease.calls)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("retry rollback cleanup after panic(nil): %v", err)
	}
	if lease.calls != 2 {
		t.Fatalf("Release calls after retry = %d, want 2", lease.calls)
	}
}


func TestCloneOwnedObjectReferencesPreservesNilPanicDuringRollback(t *testing.T) {
	lease := &retainPanicRollbackLease{panicNil: true}
	source := Array([]Variant{
		ObjectValue(&retainPanicRollbackOwner{lease: lease}),
		ObjectValue(&retainPanicRollbackOwner{panicNil: true}),
	})

	var recoveredValue any
	didPanic := false
	func() {
		completed := false
		defer func() {
			if !completed {
				didPanic = true
				recoveredValue = recover()
			}
		}()
		_, _ = CloneOwnedObjectReferences(source)
		completed = true
	}()
	if !didPanic {
		t.Fatal("CloneOwnedObjectReferences did not propagate panic(nil)")
	}
	if recoveredValue == nil {
		t.Fatal("rollback panic(nil) was swallowed instead of preserving pending cleanup")
	}
	recoveredErr, ok := recoveredValue.(error)
	if !ok {
		t.Fatalf("recovered panic = %T (%v), want pending cleanup error", recoveredValue, recoveredValue)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(recoveredErr, &pending) {
		t.Fatalf("recovered panic %v does not expose pending cleanup", recoveredErr)
	}
	if lease.calls != 1 {
		t.Fatalf("rollback Release calls = %d, want 1", lease.calls)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("retry cleanup after rollback panic(nil): %v", err)
	}
	if lease.calls != 2 {
		t.Fatalf("Release calls after retry = %d, want 2", lease.calls)
	}
}
