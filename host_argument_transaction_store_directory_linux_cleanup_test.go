//go:build linux

package govba

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxTransactionStoreCleanupSurfacesUnlinkFailureAndClosesHandle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "staging.tmp")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()

	injected := errors.New("injected unlinkat failure")
	calls := 0
	err = cleanupHostArgumentTransactionStoreEntryAt(dir, file, filepath.Base(path), func(gotDir *os.File, name string) error {
		calls++
		if gotDir != dir || name != filepath.Base(path) {
			t.Fatalf("unlink args = (%p, %q), want (%p, %q)", gotDir, name, dir, filepath.Base(path))
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatalf("cleanup error=%v, want injected unlink failure", err)
	}
	if calls != 1 {
		t.Fatalf("unlink calls=%d, want 1", calls)
	}
	if _, statErr := file.Stat(); !errors.Is(statErr, os.ErrClosed) {
		t.Fatalf("staging handle stat error=%v, want os.ErrClosed", statErr)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("injected unlink should leave staging path for recovery inspection: %v", statErr)
	}
}
