package govba

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryLeaseMarkerPublishIsAtomicNoReplace(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	const tempName = ".marker-private.tmp"
	const finalName = "marker.json"
	want := []byte(`{"version":2,"token":"first"}`)
	if err := publishRecoveryLeaseMarkerAtRoot(root, identity, tempName, finalName, want); err != nil {
		t.Fatal(err)
	}
	got, err := readRecoveryLeaseMarkerAtRoot(root, identity, finalName)
	if err != nil { t.Fatal(err) }
	if string(got) != string(want) { t.Fatalf("marker=%q want=%q", got, want) }
	if _, err := os.Lstat(filepath.Join(root, tempName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary name remains after publication: %v", err)
	}
}

func TestRecoveryLeaseMarkerPublishNeverReplacesOwner(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	const tempName = ".marker-private.tmp"
	const finalName = "marker.json"
	owner := []byte("existing-owner")
	if err := os.WriteFile(filepath.Join(root, finalName), owner, 0600); err != nil { t.Fatal(err) }
	err = publishRecoveryLeaseMarkerAtRoot(root, identity, tempName, finalName, []byte("contender"))
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("publish error=%v, want os.ErrExist", err)
	}
	got, err := os.ReadFile(filepath.Join(root, finalName))
	if err != nil || string(got) != string(owner) {
		t.Fatalf("existing owner changed: %q err=%v", got, err)
	}
	if _, err := os.Lstat(filepath.Join(root, tempName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed publication left temp name: %v", err)
	}
}

func TestRecoveryLeaseMarkerPublishRejectsReplacementRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	identity, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	old := filepath.Join(parent, "old-root")
	if err := os.Rename(root, old); err != nil { t.Fatal(err) }
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	err = publishRecoveryLeaseMarkerAtRoot(root, identity, ".private.tmp", "marker.json", []byte("record"))
	if err == nil { t.Fatal("publisher accepted replacement root") }
	entries, err := os.ReadDir(root)
	if err != nil { t.Fatal(err) }
	if len(entries) != 0 { t.Fatalf("replacement root modified: %v", entries) }
}
