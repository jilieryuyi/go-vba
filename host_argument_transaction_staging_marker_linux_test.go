//go:build linux

package govba

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStagingPayloadReadRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	target := filepath.Join(t.TempDir(), "foreign")
	if err := os.WriteFile(target, []byte("foreign"), 0600); err != nil { t.Fatal(err) }
	if err := os.Symlink(target, filepath.Join(root, "payload.stage")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := readHostArgumentTransactionStagingFileAtRoot(root, "payload.stage", rootInfo); err == nil {
		t.Fatal("staging payload read followed a symlink")
	}
}

func TestStagingPayloadReadRejectsReplacedRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "staging")
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	rootInfo, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	displaced := filepath.Join(parent, "original")
	if err := os.Rename(root, displaced); err != nil { t.Fatal(err) }
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(root, "payload.stage"), []byte("replacement"), 0600); err != nil { t.Fatal(err) }
	if _, err := readHostArgumentTransactionStagingFileAtRoot(root, "payload.stage", rootInfo); err == nil {
		t.Fatal("staging payload read accepted a replacement root")
	}
}
