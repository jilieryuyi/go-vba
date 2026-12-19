package runtime

import (
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
	testing
)

// Source: automation_owned_value_adoption_retry_test.go
type lateSnapshotCleanupObject struct {
	closeCalls int
}

func (o *lateSnapshotCleanupObject) CloneAutomationObjectReference() (Object, error) {
	return &lateSnapshotCleanupObject{}, nil
}

func (o *lateSnapshotCleanupObject) Close() error {
	o.closeCalls++
	if o.closeCalls == 1 {
		return errors.New("injected first Release failure")
	}
	return nil
}

func TestAutomationOwnedValueRetainsSnapshotCleanupAfterOwnerClose(t *testing.T) {
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTEmpty})
	if err != nil {
		t.Fatal(err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("close source owner: %v", err)
	}

	snapshotObject := &lateSnapshotCleanupObject{}
	err = owner.retainSnapshotCleanup(AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value:   snapshotObject,
	})
	if err == nil {
		t.Fatal("expected injected snapshot Release failure")
	}
	if snapshotObject.closeCalls != 1 {
		t.Fatalf("Release calls = %d, want 1", snapshotObject.closeCalls)
	}

	if err := owner.RetryPendingCleanup(); err != nil {
		t.Fatalf("retry cleanup on closed owner: %v", err)
	}
	if snapshotObject.closeCalls != 2 {
		t.Fatalf("Release calls after retry = %d, want 2", snapshotObject.closeCalls)
	}
}

func TestAutomationAdoptionErrorRetriesRollbackScope(t *testing.T) {
	object := &lateSnapshotCleanupObject{}
	var scope AutomationResourceScope
	if _, err := scope.Own(object.Close); err != nil {
		t.Fatal(err)
	}
	firstErr := scope.Close()
	if firstErr == nil {
		t.Fatal("expected initial cleanup failure")
	}
	adoptionErr := &AutomationAdoptionError{
		Cause:   errors.New("injected adoption failure"),
		Cleanup: &scope,
	}
	var recovered *AutomationAdoptionError
	if !errors.As(adoptionErr, &recovered) {
		t.Fatalf("errors.As did not find AutomationAdoptionError: %T", adoptionErr)
	}
	if err := recovered.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if object.closeCalls != 2 {
		t.Fatalf("Release calls = %d, want 2", object.closeCalls)
	}
}


func TestAutomationAdoptionErrorNilReceiverAndCauseUnwrap(t *testing.T) {
	var nilErr *AutomationAdoptionError
	if got := nilErr.Error(); got != "<nil>" {
		t.Fatalf("Error() = %q, want %q", got, "<nil>")
	}
	if got := nilErr.Unwrap(); got != nil {
		t.Fatalf("Unwrap() = %v, want nil", got)
	}
	if err := nilErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup() = %v, want nil", err)
	}

	cause := errors.New("adoption provider failed")
	adoptionErr := &AutomationAdoptionError{Cause: cause}
	if got := adoptionErr.Unwrap(); got != cause {
		t.Fatalf("Unwrap() = %v, want original cause %v", got, cause)
	}
	if !errors.Is(adoptionErr, cause) {
		t.Fatal("errors.Is did not find the original adoption cause")
	}
}

// Source: automation_owned_value_cleanup_test.go
func TestAutomationOwnedValueRetriesOnlyFailedArrayLeaves(t *testing.T) {
	first := &automationOwnedObjectFixture{}
	second := &automationOwnedObjectFixture{failClose: true}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTDispatch, Value: second},
		},
	}
	owner, err := AdoptAutomationOwnedValue(value)
	if err != nil { t.Fatal(err) }

	if err := owner.Close(); err == nil { t.Fatal("expected second leaf cleanup failure") }
	if second.closed != 1 { t.Fatalf("failed leaf attempts = %d, want 1", second.closed) }
	if first.closed != 1 { t.Fatalf("successful leaf attempts = %d, want 1", first.closed) }

	second.failClose = false
	if err := owner.Close(); err != nil { t.Fatalf("retry Close: %v", err) }
	if second.closed != 2 { t.Fatalf("failed leaf attempts after retry = %d, want 2", second.closed) }
	if first.closed != 1 { t.Fatalf("successful leaf was released again: %d", first.closed) }
	if err := owner.Close(); err != nil { t.Fatal(err) }
	if first.closed != 1 || second.closed != 2 { t.Fatal("Close after success repeated a leaf release") }
}

func TestAutomationOwnedValueReplaceTransfersOldCleanupObligations(t *testing.T) {
	old := &automationOwnedObjectFixture{}
	next := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: old})
	if err != nil { t.Fatal(err) }
	previous, err := owner.Replace(AutomationValue{VARTYPE: AutomationVTUnknown, Value: next})
	if err != nil { t.Fatal(err) }
	if old.closed != 0 { t.Fatal("Replace released the transferred previous value") }
	if err := CloseOwnedAutomationValue(previous); err != nil { t.Fatal(err) }
	if old.closed != 1 { t.Fatalf("previous wrapper close count = %d, want 1", old.closed) }
	if err := owner.Close(); err != nil { t.Fatal(err) }
	if next.closed != 1 { t.Fatalf("replacement wrapper close count = %d, want 1", next.closed) }
}

