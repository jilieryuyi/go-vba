package runtime

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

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
	if state.retains != 2 || state.closes != 2 {
		t.Fatalf("retain/close calls = %d/%d, want 2/2 (the rejected acquisition must roll back)", state.retains, state.closes)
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
	partial := &panicPartialAutomationCloneResult{failFirst: true}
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
	partial := &panicPartialAutomationCloneResult{failFirst: true}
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
