package govba

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"sync"
	"time"
)

const (
	hostArgumentTransactionRegistryWALVersion uint32 = 1
	hostArgumentTransactionRegistryWALSnapshotVersion uint32 = 1
	hostArgumentTransactionRegistryWALMaxFrame = 16 << 20
)

var (
	ErrHostArgumentTransactionWALCorrupt = errors.New("govba: corrupt Host argument transaction WAL")
	ErrHostArgumentTransactionWALClosed  = errors.New("govba: Host argument transaction WAL is closed")
	ErrHostArgumentTransactionWALPoisoned = errors.New("govba: Host argument transaction WAL requires reopen after uncertain append")
	ErrHostArgumentTransactionWALHistoryUnavailable = errors.New("govba: complete WAL history is unavailable after compact checkpoint")
	ErrHostArgumentTransactionWALCompactCheckpointUnverified = errors.New("govba: compact checkpoint is gated until recovery tests pass on supported platforms")
	ErrHostArgumentTransactionWALPathReplaced = errors.New("govba: transaction WAL path now refers to a different file; reopen the journal")
)

type hostArgumentTransactionRegistryWALEvent struct {
	Version uint32 `json:"version"`
	Sequence uint64 `json:"sequence"`
	Record HostArgumentTransactionRegistryRecord `json:"record"`
}

// HostArgumentTransactionRegistryWALEntry is one validated, ordered registry
// update recovered from the append-only journal.
type HostArgumentTransactionRegistryWALEntry struct {
	Sequence uint64
	Record HostArgumentTransactionRegistryRecord
}

// HostArgumentTransactionRegistryWAL is an append-only, checksummed journal
// for registry records. A fail-closed writer lease excludes independent
// processes; handles in one process share a reference-counted lease and path
// mutex. A failed Sync poisons the instance because durability is uncertain.
type HostArgumentTransactionRegistryWAL struct {
	mu sync.Mutex
	path string
	file *os.File
	directory *os.File
	lock *sync.Mutex
	sequence uint64
	closed bool
	poisoned bool
	entries []HostArgumentTransactionRegistryWALEntry
	snapshotV2 bool
	snapshotV2Payload hostArgumentTransactionRegistryWALSnapshotV2Payload
	compactCheckpointEnabled bool
	writerLease *hostArgumentTransactionWALWriterLease
	historyAvailable bool
	currentRecords map[hostArgumentTransactionRegistryWALBaselineKey]HostArgumentTransactionRegistryRecord
	loaded bool
	loadedWALSize int64
	loadedWALModTime time.Time
	loadedSnapshotInfo os.FileInfo
	writeFrame func([]byte) error
	syncFile func() error
	publishSnapshot func(string, []byte) error
	truncateFile func(int64) error
	truncateTailFn func(int64) error
	rememberDiskStateFn func() error
}

