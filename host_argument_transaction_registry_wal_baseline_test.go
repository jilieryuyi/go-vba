package govba

import (
	"errors"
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
