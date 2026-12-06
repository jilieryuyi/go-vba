package govba

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
)

func TestHostArgumentTransactionRegistryWALConcurrentInstancesAppendUniqueSequences(t *testing.T) {
	const (
		workers   = 8
		perWorker = 8
		total     = workers * perWorker
	)

	path := filepath.Join(t.TempDir(), "registry.wal")
	first, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()

	second, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	records := make([][]HostArgumentTransactionRegistryRecord, workers)
	for worker := 0; worker < workers; worker++ {
		records[worker] = make([]HostArgumentTransactionRegistryRecord, perWorker)
		for item := 0; item < perWorker; item++ {
			records[worker][item] = newWALTestRecord(
				t,
				HostArgumentTransactionResolutionPrepared,
				fmt.Sprintf("wal-concurrent-%02d-%02d", worker, item),
			)
		}
	}

	sequences := make(chan uint64, total)
	errs := make(chan error, total)
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		worker := worker
		wal := first
		if worker%2 != 0 {
			wal = second
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, record := range records[worker] {
				sequence, err := wal.Append(record)
				if err != nil {
					errs <- err
					return
				}
				sequences <- sequence
			}
		}()
	}
	wg.Wait()
	close(sequences)
	close(errs)

	for err := range errs {
		t.Errorf("concurrent append failed: %v", err)
	}
	seen := make(map[uint64]bool, total)
	for sequence := range sequences {
		if seen[sequence] {
			t.Errorf("duplicate WAL sequence %d", sequence)
		}
		seen[sequence] = true
	}
	if len(seen) != total {
		t.Fatalf("appended %d unique sequences, want %d", len(seen), total)
	}
	for sequence := uint64(1); sequence <= total; sequence++ {
		if !seen[sequence] {
			t.Errorf("missing WAL sequence %d", sequence)
		}
	}

	entries, err := first.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != total {
		t.Fatalf("replayed %d entries, want %d", len(entries), total)
	}
	for index, entry := range entries {
		want := uint64(index + 1)
		if entry.Sequence != want {
			t.Fatalf("entry %d has sequence %d, want %d", index, entry.Sequence, want)
		}
	}
}
