package runtime

import (
	"fmt"
	"sync"
	"testing"
)

func TestAutomationOwnedReferenceConcurrentReadWriteSnapshotsAreCoherent(t *testing.T) {
	const writes = 500
	cell, err := NewAutomationOwnedReferenceCell(
		"com/byref/concurrent-read-write-coherence",
		AutomationValue{VARTYPE: AutomationVTI4, Value: int32(0)},
	)
	if err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	errs := make(chan error, 8)
	var workers sync.WaitGroup
	workers.Add(5)

	go func() {
		defer workers.Done()
		<-start
		for i := 1; i <= writes; i++ {
			if writeErr := cell.Write(AutomationValue{VARTYPE: AutomationVTI4, Value: int32(i)}); writeErr != nil {
				errs <- writeErr
				return
			}
		}
	}()

	for reader := 0; reader < 4; reader++ {
		go func() {
			defer workers.Done()
			<-start
			for i := 0; i < writes; i++ {
				value, version, readErr := cell.Read()
				if readErr != nil {
					errs <- readErr
					return
				}
				got, ok := value.Value.(int32)
				if !ok {
					_ = CloseOwnedAutomationValue(value)
					errs <- fmt.Errorf("Read returned non-int32 value %T", value.Value)
					return
				}
				if uint64(got) != version {
					_ = CloseOwnedAutomationValue(value)
					errs <- fmt.Errorf("snapshot value %d does not match captured version %d", got, version)
					return
				}
				if closeErr := CloseOwnedAutomationValue(value); closeErr != nil {
					errs <- closeErr
					return
				}
			}
		}()
	}

	close(start)
	workers.Wait()
	close(errs)
	for workerErr := range errs {
		if workerErr != nil {
			t.Fatal(workerErr)
		}
	}

	value, version, err := cell.Read()
	if err != nil {
		t.Fatal(err)
	}
	if value.Value != int32(writes) || version != writes {
		t.Fatalf("final snapshot = value %#v, version %d; want value/version %d", value.Value, version, writes)
	}
	if err := CloseOwnedAutomationValue(value); err != nil {
		t.Fatal(err)
	}
	if err := cell.Close(); err != nil {
		t.Fatal(err)
	}
}
