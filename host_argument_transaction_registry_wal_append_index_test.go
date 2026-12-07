package govba

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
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

func TestHostArgumentTransactionRegistryWALRefreshesOnlyWhenSharedPathChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shared-refresh.wal")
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

	recordA := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "shared-refresh-a")
	if sequence, err := first.Append(recordA); err != nil || sequence != 1 {
		t.Fatalf("first instance append: sequence=%d err=%v", sequence, err)
	}
	entries, err := second.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Record != recordA {
		t.Fatalf("second instance did not refresh first append: %+v", entries)
	}

	recordB := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "shared-refresh-b")
	if sequence, err := second.Append(recordB); err != nil || sequence != 2 {
		t.Fatalf("second instance append: sequence=%d err=%v", sequence, err)
	}
	records, err := first.CurrentRecords()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("first instance current records after peer append = %d, want 2", len(records))
	}

	if sequence, err := second.Checkpoint(); err != nil || sequence != 2 {
		t.Fatalf("peer checkpoint: sequence=%d err=%v", sequence, err)
	}
	entries, err = first.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Record != recordA || entries[1].Record != recordB {
		t.Fatalf("first instance did not refresh peer checkpoint: %+v", entries)
	}

	recordC := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "shared-refresh-c")
	if sequence, err := first.Append(recordC); err != nil || sequence != 3 {
		t.Fatalf("append after peer checkpoint: sequence=%d err=%v", sequence, err)
	}
}

func BenchmarkHostArgumentTransactionRegistryWALAppendWithExistingHistory(b *testing.B) {
	for _, historySize := range []int{100, 1000, 10000} {
		b.Run(fmt.Sprintf("history-%d", historySize), func(b *testing.B) {
			path := filepath.Join(b.TempDir(), "append-benchmark.wal")
			wal, err := OpenHostArgumentTransactionRegistryWAL(path)
			if err != nil {
				b.Fatal(err)
			}
			defer wal.Close()
			for index := 0; index < historySize; index++ {
				record := newWALBenchmarkRecord(b, fmt.Sprintf("benchmark-existing-%d", index))
				if _, err := wal.Append(record); err != nil {
					b.Fatalf("seed history at %d: %v", index, err)
				}
			}
			b.ResetTimer()
			for index := 0; index < b.N; index++ {
				record := newWALBenchmarkRecord(b, fmt.Sprintf("benchmark-appended-%d", index))
				if _, err := wal.Append(record); err != nil {
					b.Fatalf("append at %d: %v", index, err)
				}
			}
			b.StopTimer()
		})
	}
}

func newWALBenchmarkRecord(b *testing.B, operationID string) HostArgumentTransactionRegistryRecord {
	b.Helper()
	digest := sha256.Sum256([]byte(operationID))
	record, err := NewHostArgumentTransactionRegistryRecord("wal-append-benchmark", HostArgumentTransactionResolution{
		State: HostArgumentTransactionResolutionPrepared,
		OperationID: HostArgumentTransactionOperationID(operationID),
		Fingerprint: hex.EncodeToString(digest[:]),
	})
	if err != nil {
		b.Fatal(err)
	}
	return record
}
