package runtime

import (
	"sync/atomic"
	"testing"
)

func TestAutomationResourceOwnAfterRacingPrerequisiteDisownHasSingleOutcome(t *testing.T) {
	for iteration := 0; iteration < 256; iteration++ {
		var scope AutomationResourceScope
		var prerequisiteCalls, dependentCalls atomic.Int32
		prerequisite, err := scope.Own(func() error {
			prerequisiteCalls.Add(1)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}

		start := make(chan struct{})
		registerDone := make(chan error, 1)
		disownDone := make(chan error, 1)
		go func() {
			<-start
			_, err := scope.OwnAfter(func() error {
				dependentCalls.Add(1)
				return nil
			}, prerequisite)
			registerDone <- err
		}()
		go func() {
			<-start
			disownDone <- prerequisite.Disown()
		}()
		close(start)

		registerErr := <-registerDone
		disownErr := <-disownDone
		if (registerErr == nil) == (disownErr == nil) {
			t.Fatalf("iteration %d: expected exactly one winner, OwnAfter=%v Disown=%v", iteration, registerErr, disownErr)
		}

		if err := scope.Close(); err != nil {
			t.Fatalf("iteration %d scope Close: %v", iteration, err)
		}
		if registerErr == nil {
			if got := prerequisiteCalls.Load(); got != 1 {
				t.Fatalf("iteration %d prerequisite cleanup calls=%d, want 1", iteration, got)
			}
			if got := dependentCalls.Load(); got != 1 {
				t.Fatalf("iteration %d dependent cleanup calls=%d, want 1", iteration, got)
			}
		} else {
			if got := prerequisiteCalls.Load(); got != 0 {
				t.Fatalf("iteration %d disowned prerequisite cleanup calls=%d, want 0", iteration, got)
			}
			if got := dependentCalls.Load(); got != 0 {
				t.Fatalf("iteration %d rejected dependent cleanup calls=%d, want 0", iteration, got)
			}
		}
		if len(scope.resources) != 0 {
			t.Fatalf("iteration %d completed scope retained %d resources", iteration, len(scope.resources))
		}
	}
}

func TestAutomationResourceOwnAfterRacingPrerequisiteTransferHasSingleOutcome(t *testing.T) {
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
			transferDone <- prerequisite.TransferTo(&target)
		}()
		close(start)

		registerErr := <-registerDone
		transferErr := <-transferDone
		if (registerErr == nil) == (transferErr == nil) {
			t.Fatalf("iteration %d: expected exactly one winner, OwnAfter=%v TransferTo=%v", iteration, registerErr, transferErr)
		}

		if err := source.Close(); err != nil {
			t.Fatalf("iteration %d source Close: %v", iteration, err)
		}
		if err := target.Close(); err != nil {
			t.Fatalf("iteration %d target Close: %v", iteration, err)
		}
		if registerErr == nil {
			if got := prerequisiteCalls.Load(); got != 1 {
				t.Fatalf("iteration %d prerequisite cleanup calls=%d, want 1", iteration, got)
			}
			if got := dependentCalls.Load(); got != 1 {
				t.Fatalf("iteration %d dependent cleanup calls=%d, want 1", iteration, got)
			}
		} else {
			if got := prerequisiteCalls.Load(); got != 1 {
				t.Fatalf("iteration %d transferred prerequisite cleanup calls=%d, want 1", iteration, got)
			}
			if got := dependentCalls.Load(); got != 0 {
				t.Fatalf("iteration %d rejected dependent cleanup calls=%d, want 0", iteration, got)
			}
		}
		if len(source.resources) != 0 || len(target.resources) != 0 {
			t.Fatalf("iteration %d completed scopes retained resources: source=%d target=%d", iteration, len(source.resources), len(target.resources))
		}
	}
}
