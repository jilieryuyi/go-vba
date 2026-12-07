package govba

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestHostArgumentTransactionRegistryWALAppendValidatesAgainstCurrentIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "append-index.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()

	prepared := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "append-index-operation")
	if sequence, err := wal.Append(prepared); err != nil || sequence != 1 {
		t.Fatalf("append Prepared: sequence=%d err=%v", sequence, err)
	}

	// Aborted is a structurally valid record only when accompanied by
	// authoritative evidence, but Prepared -> Aborted is not a legal WAL
	// transition. The indexed append validator must reject it before writing.
	abortedResolution := prepared.Resolution
	abortedResolution.State = HostArgumentTransactionResolutionAborted
	abortedResolution.AbortEvidenceAuthority = "adapter-audit"
	abortedResolution.AbortEvidenceReference = "audit-record-42"
	aborted, err := NewHostArgumentTransactionRegistryRecord(prepared.DomainIdentity, abortedResolution)
	if err != nil {
		t.Fatalf("construct evidence-backed Aborted record: %v", err)
	}
	if _, err := wal.Append(aborted); !errors.Is(err, ErrHostArgumentTransactionWALCorrupt) {
		t.Fatalf("illegal transition append error = %v, want WAL corruption", err)
	}

	entries, err := wal.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Sequence != 1 || entries[0].Record != prepared {
		t.Fatalf("rejected append changed durable history: %+v", entries)
	}
	current, err := wal.CurrentRecords()
	if err != nil {
		t.Fatal(err)
	}
	if len(current) != 1 || current[0] != prepared {
		t.Fatalf("rejected append changed current projection: %+v", current)
	}

	unknownResolution := prepared.Resolution
	unknownResolution.State = HostArgumentTransactionResolutionUnknown
	unknown, err := NewHostArgumentTransactionRegistryRecord(prepared.DomainIdentity, unknownResolution)
	if err != nil {
		t.Fatalf("construct Unknown record: %v", err)
	}
	if sequence, err := wal.Append(unknown); err != nil || sequence != 2 {
		t.Fatalf("append valid Unknown transition after rejection: sequence=%d err=%v", sequence, err)
	}
}
