package govba

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenWALHostArgumentTransactionOperationRegistryRejectsEmptyPath(t *testing.T) {
	for _, path := range []string{"", "  "} {
		if _, err := OpenWALHostArgumentTransactionOperationRegistry(path); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
			t.Fatalf("open path %q error = %v, want invalid transaction error", path, err)
		}
	}
}

func TestOpenHostArgumentTransactionRegistryWALCanonicalizesSymlinkDirectory(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	aliasDir := filepath.Join(root, "alias")
	if err := os.Mkdir(realDir, 0700); err != nil { t.Fatal(err) }
	if err := os.Symlink(realDir, aliasDir); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	first, err := OpenHostArgumentTransactionRegistryWAL(filepath.Join(realDir, "registry.wal"))
	if err != nil { t.Fatal(err) }
	defer first.Close()
	second, err := OpenHostArgumentTransactionRegistryWAL(filepath.Join(aliasDir, "registry.wal"))
	if err != nil { t.Fatal(err) }
	defer second.Close()

	if first.lock != second.lock {
		t.Fatal("symlink aliases did not share the same process-local WAL lock")
	}
	record := newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-symlink-alias")
	if sequence, err := first.Append(record); err != nil || sequence != 1 {
		t.Fatalf("append through canonical path sequence=%d err=%v", sequence, err)
	}
	if sequence, err := second.Append(newWALTestRecord(t, HostArgumentTransactionResolutionPrepared, "wal-symlink-alias-second")); err != nil || sequence != 2 {
		t.Fatalf("append through symlink alias sequence=%d err=%v", sequence, err)
	}
}

func TestOpenWALRegistryCanonicalizesSymlinkDirectoryLock(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	aliasDir := filepath.Join(root, "alias")
	if err := os.Mkdir(realDir, 0700); err != nil { t.Fatal(err) }
	if err := os.Symlink(realDir, aliasDir); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	first, err := OpenWALHostArgumentTransactionOperationRegistry(filepath.Join(realDir, "registry.wal"))
	if err != nil { t.Fatal(err) }
	defer first.Close()
	second, err := OpenWALHostArgumentTransactionOperationRegistry(filepath.Join(aliasDir, "registry.wal"))
	if err != nil { t.Fatal(err) }
	defer second.Close()
	if first.lock != second.lock {
		t.Fatal("symlink aliases did not share the same registry read/modify/write lock")
	}
}
