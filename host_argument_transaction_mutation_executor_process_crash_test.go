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
	applyingCrashRootEnv = "GOVBA_APPLYING_CRASH_ROOT"
	applyingCrashHostEnv = "GOVBA_APPLYING_CRASH_HOST"
	applyingCrashChildEnv = "GOVBA_APPLYING_CRASH_CHILD"
)

type processBackedMutationAdapter struct {
	hostPath string
	applyCalls int
}

func (a *processBackedMutationAdapter) ObserveMutation(_ context.Context, _ HostArgumentTransactionOperationRequest, _ HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	value, err := os.ReadFile(a.hostPath)
	if err != nil {
		return HostArgumentTransactionStateCondition{}, err
	}
	return NewHostArgumentTransactionStateCondition(true, value)
}

func (a *processBackedMutationAdapter) ApplyMutation(_ context.Context, _ HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) error {
	a.applyCalls++
	return errors.New("unexpected ApplyMutation: recovery must recognize the committed Host state")
}

func TestApplyingReceiptProcessCrashAfterHostCommitRecoversWithoutReplay(t *testing.T) {
	const operationName = "applying-receipt-process-crash-after-host-commit"
	root := t.TempDir()
	receiptRoot := filepath.Join(root, "receipts")
	hostPath := filepath.Join(root, "host-state")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	after, err := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	if err != nil { t.Fatal(err) }
	mutation := HostArgumentTransactionMutation{Sequence: 1, ExpectedBefore: &before, ExpectedAfter: &after}
	request := newCoordinatorTestRequest(t, operationName)

	if os.Getenv(applyingCrashChildEnv) == "1" {
		childRoot := os.Getenv(applyingCrashRootEnv)
		childHost := os.Getenv(applyingCrashHostEnv)
		if childRoot == "" || childHost == "" { os.Exit(91) }
		childRequest := newCoordinatorTestRequest(t, operationName)
		childStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(childRoot)
		if err != nil { os.Exit(92) }
		applying := HostArgumentTransactionMutationReceipt{
			DomainIdentity: childRequest.DomainIdentity,
			OperationID: string(childRequest.OperationID),
			Fingerprint: childRequest.Fingerprint,
			Sequence: 1,
			State: HostArgumentTransactionMutationReceiptApplying,
			ObservedState: cloneHostArgumentTransactionStateCondition(&before),
		}
		if err := childStore.Save(context.Background(), childRequest, applying); err != nil { os.Exit(93) }
		// Model a Host transaction that committed successfully. The worker
		// crashes before it can publish the terminal Applied receipt.
		if err := writeAndSyncMutationCrashHostState(childHost, []byte("after")); err != nil { os.Exit(94) }
		os.Exit(73)
	}

	if err := writeAndSyncMutationCrashHostState(hostPath, []byte("before")); err != nil { t.Fatal(err) }
	cmd := exec.Command(os.Args[0], "-test.run=^TestApplyingReceiptProcessCrashAfterHostCommitRecoversWithoutReplay$")
	cmd.Env = append(os.Environ(),
		applyingCrashChildEnv+"=1",
		applyingCrashRootEnv+"="+receiptRoot,
		applyingCrashHostEnv+"="+hostPath,
	)
	if err := cmd.Run(); err == nil {
		t.Fatal("child exited successfully; want deliberate exit 73")
	} else if exitErr, ok := err.(*exec.ExitError); !ok || exitErr.ExitCode() != 73 {
		t.Fatalf("child exit=%v; want deliberate exit 73", err)
	}

	reopened, err := OpenFileHostArgumentTransactionMutationReceiptStore(receiptRoot)
	if err != nil { t.Fatal(err) }
	persisted, err := reopened.Load(context.Background(), request, mutation.Sequence)
	if err != nil { t.Fatal(err) }
	if persisted.State != HostArgumentTransactionMutationReceiptApplying {
		t.Fatalf("receipt after child exit=%+v; want Applying", persisted)
	}

	adapter := &processBackedMutationAdapter{hostPath: hostPath}
	recovered, err := ReconcileHostArgumentTransactionMutation(context.Background(), reopened, request, mutation, adapter)
	if err != nil { t.Fatalf("recover after process crash: %v", err) }
	if recovered.State != HostArgumentTransactionMutationReceiptApplied ||
		recovered.ObservedState == nil || *recovered.ObservedState != after {
		t.Fatalf("recovered receipt=%+v; want Applied with ExpectedAfter observation", recovered)
	}
	if adapter.applyCalls != 0 {
		t.Fatalf("Host Apply calls after recovery=%d; want 0 because child already committed", adapter.applyCalls)
	}
	hostState, err := os.ReadFile(hostPath)
	if err != nil { t.Fatal(err) }
	if string(hostState) != "after" {
		t.Fatalf("Host state=%q; want after", hostState)
	}

	finalStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(receiptRoot)
	if err != nil { t.Fatal(err) }
	final, err := finalStore.Load(context.Background(), request, mutation.Sequence)
	if err != nil { t.Fatal(err) }
	if final.State != HostArgumentTransactionMutationReceiptApplied ||
		final.ObservedState == nil || *final.ObservedState != after {
		t.Fatalf("final reopened receipt=%+v; want durable Applied", final)
	}
}


type retryingProcessBackedMutationAdapter struct {
	hostPath string
	applyCalls int
}

