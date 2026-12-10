package govba

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFileCommitEvidenceStorePersistsImmutableEvidenceAcrossReopen(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "commit-evidence-store-reopen")
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{
		newBatchMutation(1, "before", "after"),
	})
	if err != nil {
		t.Fatal(err)
	}
	evidence := HostArgumentTransactionCommitEvidence{
		DomainIdentity:       request.DomainIdentity,
		OperationID:          string(request.OperationID),
		Fingerprint:          request.Fingerprint,
		ManifestDigest:       manifest.MutationDigest,
		RecoveryFencingEpoch: 9,
		Outcome:              HostArgumentTransactionCommitOutcomeCommitted,
		Authority:            "host-primary",
		Reference:            "commit-log/9001",
		ResultToken:          "result-9001",
	}
	store, err := OpenFileHostArgumentTransactionCommitEvidenceStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveHostArgumentTransactionCommitEvidence(ctx, request, manifest, evidence); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveHostArgumentTransactionCommitEvidence(ctx, request, manifest, evidence); err != nil {
		t.Fatalf("idempotent save: %v", err)
	}
	reopened, err := OpenFileHostArgumentTransactionCommitEvidenceStore(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.LoadHostArgumentTransactionCommitEvidence(ctx, request, manifest, 9)
	if err != nil {
		t.Fatal(err)
	}
	if got != evidence {
		t.Fatalf("loaded evidence=%+v want %+v", got, evidence)
	}
	conflict := evidence
	conflict.Reference = "different-host-record"
	if err := reopened.SaveHostArgumentTransactionCommitEvidence(ctx, request, manifest, conflict); !errors.Is(err, ErrHostArgumentTransactionCommitEvidenceConflict) {
		t.Fatalf("conflicting immutable evidence error=%v", err)
	}
}

func TestFileCommitEvidenceStoreRejectsCorruptEnvelopeAndWrongEpoch(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "commit-evidence-store-corrupt")
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{
		newBatchMutation(1, "before", "after"),
	})
	if err != nil {
		t.Fatal(err)
	}
	evidence := HostArgumentTransactionCommitEvidence{
		DomainIdentity:       request.DomainIdentity,
		OperationID:          string(request.OperationID),
		Fingerprint:          request.Fingerprint,
		ManifestDigest:       manifest.MutationDigest,
		RecoveryFencingEpoch: 4,
		Outcome:              HostArgumentTransactionCommitOutcomeIndeterminate,
		Authority:            "host-primary",
		Reference:            "status-query/4",
	}
	store, err := OpenFileHostArgumentTransactionCommitEvidenceStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveHostArgumentTransactionCommitEvidence(ctx, request, manifest, evidence); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadHostArgumentTransactionCommitEvidence(ctx, request, manifest, 5); !errors.Is(err, ErrHostArgumentTransactionCommitEvidenceNotFound) {
		t.Fatalf("wrong epoch lookup error=%v", err)
	}
	path, err := store.path(request, 4)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)/2] ^= 0x01
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadHostArgumentTransactionCommitEvidence(ctx, request, manifest, 4); err == nil {
		t.Fatal("corrupt evidence envelope accepted")
	}
	if _, err := os.Stat(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
}

func TestLoadAndVerifyCommitEvidenceRequiresAuthorityApproval(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	request := newCoordinatorTestRequest(t, "commit-evidence-verified-load")
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{
		newBatchMutation(1, "before", "after"),
	})
	if err != nil {
		t.Fatal(err)
	}
	evidence := HostArgumentTransactionCommitEvidence{
		DomainIdentity:       request.DomainIdentity,
		OperationID:          string(request.OperationID),
		Fingerprint:          request.Fingerprint,
		ManifestDigest:       manifest.MutationDigest,
		RecoveryFencingEpoch: 6,
		Outcome:              HostArgumentTransactionCommitOutcomeNotCommitted,
		Authority:            "host-primary",
		Reference:            "query/600",
	}
	store, err := OpenFileHostArgumentTransactionCommitEvidenceStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveHostArgumentTransactionCommitEvidence(ctx, request, manifest, evidence); err != nil {
		t.Fatal(err)
	}
	authorityErr := errors.New("Host rejected evidence reference")
	verifier := commitEvidenceVerifierFunc(func(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutationBatchManifest, HostArgumentTransactionCommitEvidence) error {
		return authorityErr
	})
	if _, err := LoadAndVerifyHostArgumentTransactionCommitEvidence(ctx, store, verifier, request, manifest, 6); !errors.Is(err, authorityErr) {
		t.Fatalf("verified load error=%v; want Host authority rejection", err)
	}
}


