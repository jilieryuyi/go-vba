package govba

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryEpochReadUsesOpenedRootAndRejectsSymlink(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "leases")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = "operation.recovery-epoch"
	if err := os.WriteFile(filepath.Join(root, name), []byte{0, 0, 0, 0, 0, 0, 0, 7}, 0600); err != nil {
		t.Fatal(err)
	}
	data, err := readRecoveryEpochFileAtRecoveryRoot(root, info, name)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 8 || data[7] != 7 {
		t.Fatalf("unexpected epoch bytes: %v", data)
	}

	if err := os.Remove(filepath.Join(root, name)); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(parent, "outside-epoch")
	if err := os.WriteFile(target, []byte{0, 0, 0, 0, 0, 0, 0, 9}, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := readRecoveryEpochFileAtRecoveryRoot(root, info, name); err == nil {
		t.Fatal("epoch reader followed a symlink")
	}
}

func TestRecoveryEpochReadRejectsReplacementRootIdentity(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "leases")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(parent, "leases-original")
	if err := os.Rename(root, original); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := readRecoveryEpochFileAtRecoveryRoot(root, info, "missing.recovery-epoch"); err == nil {
		t.Fatal("epoch reader accepted a replacement root identity")
	}
}