// OpenHostArgumentTransactionRegistryWAL opens the journal, replays valid
// frames, and truncates only an incomplete final frame. A complete frame with
// a checksum, sequence, version, or record error is treated as corruption.
//
// The WAL and its writer-lease marker are filesystem coordination state. Their
// parent directory must be writable only by principals trusted to participate
// in WAL coordination. The lease protects against cooperating independent
// processes, not a hostile process that can rename or replace entries in the
// same directory. Newly created directories use mode 0700, but existing
// directory permissions and ACLs are not tightened or validated here.
func OpenHostArgumentTransactionRegistryWAL(path string) (*HostArgumentTransactionRegistryWAL, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: WAL path is required", ErrInvalidHostArgumentTransaction)
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("govba: resolve transaction WAL path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		return nil, fmt.Errorf("govba: create transaction WAL directory: %w", err)
	}
	absolute, err = canonicalHostArgumentTransactionWALPath(absolute)
	if err != nil {
		return nil, fmt.Errorf("govba: canonicalize transaction WAL path: %w", err)
	}
	lease, err := acquireHostArgumentTransactionWALWriterLease(absolute)
	if err != nil {
		return nil, err
	}
	leaseOwned := true
	defer func() {
		if leaseOwned {
			_ = releaseHostArgumentTransactionWALWriterLease(absolute, lease)
		}
	}()
	lock := hostArgumentTransactionFileLock(absolute)
	lock.Lock()
	defer lock.Unlock()
	directory, file, err := openHostArgumentTransactionWALFiles(absolute)
	if err != nil {
		return nil, fmt.Errorf("govba: open transaction WAL: %w", err)
	}
	if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, absolute, file); err != nil {
		_ = file.Close()
		_ = directory.Close()
		return nil, err
	}
	if err := file.Chmod(0600); err != nil {
		_ = file.Close()
		_ = directory.Close()
		return nil, fmt.Errorf("govba: set transaction WAL permissions: %w", err)
	}
	wal := &HostArgumentTransactionRegistryWAL{path:absolute, file:file, directory:directory, lock:lock, writerLease:lease}
	if err := wal.refreshFromDiskIfChanged(); err != nil {
		_ = file.Close()
		_ = directory.Close()
		return nil, err
	}
	leaseOwned = false
	return wal, nil
}

// HostArgumentTransactionRegistryWALDurability describes implementation-level
// persistence capabilities of the append-only registry WAL. The directory
// sync flag applies to checkpoint publication/removal, not ordinary appends.
type HostArgumentTransactionRegistryWALDurability struct {
	AppendOnlyJournal bool
	FileContentSync bool
	DirectoryEntrySync bool
	DirectorySyncMode HostArgumentTransactionDirectorySyncMode
}

// HostArgumentTransactionRegistryWALState is an instantaneous lifecycle
// snapshot. Configured describes a successfully opened handle's identity;
// Open, Closed, and Poisoned describe its current operational state.
type HostArgumentTransactionRegistryWALState struct {
	Configured bool
	Open bool
	Closed bool
	Poisoned bool
}

