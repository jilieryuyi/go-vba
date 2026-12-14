package govba

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
)

func TestBuildHostArgumentTransactionRegistryWALBaselineAndValidateTail(t *testing.T) {
	preparedA := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "baseline-operation-a")
	decidedAResolution := preparedA.Resolution
	decidedAResolution.State = HostArgumentTransactionResolutionCommitDecided
	decidedAResolution.CommitDecisionRecorded = true
	decidedA, err := NewHostArgumentTransactionRegistryRecord(preparedA.DomainIdentity, decidedAResolution)
	if err != nil {
		t.Fatal(err)
	}
	preparedB := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "baseline-operation-b")
	history := []HostArgumentTransactionRegistryWALEntry{
		{Sequence: 1, Record: preparedA},
		{Sequence: 2, Record: decidedA},
		{Sequence: 3, Record: preparedB},
	}
	baseline, err := BuildHostArgumentTransactionRegistryWALBaseline(history)
	if err != nil {
		t.Fatal(err)
	}
	if baseline.LastSequence != 3 || len(baseline.Records) != 2 {
		t.Fatalf("baseline = %+v, want high-watermark 3 and two operations", baseline)
	}
	again, err := BuildHostArgumentTransactionRegistryWALBaseline(history)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(baseline, again) {
		t.Fatalf("baseline generation is not deterministic:\n%+v\n%+v", baseline, again)
	}

	committedResolution := decidedA.Resolution
	committedResolution.State = HostArgumentTransactionResolutionCommitted
	committedResolution.ResultToken = "baseline-result"
	committedA, err := NewHostArgumentTransactionRegistryRecord(decidedA.DomainIdentity, committedResolution)
	if err != nil {
		t.Fatal(err)
	}
	decidedBResolution := preparedB.Resolution
	decidedBResolution.State = HostArgumentTransactionResolutionCommitDecided
	decidedBResolution.CommitDecisionRecorded = true
	decidedB, err := NewHostArgumentTransactionRegistryRecord(preparedB.DomainIdentity, decidedBResolution)
	if err != nil {
		t.Fatal(err)
	}
	tail := []HostArgumentTransactionRegistryWALEntry{
		{Sequence: 4, Record: committedA},
		{Sequence: 5, Record: decidedB},
	}
	if err := ValidateHostArgumentTransactionRegistryWALTail(baseline, tail); err != nil {
		t.Fatalf("valid tail rejected: %v", err)
	}
	combined := append(append([]HostArgumentTransactionRegistryWALEntry(nil), history...), tail...)
	if err := ValidateHostArgumentTransactionRegistryWALEntries(combined); err != nil {
		t.Fatalf("full history rejected but baseline tail accepted: %v", err)
	}
}

func TestValidateHostArgumentTransactionRegistryWALTailRejectsInvalidTransitions(t *testing.T) {
	prepared := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "baseline-invalid-transition")
	baseline, err := BuildHostArgumentTransactionRegistryWALBaseline([]HostArgumentTransactionRegistryWALEntry{
		{Sequence: 1, Record: prepared},
	})
	if err != nil {
		t.Fatal(err)
	}
	committedResolution := prepared.Resolution
	committedResolution.State = HostArgumentTransactionResolutionCommitted
	committedResolution.CommitDecisionRecorded = true
	committed, err := NewHostArgumentTransactionRegistryRecord(prepared.DomainIdentity, committedResolution)
	if err != nil {
		t.Fatal(err)
	}
	err = ValidateHostArgumentTransactionRegistryWALTail(baseline, []HostArgumentTransactionRegistryWALEntry{
		{Sequence: 2, Record: committed},
	})
	if !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("illegal Prepared -> Committed tail error = %v", err)
	}
}

func TestValidateHostArgumentTransactionRegistryWALTailRequiresContiguousSequence(t *testing.T) {
	prepared := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "baseline-sequence")
	baseline, err := BuildHostArgumentTransactionRegistryWALBaseline([]HostArgumentTransactionRegistryWALEntry{
		{Sequence: 1, Record: prepared},
	})
	if err != nil {
		t.Fatal(err)
	}
	err = ValidateHostArgumentTransactionRegistryWALTail(baseline, []HostArgumentTransactionRegistryWALEntry{
		{Sequence: 3, Record: prepared},
	})
	if !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("non-contiguous tail error = %v", err)
	}
}

