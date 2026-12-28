package govba

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// ErrInvalidHostArgumentOperationID reports an empty or malformed stable
// operation identifier supplied for transaction recovery.
var ErrInvalidHostArgumentOperationID = errors.New("govba: invalid Host argument transaction operation ID")

// ErrInvalidHostArgumentTransactionFingerprint reports a malformed request
// fingerprint supplied to the recovery API.
var ErrInvalidHostArgumentTransactionFingerprint = errors.New("govba: invalid Host argument transaction fingerprint")

// ErrHostArgumentTransactionFingerprintMismatch reports that an operation ID
// is already bound to a different canonical request.
var ErrHostArgumentTransactionFingerprintMismatch = errors.New("govba: Host argument transaction fingerprint mismatch")

// ErrHostArgumentTransactionOperationAlreadyReserved reports that a logical
// operation already has an execution owner or durable outcome. Callers must
// resolve the existing operation instead of invoking its VBA procedure again.
var ErrHostArgumentTransactionOperationAlreadyReserved = errors.New("govba: Host argument transaction operation already reserved")

// HostArgumentTransactionOperationID identifies one logical Host transaction
// across transport retries and process restarts. The caller, not GoVBA, must
// generate it before the first attempt and reuse it only for that same logical
// operation. It must have sufficient entropy for the adapter's retention scope.
type HostArgumentTransactionOperationID string

// maxHostArgumentTransactionOperationIDBytes bounds registry keys and prevents
// oversized caller-controlled IDs from being persisted by adapters.
const (
	maxHostArgumentTransactionOperationIDBytes = 256
	maxHostArgumentTransactionDomainIdentityBytes = 256
	maxHostArgumentTransactionAbortAuthorityBytes = 256
	maxHostArgumentTransactionAbortReferenceBytes = 1024
)

// NewHostArgumentTransactionOperationID validates and normalizes a caller
// supplied operation ID. It does not generate an ID; callers must provide a
// stable, high-entropy value. IDs are limited to 256 bytes and may not contain
// Unicode control characters so they remain safe as durable registry keys and
// in operational logs.
func NewHostArgumentTransactionOperationID(value string) (HostArgumentTransactionOperationID, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("%w: value must not be empty", ErrInvalidHostArgumentOperationID)
	}
	if len(value) > maxHostArgumentTransactionOperationIDBytes {
		return "", fmt.Errorf("%w: value exceeds %d bytes", ErrInvalidHostArgumentOperationID, maxHostArgumentTransactionOperationIDBytes)
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("%w: value must not contain control characters", ErrInvalidHostArgumentOperationID)
		}
	}
	return HostArgumentTransactionOperationID(value), nil
}

// String returns the underlying operation identifier.
func (id HostArgumentTransactionOperationID) String() string { return string(id) }

// HostArgumentTransactionResolutionState is the durable coordinator's
// knowledge about one registered logical operation.
type HostArgumentTransactionResolutionState string

const (
	HostArgumentTransactionResolutionPrepared      HostArgumentTransactionResolutionState = "prepared"
	HostArgumentTransactionResolutionCommitDecided HostArgumentTransactionResolutionState = "commit_decided"
	HostArgumentTransactionResolutionCommitted     HostArgumentTransactionResolutionState = "committed"
	HostArgumentTransactionResolutionAborted       HostArgumentTransactionResolutionState = "aborted"
	HostArgumentTransactionResolutionUnknown       HostArgumentTransactionResolutionState = "unknown"
)