// State returns a race-safe lifecycle snapshot without filesystem I/O.
func (w *HostArgumentTransactionRegistryWAL) State() HostArgumentTransactionRegistryWALState {
	if w == nil {
		return HostArgumentTransactionRegistryWALState{}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	state := HostArgumentTransactionRegistryWALState{
		Configured: w.path != "" && w.file != nil,
		Closed: w.closed,
		Poisoned: w.poisoned,
	}
	state.Open = state.Configured && !state.Closed
	return state
}

// VerifyPathIdentity checks whether the configured path still names the file held by this WAL handle. Unlike State, it performs filesystem I/O and never repairs or reopens a replaced path.
func (w *HostArgumentTransactionRegistryWAL) VerifyPathIdentity() error {
	if w == nil { return fmt.Errorf("%w: WAL is required", ErrInvalidHostArgumentTransaction) }
	w.mu.Lock()
	lock := w.lock
	w.mu.Unlock()
	if lock == nil { return fmt.Errorf("%w: WAL handle is not initialized", ErrInvalidHostArgumentTransaction) }
	lock.Lock()
	defer lock.Unlock()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.file == nil { return ErrHostArgumentTransactionWALClosed }
	handleInfo, err := w.file.Stat()
	if err != nil { return fmt.Errorf("govba: stat open transaction WAL: %w", err) }
	// Reuse the platform helper so Linux verifies the entry through the pinned
	// directory handle instead of the replaceable pathname.
	return verifyHostArgumentTransactionWALAtDirectory(w.directory, w.path, w.file, handleInfo)
}

// DurabilityCapabilities reports the WAL's implementation capabilities.
// A nil or unopened WAL reports no capabilities.
func (w *HostArgumentTransactionRegistryWAL) DurabilityCapabilities() HostArgumentTransactionRegistryWALDurability {
	if w == nil {
		return HostArgumentTransactionRegistryWALDurability{}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.path == "" || w.file == nil {
		return HostArgumentTransactionRegistryWALDurability{}
	}
	return HostArgumentTransactionRegistryWALDurability{
		AppendOnlyJournal: true,
		FileContentSync: true,
		DirectoryEntrySync: walSnapshotDirectorySyncSupported(),
		DirectorySyncMode: hostArgumentTransactionDirectorySyncMode(walSnapshotDirectorySyncSupported()),
	}
}

// Append validates and durably appends one complete record. Sequence numbers
// are assigned by the journal and increase monotonically from one.
func (w *HostArgumentTransactionRegistryWAL) Append(record HostArgumentTransactionRegistryRecord) (uint64, error) {
	if err := ValidateHostArgumentTransactionRegistryRecord(record); err != nil {
		return 0, err
	}
	w.lock.Lock()
	defer w.lock.Unlock()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return 0, ErrHostArgumentTransactionWALClosed
	}
	if w.poisoned {
		return 0, ErrHostArgumentTransactionWALPoisoned
	}
	// Another WAL instance for this path may have appended since this
	// instance was opened. Refresh sequence and append position while holding
	// the shared process-local path lock.
	if err := w.refreshFromDiskIfChanged(); err != nil {
		w.poisoned = true
		return 0, err
	}
	if w.sequence == ^uint64(0) {
		return 0, fmt.Errorf("%w: WAL sequence exhausted", ErrHostArgumentTransactionWALCorrupt)
	}
	event := hostArgumentTransactionRegistryWALEvent{
		Version: hostArgumentTransactionRegistryWALVersion,
		Sequence: w.sequence + 1,
		Record: record,
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return 0, fmt.Errorf("govba: encode transaction WAL event: %w", err)
	}
	if len(payload) > hostArgumentTransactionRegistryWALMaxFrame {
		return 0, fmt.Errorf("%w: frame exceeds maximum size", ErrHostArgumentTransactionWALCorrupt)
	}
	if err := validateHostArgumentTransactionWALNextRecord(w.currentRecords, record); err != nil {
		return 0, fmt.Errorf("%w: invalid next WAL record: %v", ErrHostArgumentTransactionWALCorrupt, err)
	}
	frame := make([]byte, 4+len(payload)+4)
	binary.BigEndian.PutUint32(frame[:4], uint32(len(payload)))
	copy(frame[4:], payload)
	binary.BigEndian.PutUint32(frame[4+len(payload):], crc32.ChecksumIEEE(payload))
	writeFrame := w.writeFrame
	if writeFrame == nil {
		writeFrame = func(data []byte) error { return writeAll(w.file, data) }
	}
	if err := writeFrame(frame); err != nil {
		w.poisoned = true
		return 0, fmt.Errorf("govba: append transaction WAL frame: %w", err)
	}
	syncFile := w.syncFile
	if syncFile == nil {
		syncFile = w.file.Sync
	}
	if err := syncFile(); err != nil {
		w.poisoned = true
		return 0, fmt.Errorf("govba: sync transaction WAL frame: %w", err)
	}
	w.sequence = event.Sequence
	w.entries = append(w.entries, HostArgumentTransactionRegistryWALEntry{Sequence:event.Sequence, Record:record})
	if w.currentRecords == nil {
		w.currentRecords = make(map[hostArgumentTransactionRegistryWALBaselineKey]HostArgumentTransactionRegistryRecord)
	}
	w.currentRecords[hostArgumentTransactionRegistryWALBaselineKey{domain: record.DomainIdentity, id: record.Resolution.OperationID}] = record
	if err := w.recordDiskState(); err != nil {
		w.poisoned = true
		return 0, fmt.Errorf("govba: record appended WAL disk state: %w", err)
	}
	return event.Sequence, nil
}

// Entries refreshes from disk when the shared journal generation has changed and returns a copy of the durable history.
func (w *HostArgumentTransactionRegistryWAL) Entries() ([]HostArgumentTransactionRegistryWALEntry, error) {
	w.lock.Lock()
	defer w.lock.Unlock()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil, ErrHostArgumentTransactionWALClosed
	}
	if w.poisoned {
		return nil, ErrHostArgumentTransactionWALPoisoned
	}
	if err := w.refreshFromDiskIfChanged(); err != nil {
		w.poisoned = true
		return nil, err
	}
	if !w.historyAvailable { return nil, ErrHostArgumentTransactionWALHistoryUnavailable }
	entries := make([]HostArgumentTransactionRegistryWALEntry, len(w.entries))
	copy(entries, w.entries)
	return entries, nil
}

