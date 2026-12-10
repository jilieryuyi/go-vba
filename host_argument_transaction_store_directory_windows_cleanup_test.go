//go:build windows

package govba

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsTransactionStoreCleanupReportsUnlinkFailureAndClosesHandle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "staging.tmp")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	unlinkFailure := errors.New("injected staging unlink failure")
	calls := 0
	err = cleanupHostArgumentTransactionStoreEntry(file, func(got *os.File) error {
		calls++
		if got != file {
			t.Fatal("cleanup received a different staging handle")
		}
		return unlinkFailure
	})
	if !errors.Is(err, unlinkFailure) {
		t.Fatalf("cleanup error=%v, want wrapped unlink failure", err)
	}
	if calls != 1 {
		t.Fatalf("unlink calls=%d, want 1", calls)
	}
	if _, statErr := file.Stat(); !errors.Is(statErr, os.ErrClosed) {
		t.Fatalf("staging handle stat error=%v, want os.ErrClosed", statErr)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("injected unlink should leave the staging path for recovery inspection: %v", statErr)
	}
}

func TestWindowsTransactionStoreCleanupReportsCloseFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "staging.tmp")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	unlinkFailure := errors.New("injected unlink failure")
	err = cleanupHostArgumentTransactionStoreEntry(file, func(*os.File) error {
		return unlinkFailure
	})
	if !errors.Is(err, unlinkFailure) {
		t.Fatalf("cleanup error=%v, want unlink failure preserved", err)
	}
	if !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("cleanup error=%v, want closed-handle error preserved too", err)
	}
}
