package runtime

import (
    "errors"
    "sync/atomic"
    "testing"
)

func TestAutomationResourceCleanupPanicCanTransferAcrossScopesAndRetry(t *testing.T) {
    var source, middle, target AutomationResourceScope
    var attempts atomic.Int32
    resource, err := source.Own(func() error {
        if attempts.Add(1) == 1 { panic(errors.New("native release panic")) }
        return nil
    })
    if err != nil { t.Fatal(err) }
    if err := source.Close(); !errors.Is(err, ErrAutomationResourceCleanupPanicked) {
        t.Fatalf("source Close = %v, want cleanup panic classification", err)
    }
    if resource.isDone() { t.Fatal("panicking cleanup was marked complete") }
    if err := resource.TransferTo(&middle); err != nil { t.Fatalf("first transfer from closed source: %v", err) }
    if err := resource.TransferTo(&target); err != nil { t.Fatalf("second transfer: %v", err) }
    if len(source.resources) != 0 || len(middle.resources) != 0 || len(target.resources) != 1 || target.resources[0] != resource {
        t.Fatal("multi-hop transfer did not preserve exactly one owner")
    }
    if err := target.Close(); err != nil { t.Fatalf("target retry after panic: %v", err) }
    if attempts.Load() != 2 || !resource.isDone() { t.Fatalf("attempts=%d done=%v, want 2 and true", attempts.Load(), resource.isDone()) }
    if len(target.resources) != 0 { t.Fatal("target retained completed resource") }
}

func TestAutomationResourceFailedDependencyGroupTransfersFromClosedScope(t *testing.T) {
    firstFailure := errors.New("dependent release failed once")
    var source, target AutomationResourceScope
    var prerequisiteAttempts, dependentAttempts atomic.Int32
    prerequisite, err := source.Own(func() error { prerequisiteAttempts.Add(1); return nil })
    if err != nil { t.Fatal(err) }
    dependent, err := source.OwnAfter(func() error {
        if dependentAttempts.Add(1) == 1 { return firstFailure }
        return nil
    }, prerequisite)
    if err != nil { t.Fatal(err) }
    if err := source.Close(); !errors.Is(err, firstFailure) { t.Fatalf("first source Close = %v", err) }
    if prerequisite.isDone() || dependent.isDone() { t.Fatal("dependency group state unexpected after dependent failure") }
    if err := source.TransferResourcesTo(&target, dependent, prerequisite); err != nil {
        t.Fatalf("transfer complete dependency group from closed source: %v", err)
    }
    if len(source.resources) != 0 || len(target.resources) != 2 || target.resources[0] != prerequisite || target.resources[1] != dependent {
        t.Fatal("dependency group ownership or registration order changed")
    }
    if err := target.Close(); err != nil { t.Fatalf("target retry: %v", err) }
    if prerequisiteAttempts.Load() != 1 || dependentAttempts.Load() != 2 {
        t.Fatalf("attempts prerequisite=%d dependent=%d, want 1 and 2", prerequisiteAttempts.Load(), dependentAttempts.Load())
    }
    if !prerequisite.isDone() || !dependent.isDone() { t.Fatal("target did not complete dependency group") }
}
