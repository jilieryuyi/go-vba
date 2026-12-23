package govba

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type hostArgumentTransactionRegistryWALSnapshotPayload struct {
	LastSequence uint64
	Entries      []HostArgumentTransactionRegistryWALEntry
}

type hostArgumentTransactionRegistryWALSnapshotEnvelope struct {
	Version  uint32
	Checksum uint32
	Payload  json.RawMessage
}

// Checkpoint publishes a checksummed snapshot before truncating the journal.
// The snapshot retains the complete validated history so existing transition
// validation remains authoritative after restart.
func (w *HostArgumentTransactionRegistryWAL) Checkpoint() (uint64, error) {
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
	if err := w.refreshFromDiskIfChanged(); err != nil {
		w.poisoned = true
		return 0, err
	}
	if !w.historyAvailable {
		return 0, ErrHostArgumentTransactionWALHistoryUnavailable
	}

	payload, err := json.Marshal(hostArgumentTransactionRegistryWALSnapshotPayload{
		LastSequence: w.sequence,
		Entries:      append([]HostArgumentTransactionRegistryWALEntry(nil), w.entries...),
	})
	if err != nil {
		return 0, fmt.Errorf("govba: encode WAL snapshot: %w", err)
	}
	envelope, err := json.Marshal(hostArgumentTransactionRegistryWALSnapshotEnvelope{
		Version:  hostArgumentTransactionRegistryWALSnapshotVersion,
		Checksum: crc32.ChecksumIEEE(payload),
		Payload:  payload,
	})
	if err != nil {
		return 0, fmt.Errorf("govba: encode WAL snapshot envelope: %w", err)
	}
	publishSnapshot := w.publishSnapshot
	if publishSnapshot == nil {
		publishSnapshot = func(snapshotPath string, data []byte) error {
			return writeAtomicWALSnapshotRelativeToWAL(w.directory, w.path, w.file, snapshotPath, data)
		}
	}
	if err := publishSnapshot(w.path+".snapshot", envelope); err != nil {
		return 0, err
	}
	truncateFile := w.truncateFile
	if truncateFile == nil {
		truncateFile = w.file.Truncate
	}
	if err := truncateFile(0); err != nil {
		w.poisoned = true
		return 0, fmt.Errorf("govba: truncate checkpointed WAL: %w", err)
	}
	if _, err := w.file.Seek(0, io.SeekStart); err != nil {
		w.poisoned = true
		return 0, err
	}
	syncFile := w.syncFile
	if syncFile == nil {
		syncFile = w.file.Sync
	}
	if err := syncFile(); err != nil {
		w.poisoned = true
		return 0, fmt.Errorf("govba: sync checkpointed WAL: %w", err)
	}
	if _, err := w.file.Seek(0, io.SeekEnd); err != nil {
		w.poisoned = true
		return 0, err
	}
	if err := w.rememberDiskState(); err != nil {
		w.poisoned = true
		return 0, fmt.Errorf("govba: record checkpointed WAL disk state: %w", err)
	}
	return w.sequence, nil
}

type hostArgumentTransactionWALSnapshotFileOps struct {
	chmod     func(*os.File, os.FileMode) error
	write     func(*os.File, []byte) error
	syncFile  func(*os.File) error
	close     func(*os.File) error
	rename    func(string, string) error
	syncDir   func(string) error
	remove    func(string) error
}

func defaultHostArgumentTransactionWALSnapshotFileOps() hostArgumentTransactionWALSnapshotFileOps {
	return hostArgumentTransactionWALSnapshotFileOps{
		chmod: func(file *os.File, mode os.FileMode) error { return file.Chmod(mode) },
		write: func(file *os.File, data []byte) error { return writeAll(file, data) },
		syncFile: func(file *os.File) error { return file.Sync() },
		close: func(file *os.File) error { return file.Close() },
		rename: os.Rename,
		syncDir: syncWALSnapshotDirectory,
		remove: os.Remove,
	}
}

func writeAtomicWALSnapshot(path string, data []byte) error {
	return writeAtomicWALSnapshotWithOps(path, data, defaultHostArgumentTransactionWALSnapshotFileOps())
}

