package runtime

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Source: object_reference_close_mutation_concurrency_test.go
type blockingCloseLeaseState struct {
	entered chan struct{}
	release chan struct{}
}

type blockingCloseOwner struct {
	state *blockingCloseLeaseState
}

type blockingCloseLease struct {
	state *blockingCloseLeaseState
}

func (owner *blockingCloseOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return &blockingCloseLease{state: owner.state}, nil
}

func (lease *blockingCloseLease) Close() error {
	select {
	case <-lease.state.entered:
	default:
		close(lease.state.entered)
	}
	<-lease.state.release
	return nil
}

func waitForCloseEntry(t *testing.T, entered <-chan struct{}) {
	t.Helper()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for object Release to begin")
	}
}

func TestSetArrayAtRejectsMutationWhileOwnedArrayIsClosing(t *testing.T) {
	state := &blockingCloseLeaseState{entered: make(chan struct{}), release: make(chan struct{})}
	array := Array([]Variant{Empty()})
	if err := array.SetArrayAt([]int64{0}, ObjectValue(&blockingCloseOwner{state: state})); err != nil {
		t.Fatalf("initialize array element: %v", err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- CloseOwnedObjectReferences(array) }()
	waitForCloseEntry(t, state.entered)

	err := array.SetArrayAt([]int64{0}, Integer(42))
	if !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("SetArrayAt during Close error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}

	close(state.release)
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("close array: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for array close to finish")
	}
}

func TestSetFieldRejectsMutationWhileOwnedUDTIsClosing(t *testing.T) {
	state := &blockingCloseLeaseState{entered: make(chan struct{}), release: make(chan struct{})}
	record := UserDefinedValue("Record", map[string]Variant{"Value": Empty()})
	if err := record.SetField("Value", ObjectValue(&blockingCloseOwner{state: state})); err != nil {
		t.Fatalf("initialize UDT field: %v", err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- CloseOwnedObjectReferences(record) }()
	waitForCloseEntry(t, state.entered)

	err := record.SetField("Value", Nothing())
	if !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("SetField during Close error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}

	close(state.release)
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("close UDT: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for UDT close to finish")
	}
}


func TestCloseOwnedObjectReferencesRejectsActiveAssignmentAcrossContainerKinds(t *testing.T) {
	newState := func() *blockingCloseLeaseState {
		return &blockingCloseLeaseState{entered: make(chan struct{}), release: make(chan struct{})}
	}

	tests := []struct {
		name     string
		prepare  func(*testing.T, *blockingCloseLeaseState) (func() error, func() error)
	}{
		{
			name: "array element",
			prepare: func(t *testing.T, state *blockingCloseLeaseState) (func() error, func() error) {
				array := Array([]Variant{Empty()})
				if err := array.SetArrayAt([]int64{0}, ObjectValue(&blockingCloseOwner{state: state})); err != nil {
					t.Fatalf("initialize array element: %v", err)
				}
				return func() error { return array.SetArrayAt([]int64{0}, Integer(10)) },
					func() error { return CloseOwnedObjectReferences(array) }
			},
		},
		{
			name: "UDT field",
			prepare: func(t *testing.T, state *blockingCloseLeaseState) (func() error, func() error) {
				record := UserDefinedValue("Record", map[string]Variant{"Value": Nothing()})
				if err := record.SetField("Value", ObjectValue(&blockingCloseOwner{state: state})); err != nil {
					t.Fatalf("initialize UDT field: %v", err)
				}
				return func() error { return record.SetField("Value", Nothing()) },
					func() error { return CloseOwnedObjectReferences(record) }
			},
		},
		{
			name: "object variable",
			prepare: func(t *testing.T, state *blockingCloseLeaseState) (func() error, func() error) {
				slot := Nothing()
				if err := slot.SetObjectReference(ObjectValue(&blockingCloseOwner{state: state})); err != nil {
					t.Fatalf("initialize object slot: %v", err)
				}
				return func() error { return slot.SetObjectReference(Nothing()) },
					func() error { return CloseOwnedObjectReferences(slot) }
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			state := newState()
			assign, closeValue := test.prepare(t, state)
			assignDone := make(chan error, 1)
			go func() { assignDone <- assign() }()
			waitForCloseEntry(t, state.entered)

			if err := closeValue(); !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
				t.Fatalf("Close during assignment error = %v, want ErrObjectReferenceReleaseInProgress", err)
			}

			close(state.release)
			select {
			case err := <-assignDone:
				if err != nil {
					t.Fatalf("finish assignment: %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for assignment to finish")
			}

			if err := closeValue(); err != nil {
				t.Fatalf("close after assignment: %v", err)
			}
		})
	}
}


func TestSetObjectReferenceRejectsMutationWhileOwnedSlotIsClosing(t *testing.T) {
	state := &blockingCloseLeaseState{entered: make(chan struct{}), release: make(chan struct{})}
	slot := Nothing()
	if err := slot.SetObjectReference(ObjectValue(&blockingCloseOwner{state: state})); err != nil {
		t.Fatalf("initialize object slot: %v", err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- CloseOwnedObjectReferences(slot) }()
	waitForCloseEntry(t, state.entered)

	if err := slot.SetObjectReference(Nothing()); !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("SetObjectReference during Close error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}

	close(state.release)
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("close object slot: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for object slot close to finish")
	}
}

// Source: object_reference_close_state_concurrency_test.go
func TestObjectReferenceCloseStateRejectsReentrantRelease(t *testing.T) {
	state := &objectReferenceCloseState{}
	var releases atomic.Int32
	var nestedErr error

	err := state.close(func() error {
		releases.Add(1)
		nestedErr = state.close(func() error {
			releases.Add(100)
			return nil
		})
		return nil
	})
	if err != nil {
		t.Fatalf("outer close: %v", err)
	}
	if !errors.Is(nestedErr, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("reentrant close error = %v, want ErrObjectReferenceReleaseInProgress", nestedErr)
	}
	if got := releases.Load(); got != 1 {
		t.Fatalf("release callback count = %d, want 1", got)
	}

	// A completed outer release makes later closes idempotent.
	if err := state.close(func() error {
		releases.Add(1000)
		return nil
	}); err != nil {
		t.Fatalf("close after successful release: %v", err)
	}
	if got := releases.Load(); got != 1 {
		t.Fatalf("release callback count after repeated close = %d, want 1", got)
	}
}

func TestObjectReferenceCloseStateSerializesConcurrentReleaseAttempts(t *testing.T) {
	state := &objectReferenceCloseState{}
	entered := make(chan struct{})
	unblock := make(chan struct{})
	firstDone := make(chan error, 1)
	var releases atomic.Int32

	go func() {
		firstDone <- state.close(func() error {
			releases.Add(1)
			close(entered)
			<-unblock
			return nil
		})
	}()

	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first release callback did not start")
	}

	secondErr := state.close(func() error {
		releases.Add(100)
		return nil
	})
	if !errors.Is(secondErr, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("concurrent close error = %v, want ErrObjectReferenceReleaseInProgress", secondErr)
	}
	if got := releases.Load(); got != 1 {
		t.Fatalf("release callback count while first close is active = %d, want 1", got)
	}

	close(unblock)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first close: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first close did not finish")
	}

	// The state is now closed; a later attempt must be a no-op.
	if err := state.close(func() error {
		releases.Add(1000)
		return nil
	}); err != nil {
		t.Fatalf("close after concurrent release: %v", err)
	}
	if got := releases.Load(); got != 1 {
		t.Fatalf("total release callback count = %d, want 1", got)
	}
}

func TestObjectReferenceCloseStateAllowsRetryAfterConcurrentReleaseError(t *testing.T) {
	state := &objectReferenceCloseState{}
	var releases atomic.Int32
	transient := errors.New("transient release failure")

	if err := state.close(func() error {
		releases.Add(1)
		return transient
	}); !errors.Is(err, transient) {
		t.Fatalf("first close error = %v, want transient error", err)
	}
	if err := state.close(func() error {
		releases.Add(1)
		return nil
	}); err != nil {
		t.Fatalf("retry close: %v", err)
	}
	if got := releases.Load(); got != 2 {
		t.Fatalf("release callback count after retry = %d, want 2", got)
	}
}

func TestObjectReferenceCloseStateRemainsRetryableAfterReleasePanic(t *testing.T) {
	state := &objectReferenceCloseState{}
	panicValue := errors.New("native Release panic")
	var releases atomic.Int32

	func() {
		defer func() {
			if recovered := recover(); recovered != panicValue {
				t.Fatalf("Release panic = %v, want original panic value", recovered)
			}
		}()
		_ = state.close(func() error {
			releases.Add(1)
			panic(panicValue)
		})
	}()

	if err := state.close(func() error {
		releases.Add(1)
		return nil
	}); err != nil {
		t.Fatalf("retry after Release panic: %v", err)
	}
	if got := releases.Load(); got != 2 {
		t.Fatalf("Release callback count = %d, want 2", got)
	}
	if err := state.close(func() error {
		releases.Add(100)
		return nil
	}); err != nil {
		t.Fatalf("close after successful retry: %v", err)
	}
	if got := releases.Load(); got != 2 {
		t.Fatalf("Release callback count after idempotent close = %d, want 2", got)
	}
}

func TestObjectReferenceCloseStateConcurrentContendersNeverDoubleRelease(t *testing.T) {
	state := &objectReferenceCloseState{}
	const contenders = 12
	entered := make(chan struct{})
	unblock := make(chan struct{})
	var releases atomic.Int32
	firstDone := make(chan error, 1)

	go func() {
		firstDone <- state.close(func() error {
			releases.Add(1)
			close(entered)
			<-unblock
			return nil
		})
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("initial Release callback did not start")
	}

	start := make(chan struct{})
	errs := make(chan error, contenders)
	var wg sync.WaitGroup
	for i := 0; i < contenders; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs <- state.close(func() error {
				releases.Add(100)
				return nil
			})
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
			t.Errorf("concurrent contender error = %v, want ErrObjectReferenceReleaseInProgress", err)
		}
	}
	close(unblock)
	if err := <-firstDone; err != nil {
		t.Fatalf("initial Release: %v", err)
	}
	if got := releases.Load(); got != 1 {
		t.Fatalf("Release callback count = %d, want exactly one", got)
	}
}

// Source: object_reference_concurrent_mutation_test.go
type blockingMutationLeaseState struct {
	entered chan struct{}
	release chan struct{}
}

type blockingMutationOwner struct {
	state *blockingMutationLeaseState
}

type blockingMutationLease struct {
	state *blockingMutationLeaseState
}

func (owner *blockingMutationOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return &blockingMutationLease{state: owner.state}, nil
}

