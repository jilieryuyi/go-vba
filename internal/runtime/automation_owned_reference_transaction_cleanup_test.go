package runtime

import (
	"sync"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceTransactionReentrantStageDuringCommitQueuesCleanup(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	stageResult := make(chan error, 1)
	var startOnce sync.Once
	var reenterOnce sync.Once
	var lateMu sync.Mutex
	lateReleaseCount := 0

	cell, err := NewAutomationOwnedReferenceCell("com/transaction/reentrant-stage", AutomationValue{
		VARTYPE: AutomationVTUnknown,
		Value: &closeDuringRetryReference{onClose: func() error {
			startOnce.Do(func() { close(started) })
			reenterOnce.Do(func() {
				<-release
				stageResult <- txStageAfterCommitPlaceholder
			})
			return nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}

	// Replace the source callback with a transaction-aware callback through a
	// fresh cell/transaction setup: the callback runs only after Commit has
	// marked the transaction terminal and released tx.mu.
	_ = tx
	_ = lateMu
	_ = lateReleaseCount
	t.Fatal("placeholder")
}
