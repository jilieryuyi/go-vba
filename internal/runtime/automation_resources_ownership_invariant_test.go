package runtime

import (
	"errors"
	"testing"
)

// assertAutomationResourceOwnershipInvariant checks a quiescent snapshot.
// Every live resource must occur exactly once in its owner's registry, and
// every unfinished dependency edge must remain inside that same scope.
func assertAutomationResourceOwnershipInvariant(t *testing.T, scopes ...*AutomationResourceScope) {
	t.Helper()

	registries := make(map[*AutomationResourceScope]map[*AutomationResource]int, len(scopes))
	for _, scope := range scopes {
		if scope == nil {
			t.Fatal("invariant check received nil scope")
		}
		scope.mu.Lock()
		snapshot := append([]*AutomationResource(nil), scope.resources...)
		scope.mu.Unlock()

		entries := make(map[*AutomationResource]int, len(snapshot))
		for _, resource := range snapshot {
			if resource == nil {
				t.Fatal("scope registry contains nil resource")
			}
			entries[resource]++
			if entries[resource] > 1 {
				t.Fatalf("scope %p contains duplicate resource %p", scope, resource)
			}
		}
		registries[scope] = entries
	}

	for scope, entries := range registries {
		for resource := range entries {
			resource.mu.Lock()
			owner, done, cleanup := resource.owner, resource.done, resource.cleanup
			dependencies := append([]*AutomationResource(nil), resource.after...)
			resource.mu.Unlock()

			if owner != scope {
				t.Fatalf("resource %p registry owner=%p, want scope %p", resource, owner, scope)
			}
			if done || cleanup == nil {
				t.Fatalf("scope %p retains completed or cleanup-less resource %p", scope, resource)
			}
			for _, dependency := range dependencies {
				if dependency == nil {
					t.Fatalf("resource %p has nil dependency", resource)
				}
				dependency.mu.Lock()
				dependencyDone, dependencyOwner := dependency.done, dependency.owner
				dependency.mu.Unlock()
				if dependencyDone {
					continue
				}
				if dependencyOwner != scope {
					t.Fatalf("unfinished dependency edge %p -> %p crosses scope boundary: dependent owner=%p prerequisite owner=%p", resource, dependency, scope, dependencyOwner)
				}
				if _, exists := entries[dependency]; !exists {
					t.Fatalf("unfinished prerequisite %p is absent from dependent's owner registry %p", dependency, scope)
				}
			}
		}
	}
}

func TestAutomationResourceOwnershipInvariantAcrossTransferFailureAndRetry(t *testing.T) {
	transient := errors.New("root cleanup temporarily unavailable")
	var source, target AutomationResourceScope
	rootAttempts := 0

	root, err := source.Own(func() error {
		rootAttempts++
		if rootAttempts == 1 {
			return transient
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	middle, err := source.OwnAfter(func() error { return nil }, root)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := source.OwnAfter(func() error { return nil }, middle)
	if err != nil {
		t.Fatal(err)
	}
	assertAutomationResourceOwnershipInvariant(t, &source, &target)

	if err := source.TransferResourcesTo(&target, root, middle); !errors.Is(err, ErrAutomationResourceTransferGroupIncomplete) {
		t.Fatalf("partial transfer error=%v, want incomplete-group error", err)
	}
	assertAutomationResourceOwnershipInvariant(t, &source, &target)

	if err := source.TransferResourcesTo(&target, leaf, middle, root); err != nil {
		t.Fatalf("complete group transfer: %v", err)
	}
	assertAutomationResourceOwnershipInvariant(t, &source, &target)

	if err := target.Close(); !errors.Is(err, transient) || !errors.Is(err, ErrAutomationResourceDependencyPending) {
		t.Fatalf("first target Close=%v, want root failure and pending dependent", err)
	}
	assertAutomationResourceOwnershipInvariant(t, &source, &target)

	if err := target.Close(); err != nil {
		t.Fatalf("target retry Close: %v", err)
	}
	assertAutomationResourceOwnershipInvariant(t, &source, &target)
	if len(source.resources) != 0 || len(target.resources) != 0 {
		t.Fatalf("closed registries not empty: source=%d target=%d", len(source.resources), len(target.resources))
	}
}