func (lease *blockingMutationLease) Close() error {
	select {
	case <-lease.state.entered:
	default:
		close(lease.state.entered)
	}
	<-lease.state.release
	return nil
}

func waitForMutationRelease(t *testing.T, entered <-chan struct{}, firstDone <-chan error) {
	t.Helper()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		select {
		case err := <-firstDone:
			t.Fatalf("first mutation returned before replaced reference Release began: %v", err)
		default:
			t.Fatal("timed out waiting for replaced reference Release; first mutation is still blocked")
		}
	}
}

func TestSetFieldRejectsConcurrentMutationWhilePreviousReferenceIsReleasing(t *testing.T) {
	state := &blockingMutationLeaseState{entered: make(chan struct{}), release: make(chan struct{})}
	record := UserDefinedValue("Record", map[string]Variant{"Value": Empty()})
	if err := record.SetField("Value", ObjectValue(&blockingMutationOwner{state: state})); err != nil {
		t.Fatalf("initialize UDT field: %v", err)
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- record.SetField("Value", Variant{kind: NothingKind}) }()
	waitForMutationRelease(t, state.entered, firstDone)

	overlapErr := record.SetField("Value", Variant{kind: NothingKind})
	if !errors.Is(overlapErr, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("overlapping SetField error = %v, want ErrObjectReferenceReleaseInProgress", overlapErr)
	}

	close(state.release)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first SetField: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first SetField to finish")
	}

	value, err := record.Field("Value")
	if err != nil {
		t.Fatalf("read committed field: %v", err)
	}
	if value.Kind() != NothingKind {
		t.Fatalf("committed field kind = %v, want Nothing; overlapping mutation must not commit", value.Kind())
	}
}

func TestSetArrayAtRejectsConcurrentMutationWhilePreviousReferenceIsReleasing(t *testing.T) {
	state := &blockingMutationLeaseState{entered: make(chan struct{}), release: make(chan struct{})}
	array, err := ArrayWithBounds([]ArrayBound{{Lower: 0, Upper: 0}}, Empty())
	if err != nil {
		t.Fatalf("create array: %v", err)
	}
	if err := array.SetArrayAt([]int64{0}, ObjectValue(&blockingMutationOwner{state: state})); err != nil {
		t.Fatalf("initialize array element: %v", err)
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- array.SetArrayAt([]int64{0}, Integer(10)) }()
	waitForMutationRelease(t, state.entered, firstDone)

	overlapErr := array.SetArrayAt([]int64{0}, Integer(20))
	if !errors.Is(overlapErr, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("overlapping SetArrayAt error = %v, want ErrObjectReferenceReleaseInProgress", overlapErr)
	}

	close(state.release)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first SetArrayAt: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first SetArrayAt to finish")
	}

	value, err := array.ArrayAt([]int64{0})
	if err != nil {
		t.Fatalf("read committed element: %v", err)
	}
	got, err := value.Int64()
	if err != nil {
		t.Fatalf("read committed integer: %v", err)
	}
	if got != 10 {
		t.Fatalf("committed array element = %d, want 10; overlapping mutation must not commit", got)
	}
}

func TestSetObjectReferenceRejectsConcurrentMutationWhilePreviousReferenceIsReleasing(t *testing.T) {
	state := &blockingMutationLeaseState{entered: make(chan struct{}), release: make(chan struct{})}
	slot := Nothing()
	if err := slot.SetObjectReference(ObjectValue(&blockingMutationOwner{state: state})); err != nil {
		t.Fatalf("initialize object slot: %v", err)
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- slot.SetObjectReference(Nothing()) }()
	waitForMutationRelease(t, state.entered, firstDone)

	err := slot.SetObjectReference(Nothing())
	if !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("overlapping SetObjectReference error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}

	close(state.release)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first SetObjectReference: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first SetObjectReference to finish")
	}
	if slot.Kind() != NothingKind {
		t.Fatalf("committed object slot kind = %v, want Nothing; overlapping mutation must not commit", slot.Kind())
	}
}

// Source: object_reference_owner_clone_rollback_admission_test.go
var errOwnerCloneRollbackPanic = errors.New("injected later clone panic")

type ownerCloneRollbackLease struct {
	entered chan struct{}
	resume  chan struct{}
	calls   int
}

func (lease *ownerCloneRollbackLease) Close() error {
	lease.calls++
	close(lease.entered)
	<-lease.resume
	return nil
}

type ownerCloneRollbackSource struct {
	lease *ownerCloneRollbackLease
}

func (source *ownerCloneRollbackSource) RetainObjectReferenceFor(*ObjectReferenceOwnerToken) (ObjectReferenceLease, error) {
	return source.lease, nil
}

type ownerCloneRollbackPanicObject struct {
	entered chan struct{}
}

func (object *ownerCloneRollbackPanicObject) CloneAutomationObjectReference() (Object, error) {
	close(object.entered)
	panic(errOwnerCloneRollbackPanic)
}

func (object *ownerCloneRollbackPanicObject) Close() error { return nil }

