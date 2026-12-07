package runtime

import (
	"errors"
	"testing"
)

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
