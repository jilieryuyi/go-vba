package runtime

import (
	"errors"
	"testing"
	"time"
)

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
		if !errors.Is(asError(recovered), errOwnerCloneRollbackPanic) {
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

func asError(value any) error {
	err, _ := value.(error)
	return err
}
