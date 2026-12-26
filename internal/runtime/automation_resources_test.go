package runtime

import (
	"errors"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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
	(*o.closeCalls)++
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
	// Replace transfers ownership rather than cloning. Pinning a snapshot
	// makes the replacement invalid and exercises the rejected-value cleanup
	// path while leaving the current value active for the concurrent Close.
	if _, err := owner.beginSnapshot(); err != nil {
		t.Fatalf("begin snapshot: %v", err)
	}
	if _, err := owner.Replace(AutomationValue{VARTYPE: AutomationVTUnknown, Value: rejected}); err == nil {
		t.Fatal("Replace should fail while an active snapshot prevents ownership transfer")
	}
	if rejected.closeCalls != 1 {
		t.Fatalf("rejected value Release attempts = %d, want one failed attempt", rejected.closeCalls)
	}
	rejected.failFirst = false
	if err := owner.finishSnapshot(); err != nil {
		t.Fatalf("finish snapshot: %v", err)
	}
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
	closeCalls *int
	failFirst  bool
	failClone  bool
}

func (o *nestedRollbackOrderObject) CloneAutomationObjectReference() (Object, error) {
	if o.failClone {
		return nil, errors.New("injected deepest clone failure")
	}
	return &nestedRollbackOrderObject{
		name:       o.name,
		order:      o.order,
		closeCalls: o.closeCalls,
		failFirst:  o.failFirst,
	}, nil
}

func (o *nestedRollbackOrderObject) Close() error {
	*o.closeCalls++
	*o.order = append(*o.order, o.name)
	if o.failFirst && *o.closeCalls == 1 {
		return errors.New("injected first rollback Release failure: " + o.name)
	}
	return nil
}