func TestOwnerAcquisitionsDoneWaitsForCloneRollbackAfterAdmissionClose(t *testing.T) {
	token := NewObjectReferenceOwnerToken()
	lease := &ownerCloneRollbackLease{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	panicEntered := make(chan struct{})
	value := Array([]Variant{
		ObjectValue(&ownerCloneRollbackSource{lease: lease}),
		ObjectValue(&ownerCloneRollbackPanicObject{entered: panicEntered}),
	})

	cloneDone := make(chan any, 1)
	go func() {
		defer func() { cloneDone <- recover() }()
		_, _ = CloneOwnedObjectReferencesFor(value, token)
	}()

	select {
	case <-panicEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("later object clone did not reach the injected panic")
	}
	select {
	case <-lease.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("clone rollback did not enter the earlier lease Release callback")
	}

	acquisitionsDone := token.AcquisitionsDone()
	done := token.Done()
	if outstanding := token.CloseAdmission(); outstanding != 1 {
		t.Fatalf("CloseAdmission outstanding = %d, want one rollback-held lease", outstanding)
	}
	select {
	case <-acquisitionsDone:
		t.Fatal("AcquisitionsDone closed while clone rollback Release was still in progress")
	default:
	}
	select {
	case <-done:
		t.Fatal("Done closed while clone rollback Release was still in progress")
	default:
	}

	close(lease.resume)
	select {
	case recovered := <-cloneDone:
		if err, ok := recovered.(error); !ok || !errors.Is(err, errOwnerCloneRollbackPanic) {
			t.Fatalf("clone panic = %v, want original provider panic", recovered)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("clone transaction did not finish after rollback Release resumed")
	}
	select {
	case <-acquisitionsDone:
	case <-time.After(2 * time.Second):
		t.Fatal("AcquisitionsDone did not close after rollback and clone transaction completed")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Done did not close after rollback released its final lease")
	}
	if lease.calls != 1 {
		t.Fatalf("rollback Release calls = %d, want exactly 1", lease.calls)
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("final owner status = (closed %v, active %d), want (true, 0)", closed, active)
	}
}

// Source: object_reference_owner_inflight_test.go
type inFlightRetainOwner struct {
	entered chan struct{}
	resume  chan struct{}
	closes  int
}

type inFlightRetainLease struct {
	owner *inFlightRetainOwner
}

func (lease inFlightRetainLease) Close() error {
	lease.owner.closes++
	return nil
}

func (*inFlightRetainOwner) VBATypeName() string { return "InFlightRetainOwner" }
func (*inFlightRetainOwner) ImplementsVBAType(name string) bool {
	return name == "IInFlightRetainOwner"
}
func (owner *inFlightRetainOwner) RetainObjectReferenceFor(*ObjectReferenceOwnerToken) (ObjectReferenceLease, error) {
	close(owner.entered)
	<-owner.resume
	return inFlightRetainLease{owner: owner}, nil
}

func TestOwnerTokenWaitsForInFlightRetainAcrossAdmissionClose(t *testing.T) {
	token := NewObjectReferenceOwnerToken()
	owner := &inFlightRetainOwner{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	done := token.Done()
	type cloneResult struct {
		value Variant
		err   error
	}
	result := make(chan cloneResult, 1)
	go func() {
		value, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token)
		result <- cloneResult{value: value, err: err}
	}()

	select {
	case <-owner.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Host retain callback did not start")
	}
	if outstanding := token.CloseAdmission(); outstanding != 1 {
		t.Fatalf("CloseAdmission outstanding count = %d, want 1 in-flight retain", outstanding)
	}
	select {
	case <-done:
		t.Fatal("owner Done closed while a pre-admission-close retain was in flight")
	default:
	}

	close(owner.resume)
	select {
	case got := <-result:
		if !errors.Is(got.err, ErrObjectReferenceOwnerClosed) {
			t.Fatalf("CloneOwnedObjectReferencesFor error = %v, want ErrObjectReferenceOwnerClosed", got.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight retain did not complete")
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("owner token status after rejected in-flight retain = (closed %v, active %d), want (true, 0)", closed, active)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("owner Done did not close after the rejected lease was rolled back")
	}
	if owner.closes != 1 {
		t.Fatalf("late acquired lease Close calls = %d, want 1", owner.closes)
	}
}

// Source: object_reference_owner_pending_cleanup_registry_test.go
type ownerRegistryRetryLease struct {
	mu      sync.Mutex
	calls   int
	entered chan struct{}
	resume  chan struct{}
}

func (lease *ownerRegistryRetryLease) Close() error {
	lease.mu.Lock()
	lease.calls++
	call := lease.calls
	lease.mu.Unlock()
	switch call {
	case 1:
		return errors.New("initial rollback release failure")
	case 2:
		close(lease.entered)
		<-lease.resume
		return nil
	default:
		return errors.New("unexpected duplicate release")
	}
}

type ownerRegistryRetrySource struct {
	lease *ownerRegistryRetryLease
}

func (source *ownerRegistryRetrySource) RetainObjectReference() (ObjectReferenceLease, error) {
	return source.lease, errors.New("injected retain failure")
}

func (lease *ownerRegistryRetryLease) callCount() int {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	return lease.calls
}

func TestOwnerTokenPendingCleanupRegistryPreservesInFlightRetry(t *testing.T) {
	lease := &ownerRegistryRetryLease{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&ownerRegistryRetrySource{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want pending cleanup", cloneErr)
	}

	owner := NewObjectReferenceOwnerToken()
	owner.registerPendingCleanup(pending)
	if handles, refs := owner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("initial pending status = (%d,%d), want (1,1)", handles, refs)
	}

	retryDone := make(chan error, 1)
	go func() { retryDone <- pending.Retry() }()
	<-lease.entered

	if handles, refs := owner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("in-flight pending status = (%d,%d), want (1,1)", handles, refs)
	}
	if removed := owner.PruneCompletedPendingCleanups(); removed != 0 {
		t.Fatalf("PruneCompletedPendingCleanups removed %d in-flight handle(s), want 0", removed)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("registry after in-flight prune = (%d,%d), want (1,1)", handles, refs)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("Release calls while retry is blocked = %d, want 2", got)
	}

	close(lease.resume)
	if err := <-retryDone; err != nil {
		t.Fatalf("pending retry: %v", err)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("completed pending status = (%d,%d), want (0,0)", handles, refs)
	}
	// Retry completion notifies every registered owner, so the handle is
	// already pruned when the pass returns and a later prune is a no-op.
	if removed := owner.PruneCompletedPendingCleanups(); removed != 0 {
		t.Fatalf("completed prune removed %d already-notified handle(s), want 0", removed)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("final Release calls = %d, want exactly 2", got)
	}
}

func TestOwnerTokenPendingCleanupRegistryConcurrentObservationDuringRetry(t *testing.T) {
	lease := &ownerRegistryRetryLease{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&ownerRegistryRetrySource{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want pending cleanup", cloneErr)
	}

	owner := NewObjectReferenceOwnerToken()
	owner.registerPendingCleanup(pending)
	retryDone := make(chan error, 1)
	go func() { retryDone <- pending.Retry() }()
	<-lease.entered

	const workers = 16
	const observations = 64
	var wait sync.WaitGroup
	errs := make(chan error, workers)
	wait.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func() {
			defer wait.Done()
			for i := 0; i < observations; i++ {
				handles, refs := owner.PendingCleanupStatus()
				if handles != 1 || refs != 1 {
					errs <- errors.New("in-flight cleanup disappeared from registry diagnostics")
					return
				}
				if removed := owner.PruneCompletedPendingCleanups(); removed != 0 {
					errs <- errors.New("pruning removed an in-flight cleanup handle")
					return
				}
			}
		}()
	}
	wait.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("Release calls while concurrent observations ran = %d, want 2", got)
	}

	close(lease.resume)
	if err := <-retryDone; err != nil {
		t.Fatalf("pending retry: %v", err)
	}
	if removed := owner.PruneCompletedPendingCleanups(); removed != 0 {
		t.Fatalf("completed prune removed %d already-notified handles, want 0", removed)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("final pending status = (%d,%d), want (0,0)", handles, refs)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("final Release calls = %d, want exactly 2", got)
	}
}

func TestOwnerTokenConcurrentRetryDoesNotDoubleReleasePendingCleanup(t *testing.T) {
	lease := &ownerRegistryRetryLease{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&ownerRegistryRetrySource{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want pending cleanup", cloneErr)
	}

	owner := NewObjectReferenceOwnerToken()
	owner.registerPendingCleanup(pending)
	owner.CloseAdmission()
	closed, active := owner.Status()
	if !closed || active != 0 {
		t.Fatalf("owner status before retry = closed:%v active:%d, want true/0", closed, active)
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- owner.RetryPendingCleanups() }()
	<-lease.entered

	secondErr := owner.RetryPendingCleanups()
	if !errors.Is(secondErr, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("concurrent RetryPendingCleanups error = %v, want ErrObjectReferenceReleaseInProgress", secondErr)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("Release calls while first retry is blocked = %d, want exactly 2", got)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("registry during concurrent retry = (%d,%d), want (1,1)", handles, refs)
	}

	close(lease.resume)
	if err := <-firstDone; err != nil {
		t.Fatalf("first RetryPendingCleanups: %v", err)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("registry after retry = (%d,%d), want (0,0)", handles, refs)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("final Release calls = %d, want exactly 2", got)
	}
}


func TestOwnerTokenConcurrentRetryPreservesPendingCleanupBatchOrder(t *testing.T) {
	firstLease := &ownerRegistryRetryLease{entered: make(chan struct{}), resume: make(chan struct{})}
	secondLease := &ownerRegistryRetryLease{entered: make(chan struct{}), resume: make(chan struct{})}
	_, firstErr := CloneOwnedObjectReferences(ObjectValue(&ownerRegistryRetrySource{lease: firstLease}))
	_, secondErr := CloneOwnedObjectReferences(ObjectValue(&ownerRegistryRetrySource{lease: secondLease}))
	var firstPending, secondPending *PendingObjectReferenceCleanup
	if !errors.As(firstErr, &firstPending) || firstPending == nil {
		t.Fatalf("first clone error = %v, want pending cleanup", firstErr)
	}
	if !errors.As(secondErr, &secondPending) || secondPending == nil {
		t.Fatalf("second clone error = %v, want pending cleanup", secondErr)
	}

	owner := NewObjectReferenceOwnerToken()
	owner.registerPendingCleanup(firstPending)
	owner.registerPendingCleanup(secondPending)
	owner.CloseAdmission()

	firstDone := make(chan error, 1)
	go func() { firstDone <- owner.RetryPendingCleanups() }()
	<-firstLease.entered

	if err := owner.RetryPendingCleanups(); !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("overlapping batch retry error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}
	if got := firstLease.callCount(); got != 2 {
		t.Fatalf("first lease calls while blocked = %d, want 2", got)
	}
	if got := secondLease.callCount(); got != 1 {
		t.Fatalf("second lease calls before first batch advances = %d, want only initial failed release (1)", got)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 2 || refs != 2 {
		t.Fatalf("pending registry during first handle retry = (%d,%d), want (2,2)", handles, refs)
	}

	close(firstLease.resume)
	// The serialized batch advances to the second handle as soon as the first
	// release returns, so its gate must be opened before awaiting the batch.
	<-secondLease.entered
	close(secondLease.resume)
	if err := <-firstDone; err != nil {
		t.Fatalf("serialized batch retry: %v", err)
	}
	if got := secondLease.callCount(); got != 2 {
		t.Fatalf("second lease calls after first handle completes = %d, want 2", got)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("pending registry after batch = (%d,%d), want (0,0)", handles, refs)
	}
}


type ownerRegistryCallbackLease struct {
	mu sync.Mutex
	calls int
	onRetry func() error
}

func (lease *ownerRegistryCallbackLease) Close() error {
	lease.mu.Lock()
	lease.calls++
	call := lease.calls
	lease.mu.Unlock()
	if call == 1 {
		return errors.New("initial rollback release failure")
	}
	if call == 2 && lease.onRetry != nil {
		return lease.onRetry()
	}
	return nil
}

func TestOwnerTokenRetryRetainsCleanupRegisteredReentrantlyDuringBatch(t *testing.T) {
	var secondPending *PendingObjectReferenceCleanup
	secondLease := &ownerRegistryCallbackLease{}
	// Build the second pending handle with an independent callback lease so
	// its first failed rollback is retained before the owner starts closing.
	secondSource := &ownerRegistryCallbackSource{lease: secondLease}
	_, secondErr := CloneOwnedObjectReferences(ObjectValue(secondSource))
	if !errors.As(secondErr, &secondPending) || secondPending == nil {
		t.Fatalf("second clone error = %v, want pending cleanup", secondErr)
	}

	owner := NewObjectReferenceOwnerToken()
	firstLease := &ownerRegistryCallbackLease{}
	firstLease.onRetry = func() error {
		owner.registerPendingCleanup(secondPending)
		return nil
	}
	_, firstErr := CloneOwnedObjectReferences(ObjectValue(&ownerRegistryCallbackSource{lease: firstLease}))
	var firstPending *PendingObjectReferenceCleanup
	if !errors.As(firstErr, &firstPending) || firstPending == nil {
		t.Fatalf("first clone error = %v, want pending cleanup", firstErr)
	}
	owner.registerPendingCleanup(firstPending)
	owner.CloseAdmission()

	if err := owner.RetryPendingCleanups(); err != nil {
		t.Fatalf("first retry batch: %v", err)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("registry after reentrant registration = (%d,%d), want (1,1)", handles, refs)
	}
	if _, _, complete := secondPending.Status(); complete {
		t.Fatal("reentrantly registered cleanup was incorrectly consumed by the detached batch")
	}
	if err := owner.RetryPendingCleanups(); err != nil {
		t.Fatalf("second retry batch: %v", err)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("registry after second batch = (%d,%d), want (0,0)", handles, refs)
	}
}

type ownerRegistryCallbackSource struct {
	lease *ownerRegistryCallbackLease
}

func (source *ownerRegistryCallbackSource) RetainObjectReference() (ObjectReferenceLease, error) {
	return source.lease, errors.New("injected retain failure")
}


func TestOwnerTokenRetryPendingCleanupsRestoresBatchAdmissionAfterPanic(t *testing.T) {
	lease := &panicRetryCleanupLease{}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&panicRetryCleanupOwner{lease: lease, failRetain: true}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want pending cleanup", cloneErr)
	}

	owner := NewObjectReferenceOwnerToken()
	owner.registerPendingCleanup(pending)
	owner.CloseAdmission()

	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_ = owner.RetryPendingCleanups()
	}()
	if !panicked {
		t.Fatal("RetryPendingCleanups did not propagate the injected Release panic")
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("registry after retry panic = (%d,%d), want (1,1)", handles, refs)
	}
	if _, _, complete := pending.Status(); complete {
		t.Fatal("pending cleanup completed after its Release callback panicked")
	}

	// The deferred batch-claim release must run even on panic; otherwise this
	// second call would be rejected forever as an overlapping retry.
	if err := owner.RetryPendingCleanups(); err != nil {
		t.Fatalf("RetryPendingCleanups after panic: %v", err)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("registry after successful retry = (%d,%d), want (0,0)", handles, refs)
	}
	if lease.calls != 3 {
		t.Fatalf("Release calls = %d, want 3 (initial failure, panic, success)", lease.calls)
	}
}


func TestOwnerTokenPendingCleanupRegistryDeduplicatesConcurrentRegistrationAfterAdmissionClose(t *testing.T) {
	lease := &ownerRegistryRetryLease{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&ownerRegistryRetrySource{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want pending cleanup", cloneErr)
	}

	owner := NewObjectReferenceOwnerToken()
	owner.CloseAdmission()

	const registrars = 64
	var wait sync.WaitGroup
	wait.Add(registrars)
	for i := 0; i < registrars; i++ {
		go func() {
			defer wait.Done()
			owner.registerPendingCleanup(pending)
		}()
	}
	wait.Wait()

	if handles, refs := owner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("registry after concurrent duplicate registration = (%d,%d), want (1,1)", handles, refs)
	}
	close(lease.resume)
	if err := owner.RetryPendingCleanups(); err != nil {
		t.Fatalf("RetryPendingCleanups after concurrent registration: %v", err)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("registry after retry = (%d,%d), want (0,0)", handles, refs)
	}
	if got := lease.callCount(); got != 2 {
		t.Fatalf("Release calls = %d, want initial failure plus one retry", got)
	}
}

// Source: object_reference_owner_pending_rollback_registration_test.go
var errOwnerRollbackLeaseFirstRelease = errors.New("injected first rollback Release failure")

type ownerPendingRollbackLease struct {
	entered chan struct{}
	resume  chan struct{}
	calls   int
}

type ownerPendingRollbackSource struct {
	lease *ownerPendingRollbackLease
}

func (source *ownerPendingRollbackSource) RetainObjectReferenceFor(*ObjectReferenceOwnerToken) (ObjectReferenceLease, error) {
	return source.lease, nil
}

func (lease *ownerPendingRollbackLease) Close() error {
	lease.calls++
	if lease.calls == 1 {
		close(lease.entered)
		<-lease.resume
		return errOwnerRollbackLeaseFirstRelease
	}
	return nil
}

func TestOwnerAcquisitionsDoneWaitsForPendingRollbackRegistration(t *testing.T) {
	token := NewObjectReferenceOwnerToken()
	lease := &ownerPendingRollbackLease{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	panicEntered := make(chan struct{})
	value := Array([]Variant{
		ObjectValue(&ownerPendingRollbackSource{lease: lease}),
		ObjectValue(&ownerCloneRollbackPanicObject{entered: panicEntered}),
	})

	acquisitionsDone := token.AcquisitionsDone()
	done := token.Done()
	cloneDone := make(chan any, 1)
	go func() {
		defer func() { cloneDone <- recover() }()
		_, _ = CloneOwnedObjectReferencesFor(value, token)
	}()

	select {
	case <-panicEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("later object clone did not reach the injected panic")
	}
	select {
	case <-lease.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("rollback did not enter the first Release callback")
	}

	if outstanding := token.CloseAdmission(); outstanding != 1 {
		t.Fatalf("CloseAdmission outstanding = %d, want one rollback-held lease", outstanding)
	}
	select {
	case <-acquisitionsDone:
		t.Fatal("AcquisitionsDone closed before failed rollback cleanup was registered")
	default:
	}
	select {
	case <-done:
		t.Fatal("Done closed while rollback Release was still in progress")
	default:
	}

	close(lease.resume)
	select {
	case recovered := <-cloneDone:
		if err, ok := recovered.(error); !ok || !errors.Is(err, errOwnerCloneRollbackPanic) || !errors.Is(err, errOwnerRollbackLeaseFirstRelease) {
			t.Fatalf("clone panic = %v, want both original clone panic and rollback Release failure", recovered)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("clone transaction did not finish after rollback Release resumed")
	}

	select {
	case <-acquisitionsDone:
	case <-time.After(2 * time.Second):
		t.Fatal("AcquisitionsDone did not close after pending cleanup registration")
	}
	if handles, refs := token.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("pending cleanup after acquisition drain = (%d,%d), want (1,1)", handles, refs)
	}
	select {
	case <-done:
		t.Fatal("Done closed while failed rollback cleanup remained pending")
	default:
	}

	if err := token.RetryPendingCleanups(); err != nil {
		t.Fatalf("RetryPendingCleanups: %v", err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Done did not close after pending rollback cleanup succeeded")
	}
	if handles, refs := token.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("pending cleanup after retry = (%d,%d), want (0,0)", handles, refs)
	}
	if lease.calls != 2 {
		t.Fatalf("rollback Release calls = %d, want exactly 2", lease.calls)
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("final owner status = (closed %v, active %d), want (true, 0)", closed, active)
	}
}

// Source: object_reference_owner_test.go
type ownerTokenTestState struct {
	retains       int
	closes        int
	fail          bool
	panicNil      bool
	retainedToken *ObjectReferenceOwnerToken
}

type ownerTokenTestOwner struct {
	state *ownerTokenTestState
}

type ownerTokenTestLease struct {
	state *ownerTokenTestState
}

func (owner *ownerTokenTestOwner) RetainObjectReferenceFor(token *ObjectReferenceOwnerToken) (ObjectReferenceLease, error) {
	owner.state.retains++
	owner.state.retainedToken = token
	return &ownerTokenTestLease{state: owner.state}, nil
}

func (lease *ownerTokenTestLease) Close() error {
	lease.state.closes++
	if lease.state.panicNil {
		lease.state.panicNil = false
		panic(nil)
	}
	if lease.state.fail {
		lease.state.fail = false
		return errors.New("injected release failure")
	}
	return nil
}

func TestCloneOwnedObjectReferencesForTracksOwnerLeases(t *testing.T) {
	state := &ownerTokenTestState{}
	owner := &ownerTokenTestOwner{state: state}
	token := NewObjectReferenceOwnerToken()

	cloned, err := CloneOwnedObjectReferencesFor(Array([]Variant{ObjectValue(owner)}), token)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferencesFor: %v", err)
	}
	if state.retainedToken != token {
		t.Fatalf("RetainObjectReferenceFor received token %p, want receiving token %p", state.retainedToken, token)
	}
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("token status = (closed %v, active %d), want (false, 1)", closed, active)
	}
	if pending := token.CloseAdmission(); pending != 1 {
		t.Fatalf("CloseAdmission pending = %d, want 1", pending)
	}
	if _, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token); !errors.Is(err, ErrObjectReferenceOwnerClosed) {
		t.Fatalf("clone after admission close error = %v, want ErrObjectReferenceOwnerClosed", err)
	}
	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("CloseOwnedObjectReferences: %v", err)
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("final token status = (closed %v, active %d), want (true, 0)", closed, active)
	}
	if _, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token); !errors.Is(err, ErrObjectReferenceOwnerClosed) {
		t.Fatalf("clone after owner fully drained error = %v, want ErrObjectReferenceOwnerClosed", err)
	}
	if state.retains != 2 || state.closes != 2 {
		t.Fatalf("retain/close calls = %d/%d, want 2/2 (the rejected acquisition must roll back, and a drained owner must not call Host)", state.retains, state.closes)
	}
}