// Close closes the journal. It is safe to call more than once.
func (w *HostArgumentTransactionRegistryWAL) Close() error {
	w.lock.Lock()
	defer w.lock.Unlock()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	fileErr := w.file.Close()
	directoryErr := w.directory.Close()
	leaseErr := releaseHostArgumentTransactionWALWriterLease(w.path, w.writerLease)
	w.writerLease = nil
	return errors.Join(fileErr, directoryErr, leaseErr)
}

// refreshFromDiskIfChanged keeps the in-memory history and current-state
// projection hot while still observing writes and checkpoints made by other
// WAL instances in this process. The shared path lock must be held by callers.
func (w *HostArgumentTransactionRegistryWAL) refreshFromDiskIfChanged() error {
	walInfo, err := w.file.Stat()
	if err != nil {
		return fmt.Errorf("govba: stat transaction WAL: %w", err)
	}
	if err := verifyHostArgumentTransactionWALAtDirectory(w.directory, w.path, w.file, walInfo); err != nil {
		return err
	}
	snapshotInfo, snapshotErr := statHostArgumentTransactionWALSnapshot(w.directory, w.path)
	if snapshotErr != nil && !errors.Is(snapshotErr, os.ErrNotExist) {
		return fmt.Errorf("govba: stat WAL snapshot: %w", snapshotErr)
	}
	if errors.Is(snapshotErr, os.ErrNotExist) {
		snapshotInfo = nil
	}
	if w.loaded &&
		w.loadedWALSize == walInfo.Size() &&
		w.loadedWALModTime.Equal(walInfo.ModTime()) &&
		sameHostArgumentTransactionWALSnapshotInfo(w.loadedSnapshotInfo, snapshotInfo) {
		return nil
	}
	// Recover into an isolated staging value. Snapshot loading and WAL replay
	// mutate their receiver as they proceed; keeping those mutations off the
	// live instance makes every failed recovery atomic from readers' point of
	// view, even before the public caller poisons the handle.
	staged := &HostArgumentTransactionRegistryWAL{
		path: w.path,
		file: w.file,
		directory: w.directory,
		lock: w.lock,
		currentRecords: make(map[hostArgumentTransactionRegistryWALBaselineKey]HostArgumentTransactionRegistryRecord),
		truncateTailFn: w.truncateTailFn,
	}
	if err := staged.loadWALSnapshot(); err != nil {
		return err
	}
	if err := staged.replayAndRepairTail(); err != nil {
		return err
	}
	if _, err := staged.file.Seek(0, io.SeekEnd); err != nil {
		return fmt.Errorf("govba: seek transaction WAL end: %w", err)
	}
	if err := staged.rememberDiskState(); err != nil {
		return err
	}

	w.entries = staged.entries
	w.currentRecords = staged.currentRecords
	w.sequence = staged.sequence
	w.snapshotV2 = staged.snapshotV2
	w.snapshotV2Payload = staged.snapshotV2Payload
	w.historyAvailable = staged.historyAvailable
	w.loaded = staged.loaded
	w.loadedWALSize = staged.loadedWALSize
	w.loadedWALModTime = staged.loadedWALModTime
	w.loadedSnapshotInfo = staged.loadedSnapshotInfo
	return nil
}

func (w *HostArgumentTransactionRegistryWAL) recordDiskState() error {
	if w.rememberDiskStateFn != nil {
		return w.rememberDiskStateFn()
	}
	return w.rememberDiskState()
}