func (a *retryingProcessBackedMutationAdapter) ObserveMutation(_ context.Context, _ HostArgumentTransactionOperationRequest, _ HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
	value, err := os.ReadFile(a.hostPath)
	if err != nil { return HostArgumentTransactionStateCondition{}, err }
	return NewHostArgumentTransactionStateCondition(true, value)
}

func (a *retryingProcessBackedMutationAdapter) ApplyMutation(_ context.Context, _ HostArgumentTransactionOperationRequest, mutation HostArgumentTransactionMutation) error {
	a.applyCalls++
	value, err := os.ReadFile(a.hostPath)
	if err != nil { return err }
	observed, err := NewHostArgumentTransactionStateCondition(true, value)
	if err != nil { return err }
	if observed != *mutation.ExpectedBefore {
		return ErrHostArgumentTransactionMutationReceiptConflict
	}
	return writeAndSyncMutationCrashHostState(a.hostPath, []byte("after"))
}

// This complements the post-commit crash test: after a process exits with an
// Applying receipt, a fresh owner may retry only when fresh Host observation
// still equals ExpectedBefore and the adapter performs compare-and-apply.
func TestApplyingReceiptProcessCrashBeforeHostCommitRetriesFromExpectedBefore(t *testing.T) {
	const operationName = "applying-receipt-process-crash-before-host-commit"
	root := t.TempDir()
	receiptRoot := filepath.Join(root, "receipts")
	hostPath := filepath.Join(root, "host-state")
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	after, err := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	if err != nil { t.Fatal(err) }
	mutation := HostArgumentTransactionMutation{Sequence: 1, ExpectedBefore: &before, ExpectedAfter: &after}
	request := newCoordinatorTestRequest(t, operationName)

	if os.Getenv(applyingCrashChildEnv) == "1" {
		childRoot := os.Getenv(applyingCrashRootEnv)
		childHost := os.Getenv(applyingCrashHostEnv)
		if childRoot == "" || childHost == "" { os.Exit(91) }
		childRequest := newCoordinatorTestRequest(t, operationName)
		childStore, err := OpenFileHostArgumentTransactionMutationReceiptStore(childRoot)
		if err != nil { os.Exit(92) }
		applying := HostArgumentTransactionMutationReceipt{
			DomainIdentity: childRequest.DomainIdentity,
			OperationID: string(childRequest.OperationID),
			Fingerprint: childRequest.Fingerprint,
			Sequence: 1,
			State: HostArgumentTransactionMutationReceiptApplying,
			ObservedState: cloneHostArgumentTransactionStateCondition(&before),
		}
		if err := childStore.Save(context.Background(), childRequest, applying); err != nil { os.Exit(93) }
		// Host remains at ExpectedBefore: the child exited before publishing
		// the mutation. Recovery may retry, but only through compare-and-apply.
		os.Exit(73)
	}

	if err := writeAndSyncMutationCrashHostState(hostPath, []byte("before")); err != nil { t.Fatal(err) }
	cmd := exec.Command(os.Args[0], "-test.run=^TestApplyingReceiptProcessCrashBeforeHostCommitRetriesFromExpectedBefore$")
	cmd.Env = append(os.Environ(),
		applyingCrashChildEnv+"=1",
		applyingCrashRootEnv+"="+receiptRoot,
		applyingCrashHostEnv+"="+hostPath,
	)
	if err := cmd.Run(); err == nil {
		t.Fatal("child exited successfully; want deliberate exit 73")
	} else if exitErr, ok := err.(*exec.ExitError); !ok || exitErr.ExitCode() != 73 {
		t.Fatalf("child exit=%v; want deliberate exit 73", err)
	}

	reopened, err := OpenFileHostArgumentTransactionMutationReceiptStore(receiptRoot)
	if err != nil { t.Fatal(err) }
	persisted, err := reopened.Load(context.Background(), request, mutation.Sequence)
	if err != nil { t.Fatal(err) }
	if persisted.State != HostArgumentTransactionMutationReceiptApplying {
		t.Fatalf("receipt after child exit=%+v; want Applying", persisted)
	}

	adapter := &retryingProcessBackedMutationAdapter{hostPath: hostPath}
	recovered, err := ReconcileHostArgumentTransactionMutation(context.Background(), reopened, request, mutation, adapter)
	if err != nil { t.Fatalf("retry after process crash: %v", err) }
	if recovered.State != HostArgumentTransactionMutationReceiptApplied ||
		recovered.ObservedState == nil || *recovered.ObservedState != after {
		t.Fatalf("recovered receipt=%+v; want Applied at ExpectedAfter", recovered)
	}
	if adapter.applyCalls != 1 {
		t.Fatalf("Host Apply calls=%d; want exactly one conditional retry", adapter.applyCalls)
	}
	hostState, err := os.ReadFile(hostPath)
	if err != nil { t.Fatal(err) }
	if string(hostState) != "after" { t.Fatalf("Host state=%q; want after", hostState) }
}


// writeAndSyncMutationCrashHostState makes the test's Host-side state durable
// before a simulated process exit. The file is created before the crash
// window, so syncing the file is sufficient for this test's replacement model.
func writeAndSyncMutationCrashHostState(path string, value []byte) error {
	if err := os.WriteFile(path, value, 0600); err != nil { return err }
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil { return err }
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}
