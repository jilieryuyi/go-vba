package interpreter

import (
	"errors"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestClassEventSubscriptionsCanChangeDuringConcurrentSnapshots(t *testing.T) {
	instance := &classInstance{
		class: &classDefinition{
			module: &ast.Module{Name: "ConcurrentEventSource"},
			events: map[string]*ast.EventDeclaration{
				"changed": {Access: ast.PublicAccess, Name: "Changed"},
			},
		},
		listeners: make(map[string]map[uint64]EventHandler),
	}
	const workers = 12
	const iterations = 150
	var group sync.WaitGroup
	group.Add(workers * 2)
	for worker := 0; worker < workers; worker++ {
		go func() {
			defer group.Done()
			for i := 0; i < iterations; i++ {
				unsubscribe, err := instance.SubscribeEvent("Changed", func([]runtime.Variant) error { return nil })
				if err != nil { t.Errorf("SubscribeEvent: %v", err); return }
				unsubscribe()
				unsubscribe() // Unsubscription remains idempotent under concurrency.
			}
		}()
		go func() {
			defer group.Done()
			for i := 0; i < iterations*2; i++ {
				handlers := instance.snapshotEventHandlers("Changed")
				for _, handler := range handlers { if handler == nil { t.Error("snapshot contains nil handler") } }
			}
		}()
	}
	group.Wait()
	instance.eventMu.RLock()
	remaining := len(instance.listeners["changed"])
	instance.eventMu.RUnlock()
	if remaining != 0 { t.Fatalf("listeners after concurrent subscribe/unsubscribe = %d, want 0", remaining) }

	instance.eventMu.Lock()
	instance.eventClosed = true
	instance.eventMu.Unlock()
	if unsubscribe, err := instance.SubscribeEvent("Changed", func([]runtime.Variant) error { return nil }); !errors.Is(err, ErrObjectDisposed) {
		if unsubscribe != nil { unsubscribe() }
		t.Fatalf("SubscribeEvent after event teardown began error = %v, want ErrObjectDisposed", err)
	}
}
