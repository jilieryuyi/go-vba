//go:build windows
package govba

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"unsafe"
)

// Source: host_argument_transaction_mutation_batch_recovery_gate_windows_test.go

func TestWindowsRecoveryGateLockFileExAcquisitionAndRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "operation.recovery-gate")
	first, err := openHostArgumentTransactionMutationBatchRecoveryGateFile(path)
	if err != nil {
		t.Fatalf("open first gate handle: %v", err)
	}
	second, err := openHostArgumentTransactionMutationBatchRecoveryGateFile(path)
	if err != nil {
		_ = first.Close()
		t.Fatalf("open second gate handle: %v", err)
	}
	defer second.Close()

	locked, err := tryLockHostArgumentTransactionMutationBatchRecoveryGate(first)
	if err != nil || !locked {
		t.Fatalf("first LockFileEx=(%v,%v), want (true,nil)", locked, err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close first gate handle: %v", err)
	}
	locked, err = tryLockHostArgumentTransactionMutationBatchRecoveryGate(second)
	if err != nil || !locked {
		t.Fatalf("LockFileEx after first handle close=(%v,%v), want (true,nil)", locked, err)
	}
}

func TestWindowsRecoveryGateOpenRejectsReparsePoint(t *testing.T) {
	root := t.TempDir()
	store, err := OpenFileHostArgumentTransactionMutationBatchRecoveryLeaseStore(root)
	if err != nil {
		t.Fatal(err)
	}
	registerFileTransactionStoreCleanup(t, store)
	request := newCoordinatorTestRequest(t, "windows-gate-reparse")
	target := filepath.Join(t.TempDir(), "outside-lock")
	const sentinel = "external target must remain unchanged"
	if err := os.WriteFile(target, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	gatePath := store.gatePath(request)
	if err := os.Symlink(target, gatePath); err != nil {
		t.Skipf("Windows symlink privilege or Developer Mode unavailable: %v", err)
	}
	if _, err := store.Acquire(context.Background(), request); err == nil {
		t.Fatal("Acquire accepted a recovery gate reparse point")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != sentinel {
		t.Fatalf("reparse target changed: %q err=%v", got, err)
	}
	info, err := os.Lstat(gatePath)
	if err != nil {
		t.Fatalf("reparse entry disappeared: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("reparse entry was replaced: mode=%v", info.Mode())
	}
}

func TestWindowsRecoveryGateHandlePreventsRenameUntilClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stable.recovery-gate")
	file, err := openHostArgumentTransactionMutationBatchRecoveryGateFile(path)
	if err != nil { t.Fatal(err) }
	renamed := path + ".renamed"
	if err := os.Rename(path, renamed); err == nil {
		_ = file.Close()
		t.Fatal("renamed gate while a non-delete-sharing handle was open")
	}
	if err := file.Close(); err != nil { t.Fatal(err) }
	if err := os.Rename(path, renamed); err != nil {
		t.Fatalf("rename gate after handle close: %v", err)
	}
}


func TestWindowsRecoveryGateRootRelativeOpenAndIdentity(t *testing.T) {
	root := filepath.Join(t.TempDir(), "lease-root")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	expected, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	name := "operation.recovery-gate"
	gate, err := openHostArgumentTransactionMutationBatchRecoveryGateAtRoot(root, expected, name)
	if err != nil {
		t.Fatalf("open root-relative gate: %v", err)
	}
	defer gate.Close()

	locked, err := tryLockHostArgumentTransactionMutationBatchRecoveryGate(gate)
	if err != nil || !locked {
		t.Fatalf("LockFileEx on root-relative gate=(%v,%v), want (true,nil)", locked, err)
	}
	if err := validateHostArgumentTransactionMutationBatchRecoveryGateIdentityAtRoot(root, expected, name, gate); err != nil {
		t.Fatalf("validate root-relative gate identity: %v", err)
	}
	info, err := os.Lstat(filepath.Join(root, name))
	if err != nil {
		t.Fatalf("stat root-relative gate entry: %v", err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("root-relative gate mode=%v, want regular file", info.Mode())
	}
}

func TestWindowsRecoveryGateRootRelativeOpenRejectsReparsePoint(t *testing.T) {
	root := t.TempDir()
	expected, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "outside-gate")
	const sentinel = "do not modify"
	if err := os.WriteFile(target, []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	name := "reparse.recovery-gate"
	if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
		t.Skipf("Windows symlink privilege or Developer Mode unavailable: %v", err)
	}
	if _, err := openHostArgumentTransactionMutationBatchRecoveryGateAtRoot(root, expected, name); err == nil {
		t.Fatal("root-relative gate open accepted a reparse point")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != sentinel {
		t.Fatalf("reparse target changed: data=%q err=%v", got, err)
	}
}

func TestWindowsPinnedDirectoryRejectsRootReparsePoint(t *testing.T) {
	parent := t.TempDir()
	actual := filepath.Join(parent, "actual-root")
	root := filepath.Join(parent, "root-link")
	if err := os.Mkdir(actual, 0700); err != nil {
		t.Fatal(err)
	}
	identity, err := os.Stat(actual)
	if err != nil {
		t.Fatal(err)
	}
	const sentinelName = "sentinel"
	const sentinel = "original directory must remain untouched"
	if err := os.WriteFile(filepath.Join(actual, sentinelName), []byte(sentinel), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(actual, root); err != nil {
		t.Skipf("Windows directory symlink privilege or Developer Mode unavailable: %v", err)
	}

	if dir, err := openHostArgumentTransactionStoreDirectoryPlatform(root, identity); err == nil {
		_ = dir.Close()
		t.Fatal("pinned directory opener accepted a root reparse point")
	}
	got, err := os.ReadFile(filepath.Join(actual, sentinelName))
	if err != nil || got == nil || string(got) != sentinel {
		t.Fatalf("target directory changed: data=%q err=%v", got, err)
	}
}

// Source: host_argument_transaction_recovery_lease_marker_root_windows_test.go

func TestWindowsRecoveryLeaseMarkerRootPublishReadRemove(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const tempName = ".recovery-lease-test.tmp"
	const finalName = "marker.json"
	want := []byte(`{"version":2,"epoch":7}`)
	if err := publishRecoveryLeaseMarkerAtRoot(root, identity, tempName, finalName, want); err != nil {
		t.Fatal(err)
	}
	got, err := readRecoveryLeaseMarkerAtRoot(root, identity, finalName)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("marker=%q want=%q", got, want)
	}
	if _, err := os.Lstat(filepath.Join(root, tempName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary marker name remains: %v", err)
	}
	if err := removeRecoveryEntryAtRoot(root, identity, finalName, want); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, finalName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker remains after relative removal: %v", err)
	}
}

func TestWindowsRecoveryLeaseMarkerRootRejectsCollision(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const tempName = ".recovery-lease-collision.tmp"
	const finalName = "marker.json"
	existing := []byte("existing-owner")
	if err := os.WriteFile(filepath.Join(root, finalName), existing, 0600); err != nil {
		t.Fatal(err)
	}
	err = publishRecoveryLeaseMarkerAtRoot(root, identity, tempName, finalName, []byte("new-owner"))
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("publish error=%v, want os.ErrExist", err)
	}
	got, err := os.ReadFile(filepath.Join(root, finalName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, existing) {
		t.Fatalf("existing owner marker overwritten: %q", got)
	}
	if _, err := os.Lstat(filepath.Join(root, tempName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary marker name remains after collision: %v", err)
	}
}

func TestWindowsRecoveryLeaseMarkerRootRejectsReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	initialInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	// Match the production store contract: keep the original directory pinned
	// and derive the identity from its open handle. A pathname-only Stat does
	// not prevent Windows from recycling a directory file ID after replacement.
	rootHandle, err := openHostArgumentTransactionStoreDirectoryPlatform(root, initialInfo)
	if err != nil {
		t.Fatalf("pin original recovery lease root: %v", err)
	}
	defer rootHandle.Close()
	identity, err := rootHandle.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(root, filepath.Join(parent, "old-root")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}

	const markerName = "marker.json"
	const markerData = "replacement-owner"
	if err := os.WriteFile(filepath.Join(root, markerName), []byte(markerData), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readRecoveryLeaseMarkerAtRoot(root, identity, markerName); err == nil {
		t.Fatal("marker reader accepted a replacement root")
	}
	if err := removeRecoveryEntryAtRoot(root, identity, markerName, []byte(markerData)); err == nil {
		t.Fatal("marker remover accepted a replacement root")
	}
	if err := publishRecoveryLeaseMarkerAtRoot(root, identity, ".temp.tmp", "published.json", []byte("x")); err == nil {
		t.Fatal("marker publisher accepted a replacement root")
	}

	got, err := os.ReadFile(filepath.Join(root, markerName))
	if err != nil {
		t.Fatalf("replacement root marker disappeared: %v", err)
	}
	if string(got) != markerData {
		t.Fatalf("replacement root marker changed: %q", got)
	}
	for _, name := range []string{".temp.tmp", "published.json"} {
		if _, err := os.Lstat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("replacement root gained %q: %v", name, err)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != markerName {
		t.Fatalf("replacement root was modified: %v", entries)
	}
}

// Source: host_argument_transaction_store_directory_windows_cleanup_test.go

func TestWindowsTransactionStoreCleanupReportsUnlinkFailureAndClosesHandle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "staging.tmp")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	unlinkFailure := errors.New("injected staging unlink failure")
	calls := 0
	err = cleanupHostArgumentTransactionStoreEntry(file, func(got *os.File) error {
		calls++
		if got != file {
			t.Fatal("cleanup received a different staging handle")
		}
		return unlinkFailure
	})
	if !errors.Is(err, unlinkFailure) {
		t.Fatalf("cleanup error=%v, want wrapped unlink failure", err)
	}
	if calls != 1 {
		t.Fatalf("unlink calls=%d, want 1", calls)
	}
	if _, statErr := file.Stat(); statErr == nil {
		t.Fatal("staging handle remained usable after cleanup; want it closed")
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("injected unlink should leave the staging path for recovery inspection: %v", statErr)
	}
}

func TestWindowsTransactionStoreCleanupReportsCloseFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "staging.tmp")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	unlinkFailure := errors.New("injected unlink failure")
	closeFailure := errors.New("injected close failure")
	closeCalls := 0
	err = cleanupHostArgumentTransactionStoreEntryWithOps(file,
		func(*os.File) error { return unlinkFailure },
		func(got *os.File) error {
			closeCalls++
			if got != file {
				t.Fatal("cleanup close received a different staging handle")
			}
			realCloseErr := got.Close()
			return errors.Join(closeFailure, realCloseErr)
		},
	)
	if !errors.Is(err, unlinkFailure) || !errors.Is(err, closeFailure) {
		t.Fatalf("cleanup error=%v, want both injected unlink and close failures", err)
	}
	if closeCalls != 1 {
		t.Fatalf("close calls=%d, want 1", closeCalls)
	}
	if _, statErr := file.Stat(); statErr == nil {
		t.Fatal("staging handle remained usable after cleanup; want it closed")
	}
}

// Source: host_argument_transaction_store_directory_windows_concurrency_test.go

func TestWindowsTransactionStoreConcurrentPublicationIsNoReplace(t *testing.T) {
	root := t.TempDir()
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}

	const writers = 32
	type outcome struct {
		payload string
		err     error
	}
	outcomes := make(chan outcome, writers)
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		payload := fmt.Sprintf("writer-%02d", i)
		wg.Add(1)
		go func(payload string) {
			defer wg.Done()
			outcomes <- outcome{
				payload: payload,
				err: publishHostArgumentTransactionStoreFile(
					root, info, "concurrent.record", []byte(payload),
				),
			}
		}(payload)
	}
	wg.Wait()
	close(outcomes)

	var winner string
	successes := 0
	for result := range outcomes {
		switch {
		case result.err == nil:
			successes++
			winner = result.payload
		case errors.Is(result.err, os.ErrExist):
			// A competing publisher won the atomic no-replace operation.
		default:
			t.Fatalf("unexpected publication error for %q: %v", result.payload, result.err)
		}
	}
	if successes != 1 {
		t.Fatalf("successful publishers=%d, want exactly one", successes)
	}

	got, err := readHostArgumentTransactionStoreFile(root, info, "concurrent.record")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != winner {
		t.Fatalf("published payload=%q, winner=%q", got, winner)
	}

	entries, err := listHostArgumentTransactionStoreDirectory(root, info)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "concurrent.record" {
		t.Fatalf("temporary entries leaked after concurrent publication: %#v", entries)
	}

	// The path must remain a single immutable publication after all writers
	// have completed; a later publisher must not replace the winning payload.
	if err := publishHostArgumentTransactionStoreFile(root, info, "concurrent.record", []byte("replacement")); !errors.Is(err, os.ErrExist) {
		t.Fatalf("later publication error=%v, want os.ErrExist", err)
	}
	got, err = readHostArgumentTransactionStoreFile(root, info, "concurrent.record")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != winner {
		t.Fatalf("later publication changed winner: got %q, want %q", got, winner)
	}
}

