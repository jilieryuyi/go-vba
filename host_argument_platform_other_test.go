//go:build !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly
package govba

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Source: host_argument_transaction_mutation_batch_recovery_gate_open_other_race_test.go

func TestRecoveryGatePortableConcurrentFirstOpenSharesCreatedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recovery.gate")

	const workers = 32
	start := make(chan struct{})
	files := make([]*os.File, workers)
	errs := make([]error, workers)

	var wg sync.WaitGroup
	wg.Add(workers)
	for i := range workers {
		go func(i int) {
			defer wg.Done()
			<-start
			files[i], errs[i] = openHostArgumentTransactionMutationBatchRecoveryGateFile(path)
		}(i)
	}
	close(start)
	wg.Wait()

	t.Cleanup(func() {
		for _, file := range files {
			if file != nil {
				_ = file.Close()
			}
		}
	})

	var first os.FileInfo
	for i, file := range files {
		if errs[i] != nil {
			t.Errorf("opener %d failed: %v", i, errs[i])
			continue
		}
		if file == nil {
			t.Errorf("opener %d returned a nil file without an error", i)
			continue
		}
		info, err := file.Stat()
		if err != nil {
			t.Errorf("opener %d stat: %v", i, err)
			continue
		}
		if !info.Mode().IsRegular() {
			t.Errorf("opener %d returned non-regular file mode %v", i, info.Mode())
		}
		if first == nil {
			first = info
			continue
		}
		if !os.SameFile(first, info) {
			t.Errorf("opener %d did not open the shared recovery gate inode", i)
		}
	}

	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("recovery gate was not created: %v", err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("recovery gate has unexpected mode %v", info.Mode())
	}
}

func TestRecoveryGatePortableRejectsDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recovery.gate")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}

	if file, err := openHostArgumentTransactionMutationBatchRecoveryGateFile(path); err == nil {
		if file != nil {
			_ = file.Close()
		}
		t.Fatal("portable opener accepted a directory as a recovery gate")
	}

	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("directory disappeared after rejection: %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("rejected directory was replaced: mode=%v", info.Mode())
	}
}

func TestRecoveryGatePortableOpensExistingRegularFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recovery.gate")
	if err := os.WriteFile(path, []byte("gate"), 0600); err != nil {
		t.Fatal(err)
	}

	file, err := openHostArgumentTransactionMutationBatchRecoveryGateFile(path)
	if err != nil {
		t.Fatalf("open existing regular gate: %v", err)
	}
	defer file.Close()

	opened, err := file.Stat()
	if err != nil {
		t.Fatalf("stat opened gate: %v", err)
	}
	pathInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat gate path: %v", err)
	}
	if !opened.Mode().IsRegular() || !os.SameFile(opened, pathInfo) {
		t.Fatalf("opened descriptor does not match regular gate path: opened=%v path=%v", opened.Mode(), pathInfo.Mode())
	}
}

// Source: host_argument_transaction_mutation_batch_recovery_gate_open_other_test.go

func TestRecoveryGateOpenPortableRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil { t.Fatal(err) }
	registerFileTransactionStoreCleanup(t, store)
	request := newCoordinatorTestRequest(t, "gate-portable-symlink")
	target := filepath.Join(t.TempDir(), "outside-lock")
	if err := os.WriteFile(target, []byte("outside"), 0600); err != nil { t.Fatal(err) }
	if err := os.Symlink(target, store.gatePath(request)); err != nil { t.Skipf("symlink unavailable: %v", err) }
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("portable Acquire accepted a symlink recovery gate")
	}
	if _, err := os.Lstat(store.leasePath(request)); !os.IsNotExist(err) {
		t.Fatalf("rejected gate left a lease marker: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "outside" { t.Fatalf("outside lock target changed: %q err=%v", got, err) }
}
