//go:build freebsd

package govba

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func requireFreeBSDWALSnapshotQuarantine(t *testing.T) {
	t.Helper()
	osrel, err := unix.SysctlUint32("kern.osreldate")
	if err != nil {
		t.Fatalf("read FreeBSD kernel release: %v", err)
	}
	if !freeBSDSupportsWALLeaseRenameat2(osrel) {
		t.Skipf("WAL snapshot quarantine requires FreeBSD 15.1+ (kern.osreldate=%d)", osrel)
	}
}

func openFreeBSDWALForCleanupTest(t *testing.T, root string) (string, *os.File, *os.File) {
	t.Helper()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(root, "registry.wal")
	directory, wal, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = wal.Close()
		_ = directory.Close()
	})
	return walPath, directory, wal
}

func TestFreeBSDWALSnapshotTempCleanupRemovesVerifiedOrphan(t *testing.T) {
	requireFreeBSDWALSnapshotQuarantine(t)
	root := t.TempDir()
	walPath, directory, wal := openFreeBSDWALForCleanupTest(t, root)
	tempPath := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"orphan.tmp")
	if err := os.WriteFile(tempPath, []byte("verified orphan"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, wal); err != nil {
		t.Fatalf("cleanup verified FreeBSD WAL snapshot orphan: %v", err)
	}
	if _, err := os.Lstat(tempPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("verified FreeBSD WAL snapshot orphan remains: %v", err)
	}
}

func TestFreeBSDWALSnapshotTempCleanupRejectsHardLinkAlias(t *testing.T) {
	requireFreeBSDWALSnapshotQuarantine(t)
	root := t.TempDir()
	walPath, directory, wal := openFreeBSDWALForCleanupTest(t, root)
	tempPath := filepath.Join(root, walSnapshotTempPatternPrefix(walPath+".snapshot")+"aliased.tmp")
	aliasPath := tempPath + ".alias"
	const payload = "hard-linked FreeBSD snapshot temp"
	if err := os.WriteFile(tempPath, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(tempPath, aliasPath); err != nil {
		t.Skipf("filesystem does not support hard links: %v", err)
	}
	err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, wal)
	if err == nil {
		t.Fatal("FreeBSD WAL cleanup removed a hard-linked snapshot temp")
	}
	for _, path := range []string{tempPath, aliasPath} {
		if got, readErr := os.ReadFile(path); readErr != nil || string(got) != payload {
			t.Fatalf("hard-link entry %s changed: data=%q err=%v", path, got, readErr)
		}
	}
}