func TestOwnerTokenLeaseReleaseFailureRemainsRetryable(t *testing.T) {
	state := &ownerTokenTestState{fail: true}
	owner := &ownerTokenTestOwner{state: state}
	token := NewObjectReferenceOwnerToken()

	cloned, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferencesFor: %v", err)
	}
	if err := CloseOwnedObjectReferences(cloned); err == nil {
		t.Fatal("first close succeeded; want injected failure")
	}
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("status after failed release = (closed %v, active %d), want (false, 1)", closed, active)
	}
	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("retry CloseOwnedObjectReferences: %v", err)
	}
	if closed, active := token.Status(); closed || active != 0 {
		t.Fatalf("status after retry = (closed %v, active %d), want (false, 0)", closed, active)
	}
	if state.closes != 2 {
		t.Fatalf("close calls = %d, want 2", state.closes)
	}
}

func TestOwnerTokenCloseAdmissionIsIdempotent(t *testing.T) {
	token := NewObjectReferenceOwnerToken()
	if pending := token.CloseAdmission(); pending != 0 {
		t.Fatalf("first CloseAdmission = %d, want 0", pending)
	}
	if pending := token.CloseAdmission(); pending != 0 {
		t.Fatalf("second CloseAdmission = %d, want 0", pending)
	}
	if _, err := CloneOwnedObjectReferencesFor(Empty(), token); err != nil {
		t.Fatalf("scalar clone should not acquire an object lease: %v", err)
	}
}


type blockingOwnerTokenTestOwner struct {
	entered chan struct{}
	resume  chan struct{}
	closes  int
}

func (owner *blockingOwnerTokenTestOwner) RetainObjectReferenceFor(*ObjectReferenceOwnerToken) (ObjectReferenceLease, error) {
	close(owner.entered)
	<-owner.resume
	return &blockingOwnerTokenTestLease{owner: owner}, nil
}

type blockingOwnerTokenTestLease struct {
	owner *blockingOwnerTokenTestOwner
}

func (lease *blockingOwnerTokenTestLease) Close() error {
	lease.owner.closes++
	return nil
}

func TestCloneOwnedObjectReferencesForRollsBackLeaseWhenAdmissionClosesDuringRetain(t *testing.T) {
	owner := &blockingOwnerTokenTestOwner{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	token := NewObjectReferenceOwnerToken()
	result := make(chan error, 1)
	go func() {
		_, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token)
		result <- err
	}()

	<-owner.entered
	acquisitionsDone := token.AcquisitionsDone()
	if err := token.RetryPendingCleanups(); !errors.Is(err, ErrObjectReferenceAcquisitionsInProgress) {
		t.Fatalf("RetryPendingCleanups before admission close = %v, want acquisitions-in-progress error", err)
	}
	if pending := token.CloseAdmission(); pending != 1 {
		t.Fatalf("CloseAdmission while retain callback is blocked = %d, want 1 in-flight acquisition", pending)
	}
	select {
	case <-acquisitionsDone:
		t.Fatal("AcquisitionsDone closed while Retain callback was still in flight")
	default:
	}
	if err := token.RetryPendingCleanups(); !errors.Is(err, ErrObjectReferenceAcquisitionsInProgress) {
		t.Fatalf("RetryPendingCleanups during in-flight Retain = %v, want acquisitions-in-progress error", err)
	}
	close(owner.resume)

	if err := <-result; !errors.Is(err, ErrObjectReferenceOwnerClosed) {
		t.Fatalf("clone error = %v, want ErrObjectReferenceOwnerClosed", err)
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("token status after rollback = (closed %v, active %d), want (true, 0)", closed, active)
	}
	select {
	case <-acquisitionsDone:
	default:
		t.Fatal("AcquisitionsDone remained open after in-flight Retain completed")
	}
	if owner.closes != 1 {
		t.Fatalf("rejected lease close calls = %d, want 1", owner.closes)
	}
}


func TestObjectReferenceOwnerDoneWaitsForEveryLease(t *testing.T) {
	state := &ownerTokenTestState{}
	owner := &ownerTokenTestOwner{state: state}
	token := NewObjectReferenceOwnerToken()

	first, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token)
	if err != nil {
		t.Fatalf("first clone: %v", err)
	}
	second, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token)
	if err != nil {
		t.Fatalf("second clone: %v", err)
	}
	done := token.Done()
	if pending := token.CloseAdmission(); pending != 2 {
		t.Fatalf("CloseAdmission pending = %d, want 2", pending)
	}
	select {
	case <-done:
		t.Fatal("Done closed while owner leases were still active")
	default:
	}

	if err := CloseOwnedObjectReferences(first); err != nil {
		t.Fatalf("close first lease: %v", err)
	}
	select {
	case <-done:
		t.Fatal("Done closed while the second owner lease was still active")
	default:
	}
	if err := CloseOwnedObjectReferences(second); err != nil {
		t.Fatalf("close second lease: %v", err)
	}
	select {
	case <-done:
	default:
		t.Fatal("Done did not close after admission was closed and all leases were released")
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("final status = (closed %v, active %d), want (true, 0)", closed, active)
	}
}

