package govba

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestFileTransactionStagingStoreSaveLoadAndImmutableBinding(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(t.TempDir(), "staging"))
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "staging-save-load")
	payload := []byte{0, 1, 2, 0xff, 'g', 'o'}
	if err := store.Save(context.Background(), request, payload); err != nil { t.Fatal(err) }
	loaded, err := store.Load(context.Background(), request)
	if err != nil { t.Fatal(err) }
	if !bytes.Equal(loaded, payload) { t.Fatalf("loaded payload %v, want %v", loaded, payload) }
	loaded[0] = 99
	again, err := store.Load(context.Background(), request)
	if err != nil { t.Fatal(err) }
	if !bytes.Equal(again, payload) { t.Fatal("mutating returned payload changed persisted bytes") }
	if err := store.Save(context.Background(), request, payload); err != nil { t.Fatalf("identical Save should be idempotent: %v", err) }
	if err := store.Save(context.Background(), request, []byte("different")); !errors.Is(err, ErrHostArgumentTransactionStagingConflict) {
		t.Fatalf("conflicting Save error = %v, want staging conflict", err)
	}
}

func TestFileTransactionStagingStoreDetectsCorruptionAndFingerprintMismatch(t *testing.T) {
	root := filepath.Join(t.TempDir(), "staging")
	store, err := OpenFileHostArgumentTransactionStagingStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "staging-corruption")
	if err := store.Save(context.Background(), request, []byte("payload")); err != nil { t.Fatal(err) }
	path, err := store.operationPath(request)
	if err != nil { t.Fatal(err) }
	data, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	data[len(data)/2] ^= 0x01
	if err := os.WriteFile(path, data, 0600); err != nil { t.Fatal(err) }
	if _, err := store.Load(context.Background(), request); !errors.Is(err, ErrHostArgumentTransactionStagingCorrupt) {
		t.Fatalf("corrupt Load error = %v, want staging corrupt", err)
	}

	other := newCoordinatorTestRequest(t, "staging-other-operation")
	if _, err := store.Load(context.Background(), other); !errors.Is(err, ErrHostArgumentTransactionStagingNotFound) {
		t.Fatalf("other operation Load error = %v, want not found", err)
	}
}

func TestFileTransactionStagingStoreConcurrentIdenticalSave(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(t.TempDir(), "staging"))
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "staging-concurrent-save")
	payload := []byte("same immutable payload")
	const workers = 24
	start := make(chan struct{})
	var wg sync.WaitGroup
	var failures atomic.Int32
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			<-start
			if err := store.Save(context.Background(), request, payload); err != nil { failures.Add(1) }
		}()
	}
	close(start)
	wg.Wait()
	if failures.Load() != 0 { t.Fatalf("concurrent identical Save failures = %d", failures.Load()) }
	loaded, err := store.Load(context.Background(), request)
	if err != nil { t.Fatal(err) }
	if !bytes.Equal(loaded, payload) { t.Fatalf("loaded = %q, want %q", loaded, payload) }
}

func TestCoordinatorExecuteWithStagingStorePersistsBeforePublish(t *testing.T) {
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	coordinator, err := NewHostArgumentTransactionOperationCoordinator(registry)
	if err != nil { t.Fatal(err) }
	store, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(t.TempDir(), "staging"))
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "staging-execute-integration")
	payload := []byte("serialized host mutations")
	published := false
	resolution, err := coordinator.ExecuteWithStagingStore(context.Background(), request, store,
		func(context.Context) ([]byte, HostArgumentTransactionPublishFunc, error) {
			return payload, func(ctx context.Context) (string, error) {
				stored, loadErr := store.Load(ctx, request)
				if loadErr != nil { return "", loadErr }
				if !bytes.Equal(stored, payload) { t.Fatal("payload was not persisted before publication") }
				published = true
				return "staged-payload-result", nil
			}, nil
		})
	if err != nil { t.Fatal(err) }
	if !published || resolution.State != HostArgumentTransactionResolutionCommitted {
		t.Fatalf("published=%t resolution=%+v", published, resolution)
	}
}

