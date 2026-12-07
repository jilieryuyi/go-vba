package runtime

import (
	"errors"
	"testing"
)

var errActiveOwnerRetryCloneFailure = errors.New("injected nested clone failure")

type activeOwnerRetryReentrantObject struct {
	onClose func() error
	calls *int
	cloneCalls *int
	failClone bool
}

func (o *activeOwnerRetryReentrantObject) CloneAutomationObjectReference() (Object, error) {
	if o.failClone {
		return nil, errActiveOwnerRetryCloneFailure
	}
	return &activeOwnerRetryReentrantObject{onClose:o.onClose, calls:o.cloneCalls}, nil
}

func (o *activeOwnerRetryReentrantObject) Close() error {
	if o.calls != nil {
		*o.calls++
	}
	if o.onClose != nil {
		return o.onClose()
	}
	return nil
}

func TestAutomationOwnedReferenceCellRetryCleanupReentrantCloseDuringActiveOwnerRetry(t *testing.T) {
	cloneReleases := 0
	sourceReleases := 0
	var cell *AutomationOwnedReferenceCell
	source := &activeOwnerRetryReentrantObject{
		calls:&sourceReleases,
		cloneCalls:&cloneReleases,
		onClose:func() error { return cell.Close() },
	}
	value := AutomationValue{
		VARTYPE:AutomationVTArray | AutomationVTVariant,
		Bounds:[]ArrayBound{{Lower:0, Upper:1}},
		Value:[]AutomationValue{
			{VARTYPE:AutomationVTUnknown, Value:source},
			{VARTYPE:AutomationVTDispatch, Value:&activeOwnerRetryReentrantObject{failClone:true}},
		},
	}
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/cell/active-owner-reentrant-close", value)
	if err != nil { t.Fatal(err) }

	if _, _, err := cell.Read(); err == nil {
		t.Fatal("Read should fail after the second nested clone fails")
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup with reentrant Close: %v", err)
	}
	if !cell.closed {
		t.Fatal("reentrant Close should close the cell")
	}
	if cloneReleases != 1 {
		t.Fatalf("rolled-back clone Release calls = %d, want 1", cloneReleases)
	}
	if sourceReleases != 1 {
		t.Fatalf("source Release calls = %d, want 1", sourceReleases)
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("final RetryCleanup: %v", err)
	}
	if cloneReleases != 1 || sourceReleases != 1 {
		t.Fatalf("Release callbacks repeated after successful cleanup: clone=%d source=%d", cloneReleases, sourceReleases)
	}
}