func TestAutomationOwnedValueTakeDisownsEveryLeaf(t *testing.T) {
	first := &automationOwnedObjectFixture{}
	second := &automationOwnedObjectFixture{}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTUnknown, Value: second},
		},
	}
	owner, err := AdoptAutomationOwnedValue(value)
	if err != nil { t.Fatal(err) }
	taken, err := owner.Take()
	if err != nil { t.Fatal(err) }
	if err := owner.Close(); err != nil { t.Fatal(err) }
	if first.closed != 0 || second.closed != 0 { t.Fatal("owner released resources after Take") }
	if err := CloseOwnedAutomationValue(taken); err != nil { t.Fatal(err) }
	if first.closed != 1 || second.closed != 1 { t.Fatal("caller did not inherit all cleanup obligations") }
}

func TestAutomationOwnedValueSnapshotCloneRollbackErrorRemainsDiscoverable(t *testing.T) {
	source := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if err != nil { t.Fatal(err) }
	source.failClone = true
	_, err = owner.Snapshot()
	if err == nil { t.Fatal("expected snapshot clone failure") }
	var cloneErr *AutomationCloneError
	if errors.As(err, &cloneErr) { t.Fatal("clone error unexpectedly carried rollback resources without any acquired clone") }
	if err := owner.Close(); err != nil { t.Fatal(err) }
}


type reentrantAutomationOwnedValueObject struct {
	closeCalls int
	failFirst bool
	onClose func() error
}

func (o *reentrantAutomationOwnedValueObject) CloneAutomationObjectReference() (Object, error) {
	return &reentrantAutomationOwnedValueObject{failFirst:o.failFirst,onClose:o.onClose},nil
}

func (o *reentrantAutomationOwnedValueObject) Close() error {
	o.closeCalls++
	if o.onClose != nil {
		if err:=o.onClose(); err!=nil { return err }
	}
	if o.failFirst && o.closeCalls==1 { return errors.New("transient reentrant Release failure") }
	return nil
}

func TestAutomationOwnedValueCloseReleaseCanReenterOwner(t *testing.T) {
	var owner *AutomationOwnedValue
	var callbackCalls int
	source:=&reentrantAutomationOwnedValueObject{onClose:func() error {
		callbackCalls++
		if _,err:=owner.Snapshot(); err==nil { return errors.New("Snapshot unexpectedly succeeded while owner is closing") }
		if err:=owner.Close(); err!=nil { return err }
		return nil
	}}
	var err error
	owner,err=AdoptAutomationOwnedValue(AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil { t.Fatal(err) }
	done:=make(chan error,1)
	go func(){ done<-owner.Close() }()
	select {
	case err:=<-done:
		if err!=nil { t.Fatalf("Close: %v",err) }
	case <-time.After(2*time.Second):
		t.Fatal("Close deadlocked when Release callback re-entered owner")
	}
	if callbackCalls!=1 { t.Fatalf("Release callbacks=%d, want 1",callbackCalls) }
	if err:=owner.Close(); err!=nil { t.Fatal(err) }
	if callbackCalls!=1 { t.Fatal("successful Release repeated after reentrant Close") }
}

func TestAutomationOwnedValueCloseReentrantRetryRetainsFailure(t *testing.T) {
	var owner *AutomationOwnedValue
	var callbackCalls int
	source:=&reentrantAutomationOwnedValueObject{failFirst:true,onClose:func() error {
		callbackCalls++
		if err:=owner.Close(); err!=nil { return err }
		return nil
	}}
	var err error
	owner,err=AdoptAutomationOwnedValue(AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil { t.Fatal(err) }
	if err:=owner.Close(); err==nil { t.Fatal("first Close should report transient Release failure") }
	if callbackCalls!=1 { t.Fatalf("first Release callbacks=%d, want 1",callbackCalls) }
	if err:=owner.Close(); err!=nil { t.Fatalf("retry Close: %v",err) }
	if callbackCalls!=2 { t.Fatalf("Release callbacks after retry=%d, want 2",callbackCalls) }
	if err:=owner.Close(); err!=nil { t.Fatal(err) }
	if callbackCalls!=2 { t.Fatal("successful retry was repeated") }
}


type snapshotReentrantOwnedObject struct {
	clone func() (Object,error)
	closed int
}

func (o *snapshotReentrantOwnedObject) CloneAutomationObjectReference() (Object,error) {
	if o.clone!=nil { return o.clone() }
	return &snapshotReentrantOwnedObject{},nil
}

func (o *snapshotReentrantOwnedObject) Close() error {
	o.closed++
	return nil
}

func TestAutomationOwnedValueSnapshotCloneCanReenterClose(t *testing.T) {
	var owner *AutomationOwnedValue
	var source *snapshotReentrantOwnedObject
	source=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		if err:=owner.Close();err!=nil { return nil,err }
		return &snapshotReentrantOwnedObject{},nil
	}}
	var err error
	owner,err=AdoptAutomationOwnedValue(AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	done:=make(chan struct {
		value AutomationValue
		err error
	},1)
	go func(){v,e:=owner.Snapshot();done<-struct{value AutomationValue;err error}{v,e}}()
	select {
	case result:=<-done:
		if result.err!=nil {t.Fatalf("Snapshot: %v",result.err)}
		if source.closed!=1 {t.Fatalf("source released %d times, want 1",source.closed)}
		if err:=CloseOwnedAutomationValue(result.value);err!=nil {t.Fatal(err)}
	case <-time.After(2*time.Second):
		t.Fatal("Snapshot deadlocked when Clone callback re-entered Close")
	}
}

func TestAutomationOwnedValueCloseDefersReleaseUntilSnapshotCompletes(t *testing.T) {
	started:=make(chan struct{})
	release:=make(chan struct{})
	source:=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		close(started)
		<-release
		return &snapshotReentrantOwnedObject{},nil
	}}
	owner,err:=AdoptAutomationOwnedValue(AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	type result struct { value AutomationValue; err error }
	done:=make(chan result,1)
	go func(){v,e:=owner.Snapshot();done<-result{v,e}}()
	<-started
	if err:=owner.Close();err!=nil {t.Fatalf("Close during Snapshot: %v",err)}
	if source.closed!=0 {t.Fatal("source released while Clone callback still active")}
	close(release)
	select {
	case got:=<-done:
		if got.err!=nil {t.Fatalf("Snapshot: %v",got.err)}
		if source.closed!=1 {t.Fatalf("source close count=%d, want 1",source.closed)}
		if err:=CloseOwnedAutomationValue(got.value);err!=nil {t.Fatal(err)}
	case <-time.After(2*time.Second):
		t.Fatal("Snapshot did not finish after releasing Clone callback")
	}
}

