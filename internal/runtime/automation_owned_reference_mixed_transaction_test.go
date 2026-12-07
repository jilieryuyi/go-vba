package runtime

import (
	"errors"
	"testing"
	"strings"
)

func TestAutomationMixedByRefCommitCleanupFailureDoesNotRepublish(t *testing.T) {
	transient := errors.New("mixed transaction old-owner Release failed")
	initial := &automationOwnedObjectFixture{}
	ownedCell, err := NewAutomationOwnedReferenceCell(
		"mixed/cleanup/owned",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: initial},
	)
	if err != nil { t.Fatal(err) }
	// The cell owns a clone; keep the concrete superseded owner so the failure
	// can be injected after Begin has made its independent transaction snapshot.
	oldOwner := initial.lastClone
	if oldOwner == nil { t.Fatal("owned cell did not retain its cloned owner") }

	ordinaryCell, err := NewAutomationReferenceCell(
		"mixed/cleanup/ordinary",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)},
	)
	if err != nil { t.Fatal(err) }
	ownedTx, err := BeginAutomationOwnedReferenceTransaction(ownedCell)
	if err != nil { t.Fatal(err) }
	ordinaryTx, err := BeginAutomationReferenceTransaction(ordinaryCell)
	if err != nil { t.Fatal(err) }

	if err := ownedTx.Stage(ownedCell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(42)}); err != nil { t.Fatal(err) }
	if err := ordinaryTx.Stage(ordinaryCell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(84)}); err != nil { t.Fatal(err) }
	oldOwner.failClose = true

	commitErr := commitAutomationByRefTransactions(ownedTx, ordinaryTx)
	var cleanupErr *AutomationOwnedReferenceCommitCleanupError
	if !errors.As(commitErr, &cleanupErr) {
		// The typed error is the contract; the underlying fixture error is
		// checked below through its stable text because each Close creates it.
		t.Fatalf("coordinated commit error = %T (%v), want committed cleanup error", commitErr, commitErr)
	}
	if commitErr == nil || !containsAutomationTestText(commitErr.Error(), "fixture close failure") {
		t.Fatalf("coordinated commit error = %v, want fixture cleanup failure", commitErr)
	}
	state, complete := ownedTx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || complete {
		t.Fatalf("owned transaction status = (%v, %t), want (Committed, false)", state, complete)
	}

	ownedValue, ownedVersion, err := ownedCell.Read()
	if err != nil { t.Fatal(err) }
	if ownedValue.VARTYPE != AutomationVTI4 || ownedValue.Value != int32(42) || ownedVersion != 1 {
		t.Fatalf("owned publication = (%#x, %#v) version %d, want VT_I4 42 version 1", ownedValue.VARTYPE, ownedValue.Value, ownedVersion)
	}
	if err := CloseOwnedAutomationValue(ownedValue); err != nil { t.Fatal(err) }
	ordinaryValue, ordinaryVersion, err := ordinaryCell.Read()
	if err != nil { t.Fatal(err) }
	if ordinaryValue.Value != int32(84) || ordinaryVersion != 1 {
		t.Fatalf("ordinary publication = %#v version %d, want 84 version 1", ordinaryValue.Value, ordinaryVersion)
	}

	oldOwner.failClose = false
	if err := ownedTx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	state, complete = ownedTx.LifecycleStatus()
	if state != AutomationOwnedReferenceTransactionCommitted || !complete {
		t.Fatalf("owned transaction after cleanup retry = (%v, %t), want (Committed, true)", state, complete)
	}
	ownedValue, ownedVersion, err = ownedCell.Read()
	if err != nil { t.Fatal(err) }
	if ownedValue.VARTYPE != AutomationVTI4 || ownedValue.Value != int32(42) || ownedVersion != 1 {
		t.Fatalf("owned value after retry = (%#x, %#v) version %d; cleanup retry republished data", ownedValue.VARTYPE, ownedValue.Value, ownedVersion)
	}
	if err := CloseOwnedAutomationValue(ownedValue); err != nil { t.Fatal(err) }
	ordinaryValue, ordinaryVersion, err = ordinaryCell.Read()
	if err != nil { t.Fatal(err) }
	if ordinaryValue.Value != int32(84) || ordinaryVersion != 1 {
		t.Fatalf("ordinary value after retry = %#v version %d; expected unchanged publication", ordinaryValue.Value, ordinaryVersion)
	}
	if err := ownedCell.Close(); err != nil { t.Fatal(err) }
}

// containsAutomationTestText keeps this test independent of a particular
// wrapper chain while still checking the fixture's deterministic failure.
func containsAutomationTestText(value, fragment string) bool {
	return len(value) >= len(fragment) && strings.Contains(value, fragment)
}
