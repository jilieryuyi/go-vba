package runtime

import (
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestAutomationOwnedReferenceConcurrentRetryRestoresAcquisitionOrder(t *testing.T) {
	aStarted := make(chan struct{})
	bStarted := make(chan struct{})
	releaseA := make(chan struct{})
	releaseB := make(chan struct{})
	var eventsMu sync.Mutex
	var events []string
	record := func(value string) {
		eventsMu.Lock()
		events = append(events, value)
		eventsMu.Unlock()
	}

	makeOwner := func(label string, started, release <-chan struct{}) *AutomationOwnedValue {
		object := &reentrantAutomationOwnedValueObject{
			failFirst: true,
			onClose: func() error {
				record(label)
				// Each owner's first cleanup attempt blocks independently.
				if label == "A" {
					select {
					case <-aStarted:
					default:
						close(aStarted)
						<-releaseA
					}
				} else {
					select {
					case <-bStarted:
					default:
						close(bStarted)
						<-releaseB
					}
				}
				return nil
			},
		}
		owner, err := AdoptAutomationOwnedValue(AutomationValue{VARTYPE: AutomationVTUnknown, Value: object})
		if err != nil { t.Fatalf("adopt %s: %v", label, err) }
		return owner
	}

	ownerA := makeOwner("A", aStarted, releaseA)
	ownerB := makeOwner("B", bStarted, releaseB)
	tx := &AutomationOwnedReferenceTransaction{pending: []*AutomationOwnedValue{ownerA}}

	retryA := make(chan error, 1)
	go func() { retryA <- tx.RetryCleanup() }()
	select {
	case <-aStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not enter owner A Release")
	}

	// B is acquired after A, but becomes pending while A is detached and
	// blocked in its external Release callback.
	tx.retainPending(ownerB)
	retryB := make(chan error, 1)
	go func() { retryB <- tx.RetryCleanup() }()
	select {
	case <-bStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("second RetryCleanup did not enter owner B Release")
	}

	// Force A's pass to restore before B's pass. Restoration must merge by
	// acquisition order, not by whichever concurrent pass completes last.
	close(releaseA)
	select {
	case err := <-retryA:
		if err == nil { t.Fatal("owner A first cleanup should fail") }
	case <-time.After(2 * time.Second):
		t.Fatal("first RetryCleanup did not finish")
	}
	close(releaseB)
	select {
	case err := <-retryB:
		if err == nil { t.Fatal("owner B first cleanup should fail") }
	case <-time.After(2 * time.Second):
		t.Fatal("second RetryCleanup did not finish")
	}

	eventsMu.Lock()
	firstPassEvents := append([]string(nil), events...)
	eventsMu.Unlock()
	if !reflect.DeepEqual(firstPassEvents, []string{"A", "B"}) {
		t.Fatalf("first-pass callbacks = %v, want [A B]", firstPassEvents)
	}

	// Pending is stored in acquisition order; cleanup visits it in reverse.
	// The next retry must therefore release B before A.
	if err := tx.RetryCleanup(); err != nil { t.Fatalf("final RetryCleanup: %v", err) }
	eventsMu.Lock()
	got := append([]string(nil), events...)
	eventsMu.Unlock()
	if !reflect.DeepEqual(got, []string{"A", "B", "B", "A"}) {
		t.Fatalf("Release callback order = %v, want [A B B A]", got)
	}
	if len(tx.pending) != 0 { t.Fatalf("pending after final retry = %d, want 0", len(tx.pending)) }
}