func TestAutomationOwnedValueReplaceAndTakeRejectActiveSnapshot(t *testing.T) {
	started:=make(chan struct{})
	release:=make(chan struct{})
	source:=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		close(started)
		<-release
		return &snapshotReentrantOwnedObject{},nil
	}}
	owner,err:=AdoptAutomationOwnedValue(AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	done:=make(chan error,1)
	go func(){snapshot,e:=owner.Snapshot();if e==nil {e=CloseOwnedAutomationValue(snapshot)};done<-e}()
	<-started
	if _,err:=owner.Replace(AutomationValue{VARTYPE:AutomationVTI4,Value:int32(2)});err==nil {t.Fatal("Replace succeeded during active Snapshot")}
	if _,err:=owner.Take();err==nil {t.Fatal("Take succeeded during active Snapshot")}
	if source.closed!=0 {t.Fatal("active Snapshot source was released")}
	close(release)
	select {
	case err:=<-done:
		if err!=nil {t.Fatalf("Snapshot: %v",err)}
	case <-time.After(2*time.Second):
		t.Fatal("Snapshot did not complete")
	}
	if err:=owner.Close();err!=nil {t.Fatal(err)}
	if source.closed!=1 {t.Fatalf("source close count=%d, want 1",source.closed)}
}


func TestAutomationOwnedValueReplaceAndTakeDoNotPartiallyDisown(t *testing.T) {
	var oldClosed [2]int
	var oldScope AutomationResourceScope
	first,err:=oldScope.Own(func()error{oldClosed[0]++;return nil})
	if err!=nil {t.Fatal(err)}
	second,err:=oldScope.Own(func()error{oldClosed[1]++;return nil})
	if err!=nil {t.Fatal(err)}
	owner:=&AutomationOwnedValue{
		value:AutomationValue{VARTYPE:AutomationVTI4,Value:int32(1)},
		cleanup:&oldScope,
		resources:[]*AutomationResource{first,second},
	}
	// Simulate another cleanup path already owning the second resource's
	// in-flight close. Transfer must fail atomically without disowning first.
	second.mu.Lock()
	second.closing=true
	second.mu.Unlock()

	replacement:=&snapshotReentrantOwnedObject{}
	if _,err:=owner.Replace(AutomationValue{VARTYPE:AutomationVTUnknown,Value:replacement});err==nil {
		t.Fatal("Replace succeeded while one old resource was closing")
	}
	first.mu.Lock()
	firstDone:=first.done
	first.mu.Unlock()
	if firstDone {t.Fatal("Replace partially disowned the first old resource")}
	if replacement.closed!=1 {t.Fatalf("rejected replacement close count=%d, want 1",replacement.closed)}

	if _,err:=owner.Take();err==nil {t.Fatal("Take succeeded while one old resource was closing")}
	first.mu.Lock()
	firstDone=first.done
	first.mu.Unlock()
	if firstDone {t.Fatal("Take partially disowned the first old resource")}

	second.mu.Lock()
	second.closing=false
	second.mu.Unlock()
	if err:=owner.Close();err!=nil {t.Fatalf("Close original owner: %v",err)}
	if oldClosed != [2]int{1,1} {t.Fatalf("old cleanup counts=%v, want [1 1]",oldClosed)}
}


