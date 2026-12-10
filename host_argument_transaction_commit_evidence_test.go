package govba

import (
	"context"
	"errors"
	"testing"
)

type commitEvidenceVerifierFunc func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutationBatchManifest, HostArgumentTransactionCommitEvidence) error

func (f commitEvidenceVerifierFunc) VerifyHostArgumentTransactionCommitEvidence(
	ctx context.Context,
	request HostArgumentTransactionOperationRequest,
	manifest HostArgumentTransactionMutationBatchManifest,
	evidence HostArgumentTransactionCommitEvidence,
) error {
	return f(ctx, request, manifest, evidence)
}

func TestValidateHostArgumentTransactionCommitEvidenceBindsManifestAndEpoch(t *testing.T) {
	request := newCoordinatorTestRequest(t, "commit-evidence-binding")
	mutations := []HostArgumentTransactionMutation{newBatchMutation(1, "before", "after")}
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, mutations)
	if err != nil {
		t.Fatal(err)
	}
	evidence := HostArgumentTransactionCommitEvidence{
		DomainIdentity:       request.DomainIdentity,
		OperationID:          string(request.OperationID),
		Fingerprint:          request.Fingerprint,
		ManifestDigest:       manifest.MutationDigest,
		RecoveryFencingEpoch: 7,
		Outcome:              HostArgumentTransactionCommitOutcomeCommitted,
		Authority:            "host-db-primary",
		Reference:            "commit-record-42",
		ResultToken:          "result-42",
	}
	if err := ValidateHostArgumentTransactionCommitEvidence(request, manifest, evidence, 7); err != nil {
		t.Fatalf("valid evidence rejected: %v", err)
	}
	if err := ValidateHostArgumentTransactionCommitEvidence(request, manifest, evidence, 8); err == nil {
		t.Fatal("stale fencing epoch accepted")
	}
	mismatched := evidence
	mismatched.ManifestDigest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if err := ValidateHostArgumentTransactionCommitEvidence(request, manifest, mismatched, 7); err == nil {
		t.Fatal("evidence for another manifest accepted")
	}
	invalidOutcome := evidence
	invalidOutcome.Outcome = "maybe"
	if err := ValidateHostArgumentTransactionCommitEvidence(request, manifest, invalidOutcome, 7); err == nil {
		t.Fatal("unknown outcome accepted")
	}
}

func TestVerifyHostArgumentTransactionCommitEvidenceRequiresHostAuthority(t *testing.T) {
	request := newCoordinatorTestRequest(t, "commit-evidence-authority")
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{
		newBatchMutation(1, "before", "after"),
	})
	if err != nil {
		t.Fatal(err)
	}
	evidence := HostArgumentTransactionCommitEvidence{
		DomainIdentity:       request.DomainIdentity,
		OperationID:          string(request.OperationID),
		Fingerprint:          request.Fingerprint,
		ManifestDigest:       manifest.MutationDigest,
		RecoveryFencingEpoch: 3,
		Outcome:              HostArgumentTransactionCommitOutcomeIndeterminate,
		Authority:            "host-db-primary",
		Reference:            "status-query-9",
	}
	authorityErr := errors.New("host evidence signature invalid")
	called := false
	verifier := commitEvidenceVerifierFunc(func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutationBatchManifest, HostArgumentTransactionCommitEvidence) error {
		called = true
		return authorityErr
	})
	err = VerifyHostArgumentTransactionCommitEvidence(context.Background(), verifier, request, manifest, evidence, 3)
	if !errors.Is(err, authorityErr) || !called {
		t.Fatalf("verification err=%v called=%v; want Host authority rejection", err, called)
	}
	called = false
	evidence.RecoveryFencingEpoch = 2
	err = VerifyHostArgumentTransactionCommitEvidence(context.Background(), verifier, request, manifest, evidence, 3)
	if err == nil || called {
		t.Fatalf("stale evidence err=%v verifier_called=%v; want pre-verifier rejection", err, called)
	}
}
