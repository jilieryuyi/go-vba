package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type beginMultiCellSnapshotPanicReference struct {
	label       string
	panicOnClone bool
	events      *[]string
}

func (reference *beginMultiCellSnapshotPanicReference) CloneAutomationObjectReference() (Object, error) {
	if reference.panicOnClone {
		panic(errBeginMultiCellSnapshotClonePanic)
	}
	return &beginMultiCellSnapshotPanicReference{
		label:  "snapshot-" + reference.label,
		events: reference.events,
	}, nil
}

func (reference *beginMultiCellSnapshotPanicReference) Close() error {
	*reference.events = append(*reference.events, reference.label)
	return nil
}

var errBeginMultiCellSnapshotClonePanic = errors.New("later cell snapshot clone panic")

func TestAutomationOwnedReferenceBeginMultiCellClonePanicReleasesEarlierSnapshotsInReverseOrder(t *testing.T) {
	var events []string
	newCell := func(identity, label string, panicOnClone bool) *AutomationOwnedReferenceCell {
		t.Helper()
		cell, err := NewAutomationOwnedReferenceCell(identity, AutomationValue{
			VARTYPE: AutomationVTUnknown,
			Value: &beginMultiCellSnapshotPanicReference{
				label: label, panicOnClone: panicOnClone, events: &events,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		return cell
	}

	cellA := newCell("com/transaction/begin-multi-panic/a", "source-A", false)
	cellB := newCell("com/transaction/begin-multi-panic/b", "source-B", true)

	// Supply reverse identity order. Begin must still pin/clone in stable order,
	// then release the earlier successful snapshot when B's clone panics.
	_, err := BeginAutomationOwnedReferenceTransaction(cellB, cellA)
	if err == nil {
		t.Fatal("Begin succeeded despite the later cell snapshot clone panic")
	}
	if !errors.Is(err, errBeginMultiCellSnapshotClonePanic) {
		t.Fatalf("Begin error %v does not preserve the later cell clone panic", err)
	}
	if !reflect.DeepEqual(events, []string{"snapshot-source-A"}) {
		t.Fatalf("partial snapshot cleanup = %v, want only [snapshot-source-A]", events)
	}

	// A failed Begin must not consume either source owner or leave a snapshot
	// pin active. Closing the cells now releases their original values.
	if err := cellA.Close(); err != nil {
		t.Fatalf("close source A: %v", err)
	}
	if err := cellB.Close(); err != nil {
		t.Fatalf("close source B: %v", err)
	}
	want := []string{"snapshot-source-A", "source-A", "source-B"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("release order after failed Begin = %v, want %v", events, want)
	}
}
