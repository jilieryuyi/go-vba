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


func TestCloneOwnedObjectReferencesNestedUDTRetainPanicPreservesRollback(t *testing.T) {
	leases := []*panicRetryCleanupLease{{}, {}}
	nested := UserDefinedValueWithIdentity("NestedRecord", "test:NestedRecord", map[string]Variant{
		"Object": ObjectValue(&panicRetryCleanupOwner{lease: leases[1]}),
		"Trigger": ObjectValue(&panicRetainCleanupOwner{}),
	})
	value := UserDefinedValueWithIdentity("OuterRecord", "test:OuterRecord", map[string]Variant{
		"A": ObjectValue(&panicRetryCleanupOwner{lease: leases[0]}),
		"B": Array([]Variant{nested}),
	})

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = CloneOwnedObjectReferences(value)
	}()
	if recovered == nil {
		t.Fatal("nested UDT RetainObjectReference panic was not propagated")
	}
	panicErr, ok := recovered.(error)
	if !ok {
		t.Fatalf("panic value = %T (%v), want error with rollback diagnostics", recovered, recovered)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(panicErr, &pending) || pending == nil {
		t.Fatalf("panic error = %v, want pending cleanup", panicErr)
	}
	if count, retrying, complete := pending.Status(); count != 2 || retrying || complete {
		t.Fatalf("nested pending Status = (%d,%t,%t), want (2,false,false)", count, retrying, complete)
	}
	if leases[0].calls != 1 || leases[1].calls != 1 {
		t.Fatalf("rollback calls = (%d,%d), want (1,1)", leases[0].calls, leases[1].calls)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("nested rollback Retry: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("nested completed Status = (%d,%t,%t), want (0,false,true)", count, retrying, complete)
	}
	if leases[0].calls != 2 || leases[1].calls != 2 {
		t.Fatalf("final Release calls = (%d,%d), want (2,2)", leases[0].calls, leases[1].calls)
	}
}

type panicAutomationCloneObject struct {
	calls int
}

func (*panicAutomationCloneObject) Close() error { return nil }

func (o *panicAutomationCloneObject) CloneAutomationObjectReference() (Object, error) {
	o.calls++
	panic("injected CloneAutomationObjectReference panic")
}

func TestCloneOwnedObjectReferencesAutomationClonePanicRollsBackEarlierLeases(t *testing.T) {
	lease := &panicRetryCleanupLease{}
	automation := &panicAutomationCloneObject{}
	value := Array([]Variant{
		ObjectValue(&panicRetryCleanupOwner{lease: lease}),
		ObjectValue(automation),
	})

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = CloneOwnedObjectReferences(value)
	}()
	if recovered == nil {
		t.Fatal("CloneAutomationObjectReference panic was not propagated")
	}
	if lease.calls != 1 {
		t.Fatalf("earlier lease rollback calls = %d, want 1 failed attempt", lease.calls)
	}
	if automation.calls != 1 {
		t.Fatalf("Automation clone calls = %d, want 1", automation.calls)
	}
	panicErr, ok := recovered.(error)
	if !ok {
		t.Fatalf("panic value = %T (%v), want error carrying rollback diagnostics", recovered, recovered)
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(panicErr, &pending) || pending == nil {
		t.Fatalf("panic error = %v, want pending cleanup from earlier lease", panicErr)
	}
	if count, retrying, complete := pending.Status(); count != 1 || retrying || complete {
		t.Fatalf("Automation panic pending Status = (%d,%t,%t), want (1,false,false)", count, retrying, complete)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("Automation panic rollback Retry: %v", err)
	}
	if lease.calls != 2 {
		t.Fatalf("earlier lease final Release calls = %d, want 2", lease.calls)
	}
}


type panicPartialAutomationCloneObject struct {
	clone *panicPartialAutomationCloneResult
}

func (o *panicPartialAutomationCloneObject) CloneAutomationObjectReference() (Object, error) {
	return o.clone, errors.New("injected partial Automation clone error")
}

type panicPartialAutomationCloneResult struct {
	closeCalls  int
	failFirst   bool
	panicFirst  bool
}

func (o *panicPartialAutomationCloneResult) Close() error {
	o.closeCalls++
	if o.closeCalls == 1 && o.panicFirst {
		panic("injected partial Automation clone Close panic")
	}
	if o.closeCalls == 1 && o.failFirst {
		return errors.New("injected partial Automation clone Close failure")
	}
	return nil
}

func TestCloneOwnedObjectReferencesPartialAutomationCloneErrorRetainsFailedClose(t *testing.T) {
	clone := &panicPartialAutomationCloneResult{failFirst: true}
	value := ObjectValue(&panicPartialAutomationCloneObject{clone: clone})

	_, cloneErr := CloneOwnedObjectReferences(value)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want partial Automation clone error")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want pending cleanup from partial clone", cloneErr)
	}
	if count, retrying, complete := pending.Status(); count != 1 || retrying || complete {
		t.Fatalf("partial clone Status = (%d,%t,%t), want (1,false,false)", count, retrying, complete)
	}
	if clone.closeCalls != 1 {
		t.Fatalf("partial clone Close calls = %d, want 1 failed rollback attempt", clone.closeCalls)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("partial clone cleanup Retry: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("completed Status = (%d,%t,%t), want (0,false,true)", count, retrying, complete)
	}
	if clone.closeCalls != 2 {
		t.Fatalf("partial clone Close calls after Retry = %d, want 2", clone.closeCalls)
	}
}

