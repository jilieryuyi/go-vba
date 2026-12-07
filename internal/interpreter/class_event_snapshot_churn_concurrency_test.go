package interpreter

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestClassEventSubscriptionAndSnapshotChurnIsConcurrent(t *testing.T) {
	instance := &classInstance{
		class: &classDefinition{
			module: &ast.Module{Name: "ConcurrentEventChurn"},
			events: map[string]*ast.EventDeclaration{
				"changed": {Access: ast.PublicAccess, Name: "Changed"},
			},
		},
		listeners: make(map[string]map[uint64]EventHandler),
	}

	const workers = 16
	const iterations = 250
	start := make(chan struct{})
	var group sync.WaitGroup
	var invocations atomic.Int64
	group.Add(workers)

	for worker := 0; worker < workers; worker++ {
		go func() {
			defer group.Done()
			<-start
			for i := 0; i < iterations; i++ {
				unsubscribe, err := instance.SubscribeEvent("Changed", func([]runtime.Variant) error {
					invocations.Add(1)
					return nil
				})
				if err != nil {
					t.Errorf("SubscribeEvent: %v", err)
					return
				}

				// Snapshot while other goroutines are registering and removing
				// listeners. Dispatch must use a stable copy, not the live map.
				for _, handler := range instance.snapshotEventHandlers("Changed") {
					if handler == nil {
						t.Error("snapshot contains a nil handler")
						return
					}
					if err := handler(nil); err != nil {
						t.Errorf("snapshot handler: %v", err)
						return
					}
				}
				unsubscribe()
			}
		}()
	}

	close(start)
	group.Wait()

	instance.eventMu.RLock()
	remaining := len(instance.listeners["changed"])
	instance.eventMu.RUnlock()
	if remaining != 0 {
		t.Fatalf("listeners after concurrent churn = %d, want 0", remaining)
	}
	if got := invocations.Load(); got == 0 {
		t.Fatal("concurrent snapshots never invoked a handler")
	}
}
