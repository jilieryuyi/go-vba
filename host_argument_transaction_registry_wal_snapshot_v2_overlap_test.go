package govba

import (
	"errors"
	"testing"
)

func TestHostArgumentTransactionRegistryWALSnapshotV2ValidatesCompleteOverlap(t *testing.T) {
	prepared := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "v2-overlap-a")
	decidedResolution := prepared.Resolution
	decidedResolution.State = HostArgumentTransactionResolutionCommitDecided
	decidedResolution.CommitDecisionRecorded = true
	decided, err := NewHostArgumentTransactionRegistryRecord(prepared.DomainIdentity, decidedResolution)
	if err != nil {
		t.Fatal(err)
	}
	other := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "v2-overlap-b")
	entries := []HostArgumentTransactionRegistryWALEntry{
		{Sequence: 1, Record: prepared},
		{Sequence: 2, Record: decided},
		{Sequence: 3, Record: other},
	}
	previousDigest, err := ComputeHostArgumentTransactionRegistryWALPrefixDigest(entries[:1])
	if err != nil {
		t.Fatal(err)
	}
	payload, err := BuildHostArgumentTransactionRegistryWALSnapshotV2Payload(entries, 1, previousDigest)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateHostArgumentTransactionRegistryWALSnapshotV2Overlap(payload, entries); err != nil {
		t.Fatalf("complete pre-truncation overlap rejected: %v", err)
	}
}

func TestHostArgumentTransactionRegistryWALSnapshotV2RejectsIncompleteOrChangedOverlap(t *testing.T) {
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "v2-overlap-first")
	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "v2-overlap-second")
	entries := []HostArgumentTransactionRegistryWALEntry{
		{Sequence: 1, Record: first},
		{Sequence: 2, Record: second},
	}
	digest, err := ComputeHostArgumentTransactionRegistryWALPrefixDigest(entries)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := BuildHostArgumentTransactionRegistryWALSnapshotV2Payload(entries, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateHostArgumentTransactionRegistryWALSnapshotV2Overlap(payload, entries[:1]); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("truncated overlap error = %v, want corruption", err)
	}
	changed := append([]HostArgumentTransactionRegistryWALEntry(nil), entries...)
	changed[1].Record = newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "v2-overlap-replaced")
	if err := ValidateHostArgumentTransactionRegistryWALSnapshotV2Overlap(payload, changed); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("changed overlap error = %v, want corruption (original digest %s)", err, digest)
	}
}