// writeAtomicWALSnapshotWithOps keeps the publication ordering explicit and
// injectable: the old snapshot remains authoritative until rename; after
// rename, a directory-sync error is reported without attempting rollback,
// because the new name may already be visible and WAL truncation is forbidden.
func writeAtomicWALSnapshotWithOps(path string, data []byte, ops hostArgumentTransactionWALSnapshotFileOps) (result error) {
	file, err := os.CreateTemp(filepath.Dir(path), walSnapshotTempPatternPrefix(path)+"*.tmp")
	if err != nil {
		return fmt.Errorf("govba: create WAL snapshot temp: %w", err)
	}
	tempPath := file.Name()
	tempClosed := false
	published := false
	cleanup := func() {
		if published {
			return
		}
		if !tempClosed {
			if closeErr := ops.close(file); closeErr != nil {
				result = errors.Join(result, fmt.Errorf("govba: close unpublished WAL snapshot temp: %w", closeErr))
			}
			tempClosed = true
		}
		if removeErr := ops.remove(tempPath); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			result = errors.Join(result, fmt.Errorf("govba: remove unpublished WAL snapshot temp: %w", removeErr))
		}
	}
	defer cleanup()
	if err := ops.chmod(file, 0600); err != nil {
		return err
	}
	if err := ops.write(file, data); err != nil {
		return err
	}
	if err := ops.syncFile(file); err != nil {
		return err
	}
	closeErr := ops.close(file)
	tempClosed = true
	if closeErr != nil {
		return closeErr
	}
	if err := ops.rename(tempPath, path); err != nil {
		return fmt.Errorf("govba: publish WAL snapshot: %w", err)
	}
	published = true
	if err := ops.syncDir(filepath.Dir(path)); err != nil {
		return err
	}
	return nil
}

// loadWALSnapshot validates and loads the checkpoint's complete history.
func (w *HostArgumentTransactionRegistryWAL) loadWALSnapshot() error {
	w.entries = nil
	w.currentRecords = make(map[hostArgumentTransactionRegistryWALBaselineKey]HostArgumentTransactionRegistryRecord)
	w.sequence = 0
	w.snapshotV2 = false
	w.snapshotV2Payload = hostArgumentTransactionRegistryWALSnapshotV2Payload{}
	w.historyAvailable = true

	data, err := readHostArgumentTransactionWALSnapshot(w.directory, w.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("govba: read WAL snapshot: %w", err)
	}
	var envelope hostArgumentTransactionRegistryWALSnapshotEnvelope
	if err := decodeSingleWALSnapshotJSON(data, &envelope); err != nil {
		return fmt.Errorf("%w: decode WAL snapshot: %v", ErrHostArgumentTransactionWALCorrupt, err)
	}
	if envelope.Version == hostArgumentTransactionRegistryWALSnapshotV2Version {
		payload, err := decodeHostArgumentTransactionRegistryWALSnapshotV2(data)
		if err != nil { return err }
		w.snapshotV2 = true
		w.snapshotV2Payload = payload
		w.historyAvailable = false
		w.sequence = payload.Baseline.LastSequence
		for _, item := range payload.Baseline.Records {
			key := hostArgumentTransactionRegistryWALBaselineKey{domain: item.Record.DomainIdentity, id: item.Record.Resolution.OperationID}
			w.currentRecords[key] = item.Record
		}
		return nil
	}
	if envelope.Version != hostArgumentTransactionRegistryWALSnapshotVersion ||
		crc32.ChecksumIEEE(envelope.Payload) != envelope.Checksum {
		return fmt.Errorf("%w: invalid WAL snapshot version or checksum", ErrHostArgumentTransactionWALCorrupt)
	}

	var payload hostArgumentTransactionRegistryWALSnapshotPayload
	if err := decodeSingleWALSnapshotJSON(envelope.Payload, &payload); err != nil {
		return fmt.Errorf("%w: decode WAL snapshot payload: %v", ErrHostArgumentTransactionWALCorrupt, err)
	}
	if uint64(len(payload.Entries)) != payload.LastSequence {
		return fmt.Errorf("%w: snapshot sequence/count mismatch", ErrHostArgumentTransactionWALCorrupt)
	}
	for i, entry := range payload.Entries {
		if entry.Sequence != uint64(i+1) {
			return fmt.Errorf("%w: non-contiguous snapshot sequence", ErrHostArgumentTransactionWALCorrupt)
		}
		if err := ValidateHostArgumentTransactionRegistryRecord(entry.Record); err != nil {
			return fmt.Errorf("%w: invalid snapshot record: %v", ErrHostArgumentTransactionWALCorrupt, err)
		}
	}
	if err := ValidateHostArgumentTransactionRegistryWALEntries(payload.Entries); err != nil {
		return fmt.Errorf("%w: invalid snapshot history: %v", ErrHostArgumentTransactionWALCorrupt, err)
	}
	w.entries = append([]HostArgumentTransactionRegistryWALEntry(nil), payload.Entries...)
	for _, entry := range payload.Entries {
		key := hostArgumentTransactionRegistryWALBaselineKey{domain: entry.Record.DomainIdentity, id: entry.Record.Resolution.OperationID}
		w.currentRecords[key] = entry.Record
	}
	w.sequence = payload.LastSequence
	return nil
}

