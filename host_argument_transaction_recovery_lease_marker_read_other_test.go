//go:build !linux && !js && !wasip1

package govba

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPortableRecoveryLeaseMarkerReaderEnforcesSizeLimit(t *testing.T) {
	const maxMarkerSize = 64 * 1024

	t.Run("accepts exact limit", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "marker.json")
		want := bytes.Repeat([]byte("m"), maxMarkerSize)
		if err := os.WriteFile(path, want, 0600); err != nil {
			t.Fatal(err)
		}

		got, err := readHostArgumentTransactionRecoveryLeaseMarkerFile(path)
		if err != nil {
			t.Fatalf("read marker at exact size limit: %v", err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("read %d bytes, want %d", len(got), len(want))
		}
	})

	t.Run("rejects one byte over limit", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "marker.json")
		if err := os.WriteFile(path, bytes.Repeat([]byte("m"), maxMarkerSize+1), 0600); err != nil {
			t.Fatal(err)
		}

		if got, err := readHostArgumentTransactionRecoveryLeaseMarkerFile(path); err == nil {
			t.Fatalf("accepted oversized marker (%d bytes)", len(got))
		}
	})
}

func TestPortableRecoveryLeaseMarkerReaderRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target.json")
	link := filepath.Join(root, "marker.json")
	if err := os.WriteFile(target, []byte(`{"token":"outside"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	if got, err := readHostArgumentTransactionRecoveryLeaseMarkerFile(link); err == nil {
		t.Fatalf("accepted symlink marker: %q", got)
	}
}
