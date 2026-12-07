package runtime

import (
    "errors"
    "testing"
)

var (
    errBeginLaterCellClonePanic = errors.New("later cell clone panic")
    errBeginSnapshotReleasePanic = errors.New("earlier snapshot release panic")
)

type beginSnapshotReleasePanicReference struct {
    snapshot bool
    snapshotCalls *int
    sourceCalls *int
}

func (reference *beginSnapshotReleasePanicReference) CloneAutomationObjectReference() (Object, error) {
    if reference.snapshot {
        panic(errBeginLaterCellClonePanic)
    }
    return &beginSnapshotReleasePanicReference{
        snapshot: true,
        snapshotCalls: reference.snapshotCalls,
        sourceCalls: reference.sourceCalls,
    }, nil
}

func (reference *beginSnapshotReleasePanicReference) Close() error {
    if reference.snapshot {
        *reference.snapshotCalls++
        if *reference.snapshotCalls == 1 {
            panic(errBeginSnapshotReleasePanic)
        }
        return nil
    }
    *reference.sourceCalls++
    return nil
}

func TestAutomationOwnedReferenceBeginClonePanicRetainsEarlierSnapshotReleasePanicForRetry(t *testing.T) {
    snapshotCalls, sourceCallsA, sourceCallsB := 0, 0, 0
    cellA, err := NewAutomationOwnedReferenceCell("com/transaction/begin-release-panic/a", AutomationValue{
        VARTYPE: AutomationVTUnknown,
        Value: &beginSnapshotReleasePanicReference{
            snapshotCalls: &snapshotCalls,
            sourceCalls: &sourceCallsA,
        },
    })
    if err != nil { t.Fatal(err) }
    cellB, err := NewAutomationOwnedReferenceCell("com/transaction/begin-release-panic/b", AutomationValue{
        VARTYPE: AutomationVTUnknown,
        Value: &beginSnapshotReleasePanicReference{
            snapshot: true,
            snapshotCalls: &snapshotCalls,
            sourceCalls: &sourceCallsB,
        },
    })
    if err != nil { t.Fatal(err) }

    _, err = BeginAutomationOwnedReferenceTransaction(cellB, cellA)
    if err == nil {
        t.Fatal("Begin succeeded despite later-cell Clone panic")
    }
    if !errors.Is(err, errBeginLaterCellClonePanic) {
        t.Fatalf("Begin error %v does not preserve later Clone panic", err)
    }
    if !errors.Is(err, errBeginSnapshotReleasePanic) {
        t.Fatalf("Begin error %v does not preserve earlier Snapshot Release panic", err)
    }
    if snapshotCalls != 1 {
        t.Fatalf("earlier snapshot Release attempts = %d, want 1 failed panic attempt", snapshotCalls)
    }
    if len(cellA.pending) != 1 {
        t.Fatalf("cell A pending owners = %d, want the failed snapshot owner", len(cellA.pending))
    }

    if err := cellA.RetryCleanup(); err != nil {
        t.Fatalf("retry earlier snapshot cleanup: %v", err)
    }
    if len(cellA.pending) != 0 {
        t.Fatalf("cell A pending owners after retry = %d, want 0", len(cellA.pending))
    }
    if snapshotCalls != 2 {
        t.Fatalf("earlier snapshot Release attempts after retry = %d, want 2", snapshotCalls)
    }

    if err := cellA.Close(); err != nil { t.Fatalf("close source A: %v", err) }
    if err := cellB.Close(); err != nil { t.Fatalf("close source B: %v", err) }
    if sourceCallsA != 1 || sourceCallsB != 1 {
        t.Fatalf("source Release calls A=%d B=%d, want one each", sourceCallsA, sourceCallsB)
    }
}
