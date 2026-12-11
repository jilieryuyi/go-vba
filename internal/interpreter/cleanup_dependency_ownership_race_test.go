package interpreter

import (
	"errors"
	"fmt"
	"sync"
	"testing"
)

// TestCleanupDependencyOwnershipTransferRejectsStaleOwners checks that an
// obsolete cleanup callback cannot reclaim a token after a newer owner has
// accepted the obligation. The current owner remains responsible for drain.
func TestCleanupDependencyOwnershipTransferRejectsStaleOwners(t *testing.T) {
	registry := NewCleanupDependencyRegistry()
	token, err := registry.Register("queue:initial")
	if err != nil {
		t.Fatal(err)
	}
	if err := token.TransferFrom("queue:initial", "context:retry"); err != nil {
		t.Fatal(err)
	}
	if err := token.TransferFrom("queue:initial", "callback:stale"); !errors.Is(err, ErrCleanupDependencyOwnerMismatch) {
		t.Fatalf("stale transfer error = %v, want ErrCleanupDependencyOwnerMismatch", err)
	}
	if got := token.Owner(); got != "context:retry" {
		t.Fatalf("stale callback changed owner to %q", got)
	}
	if got := registry.PendingFor("context:retry"); got != 1 {
		t.Fatalf("current owner count = %d, want 1", got)
	}
	if got := registry.PendingFor("callback:stale"); got != 0 {
		t.Fatalf("stale owner count = %d, want 0", got)
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("Validate after stale transfer: %v", err)
	}
	if !token.Complete() {
		t.Fatal("current owner could not complete token")
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("Validate after completion: %v", err)
	}
}

// TestCleanupDependencyRegistrationRacesPrerequisiteCompletion verifies the
// registry lock makes edge publication and prerequisite completion atomic.
// Either the edge wins and blocks completion, or completion wins and the
// attempted edge is rejected as unknown; neither outcome may lose an edge.
func TestCleanupDependencyRegistrationRacesPrerequisiteCompletion(t *testing.T) {
	const rounds = 256
	for round := 0; round < rounds; round++ {
		t.Run(fmt.Sprintf("round_%03d", round), func(t *testing.T) {
			registry := NewCleanupDependencyRegistry()
			dependent, err := registry.Register("dependent")
			if err != nil {
				t.Fatal(err)
			}
			prerequisite, err := registry.Register("prerequisite")
			if err != nil {
				t.Fatal(err)
			}

			start := make(chan struct{})
			var addErr error
			var completed bool
			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				<-start
				addErr = registry.AddCleanupDependency(dependent, prerequisite)
			}()
			go func() {
				defer wg.Done()
				<-start
				completed = prerequisite.Complete()
			}()
			close(start)
			wg.Wait()

			switch {
			case addErr == nil && completed:
				t.Fatal("prerequisite completed despite a successfully published dependent edge")
			case addErr == nil:
				if prerequisite.CanComplete() {
					t.Fatal("prerequisite became completable while dependent remained pending")
				}
				if !dependent.Complete() {
					t.Fatal("dependent failed to complete")
				}
				if !prerequisite.Complete() {
					t.Fatal("prerequisite failed after dependent completion")
				}
			case errors.Is(addErr, ErrCleanupDependencyUnknown) && completed:
				if !dependent.Complete() {
					t.Fatal("independent dependent token failed to complete")
				}
			default:
				t.Fatalf("unexpected race outcome: add error=%v, prerequisite completed=%v", addErr, completed)
			}

			if got := registry.Pending(); got != 0 {
				t.Fatalf("pending obligations after race drain = %d, want 0", got)
			}
			if err := registry.Validate(); err != nil {
				t.Fatalf("Validate after race drain: %v", err)
			}
		})
	}
}
