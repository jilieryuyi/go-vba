//go:build !linux && !windows && !aix && !darwin && !dragonfly && !freebsd && !netbsd && !openbsd && !solaris

package govba

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestFallbackRecoveryEpochReaderRejectsInvalidEntryNames(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.epoch")
	if err := os.WriteFile(outside, []byte("12345678"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"", ".", "..", "../outside.epoch", outside} {
		t.Run(name, func(t *testing.T) {
			if _, err := readRecoveryEpochFileAtRecoveryRoot(root, rootInfo, name); err == nil {
				t.Fatalf("reader accepted invalid recovery epoch entry name %q", name)
			}
		})
	}
}

func TestFallbackRecoveryEpochReaderReadsRegularEntry(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("12345678")
	if err := os.WriteFile(filepath.Join(root, "operation.recovery-epoch"), want, 0600); err != nil {
		t.Fatal(err)
	}

	got, err := readRecoveryEpochFileAtRecoveryRoot(root, rootInfo, "operation.recovery-epoch")
	if err != nil {
		t.Fatalf("read recovery epoch: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("read recovery epoch = %q, want %q", got, want)
	}
}