func TestAutomationOwnedValueCloseWaitsForAllConcurrentSnapshots(t *testing.T) {
	started:=make(chan struct{},2)
	release:=make(chan struct{})
	source:=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		started<-struct{}{}
		<-release
		return &snapshotReentrantOwnedObject{},nil
	}}
	owner,err:=AdoptAutomationOwnedValue(AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	type snapshotResult struct { value AutomationValue; err error }
	results:=make(chan snapshotResult,2)
	for i:=0;i<2;i++ {
		go func(){value,err:=owner.Snapshot();results<-snapshotResult{value:value,err:err}}()
	}
	for i:=0;i<2;i++ {
		select {
		case <-started:
		case <-time.After(2*time.Second):
			t.Fatal("both Snapshot clone callbacks did not start")
		}
	}
	if err:=owner.Close();err!=nil {t.Fatalf("Close with two active snapshots: %v",err)}
	if source.closed!=0 {t.Fatal("source released before either active snapshot completed")}
	close(release)
	values:=make([]AutomationValue,0,2)
	for i:=0;i<2;i++ {
		select {
		case result:=<-results:
			if result.err!=nil {t.Fatalf("Snapshot %d: %v",i,result.err)}
			values=append(values,result.value)
		case <-time.After(2*time.Second):
			t.Fatal("concurrent Snapshot did not complete")
		}
	}
	if source.closed!=1 {t.Fatalf("source close count=%d, want exactly 1 after final snapshot",source.closed)}
	for _,value:=range values {
		if err:=CloseOwnedAutomationValue(value);err!=nil {t.Fatalf("close snapshot: %v",err)}
	}
}


func TestCloseOwnedAutomationValueReleasesRepeatedWrapperAliasOnce(t *testing.T) {
	shared := &automationOwnedObjectFixture{}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 2}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: shared},
			{VARTYPE: AutomationVTDispatch, Value: shared},
			{VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{}},
		},
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatalf("CloseOwnedAutomationValue: %v", err)
	}
	if shared.closed != 1 {
		t.Fatalf("shared wrapper Close calls = %d, want 1", shared.closed)
	}
}

func TestAutomationOwnedValueRegistersRepeatedWrapperAliasOnce(t *testing.T) {
	shared := &automationOwnedObjectFixture{}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 2}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: shared},
			{VARTYPE: AutomationVTDispatch, Value: shared},
			{VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{}},
		},
	}
	owner, err := AdoptAutomationOwnedValue(value)
	if err != nil {
		t.Fatalf("AdoptAutomationOwnedValue: %v", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("owner Close: %v", err)
	}
	if shared.closed != 1 {
		t.Fatalf("shared wrapper Close calls = %d, want 1", shared.closed)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("repeated owner Close: %v", err)
	}
	if shared.closed != 1 {
		t.Fatalf("shared wrapper released again: %d", shared.closed)
	}
}


func TestAutomationOwnedValueReplaceAndTakeRejectAlreadyDischargedResourceAtomically(t *testing.T) {
	var cleanupCalls [2]int
	var scope AutomationResourceScope
	first, err := scope.Own(func() error { cleanupCalls[0]++; return nil })
	if err != nil { t.Fatal(err) }
	second, err := scope.Own(func() error { cleanupCalls[1]++; return nil })
	if err != nil { t.Fatal(err) }

	owner := &AutomationOwnedValue{
		value: AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)},
		cleanup: &scope,
		resources: []*AutomationResource{first, second},
	}
	// Model a resource whose cleanup has already been discharged by another
	// path. Handoff must reject the entire old value, not disown its siblings.
	second.mu.Lock()
	second.done = true
	second.cleanup = nil
	second.mu.Unlock()

	replacement := &automationOwnedObjectFixture{}
	if _, err := owner.Replace(AutomationValue{VARTYPE: AutomationVTUnknown, Value: replacement}); !errors.Is(err, ErrAutomationResourceOwnershipUnavailable) {
		t.Fatalf("Replace error = %v, want ErrAutomationResourceOwnershipUnavailable", err)
	}
	first.mu.Lock()
	firstDone := first.done
	first.mu.Unlock()
	if firstDone { t.Fatal("Replace partially disowned a still-live resource") }
	if replacement.closed != 1 { t.Fatalf("rejected replacement close count = %d, want 1", replacement.closed) }

	if _, err := owner.Take(); !errors.Is(err, ErrAutomationResourceOwnershipUnavailable) {
		t.Fatalf("Take error = %v, want ErrAutomationResourceOwnershipUnavailable", err)
	}
	first.mu.Lock()
	firstDone = first.done
	first.mu.Unlock()
	if firstDone { t.Fatal("Take partially disowned a still-live resource") }

	if err := owner.Close(); err != nil { t.Fatalf("Close original owner: %v", err) }
	if cleanupCalls != [2]int{1, 0} { t.Fatalf("cleanup calls = %v, want [1 0]", cleanupCalls) }
}

