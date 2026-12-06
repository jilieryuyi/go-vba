package runtime

import (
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
