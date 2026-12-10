package govba

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const (
	batchReceiptWALCrashRootEnv  = "GOVBA_BATCH_RECEIPT_WAL_CRASH_ROOT"
	batchReceiptWALCrashChildEnv = "GOVBA_BATCH_RECEIPT_WAL_CRASH_CHILD"
)

// TestAppliedReceiptSurvivesProcessExitBeforeWALCommitDecision exercises the
// expected cross-store window: the Host mutation receipt is durably Applied,
// while the operation WAL still records Prepared because the worker exited
// before recording its commit decision.
func TestAppliedReceiptSurvivesProcessExitBeforeWALCommitDecision(t *testing.T) {
	const operationName = "applied-receipt-before-wal-decision"
	const epoch = uint64(23)
	root := t.TempDir()
	walPath := filepath.Join(root, "operations.wal")
	receiptRoot := filepath.Join(root, "receipts")

	request := newCoordinatorTestRequest(t, operationName)
	mutations := []HostArgumentTransactionMutation{
		newBatchMutation(1, "old-value", "new-value"),
	}
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, mutations)
	if err != nil {
		t.Fatal(err)
	}

	if os.Getenv(batchReceiptWALCrashChildEnv) == "1" {
		childRoot := os.Getenv(batchReceiptWALCrashRootEnv)
		if childRoot == "" {
			os.Exit(81)
		}
		childRequest := newCoordinatorTestRequest(t, operationName)
		store, err := OpenFileHostArgumentTransactionMutationReceiptStore(childRoot)
		if err != nil {
			os.Exit(82)
		}
		observed := *mutations[0].ExpectedBefore
		applying := HostArgumentTransactionMutationReceipt{
			DomainIdentity: childRequest.DomainIdentity,
			OperationID: string(childRequest.OperationID),
			Fingerprint: childRequest.Fingerprint,
			Sequence: 1,
			RecoveryFencingEpoch: epoch,
			State: HostArgumentTransactionMutationReceiptApplying,
			ObservedState: &observed,
		}
		if err := store.Save(context.Background(), childRequest, applying); err != nil {
			os.Exit(83)
		}
		applied := applying
		applied.State = HostArgumentTransactionMutationReceiptApplied
		if err := store.Save(context.Background(), childRequest, applied); err != nil {
			os.Exit(84)
		}
		// The worker dies after the per-mutation receipt is durable but before
		// it can advance the operation WAL's commit decision.
		os.Exit(73)
	}

	registry, err := OpenWALHostArgumentTransactionOperationRegistry(walPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, created, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil || !created {
		t.Fatalf("reserve created=%v err=%v", created, err)
	}
	if _, err := registry.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, epoch); err != nil {
		t.Fatal(err)
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestAppliedReceiptSurvivesProcessExitBeforeWALCommitDecision$")
	cmd.Env = append(os.Environ(),
		batchReceiptWALCrashChildEnv+"=1",
		batchReceiptWALCrashRootEnv+"="+receiptRoot,
	)
	if err := cmd.Run(); err == nil {
		t.Fatal("child exited successfully; want deliberate exit 73")
	} else if exitErr, ok := err.(*exec.ExitError); !ok || exitErr.ExitCode() != 73 {
		t.Fatalf("child exit=%v; want deliberate exit 73", err)
	}

	reopenedRegistry, err := OpenWALHostArgumentTransactionOperationRegistry(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reopenedRegistry.Close()
	reopenedReceipts, err := OpenFileHostArgumentTransactionMutationReceiptStore(receiptRoot)
	if err != nil {
		t.Fatal(err)
	}
	reopenedManifests, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifests"))
	if err != nil {
		t.Fatal(err)
	}
	if err := reopenedManifests.SaveBatchManifest(context.Background(), request, manifest); err != nil {
		t.Fatal(err)
	}

	audit, err := AuditHostArgumentTransactionMutationBatch(
		context.Background(), reopenedRegistry, reopenedManifests, reopenedReceipts, request,
	)
	if err != nil {
		t.Fatalf("audit durable Applied receipt with Prepared WAL: %v", err)
	}
	if audit.Status != HostArgumentTransactionMutationBatchAuditConsistent ||
		audit.Resolution.State != HostArgumentTransactionResolutionPrepared ||
		audit.Progress.Status != HostArgumentTransactionMutationBatchApplied ||
		audit.Progress.Applied != 1 || audit.Progress.Missing != 0 ||
		audit.RecoveryFencingEpoch != epoch {
		t.Fatalf("cross-store audit=%+v; want Prepared WAL plus one Applied receipt at epoch %d", audit, epoch)
	}

	// The recovered coordinator can now record the decision from durable
	// progress. This step does not invoke the Host adapter or replay the
	// already-receipted mutation.
	decided, err := reopenedRegistry.CompareAndTransitionWithFencingEpoch(
		request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared,
		HostArgumentTransactionResolutionCommitDecided,
		"", epoch,
	)
	if err != nil {
		t.Fatalf("record commit decision after receipt recovery: %v", err)
	}
	committed, err := reopenedRegistry.CompareAndTransitionWithFencingEpoch(
		request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionCommitDecided,
		HostArgumentTransactionResolutionCommitted,
		"recovered-from-applied-receipt", epoch,
	)
	if err != nil {
		t.Fatalf("finish commit after receipt recovery: %v", err)
	}
	if decided.State != HostArgumentTransactionResolutionCommitDecided ||
		committed.State != HostArgumentTransactionResolutionCommitted {
		t.Fatalf("recovered transitions: decided=%+v committed=%+v", decided, committed)
	}

	finalAudit, err := AuditHostArgumentTransactionMutationBatch(
		context.Background(), reopenedRegistry, reopenedManifests, reopenedReceipts, request,
	)
	if err != nil {
		t.Fatalf("final cross-store audit: %v", err)
	}
	if finalAudit.Status != HostArgumentTransactionMutationBatchAuditConsistent ||
		finalAudit.Resolution.State != HostArgumentTransactionResolutionCommitted ||
		finalAudit.Progress.Applied != 1 {
		t.Fatalf("final audit=%+v; want Committed WAL and durable Applied receipt", finalAudit)
	}

	prefix, err := reopenedReceipts.journalPrefix(request, 1)
	if err != nil {
		t.Fatal(err)
	}
	versions, err := reopenedReceipts.versions(prefix)
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 2 || versions[0] != 1 || versions[1] != 2 {
		t.Fatalf("receipt journal versions=%v; want exactly [1 2]", versions)
	}
}
