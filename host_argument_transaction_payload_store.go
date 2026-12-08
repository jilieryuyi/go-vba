package govba

import (
	"context"
	"fmt"
)

// SaveHostArgumentTransactionPayload validates and persists a structured
// payload through any staging-store implementation.
func SaveHostArgumentTransactionPayload(
	ctx context.Context,
	store HostArgumentTransactionStagingStore,
	request HostArgumentTransactionOperationRequest,
	payload HostArgumentTransactionPayload,
) error {
	if isNilInterface(store) { return fmt.Errorf("%w: staging store is required", ErrInvalidHostArgumentTransaction) }
	data, err := MarshalHostArgumentTransactionPayload(request, payload)
	if err != nil { return err }
	return store.Save(ctx, request, data)
}

// LoadHostArgumentTransactionPayload loads and strictly decodes a structured
// payload. It verifies both the store envelope and the payload's own request
// identity and schema.
func LoadHostArgumentTransactionPayload(
	ctx context.Context,
	store HostArgumentTransactionStagingStore,
	request HostArgumentTransactionOperationRequest,
) (HostArgumentTransactionPayload, error) {
	if isNilInterface(store) { return HostArgumentTransactionPayload{}, fmt.Errorf("%w: staging store is required", ErrInvalidHostArgumentTransaction) }
	data, err := store.Load(ctx, request)
	if err != nil { return HostArgumentTransactionPayload{}, err }
	return UnmarshalHostArgumentTransactionPayload(request, data)
}


// StageHostArgumentTransactionPayloadWithManifest persists a validated
// structured payload and its immutable mutation-set manifest. The payload is
// published first: if the process stops before manifest publication, retrying
// the same call is idempotent, while a different payload is rejected by the
// staging store. A manifest is never published before its replayable payload.
func StageHostArgumentTransactionPayloadWithManifest(
	ctx context.Context,
	payloadStore HostArgumentTransactionStagingStore,
	manifestStore HostArgumentTransactionMutationBatchManifestStore,
	request HostArgumentTransactionOperationRequest,
	payload HostArgumentTransactionPayload,
) (HostArgumentTransactionMutationBatchManifest, error) {
	if ctx == nil || isNilInterface(payloadStore) || isNilInterface(manifestStore) {
		return HostArgumentTransactionMutationBatchManifest{}, fmt.Errorf("%w: context, payload store, and manifest store are required", ErrInvalidHostArgumentTransaction)
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionMutationBatchManifest{}, err
	}
	encoded, err := MarshalHostArgumentTransactionPayload(request, payload)
	if err != nil {
		return HostArgumentTransactionMutationBatchManifest{}, err
	}
	manifest, err := NewHostArgumentTransactionMutationBatchManifest(request, payload.Mutations)
	if err != nil {
		return HostArgumentTransactionMutationBatchManifest{}, err
	}
	if err := payloadStore.Save(ctx, request, encoded); err != nil {
		return HostArgumentTransactionMutationBatchManifest{}, err
	}
	if err := ctx.Err(); err != nil {
		return HostArgumentTransactionMutationBatchManifest{}, err
	}
	if err := manifestStore.SaveBatchManifest(ctx, request, manifest); err != nil {
		return HostArgumentTransactionMutationBatchManifest{}, err
	}
	return manifest, nil
}

// LoadHostArgumentTransactionPayloadWithManifest loads the durable payload and
// its immutable manifest, then verifies the exact ordered mutation set before
// returning either to a recovery adapter. It never executes or publishes Host
// mutations.
func LoadHostArgumentTransactionPayloadWithManifest(
	ctx context.Context,
	payloadStore HostArgumentTransactionStagingStore,
	manifestStore HostArgumentTransactionMutationBatchManifestStore,
	request HostArgumentTransactionOperationRequest,
) (HostArgumentTransactionPayload, HostArgumentTransactionMutationBatchManifest, error) {
	if ctx == nil || isNilInterface(payloadStore) || isNilInterface(manifestStore) {
		return HostArgumentTransactionPayload{}, HostArgumentTransactionMutationBatchManifest{}, fmt.Errorf("%w: context, payload store, and manifest store are required", ErrInvalidHostArgumentTransaction)
	}
	payload, err := LoadHostArgumentTransactionPayload(ctx, payloadStore, request)
	if err != nil {
		return HostArgumentTransactionPayload{}, HostArgumentTransactionMutationBatchManifest{}, err
	}
	manifest, err := manifestStore.LoadBatchManifest(ctx, request)
	if err != nil {
		return HostArgumentTransactionPayload{}, HostArgumentTransactionMutationBatchManifest{}, err
	}
	if err := manifest.Verify(request, payload.Mutations); err != nil {
		return HostArgumentTransactionPayload{}, HostArgumentTransactionMutationBatchManifest{}, err
	}
	return payload, manifest, nil
}
