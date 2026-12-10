package runtime

import (
	"errors"
	"testing"
)

func TestVariantCleanupStateRestoresDetachedBatchAfterReleasePanic(t *testing.T) {
	panicCause := errors.New("nested Variant Release panic")
	owned, err := CloneOwnedObjectReferences(ObjectValue(&panicOnceOwnedAutomationObject{panicErr: panicCause}))
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferences: %v", err)
	}
	object, err := owned.Object()
	if err != nil {
		t.Fatalf("owned Object: %v", err)
	}
	cloned := object.(*panicOnceOwnedAutomationObject)

	container := ArrayWithLowerBound([]Variant{Empty()}, 0)
	container.cleanup = &objectReferenceCleanupState{pending: []Variant{owned}}

	panicked := false
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				panicked = true
			}
		}()
		_ = CloseOwnedObjectReferences(container)
	}()
	if !panicked {
		t.Fatal("CloseOwnedObjectReferences did not propagate nested Release panic")
	}
	container.cleanup.mu.Lock()
	pendingCount := len(container.cleanup.pending)
	draining := container.cleanup.draining
	container.cleanup.mu.Unlock()
	if pendingCount != 1 {
		t.Fatalf("pending cleanup count after panic = %d, want 1", pendingCount)
	}
	if draining {
		t.Fatal("cleanup state remained marked as draining after panic")
	}

	if err := CloseOwnedObjectReferences(container); err != nil {
		t.Fatalf("CloseOwnedObjectReferences retry: %v", err)
	}
	if cloned.attempts != 2 {
		t.Fatalf("nested Release attempts = %d, want 2", cloned.attempts)
	}
	if err := CloseOwnedObjectReferences(container); err != nil {
		t.Fatalf("idempotent CloseOwnedObjectReferences: %v", err)
	}
	if cloned.attempts != 2 {
		t.Fatalf("Release attempts after completed retry = %d, want 2", cloned.attempts)
	}
}


func TestObjectReferenceCloseStateRestoresRetryAfterPanicNil(t *testing.T) {
	state := &objectReferenceCloseState{}
	calls := 0
	didPanic := false
	func() {
		completed := false
		defer func() {
			if !completed {
				didPanic = true
				_ = recover()
			}
		}()
		_ = state.close(func() error {
			calls++
			if calls == 1 {
				panic(nil)
			}
			return nil
		})
		completed = true
	}()
	if !didPanic {
		t.Fatal("object reference close did not propagate panic(nil)")
	}
	state.mu.Lock()
	closing, closed := state.closing, state.closed
	state.mu.Unlock()
	if closing || closed {
		t.Fatalf("close state after panic(nil) = (closing %t, closed %t), want (false, false)", closing, closed)
	}
	if err := state.close(func() error {
		calls++
		return nil
	}); err != nil {
		t.Fatalf("close retry: %v", err)
	}
	state.mu.Lock()
	closing, closed = state.closing, state.closed
	state.mu.Unlock()
	if closing || !closed {
		t.Fatalf("close state after retry = (closing %t, closed %t), want (false, true)", closing, closed)
	}
	if calls != 2 {
		t.Fatalf("release callback calls = %d, want 2", calls)
	}
}
