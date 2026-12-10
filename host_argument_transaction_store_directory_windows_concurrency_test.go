//go:build windows

package govba

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestWindowsTransactionStoreConcurrentPublicationIsNoReplace(t *testing.T) {
	root := t.TempDir()
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}

	const writers = 32
	type outcome struct {
		payload string
		err     error
	}
	outcomes := make(chan outcome, writers)
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		payload := fmt.Sprintf("writer-%02d", i)
		wg.Add(1)
		go func(payload string) {
			defer wg.Done()
			outcomes <- outcome{
				payload: payload,
				err: publishHostArgumentTransactionStoreFile(
					root, info, "concurrent.record", []byte(payload),
				),
			}
		}(payload)
	}
	wg.Wait()
	close(outcomes)

	var winner string
	successes := 0
	for result := range outcomes {
		switch {
		case result.err == nil:
			successes++
			winner = result.payload
		case errors.Is(result.err, os.ErrExist):
			// A competing publisher won the atomic no-replace operation.
		default:
			t.Fatalf("unexpected publication error for %q: %v", result.payload, result.err)
		}
	}
	if successes != 1 {
		t.Fatalf("successful publishers=%d, want exactly one", successes)
	}

	got, err := readHostArgumentTransactionStoreFile(root, info, "concurrent.record")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != winner {
		t.Fatalf("published payload=%q, winner=%q", got, winner)
	}

	entries, err := listHostArgumentTransactionStoreDirectory(root, info)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "concurrent.record" {
		t.Fatalf("temporary entries leaked after concurrent publication: %#v", entries)
	}

	// The path must remain a single immutable publication after all writers
	// have completed; a later publisher must not replace the winning payload.
	if err := publishHostArgumentTransactionStoreFile(root, info, "concurrent.record", []byte("replacement")); !errors.Is(err, os.ErrExist) {
		t.Fatalf("later publication error=%v, want os.ErrExist", err)
	}
	got, err = os.ReadFile(filepath.Join(root, "concurrent.record"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != winner {
		t.Fatalf("later publication changed winner: got %q, want %q", got, winner)
	}
}
