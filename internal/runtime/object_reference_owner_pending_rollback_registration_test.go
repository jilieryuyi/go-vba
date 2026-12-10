package runtime

import (
	"errors"
	"testing"
	"time"
)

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
