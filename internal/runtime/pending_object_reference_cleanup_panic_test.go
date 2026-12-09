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


type multiPanicRetryCleanupLease struct {
	calls       int
	panicOnCall int
}

func (l *multiPanicRetryCleanupLease) Close() error {
	l.calls++
	if l.calls == l.panicOnCall {
		panic("injected multi-reference Release panic")
	}
	if l.calls == 1 {
		return errors.New("initial multi-reference rollback failure")
	}
	return nil
}

type multiPanicRetryCleanupOwner struct {
	lease      *multiPanicRetryCleanupLease
	failRetain bool
}

func (o *multiPanicRetryCleanupOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	if o.failRetain {
		return o.lease, errors.New("injected terminal retain failure")
	}
	return o.lease, nil
}

func TestPendingObjectReferenceCleanupRetryPanicPreservesMultiReferenceProgress(t *testing.T) {
	leases := []*multiPanicRetryCleanupLease{{}, {}, {panicOnCall: 2}, {}}
	values := make([]Variant, len(leases))
	for i, lease := range leases {
		values[i] = ObjectValue(&multiPanicRetryCleanupOwner{
			lease:      lease,
			failRetain: i == len(leases)-1,
		})
	}

	_, cloneErr := CloneOwnedObjectReferences(Array(values))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want partial retain failure")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %T (%v), want pending cleanup", cloneErr, cloneErr)
	}
	if count, retrying, complete := pending.Status(); count != 4 || retrying || complete {
		t.Fatalf("initial Status = (%d,%t,%t), want (4,false,false)", count, retrying, complete)
	}

	panicked := false
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				panicked = true
			}
		}()
		_ = pending.Retry()
	}()
	if !panicked {
		t.Fatal("Retry did not propagate injected second-reference panic")
	}
	if count, retrying, complete := pending.Status(); count != 4 || retrying || complete {
		t.Fatalf("post-panic Status = (%d,%t,%t), want (4,false,false)", count, retrying, complete)
	}

	// The fourth lease was released before the third lease panicked. The
	// first and second leases have not yet been visited by the retry pass.
	wantAfterPanic := []int{1, 1, 2, 2}
	for i, want := range wantAfterPanic {
		if leases[i].calls != want {
			t.Errorf("lease %d calls after panic = %d, want %d", i, leases[i].calls, want)
		}
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("Retry after panic: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("final Status = (%d,%t,%t), want (0,false,true)", count, retrying, complete)
	}
	wantFinal := []int{2, 2, 3, 2}
	for i, want := range wantFinal {
		if leases[i].calls != want {
			t.Errorf("lease %d total Close calls = %d, want %d", i, leases[i].calls, want)
		}
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("completed Retry: %v", err)
	}
	for i, want := range wantFinal {
		if leases[i].calls != want {
			t.Errorf("lease %d calls after completed retry = %d, want %d", i, leases[i].calls, want)
		}
	}
}


func TestPendingObjectReferenceCleanupRetryPanicPreservesNestedArrayProgress(t *testing.T) {
	leases := []*multiPanicRetryCleanupLease{{}, {panicOnCall: 2}, {}, {}}
	first := Array([]Variant{
		ObjectValue(&multiPanicRetryCleanupOwner{lease: leases[0]}),
		ObjectValue(&multiPanicRetryCleanupOwner{lease: leases[1]}),
	})
	second := Array([]Variant{
		ObjectValue(&multiPanicRetryCleanupOwner{lease: leases[2]}),
		ObjectValue(&multiPanicRetryCleanupOwner{lease: leases[3], failRetain: true}),
	})
	outer := Array([]Variant{first, second})

	_, cloneErr := CloneOwnedObjectReferences(outer)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want nested partial retain failure")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %T (%v), want pending cleanup", cloneErr, cloneErr)
	}
	if count, retrying, complete := pending.Status(); count != 4 || retrying || complete {
		t.Fatalf("initial Status = (%d,%t,%t), want (4,false,false)", count, retrying, complete)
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
		t.Fatal("nested Retry did not propagate injected Release panic")
	}
	if count, retrying, complete := pending.Status(); count != 4 || retrying || complete {
		t.Fatalf("post-panic Status = (%d,%t,%t), want (4,false,false)", count, retrying, complete)
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("nested Retry after panic: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("final Status = (%d,%t,%t), want (0,false,true)", count, retrying, complete)
	}
	wantCalls := []int{2, 3, 2, 2}
	for i, want := range wantCalls {
		if leases[i].calls != want {
			t.Errorf("nested lease %d Close calls = %d, want %d", i, leases[i].calls, want)
		}
	}
}


