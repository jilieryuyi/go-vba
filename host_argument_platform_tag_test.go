//go:build linux 
package govba

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Source: host_argument_transaction_mutation_batch_recovery_gate_unix_test.go
package govba

func TestRecoveryLeaseGateRejectsSymlinkWithoutTouchingTarget(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "lease-gate-symlink")
	target := filepath.Join(t.TempDir(), "external-target")
	const sentinel = "do not lock or modify this target"
	if err := os.WriteFile(target, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	gatePath := store.gatePath(request)
	if err := os.Symlink(target, gatePath); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if lease, err := store.Acquire(context.Background(), request); err == nil || lease != nil {
		t.Fatalf("Acquire through symlink gate=(%v,%v); want rejection", lease, err)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != sentinel {
		t.Fatalf("symlink target changed: data=%q err=%v", data, err)
	}
	info, err := os.Lstat(gatePath)
	if err != nil {
		t.Fatalf("gate symlink disappeared: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("gate entry was replaced: mode=%v", info.Mode())
	}
}