func TestCloneOwnedObjectReferencesPartialAutomationCloneClosePanicRemainsRetryable(t *testing.T) {
	clone := &panicPartialAutomationCloneResult{panicFirst: true}
	value := ObjectValue(&panicPartialAutomationCloneObject{clone: clone})

	_, cloneErr := CloneOwnedObjectReferences(value)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want partial Automation clone error")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want pending cleanup after Close panic", cloneErr)
	}
	if count, retrying, complete := pending.Status(); count != 1 || retrying || complete {
		t.Fatalf("panic cleanup Status = (%d,%t,%t), want (1,false,false)", count, retrying, complete)
	}
	if clone.closeCalls != 1 {
		t.Fatalf("partial clone Close calls = %d, want 1 panicking rollback attempt", clone.closeCalls)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("partial clone cleanup Retry after panic: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("completed Status = (%d,%t,%t), want (0,false,true)", count, retrying, complete)
	}
	if clone.closeCalls != 2 {
		t.Fatalf("partial clone Close calls after Retry = %d, want 2", clone.closeCalls)
	}
}


type panicNilRetryCleanupLease struct {
	calls int
}

func (lease *panicNilRetryCleanupLease) Close() error {
	lease.calls++
	switch lease.calls {
	case 1:
		return errors.New("initial rollback release failure")
	case 2:
		panic(nil)
	default:
		return nil
	}
}

type panicNilRetryCleanupOwner struct {
	lease *panicNilRetryCleanupLease
}

func (owner *panicNilRetryCleanupOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return owner.lease, errors.New("injected retain failure")
}

func TestPendingObjectReferenceCleanupRetryRestoresBatchAfterPanicNil(t *testing.T) {
	lease := &panicNilRetryCleanupLease{}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&panicNilRetryCleanupOwner{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("CloneOwnedObjectReferences error = %v, want pending cleanup", cloneErr)
	}

	didPanic := false
	func() {
		completed := false
		defer func() {
			if !completed {
				didPanic = true
				_ = recover()
			}
		}()
		_ = pending.Retry()
		completed = true
	}()
	if !didPanic {
		t.Fatal("Retry did not propagate panic(nil)")
	}
	if count, retrying, complete := pending.Status(); count != 1 || retrying || complete {
		t.Fatalf("Status after panic(nil) = (%d,%t,%t), want (1,false,false)", count, retrying, complete)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("Retry after panic(nil): %v", err)
	}
	if lease.calls != 3 {
		t.Fatalf("Release calls = %d, want 3 (initial failure, panic(nil), successful retry)", lease.calls)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("completed Status = (%d,%t,%t), want (0,false,true)", count, retrying, complete)
	}
}