// HostArgumentTransactionResolution is a point-in-time result returned by an
// adapter's durable operation registry. ResultToken is opaque and optional.
// Unknown means the adapter cannot prove a terminal outcome; callers must not
// infer that the operation did not commit.
type HostArgumentTransactionResolution struct {
	State                        HostArgumentTransactionResolutionState
	OperationID                  HostArgumentTransactionOperationID
	Fingerprint                  string
	ResultToken                  string
	// CommitDecisionRecorded is monotonic. Once true, an operation can never
	// be resolved as Aborted, even if its current state becomes Unknown.
	CommitDecisionRecorded       bool
	// AbortEvidenceAuthority and AbortEvidenceReference retain the external
	// proof used to reconcile an Unknown operation as Aborted.
	AbortEvidenceAuthority       string
	AbortEvidenceReference       string
	// RecoveryFencingEpoch is the monotonic recovery owner epoch that last
	// advanced this durable operation record. Zero denotes a legacy/non-fenced
	// transition and must never replace a positive persisted epoch.
	RecoveryFencingEpoch         uint64
	// Commit evidence fields are persisted in the same registry record as the
	// Committed state. They are empty for legacy/coordinator-decided commits.
	CommitEvidenceAuthority      string `json:",omitempty"`
	CommitEvidenceReference      string `json:",omitempty"`
	CommitEvidenceManifestDigest string `json:",omitempty"`
	CommitEvidenceFencingEpoch   uint64 `json:",omitempty"`
}

// HostArgumentTransactionRecovery is an optional coordinator capability.
// Implementations must validate that OperationID is bound to Fingerprint.
// Resolution must never re-execute VBA or independently replay business writes.
// A CommitDecided record may be driven to completion from its durable staged
// payload, but must not create a second logical operation.
type HostArgumentTransactionRecovery interface {
	ResolveHostArgumentTransaction(
		ctx context.Context,
		domainIdentity string,
		operationID HostArgumentTransactionOperationID,
		requestFingerprint string,
	) (HostArgumentTransactionResolution, error)
}

// HostArgumentTransactionStatusLookup is a strictly read-only adapter
// capability. Unlike HostArgumentTransactionRecovery, it must not finish a
// CommitDecided operation, change registry state, or publish Host data.
type HostArgumentTransactionStatusLookup interface {
	LookupHostArgumentTransaction(
		ctx context.Context,
		domainIdentity string,
		operationID HostArgumentTransactionOperationID,
		requestFingerprint string,
	) (HostArgumentTransactionResolution, error)
}

// ValidateHostArgumentTransactionRecoveryRequest validates the stable
// operation ID, domain, and canonical SHA-256 fingerprint before an adapter
// resolver is called.

func validateHostArgumentTransactionResolution(
	domainIdentity string,
	operationID HostArgumentTransactionOperationID,
	requestFingerprint string,
	resolution HostArgumentTransactionResolution,
) error {
	if err := ValidateHostArgumentTransactionRecoveryRequest(domainIdentity, operationID, requestFingerprint); err != nil {
		return err
	}
	if resolution.OperationID != operationID || resolution.Fingerprint != requestFingerprint {
		return fmt.Errorf("%w: recovery returned a resolution for a different operation", ErrInvalidHostArgumentTransaction)
	}
	switch resolution.State {
	case HostArgumentTransactionResolutionPrepared:
		if resolution.CommitDecisionRecorded {
			return fmt.Errorf("%w: %w: Prepared resolution cannot record a commit decision", ErrInvalidHostArgumentTransaction, ErrInvalidHostArgumentTransactionState)
		}
	case HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionCommitted:
		if !resolution.CommitDecisionRecorded {
			return fmt.Errorf("%w: %w: %s resolution must record the commit decision", ErrInvalidHostArgumentTransaction, ErrInvalidHostArgumentTransactionState, resolution.State)
		}
	case HostArgumentTransactionResolutionAborted:
		if resolution.CommitDecisionRecorded ||
			validateHostArgumentRecoveryText(resolution.AbortEvidenceAuthority, "abort evidence authority", maxHostArgumentTransactionAbortAuthorityBytes) != nil ||
			validateHostArgumentRecoveryText(resolution.AbortEvidenceReference, "abort evidence reference", maxHostArgumentTransactionAbortReferenceBytes) != nil {
			return fmt.Errorf("%w: %w: Aborted resolution requires authoritative evidence and no commit decision", ErrInvalidHostArgumentTransaction, ErrInvalidHostArgumentTransactionState)
		}
	case HostArgumentTransactionResolutionUnknown:
		// Unknown may follow either a pre-decision failure or a durable
		// CommitDecided record. Abort evidence is only meaningful before the
		// irreversible commit decision and must never coexist with that marker.
		hasAbortAuthority := resolution.AbortEvidenceAuthority != ""
		hasAbortReference := resolution.AbortEvidenceReference != ""
		if hasAbortAuthority != hasAbortReference || (resolution.CommitDecisionRecorded && hasAbortAuthority) {
			return fmt.Errorf("%w: %w: Unknown resolution has contradictory abort evidence", ErrInvalidHostArgumentTransaction, ErrInvalidHostArgumentTransactionState)
		}
		if hasAbortAuthority {
			if validateHostArgumentRecoveryText(resolution.AbortEvidenceAuthority, "abort evidence authority", maxHostArgumentTransactionAbortAuthorityBytes) != nil ||
				validateHostArgumentRecoveryText(resolution.AbortEvidenceReference, "abort evidence reference", maxHostArgumentTransactionAbortReferenceBytes) != nil {
				return fmt.Errorf("%w: %w: Unknown resolution has invalid abort evidence", ErrInvalidHostArgumentTransaction, ErrInvalidHostArgumentTransactionState)
			}
		}
	default:
		return fmt.Errorf("%w: %w: recovery returned invalid state %q", ErrInvalidHostArgumentTransaction, ErrInvalidHostArgumentTransactionState, resolution.State)
	}
	return nil
}

