package interpreter

import (
	"errors"
	"sync"
	"testing"
)

func TestCleanupDependencyTokenRegistrationTransferAndCompletion(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	first, err := registry.Register("module:variables")
	if err != nil {
		t.Fatal(err)
	}
	second, err := registry.Register("procedure:static")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID() == 0 || first.ID() == second.ID() {
		t.Fatalf("token IDs must be unique and non-zero: first=%d second=%d", first.ID(), second.ID())
	}
	if registry.Pending() != 2 || registry.PendingFor("module:variables") != 1 {
		t.Fatalf("unexpected initial counts: total=%d module=%d", registry.Pending(), registry.PendingFor("module:variables"))
	}

	if err := first.Transfer("host:lease"); err != nil {
		t.Fatal(err)
	}
	if first.Owner() != "host:lease" || registry.PendingFor("module:variables") != 0 || registry.PendingFor("host:lease") != 1 {
		t.Fatalf("transfer did not move ownership: owner=%q", first.Owner())
	}
	if !registry.HasPendingBefore("host:lease", "enumerator") {
		t.Fatal("transferred prerequisite should remain visible")
	}
	if !first.Complete() {
		t.Fatal("first completion should discharge the obligation")
	}
	if first.Complete() {
		t.Fatal("repeated completion must be idempotent")
	}
	if err := first.Transfer("another-owner"); !errors.Is(err, ErrCleanupDependencyCompleted) {
		t.Fatalf("transfer after completion error = %v, want ErrCleanupDependencyCompleted", err)
	}
	if first.Owner() != "" || registry.Pending() != 1 {
		t.Fatalf("completed token remains visible: owner=%q pending=%d", first.Owner(), registry.Pending())
	}
	if !second.Complete() || registry.Pending() != 0 {
		t.Fatal("second obligation did not complete")
	}
}

func TestCleanupDependencyTokenRejectsEmptyOwner(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	if _, err := registry.Register(""); !errors.Is(err, ErrCleanupDependencyOwner) {
		t.Fatalf("Register empty owner error = %v", err)
	}
	token, err := registry.Register("frame")
	if err != nil {
		t.Fatal(err)
	}
	if err := token.Transfer(""); !errors.Is(err, ErrCleanupDependencyOwner) {
		t.Fatalf("Transfer empty owner error = %v", err)
	}
	if token.Owner() != "frame" || registry.Pending() != 1 {
		t.Fatal("rejected transfer must preserve the original owner")
	}
}

func TestCleanupDependencyTokenConcurrentCompletionIsExactlyOnce(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	token, err := registry.Register("host:lease")
	if err != nil {
		t.Fatal(err)
	}

	const workers = 32
	var wg sync.WaitGroup
	var mu sync.Mutex
	completed := 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if token.Complete() {
				mu.Lock()
				completed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if completed != 1 || registry.Pending() != 0 {
		t.Fatalf("completion winners=%d pending=%d, want 1/0", completed, registry.Pending())
	}
}

func TestCleanupDependencyTokenConcurrentTransferAndCompleteRemainConsistent(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	token, err := registry.Register("owner:initial")
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = token.Transfer("owner:handoff")
			_ = token.Transfer("owner:retry")
			_ = token.Complete()
		}(i)
	}
	wg.Wait()
	if registry.Pending() != 0 || token.Owner() != "" {
		t.Fatalf("registry did not converge after concurrent handoff: pending=%d owner=%q", registry.Pending(), token.Owner())
	}
}
