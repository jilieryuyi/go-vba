package govba

import (
	"errors"
	"reflect"
	"testing"
)

func TestBuildHostArgumentTransactionRegistryWALSnapshotV2Payload(t *testing.T) {
	prepared := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "snapshot-v2-a")
	decidedResolution := prepared.Resolution
	decidedResolution.State = HostArgumentTransactionResolutionCommitDecided
	decidedResolution.CommitDecisionRecorded = true
	decided, err := NewHostArgumentTransactionRegistryRecord(prepared.DomainIdentity, decidedResolution)
	if err != nil {
		t.Fatal(err)
	}
	other := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "snapshot-v2-b")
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
	if payload.Baseline.LastSequence != 3 || len(payload.Baseline.Records) != 2 {
		t.Fatalf("compact baseline = %+v", payload.Baseline)
	}
	fullDigest, err := ComputeHostArgumentTransactionRegistryWALPrefixDigest(entries)
	if err != nil {
		t.Fatal(err)
	}
	if payload.PrefixDigest != fullDigest {
		t.Fatalf("v2 prefix digest = %q, want %q", payload.PrefixDigest, fullDigest)
	}
	if err := ValidateHostArgumentTransactionRegistryWALSnapshotV2Payload(payload); err != nil {
		t.Fatalf("valid v2 payload rejected: %v", err)
	}
}

func TestValidateHostArgumentTransactionRegistryWALSnapshotV2PayloadRejectsInvalidDigestMetadata(t *testing.T) {
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "snapshot-v2-invalid")
	baseline, err := BuildHostArgumentTransactionRegistryWALBaseline([]HostArgumentTransactionRegistryWALEntry{
		{Sequence: 1, Record: record},
	})
	if err != nil {
		t.Fatal(err)
	}
	err = ValidateHostArgumentTransactionRegistryWALSnapshotV2Payload(hostArgumentTransactionRegistryWALSnapshotV2Payload{
		Baseline: baseline,
		PrefixDigest: "bad-digest",
	})
	if !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("invalid digest metadata error = %v", err)
	}
}

func TestHostArgumentTransactionRegistryWALSnapshotV2CodecRoundTrip(t *testing.T) {
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "snapshot-v2-codec")
	entries := []HostArgumentTransactionRegistryWALEntry{{Sequence: 1, Record: record}}
	payload, err := BuildHostArgumentTransactionRegistryWALSnapshotV2Payload(entries, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := encodeHostArgumentTransactionRegistryWALSnapshotV2(payload)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decodeHostArgumentTransactionRegistryWALSnapshotV2(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded, payload) {
		t.Fatalf("decoded payload differs:\n%+v\n%+v", decoded, payload)
	}
	encoded[len(encoded)-1] ^= 1
	if _, err := decodeHostArgumentTransactionRegistryWALSnapshotV2(encoded); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("tampered snapshot error = %v", err)
	}
}

func TestValidateHostArgumentTransactionRegistryWALSnapshotV2PayloadRejectsChangedDigestAtSameBoundary(t *testing.T) {
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "snapshot-v2-same-boundary")
	entries := []HostArgumentTransactionRegistryWALEntry{{Sequence: 1, Record: record}}
	digest, err := ComputeHostArgumentTransactionRegistryWALPrefixDigest(entries)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := BuildHostArgumentTransactionRegistryWALSnapshotV2Payload(entries, 1, digest)
	if err != nil {
		t.Fatal(err)
	}
	payload.PrefixDigest = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if err := ValidateHostArgumentTransactionRegistryWALSnapshotV2Payload(payload); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("changed digest at unchanged boundary error = %v", err)
	}
}

func TestBuildHostArgumentTransactionRegistryWALSnapshotV2RejectsUnmatchedPreviousDigest(t *testing.T) {
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "snapshot-v2-prior-a")
	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "snapshot-v2-prior-b")
	entries := []HostArgumentTransactionRegistryWALEntry{
		{Sequence: 1, Record: first},
		{Sequence: 2, Record: second},
	}
	wrongPrefix, err := ComputeHostArgumentTransactionRegistryWALPrefixDigest([]HostArgumentTransactionRegistryWALEntry{
		{Sequence: 1, Record: second},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildHostArgumentTransactionRegistryWALSnapshotV2Payload(entries, 1, wrongPrefix); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("builder accepted mismatched prior digest: %v", err)
	}
}
