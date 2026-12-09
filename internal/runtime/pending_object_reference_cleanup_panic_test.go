package runtime

import (
	"errors"
	"testing"
)

type panicRetryCleanupLease struct {
	calls int
}

func (l *panicRetryCleanupLease) Close() error {
	l.calls++
	switch l.calls {
	case 1:
		return errors.New("initial rollback release failure")
	case 2:
		panic("injected Release panic")
	default:
		return nil
	}
}

type panicRetryCleanupOwner struct {
	lease *panicRetryCleanupLease
}

func (o *panicRetryCleanupOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return o.lease, errors.New("injected retain failure")
}

func TestPendingObjectReferenceCleanupRetryRestoresBatchAfterPanic(t *testing.T) {
	lease := &panicRetryCleanupLease{}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&panicRetryCleanupOwner{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("CloneOwnedObjectReferences error = %T (%v), want pending cleanup", cloneErr, cloneErr)
	}

	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_ = pending.Retry()
	}()
	if !panicked {
		t.Fatal("Retry did not propagate injected Release panic")
	}
	if count, retrying, complete := pending.Status(); count != 1 || retrying || complete {
		t.Fatalf("Status after panic = (%d, %t, %t), want (1, false, false)", count, retrying, complete)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("Retry after panic: %v", err)
	}
	if lease.calls != 3 {
		t.Fatalf("Release calls = %d, want 3 (initial failure, panic, successful retry)", lease.calls)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("completed Status = (%d, %t, %t), want (0, false, true)", count, retrying, complete)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("idempotent Retry: %v", err)
	}
	if lease.calls != 3 {
		t.Fatalf("Release calls after completed retry = %d, want 3", lease.calls)
	}
}
