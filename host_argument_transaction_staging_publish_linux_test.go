//go:build linux

package govba

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStagingPublicationRejectsReplacedRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "staging")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "payload.tmp"), []byte("owned"), 0600); err != nil {
		t.Fatal(err)
	}

	displaced := filepath.Join(parent, "staging-original")
	if err := os.Rename(root, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}

	if err := publishHostArgumentTransactionStagingFileAtRoot(root, "payload.tmp", "payload.stage", rootInfo); err == nil {
		t.Fatal("publication accepted a replacement staging root")
	}
	if _, err := os.Stat(filepath.Join(root, "payload.stage")); !os.IsNotExist(err) {
		t.Fatalf("replacement root unexpectedly received payload: %v", err)
	}
	if _, err := os.Stat(filepath.Join(displaced, "payload.stage")); !os.IsNotExist(err) {
		t.Fatalf("displaced root unexpectedly received payload: %v", err)
	}
}

func TestStagingPublicationIsNoReplace(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "payload.tmp"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "payload.stage"), []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := publishHostArgumentTransactionStagingFileAtRoot(root, "payload.tmp", "payload.stage", rootInfo); !os.IsExist(err) {
		t.Fatalf("publication error = %v, want os.ErrExist", err)
	}
	got, err := os.ReadFile(filepath.Join(root, "payload.stage"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "existing" {
		t.Fatalf("existing payload was overwritten: %q", got)
	}
}
