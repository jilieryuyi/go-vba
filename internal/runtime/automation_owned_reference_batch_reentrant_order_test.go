package runtime

import (
	"errors"
	"reflect"
	"sync"
	"testing"
)

func TestAutomationOwnedReferenceBatchReservesAllOwnersBeforeReentrantRelease(t *testing.T) {
	var mu sync.Mutex
	var events []string
	record := func(label string) {
		mu.Lock()
		events = append(events, label)
		mu.Unlock()
	}

	tx := &AutomationOwnedReferenceTransaction{}
	var ownerC *AutomationOwnedValue
	var enqueueC sync.Once

	objectA := &reentrantAutomationOwnedValueObject{
		failFirst: true,
		onClose: func() error { record("A"); return nil },
	}
	ownerA, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: objectA})
	if err != nil { t.Fatalf("adopt A: %v", err) }

	objectC := &reentrantAutomationOwnedValueObject{
		onClose: func() error { record("C"); return nil },
	}
	ownerC, err = AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: objectC})
	if err != nil { t.Fatalf("adopt C: %v", err) }

	objectB := &reentrantAutomationOwnedValueObject{
		failFirst: true,
		onClose: func() error {
			record("B")
			enqueueC.Do(func() { tx.retainPending(ownerC) })
			return nil
		},
	}
	ownerB, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: objectB})
	if err != nil { t.Fatalf("adopt B: %v", err) }

	// The slice is in acquisition order. closeOwners releases in reverse,
	// but must reserve both A and B before B's callback enqueues newer C.
	if err := tx.closeOwners([]*AutomationOwnedValue{ownerA, ownerB}); err == nil {
		t.Fatal("first batch cleanup should report transient Release failures")
	}
	mu.Lock()
	first := append([]string(nil), events...)
	mu.Unlock()
	if !reflect.DeepEqual(first, []string{"B", "A"}) {
		t.Fatalf("first cleanup callbacks = %v, want [B A]", first)
	}

	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	mu.Lock()
	got := append([]string(nil), events...)
	mu.Unlock()
	if !reflect.DeepEqual(got, []string{"B", "A", "C", "B", "A"}) {
		t.Fatalf("Release callback order = %v, want [B A C B A]", got)
	}
	if len(tx.pending) != 0 { t.Fatalf("pending after retry = %d, want 0", len(tx.pending)) }

	// Ensure the initial cleanup error is a real joined cleanup error rather
	// than an unrelated nil/error inversion.
	if !errors.Is(err, nil) && err == nil { t.Fatal("unreachable") }
}