// Source: host_argument_transaction_store_directory_windows_crash_test.go

func TestWindowsTransactionStorePublicationCrashHelper(t *testing.T) {
	root := os.Getenv("GOVBA_TXN_PUBLISH_CRASH_ROOT")
	boundary := os.Getenv("GOVBA_TXN_PUBLISH_CRASH_BOUNDARY")
	if root == "" || boundary == "" {
		return
	}
	info, err := os.Stat(root)
	if err != nil {
		os.Exit(91)
	}
	err = publishHostArgumentTransactionStoreFileWithHook(root, info, "immutable.record", []byte("windows-crash-boundary-payload"), func(reached string) {
		if reached == boundary {
			os.Exit(92)
		}
	})
	if err != nil {
		os.Exit(93)
	}
	os.Exit(94)
}

func TestWindowsTransactionStorePublicationProcessCrashBoundaries(t *testing.T) {
	boundaries := []struct {
		name           string
		targetExpected bool
		tempExpected   bool
	}{
		{name: "after-temp-create", tempExpected: true},
		{name: "after-write", tempExpected: true},
		{name: "after-file-sync", tempExpected: true},
		{name: "after-target-link", targetExpected: true, tempExpected: true},
		{name: "after-staging-unlink", targetExpected: true},
	}

	for _, boundary := range boundaries {
		t.Run(boundary.name, func(t *testing.T) {
			root := t.TempDir()
			cmd := exec.Command(os.Args[0], "-test.run=^TestWindowsTransactionStorePublicationCrashHelper$")
			cmd.Env = append(os.Environ(),
				"GOVBA_TXN_PUBLISH_CRASH_ROOT="+root,
				"GOVBA_TXN_PUBLISH_CRASH_BOUNDARY="+boundary.name,
			)
			runErr := cmd.Run()
			exitErr, ok := runErr.(*exec.ExitError)
			if !ok || exitErr.ExitCode() != 92 {
				t.Fatalf("child error=%v, want exit 92 at %s", runErr, boundary.name)
			}

			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatal(err)
			}
			targetFound, tempFound := false, false
			for _, entry := range entries {
				switch {
				case entry.Name() == "immutable.record":
					targetFound = true
				case strings.HasPrefix(entry.Name(), ".govba-txn-") && strings.HasSuffix(entry.Name(), ".tmp"):
					tempFound = true
					// The child has exited, so its handle is closed. The test
					// harness removes only the uniquely named staging artifact.
					if err := os.Remove(filepath.Join(root, entry.Name())); err != nil {
						t.Fatal(err)
					}
				}
			}
			if targetFound != boundary.targetExpected || tempFound != boundary.tempExpected {
				t.Fatalf("after %s: target=%t temp=%t; want target=%t temp=%t",
					boundary.name, targetFound, tempFound, boundary.targetExpected, boundary.tempExpected)
			}
			if boundary.targetExpected {
				got, err := os.ReadFile(filepath.Join(root, "immutable.record"))
				if err != nil || string(got) != "windows-crash-boundary-payload" {
					t.Fatalf("target after %s=%q err=%v", boundary.name, got, err)
				}
			} else if _, err := os.Stat(filepath.Join(root, "immutable.record")); !os.IsNotExist(err) {
				t.Fatalf("target unexpectedly exists after %s: %v", boundary.name, err)
			}
			remaining, err := os.ReadDir(root)
			if err != nil {
				t.Fatal(err)
			}
			wantEntries := 0
			if boundary.targetExpected {
				wantEntries = 1
			}
			if len(remaining) != wantEntries {
				t.Fatalf("entries after recovery cleanup=%v, want %d", remaining, wantEntries)
			}
		})
	}
}

// Source: host_argument_transaction_store_directory_windows_fault_test.go