func TestFreeBSDWALSnapshotTempCleanupPreservesReplacementAfterEnumeration(t *testing.T) {
	requireFreeBSDWALSnapshotQuarantine(t)
	root := t.TempDir()
	walPath, directory, wal := openFreeBSDWALForCleanupTest(t, root)
	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	tempPath := filepath.Join(root, prefix+"orphan.tmp")
	displaced := tempPath + ".displaced"
	const original = "enumerated original FreeBSD snapshot temp"
	const replacement = "replacement must survive FreeBSD cleanup"
	if err := os.WriteFile(tempPath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	err := cleanupFreeBSDWALSnapshotTempsAtDirectoryWithHooks(directory, walPath, wal, func() error {
		if err := os.Rename(tempPath, displaced); err != nil {
			return err
		}
		return os.WriteFile(tempPath, []byte(replacement), 0600)
	}, nil)
	if err == nil {
		t.Fatal("FreeBSD WAL cleanup accepted a replacement installed after enumeration")
	}
	if got, readErr := os.ReadFile(tempPath); readErr != nil || string(got) != replacement {
		t.Fatalf("replacement WAL temp changed: data=%q err=%v", got, readErr)
	}
	if got, readErr := os.ReadFile(displaced); readErr != nil || string(got) != original {
		t.Fatalf("displaced original WAL temp changed: data=%q err=%v", got, readErr)
	}
}

func TestFreeBSDWALSnapshotTempCleanupRevalidatesQuarantinedIdentity(t *testing.T) {
	requireFreeBSDWALSnapshotQuarantine(t)
	root := t.TempDir()
	walPath, directory, wal := openFreeBSDWALForCleanupTest(t, root)
	prefix := walSnapshotTempPatternPrefix(walPath + ".snapshot")
	tempPath := filepath.Join(root, prefix+"orphan.tmp")
	const original = "original quarantined FreeBSD snapshot temp"
	const replacement = "replacement at quarantine name must survive"
	if err := os.WriteFile(tempPath, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	err := cleanupFreeBSDWALSnapshotTempsAtDirectoryWithHooks(directory, walPath, wal, nil, func(quarantine string) error {
		quarantinePath := filepath.Join(root, quarantine)
		if err := os.Rename(quarantinePath, tempPath+".displaced"); err != nil {
			return err
		}
		return os.WriteFile(quarantinePath, []byte(replacement), 0600)
	})
	if err == nil {
		t.Fatal("FreeBSD WAL cleanup accepted a replacement at the quarantine name")
	}
	if got, readErr := os.ReadFile(tempPath); readErr != nil || string(got) != replacement {
		t.Fatalf("restored quarantine replacement changed: data=%q err=%v", got, readErr)
	}
	if got, readErr := os.ReadFile(tempPath+".displaced"); readErr != nil || string(got) != original {
		t.Fatalf("displaced original quarantine inode changed: data=%q err=%v", got, readErr)
	}
}

func TestFreeBSDWALSnapshotQuarantineRestoresOriginalAfterValidationFailure(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "snapshot.tmp")
	const payload = "original snapshot restored after validation failure"
	if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	expected, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	calls := 0
	injectedErr := errors.New("injected post-quarantine validation failure")
	renameEntry := func(_ int, oldName, newName string) error {
		calls++
		return os.Rename(filepath.Join(root, oldName), filepath.Join(root, newName))
	}
	removed, err := quarantineAndRemoveFreeBSDWALSnapshotTempWithRename(
		-1, filepath.Base(path), "snapshot-", expected,
		func(string) error { return injectedErr },
		renameEntry,
	)
	if !errors.Is(err, injectedErr) {
		t.Fatalf("cleanup error = %v, want injected validation error", err)
	}
	if removed || calls != 2 {
		t.Fatalf("removed=%v rename calls=%d, want false and quarantine+restore", removed, calls)
	}
	current, statErr := os.Lstat(path)
	if statErr != nil || !os.SameFile(expected, current) {
		t.Fatalf("restored snapshot identity changed: info=%v err=%v", current, statErr)
	}
	if got, readErr := os.ReadFile(path); readErr != nil || string(got) != payload {
		t.Fatalf("restored snapshot content changed: data=%q err=%v", got, readErr)
	}
}

func TestFreeBSDWALSnapshotQuarantinePreservesEntryWhenRestoreFails(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "snapshot.tmp")
	const payload = "original snapshot must remain quarantined when restore fails"
	if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	expected, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	calls := 0
	quarantineName := ""
	renameEntry := func(_ int, oldName, newName string) error {
		calls++
		if calls == 1 {
			quarantineName = newName
			return os.Rename(filepath.Join(root, oldName), filepath.Join(root, newName))
		}
		if calls == 2 {
			return syscall.EIO
		}
		return errors.New("unexpected rename call")
	}
	injectedErr := errors.New("injected post-quarantine validation failure")
	removed, err := quarantineAndRemoveFreeBSDWALSnapshotTempWithRename(
		-1, filepath.Base(path), "snapshot-", expected,
		func(string) error { return injectedErr },
		renameEntry,
	)
	if !errors.Is(err, injectedErr) || !errors.Is(err, syscall.EIO) {
		t.Fatalf("cleanup error = %v, want validation and restore errors", err)
	}
	if removed || calls != 2 {
		t.Fatalf("removed=%v rename calls=%d, want false and quarantine+failed restore", removed, calls)
	}
	if _, statErr := os.Lstat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("original path unexpectedly exists after injected restore failure: %v", statErr)
	}
	if quarantineName == "" {
		t.Fatal("quarantine name was not recorded")
	}
	quarantinedPath := filepath.Join(root, quarantineName)
	current, statErr := os.Lstat(quarantinedPath)
	if statErr != nil || !os.SameFile(expected, current) {
		t.Fatalf("quarantined snapshot identity changed: info=%v err=%v", current, statErr)
	}
	if got, readErr := os.ReadFile(quarantinedPath); readErr != nil || string(got) != payload {
		t.Fatalf("quarantined snapshot content changed: data=%q err=%v", got, readErr)
	}
}

