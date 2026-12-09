package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestTemporaryArgumentCleanupRetryPreservesReentrantQueueEnqueue(t *testing.T) {
	instance := &classInstance{}
	outerCalls, nestedCalls := 0, 0
	nestedCell := &variable{
		name: "nested",
		temporary: true,
		pendingObjectCleanup: []runtime.Variant{
			ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
				nestedCalls++
				return nil
			}}),
		},
	}
	outerCell := &variable{
		name: "outer",
		temporary: true,
		pendingObjectCleanup: []runtime.Variant{
			ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
				outerCalls++
				if outerCalls == 1 {
					instance.retainPendingArgumentCell(nestedCell)
					return errors.New("transient outer temporary cleanup failure")
				}
				return nil
			}}),
		},
	}
	instance.retainPendingArgumentCell(outerCell)

	if err := instance.retryTemporaryArgumentCleanup(); err == nil {
		t.Fatal("first temporary cleanup retry error = nil, want transient failure")
	}
	instance.pendingArgumentMu.Lock()
	pending := append([]*variable(nil), instance.pendingArgumentCells...)
	instance.pendingArgumentMu.Unlock()
	if len(pending) != 2 || pending[0] != outerCell || pending[1] != nestedCell {
		t.Fatalf("pending queue after reentrant enqueue = %#v, want [outer, nested]", pending)
	}
	if outerCalls != 1 || nestedCalls != 0 {
		t.Fatalf("first pass cleanup calls: outer=%d nested=%d, want 1 and 0", outerCalls, nestedCalls)
	}

	if err := instance.retryTemporaryArgumentCleanup(); err != nil {
		t.Fatalf("second temporary cleanup retry: %v", err)
	}
	instance.pendingArgumentMu.Lock()
	remaining := len(instance.pendingArgumentCells)
	instance.pendingArgumentMu.Unlock()
	if remaining != 0 {
		t.Fatalf("pending temporary cleanup entries after retry = %d, want 0", remaining)
	}
	if outerCalls != 2 || nestedCalls != 1 {
		t.Fatalf("final cleanup calls: outer=%d nested=%d, want 2 and 1", outerCalls, nestedCalls)
	}
}


// A panic from one temporary argument's Release callback must not escape
// after the queue batch is detached. Sibling entries still get their turn,
// and the panicking entry remains available for a later retry.
func TestTemporaryArgumentCleanupRetryContainsPerCellPanic(t *testing.T) {
	instance := &classInstance{}
	panicCalls, siblingCalls := 0, 0
	panicCell := &variable{
		name: "panicCell",
		temporary: true,
		pendingObjectCleanup: []runtime.Variant{
			ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
				panicCalls++
				if panicCalls == 1 {
					panic("temporary argument Release panic")
				}
				return nil
			}}),
		},
	}
	siblingCell := &variable{
		name: "siblingCell",
		temporary: true,
		pendingObjectCleanup: []runtime.Variant{
			ownedCleanupVariant(t, &reentrantVariableCleanupLease{close: func() error {
				siblingCalls++
				return nil
			}}),
		},
	}
	instance.retainPendingArgumentCell(panicCell)
	instance.retainPendingArgumentCell(siblingCell)

	firstErr := instance.retryTemporaryArgumentCleanup()
	if firstErr == nil {
		t.Fatal("first cleanup retry succeeded despite injected Release panic")
	}
	var panicErr *InterpreterCallbackPanicError
	if !errors.As(firstErr, &panicErr) {
		t.Fatalf("first cleanup error = %T (%v), want InterpreterCallbackPanicError", firstErr, firstErr)
	}
	instance.pendingArgumentMu.Lock()
	pending := append([]*variable(nil), instance.pendingArgumentCells...)
	instance.pendingArgumentMu.Unlock()
	if len(pending) != 1 || pending[0] != panicCell {
		t.Fatalf("pending cells after first pass = %#v, want only panicking cell", pending)
	}
	if panicCalls != 1 || siblingCalls != 1 {
		t.Fatalf("first pass callback calls: panic=%d sibling=%d, want 1/1", panicCalls, siblingCalls)
	}

	if err := instance.retryTemporaryArgumentCleanup(); err != nil {
		t.Fatalf("retry panicking temporary argument: %v", err)
	}
	instance.pendingArgumentMu.Lock()
	remaining := len(instance.pendingArgumentCells)
	instance.pendingArgumentMu.Unlock()
	if remaining != 0 {
		t.Fatalf("pending temporary argument cells after retry = %d, want 0", remaining)
	}
	if panicCalls != 2 || siblingCalls != 1 {
		t.Fatalf("final callback calls: panic=%d sibling=%d, want 2/1", panicCalls, siblingCalls)
	}
}