func TestObjectReferenceOwnerDoneRemainsOpenAfterReleaseFailure(t *testing.T) {
	state := &ownerTokenTestState{fail: true}
	owner := &ownerTokenTestOwner{state: state}
	token := NewObjectReferenceOwnerToken()
	cloned, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token)
	if err != nil {
		t.Fatalf("clone: %v", err)
	}
	done := token.Done()
	if pending := token.CloseAdmission(); pending != 1 {
		t.Fatalf("CloseAdmission pending = %d, want 1", pending)
	}
	if err := CloseOwnedObjectReferences(cloned); err == nil {
		t.Fatal("first close succeeded; want injected release failure")
	}
	select {
	case <-done:
		t.Fatal("Done closed after a failed lease release")
	default:
	}
	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("retry close: %v", err)
	}
	select {
	case <-done:
	default:
		t.Fatal("Done did not close after successful retry")
	}
}

func TestZeroValueObjectReferenceOwnerTokenSupportsDrainLifecycle(t *testing.T) {
	var token ObjectReferenceOwnerToken
	done := token.Done()
	if done == nil {
		t.Fatal("Done returned a nil channel for a zero-value token")
	}
	if done != token.Done() {
		t.Fatal("Done returned different channels for the same token")
	}
	state := &ownerTokenTestState{}
	owner := &ownerTokenTestOwner{state: state}
	cloned, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), &token)
	if err != nil {
		t.Fatalf("clone with zero-value token: %v", err)
	}
	if pending := token.CloseAdmission(); pending != 1 {
		t.Fatalf("CloseAdmission pending = %d, want 1", pending)
	}
	select {
	case <-done:
		t.Fatal("Done closed before the registered lease was released")
	default:
	}
	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("close owned reference: %v", err)
	}
	select {
	case <-done:
	default:
		t.Fatal("Done did not close after the zero-value token drained")
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("final status = (closed %v, active %d), want (true, 0)", closed, active)
	}
}

func TestZeroValueObjectReferenceOwnerDoneIsStableUnderConcurrentInitialization(t *testing.T) {
	var token ObjectReferenceOwnerToken
	const workers = 32
	channels := make(chan (<-chan struct{}), workers)
	var wait sync.WaitGroup
	wait.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wait.Done()
			channels <- token.Done()
			token.CloseAdmission()
		}()
	}
	wait.Wait()
	close(channels)
	var first <-chan struct{}
	for done := range channels {
		if done == nil {
			t.Fatal("concurrent Done returned a nil channel")
		}
		if first == nil {
			first = done
		} else if done != first {
			t.Fatal("concurrent Done calls returned different channels")
		}
	}
	select {
	case <-first:
	default:
		t.Fatal("zero-value token drain notification remained open after concurrent CloseAdmission")
	}
}

func TestOwnerTokenLeaseRestoresRetryabilityAfterNilPanic(t *testing.T) {
	state := &ownerTokenTestState{panicNil: true}
	owner := &ownerTokenTestOwner{state: state}
	token := NewObjectReferenceOwnerToken()

	cloned, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferencesFor: %v", err)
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
		_ = CloseOwnedObjectReferences(cloned)
		completed = true
	}()
	if !didPanic {
		t.Fatal("first CloseOwnedObjectReferences did not propagate panic(nil)")
	}
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("token status after panic = (closed %v, active %d), want (false, 1)", closed, active)
	}

	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("retry CloseOwnedObjectReferences: %v", err)
	}
	if closed, active := token.Status(); closed || active != 0 {
		t.Fatalf("token status after retry = (closed %v, active %d), want (false, 0)", closed, active)
	}
	if state.closes != 2 {
		t.Fatalf("underlying Close attempts = %d, want 2", state.closes)
	}
}

func TestCloneOwnedObjectReferencesForPropagatesOneOwnerAcrossNestedVariantTree(t *testing.T) {
	firstState := &ownerTokenTestState{}
	secondState := &ownerTokenTestState{}
	firstOwner := &ownerTokenTestOwner{state: firstState}
	secondOwner := &ownerTokenTestOwner{state: secondState}
	token := NewObjectReferenceOwnerToken()

	value := Array([]Variant{
		ObjectValue(firstOwner),
		Array([]Variant{
			Empty(),
			ObjectValue(secondOwner),
		}),
	})
	cloned, err := CloneOwnedObjectReferencesFor(value, token)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferencesFor nested tree: %v", err)
	}
	if firstState.retainedToken != token {
		t.Fatalf("first nested owner received token %p, want %p", firstState.retainedToken, token)
	}
	if secondState.retainedToken != token {
		t.Fatalf("second nested owner received token %p, want %p", secondState.retainedToken, token)
	}
	if closed, active := token.Status(); closed || active != 2 {
		t.Fatalf("token status after nested clone = (closed %v, active %d), want (false, 2)", closed, active)
	}

	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("CloseOwnedObjectReferences nested tree: %v", err)
	}
	if firstState.closes != 1 || secondState.closes != 1 {
		t.Fatalf("nested owner close calls = %d/%d, want 1/1", firstState.closes, secondState.closes)
	}
	if closed, active := token.Status(); closed || active != 0 {
		t.Fatalf("token status after nested release = (closed %v, active %d), want (false, 0)", closed, active)
	}
}

func TestNestedCloneRollsBackEarlierLeasesWhenOwnerAdmissionCloses(t *testing.T) {
	firstState := &ownerTokenTestState{}
	firstOwner := &ownerTokenTestOwner{state: firstState}
	secondOwner := &blockingOwnerTokenTestOwner{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	token := NewObjectReferenceOwnerToken()
	value := Array([]Variant{
		ObjectValue(firstOwner),
		Array([]Variant{ObjectValue(secondOwner)}),
	})

	result := make(chan error, 1)
	go func() {
		_, err := CloneOwnedObjectReferencesFor(value, token)
		result <- err
	}()

	<-secondOwner.entered
	if pending := token.CloseAdmission(); pending != 2 {
		t.Fatalf("CloseAdmission during second nested retain = %d, want 2 (one acquired lease and one in-flight reservation)", pending)
	}
	close(secondOwner.resume)

	if err := <-result; !errors.Is(err, ErrObjectReferenceOwnerClosed) {
		t.Fatalf("nested clone error = %v, want ErrObjectReferenceOwnerClosed", err)
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("token status after nested rollback = (closed %v, active %d), want (true, 0)", closed, active)
	}
	if firstState.closes != 1 {
		t.Fatalf("earlier nested lease close calls = %d, want 1", firstState.closes)
	}
	if secondOwner.closes != 1 {
		t.Fatalf("rejected in-flight lease close calls = %d, want 1", secondOwner.closes)
	}
}

func TestCloneOwnedObjectReferencesForPropagatesOwnerAcrossNestedUDTFields(t *testing.T) {
	firstState := &ownerTokenTestState{}
	secondState := &ownerTokenTestState{}
	thirdState := &ownerTokenTestState{}
	firstOwner := &ownerTokenTestOwner{state: firstState}
	secondOwner := &ownerTokenTestOwner{state: secondState}
	thirdOwner := &ownerTokenTestOwner{state: thirdState}
	token := NewObjectReferenceOwnerToken()

	value := UserDefinedValueWithIdentity("OuterRecord", "module.outer", map[string]Variant{
		"Direct": ObjectValue(firstOwner),
		"Nested": UserDefinedValueWithIdentity("InnerRecord", "module.inner", map[string]Variant{
			"Reference": ObjectValue(secondOwner),
		}),
		"Items": Array([]Variant{
			Empty(),
			ObjectValue(thirdOwner),
		}),
	})
	cloned, err := CloneOwnedObjectReferencesFor(value, token)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferencesFor nested UDT: %v", err)
	}
	for name, state := range map[string]*ownerTokenTestState{
		"direct field": firstState,
		"nested UDT field": secondState,
		"array field": thirdState,
	} {
		if state.retainedToken != token {
			t.Errorf("%s received owner token %p, want receiving token %p", name, state.retainedToken, token)
		}
		if state.retains != 1 {
			t.Errorf("%s retain calls = %d, want 1", name, state.retains)
		}
	}
	if closed, active := token.Status(); closed || active != 3 {
		t.Fatalf("token status after nested UDT clone = (closed %v, active %d), want (false, 3)", closed, active)
	}

	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("CloseOwnedObjectReferences nested UDT: %v", err)
	}
	for name, state := range map[string]*ownerTokenTestState{
		"direct field": firstState,
		"nested UDT field": secondState,
		"array field": thirdState,
	} {
		if state.closes != 1 {
			t.Errorf("%s release calls = %d, want 1", name, state.closes)
		}
	}
	if closed, active := token.Status(); closed || active != 0 {
		t.Fatalf("token status after nested UDT release = (closed %v, active %d), want (false, 0)", closed, active)
	}
}


func TestObjectReferenceOwnerAcquisitionsDoneDoesNotWaitForActiveLeases(t *testing.T) {
	state := &ownerTokenTestState{}
	owner := &ownerTokenTestOwner{state: state}
	token := NewObjectReferenceOwnerToken()
	cloned, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token)
	if err != nil {
		t.Fatalf("clone: %v", err)
	}

	acquisitionsDone := token.AcquisitionsDone()
	fullDone := token.Done()
	if pending := token.CloseAdmission(); pending != 1 {
		t.Fatalf("CloseAdmission pending = %d, want one active lease", pending)
	}
	select {
	case <-acquisitionsDone:
	default:
		t.Fatal("AcquisitionsDone did not close after admission closed with no in-flight Retain")
	}
	select {
	case <-fullDone:
		t.Fatal("Done closed while the ordinary owned lease was still active")
	default:
	}

	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("close cloned lease: %v", err)
	}
	select {
	case <-fullDone:
	default:
		t.Fatal("Done did not close after active lease release")
	}
}


