package runtime

import "testing"

func TestAutomationOwnedReferenceCellWriteRejectedValueCleanupCanBeRetried(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/reject/closed", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }

	source := &automationOwnedObjectFixture{failClose: true}
	err = cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if err == nil { t.Fatal("Write succeeded on a closed cell") }
	if len(cell.pending) != 1 { t.Fatalf("pending cleanup count = %d, want 1", len(cell.pending)) }
	wrapper := source.lastClone
	if wrapper == nil || wrapper.closed != 1 { t.Fatal("rejected clone was not released exactly once") }

	wrapper.failClose = false
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if wrapper.closed != 2 { t.Fatalf("release attempts = %d, want 2", wrapper.closed) }
	if err := cell.RetryCleanup(); err != nil { t.Fatal(err) }
	if wrapper.closed != 2 { t.Fatal("successful cleanup was repeated") }
}

func TestAutomationOwnedReferenceCellTypeRejectedValueCleanupCanBeRetried(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/reject/type", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTI4); err != nil { t.Fatal(err) }

	source := &automationOwnedObjectFixture{failClose: true}
	err = cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if err == nil { t.Fatal("Write accepted a mismatched VARTYPE") }
	if len(cell.pending) != 1 { t.Fatalf("pending cleanup count = %d, want 1", len(cell.pending)) }
	wrapper := source.lastClone
	if wrapper == nil || wrapper.closed != 1 { t.Fatal("rejected clone was not released exactly once") }

	wrapper.failClose = false
	if err := cell.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if wrapper.closed != 2 { t.Fatalf("release attempts = %d, want 2", wrapper.closed) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceTransactionRejectedStageCleanupCanBeRetried(t *testing.T) {
	cell, err := NewAutomationOwnedReferenceCell("com/reject/stage", AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)})
	if err != nil { t.Fatal(err) }
	if _, err := AutomationOwnedByRefValue(cell, AutomationVTI4); err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }

	source := &automationOwnedObjectFixture{failClose: true}
	err = tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source})
	if err == nil { t.Fatal("Stage accepted a mismatched VARTYPE") }
	if len(tx.pending) != 1 { t.Fatalf("pending cleanup count = %d, want 1", len(tx.pending)) }
	wrapper := source.lastClone
	if wrapper == nil || wrapper.closed != 1 { t.Fatal("rejected staged clone was not released exactly once") }

	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	wrapper.failClose = false
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	if wrapper.closed != 2 { t.Fatalf("release attempts = %d, want 2", wrapper.closed) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}
