package runtime

import (
	"errors"
	"testing"
	"time"
)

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
