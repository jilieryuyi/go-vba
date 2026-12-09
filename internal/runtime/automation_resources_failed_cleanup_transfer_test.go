package runtime

import (
    "errors"
    "sync/atomic"
    "testing"
)

func TestAutomationResourceFailedCleanupCanTransferToRetryOwner(t *testing.T) {
    firstFailure := errors.New("first release failed")
    var source, target AutomationResourceScope
    var attempts atomic.Int32
    resource, err := source.Own(func() error {
        if attempts.Add(1) == 1 { return firstFailure }
        return nil
    })
    if err != nil { t.Fatal(err) }
    if err := source.Close(); !errors.Is(err, firstFailure) { t.Fatalf("first source Close = %v, want first release failure", err) }
    if resource.isDone() || len(source.resources) != 1 || source.resources[0] != resource { t.Fatal("source did not retain failed cleanup obligation") }
    if err := resource.TransferTo(&target); err != nil { t.Fatalf("transfer failed resource: %v", err) }
    if len(source.resources) != 0 || len(target.resources) != 1 || target.resources[0] != resource { t.Fatal("transfer did not move the sole ownership entry") }
    if err := source.Close(); !errors.Is(err, firstFailure) { t.Fatalf("source Close after transfer = %v, want preserved prior close result", err) }
    if attempts.Load() != 1 { t.Fatalf("source retried transferred resource; attempts=%d", attempts.Load()) }
    if err := target.Close(); err != nil { t.Fatalf("target Close retry: %v", err) }
    if attempts.Load() != 2 || !resource.isDone() { t.Fatalf("target retry attempts=%d done=%v, want 2 and true", attempts.Load(), resource.isDone()) }
    if err := target.Close(); err != nil { t.Fatal(err) }
    if attempts.Load() != 2 { t.Fatalf("completed cleanup repeated: %d attempts", attempts.Load()) }
}

func TestAutomationResourceFailedCleanupSetTransfersAtomicallyForRetry(t *testing.T) {
    firstFailure := errors.New("first release failed")
    var source, target AutomationResourceScope
    var firstAttempts, secondAttempts atomic.Int32
    first, err := source.Own(func() error { if firstAttempts.Add(1) == 1 { return firstFailure }; return nil })
    if err != nil { t.Fatal(err) }
    second, err := source.Own(func() error { if secondAttempts.Add(1) == 1 { return firstFailure }; return nil })
    if err != nil { t.Fatal(err) }
    if err := source.Close(); !errors.Is(err, firstFailure) { t.Fatalf("first source Close = %v, want cleanup failures", err) }
    if first.isDone() || second.isDone() || len(source.resources) != 2 { t.Fatal("source did not retain the complete failed cleanup set") }
    if err := source.TransferResourcesTo(&target, second, first); err != nil { t.Fatalf("transfer failed cleanup set: %v", err) }
    if len(source.resources) != 0 || len(target.resources) != 2 || target.resources[0] != first || target.resources[1] != second { t.Fatal("group transfer did not preserve unique ownership and source order") }
    if err := source.Close(); !errors.Is(err, firstFailure) { t.Fatalf("source Close after transfer = %v, want preserved prior close result", err) }
    if firstAttempts.Load() != 1 || secondAttempts.Load() != 1 { t.Fatal("source retried resources after ownership transfer") }
    if err := target.Close(); err != nil { t.Fatalf("target retry Close: %v", err) }
    if firstAttempts.Load() != 2 || secondAttempts.Load() != 2 || !first.isDone() || !second.isDone() { t.Fatalf("target retry attempts first=%d second=%d done=(%v,%v)", firstAttempts.Load(), secondAttempts.Load(), first.isDone(), second.isDone()) }
}
