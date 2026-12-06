package govba

import (
	"path/filepath"
	"testing"
)

func TestHostArgumentTransactionRegistryWALCheckpointRefreshesOtherOpenInstances(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	checkpointer, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer checkpointer.Close()
	writer, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()

	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-multi-instance-first")
	if sequence, err := writer.Append(first); err != nil || sequence != 1 {
		t.Fatalf("first append sequence=%d err=%v", sequence, err)
	}
	if sequence, err := checkpointer.Checkpoint(); err != nil || sequence != 1 {
		t.Fatalf("checkpoint sequence=%d err=%v", sequence, err)
	}

	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "checkpoint-multi-instance-second")
	if sequence, err := writer.Append(second); err != nil || sequence != 2 {
		t.Fatalf("append from pre-existing handle sequence=%d err=%v", sequence, err)
	}
	entries, err := checkpointer.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Record != first || entries[1].Record != second {
		t.Fatalf("checkpoint handle did not refresh shared history: %+v", entries)
	}
}
