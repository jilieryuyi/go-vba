package runtime

import (
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Source: udt_object_cleanup_concurrency_test.go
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

// Source: udt_object_cleanup_order_test.go
type udtCleanupOrderState struct {
	acquired []string
	order    []string
}

type udtCleanupOrderObject struct {
	state *udtCleanupOrderState
	name  string
}

func (o *udtCleanupOrderObject) CloneAutomationObjectReference() (Object, error) {
	o.state.acquired = append(o.state.acquired, o.name)
	return &udtCleanupOrderObject{state: o.state, name: o.name}, nil
}

func (o *udtCleanupOrderObject) Close() error {
	o.state.order = append(o.state.order, o.name)
	return nil
}

func TestCloseOwnedObjectReferencesUsesDeterministicReverseUDTFieldOrder(t *testing.T) {
	state := &udtCleanupOrderState{}
	source := UserDefinedValueWithIdentity("CleanupRecord", "cleanup-record-v1", map[string]Variant{
		"Alpha":   ObjectValue(&udtCleanupOrderObject{state: state, name: "Alpha"}),
		"Charlie": ObjectValue(&udtCleanupOrderObject{state: state, name: "Charlie"}),
		"Bravo":   ObjectValue(&udtCleanupOrderObject{state: state, name: "Bravo"}),
	})

	owned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("clone owned UDT references: %v", err)
	}
	if want := []string{"Alpha", "Bravo", "Charlie"}; !reflect.DeepEqual(state.acquired, want) {
		t.Fatalf("UDT field acquisition order = %v, want %v", state.acquired, want)
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("close owned UDT references: %v", err)
	}
	if want := []string{"Charlie", "Bravo", "Alpha"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("UDT field cleanup order = %v, want %v", state.order, want)
	}
}

// Source: udt_object_cleanup_panic_retry_test.go
type udtPanicRetryState struct {
	attempts map[string]int
}

type udtPanicRetryObject struct {
	state *udtPanicRetryState
	name  string
}

func (o *udtPanicRetryObject) CloneAutomationObjectReference() (Object, error) {
	return &udtPanicRetryObject{state: o.state, name: o.name}, nil
}

func (o *udtPanicRetryObject) Close() error {
	o.state.attempts[o.name]++
	if o.name == "Charlie" && o.state.attempts[o.name] == 1 {
		panic(errors.New("injected nested UDT Release panic"))
	}
	return nil
}

func TestCloseOwnedObjectReferencesRetriesNestedUDTAfterFieldReleasePanic(t *testing.T) {
	state := &udtPanicRetryState{attempts: make(map[string]int)}
	source := UserDefinedValueWithIdentity("CleanupRecord", "cleanup-record-panic-v1", map[string]Variant{
		"Alpha":   ObjectValue(&udtPanicRetryObject{state: state, name: "Alpha"}),
		"Bravo":   ObjectValue(&udtPanicRetryObject{state: state, name: "Bravo"}),
		"Charlie": ObjectValue(&udtPanicRetryObject{state: state, name: "Charlie"}),
	})
	owned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("clone UDT references: %v", err)
	}

	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_ = CloseOwnedObjectReferences(owned)
	}()
	if !panicked {
		t.Fatal("CloseOwnedObjectReferences did not propagate nested Release panic")
	}
	if state.attempts["Charlie"] != 1 || state.attempts["Bravo"] != 0 || state.attempts["Alpha"] != 0 {
		t.Fatalf("attempts after panic = %#v, want Charlie=1 and siblings untouched", state.attempts)
	}

	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry UDT cleanup: %v", err)
	}
	for _, name := range []string{"Alpha", "Bravo", "Charlie"} {
		if state.attempts[name] != 1 && !(name == "Charlie" && state.attempts[name] == 2) {
			t.Fatalf("Release attempts for %s = %d, want exactly one successful release (Charlie may have one panic attempt)", name, state.attempts[name])
		}
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("idempotent UDT cleanup: %v", err)
	}
	if state.attempts["Charlie"] != 2 || state.attempts["Bravo"] != 1 || state.attempts["Alpha"] != 1 {
		t.Fatalf("attempts after idempotent close = %#v, want Charlie=2, Bravo=1, Alpha=1", state.attempts)
	}
}

// Source: udt_object_cleanup_retry_test.go
type udtRetryCleanupState struct {
	attempts int
	failures int
}

type udtRetryCleanupObject struct {
	state *udtRetryCleanupState
}

func (o *udtRetryCleanupObject) CloneAutomationObjectReference() (Object, error) {
	return &udtRetryCleanupObject{state: o.state}, nil
}

func (o *udtRetryCleanupObject) Close() error {
	o.state.attempts++
	if o.state.failures > 0 {
		o.state.failures--
		return errors.New("transient UDT field release failure")
	}
	return nil
}

func TestCloseOwnedObjectReferencesRetriesOnlyFailedUDTLeaves(t *testing.T) {
	failed := &udtRetryCleanupState{failures: 1}
	succeeded := &udtRetryCleanupState{}
	record := UserDefinedValueWithIdentity("RetryRecord", "retry-record-v1", map[string]Variant{
		"Alpha": ObjectValue(&udtRetryCleanupObject{state: succeeded}),
		"Bravo": ObjectValue(&udtRetryCleanupObject{state: failed}),
	})
	owned, err := CloneOwnedObjectReferences(record)
	if err != nil {
		t.Fatalf("clone owned UDT references: %v", err)
	}

	if err := CloseOwnedObjectReferences(owned); err == nil {
		t.Fatal("first close should report the transient field release failure")
	}
	if failed.attempts != 1 || succeeded.attempts != 1 {
		t.Fatalf("first close attempts: failed=%d succeeded=%d, want 1 each", failed.attempts, succeeded.attempts)
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry close: %v", err)
	}
	if failed.attempts != 2 {
		t.Fatalf("failed leaf attempts after retry = %d, want 2", failed.attempts)
	}
	if succeeded.attempts != 1 {
		t.Fatalf("successful sibling was released again: %d attempts, want 1", succeeded.attempts)
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("idempotent close: %v", err)
	}
	if failed.attempts != 2 || succeeded.attempts != 1 {
		t.Fatalf("close after success changed attempts: failed=%d succeeded=%d", failed.attempts, succeeded.attempts)
	}
}