func TestDisownAutomationResourcesRejectsDuplicateWithoutDeadlock(t *testing.T) {
	var scope AutomationResourceScope
	resource, err := scope.Own(func() error { return nil })
	if err != nil { t.Fatal(err) }
	done := make(chan error, 1)
	go func() {
		done <- disownAutomationResources([]*AutomationResource{resource, resource})
	}()
	select {
	case err := <-done:
		if !errors.Is(err, ErrAutomationResourceOwnershipUnavailable) {
			t.Fatalf("duplicate disown error = %v, want ErrAutomationResourceOwnershipUnavailable", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("duplicate resource list deadlocked while acquiring resource locks")
	}
	resource.mu.Lock()
	wasDone := resource.done
	resource.mu.Unlock()
	if wasDone { t.Fatal("duplicate rejection changed resource ownership") }
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestCloseOwnedAutomationValueHandlesCyclicArrayPayload(t *testing.T) {
	owned := &automationOwnedObjectFixture{}
	items := make([]AutomationValue, 2)
	items[0] = AutomationValue{VARTYPE: AutomationVTUnknown, Value: owned}
	// A malformed nested Variant points back to the same backing slice. Close
	// must remain safe even though Validate would reject this cyclic graph.
	items[1] = AutomationValue{VARTYPE: AutomationVTVariant, Value: items}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value:   items,
	}

	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatalf("CloseOwnedAutomationValue on cyclic payload: %v", err)
	}
	if owned.closed != 1 {
		t.Fatalf("owned object Release calls = %d, want 1", owned.closed)
	}
}


func TestAutomationOwnedValueTakeRejectsDuringPendingCleanupRetry(t *testing.T) {
	current := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: current})
	if err != nil {
		t.Fatal(err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	var pendingScope AutomationResourceScope
	if _, err := pendingScope.Own(func() error {
		close(entered)
		<-release
		return nil
	}); err != nil {
		t.Fatalf("register pending cleanup resource: %v", err)
	}
	owner.mu.Lock()
	owner.pendingCleanup = append(owner.pendingCleanup, &pendingScope)
	owner.mu.Unlock()

	retryDone := make(chan error, 1)
	go func() {
		retryDone <- owner.RetryPendingCleanup()
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("pending cleanup retry did not enter its blocking Release")
	}

	if _, err := owner.Take(); err == nil {
		close(release)
		t.Fatal("Take succeeded while RetryPendingCleanup was active")
	}
	close(release)
	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("RetryPendingCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pending cleanup retry did not finish after Release was unblocked")
	}

	if err := owner.Close(); err != nil {
		t.Fatalf("Close after pending cleanup retry: %v", err)
	}
	if current.closed != 1 {
		t.Fatalf("current owned value Release count = %d, want 1", current.closed)
	}
}


func TestAutomationOwnedValueRejectsTransfersAfterCloseRequested(t *testing.T) {
	current := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: current})
	if err != nil {
		t.Fatal(err)
	}
	replacement := &automationOwnedObjectFixture{}

	owner.mu.Lock()
	owner.closeRequested = true
	owner.mu.Unlock()

	if _, err := owner.Replace(AutomationValue{VARTYPE: AutomationVTUnknown, Value: replacement}); err == nil {
		t.Fatal("Replace succeeded after Close was requested")
	}
	if _, err := owner.Take(); err == nil {
		t.Fatal("Take succeeded after Close was requested")
	}
	if replacement.closed != 1 {
		t.Fatalf("rejected replacement Release count = %d, want 1", replacement.closed)
	}
	if current.closed != 0 {
		t.Fatal("current value was released before Close took over teardown")
	}

	if err := owner.Close(); err != nil {
		t.Fatalf("Close after deferred request: %v", err)
	}
	if current.closed != 1 {
		t.Fatalf("current value Release count = %d, want 1", current.closed)
	}
}


func TestAutomationOwnedValueRejectsSnapshotAfterCloseRequested(t *testing.T) {
	current := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: current})
	if err != nil {
		t.Fatal(err)
	}

	owner.mu.Lock()
	owner.closeRequested = true
	owner.mu.Unlock()

	if _, err := owner.Snapshot(); err == nil {
		t.Fatal("Snapshot succeeded after Close was requested")
	}
	owner.mu.Lock()
	activeSnapshots := owner.activeSnapshots
	owner.mu.Unlock()
	if activeSnapshots != 0 {
		t.Fatalf("active snapshot count = %d, want 0", activeSnapshots)
	}
	if current.closed != 0 {
		t.Fatal("Snapshot rejection released the current value")
	}

	if err := owner.Close(); err != nil {
		t.Fatalf("Close after deferred request: %v", err)
	}
	if current.closed != 1 {
		t.Fatalf("current value Release count = %d, want 1", current.closed)
	}
}

// Source: automation_owned_value_close_snapshot_race_test.go
type closeDuringSnapshotCloneObject struct {
	cloneEntered chan struct{}
	cloneRelease chan struct{}
	closeCalls      *int
	cloneCloseCalls *int
	failFirst       bool
	blockClone   bool
}

func (o *closeDuringSnapshotCloneObject) CloneAutomationObjectReference() (Object, error) {
	if o.blockClone {
		close(o.cloneEntered)
		<-o.cloneRelease
		return nil, errors.New("injected clone failure after owner close")
	}
	return &closeDuringSnapshotCloneObject{closeCalls: o.cloneCloseCalls, failFirst: o.failFirst}, nil
}

func (o *closeDuringSnapshotCloneObject) Close() error {
	if o.closeCalls == nil {
		return nil
	}
	*o.closeCalls++
	if o.failFirst && *o.closeCalls == 1 {
		return errors.New("injected rollback release failure")
	}
	return nil
}

