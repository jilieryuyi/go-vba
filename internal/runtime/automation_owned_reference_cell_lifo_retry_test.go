package runtime

import (
	"errors"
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

func TestAutomationOwnedReferenceCellRetryCleanupKeepsReentrantOwnerNewest(t *testing.T) {
	var events []string
	var cell *AutomationOwnedReferenceCell
	var reentrantOwner *AutomationOwnedValue
	retrying := false
	failRetry := false
	registered := false

	makeSource := func(label string, failFirst bool, callback func() error) *reentrantOwnedReferenceObject {
		return &reentrantOwnedReferenceObject{
			failFirst: failFirst,
			onClose: func() error {
				events = append(events, label)
				if callback != nil {
					return callback()
				}
				return nil
			},
		}
	}

	sourceA := makeSource("A", true, func() error {
		if retrying && failRetry {
			return errors.New("transient retry failure for A")
		}
		return nil
	})
	var err error
	cell, err = NewAutomationOwnedReferenceCell("com/retry/reentrant-lifo", AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: sourceA,
	})
	if err != nil {
		t.Fatal(err)
	}

	sourceB := makeSource("B", true, func() error {
		if retrying && !registered {
			registered = true
			cell.retainPendingOwner(reentrantOwner)
		}
		if retrying && failRetry {
			return errors.New("transient retry failure for B")
		}
		return nil
	})
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: sourceB}); err == nil {
		t.Fatal("replacing A should retain its failed cleanup")
	}

	sourceC := makeSource("C", true, nil)
	if err := cell.Write(AutomationValue{VARTYPE: AutomationVTUnknown, Value: sourceC}); err == nil {
		t.Fatal("replacing B should retain its failed cleanup")
	}
	if err := cell.Close(); err == nil {
		t.Fatal("closing C should retain its failed cleanup")
	}

	newest := makeSource("D", false, nil)
	reentrantOwner, err = AdoptAutomationOwnedValue(AutomationValue{
		VARTYPE: AutomationVTUnknown, Value: newest,
	})
	if err != nil {
		t.Fatalf("adopt reentrant owner: %v", err)
	}

	events = nil
	retrying = true
	failRetry = true
	if err := cell.RetryCleanup(); err == nil {
		t.Fatal("first retry should report transient failures for A and B")
	}
	if !reflect.DeepEqual(events, []string{"C", "B", "A"}) {
		t.Fatalf("first retry callbacks = %v, want [C B A]", events)
	}
	if len(cell.pending) != 3 {
		t.Fatalf("pending after reentrant retry = %d, want failed A/B plus reentrant D", len(cell.pending))
	}

	events = nil
	failRetry = false
	retrying = false
	if err := cell.RetryCleanup(); err != nil {
		t.Fatalf("second RetryCleanup: %v", err)
	}
	if !reflect.DeepEqual(events, []string{"D", "B", "A"}) {
		t.Fatalf("second retry callbacks = %v, want [D B A] (newest reentrant owner first)", events)
	}
	if len(cell.pending) != 0 {
		t.Fatalf("pending after second retry = %d, want 0", len(cell.pending))
	}
}
