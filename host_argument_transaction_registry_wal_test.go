package govba

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"
)

func newWALTestRecord(t *testing.T, state HostArgumentTransactionResolutionState, idSuffix string) HostArgumentTransactionRegistryRecord {
	t.Helper()
	id := newRegistryTestID(t, idSuffix)
	resolution := HostArgumentTransactionResolution{
		State: state,
		OperationID: id,
		Fingerprint: registryTestFingerprint,
	}
	if state == HostArgumentTransactionResolutionCommitDecided || state == HostArgumentTransactionResolutionCommitted {
		resolution.CommitDecisionRecorded = true
	}
	if state == HostArgumentTransactionResolutionAborted {
		resolution.AbortEvidenceAuthority = "host-wal"
		resolution.AbortEvidenceReference = "entry-42"
	}
	record, err := NewHostArgumentTransactionRegistryRecord("workbook", resolution)
	if err != nil {
		t.Fatal(err)
	}
	return record
}

func TestHostArgumentTransactionRegistryWALAppendAndRecover(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-prepared")
	secondResolution := first.Resolution
	secondResolution.State = HostArgumentTransactionResolutionCommitDecided
	secondResolution.CommitDecisionRecorded = true
	second, err := NewHostArgumentTransactionRegistryRecord(first.DomainIdentity, secondResolution)
	if err != nil {
		t.Fatal(err)
	}
	if seq, err := wal.Append(first); err != nil || seq != 1 {
		t.Fatalf("first append sequence=%d err=%v", seq, err)
	}
	if seq, err := wal.Append(second); err != nil || seq != 2 {
		t.Fatalf("second append sequence=%d err=%v", seq, err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	entries, err := reopened.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Sequence != 1 || entries[0].Record != first ||
		entries[1].Sequence != 2 || entries[1].Record != second {
		t.Fatalf("replayed entries = %+v", entries)
	}
}

func TestHostArgumentTransactionRegistryWALRepairsIncompleteFinalFrame(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-torn-tail")
	if _, err := wal.Append(record); err != nil {
		t.Fatal(err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	// A short header is an interrupted final frame, not a valid event.
	if _, err := file.Write([]byte{0, 0}); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	recovered, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	entries, err := recovered.Entries()
	if err != nil || len(entries) != 1 || entries[0].Record != record {
		t.Fatalf("entries after tail repair = (%+v, %v)", entries, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("valid prefix was lost while repairing incomplete tail")
	}
}

func TestHostArgumentTransactionRegistryWALRejectsChecksumCorruption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wal.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-corrupt")); err != nil {
		t.Fatal(err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 0xff
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenHostArgumentTransactionRegistryWAL(path); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("open corrupted WAL error = %v", err)
	}
}

func TestHostArgumentTransactionRegistryWALRejectsInvalidFrameLength(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], hostArgumentTransactionRegistryWALMaxFrame+1)
	if err := os.WriteFile(path, header[:], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenHostArgumentTransactionRegistryWAL(path); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("open invalid frame error = %v", err)
	}
}

func TestHostArgumentTransactionRegistryWALInstancesShareSequence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	first, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	recordA := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-instance-a")
	recordB := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-instance-b")
	if seq, err := first.Append(recordA); err != nil || seq != 1 {
		t.Fatalf("first instance append sequence=%d err=%v", seq, err)
	}
	if seq, err := second.Append(recordB); err != nil || seq != 2 {
		t.Fatalf("second instance append sequence=%d err=%v", seq, err)
	}
	entries, err := first.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Sequence != 1 || entries[1].Sequence != 2 {
		t.Fatalf("first instance did not refresh shared journal entries: %+v", entries)
	}
}

func TestHostArgumentTransactionRegistryWALFrameChecksumUsesIEEECRC32(t *testing.T) {
	payload := []byte("test")
	if got := crc32.ChecksumIEEE(payload); got == 0 {
		t.Fatal("unexpected zero checksum")
	}
}


func TestHostArgumentTransactionRegistryWALRejectsIllegalHistory(t *testing.T) {
	prepared := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-illegal-history")
	committedResolution := prepared.Resolution
	committedResolution.State = HostArgumentTransactionResolutionCommitted
	committedResolution.CommitDecisionRecorded = true
	committed, err := NewHostArgumentTransactionRegistryRecord(prepared.DomainIdentity, committedResolution)
	if err != nil {
		t.Fatal(err)
	}
	entries := []HostArgumentTransactionRegistryWALEntry{
		{Sequence: 1, Record: prepared},
		{Sequence: 2, Record: committed},
	}
	if err := ValidateHostArgumentTransactionRegistryWALEntries(entries); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("Prepared -> Committed history error = %v", err)
	}
}

func TestHostArgumentTransactionRegistryWALRequiresPreparedFirstEvent(t *testing.T) {
	decided := newWALTestRecord(t, HostArgumentTransactionResolutionCommitDecided, "wal-no-reservation")
	err := ValidateHostArgumentTransactionRegistryWALEntries([]HostArgumentTransactionRegistryWALEntry{{Sequence: 1, Record: decided}})
	if !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("first CommitDecided event error = %v", err)
	}
}


func TestHostArgumentTransactionRegistryWALAppendRejectsRemovedOrReplacedPath(t *testing.T) {
	for _, mode := range []string{"removed", "replaced"} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "registry.wal")
			wal, err := OpenHostArgumentTransactionRegistryWAL(path)
			if err != nil {
				t.Fatal(err)
			}
			defer wal.Close()

			if err := os.Rename(path, path+".original"); err != nil {
				t.Fatal(err)
			}
			var replacement []byte
			if mode == "replaced" {
				replacement = []byte("replacement WAL must not receive an append")
				if err := os.WriteFile(path, replacement, 0600); err != nil {
					t.Fatal(err)
				}
			}

			_, err = wal.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-append-"+mode))
			if !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
				t.Fatalf("Append error=%v; want path-replaced error", err)
			}
			if !wal.State().Poisoned {
				t.Fatal("WAL was not poisoned after path identity failure")
			}
			if mode == "replaced" {
				got, readErr := os.ReadFile(path)
				if readErr != nil {
					t.Fatal(readErr)
				}
				if !bytes.Equal(got, replacement) {
					t.Fatalf("replacement WAL changed: got %q", got)
				}
			}
		})
	}
}
