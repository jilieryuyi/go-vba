package govba

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestHostArgumentTransactionWALVerifyPathIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	defer wal.Close()
	if err := wal.VerifyPathIdentity(); err != nil { t.Fatalf("healthy path: %v", err) }

	if err := os.Remove(path); err != nil { t.Fatal(err) }
	if err := wal.VerifyPathIdentity(); err == nil {
		t.Fatal("expected missing path to fail identity verification")
	}
}

func TestHostArgumentTransactionWALVerifyPathReplacement(t *testing.T) {
	if runtime.GOOS == "windows" { t.Skip("open-file replacement semantics differ on Windows") }
	path := filepath.Join(t.TempDir(), "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(path)
	if err != nil { t.Fatal(err) }
	defer wal.Close()

	original := path + ".original"
	if err := os.Rename(path, original); err != nil { t.Fatal(err) }
	if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil { t.Fatal(err) }
	if err := wal.VerifyPathIdentity(); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("error=%v, want ErrHostArgumentTransactionWALPathReplaced", err)
	}
}
