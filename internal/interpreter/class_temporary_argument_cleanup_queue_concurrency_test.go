package interpreter

import (
	"sync"
	"testing"
)

func TestConcurrentTemporaryArgumentCleanupQueueRetentionIsDeduplicated(t *testing.T) {
	instance := &classInstance{}
	const workers = 32
	const cellsPerWorker = 16
	cells := make([]*variable, cellsPerWorker)
	for i := range cells {
		cells[i] = &variable{name: "temporary"}
	}

	var workersDone sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		workersDone.Add(1)
		go func() {
			defer workersDone.Done()
			for _, cell := range cells {
				instance.retainPendingArgumentCell(cell)
			}
		}()
	}
	workersDone.Wait()

	instance.pendingArgumentMu.Lock()
	defer instance.pendingArgumentMu.Unlock()
	if got := len(instance.pendingArgumentCells); got != cellsPerWorker {
		t.Fatalf("pending temporary argument cells = %d, want %d unique cells", got, cellsPerWorker)
	}
	seen := make(map[*variable]struct{}, len(instance.pendingArgumentCells))
	for _, cell := range instance.pendingArgumentCells {
		if _, exists := seen[cell]; exists {
			t.Fatal("pending temporary argument cleanup queue contains a duplicate cell")
		}
		seen[cell] = struct{}{}
	}
}
