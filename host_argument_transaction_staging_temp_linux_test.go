//go:build linux

package govba

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStagingTempCreationRejectsReplacedRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "staging")
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	rootInfo, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	displaced := filepath.Join(parent, "staging-original")
	if err := os.Rename(root, displaced); err != nil { t.Fatal(err) }
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }

	file, name, err := createHostArgumentTransactionStagingTempAtRoot(root, rootInfo)
	if err == nil {
		if file != nil { _ = file.Close() }
		t.Fatalf("temp creation succeeded for replaced root: %q", name)
	}
	entries, err := os.ReadDir(root)
	if err != nil { t.Fatal(err) }
	if len(entries) != 0 { t.Fatalf("replacement root unexpectedly received temp files: %v", entries) }
}

func TestStagingTempCreationUsesPrivateExclusiveFile(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	file, name, err := createHostArgumentTransactionStagingTempAtRoot(root, rootInfo)
	if err != nil { t.Fatal(err) }
	defer file.Close()
	if filepath.Base(name) != name { t.Fatalf("temp name is not a basename: %q", name) }
	info, err := file.Stat()
	if err != nil { t.Fatal(err) }
	if !info.Mode().IsRegular() { t.Fatalf("temp mode = %v, want regular file", info.Mode()) }
	if info.Mode().Perm() != 0600 { t.Fatalf("temp permissions = %o, want 0600", info.Mode().Perm()) }
}
