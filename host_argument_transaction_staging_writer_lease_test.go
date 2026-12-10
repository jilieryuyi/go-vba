package govba

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestStagingWriterLeaseProcessHelper(t *testing.T) {
	root := os.Getenv("GOVBA_STAGING_LEASE_ROOT")
	if root == "" {
		return
	}
	lease, err := acquireHostArgumentTransactionStagingWriterLease(root)
	if err != nil {
		os.Exit(81)
	}
	if os.Getenv("GOVBA_STAGING_LEASE_CRASH") == "1" {
		os.Exit(82)
	}
	ready := os.Getenv("GOVBA_STAGING_LEASE_READY")
	if err := os.WriteFile(ready, []byte("ready"), 0600); err != nil {
		os.Exit(83)
	}
	release := os.Getenv("GOVBA_STAGING_LEASE_RELEASE")
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(release); err == nil {
			if lease.release() != nil {
				os.Exit(84)
			}
			os.Exit(0)
		}
		time.Sleep(10 * time.Millisecond)
	}
	os.Exit(85)
}

func TestFileStagingStoreRejectsConcurrentProcessWriter(t *testing.T) {
	root := filepath.Join(t.TempDir(), "staging")
	store, err := OpenFileHostArgumentTransactionStagingStore(root)
	if err != nil {
		t.Fatal(err)
	}
	ready := filepath.Join(t.TempDir(), "ready")
	release := filepath.Join(t.TempDir(), "release")
	cmd := exec.Command(os.Args[0], "-test.run=^TestStagingWriterLeaseProcessHelper$")
	cmd.Env = append(os.Environ(),
		"GOVBA_STAGING_LEASE_ROOT="+store.root,
		"GOVBA_STAGING_LEASE_READY="+ready,
		"GOVBA_STAGING_LEASE_RELEASE="+release,
	)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		_ = os.WriteFile(release, []byte("release"), 0600)
		if !waited {
			_ = cmd.Wait()
		}
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child process did not acquire staging writer lease")
		}
		time.Sleep(10 * time.Millisecond)
	}
	request := newCoordinatorTestRequest(t, "staging-cross-process-contention")
	if err := store.Save(context.Background(), request, []byte("payload")); !errors.Is(err, ErrHostArgumentTransactionStagingWriterOwned) {
		t.Fatalf("Save while another process owns staging writer lease = %v, want writer-owned", err)
	}
	if err := os.WriteFile(release, []byte("release"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("child process release: %v", err)
	}
	waited = true
	if err := store.Save(context.Background(), request, []byte("payload")); err != nil {
		t.Fatalf("Save after child released lease: %v", err)
	}
}

