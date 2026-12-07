package runtime

import (
	"errors"
	"testing"
	"strings"
	"sync"
	"time"
)

func TestAutomationMixedByRefCommitCleanupFailureDoesNotRepublish(t *testing.T) {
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
	if commitErr == nil || !strings.Contains(commitErr.Error(), "fixture close failure") {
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


func TestAutomationMixedByRefCoordinatorConcurrentCommitLiveness(t *testing.T) {
	ownedCell, err := NewAutomationOwnedReferenceCell(
		"mixed/concurrent/owned",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(0)},
	)
	if err != nil { t.Fatal(err) }
	ordinaryCell, err := NewAutomationReferenceCell(
		"mixed/concurrent/ordinary",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(0)},
	)
	if err != nil { t.Fatal(err) }

	const workers = 12
	const iterations = 16
	var wait sync.WaitGroup
	failures := make(chan error, workers*iterations)
	for worker := 0; worker < workers; worker++ {
		wait.Add(1)
		go func(worker int) {
			defer wait.Done()
			for iteration := 0; iteration < iterations; iteration++ {
				ownedTx, beginErr := BeginAutomationOwnedReferenceTransaction(ownedCell)
				if beginErr != nil { failures <- beginErr; continue }
				ordinaryTx, beginErr := BeginAutomationReferenceTransaction(ordinaryCell)
				if beginErr != nil {
					_ = ownedTx.Rollback()
					failures <- beginErr
					continue
				}
				value := int32(worker*iterations + iteration + 1)
				if stageErr := ownedTx.Stage(ownedCell, AutomationValue{VARTYPE: AutomationVTI4, Value: value}); stageErr != nil {
					_ = ownedTx.Rollback()
					_ = ordinaryTx.Rollback()
					failures <- stageErr
					continue
				}
				if stageErr := ordinaryTx.Stage(ordinaryCell, AutomationValue{VARTYPE: AutomationVTI4, Value: value}); stageErr != nil {
					_ = ownedTx.Rollback()
					_ = ordinaryTx.Rollback()
					failures <- stageErr
					continue
				}
				// Version conflicts are expected under contention; the property
				// under test is bounded completion with no lock-order deadlock.
				_ = commitAutomationByRefTransactions(ownedTx, ordinaryTx)
			}
		}(worker)
	}
	done := make(chan struct{})
	go func() { wait.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		t.Fatal("concurrent mixed transaction commits deadlocked or exceeded the liveness bound")
	}
	close(failures)
	for err := range failures { t.Errorf("unexpected transaction setup/staging error: %v", err) }

	ownedValue, _, err := ownedCell.Read()
	if err != nil { t.Fatal(err) }
	if ownedValue.VARTYPE != AutomationVTI4 { t.Fatalf("owned cell VARTYPE = %#x, want VT_I4", ownedValue.VARTYPE) }
	if err := CloseOwnedAutomationValue(ownedValue); err != nil { t.Fatal(err) }
	if _, _, err := ordinaryCell.Read(); err != nil { t.Fatal(err) }
	if err := ownedCell.Close(); err != nil { t.Fatal(err) }
}