func TestFreeBSDWALSnapshotQuarantineCollisionExhaustionPreservesEntry(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "snapshot.tmp")
	const payload = "entry must survive quarantine-name collisions"
	if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	calls := 0
	removed, err := quarantineAndRemoveFreeBSDWALSnapshotTempWithRename(
		-1, filepath.Base(path), "snapshot-", info, nil,
		func(int, string, string) error {
			calls++
			return syscall.EEXIST
		},
	)
	if err == nil {
		t.Fatal("quarantine unexpectedly succeeded after every destination collided")
	}
	if removed {
		t.Fatal("collision exhaustion reported that the entry was removed")
	}
	if calls != 8 {
		t.Fatalf("rename attempts = %d, want bounded retry count 8", calls)
	}
	current, statErr := os.Lstat(path)
	if statErr != nil || !os.SameFile(info, current) {
		t.Fatalf("collision exhaustion changed original entry identity: info=%v err=%v", current, statErr)
	}
	if got, readErr := os.ReadFile(path); readErr != nil || string(got) != payload {
		t.Fatalf("collision exhaustion changed original entry data: data=%q err=%v", got, readErr)
	}
}

func TestFreeBSDWALSnapshotQuarantineRenameFailurePreservesEntry(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "snapshot.tmp")
	const payload = "entry must survive quarantine syscall failure"
	if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	calls := 0
	removed, err := quarantineAndRemoveFreeBSDWALSnapshotTempWithRename(
		-1, filepath.Base(path), "snapshot-", info, nil,
		func(int, string, string) error {
			calls++
			return syscall.EIO
		},
	)
	if !errors.Is(err, syscall.EIO) {
		t.Fatalf("quarantine error = %v, want EIO", err)
	}
	if removed || calls != 1 {
		t.Fatalf("removed=%v rename attempts=%d, want false and one attempt", removed, calls)
	}
	current, statErr := os.Lstat(path)
	if statErr != nil || !os.SameFile(info, current) {
		t.Fatalf("failed quarantine changed original entry identity: info=%v err=%v", current, statErr)
	}
	if got, readErr := os.ReadFile(path); readErr != nil || string(got) != payload {
		t.Fatalf("failed quarantine changed original entry data: data=%q err=%v", got, readErr)
	}
}

func TestFreeBSDWALSnapshotQuarantineMissingEntryIsNoop(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "snapshot.tmp")
	calls := 0
	removed, err := quarantineAndRemoveFreeBSDWALSnapshotTempWithRename(
		-1, filepath.Base(path), "snapshot-", nil, nil,
		func(int, string, string) error {
			calls++
			return syscall.ENOENT
		},
	)
	if err != nil {
		t.Fatalf("missing snapshot temp cleanup: %v", err)
	}
	if removed || calls != 1 {
		t.Fatalf("removed=%v rename attempts=%d, want false and one attempt", removed, calls)
	}
}

func TestFreeBSDWALLeaseRenameat2VersionGate(t *testing.T) {
	tests := []struct {
		osrel uint32
		want  bool
	}{
		{osrel: 1500999, want: false},
		{osrel: 1501000, want: true},
		{osrel: 1599999, want: true},
		{osrel: 1600000, want: true},
	}
	for _, test := range tests {
		if got := freeBSDSupportsWALLeaseRenameat2(test.osrel); got != test.want {
			t.Errorf("freeBSDSupportsWALLeaseRenameat2(%d) = %v, want %v", test.osrel, got, test.want)
		}
	}
}

