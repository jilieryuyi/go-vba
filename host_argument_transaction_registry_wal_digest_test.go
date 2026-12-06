package govba

import (
	"testing"
)

func TestHostArgumentTransactionWALPrefixDigestCanAdvanceIncrementally(t *testing.T) {
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "digest-first")
	secondResolution := first.Resolution
	secondResolution.State = HostArgumentTransactionResolutionCommitDecided
	secondResolution.CommitDecisionRecorded = true
	second, err := NewHostArgumentTransactionRegistryRecord(first.DomainIdentity, secondResolution)
	if err != nil {
		t.Fatal(err)
	}
	other := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "digest-other")
	entries := []HostArgumentTransactionRegistryWALEntry{
		{Sequence: 1, Record: first},
		{Sequence: 2, Record: second},
		{Sequence: 3, Record: other},
	}
	full, err := ComputeHostArgumentTransactionRegistryWALPrefixDigest(entries)
	if err != nil {
		t.Fatal(err)
	}
	prefix, err := ComputeHostArgumentTransactionRegistryWALPrefixDigest(entries[:1])
	if err != nil {
		t.Fatal(err)
	}
	incremental, err := AdvanceHostArgumentTransactionRegistryWALPrefixDigest(prefix, 1, entries[1:])
	if err != nil {
		t.Fatal(err)
	}
	if incremental != full {
		t.Fatalf("incremental digest %q != full digest %q", incremental, full)
	}
}

func TestHostArgumentTransactionWALPrefixDigestRejectsSequenceGap(t *testing.T) {
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "digest-gap")
	_, err := ComputeHostArgumentTransactionRegistryWALPrefixDigest([]HostArgumentTransactionRegistryWALEntry{
		{Sequence: 2, Record: record},
	})
	if err == nil {
		t.Fatal("digest accepted a prefix that did not begin at sequence one")
	}
	_, err = AdvanceHostArgumentTransactionRegistryWALPrefixDigest("", 0, []HostArgumentTransactionRegistryWALEntry{
		{Sequence: 2, Record: record},
	})
	if err == nil {
		t.Fatal("incremental digest accepted a sequence gap")
	}
}

func TestHostArgumentTransactionWALPrefixDigestRejectsMalformedPriorDigest(t *testing.T) {
	_, err := AdvanceHostArgumentTransactionRegistryWALPrefixDigest("not-a-digest", 4, nil)
	if err == nil {
		t.Fatal("digest accepted malformed prior digest")
	}
}
