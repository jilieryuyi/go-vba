package runtime

import (
	"sync/atomic"
	"testing"
)

func TestAutomationResourceCompleteGroupTransferRacingSourceClose(t *testing.T) {
	for iteration := 0; iteration < 256; iteration++ {
		var source, target AutomationResourceScope
		var prerequisiteCalls, dependentCalls atomic.Int32
		prerequisite, err := source.Own(func() error {
			prerequisiteCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		dependent, err := source.OwnAfter(func() error {
			dependentCalls.Add(1)
			return nil
		}, prerequisite)
		if err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		transferDone := make(chan error, 1)
		closeDone := make(chan error, 1)
		go func() {
			<-start
			transferDone <- source.TransferResourcesTo(&target, prerequisite, dependent)
		}()
		go func() {
			<-start
			closeDone <- source.Close()
		}()
		close(start)

		transferErr := <-transferDone
		if err := <-closeDone; err != nil {
			t.Fatalf("iteration %d source Close: %v", iteration, err)
		}
		if err := target.Close(); err != nil {
			t.Fatalf("iteration %d target Close: %v", iteration, err)
		}

		if got := prerequisiteCalls.Load(); got != 1 {
			t.Fatalf("iteration %d prerequisite cleanup calls=%d, want 1", iteration, got)
		}
		if got := dependentCalls.Load(); got != 1 {
			t.Fatalf("iteration %d dependent cleanup calls=%d, want 1", iteration, got)
		}
		if len(source.resources) != 0 || len(target.resources) != 0 {
			t.Fatalf("iteration %d completed scopes retained resources: source=%d target=%d", iteration, len(source.resources), len(target.resources))
		}
		if transferErr != nil && source.closeAttempt == nil {
			t.Fatalf("iteration %d transfer rejected but source close pass was not recorded", iteration)
		}
	}
}
