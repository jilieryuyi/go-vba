package runtime

import (
	"errors"
	"testing"
)

type beginRetryAutomationObject struct {
	failClone  bool
	closeCalls *int
}

func (o *beginRetryAutomationObject) CloneAutomationObjectReference() (Object, error) {
	if o.failClone {
		return nil, errors.New("injected Begin snapshot clone failure")
	}
	return &beginRetryAutomationObject{closeCalls: o.closeCalls}, nil
}

func (o *beginRetryAutomationObject) Close() error {
	if o.closeCalls != nil {
		*o.closeCalls++
		if *o.closeCalls == 1 {
			return errors.New("injected snapshot Release failure")
		}
	}
	return nil
}

func TestAutomationOwnedReferenceBeginFailureRetainsFailedSnapshotCleanup(t *testing.T) {
	callsA, callsB := 0, 0
	newCell := func(identity string, calls *int, failClone bool) *AutomationOwnedReferenceCell {
		t.Helper()
		cell, err := NewAutomationOwnedReferenceCell(identity, AutomationValue{
			VARTYPE: AutomationVTUnknown,
			Value:   &beginRetryAutomationObject{failClone: failClone, closeCalls: calls},
		})
		if err != nil {
			t.Fatal(err)
		}
		return cell
	}

	cellA := newCell("com/transaction/begin-retry/a", &callsA, false)
	cellB := newCell("com/transaction/begin-retry/b", &callsB, false)
	cellC := newCell("com/transaction/begin-retry/c", nil, true)

	_, err := BeginAutomationOwnedReferenceTransaction(cellC, cellB, cellA)
	if err == nil {
		t.Fatal("Begin should fail when the final snapshot clone fails")
	}
	if len(cellB.pending) != 1 {
		t.Fatalf("cell B retained cleanup owners = %d, want 1", len(cellB.pending))
	}
	if callsB != 1 {
		t.Fatalf("cell B snapshot Release calls = %d, want 1 failed attempt", callsB)
	}
	if callsA != 1 {
		t.Fatalf("cell A snapshot Release calls = %d, want 1 successful attempt", callsA)
	}

	if err := cellB.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if len(cellB.pending) != 0 {
		t.Fatalf("cell B pending cleanup owners after retry = %d, want 0", len(cellB.pending))
	}
	if callsB != 2 {
		t.Fatalf("cell B snapshot Release calls after retry = %d, want 2", callsB)
	}

	if err := cellA.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cellC.Close(); err != nil {
		t.Fatal(err)
	}
}
