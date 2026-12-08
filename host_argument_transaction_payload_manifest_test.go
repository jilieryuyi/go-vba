package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestStageAndLoadTypedPayloadWithImmutableManifest(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	payloadStore, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(root, "payload"))
	if err != nil { t.Fatal(err) }
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifest"))
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "typed-payload-manifest-stage")
	want := validCoordinatorPayload(request)

	manifest, err := StageHostArgumentTransactionPayloadWithManifest(ctx, payloadStore, manifestStore, request, want)
	if err != nil { t.Fatal(err) }
	if err := manifest.Verify(request, want.Mutations); err != nil { t.Fatalf("new manifest does not bind payload mutations: %v", err) }

	// Reopen both stores to model a later process recovering the operation.
	reopenedPayload, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(root, "payload"))
	if err != nil { t.Fatal(err) }
	reopenedManifest, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifest"))
	if err != nil { t.Fatal(err) }
	got, gotManifest, err := LoadHostArgumentTransactionPayloadWithManifest(ctx, reopenedPayload, reopenedManifest, request)
	if err != nil { t.Fatal(err) }
	if got.AdapterIdentity != want.AdapterIdentity || len(got.Mutations) != len(want.Mutations) {
		t.Fatalf("loaded payload = %+v, want adapter %q and %d mutations", got, want.AdapterIdentity, len(want.Mutations))
	}
	if err := gotManifest.Verify(request, got.Mutations); err != nil { t.Fatalf("loaded manifest does not bind loaded payload: %v", err) }

	// Repeating staging with identical bytes is idempotent.
	if _, err := StageHostArgumentTransactionPayloadWithManifest(ctx, reopenedPayload, reopenedManifest, request, want); err != nil {
		t.Fatalf("idempotent restage: %v", err)
	}
}

func TestStageTypedPayloadRepairsCrashGapBeforeManifestPublication(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	payloadStore, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(root, "payload"))
	if err != nil { t.Fatal(err) }
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifest"))
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "typed-payload-manifest-crash-gap")
	payload := validCoordinatorPayload(request)
	encoded, err := MarshalHostArgumentTransactionPayload(request, payload)
	if err != nil { t.Fatal(err) }

	// Simulate termination after the durable payload write but before manifest
	// publication. Retrying the combined operation must finish publication.
	if err := payloadStore.Save(ctx, request, encoded); err != nil { t.Fatal(err) }
	if _, err := manifestStore.LoadBatchManifest(ctx, request); !errors.Is(err, ErrHostArgumentTransactionMutationBatchManifestNotFound) {
		t.Fatalf("manifest before retry error=%v; want not found", err)
	}
	if _, err := StageHostArgumentTransactionPayloadWithManifest(ctx, payloadStore, manifestStore, request, payload); err != nil {
		t.Fatalf("retry after payload-only crash gap: %v", err)
	}
	if _, _, err := LoadHostArgumentTransactionPayloadWithManifest(ctx, payloadStore, manifestStore, request); err != nil {
		t.Fatalf("load after crash-gap repair: %v", err)
	}
}

func TestLoadTypedPayloadWithManifestRejectsMutationSetMismatch(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	payloadStore, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(root, "payload"))
	if err != nil { t.Fatal(err) }
	manifestStore, err := OpenFileHostArgumentTransactionMutationBatchManifestStore(filepath.Join(root, "manifest"))
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "typed-payload-manifest-mismatch")
	payload := validCoordinatorPayload(request)
	encoded, err := MarshalHostArgumentTransactionPayload(request, payload)
	if err != nil { t.Fatal(err) }
	if err := payloadStore.Save(ctx, request, encoded); err != nil { t.Fatal(err) }

	changed := validCoordinatorPayload(request)
	changed.Mutations[0].Value.Data = []byte("\"tampered\"")
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, changed.Mutations)
	if err != nil { t.Fatal(err) }
	if err := manifestStore.SaveBatchManifest(ctx, request, manifest); err != nil { t.Fatal(err) }

	if _, _, err := LoadHostArgumentTransactionPayloadWithManifest(ctx, payloadStore, manifestStore, request); !errors.Is(err, ErrHostArgumentTransactionMutationBatchManifestConflict) {
		t.Fatalf("payload/manifest mismatch error=%v; want manifest conflict", err)
	}
}
