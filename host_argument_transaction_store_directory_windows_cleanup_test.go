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

	unlinkFailure := errors.New("injected unlink failure")
	closeFailure := errors.New("injected close failure")
	closeCalls := 0
	err = cleanupHostArgumentTransactionStoreEntryWithOps(file,
		func(*os.File) error { return unlinkFailure },
		func(got *os.File) error {
			closeCalls++
			if got != file {
				t.Fatal("cleanup close received a different staging handle")
			}
			realCloseErr := got.Close()
			return errors.Join(closeFailure, realCloseErr)
		},
	)
	if !errors.Is(err, unlinkFailure) || !errors.Is(err, closeFailure) {
		t.Fatalf("cleanup error=%v, want both injected unlink and close failures", err)
	}
	if closeCalls != 1 {
		t.Fatalf("close calls=%d, want 1", closeCalls)
	}
	if _, statErr := file.Stat(); !errors.Is(statErr, os.ErrClosed) {
		t.Fatalf("staging handle stat error=%v, want os.ErrClosed", statErr)
	}
}
