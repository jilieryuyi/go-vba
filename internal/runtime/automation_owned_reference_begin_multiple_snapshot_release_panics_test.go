package runtime

import (
    "errors"
    "reflect"
    "testing"
)

var (
    errBeginThreeCellClonePanic = errors.New("third cell snapshot clone panic")
    errBeginSnapshotAReleasePanic = errors.New("snapshot A release panic")
    errBeginSnapshotBReleasePanic = errors.New("snapshot B release panic")
)

type beginMultiSnapshotReleasePanicReference struct {
    label string
    clonePanic bool
    releasePanic error
    cloneReleasePanic error
    releaseCalls *int
    events *[]string
}

func (reference *beginMultiSnapshotReleasePanicReference) CloneAutomationObjectReference() (Object, error) {
    if reference.clonePanic {
        panic(errBeginThreeCellClonePanic)
    }
    calls := new(int)
    return &beginMultiSnapshotReleasePanicReference{
        label: "snapshot-" + reference.label,
        releasePanic: reference.cloneReleasePanic,
        releaseCalls: calls,
        events: reference.events,
    }, nil
}

func (reference *beginMultiSnapshotReleasePanicReference) Close() error {
    if reference.releasePanic != nil {
        (*reference.releaseCalls)++
        *reference.events = append(*reference.events, reference.label)
        if *reference.releaseCalls == 1 {
            panic(reference.releasePanic)
        }
        return nil
    }
    *reference.events = append(*reference.events, reference.label)
    return nil
}

func TestAutomationOwnedReferenceBeginRetainsMultipleSnapshotReleasePanicsIndependently(t *testing.T) {
    var events []string
    newCell := func(identity, label string, clonePanic bool, releasePanic error) *AutomationOwnedReferenceCell {
        t.Helper()
        cell, err := NewAutomationOwnedReferenceCell(identity, AutomationValue{
            VARTYPE: AutomationVTUnknown,
            Value: &beginMultiSnapshotReleasePanicReference{
                label: label,
                clonePanic: clonePanic,
                cloneReleasePanic: releasePanic,
                events: &events,
            },
        })
        if err != nil { t.Fatal(err) }
        return cell
    }

    cellA := newCell("com/transaction/begin-multi-release-panic/a", "source-A", false, errBeginSnapshotAReleasePanic)
    cellB := newCell("com/transaction/begin-multi-release-panic/b", "source-B", false, errBeginSnapshotBReleasePanic)
    cellC := newCell("com/transaction/begin-multi-release-panic/c", "source-C", true, nil)

    _, err := BeginAutomationOwnedReferenceTransaction(cellC, cellB, cellA)
    if err == nil {
        t.Fatal("Begin succeeded despite third-cell Clone panic")
    }
    for _, cause := range []error{errBeginThreeCellClonePanic, errBeginSnapshotAReleasePanic, errBeginSnapshotBReleasePanic} {
        if !errors.Is(err, cause) {
            t.Fatalf("Begin error %v does not preserve cause %v", err, cause)
        }
    }

    if !reflect.DeepEqual(events, []string{"snapshot-source-B", "snapshot-source-A"}) {
        t.Fatalf("initial rollback order = %v, want B then A", events)
    }
    if len(cellA.pending) != 1 || len(cellB.pending) != 1 || len(cellC.pending) != 0 {
        t.Fatalf("pending owners A=%d B=%d C=%d, want 1, 1, 0", len(cellA.pending), len(cellB.pending), len(cellC.pending))
    }

    if err := cellB.RetryCleanup(); err != nil {
        t.Fatalf("retry snapshot B cleanup: %v", err)
    }
    if err := cellA.RetryCleanup(); err != nil {
        t.Fatalf("retry snapshot A cleanup: %v", err)
    }
    want := []string{
        "snapshot-source-B", "snapshot-source-A",
        "snapshot-source-B", "snapshot-source-A",
    }
    if !reflect.DeepEqual(events, want) {
        t.Fatalf("snapshot retry order = %v, want %v", events, want)
    }
    if len(cellA.pending) != 0 || len(cellB.pending) != 0 {
        t.Fatalf("pending owners after retry A=%d B=%d, want 0, 0", len(cellA.pending), len(cellB.pending))
    }

    for _, cell := range []*AutomationOwnedReferenceCell{cellA, cellB, cellC} {
        if err := cell.Close(); err != nil {
            t.Fatalf("close source cell %q: %v", cell.Identity(), err)
        }
    }
    want = append(want, "source-A", "source-B", "source-C")
    if !reflect.DeepEqual(events, want) {
        t.Fatalf("final release sequence = %v, want %v", events, want)
    }
}
