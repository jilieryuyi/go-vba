//go:build windows

package govba

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsRecoveryGateLockFileExAcquisitionAndRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "operation.recovery-gate")
	first, err := openHostArgumentTransactionMutationBatchRecoveryGateFile(path)
	if err != nil {
		t.Fatalf("open first gate handle: %v", err)
	}
	second, err := openHostArgumentTransactionMutationBatchRecoveryGateFile(path)
	if err != nil {
		_ = first.Close()
		t.Fatalf("open second gate handle: %v", err)
	}
	defer second.Close()

	locked, err := tryLockHostArgumentTransactionMutationBatchRecoveryGate(first)
	if err != nil || !locked {
		t.Fatalf("first LockFileEx=(%v,%v), want (true,nil)", locked, err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close first gate handle: %v", err)
	}
	locked, err = tryLockHostArgumentTransactionMutationBatchRecoveryGate(second)
	if err != nil || !locked {
		t.Fatalf("LockFileEx after first handle close=(%v,%v), want (true,nil)", locked, err)
	}
}

func TestWindowsRecoveryGateOpenRejectsReparsePoint(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "windows-gate-reparse")
	target := filepath.Join(t.TempDir(), "outside-lock")
	const sentinel = "external target must remain unchanged"
	if err := os.WriteFile(target, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	gatePath := store.gatePath(request)
	if err := os.Symlink(target, gatePath); err != nil {
		t.Skipf("Windows symlink privilege or Developer Mode unavailable: %v", err)
	}
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire accepted a recovery gate reparse point")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != sentinel {
		t.Fatalf("reparse target changed: %q err=%v", got, err)
	}
	info, err := os.Lstat(gatePath)
	if err != nil {
		t.Fatalf("reparse entry disappeared: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("reparse entry was replaced: mode=%v", info.Mode())
	}
}

func TestWindowsRecoveryGateHandlePreventsRenameUntilClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stable.recovery-gate")
	file, err := openHostArgumentTransactionMutationBatchRecoveryGateFile(path)
	if err != nil { t.Fatal(err) }
	renamed := path + ".renamed"
	if err := os.Rename(path, renamed); err == nil {
		_ = file.Close()
		t.Fatal("renamed gate while a non-delete-sharing handle was open")
	}
	if err := file.Close(); err != nil { t.Fatal(err) }
	if err := os.Rename(path, renamed); err != nil {
		t.Fatalf("rename gate after handle close: %v", err)
	}
}


func TestWindowsRecoveryGateRootRelativeOpenAndIdentity(t *testing.T) {
	root := filepath.Join(t.TempDir(), "lease-root")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	expected, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	name := "operation.recovery-gate"
	gate, err := openHostArgumentTransactionMutationBatchRecoveryGateAtRoot(root, expected, name)
	if err != nil {
		t.Fatalf("open root-relative gate: %v", err)
	}
	defer gate.Close()

	locked, err := tryLockHostArgumentTransactionMutationBatchRecoveryGate(gate)
	if err != nil || !locked {
		t.Fatalf("LockFileEx on root-relative gate=(%v,%v), want (true,nil)", locked, err)
	}
	if err := validateHostArgumentTransactionMutationBatchRecoveryGateIdentityAtRoot(root, expected, name, gate); err != nil {
		t.Fatalf("validate root-relative gate identity: %v", err)
	}
	info, err := os.Lstat(filepath.Join(root, name))
	if err != nil {
		t.Fatalf("stat root-relative gate entry: %v", err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("root-relative gate mode=%v, want regular file", info.Mode())
	}
}

func TestWindowsRecoveryGateRootRelativeOpenRejectsReparsePoint(t *testing.T) {
	root := t.TempDir()
	expected, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "outside-gate")
	const sentinel = "do not modify"
	if err := os.WriteFile(target, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	name := "reparse.recovery-gate"
	if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
		t.Skipf("Windows symlink privilege or Developer Mode unavailable: %v", err)
	}
	if _, err := openHostArgumentTransactionMutationBatchRecoveryGateAtRoot(root, expected, name); err == nil {
		t.Fatal("root-relative gate open accepted a reparse point")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != sentinel {
		t.Fatalf("reparse target changed: data=%q err=%v", got, err)
	}
}
