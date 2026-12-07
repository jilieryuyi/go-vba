package runtime

import (
	"errors"
	"testing"
)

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