func TestWindowsTransactionStorePublicationStageFailuresAreObservable(t *testing.T) {
	tests := []struct {
		name       string
		failStage  string
		wantSync   int
		wantLink   int
		wantLinked bool
	}{
		{name: "write", failStage: "write"},
		{name: "sync", failStage: "sync", wantSync: 1},
		{name: "link", failStage: "link", wantSync: 1, wantLink: 1},
		{name: "unlink-after-link", failStage: "unlink", wantSync: 1, wantLink: 1, wantLinked: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "stage.tmp")
			temp, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			dir, err := os.Open(filepath.Dir(path))
			if err != nil {
				t.Fatal(err)
			}
			defer dir.Close()

			injected := errors.New("injected " + tt.failStage + " failure")
			var syncCalls, linkCalls, unlinkCalls int
			ops := windowsTransactionStorePublicationOps{
				write: func(file *os.File, data []byte) (int, error) {
					if tt.failStage == "write" {
						return 0, injected
					}
					return file.Write(data)
				},
				sync: func(file *os.File) error {
					syncCalls++
					if tt.failStage == "sync" {
						return injected
					}
					return file.Sync()
				},
				link: func(file, dir *os.File, target string) error {
					linkCalls++
					if tt.failStage == "link" {
						return injected
					}
					return os.Link(file.Name(), filepath.Join(dir.Name(), target))
				},
				unlink: func(file *os.File) error {
					unlinkCalls++
					if tt.failStage == "unlink" && unlinkCalls == 1 {
						return injected
					}
					// The production Windows unlink uses DELETE disposition
					// on the open handle. This test seam uses a path-based
					// removal instead, so close first when DeleteFile cannot
					// remove an entry while the staging handle is still open.
					if err := os.Remove(path); err != nil {
						if closeErr := file.Close(); closeErr != nil {
							return errors.Join(err, closeErr)
						}
						return os.Remove(path)
					}
					return nil
				},
			}

			err = publishHostArgumentTransactionStoreEntry(temp, dir, "record", []byte("payload"), ops)
			if !errors.Is(err, injected) {
				t.Fatalf("publication error=%v, want injected %s error", err, tt.failStage)
			}
			if syncCalls != tt.wantSync || linkCalls != tt.wantLink {
				t.Fatalf("sync calls=%d link calls=%d, want %d and %d", syncCalls, linkCalls, tt.wantSync, tt.wantLink)
			}
			if tt.wantLinked && linkCalls != 1 {
				t.Fatal("target publication stage was not reached")
			}
			if tt.failStage == "unlink" && unlinkCalls != 2 {
				t.Fatalf("unlink calls=%d, want initial failure plus deferred cleanup retry", unlinkCalls)
			}
			if _, statErr := temp.Stat(); !errors.Is(statErr, os.ErrClosed) && !errors.Is(statErr, syscall.Errno(6)) {
				t.Fatalf("staging handle stat error=%v, want closed handle (os.ErrClosed or Windows ERROR_INVALID_HANDLE)", statErr)
			}
			if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("staging path stat error=%v, want staging entry removed by cleanup", statErr)
			}
			targetPath := filepath.Join(dir.Name(), "record")
			if tt.wantLinked {
				got, readErr := os.ReadFile(targetPath)
				if readErr != nil || string(got) != "payload" {
					t.Fatalf("published target=%q err=%v, want durable payload despite reported cleanup error", got, readErr)
				}
			} else if _, statErr := os.Stat(targetPath); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("unexpected target after %s failure: %v", tt.failStage, statErr)
			}
		})
	}
}

// Source: host_argument_transaction_store_directory_windows_layout_test.go

func TestWindowsTransactionStoreNativeStructureLayouts(t *testing.T) {
	pointerSize := int(unsafe.Sizeof(uintptr(0)))

	var unicodeString transactionStoreUnicodeString
	wantUnicodeBufferOffset := 4
	if pointerSize == 8 {
		wantUnicodeBufferOffset = 8
	}
	if got := int(unsafe.Offsetof(unicodeString.Buffer)); got != wantUnicodeBufferOffset {
		t.Fatalf("UNICODE_STRING.Buffer offset=%d, want %d", got, wantUnicodeBufferOffset)
	}
	if got, want := int(unsafe.Sizeof(unicodeString)), wantUnicodeBufferOffset+pointerSize; got != want {
		t.Fatalf("UNICODE_STRING size=%d, want %d", got, want)
	}

	var attributes transactionStoreObjectAttributes
	wantRootOffset := 4
	if pointerSize == 8 {
		wantRootOffset = 8
	}
	wantNameOffset := wantRootOffset + pointerSize
	wantAttributesOffset := wantNameOffset + pointerSize
	if got := int(unsafe.Offsetof(attributes.RootDirectory)); got != wantRootOffset {
		t.Fatalf("OBJECT_ATTRIBUTES.RootDirectory offset=%d, want %d", got, wantRootOffset)
	}
	if got := int(unsafe.Offsetof(attributes.ObjectName)); got != wantNameOffset {
		t.Fatalf("OBJECT_ATTRIBUTES.ObjectName offset=%d, want %d", got, wantNameOffset)
	}
	if got := int(unsafe.Offsetof(attributes.Attributes)); got != wantAttributesOffset {
		t.Fatalf("OBJECT_ATTRIBUTES.Attributes offset=%d, want %d", got, wantAttributesOffset)
	}
	wantAttributesSize := 24
	if pointerSize == 8 {
		wantAttributesSize = 48
	}
	if got := int(unsafe.Sizeof(attributes)); got != wantAttributesSize {
		t.Fatalf("OBJECT_ATTRIBUTES size=%d, want %d", got, wantAttributesSize)
	}

	var iosb transactionStoreIOStatusBlock
	if got, want := int(unsafe.Sizeof(iosb)), 2*pointerSize; got != want {
		t.Fatalf("IO_STATUS_BLOCK size=%d, want %d", got, want)
	}
}

func TestWindowsTransactionStoreFileLinkInformationLayout(t *testing.T) {
	rootOffset, lengthOffset, nameOffset, minimumSize := windowsTransactionStoreFileLinkLayout()
	pointerSize := int(unsafe.Sizeof(uintptr(0)))
	wantRootOffset := pointerSize
	wantLengthOffset := wantRootOffset + pointerSize
	wantNameOffset := wantLengthOffset + 4
	wantMinimumSize := wantNameOffset + 2
	alignment := pointerSize
	wantMinimumSize = (wantMinimumSize + alignment - 1) &^ (alignment - 1)

	if rootOffset != wantRootOffset || lengthOffset != wantLengthOffset ||
		nameOffset != wantNameOffset || minimumSize != wantMinimumSize {
		t.Fatalf("FILE_LINK_INFORMATION layout = root:%d length:%d name:%d size:%d; want root:%d length:%d name:%d size:%d",
			rootOffset, lengthOffset, nameOffset, minimumSize,
			wantRootOffset, wantLengthOffset, wantNameOffset, wantMinimumSize)
	}
	if rootOffset%pointerSize != 0 || nameOffset%2 != 0 {
		t.Fatalf("FILE_LINK_INFORMATION fields are misaligned: root=%d name=%d", rootOffset, nameOffset)
	}
}

// Source: host_argument_transaction_store_directory_windows_ntstatus_test.go

func TestWindowsTransactionStoreNTStatusErrorMapping(t *testing.T) {
	tests := []struct {
		name string
		status uint32
		want error
	}{
		{name: "name collision", status: transactionStoreStatusObjectNameCollision, want: os.ErrExist},
		{name: "name missing", status: transactionStoreStatusObjectNameNotFound, want: os.ErrNotExist},
		{name: "path missing", status: transactionStoreStatusObjectPathNotFound, want: os.ErrNotExist},
		{name: "access denied", status: transactionStoreStatusAccessDenied, want: os.ErrPermission},
		{name: "unsupported", status: transactionStoreStatusNotSupported, want: errors.ErrUnsupported},
		{name: "invalid device request", status: transactionStoreStatusInvalidDeviceRequest, want: errors.ErrUnsupported},
		{name: "not implemented", status: transactionStoreStatusNotImplemented, want: errors.ErrUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := windowsTransactionStoreNTStatusError("test operation", "entry", uintptr(tt.status))
			if !errors.Is(err, tt.want) {
				t.Fatalf("error=%v, want errors.Is(_, %v)", err, tt.want)
			}
			if got := err.Error(); got == "" || !containsNTStatus(got, tt.status) {
				t.Fatalf("error %q does not retain NTSTATUS 0x%08x", got, tt.status)
			}
		})
	}
}

func TestWindowsTransactionStoreUnknownNTStatusIsNotMisclassified(t *testing.T) {
	const unknown = uint32(0xC00000FF)
	err := windowsTransactionStoreNTStatusError("test operation", "entry", uintptr(unknown))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, sentinel := range []error{os.ErrExist, os.ErrNotExist, os.ErrPermission, errors.ErrUnsupported} {
		if errors.Is(err, sentinel) {
			t.Fatalf("unknown NTSTATUS was misclassified as %v: %v", sentinel, err)
		}
	}
	if !containsNTStatus(err.Error(), unknown) {
		t.Fatalf("error %q does not retain unknown status", err)
	}
}