func TestRecoveryCoordinatorLoadsStoredPayloadAfterWALReopen(t *testing.T) {
	root := t.TempDir()
	walPath := filepath.Join(root, "operations.wal")
	store, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(root, "staging"))
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "staging-restart-recovery")
	payload := []byte{0, 4, 0, 8, 255}
	if err := store.Save(context.Background(), request, payload); err != nil { t.Fatal(err) }

	registry, err := OpenWALHostArgumentTransactionOperationRegistry(walPath)
	if err != nil { t.Fatal(err) }
	if _, created, err := request.Reserve(registry); err != nil || !created { t.Fatalf("Reserve created=%t err=%v", created, err) }
	if _, err := registry.CompareAndTransition(request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil { t.Fatal(err) }
	if err := registry.Close(); err != nil { t.Fatal(err) }

	registry, err = OpenWALHostArgumentTransactionOperationRegistry(walPath)
	if err != nil { t.Fatal(err) }
	defer registry.Close()
	recovery, err := NewHostArgumentTransactionOperationRecoveryCoordinator(registry)
	if err != nil { t.Fatal(err) }
	var publishCalls atomic.Int32
	resolution, err := recovery.RecoverStoredCommitDecision(context.Background(), request, store,
		func(_ context.Context, got HostArgumentTransactionOperationRequest, gotPayload []byte) (string, error) {
			publishCalls.Add(1)
			if got.OperationID != request.OperationID { t.Fatal("recovery request identity changed") }
			if !bytes.Equal(gotPayload, payload) { t.Fatalf("recovered payload %v, want %v", gotPayload, payload) }
			return "recovered-from-file-store", nil
		})
	if err != nil { t.Fatal(err) }
	if resolution.State != HostArgumentTransactionResolutionCommitted || resolution.ResultToken != "recovered-from-file-store" {
		t.Fatalf("resolution = %+v", resolution)
	}
	if publishCalls.Load() != 1 { t.Fatalf("publish calls = %d, want 1", publishCalls.Load()) }
}


func TestFileTransactionStagingStoreRejectsOperationFingerprintMismatch(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(t.TempDir(), "staging"))
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "staging-fingerprint-binding")
	if err := store.Save(context.Background(), request, []byte("bound payload")); err != nil { t.Fatal(err) }

	input := HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: request.CoordinatorIdentity,
		DomainIdentity: request.DomainIdentity,
		OperationKind: request.OperationKind,
		Locations: append([]HostArgumentLocation(nil), request.Locations...),
		Metadata: []byte("module=Module1;procedure=DifferentProcedure"),
	}
	conflicting, err := NewHostArgumentTransactionOperationRequest(request.OperationID, input)
	if err != nil { t.Fatal(err) }
	if _, err := store.Load(context.Background(), conflicting); !errors.Is(err, ErrHostArgumentTransactionFingerprintMismatch) {
		t.Fatalf("Load with mismatched fingerprint error = %v, want fingerprint mismatch", err)
	}
	if err := store.Save(context.Background(), conflicting, []byte("attacker payload")); !errors.Is(err, ErrHostArgumentTransactionFingerprintMismatch) {
		t.Fatalf("Save with mismatched fingerprint error = %v, want fingerprint mismatch", err)
	}
}

func TestFileTransactionStagingStoreHonorsCanceledContext(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(t.TempDir(), "staging"))
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "staging-canceled-context")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := store.Save(ctx, request, []byte("never-written")); !errors.Is(err, context.Canceled) {
		t.Fatalf("Save error = %v, want context canceled", err)
	}
	if _, err := store.Load(ctx, request); !errors.Is(err, context.Canceled) {
		t.Fatalf("Load error = %v, want context canceled", err)
	}
}


func TestFileTransactionStagingStoreCancellationBeforePublishLeavesNoPayload(t *testing.T) {
	boundaries := []string{
		hostArgumentTransactionStagingAfterTempCreate,
		hostArgumentTransactionStagingAfterWrite,
		hostArgumentTransactionStagingAfterFileSync,
		hostArgumentTransactionStagingAfterFileClose,
	}
	for _, boundary := range boundaries {
		t.Run(boundary, func(t *testing.T) {
			store, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(t.TempDir(), "staging"))
			if err != nil {
				t.Fatal(err)
			}
			request := newCoordinatorTestRequest(t, "staging-cancel-"+boundary)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			store.crashHook = func(reached string) {
				if reached == boundary {
					cancel()
				}
			}

			err = store.Save(ctx, request, []byte("must-not-publish"))
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("Save error = %v, want context canceled", err)
			}
			store.crashHook = nil
			if _, err := store.Load(context.Background(), request); !errors.Is(err, ErrHostArgumentTransactionStagingNotFound) {
				t.Fatalf("Load after canceled Save = %v, want staging not found", err)
			}
			entries, err := os.ReadDir(store.root)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if strings.HasSuffix(entry.Name(), ".tmp") {
					t.Fatalf("temporary staging file leaked after cancellation: %s", entry.Name())
				}
			}
		})
	}
}


func TestFileTransactionStagingStorePublicationWinsCancellationRace(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(t.TempDir(), "staging"))
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "staging-publish-wins-cancel")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store.crashHook = func(boundary string) {
		if boundary == hostArgumentTransactionStagingAfterPublish {
			cancel()
		}
	}

	payload := []byte("published-before-cancellation")
	if err := store.Save(ctx, request, payload); err != nil {
		t.Fatalf("Save after publication won cancellation race = %v, want success", err)
	}
	store.crashHook = nil
	got, err := store.Load(context.Background(), request)
	if err != nil {
		t.Fatalf("Load after publication: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("published payload = %q, want %q", got, payload)
	}
}


