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
	commitEvidenceSyncCrashRootEnv  = "GOVBA_COMMIT_EVIDENCE_SYNC_CRASH_ROOT"
	commitEvidenceSyncCrashChildEnv = "GOVBA_COMMIT_EVIDENCE_SYNC_CRASH_CHILD"
)

func TestCommitEvidenceSyncFailureProcessExitResolvesUnknownAfterReopen(t *testing.T) {
	const operationName = "commit-evidence-sync-failure-process-exit"
	const epoch = uint64(17)
	root := t.TempDir()
	evidenceRoot := filepath.Join(root, "evidence")
	walPath := filepath.Join(root, "operations.wal")

	if os.Getenv(commitEvidenceSyncCrashChildEnv) == "1" {
		childRoot := os.Getenv(commitEvidenceSyncCrashRootEnv)
		if childRoot == "" {
			os.Exit(81)
		}
		request := newCoordinatorTestRequest(t, operationName)
		manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{
			newBatchMutation(1, "before", "after"),
		})
		if err != nil {
			os.Exit(82)
		}
		evidence := HostArgumentTransactionCommitEvidence{
			DomainIdentity:       request.DomainIdentity,
			OperationID:          string(request.OperationID),
			Fingerprint:          request.Fingerprint,
			ManifestDigest:       manifest.MutationDigest,
			RecoveryFencingEpoch: epoch,
			Outcome:              HostArgumentTransactionCommitOutcomeCommitted,
			Authority:            "host-primary",
			Reference:            "commit-log/process-exit-17",
			ResultToken:          "stable-result-process-exit-17",
		}
		store, err := OpenFileHostArgumentTransactionCommitEvidenceStore(childRoot)
		if err != nil {
			os.Exit(83)
		}
		injected := errors.New("injected commit evidence directory sync failure")
		store.syncDirectory = func(string) error { return injected }
		if err := store.SaveHostArgumentTransactionCommitEvidence(context.Background(), request, manifest, evidence); !errors.Is(err, injected) {
			os.Exit(84)
		}
		// The immutable evidence link has been published. Terminate before
		// retrying the directory sync, as a worker crash would.
		os.Exit(73)
	}

	request := newCoordinatorTestRequest(t, operationName)
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{
		newBatchMutation(1, "before", "after"),
	})
	if err != nil {
		t.Fatal(err)
	}
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(walPath)
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	defer func() {
		if !closed {
			if err := registry.Close(); err != nil {
				t.Errorf("close WAL registry: %v", err)
			}
		}
	}()
	if _, created, err := request.Reserve(registry); err != nil || !created {
		t.Fatalf("reserve created=%v err=%v", created, err)
	}
	if _, err := registry.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, epoch); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransitionWithFencingEpoch(
		request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionUnknown, "", epoch,
	); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestCommitEvidenceSyncFailureProcessExitResolvesUnknownAfterReopen$")
	cmd.Env = append(os.Environ(),
		commitEvidenceSyncCrashChildEnv+"=1",
		commitEvidenceSyncCrashRootEnv+"="+evidenceRoot,
	)
	if err := cmd.Run(); err == nil {
		t.Fatal("child exited successfully; want deliberate exit 73")
	} else if exitErr, ok := err.(*exec.ExitError); !ok || exitErr.ExitCode() != 73 {
		t.Fatalf("child exit=%v; want deliberate exit 73", err)
	}

	// A new store instance must discover the immutable Host evidence even
	// though the publishing process returned a sync error and terminated.
	reopenedEvidence, err := OpenFileHostArgumentTransactionCommitEvidenceStore(evidenceRoot)
	if err != nil {
		t.Fatal(err)
	}
	evidence, err := reopenedEvidence.LoadHostArgumentTransactionCommitEvidence(context.Background(), request, manifest, epoch)
	if err != nil {
		t.Fatalf("load commit evidence after worker exit: %v", err)
	}
	if evidence.Outcome != HostArgumentTransactionCommitOutcomeCommitted ||
		evidence.ResultToken != "stable-result-process-exit-17" ||
		evidence.Reference != "commit-log/process-exit-17" {
		t.Fatalf("reopened evidence=%+v; unexpected Host commit evidence", evidence)
	}

	verifyCalls := 0
	verifier := commitEvidenceVerifierFunc(func(
		_ context.Context,
		gotRequest HostArgumentTransactionOperationRequest,
		gotManifest HostArgumentTransactionMutationBatchManifest,
		gotEvidence HostArgumentTransactionCommitEvidence,
	) error {
		verifyCalls++
		if gotRequest.DomainIdentity != request.DomainIdentity || gotRequest.OperationID != request.OperationID ||
			gotRequest.Fingerprint != request.Fingerprint || gotManifest.MutationDigest != manifest.MutationDigest || gotEvidence != evidence {
			t.Errorf("verifier received mismatched evidence binding")
		}
		return nil
	})
	committed, err := registry.ResolveUnknownHostArgumentTransactionAsCommittedWithEvidence(
		context.Background(), verifier, request, manifest, evidence,
	)
	if err != nil {
		t.Fatalf("resolve Unknown from reopened Host evidence: %v", err)
	}
	if committed.State != HostArgumentTransactionResolutionCommitted ||
		!committed.CommitDecisionRecorded ||
		committed.ResultToken != evidence.ResultToken ||
		committed.CommitEvidenceReference != evidence.Reference ||
		committed.CommitEvidenceFencingEpoch != epoch {
		t.Fatalf("committed resolution=%+v; evidence binding was not retained", committed)
	}
	if verifyCalls != 1 {
		t.Fatalf("Host evidence verification calls=%d; want exactly 1", verifyCalls)
	}

	// Repeating reconciliation must not append another logical commit or
	// invoke the Host verifier again: the terminal WAL state wins.
	again, err := registry.ResolveUnknownHostArgumentTransactionAsCommittedWithEvidence(
		context.Background(), verifier, request, manifest, evidence,
	)
	if !errors.Is(err, ErrHostArgumentTransactionStateConflict) {
		t.Fatalf("second evidence resolution error=%v; want terminal-state conflict", err)
	}
	if again != committed {
		t.Fatalf("second resolution=%+v; want unchanged committed state %+v", again, committed)
	}
	if verifyCalls != 2 {
		t.Fatalf("second attempt verifier calls=%d; want verification before terminal-state check", verifyCalls)
	}

	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}
	closed = true
	replayed, err := OpenWALHostArgumentTransactionOperationRegistry(walPath)
	if err != nil {
		t.Fatalf("reopen WAL after evidence resolution: %v", err)
	}
	defer replayed.Close()
	got, err := replayed.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if got != committed {
		t.Fatalf("replayed resolution=%+v; want %+v", got, committed)
	}
}