func TestHostArgumentTransactionRegistryWALBaselineTailMatchesFullHistoryValidation(t *testing.T) {
	chains := [][]HostArgumentTransactionResolutionState{
		{
			HostArgumentTransactionResolutionPrepared,
			HostArgumentTransactionResolutionCommitDecided,
			HostArgumentTransactionResolutionCommitted,
		},
		{
			HostArgumentTransactionResolutionPrepared,
			HostArgumentTransactionResolutionUnknown,
			HostArgumentTransactionResolutionAborted,
		},
	}
	for chainIndex, chain := range chains {
		t.Run(fmt.Sprintf("chain-%d", chainIndex), func(t *testing.T) {
			operationID := HostArgumentTransactionOperationID(fmt.Sprintf("baseline-parity-%d", chainIndex))
			prepared := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, string(operationID))
			history := []HostArgumentTransactionRegistryWALEntry{{Sequence: 1, Record: prepared}}
			for index := 1; index < len(chain); index++ {
				next := history[len(history)-1].Record.Resolution
				next.State = chain[index]
				switch next.State {
				case HostArgumentTransactionResolutionCommitDecided:
					next.CommitDecisionRecorded = true
				case HostArgumentTransactionResolutionCommitted:
					next.CommitDecisionRecorded = true
					next.ResultToken = "baseline-parity-result"
				case HostArgumentTransactionResolutionAborted:
					next.CommitDecisionRecorded = false
					next.AbortEvidenceAuthority = "adapter-audit"
					next.AbortEvidenceReference = "baseline-parity-abort"
				}
				record, err := NewHostArgumentTransactionRegistryRecord(prepared.DomainIdentity, next)
				if err != nil {
					t.Fatalf("construct %s record: %v", next.State, err)
				}
				history = append(history, HostArgumentTransactionRegistryWALEntry{Sequence: uint64(len(history) + 1), Record: record})
			}

			for prefixLength := 1; prefixLength <= len(history); prefixLength++ {
				prefix := append([]HostArgumentTransactionRegistryWALEntry(nil), history[:prefixLength]...)
				baseline, err := BuildHostArgumentTransactionRegistryWALBaseline(prefix)
				if err != nil {
					t.Fatalf("build baseline at prefix %d: %v", prefixLength, err)
				}
				last := prefix[len(prefix)-1].Record
				candidates := []HostArgumentTransactionResolution{
					last.Resolution,
				}
				for _, state := range []HostArgumentTransactionResolutionState{
					HostArgumentTransactionResolutionPrepared,
					HostArgumentTransactionResolutionCommitDecided,
					HostArgumentTransactionResolutionCommitted,
					HostArgumentTransactionResolutionAborted,
					HostArgumentTransactionResolutionUnknown,
				} {
					candidate := last.Resolution
					candidate.State = state
					candidate.ResultToken = ""
					candidate.AbortEvidenceAuthority = ""
					candidate.AbortEvidenceReference = ""
					candidate.CommitDecisionRecorded = state == HostArgumentTransactionResolutionCommitDecided || state == HostArgumentTransactionResolutionCommitted
					if state == HostArgumentTransactionResolutionCommitted {
						candidate.ResultToken = "baseline-parity-result"
					}
					if state == HostArgumentTransactionResolutionAborted {
						candidate.AbortEvidenceAuthority = "adapter-audit"
						candidate.AbortEvidenceReference = "baseline-parity-abort"
					}
					candidates = append(candidates, candidate)
				}
				for candidateIndex, resolution := range candidates {
					record, err := NewHostArgumentTransactionRegistryRecord(prepared.DomainIdentity, resolution)
					if err != nil {
						continue // Structurally invalid candidates are outside the transition validator's input domain.
					}
					tail := []HostArgumentTransactionRegistryWALEntry{{
						Sequence: uint64(prefixLength + 1),
						Record: record,
					}}
					full := append(append([]HostArgumentTransactionRegistryWALEntry(nil), prefix...), tail...)
					fullErr := ValidateHostArgumentTransactionRegistryWALEntries(full)
					tailErr := ValidateHostArgumentTransactionRegistryWALTail(baseline, tail)
					if (fullErr == nil) != (tailErr == nil) {
						t.Fatalf("validator disagreement prefix=%d candidate=%d state=%s: full=%v tail=%v", prefixLength, candidateIndex, resolution.State, fullErr, tailErr)
					}
				}
			}
		})
	}
}


func TestValidateHostArgumentTransactionRegistryWALBaselineRejectsNonCanonicalRecordOrder(t *testing.T) {
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "baseline-order-a")
	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "baseline-order-b")
	baseline, err := BuildHostArgumentTransactionRegistryWALBaseline([]HostArgumentTransactionRegistryWALEntry{
		{Sequence: 1, Record: first},
		{Sequence: 2, Record: second},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateHostArgumentTransactionRegistryWALTail(baseline, nil); err != nil {
		t.Fatalf("canonical baseline rejected: %v", err)
	}
	if len(baseline.Records) != 2 {
		t.Fatalf("baseline records = %d, want 2", len(baseline.Records))
	}
	baseline.Records[0], baseline.Records[1] = baseline.Records[1], baseline.Records[0]
	if err := ValidateHostArgumentTransactionRegistryWALTail(baseline, nil); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("non-canonical baseline order error = %v, want WAL corruption", err)
	}
}