func TestFileTransactionStagingStorePreservesCancellationAndLeaseReleaseErrors(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(t.TempDir(), "staging"))
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "staging-cancel-release-error")
	marker := filepath.Join(store.root, ".govba-staging.writer-lock")
	lease, err := acquireHostArgumentTransactionStagingWriterLease(store.root)
	if err != nil {
		t.Fatal(err)
	}
	originalMarker, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if err := lease.release(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store.crashHook = func(boundary string) {
		if boundary != hostArgumentTransactionStagingAfterTempCreate {
			return
		}
		cancel()
		if err := os.WriteFile(marker, []byte("foreign marker"), 0600); err != nil {
			t.Errorf("replace lease marker in fault hook: %v", err)
		}
	}
	saveErr := store.Save(ctx, request, []byte("not published"))
	if !errors.Is(saveErr, context.Canceled) {
		t.Fatalf("Save error = %v, want context canceled", saveErr)
	}
	if saveErr == nil || !strings.Contains(saveErr.Error(), "staging writer marker changed") {
		t.Fatalf("Save error = %v, want joined lease-release marker error", saveErr)
	}

	// Restore the owned marker so the zero-reference lease entry can retry
	// cleanup on the next acquire instead of leaving the test's root locked.
	if err := os.WriteFile(marker, originalMarker, 0600); err != nil {
		t.Fatal(err)
	}
	store.crashHook = nil
	if err := store.Save(context.Background(), request, []byte("retry after cleanup")); err != nil {
		t.Fatalf("Save after lease cleanup retry: %v", err)
	}
}


func TestFileTransactionStagingStoreRejectsReplacedRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "staging")
	store, err := OpenFileHostArgumentTransactionStagingStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "staging-root-replaced")
	displaced := filepath.Join(parent, "staging-original")
	if err := os.Rename(root, displaced); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(context.Background(), request, []byte("must-not-write")); err == nil || !strings.Contains(err.Error(), "root directory changed") {
		t.Fatalf("Save after root replacement = %v, want root identity error", err)
	}
	if _, err := store.Load(context.Background(), request); err == nil || !strings.Contains(err.Error(), "root directory changed") {
		t.Fatalf("Load after root replacement = %v, want root identity error", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("replacement root unexpectedly modified: %v", entries)
	}
}


// Root replacement after the temporary payload is durable must be detected
// before the store publishes into the replacement directory.
func TestFileTransactionStagingStoreRevalidatesRootBeforePublish(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming a directory containing an open file is not portable on Windows")
	}
	root := filepath.Join(t.TempDir(), "staging")
	store, err := OpenFileHostArgumentTransactionStagingStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "staging-root-replacement-before-publish")
	replaced := root + ".replaced"
	store.crashHook = func(boundary string) {
		if boundary != hostArgumentTransactionStagingAfterFileSync {
			return
		}
		if err := os.Rename(root, replaced); err != nil {
			t.Fatalf("rename opened staging root: %v", err)
		}
		if err := os.Mkdir(root, 0700); err != nil {
			t.Fatalf("create replacement staging root: %v", err)
		}
	}
	err = store.Save(context.Background(), request, []byte("must-not-publish"))
	if err == nil || !strings.Contains(err.Error(), "staging store root directory changed") {
		t.Fatalf("Save error = %v, want staging root identity change", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".stage") {
			t.Fatalf("replacement root contains published staging payload %q", entry.Name())
		}
	}
}


func TestFileTransactionStagingStoreRevalidatesRootAfterLoadRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("renaming a directory containing an open lease marker is not portable on Windows")
	}
	parent := t.TempDir()
	root := filepath.Join(parent, "staging")
	store, err := OpenFileHostArgumentTransactionStagingStore(root)
	if err != nil {
		t.Fatal(err)
	}
	request := newCoordinatorTestRequest(t, "staging-root-replacement-during-load")
	if err := store.Save(context.Background(), request, []byte("original-payload")); err != nil {
		t.Fatal(err)
	}
	displaced := filepath.Join(parent, "staging-original")
	store.crashHook = func(boundary string) {
		if boundary != hostArgumentTransactionStagingAfterLoadRead {
			return
		}
		if err := os.Rename(root, displaced); err != nil {
			t.Fatalf("rename opened staging root: %v", err)
		}
		if err := os.Mkdir(root, 0700); err != nil {
			t.Fatalf("create replacement staging root: %v", err)
		}
	}
	if _, err := store.Load(context.Background(), request); err == nil || !strings.Contains(err.Error(), "staging store root directory changed") {
		t.Fatalf("Load error = %v, want staging root identity change", err)
	}
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(displaced, root); err != nil {
		t.Fatal(err)
	}
}
