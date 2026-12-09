package interpreter

import (
    "errors"
    "testing"
    "time"

    "github.com/jilieryuyi/go-vba/internal/ast"
    "github.com/jilieryuyi/go-vba/internal/runtime"
)

type blockingByRefRecoveryReference struct {
    entered chan struct{}
    proceed chan struct{}
    value runtime.Variant
}

func (r *blockingByRefRecoveryReference) Read() (runtime.Variant, error) {
    return r.value.Clone(), nil
}

func (r *blockingByRefRecoveryReference) Write(value runtime.Variant) error {
    select { case r.entered <- struct{}{}: default: }
    <-r.proceed
    r.value = value.Clone()
    return nil
}

func TestByRefRecoveryRejectsConcurrentRetryAndDisposal(t *testing.T) {
    reference := &blockingByRefRecoveryReference{
        entered: make(chan struct{}, 1),
        proceed: make(chan struct{}),
        value: runtime.Long(99),
    }
    instance := &classInstance{
        class: &classDefinition{module: &ast.Module{Name: "ConcurrentByRefRecovery"}},
        pendingByRefRecovery: []*hostByRefRecovery{{
            id: 1,
            argumentIndex: 0,
            reference: reference,
            original: runtime.Long(17),
            status: HostByRefCompensationPending,
            failureKind: HostByRefCompensationFailureWriteError,
        }},
        nextByRefRecoveryID: 1,
    }

    retryDone := make(chan error, 1)
    go func() { retryDone <- instance.RetryHostByRefCompensationTask(1) }()
    select {
    case <-reference.entered:
    case <-time.After(2 * time.Second):
        t.Fatal("timed out waiting for Host ByRef restore callback")
    }

    if err := instance.RetryHostByRefCompensationTask(1); !errors.Is(err, errHostByRefRecoveryInProgress) {
        t.Fatalf("concurrent retry error = %v, want recovery-in-progress sentinel", err)
    }
    if err := instance.dispose(); !errors.Is(err, ErrClassInstanceByRefRecoveryInProgress) {
        t.Fatalf("dispose during recovery error = %v, want recovery-in-progress sentinel", err)
    }
    if got := instance.PendingHostByRefCompensations(); got != 1 {
        t.Fatalf("pending tasks during active callback = %d, want 1", got)
    }

    close(reference.proceed)
    select {
    case err := <-retryDone:
        if err != nil { t.Fatalf("active recovery: %v", err) }
    case <-time.After(2 * time.Second):
        t.Fatal("timed out waiting for active recovery to finish")
    }
    if got := instance.PendingHostByRefCompensations(); got != 0 {
        t.Fatalf("pending tasks after recovery = %d, want 0", got)
    }
    if got, _ := reference.value.Int64(); got != 17 {
        t.Fatalf("Host value after recovery = %d, want 17", got)
    }
}
