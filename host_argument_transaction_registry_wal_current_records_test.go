package govba

import "testing"

func TestHostArgumentTransactionRegistryWALCurrentRecordsKeepsLatestPerOperation(t *testing.T) {
	path := t.TempDir() + "/current-records.wal"
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()

	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "current-records-first")
	if _, err := wal.Append(first); err != nil {
		t.Fatal(err)
	}
	decidedResolution := first.Resolution
	decidedResolution.State = HostArgumentTransactionResolutionCommitDecided
	decidedResolution.CommitDecisionRecorded = true
	decided, err := NewHostArgumentTransactionRegistryRecord(first.DomainIdentity, decidedResolution)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wal.Append(decided); err != nil {
		t.Fatal(err)
	}
	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "current-records-second")
	if _, err := wal.Append(second); err != nil {
		t.Fatal(err)
	}

	records, err := wal.CurrentRecords()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("current record count = %d, want 2", len(records))
	}
	if records[0].Resolution.OperationID == first.Resolution.OperationID {
		if records[0] != decided {
			t.Fatalf("latest first operation = %+v, want %+v", records[0], decided)
		}
	} else if records[1] != decided {
		t.Fatalf("latest first operation not retained: %+v", records)
	}
}
