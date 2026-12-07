package runtime

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceRejectedStageReservesOrderBeforeRelease(t *testing.T) {
	aEntered := make(chan struct{})
	releaseA := make(chan struct{})
	var mu sync.Mutex
	var events []string
	record := func(label string) {
		mu.Lock()
		events = append(events, label)
		mu.Unlock()
	}

	objectA := &reentrantAutomationOwnedValueObject{
		failFirst: true,
		onClose: func() error {
			record("A")
			select {
			case <-aEntered:
			default:
				close(aEntered)
				<-releaseA
			}
			return nil
		},
	}
	ownerA, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: objectA})
	if err != nil { t.Fatalf("adopt A: %v", err) }

	objectB := &reentrantAutomationOwnedValueObject{
		failFirst: true,
		onClose: func() error { record("B"); return nil },
	}
	ownerB, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: objectB})
	if err != nil { t.Fatalf("adopt B: %v", err) }

	tx := &AutomationOwnedReferenceTransaction{}
	rejected := make(chan error, 1)
	go func() {
		rejected <- tx.closeRejectedStage(ownerA, errors.New("stage rejected"))
	}()
	select {
	case <-aEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("rejected Stage did not enter A Release")
	}

	// B's first Release fails while A is still inside its callback. A was
	// already an older cleanup obligation and must keep the earlier sequence.
	if err := ownerB.Close(); err == nil { t.Fatal("B first Release should fail") }
	tx.retainPending(ownerB)

	close(releaseA)
	select {
	case err := <-rejected:
		if err == nil { t.Fatal("rejected Stage should preserve its cleanup error") }
	case <-time.After(2 * time.Second):
		t.Fatal("rejected Stage did not finish")
	}

	if err := tx.RetryCleanup(); err != nil { t.Fatalf("RetryCleanup: %v", err) }
	mu.Lock()
	got := append([]string(nil), events...)
	mu.Unlock()
	if !reflect.DeepEqual(got, []string{"A", "B", "B", "A"}) {
		t.Fatalf("Release callback order = %v, want [A B B A]", got)
	}
	if len(tx.pending) != 0 { t.Fatalf("pending after retry = %d, want 0", len(tx.pending)) }
}
