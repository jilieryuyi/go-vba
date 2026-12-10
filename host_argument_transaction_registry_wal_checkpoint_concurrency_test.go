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


func TestHostArgumentTransactionRegistryWALConcurrentInstancesAppendAndCheckpointPreservesHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "multi-instance-append-checkpoint.wal")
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

	first := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "multi-instance-checkpoint-first")
	second := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "multi-instance-checkpoint-second")
	if sequence, err := writer.Append(first); err != nil || sequence != 1 {
		t.Fatalf("initial append sequence=%d err=%v", sequence, err)
	}

	start := make(chan struct{})
	type appendResult struct {
		sequence uint64
		err error
	}
	type checkpointResult struct {
		sequence uint64
		err error
	}
	appendDone := make(chan appendResult, 1)
	checkpointDone := make(chan checkpointResult, 1)
	go func() {
		<-start
		sequence, err := writer.Append(second)
		appendDone <- appendResult{sequence: sequence, err: err}
	}()
	go func() {
		<-start
		sequence, err := checkpointer.Checkpoint()
		checkpointDone <- checkpointResult{sequence: sequence, err: err}
	}()
	close(start)

	appended := <-appendDone
	checkpoint := <-checkpointDone
	if appended.err != nil || appended.sequence != 2 {
		t.Fatalf("concurrent instance append sequence=%d err=%v, want sequence 2", appended.sequence, appended.err)
	}
	if checkpoint.err != nil || (checkpoint.sequence != 1 && checkpoint.sequence != 2) {
		t.Fatalf("concurrent instance checkpoint sequence=%d err=%v, want 1 or 2", checkpoint.sequence, checkpoint.err)
	}

	// The pre-existing checkpointer must refresh from the shared disk generation
	// after the writer appends, regardless of which operation won the path lock.
	entries, err := checkpointer.Entries()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Sequence != 1 || entries[0].Record != first ||
		entries[1].Sequence != 2 || entries[1].Record != second {
		t.Fatalf("checkpointer history = %+v, want both ordered records", entries)
	}
}
