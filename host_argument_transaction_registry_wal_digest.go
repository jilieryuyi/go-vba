package govba

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/crc32"
)

// hostArgumentTransactionRegistryWALSnapshotV2Payload stores compact operation
// state plus a hash-chain boundary for validating a pre-truncation WAL.
type hostArgumentTransactionRegistryWALSnapshotV2Payload struct {
	PreviousSequence uint64                                      `json:"previous_sequence"`
	PreviousDigest   string                                      `json:"previous_digest"`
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
		if err != nil || len(decoded) != sha256.Size {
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
		if err != nil || len(decoded) != sha256.Size {
			return "", fmt.Errorf("%w: invalid previous WAL prefix digest", ErrHostArgumentTransactionWALCorrupt)
		}
	}
	if previousSequence == ^uint64(0) && len(tail) > 0 {
		return "", fmt.Errorf("%w: WAL prefix sequence exhausted", ErrHostArgumentTransactionWALCorrupt)
	}
	digest := previous
	expected := previousSequence + 1
	for _, entry := range tail {
		if entry.Sequence != expected {
			return "", fmt.Errorf("%w: WAL digest expected sequence %d, got %d", ErrHostArgumentTransactionWALCorrupt, expected, entry.Sequence)
		}
		var err error
		digest, err = advanceHostArgumentTransactionRegistryWALDigest(digest, entry)
		if err != nil {
			return "", err
		}
		expected++
	}
	return digest, nil
}
