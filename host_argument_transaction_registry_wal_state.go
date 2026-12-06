package govba

import (
	"fmt"
)

// ValidateHostArgumentTransactionRegistryWALEntries verifies that the
// full-record events form a legal history for every domain/operation key.
// Each event is a complete post-transition record, not an arbitrary snapshot.
func ValidateHostArgumentTransactionRegistryWALEntries(entries []HostArgumentTransactionRegistryWALEntry) error {
	type key struct {
		domain string
		id HostArgumentTransactionOperationID
	}
	last := make(map[key]HostArgumentTransactionRegistryRecord, len(entries))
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
		k := key{domain:r.DomainIdentity, id:r.Resolution.OperationID}
		previous, exists := last[k]
		if !exists {
			if r.Resolution.State != HostArgumentTransactionResolutionPrepared {
				return fmt.Errorf("%w: first event for operation %q must be Prepared", ErrHostArgumentTransactionWALCorrupt, r.Resolution.OperationID)
			}
			last[k] = r
			continue
		}
		if previous.Resolution.Fingerprint != r.Resolution.Fingerprint {
			return fmt.Errorf("%w: fingerprint changed for operation %q", ErrHostArgumentTransactionWALCorrupt, r.Resolution.OperationID)
		}
		if err := validateHostArgumentTransactionWALTransition(previous.Resolution, r.Resolution); err != nil {
			return fmt.Errorf("%w: invalid transition at sequence %d: %v", ErrHostArgumentTransactionWALCorrupt, entry.Sequence, err)
		}
		last[k] = r
	}
	return nil
}

func validateHostArgumentTransactionWALTransition(previous, next HostArgumentTransactionResolution) error {
	if previous == next {
		return nil
	}
	if previous.State == next.State {
		return fmt.Errorf("state %q changed metadata without a state transition", previous.State)
	}
	if !validHostArgumentTransactionTransition(previous.State, next.State) &&
		!(previous.State == HostArgumentTransactionResolutionUnknown && next.State == HostArgumentTransactionResolutionAborted) {
		return fmt.Errorf("transition %q -> %q is not permitted", previous.State, next.State)
	}
	if previous.CommitDecisionRecorded && !next.CommitDecisionRecorded {
		return fmt.Errorf("commit decision marker regressed")
	}
	if previous.ResultToken != "" && previous.ResultToken != next.ResultToken {
		return fmt.Errorf("result token changed")
	}
	if previous.AbortEvidenceAuthority != "" || previous.AbortEvidenceReference != "" {
		return fmt.Errorf("abort evidence cannot be followed by another event")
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
