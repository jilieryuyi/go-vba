package runtime

import (
	"errors"
	"testing"
)

func TestAutomationOwnedValueRetriesOnlyFailedArrayLeaves(t *testing.T) {
	first := &automationOwnedObjectFixture{}
	second := &automationOwnedObjectFixture{failClose: true}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTDispatch, Value: second},
		},
	}
	owner, err := AdoptAutomationOwnedValue(value)
	if err != nil { t.Fatal(err) }

	if err := owner.Close(); err == nil { t.Fatal("expected second leaf cleanup failure") }
	if second.closed != 1 { t.Fatalf("failed leaf attempts = %d, want 1", second.closed) }
	if first.closed != 1 { t.Fatalf("successful leaf attempts = %d, want 1", first.closed) }

	second.failClose = false
	if err := owner.Close(); err != nil { t.Fatalf("retry Close: %v", err) }
	if second.closed != 2 { t.Fatalf("failed leaf attempts after retry = %d, want 2", second.closed) }
	if first.closed != 1 { t.Fatalf("successful leaf was released again: %d", first.closed) }
	if err := owner.Close(); err != nil { t.Fatal(err) }
	if first.closed != 1 || second.closed != 2 { t.Fatal("Close after success repeated a leaf release") }
}

func TestAutomationOwnedValueReplaceTransfersOldCleanupObligations(t *testing.T) {
	old := &automationOwnedObjectFixture{}
	next := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: old})
	if err != nil { t.Fatal(err) }
	previous, err := owner.Replace(AutomationValue{VARTYPE: AutomationVTUnknown, Value: next})
	if err != nil { t.Fatal(err) }
	if old.closed != 0 { t.Fatal("Replace released the transferred previous value") }
	if err := CloseOwnedAutomationValue(previous); err != nil { t.Fatal(err) }
	if old.closed != 1 { t.Fatalf("previous wrapper close count = %d, want 1", old.closed) }
	if err := owner.Close(); err != nil { t.Fatal(err) }
	if next.closed != 1 { t.Fatalf("replacement wrapper close count = %d, want 1", next.closed) }
}

func TestAutomationOwnedValueTakeDisownsEveryLeaf(t *testing.T) {
	first := &automationOwnedObjectFixture{}
	second := &automationOwnedObjectFixture{}
	value := AutomationValue{
		VARTYPE: AutomationVTArray | AutomationVTVariant,
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		Value: []AutomationValue{
			{VARTYPE: AutomationVTUnknown, Value: first},
			{VARTYPE: AutomationVTUnknown, Value: second},
		},
	}
	owner, err := AdoptAutomationOwnedValue(value)
	if err != nil { t.Fatal(err) }
	taken, err := owner.Take()
	if err != nil { t.Fatal(err) }
	if err := owner.Close(); err != nil { t.Fatal(err) }
	if first.closed != 0 || second.closed != 0 { t.Fatal("owner released resources after Take") }
	if err := CloseOwnedAutomationValue(taken); err != nil { t.Fatal(err) }
	if first.closed != 1 || second.closed != 1 { t.Fatal("caller did not inherit all cleanup obligations") }
}

func TestAutomationOwnedValueSnapshotCloneRollbackErrorRemainsDiscoverable(t *testing.T) {
	source := &automationOwnedObjectFixture{}
	owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if err != nil { t.Fatal(err) }
	source.failClone = true
	_, err = owner.Snapshot()
	if err == nil { t.Fatal("expected snapshot clone failure") }
	var cloneErr *AutomationCloneError
	if errors.As(err, &cloneErr) { t.Fatal("clone error unexpectedly carried rollback resources without any acquired clone") }
	if err := owner.Close(); err != nil { t.Fatal(err) }
}
