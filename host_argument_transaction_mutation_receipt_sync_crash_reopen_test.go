package govba

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const (
	receiptSyncCrashRootEnv  = "GOVBA_RECEIPT_SYNC_CRASH_ROOT"
	receiptSyncCrashChildEnv = "GOVBA_RECEIPT_SYNC_CRASH_CHILD"
)

// TestReceiptPublicationSyncFailureProcessExitReopenRetry models the
// ambiguous boundary where a receipt frame is linked into the journal but
// directory synchronization fails and the worker terminates immediately.
// The parent then recovers using a fresh process/store handle.
func TestReceiptPublicationSyncFailureProcessExitReopenRetry(t *testing.T) {
	if os.Getenv(receiptSyncCrashChildEnv) == "1" {
		root := os.Getenv(receiptSyncCrashRootEnv)
		if root == "" {
			os.Exit(81)
		}
		request := newCoordinatorTestRequest(t, "receipt-sync-failure-process-exit")
		store, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
		if err != nil {
			os.Exit(82)
		}
		before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
		if err != nil {
			os.Exit(83)
		}
		receipt := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
		injected := errors.New("injected directory sync failure before worker exit")
		store.syncDirectory = func(string) error { return injected }
		err = store.Save(context.Background(), request, receipt)
		if !errors.Is(err, injected) {
			os.Exit(84)
		}
		// Deliberately do not close or retry: simulate process death immediately
		// after publication returned an ambiguous durability error.
		os.Exit(73)
	}

	root := filepath.Join(t.TempDir(), "receipts")
	cmd := exec.Command(os.Args[0], "-test.run=^TestReceiptPublicationSyncFailureProcessExitReopenRetry$")
	cmd.Env = append(os.Environ(),
		receiptSyncCrashChildEnv+"=1",
		receiptSyncCrashRootEnv+"="+root,
	)
	if err := cmd.Run(); err == nil {
		t.Fatal("child exited successfully; want deliberate crash exit 73")
	} else if exitErr, ok := err.(*exec.ExitError); !ok || exitErr.ExitCode() != 73 {
		t.Fatalf("child exit=%v; want deliberate exit 73", err)
	}

	ctx := context.Background()
	request := newCoordinatorTestRequest(t, "receipt-sync-failure-process-exit")
	reopened, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil {
		t.Fatalf("reopen receipt journal after worker exit: %v", err)
	}
	got, err := reopened.Load(ctx, request, 1)
	if err != nil {
		t.Fatalf("load published receipt after worker exit: %v", err)
	}
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil {
		t.Fatal(err)
	}
	want := newFileReceiptForTest(t, request, HostArgumentTransactionMutationReceiptApplying, before)
	if !sameHostArgumentTransactionMutationReceipt(got, want) {
		t.Fatalf("reopened receipt=%+v; want exactly the published Applying receipt %+v", got, want)
	}

	// A fresh handle must recognize the already-published frame and only
	// complete the directory-sync step; it must not append a duplicate.
	syncCalls := 0
	reopened.syncDirectory = func(string) error {
		syncCalls++
		return nil
	}
	if err := reopened.Save(ctx, request, want); err != nil {
		t.Fatalf("idempotent retry after process exit: %v", err)
	}
	if syncCalls != 1 {
		t.Fatalf("directory sync calls=%d; want exactly one retry sync", syncCalls)
	}

	prefix, err := reopened.journalPrefix(request, 1)
	if err != nil {
		t.Fatal(err)
	}
	versions, err := reopened.versions(prefix)
	if err != nil {
		t.Fatalf("inspect recovered journal versions: %v", err)
	}
	if len(versions) != 1 || versions[0] != 1 {
		t.Fatalf("recovered journal versions=%v; want exactly [1]", versions)
	}

	finalStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(root)
	if err != nil {
		t.Fatal(err)
	}
	final, err := finalStore.Load(ctx, request, 1)
	if err != nil {
		t.Fatalf("final independent reopen: %v", err)
	}
	if !sameHostArgumentTransactionMutationReceipt(final, want) {
		t.Fatalf("final receipt=%+v; want %+v", final, want)
	}
}
