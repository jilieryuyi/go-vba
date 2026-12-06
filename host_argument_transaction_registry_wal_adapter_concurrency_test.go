package govba

import (
	"path/filepath"
	"sync"
	"testing"
)

func TestWALHostArgumentTransactionOperationRegistryConcurrentDuplicateReserveIsAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	first, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	id := newRegistryTestID(t, "wal-registry-concurrent-reserve")
	type result struct {
		created bool
		err error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, registry := range []*WALHostArgumentTransactionOperationRegistry{first, second} {
		wg.Add(1)
		go func(registry *WALHostArgumentTransactionOperationRegistry) {
			defer wg.Done()
			<-start
			_, created, err := registry.Reserve("workbook", id, registryTestFingerprint)
			results <- result{created: created, err: err}
		}(registry)
	}
	close(start)
	wg.Wait()
	close(results)

	createdCount := 0
	for result := range results {
		if result.err != nil {
			t.Fatal(result.err)
		}
		if result.created {
			createdCount++
		}
	}
	if createdCount != 1 {
		t.Fatalf("created count = %d, want exactly one successful reservation", createdCount)
	}
}