func TestFreeBSDWALLeaseRemovalRestoresReplacementAfterQuarantine(t *testing.T) {
	osrel, err := unix.SysctlUint32("kern.osreldate")
	if err != nil {
		t.Fatalf("read FreeBSD kernel release: %v", err)
	}
	if !freeBSDSupportsWALLeaseRenameat2(osrel) {
		t.Skipf("renameat2 is unavailable before FreeBSD 15.1 (kern.osreldate=%d)", osrel)
	}

	directoryPath := t.TempDir()
	if err := os.Chmod(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(directoryPath, "writer.lease")
	displacedPath := path + ".displaced"
	const original = "original lease marker"
	const replacement = "replacement must not be removed"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	err = removeHostArgumentTransactionWALLeaseMarkerAtDirectoryWithHook(
		directory, path, directoryInfo, markerInfo, func() error {
			if err := os.Rename(path, displacedPath); err != nil {
				return err
			}
			return os.WriteFile(path, []byte(replacement), 0600)
		},
	)
	if err == nil {
		t.Fatal("replacement marker was accepted and removed")
	}

	if got, readErr := os.ReadFile(path); readErr != nil || string(got) != replacement {
		t.Fatalf("replacement marker changed: data=%q err=%v", got, readErr)
	}
	if got, readErr := os.ReadFile(displacedPath); readErr != nil || string(got) != original {
		t.Fatalf("original marker changed: data=%q err=%v", got, readErr)
	}
}

func TestFreeBSDWALLeaseRemovalRefusesUnsupportedFilesystem(t *testing.T) {
	directoryPath := t.TempDir()
	if err := os.Chmod(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()

	path := filepath.Join(directoryPath, "writer.lease")
	const marker = "original lease marker"
	if err := os.WriteFile(path, []byte(marker), 0600); err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	err = removeFreeBSDWALWriterLeaseMarkerAtDirectoryWithRename(
		directory, filepath.Base(path), path, markerInfo, nil,
		func(int, string, string) error { return syscall.EOPNOTSUPP },
	)
	if !errors.Is(err, syscall.EOPNOTSUPP) {
		t.Fatalf("cleanup error = %v, want EOPNOTSUPP", err)
	}
	currentInfo, statErr := os.Lstat(path)
	if statErr != nil || !os.SameFile(markerInfo, currentInfo) {
		t.Fatalf("unsupported filesystem changed marker identity: info=%v err=%v", currentInfo, statErr)
	}
	if got, readErr := os.ReadFile(path); readErr != nil || string(got) != marker {
		t.Fatalf("unsupported filesystem changed marker data: data=%q err=%v", got, readErr)
	}
}

func TestFreeBSDRecoveryTempRemovalRefusesUnsupportedFilesystem(t *testing.T) {
	directoryPath := t.TempDir()
	if err := os.Chmod(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()

	path := filepath.Join(directoryPath, ".recovery-lease-key-unsupported.tmp")
	const payload = "original recovery temp"
	if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	err = removeFreeBSDRecoveryTempAtDirectoryWithRename(
		directory, filepath.Base(path), info, nil,
		func(int, string, string) error { return syscall.EOPNOTSUPP },
	)
	if !errors.Is(err, syscall.EOPNOTSUPP) {
		t.Fatalf("cleanup error = %v, want EOPNOTSUPP", err)
	}
	current, statErr := os.Lstat(path)
	if statErr != nil || !os.SameFile(info, current) {
		t.Fatalf("unsupported filesystem changed recovery temp identity: info=%v err=%v", current, statErr)
	}
	if got, readErr := os.ReadFile(path); readErr != nil || string(got) != payload {
		t.Fatalf("unsupported filesystem changed recovery temp data: data=%q err=%v", got, readErr)
	}
}

func TestFreeBSDRecoveryTempCleanupPreservesReplacementAfterEnumeration(t *testing.T) {
	osrel, err := unix.SysctlUint32("kern.osreldate")
	if err != nil {
		t.Fatalf("read FreeBSD kernel release: %v", err)
	}
	if !freeBSDSupportsWALLeaseRenameat2(osrel) {
		t.Skipf("renameat2 is unavailable before FreeBSD 15.1 (kern.osreldate=%d)", osrel)
	}

	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".recovery-lease-key-replaced.tmp")
	displaced := path + ".displaced"
	payload := []byte("same-content FreeBSD recovery temp replacement")
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	originalInfo, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	err = cleanupRecoveryTempsAtRootWithEnumerationHook(root, rootInfo, []string{".recovery-lease-key-"}, func() error {
		if err := os.Rename(path, displaced); err != nil {
			return err
		}
		return os.WriteFile(path, payload, 0600)
	})
	if err == nil {
		t.Fatal("FreeBSD cleanup accepted a replacement after enumeration")
	}
	replacement, err := os.ReadFile(path)
	if err != nil || string(replacement) != string(payload) {
		t.Fatalf("replacement recovery temp changed: data=%q err=%v", replacement, err)
	}
	displacedInfo, err := os.Lstat(displaced)
	if err != nil || !os.SameFile(originalInfo, displacedInfo) {
		t.Fatalf("original recovery temp identity was not preserved: info=%v err=%v", displacedInfo, err)
	}
}

func TestFreeBSDRecoveryTempCleanupRemovesVerifiedOrphan(t *testing.T) {
	osrel, err := unix.SysctlUint32("kern.osreldate")
	if err != nil {
		t.Fatalf("read FreeBSD kernel release: %v", err)
	}
	if !freeBSDSupportsWALLeaseRenameat2(osrel) {
		t.Skipf("renameat2 is unavailable before FreeBSD 15.1 (kern.osreldate=%d)", osrel)
	}
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".recovery-lease-key-success.tmp")
	if err := os.WriteFile(path, []byte("verified orphan"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cleanupRecoveryTempsAtRoot(root, rootInfo, []string{".recovery-lease-key-"}); err != nil {
		t.Fatalf("cleanup verified orphan: %v", err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("verified orphan still exists or has unexpected stat error: %v", err)
	}
}


func TestFreeBSDRecoveryTempCleanupSyncFailureCanBeRetried(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".recovery-lease-key-sync.tmp")
	if err := os.WriteFile(path, []byte("orphan"), 0600); err != nil {
		t.Fatal(err)
	}
	syncErr := errors.New("injected directory sync failure")
	syncCalls := 0
	err = cleanupRecoveryTempsAtRootWithSyncHook(root, rootInfo, []string{".recovery-lease-key-"}, func(*os.File) error {
		syncCalls++
		return syncErr
	}, nil)
	if !errors.Is(err, syncErr) {
		t.Fatalf("cleanup error = %v, want injected sync failure", err)
	}
	if _, statErr := os.Lstat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("orphan remains after cleanup: %v", statErr)
	}
	if syncCalls != 1 {
		t.Fatalf("directory sync calls = %d, want 1", syncCalls)
	}

	syncCalls = 0
	if err := cleanupRecoveryTempsAtRootWithSyncHook(root, rootInfo, []string{".recovery-lease-key-"}, func(*os.File) error {
		syncCalls++
		return nil
	}, nil); err != nil {
		t.Fatalf("retry empty cleanup and sync directory: %v", err)
	}
	if syncCalls != 1 {
		t.Fatalf("empty retry directory sync calls = %d, want 1", syncCalls)
	}
}


func TestFreeBSDWALSnapshotTempCleanupRefusesUnsupportedFilesystem(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "registry.wal.snapshot-unsupported.tmp")
	const payload = "original WAL snapshot temp"
	if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()

	err = quarantineAndRemoveFreeBSDWALSnapshotTempWithRename(
		int(directory.Fd()), filepath.Base(path), "registry.wal.snapshot-", info, nil,
		func(int, string, string) error { return syscall.EOPNOTSUPP },
	)
	if !errors.Is(err, syscall.EOPNOTSUPP) {
		t.Fatalf("cleanup error = %v, want EOPNOTSUPP", err)
	}
	current, statErr := os.Lstat(path)
	if statErr != nil || !os.SameFile(info, current) {
		t.Fatalf("unsupported filesystem changed temp identity: info=%v err=%v", current, statErr)
	}
	if got, readErr := os.ReadFile(path); readErr != nil || string(got) != payload {
		t.Fatalf("unsupported filesystem changed temp data: data=%q err=%v", got, readErr)
	}
}


func TestFreeBSDWALSnapshotTempCleanupFailsClosedWhenRenamePrimitiveUnavailable(t *testing.T) {
	tests := []struct {
		name       string
		rename     func(int, string, string) error
		wantErr    error
		wantCalls  int
	}{
		{
			name: "missing primitive",
		},
		{
			name: "unsupported operation",
			rename: func(int, string, string) error {
				return syscall.EOPNOTSUPP
			},
			wantErr:   syscall.EOPNOTSUPP,
			wantCalls: 1,
		},
		{
			name: "unexpected I/O failure",
			rename: func(int, string, string) error {
				return syscall.EIO
			},
			wantErr:   syscall.EIO,
			wantCalls: 1,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.Chmod(root, 0700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, "registry.wal.snapshot-unavailable.tmp")
			const payload = "original WAL snapshot temp"
			if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
				t.Fatal(err)
			}
			expected, err := os.Lstat(path)
			if err != nil {
				t.Fatal(err)
			}
			directory, err := os.Open(root)
			if err != nil {
				t.Fatal(err)
			}
			defer directory.Close()

			calls := 0
			rename := test.rename
			if rename != nil {
				originalRename := rename
				rename = func(dirFD int, oldName, newName string) error {
					calls++
					return originalRename(dirFD, oldName, newName)
				}
			}
			_, cleanupErr := quarantineAndRemoveFreeBSDWALSnapshotTempWithRename(
				int(directory.Fd()), filepath.Base(path), "registry.wal.snapshot-", expected, nil, rename,
			)
			if cleanupErr == nil {
				t.Fatal("cleanup unexpectedly succeeded without a working exclusive rename")
			}
			if test.wantErr != nil && !errors.Is(cleanupErr, test.wantErr) {
				t.Fatalf("cleanup error = %v, want %v", cleanupErr, test.wantErr)
			}
			if calls != test.wantCalls {
				t.Fatalf("rename calls = %d, want %d", calls, test.wantCalls)
			}
			current, statErr := os.Lstat(path)
			if statErr != nil || !os.SameFile(expected, current) {
				t.Fatalf("unavailable primitive changed temp identity: info=%v err=%v", current, statErr)
			}
			if got, readErr := os.ReadFile(path); readErr != nil || string(got) != payload {
				t.Fatalf("unavailable primitive changed temp data: data=%q err=%v", got, readErr)
			}
		})
	}
}

