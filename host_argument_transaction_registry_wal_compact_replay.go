package govba

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"reflect"
)

// replayCompactSnapshotTail handles both crash windows around publishing a
// compact snapshot: the old WAL may still contain the complete original
// history, only the prior compact tail, or may already be truncated.
func (w *HostArgumentTransactionRegistryWAL) replayCompactSnapshotTail() error {
	info, err := w.file.Stat()
	if err != nil {
		return fmt.Errorf("govba: stat compact transaction WAL: %w", err)
	}
	size := info.Size()
	var offset int64
	var diskEntries []HostArgumentTransactionRegistryWALEntry
	var expected uint64
	var repairTailOffset int64
	var repairTail bool
	var discardWAL bool
	for offset < size {
		remaining := size - offset
		if remaining < 4 {
			repairTailOffset = offset
			repairTail = true
			break
		}
		var header [4]byte
		if _, err := w.file.ReadAt(header[:], offset); err != nil {
			return fmt.Errorf("govba: read compact WAL header: %w", err)
		}
		length := binary.BigEndian.Uint32(header[:])
		if length == 0 || length > hostArgumentTransactionRegistryWALMaxFrame {
			return fmt.Errorf("%w: invalid compact WAL frame length %d at offset %d", ErrHostArgumentTransactionWALCorrupt, length, offset)
		}
		frameSize := int64(4) + int64(length) + 4
		if remaining < frameSize {
			repairTailOffset = offset
			repairTail = true
			break
		}
		payload := make([]byte, int(length))
		if _, err := w.file.ReadAt(payload, offset+4); err != nil {
			return fmt.Errorf("govba: read compact WAL payload: %w", err)
		}
		var checksum [4]byte
		if _, err := w.file.ReadAt(checksum[:], offset+4+int64(length)); err != nil {
			return fmt.Errorf("govba: read compact WAL checksum: %w", err)
		}
		if binary.BigEndian.Uint32(checksum[:]) != crc32.ChecksumIEEE(payload) {
			return fmt.Errorf("%w: compact WAL checksum mismatch at offset %d", ErrHostArgumentTransactionWALCorrupt, offset)
		}
		var event hostArgumentTransactionRegistryWALEvent
		if err := decodeSingleWALSnapshotJSON(payload, &event); err != nil {
			return fmt.Errorf("%w: decode compact WAL event at offset %d: %v", ErrHostArgumentTransactionWALCorrupt, offset, err)
		}
		if event.Version != hostArgumentTransactionRegistryWALVersion {
			return fmt.Errorf("%w: unexpected compact WAL event version at offset %d", ErrHostArgumentTransactionWALCorrupt, offset)
		}
		if expected == 0 { expected = event.Sequence }
		if event.Sequence != expected {
			return fmt.Errorf("%w: compact WAL expected sequence %d, got %d", ErrHostArgumentTransactionWALCorrupt, expected, event.Sequence)
		}
		if err := ValidateHostArgumentTransactionRegistryRecord(event.Record); err != nil {
			return fmt.Errorf("%w: invalid compact WAL record at sequence %d: %v", ErrHostArgumentTransactionWALCorrupt, event.Sequence, err)
		}
		diskEntries = append(diskEntries, HostArgumentTransactionRegistryWALEntry{Sequence:event.Sequence, Record:event.Record})
		if expected == ^uint64(0) && offset+frameSize < size {
			return fmt.Errorf("%w: compact WAL sequence exhausted before end of file", ErrHostArgumentTransactionWALCorrupt)
		}
		expected++
		offset += frameSize
	}

	snapshot := w.snapshotV2Payload
	baselineSequence := snapshot.Baseline.LastSequence
	var postBaseline []HostArgumentTransactionRegistryWALEntry
	switch {
	case len(diskEntries) == 0:
		// Snapshot was published and WAL truncation completed.
	case diskEntries[0].Sequence == 1:
		if uint64(len(diskEntries)) < baselineSequence {
			// Snapshot publication (including directory sync) precedes WAL
			// truncation. A contiguous sequence-one prefix shorter than the
			// snapshot high-watermark is therefore a possible crash residue
			// from truncating the old WAL. The snapshot is authoritative; the
			// incomplete overlap is discarded rather than replayed. Still
			// validate every complete frame that survived the truncate: a
			// checksum-valid but semantically impossible prefix is corruption,
			// not a harmless crash residue.
			if err := ValidateHostArgumentTransactionRegistryWALEntries(diskEntries); err != nil {
				return err
			}
			discardWAL = true
			break
		}
		if baselineSequence > 0 {
			if err := validateHostArgumentTransactionRegistryWALSnapshotV2Overlap(snapshot, diskEntries[:int(baselineSequence)]); err != nil { return err }
		}
		postBaseline = diskEntries[int(baselineSequence):]
	case snapshot.PreviousSequence < baselineSequence &&
		diskEntries[0].Sequence == snapshot.PreviousSequence+1:
		required := baselineSequence - snapshot.PreviousSequence
		if uint64(len(diskEntries)) < required {
			// The old compact tail may itself have been partially truncated
			// after the new snapshot was durably published. The new snapshot
			// already contains the resulting baseline, so this shorter
			// contiguous prefix is safe to discard after transition checks.
			if err := ValidateHostArgumentTransactionRegistryWALTail(snapshot.PreviousBaseline, diskEntries); err != nil { return err }
			discardWAL = true
			break
		}
		priorTail := diskEntries[:int(required)]
		if err := ValidateHostArgumentTransactionRegistryWALTail(snapshot.PreviousBaseline, priorTail); err != nil { return err }
		digest, err := AdvanceHostArgumentTransactionRegistryWALPrefixDigest(snapshot.PreviousDigest, snapshot.PreviousSequence, priorTail)
		if err != nil { return err }
		if digest != snapshot.PrefixDigest {
			return fmt.Errorf("%w: prior-baseline WAL overlap digest mismatch", ErrHostArgumentTransactionWALCorrupt)
		}
		rebuilt, err := ExtendHostArgumentTransactionRegistryWALBaseline(snapshot.PreviousBaseline, priorTail)
		if err != nil { return err }
		if !reflect.DeepEqual(rebuilt, snapshot.Baseline) {
			return fmt.Errorf("%w: compact snapshot baseline does not match prior-baseline WAL overlap", ErrHostArgumentTransactionWALCorrupt)
		}
		postBaseline = diskEntries[int(required):]
	case baselineSequence < ^uint64(0) && diskEntries[0].Sequence == baselineSequence+1:
		postBaseline = diskEntries
	default:
		return fmt.Errorf("%w: compact WAL does not begin at a recognized snapshot boundary", ErrHostArgumentTransactionWALCorrupt)
	}

	if err := ValidateHostArgumentTransactionRegistryWALTail(snapshot.Baseline, postBaseline); err != nil { return err }
	if discardWAL {
		// The snapshot already includes every surviving frame in this
		// validated prefix. Leaving those frames in place would make a later
		// append start after stale sequence numbers, so the next recovery
		// would see a gap (for example, 1 followed by 3).
		if err := w.truncateTail(0); err != nil { return err }
	} else if repairTail {
		if err := w.truncateTail(repairTailOffset); err != nil { return err }
	}
	w.entries = append([]HostArgumentTransactionRegistryWALEntry(nil), postBaseline...)
	w.sequence = baselineSequence
	for _, entry := range postBaseline {
		key := hostArgumentTransactionRegistryWALBaselineKey{domain:entry.Record.DomainIdentity, id:entry.Record.Resolution.OperationID}
		w.currentRecords[key] = entry.Record
		w.sequence = entry.Sequence
	}
	return nil
}
