package govba

import (
	"reflect"
	"testing"
)

func TestHostArgumentTransactionRegistryWALCurrentRecordsAreDeterministic(t *testing.T) {
	path := t.TempDir() + "/deterministic-current-records.wal"
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()
	for _, suffix := range []string{"deterministic-a", "deterministic-b", "deterministic-c"} {
		if _, err := wal.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, suffix)); err != nil {
			t.Fatal(err)
		}
	}
	first, err := wal.CurrentRecords()
	if err != nil {
		t.Fatal(err)
	}
	second, err := wal.CurrentRecords()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("current records changed order across reads:
%+v
%+v", first, second)
	}
	for i := 1; i < len(first); i++ {
		if first[i-1].DomainIdentity > first[i].DomainIdentity ||
			(first[i-1].DomainIdentity == first[i].DomainIdentity &&
				first[i-1].Resolution.OperationID > first[i].Resolution.OperationID) {
			t.Fatalf("current records are not sorted: %+v", first)
		}
	}
}
