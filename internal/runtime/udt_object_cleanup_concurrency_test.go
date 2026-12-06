package runtime

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type concurrentCloseObjectState struct {
	attempts atomic.Int32
	entered  chan struct{}
	release  chan struct{}
}

type concurrentCloseObject struct {
	state *concurrentCloseObjectState
}

func (o *concurrentCloseObject) CloneAutomationObjectReference() (Object, error) {
	return &concurrentCloseObject{state: o.state}, nil
}

func (o *concurrentCloseObject) Close() error {
	o.state.attempts.Add(1)
	close(o.state.entered)
	<-o.state.release
	return nil
}

func TestCloseOwnedObjectReferencesSerializesConcurrentLeafRelease(t *testing.T) {
	state := &concurrentCloseObjectState{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	owned, err := CloneOwnedObjectReferences(ObjectValue(&concurrentCloseObject{state: state}))
	if err != nil {
		t.Fatalf("clone owned object reference: %v", err)
	}

	const callers = 2
	results := make(chan error, callers)
	var start sync.WaitGroup
	start.Add(callers)
	for i := 0; i < callers; i++ {
		go func() {
			start.Done()
			results <- CloseOwnedObjectReferences(owned)
		}()
	}
	start.Wait()

	select {
	case <-state.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("no Release callback started")
	}
	close(state.release)

	for i := 0; i < callers; i++ {
		select {
		case err := <-results:
			if err != nil {
				t.Fatalf("concurrent close %d: %v", i, err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("concurrent close did not finish")
		}
	}
	if got := state.attempts.Load(); got != 1 {
		t.Fatalf("Release attempts = %d, want exactly one", got)
	}
}