func decodeSingleWALSnapshotJSON(data []byte, destination any) error {
	if err := validateUniqueWALSnapshotJSONKeys(data); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("trailing JSON value")
		}
		return fmt.Errorf("trailing JSON data: %w", err)
	}
	return nil
}

// validateUniqueWALSnapshotJSONKeys rejects duplicate object keys at every
// nesting level. encoding/json otherwise accepts duplicates and keeps the
// last value, which makes checksummed snapshot bytes ambiguous to reviewers
// and to implementations with different duplicate-key policies.
const hostArgumentTransactionRegistryWALJSONMaxDepth = 256

func validateUniqueWALSnapshotJSONKeys(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	first, err := decoder.Token()
	if err != nil {
		return err
	}
	if delimiter, ok := first.(json.Delim); !ok || delimiter != '{' {
		return fmt.Errorf("WAL JSON document must be a top-level object")
	}
	if err := scanWALSnapshotJSONValue(decoder, first, 1); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err == nil {
			return fmt.Errorf("trailing JSON value")
		}
		return fmt.Errorf("trailing JSON data: %w", err)
	}
	return nil
}

func scanWALSnapshotJSONValue(decoder *json.Decoder, token json.Token, depth int) error {
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	if depth > hostArgumentTransactionRegistryWALJSONMaxDepth {
		return fmt.Errorf("WAL JSON nesting exceeds maximum depth %d", hostArgumentTransactionRegistryWALJSONMaxDepth)
	}
	switch delimiter {
	case '{':
		seen := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return fmt.Errorf("JSON object key is not a string")
			}
			// encoding/json matches struct field names case-insensitively.
			// Reject aliases as well as byte-identical duplicates so WAL and
			// snapshot ownership/state fields cannot be overwritten on decode.
			for previous := range seen {
				if strings.EqualFold(previous, key) {
					return fmt.Errorf("duplicate case-insensitive JSON object key %q (also %q)", key, previous)
				}
			}
			seen[key] = struct{}{}
			valueToken, err := decoder.Token()
			if err != nil {
				return err
			}
			if err := scanWALSnapshotJSONValue(decoder, valueToken, depth+1); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil {
			return err
		}
		if closing != json.Delim('}') {
			return fmt.Errorf("unterminated JSON object")
		}
	case '[':
		for decoder.More() {
			valueToken, err := decoder.Token()
			if err != nil {
				return err
			}
			if err := scanWALSnapshotJSONValue(decoder, valueToken, depth+1); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil {
			return err
		}
		if closing != json.Delim(']') {
			return fmt.Errorf("unterminated JSON array")
		}
	default:
		return fmt.Errorf("unexpected JSON delimiter %q", delimiter)
	}
	return nil
}


func walSnapshotTempPatternPrefix(snapshotPath string) string {
	return "." + filepath.Base(snapshotPath) + "-"
}

// cleanupStaleWALSnapshotTemps requires the exclusive writer lease and path
// lock. It only removes regular temp files belonging to this snapshot.
func cleanupStaleWALSnapshotTemps(snapshotPath string) error {
	return cleanupStaleWALSnapshotTempsWithEnumerationHook(snapshotPath, nil)
}