func TestCloneOwnedAutomationValueNestedRollbackPreservesReverseOrderAcrossRetries(t *testing.T) {
	var releaseOrder []string
	firstCalls, secondCalls, deepestCalls := 0, 0, 0
	first := &nestedRollbackOrderObject{name: "first", order: &releaseOrder, closeCalls: &firstCalls, failFirst: true}
	second := &nestedRollbackOrderObject{name: "second", order: &releaseOrder, closeCalls: &secondCalls, failFirst: true}
	deepest := &nestedRollbackOrderObject{name: "deepest", order: &releaseOrder, closeCalls: &deepestCalls, failClone: true}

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
	if firstCalls != 1 || secondCalls != 1 {
		t.Fatalf("initial rollback calls: first=%d second=%d, want 1 each", firstCalls, secondCalls)
	}
	if deepestCalls != 0 {
		t.Fatalf("source object at failing leaf was released %d times", deepestCalls)
	}

	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if want := []string{"second", "first", "second", "first"}; !reflect.DeepEqual(releaseOrder, want) {
		t.Fatalf("release order after retry = %v, want %v", releaseOrder, want)
	}
	if firstCalls != 2 || secondCalls != 2 {
		t.Fatalf("retry calls: first=%d second=%d, want 2 each", firstCalls, secondCalls)
	}
	if deepestCalls != 0 {
		t.Fatalf("source object at failing leaf was released %d times", deepestCalls)
	}
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("idempotent RetryCleanup: %v", err)
	}
	if firstCalls != 2 || secondCalls != 2 {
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
	// Replacement is rejected while a snapshot is pinned. Without this
	// precondition an idle owner is allowed to accept the replacement.
	if _, err := owner.beginSnapshot(); err != nil {
		t.Fatalf("begin active snapshot: %v", err)
	}

	rejected := &automationOwnedObjectFixture{failClose: true}
	_, err = owner.Replace(AutomationValue{VARTYPE: AutomationVTUnknown, Value: rejected})
	if err == nil {
		t.Fatal("Replace unexpectedly succeeded")
	}
	if rejected.closed != 1 {
		t.Fatalf("initial rejected cleanup attempts = %d, want 1", rejected.closed)
	}
	if err := owner.finishSnapshot(); err != nil {
		t.Fatalf("finish active snapshot: %v", err)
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
	if len(cell.pending) != 0 {
		t.Fatalf("detached pending owners = %d, want 0 while source remains cell owner", len(cell.pending))
	}
	cell.mu.Lock()
	sourceOwner := cell.owner
	cell.mu.Unlock()
	if sourceOwner == nil {
		t.Fatal("source owner was detached after Begin snapshot failure")
	}
	sourceOwner.mu.Lock()
	pendingCleanup := len(sourceOwner.pendingCleanup)
	sourceOwner.mu.Unlock()
	if pendingCleanup != 1 {
		t.Fatalf("source owner pending cleanup scopes = %d, want 1", pendingCleanup)
	}

	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if rollbackCalls != 2 {
		t.Fatalf("Release attempts after retry = %d, want 2 (initial rollback failure plus retry)", rollbackCalls)
	}
	sourceOwner.mu.Lock()
	pendingCleanup = len(sourceOwner.pendingCleanup)
	sourceOwner.mu.Unlock()
	if pendingCleanup != 0 {
		t.Fatalf("source owner pending cleanup after retry = %d, want 0", pendingCleanup)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("close source cell: %v", err)
	}
	if rollbackCalls != 3 {
		t.Fatalf("source Release attempts after cell close = %d, want 3", rollbackCalls)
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

// Source: automation_resources_dependency_group_transfer_race_test.go
func TestAutomationResourceOwnAfterRacingCompleteDependencyGroupTransfer(t *testing.T) {
	for iteration := 0; iteration < 256; iteration++ {
		var source, target AutomationResourceScope
		var prerequisiteCalls, dependentCalls, downstreamCalls atomic.Int32

		prerequisite, err := source.Own(func() error {
			prerequisiteCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		downstream, err := source.OwnAfter(func() error {
			downstreamCalls.Add(1)
			return nil
		}, prerequisite)
		if err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		registerDone := make(chan error, 1)
		transferDone := make(chan error, 1)
		go func() {
			<-start
			_, err := source.OwnAfter(func() error {
				dependentCalls.Add(1)
				return nil
			}, prerequisite)
			registerDone <- err
		}()
		go func() {
			<-start
			transferDone <- source.TransferResourcesTo(&target, prerequisite, downstream)
		}()
		close(start)

		registerErr := <-registerDone
		transferErr := <-transferDone
		if (registerErr == nil) == (transferErr == nil) {
			t.Fatalf("iteration %d: expected exactly one winner, OwnAfter=%v TransferResourcesTo=%v", iteration, registerErr, transferErr)
		}

		if err := source.Close(); err != nil {
			t.Fatalf("iteration %d source Close: %v", iteration, err)
		}
		if err := target.Close(); err != nil {
			t.Fatalf("iteration %d target Close: %v", iteration, err)
		}

		if got := prerequisiteCalls.Load(); got != 1 {
			t.Fatalf("iteration %d prerequisite cleanup calls=%d, want 1", iteration, got)
		}
		if got := downstreamCalls.Load(); got != 1 {
			t.Fatalf("iteration %d downstream cleanup calls=%d, want 1", iteration, got)
		}
		if registerErr == nil {
			if got := dependentCalls.Load(); got != 1 {
				t.Fatalf("iteration %d newly registered dependent cleanup calls=%d, want 1", iteration, got)
			}
		} else if got := dependentCalls.Load(); got != 0 {
			t.Fatalf("iteration %d rejected dependent cleanup calls=%d, want 0", iteration, got)
		}
		if len(source.resources) != 0 || len(target.resources) != 0 {
			t.Fatalf("iteration %d completed scopes retained resources: source=%d target=%d", iteration, len(source.resources), len(target.resources))
		}
	}
}

// Source: automation_resources_dependency_lease_test.go
func TestAutomationResourceScopeOwnAfterDuringActiveUseIsIncludedInClosePass(t *testing.T) {
	var scope AutomationResourceScope
	release, err := scope.BeginUse()
	if err != nil {
		t.Fatal(err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	waitForAutomationScopeClosing(t, &scope)

	var order []string
	prerequisite, err := scope.Own(func() error {
		order = append(order, "prerequisite")
		return nil
	})
	if err != nil {
		t.Fatalf("register prerequisite during active use: %v", err)
	}
	if _, err := scope.OwnAfter(func() error {
		order = append(order, "dependent")
		return nil
	}, prerequisite); err != nil {
		t.Fatalf("register dependent during active use: %v", err)
	}

	if len(order) != 0 {
		t.Fatalf("cleanup ran before lease release: %v", order)
	}
	release()
	if err := <-closeDone; err != nil {
		t.Fatalf("Close: %v", err)
	}
	if want := []string{"prerequisite", "dependent"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("cleanup order = %v, want %v", order, want)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
}

func TestAutomationResourceScopeDependencyFailureBlocksTransitiveDependents(t *testing.T) {
	transient := errors.New("root prerequisite failed once")
	rootAttempts := 0
	var calls atomic.Int32
	var order []string
	var scope AutomationResourceScope

	root, err := scope.Own(func() error {
		rootAttempts++
		order = append(order, "root")
		if rootAttempts == 1 {
			return transient
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	middle, err := scope.OwnAfter(func() error {
		calls.Add(1)
		order = append(order, "middle")
		return nil
	}, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scope.OwnAfter(func() error {
		calls.Add(1)
		order = append(order, "leaf")
		return nil
	}, middle); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.Own(func() error {
		order = append(order, "independent")
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := scope.Close(); !errors.Is(err, transient) || !errors.Is(err, ErrAutomationResourceDependencyPending) {
		t.Fatalf("first Close = %v, want root and dependency-pending errors", err)
	}
	if want := []string{"independent", "root"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("first-pass cleanup order = %v, want %v", order, want)
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("dependent cleanup calls after root failure = %d, want 0", got)
	}

	order = nil
	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if want := []string{"root", "middle", "leaf"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("retry cleanup order = %v, want %v", order, want)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("dependent cleanup calls after retry = %d, want 2", got)
	}
	if rootAttempts != 2 {
		t.Fatalf("root attempts = %d, want 2", rootAttempts)
	}
}

func TestAutomationResourceDirectPrerequisiteFailureRetainsDependentRetryOrder(t *testing.T) {
	transient := errors.New("direct prerequisite cleanup failed")
	rootAttempts := 0
	var order []string
	var scope AutomationResourceScope

	root, err := scope.Own(func() error {
		rootAttempts++
		order = append(order, "root")
		if rootAttempts == 1 {
			return transient
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	middle, err := scope.OwnAfter(func() error {
		order = append(order, "middle")
		return nil
	}, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scope.OwnAfter(func() error {
		order = append(order, "leaf")
		return nil
	}, middle); err != nil {
		t.Fatal(err)
	}

	if err := root.Close(); !errors.Is(err, transient) {
		t.Fatalf("direct prerequisite Close = %v, want %v", err, transient)
	}
	if got, want := order, []string{"root"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order after direct prerequisite failure = %v, want %v", got, want)
	}
	status := scope.Status()
	if status.OwnedResources != 3 || status.PendingResources != 3 || status.CleanupComplete {
		t.Fatalf("scope status after direct prerequisite failure = %+v, want three pending resources", status)
	}

	order = nil
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry = %v", err)
	}
	if got, want := order, []string{"root", "middle", "leaf"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order on scope retry = %v, want %v", got, want)
	}
	if rootAttempts != 2 {
		t.Fatalf("root cleanup attempts = %d, want 2", rootAttempts)
	}
	status = scope.Status()
	if !status.CleanupComplete || status.OwnedResources != 0 || status.PendingResources != 0 {
		t.Fatalf("scope status after retry = %+v, want complete cleanup", status)
	}
}

func TestAutomationResourceScopeOwnAfterRaceWithFinalLeaseReleaseIsAtomic(t *testing.T) {
	for iteration := 0; iteration < 128; iteration++ {
		var scope AutomationResourceScope
		release, err := scope.BeginUse()
		if err != nil {
			t.Fatal(err)
		}
		prerequisite, err := scope.Own(func() error { return nil })
		if err != nil {
			t.Fatal(err)
		}

		closeDone := make(chan error, 1)
		go func() { closeDone <- scope.Close() }()
		waitForAutomationScopeClosing(t, &scope)

		start := make(chan struct{})
		var registerErr error
		var dependentCalls atomic.Int32
		registerDone := make(chan struct{})
		go func() {
			<-start
			_, registerErr = scope.OwnAfter(func() error {
				dependentCalls.Add(1)
				return nil
			}, prerequisite)
			close(registerDone)
		}()
		go func() {
			<-start
			release()
		}()
		close(start)
		<-registerDone
		if err := <-closeDone; err != nil {
			t.Fatalf("iteration %d Close: %v", iteration, err)
		}

		if registerErr == nil {
			if got := dependentCalls.Load(); got != 1 {
				t.Fatalf("iteration %d: accepted dependent cleanup calls = %d, want 1", iteration, got)
			}
		} else {
			if got := dependentCalls.Load(); got != 0 {
				t.Fatalf("iteration %d: rejected dependent cleanup calls = %d, want 0", iteration, got)
			}
		}
		if len(scope.resources) != 0 {
			t.Fatalf("iteration %d: completed scope retained %d resources", iteration, len(scope.resources))
		}
	}
}

func TestAutomationResourceScopeCloseKeepsDependentPendingDuringIndependentPrerequisiteClose(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var scope AutomationResourceScope
	prerequisite, err := scope.Own(func() error {
		close(started)
		<-release
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var dependentCalls atomic.Int32
	dependent, err := scope.OwnAfter(func() error {
		dependentCalls.Add(1)
		return nil
	}, prerequisite)
	if err != nil {
		t.Fatal(err)
	}

	prerequisiteClose := make(chan error, 1)
	go func() { prerequisiteClose <- prerequisite.Close() }()
	<-started

	if err := scope.Close(); !errors.Is(err, ErrAutomationResourceCleanupInProgress) || !errors.Is(err, ErrAutomationResourceDependencyPending) {
		t.Fatalf("scope Close during prerequisite cleanup = %v, want in-progress and dependency-pending", err)
	}
	if dependent.isDone() {
		t.Fatal("dependent was marked done while prerequisite cleanup was active")
	}
	if got := dependentCalls.Load(); got != 0 {
		t.Fatalf("dependent cleanup calls during prerequisite cleanup = %d, want 0", got)
	}

	close(release)
	if err := <-prerequisiteClose; err != nil {
		t.Fatalf("independent prerequisite Close: %v", err)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope retry after prerequisite completion: %v", err)
	}
	if got := dependentCalls.Load(); got != 1 {
		t.Fatalf("dependent cleanup calls after retry = %d, want 1", got)
	}
}

// Source: automation_resources_dependency_ownership_race_test.go
func TestAutomationResourceOwnAfterRacingPrerequisiteDisownHasSingleOutcome(t *testing.T) {
	for iteration := 0; iteration < 256; iteration++ {
		var scope AutomationResourceScope
		var prerequisiteCalls, dependentCalls atomic.Int32
		prerequisite, err := scope.Own(func() error {
			prerequisiteCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		registerDone := make(chan error, 1)
		disownDone := make(chan error, 1)
		go func() {
			<-start
			_, err := scope.OwnAfter(func() error {
				dependentCalls.Add(1)
				return nil
			}, prerequisite)
			registerDone <- err
		}()
		go func() {
			<-start
			disownDone <- prerequisite.Disown()
		}()
		close(start)

		registerErr := <-registerDone
		disownErr := <-disownDone
		if (registerErr == nil) == (disownErr == nil) {
			t.Fatalf("iteration %d: expected exactly one winner, OwnAfter=%v Disown=%v", iteration, registerErr, disownErr)
		}

		if err := scope.Close(); err != nil {
			t.Fatalf("iteration %d scope Close: %v", iteration, err)
		}
		if registerErr == nil {
			if got := prerequisiteCalls.Load(); got != 1 {
				t.Fatalf("iteration %d prerequisite cleanup calls=%d, want 1", iteration, got)
			}
			if got := dependentCalls.Load(); got != 1 {
				t.Fatalf("iteration %d dependent cleanup calls=%d, want 1", iteration, got)
			}
		} else {
			if got := prerequisiteCalls.Load(); got != 0 {
				t.Fatalf("iteration %d disowned prerequisite cleanup calls=%d, want 0", iteration, got)
			}
			if got := dependentCalls.Load(); got != 0 {
				t.Fatalf("iteration %d rejected dependent cleanup calls=%d, want 0", iteration, got)
			}
		}
		if len(scope.resources) != 0 {
			t.Fatalf("iteration %d completed scope retained %d resources", iteration, len(scope.resources))
		}
	}
}

func TestAutomationResourceOwnAfterRacingPrerequisiteTransferHasSingleOutcome(t *testing.T) {
	for iteration := 0; iteration < 256; iteration++ {
		var source, target AutomationResourceScope
		var prerequisiteCalls, dependentCalls atomic.Int32
		prerequisite, err := source.Own(func() error {
			prerequisiteCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		registerDone := make(chan error, 1)
		transferDone := make(chan error, 1)
		go func() {
			<-start
			_, err := source.OwnAfter(func() error {
				dependentCalls.Add(1)
				return nil
			}, prerequisite)
			registerDone <- err
		}()
		go func() {
			<-start
			transferDone <- prerequisite.TransferTo(&target)
		}()
		close(start)

		registerErr := <-registerDone
		transferErr := <-transferDone
		if (registerErr == nil) == (transferErr == nil) {
			t.Fatalf("iteration %d: expected exactly one winner, OwnAfter=%v TransferTo=%v", iteration, registerErr, transferErr)
		}

		if err := source.Close(); err != nil {
			t.Fatalf("iteration %d source Close: %v", iteration, err)
		}
		if err := target.Close(); err != nil {
			t.Fatalf("iteration %d target Close: %v", iteration, err)
		}
		if registerErr == nil {
			if got := prerequisiteCalls.Load(); got != 1 {
				t.Fatalf("iteration %d prerequisite cleanup calls=%d, want 1", iteration, got)
			}
			if got := dependentCalls.Load(); got != 1 {
				t.Fatalf("iteration %d dependent cleanup calls=%d, want 1", iteration, got)
			}
		} else {
			if got := prerequisiteCalls.Load(); got != 1 {
				t.Fatalf("iteration %d transferred prerequisite cleanup calls=%d, want 1", iteration, got)
			}
			if got := dependentCalls.Load(); got != 0 {
				t.Fatalf("iteration %d rejected dependent cleanup calls=%d, want 0", iteration, got)
			}
		}
		if len(source.resources) != 0 || len(target.resources) != 0 {
			t.Fatalf("iteration %d completed scopes retained resources: source=%d target=%d", iteration, len(source.resources), len(target.resources))
		}
	}
}

// Source: automation_resources_dependency_registration_test.go
func TestAutomationResourceScopeOwnAfterRejectsPrerequisiteDuringDirectClose(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var scope AutomationResourceScope

	prerequisite, err := scope.Own(func() error {
		close(started)
		<-release
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- prerequisite.Close() }()
	<-started

	var dependentCalls atomic.Int32
	if _, err := scope.OwnAfter(func() error {
		dependentCalls.Add(1)
		return nil
	}, prerequisite); err == nil {
		t.Fatal("OwnAfter accepted a prerequisite whose direct cleanup is in progress")
	}
	if got := dependentCalls.Load(); got != 0 {
		t.Fatalf("dependent cleanup calls after rejected registration = %d, want 0", got)
	}

	close(release)
	if err := <-closeDone; err != nil {
		t.Fatalf("prerequisite Close: %v", err)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close: %v", err)
	}
	if got := dependentCalls.Load(); got != 0 {
		t.Fatalf("dependent cleanup calls after scope Close = %d, want 0", got)
	}
}

// Source: automation_resources_dependency_test.go
func TestAutomationResourceScopeOwnAfterControlsCleanupOrder(t *testing.T) {
	var scope AutomationResourceScope
	var order []string
	first, err := scope.Own(func() error {
		order = append(order, "prerequisite")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scope.Own(func() error {
		order = append(order, "independent")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.OwnAfter(func() error {
		order = append(order, "dependent")
		return nil
	}, first); err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	want := []string{"independent", "prerequisite", "dependent"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("cleanup order = %v, want %v", order, want)
	}
}

func TestAutomationResourceScopeOwnAfterBlocksDependentsUntilRetry(t *testing.T) {
	transient := errors.New("prerequisite release failed")
	attempts := 0
	dependentCalls := 0
	var scope AutomationResourceScope
	prerequisite, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			return transient
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scope.OwnAfter(func() error {
		dependentCalls++
		return nil
	}, prerequisite); err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); !errors.Is(err, transient) {
		t.Fatalf("first Close = %v, want prerequisite error", err)
	}
	if dependentCalls != 0 {
		t.Fatalf("dependent cleanup calls after failed prerequisite = %d, want 0", dependentCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if attempts != 2 || dependentCalls != 1 {
		t.Fatalf("attempts=%d dependentCalls=%d, want 2 and 1", attempts, dependentCalls)
	}
}

func TestAutomationResourceScopeOwnAfterRejectsInvalidDependencies(t *testing.T) {
	var scope, other AutomationResourceScope
	local, err := scope.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := other.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		deps []*AutomationResource
	}{
		{name: "nil", deps: []*AutomationResource{nil}},
		{name: "foreign", deps: []*AutomationResource{foreign}},
		{name: "duplicate", deps: []*AutomationResource{local, local}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := scope.OwnAfter(func() error { return nil }, tc.deps...); err == nil {
				t.Fatal("OwnAfter accepted invalid dependencies")
			}
		})
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceDependencyPreventsIndependentOwnershipChange(t *testing.T) {
	var scope, target AutomationResourceScope
	prerequisite, err := scope.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scope.OwnAfter(func() error { return nil }, prerequisite); err != nil {
		t.Fatal(err)
	}
	if err := prerequisite.Disown(); err == nil {
		t.Fatal("Disown succeeded for a resource with dependents")
	}
	if err := prerequisite.TransferTo(&target); err == nil {
		t.Fatal("TransferTo succeeded for a resource with dependents")
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceScopeCloseOrderDetectsDependencyCycle(t *testing.T) {
	first := &AutomationResource{}
	second := &AutomationResource{}
	first.after = []*AutomationResource{second}
	second.after = []*AutomationResource{first}
	if _, err := automationResourceCloseOrder([]*AutomationResource{first, second}); !errors.Is(err, ErrAutomationResourceDependencyCycle) {
		t.Fatalf("order error = %v, want dependency cycle", err)
	}
}

func TestAutomationResourceScopeOwnAfterRejectsReleasedPrerequisite(t *testing.T) {
	var scope AutomationResourceScope
	prerequisite, err := scope.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := prerequisite.Close(); err != nil {
		t.Fatal(err)
	}
	cleanupCalls := 0
	if _, err := scope.OwnAfter(func() error {
		cleanupCalls++
		return nil
	}, prerequisite); err == nil {
		t.Fatal("OwnAfter accepted a prerequisite no longer owned by the scope")
	}
	if cleanupCalls != 0 {
		t.Fatalf("cleanup calls = %d, want 0", cleanupCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceScopeOwnAfterRejectsRegistrationAfterClose(t *testing.T) {
	var scope AutomationResourceScope
	prerequisite, err := scope.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	cleanupCalls := 0
	if _, err := scope.OwnAfter(func() error {
		cleanupCalls++
		return nil
	}, prerequisite); err == nil {
		t.Fatal("OwnAfter succeeded after scope close")
	}
	if cleanupCalls != 0 {
		t.Fatalf("cleanup calls = %d, want 0", cleanupCalls)
	}
}


func TestAutomationResourceScopeMultiLevelDependenciesBlockDescendantsAndRetry(t *testing.T) {
	rootFailure := errors.New("root release failed")
	rootAttempts := 0
	var events []string
	var scope AutomationResourceScope

	root, err := scope.Own(func() error {
		rootAttempts++
		events = append(events, "root")
		if rootAttempts == 1 {
			return rootFailure
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	middle, err := scope.OwnAfter(func() error {
		events = append(events, "middle")
		return nil
	}, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scope.OwnAfter(func() error {
		events = append(events, "leaf")
		return nil
	}, middle); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.Own(func() error {
		events = append(events, "independent")
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := scope.Close(); !errors.Is(err, rootFailure) {
		t.Fatalf("first Close error = %v, want root failure", err)
	}
	if got, want := events, []string{"independent", "root"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first cleanup order = %v, want %v; descendants must remain untouched", got, want)
	}
	status := scope.Status()
	if status.PendingResources != 3 || status.CleanupComplete {
		t.Fatalf("status after prerequisite failure = %+v, want three pending resources", status)
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if got, want := events, []string{"independent", "root", "root", "middle", "leaf"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order across retry = %v, want %v", got, want)
	}
	status = scope.Status()
	if !status.CleanupComplete || status.PendingResources != 0 {
		t.Fatalf("status after retry = %+v, want complete", status)
	}
}

// Source: automation_resources_detach_test.go
func TestAutomationResourceDisownDetachesFromOpenScope(t *testing.T) {
	var scope AutomationResourceScope
	var cleanupCalls atomic.Int32
	resource, err := scope.Own(func() error {
		cleanupCalls.Add(1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(scope.resources); got != 1 {
		t.Fatalf("registered resources = %d, want 1", got)
	}
	if err := resource.Disown(); err != nil {
		t.Fatal(err)
	}
	if got := len(scope.resources); got != 0 {
		t.Fatalf("registered resources after Disown = %d, want 0", got)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if got := cleanupCalls.Load(); got != 0 {
		t.Fatalf("disowned cleanup calls = %d, want 0", got)
	}
}

func TestAutomationResourceEarlyCloseDetachesFromOpenScope(t *testing.T) {
	var scope AutomationResourceScope
	var cleanupCalls atomic.Int32
	resource, err := scope.Own(func() error {
		cleanupCalls.Add(1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := resource.Close(); err != nil {
		t.Fatal(err)
	}
	if got := len(scope.resources); got != 0 {
		t.Fatalf("registered resources after early Close = %d, want 0", got)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if got := cleanupCalls.Load(); got != 1 {
		t.Fatalf("cleanup calls = %d, want 1", got)
	}
}

func TestAutomationResourceDisownDuringScopeCloseIsRejected(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var scope AutomationResourceScope
	var transferredCalls atomic.Int32
	transferred, err := scope.Own(func() error {
		transferredCalls.Add(1)
		return nil
	})
	if err != nil { t.Fatal(err) }
	_, err = scope.Own(func() error { close(started); <-release; return nil })
	if err != nil { t.Fatal(err) }
	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	<-started
	if err := transferred.Disown(); err == nil {
		t.Fatal("Disown succeeded after Scope.Close had started")
	}
	close(release)
	if err := <-closeDone; err != nil { t.Fatal(err) }
	if got := transferredCalls.Load(); got != 1 {
		t.Fatalf("scope-owned cleanup calls = %d, want 1", got)
	}
	if len(scope.resources) != 0 { t.Fatalf("pending resources after close = %d, want 0", len(scope.resources)) }
}

func TestAutomationResourceScopeDisownRacingCloseHasSingleOwner(t *testing.T) {
	for i := 0; i < 128; i++ {
		var scope AutomationResourceScope
		var cleanupCalls atomic.Int32
		resource, err := scope.Own(func() error {
			cleanupCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var disownErr, closeErr error
		done := make(chan struct{}, 2)
		go func() {
			<-start
			disownErr = resource.Disown()
			done <- struct{}{}
		}()
		go func() {
			<-start
			closeErr = scope.Close()
			done <- struct{}{}
		}()
		close(start)
		<-done
		<-done
		if closeErr != nil {
			t.Fatalf("iteration %d scope Close: %v", i, closeErr)
		}
		calls := cleanupCalls.Load()
		if disownErr == nil && calls != 0 {
			t.Fatalf("iteration %d: Disown won but cleanup ran %d times", i, calls)
		}
		if disownErr != nil && calls != 1 {
			t.Fatalf("iteration %d: Close won but cleanup ran %d times", i, calls)
		}
		if len(scope.resources) != 0 {
			t.Fatalf("iteration %d: pending resources = %d, want 0", i, len(scope.resources))
		}
	}
}

// Source: automation_resources_direct_close_test.go
func TestAutomationResourceDirectCloseCannotBypassPrerequisite(t *testing.T) {
	var scope AutomationResourceScope
	prerequisiteCalls := 0
	dependentCalls := 0

	prerequisite, err := scope.Own(func() error {
		prerequisiteCalls++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	dependent, err := scope.OwnAfter(func() error {
		dependentCalls++
		return nil
	}, prerequisite)
	if err != nil {
		t.Fatal(err)
	}

	if err := dependent.Close(); !errors.Is(err, ErrAutomationResourceDependencyPending) {
		t.Fatalf("dependent Close = %v, want dependency-pending error", err)
	}
	if dependentCalls != 0 {
		t.Fatalf("dependent cleanup calls = %d, want 0", dependentCalls)
	}
	if dependent.isDone() {
		t.Fatal("dependent marked done while prerequisite is pending")
	}

	if err := prerequisite.Close(); err != nil {
		t.Fatalf("prerequisite Close: %v", err)
	}
	if err := dependent.Close(); err != nil {
		t.Fatalf("dependent Close after prerequisite: %v", err)
	}
	if prerequisiteCalls != 1 || dependentCalls != 1 {
		t.Fatalf("cleanup calls prerequisite=%d dependent=%d, want 1 each", prerequisiteCalls, dependentCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close after direct releases: %v", err)
	}
}

func TestAutomationResourceDirectCloseWaitsForPrerequisiteCleanupSuccess(t *testing.T) {
	prerequisiteFailure := errors.New("native prerequisite release failed")
	prerequisiteAttempts := 0
	dependentCalls := 0
	var scope AutomationResourceScope

	prerequisite, err := scope.Own(func() error {
		prerequisiteAttempts++
		if prerequisiteAttempts == 1 {
			return prerequisiteFailure
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	dependent, err := scope.OwnAfter(func() error {
		dependentCalls++
		return nil
	}, prerequisite)
	if err != nil {
		t.Fatal(err)
	}

	if err := prerequisite.Close(); !errors.Is(err, prerequisiteFailure) {
		t.Fatalf("first prerequisite Close = %v, want native failure", err)
	}
	if err := dependent.Close(); !errors.Is(err, ErrAutomationResourceDependencyPending) {
		t.Fatalf("dependent Close after prerequisite failure = %v, want dependency-pending", err)
	}
	if dependentCalls != 0 {
		t.Fatalf("dependent cleanup calls = %d, want 0", dependentCalls)
	}

	if err := prerequisite.Close(); err != nil {
		t.Fatalf("prerequisite retry: %v", err)
	}
	if err := dependent.Close(); err != nil {
		t.Fatalf("dependent Close after successful retry: %v", err)
	}
	if prerequisiteAttempts != 2 || dependentCalls != 1 {
		t.Fatalf("prerequisite attempts=%d dependent calls=%d, want 2 and 1", prerequisiteAttempts, dependentCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close: %v", err)
	}
}

func TestAutomationResourceDirectCloseCannotRaceAheadOfActivePrerequisite(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var scope AutomationResourceScope
	prerequisite, err := scope.Own(func() error {
		close(started)
		<-release
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	dependentCalls := 0
	dependent, err := scope.OwnAfter(func() error {
		dependentCalls++
		return nil
	}, prerequisite)
	if err != nil {
		t.Fatal(err)
	}

	prerequisiteDone := make(chan error, 1)
	go func() { prerequisiteDone <- prerequisite.Close() }()
	<-started
	if err := dependent.Close(); !errors.Is(err, ErrAutomationResourceDependencyPending) {
		t.Fatalf("dependent Close during prerequisite cleanup = %v, want dependency-pending", err)
	}
	if dependentCalls != 0 {
		t.Fatalf("dependent cleanup calls = %d, want 0", dependentCalls)
	}
	close(release)
	if err := <-prerequisiteDone; err != nil {
		t.Fatalf("prerequisite Close: %v", err)
	}
	if err := dependent.Close(); err != nil {
		t.Fatalf("dependent Close after prerequisite completion: %v", err)
	}
	if dependentCalls != 1 {
		t.Fatalf("dependent cleanup calls = %d, want 1", dependentCalls)
	}
}

// Source: automation_resources_failed_cleanup_transfer_chain_test.go
func TestAutomationResourceCleanupPanicRetriesUnderOriginalOwner(t *testing.T) {
	var source, target AutomationResourceScope
	var attempts atomic.Int32
	resource, err := source.Own(func() error {
		if attempts.Add(1) == 1 { panic(errors.New("native release panic")) }
		return nil
	})
	if err != nil { t.Fatal(err) }
	if err := source.Close(); !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("source Close = %v, want cleanup panic classification", err)
	}
	if resource.isDone() { t.Fatal("panicking cleanup was marked complete") }
	if err := resource.TransferTo(&target); err == nil {
		t.Fatal("transfer succeeded after source Close was requested")
	}
	if len(source.resources) != 1 || source.resources[0] != resource || len(target.resources) != 0 {
		t.Fatal("rejected transfer changed ownership")
	}
	if err := source.Close(); err != nil { t.Fatalf("source cleanup retry: %v", err) }
	if attempts.Load() != 2 || !resource.isDone() || len(source.resources) != 0 {
		t.Fatalf("attempts=%d done=%v source resources=%d, want 2/true/0", attempts.Load(), resource.isDone(), len(source.resources))
	}
}
func TestAutomationResourceFailedDependencyGroupRejectsTransferAfterClose(t *testing.T) {
	firstFailure := errors.New("dependent release failed once")
	var source, target AutomationResourceScope
	var prerequisiteAttempts, dependentAttempts atomic.Int32
	prerequisite, err := source.Own(func() error { prerequisiteAttempts.Add(1); return nil })
	if err != nil { t.Fatal(err) }
	dependent, err := source.OwnAfter(func() error {
		if dependentAttempts.Add(1) == 1 { return firstFailure }
		return nil
	}, prerequisite)
	if err != nil { t.Fatal(err) }
	if err := source.Close(); !errors.Is(err, firstFailure) { t.Fatalf("first source Close = %v", err) }
	if !prerequisite.isDone() || dependent.isDone() {
		t.Fatalf("dependency state prerequisite=%v dependent=%v, want true/false", prerequisite.isDone(), dependent.isDone())
	}
	if err := source.TransferResourcesTo(&target, dependent, prerequisite); err == nil {
		t.Fatal("group transfer succeeded after source Close was requested")
	}
	if len(source.resources) != 2 || len(target.resources) != 0 || prerequisite.owner != &source || dependent.owner != &source {
		t.Fatal("rejected group transfer changed ownership")
	}
	if err := source.Close(); err != nil { t.Fatalf("source cleanup retry: %v", err) }
	if prerequisiteAttempts.Load() != 1 || dependentAttempts.Load() != 2 || len(source.resources) != 0 {
		t.Fatalf("attempts prerequisite=%d dependent=%d resources=%d, want 1/2/0", prerequisiteAttempts.Load(), dependentAttempts.Load(), len(source.resources))
	}
}
func TestAutomationResourceFailedCleanupRejectsTransferRacingTargetClose(t *testing.T) {
	firstFailure := errors.New("transient cleanup failure")
	for iteration := 0; iteration < 256; iteration++ {
		var source, target AutomationResourceScope
		var attempts atomic.Int32
		resource, err := source.Own(func() error {
			if attempts.Add(1) == 1 { return firstFailure }
			return nil
		})
		if err != nil { t.Fatal(err) }
		if err := source.Close(); !errors.Is(err, firstFailure) { t.Fatalf("iteration %d source Close=%v", iteration, err) }
		start := make(chan struct{})
		transferDone := make(chan error, 1)
		targetCloseDone := make(chan error, 1)
		go func() { <-start; transferDone <- resource.TransferTo(&target) }()
		go func() { <-start; targetCloseDone <- target.Close() }()
		close(start)
		if err := <-transferDone; err == nil { t.Fatalf("iteration %d transfer succeeded after source Close", iteration) }
		if err := <-targetCloseDone; err != nil { t.Fatalf("iteration %d target Close: %v", iteration, err) }
		if len(source.resources) != 1 || source.resources[0] != resource || len(target.resources) != 0 || resource.owner != &source {
			t.Fatalf("iteration %d rejected transfer changed ownership", iteration)
		}
		if err := source.Close(); err != nil { t.Fatalf("iteration %d source retry: %v", iteration, err) }
		if attempts.Load() != 2 || !resource.isDone() || len(source.resources) != 0 {
			t.Fatalf("iteration %d attempts=%d done=%v resources=%d", iteration, attempts.Load(), resource.isDone(), len(source.resources))
		}
	}
}
func TestAutomationResourceFailedCleanupRetriesUnderOriginalOwner(t *testing.T) {
	firstFailure := errors.New("first release failed")
	var source, target AutomationResourceScope
	var attempts atomic.Int32
	resource, err := source.Own(func() error {
		if attempts.Add(1) == 1 { return firstFailure }
		return nil
	})
	if err != nil { t.Fatal(err) }
	if err := source.Close(); !errors.Is(err, firstFailure) { t.Fatalf("first source Close=%v", err) }
	if resource.isDone() || len(source.resources) != 1 { t.Fatal("source did not retain failed cleanup obligation") }
	if err := resource.TransferTo(&target); err == nil { t.Fatal("transfer succeeded after source Close was requested") }
	if len(source.resources) != 1 || len(target.resources) != 0 || resource.owner != &source { t.Fatal("rejected transfer changed ownership") }
	if err := source.Close(); err != nil { t.Fatalf("source cleanup retry: %v", err) }
	if attempts.Load() != 2 || !resource.isDone() || len(source.resources) != 0 { t.Fatalf("attempts=%d done=%v resources=%d", attempts.Load(), resource.isDone(), len(source.resources)) }
	if err := target.Close(); err != nil { t.Fatal(err) }
}
func TestAutomationResourceFailedCleanupSetRetriesUnderOriginalOwner(t *testing.T) {
	firstFailure := errors.New("first release failed")
	var source, target AutomationResourceScope
	var firstAttempts, secondAttempts atomic.Int32
	first, err := source.Own(func() error { if firstAttempts.Add(1) == 1 { return firstFailure }; return nil })
	if err != nil { t.Fatal(err) }
	second, err := source.Own(func() error { if secondAttempts.Add(1) == 1 { return firstFailure }; return nil })
	if err != nil { t.Fatal(err) }
	if err := source.Close(); !errors.Is(err, firstFailure) { t.Fatalf("first source Close=%v", err) }
	if first.isDone() || second.isDone() || len(source.resources) != 2 { t.Fatal("source did not retain failed cleanup set") }
	if err := source.TransferResourcesTo(&target, second, first); err == nil { t.Fatal("group transfer succeeded after source Close was requested") }
	if len(source.resources) != 2 || len(target.resources) != 0 || first.owner != &source || second.owner != &source { t.Fatal("rejected group transfer changed ownership") }
	if err := source.Close(); err != nil { t.Fatalf("source cleanup retry: %v", err) }
	if firstAttempts.Load() != 2 || secondAttempts.Load() != 2 || !first.isDone() || !second.isDone() || len(source.resources) != 0 {
		t.Fatalf("attempts=%d/%d done=%v/%v resources=%d", firstAttempts.Load(), secondAttempts.Load(), first.isDone(), second.isDone(), len(source.resources))
	}
	if err := target.Close(); err != nil { t.Fatal(err) }
}
func TestAutomationResourceCompleteGroupTransferRacingSourceClose(t *testing.T) {
	for iteration := 0; iteration < 256; iteration++ {
		var source, target AutomationResourceScope
		var prerequisiteCalls, dependentCalls atomic.Int32
		prerequisite, err := source.Own(func() error {
			prerequisiteCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		dependent, err := source.OwnAfter(func() error {
			dependentCalls.Add(1)
			return nil
		}, prerequisite)
		if err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		transferDone := make(chan error, 1)
		closeDone := make(chan error, 1)
		go func() {
			<-start
			transferDone <- source.TransferResourcesTo(&target, prerequisite, dependent)
		}()
		go func() {
			<-start
			closeDone <- source.Close()
		}()
		close(start)

		transferErr := <-transferDone
		if err := <-closeDone; err != nil {
			t.Fatalf("iteration %d source Close: %v", iteration, err)
		}
		if err := target.Close(); err != nil {
			t.Fatalf("iteration %d target Close: %v", iteration, err)
		}

		if got := prerequisiteCalls.Load(); got != 1 {
			t.Fatalf("iteration %d prerequisite cleanup calls=%d, want 1", iteration, got)
		}
		if got := dependentCalls.Load(); got != 1 {
			t.Fatalf("iteration %d dependent cleanup calls=%d, want 1", iteration, got)
		}
		if len(source.resources) != 0 || len(target.resources) != 0 {
			t.Fatalf("iteration %d completed scopes retained resources: source=%d target=%d", iteration, len(source.resources), len(target.resources))
		}
		if transferErr != nil && source.closeAttempt == nil {
			t.Fatalf("iteration %d transfer rejected but source close pass was not recorded", iteration)
		}
	}
}

// Source: automation_resources_in_progress_test.go
func TestAutomationResourceScopeReportsIndependentCleanupInProgress(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	cleanupFailure := errors.New("independent cleanup failed")
	cleanupAttempts := 0
	var scope AutomationResourceScope
	resource, err := scope.Own(func() error {
		cleanupAttempts++
		if cleanupAttempts == 1 {
			close(started)
			<-release
			return cleanupFailure
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	resourceCloseDone := make(chan error, 1)
	go func() { resourceCloseDone <- resource.Close() }()
	<-started

	scopeErr := scope.Close()
	if !errors.Is(scopeErr, ErrAutomationResourceCleanupInProgress) {
		t.Fatalf("scope Close error = %v, want cleanup-in-progress sentinel", scopeErr)
	}
	if resource.isDone() {
		t.Fatal("resource reported done while independent cleanup was blocked")
	}
	if err := scope.WaitForClose(); !errors.Is(err, ErrAutomationResourceCleanupInProgress) {
		t.Fatalf("WaitForClose error = %v, want cleanup-in-progress sentinel", err)
	}

	close(release)
	select {
	case err := <-resourceCloseDone:
		if !errors.Is(err, cleanupFailure) {
			t.Fatalf("independent resource Close error = %v, want %v", err, cleanupFailure)
		}
	case <-time.After(time.Second):
		t.Fatal("independent resource cleanup did not finish")
	}
	status := scope.Status()
	if status.OwnedResources != 1 || status.PendingResources != 1 || status.CleanupComplete {
		t.Fatalf("scope status after failed independent cleanup = %+v, want one retryable resource", status)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry after independent cleanup failure: %v", err)
	}
	if !resource.isDone() || cleanupAttempts != 2 {
		t.Fatalf("resource done=%v cleanup attempts=%d, want done after exactly two attempts", resource.isDone(), cleanupAttempts)
	}
	status = scope.Status()
	if !status.CleanupComplete || status.OwnedResources != 0 || status.PendingResources != 0 {
		t.Fatalf("scope status after successful retry = %+v, want complete cleanup", status)
	}
}

// Source: automation_resources_late_registration_cleanup_retry_test.go
func TestAutomationResourceScopeRetainsLateRegistrationCleanupFailure(t *testing.T) {
	outerStarted := make(chan struct{})
	releaseOuter := make(chan struct{})
	lateFailure := errors.New("late resource release failed once")
	lateAttempts := 0
	var scope AutomationResourceScope

	if _, err := scope.Own(func() error {
		close(outerStarted)
		<-releaseOuter
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	select {
	case <-outerStarted:
	case <-time.After(time.Second):
		t.Fatal("scope Close did not enter its cleanup callback")
	}

	lateResource, err := scope.Own(func() error {
		lateAttempts++
		if lateAttempts == 1 {
			return lateFailure
		}
		return nil
	})
	if lateResource != nil {
		t.Fatal("failed late cleanup unexpectedly returned an owned resource handle")
	}
	if !errors.Is(err, lateFailure) {
		t.Fatalf("late Own error = %v, want late cleanup failure", err)
	}
	if len(scope.resources) != 2 {
		t.Fatalf("registered resources during close = %d, want original plus retained late resource", len(scope.resources))
	}

	close(releaseOuter)
	select {
	case closeErr := <-closeDone:
		if closeErr != nil {
			t.Fatalf("outer Close error = %v; late Own reports its own failure", closeErr)
		}
	case <-time.After(time.Second):
		t.Fatal("outer Close did not finish")
	}

	status := scope.Status()
	if !status.CloseRequested || status.Closing || status.OwnedResources != 1 || status.PendingResources != 1 || status.CleanupComplete {
		t.Fatalf("status after first Close = %+v, want one retained late resource", status)
	}
	if len(scope.resources) != 1 {
		t.Fatalf("resources retained after first Close = %d, want 1", len(scope.resources))
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if lateAttempts != 2 {
		t.Fatalf("late cleanup attempts = %d, want 2", lateAttempts)
	}
	if status := scope.Status(); !status.CleanupComplete || status.OwnedResources != 0 || status.PendingResources != 0 {
		t.Fatalf("final status = %+v, want fully cleaned scope", status)
	}
}

// Source: automation_resources_lease_race_test.go
func TestAutomationResourceScopeCloseWaitsForEveryLease(t *testing.T) {
	var scope AutomationResourceScope
	var cleanups atomic.Int32
	if _, err := scope.Own(func() error {
		cleanups.Add(1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	const leases = 8
	releases := make([]func(), 0, leases)
	for i := 0; i < leases; i++ {
		release, err := scope.BeginUse()
		if err != nil {
			t.Fatalf("BeginUse %d: %v", i, err)
		}
		releases = append(releases, release)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	waitForAutomationScopeClosing(t, &scope)

	for i := 0; i < leases-1; i++ {
		releases[i]()
	}
	select {
	case err := <-closeDone:
		t.Fatalf("Close returned with one lease outstanding: %v", err)
	default:
	}
	if got := cleanups.Load(); got != 0 {
		t.Fatalf("cleanup ran before final lease release: %d", got)
	}

	releases[leases-1]()
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not finish after all leases were released")
	}
	if got := cleanups.Load(); got != 1 {
		t.Fatalf("cleanup calls=%d, want 1", got)
	}
}

func TestAutomationResourceScopeBeginUseRacingCloseHasSingleOutcome(t *testing.T) {
	for iteration := 0; iteration < 128; iteration++ {
		var scope AutomationResourceScope
		var cleanupCalls atomic.Int32
		if _, err := scope.Own(func() error {
			cleanupCalls.Add(1)
			return nil
		}); err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		var release func()
		var beginErr error
		beginDone := make(chan struct{})
		go func() {
			<-start
			release, beginErr = scope.BeginUse()
			close(beginDone)
		}()
		closeDone := make(chan error, 1)
		go func() {
			<-start
			closeDone <- scope.Close()
		}()
		close(start)
		<-beginDone

		if beginErr == nil {
			if release == nil {
				t.Fatalf("iteration %d: successful BeginUse returned nil release", iteration)
			}
			if got := cleanupCalls.Load(); got != 0 {
				t.Fatalf("iteration %d: cleanup ran while winning lease held: %d", iteration, got)
			}
			release()
		} else if release != nil {
			t.Fatalf("iteration %d: failed BeginUse returned release function", iteration)
		}

		select {
		case err := <-closeDone:
			if err != nil {
				t.Fatalf("iteration %d: Close: %v", iteration, err)
			}
		case <-time.After(time.Second):
			t.Fatalf("iteration %d: Close did not finish", iteration)
		}
		if got := cleanupCalls.Load(); got != 1 {
			t.Fatalf("iteration %d: cleanup calls=%d, want 1", iteration, got)
		}
		if scope.activeUses != 0 {
			t.Fatalf("iteration %d: activeUses=%d, want 0", iteration, scope.activeUses)
		}
	}
}

// Source: automation_resources_lease_test.go
func waitForAutomationScopeClosing(t *testing.T, scope *AutomationResourceScope) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		scope.mu.Lock()
		closing := scope.closing
		scope.mu.Unlock()
		if closing {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("scope.Close did not enter closing state")
}

func TestAutomationResourceDisownRejectsActiveScopeUse(t *testing.T) {
	var scope AutomationResourceScope
	var cleanupCalls atomic.Int32
	resource, err := scope.Own(func() error {
		cleanupCalls.Add(1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	release, err := scope.BeginUse()
	if err != nil {
		t.Fatal(err)
	}
	if err := resource.Disown(); err == nil {
		t.Fatal("Disown succeeded while the owning scope had an active-use lease")
	}
	if got := scope.Status().OwnedResources; got != 1 {
		t.Fatalf("owned resources after rejected Disown=%d, want 1", got)
	}
	if got := cleanupCalls.Load(); got != 0 {
		t.Fatalf("cleanup ran during active lease: %d", got)
	}

	release()
	if err := resource.Disown(); err != nil {
		t.Fatalf("Disown after lease release: %v", err)
	}
	if got := scope.Status().OwnedResources; got != 0 {
		t.Fatalf("owned resources after Disown=%d, want 0", got)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope.Close: %v", err)
	}
	if got := cleanupCalls.Load(); got != 0 {
		t.Fatalf("disowned resource cleanup calls=%d, want 0", got)
	}
}

func TestAutomationResourceScopeCloseWaitsForActiveUse(t *testing.T) {
	var scope AutomationResourceScope
	var cleanups atomic.Int32
	if _, err := scope.Own(func() error {
		cleanups.Add(1)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	release, err := scope.BeginUse()
	if err != nil {
		t.Fatal(err)
	}
	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	waitForAutomationScopeClosing(t, &scope)

	if got := cleanups.Load(); got != 0 {
		t.Fatalf("cleanup ran with active lease: %d", got)
	}
	if _, err := scope.BeginUse(); err == nil {
		t.Fatal("BeginUse succeeded after Close began")
	}
	select {
	case err := <-closeDone:
		t.Fatalf("Close returned before lease release: %v", err)
	default:
	}

	release()
	release() // idempotent release must not underflow the active-use count.
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close after release: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not resume after final lease release")
	}
	if got := cleanups.Load(); got != 1 {
		t.Fatalf("cleanup calls=%d, want 1", got)
	}
}

func TestAutomationResourceScopeOwnDuringActiveUseIsDeferredToClose(t *testing.T) {
	var scope AutomationResourceScope
	release, err := scope.BeginUse()
	if err != nil {
		t.Fatal(err)
	}
	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	waitForAutomationScopeClosing(t, &scope)

	var cleaned atomic.Int32
	if _, err := scope.Own(func() error {
		cleaned.Add(1)
		return nil
	}); err != nil {
		t.Fatalf("Own during active lease: %v", err)
	}
	if got := cleaned.Load(); got != 0 {
		t.Fatalf("late resource cleaned before active use ended: %d", got)
	}
	release()
	select {
	case err := <-closeDone:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not finish after lease release")
	}
	if got := cleaned.Load(); got != 1 {
		t.Fatalf("cleanup calls=%d, want 1", got)
	}
}

func TestAutomationResourceScopeBeginUseRejectsClosedScope(t *testing.T) {
	var scope AutomationResourceScope
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.BeginUse(); err == nil {
		t.Fatal("BeginUse succeeded on closed scope")
	}
	if _, err := (*AutomationResourceScope)(nil).BeginUse(); err == nil {
		t.Fatal("nil scope unexpectedly accepted")
	}
}

// Source: automation_resources_ownership_invariant_test.go
// assertAutomationResourceOwnershipInvariant checks a quiescent snapshot.
// Every live resource must occur exactly once in its owner's registry, and
// every unfinished dependency edge must remain inside that same scope.
func assertAutomationResourceOwnershipInvariant(t *testing.T, scopes ...*AutomationResourceScope) {
	t.Helper()

	registries := make(map[*AutomationResourceScope]map[*AutomationResource]int, len(scopes))
	for _, scope := range scopes {
		if scope == nil {
			t.Fatal("invariant check received nil scope")
		}
		scope.mu.Lock()
		snapshot := append([]*AutomationResource(nil), scope.resources...)
		scope.mu.Unlock()

		entries := make(map[*AutomationResource]int, len(snapshot))
		for _, resource := range snapshot {
			if resource == nil {
				t.Fatal("scope registry contains nil resource")
			}
			entries[resource]++
			if entries[resource] > 1 {
				t.Fatalf("scope %p contains duplicate resource %p", scope, resource)
			}
		}
		registries[scope] = entries
	}

	for scope, entries := range registries {
		for resource := range entries {
			resource.mu.Lock()
			owner, done, cleanup := resource.owner, resource.done, resource.cleanup
			dependencies := append([]*AutomationResource(nil), resource.after...)
			resource.mu.Unlock()

			if owner != scope {
				t.Fatalf("resource %p registry owner=%p, want scope %p", resource, owner, scope)
			}
			if done || cleanup == nil {
				t.Fatalf("scope %p retains completed or cleanup-less resource %p", scope, resource)
			}
			for _, dependency := range dependencies {
				if dependency == nil {
					t.Fatalf("resource %p has nil dependency", resource)
				}
				dependency.mu.Lock()
				dependencyDone, dependencyOwner := dependency.done, dependency.owner
				dependency.mu.Unlock()
				if dependencyDone {
					continue
				}
				if dependencyOwner != scope {
					t.Fatalf("unfinished dependency edge %p -> %p crosses scope boundary: dependent owner=%p prerequisite owner=%p", resource, dependency, scope, dependencyOwner)
				}
				if _, exists := entries[dependency]; !exists {
					t.Fatalf("unfinished prerequisite %p is absent from dependent's owner registry %p", dependency, scope)
				}
			}
		}
	}
}

func TestAutomationResourceOwnershipInvariantAcrossTransferFailureAndRetry(t *testing.T) {
	transient := errors.New("root cleanup temporarily unavailable")
	var source, target AutomationResourceScope
	rootAttempts := 0

	root, err := source.Own(func() error {
		rootAttempts++
		if rootAttempts == 1 {
			return transient
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	middle, err := source.OwnAfter(func() error { return nil }, root)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := source.OwnAfter(func() error { return nil }, middle)
	if err != nil {
		t.Fatal(err)
	}
	assertAutomationResourceOwnershipInvariant(t, &source, &target)

	if err := source.TransferResourcesTo(&target, root, middle); !errors.Is(err, ErrAutomationResourceTransferGroupIncomplete) {
		t.Fatalf("partial transfer error=%v, want incomplete-group error", err)
	}
	assertAutomationResourceOwnershipInvariant(t, &source, &target)

	if err := source.TransferResourcesTo(&target, leaf, middle, root); err != nil {
		t.Fatalf("complete group transfer: %v", err)
	}
	assertAutomationResourceOwnershipInvariant(t, &source, &target)

	if err := target.Close(); !errors.Is(err, transient) || !errors.Is(err, ErrAutomationResourceDependencyPending) {
		t.Fatalf("first target Close=%v, want root failure and pending dependent", err)
	}
	assertAutomationResourceOwnershipInvariant(t, &source, &target)

	if err := target.Close(); err != nil {
		t.Fatalf("target retry Close: %v", err)
	}
	assertAutomationResourceOwnershipInvariant(t, &source, &target)
	if len(source.resources) != 0 || len(target.resources) != 0 {
		t.Fatalf("closed registries not empty: source=%d target=%d", len(source.resources), len(target.resources))
	}
}

// Source: automation_resources_panic_classification_test.go
func TestAutomationResourceCleanupPanicHasStableClassificationAndRetry(t *testing.T) {
	panicCause := errors.New("native Release panic")
	attempts := 0
	var scope AutomationResourceScope
	resource, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			panic(panicCause)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	err = scope.Close()
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("first Close error = %v, want cleanup-panic classification", err)
	}
	if !errors.Is(err, panicCause) {
		t.Fatalf("first Close error = %v, want original panic cause", err)
	}
	if resource.isDone() {
		t.Fatal("resource marked done after panicking cleanup")
	}
	if got := len(scope.resources); got != 1 {
		t.Fatalf("pending resources = %d, want 1", got)
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !resource.isDone() {
		t.Fatal("resource not marked done after successful retry")
	}
	if attempts != 2 {
		t.Fatalf("cleanup attempts = %d, want 2", attempts)
	}
}

func TestAutomationResourceCleanupNonErrorPanicHasStableClassification(t *testing.T) {
	const payload = "unexpected native cleanup state"
	err := runAutomationResourceCleanup(func() error {
		panic(payload)
	})
	if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("cleanup error = %v, want cleanup-panic classification", err)
	}
	var panicErr *AutomationResourceCleanupPanicError
	if !errors.As(err, &panicErr) || panicErr.Value != payload {
		t.Fatalf("cleanup panic payload was not preserved: %#v", panicErr)
	}
	if err == nil || err.Error() == "" {
		t.Fatal("cleanup panic should produce a descriptive error")
	}
}

func TestAutomationResourceCleanupPanicNilIsClassified(t *testing.T) {
	const helperEnv = "GOVBA_RESOURCE_PANICNIL_HELPER"
	if os.Getenv(helperEnv) == "1" {
		err := runAutomationResourceCleanup(func() error {
			panic(nil)
		})
		if !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
			t.Fatalf("panic(nil) error = %v, want cleanup-panic classification", err)
		}
		var panicErr *AutomationResourceCleanupPanicError
		if !errors.As(err, &panicErr) {
			t.Fatalf("panic(nil) error %T does not expose AutomationResourceCleanupPanicError", err)
		}
		if panicErr.Value != nil {
			t.Fatalf("GODEBUG=panicnil=1 should preserve nil payload, got %#v", panicErr.Value)
		}
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestAutomationResourceCleanupPanicNilIsClassified$")
	env := os.Environ()
	found := false
	for i, entry := range env {
		if strings.HasPrefix(entry, "GODEBUG=") {
			env[i] = "GODEBUG=panicnil=1"
			found = true
			break
		}
	}
	if !found {
		env = append(env, "GODEBUG=panicnil=1")
	}
	cmd.Env = append(env, helperEnv+"=1")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("panicnil compatibility subprocess failed: %v\n%s", err, output)
	}
}


type panickingAutomationCleanupStringer struct{}

func (panickingAutomationCleanupStringer) String() string { panic("cleanup String panic") }

func TestAutomationResourceCleanupPanicErrorFormattingCannotRepanic(t *testing.T) {
	err := &AutomationResourceCleanupPanicError{Value: panickingAutomationCleanupStringer{}}
	message := err.Error()
	if !strings.Contains(message, "formatting panicked") {
		t.Fatalf("cleanup panic diagnostic = %q, want safe formatting fallback", message)
	}
}

// Source: automation_resources_panic_dependency_retry_test.go
func TestAutomationResourceDependencyCleanupPanicPreservesRetryOrder(t *testing.T) {
	panicCause := errors.New("native SAFEARRAY release panic")
	var events []string
	prerequisiteAttempts := 0
	dependentAttempts := 0
	var scope AutomationResourceScope

	prerequisite, err := scope.Own(func() error {
		prerequisiteAttempts++
		events = append(events, "prerequisite")
		if prerequisiteAttempts == 1 {
			panic(panicCause)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = scope.OwnAfter(func() error {
		dependentAttempts++
		events = append(events, "dependent")
		return nil
	}, prerequisite)
	if err != nil {
		t.Fatal(err)
	}

	firstErr := scope.Close()
	if !errors.Is(firstErr, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("first Close error = %v, want panic classification", firstErr)
	}
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first Close error = %v, want original panic cause", firstErr)
	}
	if dependentAttempts != 0 {
		t.Fatalf("dependent cleanup attempts = %d, want 0 while prerequisite is pending", dependentAttempts)
	}
	if got, want := events, []string{"prerequisite"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first cleanup order = %v, want %v", got, want)
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if got, want := events, []string{"prerequisite", "prerequisite", "dependent"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order across retry = %v, want %v", got, want)
	}
	if prerequisiteAttempts != 2 || dependentAttempts != 1 {
		t.Fatalf("attempts prerequisite=%d dependent=%d, want 2 and 1", prerequisiteAttempts, dependentAttempts)
	}
}


func TestAutomationResourceScopeAggregatesIndependentCleanupPanicsAndRetriesAll(t *testing.T) {
	firstPanic := errors.New("first registered resource cleanup panic")
	secondPanic := errors.New("second registered resource cleanup panic")
	firstAttempts := 0
	secondAttempts := 0
	var events []string
	var scope AutomationResourceScope

	if _, err := scope.Own(func() error {
		firstAttempts++
		events = append(events, "first")
		if firstAttempts == 1 {
			panic(firstPanic)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.Own(func() error {
		secondAttempts++
		events = append(events, "second")
		if secondAttempts == 1 {
			panic(secondPanic)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	firstErr := scope.Close()
	if !errors.Is(firstErr, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("first Close error = %v, want cleanup panic classification", firstErr)
	}
	if !errors.Is(firstErr, firstPanic) {
		t.Fatalf("first Close error = %v, want first panic cause", firstErr)
	}
	if !errors.Is(firstErr, secondPanic) {
		t.Fatalf("first Close error = %v, want second panic cause", firstErr)
	}
	if got, want := events, []string{"second", "first"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first cleanup order = %v, want %v", got, want)
	}
	status := scope.Status()
	if !status.CloseRequested || status.CleanupComplete || status.PendingResources != 2 {
		t.Fatalf("status after two cleanup panics = %+v, want close requested, incomplete, two pending", status)
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if got, want := events, []string{"second", "first", "second", "first"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order across retry = %v, want %v", got, want)
	}
	if firstAttempts != 2 || secondAttempts != 2 {
		t.Fatalf("cleanup attempts first=%d second=%d, want 2 each", firstAttempts, secondAttempts)
	}
	status = scope.Status()
	if !status.CleanupComplete || status.PendingResources != 0 || status.OwnedResources != 0 {
		t.Fatalf("status after successful retry = %+v, want complete with no owned resources", status)
	}
}

// Source: automation_resources_retry_pruning_test.go
func TestAutomationResourceScopeRetryRetainsOnlyFailedResources(t *testing.T) {
	transient := errors.New("one transient cleanup failure")
	failedAttempts := 0
	successAttempts := 0
	var scope AutomationResourceScope
	failed, err := scope.Own(func() error {
		failedAttempts++
		if failedAttempts == 1 { return transient }
		return nil
	})
	if err != nil { t.Fatal(err) }
	_, err = scope.Own(func() error { successAttempts++; return nil })
	if err != nil { t.Fatal(err) }

	if err := scope.Close(); !errors.Is(err, transient) { t.Fatalf("first Close error = %v", err) }
	if len(scope.resources) != 1 || scope.resources[0] != failed {
		t.Fatalf("pending resources = %d, want only the failed resource", len(scope.resources))
	}
	if err := scope.Close(); err != nil { t.Fatalf("retry Close: %v", err) }
	if len(scope.resources) != 0 { t.Fatalf("resources after successful retry = %d, want 0", len(scope.resources)) }
	if failedAttempts != 2 || successAttempts != 1 {
		t.Fatalf("attempts failed=%d success=%d, want 2 and 1", failedAttempts, successAttempts)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if failedAttempts != 2 || successAttempts != 1 { t.Fatal("completed cleanup callbacks were repeated") }
}

// Source: automation_resources_status_inflight_test.go
func TestAutomationResourceScopeStatusDuringActiveCleanupPass(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var scope AutomationResourceScope

	if _, err := scope.Own(func() error {
		close(started)
		<-release
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	<-started

	status := scope.Status()
	if !status.CloseRequested {
		t.Fatal("CloseRequested = false while cleanup callback is active")
	}
	if !status.Closing {
		t.Fatal("Closing = false while cleanup callback is active")
	}
	if status.ActiveUses != 0 {
		t.Fatalf("ActiveUses = %d, want 0", status.ActiveUses)
	}
	if status.OwnedResources != 1 || status.PendingResources != 1 {
		t.Fatalf("resource counts = owned:%d pending:%d, want 1/1", status.OwnedResources, status.PendingResources)
	}
	if status.CleanupComplete {
		t.Fatal("CleanupComplete = true while cleanup callback is blocked")
	}
	if status.LastCloseError != nil {
		t.Fatalf("LastCloseError = %v before pass completion, want nil", status.LastCloseError)
	}

	close(release)
	if err := <-closeDone; err != nil {
		t.Fatalf("Close: %v", err)
	}

	status = scope.Status()
	if !status.CloseRequested || status.Closing || status.ActiveUses != 0 {
		t.Fatalf("terminal lifecycle status = %+v", status)
	}
	if status.OwnedResources != 0 || status.PendingResources != 0 || !status.CleanupComplete {
		t.Fatalf("terminal cleanup status = %+v", status)
	}
	if status.LastCloseError != nil {
		t.Fatalf("LastCloseError after successful cleanup = %v", status.LastCloseError)
	}
}

// Source: automation_resources_test.go
func TestAutomationResourceScopeClosesInReverseOrderOnce(t *testing.T) {
	var order []int
	var scope AutomationResourceScope
	for i := 1; i <= 3; i++ {
		n := i
		if _, err := scope.Own(func() error {
			order = append(order, n)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if want := []int{3, 2, 1}; !reflect.DeepEqual(order, want) {
		t.Fatalf("cleanup order=%v want %v", order, want)
	}
}

func TestAutomationResourceCanCloseEarlyOrTransferOwnership(t *testing.T) {
	var closed, transferred int
	var scope AutomationResourceScope
	early, err := scope.Own(func() error {
		closed++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	owned, err := scope.Own(func() error {
		transferred++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := early.Close(); err != nil {
		t.Fatal(err)
	}
	if err := early.Close(); err != nil {
		t.Fatal(err)
	}
	if err := owned.Disown(); err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if closed != 1 || transferred != 0 {
		t.Fatalf("closed=%d transferred=%d", closed, transferred)
	}
	if err := owned.Disown(); err == nil {
		t.Fatal("expected repeated transfer to fail")
	}
}

func TestAutomationResourceScopeContinuesAfterCleanupErrors(t *testing.T) {
	wantErr := errors.New("release failed")
	var order []int
	var scope AutomationResourceScope
	_, _ = scope.Own(func() error {
		order = append(order, 1)
		return nil
	})
	_, _ = scope.Own(func() error {
		order = append(order, 2)
		return wantErr
	})
	_, _ = scope.Own(func() error {
		order = append(order, 3)
		return nil
	})
	err := scope.Close()
	if !errors.Is(err, wantErr) {
		t.Fatalf("Close error=%v; want wrapped cleanup error", err)
	}
	if !reflect.DeepEqual(order, []int{3, 2, 1}) {
		t.Fatalf("cleanup order=%v", order)
	}
}

func TestAutomationResourceScopeCleansLateRegistrationImmediately(t *testing.T) {
	var scope AutomationResourceScope
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	cleaned := false
	if _, err := scope.Own(func() error {
		cleaned = true
		return nil
	}); err == nil {
		t.Fatal("expected closed-scope error")
	}
	if !cleaned {
		t.Fatal("late resource was not immediately cleaned")
	}
}

func TestAutomationResourceRejectsNilCleanup(t *testing.T) {
	var scope AutomationResourceScope
	if _, err := scope.Own(nil); err == nil {
		t.Fatal("expected nil cleanup error")
	}
}

func TestAutomationResourceScopeConcurrentCloseWaitsForCleanup(t *testing.T) {
	var scope AutomationResourceScope
	started := make(chan struct{})
	release := make(chan struct{})
	_, err := scope.Own(func() error {
		close(started)
		<-release
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = scope.Close()
	}()
	<-started
	secondDone := make(chan struct{})
	go func() {
		_ = scope.Close()
		close(secondDone)
	}()
	select {
	case <-secondDone:
	case <-time.After(time.Second):
		t.Fatal("reentrant-safe concurrent Close did not return")
	}
	select {
	case <-started:
	default:
		t.Fatal("cleanup did not start")
	}
	close(release)
	wg.Wait()
}


func TestAutomationResourceRetriesCleanupAfterFailure(t *testing.T) {
	wantErr := errors.New("transient release failure")
	attempts := 0
	resource := &AutomationResource{cleanup: func() error {
		attempts++
		if attempts == 1 {
			return wantErr
		}
		return nil
	}}
	if err := resource.Close(); !errors.Is(err, wantErr) {
		t.Fatalf("first Close error = %v, want transient failure", err)
	}
	if resource.isDone() {
		t.Fatal("resource marked done after failed cleanup")
	}
	if err := resource.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !resource.isDone() || attempts != 2 {
		t.Fatalf("done=%v attempts=%d, want true and 2", resource.isDone(), attempts)
	}
	if err := resource.Close(); err != nil || attempts != 2 {
		t.Fatalf("Close after success: err=%v attempts=%d", err, attempts)
	}
}

func TestAutomationResourceScopeRetriesFailedCleanup(t *testing.T) {
	wantErr := errors.New("transient SAFEARRAY destroy failure")
	attempts := 0
	var scope AutomationResourceScope
	_, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			return wantErr
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); !errors.Is(err, wantErr) {
		t.Fatalf("first scope Close error = %v, want transient failure", err)
	}
	if attempts != 1 {
		t.Fatalf("cleanup attempts after first Close = %d, want 1", attempts)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("second scope Close retry: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("cleanup attempts after retry = %d, want 2", attempts)
	}
	if err := scope.Close(); err != nil || attempts != 2 {
		t.Fatalf("third scope Close: err=%v attempts=%d", err, attempts)
	}
}

func TestAutomationResourceScopeKeepsFailedResourcesWhileReleasingOthers(t *testing.T) {
	wantErr := errors.New("first resource transient failure")
	attempts := 0
	var order []string
	var scope AutomationResourceScope
	_, _ = scope.Own(func() error {
		order = append(order, "retry")
		attempts++
		if attempts == 1 {
			return wantErr
		}
		return nil
	})
	_, _ = scope.Own(func() error {
		order = append(order, "release-once")
		return nil
	})
	if err := scope.Close(); !errors.Is(err, wantErr) {
		t.Fatalf("first Close error = %v, want transient failure", err)
	}
	if !reflect.DeepEqual(order, []string{"release-once", "retry"}) {
		t.Fatalf("first cleanup order = %v", order)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !reflect.DeepEqual(order, []string{"release-once", "retry", "retry"}) {
		t.Fatalf("cleanup order after retry = %v", order)
	}
}


func TestAutomationResourceScopeRetainsFailedLateRegistrationForRetry(t *testing.T) {
	wantErr := errors.New("late cleanup transient failure")
	attempts := 0
	var scope AutomationResourceScope
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			return wantErr
		}
		return nil
	}); !errors.Is(err, wantErr) {
		t.Fatalf("late Own error = %v, want transient cleanup failure", err)
	}
	if attempts != 1 {
		t.Fatalf("late cleanup attempts = %d, want 1", attempts)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope retry after late registration: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("late cleanup attempts after retry = %d, want 2", attempts)
	}
}


func TestAutomationResourceConcurrentCloseRunsCleanupOnce(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var calls int
	resource := &AutomationResource{cleanup: func() error {
		calls++
		close(started)
		<-release
		return nil
	}}
	firstDone := make(chan error, 1)
	go func() { firstDone <- resource.Close() }()
	<-started
	secondDone := make(chan error, 1)
	go func() { secondDone <- resource.Close() }()
	select {
	case err := <-secondDone:
		if err != nil { t.Fatalf("concurrent Close: %v", err) }
	case <-time.After(time.Second):
		t.Fatal("concurrent Close blocked behind active cleanup")
	}
	close(release)
	if err := <-firstDone; err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if calls != 1 || !resource.isDone() {
		t.Fatalf("cleanup calls=%d done=%v, want 1 and true", calls, resource.isDone())
	}
}

func TestAutomationResourceCleanupDoesNotHoldResourceMutex(t *testing.T) {
	var resource *AutomationResource
	resource = &AutomationResource{cleanup: func() error {
		if resource.isDone() {
			t.Fatal("resource reported done before cleanup succeeded")
		}
		return nil
	}}
	if err := resource.Close(); err != nil {
		t.Fatal(err)
	}
	if !resource.isDone() {
		t.Fatal("resource not marked done after cleanup")
	}
}

func TestAutomationResourceDisownRejectsInFlightCleanup(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	resource := &AutomationResource{cleanup: func() error {
		close(started)
		<-release
		return nil
	}}
	closeDone := make(chan error, 1)
	go func() { closeDone <- resource.Close() }()
	<-started
	if err := resource.Disown(); err == nil {
		t.Fatal("Disown succeeded while cleanup was in flight")
	}
	close(release)
	if err := <-closeDone; err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceScopeRetryPreservesReverseReleaseOrder(t *testing.T) {
	var order []string
	attempts := map[string]int{}
	var scope AutomationResourceScope
	for _, name := range []string{"a", "b", "c"} {
		name := name
		_, err := scope.Own(func() error {
			order = append(order, name)
			attempts[name]++
			if name == "a" && attempts[name] == 1 || name == "c" && attempts[name] == 1 {
				return errors.New(name + " transient failure")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := scope.Close(); err == nil {
		t.Fatal("expected first close to report failures")
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	want := []string{"c", "b", "a", "c", "a"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("cleanup order=%v want %v", order, want)
	}
}

func TestAutomationResourceScopeConcurrentOwnAndCloseDoNotLeak(t *testing.T) {
	var scope AutomationResourceScope
	const workers = 64
	start := make(chan struct{})
	var wg sync.WaitGroup
	var cleaned atomic.Int32
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			resource, err := scope.Own(func() error {
				cleaned.Add(1)
				return nil
			})
			if err != nil {
				if resource != nil {
					errs <- errors.New("late Own returned both resource and error")
				}
				if !strings.Contains(err.Error(), "already closed") {
					errs <- err
				}
				return
			}
			if resource == nil {
				errs <- errors.New("successful Own returned nil resource")
			}
		}()
	}
	close(start)
	if err := scope.Close(); err != nil {
		t.Errorf("scope Close: %v", err)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if got := cleaned.Load(); got != workers {
		t.Fatalf("cleanup count = %d, want %d", got, workers)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("final scope Close: %v", err)
	}
	if got := cleaned.Load(); got != workers {
		t.Fatalf("cleanup count after repeated Close = %d, want %d", got, workers)
	}
}

func TestAutomationResourceConcurrentCloseFailureIsRetryable(t *testing.T) {
	transient := errors.New("transient cleanup failure")
	var attempts atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	resource := &AutomationResource{cleanup: func() error {
		attempt := attempts.Add(1)
		if attempt == 1 {
			close(started)
			<-release
			return transient
		}
		return nil
	}}
	first := make(chan error, 1)
	go func() { first <- resource.Close() }()
	<-started
	second := make(chan error, 1)
	go func() { second <- resource.Close() }()
	select {
	case err := <-second:
		if err != nil { t.Fatalf("concurrent Close: %v", err) }
	case <-time.After(time.Second):
		t.Fatal("concurrent Close blocked behind active cleanup")
	}
	close(release)
	if err := <-first; !errors.Is(err, transient) {
		t.Fatalf("first Close error = %v, want transient error", err)
	}
	if resource.isDone() {
		t.Fatal("resource marked done after failed cleanup")
	}
	if err := resource.Close(); err != nil {
		t.Fatalf("retry after concurrent failure: %v", err)
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("cleanup attempts = %d, want 2", got)
	}
}



func TestAutomationResourceCleanupCanRecursivelyCloseResource(t *testing.T) {
	var resource *AutomationResource
	var calls int
	resource=&AutomationResource{cleanup:func() error {
		calls++
		return resource.Close()
	}}
	done:=make(chan error,1)
	go func(){done<-resource.Close()}()
	select {
	case err:=<-done:
		if err!=nil {t.Fatalf("Close: %v",err)}
	case <-time.After(time.Second):
		t.Fatal("recursive resource Close deadlocked")
	}
	if calls!=1 || !resource.isDone() {t.Fatalf("cleanup calls=%d done=%v",calls,resource.isDone())}
}

func TestAutomationResourceScopeCleanupCanRecursivelyCloseScope(t *testing.T) {
	var scope AutomationResourceScope
	var calls int
	_,err:=scope.Own(func() error {
		calls++
		return scope.Close()
	})
	if err!=nil {t.Fatal(err)}
	done:=make(chan error,1)
	go func(){done<-scope.Close()}()
	select {
	case err:=<-done:
		if err!=nil {t.Fatalf("Close: %v",err)}
	case <-time.After(time.Second):
		t.Fatal("recursive scope Close deadlocked")
	}
	if calls!=1 {t.Fatalf("cleanup calls=%d, want 1",calls)}
	if err:=scope.Close();err!=nil {t.Fatal(err)}
	if calls!=1 {t.Fatal("recursive Close repeated successful cleanup")}
}


func TestAutomationResourceScopeRetainsLateOwnFailureDuringClose(t *testing.T) {
	started:=make(chan struct{})
	release:=make(chan struct{})
	var scope AutomationResourceScope
	_,err:=scope.Own(func() error {
		close(started)
		<-release
		return nil
	})
	if err!=nil {t.Fatal(err)}
	firstDone:=make(chan error,1)
	go func(){firstDone<-scope.Close()}()
	<-started

	transient:=errors.New("late resource release failed once")
	attempts:=0
	_,ownErr:=scope.Own(func() error {
		attempts++
		if attempts==1 {return transient}
		return nil
	})
	if !errors.Is(ownErr,transient) {t.Fatalf("late Own error=%v, want transient failure",ownErr)}
	close(release)
	if err:=<-firstDone;err!=nil {t.Fatalf("outer Close: %v",err)}
	if attempts!=1 {t.Fatalf("late cleanup attempts=%d, want 1",attempts)}
	if err:=scope.Close();err!=nil {t.Fatalf("retry Close: %v",err)}
	if attempts!=2 {t.Fatalf("late cleanup attempts after retry=%d, want 2",attempts)}
}

func TestAutomationResourceDisownAndCloseRaceHasSingleOwner(t *testing.T) {
	for i:=0;i<128;i++ {
		var calls atomic.Int32
		resource:=&AutomationResource{cleanup:func() error {calls.Add(1);return nil}}
		start:=make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		var disownErr,closeErr error
		go func(){defer wg.Done();<-start;disownErr=resource.Disown()}()
		go func(){defer wg.Done();<-start;closeErr=resource.Close()}()
		close(start)
		wg.Wait()
		if closeErr!=nil {t.Fatalf("iteration %d Close: %v",i,closeErr)}
		got:=calls.Load()
		if disownErr==nil {
			if got!=0 {t.Fatalf("iteration %d: Disown won but cleanup ran %d times",i,got)}
		} else if got!=1 {
			t.Fatalf("iteration %d: Close won but cleanup ran %d times",i,got)
		}
	}
}

func TestAutomationResourceRetriesCleanupAfterPanic(t *testing.T) {
	panicCause := errors.New("native Release panicked")
	var attempts int
	resource := &AutomationResource{cleanup: func() error {
		attempts++
		if attempts == 1 {
			panic(panicCause)
		}
		return nil
	}}

	if err := resource.Close(); !errors.Is(err, panicCause) {
		t.Fatalf("first Close error = %v, want panic cause", err)
	}
	if resource.isDone() {
		t.Fatal("resource marked done after cleanup panic")
	}
	resource.mu.Lock()
	closing := resource.closing
	resource.mu.Unlock()
	if closing {
		t.Fatal("resource remained in closing state after cleanup panic")
	}
	if err := resource.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !resource.isDone() || attempts != 2 {
		t.Fatalf("done=%v attempts=%d, want true and 2", resource.isDone(), attempts)
	}
	if err := resource.Close(); err != nil || attempts != 2 {
		t.Fatalf("Close after success: err=%v attempts=%d", err, attempts)
	}
}

func TestAutomationResourceScopeRetriesPanickingCleanup(t *testing.T) {
	panicCause := errors.New("SAFEARRAY destroy panicked")
	var attempts, siblingAttempts int
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error {
		siblingAttempts++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			panic(panicCause)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := scope.Close(); !errors.Is(err, panicCause) {
		t.Fatalf("first scope Close error = %v, want panic cause", err)
	}
	if attempts != 1 || siblingAttempts != 1 {
		t.Fatalf("cleanup attempts after panic = panicking:%d sibling:%d, want 1/1", attempts, siblingAttempts)
	}
	if len(scope.resources) != 1 {
		t.Fatalf("pending resources after panic = %d, want only the panicking leaf", len(scope.resources))
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry: %v", err)
	}
	if attempts != 2 || siblingAttempts != 1 || len(scope.resources) != 0 {
		t.Fatalf("cleanup attempts=%d sibling=%d pending=%d, want 2/1/0", attempts, siblingAttempts, len(scope.resources))
	}
}

func TestAutomationResourceConvertsNonErrorPanicToRetryableFailure(t *testing.T) {
	var attempts int
	resource := &AutomationResource{cleanup: func() error {
		attempts++
		if attempts == 1 {
			panic("native cleanup fault")
		}
		return nil
	}}

	err := resource.Close()
	if err == nil || !strings.Contains(err.Error(), "native cleanup fault") {
		t.Fatalf("first Close error = %v, want descriptive panic error", err)
	}
	if resource.isDone() {
		t.Fatal("resource marked done after non-error panic")
	}
	if err := resource.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if attempts != 2 || !resource.isDone() {
		t.Fatalf("attempts=%d done=%v, want 2 and true", attempts, resource.isDone())
	}
}

func TestAutomationResourceScopeRetainsLateRegistrationAfterPanic(t *testing.T) {
	var scope AutomationResourceScope
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	panicCause := errors.New("late COM Release panicked")
	attempts := 0
	_, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			panic(panicCause)
		}
		return nil
	})
	if !errors.Is(err, panicCause) {
		t.Fatalf("late Own error = %v, want panic cause", err)
	}
	if attempts != 1 || len(scope.resources) != 1 {
		t.Fatalf("attempts=%d pending=%d, want 1 and 1", attempts, len(scope.resources))
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close retry: %v", err)
	}
	if attempts != 2 || len(scope.resources) != 0 {
		t.Fatalf("attempts=%d pending=%d, want 2 and 0", attempts, len(scope.resources))
	}
}


func TestAutomationResourceTransferChainKeepsSingleCleanupOwner(t *testing.T) {
	var source, middle, destination AutomationResourceScope
	var cleanupCalls int
	resource, err := source.Own(func() error {
		cleanupCalls++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := resource.TransferTo(&middle); err != nil {
		t.Fatal(err)
	}
	// Repeating a transfer to the current owner is idempotent and must not
	// append a duplicate cleanup registration.
	if err := resource.TransferTo(&middle); err != nil {
		t.Fatal(err)
	}
	if err := resource.TransferTo(&destination); err != nil {
		t.Fatal(err)
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	if err := middle.Close(); err != nil {
		t.Fatal(err)
	}
	if cleanupCalls != 0 {
		t.Fatalf("cleanup ran from a former owner: %d calls", cleanupCalls)
	}
	if err := destination.Close(); err != nil {
		t.Fatal(err)
	}
	if cleanupCalls != 1 {
		t.Fatalf("destination cleanup calls = %d, want exactly 1", cleanupCalls)
	}
	if err := destination.Close(); err != nil {
		t.Fatal(err)
	}
	if cleanupCalls != 1 {
		t.Fatalf("repeated destination close ran cleanup again: %d", cleanupCalls)
	}
}


func TestAutomationResourceScopeStatusTracksOwnershipAndCleanupRetry(t *testing.T) {
	attempts := 0
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error {
		attempts++
		if attempts == 1 { return errors.New("temporary cleanup failure") }
		return nil
	}); err != nil { t.Fatal(err) }

	status := scope.Status()
	if status.CloseRequested || status.Closing || status.OwnedResources != 1 || status.PendingResources != 1 || status.CleanupComplete {
		t.Fatalf("initial scope status = %+v", status)
	}
	if err := scope.Close(); err == nil { t.Fatal("first Close unexpectedly succeeded") }
	status = scope.Status()
	if !status.CloseRequested || status.Closing || status.OwnedResources != 1 || status.PendingResources != 1 || status.CleanupComplete || status.LastCloseError == nil {
		t.Fatalf("failed-close scope status = %+v", status)
	}
	if err := scope.Close(); err != nil { t.Fatalf("retry Close: %v", err) }
	status = scope.Status()
	if !status.CloseRequested || status.Closing || status.OwnedResources != 0 || status.PendingResources != 0 || !status.CleanupComplete || status.LastCloseError != nil {
		t.Fatalf("completed scope status = %+v", status)
	}
}

// Source: automation_resources_transfer_test.go
func TestAutomationResourceTransferBetweenScopes(t *testing.T) {
	var source, target AutomationResourceScope
	var cleanupCalls atomic.Int32
	resource, err := source.Own(func() error {
		cleanupCalls.Add(1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := resource.TransferTo(&target); err != nil {
		t.Fatal(err)
	}
	if len(source.resources) != 0 {
		t.Fatalf("source resources after transfer = %d, want 0", len(source.resources))
	}
	if len(target.resources) != 1 || target.resources[0] != resource {
		t.Fatalf("target registry does not contain transferred resource")
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	if got := cleanupCalls.Load(); got != 0 {
		t.Fatalf("cleanup ran from source scope: %d", got)
	}
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
	if got := cleanupCalls.Load(); got != 1 {
		t.Fatalf("cleanup calls = %d, want 1", got)
	}
}

func TestAutomationResourceTransferAdoptsUnscopedResource(t *testing.T) {
	var target AutomationResourceScope
	var cleanupCalls atomic.Int32
	resource := &AutomationResource{cleanup: func() error {
		cleanupCalls.Add(1)
		return nil
	}}
	if err := resource.TransferTo(&target); err != nil {
		t.Fatal(err)
	}
	if len(target.resources) != 1 || target.resources[0] != resource {
		t.Fatal("target did not adopt unscoped resource")
	}
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
	if got := cleanupCalls.Load(); got != 1 {
		t.Fatalf("cleanup calls = %d, want 1", got)
	}
}

func TestAutomationResourceTransferRejectsClosingScopes(t *testing.T) {
	var source, target AutomationResourceScope
	resource, err := source.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
	if err := resource.TransferTo(&target); err == nil {
		t.Fatal("transfer to closed target succeeded")
	}
	if len(source.resources) != 1 || len(target.resources) != 0 {
		t.Fatal("failed transfer changed scope ownership")
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceTransferRacingSourceCloseHasSingleOwner(t *testing.T) {
	for i := 0; i < 128; i++ {
		var source, target AutomationResourceScope
		var cleanupCalls atomic.Int32
		resource, err := source.Own(func() error {
			cleanupCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var transferErr, closeErr error
		done := make(chan struct{}, 2)
		go func() {
			<-start
			transferErr = resource.TransferTo(&target)
			done <- struct{}{}
		}()
		go func() {
			<-start
			closeErr = source.Close()
			done <- struct{}{}
		}()
		close(start)
		<-done
		<-done
		if closeErr != nil {
			t.Fatalf("iteration %d source Close: %v", i, closeErr)
		}
		if transferErr == nil {
			if cleanupCalls.Load() != 0 {
				t.Fatalf("iteration %d: transferred resource was cleaned by source", i)
			}
			if len(target.resources) != 1 || target.resources[0] != resource {
				t.Fatalf("iteration %d: target lost transferred resource", i)
			}
			if err := target.Close(); err != nil {
				t.Fatalf("iteration %d target Close: %v", i, err)
			}
		} else if cleanupCalls.Load() != 1 {
			t.Fatalf("iteration %d: source close won but cleanup calls=%d", i, cleanupCalls.Load())
		}
	}
}

func TestAutomationResourceTransferRacingTargetCloseHasSingleOutcome(t *testing.T) {
	for i := 0; i < 128; i++ {
		var source, target AutomationResourceScope
		var cleanupCalls atomic.Int32
		resource, err := source.Own(func() error {
			cleanupCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var transferErr, closeErr error
		done := make(chan struct{}, 2)
		go func() {
			<-start
			transferErr = resource.TransferTo(&target)
			done <- struct{}{}
		}()
		go func() {
			<-start
			closeErr = target.Close()
			done <- struct{}{}
		}()
		close(start)
		<-done
		<-done
		if closeErr != nil {
			t.Fatalf("iteration %d target Close: %v", i, closeErr)
		}
		if transferErr == nil {
			if err := target.Close(); err != nil {
				t.Fatalf("iteration %d target retry Close: %v", i, err)
			}
			if cleanupCalls.Load() != 1 {
				t.Fatalf("iteration %d: target cleanup calls=%d, want 1", i, cleanupCalls.Load())
			}
		} else {
			if cleanupCalls.Load() != 0 {
				t.Fatalf("iteration %d: failed transfer unexpectedly cleaned resource", i)
			}
		}
		if err := source.Close(); err != nil {
			t.Fatalf("iteration %d source Close: %v", i, err)
		}
		if cleanupCalls.Load() != 1 {
			t.Fatalf("iteration %d: final cleanup calls=%d, want 1", i, cleanupCalls.Load())
		}
	}
}

func TestAutomationResourceTransferToSameScopeIsIdempotent(t *testing.T) {
	var scope AutomationResourceScope
	resource, err := scope.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := resource.TransferTo(&scope); err != nil {
		t.Fatalf("same-scope transfer: %v", err)
	}
	if len(scope.resources) != 1 || scope.resources[0] != resource {
		t.Fatal("same-scope transfer changed registry")
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceSameScopeTransferRejectsClosingScope(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var scope AutomationResourceScope
	resource, err := scope.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scope.Own(func() error {
		close(started)
		<-release
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	<-started
	if err := resource.TransferTo(&scope); err == nil {
		t.Fatal("same-scope transfer succeeded after close began")
	}
	close(release)
	if err := <-closeDone; err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceTransferRejectsActiveSourceUse(t *testing.T) {
	var source, target AutomationResourceScope
	var cleanupCalls atomic.Int32
	resource, err := source.Own(func() error {
		cleanupCalls.Add(1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	release, err := source.BeginUse()
	if err != nil {
		t.Fatal(err)
	}
	if err := resource.TransferTo(&target); err == nil {
		t.Fatal("transfer succeeded while source scope had an active use")
	}
	if len(source.resources) != 1 || source.resources[0] != resource || len(target.resources) != 0 {
		t.Fatal("rejected transfer changed resource ownership")
	}
	if cleanupCalls.Load() != 0 {
		t.Fatal("rejected transfer ran cleanup")
	}
	release()
	if err := resource.TransferTo(&target); err != nil {
		t.Fatalf("transfer after source use release: %v", err)
	}
	if len(source.resources) != 0 || len(target.resources) != 1 || target.resources[0] != resource {
		t.Fatal("successful transfer did not move the single cleanup obligation")
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	if cleanupCalls.Load() != 0 {
		t.Fatal("source scope cleaned transferred resource")
	}
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
	if cleanupCalls.Load() != 1 {
		t.Fatalf("cleanup calls = %d, want 1", cleanupCalls.Load())
	}
}


func TestAutomationResourceTransferResourcesToMovesDependencyGroupAtomically(t *testing.T) {
	var source, target AutomationResourceScope
	var order []string
	root, err := source.Own(func() error {
		order = append(order, "root")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	middle, err := source.OwnAfter(func() error {
		order = append(order, "middle")
		return nil
	}, root)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := source.OwnAfter(func() error {
		order = append(order, "leaf")
		return nil
	}, middle)
	if err != nil {
		t.Fatal(err)
	}

	// Deliberately pass reverse/mixed order. The API preserves source
	// registration order and the dependency graph, not caller slice order.
	if err := source.TransferResourcesTo(&target, leaf, root, middle); err != nil {
		t.Fatalf("group transfer: %v", err)
	}
	if len(source.resources) != 0 {
		t.Fatalf("source resources = %d, want 0", len(source.resources))
	}
	if len(target.resources) != 3 || target.resources[0] != root ||
		target.resources[1] != middle || target.resources[2] != leaf {
		t.Fatal("target did not receive the complete group in source order")
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	if len(order) != 0 {
		t.Fatalf("source scope cleaned transferred resources: %v", order)
	}
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
	// OwnAfter cleanup follows prerequisite-first ordering, independent
	// of the reverse/mixed order supplied to the transfer call.
	want := []string{"root", "middle", "leaf"}
	if len(order) != len(want) {
		t.Fatalf("cleanup order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("cleanup order = %v, want %v", order, want)
		}
	}
}

func TestAutomationResourceTransferResourcesToRejectsPartialDependencyGroup(t *testing.T) {
	var source, target AutomationResourceScope
	var cleanupCalls atomic.Int32
	root, err := source.Own(func() error {
		cleanupCalls.Add(1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	dependent, err := source.OwnAfter(func() error {
		cleanupCalls.Add(1)
		return nil
	}, root)
	if err != nil {
		t.Fatal(err)
	}

	if err := source.TransferResourcesTo(&target, root); err == nil {
		t.Fatal("partial dependency transfer unexpectedly succeeded")
	}
	if len(source.resources) != 2 || source.resources[0] != root || source.resources[1] != dependent {
		t.Fatal("rejected partial transfer changed source registry")
	}
	if len(target.resources) != 0 || root.owner != &source || dependent.owner != &source {
		t.Fatal("rejected partial transfer changed ownership")
	}
	if cleanupCalls.Load() != 0 {
		t.Fatal("rejected partial transfer ran cleanup")
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	if cleanupCalls.Load() != 2 {
		t.Fatalf("cleanup calls = %d, want 2", cleanupCalls.Load())
	}
}

func TestAutomationResourceTransferResourcesToRejectsOutsideDependent(t *testing.T) {
	var source, target AutomationResourceScope
	root, err := source.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.OwnAfter(func() error { return nil }, root); err != nil {
		t.Fatal(err)
	}
	if err := source.TransferResourcesTo(&target, root); err == nil {
		t.Fatal("transfer ignored a dependent resource outside the group")
	}
	if len(source.resources) != 2 || len(target.resources) != 0 {
		t.Fatal("failed transfer changed scope registries")
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceTransferResourcesToRejectsInvalidGroupsWithoutMutation(t *testing.T) {
	var source, target AutomationResourceScope
	resource, err := source.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		set  []*AutomationResource
	}{
		{name: "empty"},
		{name: "duplicate", set: []*AutomationResource{resource, resource}},
		{name: "nil", set: []*AutomationResource{nil}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := source.TransferResourcesTo(&target, tc.set...); err == nil {
				t.Fatal("invalid group unexpectedly transferred")
			}
			if len(source.resources) != 1 || source.resources[0] != resource || len(target.resources) != 0 {
				t.Fatal("invalid transfer changed ownership")
			}
		})
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceTransferResourcesToRejectsActiveSourceUse(t *testing.T) {
	var source, target AutomationResourceScope
	root, err := source.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	dependent, err := source.OwnAfter(func() error { return nil }, root)
	if err != nil {
		t.Fatal(err)
	}
	release, err := source.BeginUse()
	if err != nil {
		t.Fatal(err)
	}
	if err := source.TransferResourcesTo(&target, root, dependent); err == nil {
		t.Fatal("group transfer succeeded during active source use")
	}
	if len(source.resources) != 2 || len(target.resources) != 0 {
		t.Fatal("rejected active-use transfer changed registries")
	}
	release()
	if err := source.TransferResourcesTo(&target, root, dependent); err != nil {
		t.Fatalf("group transfer after lease release: %v", err)
	}
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
}


func TestAutomationResourceTransferResourcesToReturnsTypedErrors(t *testing.T) {
	var source, target AutomationResourceScope
	root, err := source.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	dependent, err := source.OwnAfter(func() error { return nil }, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := source.TransferResourcesTo(&target, root); !errors.Is(err, ErrAutomationResourceTransferGroupIncomplete) {
		t.Fatalf("partial group error = %v, want ErrAutomationResourceTransferGroupIncomplete", err)
	}
	release, err := source.BeginUse()
	if err != nil {
		t.Fatal(err)
	}
	if err := source.TransferResourcesTo(&target, root, dependent); !errors.Is(err, ErrAutomationResourceScopeInUse) {
		t.Fatalf("active-use error = %v, want ErrAutomationResourceScopeInUse", err)
	}
	release()
	if err := source.TransferResourcesTo(&target); !errors.Is(err, ErrAutomationResourceInvalidTransferGroup) {
		t.Fatalf("empty-group error = %v, want ErrAutomationResourceInvalidTransferGroup", err)
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceTransferResourcesToRacingTargetCloseHasSingleOwner(t *testing.T) {
	for i := 0; i < 128; i++ {
		var source, target AutomationResourceScope
		var cleanupCalls atomic.Int32
		root, err := source.Own(func() error {
			cleanupCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		dependent, err := source.OwnAfter(func() error {
			cleanupCalls.Add(1)
			return nil
		}, root)
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var transferErr, closeErr error
		done := make(chan struct{}, 2)
		go func() {
			<-start
			transferErr = source.TransferResourcesTo(&target, root, dependent)
			done <- struct{}{}
		}()
		go func() {
			<-start
			closeErr = target.Close()
			done <- struct{}{}
		}()
		close(start)
		<-done
		<-done
		if closeErr != nil {
			t.Fatalf("iteration %d target Close: %v", i, closeErr)
		}
		if transferErr == nil {
			if err := target.Close(); err != nil {
				t.Fatalf("iteration %d target retry Close: %v", i, err)
			}
		} else {
			if err := source.Close(); err != nil {
				t.Fatalf("iteration %d source Close: %v", i, err)
			}
		}
		if got := cleanupCalls.Load(); got != 2 {
			t.Fatalf("iteration %d cleanup calls = %d, want 2", i, got)
		}
	}
}


func TestAutomationResourceTransferResourcesToConcurrentTargetsHaveSingleOwner(t *testing.T) {
	for i := 0; i < 128; i++ {
		var source, firstTarget, secondTarget AutomationResourceScope
		var cleanupCalls atomic.Int32
		root, err := source.Own(func() error {
			cleanupCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		dependent, err := source.OwnAfter(func() error {
			cleanupCalls.Add(1)
			return nil
		}, root)
		if err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		done := make(chan error, 2)
		go func() {
			<-start
			done <- source.TransferResourcesTo(&firstTarget, root, dependent)
		}()
		go func() {
			<-start
			done <- source.TransferResourcesTo(&secondTarget, dependent, root)
		}()
		close(start)
		firstErr, secondErr := <-done, <-done
		if (firstErr == nil) == (secondErr == nil) {
			t.Fatalf("iteration %d: expected exactly one successful transfer, got first=%v second=%v", i, firstErr, secondErr)
		}

		firstOwns := len(firstTarget.resources) == 2
		secondOwns := len(secondTarget.resources) == 2
		if firstOwns == secondOwns {
			t.Fatalf("iteration %d: expected exactly one target to own the complete group; first=%d second=%d", i, len(firstTarget.resources), len(secondTarget.resources))
		}
		if len(source.resources) != 0 {
			t.Fatalf("iteration %d: source retained %d resources after successful transfer", i, len(source.resources))
		}
		if len(firstTarget.resources) != 0 && len(firstTarget.resources) != 2 {
			t.Fatalf("iteration %d: first target owns a partial group (%d)", i, len(firstTarget.resources))
		}
		if len(secondTarget.resources) != 0 && len(secondTarget.resources) != 2 {
			t.Fatalf("iteration %d: second target owns a partial group (%d)", i, len(secondTarget.resources))
		}

		if err := source.Close(); err != nil {
			t.Fatalf("iteration %d source Close: %v", i, err)
		}
		if err := firstTarget.Close(); err != nil {
			t.Fatalf("iteration %d first target Close: %v", i, err)
		}
		if err := secondTarget.Close(); err != nil {
			t.Fatalf("iteration %d second target Close: %v", i, err)
		}
		if got := cleanupCalls.Load(); got != 2 {
			t.Fatalf("iteration %d cleanup calls = %d, want 2", i, got)
		}
	}
}

// Source: automation_resources_wait_test.go
func TestAutomationResourceScopeWaitForCloseReturnsActivePassError(t *testing.T) {
	wantErr := errors.New("native release failed")
	started := make(chan struct{})
	release := make(chan struct{})
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error {
		close(started)
		<-release
		return wantErr
	}); err != nil {
		t.Fatal(err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	<-started

	// Multiple observers must join the same active close attempt and receive
	// its exact immutable error value, not independently reconstructed errors.
	const waiterCount = 2
	waitDone := make(chan error, waiterCount)
	for i := 0; i < waiterCount; i++ {
		go func() { waitDone <- scope.WaitForClose() }()
	}
	for i := 0; i < waiterCount; i++ {
		select {
		case err := <-waitDone:
			t.Fatalf("WaitForClose waiter %d returned before active pass finished: %v", i, err)
		case <-time.After(20 * time.Millisecond):
		}
	}

	// Close preserves its reentrant-safe nonblocking behavior. Callers that
	// need completion and the cleanup error use WaitForClose explicitly.
	if err := scope.Close(); err != nil {
		t.Fatalf("concurrent Close should remain nonblocking: %v", err)
	}
	close(release)

	closeErr := <-closeDone
	// Scope.Close aggregates resource failures with errors.Join, so preserve
	// the original cleanup error as a cause rather than requiring interface
	// identity with the callback's raw error. WaitForClose observers below
	// must still receive the exact same aggregate result as Close.
	if !errors.Is(closeErr, wantErr) {
		t.Fatalf("Close error = %v, want it to retain cleanup error %v", closeErr, wantErr)
	}
	for i := 0; i < waiterCount; i++ {
		select {
		case err := <-waitDone:
			if err != closeErr {
				t.Fatalf("WaitForClose waiter %d error identity = %p, want shared Close error %p", i, err, closeErr)
			}
		case <-time.After(time.Second):
			t.Fatalf("WaitForClose waiter %d did not finish after active pass", i)
		}
	}
	if err := scope.WaitForClose(); err != closeErr {
		t.Fatalf("WaitForClose after completion = %p, want same error %p", err, closeErr)
	}
}

func TestAutomationResourceScopeWaitForCloseTracksLatestCompletedPass(t *testing.T) {
	transient := errors.New("transient release failure")
	attempts := 0
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			return transient
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); !errors.Is(err, transient) {
		t.Fatalf("first Close = %v, want transient error", err)
	}
	if err := scope.WaitForClose(); !errors.Is(err, transient) {
		t.Fatalf("WaitForClose after first pass = %v, want transient error", err)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if err := scope.WaitForClose(); err != nil {
		t.Fatalf("WaitForClose after successful retry: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("cleanup attempts = %d, want 2", attempts)
	}
}

func TestAutomationResourceScopeWaitForCloseOnOpenScopeIsNoop(t *testing.T) {
	var scope AutomationResourceScope
	if err := scope.WaitForClose(); err != nil {
		t.Fatalf("WaitForClose on open scope: %v", err)
	}
	if err := (*AutomationResourceScope)(nil).WaitForClose(); err != nil {
		t.Fatalf("WaitForClose on nil scope: %v", err)
	}
}

// Source: automation_resources_waiters_test.go
func TestAutomationResourceScopeMultipleWaitersObserveSameCloseResult(t *testing.T) {
	wantErr := errors.New("shared native cleanup failure")
	started := make(chan struct{})
	release := make(chan struct{})
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error {
		close(started)
		<-release
		return wantErr
	}); err != nil {
		t.Fatal(err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	<-started

	const waiterCount = 16
	waiterStart := make(chan struct{})
	waiterResults := make(chan error, waiterCount)
	var wg sync.WaitGroup
	for i := 0; i < waiterCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-waiterStart
			waiterResults <- scope.WaitForClose()
		}()
	}
	close(waiterStart)

	// Keep the cleanup pass active long enough for all observers to enter
	// WaitForClose. Their result must be the same failed pass, not nil.
	time.Sleep(20 * time.Millisecond)
	close(release)
	closeErr := <-closeDone
	if !errors.Is(closeErr, wantErr) {
		t.Fatalf("Close error = %v, want %v", closeErr, wantErr)
	}
	wg.Wait()
	close(waiterResults)
	for err := range waiterResults {
		if err != closeErr {
			t.Errorf("WaitForClose error identity = %p, want shared Close result %p", err, closeErr)
		}
		if !errors.Is(err, wantErr) {
			t.Errorf("WaitForClose error = %v, want %v", err, wantErr)
		}
	}
}

func TestAutomationResourceScopeWaiterCanRetryAfterFailedPass(t *testing.T) {
	transient := errors.New("first pass failed")
	started := make(chan struct{})
	release := make(chan struct{})
	attempts := 0
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			close(started)
			<-release
			return transient
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- scope.Close() }()
	<-started
	waiterDone := make(chan error, 1)
	go func() { waiterDone <- scope.WaitForClose() }()
	time.Sleep(20 * time.Millisecond)
	close(release)

	if err := <-firstDone; !errors.Is(err, transient) {
		t.Fatalf("first Close error = %v, want transient failure", err)
	}
	if err := <-waiterDone; !errors.Is(err, transient) {
		t.Fatalf("waiter error = %v, want first-pass failure", err)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if err := scope.WaitForClose(); err != nil {
		t.Fatalf("WaitForClose after retry = %v, want nil", err)
	}
	if attempts != 2 {
		t.Fatalf("cleanup attempts = %d, want 2", attempts)
	}
}

func TestAutomationResourceScopeWaitForCloseObservesDeferredCleanupFailure(t *testing.T) {
	transient := errors.New("deferred native cleanup failed")
	attempts := 0
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			return transient
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	releaseUse, err := scope.BeginUse()
	if err != nil {
		t.Fatalf("BeginUse: %v", err)
	}
	defer releaseUse()
	// Close publishes the request and waits for active leases to drain.
	// Run it asynchronously so this test can release the lease after proving
	// that WaitForClose observes the in-flight close attempt.
	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	waitForAutomationScopeClosing(t, &scope)

	waitDone := make(chan error, 1)
	go func() { waitDone <- scope.WaitForClose() }()
	select {
	case err := <-waitDone:
		t.Fatalf("WaitForClose returned before lease release: %v", err)
	case <-time.After(20 * time.Millisecond):
	}

	releaseUse()
	select {
	case err := <-closeDone:
		if !errors.Is(err, transient) {
			t.Fatalf("Close error = %v, want deferred cleanup failure %v", err, transient)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not finish after lease release")
	}
	select {
	case err := <-waitDone:
		if !errors.Is(err, transient) {
			t.Fatalf("WaitForClose error = %v, want deferred cleanup failure %v", err, transient)
		}
	case <-time.After(time.Second):
		t.Fatal("WaitForClose did not observe deferred cleanup completion")
	}
	if attempts != 1 {
		t.Fatalf("cleanup attempts after deferred pass = %d, want 1", attempts)
	}
	status := scope.Status()
	if status.LastCloseError == nil || !errors.Is(status.LastCloseError, transient) || status.CleanupComplete {
		t.Fatalf("status after deferred cleanup failure = %+v, want retained retryable failure", status)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("Close retry after deferred cleanup failure: %v", err)
	}
	if err := scope.WaitForClose(); err != nil {
		t.Fatalf("WaitForClose after successful retry: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("total cleanup attempts = %d, want 2", attempts)
	}
}

func TestAutomationResourceScopeCloseRequestCompletesAfterEmptyScopeLease(t *testing.T) {
	var scope AutomationResourceScope
	release, err := scope.BeginUse()
	if err != nil { t.Fatalf("BeginUse: %v", err) }

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	waitForAutomationScopeClosing(t, &scope)

	waitDone := make(chan error, 1)
	go func() { waitDone <- scope.WaitForClose() }()
	release()

	if err := <-closeDone; err != nil { t.Fatalf("Close: %v", err) }
	select {
	case err := <-waitDone:
		if err != nil { t.Fatalf("WaitForClose: %v", err) }
	case <-time.After(time.Second):
		t.Fatal("WaitForClose did not finish after empty-scope lease release")
	}
	status := scope.Status()
	if !status.CloseRequested || status.Closing || status.ActiveUses != 0 || !status.CleanupComplete {
		t.Fatalf("final empty-scope status = %+v, want requested/complete with no active close", status)
	}
}

func TestAutomationResourceScopeWaitForCloseWaitsForLeaseAndCleanup(t *testing.T) {
	cleanupStarted := make(chan struct{})
	finishCleanup := make(chan struct{})
	var scope AutomationResourceScope
	if _, err := scope.Own(func() error {
		close(cleanupStarted)
		<-finishCleanup
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	releaseUse, err := scope.BeginUse()
	if err != nil {
		t.Fatalf("BeginUse: %v", err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	waitForAutomationScopeClosing(t, &scope)
	waitDone := make(chan error, 1)
	go func() { waitDone <- scope.WaitForClose() }()

	select {
	case err := <-waitDone:
		t.Fatalf("WaitForClose returned while a lease was active: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	if _, err := scope.BeginUse(); err == nil {
		t.Fatal("BeginUse succeeded after Close was requested")
	}

	releaseUse()
	select {
	case <-cleanupStarted:
	case <-time.After(time.Second):
		t.Fatal("cleanup did not start after the final lease was released")
	}
	select {
	case err := <-waitDone:
		t.Fatalf("WaitForClose returned while cleanup was active: %v", err)
	case <-time.After(20 * time.Millisecond):
	}

	close(finishCleanup)
	for name, result := range map[string]<-chan error{"Close": closeDone, "WaitForClose": waitDone} {
		select {
		case err := <-result:
			if err != nil {
				t.Fatalf("%s returned unexpected error: %v", name, err)
			}
		case <-time.After(time.Second):
			t.Fatalf("%s did not finish after cleanup completed", name)
		}
	}
	status := scope.Status()
	if !status.CleanupComplete || status.ActiveUses != 0 || status.OwnedResources != 0 {
		t.Fatalf("scope status after close = %+v, want complete cleanup", status)
	}
}

func TestAutomationResourceScopeCloseReconcilesConcurrentDirectClose(t *testing.T) {
	for iteration := 0; iteration < 256; iteration++ {
		started := make(chan struct{})
		release := make(chan struct{})
		var scope AutomationResourceScope
		resource, err := scope.Own(func() error {
			close(started)
			<-release
			return nil
		})
		if err != nil {
			t.Fatalf("iteration %d Own: %v", iteration, err)
		}

		directDone := make(chan error, 1)
		go func() { directDone <- resource.Close() }()
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatalf("iteration %d direct cleanup did not start", iteration)
		}

		var startRace sync.WaitGroup
		startRace.Add(2)
		raceStart := make(chan struct{})
		scopeDone := make(chan error, 1)
		go func() {
			defer startRace.Done()
			<-raceStart
			scopeDone <- scope.Close()
		}()
		go func() {
			defer startRace.Done()
			<-raceStart
			close(release)
		}()
		close(raceStart)
		startRace.Wait()

		if err := <-directDone; err != nil {
			t.Fatalf("iteration %d direct Close: %v", iteration, err)
		}
		scopeErr := <-scopeDone
		if scopeErr != nil && !errors.Is(scopeErr, ErrAutomationResourceCleanupInProgress) {
			t.Fatalf("iteration %d scope Close: %v", iteration, scopeErr)
		}
		if waitErr := scope.WaitForClose(); !errors.Is(waitErr, scopeErr) {
			t.Fatalf("iteration %d WaitForClose = %v, want close result %v", iteration, waitErr, scopeErr)
		}
		scope.mu.Lock()
		deferred := len(scope.deferredDetach)
		scope.mu.Unlock()
		if deferred != 0 {
			t.Fatalf("iteration %d deferred detach records remain after Close: %d", iteration, deferred)
		}
		status := scope.Status()
		if !status.CleanupComplete || status.OwnedResources != 0 || status.PendingResources != 0 {
			t.Fatalf("iteration %d stale ownership after concurrent closes: %+v", iteration, status)
		}
	}
}


func TestAutomationResourceTransfersRejectClosedSourceWithPendingCleanup(t *testing.T) {
	t.Run("single resource transfer", func(t *testing.T) {
		transient := errors.New("transient cleanup failure")
		attempts := 0
		var source, target AutomationResourceScope
		resource, err := source.Own(func() error { attempts++; if attempts == 1 { return transient }; return nil })
		if err != nil { t.Fatal(err) }
		if err := source.Close(); !errors.Is(err, transient) { t.Fatalf("first source Close = %v, want transient failure", err) }
		if err := resource.TransferTo(&target); err == nil { t.Fatal("TransferTo succeeded after source Close was requested") }
		if err := resource.TransferTo(&source); err == nil { t.Fatal("same-scope TransferTo succeeded after source Close was requested") }
		if len(source.resources) != 1 || source.resources[0] != resource || len(target.resources) != 0 || resource.owner != &source { t.Fatal("rejected transfer changed resource ownership") }
		if err := source.Close(); err != nil { t.Fatalf("source cleanup retry: %v", err) }
		if attempts != 2 || len(source.resources) != 0 { t.Fatalf("cleanup attempts=%d, source resources=%d; want 2 and 0", attempts, len(source.resources)) }
	})
	t.Run("dependency group transfer", func(t *testing.T) {
		transient := errors.New("root cleanup failure")
		rootAttempts := 0
		var source, target AutomationResourceScope
		root, err := source.Own(func() error { rootAttempts++; if rootAttempts == 1 { return transient }; return nil })
		if err != nil { t.Fatal(err) }
		var dependentCalls atomic.Int32
		dependent, err := source.OwnAfter(func() error { dependentCalls.Add(1); return nil }, root)
		if err != nil { t.Fatal(err) }
		closeErr := source.Close()
		if !errors.Is(closeErr, transient) || !errors.Is(closeErr, ErrAutomationResourceDependencyPending) { t.Fatalf("first source Close = %v, want root failure and pending dependent", closeErr) }
		if err := source.TransferResourcesTo(&target, root, dependent); err == nil { t.Fatal("group transfer succeeded after source Close was requested") }
		if len(source.resources) != 2 || source.resources[0] != root || source.resources[1] != dependent || len(target.resources) != 0 { t.Fatal("rejected group transfer changed scope registries") }
		if root.owner != &source || dependent.owner != &source { t.Fatal("rejected group transfer changed resource owners") }
		if err := source.Close(); err != nil { t.Fatalf("source cleanup retry: %v", err) }
		if rootAttempts != 2 || dependentCalls.Load() != 1 { t.Fatalf("cleanup attempts root=%d dependent=%d, want 2 and 1", rootAttempts, dependentCalls.Load()) }
		if len(source.resources) != 0 || len(target.resources) != 0 { t.Fatal("scope registries not empty after successful retry") }
	})
}


func TestAutomationResourceDirectCloseRacingGroupTransferHasSingleOwner(t *testing.T) {
	for iteration := 0; iteration < 256; iteration++ {
		var source, target AutomationResourceScope
		var rootCalls, dependentCalls atomic.Int32
		root, err := source.Own(func() error { rootCalls.Add(1); return nil })
		if err != nil { t.Fatalf("iteration %d Own root: %v", iteration, err) }
		dependent, err := source.OwnAfter(func() error { dependentCalls.Add(1); return nil }, root)
		if err != nil { t.Fatalf("iteration %d Own dependent: %v", iteration, err) }
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		var closeErr, transferErr error
		go func() { defer wg.Done(); <-start; closeErr = root.Close() }()
		go func() { defer wg.Done(); <-start; transferErr = source.TransferResourcesTo(&target, dependent, root) }()
		close(start)
		wg.Wait()
		if closeErr != nil { t.Fatalf("iteration %d direct root Close: %v", iteration, closeErr) }
		if transferErr == nil {
			if root.owner != &target || dependent.owner != &target || len(source.resources) != 0 || len(target.resources) != 2 {
				t.Fatalf("iteration %d successful transfer has inconsistent ownership: source=%d target=%d rootOwner=%p dependentOwner=%p", iteration, len(source.resources), len(target.resources), root.owner, dependent.owner)
			}
			if err := target.Close(); err != nil { t.Fatalf("iteration %d target Close: %v", iteration, err) }
		} else {
			if root.owner != &source || dependent.owner != &source || len(source.resources) != 2 || len(target.resources) != 0 {
				t.Fatalf("iteration %d rejected transfer changed ownership: source=%d target=%d rootOwner=%p dependentOwner=%p", iteration, len(source.resources), len(target.resources), root.owner, dependent.owner)
			}
			if err := source.Close(); err != nil { t.Fatalf("iteration %d source Close: %v", iteration, err) }
		}
		if got := rootCalls.Load(); got != 1 { t.Fatalf("iteration %d root cleanup calls = %d, want 1", iteration, got) }
		if got := dependentCalls.Load(); got != 1 { t.Fatalf("iteration %d dependent cleanup calls = %d, want 1", iteration, got) }
	}
}


func TestDisownAutomationResourcesRacingScopeCloseHasSingleOwner(t *testing.T) {
	for iteration := 0; iteration < 128; iteration++ {
		var scope AutomationResourceScope
		var cleanupCalls atomic.Int32
		first, err := scope.Own(func() error { cleanupCalls.Add(1); return nil })
		if err != nil { t.Fatal(err) }
		second, err := scope.Own(func() error { cleanupCalls.Add(1); return nil })
		if err != nil { t.Fatal(err) }
		start := make(chan struct{})
		var disownErr, closeErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); <-start; disownErr = disownAutomationResources([]*AutomationResource{second, first}) }()
		go func() { defer wg.Done(); <-start; closeErr = scope.Close() }()
		close(start)
		wg.Wait()
		if closeErr != nil { t.Fatalf("iteration %d scope Close: %v", iteration, closeErr) }
		calls := cleanupCalls.Load()
		if disownErr == nil && calls != 0 { t.Fatalf("iteration %d batch disown won but cleanup ran %d times", iteration, calls) }
		if disownErr != nil && calls != 2 { t.Fatalf("iteration %d scope close won but cleanup calls=%d, want 2 (error %v)", iteration, calls, disownErr) }
		if len(scope.resources) != 0 { t.Fatalf("iteration %d retained %d scope resources", iteration, len(scope.resources)) }
	}
}

func TestDisownAutomationResourcesReverseOrderDoesNotDeadlock(t *testing.T) {
	var scope AutomationResourceScope
	first, err := scope.Own(func() error { return nil })
	if err != nil { t.Fatal(err) }
	second, err := scope.Own(func() error { return nil })
	if err != nil { t.Fatal(err) }
	start := make(chan struct{})
	results := make(chan error, 2)
	go func() { <-start; results <- disownAutomationResources([]*AutomationResource{first, second}) }()
	go func() { <-start; results <- disownAutomationResources([]*AutomationResource{second, first}) }()
	close(start)
	for i := 0; i < 2; i++ {
		select {
		case <-results:
		case <-time.After(2 * time.Second): t.Fatal("opposite-order batch disown deadlocked")
		}
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationResourceScopeRetryAfterIndependentCloseDrainsStaleError(t *testing.T) {
	started := make(chan struct{})
	finish := make(chan struct{})
	directDone := make(chan error, 1)
	var scope AutomationResourceScope
	resource, err := scope.Own(func() error {
		close(started)
		<-finish
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { directDone <- resource.Close() }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("independent resource cleanup did not start")
	}

	firstCloseErr := scope.Close()
	if !errors.Is(firstCloseErr, ErrAutomationResourceCleanupInProgress) {
		t.Fatalf("first scope Close = %v, want cleanup-in-progress", firstCloseErr)
	}
	close(finish)
	if err := <-directDone; err != nil {
		t.Fatalf("independent resource Close: %v", err)
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("second scope Close after resource detached: %v", err)
	}
	if err := scope.WaitForClose(); !errors.Is(err, firstCloseErr) {
		t.Fatalf("WaitForClose = %v, want immutable first-attempt result %v", err, firstCloseErr)
	}
	status := scope.Status()
	if !status.CleanupComplete || status.PendingResources != 0 || status.OwnedResources != 0 {
		t.Fatalf("final scope status = %+v, want fully drained", status)
	}
}