func TestOwnerTokenPrunesCleanupCompletedByEnvironmentQueue(t *testing.T) {
	state := &ownerTokenTestState{}
	owner := &ownerTokenTestOwner{state: state}
	token := NewObjectReferenceOwnerToken()
	cloned, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token)
	if err != nil {
		t.Fatalf("clone: %v", err)
	}
	cleanup := &PendingObjectReferenceCleanup{values: []Variant{cloned}}
	token.registerPendingCleanup(cleanup)
	if handles, references := token.PendingCleanupStatus(); handles != 1 || references != 1 {
		t.Fatalf("registered cleanup = (%d, %d), want (1, 1)", handles, references)
	}

	token.CloseAdmission()
	select {
	case <-token.AcquisitionsDone():
	default:
		t.Fatal("acquisitions did not drain after CloseAdmission")
	}
	// Environment.Close owns the ordered retry queue and may complete this
	// handle before asking the token to prune its diagnostic registry.
	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("external cleanup queue release: %v", err)
	}
	if removed := token.PruneCompletedPendingCleanups(); removed != 1 {
		t.Fatalf("pruned handles = %d, want 1", removed)
	}
	if handles, references := token.PendingCleanupStatus(); handles != 0 || references != 0 {
		t.Fatalf("pending cleanup after prune = (%d, %d), want (0, 0)", handles, references)
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("owner token did not drain after externally completed cleanup was pruned")
	}
	if state.closes != 1 {
		t.Fatalf("Host Release calls = %d, want 1", state.closes)
	}
}


func TestObjectReferenceOwnerAcquisitionsDoneWaitsForWholeCloneTransaction(t *testing.T) {
	token := NewObjectReferenceOwnerToken()
	if err := token.beginClone(); err != nil {
		t.Fatalf("begin clone transaction: %v", err)
	}
	acquisitionsDone := token.AcquisitionsDone()
	token.CloseAdmission()
	select {
	case <-acquisitionsDone:
		t.Fatal("AcquisitionsDone closed before the clone transaction registered its rollback outcome")
	default:
	}
	if err := token.RetryPendingCleanups(); !errors.Is(err, ErrObjectReferenceAcquisitionsInProgress) {
		t.Fatalf("RetryPendingCleanups during clone transaction = %v, want acquisitions-in-progress error", err)
	}

	token.endClone()
	select {
	case <-acquisitionsDone:
	default:
		t.Fatal("AcquisitionsDone remained open after clone transaction completed")
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("Done remained open after transaction and lease counts drained")
	}
}


func TestOwnerTokenDoneWaitsForRegisteredPendingCleanupRetry(t *testing.T) {
	state := &ownerTokenTestState{fail: true}
	owner := &ownerTokenTestOwner{state: state}
	token := NewObjectReferenceOwnerToken()

	cloned, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token)
	if err != nil {
		t.Fatalf("clone owner-aware reference: %v", err)
	}
	pending := &PendingObjectReferenceCleanup{values: []Variant{cloned}}
	token.registerPendingCleanup(pending)
	done := token.Done()
	if remaining := token.CloseAdmission(); remaining != 1 {
		t.Fatalf("CloseAdmission outstanding = %d, want 1", remaining)
	}
	select {
	case <-token.AcquisitionsDone():
	default:
		t.Fatal("AcquisitionsDone remained open after clone admission drained")
	}

	if err := token.RetryPendingCleanups(); err == nil {
		t.Fatal("first pending cleanup retry succeeded; want injected Release failure")
	}
	if handles, refs := token.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("pending registry after failed retry = (%d,%d), want (1,1)", handles, refs)
	}
	select {
	case <-done:
		t.Fatal("Done closed while a registered pending cleanup still owned a lease")
	default:
	}

	if err := token.RetryPendingCleanups(); err != nil {
		t.Fatalf("pending cleanup retry: %v", err)
	}
	if handles, refs := token.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("pending registry after successful retry = (%d,%d), want (0,0)", handles, refs)
	}
	select {
	case <-done:
	default:
		t.Fatal("Done remained open after registered pending cleanup released its final lease")
	}
	if state.closes != 2 {
		t.Fatalf("Host Release calls = %d, want 2", state.closes)
	}
}


type concurrentOwnerAdmissionState struct {
	retains atomic.Int64
	closes atomic.Int64
}

type concurrentOwnerAdmissionObject struct {
	state *concurrentOwnerAdmissionState
}

type concurrentOwnerAdmissionLease struct {
	state *concurrentOwnerAdmissionState
}

func (o *concurrentOwnerAdmissionObject) RetainObjectReferenceFor(*ObjectReferenceOwnerToken) (ObjectReferenceLease, error) {
	o.state.retains.Add(1)
	return &concurrentOwnerAdmissionLease{state: o.state}, nil
}

func (lease *concurrentOwnerAdmissionLease) Close() error {
	lease.state.closes.Add(1)
	return nil
}

func TestObjectReferenceOwnerConcurrentCloneAdmissionCloseDrainsEveryLease(t *testing.T) {
	for iteration := 0; iteration < 100; iteration++ {
		const workers = 64
		state := &concurrentOwnerAdmissionState{}
		object := &concurrentOwnerAdmissionObject{state: state}
		owner := NewObjectReferenceOwnerToken()
		start := make(chan struct{})
		results := make(chan error, workers)
		var wait sync.WaitGroup
		wait.Add(workers)
		for i := 0; i < workers; i++ {
			go func() {
				defer wait.Done()
				<-start
				cloned, err := CloneOwnedObjectReferencesFor(ObjectValue(object), owner)
				if err != nil {
					results <- err
					return
				}
				results <- CloseOwnedObjectReferences(cloned)
			}()
		}
		close(start)
		// Closing admission races with the entire clone transaction, not only
		// the Host Retain callback. A clone admitted before this point must
		// either publish a releasable value or finish rollback before Done.
		owner.CloseAdmission()
		wait.Wait()
		close(results)
		for err := range results {
			if err != nil && !errors.Is(err, ErrObjectReferenceOwnerClosed) {
				t.Fatalf("iteration %d: clone/release error = %v, want nil or owner-closed", iteration, err)
			}
		}
		select {
		case <-owner.AcquisitionsDone():
		default:
			t.Fatalf("iteration %d: AcquisitionsDone remained open after all workers returned", iteration)
		}
		select {
		case <-owner.Done():
		default:
			t.Fatalf("iteration %d: Done remained open after all accepted leases were released", iteration)
		}
		if closed, outstanding := owner.Status(); !closed || outstanding != 0 {
			t.Fatalf("iteration %d: owner status = (%v,%d), want (true,0)", iteration, closed, outstanding)
		}
		if retains, closes := state.retains.Load(), state.closes.Load(); retains != closes {
			t.Fatalf("iteration %d: underlying retain/release counts = %d/%d", iteration, retains, closes)
		}
	}
}



func TestObjectReferenceOwnerDoneWaitsForNonOwnerLeaseRollbackCleanup(t *testing.T) {
	partial := &panicPartialAutomationCloneResult{failuresRemaining: 2}
	token := NewObjectReferenceOwnerToken()
	_, cloneErr := CloneOwnedObjectReferencesFor(
		ObjectValue(&panicPartialAutomationCloneObject{clone: partial}),
		token,
	)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferencesFor error = nil, want partial Automation clone failure")
	}
	if handles, references := token.PendingCleanupStatus(); handles != 1 || references != 1 {
		t.Fatalf("registered rollback cleanup = (%d,%d), want (1,1)", handles, references)
	}
	if closed, outstanding := token.Status(); closed || outstanding != 0 {
		t.Fatalf("owner status before shutdown = (closed %t, outstanding %d), want (false,0)", closed, outstanding)
	}

	token.CloseAdmission()
	select {
	case <-token.AcquisitionsDone():
	default:
		t.Fatal("AcquisitionsDone remained open after clone rollback was registered")
	}
	done := token.Done()
	select {
	case <-done:
		t.Fatal("Done closed while a partial Automation clone still required rollback")
	default:
	}

	if err := token.RetryPendingCleanups(); err == nil {
		t.Fatal("first RetryPendingCleanups succeeded despite injected Release failure")
	}
	if handles, references := token.PendingCleanupStatus(); handles != 1 || references != 1 {
		t.Fatalf("rollback cleanup after failed retry = (%d,%d), want (1,1)", handles, references)
	}
	select {
	case <-done:
		t.Fatal("Done closed after failed rollback retry")
	default:
	}

	if err := token.RetryPendingCleanups(); err != nil {
		t.Fatalf("second RetryPendingCleanups: %v", err)
	}
	if handles, references := token.PendingCleanupStatus(); handles != 0 || references != 0 {
		t.Fatalf("rollback cleanup after success = (%d,%d), want (0,0)", handles, references)
	}
	select {
	case <-done:
	default:
		t.Fatal("Done remained open after the non-owner rollback cleanup completed")
	}
	if partial.closeCalls != 3 {
		t.Fatalf("partial Automation clone Close calls = %d, want 3", partial.closeCalls)
	}
}


func TestObjectReferenceOwnerDoneDrainsWhenHandedOffCleanupRetriesExternally(t *testing.T) {
	partial := &panicPartialAutomationCloneResult{failFirst: true}
	token := NewObjectReferenceOwnerToken()
	_, cloneErr := CloneOwnedObjectReferencesFor(
		ObjectValue(&panicPartialAutomationCloneObject{clone: partial}),
		token,
	)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferencesFor error = nil, want partial clone rollback failure")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error %v does not expose its pending cleanup handle", cloneErr)
	}
	if handles, references := token.PendingCleanupStatus(); handles != 1 || references == 0 {
		t.Fatalf("registered pending cleanup = (%d,%d), want one non-empty handle", handles, references)
	}

	token.CloseAdmission()
	select {
	case <-token.AcquisitionsDone():
	default:
		t.Fatal("AcquisitionsDone remained open after failed clone transaction")
	}
	done := token.Done()
	select {
	case <-done:
		t.Fatal("Done closed while handed-off rollback cleanup remained pending")
	default:
	}

	// Environment and Context teardown may own the retry queue after this
	// handle has been transferred. Completing the handle there must also
	// detach it from the original receiving Owner Token.
	if err := pending.Retry(); err != nil {
		t.Fatalf("external pending cleanup retry: %v", err)
	}
	if handles, references := token.PendingCleanupStatus(); handles != 0 || references != 0 {
		t.Fatalf("owner pending cleanup after external retry = (%d,%d), want (0,0)", handles, references)
	}
	select {
	case <-done:
	default:
		t.Fatal("Done remained open after externally retried cleanup completed")
	}
}


