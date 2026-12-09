package interpreter

import (
	"fmt"
	"sync"
	"testing"
)

func TestWithEventsBindingReservationsArePerFieldAndReleaseExactlyOnce(t *testing.T) {
	instance := &classInstance{}
	firstRelease, err := instance.beginWithEventsBinding("source")
	if err != nil {
		t.Fatalf("reserve first source binding: %v", err)
	}
	if _, err := instance.beginWithEventsBinding("SOURCE"); err == nil {
		firstRelease()
		t.Fatal("case-insensitive duplicate field reservation unexpectedly succeeded")
	}

	const parallelBindings = 32
	start := make(chan struct{})
	var ready sync.WaitGroup
	var finished sync.WaitGroup
	ready.Add(parallelBindings)
	finished.Add(parallelBindings)
	releases := make(chan func(), parallelBindings)
	errorsByWorker := make(chan error, parallelBindings)
	for i := 0; i < parallelBindings; i++ {
		go func(index int) {
			defer finished.Done()
			key := fmt.Sprintf("independent_%d", index)
			<-start
			release, reserveErr := instance.beginWithEventsBinding(key)
			ready.Done()
			if reserveErr != nil {
				errorsByWorker <- fmt.Errorf("reserve %s: %w", key, reserveErr)
				return
			}
			releases <- release
		}(i)
	}
	close(start)
	ready.Wait()
	finished.Wait()
	close(releases)
	close(errorsByWorker)
	for workerErr := range errorsByWorker {
		t.Error(workerErr)
	}
	if got := len(releases); got != parallelBindings {
		t.Fatalf("independent reservations acquired = %d, want %d", got, parallelBindings)
	}
	instance.withEventsMu.Lock()
	pins := instance.withEventsCommits
	instance.withEventsMu.Unlock()
	if pins != parallelBindings+1 {
		t.Fatalf("active lifecycle pins = %d, want %d", pins, parallelBindings+1)
	}

	// A release is idempotent even when cleanup paths converge.
	firstRelease()
	firstRelease()
	for release := range releases {
		release()
	}
	instance.withEventsMu.Lock()
	pins = instance.withEventsCommits
	bindings := len(instance.withEventsBinding)
	instance.withEventsMu.Unlock()
	if pins != 0 || bindings != 0 {
		t.Fatalf("after all reservations drain: pins=%d fields=%d, want 0/0", pins, bindings)
	}

	releaseAgain, err := instance.beginWithEventsBinding("source")
	if err != nil {
		t.Fatalf("reserve field after release: %v", err)
	}
	releaseAgain()
}