func TestFileStagingStoreCrashMarkerRequiresVerifiedCleanup(t *testing.T) {
	root := filepath.Join(t.TempDir(), "staging")
	store, err := OpenFileHostArgumentTransactionStagingStore(root)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestStagingWriterLeaseProcessHelper$")
	cmd.Env = append(os.Environ(),
		"GOVBA_STAGING_LEASE_ROOT="+store.root,
		"GOVBA_STAGING_LEASE_CRASH=1",
	)
	err = cmd.Run()
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 82 {
		t.Fatalf("crash helper error = %v, want exit 82", err)
	}
	request := newCoordinatorTestRequest(t, "staging-crash-marker")
	if err := store.Save(context.Background(), request, []byte("payload")); !errors.Is(err, ErrHostArgumentTransactionStagingWriterOwned) {
		t.Fatalf("Save with crash-left marker = %v, want writer-owned", err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(store.root, "test harness observed child process exit 82"); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(context.Background(), request, []byte("payload")); err != nil {
		t.Fatalf("Save after verified stale cleanup: %v", err)
	}
}

func TestRemoveVerifiedStaleStagingWriterLeaseRequiresEvidence(t *testing.T) {
	root := t.TempDir()
	markerPath := filepath.Join(root, ".govba-staging.writer-lock")
	partial := []byte("partial")
	if err := os.WriteFile(markerPath, partial, 0600); err != nil {
		t.Fatal(err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, ""); err == nil {
		t.Fatal("stale staging marker removal unexpectedly accepted empty verification")
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, "operator verified no writer remains; marker is partial"); err == nil {
		t.Fatal("malformed marker was removed despite operator verification")
	}
	got, err := os.ReadFile(markerPath)
	if err != nil || !bytes.Equal(got, partial) {
		t.Fatalf("malformed marker changed: data=%q err=%v", got, err)
	}
}

func TestRemoveVerifiedStaleStagingWriterLeaseRejectsMalformedAndForeignMarkers(t *testing.T) {
	tests := []struct {
		name string
		mutate func(*hostArgumentTransactionStagingWriterMarker, string)
	}{
		{name: "empty marker", mutate: func(m *hostArgumentTransactionStagingWriterMarker, _ string) { *m = hostArgumentTransactionStagingWriterMarker{} }},
		{name: "unsupported version", mutate: func(m *hostArgumentTransactionStagingWriterMarker, _ string) { m.Version = 2 }},
		{name: "missing pid", mutate: func(m *hostArgumentTransactionStagingWriterMarker, _ string) { m.PID = 0 }},
		{name: "foreign root", mutate: func(m *hostArgumentTransactionStagingWriterMarker, _ string) { m.Root = "/foreign/root" }},
		{name: "invalid token", mutate: func(m *hostArgumentTransactionStagingWriterMarker, _ string) { m.Token = "not-a-token" }},
		{name: "invalid timestamp", mutate: func(m *hostArgumentTransactionStagingWriterMarker, _ string) { m.CreatedAt = "yesterday" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			token := strings.Repeat("a", 32)
			marker := hostArgumentTransactionStagingWriterMarker{
				Version: 1, PID: 123, Token: token, Root: root,
				CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
			}
			test.mutate(&marker, root)
			data, err := json.Marshal(marker)
			if err != nil { t.Fatal(err) }
			path := filepath.Join(root, ".govba-staging.writer-lock")
			if err := os.WriteFile(path, data, 0600); err != nil { t.Fatal(err) }
			err = RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, "operator independently verified no writer can access this directory")
			if err == nil { t.Fatal("invalid marker was removed") }
			got, readErr := os.ReadFile(path)
			if readErr != nil || !bytes.Equal(got, data) {
				t.Fatalf("invalid marker changed: data=%q err=%v", got, readErr)
			}
		})
	}
}

func TestRemoveVerifiedStaleStagingWriterLeaseRemovesWellFormedMarkerAndOrphan(t *testing.T) {
	root := t.TempDir()
	orphan := filepath.Join(root, ".govba-stage-0123456789abcdef0123456789abcdef.tmp")
	if err := os.WriteFile(orphan, []byte("orphan"), 0600); err != nil { t.Fatal(err) }
	marker := hostArgumentTransactionStagingWriterMarker{
		Version: 1, PID: 123, Token: strings.Repeat("b", 32), Root: root,
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	data, err := json.Marshal(marker)
	if err != nil { t.Fatal(err) }
	markerPath := filepath.Join(root, ".govba-staging.writer-lock")
	if err := os.WriteFile(markerPath, data, 0600); err != nil { t.Fatal(err) }
	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, "operator verified the recorded writer process is gone"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{markerPath, orphan} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("verified stale artifact %q remains: %v", path, err)
		}
	}
}

func TestStagingWriterLeaseSharedAcrossSameProcessHandles(t *testing.T) {
	root := t.TempDir()
	first, err := acquireHostArgumentTransactionStagingWriterLease(root)
	if err != nil {
		t.Fatal(err)
	}
	second, err := acquireHostArgumentTransactionStagingWriterLease(root)
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	if err := first.release(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("first release removed marker still owned by second lease: %v", err)
	}
	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, "test"); err == nil {
		t.Fatal("stale cleanup unexpectedly removed an active same-process lease")
	}
	if err := second.release(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("last release did not remove marker: %v", err)
	}
}

