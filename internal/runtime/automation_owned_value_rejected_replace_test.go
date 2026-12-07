package runtime

import "testing"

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