func TestAutomationOwnedValueSnapshotRetainsRollbackAfterConcurrentClose(t *testing.T) {
	rollbackCalls := 0
	blocker := &closeDuringSnapshotCloneObject{
		cloneEntered: make(chan struct{}),
		cloneRelease: make(chan struct{}),
		blockClone:   true,
	}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: &closeDuringSnapshotCloneObject{
				cloneCloseCalls: &rollbackCalls, failFirst: true,
			}},
			{VARTYPE: AutomationVTDispatch, Value: blocker},
		},
	}
	owner, err := AdoptAutomationOwnedValue(value)
	if err != nil {
		t.Fatal(err)
	}

	snapshotDone := make(chan error, 1)
	go func() {
		_, snapshotErr := owner.Snapshot()
		snapshotDone <- snapshotErr
	}()
	<-blocker.cloneEntered

	if err := owner.Close(); err != nil {
		t.Fatalf("Close during active snapshot: %v", err)
	}
	close(blocker.cloneRelease)
	snapshotErr := <-snapshotDone
	if snapshotErr == nil {
		t.Fatal("Snapshot succeeded despite nested clone failure")
	}
	var cloneErr *AutomationCloneError
	if !errors.As(snapshotErr, &cloneErr) || cloneErr.Cleanup == nil {
		t.Fatalf("Snapshot error does not expose rollback cleanup: %T %v", snapshotErr, snapshotErr)
	}
	if rollbackCalls != 2 {
		t.Fatalf("rollback Release attempts = %d, want 2 (failed rollback plus automatic retry)", rollbackCalls)
	}
	owner.mu.Lock()
	pending := len(owner.pendingCleanup)
	closed := owner.closed
	owner.mu.Unlock()
	if !closed {
		t.Fatal("owner was not closed")
	}
	if pending != 0 {
		t.Fatalf("pending cleanup scopes = %d, want 0 after automatic retry", pending)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if rollbackCalls != 2 {
		t.Fatalf("rollback Release attempts after idempotent Close = %d, want 2", rollbackCalls)
	}
}

// Source: automation_owned_value_concurrent_close_test.go
func TestAutomationOwnedValueConcurrentCloseIsNotLostDuringPendingRetry(t *testing.T) {
	current := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: current})
	if err != nil {
		t.Fatal(err)
	}

	var block atomic.Bool
	started := make(chan struct{})
	release := make(chan struct{})
	rejected := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClose: func() error {
			if block.Load() {
				select {
				case <-started:
				default:
					close(started)
				}
				<-release
			}
			return nil
		},
	}
	if _, err := owner.Replace(AutomationValue{VARTYPE: AutomationVTUnknown, Value: rejected}); err == nil {
		t.Fatal("Replace should fail while rejected value's first cleanup fails")
	}
	pending := rejected.lastClone
	if pending == nil || pending.closeCalls != 1 {
		t.Fatalf("rejected clone close calls = %v, want one failed attempt", pending)
	}
	pending.failFirst = false
	block.Store(true)

	retryDone := make(chan error, 1)
	go func() { retryDone <- owner.RetryPendingCleanup() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("pending cleanup callback did not start")
	}

	if err := owner.Close(); err != nil {
		t.Fatalf("concurrent Close: %v", err)
	}
	if current.closed != 0 {
		t.Fatal("current value closed before pending cleanup callback completed")
	}
	close(release)

	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("RetryPendingCleanup: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pending cleanup retry did not finish")
	}
	if current.closed != 1 {
		t.Fatalf("current value close count = %d, want 1; concurrent Close request was lost", current.closed)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if current.closed != 1 {
		t.Fatalf("current value was closed repeatedly: %d", current.closed)
	}
}

// Source: automation_owned_value_nested_rollback_order_test.go
type nestedRollbackOrderObject struct {
	name       string
	order      *[]string
	closeCalls int
	failFirst  bool
	failClone  bool
}

func (o *nestedRollbackOrderObject) CloneAutomationObjectReference() (Object, error) {
	if o.failClone {
		return nil, errors.New("injected deepest clone failure")
	}
	return &nestedRollbackOrderObject{
		name:      o.name,
		order:     o.order,
		failFirst: o.failFirst,
	}, nil
}

func (o *nestedRollbackOrderObject) Close() error {
	o.closeCalls++
	*o.order = append(*o.order, o.name)
	if o.failFirst && o.closeCalls == 1 {
		return errors.New("injected first rollback Release failure: " + o.name)
	}
	return nil
}

func TestCloneOwnedAutomationValueNestedRollbackPreservesReverseOrderAcrossRetries(t *testing.T) {
	var releaseOrder []string
	first := &nestedRollbackOrderObject{name: "first", order: &releaseOrder, failFirst: true}
	second := &nestedRollbackOrderObject{name: "second", order: &releaseOrder, failFirst: true}
	deepest := &nestedRollbackOrderObject{name: "deepest", order: &releaseOrder, failClone: true}

	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
		Value: []AutomationValue{{
			VARTYPE: AutomationVTArray | AutomationVTVariant,
			Bounds:  []ArrayBound{{Lower: 0, Upper: 0}},
			Value: []AutomationValue{{
				VARTYPE: AutomationVTArray | AutomationVTVariant,
				Bounds:  []ArrayBound{{Lower: 0, Upper: 2}},
				Value: []AutomationValue{
					{VARTYPE: AutomationVTUnknown, Value: first},
					{VARTYPE: AutomationVTDispatch, Value: second},
					{VARTYPE: AutomationVTUnknown, Value: deepest},
				},
			}},
		}},
	}

	_, err := CloneOwnedAutomationValue(value)
	if err == nil {
		t.Fatal("CloneOwnedAutomationValue succeeded despite deepest clone failure")
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) || cloneErr.Cleanup == nil {
		t.Fatalf("clone error did not retain rollback cleanup: %T %v", err, err)
	}
	if want := []string{"second", "first"}; !reflect.DeepEqual(releaseOrder, want) {
		t.Fatalf("initial rollback order = %v, want %v", releaseOrder, want)
	}
	if first.closeCalls != 1 || second.closeCalls != 1 {
		t.Fatalf("initial rollback calls: first=%d second=%d, want 1 each", first.closeCalls, second.closeCalls)
	}
	if deepest.closeCalls != 0 {
		t.Fatalf("source object at failing leaf was released %d times", deepest.closeCalls)
	}

	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if want := []string{"second", "first", "second", "first"}; !reflect.DeepEqual(releaseOrder, want) {
		t.Fatalf("release order after retry = %v, want %v", releaseOrder, want)
	}
	if first.closeCalls != 2 || second.closeCalls != 2 {
		t.Fatalf("retry calls: first=%d second=%d, want 2 each", first.closeCalls, second.closeCalls)
	}
	if deepest.closeCalls != 0 {
		t.Fatalf("source object at failing leaf was released %d times", deepest.closeCalls)
	}
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("idempotent RetryCleanup: %v", err)
	}
	if first.closeCalls != 2 || second.closeCalls != 2 {
		t.Fatal("successful rollback cleanup was repeated")
	}
}

