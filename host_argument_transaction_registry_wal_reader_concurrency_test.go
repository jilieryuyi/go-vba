package govba

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"
)

func TestHostArgumentTransactionRegistryWALConcurrentReadersObserveCompletePrefixes(t *testing.T) {
	const (
		writes  = 48
		readers = 4
	)

	path := filepath.Join(t.TempDir(), "registry.wal")
	writer, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()

	readerWALs := make([]*HostArgumentTransactionRegistryWAL, readers)
	for i := range readerWALs {
		readerWALs[i], err = OpenHostArgumentTransactionRegistryWAL(path)
		if err != nil {
			t.Fatal(err)
		}
		defer readerWALs[i].Close()
	}

	start := make(chan struct{})
	done := make(chan struct{})
	errs := make(chan error, readers)
	var wg sync.WaitGroup
	for index, wal := range readerWALs {
		wg.Add(1)
		go func(index int, wal *HostArgumentTransactionRegistryWAL) {
			defer wg.Done()
			<-start
			for {
				entries, err := wal.Entries()
				if err != nil {
					errs <- fmt.Errorf("reader %d: %w", index, err)
					return
				}
				if len(entries) > writes {
					errs <- fmt.Errorf("reader %d observed %d entries, maximum is %d", index, len(entries), writes)
					return
				}
				for entryIndex, entry := range entries {
					want := uint64(entryIndex + 1)
					if entry.Sequence != want {
						errs <- fmt.Errorf("reader %d observed sequence %d at index %d, want %d", index, entry.Sequence, entryIndex, want)
						return
					}
				}
				select {
				case <-done:
					return
				default:
				}
			}
		}(index, wal)
	}

	close(start)
	for index := 0; index < writes; index++ {
		record := newWALTestRecord(
			t,
			HostArgumentTransactionResolutionPrepared,
			fmt.Sprintf("wal-reader-writer-%02d", index),
		)
		sequence, err := writer.Append(record)
		if err != nil {
			close(done)
			wg.Wait()
			t.Fatalf("append %d: %v", index, err)
		}
		if sequence != uint64(index+1) {
			close(done)
			wg.Wait()
			t.Fatalf("append %d returned sequence %d", index, sequence)
		}
	}
	close(done)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}

	entries, err := writer.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != writes {
		t.Fatalf("final snapshot has %d entries, want %d", len(entries), writes)
	}
}
