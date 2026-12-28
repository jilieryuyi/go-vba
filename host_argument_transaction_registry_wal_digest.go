package govba

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"reflect"
)

// hostArgumentTransactionRegistryWALSnapshotV2Payload stores compact operation
// state plus a hash-chain boundary for validating a pre-truncation WAL.
type hostArgumentTransactionRegistryWALSnapshotV2Payload struct {
	PreviousSequence uint64                                      `json:"previous_sequence"`
	PreviousDigest   string                                      `json:"previous_digest"`
	PreviousBaseline HostArgumentTransactionRegistryWALBaseline `json:"previous_baseline"`
	Baseline         HostArgumentTransactionRegistryWALBaseline `json:"baseline"`
	PrefixDigest     string                                      `json:"prefix_digest"`
}

func encodeHostArgumentTransactionRegistryWALFrame(entry HostArgumentTransactionRegistryWALEntry) ([]byte, error) {
	payload, err := json.Marshal(hostArgumentTransactionRegistryWALEvent{
		Version: hostArgumentTransactionRegistryWALVersion,
		Sequence: entry.Sequence,
		Record: entry.Record,
	})
	if err != nil {
		return nil, fmt.Errorf("govba: encode WAL digest frame: %w", err)
	}
	if len(payload) == 0 || len(payload) > hostArgumentTransactionRegistryWALMaxFrame {
		return nil, fmt.Errorf("%w: invalid WAL digest frame size", ErrHostArgumentTransactionWALCorrupt)
	}
	frame := make([]byte, 4+len(payload)+4)
	binary.BigEndian.PutUint32(frame[:4], uint32(len(payload)))
	copy(frame[4:], payload)
	binary.BigEndian.PutUint32(frame[4+len(payload):], crc32.ChecksumIEEE(payload))
	return frame, nil
}

