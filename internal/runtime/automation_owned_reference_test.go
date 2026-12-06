package runtime

import "testing"

func TestAutomationOwnedReferenceTransactionCommitTransfersAndReleases(t *testing.T) {
	initial := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/byref/arg0", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	replacementSource := &automationOwnedObjectFixture{}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell, cell)
	if err != nil { t.Fatal(err) }
	if len(tx.snapshots) != 1 { t.Fatalf("snapshot count = %d, want 1", len(tx.snapshots)) }
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: replacementSource}); err != nil { t.Fatal(err) }
	stagedWrapper := tx.staged[cell].value.Value.(*automationOwnedObjectFixture)
	if err := tx.Commit(); err != nil { t.Fatal(err) }
	if initial.closed != 1 { t.Fatalf("replaced initial wrapper close count = %d, want 1", initial.closed) }
	if stagedWrapper.closed != 0 { t.Fatal("commit released the newly transferred staged wrapper") }
	if len(tx.snapshots) != 0 || len(tx.staged) != 0 { t.Fatal("commit retained transaction-owned snapshots or staged values") }
	read, _, err := cell.Read()
	if err != nil { t.Fatal(err) }
	readWrapper := read.Value.(*automationOwnedObjectFixture)
	if readWrapper == stagedWrapper { t.Fatal("Read returned the cell's owned wrapper instead of a clone") }
	if err := CloseOwnedAutomationValue(read); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
	if stagedWrapper.closed != 1 { t.Fatalf("transferred wrapper close count = %d, want 1", stagedWrapper.closed) }
	if _, _, err := cell.Read(); err == nil { t.Fatal("Read succeeded after cell Close") }
}

func TestAutomationOwnedReferenceTransactionRollbackReleasesPrivateCopies(t *testing.T) {
	initial := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/rollback/arg0", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	source := &automationOwnedObjectFixture{}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	snapshotWrapper := tx.snapshots[cell].owner.value.Value.(*automationOwnedObjectFixture)
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source}); err != nil { t.Fatal(err) }
	stagedWrapper := tx.staged[cell].value.Value.(*automationOwnedObjectFixture)
	if err := tx.Rollback(); err != nil { t.Fatal(err) }
	if snapshotWrapper.closed != 1 { t.Fatalf("snapshot close count = %d, want 1", snapshotWrapper.closed) }
	if stagedWrapper.closed != 1 { t.Fatalf("staged close count = %d, want 1", stagedWrapper.closed) }
	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if value.Value.(*automationOwnedObjectFixture) == initial { t.Fatal("Read unexpectedly exposed the original owned wrapper") }
	if version != 0 { t.Fatalf("cell version after rollback = %d, want 0", version) }
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if initial.closed != 0 { t.Fatal("rollback released the cell's original object") }
	if err := cell.Close(); err != nil { t.Fatal(err) }
	if initial.closed != 1 { t.Fatalf("original close count = %d, want 1", initial.closed) }
}

func TestAutomationOwnedReferenceTransactionConflictReleasesUnpublishedStage(t *testing.T) {
	initial := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/conflict/arg0", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil { t.Fatal(err) }
	snapshotWrapper := tx.snapshots[cell].owner.value.Value.(*automationOwnedObjectFixture)
	source := &automationOwnedObjectFixture{}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTUnknown, Value: source}); err != nil { t.Fatal(err) }
	stagedWrapper := tx.staged[cell].value.Value.(*automationOwnedObjectFixture)
	concurrent := &automationOwnedObjectFixture{}
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: concurrent}); err != nil { t.Fatal(err) }
	if initial.closed != 1 { t.Fatalf("concurrently replaced original close count = %d, want 1", initial.closed) }
	if err := tx.Commit(); err == nil { t.Fatal("Commit succeeded despite cell version conflict") }
	if snapshotWrapper.closed != 1 { t.Fatalf("conflicted snapshot close count = %d, want 1", snapshotWrapper.closed) }
	if stagedWrapper.closed != 1 { t.Fatalf("conflicted stage close count = %d, want 1", stagedWrapper.closed) }
	value, version, err := cell.Read()
	if err != nil { t.Fatal(err) }
	if version != 1 { t.Fatalf("cell version = %d, want 1", version) }
	if err := CloseOwnedAutomationValue(value); err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
}

func TestAutomationOwnedReferenceCellWriteAfterCloseDoesNotLeak(t *testing.T) {
	initial := &automationOwnedObjectFixture{}
	cell, err := NewAutomationOwnedReferenceCell("com/closed/arg0", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: initial,
	})
	if err != nil { t.Fatal(err) }
	if err := cell.Close(); err != nil { t.Fatal(err) }
	replacement := &automationOwnedObjectFixture{}
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: replacement}); err == nil {
		t.Fatal("Write succeeded after Close")
	}
	if replacement.clones != 1 { t.Fatalf("replacement clone attempts = %d, want 1", replacement.clones) }
	if initial.closed != 1 { t.Fatalf("initial close count = %d, want 1", initial.closed) }
}
