package runtime

import (
	"fmt"
	"errors"
	"testing"
	"sync"
	"time"
)

func TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases(t *testing.T) {
	initial := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/byref/arg0", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	replacementSource := &automationOwnedObjectFixture{}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell, cell)
	if err != nil { t.Fatal(err) }
	if len(tx.snapshots) != 1 { t.Fatalf("snapshot count = %d, want 1", len(tx.snapshots)) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: replacementSource}); err != nil { t.Fatal(err) }
	stagedWrapper := tx.staged[cell].value.Value.(*automationOwnedObjectFixture)
	if err := tx.Commit(); err != nil { t.Fatal(err) }
	if initial.closed != 1 { t.Fatalf("replaced initial wrapper close count = %d, want 1", initial.closed) }
	if stagedWrapper.closed != 0 { t.Fatal("commit released the newly transferred staged wrapper") }
	if len(tx.snapshots) != 0 || len(tx.staged) != 0 { t.Fatal("commit retained transaction-owned snapshots or staged values") }
	read, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	readWrapper := read.Value.(*automationOwnedObjectFixture)
	if readWrapper == stagedWrapper { t.Fatal("Read returned the cell's owned wrapper instead of a clone") }
	if err := CloseOwnedAutomationValue(read); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
	if stagedWrapper.closed != 1 { t.Fatalf("transferred wrapper close count = %d, want 1", stagedWrapper.closed) }
	if _, _, err := cell.Read(); err == nil { t.Fatal("Read succeeded after cell Close") }
}

func TestAutomationOwnedReferenceTransactionRollbackReleasesPrivateCopies(t *testing.T) {
	initial := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/rollback/arg0", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	source := &automationOwnedObjectFixture{}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	snapshotWrapper := tx.snapshots[cell].owner.value.Value.(*automationOwnedObjectFixture)
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source}); err != nil { t.Fatal(err) }
	stagedWrapper := tx.staged[cell].value.Value.(*automationOwnedObjectFixture)
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if snapshotWrapper.closed != 1 { t.Fatalf("snapshot close count = %d, want 1", snapshotWrapper.closed) }
	if stagedWrapper.closed != 1 { t.Fatalf("staged close count = %d, want 1", stagedWrapper.closed) }
	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.Value.(*automationOwnedObjectFixture) == initial { t.Fatal("Read unexpectedly exposed the original owned wrapper") }
	if version != 0 { t.Fatalf("cell version after rollback = %d, want 0", version) }
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if initial.closed != 0 { t.Fatal("rollback released the cell's original object") }
	if err := cell.Close(); err != nil { t.Fatal(err) }
	if initial.closed != 1 { t.Fatalf("original close count = %d, want 1", initial.closed) }
}

func TestAutomationOwnedReferenceTransactionConflictReleasesUnpublishedStage(t *testing.T) {
	initial := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/conflict/arg0", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	snapshotWrapper := tx.snapshots[cell].owner.value.Value.(*automationOwnedObjectFixture)
	source := &automationOwnedObjectFixture{}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source}); err != nil { t.Fatal(err) }
	stagedWrapper := tx.staged[cell].value.Value.(*automationOwnedObjectFixture)
	concurrent := &automationOwnedObjectFixture{}
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: concurrent}); err != nil { t.Fatal(err) }
	if initial.closed != 1 { t.Fatalf("concurrently replaced original close count = %d, want 1", initial.closed) }
	if err := tx.Commit(); err == nil { t.Fatal("Commit succeeded despite cell version conflict") }
	if snapshotWrapper.closed != 1 { t.Fatalf("conflicted snapshot close count = %d, want 1", snapshotWrapper.closed) }
	if stagedWrapper.closed != 1 { t.Fatalf("conflicted stage close count = %d, want 1", stagedWrapper.closed) }
	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if version != 1 { t.Fatalf("cell version = %d, want 1", version) }
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceCellWriteAfterCloseDoesNotLeak(t *testing.T) {
	initial := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/closed/arg0", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
	replacement := &automationOwnedObjectFixture{}
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: replacement}); err == nil {
		t.Fatal("Write succeeded after Close")
	}
	if replacement.clones != 1 { t.Fatalf("replacement clone attempts = %d, want 1", replacement.clones) }
	if initial.closed != 1 { t.Fatalf("initial close count = %d, want 1", initial.closed) }
}

