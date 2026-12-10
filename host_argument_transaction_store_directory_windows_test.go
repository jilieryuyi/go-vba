//go:build windows

package govba

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsTransactionStoreDirectoryRelativeRead(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "store")
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	info, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(root, "record"), []byte("windows-record"), 0600); err != nil { t.Fatal(err) }

	got, err := readHostArgumentTransactionStoreFile(root, info, "record")
	if err != nil || string(got) != "windows-record" { t.Fatalf("read=%q err=%v", got, err) }
	if _, err := readHostArgumentTransactionStoreFile(root, info, "subdir"); err == nil {
		t.Fatal("directory entry was accepted as a regular transaction record")
	}
	if _, err := readHostArgumentTransactionStoreFile(root, info, "..\\outside"); err == nil {
		t.Fatal("path traversal entry name was accepted")
	}

	replacement := filepath.Join(parent, "replacement")
	if err := os.Mkdir(replacement, 0700); err != nil { t.Fatal(err) }
	if err := os.Rename(root, filepath.Join(parent, "original")); err != nil { t.Fatal(err) }
	if err := os.Rename(replacement, root); err != nil { t.Fatal(err) }
	if _, err := readHostArgumentTransactionStoreFile(root, info, "record"); err == nil {
		t.Fatal("replacement directory was accepted")
	}
}

func TestWindowsTransactionStoreDirectoryEnumerationUsesHandle(t *testing.T) {
	root := t.TempDir()
	info, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	for _, name := range []string{"one", "two"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0600); err != nil { t.Fatal(err) }
	}
	entries, err := listHostArgumentTransactionStoreDirectory(root, info)
	if err != nil { t.Fatal(err) }
	if len(entries) != 2 { t.Fatalf("entries=%d, want 2", len(entries)) }
}

func TestWindowsTransactionStorePublicationIsRelativeAndNoReplace(t *testing.T) {
	root := t.TempDir()
	info, err := os.Stat(root)
	if err != nil { t.Fatal(err) }

	if err := publishHostArgumentTransactionStoreFile(root, info, "immutable.record", []byte("first")); err != nil {
		t.Fatalf("publish first record: %v", err)
	}
	got, err := readHostArgumentTransactionStoreFile(root, info, "immutable.record")
	if err != nil || string(got) != "first" { t.Fatalf("read published record=%q err=%v", got, err) }

	if err := publishHostArgumentTransactionStoreFile(root, info, "immutable.record", []byte("second")); !errors.Is(err, os.ErrExist) {
		t.Fatalf("second publication error=%v, want os.ErrExist", err)
	}
	got, err = readHostArgumentTransactionStoreFile(root, info, "immutable.record")
	if err != nil || string(got) != "first" { t.Fatalf("no-replace publication changed record=%q err=%v", got, err) }

	entries, err := listHostArgumentTransactionStoreDirectory(root, info)
	if err != nil { t.Fatal(err) }
	if len(entries) != 1 || entries[0].Name() != "immutable.record" {
		t.Fatalf("temporary entry leaked after publication: %#v", entries)
	}
}

func TestWindowsTransactionStoreCloseOnErrorUsesInjectedCloseAndJoinsErrors(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "close-error-*")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	primary := errors.New("primary metadata failure")
	closeFailure := errors.New("injected close failure")
	called := false
	got := closeWindowsTransactionStoreFileOnErrorWith(file, "test operation", primary, func(gotFile *os.File) error {
		called = true
		if gotFile != file {
			t.Fatal("close callback received a different file")
		}
		return closeFailure
	})
	if !called {
		t.Fatal("close callback was not called")
	}
	if !errors.Is(got, primary) {
		t.Fatalf("error=%v, want primary error preserved", got)
	}
	if !errors.Is(got, closeFailure) {
		t.Fatalf("error=%v, want injected close failure preserved", got)
	}
}

func TestWindowsTransactionStoreCloseOnErrorEdgeCases(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "close-edge-*")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	primary := errors.New("primary failure")
	closeFailure := errors.New("close failure")

	t.Run("nil file does not invoke callback", func(t *testing.T) {
		called := false
		got := closeWindowsTransactionStoreFileOnErrorWith(nil, "nil file", primary, func(*os.File) error {
			called = true
			return closeFailure
		})
		if called {
			t.Fatal("close callback called for nil file")
		}
		if got != primary {
			t.Fatalf("error=%v, want original primary error", got)
		}
	})

	t.Run("nil callback preserves primary and reports misuse", func(t *testing.T) {
		got := closeWindowsTransactionStoreFileOnErrorWith(file, "nil callback", primary, nil)
		if !errors.Is(got, primary) {
			t.Fatalf("error=%v, want primary error preserved", got)
		}
		if got == primary {
			t.Fatal("missing close callback was not reported")
		}
	})

	t.Run("successful close returns primary unchanged", func(t *testing.T) {
		called := false
		got := closeWindowsTransactionStoreFileOnErrorWith(file, "successful close", primary, func(gotFile *os.File) error {
			called = true
			if gotFile != file {
				t.Fatal("close callback received a different file")
			}
			return nil
		})
		if !called {
			t.Fatal("close callback was not called")
		}
		if got != primary {
			t.Fatalf("error=%v, want original primary error unchanged", got)
		}
	})
}
