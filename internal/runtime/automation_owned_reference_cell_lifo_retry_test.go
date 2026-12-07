package runtime

import (
	"reflect"
	"testing"
)

func TestAutomationOwnedReferenceCellRetryCleanupUsesReverseAcquisitionOrder(t *testing.T) {
	var events []string
	makeSource := func(label string) *reentrantOwnedReferenceObject {
		return &reentrantOwnedReferenceObject{
			failFirst: true,
			onClose: func() error {
				events = append(events, label)
				return nil
			},
		}
	}

	sourceA := makeSource("A")
	cell, err := NewAutomationOwnedReferenceCell("com/retry/lifo", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: sourceA,
	})
	if err != nil {
		t.Fatal(err)
	}

	sourceB := makeSource("B")
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: sourceB}); err == nil {
		t.Fatal("first replacement should retain A after its injected Release failure")
	}
	sourceC := makeSource("C")
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: sourceC}); err == nil {
		t.Fatal("second replacement should retain B after its injected Release failure")
	}
	if err := cell.Close(); err == nil {
		t.Fatal("Close should retain C after its injected Release failure")
	}
	if !reflect.DeepEqual(events, []string{"A", "B", "C"}) {
		t.Fatalf("initial Release order = %v, want [A B C]", events)
	}

	events = nil
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup: %v", err)
	}
	if !reflect.DeepEqual(events, []string{"C", "B", "A"}) {
		t.Fatalf("retry Release order = %v, want [C B A] (reverse acquisition order)", events)
	}
	if len(cell.pending) != 0 {
		t.Fatalf("pending owners after retry = %d, want 0", len(cell.pending))
	}
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("idempotent RetryCleanup: %v", err)
	}
	if !reflect.DeepEqual(events, []string{"C", "B", "A"}) {
		t.Fatalf("Release order after idempotent retry = %v, want no additional callbacks", events)
	}
}