func TestAutomationOwnedReferenceCellCloseFailureCanBeRetried(t *testing.T) {
	object := &automationOwnedObjectFixture{failClose: true}
	cell, err := NewAutomationOwnedReferenceCell("com/retry/close", AutomationValue{VARTYPE: AutomationVTUnknown, Value: object})
	if err != nil { t.Fatal(err) }
	if err := cell.Close(); err == nil { t.Fatal("expected Close failure") }
	if object.closed != 1 { t.Fatalf("first close attempts = %d, want 1", object.closed) }
	object.failClose = false
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if object.closed != 2 { t.Fatalf("total close attempts = %d, want 2", object.closed) }
	if err := cell.RetryCleanup(); err != nil { t.Fatal(err) }
	if object.closed != 2 { t.Fatal("successful cleanup was repeated") }
}

func TestAutomationOwnedReferenceCellRetainsInvalidSnapshotCleanupForRetry(t *testing.T) {
	object := &automationOwnedObjectFixture{failClose: true}
	cell := &AutomationOwnedReferenceCell{identity: "com/byref/invalid-snapshot"}

	// The nested object is a valid owned leaf, but the second array element
	// makes the snapshot invalid. Cleanup must still retain the first leaf.
	snapshot := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: object},
			{VARTYPE: AutomationVTI4, Value: "not an int32"},
		},
	}
	err := cell.closeSnapshot(snapshot)
	if err == nil {
		t.Fatal("closeSnapshot succeeded for an invalid snapshot")
	}
	if object.closed != 1 {
		t.Fatalf("initial cleanup attempts = %d, want 1", object.closed)
	}
	if len(cell.pendingCleanup) != 1 {
		t.Fatalf("pending cleanup scopes = %d, want 1", len(cell.pendingCleanup))
	}

	object.failClose = false
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if object.closed != 2 || len(cell.pendingCleanup) != 0 {
		t.Fatalf("cleanup attempts=%d pending scopes=%d, want 2 and 0", object.closed, len(cell.pendingCleanup))
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatal(err)
	}
	if object.closed != 2 {
		t.Fatal("successful snapshot cleanup was repeated")
	}
}

func TestAutomationOwnedReferenceTransactionRollbackFailureCanBeRetried(t *testing.T) {
	initial := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/retry/rollback", AutomationValue{VARTYPE: AutomationVTUnknown, Value: initial})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{}}); err != nil { t.Fatal(err) }
	staged := tx.staged[cell].value.Value.(*automationOwnedObjectFixture)
	staged.failClose = true
	if err := tx.Rollback(); err == nil { t.Fatal("expected rollback cleanup failure") }
	if staged.closed != 1 { t.Fatalf("first staged close attempts = %d, want 1", staged.closed) }
	staged.failClose = false
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if staged.closed != 2 { t.Fatalf("total staged close attempts = %d, want 2", staged.closed) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceTransactionCommitCleanupFailureCanBeRetried(t *testing.T) {
	initial := &automationOwnedObjectFixture{failClose: true}
	cell, err := NewAutomationOwnedReferenceCell("com/retry/commit", AutomationValue{VARTYPE: AutomationVTUnknown, Value: initial})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{}}); err != nil { t.Fatal(err) }
	if err := tx.Commit(); err == nil { t.Fatal("expected old-value cleanup failure") }
	if initial.closed != 1 { t.Fatalf("first old-value close attempts = %d, want 1", initial.closed) }
	initial.failClose = false
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if initial.closed != 2 { t.Fatalf("total old-value close attempts = %d, want 2", initial.closed) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedByRefDescriptorUsesOwnedCellAndPreservesObjectOwnership(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/byref/object", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationOwnedByRefValue(cell, AutomationVTUnknown)
	if err != nil { t.Fatal(err) }
	if descriptor.Reference != cell || descriptor.VARTYPE != AutomationVTUnknown|AutomationVTByRef {
		t.Fatalf("owned ByRef descriptor = %#v", descriptor)
	}
	if err := descriptor.Validate(); err != nil { t.Fatal(err) }
	decoded, err := AutomationValueToVariant(descriptor)
	if err != nil { t.Fatal(err) }
	decodedObject, objectErr := decoded.Object()
	if objectErr != nil { t.Fatalf("ByRef object did not decode to a VBA object Variant: %v", objectErr) }
	if decodedObject == object { t.Fatal("ByRef decode did not return an independently owned wrapper") }
	if err := CloseAutomationVariantObjects(decoded); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
	if object.closed != 1 { t.Fatalf("cell-owned original close count = %d, want 1", object.closed) }
}

func TestAutomationOwnedByRefCellEnforcesDeclaredVARTYPE(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/byref/typed", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTI4); err != nil { t.Fatal(err) }
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTBSTR, Value: "wrong"}); err == nil {
		t.Fatal("owned typed ByRef cell accepted a different VARTYPE")
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTBSTR, Value: "wrong"}); err == nil {
		t.Fatal("owned transaction accepted a different VARTYPE")
	}
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestLegacyAutomationByRefValidationDoesNotCloseBorrowedObject(t *testing.T) {
	object := &automationOwnedObjectFixture{}
	cell, err := NewAutomationReferenceCell("host/legacy-object", AutomationValue{VARTYPE: AutomationVTUnknown, Value: object})
	if err != nil { t.Fatal(err) }
	descriptor, err := AutomationByRefValue(cell, AutomationVTUnknown)
	if err != nil { t.Fatal(err) }
	if err := descriptor.Validate(); err != nil { t.Fatal(err) }
	if object.closed != 0 { t.Fatal("validating legacy borrowed ByRef unexpectedly closed the shared object wrapper") }
	if err := CloseOwnedAutomationValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: object}); err != nil { t.Fatal(err) }
}