func validateHostArgumentRecoveryText(value, label string, maxBytes int) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is required", label)
	}
	if value != strings.TrimSpace(value) {
		return fmt.Errorf("%s must not contain leading or trailing whitespace", label)
	}
	if len(value) > maxBytes {
		return fmt.Errorf("%s exceeds %d bytes", label, maxBytes)
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return fmt.Errorf("%s must not contain control characters", label)
		}
	}
	return nil
}

func ValidateHostArgumentTransactionRecoveryRequest(domainIdentity string, operationID HostArgumentTransactionOperationID, requestFingerprint string) error {
	if err := validateHostArgumentRecoveryText(strings.TrimSpace(domainIdentity), "domain identity", maxHostArgumentTransactionDomainIdentityBytes); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidHostArgumentOperationID, err)
	}
	normalizedID, err := NewHostArgumentTransactionOperationID(string(operationID))
	if err != nil {
		return err
	}
	if normalizedID != operationID {
		return fmt.Errorf("%w: operation ID must be trimmed before use", ErrInvalidHostArgumentOperationID)
	}
	if len(requestFingerprint) != 64 {
		return fmt.Errorf("%w: expected 64 lowercase hexadecimal characters", ErrInvalidHostArgumentTransactionFingerprint)
	}
	for _, character := range requestFingerprint {
		if (character < '0' || character > '9') && (character < 'a' || character > 'f') {
			return fmt.Errorf("%w: expected 64 lowercase hexadecimal characters", ErrInvalidHostArgumentTransactionFingerprint)
		}
	}
	return nil
}


// HostArgumentTransactionAbortEvidence is an adapter attestation that an
// Unknown operation did not publish. The authority identifies the system that
// made the determination; reference identifies its durable audit record.
// An empty or caller-invented reference is not acceptable: adapters must only
// pass evidence obtained from an authoritative transaction log or equivalent.
type HostArgumentTransactionAbortEvidence struct {
	Authority string
	Reference string
}

// HostArgumentTransactionUnknownAbortResolver is an optional registry
// capability for the exceptional Unknown -> Aborted transition. Generic
// CompareAndTransition must not perform that transition because it cannot
// carry evidence. Implementations must persist the evidence atomically with
// the terminal state.
type HostArgumentTransactionUnknownAbortResolver interface {
	ResolveUnknownHostArgumentTransactionAsAborted(
		domainIdentity string,
		operationID HostArgumentTransactionOperationID,
		requestFingerprint string,
		evidence HostArgumentTransactionAbortEvidence,
	) (HostArgumentTransactionResolution, error)
}
