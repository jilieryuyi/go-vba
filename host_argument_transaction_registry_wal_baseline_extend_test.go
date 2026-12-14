package govba

import (
	"errors"
	"testing"
)

func TestExtendHostArgumentTransactionRegistryWALBaselineWithValidatedTail(t *testing.T) {
	prepared := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "baseline-extend")
	baseline, err := BuildHostArgumentTransactionRegistryWALBaseline([]HostArgumentTransactionRegistryWALEntry{
		{Sequence: 1, Record: prepared},
	})
	if err != nil {
		t.Fatal(err)
	}
	decidedResolution := prepared.Resolution
	decidedResolution.State = HostArgumentTransactionResolutionCommitDecided
	decidedResolution.CommitDecisionRecorded = true
	decided, err := NewHostArgumentTransactionRegistryRecord(prepared.DomainIdentity, decidedResolution)
	if err != nil {
		t.Fatal(err)
	}
	committedResolution := decided.Resolution
	committedResolution.State = HostArgumentTransactionResolutionCommitted
	committed, err := NewHostArgumentTransactionRegistryRecord(prepared.DomainIdentity, committedResolution)
	if err != nil {
		t.Fatal(err)
	}
	extended, err := ExtendHostArgumentTransactionRegistryWALBaseline(baseline, []HostArgumentTransactionRegistryWALEntry{
		{Sequence: 2, Record: decided},
		{Sequence: 3, Record: committed},
	})
	if err != nil {
		t.Fatalf("extend baseline: %v", err)
	}
	if extended.LastSequence != 3 || len(extended.Records) != 1 {
		t.Fatalf("extended baseline = %+v", extended)
	}
	if extended.Records[0].LastSequence != 3 || extended.Records[0].Record != committed {
		t.Fatalf("latest baseline record = %+v, want committed record at sequence 3", extended.Records[0])
	}
	if err := ValidateHostArgumentTransactionRegistryWALTail(extended, nil); err != nil {
		t.Fatalf("extended baseline invalid: %v", err)
	}
}

func TestExtendHostArgumentTransactionRegistryWALBaselineRejectsInvalidTail(t *testing.T) {
	prepared := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "baseline-extend-invalid")
	baseline, err := BuildHostArgumentTransactionRegistryWALBaseline([]HostArgumentTransactionRegistryWALEntry{
		{Sequence: 1, Record: prepared},
	})
	if err != nil {
		t.Fatal(err)
	}
	abortedResolution := prepared.Resolution
	abortedResolution.State = HostArgumentTransactionResolutionAborted
	abortedResolution.AbortEvidenceAuthority = "host-wal"
	abortedResolution.AbortEvidenceReference = "baseline-extend-invalid"
	aborted, err := NewHostArgumentTransactionRegistryRecord(prepared.DomainIdentity, abortedResolution)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ExtendHostArgumentTransactionRegistryWALBaseline(baseline, []HostArgumentTransactionRegistryWALEntry{
		{Sequence: 2, Record: aborted},
	}); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("invalid tail error = %v, want corruption", err)
	}
}