type reentrantOwnedReferenceObject struct {
	closeCalls int
	failFirst bool
	onClose func() error
	lastClone *reentrantOwnedReferenceObject
	onClone func() error
}

func (o *reentrantOwnedReferenceObject) CloneAutomationObjectReference() (Object, error) {
	if o.onClone != nil {
		if err := o.onClone(); err != nil { return nil, err }
	}
	clone := &reentrantOwnedReferenceObject{failFirst: o.failFirst, onClose: o.onClose}
	o.lastClone = clone
	return clone, nil
}

func (o *reentrantOwnedReferenceObject) Close() error {
	o.closeCalls++
	if o.onClose != nil {
		if err := o.onClose(); err != nil { return err }
	}
	if o.failFirst && o.closeCalls == 1 {
		return fmt.Errorf("transient Release failure")
	}
	return nil
}

func TestAutomationOwnedReferenceCellReleaseCallbackCanReenterCell(t *testing.T) {
	var cell *AutomationOwnedReferenceCell
	var callbackCalls int
	object := &reentrantOwnedReferenceObject{
		onClose: func() error {
			callbackCalls++
			if _, _, err := cell.Read(); err == nil {
				return fmt.Errorf("Read unexpectedly succeeded while cell was closing")
			}
			return nil
		},
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/reentrant/close", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil { t.Fatal(err) }

	if err := cell.Close(); err != nil { t.Fatalf("Close: %v", err) }
	if callbackCalls != 1 { t.Fatalf("Release callback calls = %d, want 1", callbackCalls) }
	if object.closeCalls != 1 { t.Fatalf("owned Release calls = %d, want 1", object.closeCalls) }
}

func TestAutomationOwnedReferenceCellRetryReleaseCallbackCanReenterCell(t *testing.T) {
	var cell *AutomationOwnedReferenceCell
	var callbackCalls int
	object := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClose: func() error {
			callbackCalls++
			if _, _, err := cell.Read(); err == nil {
				return fmt.Errorf("Read unexpectedly succeeded while cleanup was pending")
			}
			return nil
		},
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/reentrant/retry", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: object,
	})
	if err != nil { t.Fatal(err) }

	if err := cell.Close(); err == nil { t.Fatal("first Close should report transient Release failure") }
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if callbackCalls != 2 { t.Fatalf("Release callback calls = %d, want 2", callbackCalls) }
	if object.closeCalls != 2 { t.Fatalf("owned Release attempts = %d, want 2", object.closeCalls) }
	if err := cell.RetryCleanup(); err != nil { t.Fatal(err) }
	if object.closeCalls != 2 { t.Fatal("successful Release was repeated") }
}