func TestStagingWriterLeaseReleaseCleanupFailureCanBeRetried(t *testing.T) {
	root := t.TempDir()
	lease, err := acquireHostArgumentTransactionStagingWriterLease(root)
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	original, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("replaced marker"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := lease.release(); err == nil {
		t.Fatal("release unexpectedly removed a marker owned by another writer")
	}
	if err := os.WriteFile(marker, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := lease.release(); err != nil {
		t.Fatalf("retry release after restoring owned marker: %v", err)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker remains after successful retry: %v", err)
	}

	replacement, err := acquireHostArgumentTransactionStagingWriterLease(root)
	if err != nil {
		t.Fatalf("new lease after successful cleanup retry: %v", err)
	}
	if err := replacement.release(); err != nil {
		t.Fatalf("release replacement lease: %v", err)
	}
}

func TestStagingWriterLeaseReacquireFinishesPendingCleanup(t *testing.T) {
	root := t.TempDir()
	lease, err := acquireHostArgumentTransactionStagingWriterLease(root)
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	original, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("foreign marker"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := lease.release(); err == nil {
		t.Fatal("release unexpectedly accepted a replaced marker")
	}
	if err := os.WriteFile(marker, original, 0600); err != nil {
		t.Fatal(err)
	}

	replacement, err := acquireHostArgumentTransactionStagingWriterLease(root)
	if err != nil {
		t.Fatalf("reacquire did not finish pending cleanup: %v", err)
	}
	current, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if string(current) == string(original) {
		t.Fatal("reacquire reused the stale marker instead of publishing a new lease")
	}
	if err := replacement.release(); err != nil {
		t.Fatalf("release replacement lease: %v", err)
	}
}


func TestAbortStagingWriterMarkerPreservesCauseAndPersistsRemoval(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	file, err := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("partial marker")); err != nil {
		t.Fatal(err)
	}
	cause := errors.New("injected marker write failure")
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	gotErr := abortHostArgumentTransactionStagingWriterMarker(marker, root, rootInfo, []byte("partial marker"), file, cause)
	if !errors.Is(gotErr, cause) {
		t.Fatalf("cleanup error = %v, want original cause preserved", gotErr)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed marker remains after cleanup: %v", err)
	}
}


func TestAbortStagingWriterMarkerDoesNotRemoveReplacement(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	file, err := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	original := []byte("our partial marker")
	if _, err := file.Write(original); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	foreign := []byte("replacement owned by another writer")
	if err := os.WriteFile(marker, foreign, 0600); err != nil {
		t.Fatal(err)
	}
	cause := errors.New("injected directory sync failure")
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	gotErr := abortHostArgumentTransactionStagingWriterMarker(marker, root, rootInfo, original, nil, cause)
	if !errors.Is(gotErr, cause) {
		t.Fatalf("cleanup error = %v, want original cause preserved", gotErr)
	}
	if !strings.Contains(gotErr.Error(), "marker changed") {
		t.Fatalf("cleanup error = %v, want ownership-change diagnostic", gotErr)
	}
	got, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("replacement marker was removed: %v", err)
	}
	if string(got) != string(foreign) {
		t.Fatalf("replacement marker = %q, want %q", got, foreign)
	}
}


func TestStagingWriterLeaseCanonicalizesSymlinkAliases(t *testing.T) {
	root := t.TempDir()
	alias := filepath.Join(t.TempDir(), "staging-alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Skipf("directory symlinks unavailable: %v", err)
	}
	first, err := acquireHostArgumentTransactionStagingWriterLease(root)
	if err != nil {
		t.Fatal(err)
	}
	second, err := acquireHostArgumentTransactionStagingWriterLease(alias)
	if err != nil {
		t.Fatalf("acquire through symlink alias: %v", err)
	}
	if first != second {
		t.Fatal("canonical-equivalent roots did not share the in-process lease")
	}
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	if err := first.release(); err != nil {
		t.Fatalf("release first reference: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("marker removed while alias reference remains: %v", err)
	}
	if err := second.release(); err != nil {
		t.Fatalf("release final reference: %v", err)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker remains after final release: %v", err)
	}
}


func TestStagingWriterLeaseRefusesReleaseAfterRootReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "staging")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	lease, err := acquireHostArgumentTransactionStagingWriterLease(root)
	if err != nil {
		t.Fatal(err)
	}
	displaced := filepath.Join(parent, "staging-original")
	if err := os.Rename(root, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := lease.release(); err == nil || !strings.Contains(err.Error(), "root directory changed") {
		t.Fatalf("release after root replacement = %v, want directory identity error", err)
	}
	// Restore the original directory so the retained zero-reference lease can
	// safely retry its cleanup without touching the replacement directory.
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(displaced, root); err != nil {
		t.Fatal(err)
	}
	if err := lease.release(); err != nil {
		t.Fatalf("release after restoring original root: %v", err)
	}
}


// Root identity checks must reject a replacement directory at the same path.
func TestStagingWriterRootIdentityRejectsPathReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "staging")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	original, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	displaced := filepath.Join(parent, "staging-original")
	if err := os.Rename(root, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := verifyHostArgumentTransactionStagingRootIdentity(root, original); err == nil || !strings.Contains(err.Error(), "root directory changed") {
		t.Fatalf("identity check = %v, want root directory changed", err)
	}
}