func TestAutomationMixedByRefConflictPreventsCrossFamilyPublication(t *testing.T) {
	for _, conflictFamily := range []string{"ordinary", "owned"} {
		t.Run(conflictFamily+"-conflict", func(t *testing.T) {
			ownedCell, err := NewAutomationOwnedReferenceCell(
				"mixed/atomic/"+conflictFamily+"/owned",
				AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)},
			)
			if err != nil { t.Fatal(err) }
			ordinaryCell, err := NewAutomationReferenceCell(
				"mixed/atomic/"+conflictFamily+"/ordinary",
				AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
			)
			if err != nil { t.Fatal(err) }

			ownedTx, err := BeginAutomationOwnedReferenceTransaction(ownedCell)
			if err != nil { t.Fatal(err) }
			ordinaryTx, err := BeginAutomationReferenceTransaction(ordinaryCell)
			if err != nil {
				_ = ownedTx.Rollback()
				t.Fatal(err)
			}
			if err := ownedTx.Stage(ownedCell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(10)}); err != nil { t.Fatal(err) }
			if err := ordinaryTx.Stage(ordinaryCell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(20)}); err != nil { t.Fatal(err) }

			if conflictFamily == "ordinary" {
				if err := ordinaryCell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(200)}); err != nil { t.Fatal(err) }
			} else {
				if err := ownedCell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(100)}); err != nil { t.Fatal(err) }
			}

			if err := commitAutomationByRefTransactions(ownedTx, ordinaryTx); err == nil {
				t.Fatal("mixed commit succeeded despite a stale snapshot")
			}

			ordinaryValue, ordinaryVersion, err := ordinaryCell.Read()
			if err != nil { t.Fatal(err) }
			ownedValue, ownedVersion, err := ownedCell.Read()
			if err != nil { t.Fatal(err) }
			defer func() {
				if err := CloseOwnedAutomationValue(ownedValue); err != nil { t.Errorf("close owned read snapshot: %v", err) }
			}()

			if conflictFamily == "ordinary" {
				if ordinaryValue.Value != int32(200) || ordinaryVersion != 1 {
					t.Fatalf("conflicting ordinary cell = (%#v, version %d), want external value 200/version 1", ordinaryValue.Value, ordinaryVersion)
				}
				if ownedValue.Value != int32(1) || ownedVersion != 0 {
					t.Fatalf("unconflicted owned cell = (%#v, version %d), want original 1/version 0", ownedValue.Value, ownedVersion)
				}
			} else {
				if ownedValue.Value != int32(100) || ownedVersion != 1 {
					t.Fatalf("conflicting owned cell = (%#v, version %d), want external value 100/version 1", ownedValue.Value, ownedVersion)
				}
				if ordinaryValue.Value != int32(2) || ordinaryVersion != 0 {
					t.Fatalf("unconflicted ordinary cell = (%#v, version %d), want original 2/version 0", ordinaryValue.Value, ordinaryVersion)
				}
			}
			ownedStatus := ownedTx.Status()
			if ownedStatus.Outcome != AutomationByRefTransactionConflicted {
				t.Fatalf("owned transaction status = %+v, want conflicted", ownedStatus)
			}
			ordinaryStatus := ordinaryTx.Status()
			if ordinaryStatus.Outcome != AutomationByRefTransactionConflicted || !ordinaryStatus.CleanupComplete {
				t.Fatalf("ordinary transaction status = %+v, want conflicted and cleanup-complete", ordinaryStatus)
			}
			if err := ownedCell.Close(); err != nil { t.Errorf("close owned cell: %v", err) }
		})
	}
}


func TestAutomationMixedByRefTransactionsExposeCommonStatus(t *testing.T) {
	ownedCell, err := NewAutomationOwnedReferenceCell(
		"mixed/status/owned",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(1)},
	)
	if err != nil { t.Fatal(err) }
	ordinaryCell, err := NewAutomationReferenceCell(
		"mixed/status/ordinary",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(2)},
	)
	if err != nil { t.Fatal(err) }
	ownedTx, err := BeginAutomationOwnedReferenceTransaction(ownedCell)
	if err != nil { t.Fatal(err) }
	ordinaryTx, err := BeginAutomationReferenceTransaction(ordinaryCell)
	if err != nil { t.Fatal(err) }
	if err := ownedTx.Stage(ownedCell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(10)}); err != nil { t.Fatal(err) }
	if err := ordinaryTx.Stage(ordinaryCell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(20)}); err != nil { t.Fatal(err) }

	if status := ownedTx.Status(); status.Outcome != AutomationByRefTransactionActive || status.CleanupComplete {
		t.Fatalf("owned active status = %+v", status)
	}
	if status := ordinaryTx.Status(); status.Outcome != AutomationByRefTransactionActive || status.CleanupComplete {
		t.Fatalf("ordinary active status = %+v", status)
	}
	if err := commitAutomationByRefTransactions(ownedTx, ordinaryTx); err != nil { t.Fatal(err) }
	if status := ownedTx.Status(); status.Outcome != AutomationByRefTransactionCommitted || !status.CleanupComplete {
		t.Fatalf("owned committed status = %+v", status)
	}
	if status := ordinaryTx.Status(); status.Outcome != AutomationByRefTransactionCommitted || !status.CleanupComplete {
		t.Fatalf("ordinary committed status = %+v", status)
	}
	if err := ownedCell.Close(); err != nil { t.Fatal(err) }
}