func (w *HostArgumentTransactionRegistryWAL) rememberDiskState() error {
	walInfo, err := w.file.Stat()
	if err != nil {
		w.loaded = false
		return fmt.Errorf("govba: stat transaction WAL after update: %w", err)
	}
	snapshotInfo, err := statHostArgumentTransactionWALSnapshot(w.directory, w.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		w.loaded = false
		return fmt.Errorf("govba: stat WAL snapshot after update: %w", err)
	}
	if errors.Is(err, os.ErrNotExist) {
		snapshotInfo = nil
	}
	w.loadedWALSize = walInfo.Size()
	w.loadedWALModTime = walInfo.ModTime()
	w.loadedSnapshotInfo = snapshotInfo
	w.loaded = true
	return nil
}

func sameHostArgumentTransactionWALSnapshotInfo(previous, current os.FileInfo) bool {
	if previous == nil || current == nil {
		return previous == nil && current == nil
	}
	return os.SameFile(previous, current) &&
		previous.Size() == current.Size() &&
		previous.ModTime().Equal(current.ModTime())
}

func (w *HostArgumentTransactionRegistryWAL) replayAndRepairTail() error {
	if w.snapshotV2 { return w.replayCompactSnapshotTail() }
	info, err := w.file.Stat()
	if err != nil {
		return fmt.Errorf("govba: stat transaction WAL: %w", err)
	}
	size := info.Size()
	var offset int64
	var expected uint64
	var repairTailOffset int64
	var repairTail bool
	for offset < size {
		remaining := size - offset
		if remaining < 4 {
			repairTailOffset = offset
			repairTail = true
			break
		}
		var header [4]byte
		if _, err := w.file.ReadAt(header[:], offset); err != nil {
			return fmt.Errorf("govba: read transaction WAL header: %w", err)
		}
		length := binary.BigEndian.Uint32(header[:])
		if length == 0 || length > hostArgumentTransactionRegistryWALMaxFrame {
			return fmt.Errorf("%w: invalid frame length %d at offset %d", ErrHostArgumentTransactionWALCorrupt, length, offset)
		}
		frameSize := int64(4) + int64(length) + 4
		if remaining < frameSize {
			repairTailOffset = offset
			repairTail = true
			break
		}
		payload := make([]byte, int(length))
		if _, err := w.file.ReadAt(payload, offset+4); err != nil {
			return fmt.Errorf("govba: read transaction WAL payload: %w", err)
		}
		var checksum [4]byte
		if _, err := w.file.ReadAt(checksum[:], offset+4+int64(length)); err != nil {
			return fmt.Errorf("govba: read transaction WAL checksum: %w", err)
		}
		if binary.BigEndian.Uint32(checksum[:]) != crc32.ChecksumIEEE(payload) {
			return fmt.Errorf("%w: checksum mismatch at offset %d", ErrHostArgumentTransactionWALCorrupt, offset)
		}
		var event hostArgumentTransactionRegistryWALEvent
		if err := decodeSingleWALSnapshotJSON(payload, &event); err != nil {
			return fmt.Errorf("%w: decode event at offset %d: %v", ErrHostArgumentTransactionWALCorrupt, offset, err)
		}
		if event.Version != hostArgumentTransactionRegistryWALVersion {
			return fmt.Errorf("%w: unexpected version at offset %d", ErrHostArgumentTransactionWALCorrupt, offset)
		}
		if expected == 0 {
			if event.Sequence != 1 && event.Sequence != w.sequence+1 {
				return fmt.Errorf("%w: unexpected initial WAL sequence %d", ErrHostArgumentTransactionWALCorrupt, event.Sequence)
			}
			expected = event.Sequence
		}
		if event.Sequence != expected {
			return fmt.Errorf("%w: unexpected sequence at offset %d", ErrHostArgumentTransactionWALCorrupt, offset)
		}
		if err := ValidateHostArgumentTransactionRegistryRecord(event.Record); err != nil {
			return fmt.Errorf("%w: invalid record at offset %d: %v", ErrHostArgumentTransactionWALCorrupt, offset, err)
		}
		if event.Sequence <= w.sequence {
			if event.Sequence == 0 || event.Sequence > uint64(len(w.entries)) ||
				!reflect.DeepEqual(w.entries[event.Sequence-1].Record, event.Record) {
				return fmt.Errorf("%w: WAL/snapshot mismatch at sequence %d", ErrHostArgumentTransactionWALCorrupt, event.Sequence)
			}
		} else {
			if event.Sequence != w.sequence+1 {
				return fmt.Errorf("%w: WAL sequence does not continue snapshot at %d", ErrHostArgumentTransactionWALCorrupt, event.Sequence)
			}
			w.entries = append(w.entries, HostArgumentTransactionRegistryWALEntry{Sequence:event.Sequence, Record:event.Record})
			if w.currentRecords == nil {
				w.currentRecords = make(map[hostArgumentTransactionRegistryWALBaselineKey]HostArgumentTransactionRegistryRecord)
			}
			w.currentRecords[hostArgumentTransactionRegistryWALBaselineKey{domain: event.Record.DomainIdentity, id: event.Record.Resolution.OperationID}] = event.Record
			w.sequence = event.Sequence
		}
		if event.Sequence == ^uint64(0) && offset+frameSize < size {
			return fmt.Errorf("%w: WAL sequence exhausted before end of file", ErrHostArgumentTransactionWALCorrupt)
		}
		expected++
		offset += frameSize
	}
	if err := ValidateHostArgumentTransactionRegistryWALEntries(w.entries); err != nil {
		return err
	}
	if repairTail {
		if err := w.truncateTail(repairTailOffset); err != nil {
			return err
		}
	}
	return nil
}

