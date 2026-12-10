package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestWALRegistryResolvesUnknownFromVerifiedCommitEvidenceAndReplays(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "verified-commit.wal")
	request := newCoordinatorTestRequest(t, "registry-verified-commit")
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{
		newBatchMutation(1, "old", "new"),
	})
	if err != nil {
		t.Fatal(err)
	}
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, created, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil || !created {
		t.Fatalf("reserve created=%v err=%v", created, err)
	}
	if _, err := registry.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, 12); err != nil {
		t.Fatal(err)
	}
	unknown, err := registry.CompareAndTransitionWithFencingEpoch(
		request.DomainIdentity,
		request.OperationID,
		request.Fingerprint,
		HostArgumentTransactionResolutionPrepared,
		HostArgumentTransactionResolutionUnknown,
		"",
		12,
	)
	if err != nil || unknown.State != HostArgumentTransactionResolutionUnknown {
		t.Fatalf("Unknown=(%+v,%v)", unknown, err)
	}
	evidence := HostArgumentTransactionCommitEvidence{
		DomainIdentity:       request.DomainIdentity,
		OperationID:          string(request.OperationID),
		Fingerprint:          request.Fingerprint,
		ManifestDigest:       manifest.MutationDigest,
		RecoveryFencingEpoch: 12,
		Outcome:              HostArgumentTransactionCommitOutcomeCommitted,
		Authority:            "host-commit-log",
		Reference:            "commit/1200",
		ResultToken:          "stable-result",
	}
	verifier := commitEvidenceVerifierFunc(func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutationBatchManifest, HostArgumentTransactionCommitEvidence) error {
		return nil
	})
	committed, err := registry.ResolveUnknownHostArgumentTransactionAsCommittedWithEvidence(ctx, verifier, request, manifest, evidence)
	if err != nil {
		t.Fatal(err)
	}
	if committed.State != HostArgumentTransactionResolutionCommitted ||
		!committed.CommitDecisionRecorded ||
		committed.ResultToken != evidence.ResultToken ||
		committed.CommitEvidenceAuthority != evidence.Authority ||
		committed.CommitEvidenceReference != evidence.Reference ||
		committed.CommitEvidenceManifestDigest != evidence.ManifestDigest ||
		committed.CommitEvidenceFencingEpoch != 12 {
		t.Fatalf("committed resolution lost evidence binding: %+v", committed)
	}
	if err := registry.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := reopened.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil || got != committed {
		t.Fatalf("replayed=%+v err=%v want=%+v", got, err, committed)
	}
}

func TestWALRegistryCommitEvidenceRejectsStaleEpochAndNonCommittedOutcome(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "verified-commit-guards.wal")
	request := newCoordinatorTestRequest(t, "registry-verified-commit-guards")
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{
		newBatchMutation(1, "old", "new"),
	})
	if err != nil {
		t.Fatal(err)
	}
	registry, err := OpenWALHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.Close()
	if _, _, err := registry.Reserve(request.DomainIdentity, request.OperationID, request.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.AdvanceFencingEpoch(request.DomainIdentity, request.OperationID, request.Fingerprint, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransitionWithFencingEpoch(
		request.DomainIdentity,
		request.OperationID,
		request.Fingerprint,
		HostArgumentTransactionResolutionPrepared,
		HostArgumentTransactionResolutionUnknown,
		"",
		3,
	); err != nil {
		t.Fatal(err)
	}
	verifier := commitEvidenceVerifierFunc(func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutationBatchManifest, HostArgumentTransactionCommitEvidence) error {
		return nil
	})
	evidence := HostArgumentTransactionCommitEvidence{
		DomainIdentity:       request.DomainIdentity,
		OperationID:          string(request.OperationID),
		Fingerprint:          request.Fingerprint,
		ManifestDigest:       manifest.MutationDigest,
		RecoveryFencingEpoch: 2,
		Outcome:              HostArgumentTransactionCommitOutcomeCommitted,
		Authority:            "host",
		Reference:            "commit/stale",
	}
	if _, err := registry.ResolveUnknownHostArgumentTransactionAsCommittedWithEvidence(ctx, verifier, request, manifest, evidence); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptStaleEpoch) {
		t.Fatalf("stale epoch error=%v", err)
	}
	evidence.RecoveryFencingEpoch = 3
	evidence.Outcome = HostArgumentTransactionCommitOutcomeIndeterminate
	if _, err := registry.ResolveUnknownHostArgumentTransactionAsCommittedWithEvidence(ctx, verifier, request, manifest, evidence); !errors.Is(err, ErrInvalidHostArgumentTransactionState) {
		t.Fatalf("indeterminate evidence error=%v", err)
	}
	got, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil || got.State != HostArgumentTransactionResolutionUnknown {
		t.Fatalf("guards mutated state: %+v err=%v", got, err)
	}
}