func advanceHostArgumentTransactionRegistryWALDigest(previous string, entry HostArgumentTransactionRegistryWALEntry) (string, error) {
	var prior [sha256.Size]byte
	if previous != "" {
		decoded, err := hex.DecodeString(previous)
		if err != nil || len(decoded) != sha256.Size || hex.EncodeToString(decoded) != previous {
			return "", fmt.Errorf("%w: invalid WAL prefix digest", ErrHostArgumentTransactionWALCorrupt)
		}
		copy(prior[:], decoded)
	}
	frame, err := encodeHostArgumentTransactionRegistryWALFrame(entry)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	_, _ = hash.Write(prior[:])
	_, _ = hash.Write(frame)
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// BuildHostArgumentTransactionRegistryWALSnapshotV2Payload reduces a fully
// validated history to a compact baseline and extends the trusted prefix
// digest from the previous checkpoint boundary.
func BuildHostArgumentTransactionRegistryWALSnapshotV2Payload(
	entries []HostArgumentTransactionRegistryWALEntry,
	previousSequence uint64,
	previousDigest string,
) (hostArgumentTransactionRegistryWALSnapshotV2Payload, error) {
	baseline, err := BuildHostArgumentTransactionRegistryWALBaseline(entries)
	if err != nil {
		return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, err
	}
	if previousSequence > baseline.LastSequence {
		return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, fmt.Errorf("%w: previous checkpoint exceeds current history", ErrHostArgumentTransactionWALCorrupt)
	}
	if previousSequence == 0 && previousDigest != "" {
		return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, fmt.Errorf("%w: sequence-zero digest must be empty", ErrHostArgumentTransactionWALCorrupt)
	}
	if previousSequence > 0 {
		decoded, decodeErr := hex.DecodeString(previousDigest)
		if decodeErr != nil || len(decoded) != sha256.Size || hex.EncodeToString(decoded) != previousDigest {
			return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, fmt.Errorf("%w: invalid previous checkpoint digest", ErrHostArgumentTransactionWALCorrupt)
		}
		actualPreviousDigest, digestErr := ComputeHostArgumentTransactionRegistryWALPrefixDigest(entries[:int(previousSequence)])
		if digestErr != nil {
			return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, digestErr
		}
		if actualPreviousDigest != previousDigest {
			return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, fmt.Errorf("%w: previous checkpoint digest does not match supplied history", ErrHostArgumentTransactionWALCorrupt)
		}
	}
	var previousBaseline HostArgumentTransactionRegistryWALBaseline
	if previousSequence > 0 {
		previousBaseline, err = BuildHostArgumentTransactionRegistryWALBaseline(entries[:int(previousSequence)])
		if err != nil { return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, err }
	} else {
		// Keep the empty checkpoint baseline canonical: the current baseline
		// builder returns an empty, non-nil Records slice, so the previous
		// boundary must use the same representation when both are sequence 0.
		previousBaseline.Records = make([]HostArgumentTransactionRegistryWALBaselineRecord, 0)
	}
	tail := entries[previousSequence:]
	digest, err := AdvanceHostArgumentTransactionRegistryWALPrefixDigest(previousDigest, previousSequence, tail)
	if err != nil {
		return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, err
	}
	payload := hostArgumentTransactionRegistryWALSnapshotV2Payload{
		PreviousSequence: previousSequence,
		PreviousDigest: previousDigest,
		PreviousBaseline: previousBaseline,
		Baseline: baseline,
		PrefixDigest: digest,
	}
	if err := ValidateHostArgumentTransactionRegistryWALSnapshotV2Payload(payload); err != nil {
		return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, err
	}
	return payload, nil
}

// ValidateHostArgumentTransactionRegistryWALSnapshotV2Payload validates the
// compact baseline and the digest-chain metadata before a v2 snapshot is used.
func ValidateHostArgumentTransactionRegistryWALSnapshotV2Payload(payload hostArgumentTransactionRegistryWALSnapshotV2Payload) error {
	if err := ValidateHostArgumentTransactionRegistryWALTail(payload.Baseline, nil); err != nil {
		return err
	}
	if payload.PreviousSequence > payload.Baseline.LastSequence {
		return fmt.Errorf("%w: previous checkpoint exceeds current baseline", ErrHostArgumentTransactionWALCorrupt)
	}
	if payload.PreviousSequence == 0 {
		if payload.PreviousDigest != "" || payload.PreviousBaseline.LastSequence != 0 || len(payload.PreviousBaseline.Records) != 0 {
			return fmt.Errorf("%w: sequence-zero previous checkpoint must be empty", ErrHostArgumentTransactionWALCorrupt)
		}
	} else {
		decoded, err := hex.DecodeString(payload.PreviousDigest)
		if err != nil || len(decoded) != sha256.Size || hex.EncodeToString(decoded) != payload.PreviousDigest {
			return fmt.Errorf("%w: invalid previous checkpoint digest", ErrHostArgumentTransactionWALCorrupt)
		}
		if payload.PreviousBaseline.LastSequence != payload.PreviousSequence {
			return fmt.Errorf("%w: previous baseline sequence mismatch", ErrHostArgumentTransactionWALCorrupt)
		}
		if err := ValidateHostArgumentTransactionRegistryWALTail(payload.PreviousBaseline, nil); err != nil {
			return err
		}
	}
	if payload.Baseline.LastSequence == 0 {
		if payload.PrefixDigest != "" {
			return fmt.Errorf("%w: empty baseline must have empty prefix digest", ErrHostArgumentTransactionWALCorrupt)
		}
	} else {
		decoded, err := hex.DecodeString(payload.PrefixDigest)
		if err != nil || len(decoded) != sha256.Size || hex.EncodeToString(decoded) != payload.PrefixDigest {
			return fmt.Errorf("%w: invalid checkpoint prefix digest", ErrHostArgumentTransactionWALCorrupt)
		}
	}
	if payload.PreviousSequence == payload.Baseline.LastSequence {
		if payload.PreviousDigest != payload.PrefixDigest {
			return fmt.Errorf("%w: unchanged checkpoint boundary has a changed digest", ErrHostArgumentTransactionWALCorrupt)
		}
		if !reflect.DeepEqual(payload.PreviousBaseline, payload.Baseline) {
			return fmt.Errorf("%w: unchanged checkpoint boundary has a changed baseline", ErrHostArgumentTransactionWALCorrupt)
		}
	}
	return nil
}

// validateHostArgumentTransactionRegistryWALSnapshotV2Overlap verifies a
// pre-truncation WAL against a v2 snapshot. The overlap must contain the
// complete history from sequence one through the snapshot high-watermark.
// This deliberately rejects a suffix-only or truncated overlap: without the
// complete prefix, the snapshot's digest boundary cannot be independently
// reconstructed from the WAL bytes.
func validateHostArgumentTransactionRegistryWALSnapshotV2Overlap(
	payload hostArgumentTransactionRegistryWALSnapshotV2Payload,
	overlap []HostArgumentTransactionRegistryWALEntry,
) error {
	if err := ValidateHostArgumentTransactionRegistryWALSnapshotV2Payload(payload); err != nil {
		return err
	}
	if uint64(len(overlap)) != payload.Baseline.LastSequence {
		return fmt.Errorf("%w: snapshot overlap has %d entries, want complete prefix of %d",
			ErrHostArgumentTransactionWALCorrupt, len(overlap), payload.Baseline.LastSequence)
	}
	if err := ValidateHostArgumentTransactionRegistryWALEntries(overlap); err != nil {
		return fmt.Errorf("%w: invalid snapshot overlap history: %v", ErrHostArgumentTransactionWALCorrupt, err)
	}
	for index, entry := range overlap {
		if entry.Sequence != uint64(index+1) {
			return fmt.Errorf("%w: non-contiguous snapshot overlap at index %d", ErrHostArgumentTransactionWALCorrupt, index)
		}
	}
	boundary := int(payload.PreviousSequence)
	if uint64(boundary) != payload.PreviousSequence || boundary > len(overlap) {
		return fmt.Errorf("%w: snapshot overlap boundary is out of range", ErrHostArgumentTransactionWALCorrupt)
	}
	previousDigest, err := ComputeHostArgumentTransactionRegistryWALPrefixDigest(overlap[:boundary])
	if err != nil {
		return err
	}
	if previousDigest != payload.PreviousDigest {
		return fmt.Errorf("%w: snapshot overlap previous digest mismatch", ErrHostArgumentTransactionWALCorrupt)
	}
	finalDigest, err := AdvanceHostArgumentTransactionRegistryWALPrefixDigest(
		previousDigest, payload.PreviousSequence, overlap[boundary:],
	)
	if err != nil {
		return err
	}
	if finalDigest != payload.PrefixDigest {
		return fmt.Errorf("%w: snapshot overlap prefix digest mismatch", ErrHostArgumentTransactionWALCorrupt)
	}
	return nil
}

// ComputeHostArgumentTransactionRegistryWALPrefixDigest computes the digest
// chain for a complete journal prefix beginning at sequence one.
func ComputeHostArgumentTransactionRegistryWALPrefixDigest(entries []HostArgumentTransactionRegistryWALEntry) (string, error) {
	var digest string
	for index, entry := range entries {
		expected := uint64(index + 1)
		if entry.Sequence != expected {
			return "", fmt.Errorf("%w: digest input sequence %d, expected %d", ErrHostArgumentTransactionWALCorrupt, entry.Sequence, expected)
		}
		if err := ValidateHostArgumentTransactionRegistryRecord(entry.Record); err != nil {
			return "", fmt.Errorf("%w: invalid digest input record: %v", ErrHostArgumentTransactionWALCorrupt, err)
		}
		var err error
		digest, err = advanceHostArgumentTransactionRegistryWALDigest(digest, entry)
		if err != nil {
			return "", err
		}
	}
	return digest, nil
}

// AdvanceHostArgumentTransactionRegistryWALPrefixDigest extends a trusted
// digest over a contiguous suffix immediately following previousSequence.
func AdvanceHostArgumentTransactionRegistryWALPrefixDigest(previous string, previousSequence uint64, tail []HostArgumentTransactionRegistryWALEntry) (string, error) {
	if previousSequence == 0 && previous != "" {
		return "", fmt.Errorf("%w: sequence-zero digest must be empty", ErrHostArgumentTransactionWALCorrupt)
	}
	if previousSequence > 0 {
		decoded, err := hex.DecodeString(previous)
		if err != nil || len(decoded) != sha256.Size || hex.EncodeToString(decoded) != previous {
			return "", fmt.Errorf("%w: invalid previous WAL prefix digest", ErrHostArgumentTransactionWALCorrupt)
		}
	}
	if previousSequence == ^uint64(0) && len(tail) > 0 {
		return "", fmt.Errorf("%w: WAL prefix sequence exhausted", ErrHostArgumentTransactionWALCorrupt)
	}
	digest := previous
	expected := previousSequence + 1
	for index, entry := range tail {
		if entry.Sequence != expected {
			return "", fmt.Errorf("%w: WAL digest expected sequence %d, got %d", ErrHostArgumentTransactionWALCorrupt, expected, entry.Sequence)
		}
		var err error
		digest, err = advanceHostArgumentTransactionRegistryWALDigest(digest, entry)
		if err != nil {
			return "", err
		}
		if expected == ^uint64(0) && index < len(tail)-1 {
			return "", fmt.Errorf("%w: WAL prefix sequence exhausted", ErrHostArgumentTransactionWALCorrupt)
		}
		expected++
	}
	return digest, nil
}

const hostArgumentTransactionRegistryWALSnapshotV2Version uint32 = 2

func encodeHostArgumentTransactionRegistryWALSnapshotV2(payload hostArgumentTransactionRegistryWALSnapshotV2Payload) ([]byte, error) {
	if err := ValidateHostArgumentTransactionRegistryWALSnapshotV2Payload(payload); err != nil {
		return nil, err
	}
	encodedPayload, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("govba: encode compact WAL snapshot payload: %w", err)
	}
	envelope, err := json.Marshal(hostArgumentTransactionRegistryWALSnapshotEnvelope{
		Version: hostArgumentTransactionRegistryWALSnapshotV2Version,
		Checksum: crc32.ChecksumIEEE(encodedPayload),
		Payload: encodedPayload,
	})
	if err != nil {
		return nil, fmt.Errorf("govba: encode compact WAL snapshot envelope: %w", err)
	}
	return envelope, nil
}

