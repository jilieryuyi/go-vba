package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type beginFailureAutomationObject struct {
	failClone bool
	onClose func()
}

func (o *beginFailureAutomationObject) CloneAutomationObjectReference() (Object, error) {
	if o.failClone { return nil, errors.New("injected Begin snapshot clone failure") }
	return &beginFailureAutomationObject{onClose: o.onClose}, nil
}

func (o *beginFailureAutomationObject) Close() error {
	if o.onClose != nil { o.onClose() }
	return nil
}

func TestAutomationOwnedReferenceBeginFailureClosesPriorSnapshotsInReverseOrder(t *testing.T) {
	var events []string
	newCell := func(identity, event string, failClone bool) *AutomationOwnedReferenceCell {
		t.Helper()
		object := &beginFailureAutomationObject{failClone: failClone}
		object.onClose = func() { events = append(events, event) }
		cell, err := NewAutomationOwnedReferenceCell(identity, AutomationValue{
			VARTYPE: AutomationVTUnknown, Value: object,
		})
		if err != nil { t.Fatal(err) }
		return cell
	}

	cellA := newCell("com/transaction/begin-failure/a", "snapshot-A", false)
	cellB := newCell("com/transaction/begin-failure/b", "snapshot-B", false)
	cellC := newCell("com/transaction/begin-failure/c", "snapshot-C", true)

	_, err := BeginAutomationOwnedReferenceTransaction(cellC, cellB, cellA)
	if err == nil { t.Fatal("Begin should fail when the final snapshot clone fails") }
	if !reflect.DeepEqual(events, []string{"snapshot-B", "snapshot-A"}) {
		t.Fatalf("partial snapshot cleanup order = %v, want [snapshot-B snapshot-A]", events)
	}

	// The failed Begin must not consume or close any original cell owner.
	events = nil
	if err := cellA.Close(); err != nil { t.Fatal(err) }
	if err := cellB.Close(); err != nil { t.Fatal(err) }
	if err := cellC.Close(); err != nil { t.Fatal(err) }
	if !reflect.DeepEqual(events, []string{"snapshot-A", "snapshot-B", "snapshot-C"}) {
		t.Fatalf("original owner cleanup after failed Begin = %v", events)
	}
}