// Source: automation_owned_value_panic_retry_test.go
type panicOnceOwnedAutomationObject struct {
	attempts int
	panicErr error
}

func (object *panicOnceOwnedAutomationObject) CloneAutomationObjectReference() (Object, error) {
	return &panicOnceOwnedAutomationObject{panicErr: object.panicErr}, nil
}

func (object *panicOnceOwnedAutomationObject) Close() error {
	object.attempts++
	if object.attempts == 1 {
		panic(object.panicErr)
	}
	return nil
}

func TestAutomationOwnedValueRetriesOnlyPanickingCOMLeaf(t *testing.T) {
	panicCause := errors.New("native IUnknown::Release panic")
	completed := &automationOwnedObjectFixture{}
	panicking := &panicOnceOwnedAutomationObject{panicErr: panicCause}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: completed},
			{VARTYPE: AutomationVTDispatch, Value: panicking},
		},
	}
	owner, err := AdoptAutomationOwnedValue(value)
	if err != nil {
		t.Fatal(err)
	}

	firstErr := owner.Close()
	if !errors.Is(firstErr, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("first Close error = %v, want cleanup panic classification", firstErr)
	}
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first Close error = %v, want original panic cause", firstErr)
	}
	if completed.closed != 1 {
		t.Fatalf("completed leaf releases = %d, want 1", completed.closed)
	}
	if panicking.attempts != 1 {
		t.Fatalf("panicking leaf attempts = %d, want 1", panicking.attempts)
	}

	if err := owner.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if completed.closed != 1 {
		t.Fatalf("successful leaf was released again: %d", completed.closed)
	}
	if panicking.attempts != 2 {
		t.Fatalf("panicking leaf attempts after retry = %d, want 2", panicking.attempts)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("Close after successful retry: %v", err)
	}
	if panicking.attempts != 2 {
		t.Fatalf("successful retry repeated Release: attempts=%d", panicking.attempts)
	}
}

// Source: automation_owned_value_rejected_replace_test.go
func TestAutomationOwnedValueRejectedReplaceRetainsFailedCleanup(t *testing.T) {
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)})
	if err != nil { t.Fatal(err) }
	if err := owner.Close(); err != nil { t.Fatal(err) }

	rejected := &automationOwnedObjectFixture{failClose: true}
	_, err = owner.Replace(AutomationValue{VARTYPE: AutomationVTUnknown, Value: rejected})
	if err == nil { t.Fatal("Replace succeeded on a closed owner") }
	if rejected.closed != 1 { t.Fatalf("initial rejected cleanup attempts = %d, want 1", rejected.closed) }

	rejected.failClose = false
	if err := owner.Close(); err != nil { t.Fatalf("retry rejected replacement cleanup: %v", err) }
	if rejected.closed != 2 { t.Fatalf("rejected cleanup attempts after retry = %d, want 2", rejected.closed) }
	if err := owner.Close(); err != nil { t.Fatal(err) }
	if rejected.closed != 2 { t.Fatal("successful rejected cleanup was repeated") }
}

