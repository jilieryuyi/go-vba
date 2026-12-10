package govba

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryGateRootOpenerRejectsReplacementRoot(t *testing.T) {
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
	if _, err := acquireHostArgumentTransactionMutationBatchRecoveryGateAtRoot(context.Background(), root, identity, "operation.gate"); err == nil {
		t.Fatal("gate opener accepted replacement root")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("replacement root modified: %v", entries)
	}
}

func TestRecoveryGateRootOpenerCreatesRegularGate(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	file, err := openHostArgumentTransactionMutationBatchRecoveryGateAtRoot(root, identity, "operation.gate")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("gate mode=%v, want regular file", info.Mode())
	}
}
