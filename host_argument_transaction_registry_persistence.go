package govba

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// HostArgumentTransactionRegistryRecordVersion is the current durable
// operation-record schema. Adapters must persist this version with each row.
const HostArgumentTransactionRegistryRecordVersion uint32 = 1

var (
	ErrHostArgumentTransactionRecordVersion = errors.New("govba: unsupported Host argument transaction record version")
	ErrHostArgumentTransactionRecordCorrupt = errors.New("govba: corrupt Host argument transaction record")
)

// HostArgumentTransactionRegistryRecord is the versioned, storage-neutral
// representation of one operation. Durable adapters may map it to a database
// row or store its encoded form, but must atomically persist the whole record
// when changing State, CommitDecisionRecorded, ResultToken, or abort evidence.
type HostArgumentTransactionRegistryRecord struct {
	Version uint32 `json:"version"`
	DomainIdentity string `json:"domain_identity"`
	Resolution HostArgumentTransactionResolution `json:"resolution"`
}

// NewHostArgumentTransactionRegistryRecord validates and wraps a resolution
// for durable storage.
func NewHostArgumentTransactionRegistryRecord(domainIdentity string, resolution HostArgumentTransactionResolution) (HostArgumentTransactionRegistryRecord, error) {
	record := HostArgumentTransactionRegistryRecord{
		Version: HostArgumentTransactionRegistryRecordVersion,
		DomainIdentity: strings.TrimSpace(domainIdentity),
		Resolution: resolution,
	}
	if err := ValidateHostArgumentTransactionRegistryRecord(record); err != nil {
		return HostArgumentTransactionRegistryRecord{}, err
	}
	return record, nil
}

// ValidateHostArgumentTransactionRegistryRecord enforces cross-field invariants
// before a record is written or trusted during recovery.
func ValidateHostArgumentTransactionRegistryRecord(record HostArgumentTransactionRegistryRecord) error {
	if record.Version != HostArgumentTransactionRegistryRecordVersion {
		return fmt.Errorf("%w: got %d, supported %d", ErrHostArgumentTransactionRecordVersion, record.Version, HostArgumentTransactionRegistryRecordVersion)
	}
	if strings.TrimSpace(record.DomainIdentity) == "" || record.DomainIdentity != strings.TrimSpace(record.DomainIdentity) {
		return fmt.Errorf("%w: invalid domain identity", ErrHostArgumentTransactionRecordCorrupt)
	}
	if err := ValidateHostArgumentTransactionRecoveryRequest(record.DomainIdentity, record.Resolution.OperationID, record.Resolution.Fingerprint); err != nil {
		return fmt.Errorf("%w: %v", ErrHostArgumentTransactionRecordCorrupt, err)
	}
	r := record.Resolution
	authority := strings.TrimSpace(r.AbortEvidenceAuthority)
	reference := strings.TrimSpace(r.AbortEvidenceReference)
	if authority != r.AbortEvidenceAuthority || reference != r.AbortEvidenceReference {
		return fmt.Errorf("%w: abort evidence must be normalized", ErrHostArgumentTransactionRecordCorrupt)
	}
	if authority != "" && validateHostArgumentRecoveryText(authority, "abort evidence authority", maxHostArgumentTransactionAbortAuthorityBytes) != nil {
		return fmt.Errorf("%w: invalid abort evidence authority", ErrHostArgumentTransactionRecordCorrupt)
	}
	if reference != "" && validateHostArgumentRecoveryText(reference, "abort evidence reference", maxHostArgumentTransactionAbortReferenceBytes) != nil {
		return fmt.Errorf("%w: invalid abort evidence reference", ErrHostArgumentTransactionRecordCorrupt)
	}
	hasAbortEvidence := authority != "" && reference != ""
	partialAbortEvidence := (authority == "") != (reference == "")
	switch r.State {
	case HostArgumentTransactionResolutionPrepared:
		if r.CommitDecisionRecorded || authority != "" || reference != "" || r.ResultToken != "" {
			return fmt.Errorf("%w: Prepared record contains terminal metadata", ErrHostArgumentTransactionRecordCorrupt)
		}
	case HostArgumentTransactionResolutionCommitDecided:
		if !r.CommitDecisionRecorded || authority != "" || reference != "" || r.ResultToken != "" {
			return fmt.Errorf("%w: CommitDecided record has inconsistent metadata", ErrHostArgumentTransactionRecordCorrupt)
		}
	case HostArgumentTransactionResolutionCommitted:
		if !r.CommitDecisionRecorded || authority != "" || reference != "" {
			return fmt.Errorf("%w: Committed record has inconsistent metadata", ErrHostArgumentTransactionRecordCorrupt)
		}
	case HostArgumentTransactionResolutionAborted:
		if r.CommitDecisionRecorded || !hasAbortEvidence || partialAbortEvidence || r.ResultToken != "" {
			return fmt.Errorf("%w: Aborted record requires complete evidence and no commit metadata", ErrHostArgumentTransactionRecordCorrupt)
		}
	case HostArgumentTransactionResolutionUnknown:
		if partialAbortEvidence || r.ResultToken != "" {
			return fmt.Errorf("%w: Unknown record has incomplete or terminal metadata", ErrHostArgumentTransactionRecordCorrupt)
		}
		if r.CommitDecisionRecorded && hasAbortEvidence {
			return fmt.Errorf("%w: Unknown record cannot combine a commit decision with abort evidence", ErrHostArgumentTransactionRecordCorrupt)
		}
	default:
		return fmt.Errorf("%w: invalid state %q", ErrHostArgumentTransactionRecordCorrupt, r.State)
	}
	return nil
}

// MarshalHostArgumentTransactionRegistryRecord produces a deterministic JSON
// representation suitable for storage by a durable adapter. The adapter is
// responsible for atomic writes and concurrency control.
func MarshalHostArgumentTransactionRegistryRecord(record HostArgumentTransactionRegistryRecord) ([]byte, error) {
	if err := ValidateHostArgumentTransactionRegistryRecord(record); err != nil {
		return nil, err
	}
	return json.Marshal(record)
}

// UnmarshalHostArgumentTransactionRegistryRecord decodes exactly one record,
// rejects unknown fields/trailing values, and validates all invariants.
func UnmarshalHostArgumentTransactionRegistryRecord(data []byte) (HostArgumentTransactionRegistryRecord, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var record HostArgumentTransactionRegistryRecord
	if err := decoder.Decode(&record); err != nil {
		return HostArgumentTransactionRegistryRecord{}, fmt.Errorf("%w: %v", ErrHostArgumentTransactionRecordCorrupt, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return HostArgumentTransactionRegistryRecord{}, fmt.Errorf("%w: trailing JSON value", ErrHostArgumentTransactionRecordCorrupt)
	}
	if err := ValidateHostArgumentTransactionRegistryRecord(record); err != nil {
		return HostArgumentTransactionRegistryRecord{}, err
	}
	return record, nil
}
