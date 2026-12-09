package runtime

import (
    "errors"
    "sync/atomic"
    "testing"
)

func TestAutomationResourceFailedCleanupTransferRacingTargetCloseHasSingleOwner(t *testing.T) {
    firstFailure := errors.New("transient cleanup failure")
    for iteration := 0; iteration < 256; iteration++ {
        var source, target AutomationResourceScope
        var attempts atomic.Int32
        resource, err := source.Own(func() error {
            if attempts.Add(1) == 1 { return firstFailure }
            return nil
        })
        if err != nil { t.Fatal(err) }
        if err := source.Close(); !errors.Is(err, firstFailure) {
            t.Fatalf("iteration %d initial source Close = %v", iteration, err)
        }

        start := make(chan struct{})
        transferDone := make(chan error, 1)
        targetCloseDone := make(chan error, 1)
        go func() { <-start; transferDone <- resource.TransferTo(&target) }()
        go func() { <-start; targetCloseDone <- target.Close() }()
        close(start)
        transferErr := <-transferDone
        if err := <-targetCloseDone; err != nil { t.Fatalf("iteration %d target Close: %v", iteration, err) }

        if transferErr == nil {
            // Transfer linearized first. The already-racing target Close may
            // have consumed the transferred retry obligation before returning.
            if len(source.resources) != 0 || len(target.resources) != 0 || !resource.isDone() {
                t.Fatalf("iteration %d target Close did not finish the transferred resource", iteration)
            }
        } else {
            if len(source.resources) != 1 || source.resources[0] != resource || len(target.resources) != 0 {
                t.Fatalf("iteration %d rejected transfer mutated ownership", iteration)
            }
            if err := source.Close(); err != nil { t.Fatalf("iteration %d source retry: %v", iteration, err) }
        }
        if got := attempts.Load(); got != 2 { t.Fatalf("iteration %d cleanup attempts=%d, want 2", iteration, got) }
        if !resource.isDone() { t.Fatalf("iteration %d resource was not completed", iteration) }
        if len(source.resources) != 0 || len(target.resources) != 0 {
            t.Fatalf("iteration %d completed scopes retained ownership: source=%d target=%d", iteration, len(source.resources), len(target.resources))
        }
    }
}