func containsNTStatus(message string, status uint32) bool {
	const digits = "0123456789abcdef"
	var encoded [8]byte
	for i := 7; i >= 0; i-- {
		encoded[i] = digits[status&0xf]
		status >>= 4
	}
	for i := 0; i+len(encoded) <= len(message); i++ {
		match := true
		for j := range encoded {
			b := message[i+j]
			if b >= 'A' && b <= 'F' {
				b += 'a' - 'A'
			}
			if b != encoded[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}


func TestWindowsTransactionStoreCloseOnErrorPreservesPrimaryAndCloseErrors(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "closed-handle-*")
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	primary := errors.New("primary metadata failure")
	got := closeWindowsTransactionStoreFileOnError(file, "test operation", primary)
	if !errors.Is(got, primary) {
		t.Fatalf("error=%v, want primary error preserved", got)
	}
	if got == primary {
		t.Fatal("expected close failure to be joined with primary error")
	}
	if !strings.Contains(got.Error(), "close Windows transaction store handle") {
		t.Fatalf("error=%v, want close failure context", got)
	}
}

func TestWindowsTransactionStoreNativeCallChecksCompletionStatus(t *testing.T) {
	tests := []struct {
		name string
		returnStatus uintptr
		completionStatus uintptr
		want error
	}{
		{name: "both success"},
		{name: "informational return is success", returnStatus: 0x40000000},
		{name: "informational completion is success", completionStatus: 0x40000000},
		{name: "completion access denied", completionStatus: transactionStoreStatusAccessDenied, want: os.ErrPermission},
		{name: "return collision", returnStatus: transactionStoreStatusObjectNameCollision, want: os.ErrExist},
		{name: "both statuses preserve both classifications", returnStatus: transactionStoreStatusObjectNameCollision, completionStatus: transactionStoreStatusAccessDenied, want: os.ErrExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			iosb := transactionStoreIOStatusBlock{Status: tt.completionStatus}
			err := windowsTransactionStoreNativeCallError("native operation", "entry", tt.returnStatus, &iosb)
			if tt.want == nil {
				if err != nil {
					t.Fatalf("error=%v, want nil", err)
				}
				return
			}
			if !errors.Is(err, tt.want) {
				t.Fatalf("error=%v, want errors.Is(_, %v)", err, tt.want)
			}
			if tt.completionStatus != 0 && tt.returnStatus != 0 &&
				!errors.Is(err, os.ErrPermission) {
				t.Fatalf("completion failure was lost: %v", err)
			}
		})
	}
}

func TestWindowsTransactionStoreRejectsUnexpectedPending(t *testing.T) {
	err := windowsTransactionStoreNativeCallError("native operation", "entry", transactionStoreStatusPending, &transactionStoreIOStatusBlock{})
	if err == nil || !strings.Contains(err.Error(), "STATUS_PENDING") {
		t.Fatalf("error=%v, want explicit unexpected STATUS_PENDING error", err)
	}
}

// Source: host_argument_transaction_store_directory_windows_test.go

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

func TestWindowsTransactionStoreNativeCallError(t *testing.T) {
	tests := []struct {
		name         string
		returnStatus uintptr
		iosb         *transactionStoreIOStatusBlock
		wantErr      bool
		wantSentinel error
	}{
		{name: "success", returnStatus: 0},
		{name: "informational return status", returnStatus: 0x40000001},
		{name: "return object not found", returnStatus: uintptr(transactionStoreStatusObjectNameNotFound), wantErr: true, wantSentinel: os.ErrNotExist},
		{name: "completion access denied", returnStatus: 0, iosb: &transactionStoreIOStatusBlock{Status: uintptr(transactionStoreStatusAccessDenied)}, wantErr: true, wantSentinel: os.ErrPermission},
		{name: "both return and completion failures", returnStatus: uintptr(transactionStoreStatusAccessDenied), iosb: &transactionStoreIOStatusBlock{Status: uintptr(transactionStoreStatusObjectNameNotFound)}, wantErr: true, wantSentinel: os.ErrPermission},
		{name: "pending return is rejected", returnStatus: uintptr(transactionStoreStatusPending), wantErr: true},
		{name: "pending completion is rejected", returnStatus: 0, iosb: &transactionStoreIOStatusBlock{Status: uintptr(transactionStoreStatusPending)}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := windowsTransactionStoreNativeCallError("test", "record", tt.returnStatus, tt.iosb)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error=%v, wantErr=%v", err, tt.wantErr)
			}
			if tt.wantSentinel != nil && !errors.Is(err, tt.wantSentinel) {
				t.Fatalf("error=%v, want sentinel %v", err, tt.wantSentinel)
			}
		})
	}
}

func TestWindowsTransactionStoreNTStatusErrorRetainsNativeStatus(t *testing.T) {
	const unknownStatus = uintptr(0xC00000E5)
	err := windowsTransactionStoreNTStatusError("test", "record", unknownStatus)
	if err == nil {
		t.Fatal("unknown failing NTSTATUS returned nil")
	}
	if !strings.Contains(err.Error(), "0xc00000e5") {
		t.Fatalf("error=%q does not retain native NTSTATUS", err)
	}
}
 

func TestWindowsTransactionStoreCleanupEntryAggregatesFailures(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "cleanup-errors-*")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	unlinkErr := errors.New("injected unlink failure")
	closeErr := errors.New("injected close failure")
	unlinkCalled, closeCalled := false, false
	got := cleanupHostArgumentTransactionStoreEntryWithOps(file,
		func(gotFile *os.File) error {
			unlinkCalled = true
			if gotFile != file {
				t.Fatal("unlink received a different file")
			}
			return unlinkErr
		},
		func(gotFile *os.File) error {
			closeCalled = true
			if gotFile != file {
				t.Fatal("close received a different file")
			}
			return closeErr
		},
	)
	if !unlinkCalled || !closeCalled {
		t.Fatalf("unlinkCalled=%v closeCalled=%v, want both cleanup operations", unlinkCalled, closeCalled)
	}
	if !errors.Is(got, unlinkErr) || !errors.Is(got, closeErr) {
		t.Fatalf("cleanup error=%v, want both unlink and close failures", got)
	}
}

func TestWindowsTransactionStoreCleanupEntryRejectsMissingOperations(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "cleanup-missing-*")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	t.Run("nil file is a no-op", func(t *testing.T) {
		if err := cleanupHostArgumentTransactionStoreEntryWithOps(nil, nil, nil); err != nil {
			t.Fatalf("nil-file cleanup error=%v, want nil", err)
		}
	})
	t.Run("missing unlink still closes handle", func(t *testing.T) {
		closed := false
		err := cleanupHostArgumentTransactionStoreEntryWithOps(file, nil, func(*os.File) error {
			closed = true
			return nil
		})
		if !closed {
			t.Fatal("close operation was skipped after missing unlink")
		}
		if err == nil || !strings.Contains(err.Error(), "missing unlink operation") {
			t.Fatalf("cleanup error=%v, want missing unlink diagnostic", err)
		}
	})
	t.Run("missing close is reported", func(t *testing.T) {
		err := cleanupHostArgumentTransactionStoreEntryWithOps(file, func(*os.File) error { return nil }, nil)
		if err == nil || !strings.Contains(err.Error(), "missing close operation") {
			t.Fatalf("cleanup error=%v, want missing close diagnostic", err)
		}
	})
}

func TestWindowsTransactionStoreTempNameValidation(t *testing.T) {
	valid := ".govba-txn-0123456789abcdef0123456789abcdef.tmp"
	if !isWindowsTransactionStoreTempName(valid) {
		t.Fatalf("valid staging name %q was rejected", valid)
	}
	for _, name := range []string{
		".govba-txn-0123456789abcdef0123456789abcdef.TMP",
		".govba-txn-0123456789ABCDEF0123456789abcdef.tmp",
		".govba-txn-0123456789abcdef0123456789abcde.tmp",
		".govba-txn-0123456789abcdef0123456789abcdef.tmp.extra",
		".govba-txn-user-record.tmp",
		"record.govba-txn-0123456789abcdef0123456789abcdef.tmp",
	} {
		if isWindowsTransactionStoreTempName(name) {
			t.Errorf("non-protocol name %q was accepted", name)
		}
	}
}

func TestWindowsTransactionStoreOrphanCleanupPreservesPublishedTarget(t *testing.T) {
	root := t.TempDir()
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	orphan := ".govba-txn-0123456789abcdef0123456789abcdef.tmp"
	if err := os.WriteFile(filepath.Join(root, orphan), []byte("staged"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "committed.record"), []byte("committed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".govba-txn-user-data.tmp"), []byte("user-data"), 0600); err != nil {
		t.Fatal(err)
	}
	removed, err := cleanupHostArgumentTransactionStoreOrphanTemps(root, info)
	if err != nil {
		t.Fatalf("cleanup orphan temps: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed=%d, want 1", removed)
	}
	if _, err := os.Stat(filepath.Join(root, orphan)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphan temp stat error=%v, want not-exist", err)
	}
	for _, name := range []string{"committed.record", ".govba-txn-user-data.tmp"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			t.Errorf("unrelated entry %q was removed: %v", name, err)
		}
	}
}

