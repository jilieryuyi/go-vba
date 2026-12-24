package govba

import (
	"errors"
	"fmt"
	"io"
)

// CompactCheckpoint publishes a Snapshot v2 containing only the latest
// operation state plus a sequence/digest boundary, then truncates the WAL.
// Unlike Checkpoint, it intentionally discards historical event enumeration.
// CurrentRecords remains available; Entries returns
// ErrHostArgumentTransactionWALHistoryUnavailable after compaction.
func (w *HostArgumentTransactionRegistryWAL) CompactCheckpoint() (uint64, error) {
	w.lock.Lock()
	defer w.lock.Unlock()
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed { return 0, ErrHostArgumentTransactionWALClosed }
	if w.poisoned { return 0, ErrHostArgumentTransactionWALPoisoned }
	if !w.compactCheckpointEnabled { return 0, ErrHostArgumentTransactionWALCompactCheckpointUnverified }
	if err := w.refreshFromDiskIfChanged(); err != nil {
		w.poisoned = true
		return 0, err
	}

	var payload hostArgumentTransactionRegistryWALSnapshotV2Payload
	var err error
	if w.snapshotV2 {
		payload, err = BuildHostArgumentTransactionRegistryWALSnapshotV2FromBaselineAndTail(
			w.snapshotV2Payload.Baseline,
			w.entries,
			w.snapshotV2Payload.Baseline.LastSequence,
			w.snapshotV2Payload.PrefixDigest,
		)
	} else {
		payload, err = BuildHostArgumentTransactionRegistryWALSnapshotV2Payload(w.entries, 0, "")
	}
	if err != nil { return 0, err }
	encoded, err := encodeHostArgumentTransactionRegistryWALSnapshotV2(payload)
	if err != nil { return 0, err }

	publishSnapshot := w.publishSnapshot
	if publishSnapshot == nil {
		publishSnapshot = func(snapshotPath string, data []byte) error {
			return writeAtomicWALSnapshotRelativeToWAL(w.directory, w.path, w.file, snapshotPath, data)
		}
	}
	if err := publishSnapshot(w.path+".snapshot", encoded); err != nil {
		// Publication can fail after rename (for example, directory Sync).
		// The WAL has not been truncated, so this live handle must retain its
		// complete in-memory history. Remember the visible disk generation to
		// prevent Entries/Append from replacing that history with the compact
		// snapshot; a newly opened handle will still recover from the snapshot.
		if stateErr := w.rememberDiskState(); stateErr != nil {
			w.poisoned = true
			return 0, errors.Join(err, fmt.Errorf("govba: remember WAL after compact snapshot publication failure: %w", stateErr))
		}
		return 0, err
	}

	truncateFile := w.truncateFile
	if truncateFile == nil { truncateFile = w.file.Truncate }
	if err := truncateFile(0); err != nil {
		w.poisoned = true
		return 0, fmt.Errorf("govba: truncate compact-checkpointed WAL: %w", err)
	}
	if _, err := w.file.Seek(0, io.SeekStart); err != nil {
		w.poisoned = true
		return 0, err
	}
	syncFile := w.syncFile
	if syncFile == nil { syncFile = w.file.Sync }
	if err := syncFile(); err != nil {
		w.poisoned = true
		return 0, fmt.Errorf("govba: sync compact-checkpointed WAL: %w", err)
	}
	if _, err := w.file.Seek(0, io.SeekEnd); err != nil {
		w.poisoned = true
		return 0, err
	}

	w.snapshotV2 = true
	w.snapshotV2Payload = payload
	w.historyAvailable = false
	w.entries = nil
	w.currentRecords = make(map[hostArgumentTransactionRegistryWALBaselineKey]HostArgumentTransactionRegistryRecord, len(payload.Baseline.Records))
	for _, item := range payload.Baseline.Records {
		key := hostArgumentTransactionRegistryWALBaselineKey{domain:item.Record.DomainIdentity, id:item.Record.Resolution.OperationID}
		w.currentRecords[key] = item.Record
	}
	w.sequence = payload.Baseline.LastSequence
	if err := w.rememberDiskState(); err != nil {
		w.poisoned = true
		return 0, err
	}
	return w.sequence, nil
}
