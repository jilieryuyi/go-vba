//go:build !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly

package govba

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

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
