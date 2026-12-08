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
