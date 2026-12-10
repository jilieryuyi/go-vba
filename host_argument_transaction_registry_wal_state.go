package govba

import (
	"fmt"
)

// ValidateHostArgumentTransactionRegistryWALEntries verifies that the
// full-record events form a legal history for every domain/operation key.
// Each event is a complete post-transition record, not an arbitrary snapshot.
func ValidateHostArgumentTransactionRegistryWALEntries(entries []HostArgumentTransactionRegistryWALEntry) error {
	last := make(map[hostArgumentTransactionRegistryWALBaselineKey]HostArgumentTransactionRegistryRecord, len(entries))
	var expectedSequence uint64 = 1
	for index, entry := range entries {
		if entry.Sequence != expectedSequence {
			return fmt.Errorf("%w: expected sequence %d at entry %d, got %d", ErrHostArgumentTransactionWALCorrupt, expectedSequence, index, entry.Sequence)
		}
		expectedSequence++
		if err := ValidateHostArgumentTransactionRegistryRecord(entry.Record); err != nil {
			return fmt.Errorf("%w: invalid record at sequence %d: %v", ErrHostArgumentTransactionWALCorrupt, entry.Sequence, err)
		}
		r := entry.Record
		if err := validateHostArgumentTransactionWALNextRecord(last, r); err != nil {
			return fmt.Errorf("%w: invalid transition at sequence %d: %v", ErrHostArgumentTransactionWALCorrupt, entry.Sequence, err)
		}
		last[hostArgumentTransactionRegistryWALBaselineKey{domain: r.DomainIdentity, id: r.Resolution.OperationID}] = r
	}
	return nil
}

// validateHostArgumentTransactionWALNextRecord validates one new event against
// the latest state for its operation. Append uses this indexed path instead of
// copying and rescanning the complete WAL history for every write.
func validateHostArgumentTransactionWALNextRecord(
	current map[hostArgumentTransactionRegistryWALBaselineKey]HostArgumentTransactionRegistryRecord,
	record HostArgumentTransactionRegistryRecord,
) error {
	if err := ValidateHostArgumentTransactionRegistryRecord(record); err != nil {
		return err
	}
	key := hostArgumentTransactionRegistryWALBaselineKey{domain: record.DomainIdentity, id: record.Resolution.OperationID}
	previous, exists := current[key]
	if !exists {
		if record.Resolution.State != HostArgumentTransactionResolutionPrepared {
			return fmt.Errorf("first event for operation %q must be Prepared", record.Resolution.OperationID)
		}
		return nil
	}
	if previous.Resolution.Fingerprint != record.Resolution.Fingerprint {
		return fmt.Errorf("fingerprint changed for operation %q", record.Resolution.OperationID)
	}
	return validateHostArgumentTransactionWALTransition(previous.Resolution, record.Resolution)
}

func validateHostArgumentTransactionWALTransition(previous, next HostArgumentTransactionResolution) error {
	if previous == next {
		return nil
	}
	if previous.State == next.State {
		withoutEpoch := next
		withoutEpoch.RecoveryFencingEpoch = previous.RecoveryFencingEpoch
		if withoutEpoch == previous && next.RecoveryFencingEpoch > previous.RecoveryFencingEpoch {
			return nil // The only permitted same-state metadata update is a monotonic owner-epoch advance.
		}
		return fmt.Errorf("state %q changed metadata without a state transition", previous.State)
	}
	if !validHostArgumentTransactionTransition(previous.State, next.State) &&
		!(previous.State == HostArgumentTransactionResolutionUnknown && next.State == HostArgumentTransactionResolutionAborted) {
		return fmt.Errorf("transition %q -> %q is not permitted", previous.State, next.State)
	}
	if previous.CommitDecisionRecorded && !next.CommitDecisionRecorded {
		return fmt.Errorf("commit decision marker regressed")
	}
	if next.RecoveryFencingEpoch < previous.RecoveryFencingEpoch {
		return fmt.Errorf("recovery fencing epoch regressed from %d to %d", previous.RecoveryFencingEpoch, next.RecoveryFencingEpoch)
	}
	if previous.ResultToken != "" && previous.ResultToken != next.ResultToken {
		return fmt.Errorf("result token changed")
	}
	if previous.AbortEvidenceAuthority != "" || previous.AbortEvidenceReference != "" {
		return fmt.Errorf("abort evidence cannot be followed by another event")
	}
	if previous.CommitEvidenceAuthority != "" || previous.CommitEvidenceReference != "" || previous.CommitEvidenceManifestDigest != "" {
		return fmt.Errorf("commit evidence cannot be followed by another event")
	}
	if next.State != HostArgumentTransactionResolutionCommitted &&
		(next.CommitEvidenceAuthority != "" || next.CommitEvidenceReference != "" || next.CommitEvidenceManifestDigest != "" || next.CommitEvidenceFencingEpoch != 0) {
		return fmt.Errorf("commit evidence is only valid on a Committed record")
	}
	switch next.State {
	case HostArgumentTransactionResolutionPrepared:
		return fmt.Errorf("Prepared cannot follow an existing event")
	case HostArgumentTransactionResolutionCommitDecided:
		if !next.CommitDecisionRecorded || next.ResultToken != "" || next.AbortEvidenceAuthority != "" || next.AbortEvidenceReference != "" {
			return fmt.Errorf("CommitDecided metadata is inconsistent")
		}
	case HostArgumentTransactionResolutionCommitted:
		if !next.CommitDecisionRecorded || next.AbortEvidenceAuthority != "" || next.AbortEvidenceReference != "" {
			return fmt.Errorf("Committed metadata is inconsistent")
		}
	case HostArgumentTransactionResolutionAborted:
		if next.CommitDecisionRecorded || next.AbortEvidenceAuthority == "" || next.AbortEvidenceReference == "" || next.ResultToken != "" {
			return fmt.Errorf("Aborted requires evidence and no commit/result metadata")
		}
	case HostArgumentTransactionResolutionUnknown:
		if next.ResultToken != "" || next.AbortEvidenceAuthority != "" || next.AbortEvidenceReference != "" {
			return fmt.Errorf("Unknown cannot contain terminal metadata")
		}
	default:
		return fmt.Errorf("invalid next state %q", next.State)
	}
	return nil
}