func TestFileCommitEvidenceStoreRejectsBackingPathReplacedByFile(t *testing.T) {
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "evidence")
	request := newCoordinatorTestRequest(t, "commit-evidence-directory-replaced")
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{
		newBatchMutation(1, "before", "after"),
	})
	if err != nil {
		t.Fatal(err)
	}
	evidence := HostArgumentTransactionCommitEvidence{
		DomainIdentity: request.DomainIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		ManifestDigest: manifest.MutationDigest,
		RecoveryFencingEpoch: 11,
		Outcome: HostArgumentTransactionCommitOutcomeCommitted,
		Authority: "host-primary",
		Reference: "commit-log/1100",
	}
	store, err := OpenFileHostArgumentTransactionCommitEvidenceStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root, []byte("replacement, not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadHostArgumentTransactionCommitEvidence(ctx, request, manifest, 11); err == nil || errors.Is(err, ErrHostArgumentTransactionCommitEvidenceNotFound) {
		t.Fatalf("Load after backing path replacement error=%v; want explicit path failure", err)
	}
	if err := store.SaveHostArgumentTransactionCommitEvidence(ctx, request, manifest, evidence); err == nil || errors.Is(err, ErrHostArgumentTransactionCommitEvidenceNotFound) {
		t.Fatalf("Save after backing path replacement error=%v; want explicit path failure", err)
	}
	if info, err := os.Stat(root); err != nil || info.IsDir() {
		t.Fatalf("replacement file was unexpectedly recreated or changed: info=%v err=%v", info, err)
	}
}


func TestFileCommitEvidenceStoreReportsRemovedBackingDirectory(t *testing.T) {
	ctx := context.Background()
	root := filepath.Join(t.TempDir(), "evidence")
	request := newCoordinatorTestRequest(t, "commit-evidence-directory-removed")
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{
		newBatchMutation(1, "before", "after"),
	})
	if err != nil {
		t.Fatal(err)
	}
	evidence := HostArgumentTransactionCommitEvidence{
		DomainIdentity: request.DomainIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		ManifestDigest: manifest.MutationDigest,
		RecoveryFencingEpoch: 12,
		Outcome: HostArgumentTransactionCommitOutcomeCommitted,
		Authority: "host-primary",
		Reference: "commit-log/1200",
	}
	store, err := OpenFileHostArgumentTransactionCommitEvidenceStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadHostArgumentTransactionCommitEvidence(ctx, request, manifest, 12); err == nil || errors.Is(err, ErrHostArgumentTransactionCommitEvidenceNotFound) {
		t.Fatalf("Load after backing directory removal error=%v; want explicit filesystem failure", err)
	}
	if err := store.SaveHostArgumentTransactionCommitEvidence(ctx, request, manifest, evidence); err == nil || errors.Is(err, ErrHostArgumentTransactionCommitEvidenceNotFound) {
		t.Fatalf("Save after backing directory removal error=%v; want explicit filesystem failure", err)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("backing directory was unexpectedly recreated: stat error=%v", err)
	}
}

func TestFileCommitEvidenceStoreRejectsBackingDirectoryReplacedByDirectory(t *testing.T) {
	ctx := context.Background()
	parent := t.TempDir()
	root := filepath.Join(parent, "evidence")
	store, err := OpenFileHostArgumentTransactionCommitEvidenceStore(root)
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "commit-evidence-directory-replaced-by-directory")
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, []HostArgumentTransactionMutation{newBatchMutation(1, "before", "after")})
	if err != nil { t.Fatal(err) }
	evidence := HostArgumentTransactionCommitEvidence{
		DomainIdentity: request.DomainIdentity, OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint, ManifestDigest: manifest.MutationDigest,
		RecoveryFencingEpoch: 17, Outcome: HostArgumentTransactionCommitOutcomeCommitted,
		Authority: "host-primary", Reference: "commit-log/1700",
	}
	if err := os.RemoveAll(root); err != nil { t.Fatal(err) }
	if err := os.Mkdir(root, 0700); err != nil { t.Fatal(err) }
	const sentinel = "replacement evidence directory"
	if err := os.WriteFile(filepath.Join(root, "sentinel"), []byte(sentinel), 0600); err != nil { t.Fatal(err) }
	if _, err := store.LoadHostArgumentTransactionCommitEvidence(ctx, request, manifest, 17); err == nil || errors.Is(err, ErrHostArgumentTransactionCommitEvidenceNotFound) {
		t.Fatalf("Load accepted replacement directory: %v", err)
	}
	if err := store.SaveHostArgumentTransactionCommitEvidence(ctx, request, manifest, evidence); err == nil {
		t.Fatal("Save accepted replacement directory")
	}
	data, err := os.ReadFile(filepath.Join(root, "sentinel"))
	if err != nil || string(data) != sentinel { t.Fatalf("replacement sentinel changed: %q err=%v", data, err) }
	entries, err := os.ReadDir(root)
	if err != nil { t.Fatal(err) }
	if len(entries) != 1 || entries[0].Name() != "sentinel" { t.Fatalf("replacement entries=%v; want only sentinel", entries) }
}