func TestWindowsTransactionStagingStoreOpenReclaimsOrphanTemps(t *testing.T) {
	root := t.TempDir()
	orphanNames := []string{
		".govba-txn-0123456789abcdef0123456789abcdef.tmp",
		".govba-stage-abcdef0123456789abcdef0123456789.tmp",
	}
	for _, name := range orphanNames {
		if err := os.WriteFile(filepath.Join(root, name), []byte("orphan"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	committed := filepath.Join(root, "committed.stage")
	if err := os.WriteFile(committed, []byte("committed"), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenFileHostArgumentTransactionStagingStore(root)
	if err != nil {
		t.Fatalf("open staging store with orphan temps: %v", err)
	}
	for _, name := range orphanNames {
		if _, err := os.Stat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("orphan %q still exists or stat failed unexpectedly: %v", name, err)
		}
	}
	if _, err := os.Stat(committed); err != nil {
		t.Fatalf("committed staging payload was removed: %v", err)
	}
	if store == nil {
		t.Fatal("staging store was not returned")
	}
}

func TestWindowsTransactionStagingRecoveryDoesNotDeleteTempsWhileWriterLeaseExists(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	if err := os.WriteFile(marker, []byte("active writer marker"), 0600); err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(root, ".govba-stage-0123456789abcdef0123456789abcdef.tmp")
	if err := os.WriteFile(temp, []byte("writer is still using this temp"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenFileHostArgumentTransactionStagingStore(root); !errors.Is(err, ErrHostArgumentTransactionStagingWriterOwned) {
		t.Fatalf("open with existing writer marker error = %v, want writer-owned", err)
	}
	if got, err := os.ReadFile(temp); err != nil || string(got) != "writer is still using this temp" {
		t.Fatalf("live temp was modified or removed: data=%q err=%v", got, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("writer marker was removed: %v", err)
	}
}


// TestWindowsTransactionStorePinnedDirectoryHandleSurvivesRootPathReplacement
// proves the NT relative-entry primitives remain anchored to the directory
// object opened before its configured pathname is replaced. Recovery Lease
// must use one such handle for gate, marker, and epoch operations.
func TestWindowsWALLeaseMarkerRemovalUsesVerifiedEntryHandle(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "wal")
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	markerPath := filepath.Join(root, "journal.wal.writer-lock")
	if err := os.WriteFile(markerPath, []byte("owned-marker"), 0600); err != nil { t.Fatal(err) }
	directoryInfo, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	markerHandle, err := os.Open(markerPath)
	if err != nil { t.Fatal(err) }
	markerInfo, statErr := markerHandle.Stat()
	closeErr := markerHandle.Close()
	if statErr != nil || closeErr != nil { t.Fatalf("capture original marker identity: stat=%v close=%v", statErr, closeErr) }

	if err := removeHostArgumentTransactionWALLeaseMarker(markerPath, directoryInfo, markerInfo); err != nil {
		t.Fatalf("remove marker through verified entry handle: %v", err)
	}
	if _, err := os.Lstat(markerPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker still exists after handle deletion: %v", err)
	}
}

func TestWindowsWALLeaseMarkerRemovalRejectsReplacedMarker(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "wal")
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	markerPath := filepath.Join(root, "journal.wal.writer-lock")
	if err := os.WriteFile(markerPath, []byte("original-marker"), 0600); err != nil { t.Fatal(err) }
	directoryInfo, err := os.Stat(root)
	if err != nil { t.Fatal(err) }
	markerHandle, err := os.Open(markerPath)
	if err != nil { t.Fatal(err) }
	markerInfo, statErr := markerHandle.Stat()
	closeErr := markerHandle.Close()
	if statErr != nil || closeErr != nil { t.Fatalf("capture original marker identity: stat=%v close=%v", statErr, closeErr) }
	if err := os.Remove(markerPath); err != nil { t.Fatal(err) }
	if err := os.WriteFile(markerPath, []byte("replacement-marker"), 0600); err != nil { t.Fatal(err) }

	if err := removeHostArgumentTransactionWALLeaseMarker(markerPath, directoryInfo, markerInfo); err == nil {
		t.Fatal("removal succeeded for a replaced marker; want identity rejection")
	}
	if got, err := os.ReadFile(markerPath); err != nil || string(got) != "replacement-marker" {
		t.Fatalf("replacement marker changed: data=%q err=%v", got, err)
	}
}

func TestWindowsTransactionStorePinnedDirectoryHandleSurvivesRootPathReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "store")
	moved := filepath.Join(parent, "store-original")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := openHostArgumentTransactionStoreDirectory(root, info)
	if err != nil {
		t.Fatalf("open pinned directory: %v", err)
	}
	defer dir.Close()

	if err := os.Rename(root, moved); err != nil {
		t.Fatalf("rename opened directory: %v", err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatalf("create replacement directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "replacement-only"), []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}

	temp, err := createHostArgumentTransactionStoreEntryAt(dir, ".lease-temp")
	if err != nil {
		t.Fatalf("create relative temp in pinned directory: %v", err)
	}
	if _, err := temp.Write([]byte("pinned-directory-data")); err != nil {
		_ = temp.Close()
		t.Fatalf("write relative temp: %v", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		t.Fatalf("sync relative temp: %v", err)
	}
	if err := linkHostArgumentTransactionStoreEntryAt(temp, dir, "lease-marker"); err != nil {
		_ = temp.Close()
		t.Fatalf("publish relative marker: %v", err)
	}
	if err := unlinkHostArgumentTransactionStoreEntryAt(temp); err != nil {
		_ = temp.Close()
		t.Fatalf("unlink relative temp: %v", err)
	}
	if err := temp.Close(); err != nil {
		t.Fatalf("close relative temp: %v", err)
	}

	marker, err := openHostArgumentTransactionStoreEntryAt(dir, "lease-marker")
	if err != nil {
		t.Fatalf("open marker through pinned directory: %v", err)
	}
	got, readErr := io.ReadAll(marker)
	closeErr := marker.Close()
	if readErr != nil {
		t.Fatalf("read marker through pinned directory: %v", readErr)
	}
	if closeErr != nil {
		t.Fatalf("close marker: %v", closeErr)
	}
	if string(got) != "pinned-directory-data" {
		t.Fatalf("marker data=%q", got)
	}
	if _, err := os.Stat(filepath.Join(root, "lease-marker")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replacement directory unexpectedly received marker: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(moved, "lease-marker")); err != nil || string(got) != "pinned-directory-data" {
		t.Fatalf("original directory marker=%q err=%v", got, err)
	}

	// A second publisher must not replace the marker already committed in
	// the pinned directory. Its private temp entry must remain cleanable.
	duplicate, err := createHostArgumentTransactionStoreEntryAt(dir, ".lease-duplicate")
	if err != nil {
		t.Fatalf("create duplicate temp: %v", err)
	}
	if _, err := duplicate.Write([]byte("must-not-replace")); err != nil {
		_ = duplicate.Close()
		t.Fatalf("write duplicate temp: %v", err)
	}
	if err := duplicate.Sync(); err != nil {
		_ = duplicate.Close()
		t.Fatalf("sync duplicate temp: %v", err)
	}
	if err := linkHostArgumentTransactionStoreEntryAt(duplicate, dir, "lease-marker"); !errors.Is(err, os.ErrExist) {
		t.Fatalf("duplicate marker publication error=%v, want os.ErrExist", err)
	}
	if err := unlinkHostArgumentTransactionStoreEntryAt(duplicate); err != nil {
		_ = duplicate.Close()
		t.Fatalf("remove duplicate temp: %v", err)
	}
	if err := duplicate.Close(); err != nil {
		t.Fatalf("close duplicate temp: %v", err)
	}
	marker, err = openHostArgumentTransactionStoreEntryAt(dir, "lease-marker")
	if err != nil {
		t.Fatalf("reopen committed marker: %v", err)
	}
	got, readErr = io.ReadAll(marker)
	closeErr = marker.Close()
	if readErr != nil || closeErr != nil || string(got) != "pinned-directory-data" {
		t.Fatalf("committed marker changed after duplicate publication: data=%q readErr=%v closeErr=%v", got, readErr, closeErr)
	}

	// Deletion is also handle-relative: a same-named decoy in the replacement
	// directory must survive cleanup through the retained original directory.
	if err := os.WriteFile(filepath.Join(root, "cleanup-entry"), []byte("replacement-decoy"), 0600); err != nil {
		t.Fatal(err)
	}
	created, err := createHostArgumentTransactionStoreEntryAt(dir, "cleanup-entry")
	if err != nil {
		t.Fatalf("create cleanup entry in pinned directory: %v", err)
	}
	if _, err := created.Write([]byte("original-entry")); err != nil {
		_ = created.Close()
		t.Fatalf("write cleanup entry: %v", err)
	}
	if err := created.Close(); err != nil {
		t.Fatalf("close cleanup entry: %v", err)
	}
	cleanupHandle, err := openHostArgumentTransactionStoreEntryForCleanupAt(dir, "cleanup-entry")
	if err != nil {
		t.Fatalf("open cleanup entry relative to pinned directory: %v", err)
	}
	if err := unlinkHostArgumentTransactionStoreEntryAt(cleanupHandle); err != nil {
		_ = cleanupHandle.Close()
		t.Fatalf("unlink cleanup entry through pinned handle: %v", err)
	}
	if err := cleanupHandle.Close(); err != nil {
		t.Fatalf("close cleanup entry handle: %v", err)
	}
	if _, err := os.Stat(filepath.Join(moved, "cleanup-entry")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("original cleanup entry still exists: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "cleanup-entry")); err != nil || string(got) != "replacement-decoy" {
		t.Fatalf("replacement directory decoy changed: data=%q err=%v", got, err)
	}
}


func TestHostArgumentTransactionWALVerifyPathIdentityRejectsHardLinkAlias(t *testing.T) {
	walPath := filepath.Join(t.TempDir(), "journal.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(walPath)
	if err != nil { t.Fatal(err) }
	defer func() { if err := wal.Close(); err != nil { t.Errorf("close WAL: %v", err) } }()

	aliasPath := walPath + ".hardlink"
	if err := os.Link(walPath, aliasPath); err != nil { t.Skipf("hard links unavailable: %v", err) }
	if err := wal.VerifyPathIdentity(); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("VerifyPathIdentity error=%v, want hard-link alias rejection", err)
	}
	if _, err := OpenHostArgumentTransactionRegistryWAL(aliasPath); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("open through hard-link alias error=%v, want identity rejection", err)
	}
	if err := os.Remove(aliasPath); err != nil { t.Fatal(err) }
	if err := wal.VerifyPathIdentity(); err != nil {
		t.Fatalf("VerifyPathIdentity after alias removal: %v", err)
	}
}


func TestWindowsRecoveryTempCleanupRejectsReplacementAfterEnumeration(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = ".recovery-lease-key-enumerated.tmp"
	path := filepath.Join(root, name)
	displaced := path + ".displaced"
	payload := []byte("same-content Windows recovery temp replacement")
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	originalHandle, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	originalInfo, statErr := originalHandle.Stat()
	closeErr := originalHandle.Close()
	if statErr != nil || closeErr != nil {
		t.Fatalf("capture enumerated temp identity: stat=%v close=%v", statErr, closeErr)
	}

	err = cleanupRecoveryTempsAtRootWithEnumerationHook(root, rootInfo, []string{".recovery-lease-key-"}, func() error {
		if err := os.Rename(path, displaced); err != nil {
			return err
		}
		return os.WriteFile(path, payload, 0600)
	})
	if err == nil || !strings.Contains(err.Error(), "changed after directory enumeration") {
		t.Fatalf("cleanup error = %v, want replacement-after-enumeration rejection", err)
	}
	replacement, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(replacement, payload) {
		t.Fatalf("replacement temp changed: data=%q err=%v", replacement, err)
	}
	movedHandle, err := os.Open(displaced)
	if err != nil {
		t.Fatalf("open displaced original temp: %v", err)
	}
	movedInfo, statErr := movedHandle.Stat()
	closeErr = movedHandle.Close()
	if statErr != nil || closeErr != nil || !os.SameFile(originalInfo, movedInfo) {
		t.Fatalf("enumerated original temp identity was not preserved: info=%v stat=%v close=%v", movedInfo, statErr, closeErr)
	}
}

func TestWindowsWALSnapshotTempCleanupRejectsReplacementAfterEnumeration(t *testing.T) {
	directoryPath := t.TempDir()
	walPath := filepath.Join(directoryPath, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	temp := filepath.Join(directoryPath, walSnapshotTempPatternPrefix(walPath+".snapshot")+"race.tmp")
	if err := os.WriteFile(temp, []byte("enumerated original"), 0600); err != nil {
		t.Fatal(err)
	}
	displaced := temp + ".displaced"
	err = cleanupStaleWALSnapshotTempsAtDirectoryWithEnumerationHook(directory, walPath, walFile, func() error {
		if err := os.Rename(temp, displaced); err != nil {
			return err
		}
		return os.WriteFile(temp, []byte("replacement"), 0600)
	})
	if err == nil {
		t.Fatal("Windows cleanup accepted a replacement installed after enumeration")
	}
	got, readErr := os.ReadFile(temp)
	if readErr != nil {
		t.Fatalf("replacement temp was removed: %v", readErr)
	}
	if string(got) != "replacement" {
		t.Fatalf("replacement temp changed: got %q", got)
	}
	got, readErr = os.ReadFile(displaced)
	if readErr != nil {
		t.Fatalf("enumerated original temp was lost: %v", readErr)
	}
	if string(got) != "enumerated original" {
		t.Fatalf("enumerated original temp changed: got %q", got)
	}
}

func TestWindowsWALSnapshotTempCleanupRejectsReparseTempWithoutTouchingTarget(t *testing.T) {
	directoryPath := t.TempDir()
	walPath := filepath.Join(directoryPath, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	target := filepath.Join(t.TempDir(), "outside-target")
	if err := os.WriteFile(target, []byte("outside target"), 0600); err != nil {
		t.Fatal(err)
	}
	temp := filepath.Join(directoryPath, walSnapshotTempPatternPrefix(walPath+".snapshot")+"reparse.tmp")
	if err := os.Symlink(target, temp); err != nil {
		t.Skipf("creating a Windows symlink requires unavailable privileges or support: %v", err)
	}
	if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, walFile); err == nil {
		t.Fatal("Windows cleanup accepted a reparse-point Snapshot temp")
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "outside target" {
		t.Fatalf("reparse target changed: got %q", got)
	}
	info, err := os.Lstat(temp)
	if err != nil {
		t.Fatalf("rejected reparse temp was removed: %v", err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("rejected temp is no longer a symlink: mode %v", info.Mode())
	}
}

func TestWindowsWALSnapshotTempCleanupRejectsReplacedParentDirectory(t *testing.T) {
	parent := t.TempDir()
	directoryPath := filepath.Join(parent, "journal")
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(directoryPath, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	displaced := filepath.Join(parent, "journal-original")
	if err := os.Rename(directoryPath, displaced); err != nil {
		t.Skipf("filesystem does not permit renaming an open WAL directory: %v", err)
	}
	if err := os.Mkdir(directoryPath, 0700); err != nil {
		t.Fatal(err)
	}
	replacementTemp := filepath.Join(directoryPath, walSnapshotTempPatternPrefix(walPath+".snapshot")+"replacement.tmp")
	if err := os.WriteFile(replacementTemp, []byte("replacement temp"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, walFile); err == nil {
		t.Fatal("Windows cleanup accepted a replaced WAL parent directory")
	}
	got, err := os.ReadFile(replacementTemp)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "replacement temp" {
		t.Fatalf("replacement-directory temp changed: got %q", got)
	}
}

func TestWindowsWALWriterLeaseMarkerRemovalRejectsHardLinkAlias(t *testing.T) {
	directoryPath := t.TempDir()
	markerPath := filepath.Join(directoryPath, "registry.wal.writer-lock")
	aliasPath := markerPath + ".alias"
	payload := []byte("owned writer lease marker")
	if err := os.WriteFile(markerPath, payload, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(markerPath, aliasPath); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}

	directoryInfo, err := os.Stat(directoryPath)
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, err := os.Lstat(markerPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionWALLeaseMarker(markerPath, directoryInfo, markerInfo); err == nil {
		t.Fatal("Windows WAL lease marker removal accepted a hard-link alias")
	}
	for _, path := range []string{markerPath, aliasPath} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("hard-linked marker %s was removed: %v", path, err)
		}
		if !bytes.Equal(got, payload) {
			t.Fatalf("hard-linked marker %s changed: got %q", path, got)
		}
	}
}

func TestWindowsWALSnapshotTempCleanupRejectsHardLinkAlias(t *testing.T) {
	directoryPath := t.TempDir()
	walPath := filepath.Join(directoryPath, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	temp := filepath.Join(directoryPath, walSnapshotTempPatternPrefix(walPath+".snapshot")+"hardlink.tmp")
	alias := temp + ".alias"
	payload := []byte("snapshot temp with external hard-link alias")
	if err := os.WriteFile(temp, payload, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(temp, alias); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}

	if err := cleanupStaleWALSnapshotTempsAtDirectory(directory, walPath, walFile); err == nil {
		t.Fatal("Windows WAL snapshot cleanup accepted a hard-linked temp")
	}
	for _, path := range []string{temp, alias} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("hard-linked snapshot temp %s was removed: %v", path, err)
		}
		if !bytes.Equal(got, payload) {
			t.Fatalf("hard-linked snapshot temp %s changed: got %q", path, got)
		}
	}
}

func TestWindowsWALSnapshotOpenRejectsHardLinkAlias(t *testing.T) {
	directoryPath := t.TempDir()
	walPath := filepath.Join(directoryPath, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	snapshotPath := walPath + ".snapshot"
	payload := []byte("snapshot payload must remain protected")
	if err := writeAtomicWALSnapshot(snapshotPath, payload); err != nil {
		t.Fatal(err)
	}
	aliasPath := snapshotPath + ".alias"
	if err := os.Link(snapshotPath, aliasPath); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}

	if _, err := readHostArgumentTransactionWALSnapshot(directory, walPath); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("snapshot read error=%v, want hard-link alias rejection", err)
	}
	if _, err := statHostArgumentTransactionWALSnapshot(directory, walPath); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("snapshot stat error=%v, want hard-link alias rejection", err)
	}
	for _, path := range []string{snapshotPath, aliasPath} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("hard-linked snapshot %s disappeared: %v", path, err)
		}
		if !bytes.Equal(got, payload) {
			t.Fatalf("hard-linked snapshot %s changed: got %q", path, got)
		}
	}
}

func TestWindowsWALVerifyPathIdentityRejectsReplacedParentDirectory(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "store")
	moved := filepath.Join(parent, "store-original")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	walPath := filepath.Join(root, "registry.wal")
	wal, err := OpenHostArgumentTransactionRegistryWAL(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := wal.Close(); err != nil {
			t.Errorf("close WAL: %v", err)
		}
	}()

	if err := os.Rename(root, moved); err != nil {
		if errors.Is(err, syscall.ERROR_ACCESS_DENIED) || errors.Is(err, os.ErrPermission) {
			t.Skipf("filesystem does not permit renaming an open WAL directory: %v", err)
		}
		t.Fatalf("rename WAL parent directory: %v", err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatalf("create replacement WAL parent directory: %v", err)
	}
	if err := wal.VerifyPathIdentity(); !errors.Is(err, ErrHostArgumentTransactionWALPathReplaced) {
		t.Fatalf("VerifyPathIdentity error=%v, want replaced-parent rejection", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("replacement directory was modified by pinned WAL handle: entries=%v", entries)
	}
	if _, err := os.Stat(filepath.Join(moved, "registry.wal")); err != nil {
		t.Fatalf("original WAL disappeared after parent replacement: %v", err)
	}
}

func TestWindowsWALWriterLeaseMarkerCreationUsesPinnedDirectory(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "store")
	moved := filepath.Join(parent, "store-original")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	directoryInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(root, "registry.wal.writer-lock")
	marker, err := createHostArgumentTransactionWALWriterLeaseMarker(markerPath, directoryInfo, 0600)
	if err != nil {
		t.Fatalf("create marker relative to pinned directory: %v", err)
	}
	if err := os.Rename(root, moved); err != nil {
		_ = marker.Close()
		if errors.Is(err, syscall.ERROR_ACCESS_DENIED) || errors.Is(err, os.ErrPermission) {
			t.Skipf("filesystem does not permit renaming an open pinned directory: %v", err)
		}
		t.Fatalf("rename pinned directory: %v", err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		_ = marker.Close()
		t.Fatalf("create replacement directory: %v", err)
	}
	if _, err := marker.Write([]byte("pinned lease marker")); err != nil {
		_ = marker.Close()
		t.Fatalf("write marker through opened handle: %v", err)
	}
	if err := marker.Sync(); err != nil {
		_ = marker.Close()
		t.Fatalf("sync marker: %v", err)
	}
	if err := marker.Close(); err != nil {
		t.Fatalf("close marker: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "registry.wal.writer-lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replacement directory received WAL writer marker: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(moved, "registry.wal.writer-lock"))
	if err != nil || string(got) != "pinned lease marker" {
		t.Fatalf("pinned directory marker=%q err=%v", got, err)
	}
}



func TestWindowsWALWriterLeaseRemovalUsesRetainedDirectoryAfterPathReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "wal")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := openHostArgumentTransactionStoreDirectoryPlatform(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil {
		t.Fatal(err)
	}

	markerPath := filepath.Join(root, "registry.wal.writer-lock")
	marker, err := createHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, 0600)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("retained directory lease marker")
	if _, err := marker.Write(payload); err != nil {
		_ = marker.Close()
		t.Fatal(err)
	}
	if err := marker.Sync(); err != nil {
		_ = marker.Close()
		t.Fatal(err)
	}
	if err := marker.Close(); err != nil {
		t.Fatal(err)
	}
	// Capture identity from a handle opened relative to the retained directory.
	// A path-based Lstat does not provide a stable file ID on every Windows
	// filesystem implementation, which makes os.SameFile unsuitable here.
	markerIdentityHandle, err := openHostArgumentTransactionWALWriterLeaseMarkerAtDirectory(directory, markerPath)
	if err != nil {
		t.Fatal(err)
	}
	markerInfo, statErr := markerIdentityHandle.Stat()
	closeErr := markerIdentityHandle.Close()
	if statErr != nil || closeErr != nil {
		t.Fatalf("capture pinned marker identity: stat=%v close=%v", statErr, closeErr)
	}

	displaced := root + ".original"
	if err := os.Rename(root, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionWALLeaseMarkerAtDirectory(directory, markerPath, directoryInfo, markerInfo); err != nil {
		t.Fatalf("remove marker through retained directory: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(displaced, filepath.Base(markerPath))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pinned directory marker remains after removal: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("replacement directory was modified: %v", entries)
	}
}

func TestWindowsWALSnapshotTempCleanupRejectsReparseReplacementAfterEnumeration(t *testing.T) {
	directoryPath := t.TempDir()
	walPath := filepath.Join(directoryPath, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	temp := filepath.Join(directoryPath, walSnapshotTempPatternPrefix(walPath+".snapshot")+"reparse-race.tmp")
	displaced := temp + ".displaced"
	target := filepath.Join(t.TempDir(), "external-sentinel")
	probe := filepath.Join(directoryPath, "symlink-capability-probe")
	if err := os.Symlink(target, probe); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if err := os.Remove(probe); err != nil {
		t.Fatal(err)
	}
	originalPayload := []byte("enumerated original temp")
	targetPayload := []byte("external target must remain untouched")
	if err := os.WriteFile(temp, originalPayload, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, targetPayload, 0600); err != nil {
		t.Fatal(err)
	}

	err = cleanupStaleWALSnapshotTempsAtDirectoryWithEnumerationHook(directory, walPath, walFile, func() error {
		if err := os.Rename(temp, displaced); err != nil {
			return err
		}
		if err := os.Symlink(target, temp); err != nil {
			return err
		}
		return nil
	})
	if err == nil {
		t.Fatal("Windows cleanup accepted a reparse-point replacement installed after enumeration")
	}
	linkInfo, statErr := os.Lstat(temp)
	if statErr != nil || linkInfo.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("replacement reparse point was not preserved: info=%v err=%v", linkInfo, statErr)
	}
	displacedBytes, readErr := os.ReadFile(displaced)
	if readErr != nil || !bytes.Equal(displacedBytes, originalPayload) {
		t.Fatalf("enumerated original temp changed: data=%q err=%v", displacedBytes, readErr)
	}
	targetBytes, readErr := os.ReadFile(target)
	if readErr != nil || !bytes.Equal(targetBytes, targetPayload) {
		t.Fatalf("external symlink target changed: data=%q err=%v", targetBytes, readErr)
	}
}

func TestWindowsWALSnapshotTempHandleDeleteFailureCanRetryWithDeleteAccess(t *testing.T) {
	directoryPath := t.TempDir()
	walPath := filepath.Join(directoryPath, "registry.wal")
	directory, walFile, err := openHostArgumentTransactionWALFiles(walPath)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	defer walFile.Close()

	name := walSnapshotTempPatternPrefix(walPath+".snapshot") + "delete-retry.tmp"
	path := filepath.Join(directoryPath, name)
	payload := []byte("retryable stale snapshot temp")
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}

	// A read-only handle deliberately lacks DELETE access. The first
	// disposition request must fail without consuming or corrupting the file.
	readOnly, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	deleteErr := unlinkHostArgumentTransactionStoreEntryAt(readOnly)
	closeErr := readOnly.Close()
	if deleteErr == nil {
		t.Fatal("delete disposition unexpectedly succeeded through a read-only handle")
	}
	if closeErr != nil {
		t.Fatalf("close read-only handle after rejected disposition: %v", closeErr)
	}
	if errors.Is(deleteErr, os.ErrNotExist) {
		t.Fatalf("delete failure unexpectedly reported missing entry: %v", deleteErr)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("failed delete changed or removed snapshot temp: data=%q err=%v", got, err)
	}

	// Reopen the same object relative to the pinned directory with DELETE
	// access, then retry. This exercises the production cleanup access mask.
	retry, err := openHostArgumentTransactionStoreEntryForCleanupAt(directory, name)
	if err != nil {
		t.Fatalf("reopen snapshot temp with DELETE access: %v", err)
	}
	var native syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(retry.Fd()), &native); err != nil {
		_ = retry.Close()
		t.Fatal(err)
	}
	if native.FileAttributes&(transactionStoreFileAttributeDir|transactionStoreFileAttributeReparse) != 0 || native.NumberOfLinks != 1 {
		_ = retry.Close()
		t.Fatalf("retry handle is not a single-link regular file: attributes=0x%x links=%d", native.FileAttributes, native.NumberOfLinks)
	}
	if err := unlinkHostArgumentTransactionStoreEntryAt(retry); err != nil {
		_ = retry.Close()
		t.Fatalf("retry delete disposition with DELETE access: %v", err)
	}
	if err := retry.Close(); err != nil {
		t.Fatalf("close retry handle: %v", err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("snapshot temp remains after successful retry: %v", err)
	}
}



func TestWindowsRecoveryLeaseCleanupHandleCanReadAndDeleteMarker(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = "cleanup.recovery-lock"
	want := []byte("recovery lease marker")
	if err := os.WriteFile(filepath.Join(root, name), want, 0600); err != nil {
		t.Fatal(err)
	}
	dir, err := openHostArgumentTransactionStoreDirectory(root, identity)
	if err != nil {
		t.Fatal(err)
	}
	file, err := openHostArgumentTransactionStoreEntryForCleanupAt(dir, name)
	if err != nil {
		_ = dir.Close()
		t.Fatalf("open cleanup handle: %v", err)
	}
	got, readErr := io.ReadAll(file)
	if readErr != nil {
		_ = file.Close()
		_ = dir.Close()
		t.Fatalf("read through cleanup handle: %v", readErr)
	}
	if !bytes.Equal(got, want) {
		_ = file.Close()
		_ = dir.Close()
		t.Fatalf("cleanup handle read %q, want %q", got, want)
	}
	if err := unlinkHostArgumentTransactionStoreEntryAt(file); err != nil {
		_ = file.Close()
		_ = dir.Close()
		t.Fatalf("unlink through cleanup handle: %v", err)
	}
	if err := file.Close(); err != nil {
		_ = dir.Close()
		t.Fatalf("close cleanup handle: %v", err)
	}
	if err := dir.Close(); err != nil {
		t.Fatalf("close directory handle: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, name)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker still exists after cleanup: %v", err)
	}
}

// TestWindowsRecoveryEpochReaderCloseErrors verifies that the injected
// diagnostic close operations do not change the reader's error aggregation or
// child-before-parent close order.
func TestWindowsRecoveryEpochReaderCloseErrors(t *testing.T) {
	root := t.TempDir()
	identity, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	const name = "recovery-epoch.close-errors"
	want := []byte{0, 0, 0, 0, 0, 0, 0, 9}
	if err := os.WriteFile(filepath.Join(root, name), want, 0600); err != nil {
		t.Fatal(err)
	}

	fileCloseErr := errors.New("injected recovery epoch file close error")
	dirCloseErr := errors.New("injected recovery epoch directory close error")
	var closeOrder []string
	got, err := readRecoveryEpochFileAtRecoveryRootWithClose(
		root, identity, name,
		func(file *os.File) error {
			closeOrder = append(closeOrder, "file")
			return errors.Join(file.Close(), fileCloseErr)
		},
		func(dir *os.File) error {
			closeOrder = append(closeOrder, "directory")
			return errors.Join(dir.Close(), dirCloseErr)
		},
	)
	if !bytes.Equal(got, want) {
		t.Fatalf("recovery epoch bytes=%v, want %v", got, want)
	}
	if !errors.Is(err, fileCloseErr) || !errors.Is(err, dirCloseErr) {
		t.Fatalf("reader close error=%v, want both injected close errors", err)
	}
	if !reflect.DeepEqual(closeOrder, []string{"file", "directory"}) {
		t.Fatalf("close order=%v, want [file directory]", closeOrder)
	}

	if _, err := readRecoveryEpochFileAtRecoveryRootWithClose(root, identity, name, nil, func(dir *os.File) error {
		return dir.Close()
	}); err == nil {
		t.Fatal("reader accepted a missing file close operation")
	}
	if _, err := readRecoveryEpochFileAtRecoveryRootWithClose(root, identity, name, func(file *os.File) error {
		return file.Close()
	}, nil); err == nil {
		t.Fatal("reader accepted a missing directory close operation")
	}

	missingEntryCloseErr := errors.New("injected directory close error after missing entry")
	var failedOpenCloseOrder []string
	_, err = readRecoveryEpochFileAtRecoveryRootWithClose(
		root, identity, "missing-recovery-epoch",
		func(file *os.File) error {
			failedOpenCloseOrder = append(failedOpenCloseOrder, "file")
			return file.Close()
		},
		func(dir *os.File) error {
			failedOpenCloseOrder = append(failedOpenCloseOrder, "directory")
			return errors.Join(dir.Close(), missingEntryCloseErr)
		},
	)
	if !errors.Is(err, os.ErrNotExist) || !errors.Is(err, missingEntryCloseErr) {
		t.Fatalf("missing-entry reader error=%v, want not-exist and directory close errors", err)
	}
	if !reflect.DeepEqual(failedOpenCloseOrder, []string{"directory"}) {
		t.Fatalf("missing-entry close order=%v, want [directory]", failedOpenCloseOrder)
	}
}

// TestWindowsPinnedDirectoryCloseStages isolates the parent-directory close
// boundary from marker publication and recovery-lease orchestration. Run with
// -v so the last emitted stage identifies the operation that stopped making
// progress on the affected filesystem.
func TestWindowsPinnedDirectoryCloseStages(t *testing.T) {
	t.Run("idle-directory", func(t *testing.T) {
		root := t.TempDir()
		identity, err := os.Stat(root)
		if err != nil {
			t.Fatal(err)
		}
		t.Log("stage: open idle pinned directory")
		dir, err := openHostArgumentTransactionStoreDirectory(root, identity)
		if err != nil {
			t.Fatal(err)
		}
		t.Log("stage: close idle pinned directory")
		if err := dir.Close(); err != nil {
			t.Fatalf("close idle pinned directory: %v", err)
		}
		t.Log("stage: idle directory close returned")
	})

	t.Run("read-child-then-close-directory", func(t *testing.T) {
		root := t.TempDir()
		identity, err := os.Stat(root)
		if err != nil {
			t.Fatal(err)
		}
		const name = "close-probe.txt"
		if err := os.WriteFile(filepath.Join(root, name), []byte("probe"), 0600); err != nil {
			t.Fatal(err)
		}
		t.Log("stage: open pinned directory")
		dir, err := openHostArgumentTransactionStoreDirectory(root, identity)
		if err != nil {
			t.Fatal(err)
		}
		t.Log("stage: open child relative to pinned directory")
		child, err := openHostArgumentTransactionStoreEntryAt(dir, name)
		if err != nil {
			_ = dir.Close()
			t.Fatal(err)
		}
		t.Log("stage: read child")
		data, readErr := io.ReadAll(child)
		t.Log("stage: close read child")
		childCloseErr := child.Close()
		if readErr != nil || childCloseErr != nil {
			_ = dir.Close()
			t.Fatalf("read child=%v close child=%v", readErr, childCloseErr)
		}
		if string(data) != "probe" {
			_ = dir.Close()
			t.Fatalf("child data=%q, want probe", data)
		}
		t.Log("stage: close parent directory after child read")
		if err := dir.Close(); err != nil {
			t.Fatalf("close parent directory after child read: %v", err)
		}
		t.Log("stage: parent directory close returned")
	})

	t.Run("read-recovery-epoch-through-pinned-root", func(t *testing.T) {
		root := t.TempDir()
		identity, err := os.Stat(root)
		if err != nil {
			t.Fatal(err)
		}
		const name = "recovery-epoch.probe"
		want := []byte{0, 0, 0, 0, 0, 0, 0, 7}
		if err := os.WriteFile(filepath.Join(root, name), want, 0600); err != nil {
			t.Fatal(err)
		}
		got, err := readRecoveryEpochFileAtRecoveryRootWithClose(
			root, identity, name,
			func(file *os.File) error {
				t.Log("stage: close production recovery epoch child handle")
				err := file.Close()
				t.Log("stage: production recovery epoch child close returned")
				return err
			},
			func(dir *os.File) error {
				t.Log("stage: close production recovery epoch parent handle")
				err := dir.Close()
				t.Log("stage: production recovery epoch parent close returned")
				return err
			},
		)
		if err != nil {
			t.Fatalf("read recovery epoch through pinned root: %v", err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("recovery epoch bytes=%v, want %v", got, want)
		}
	})

	t.Run("delete-child-then-close-directory", func(t *testing.T) {
		root := t.TempDir()
		identity, err := os.Stat(root)
		if err != nil {
			t.Fatal(err)
		}
		const name = "delete-probe.tmp"
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte("delete probe"), 0600); err != nil {
			t.Fatal(err)
		}
		t.Log("stage: open pinned directory")
		dir, err := openHostArgumentTransactionStoreDirectory(root, identity)
		if err != nil {
			t.Fatal(err)
		}
		t.Log("stage: open DELETE child relative to pinned directory")
		child, err := openHostArgumentTransactionStoreEntryForCleanupAt(dir, name)
		if err != nil {
			_ = dir.Close()
			t.Fatal(err)
		}
		t.Log("stage: mark child for deletion")
		if err := unlinkHostArgumentTransactionStoreEntryAt(child); err != nil {
			_ = child.Close()
			_ = dir.Close()
			t.Fatal(err)
		}
		t.Log("stage: close DELETE child")
		if err := child.Close(); err != nil {
			_ = dir.Close()
			t.Fatalf("close DELETE child: %v", err)
		}
		t.Log("stage: verify child pathname is absent")
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			_ = dir.Close()
			t.Fatalf("deleted child still resolves: %v", err)
		}
		t.Log("stage: close parent directory after child deletion")
		if err := dir.Close(); err != nil {
			t.Fatalf("close parent directory after child deletion: %v", err)
		}
		t.Log("stage: parent directory close returned")
	})
}