func (w *HostArgumentTransactionRegistryWAL) truncateTail(offset int64) error {
	if w.truncateTailFn != nil {
		return w.truncateTailFn(offset)
	}
	if err := w.file.Truncate(offset); err != nil {
		return fmt.Errorf("govba: truncate incomplete transaction WAL tail: %w", err)
	}
	if err := w.file.Sync(); err != nil {
		return fmt.Errorf("govba: sync repaired transaction WAL: %w", err)
	}
	return nil
}

func writeAll(writer io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := writer.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}


// CurrentRecords returns a deterministic copy of the latest validated record
// for each operation. The projection is maintained while snapshots and WAL
// frames are replayed, so callers do not repeatedly reduce the full history.
func (w *HostArgumentTransactionRegistryWAL) CurrentRecords() ([]HostArgumentTransactionRegistryRecord, error) {
	w.lock.Lock()
	defer w.lock.Unlock()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil, ErrHostArgumentTransactionWALClosed
	}
	if w.poisoned {
		return nil, ErrHostArgumentTransactionWALPoisoned
	}
	if err := w.refreshFromDiskIfChanged(); err != nil {
		w.poisoned = true
		return nil, err
	}
	keys := make([]hostArgumentTransactionRegistryWALBaselineKey, 0, len(w.currentRecords))
	for key := range w.currentRecords {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].domain != keys[j].domain {
			return keys[i].domain < keys[j].domain
		}
		return keys[i].id < keys[j].id
	})
	records := make([]HostArgumentTransactionRegistryRecord, 0, len(keys))
	for _, key := range keys {
		records = append(records, w.currentRecords[key])
	}
	return records, nil
}


// canonicalHostArgumentTransactionWALPath resolves symlink aliases so that
// multiple in-process handles to the same underlying journal share one lock.
// For a not-yet-created WAL, the parent directory is resolved and the filename
// is retained. Existing file symlinks are resolved to their target.
func canonicalHostArgumentTransactionWALPath(path string) (string, error) {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(resolved), nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	parent := filepath.Dir(path)
	resolvedParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(resolvedParent, filepath.Base(path)), nil
}
