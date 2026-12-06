package runtime

import (
	"errors"
	"sync/atomic"
	"testing"
)

func TestAutomationResourceTransferBetweenScopes(t *testing.T) {
	var source, target AutomationResourceScope
	var cleanupCalls atomic.Int32
	resource, err := source.Own(func() error {
		cleanupCalls.Add(1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := resource.TransferTo(&target); err != nil {
		t.Fatal(err)
	}
	if len(source.resources) != 0 {
		t.Fatalf("source resources after transfer = %d, want 0", len(source.resources))
	}
	if len(target.resources) != 1 || target.resources[0] != resource {
		t.Fatalf("target registry does not contain transferred resource")
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	if got := cleanupCalls.Load(); got != 0 {
		t.Fatalf("cleanup ran from source scope: %d", got)
	}
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
	if got := cleanupCalls.Load(); got != 1 {
		t.Fatalf("cleanup calls = %d, want 1", got)
	}
}

func TestAutomationResourceTransferAdoptsUnscopedResource(t *testing.T) {
	var target AutomationResourceScope
	var cleanupCalls atomic.Int32
	resource := &AutomationResource{cleanup: func() error {
		cleanupCalls.Add(1)
		return nil
	}}
	if err := resource.TransferTo(&target); err != nil {
		t.Fatal(err)
	}
	if len(target.resources) != 1 || target.resources[0] != resource {
		t.Fatal("target did not adopt unscoped resource")
	}
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
	if got := cleanupCalls.Load(); got != 1 {
		t.Fatalf("cleanup calls = %d, want 1", got)
	}
}

func TestAutomationResourceTransferRejectsClosingScopes(t *testing.T) {
	var source, target AutomationResourceScope
	resource, err := source.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
	if err := resource.TransferTo(&target); err == nil {
		t.Fatal("transfer to closed target succeeded")
	}
	if len(source.resources) != 1 || len(target.resources) != 0 {
		t.Fatal("failed transfer changed scope ownership")
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceTransferRacingSourceCloseHasSingleOwner(t *testing.T) {
	for i := 0; i < 128; i++ {
		var source, target AutomationResourceScope
		var cleanupCalls atomic.Int32
		resource, err := source.Own(func() error {
			cleanupCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var transferErr, closeErr error
		done := make(chan struct{}, 2)
		go func() {
			<-start
			transferErr = resource.TransferTo(&target)
			done <- struct{}{}
		}()
		go func() {
			<-start
			closeErr = source.Close()
			done <- struct{}{}
		}()
		close(start)
		<-done
		<-done
		if closeErr != nil {
			t.Fatalf("iteration %d source Close: %v", i, closeErr)
		}
		if transferErr == nil {
			if cleanupCalls.Load() != 0 {
				t.Fatalf("iteration %d: transferred resource was cleaned by source", i)
			}
			if len(target.resources) != 1 || target.resources[0] != resource {
				t.Fatalf("iteration %d: target lost transferred resource", i)
			}
			if err := target.Close(); err != nil {
				t.Fatalf("iteration %d target Close: %v", i, err)
			}
		} else if cleanupCalls.Load() != 1 {
			t.Fatalf("iteration %d: source close won but cleanup calls=%d", i, cleanupCalls.Load())
		}
	}
}

func TestAutomationResourceTransferRacingTargetCloseHasSingleOutcome(t *testing.T) {
	for i := 0; i < 128; i++ {
		var source, target AutomationResourceScope
		var cleanupCalls atomic.Int32
		resource, err := source.Own(func() error {
			cleanupCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var transferErr, closeErr error
		done := make(chan struct{}, 2)
		go func() {
			<-start
			transferErr = resource.TransferTo(&target)
			done <- struct{}{}
		}()
		go func() {
			<-start
			closeErr = target.Close()
			done <- struct{}{}
		}()
		close(start)
		<-done
		<-done
		if closeErr != nil {
			t.Fatalf("iteration %d target Close: %v", i, closeErr)
		}
		if transferErr == nil {
			if err := target.Close(); err != nil {
				t.Fatalf("iteration %d target retry Close: %v", i, err)
			}
			if cleanupCalls.Load() != 1 {
				t.Fatalf("iteration %d: target cleanup calls=%d, want 1", i, cleanupCalls.Load())
			}
		} else {
			if cleanupCalls.Load() != 0 {
				t.Fatalf("iteration %d: failed transfer unexpectedly cleaned resource", i)
			}
		}
		if err := source.Close(); err != nil {
			t.Fatalf("iteration %d source Close: %v", i, err)
		}
		if cleanupCalls.Load() != 1 {
			t.Fatalf("iteration %d: final cleanup calls=%d, want 1", i, cleanupCalls.Load())
		}
	}
}

func TestAutomationResourceTransferToSameScopeIsIdempotent(t *testing.T) {
	var scope AutomationResourceScope
	resource, err := scope.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := resource.TransferTo(&scope); err != nil {
		t.Fatalf("same-scope transfer: %v", err)
	}
	if len(scope.resources) != 1 || scope.resources[0] != resource {
		t.Fatal("same-scope transfer changed registry")
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceSameScopeTransferRejectsClosingScope(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var scope AutomationResourceScope
	resource, err := scope.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scope.Own(func() error {
		close(started)
		<-release
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	<-started
	if err := resource.TransferTo(&scope); err == nil {
		t.Fatal("same-scope transfer succeeded after close began")
	}
	close(release)
	if err := <-closeDone; err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceTransferRejectsActiveSourceUse(t *testing.T) {
	var source, target AutomationResourceScope
	var cleanupCalls atomic.Int32
	resource, err := source.Own(func() error {
		cleanupCalls.Add(1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	release, err := source.BeginUse()
	if err != nil {
		t.Fatal(err)
	}
	if err := resource.TransferTo(&target); err == nil {
		t.Fatal("transfer succeeded while source scope had an active use")
	}
	if len(source.resources) != 1 || source.resources[0] != resource || len(target.resources) != 0 {
		t.Fatal("rejected transfer changed resource ownership")
	}
	if cleanupCalls.Load() != 0 {
		t.Fatal("rejected transfer ran cleanup")
	}
	release()
	if err := resource.TransferTo(&target); err != nil {
		t.Fatalf("transfer after source use release: %v", err)
	}
	if len(source.resources) != 0 || len(target.resources) != 1 || target.resources[0] != resource {
		t.Fatal("successful transfer did not move the single cleanup obligation")
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	if cleanupCalls.Load() != 0 {
		t.Fatal("source scope cleaned transferred resource")
	}
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
	if cleanupCalls.Load() != 1 {
		t.Fatalf("cleanup calls = %d, want 1", cleanupCalls.Load())
	}
}


func TestAutomationResourceTransferResourcesToMovesDependencyGroupAtomically(t *testing.T) {
	var source, target AutomationResourceScope
	var order []string
	root, err := source.Own(func() error {
		order = append(order, "root")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	middle, err := source.OwnAfter(func() error {
		order = append(order, "middle")
		return nil
	}, root)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := source.OwnAfter(func() error {
		order = append(order, "leaf")
		return nil
	}, middle)
	if err != nil {
		t.Fatal(err)
	}

	// Deliberately pass reverse/mixed order. The API preserves source
	// registration order and the dependency graph, not caller slice order.
	if err := source.TransferResourcesTo(&target, leaf, root, middle); err != nil {
		t.Fatalf("group transfer: %v", err)
	}
	if len(source.resources) != 0 {
		t.Fatalf("source resources = %d, want 0", len(source.resources))
	}
	if len(target.resources) != 3 || target.resources[0] != root ||
		target.resources[1] != middle || target.resources[2] != leaf {
		t.Fatal("target did not receive the complete group in source order")
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	if len(order) != 0 {
		t.Fatalf("source scope cleaned transferred resources: %v", order)
	}
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
	want := []string{"leaf", "middle", "root"}
	if len(order) != len(want) {
		t.Fatalf("cleanup order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("cleanup order = %v, want %v", order, want)
		}
	}
}

func TestAutomationResourceTransferResourcesToRejectsPartialDependencyGroup(t *testing.T) {
	var source, target AutomationResourceScope
	var cleanupCalls atomic.Int32
	root, err := source.Own(func() error {
		cleanupCalls.Add(1)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	dependent, err := source.OwnAfter(func() error {
		cleanupCalls.Add(1)
		return nil
	}, root)
	if err != nil {
		t.Fatal(err)
	}

	if err := source.TransferResourcesTo(&target, root); err == nil {
		t.Fatal("partial dependency transfer unexpectedly succeeded")
	}
	if len(source.resources) != 2 || source.resources[0] != root || source.resources[1] != dependent {
		t.Fatal("rejected partial transfer changed source registry")
	}
	if len(target.resources) != 0 || root.owner != &source || dependent.owner != &source {
		t.Fatal("rejected partial transfer changed ownership")
	}
	if cleanupCalls.Load() != 0 {
		t.Fatal("rejected partial transfer ran cleanup")
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	if cleanupCalls.Load() != 2 {
		t.Fatalf("cleanup calls = %d, want 2", cleanupCalls.Load())
	}
}

func TestAutomationResourceTransferResourcesToRejectsOutsideDependent(t *testing.T) {
	var source, target AutomationResourceScope
	root, err := source.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.OwnAfter(func() error { return nil }, root); err != nil {
		t.Fatal(err)
	}
	if err := source.TransferResourcesTo(&target, root); err == nil {
		t.Fatal("transfer ignored a dependent resource outside the group")
	}
	if len(source.resources) != 2 || len(target.resources) != 0 {
		t.Fatal("failed transfer changed scope registries")
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceTransferResourcesToRejectsInvalidGroupsWithoutMutation(t *testing.T) {
	var source, target AutomationResourceScope
	resource, err := source.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		set  []*AutomationResource
	}{
		{name: "empty"},
		{name: "duplicate", set: []*AutomationResource{resource, resource}},
		{name: "nil", set: []*AutomationResource{nil}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := source.TransferResourcesTo(&target, tc.set...); err == nil {
				t.Fatal("invalid group unexpectedly transferred")
			}
			if len(source.resources) != 1 || source.resources[0] != resource || len(target.resources) != 0 {
				t.Fatal("invalid transfer changed ownership")
			}
		})
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceTransferResourcesToRejectsActiveSourceUse(t *testing.T) {
	var source, target AutomationResourceScope
	root, err := source.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	dependent, err := source.OwnAfter(func() error { return nil }, root)
	if err != nil {
		t.Fatal(err)
	}
	release, err := source.BeginUse()
	if err != nil {
		t.Fatal(err)
	}
	if err := source.TransferResourcesTo(&target, root, dependent); err == nil {
		t.Fatal("group transfer succeeded during active source use")
	}
	if len(source.resources) != 2 || len(target.resources) != 0 {
		t.Fatal("rejected active-use transfer changed registries")
	}
	release()
	if err := source.TransferResourcesTo(&target, root, dependent); err != nil {
		t.Fatalf("group transfer after lease release: %v", err)
	}
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
}


func TestAutomationResourceTransferResourcesToReturnsTypedErrors(t *testing.T) {
	var source, target AutomationResourceScope
	root, err := source.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	dependent, err := source.OwnAfter(func() error { return nil }, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := source.TransferResourcesTo(&target, root); !errors.Is(err, ErrAutomationResourceTransferGroupIncomplete) {
		t.Fatalf("partial group error = %v, want ErrAutomationResourceTransferGroupIncomplete", err)
	}
	release, err := source.BeginUse()
	if err != nil {
		t.Fatal(err)
	}
	if err := source.TransferResourcesTo(&target, root, dependent); !errors.Is(err, ErrAutomationResourceScopeInUse) {
		t.Fatalf("active-use error = %v, want ErrAutomationResourceScopeInUse", err)
	}
	release()
	if err := source.TransferResourcesTo(&target); !errors.Is(err, ErrAutomationResourceInvalidTransferGroup) {
		t.Fatalf("empty-group error = %v, want ErrAutomationResourceInvalidTransferGroup", err)
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceTransferResourcesToRacingTargetCloseHasSingleOwner(t *testing.T) {
	for i := 0; i < 128; i++ {
		var source, target AutomationResourceScope
		var cleanupCalls atomic.Int32
		root, err := source.Own(func() error {
			cleanupCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		dependent, err := source.OwnAfter(func() error {
			cleanupCalls.Add(1)
			return nil
		}, root)
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var transferErr, closeErr error
		done := make(chan struct{}, 2)
		go func() {
			<-start
			transferErr = source.TransferResourcesTo(&target, root, dependent)
			done <- struct{}{}
		}()
		go func() {
			<-start
			closeErr = target.Close()
			done <- struct{}{}
		}()
		close(start)
		<-done
		<-done
		if closeErr != nil {
			t.Fatalf("iteration %d target Close: %v", i, closeErr)
		}
		if transferErr == nil {
			if err := target.Close(); err != nil {
				t.Fatalf("iteration %d target retry Close: %v", i, err)
			}
		} else {
			if err := source.Close(); err != nil {
				t.Fatalf("iteration %d source Close: %v", i, err)
			}
		}
		if got := cleanupCalls.Load(); got != 2 {
			t.Fatalf("iteration %d cleanup calls = %d, want 2", i, got)
		}
	}
}


func TestAutomationResourceTransferResourcesToConcurrentTargetsHaveSingleOwner(t *testing.T) {
	for i := 0; i < 128; i++ {
		var source, firstTarget, secondTarget AutomationResourceScope
		var cleanupCalls atomic.Int32
		root, err := source.Own(func() error {
			cleanupCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		dependent, err := source.OwnAfter(func() error {
			cleanupCalls.Add(1)
			return nil
		}, root)
		if err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		done := make(chan error, 2)
		go func() {
			<-start
			done <- source.TransferResourcesTo(&firstTarget, root, dependent)
		}()
		go func() {
			<-start
			done <- source.TransferResourcesTo(&secondTarget, dependent, root)
		}()
		close(start)
		firstErr, secondErr := <-done, <-done
		if (firstErr == nil) == (secondErr == nil) {
			t.Fatalf("iteration %d: expected exactly one successful transfer, got first=%v second=%v", i, firstErr, secondErr)
		}

		firstOwns := len(firstTarget.resources) == 2
		secondOwns := len(secondTarget.resources) == 2
		if firstOwns == secondOwns {
			t.Fatalf("iteration %d: expected exactly one target to own the complete group; first=%d second=%d", i, len(firstTarget.resources), len(secondTarget.resources))
		}
		if len(source.resources) != 0 {
			t.Fatalf("iteration %d: source retained %d resources after successful transfer", i, len(source.resources))
		}
		if len(firstTarget.resources) != 0 && len(firstTarget.resources) != 2 {
			t.Fatalf("iteration %d: first target owns a partial group (%d)", i, len(firstTarget.resources))
		}
		if len(secondTarget.resources) != 0 && len(secondTarget.resources) != 2 {
			t.Fatalf("iteration %d: second target owns a partial group (%d)", i, len(secondTarget.resources))
		}

		if err := source.Close(); err != nil {
			t.Fatalf("iteration %d source Close: %v", i, err)
		}
		if err := firstTarget.Close(); err != nil {
			t.Fatalf("iteration %d first target Close: %v", i, err)
		}
		if err := secondTarget.Close(); err != nil {
			t.Fatalf("iteration %d second target Close: %v", i, err)
		}
		if got := cleanupCalls.Load(); got != 2 {
			t.Fatalf("iteration %d cleanup calls = %d, want 2", i, got)
		}
	}
}
