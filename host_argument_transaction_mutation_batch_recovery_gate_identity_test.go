package govba

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryGateIdentityRejectsPathReplacement(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "operation.recovery-gate")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.Write([]byte("original gate")); err != nil {
		t.Fatal(err)
	}
	if err := file.Sync(); err != nil {
		t.Fatal(err)
	}

	moved := path + ".held"
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("replacement gate"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := validateHostArgumentTransactionMutationBatchRecoveryGateIdentity(path, file); err == nil {
		t.Fatal("identity validation accepted a replaced gate path")
	}
	original, err := os.ReadFile(moved)
	if err != nil || string(original) != "original gate" {
		t.Fatalf("held original gate changed: %q err=%v", original, err)
	}
	replacement, err := os.ReadFile(path)
	if err != nil || string(replacement) != "replacement gate" {
		t.Fatalf("replacement gate changed: %q err=%v", replacement, err)
	}
}

func TestRecoveryGateIdentityAcceptsUnchangedPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "operation.recovery-gate")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := validateHostArgumentTransactionMutationBatchRecoveryGateIdentity(path, file); err != nil {
		t.Fatalf("unchanged gate identity rejected: %v", err)
	}
}


func TestRecoveryGateIdentityRejectsRootRelativeEntryReplacement(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	locked, err := openHostArgumentTransactionMutationBatchRecoveryGateAtRoot(root, identity, "operation.gate")
	if err != nil { t.Fatal(err) }
	defer locked.Close()
	if err := os.Rename(filepath.Join(root, "operation.gate"), filepath.Join(root, "old.gate")); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(root, "operation.gate"), []byte("replacement"), 0600); err != nil { t.Fatal(err) }
	if err := validateHostArgumentTransactionMutationBatchRecoveryGateIdentityAtRoot(root, identity, "operation.gate", locked); err == nil {
		t.Fatal("identity validation accepted a replacement gate inode")
	}
}