// Failed acquisition rollback must not touch a replacement root at the same path.
func TestAbortStagingWriterMarkerRefusesReplacedRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "staging")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	owned := []byte("owned marker")
	if err := os.WriteFile(marker, owned, 0600); err != nil {
		t.Fatal(err)
	}
	displaced := filepath.Join(parent, "staging-original")
	if err := os.Rename(root, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".govba-staging.writer-lock"), owned, 0600); err != nil {
		t.Fatal(err)
	}
	cause := errors.New("injected acquisition failure")
	gotErr := abortHostArgumentTransactionStagingWriterMarker(marker, root, rootInfo, owned, nil, cause)
	if !errors.Is(gotErr, cause) || !strings.Contains(gotErr.Error(), "root directory changed") {
		t.Fatalf("rollback error = %v, want cause and root identity error", gotErr)
	}
	got, err := os.ReadFile(filepath.Join(root, ".govba-staging.writer-lock"))
	if err != nil {
		t.Fatalf("replacement marker was removed: %v", err)
	}
	if string(got) != string(owned) {
		t.Fatalf("replacement marker = %q, want %q", got, owned)
	}
}


// A replacement directory can own a new lease generation without losing the displaced generation's retry handle.
func TestStagingWriterLeaseGenerationsSurviveRootReplacement(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "staging")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	oldLease, err := acquireHostArgumentTransactionStagingWriterLease(root)
	if err != nil {
		t.Fatal(err)
	}
	oldMarker := filepath.Join(root, ".govba-staging.writer-lock")
	oldData, err := os.ReadFile(oldMarker)
	if err != nil {
		t.Fatal(err)
	}

	displaced := filepath.Join(parent, "staging-original")
	if err := os.Rename(root, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	newLease, err := acquireHostArgumentTransactionStagingWriterLease(root)
	if err != nil {
		t.Fatalf("acquire lease for replacement root generation: %v", err)
	}
	newData, err := os.ReadFile(oldMarker)
	if err != nil {
		t.Fatal(err)
	}
	if string(newData) == string(oldData) {
		t.Fatal("replacement root reused the previous generation marker")
	}

	if err := oldLease.release(); err == nil || !strings.Contains(err.Error(), "root directory changed") {
		t.Fatalf("release displaced generation = %v, want root identity error", err)
	}
	if err := newLease.release(); err != nil {
		t.Fatalf("release replacement generation: %v", err)
	}
	if _, err := os.Stat(oldMarker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replacement marker remains after new generation release: %v", err)
	}

	if err := os.Rename(root, filepath.Join(parent, "staging-replacement")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(displaced, root); err != nil {
		t.Fatal(err)
	}
	if err := oldLease.release(); err != nil {
		t.Fatalf("retry release of restored old generation: %v", err)
	}
}



func TestStagingWriterMarkerRemovalUsesExpectedRootAndContents(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	owned := []byte("owned marker")
	if err := os.WriteFile(marker, owned, 0600); err != nil {
		t.Fatal(err)
	}
	if err := removeHostArgumentTransactionStagingMarkerAtRoot(root, filepath.Base(marker), rootInfo, []byte("different marker")); err == nil {
		t.Fatal("marker removal accepted different marker contents")
	}
	if got, err := os.ReadFile(marker); err != nil || string(got) != string(owned) {
		t.Fatalf("marker changed after rejected removal: %q, %v", got, err)
	}
	if err := removeHostArgumentTransactionStagingMarkerAtRoot(root, filepath.Base(marker), rootInfo, owned); err != nil {
		t.Fatalf("remove owned marker through root handle: %v", err)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker remains after successful removal: %v", err)
	}
}

func TestStagingWriterMarkerRemovalRejectsReplacedRootIdentity(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "staging")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	displaced := filepath.Join(parent, "staging-original")
	if err := os.Rename(root, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	if err := os.WriteFile(marker, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	err = removeHostArgumentTransactionStagingMarkerAtRoot(root, filepath.Base(marker), rootInfo, []byte("replacement"))
	if err == nil {
		t.Fatal("marker removal accepted a replacement root identity")
	}
	if got, readErr := os.ReadFile(marker); readErr != nil || string(got) != "replacement" {
		t.Fatalf("replacement marker was changed: %q, %v", got, readErr)
	}
}


func TestVerifiedStaleStagingLeaseRecoversOrphanTempsOnly(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	if err := os.WriteFile(marker, []byte("crash-left partial lease marker"), 0600); err != nil { t.Fatal(err) }
	orphan := filepath.Join(root, ".govba-stage-crash-left.tmp")
	if err := os.WriteFile(orphan, []byte("partial staging envelope"), 0600); err != nil { t.Fatal(err) }
	unrelated := filepath.Join(root, "operator-notes.txt")
	if err := os.WriteFile(unrelated, []byte("preserve me"), 0600); err != nil { t.Fatal(err) }

	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, "test harness verified writer process exited"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphan temp remains after stale lease recovery: %v", err)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stale writer marker remains: %v", err)
	}
	got, err := os.ReadFile(unrelated)
	if err != nil || string(got) != "preserve me" {
		t.Fatalf("unrelated file changed: %q, %v", got, err)
	}
}