func TestPendingObjectReferenceCleanupRetryPanicPreservesUDTFieldProgress(t *testing.T) {
	leases := []*multiPanicRetryCleanupLease{{}, {panicOnCall: 2}, {}, {}, {}}
	fields := map[string]Variant{
		"A": ObjectValue(&multiPanicRetryCleanupOwner{lease: leases[0]}),
		"B": Array([]Variant{
			ObjectValue(&multiPanicRetryCleanupOwner{lease: leases[1]}),
			ObjectValue(&multiPanicRetryCleanupOwner{lease: leases[2]}),
		}),
		"C": ObjectValue(&multiPanicRetryCleanupOwner{lease: leases[3]}),
		"D": ObjectValue(&multiPanicRetryCleanupOwner{lease: leases[4], failRetain: true}),
	}
	value := UserDefinedValueWithIdentity("CleanupRecord", "test:CleanupRecord", fields)

	_, cloneErr := CloneOwnedObjectReferences(value)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want UDT partial retain failure")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %T (%v), want pending cleanup", cloneErr, cloneErr)
	}
	if count, retrying, complete := pending.Status(); count != 5 || retrying || complete {
		t.Fatalf("initial Status = (%d,%t,%t), want (5,false,false)", count, retrying, complete)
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
		t.Fatal("UDT Retry did not propagate injected field Release panic")
	}
	if count, retrying, complete := pending.Status(); count != 5 || retrying || complete {
		t.Fatalf("post-panic Status = (%d,%t,%t), want (5,false,false)", count, retrying, complete)
	}
	wantAfterPanic := []int{1, 2, 2, 2, 2}
	for i, want := range wantAfterPanic {
		if leases[i].calls != want {
			t.Errorf("UDT lease %d calls after panic = %d, want %d", i, leases[i].calls, want)
		}
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("UDT Retry after panic: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("final Status = (%d,%t,%t), want (0,false,true)", count, retrying, complete)
	}
	wantFinal := []int{2, 3, 2, 2, 2}
	for i, want := range wantFinal {
		if leases[i].calls != want {
			t.Errorf("UDT lease %d total Close calls = %d, want %d", i, leases[i].calls, want)
		}
	}
}


type panicRetainCleanupOwner struct{}

func (*panicRetainCleanupOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	panic("injected RetainObjectReference panic")
}

func TestCloneOwnedObjectReferencesRetainPanicPreservesRollbackCleanup(t *testing.T) {
	lease := &panicRetryCleanupLease{}
	value := Array([]Variant{
		ObjectValue(&panicRetryCleanupOwner{lease: lease}),
		ObjectValue(&panicRetainCleanupOwner{}),
	})

	var recovered any
	func() {
		defer func() {
			recovered = recover()
		}()
		_, _ = CloneOwnedObjectReferences(value)
	}()
	if recovered == nil {
		t.Fatal("CloneOwnedObjectReferences did not propagate RetainObjectReference panic")
	}
	panicErr, ok := recovered.(error)
	if !ok {
		t.Fatalf("panic value = %T (%v), want error carrying rollback diagnostics", recovered, recovered)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(panicErr, &pending) || pending == nil {
		t.Fatalf("panic error = %v, want pending cleanup from failed rollback", panicErr)
	}
	if count, retrying, complete := pending.Status(); count != 1 || retrying || complete {
		t.Fatalf("pending Status = (%d,%t,%t), want (1,false,false)", count, retrying, complete)
	}
	if lease.calls != 1 {
		t.Fatalf("rollback Release calls = %d, want 1 failed attempt", lease.calls)
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("retry rollback cleanup: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("completed Status = (%d,%t,%t), want (0,false,true)", count, retrying, complete)
	}
	if lease.calls != 2 {
		t.Fatalf("Release calls after retry = %d, want 2", lease.calls)
	}
}