// cleanupStaleWALSnapshotTempsWithEnumerationHook keeps the portable fallback's
// identity snapshot ahead of the post-enumeration boundary. Path-based removal
// still has a final same-directory replacement window; this check detects
// replacements installed after enumeration but before the removal check.
func cleanupStaleWALSnapshotTempsWithEnumerationHook(snapshotPath string, afterEnumeration func() error) error {
	dir := filepath.Dir(snapshotPath)
	prefix := walSnapshotTempPatternPrefix(snapshotPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("govba: enumerate stale WAL snapshot temps: %w", err)
	}
	enumeratedInfos := make(map[string]os.FileInfo, len(entries))
	enumerationInfoErrors := make(map[string]error)
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			enumerationInfoErrors[name] = infoErr
			continue
		}
		enumeratedInfos[name] = info
	}
	if afterEnumeration != nil {
		if err := afterEnumeration(); err != nil {
			return fmt.Errorf("govba: after portable WAL snapshot-temp enumeration: %w", err)
		}
	}

	removed := false
	var cleanupErr error
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		candidate := filepath.Join(dir, name)
		enumeratedInfo, infoErr := enumeratedInfos[name], enumerationInfoErrors[name]
		if infoErr != nil || enumeratedInfo == nil {
			if infoErr == nil {
				infoErr = fmt.Errorf("enumerated entry identity is unavailable")
			}
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: inspect enumerated stale WAL snapshot temp %s: %w", candidate, infoErr))
			continue
		}
		currentInfo, err := os.Lstat(candidate)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: inspect stale WAL snapshot temp %s: %w", candidate, err))
			continue
		}
		if !currentInfo.Mode().IsRegular() || !enumeratedInfo.Mode().IsRegular() || !os.SameFile(enumeratedInfo, currentInfo) {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: stale WAL snapshot temp %s changed after enumeration; refusing removal", candidate))
			continue
		}
		// Keep the opened object pinned while checking its identity and link
		// count. This rejects hard-linked aliases and avoids trusting metadata
		// obtained only from a replaceable pathname. The final os.Remove still
		// has a documented check-to-unlink replacement window on this fallback.
		file, openErr := os.Open(candidate)
		if openErr != nil {
			if !errors.Is(openErr, os.ErrNotExist) {
				cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: open stale WAL snapshot temp %s for identity check: %w", candidate, openErr))
			}
			continue
		}
		openedInfo, statErr := file.Stat()
		var identityErr error
		if statErr == nil && (!openedInfo.Mode().IsRegular() || !os.SameFile(currentInfo, openedInfo)) {
			identityErr = fmt.Errorf("govba: stale WAL snapshot temp %s changed before handle validation; refusing removal", candidate)
		}
		if statErr == nil && identityErr == nil {
			identityErr = verifyHostArgumentTransactionWALSingleLink(file)
		}
		if identityErr != nil || statErr != nil {
			closeErr := file.Close()
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: validate stale WAL snapshot temp %s: %w", candidate, errors.Join(identityErr, statErr, closeErr)))
			continue
		}
		// Windows does not permit pathname removal while this ordinary read
		// handle is open (it was not opened with delete sharing). Finish the
		// identity/link-count check, close the handle, then remove the name.
		// The portable fallback already documents the final check-to-unlink
		// pathname race; platform-specific pinned-directory cleanup uses the
		// handle-relative deletion path instead.
		if closeErr := file.Close(); closeErr != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: close validated stale WAL snapshot temp %s before removal: %w", candidate, closeErr))
			continue
		}
		removeErr := os.Remove(candidate)
		if removeErr != nil {
			if !errors.Is(removeErr, os.ErrNotExist) {
				cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: remove stale WAL snapshot temp %s: %w", candidate, removeErr))
			}
			continue
		}
		removed = true
	}
	if removed {
		if err := syncWALSnapshotDirectory(filepath.Dir(snapshotPath)); err != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("govba: persist stale WAL snapshot temp cleanup: %w", err))
		}
	}
	return cleanupErr
}