func TestPendingCleanupCompletionNotifiesEveryRegisteredOwner(t *testing.T) {
	partial := &panicPartialAutomationCloneResult{failuresRemaining: 2}
	firstOwner := NewObjectReferenceOwnerToken()
	_, cloneErr := CloneOwnedObjectReferencesFor(
		ObjectValue(&panicPartialAutomationCloneObject{clone: partial}),
		firstOwner,
	)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferencesFor error = nil, want partial rollback failure")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error %v does not expose pending cleanup", cloneErr)
	}

	secondOwner := NewObjectReferenceOwnerToken()
	secondOwner.registerPendingCleanup(pending)
	firstOwner.CloseAdmission()
	secondOwner.CloseAdmission()
	firstDone, secondDone := firstOwner.Done(), secondOwner.Done()
	for name, done := range map[string]<-chan struct{}{
		"first": firstDone,
		"second": secondDone,
	} {
		select {
		case <-done:
			t.Fatalf("%s Owner Token Done closed before shared cleanup", name)
		default:
		}
	}

	if err := pending.Retry(); err == nil {
		t.Fatal("first shared cleanup retry succeeded; want injected release failure")
	}
	for name, done := range map[string]<-chan struct{}{
		"first": firstDone,
		"second": secondDone,
	} {
		select {
		case <-done:
			t.Fatalf("%s Owner Token Done closed after failed shared cleanup retry", name)
		default:
		}
	}
	if handles, refs := firstOwner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("first owner pending status = (%d,%d), want (1,1)", handles, refs)
	}
	if handles, refs := secondOwner.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("second owner pending status = (%d,%d), want (1,1)", handles, refs)
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("second shared cleanup retry: %v", err)
	}
	for name, done := range map[string]<-chan struct{}{
		"first": firstDone,
		"second": secondDone,
	} {
		select {
		case <-done:
		default:
			t.Fatalf("%s Owner Token Done remained open after shared cleanup completed", name)
		}
	}
	if handles, refs := firstOwner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("first owner final pending status = (%d,%d), want (0,0)", handles, refs)
	}
	if handles, refs := secondOwner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("second owner final pending status = (%d,%d), want (0,0)", handles, refs)
	}
	if partial.closeCalls != 3 {
		t.Fatalf("partial clone Close calls = %d, want 3", partial.closeCalls)
	}
}

// Source: object_reference_reentrant_cleanup_test.go
type reentrantCleanupOwner struct {
	onClose func() error
}

type reentrantCleanupLease struct {
	onClose func() error
}

func (owner *reentrantCleanupOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return &reentrantCleanupLease{onClose: owner.onClose}, nil
}

func (lease *reentrantCleanupLease) Close() error {
	return lease.onClose()
}

func TestCloseOwnedObjectReferencesRejectsReentrantCloseAndMutation(t *testing.T) {
	array := Array([]Variant{Empty()})
	var nestedCloseErr, mutationErr error
	owner := &reentrantCleanupOwner{}
	owner.onClose = func() error {
		nestedCloseErr = CloseOwnedObjectReferences(array)
		mutationErr = array.SetArrayAt([]int64{0}, Integer(99))
		return nil
	}
	if err := array.SetArrayAt([]int64{0}, ObjectValue(owner)); err != nil {
		t.Fatalf("initialize array element: %v", err)
	}

	if err := CloseOwnedObjectReferences(array); err != nil {
		t.Fatalf("outer close: %v", err)
	}
	if !errors.Is(nestedCloseErr, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("reentrant Close error = %v, want ErrObjectReferenceReleaseInProgress", nestedCloseErr)
	}
	if !errors.Is(mutationErr, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("reentrant SetArrayAt error = %v, want ErrObjectReferenceReleaseInProgress", mutationErr)
	}
	if err := CloseOwnedObjectReferences(array); err != nil {
		t.Fatalf("idempotent close after reentrant callbacks: %v", err)
	}
}

// Source: pending_object_reference_cleanup_concurrency_test.go
type blockingPendingCleanupLease struct {
	mu       sync.Mutex
	calls    int
	entered  chan struct{}
	release  chan struct{}
}

func (lease *blockingPendingCleanupLease) Close() error {
	lease.mu.Lock()
	lease.calls++
	call := lease.calls
	lease.mu.Unlock()
	if call == 1 {
		return errors.New("initial rollback release failure")
	}
	if call == 2 {
		close(lease.entered)
		<-lease.release
	}
	return nil
}

type blockingPendingCleanupOwner struct {
	lease *blockingPendingCleanupLease
}

func (owner *blockingPendingCleanupOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return owner.lease, errors.New("injected retain failure")
}

