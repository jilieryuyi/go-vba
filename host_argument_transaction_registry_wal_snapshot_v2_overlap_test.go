package govba

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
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
	if err := validateHostArgumentTransactionRegistryWALSnapshotV2Overlap(payload, entries); err != nil {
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
	if err := validateHostArgumentTransactionRegistryWALSnapshotV2Overlap(payload, entries[:1]); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("truncated overlap error = %v, want corruption", err)
	}
	changed := append([]HostArgumentTransactionRegistryWALEntry(nil), entries...)
	changed[1].Record = newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "v2-overlap-replaced")
	if err := validateHostArgumentTransactionRegistryWALSnapshotV2Overlap(payload, changed); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("changed overlap error = %v, want corruption (original digest %s)", err, digest)
	}
}


func TestCompactWALReplayRejectsDuplicateJSONKeysInChecksummedFrame(t *testing.T) {
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-replay-duplicate-key")
	entries := []HostArgumentTransactionRegistryWALEntry{{Sequence: 1, Record: record}}
	snapshot, err := BuildHostArgumentTransactionRegistryWALSnapshotV2Payload(entries, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	event := hostArgumentTransactionRegistryWALEvent{
		Version: hostArgumentTransactionRegistryWALVersion,
		Sequence: 1,
		Record: record,
	}
	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	payload = bytes.Replace(payload, []byte(`{"version":1,`), []byte(`{"version":1,"version":1,`), 1)
	if !bytes.Contains(payload, []byte(`"version":1,"version":1`)) {
		t.Fatalf("failed to construct duplicate-key WAL event: %s", payload)
	}
	frame := make([]byte, 4+len(payload)+4)
	binary.BigEndian.PutUint32(frame[:4], uint32(len(payload)))
	copy(frame[4:], payload)
	binary.BigEndian.PutUint32(frame[4+len(payload):], crc32.ChecksumIEEE(payload))
	path := filepath.Join(t.TempDir(), "registry.wal")
	if err := os.WriteFile(path, frame, 0600); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	wal := &HostArgumentTransactionRegistryWAL{
		file: file,
		snapshotV2: true,
		snapshotV2Payload: snapshot,
	}
	if err := wal.replayCompactSnapshotTail(); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("compact replay error = %v, want WAL corruption", err)
	}
}


func writeCompactReplayTestFrame(t *testing.T, path string, event hostArgumentTransactionRegistryWALEvent, corruptChecksum bool) {
	t.Helper()
	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	frame := make([]byte, 4+len(payload)+4)
	binary.BigEndian.PutUint32(frame[:4], uint32(len(payload)))
	copy(frame[4:], payload)
	checksum := crc32.ChecksumIEEE(payload)
	if corruptChecksum {
		checksum ^= 0xffffffff
	}
	binary.BigEndian.PutUint32(frame[4+len(payload):], checksum)
	if err := os.WriteFile(path, frame, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestCompactWALReplayRejectsChangedRecordAtMatchingOverlapSequence(t *testing.T) {
	expected := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-overlap-expected")
	snapshot, err := BuildHostArgumentTransactionRegistryWALSnapshotV2Payload(
		[]HostArgumentTransactionRegistryWALEntry{{Sequence: 1, Record: expected}}, 0, "",
	)
	if err != nil {
		t.Fatal(err)
	}
	// Keep the frame sequence and checksum valid, but substitute a different
	// operation record. Sequence continuity alone must not authenticate overlap.
	changed := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-overlap-substituted")
	path := filepath.Join(t.TempDir(), "registry.wal")
	writeCompactReplayTestFrame(t, path, hostArgumentTransactionRegistryWALEvent{
		Version: hostArgumentTransactionRegistryWALVersion,
		Sequence: 1,
		Record: changed,
	}, false)
	file, err := os.OpenFile(path, os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	wal := &HostArgumentTransactionRegistryWAL{
		file: file,
		snapshotV2: true,
		snapshotV2Payload: snapshot,
	}
	if err := wal.replayCompactSnapshotTail(); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("compact replay error = %v, want corruption for divergent overlap", err)
	}
}

func TestCompactWALReplayRejectsChecksumCorruptionInTruncatedOverlapFrame(t *testing.T) {
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "compact-overlap-truncated-checksum")
	snapshot, err := BuildHostArgumentTransactionRegistryWALSnapshotV2Payload(
		[]HostArgumentTransactionRegistryWALEntry{{Sequence: 1, Record: record}}, 0, "",
	)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "registry.wal")
	writeCompactReplayTestFrame(t, path, hostArgumentTransactionRegistryWALEvent{
		Version: hostArgumentTransactionRegistryWALVersion,
		Sequence: 1,
		Record: record,
	}, true)
	file, err := os.OpenFile(path, os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	wal := &HostArgumentTransactionRegistryWAL{
		file: file,
		snapshotV2: true,
		snapshotV2Payload: snapshot,
	}
	if err := wal.replayCompactSnapshotTail(); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("compact replay error = %v, want corruption for bad overlap checksum", err)
	}
}