func TestVerifiedStaleStagingLeaseDoesNotRemovePublishedPayload(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, ".govba-staging.writer-lock")
	if err := os.WriteFile(marker, []byte("crash-left partial lease marker"), 0600); err != nil { t.Fatal(err) }
	published := filepath.Join(root, strings.Repeat("a", 64)+".stage")
	payload := []byte("published and durable payload")
	if err := os.WriteFile(published, payload, 0600); err != nil { t.Fatal(err) }
	if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, "test harness verified writer process exited"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(published)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("published payload changed: %q, %v", got, err)
	}
}


// TestWindowsStagingStoreReopenRecoveryWaitsForCrossProcessWriterLease
// verifies that startup orphan recovery cannot remove a temp file while a
// different process still owns the staging writer lease. After that process
// releases the lease, reopening the store completes the same cleanup.
func TestWindowsStagingStoreReopenRecoveryWaitsForCrossProcessWriterLease(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows startup recovery is platform-specific")
	}
	root := filepath.Join(t.TempDir(), "staging")
	if _, err := OpenFileHostArgumentTransactionStagingStore(root); err != nil {
		t.Fatal(err)
	}
	ready := filepath.Join(t.TempDir(), "ready")
	release := filepath.Join(t.TempDir(), "release")
	cmd := exec.Command(os.Args[0], "-test.run=^TestStagingWriterLeaseProcessHelper$")
	cmd.Env = append(os.Environ(),
		"GOVBA_STAGING_LEASE_ROOT="+root,
		"GOVBA_STAGING_LEASE_READY="+ready,
		"GOVBA_STAGING_LEASE_RELEASE="+release,
	)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		_ = os.WriteFile(release, []byte("release"), 0600)
		if !waited {
			_ = cmd.Wait()
		}
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child process did not acquire staging writer lease")
		}
		time.Sleep(10 * time.Millisecond)
	}

	orphan := filepath.Join(root, ".govba-txn-0123456789abcdef0123456789abcdef.tmp")
	if err := os.WriteFile(orphan, []byte("orphan"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenFileHostArgumentTransactionStagingStore(root); !errors.Is(err, ErrHostArgumentTransactionStagingWriterOwned) {
		t.Fatalf("reopen while child owns writer lease = %v, want writer-owned", err)
	}
	if data, err := os.ReadFile(orphan); err != nil || string(data) != "orphan" {
		t.Fatalf("orphan changed while recovery was excluded: data=%q err=%v", data, err)
	}

	if err := os.WriteFile(release, []byte("release"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("child process release: %v", err)
	}
	waited = true
	if _, err := OpenFileHostArgumentTransactionStagingStore(root); err != nil {
		t.Fatalf("reopen after child released writer lease: %v", err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphan remains after recovery acquired the writer lease: %v", err)
	}
}


func TestRemoveVerifiedStaleStagingWriterLeaseRejectsAmbiguousJSON(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "unknown field"},
		{name: "second JSON value"},
		{name: "trailing garbage"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			marker := hostArgumentTransactionStagingWriterMarker{
				Version: 1, PID: 123, Token: strings.Repeat("c", 32), Root: root,
				CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
			}
			data, err := json.Marshal(marker)
			if err != nil {
				t.Fatal(err)
			}
			switch test.name {
			case "unknown field":
				data = append(data[:len(data)-1], []byte(`,"unexpected":true}`)...)
			case "second JSON value":
				data = append(data, []byte(` {}`)...)
			case "trailing garbage":
				data = append(data, []byte(` garbage`)...)
			}
			path := filepath.Join(root, ".govba-staging.writer-lock")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(root, "operator verified no writer can access this directory"); err == nil {
				t.Fatal("ambiguous JSON marker was accepted for cleanup")
			}
			got, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("ambiguous marker changed: data=%q err=%v", got, err)
			}
		})
	}
}