func decodeHostArgumentTransactionRegistryWALSnapshotV2(data []byte) (hostArgumentTransactionRegistryWALSnapshotV2Payload, error) {
	var envelope hostArgumentTransactionRegistryWALSnapshotEnvelope
	if err := decodeSingleWALSnapshotJSON(data, &envelope); err != nil {
		return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, fmt.Errorf("%w: decode compact snapshot envelope: %v", ErrHostArgumentTransactionWALCorrupt, err)
	}
	if envelope.Version != hostArgumentTransactionRegistryWALSnapshotV2Version ||
		crc32.ChecksumIEEE(envelope.Payload) != envelope.Checksum {
		return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, fmt.Errorf("%w: invalid compact snapshot version or checksum", ErrHostArgumentTransactionWALCorrupt)
	}
	var payload hostArgumentTransactionRegistryWALSnapshotV2Payload
	if err := decodeSingleWALSnapshotJSON(envelope.Payload, &payload); err != nil {
		return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, fmt.Errorf("%w: decode compact snapshot payload: %v", ErrHostArgumentTransactionWALCorrupt, err)
	}
	if err := ValidateHostArgumentTransactionRegistryWALSnapshotV2Payload(payload); err != nil {
		return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, err
	}
	return payload, nil
}


// BuildHostArgumentTransactionRegistryWALSnapshotV2FromBaselineAndTail builds
// the next compact snapshot without requiring discarded historical entries.
// The supplied baseline must be the exact trusted digest boundary represented
// by previousSequence and previousDigest.
func BuildHostArgumentTransactionRegistryWALSnapshotV2FromBaselineAndTail(
	baseline HostArgumentTransactionRegistryWALBaseline,
	tail []HostArgumentTransactionRegistryWALEntry,
	previousSequence uint64,
	previousDigest string,
) (hostArgumentTransactionRegistryWALSnapshotV2Payload, error) {
	if baseline.LastSequence != previousSequence {
		return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, fmt.Errorf("%w: prior digest boundary does not match baseline high-watermark", ErrHostArgumentTransactionWALCorrupt)
	}
	// Keep sequence-zero baselines canonical across the initial builder and
	// incremental checkpoint path. The latter may receive a zero-value
	// baseline whose Records slice is nil.
	if previousSequence == 0 {
		baseline.Records = make([]HostArgumentTransactionRegistryWALBaselineRecord, 0)
	}
	if err := ValidateHostArgumentTransactionRegistryWALTail(baseline, nil); err != nil {
		return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, err
	}
	if previousSequence == 0 {
		if previousDigest != "" {
			return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, fmt.Errorf("%w: sequence-zero digest must be empty", ErrHostArgumentTransactionWALCorrupt)
		}
	} else {
		decoded, err := hex.DecodeString(previousDigest)
		if err != nil || len(decoded) != sha256.Size || hex.EncodeToString(decoded) != previousDigest {
			return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, fmt.Errorf("%w: invalid previous checkpoint digest", ErrHostArgumentTransactionWALCorrupt)
		}
	}
	if err := ValidateHostArgumentTransactionRegistryWALTail(baseline, tail); err != nil {
		return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, err
	}
	extended, err := ExtendHostArgumentTransactionRegistryWALBaseline(baseline, tail)
	if err != nil {
		return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, err
	}
	if extended.LastSequence == 0 {
		extended.Records = make([]HostArgumentTransactionRegistryWALBaselineRecord, 0)
	}
	digest, err := AdvanceHostArgumentTransactionRegistryWALPrefixDigest(previousDigest, previousSequence, tail)
	if err != nil {
		return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, err
	}
	payload := hostArgumentTransactionRegistryWALSnapshotV2Payload{
		PreviousSequence: previousSequence,
		PreviousDigest: previousDigest,
		PreviousBaseline: baseline,
		Baseline: extended,
		PrefixDigest: digest,
	}
	if err := ValidateHostArgumentTransactionRegistryWALSnapshotV2Payload(payload); err != nil {
		return hostArgumentTransactionRegistryWALSnapshotV2Payload{}, err
	}
	return payload, nil
}
