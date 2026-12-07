package govba

import (
	"strings"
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


func TestHostArgumentTransactionWALPrefixDigestRejectsNonCanonicalHex(t *testing.T) {
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "digest-canonical-first")
	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "digest-canonical-second")
	entries := []HostArgumentTransactionRegistryWALEntry{
		{Sequence: 1, Record: first},
		{Sequence: 2, Record: second},
	}
	prefix, err := ComputeHostArgumentTransactionRegistryWALPrefixDigest(entries[:1])
	if err != nil {
		t.Fatal(err)
	}
	upper := strings.ToUpper(prefix)
	if upper == prefix {
		t.Fatal("test digest unexpectedly contains no hexadecimal letters")
	}
	if _, err := AdvanceHostArgumentTransactionRegistryWALPrefixDigest(upper, 1, entries[1:]); err == nil {
		t.Fatal("incremental digest accepted uppercase, non-canonical prior digest")
	}
	payload, err := BuildHostArgumentTransactionRegistryWALSnapshotV2Payload(entries, 1, prefix)
	if err != nil {
		t.Fatal(err)
	}
	payload.PreviousDigest = upper
	if err := ValidateHostArgumentTransactionRegistryWALSnapshotV2Payload(payload); err == nil {
		t.Fatal("snapshot validation accepted uppercase, non-canonical previous digest")
	}
}
