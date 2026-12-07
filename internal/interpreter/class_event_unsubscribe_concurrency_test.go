package interpreter

import (
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestClassEventUnsubscribeIsConcurrentAndIdempotent(t *testing.T) {
	instance := &classInstance{
		class: &classDefinition{
			module: &ast.Module{Name: "ConcurrentUnsubscribe"},
			events: map[string]*ast.EventDeclaration{
				"changed": {Access: ast.PublicAccess, Name: "Changed"},
			},
		},
		listeners: make(map[string]map[uint64]EventHandler),
	}
	unsubscribe, err := instance.SubscribeEvent("Changed", func([]runtime.Variant) error {
		return nil
	})
	if err != nil {
		t.Fatalf("SubscribeEvent: %v", err)
	}

	const callers = 64
	start := make(chan struct{})
	var group sync.WaitGroup
	group.Add(callers)
	for i := 0; i < callers; i++ {
		go func() {
			defer group.Done()
			<-start
			unsubscribe()
		}()
	}
	close(start)
	group.Wait()

	instance.eventMu.RLock()
	remaining := len(instance.listeners["changed"])
	instance.eventMu.RUnlock()
	if remaining != 0 {
		t.Fatalf("listeners after concurrent unsubscribe = %d, want 0", remaining)
	}

	// A later call must remain harmless after all concurrent callers return.
	unsubscribe()
	instance.eventMu.RLock()
	remaining = len(instance.listeners["changed"])
	instance.eventMu.RUnlock()
	if remaining != 0 {
		t.Fatalf("listeners after repeated unsubscribe = %d, want 0", remaining)
	}
}
