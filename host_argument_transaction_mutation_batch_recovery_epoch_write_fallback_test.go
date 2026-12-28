//go:build !linux && !windows

package govba

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPortableRecoveryEpochWriterCleansTempAfterDirectorySyncFailure(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	request := HostArgumentTransactionOperationRequest{
		OperationID: "portable-epoch-cleanup",
		DomainIdentity: "portable-epoch-domain",
	}
	syncErr := errors.New("injected directory sync failure")

	epoch, err := incrementRecoveryEpochAtRoot(root, rootInfo, request, func(string) error {
		return syncErr
	})
	if epoch != 0 {
		t.Fatalf("epoch = %d, want 0 when directory sync fails", epoch)
	}
	if !errors.Is(err, syncErr) {
		t.Fatalf("increment error = %v, want wrapped sync error", err)
	}

	temps, err := filepath.Glob(filepath.Join(root, ".recovery-epoch-*.tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(temps) != 0 {
		t.Fatalf("unpublished temporary files remain after publication: %v", temps)
	}

	entries, err := filepath.Glob(filepath.Join(root, "*.recovery-epoch"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("published recovery epoch entries = %d, want 1", len(entries))
	}
	data, err := os.ReadFile(entries[0])
	if err != nil {
		t.Fatal(err)
	}
	want := make([]byte, 8)
	binary.BigEndian.PutUint64(want, 1)
	if !bytes.Equal(data, want) {
		t.Fatalf("published recovery epoch = %v, want %v", data, want)
	}
}