func TestAutomationOwnedValueRetriesRejectedReplacementWithoutClosingCurrentValue(t *testing.T) {
	current := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: current})
	if err != nil {
		t.Fatal(err)
	}

	rejected := &automationOwnedObjectFixture{failClose: true}
	_, err = owner.Replace(AutomationValue{VARTYPE: AutomationVTUnknown, Value: rejected})
	if err == nil {
		t.Fatal("Replace unexpectedly succeeded")
	}
	if rejected.closed != 1 {
		t.Fatalf("initial rejected cleanup attempts = %d, want 1", rejected.closed)
	}

	if err := owner.RetryPendingCleanup(); err == nil {
		t.Fatal("RetryPendingCleanup succeeded while rejected cleanup still fails")
	}
	if rejected.closed != 2 {
		t.Fatalf("failed pending retry attempts = %d, want 2", rejected.closed)
	}
	if current.closed != 0 {
		t.Fatal("RetryPendingCleanup released the currently owned value")
	}

	rejected.failClose = false
	if err := owner.RetryPendingCleanup(); err != nil {
		t.Fatalf("RetryPendingCleanup: %v", err)
	}
	if rejected.closed != 3 {
		t.Fatalf("successful pending retry attempts = %d, want 3", rejected.closed)
	}
	if err := owner.RetryPendingCleanup(); err != nil {
		t.Fatalf("RetryPendingCleanup after success: %v", err)
	}
	if rejected.closed != 3 {
		t.Fatal("successfully cleaned rejected value was released again")
	}

	snapshot, err := owner.Snapshot()
	if err != nil {
		t.Fatalf("current owner was not usable after pending cleanup: %v", err)
	}
	if err := CloseOwnedAutomationValue(snapshot); err != nil {
		t.Fatal(err)
	}
	if current.closed != 0 {
		t.Fatal("closing snapshot released current owner's reference")
	}
	if err := owner.Close(); err != nil {
		t.Fatal(err)
	}
	if current.closed != 1 {
		t.Fatalf("current value close count = %d, want 1", current.closed)
	}
}

func TestAutomationOwnedValueRetryPendingCleanupIsNilSafe(t *testing.T) {
	var owner *AutomationOwnedValue
	if err := owner.RetryPendingCleanup(); err != nil {
		t.Fatalf("nil owner RetryPendingCleanup: %v", err)
	}
}

// Source: automation_owned_value_snapshot_nested_clone_retry_test.go
type nestedCloneRollbackObject struct {
	closeCalls     *int
	failClone      bool
	failFirstClose bool
}

func (o *nestedCloneRollbackObject) CloneAutomationObjectReference() (Object, error) {
	if o.failClone {
		return nil, errors.New("injected nested clone failure")
	}
	return &nestedCloneRollbackObject{closeCalls: o.closeCalls, failFirstClose: o.failFirstClose}, nil
}

func (o *nestedCloneRollbackObject) Close() error {
	if o.closeCalls == nil {
		return nil
	}
	*o.closeCalls++
	if o.failFirstClose && *o.closeCalls == 1 {
		return errors.New("injected rollback Release failure")
	}
	return nil
}

func TestAutomationOwnedReferenceBeginRetainsNestedCloneRollbackFailure(t *testing.T) {
	rollbackCalls := 0
	first := &nestedCloneRollbackObject{closeCalls: &rollbackCalls, failFirstClose: true}
	second := &nestedCloneRollbackObject{failClone: true}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds:  []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTDispatch, Value: second},
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/nested-clone-rollback", value)
	if err != nil {
		t.Fatal(err)
	}

	_, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err == nil {
		t.Fatal("Begin should fail when the second nested clone fails")
	}
	var cloneErr *AutomationCloneError
	if !errors.As(err, &cloneErr) || cloneErr.Cleanup == nil {
		t.Fatalf("Begin error should expose retained clone cleanup, got %T: %v", err, err)
	}
	if rollbackCalls != 1 {
		t.Fatalf("rollback Release attempts = %d, want 1", rollbackCalls)
	}
	if len(cell.pending) != 1 {
		t.Fatalf("retained source owners = %d, want 1", len(cell.pending))
	}

	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if rollbackCalls != 3 {
		t.Fatalf("Release attempts after retry = %d, want 3 (source plus failed clone)", rollbackCalls)
	}
	if len(cell.pending) != 0 {
		t.Fatalf("pending owners after retry = %d, want 0", len(cell.pending))
	}
}

// Source: automation_owned_value_variant_conversion_retry_test.go
type variantConversionCleanupObject struct {
	closeCalls int
}

func (o *variantConversionCleanupObject) CloneAutomationObjectReference() (Object, error) {
	return &variantConversionCleanupObject{}, nil
}

func (o *variantConversionCleanupObject) Close() error {
	o.closeCalls++
	if o.closeCalls == 1 {
		return errors.New("injected conversion snapshot Release failure")
	}
	return nil
}

func TestAutomationOwnedValueRetainsFailedVariantConversionSnapshotCleanup(t *testing.T) {
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTEmpty})
	if err != nil {
		t.Fatal(err)
	}
	snapshotObject := &variantConversionCleanupObject{}
	snapshot := AutomationValue{VARTYPE: AutomationVTUnknown, Value: snapshotObject}

	err = owner.retainSnapshotCleanup(snapshot)
	if err == nil {
		t.Fatal("snapshot cleanup should report the injected Release failure")
	}
	if snapshotObject.closeCalls != 1 {
		t.Fatalf("snapshot Release calls = %d, want 1", snapshotObject.closeCalls)
	}
	if len(owner.pendingCleanup) != 1 {
		t.Fatalf("pending cleanup scopes = %d, want 1", len(owner.pendingCleanup))
	}

	if err := owner.RetryPendingCleanup(); err != nil {
		t.Fatalf("RetryPendingCleanup: %v", err)
	}
	if snapshotObject.closeCalls != 2 {
		t.Fatalf("snapshot Release calls after retry = %d, want 2", snapshotObject.closeCalls)
	}
	if len(owner.pendingCleanup) != 0 {
		t.Fatalf("pending cleanup scopes after retry = %d, want 0", len(owner.pendingCleanup))
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("Close owner: %v", err)
	}
}