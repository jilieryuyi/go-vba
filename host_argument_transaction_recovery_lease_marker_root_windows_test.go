//go:build windows

package govba

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsRecoveryLeaseMarkerRootPublishReadRemove(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const tempName = ".recovery-lease-test.tmp"
	const finalName = "marker.json"
	want := []byte(`{"version":2,"epoch":7}`)
	if err := publishRecoveryLeaseMarkerAtRoot(root, identity, tempName, finalName, want); err != nil {
		t.Fatal(err)
	}
	got, err := readRecoveryLeaseMarkerAtRoot(root, identity, finalName)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("marker=%q want=%q", got, want)
	}
	if _, err := os.Lstat(filepath.Join(root, tempName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary marker name remains: %v", err)
	}
	if err := removeRecoveryEntryAtRoot(root, identity, finalName); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, finalName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker remains after relative removal: %v", err)
	}
}

func TestWindowsRecoveryLeaseMarkerRootRejectsCollision(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const tempName = ".recovery-lease-collision.tmp"
	const finalName = "marker.json"
	existing := []byte("existing-owner")
	if err := os.WriteFile(filepath.Join(root, finalName), existing, 0600); err != nil {
		t.Fatal(err)
	}
	err = publishRecoveryLeaseMarkerAtRoot(root, identity, tempName, finalName, []byte("new-owner"))
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("publish error=%v, want os.ErrExist", err)
	}
	got, err := os.ReadFile(filepath.Join(root, finalName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, existing) {
		t.Fatalf("existing owner marker overwritten: %q", got)
	}
	if _, err := os.Lstat(filepath.Join(root, tempName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary marker name remains after collision: %v", err)
	}
}

func TestWindowsRecoveryLeaseMarkerRootRejectsReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	identity, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(root, filepath.Join(parent, "old-root")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := readRecoveryLeaseMarkerAtRoot(root, identity, "marker.json"); err == nil {
		t.Fatal("marker reader accepted a replacement root")
	}
	if err := removeRecoveryEntryAtRoot(root, identity, "marker.json"); err == nil {
		t.Fatal("marker remover accepted a replacement root")
	}
	if err := publishRecoveryLeaseMarkerAtRoot(root, identity, ".temp.tmp", "marker.json", []byte("x")); err == nil {
		t.Fatal("marker publisher accepted a replacement root")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("replacement root was modified: %v", entries)
	}
}
