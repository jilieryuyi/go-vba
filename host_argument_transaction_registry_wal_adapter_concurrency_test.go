package govba

import (
	"errors"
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


func TestWALHostArgumentTransactionOperationRegistryConcurrentCompareAndTransitionHasSingleWinner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry-transition-race.wal")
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

	id := newRegistryTestID(t, "wal-registry-transition-race")
	if _, created, err := first.Reserve("workbook", id, registryTestFingerprint); err != nil || !created {
		t.Fatalf("Reserve created=%v err=%v", created, err)
	}

	type result struct {
		next HostArgumentTransactionResolutionState
		resolution HostArgumentTransactionResolution
		err error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	candidates := []struct {
		registry *WALHostArgumentTransactionOperationRegistry
		next HostArgumentTransactionResolutionState
	}{
		{registry: first, next: HostArgumentTransactionResolutionCommitDecided},
		{registry: second, next: HostArgumentTransactionResolutionUnknown},
	}
	for _, candidate := range candidates {
		candidate := candidate
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			resolution, err := candidate.registry.CompareAndTransition(
				"workbook", id, registryTestFingerprint,
				HostArgumentTransactionResolutionPrepared, candidate.next, "",
			)
			results <- result{next: candidate.next, resolution: resolution, err: err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	winners := 0
	var winningState HostArgumentTransactionResolutionState
	for got := range results {
		if got.err == nil {
			winners++
			winningState = got.next
			if got.resolution.State != got.next {
				t.Fatalf("winning transition returned state %q, want %q", got.resolution.State, got.next)
			}
			continue
		}
		if !errors.Is(got.err, ErrHostArgumentTransactionStateConflict) {
			t.Fatalf("losing transition error = %v, want state conflict", got.err)
		}
	}
	if winners != 1 {
		t.Fatalf("successful transition count = %d, want exactly one", winners)
	}

	// Both open instances must converge on the single persisted winner.
	for name, registry := range map[string]*WALHostArgumentTransactionOperationRegistry{
		"first": first,
		"second": second,
	} {
		got, err := registry.Get("workbook", id, registryTestFingerprint)
		if err != nil || got.State != winningState {
			t.Fatalf("%s registry state = (%+v, %v), want %q", name, got, err, winningState)
		}
	}
}
