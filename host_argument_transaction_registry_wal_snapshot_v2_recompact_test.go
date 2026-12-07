package govba

import (
	"reflect"
	"testing"
)

func TestBuildHostArgumentTransactionRegistryWALSnapshotV2FromBaselineAndTail(t *testing.T) {
	prepared := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "snapshot-v2-recompact")
	first := []HostArgumentTransactionRegistryWALEntry{{Sequence: 1, Record: prepared}}
	firstPayload, err := BuildHostArgumentTransactionRegistryWALSnapshotV2Payload(first, 0, "")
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
	other := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "snapshot-v2-recompact-other")
	tail := []HostArgumentTransactionRegistryWALEntry{
		{Sequence: 2, Record: decided},
		{Sequence: 3, Record: committed},
		{Sequence: 4, Record: other},
	}
	incremental, err := BuildHostArgumentTransactionRegistryWALSnapshotV2FromBaselineAndTail(
		firstPayload.Baseline, tail, firstPayload.Baseline.LastSequence, firstPayload.PrefixDigest,
	)
	if err != nil {
		t.Fatalf("build from compact baseline and tail: %v", err)
	}
	fullHistory := append(append([]HostArgumentTransactionRegistryWALEntry(nil), first...), tail...)
	full, err := BuildHostArgumentTransactionRegistryWALSnapshotV2Payload(fullHistory, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if incremental.PrefixDigest != full.PrefixDigest {
		t.Fatalf("incremental digest %q != full digest %q", incremental.PrefixDigest, full.PrefixDigest)
	}
	if !reflect.DeepEqual(incremental.Baseline, full.Baseline) {
		t.Fatalf("incremental baseline differs:\n%+v\n%+v", incremental.Baseline, full.Baseline)
	}
	if err := ValidateHostArgumentTransactionRegistryWALSnapshotV2Payload(incremental); err != nil {
		t.Fatalf("incremental snapshot invalid: %v", err)
	}
}
