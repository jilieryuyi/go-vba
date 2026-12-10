//go:build linux

package govba

import (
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
	info, err := os.Lstat(filepath.Join(root, markerName))
	if err != nil {
		t.Fatalf("symlink marker was unexpectedly removed: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("marker mode = %v, want symlink", info.Mode())
	}
}


func TestStagingWriterMarkerRemovalRejectsNonRegularMarker(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	markerName := ".govba-staging.writer-lock"
	if err := os.Mkdir(filepath.Join(root, markerName), 0700); err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionStagingMarkerAtRoot(root, markerName, rootInfo, nil); err == nil {
		t.Fatal("marker cleanup accepted a directory in place of the marker file")
	}
	if info, err := os.Stat(filepath.Join(root, markerName)); err != nil || !info.IsDir() {
		t.Fatalf("non-regular marker entry changed: info=%v err=%v", info, err)
	}
}


func TestStagingWriterMarkerCreationUsesExpectedRootHandle(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	markerName := ".govba-staging.writer-lock"
	file, err := createHostArgumentTransactionStagingMarkerAtRoot(root, markerName, rootInfo, 0600)
	if err != nil {
		t.Fatalf("create marker relative to verified root: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(root, markerName))
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("created marker mode = %v, want regular file", info.Mode())
	}
}

func TestStagingWriterMarkerCreationRejectsReplacedRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "staging")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	displaced := filepath.Join(parent, "staging-original")
	if err := os.Rename(root, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if file, err := createHostArgumentTransactionStagingMarkerAtRoot(root, ".govba-staging.writer-lock", rootInfo, 0600); err == nil {
		_ = file.Close()
		t.Fatal("marker creation accepted a replacement root identity")
	}
	if _, err := os.Stat(filepath.Join(root, ".govba-staging.writer-lock")); !os.IsNotExist(err) {
		t.Fatalf("replacement root received a marker: %v", err)
	}
}
