package runtime

import (
	"errors"
	"testing"
)

func TestAutomationOwnedValueRejectedReplaceRetainsFailedCleanup(t *testing.T) {
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(7)})
	if err != nil { t.Fatal(err) }
	if err := owner.Close(); err != nil { t.Fatal(err) }

	rejected := &automationOwnedObjectFixture{failClose: true}
	_, err = owner.Replace(AutomationValue{VARTYPE: AutomationVTUnknown, Value: rejected})
	if err == nil { t.Fatal("Replace succeeded on a closed owner") }
	if rejected.closed != 1 { t.Fatalf("initial rejected cleanup attempts = %d, want 1", rejected.closed) }

	var releaseErr *AutomationCloneError
	if errors.As(err, &releaseErr) { t.Fatal("Replace rejection should report cleanup directly, not as clone rollback") }
	rejected.failClose = false
	if err := owner.Close(); err != nil { t.Fatalf("retry rejected replacement cleanup: %v", err) }
	if rejected.closed != 2 { t.Fatalf("rejected cleanup attempts after retry = %d, want 2", rejected.closed) }
	if err := owner.Close(); err != nil { t.Fatal(err) }
	if rejected.closed != 2 { t.Fatal("successful rejected cleanup was repeated") }
}
