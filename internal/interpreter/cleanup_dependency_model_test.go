package interpreter

import (
	"errors"
	"fmt"
	"testing"
)

// TestCleanupDependencyMutationsAgainstReferenceGraph applies a deterministic
// sequence of edge insertions to both the registry and a small reference graph.
// It checks cycle rejection, duplicate-edge idempotency, and completion
// eligibility after every mutation instead of relying on a few hand-built
// graph shapes.
func TestCleanupDependencyMutationsAgainstReferenceGraph(t *testing.T) {
	const (
		rounds = 24
		nodes  = 28
		steps  = 180
	)

	// A tiny local PRNG keeps the test reproducible and avoids depending on
	// global random state or a changing default seed.
	var state uint64 = 0x9e3779b97f4a7c15
	next := func(limit int) int {
		state ^= state << 7
		state ^= state >> 9
		state ^= state << 8
		return int(state % uint64(limit))
	}

	for round := 0; round < rounds; round++ {
		registry := NewCleanupDependencyRegistry()
		tokens := make([]*CleanupDependencyToken, nodes)
		adj := make([]map[int]struct{}, nodes)
		for i := range tokens {
			token, err := registry.Register(fmt.Sprintf("model:%02d:%02d", round, i))
			if err != nil {
				t.Fatalf("round %d register %d: %v", round, i, err)
			}
			tokens[i] = token
			adj[i] = make(map[int]struct{})
		}

		reaches := func(from, target int) bool {
			seen := make([]bool, nodes)
			queue := []int{from}
			seen[from] = true
			for len(queue) > 0 {
				current := queue[0]
				queue = queue[1:]
				if current == target {
					return true
				}
				for next := range adj[current] {
					if !seen[next] {
						seen[next] = true
						queue = append(queue, next)
					}
				}
			}
			return false
		}

		for step := 0; step < steps; step++ {
			dependent := next(nodes)
			prerequisite := next(nodes)
			_, duplicate := adj[dependent][prerequisite]
			wantCycle := dependent == prerequisite || reaches(prerequisite, dependent)

			err := registry.AddCleanupDependency(tokens[dependent], tokens[prerequisite])
			if wantCycle {
				if !errors.Is(err, ErrCleanupDependencyCycle) {
					t.Fatalf("round %d step %d add %d -> %d: error=%v, want cycle",
						round, step, dependent, prerequisite, err)
				}
			} else {
				if err != nil {
					t.Fatalf("round %d step %d add %d -> %d: %v",
						round, step, dependent, prerequisite, err)
				}
				if !duplicate {
					adj[dependent][prerequisite] = struct{}{}
				}
			}

			if err := registry.Validate(); err != nil {
				t.Fatalf("round %d step %d Validate: %v", round, step, err)
			}

			// A prerequisite is completable exactly when no still-pending
			// dependent points to it. All tokens are pending during insertion.
			for candidate := range tokens {
				wantCompletable := true
				for child := range adj {
					if _, blocks := adj[child][candidate]; blocks {
						wantCompletable = false
						break
					}
				}
				if got := tokens[candidate].CanComplete(); got != wantCompletable {
					t.Fatalf("round %d step %d token %d CanComplete=%v, want %v",
						round, step, candidate, got, wantCompletable)
				}
			}
		}

		// Drain in dependency order. Each pass must make progress in a DAG;
		// failure to do so means either the model or registry has a cycle or
		// its reverse dependency index is inconsistent.
		remaining := nodes
		for remaining > 0 {
			progress := false
			for i, token := range tokens {
				if token.IsCompleted() || !token.CanComplete() {
					continue
				}
				if !token.Complete() {
					t.Fatalf("round %d complete eligible token %d failed", round, i)
				}
				remaining--
				progress = true
			}
			if !progress {
				t.Fatalf("round %d dependency graph stalled with %d tokens", round, remaining)
			}
			if err := registry.Validate(); err != nil {
				t.Fatalf("round %d Validate during drain: %v", round, err)
			}
		}
		if got := registry.Pending(); got != 0 {
			t.Fatalf("round %d pending tokens after drain=%d, want 0", round, got)
		}
	}
}


// TestCleanupDependencyOwnershipMutationsAgainstReferenceModel applies
// registration, current-owner transfer, stale-owner transfer, and completion
// operations to both the registry and an independent ownership model.
func TestCleanupDependencyOwnershipMutationsAgainstReferenceModel(t *testing.T) {
	const (
		steps = 4000
		ownerCount = 7
	)
	owners := []string{"owner:a", "owner:b", "owner:c", "owner:d", "owner:e", "owner:f", "owner:g"}
	var state uint64 = 0xd1b54a32d192ed03
	next := func(limit int) int {
		state ^= state << 7
		state ^= state >> 9
		state ^= state << 8
		return int(state % uint64(limit))
	}

	registry := NewCleanupDependencyRegistry()
	tokens := make([]*CleanupDependencyToken, 0, 128)
	modelOwners := make([]string, 0, 128)
	for step := 0; step < steps; step++ {
		if len(tokens) == 0 || next(6) == 0 {
			owner := owners[next(ownerCount)]
			token, err := registry.Register(owner)
			if err != nil {
				t.Fatalf("step %d register: %v", step, err)
			}
			tokens = append(tokens, token)
			modelOwners = append(modelOwners, owner)
		} else {
			index := next(len(tokens))
			current := modelOwners[index]
			if current == "" {
				continue
			}
			switch next(4) {
			case 0:
				newOwner := owners[next(ownerCount)]
				if err := tokens[index].Transfer(newOwner); err != nil {
					t.Fatalf("step %d transfer token %d: %v", step, index, err)
				}
				modelOwners[index] = newOwner
			case 1:
				newOwner := owners[next(ownerCount)]
				if err := tokens[index].TransferFrom(current, newOwner); err != nil {
					t.Fatalf("step %d TransferFrom token %d: %v", step, index, err)
				}
				modelOwners[index] = newOwner
			case 2:
				staleOwner := current
				for staleOwner == current {
					staleOwner = owners[next(ownerCount)]
				}
				if err := tokens[index].TransferFrom(staleOwner, "owner:stale-target"); !errors.Is(err, ErrCleanupDependencyOwnerMismatch) {
					t.Fatalf("step %d stale TransferFrom token %d error=%v, want owner mismatch", step, index, err)
				}
				if got := tokens[index].Owner(); got != current {
					t.Fatalf("step %d stale transfer changed token %d owner to %q, want %q", step, index, got, current)
				}
			case 3:
				if !tokens[index].Complete() {
					t.Fatalf("step %d completion of token %d failed", step, index)
				}
				modelOwners[index] = ""
			}
		}

		expected := make(map[string]int)
		expectedPending := 0
		for _, owner := range modelOwners {
			if owner != "" {
				expected[owner]++
				expectedPending++
			}
		}
		actual := registry.PendingOwners()
		if len(actual) != len(expected) {
			t.Fatalf("step %d owner buckets=%#v, want %#v", step, actual, expected)
		}
		for owner, count := range expected {
			if got := actual[owner]; got != count {
				t.Fatalf("step %d owner %q count=%d, want %d", step, owner, got, count)
			}
		}
		if got := registry.Pending(); got != expectedPending {
			t.Fatalf("step %d pending=%d, want %d", step, got, expectedPending)
		}
		if err := registry.Validate(); err != nil {
			t.Fatalf("step %d Validate: %v", step, err)
		}
	}
}
