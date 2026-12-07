package govba

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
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


func TestHostArgumentTransactionRegistryWALDetectsReplacedPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not permit renaming an open WAL file")
	}
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil {
		t.Fatal(err)
	}
	defer wal.Close()

	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := wal.Entries(); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("Entries error = %v, want ErrHostArgumentTransactionWALPathReplaced", err)
	}
	if _, err := wal.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-replaced-path")); !errors.Is(err, ErrHostArgumentTransactionWALPoisoned) {
		t.Fatalf("Append after path replacement error = %v, want poisoned WAL", err)
	}
}