func TestAutomationOwnedReferenceCellRetryPreservesCleanupQueuedByReentrantCallback(t *testing.T) {
	var cell *AutomationOwnedReferenceCell
	var nestedWriteErr error
	rejected := &reentrantOwnedReferenceObject{failFirst: true}
	original := &reentrantOwnedReferenceObject{
		onClose: func() error {
			// Queue a second failed cleanup while the first RetryCleanup is
			// executing its external Release callback.
			nestedWriteErr = cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: rejected})
			return nil
		},
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/reentrant/queue", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: original,
	})
	if err != nil { t.Fatal(err) }

	if err := cell.Close(); err != nil { t.Fatalf("Close: %v", err) }
	if nestedWriteErr == nil { t.Fatal("reentrant Write to closed cell unexpectedly succeeded") }
	if len(cell.pending) != 1 { t.Fatalf("pending cleanup after reentrant Write = %d, want 1", len(cell.pending)) }
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if len(cell.pending) != 0 { t.Fatalf("pending cleanup after retry = %d, want 0", len(cell.pending)) }
	if rejected.lastClone == nil || rejected.lastClone.closeCalls != 2 {
		t.Fatalf("rejected value Release attempts = %v, want 2", rejected.lastClone)
	}
}


func TestAutomationOwnedReferenceTransactionRollbackReleaseCanReenter(t *testing.T) {
	var tx *AutomationOwnedReferenceTransaction
	var cell *AutomationOwnedReferenceCell
	var callbackCalls int
	initial := &reentrantOwnedReferenceObject{
		failFirst: true,
		onClose: func() error {
			callbackCalls++
			if _, err := tx.Read(cell); err == nil {
				return fmt.Errorf("Read unexpectedly succeeded on rolled-back transaction")
			}
			return nil
		},
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/transaction/reentrant-rollback", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTUnknown); err != nil { t.Fatal(err) }
	tx, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{}}); err != nil { t.Fatal(err) }

	done := make(chan error, 1)
	go func() { done <- tx.Rollback() }()
	select {
	case err := <-done:
		if err == nil { t.Fatal("Rollback should retain the injected transient Release failure") }
	case <-time.After(2 * time.Second):
		t.Fatal("Rollback deadlocked when Release callback re-entered transaction")
	}
	if callbackCalls != 1 { t.Fatalf("Release callback calls after Rollback = %d, want 1", callbackCalls) }
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if callbackCalls != 2 { t.Fatalf("Release callback calls after retry = %d, want 2", callbackCalls) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceTransactionCommitReleaseCanReenter(t *testing.T) {
	var tx *AutomationOwnedReferenceTransaction
	var cell *AutomationOwnedReferenceCell
	var callbackCalls int
	initial := &reentrantOwnedReferenceObject{
		onClose: func() error {
			callbackCalls++
			if _, err := tx.Read(cell); err == nil {
				return fmt.Errorf("Read unexpectedly succeeded on committed transaction")
			}
			return nil
		},
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/transaction/reentrant-commit", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTUnknown); err != nil { t.Fatal(err) }
	tx, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{}}); err != nil { t.Fatal(err) }

	done := make(chan error, 1)
	go func() { done <- tx.Commit() }()
	select {
	case err := <-done:
		if err != nil { t.Fatalf("Commit: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("Commit deadlocked when Release callback re-entered transaction")
	}
	if callbackCalls == 0 { t.Fatal("no replaced-owner Release callback ran") }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceTransactionStageCommitRollbackRace(t *testing.T) {
	const iterations = 64
	for iteration := 0; iteration < iterations; iteration++ {
		cell, err := NewAutomationOwnedReferenceCell(fmt.Sprintf("com/transaction/race/%d", iteration), AutomationValue{
			VARTYPE: AutomationVTI4, Value: int32(1),
		})
		if err != nil { t.Fatal(err) }
		if _, err := AutomationOwnedByRefValue(cell, AutomationVTVariant); err != nil { t.Fatal(err) }
		tx, err := BeginAutomationOwnedReferenceTransaction(cell)
		if err != nil { t.Fatal(err) }

		start := make(chan struct{})
		var wg sync.WaitGroup
		stageResult := make(chan error, 1)
		commitResult := make(chan error, 1)
		rollbackResult := make(chan error, 1)
		wg.Add(3)
		go func() {
			defer wg.Done()
			<-start
			stageResult <- tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
		}()
		go func() {
			defer wg.Done()
			<-start
			commitResult <- tx.Commit()
		}()
		go func() {
			defer wg.Done()
			<-start
			rollbackResult <- tx.Rollback()
		}()
		close(start)
		wg.Wait()
		commitErr := <-commitResult
		rollbackErr := <-rollbackResult
		if (commitErr == nil) == (rollbackErr == nil) {
			t.Fatalf("iteration %d: exactly one of Commit and Rollback must win; commit=%v rollback=%v", iteration, commitErr, rollbackErr)
		}
		// Stage may win the transaction mutex before either terminal operation,
		// or may observe the transaction after it has already closed.
		_ = <-stageResult

		value, version, err := cell.Read()
		if err != nil { t.Fatalf("iteration %d Read: %v", iteration, err) }
		integer, ok := value.Value.(int32)
		if !ok { t.Fatalf("iteration %d value payload type = %T, want int32", iteration, value.Value) }
		if integer != 1 && integer != 2 {
			t.Fatalf("iteration %d value = %d, want initial 1 or committed 2", iteration, integer)
		}
		if version > 1 { t.Fatalf("iteration %d cell version = %d, want at most 1", iteration, version) }
		if err := CloseOwnedAutomationValue(value); err != nil { t.Fatalf("iteration %d close read snapshot: %v", iteration, err) }
		if err := tx.RetryCleanup(); err != nil { t.Fatalf("iteration %d retry cleanup: %v", iteration, err) }
		if err := cell.Close(); err != nil { t.Fatalf("iteration %d close cell: %v", iteration, err) }
	}
}


func TestAutomationOwnedReferenceCellReadCloneCanReenterCellClose(t *testing.T) {
	var cell *AutomationOwnedReferenceCell
	source:=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		if err:=cell.Close();err!=nil {return nil,err}
		return &snapshotReentrantOwnedObject{},nil
	}}
	var err error
	cell,err=NewAutomationOwnedReferenceCell("reentrant/read",AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	done:=make(chan error,1)
	go func(){value,_,readErr:=cell.Read();if readErr==nil {readErr=CloseOwnedAutomationValue(value)};done<-readErr}()
	select {
	case err:=<-done:
		if err!=nil {t.Fatalf("Read: %v",err)}
	case <-time.After(2*time.Second):
		t.Fatal("Cell.Read deadlocked when Clone callback re-entered Cell.Close")
	}
	if source.closed!=1 {t.Fatalf("source close count=%d, want 1",source.closed)}
}

func TestAutomationOwnedReferenceTransactionReadCloneCanReenterRollback(t *testing.T) {
	var tx *AutomationOwnedReferenceTransaction
	armed:=false
	var cloneFn func()(Object,error)
	cloneFn=func()(Object,error) {
		if armed {
			if err:=tx.Rollback();err!=nil {return nil,err}
		}
		return &snapshotReentrantOwnedObject{clone:cloneFn},nil
	}
	source:=&snapshotReentrantOwnedObject{clone:cloneFn}
	cell,err:=NewAutomationOwnedReferenceCell("reentrant/tx-read",AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	tx,err=BeginAutomationOwnedReferenceTransaction(cell)
	if err!=nil {t.Fatal(err)}
	armed=true
	done:=make(chan error,1)
	go func(){value,readErr:=tx.Read(cell);if readErr==nil {readErr=CloseOwnedAutomationValue(value)};done<-readErr}()
	select {
	case err:=<-done:
		if err!=nil {t.Fatalf("Transaction.Read: %v",err)}
	case <-time.After(2*time.Second):
		t.Fatal("Transaction.Read deadlocked when Clone callback re-entered Rollback")
	}
}

func TestBeginAutomationOwnedReferenceTransactionCloneCanReenterCellClose(t *testing.T) {
	var cell *AutomationOwnedReferenceCell
	armed:=false
	source:=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		if armed {
			if err:=cell.Close();err!=nil {return nil,err}
		}
		return &snapshotReentrantOwnedObject{},nil
	}}
	var err error
	cell,err=NewAutomationOwnedReferenceCell("reentrant/begin",AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	armed=true
	done:=make(chan error,1)
	go func(){
		tx,beginErr:=BeginAutomationOwnedReferenceTransaction(cell)
		if beginErr==nil {beginErr=tx.Rollback()}
		done<-beginErr
	}()
	select {
	case err:=<-done:
		if err!=nil {t.Fatalf("Begin/Rollback: %v",err)}
	case <-time.After(2*time.Second):
		t.Fatal("Begin transaction deadlocked when Clone callback re-entered Cell.Close")
	}
	if source.closed!=1 {t.Fatalf("source close count=%d, want 1",source.closed)}
}


func TestAutomationOwnedByRefValueCloneCanReenterCellClose(t *testing.T) {
	var cell *AutomationOwnedReferenceCell
	source:=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		if err:=cell.Close();err!=nil {return nil,err}
		return &snapshotReentrantOwnedObject{},nil
	}}
	var err error
	cell,err=NewAutomationOwnedReferenceCell("reentrant/byref-descriptor",AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	done:=make(chan error,1)
	go func(){_,err:=AutomationOwnedByRefValue(cell,AutomationVTUnknown);done<-err}()
	select {
	case err:=<-done:
		if err==nil {t.Fatal("descriptor creation succeeded after callback closed the cell")}
	case <-time.After(2*time.Second):
		t.Fatal("ByRef descriptor creation deadlocked when Clone callback re-entered Cell.Close")
	}
	if source.closed!=1 {t.Fatalf("source close count=%d, want 1",source.closed)}
}

func TestAutomationOwnedByRefValueRejectsCellChangedDuringClone(t *testing.T) {
	started:=make(chan struct{})
	release:=make(chan struct{})
	source:=&snapshotReentrantOwnedObject{clone:func()(Object,error) {
		close(started)
		<-release
		return &snapshotReentrantOwnedObject{},nil
	}}
	cell,err:=NewAutomationOwnedReferenceCell("reentrant/byref-version",AutomationValue{VARTYPE:AutomationVTUnknown,Value:source})
	if err!=nil {t.Fatal(err)}
	done:=make(chan error,1)
	go func(){_,err:=AutomationOwnedByRefValue(cell,AutomationVTUnknown);done<-err}()
	<-started
	if err:=cell.Write(AutomationValue{VARTYPE:AutomationVTUnknown,Value:&automationOwnedObjectFixture{}});err!=nil {t.Fatalf("Write while validating descriptor: %v",err)}
	close(release)
	select {
	case err:=<-done:
		if err==nil {t.Fatal("descriptor creation succeeded after cell version changed")}
	case <-time.After(2*time.Second):
		t.Fatal("ByRef descriptor validation did not finish")
	}
	cell.mu.Lock()
	declared:=cell.hasDeclaredType
	cell.mu.Unlock()
	if declared {t.Fatal("descriptor validation declared a type on a changed cell")}
	if err:=cell.Close();err!=nil {t.Fatal(err)}
}


func TestAutomationOwnedReferenceCommitCleanupErrorReportsCommittedState(t *testing.T) {
	initial := &automationOwnedObjectFixture{failClose: true}
	cell, err := NewAutomationOwnedReferenceCell("com/commit/cleanup-state", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	// Replace the initial scalar with an owned object before beginning the
	// transaction so the old value's Release can fail after commit publication.
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: initial}); err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil { t.Fatal(err) }

	oldWrapper := initial.lastClone
	if oldWrapper == nil { t.Fatal("cell did not clone the initial owned object") }
	err = tx.Commit()
	var committedErr *AutomationOwnedReferenceCommitCleanupError
	if !errors.As(err, &committedErr) {
		t.Fatalf("Commit error = %v, want AutomationOwnedReferenceCommitCleanupError", err)
	}
	if committedErr.Unwrap() == nil { t.Fatal("commit cleanup error did not preserve its cause") }

	value, version, readErr := cell.Read()
	if readErr != nil { t.Fatalf("Read after committed cleanup failure: %v", readErr) }
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(42) || version != 2 {
		t.Fatalf("published value = (%#x, %#v), version=%d; want VT_I4 42, version 2", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }

	oldWrapper.failClose = false
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if oldWrapper.closed != 2 { t.Fatalf("old value Release attempts = %d, want 2", oldWrapper.closed) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceTransactionStageBatchCommitsAllCells(t *testing.T) {
	left, err := NewAutomationOwnedReferenceCell("com/batch/left", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	right, err := NewAutomationOwnedReferenceCell("com/batch/right", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(left, right, left)
	if err != nil { t.Fatal(err) }
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		left: {VARTYPE: AutomationVTI4, Value: int32(11)},
		right: {VARTYPE: AutomationVTI4, Value: int32(22)},
	}); err != nil { t.Fatalf("StageBatch: %v", err) }
	if err := tx.Commit(); err != nil { t.Fatalf("Commit: %v", err) }

	for _, item := range []struct{ cell *AutomationOwnedReferenceCell; want int32 }{{left, 11}, {right, 22}} {
		value, version, err := item.cell.Read()
		if err != nil { t.Fatal(err) }
		if value.Value != item.want || version != 1 {
			t.Fatalf("cell %q = %#v version %d; want %d version 1", item.cell.Identity(), value.Value, version, item.want)
		}
		if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	}
	if err := left.Close(); err != nil { t.Fatal(err) }
	if err := right.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceTransactionStageBatchValidationFailureIsAtomic(t *testing.T) {
	left, err := NewAutomationOwnedReferenceCell("com/batch/atomic-left", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	right, err := NewAutomationOwnedReferenceCell("com/batch/atomic-right", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(left, right)
	if err != nil { t.Fatal(err) }
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		left: {VARTYPE: AutomationVTI4, Value: int32(10)},
		right: {VARTYPE: AutomationVTI4, Value: int32(20)},
	}); err != nil { t.Fatal(err) }

	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		left: {VARTYPE: AutomationVTI4, Value: int32(100)},
		right: {VARTYPE: AutomationVTI4, Value: "not an int32"},
	})
	if err == nil { t.Fatal("StageBatch accepted an invalid member") }

	for _, item := range []struct{ cell *AutomationOwnedReferenceCell; want int32 }{{left, 10}, {right, 20}} {
		value, readErr := tx.Read(item.cell)
		if readErr != nil { t.Fatal(readErr) }
		if value.Value != item.want {
			t.Fatalf("staged cell %q = %#v; want previous staged value %d", item.cell.Identity(), value.Value, item.want)
		}
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil { t.Fatal(closeErr) }
	}
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if err := left.Close(); err != nil { t.Fatal(err) }
	if err := right.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceTransactionStageBatchConflictPublishesNothing(t *testing.T) {
	left, err := NewAutomationOwnedReferenceCell("com/batch/conflict-left", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	right, err := NewAutomationOwnedReferenceCell("com/batch/conflict-right", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(left, right)
	if err != nil { t.Fatal(err) }
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		left: {VARTYPE: AutomationVTI4, Value: int32(10)},
		right: {VARTYPE: AutomationVTI4, Value: int32(20)},
	}); err != nil { t.Fatal(err) }
	if err := left.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(99)}); err != nil { t.Fatal(err) }
	if err := tx.Commit(); err == nil { t.Fatal("Commit succeeded despite one cell version conflict") }

	leftValue, leftVersion, err := left.Read()
	if err != nil { t.Fatal(err) }
	rightValue, rightVersion, err := right.Read()
	if err != nil { t.Fatal(err) }
	if leftValue.Value != int32(99) || leftVersion != 1 {
		t.Fatalf("conflicting cell = %#v version %d; want external value 99 version 1", leftValue.Value, leftVersion)
	}
	if rightValue.Value != int32(2) || rightVersion != 0 {
		t.Fatalf("unconflicted cell = %#v version %d; want original value 2 version 0", rightValue.Value, rightVersion)
	}
	if err := CloseOwnedAutomationValue(leftValue); err != nil { t.Fatal(err) }
	if err := CloseOwnedAutomationValue(rightValue); err != nil { t.Fatal(err) }
	if err := tx.RetryCleanup(); err != nil { t.Fatal(err) }
	if err := left.Close(); err != nil { t.Fatal(err) }
	if err := right.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceStageBatchReplacementCleanupFailureKeepsNewBatch(t *testing.T) {
	left, err := NewAutomationOwnedReferenceCell("com/batch/replace-cleanup-left", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{},
	})
	if err != nil { t.Fatal(err) }
	right, err := NewAutomationOwnedReferenceCell("com/batch/replace-cleanup-right", AutomationValue{
		VARTYPE: AutomationVTI4, Value: int32(2),
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(left, right)
	if err != nil { t.Fatal(err) }

	oldSource := &automationOwnedObjectFixture{failClose: true}
	if err := tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		left: {VARTYPE: AutomationVTUnknown, Value: oldSource},
		right: {VARTYPE: AutomationVTI4, Value: int32(20)},
	}); err != nil {
		t.Fatalf("initial StageBatch: %v", err)
	}
	oldWrapper := oldSource.lastClone
	if oldWrapper == nil { t.Fatal("initial batch did not create an owned object clone") }

	err = tx.StageBatch(map[*AutomationOwnedReferenceCell]AutomationValue{
		left: {VARTYPE: AutomationVTI4, Value: int32(10)},
		right: {VARTYPE: AutomationVTI4, Value: int32(22)},
	})
	var cleanupErr *AutomationOwnedReferenceStageCleanupError
	if !errors.As(err, &cleanupErr) {
		t.Fatalf("replacement StageBatch error = %v, want AutomationOwnedReferenceStageCleanupError", err)
	}
	if len(tx.pending) != 1 {
		t.Fatalf("pending cleanup owners = %d, want 1", len(tx.pending))
	}
	if oldWrapper.closed != 1 {
		t.Fatalf("superseded staged wrapper Release attempts = %d, want 1", oldWrapper.closed)
	}

	for _, item := range []struct {
		cell *AutomationOwnedReferenceCell
		want int32
	}{{left, 10}, {right, 22}} {
		value, readErr := tx.Read(item.cell)
		if readErr != nil { t.Fatal(readErr) }
		if value.VARTYPE != AutomationVTI4 || value.Value != item.want {
			t.Fatalf("staged cell %q = (%#x, %#v), want VT_I4 %d", item.cell.Identity(), value.VARTYPE, value.Value, item.want)
		}
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil { t.Fatal(closeErr) }
	}

	oldWrapper.failClose = false
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup superseded staged value: %v", err)
	}
	if oldWrapper.closed != 2 {
		t.Fatalf("superseded staged wrapper total Release attempts = %d, want 2", oldWrapper.closed)
	}
	if len(tx.pending) != 0 {
		t.Fatalf("pending cleanup owners after retry = %d, want 0", len(tx.pending))
	}

	if err := tx.Commit(); err != nil { t.Fatalf("Commit replacement batch: %v", err) }
	for _, item := range []struct {
		cell *AutomationOwnedReferenceCell
		want int32
	}{{left, 10}, {right, 22}} {
		value, version, readErr := item.cell.Read()
		if readErr != nil { t.Fatal(readErr) }
		if value.VARTYPE != AutomationVTI4 || value.Value != item.want || version != 1 {
			t.Fatalf("committed cell %q = (%#x, %#v), version %d; want VT_I4 %d, version 1", item.cell.Identity(), value.VARTYPE, value.Value, version, item.want)
		}
		if closeErr := CloseOwnedAutomationValue(value); closeErr != nil { t.Fatal(closeErr) }
	}
	if err := left.Close(); err != nil { t.Fatal(err) }
	if err := right.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationOwnedReferenceTransactionRetryDoesNotOverlapCommitRelease(t *testing.T) {
	var tx *AutomationOwnedReferenceTransaction
	started := make(chan struct{})
	release := make(chan struct{})
	var blockOnce sync.Once
	var callbackRetryErr error

	initial := &reentrantOwnedReferenceObject{
		onClose: func() error {
			blockOnce.Do(func() {
				// Re-entry must be non-blocking while Commit owns the cleanup
				// pass. The pending owner must remain queued for a later retry.
				callbackRetryErr = tx.RetryCleanup()
				close(started)
				<-release
			})
			return nil
		},
	}
	cell, err := NewAutomationOwnedReferenceCell("com/transaction/concurrent-retry", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	tx, err = BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: &automationOwnedObjectFixture{}}); err != nil {
		t.Fatal(err)
	}

	pendingObject := &reentrantOwnedReferenceObject{}
	pendingOwner, err := NewAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: pendingObject})
	if err != nil { t.Fatal(err) }
	tx.mu.Lock()
	tx.assignPendingOrderLocked(pendingOwner)
	tx.pending = append(tx.pending, pendingOwner)
	tx.mu.Unlock()
	pendingWrapper := pendingObject.lastClone
	if pendingWrapper == nil { t.Fatal("pending owner was not cloned") }

	commitResult := make(chan error, 1)
	go func() { commitResult <- tx.Commit() }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not enter its Release callback")
	}

	if pendingWrapper.closeCalls != 0 {
		t.Fatalf("concurrent RetryCleanup released a later owner during Commit: close calls=%d", pendingWrapper.closeCalls)
	}
	if callbackRetryErr != nil {
		t.Fatalf("re-entrant RetryCleanup: %v", callbackRetryErr)
	}
	close(release)

	select {
	case err := <-commitResult:
		if err != nil { t.Fatalf("Commit: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("Commit did not finish after the Release callback was unblocked")
	}

	if pendingWrapper.closeCalls != 0 {
		t.Fatalf("Commit unexpectedly consumed separately queued cleanup: close calls=%d", pendingWrapper.closeCalls)
	}
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup after Commit: %v", err) }
	if pendingWrapper.closeCalls != 1 {
		t.Fatalf("queued owner close calls=%d, want 1", pendingWrapper.closeCalls)
	}
	if err := cell.Close(); err != nil { t.Fatal(err) }
}
