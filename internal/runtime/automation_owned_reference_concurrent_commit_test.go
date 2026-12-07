package runtime

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceConcurrentCommitHasSinglePublisher(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var releaseCalls atomic.Int32

	old := &reentrantAutomationOwnedValueObject{}
	cell, err := NewAutomationOwnedReferenceCell(
		"com/transaction/concurrent-commit-single-publisher",
		AutomationValue{VARTYPE: AutomationVTUnknown, Value: old},
	)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := BeginAutomationOwnedReferenceTransaction(cell)
	if err != nil {
		t.Fatal(err)
	}
	old.onClose = func() error {
		if releaseCalls.Add(1) == 1 {
			close(started)
			<-release
		}
		return nil
	}
	if err := tx.Stage(cell, AutomationValue{VARTYPE: AutomationVTI4, Value: int32(123)}); err != nil {
		t.Fatal(err)
	}

	const contenders = 8
	var ready sync.WaitGroup
	ready.Add(contenders)
	start := make(chan struct{})
	results := make(chan error, contenders)
	for i := 0; i < contenders; i++ {
		go func() {
			ready.Done()
			<-start
			results <- tx.Commit()
		}()
	}
	ready.Wait()
	close(start)

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("no Commit contender entered the superseded owner's Release callback")
	}

	// The winner has published the new value before its external cleanup
	// callback blocks. All losing contenders must promptly observe terminal
	// transaction state instead of waiting for or repeating the callback.
	var successes, rejected int
	for i := 0; i < contenders-1; i++ {
		select {
		case commitErr := <-results:
			if commitErr == nil {
				successes++
			} else {
				rejected++
			}
		case <-time.After(2 * time.Second):
			t.Fatal("a losing Commit contender waited behind external Release")
		}
	}
	if successes != 0 {
		t.Fatalf("early successful Commit results = %d, want none before winner cleanup returns", successes)
	}
	if rejected != contenders-1 {
		t.Fatalf("rejected Commit results = %d, want %d", rejected, contenders-1)
	}
	if got := releaseCalls.Load(); got != 1 {
		t.Fatalf("superseded owner Release callbacks while blocked = %d, want 1", got)
	}

	value, version, err := cell.Read()
	if err != nil {
		t.Fatalf("Read committed value while winner is blocked: %v", err)
	}
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(123) || version != 1 {
		t.Fatalf("published cell = (%#x, %#v), version %d; want VT_I4 123, version 1", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}

	close(release)
	select {
	case winnerErr := <-results:
		if winnerErr == nil {
			t.Fatal("winning Commit should report its injected cleanup failure")
		}
		if _, ok := winnerErr.(*AutomationOwnedReferenceCommitCleanupError); !ok {
			t.Fatalf("winning Commit error = %T (%v), want commit cleanup error", winnerErr, winnerErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("winning Commit did not finish after Release callback returned")
	}
	if got := releaseCalls.Load(); got != 1 {
		t.Fatalf("superseded owner Release attempts after Commit = %d, want 1 before retry", got)
	}
	if err := tx.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if got := releaseCalls.Load(); got != 2 {
		t.Fatalf("superseded owner Release attempts after retry = %d, want 2", got)
	}
	value, version, err = cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if value.VARTYPE != AutomationVTI4 || value.Value != int32(123) || version != 1 {
		t.Fatalf("cell after cleanup retry = (%#x, %#v), version %d; committed publication changed", value.VARTYPE, value.Value, version)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}