func TestPendingObjectReferenceCleanupRejectsConcurrentRetryAndCompletesOnce(t *testing.T) {
	lease := &blockingPendingCleanupLease{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&blockingPendingCleanupOwner{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("CloneOwnedObjectReferences error = %T (%v), want pending cleanup", cloneErr, cloneErr)
	}

	if count, retrying, complete := pending.Status(); count != 1 || retrying || complete {
		t.Fatalf("initial Status = (%d, %t, %t), want (1, false, false)", count, retrying, complete)
	}

	firstDone := make(chan error, 1)
	go func() {
		firstDone <- pending.Retry()
	}()
	<-lease.entered
	if count, retrying, complete := pending.Status(); count != 1 || !retrying || complete {
		t.Fatalf("in-flight Status = (%d, %t, %t), want (1, true, false)", count, retrying, complete)
	}
	if got := pending.Error(); got != "pending cleanup for 1 acquired object reference(s) (retry in progress)" {
		t.Fatalf("Error during retry = %q, want explicit in-progress status", got)
	}

	if err := pending.Retry(); !errors.Is(err, ErrObjectReferenceReleaseInProgress) {
		t.Fatalf("concurrent Retry error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}
	lease.mu.Lock()
	callsDuringRetry := lease.calls
	lease.mu.Unlock()
	if callsDuringRetry != 2 {
		t.Fatalf("Release calls during active retry = %d, want 2", callsDuringRetry)
	}

	close(lease.release)
	if err := <-firstDone; err != nil {
		t.Fatalf("active Retry: %v", err)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("Retry after completion: %v", err)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("completed Status = (%d, %t, %t), want (0, false, true)", count, retrying, complete)
	}
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if lease.calls != 2 {
		t.Fatalf("Release calls after completed retry = %d, want exactly 2", lease.calls)
	}
}


func TestPendingCleanupRetryNotifiesOwnerRegisteredWhileRetryIsInFlight(t *testing.T) {
	lease := &blockingPendingCleanupLease{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&blockingPendingCleanupOwner{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error %v does not expose pending cleanup", cloneErr)
	}

	firstOwner := NewObjectReferenceOwnerToken()
	secondOwner := NewObjectReferenceOwnerToken()
	firstOwner.registerPendingCleanup(pending)
	secondOwner.registerPendingCleanup(pending)
	firstOwner.CloseAdmission()
	secondOwner.CloseAdmission()
	firstDone, secondDone := firstOwner.Done(), secondOwner.Done()

	retryResult := make(chan error, 1)
	go func() { retryResult <- pending.Retry() }()
	<-lease.entered

	// Register a third lifecycle owner after Retry detached the batch but
	// before it publishes completion. The in-flight count must keep this
	// registration visible to the completion notification.
	lateOwner := NewObjectReferenceOwnerToken()
	lateOwner.registerPendingCleanup(pending)
	lateOwner.CloseAdmission()
	lateDone := lateOwner.Done()
	for name, done := range map[string]<-chan struct{}{
		"first": firstDone, "second": secondDone, "late": lateDone,
	} {
		select {
		case <-done:
			t.Fatalf("%s Owner Token Done closed during active cleanup retry", name)
		default:
		}
	}

	close(lease.release)
	if err := <-retryResult; err != nil {
		t.Fatalf("pending cleanup retry: %v", err)
	}
	for name, done := range map[string]<-chan struct{}{
		"first": firstDone, "second": secondDone, "late": lateDone,
	} {
		select {
		case <-done:
		default:
			t.Fatalf("%s Owner Token Done remained open after shared cleanup completed", name)
		}
	}
	for name, owner := range map[string]*ObjectReferenceOwnerToken{
		"first": firstOwner, "second": secondOwner, "late": lateOwner,
	} {
		if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
			t.Fatalf("%s Owner Token pending status = (%d,%d), want (0,0)", name, handles, refs)
		}
	}
}


func TestOwnerTokenConcurrentPruneAndRetryPreservesDoneNotification(t *testing.T) {
	lease := &blockingPendingCleanupLease{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&blockingPendingCleanupOwner{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error %v does not expose pending cleanup", cloneErr)
	}

	owner := NewObjectReferenceOwnerToken()
	owner.registerPendingCleanup(pending)
	owner.CloseAdmission()
	done := owner.Done()

	retryResult := make(chan error, 1)
	go func() { retryResult <- pending.Retry() }()
	select {
	case <-lease.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup retry did not enter blocking Release callback")
	}

	pruneDone := make(chan struct{})
	go func() {
		defer close(pruneDone)
		for i := 0; i < 128; i++ {
			owner.PruneCompletedPendingCleanups()
		}
	}()
	select {
	case <-pruneDone:
	case <-time.After(2 * time.Second):
		t.Fatal("concurrent pending cleanup pruning did not finish")
	}
	select {
	case <-done:
		t.Fatal("Owner Token Done closed while cleanup Release was still blocked")
	default:
	}

	close(lease.release)
	select {
	case err := <-retryResult:
		if err != nil {
			t.Fatalf("pending cleanup retry: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pending cleanup retry did not finish")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Owner Token Done was lost during concurrent prune/retry")
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("final pending status = (%d,%d), want (0,0)", handles, refs)
	}
}


func TestPendingCleanupConcurrentOwnerRegistrationDrainsEveryToken(t *testing.T) {
	lease := &blockingPendingCleanupLease{entered: make(chan struct{}), release: make(chan struct{})}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&blockingPendingCleanupOwner{lease: lease}))
	if cloneErr == nil { t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback") }
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil { t.Fatalf("clone error %v does not expose pending cleanup", cloneErr) }

	const ownerCount = 32
	owners := make([]*ObjectReferenceOwnerToken, ownerCount)
	dones := make([]<-chan struct{}, ownerCount)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range owners {
		owners[i] = NewObjectReferenceOwnerToken()
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			owners[i].registerPendingCleanup(pending)
			owners[i].CloseAdmission()
			dones[i] = owners[i].Done()
		}(i)
	}
	close(start)
	wg.Wait()
	for i, done := range dones {
		select { case <-done: t.Fatalf("Owner Token %d drained before cleanup retry", i); default: }
	}

	retryResult := make(chan error, 1)
	go func() { retryResult <- pending.Retry() }()
	select { case <-lease.entered: case <-time.After(2*time.Second): t.Fatal("cleanup retry did not enter Release callback") }
	close(lease.release)
	select { case err := <-retryResult: if err != nil { t.Fatalf("pending cleanup retry: %v", err) }; case <-time.After(2*time.Second): t.Fatal("cleanup retry deadlocked") }
	for i, done := range dones {
		select { case <-done: case <-time.After(2*time.Second): t.Fatalf("Owner Token %d missed completion notification", i) }
		if handles, refs := owners[i].PendingCleanupStatus(); handles != 0 || refs != 0 { t.Fatalf("Owner Token %d pending status = (%d,%d), want (0,0)", i, handles, refs) }
	}
}

// Source: pending_object_reference_cleanup_panic_test.go
type failOnceCleanupLease struct {
	calls int
}

func (lease *failOnceCleanupLease) Close() error {
	lease.calls++
	if lease.calls == 1 {
		return errors.New("initial rollback release failure")
	}
	return nil
}

type failOnceCleanupOwner struct {
	lease *failOnceCleanupLease
}

func (owner *failOnceCleanupOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return owner.lease, nil
}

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
	lease      *panicRetryCleanupLease
	failRetain bool
}

func (o *panicRetryCleanupOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	if o.failRetain {
		return o.lease, errors.New("injected retain failure")
	}
	return o.lease, nil
}

func TestPendingObjectReferenceCleanupRetryRestoresBatchAfterPanic(t *testing.T) {
	lease := &panicRetryCleanupLease{}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&panicRetryCleanupOwner{lease: lease, failRetain: true}))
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
	if count, retrying, complete := pending.Status(); count != 3 || retrying || complete {
		t.Fatalf("post-panic Status = (%d,%t,%t), want (3,false,false): one lease closed before the panic", count, retrying, complete)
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
	if count, retrying, complete := pending.Status(); count != 2 || retrying || complete {
		t.Fatalf("post-panic Status = (%d,%t,%t), want (2,false,false): two nested leaves closed before the panic", count, retrying, complete)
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
	if count, retrying, complete := pending.Status(); count != 2 || retrying || complete {
		t.Fatalf("post-panic Status = (%d,%t,%t), want (2,false,false): three UDT leaves closed before the panic", count, retrying, complete)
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
	lease := &failOnceCleanupLease{}
	value := Array([]Variant{
		ObjectValue(&failOnceCleanupOwner{lease: lease}),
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
	leases := []*failOnceCleanupLease{{}, {}}
	nested := UserDefinedValueWithIdentity("NestedRecord", "test:NestedRecord", map[string]Variant{
		"Object": ObjectValue(&failOnceCleanupOwner{lease: leases[1]}),
		"Trigger": ObjectValue(&panicRetainCleanupOwner{}),
	})
	value := UserDefinedValueWithIdentity("OuterRecord", "test:OuterRecord", map[string]Variant{
		"A": ObjectValue(&failOnceCleanupOwner{lease: leases[0]}),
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

type panicAutomationCloneRollbackLease struct {
	calls int
}

func (lease *panicAutomationCloneRollbackLease) Close() error {
	lease.calls++
	if lease.calls == 1 {
		return errors.New("injected earlier lease rollback failure")
	}
	return nil
}

type panicAutomationCloneLeaseOwner struct {
	lease *panicAutomationCloneRollbackLease
}

func (o *panicAutomationCloneLeaseOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	return o.lease, nil
}

func TestCloneOwnedObjectReferencesAutomationClonePanicRollsBackEarlierLeases(t *testing.T) {
	lease := &panicAutomationCloneRollbackLease{}
	automation := &panicAutomationCloneObject{}
	value := Array([]Variant{
		ObjectValue(&panicAutomationCloneLeaseOwner{lease: lease}),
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
	closeCalls       int
	failFirst        bool
	failuresRemaining int
	panicFirst       bool
}

func (o *panicPartialAutomationCloneResult) Close() error {
	o.closeCalls++
	if o.closeCalls == 1 && o.panicFirst {
		panic("injected partial Automation clone Close panic")
	}
	if o.failuresRemaining > 0 {
		o.failuresRemaining--
		return errors.New("injected partial Automation clone Close failure")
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

// Source: pending_object_reference_cleanup_panicnil_process_test.go
const panicNilCleanupChildEnv = "GO_VBA_PANIC_NIL_CLEANUP_CHILD"

func TestPendingObjectReferenceCleanupRetryWithPanicNilGODEBUG(t *testing.T) {
	if os.Getenv(panicNilCleanupChildEnv) == "1" {
		runPendingObjectReferenceCleanupPanicNilChild(t)
		return
	}

	command := exec.Command(os.Args[0], "-test.run=^TestPendingObjectReferenceCleanupRetryWithPanicNilGODEBUG$")
	environment := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "GODEBUG=") || strings.HasPrefix(entry, panicNilCleanupChildEnv+"=") {
			continue
		}
		environment = append(environment, entry)
	}
	environment = append(environment, "GODEBUG=panicnil=1", panicNilCleanupChildEnv+"=1")
	command.Env = environment
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("panicnil=1 subprocess failed: %v\n%s", err, output)
	}
}

func runPendingObjectReferenceCleanupPanicNilChild(t *testing.T) {
	t.Helper()
	lease := &panicNilRetryCleanupLease{}
	_, cloneErr := CloneOwnedObjectReferences(ObjectValue(&panicNilRetryCleanupOwner{lease: lease}))
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want failed rollback")
	}
	var pending *PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("CloneOwnedObjectReferences error = %v, want pending cleanup", cloneErr)
	}

	// In this subprocess recover() returns nil for panic(nil). The explicit
	// completion flag in Retry must still restore the detached batch.
	completed := false
	func() {
		defer func() {
			if !completed {
				_ = recover()
			}
		}()
		_ = pending.Retry()
		completed = true
	}()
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


const panicNilOwnerTokenChildEnv = "GO_VBA_PANIC_NIL_OWNER_TOKEN_CHILD"

func TestObjectReferenceOwnerRetryPendingCleanupsWithPanicNilGODEBUG(t *testing.T) {
	if os.Getenv(panicNilOwnerTokenChildEnv) == "1" {
		runObjectReferenceOwnerPanicNilChild(t)
		return
	}
	command := exec.Command(os.Args[0], "-test.run=^TestObjectReferenceOwnerRetryPendingCleanupsWithPanicNilGODEBUG$")
	environment := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "GODEBUG=") || strings.HasPrefix(entry, panicNilOwnerTokenChildEnv+"=") {
			continue
		}
		environment = append(environment, entry)
	}
	environment = append(environment, "GODEBUG=panicnil=1", panicNilOwnerTokenChildEnv+"=1")
	command.Env = environment
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("owner-token panicnil=1 subprocess failed: %v\n%s", err, output)
	}
}

func runObjectReferenceOwnerPanicNilChild(t *testing.T) {
	t.Helper()
	lease := &panicNilRetryCleanupLease{}
	token := NewObjectReferenceOwnerToken()
	_, cloneErr := CloneOwnedObjectReferencesFor(ObjectValue(&panicNilRetryCleanupOwner{lease: lease}), token)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferencesFor error = nil, want failed rollback")
	}
	if handles, references := token.PendingCleanupStatus(); handles != 1 || references != 1 {
		t.Fatalf("pending cleanup before shutdown = (%d,%d), want (1,1)", handles, references)
	}
	if pending := token.CloseAdmission(); pending != 1 {
		t.Fatalf("CloseAdmission active references = %d, want 1", pending)
	}
	select {
	case <-token.AcquisitionsDone():
	default:
		t.Fatal("owner acquisitions did not drain after CloseAdmission")
	}

	completed := false
	func() {
		defer func() {
			if !completed {
				_ = recover()
			}
		}()
		_ = token.RetryPendingCleanups()
		completed = true
	}()
	if handles, references := token.PendingCleanupStatus(); handles != 1 || references != 1 {
		t.Fatalf("pending cleanup after panic(nil) = (%d,%d), want (1,1)", handles, references)
	}
	if closed, active := token.Status(); !closed || active != 1 {
		t.Fatalf("owner status after panic(nil) = (closed %t, active %d), want (true,1)", closed, active)
	}
	select {
	case <-token.Done():
		t.Fatal("owner Done closed while failed Release still owns a reference")
	default:
	}

	if err := token.RetryPendingCleanups(); err != nil {
		t.Fatalf("RetryPendingCleanups after panic(nil): %v", err)
	}
	if handles, references := token.PendingCleanupStatus(); handles != 0 || references != 0 {
		t.Fatalf("pending cleanup after successful retry = (%d,%d), want (0,0)", handles, references)
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("final owner status = (closed %t, active %d), want (true,0)", closed, active)
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("owner Done remained open after cleanup and active lease drained")
	}
	if lease.calls != 3 {
		t.Fatalf("Release calls = %d, want 3 (initial failure, panic(nil), successful retry)", lease.calls)
	}
}

func TestDetachOwnedObjectReferencesForTransfersNestedLeasesOutOfOwner(t *testing.T) {
	firstState := &ownerTokenTestState{}
	secondState := &ownerTokenTestState{}
	first := &ownerTokenTestOwner{state: firstState}
	second := &ownerTokenTestOwner{state: secondState}
	firstState.fail = true
	token := NewObjectReferenceOwnerToken()
	value := Array([]Variant{
		ObjectValue(first),
		UserDefinedValue("Record", map[string]Variant{"Value": ObjectValue(second)}),
	})

	owned, err := CloneOwnedObjectReferencesFor(value, token)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferencesFor: %v", err)
	}
	if closed, active := token.Status(); closed || active != 2 {
		t.Fatalf("owner status before detach = (closed %v, active %d), want (false, 2)", closed, active)
	}
	if err := DetachOwnedObjectReferencesFor(&owned, token); err != nil {
		t.Fatalf("DetachOwnedObjectReferencesFor: %v", err)
	}
	if closed, active := token.Status(); closed || active != 0 {
		t.Fatalf("owner status after detach = (closed %v, active %d), want (false, 0)", closed, active)
	}
	if pending := token.CloseAdmission(); pending != 0 {
		t.Fatalf("CloseAdmission after detach = %d, want 0", pending)
	}
	if err := CloseOwnedObjectReferences(owned); err == nil {
		t.Fatal("first CloseOwnedObjectReferences after detach succeeded; want injected Release failure")
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("owner status after failed detached release = (closed %v, active %d), want (true, 0)", closed, active)
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry CloseOwnedObjectReferences after detach: %v", err)
	}
	if firstState.closes != 2 || secondState.closes != 1 {
		t.Fatalf("nested lease close counts = %d/%d, want 2/1 (failed leaf retries, completed sibling does not)", firstState.closes, secondState.closes)
	}
}
