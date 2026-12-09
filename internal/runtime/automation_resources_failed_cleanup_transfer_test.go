package runtime

import (
    "errors"
    "reflect"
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

    if err := source.Close(); !errors.Is(err, firstFailure) {
        t.Fatalf("first source Close = %v, want first release failure", err)
    }
    if resource.isDone() { t.Fatal("failed resource unexpectedly marked done") }
    if len(source.resources) != 1 || source.resources[0] != resource {
        t.Fatal("source did not retain failed cleanup obligation")
    }

    if err := resource.TransferTo(&target); err != nil {
        t.Fatalf("transfer failed resource: %v", err)
    }
    if len(source.resources) != 0 || len(target.resources) != 1 || target.resources[0] != resource {
        t.Fatal("failed cleanup transfer did not move the sole ownership entry")
    }
    if err := source.Close(); err != nil { t.Fatalf("source Close after transfer: %v", err) }
    if got := attempts.Load(); got != 1 { t.Fatalf("source retried transferred resource %d times, want 0 additional attempts", got-1) }
    if err := target.Close(); err != nil { t.Fatalf("target Close retry: %v", err) }
    if got := attempts.Load(); got != 2 { t.Fatalf("cleanup attempts = %d, want 2", got) }
    if !resource.isDone() { t.Fatal("target retry did not complete transferred resource") }
    if err := target.Close(); err != nil { t.Fatal(err) }
    if got := attempts.Load(); got != 2 { t.Fatalf("completed cleanup repeated: %d attempts", got) }
}

func TestAutomationResourceFailedDependencyGroupTransfersAtomicallyForRetry(t *testing.T) {
    rootFailure := errors.New("root release failed once")
    leafFailure := errors.New("leaf release failed once")
    var source, target AutomationResourceScope
    var order []string
    var rootAttempts, leafAttempts atomic.Int32
    root, err := source.Own(func() error {
        order = append(order, "root")
        if rootAttempts.Add(1) == 1 { return rootFailure }
        return nil
    })
    if err != nil { t.Fatal(err) }
    leaf, err := source.OwnAfter(func() error {
        order = append(order, "leaf")
        if leafAttempts.Add(1) == 1 { return leafFailure }
        return nil
    }, root)
    if err != nil { t.Fatal(err) }

    closeErr := source.Close()
    if !errors.Is(closeErr, rootFailure) || !errors.Is(closeErr, leafFailure) {
        t.Fatalf("first source Close = %v, want both cleanup failures", closeErr)
    }
    if root.isDone() || leaf.isDone() { t.Fatal("failed dependency group member unexpectedly marked done") }
    if len(source.resources) != 2 { t.Fatalf("source retained %d resources, want 2", len(source.resources)) }

    if err := source.TransferResourcesTo(&target, leaf, root); err != nil {
        t.Fatalf("transfer failed dependency group: %v", err)
    }
    if len(source.resources) != 0 || len(target.resources) != 2 || target.resources[0] != root || target.resources[1] != leaf {
        t.Fatal("group transfer did not preserve unique ownership and source order")
    }
    if err := source.Close(); err != nil { t.Fatalf("source Close after group transfer: %v", err) }
    if len(order) != 2 { t.Fatalf("source retried transferred group: %v", order) }

    if err := target.Close(); err != nil { t.Fatalf("target retry Close: %v", err) }
    want := []string{"leaf", "root", "leaf", "root"}
    if !reflect.DeepEqual(order, want) { t.Fatalf("cleanup order = %v, want %v", order, want) }
    if rootAttempts.Load() != 2 || leafAttempts.Load() != 2 {
        t.Fatalf("attempts root=%d leaf=%d, want 2 each", rootAttempts.Load(), leafAttempts.Load())
    }
    if !root.isDone() || !leaf.isDone() { t.Fatal("target retry did not complete dependency group") }
}
