//go:build linux

package govba

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestStagingWriterMarkerRemovalRejectsSymlinkMarker(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "foreign-marker")
	foreign := []byte("foreign marker")
	if err := os.WriteFile(target, foreign, 0600); err != nil {
		t.Fatal(err)
	}
	markerName := ".govba-staging.writer-lock"
	if err := os.Symlink(target, filepath.Join(root, markerName)); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := removeHostArgumentTransactionStagingMarkerAtRoot(root, markerName, rootInfo, foreign); err == nil {
		t.Fatal("marker cleanup followed a symlink")
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != string(foreign) {
		t.Fatalf("foreign marker target changed: %q, %v", got, err)
	}
	if _, err := os.Lstat(filepath.Join(root, markerName)); err != nil {
		t.Fatalf("symlink marker was unexpectedly removed: %v", err)
	}
	if !errors.Is(err, os.ErrNotExist) && err == nil {
		t.Fatal("unexpected marker state")
	}
}
