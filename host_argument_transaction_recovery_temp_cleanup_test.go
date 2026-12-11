package govba

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryTempCleanupUsesVerifiedRootAndRemovesOnlyMatchingRegularFiles(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	orphan := filepath.Join(root, ".recovery-lease-key-dead.tmp")
	keep := filepath.Join(root, ".recovery-lease-other-dead.tmp")
	if err := os.WriteFile(orphan, []byte("orphan"), 0600); err != nil { t.Fatal(err) }
	if err := os.WriteFile(keep, []byte("keep"), 0600); err != nil { t.Fatal(err) }
	if err := cleanupRecoveryTempsAtRoot(root, identity, []string{".recovery-lease-key-"}); err != nil { t.Fatal(err) }
	if _, err := os.Lstat(orphan); !os.IsNotExist(err) { t.Fatalf("orphan remains: %v", err) }
	if got, err := os.ReadFile(keep); err != nil || string(got) != "keep" {
		t.Fatalf("unmatched temp changed: %q err=%v", got, err)
	}
}

func TestRecoveryTempCleanupRejectsSymlinkAndReplacementRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	identity, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	outside := filepath.Join(parent, "outside")
	if err := os.WriteFile(outside, []byte("untouched"), 0600); err != nil { t.Fatal(err) }
	if err := os.Symlink(outside, filepath.Join(root, ".recovery-lease-key-link.tmp")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := cleanupRecoveryTempsAtRoot(root, identity, []string{".recovery-lease-key-"}); err == nil {
		t.Fatal("cleanup accepted a symlink temp")
	}
	if err := os.Rename(root, filepath.Join(parent, "old-root")); err != nil { t.Fatal(err) }
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	if err := cleanupRecoveryTempsAtRoot(root, identity, []string{".recovery-lease-key-"}); err == nil {
		t.Fatal("cleanup accepted replacement root")
	}
	got, err := os.ReadFile(outside)
	if err != nil || string(got) != "untouched" { t.Fatalf("outside target changed: %q err=%v", got, err) }
}

func TestRecoveryTempCleanupIgnoresEmptyPrefix(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(root, ".recovery-lease-key-dead.tmp")
	if err := os.WriteFile(orphan, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cleanupRecoveryTempsAtRoot(root, identity, []string{""}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(orphan); err != nil || string(got) != "keep" {
		t.Fatalf("empty prefix unexpectedly removed temp: %q err=%v", got, err)
	}
}
