package govba

import (
	"context"
	"encoding/hex"
	"fmt"
	"strings"
)

// HostArgumentTransactionCommitOutcome is the Host authority's observation of
// the durable publication outcome. Indeterminate is intentionally not a
// retry signal: callers must preserve uncertainty and must not replay writes.
type HostArgumentTransactionCommitOutcome string

const (
	HostArgumentTransactionCommitOutcomeCommitted    HostArgumentTransactionCommitOutcome = "committed"
	HostArgumentTransactionCommitOutcomeNotCommitted HostArgumentTransactionCommitOutcome = "not_committed"
	HostArgumentTransactionCommitOutcomeIndeterminate HostArgumentTransactionCommitOutcome = "indeterminate"
)

// HostArgumentTransactionCommitEvidence binds a Host-authoritative outcome to
// the exact operation, immutable mutation manifest, and recovery fencing epoch.
// Authority and Reference identify the Host's durable evidence record; they
// are not, by themselves, cryptographic proof.
type HostArgumentTransactionCommitEvidence struct {
	DomainIdentity       string
	OperationID          string
	Fingerprint          string
	ManifestDigest       string
	RecoveryFencingEpoch uint64
	Outcome              HostArgumentTransactionCommitOutcome
	Authority            string
	Reference            string
	ResultToken          string
}

type HostArgumentTransactionCommitEvidenceVerifier interface {
	// VerifyHostArgumentTransactionCommitEvidence must query or validate the
	// Host authority's durable evidence. Implementations must reject forged,
	// revoked, stale, or mismatched evidence; a string-presence check is not
	// sufficient. The verifier must not mutate Host state.
	VerifyHostArgumentTransactionCommitEvidence(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutationBatchManifest, HostArgumentTransactionCommitEvidence) error
}

// ValidateHostArgumentTransactionCommitEvidence checks the evidence envelope
// and exact operation/manifest/epoch binding. It does not authenticate the
// authority; use VerifyHostArgumentTransactionCommitEvidence for that.
func ValidateHostArgumentTransactionCommitEvidence(
	request HostArgumentTransactionOperationRequest,
	manifest HostArgumentTransactionMutationBatchManifest,
	evidence HostArgumentTransactionCommitEvidence,
	expectedFencingEpoch uint64,
) error {
	if err := request.Validate(); err != nil {
		return err
	}
	if err := manifest.Validate(request); err != nil {
		return err
	}
	if expectedFencingEpoch == 0 || evidence.RecoveryFencingEpoch == 0 ||
		evidence.RecoveryFencingEpoch != expectedFencingEpoch {
		return fmt.Errorf("%w: commit evidence fencing epoch mismatch", ErrInvalidHostArgumentTransaction)
	}
	if evidence.DomainIdentity != request.DomainIdentity ||
		evidence.OperationID != string(request.OperationID) ||
		evidence.Fingerprint != request.Fingerprint ||
		!strings.EqualFold(evidence.ManifestDigest, manifest.MutationDigest) {
		return fmt.Errorf("%w: commit evidence identity or manifest binding mismatch", ErrInvalidHostArgumentTransaction)
	}
	if _, err := hex.DecodeString(evidence.ManifestDigest); err != nil || len(evidence.ManifestDigest) != 64 {
		return fmt.Errorf("%w: invalid commit evidence manifest digest", ErrInvalidHostArgumentTransaction)
	}
	if err := validateHostArgumentRecoveryText(evidence.Authority, "commit evidence authority", maxHostArgumentTransactionAbortAuthorityBytes); err != nil {
		return fmt.Errorf("%w: invalid commit evidence authority", ErrInvalidHostArgumentTransaction)
	}
	if err := validateHostArgumentRecoveryText(evidence.Reference, "commit evidence reference", maxHostArgumentTransactionAbortReferenceBytes); err != nil {
		return fmt.Errorf("%w: invalid commit evidence reference", ErrInvalidHostArgumentTransaction)
	}
	switch evidence.Outcome {
	case HostArgumentTransactionCommitOutcomeCommitted:
		// A committed outcome may carry the Host's stable result token.
	case HostArgumentTransactionCommitOutcomeNotCommitted,
		HostArgumentTransactionCommitOutcomeIndeterminate:
		if evidence.ResultToken != "" {
			return fmt.Errorf("%w: non-committed evidence must not carry a result token", ErrInvalidHostArgumentTransaction)
		}
	default:
		return fmt.Errorf("%w: unknown Host commit outcome %q", ErrInvalidHostArgumentTransactionState, evidence.Outcome)
	}
	return nil
}

// VerifyHostArgumentTransactionCommitEvidence validates binding before
// delegating authenticity and authority checks to the Host-specific verifier.
func VerifyHostArgumentTransactionCommitEvidence(
	ctx context.Context,
	verifier HostArgumentTransactionCommitEvidenceVerifier,
	request HostArgumentTransactionOperationRequest,
	manifest HostArgumentTransactionMutationBatchManifest,
	evidence HostArgumentTransactionCommitEvidence,
	expectedFencingEpoch uint64,
) error {
	if ctx == nil || isNilInterface(verifier) {
		return fmt.Errorf("%w: context and Host commit evidence verifier are required", ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ValidateHostArgumentTransactionCommitEvidence(request, manifest, evidence, expectedFencingEpoch); err != nil {
		return err
	}
	if err := verifier.VerifyHostArgumentTransactionCommitEvidence(ctx, request, manifest, evidence); err != nil {
		return err
	}
	return ctx.Err()
}

// LoadAndVerifyHostArgumentTransactionCommitEvidence loads the immutable
// evidence for the current fencing epoch and authenticates it with the Host
// authority. Persistence/checksum validation alone is not authority proof.
func LoadAndVerifyHostArgumentTransactionCommitEvidence(
	ctx context.Context,
	store HostArgumentTransactionCommitEvidenceStore,
	verifier HostArgumentTransactionCommitEvidenceVerifier,
	request HostArgumentTransactionOperationRequest,
	manifest HostArgumentTransactionMutationBatchManifest,
	expectedFencingEpoch uint64,
) (HostArgumentTransactionCommitEvidence, error) {
	if ctx == nil || isNilInterface(store) || isNilInterface(verifier) {
		return HostArgumentTransactionCommitEvidence{}, fmt.Errorf("%w: context, evidence store, and Host verifier are required", ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionCommitEvidence{}, err
	}
	evidence, err := store.LoadHostArgumentTransactionCommitEvidence(ctx, request, manifest, expectedFencingEpoch)
	if err != nil {
		return HostArgumentTransactionCommitEvidence{}, err
	}
	if err := VerifyHostArgumentTransactionCommitEvidence(ctx, verifier, request, manifest, evidence, expectedFencingEpoch); err != nil {
		return HostArgumentTransactionCommitEvidence{}, err
	}
	return evidence, nil
}
