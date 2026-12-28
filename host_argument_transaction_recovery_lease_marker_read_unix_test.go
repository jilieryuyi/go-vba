//go:build aix || darwin || dragonfly || freebsd || netbsd || openbsd || solaris

package govba

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestUnixRecoveryLeaseMarkerReaderEnforcesSizeLimit(t *testing.T) {
	const maxMarkerSize = 64 * 1024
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

	if err := os.WriteFile(path, append(want, 'x'), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := readHostArgumentTransactionRecoveryLeaseMarkerFile(path); err == nil {
		t.Fatalf("accepted oversized marker (%d bytes)", len(got))
	}
}

func TestUnixRecoveryLeaseMarkerReaderRejectsSymlink(t *testing.T) {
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

func TestUnixRecoveryLeaseMarkerReaderRejectsFIFOWithoutBlocking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marker.fifo")
	if err := unix.Mkfifo(path, 0600); err != nil {
		t.Skipf("FIFO creation unavailable: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := readHostArgumentTransactionRecoveryLeaseMarkerFile(path)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("accepted FIFO as a recovery lease marker")
		}
	case <-time.After(2 * time.Second):
		// Release a blocking regression before failing, avoiding a leaked
		// goroutine that could interfere with later package tests.
		fd, openErr := unix.Open(path, unix.O_WRONLY, 0)
		if openErr == nil {
			_ = unix.Close(fd)
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		t.Fatal("FIFO recovery lease marker read blocked")
	}
}


func TestUnixRecoveryLeaseMarkerAtRootReadsVerifiedEntry(t *testing.T) {
	root := t.TempDir()
	name := "marker.json"
	want := []byte(`{"token":"inside"}`)
	if err := os.WriteFile(filepath.Join(root, name), want, 0600); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}

	got, err := readRecoveryLeaseMarkerAtRoot(root, rootInfo, name)
	if err != nil {
		t.Fatalf("read marker relative to verified root: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("read marker = %q, want %q", got, want)
	}
}

func TestUnixRecoveryLeaseMarkerAtRootRejectsFIFOWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	name := "marker.fifo"
	path := filepath.Join(root, name)
	if err := unix.Mkfifo(path, 0600); err != nil {
		t.Skipf("FIFO creation unavailable: %v", err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		_, readErr := readRecoveryLeaseMarkerAtRoot(root, rootInfo, name)
		done <- readErr
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("accepted FIFO as a recovery lease marker")
		}
	case <-time.After(2 * time.Second):
		fd, openErr := unix.Open(path, unix.O_WRONLY, 0)
		if openErr == nil {
			_ = unix.Close(fd)
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		t.Fatal("root-relative recovery marker read blocked on FIFO")
	}
}

func TestUnixRecoveryLeaseMarkerAtRootRejectsSymlink(t *testing.T) {
	root := t.TempDir()
	name := "marker.json"
	target := filepath.Join(root, "target.json")
	if err := os.WriteFile(target, []byte(`{"token":"outside"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}

	if got, err := readRecoveryLeaseMarkerAtRoot(root, rootInfo, name); err == nil {
		t.Fatalf("accepted symlink marker: %q", got)
	}
}


func TestUnixRecoveryLeaseMarkerRemovalRejectsRootReplacementAfterLstat(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = "marker.json"
	original := []byte(`{"token":"original"}`)
	replacement := []byte(`{"token":"replacement"}`)
	if err := os.WriteFile(filepath.Join(root, name), original, 0600); err != nil {
		t.Fatal(err)
	}
	oldRoot := filepath.Join(parent, "old-root")

	err = removeRecoveryEntryAtRootWithOpenHook(root, rootInfo, name, original, func() error {
		if err := os.Rename(root, oldRoot); err != nil {
			return err
		}
		if err := os.Mkdir(root, 0700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(root, name), replacement, 0600)
	})
	if err == nil {
		t.Fatal("removal accepted a root replacement after metadata validation")
	}
	if got, readErr := os.ReadFile(filepath.Join(oldRoot, name)); readErr != nil || !bytes.Equal(got, original) {
		t.Fatalf("original root marker changed: data=%q err=%v", got, readErr)
	}
	if got, readErr := os.ReadFile(filepath.Join(root, name)); readErr != nil || !bytes.Equal(got, replacement) {
		t.Fatalf("replacement root marker changed: data=%q err=%v", got, readErr)
	}
}

func TestUnixRecoveryLeaseMarkerRemovalRejectsSameContentEntryReplacement(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = "marker.json"
	path := filepath.Join(root, name)
	payload := []byte(`{"token":"same-content"}`)
	displaced := path + ".displaced"
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}

	err = removeRecoveryEntryAtRootWithOpenHook(root, rootInfo, name, payload, func() error {
		if err := os.Rename(path, displaced); err != nil {
			return err
		}
		return os.WriteFile(path, payload, 0600)
	})
	if err == nil {
		t.Fatal("removal accepted a same-content entry replacement")
	}
	if got, readErr := os.ReadFile(path); readErr != nil || !bytes.Equal(got, payload) {
		t.Fatalf("replacement marker changed: data=%q err=%v", got, readErr)
	}
	if _, statErr := os.Stat(displaced); statErr != nil {
		t.Fatalf("displaced original marker missing: %v", statErr)
	}
}


func TestUnixRecoveryLeaseMarkerPublishUsesPinnedRootAndNoReplace(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const tempName = ".lease-publish.tmp"
	const finalName = "lease.json"
	payload := []byte(`{"token":"published"}`)

	if err := publishRecoveryLeaseMarkerAtRoot(root, rootInfo, tempName, finalName, payload); err != nil {
		t.Fatalf("publish marker: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(root, finalName))
	if err != nil {
		t.Fatalf("read published marker: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("published marker = %q, want %q", got, payload)
	}
	if _, err := os.Lstat(filepath.Join(root, tempName)); !os.IsNotExist(err) {
		t.Fatalf("temporary marker still exists after successful publication: %v", err)
	}

	replacement := []byte(`{"token":"replacement"}`)
	if err := os.WriteFile(filepath.Join(root, tempName), payload, 0600); err != nil {
		t.Fatal(err)
	}
	if err := publishRecoveryLeaseMarkerAtRoot(root, rootInfo, tempName, finalName, replacement); err == nil {
		t.Fatal("publication replaced an existing final marker")
	}
	got, err = os.ReadFile(filepath.Join(root, finalName))
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("existing final marker changed: data=%q err=%v", got, err)
	}
}

func TestUnixRecoveryLeaseMarkerPublishRejectsReplacedRootIdentity(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	replacementRoot := filepath.Join(parent, "replacement")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(replacementRoot, 0700); err != nil {
		t.Fatal(err)
	}
	expected, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(root, filepath.Join(parent, "original-root")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacementRoot, root); err != nil {
		t.Fatal(err)
	}

	err = publishRecoveryLeaseMarkerAtRoot(root, expected, ".lease.tmp", "lease.json", []byte("marker"))
	if err == nil {
		t.Fatal("published marker through a replacement root")
	}
	if _, statErr := os.Lstat(filepath.Join(root, "lease.json")); !os.IsNotExist(statErr) {
		t.Fatalf("replacement root was modified: %v", statErr)
	}
}

func TestUnixRecoveryLeaseMarkerRemovalRejectsSymlinkSubstitutionAfterLstat(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = "marker.json"
	path := filepath.Join(root, name)
	target := filepath.Join(root, "outside.json")
	payload := []byte(`{"token":"original"}`)
	outside := []byte(`{"token":"outside"}`)
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, outside, 0600); err != nil {
		t.Fatal(err)
	}

	err = removeRecoveryEntryAtRootWithOpenHook(root, rootInfo, name, payload, func() error {
		if err := os.Remove(path); err != nil {
			return err
		}
		return os.Symlink(target, path)
	})
	if err == nil {
		t.Fatal("removal accepted a symlink substituted after the initial lstat")
	}
	if got, readErr := os.ReadFile(target); readErr != nil || !bytes.Equal(got, outside) {
		t.Fatalf("symlink target changed: data=%q err=%v", got, readErr)
	}
	info, statErr := os.Lstat(path)
	if statErr != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("substituted symlink was unexpectedly removed: info=%v err=%v", info, statErr)
	}
}

func TestUnixRecoveryLeaseMarkerRemovalRejectsFIFOSubstitutionWithoutBlocking(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = "marker.json"
	path := filepath.Join(root, name)
	payload := []byte(`{"token":"original"}`)
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		done <- removeRecoveryEntryAtRootWithOpenHook(root, rootInfo, name, payload, func() error {
			if err := os.Remove(path); err != nil {
				return err
			}
			return unix.Mkfifo(path, 0600)
		})
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("removal accepted a FIFO substituted after the initial lstat")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("removal blocked while opening a substituted FIFO")
	}
	info, statErr := os.Lstat(path)
	if statErr != nil || info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("substituted FIFO was unexpectedly removed: info=%v err=%v", info, statErr)
	}
}
