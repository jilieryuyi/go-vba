package govba

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestFileHostArgumentTransactionRegistryPersistsAndRecovers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "registry.json")
	registry, err := OpenFileHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	id := newRegistryTestID(t, "file-backed-op")
	prepared, created, err := registry.Reserve(" workbook ", id, registryTestFingerprint)
	if err != nil || !created || prepared.State != HostArgumentTransactionResolutionPrepared {
		t.Fatalf("Reserve = (%+v, %v, %v)", prepared, created, err)
	}
	decided, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "")
	if err != nil || !decided.CommitDecisionRecorded {
		t.Fatalf("CommitDecided = (%+v, %v)", decided, err)
	}

	reopened, err := OpenFileHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil || got != decided {
		t.Fatalf("recovered = (%+v, %v), want %+v", got, err, decided)
	}
	if _, created, err := reopened.Reserve("workbook", id, registryTestFingerprint); err != nil || created {
		t.Fatalf("duplicate Reserve created=%v err=%v", created, err)
	}
}

func TestFileHostArgumentTransactionRegistryPersistsAbortEvidenceAtomically(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")
	registry, err := OpenFileHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	id := newRegistryTestID(t, "file-abort-evidence")
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionUnknown, ""); err != nil {
		t.Fatal(err)
	}
	aborted, err := registry.ResolveUnknownHostArgumentTransactionAsAborted("workbook", id, registryTestFingerprint,
		HostArgumentTransactionAbortEvidence{Authority: "host-wal", Reference: "durable-entry-91"})
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenFileHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil {
		t.Fatal(err)
	}
	if got != aborted || got.State != HostArgumentTransactionResolutionAborted ||
		got.AbortEvidenceAuthority != "host-wal" || got.AbortEvidenceReference != "durable-entry-91" {
		t.Fatalf("recovered abort = %+v, want evidence-backed %+v", got, aborted)
	}
}

