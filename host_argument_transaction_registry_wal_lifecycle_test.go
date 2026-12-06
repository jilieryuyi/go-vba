package govba

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestHostArgumentTransactionRegistryWALLifecycleAfterClose(t *testing.T) {
	wal, err := OpenHostArgumentTransactionRegistryWAL(filepath.Join(t.TempDir(), "registry.wal"))
	if err != nil {
		t.Fatal(err)
	}
	if err := wal.Close(); err != nil {
		t.Fatal(err)
	}
	if err := wal.Close(); err != nil {
		t.Fatalf("second close should be idempotent: %v", err)
	}
	if _, err := wal.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-after-close")); !errors.Is(err, ErrHostArgumentTransactionWALClosed) {
		t.Fatalf("append after close error = %v, want ErrHostArgumentTransactionWALClosed", err)
	}
	if _, err := wal.Entries(); !errors.Is(err, ErrHostArgumentTransactionWALClosed) {
		t.Fatalf("entries after close error = %v, want ErrHostArgumentTransactionWALClosed", err)
	}
}