func TestRemoveVerifiedStaleStagingWriterLeaseRejectsDuplicateJSONKeys(t *testing.T) {
	root := t.TempDir()
	marker := hostArgumentTransactionStagingWriterMarker{
		Version: 1, PID: 123, Token: strings.Repeat("d", 32), Root: root,
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	encoded, err := json.Marshal(marker)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		data []byte
	}{
		{name: "duplicate version", data: bytes.Replace(encoded, []byte(`"version":1`), []byte(`"version":1,"version":1`), 1)},
		{name: "duplicate token", data: bytes.Replace(encoded, []byte(`"token":"`), []byte(`"token":"`), 1)},
	}
	tests[1].data = bytes.Replace(encoded, []byte(`"token":"`), []byte(`"token":"`), 1)
	// Insert a second token key after the existing token value.
	tokenEnd := bytes.Index(tests[1].data, []byte(`","root"`))
	if tokenEnd < 0 {
		t.Fatal("could not locate token field boundary")
	}
	tests[1].data = append(tests[1].data[:tokenEnd+1], append([]byte(`"token":"`+strings.Repeat("d", 32)+`",`), tests[1].data[tokenEnd+1:]...)...)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			caseRoot := t.TempDir()
			caseMarker := marker
			caseMarker.Root = caseRoot
			data, err := json.Marshal(caseMarker)
			if err != nil {
				t.Fatal(err)
			}
			switch test.name {
			case "duplicate version":
				data = bytes.Replace(data, []byte(`"version":1`), []byte(`"version":1,"version":1`), 1)
			case "duplicate token":
				boundary := bytes.Index(data, []byte(`","root"`))
				if boundary < 0 {
					t.Fatal("could not locate token field boundary")
				}
				data = append(data[:boundary+1], append([]byte(`"token":"`+strings.Repeat("d", 32)+`",`), data[boundary+1:]...)...)
			}
			path := filepath.Join(caseRoot, ".govba-staging.writer-lock")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			if err := RemoveVerifiedStaleHostArgumentTransactionStagingWriterLease(caseRoot, "operator verified no writer can access this directory"); err == nil {
				t.Fatal("duplicate-key marker was accepted for cleanup")
			}
			got, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatalf("duplicate-key marker changed: data=%q err=%v", got, err)
			}
		})
	}
}