func TestFileHostArgumentTransactionRegistryRejectsCorruptAndUnsupportedSnapshots(t *testing.T) {
	cases := []struct {
		name, content string
		want          error
	}{
		{name: "malformed", content: `{"version":`, want: ErrHostArgumentTransactionRecordCorrupt},
		{name: "unsupported version", content: `{"version":77,"records":[]}`, want: ErrHostArgumentTransactionRegistryFileVersion},
		{name: "unknown field", content: `{"version":1,"records":[],"extra":true}`, want: ErrHostArgumentTransactionRecordCorrupt},
		{name: "trailing value", content: `{"version":1,"records":[]} {}`, want: ErrHostArgumentTransactionRecordCorrupt},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "registry.json")
			if err := os.WriteFile(path, []byte(tc.content), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := OpenFileHostArgumentTransactionOperationRegistry(path); !errors.Is(err, tc.want) {
				t.Fatalf("open error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestFileHostArgumentTransactionRegistryRejectsDuplicateKeys(t *testing.T) {
	id := newRegistryTestID(t, "duplicate-key")
	record, err := NewHostArgumentTransactionRegistryRecord("workbook", HostArgumentTransactionResolution{
		State: HostArgumentTransactionResolutionPrepared, OperationID: id, Fingerprint: registryTestFingerprint,
	})
	if err != nil {
		t.Fatal(err)
	}
	data := []byte(`{"version":1,"records":[` + string(mustMarshalRegistryRecord(t, record)) + `,` + string(mustMarshalRegistryRecord(t, record)) + `]}`)
	path := filepath.Join(t.TempDir(), "registry.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenFileHostArgumentTransactionOperationRegistry(path); !errors.Is(err, ErrHostArgumentTransactionRecordCorrupt) {
		t.Fatalf("duplicate-key open error = %v", err)
	}
}

func TestFileHostArgumentTransactionRegistryFingerprintConflictSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")
	registry, err := OpenFileHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	id := newRegistryTestID(t, "file-fingerprint-conflict")
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenFileHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	other := "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	if _, _, err := reopened.Reserve("workbook", id, other); !errors.Is(err, ErrHostArgumentTransactionFingerprintMismatch) {
		t.Fatalf("reused operation ID error = %v", err)
	}
}

func mustMarshalRegistryRecord(t *testing.T, record HostArgumentTransactionRegistryRecord) []byte {
	t.Helper()
	data, err := MarshalHostArgumentTransactionRegistryRecord(record)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestFileHostArgumentTransactionRegistryRollsBackBeforeRenameCommitPoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")
	registry, err := OpenFileHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	id := newRegistryTestID(t, "failed-persist-rollback")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err == nil {
		t.Fatal("Reserve unexpectedly succeeded while target path is a directory")
	}
	if _, err := registry.Get("workbook", id, registryTestFingerprint); !errors.Is(err, ErrHostArgumentTransactionOperationNotFound) {
		t.Fatalf("in-memory state after failed rename = %v, want operation not found", err)
	}
}

func TestFileHostArgumentTransactionRegistryConcurrentReserve(t *testing.T) {
	registry, err := OpenFileHostArgumentTransactionOperationRegistry(filepath.Join(t.TempDir(), "registry.json"))
	if err != nil {
		t.Fatal(err)
	}
	id := newRegistryTestID(t, "file-concurrent-reserve")
	const workers = 24
	var wg sync.WaitGroup
	var created atomic.Int32
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			record, isCreated, err := registry.Reserve("workbook", id, registryTestFingerprint)
			if err != nil {
				errs <- err
				return
			}
			if record.State != HostArgumentTransactionResolutionPrepared {
				errs <- errors.New("unexpected registry state")
			}
			if isCreated {
				created.Add(1)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if got := created.Load(); got != 1 {
		t.Fatalf("creator count = %d, want 1", got)
	}
}


func TestFileHostArgumentTransactionRegistryInstancesShareFreshState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")
	first, err := OpenFileHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	second, err := OpenFileHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	id := newRegistryTestID(t, "two-file-registry-instances")
	if _, created, err := first.Reserve("workbook", id, registryTestFingerprint); err != nil || !created {
		t.Fatalf("first Reserve created=%v err=%v", created, err)
	}
	// The second instance was opened before the reservation. It must reload
	// under the shared canonical-path lock instead of returning stale state.
	got, err := second.Get("workbook", id, registryTestFingerprint)
	if err != nil || got.State != HostArgumentTransactionResolutionPrepared {
		t.Fatalf("second instance Get = (%+v, %v)", got, err)
	}
	again, created, err := second.Reserve("workbook", id, registryTestFingerprint)
	if err != nil || created || again != got {
		t.Fatalf("second duplicate Reserve = (%+v, %v, %v)", again, created, err)
	}
	decided, err := second.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "")
	if err != nil {
		t.Fatal(err)
	}
	refreshed, err := first.Get("workbook", id, registryTestFingerprint)
	if err != nil || refreshed != decided {
		t.Fatalf("first instance did not observe second instance update: (%+v, %v), want %+v", refreshed, err, decided)
	}
}


func TestFileHostArgumentTransactionRegistryKeepsStateAfterPostRenameError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")
	registry, err := OpenFileHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	id := newRegistryTestID(t, "post-rename-error")
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil {
		t.Fatal(err)
	}
	postCommitErr := errors.New("directory sync failed after rename")
	registry.writeSnapshot = func(path string, data []byte) (bool, error) {
		renamed, err := writeHostArgumentTransactionRegistrySnapshot(path, data)
		if err != nil {
			return renamed, err
		}
		return true, postCommitErr
	}
	_, err = registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "")
	if !errors.Is(err, postCommitErr) {
		t.Fatalf("CompareAndTransition error = %v, want post-rename error", err)
	}
	// Rename crossed the durable replacement point. Rolling memory back here
	// would make this live instance contradict the file it just published.
	got, err := registry.Get("workbook", id, registryTestFingerprint)
	if err != nil || got.State != HostArgumentTransactionResolutionCommitDecided {
		t.Fatalf("in-memory state after post-rename error = (%+v, %v)", got, err)
	}
	reopened, err := OpenFileHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	durable, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil || durable != got {
		t.Fatalf("reopened state = (%+v, %v), want %+v", durable, err, got)
	}
}

