package runtime

import (
	"errors"
	"testing"
)

var errCellRetryStatusCloneFailure = errors.New("injected clone failure for cleanup status test")

type cellRetryStatusObject struct {
	failClone bool
	closeCalls *int
	onClose func() error
	failFirstClose bool
}

func (o *cellRetryStatusObject) CloneAutomationObjectReference() (Object, error) {
	if o.failClone {
		return nil, errCellRetryStatusCloneFailure
	}
	return &cellRetryStatusObject{
		closeCalls:o.closeCalls,
		onClose:o.onClose,
		failFirstClose:o.failFirstClose,
	}, nil
}

func (o *cellRetryStatusObject) Close() error {
	if o.closeCalls != nil {
		(*o.closeCalls)++
		if o.failFirstClose && *o.closeCalls == 1 {
			return errors.New("injected first Release failure")
		}
	}
	if o.onClose != nil {
		return o.onClose()
	}
	return nil
}

func TestAutomationOwnedReferenceCellRetryCleanupStatusReportsReentrantPassIncomplete(t *testing.T) {
	cloneReleaseCalls := 0
	var cell *AutomationOwnedReferenceCell
	var nestedComplete bool
	var nestedErr error
	source := &cellRetryStatusObject{
		closeCalls:&cloneReleaseCalls,
		onClose:func() error {
			nestedComplete, nestedErr = cell.RetryCleanupStatus()
			return nil
		},
		failFirstClose:true,
	}
	value := AutomationValue{
		VARTYPE:AutomationVTArray | AutomationVTVariant,
		Bounds:[]ArrayBound{{Lower:0, Upper:1}},
		Value:[]AutomationValue{
			{VARTYPE:AutomationVTUnknown, Value:source},
			{VARTYPE:AutomationVTDispatch, Value:&cellRetryStatusObject{failClone:true}},
		},
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/cell/retry-status-reentrant", value)
	if err != nil { t.Fatal(err) }
	if _, _, err := cell.Read(); err == nil {
		t.Fatal("Read should fail after the second nested clone fails")
	}

	complete, err := cell.RetryCleanupStatus()
	if err != nil { t.Fatalf("RetryCleanupStatus: %v", err) }
	if !complete { t.Fatal("RetryCleanupStatus should complete after the retained Release succeeds") }
	if nestedComplete {
		t.Fatal("reentrant RetryCleanupStatus reported complete while the outer pass was active")
	}
	if nestedErr != nil {
		t.Fatalf("reentrant RetryCleanupStatus error = %v, want nil", nestedErr)
	}
	if cloneReleaseCalls != 2 {
		t.Fatalf("nested clone Release calls = %d, want initial failure plus one successful retry", cloneReleaseCalls)
	}
	if complete, err := cell.RetryCleanupStatus(); err != nil || !complete {
		t.Fatalf("idle RetryCleanupStatus = (%v, %v), want (true, nil)", complete, err)
	}
	if err := cell.Close(); err != nil { t.Fatalf("Close: %v", err) }
}


func TestAutomationOwnedReferenceCellRetryCleanupStatusWaitsForActiveSnapshot(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell(
		"com/cell/retry-status-active-snapshot",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)},
	)
	if err != nil {
		t.Fatal(err)
	}

	cell.mu.Lock()
	owner := cell.owner
	cell.mu.Unlock()
	if _, err := owner.beginSnapshot(); err != nil {
		t.Fatalf("begin source snapshot: %v", err)
	}

	complete, err := cell.RetryCleanupStatus()
	if err != nil {
		t.Fatalf("RetryCleanupStatus during active snapshot: %v", err)
	}
	if complete {
		t.Fatal("RetryCleanupStatus reported complete while a source snapshot was pinned")
	}

	if err := owner.finishSnapshot(); err != nil {
		t.Fatalf("finish source snapshot: %v", err)
	}
	complete, err = cell.RetryCleanupStatus()
	if err != nil || !complete {
		t.Fatalf("RetryCleanupStatus after snapshot release = (%v, %v), want (true, nil)", complete, err)
	}
	if err := cell.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}
