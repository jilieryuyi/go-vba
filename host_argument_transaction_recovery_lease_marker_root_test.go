package govba

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryLeaseMarkerRootReadAndRemove(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	const name = "marker.json"
	want := []byte(`{"version":2}`)
	if err := os.WriteFile(filepath.Join(root, name), want, 0600); err != nil { t.Fatal(err) }
	got, err := readRecoveryLeaseMarkerAtRoot(root, identity, name)
	if err != nil { t.Fatal(err) }
	if string(got) != string(want) { t.Fatalf("marker=%q want=%q", got, want) }
	if err := removeRecoveryEntryAtRoot(root, identity, name); err != nil { t.Fatal(err) }
	if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
		t.Fatalf("marker remains after relative unlink: %v", err)
	}
}

func TestRecoveryLeaseMarkerRootRejectsSymlinkAndReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	identity, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	target := filepath.Join(parent, "outside")
	if err := os.WriteFile(target, []byte("outside"), 0600); err != nil { t.Fatal(err) }
	if err := os.Symlink(target, filepath.Join(root, "marker.json")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := readRecoveryLeaseMarkerAtRoot(root, identity, "marker.json"); err == nil {
		t.Fatal("marker reader accepted a symlink")
	}
	if err := os.Rename(root, filepath.Join(parent, "old-root")); err != nil { t.Fatal(err) }
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	if _, err := readRecoveryLeaseMarkerAtRoot(root, identity, "marker.json"); err == nil {
		t.Fatal("marker reader accepted a replacement root")
	}
	if err := removeRecoveryEntryAtRoot(root, identity, "marker.json"); err == nil {
		t.Fatal("marker remover accepted a replacement root")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "outside" { t.Fatalf("outside target changed: %q err=%v", got, err) }
}