func TestFileHostArgumentTransactionRegistryRejectsMalformedAbortEvidenceSnapshots(t *testing.T) {
	id := newRegistryTestID(t, "file-invalid-abort-evidence")
	cases := []struct {
		name       string
		resolution HostArgumentTransactionResolution
	}{
		{
			name: "control character authority",
			resolution: HostArgumentTransactionResolution{
				State:                   HostArgumentTransactionResolutionAborted,
				OperationID:             id,
				Fingerprint:             registryTestFingerprint,
				AbortEvidenceAuthority:  "host" + string(rune(10)) + "forged",
				AbortEvidenceReference:  "record-1",
			},
		},
		{
			name: "oversized reference",
			resolution: HostArgumentTransactionResolution{
				State:                  HostArgumentTransactionResolutionAborted,
				OperationID:            id,
				Fingerprint:            registryTestFingerprint,
				AbortEvidenceAuthority: "host",
				AbortEvidenceReference: strings.Repeat("r", maxHostArgumentTransactionAbortReferenceBytes+1),
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := hostArgumentTransactionRegistryFileSnapshot{
				Version: hostArgumentTransactionRegistryFileVersion,
				Records: []HostArgumentTransactionRegistryRecord{
					{
						Version:        HostArgumentTransactionRegistryRecordVersion,
						DomainIdentity: "workbook",
						Resolution:     tc.resolution,
					},
				},
			}
			data, err := json.Marshal(snapshot)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "registry.json")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := OpenFileHostArgumentTransactionOperationRegistry(path); !errors.Is(err, ErrHostArgumentTransactionRecordCorrupt) {
				t.Fatalf("open malformed snapshot error = %v, want corrupt record", err)
			}
		})
	}
}


func TestFileRegistryReopenPreservesIrreversibleCommitDecision(t *testing.T) {
	path := filepath.Join(t.TempDir(), "commit-decision.json")
	id := newRegistryTestID(t, "file-commit-decision-reopen")
	registry, err := OpenFileHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := registry.Reserve("workbook", id, registryTestFingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, ""); err != nil {
		t.Fatal(err)
	}
	unknown, err := registry.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionCommitDecided, HostArgumentTransactionResolutionUnknown, "")
	if err != nil || !unknown.CommitDecisionRecorded {
		t.Fatalf("Unknown = (%+v, %v)", unknown, err)
	}

	reopened, err := OpenFileHostArgumentTransactionOperationRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Get("workbook", id, registryTestFingerprint)
	if err != nil || got != unknown {
		t.Fatalf("reopened state = (%+v, %v), want %+v", got, err, unknown)
	}
	resolver, ok := interface{}(reopened).(HostArgumentTransactionUnknownAbortResolver)
	if !ok {
		t.Fatal("file registry does not implement Unknown abort resolver")
	}
	if _, err := resolver.ResolveUnknownHostArgumentTransactionAsAborted("workbook", id, registryTestFingerprint,
		HostArgumentTransactionAbortEvidence{Authority: "host-log", Reference: "commit-already-decided"}); !errors.Is(err, ErrInvalidHostArgumentTransactionState) {
		t.Fatalf("abort after reopen error = %v, want invalid state", err)
	}
	committed, err := reopened.CompareAndTransition("workbook", id, registryTestFingerprint,
		HostArgumentTransactionResolutionUnknown, HostArgumentTransactionResolutionCommitted, "recovered-after-reopen")
	if err != nil || !committed.CommitDecisionRecorded || committed.State != HostArgumentTransactionResolutionCommitted {
		t.Fatalf("recovered commit = (%+v, %v)", committed, err)
	}
}
