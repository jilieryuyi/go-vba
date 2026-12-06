package runtime

import (
	"sync/atomic"
	"testing"
)

func TestAutomationResourceOwnAfterRacingCompleteDependencyGroupTransfer(t *testing.T) {
	for iteration := 0; iteration < 256; iteration++ {
		var source, target AutomationResourceScope
		var prerequisiteCalls, dependentCalls, downstreamCalls atomic.Int32

		prerequisite, err := source.Own(func() error {
			prerequisiteCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		downstream, err := source.OwnAfter(func() error {
			downstreamCalls.Add(1)
			return nil
		}, prerequisite)
		if err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		registerDone := make(chan error, 1)
		transferDone := make(chan error, 1)
		go func() {
			<-start
			_, err := source.OwnAfter(func() error {
				dependentCalls.Add(1)
				return nil
			}, prerequisite)
			registerDone <- err
		}()
		go func() {
			<-start
			transferDone <- source.TransferResourcesTo(&target, prerequisite, downstream)
		}()
		close(start)

		registerErr := <-registerDone
		transferErr := <-transferDone
		if (registerErr == nil) == (transferErr == nil) {
			t.Fatalf("iteration %d: expected exactly one winner, OwnAfter=%v TransferResourcesTo=%v", iteration, registerErr, transferErr)
		}

		if err := source.Close(); err != nil {
			t.Fatalf("iteration %d source Close: %v", iteration, err)
		}
		if err := target.Close(); err != nil {
			t.Fatalf("iteration %d target Close: %v", iteration, err)
		}

		if got := prerequisiteCalls.Load(); got != 1 {
			t.Fatalf("iteration %d prerequisite cleanup calls=%d, want 1", iteration, got)
		}
		if got := downstreamCalls.Load(); got != 1 {
			t.Fatalf("iteration %d downstream cleanup calls=%d, want 1", iteration, got)
		}
		if registerErr == nil {
			if got := dependentCalls.Load(); got != 1 {
				t.Fatalf("iteration %d newly registered dependent cleanup calls=%d, want 1", iteration, got)
			}
		} else if got := dependentCalls.Load(); got != 0 {
			t.Fatalf("iteration %d rejected dependent cleanup calls=%d, want 0", iteration, got)
		}
		if len(source.resources) != 0 || len(target.resources) != 0 {
			t.Fatalf("iteration %d completed scopes retained resources: source=%d target=%d", iteration, len(source.resources), len(target.resources))
		}
	}
}