func TestFreeBSDWALSnapshotTempCleanupFailsClosedAfterQuarantineNameCollisions(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "registry.wal.snapshot-collision.tmp")
	const payload = "original WAL snapshot temp"
	if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
		t.Fatal(err)
	}
	expected, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()

	renameCalls := 0
	_, err = quarantineAndRemoveFreeBSDWALSnapshotTempWithRename(
		int(directory.Fd()), filepath.Base(path), "registry.wal.snapshot-", expected, nil,
		func(int, string, string) error {
			renameCalls++
			return syscall.EEXIST
		},
	)
	if err == nil {
		t.Fatal("cleanup unexpectedly succeeded after every quarantine name collided")
	}
	if renameCalls != 8 {
		t.Fatalf("quarantine rename attempts = %d, want 8", renameCalls)
	}
	current, statErr := os.Lstat(path)
	if statErr != nil || !os.SameFile(expected, current) {
		t.Fatalf("collision exhaustion changed temp identity: info=%v err=%v", current, statErr)
	}
	if got, readErr := os.ReadFile(path); readErr != nil || string(got) != payload {
		t.Fatalf("collision exhaustion changed temp data: data=%q err=%v", got, readErr)
	}
}

func TestFreeBSDWALSnapshotTempCleanupPreservesQuarantineWhenRestoreTargetExists(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()

	path := filepath.Join(root, "registry.wal.snapshot-restore.tmp")
	const original = "original quarantined WAL temp"
	const replacement = "replacement at original name"
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	expected, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}

	renameCalls := 0
	quarantineName := ""
	renameEntry := func(_ int, oldName, newName string) error {
		renameCalls++
		if renameCalls == 1 {
			quarantineName = newName
			return os.Rename(filepath.Join(root, oldName), filepath.Join(root, newName))
		}
		if renameCalls == 2 {
			return syscall.EEXIST
		}
		return errors.New("unexpected rename call")
	}
	injectedErr := errors.New("injected post-quarantine validation failure")
	_, err = quarantineAndRemoveFreeBSDWALSnapshotTempWithRename(
		int(directory.Fd()), filepath.Base(path), "registry.wal.snapshot-", expected,
		func(string) error {
			if err := os.WriteFile(path, []byte(replacement), 0600); err != nil {
				return err
			}
			return injectedErr
		},
		renameEntry,
	)
	if !errors.Is(err, injectedErr) {
		t.Fatalf("cleanup error = %v, want injected post-quarantine error", err)
	}
	if !errors.Is(err, syscall.EEXIST) {
		t.Fatalf("cleanup error = %v, want restore EEXIST", err)
	}
	if renameCalls != 2 {
		t.Fatalf("rename calls = %d, want 2", renameCalls)
	}
	if got, readErr := os.ReadFile(path); readErr != nil || string(got) != replacement {
		t.Fatalf("replacement at original path changed: data=%q err=%v", got, readErr)
	}
	if quarantineName == "" {
		t.Fatal("quarantine name was not recorded")
	}
	quarantinedPath := filepath.Join(root, quarantineName)
	if got, readErr := os.ReadFile(quarantinedPath); readErr != nil || string(got) != original {
		t.Fatalf("original quarantined inode was not preserved: data=%q err=%v", got, readErr)
	}
}
