package govba

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestStagingRecoveryPublisherLoadsPayloadAndDelegatesHostApply(t *testing.T) {
	request := newCoordinatorTestRequest(t, "staging-recovery-publisher")
	store, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(t.TempDir(), "staging"))
	if err != nil {
		t.Fatal(err)
	}
	wantPayload := []byte("host-adapter-payload-v1")
	if err := store.Save(context.Background(), request, wantPayload); err != nil {
		t.Fatal(err)
	}

	applyCalls := 0
	publisher, err := NewHostArgumentTransactionStagingRecoveryPublisher(
		store,
		func(_ context.Context, got HostArgumentTransactionOperationRequest, payload []byte) (string, error) {
			applyCalls++
			if got.DomainIdentity != request.DomainIdentity ||
				got.OperationID != request.OperationID ||
				got.Fingerprint != request.Fingerprint {
				t.Fatalf("apply request identity = (%q, %q, %q), want (%q, %q, %q)",
					got.DomainIdentity, got.OperationID, got.Fingerprint,
					request.DomainIdentity, request.OperationID, request.Fingerprint)
			}
			if string(payload) != string(wantPayload) {
				t.Fatalf("apply payload = %q, want %q", payload, wantPayload)
			}
			// The Host adapter's durable idempotency journal owns this token.
			return "host-receipt-token", nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	token, err := publisher(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if token != "host-receipt-token" || applyCalls != 1 {
		t.Fatalf("token=%q apply calls=%d; want receipt token and one apply", token, applyCalls)
	}

	// Each invocation reloads from the durable store instead of retaining the
	// first payload in the returned closure.
	token, err = publisher(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if token != "host-receipt-token" || applyCalls != 2 {
		t.Fatalf("second token=%q apply calls=%d; want receipt token and second delegated call", token, applyCalls)
	}
}

func TestStagingRecoveryPublisherPropagatesLoadAndConfigurationErrors(t *testing.T) {
	request := newCoordinatorTestRequest(t, "staging-recovery-publisher-missing")
	store, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(t.TempDir(), "staging"))
	if err != nil {
		t.Fatal(err)
	}
	publisher, err := NewHostArgumentTransactionStagingRecoveryPublisher(
		store,
		func(context.Context, HostArgumentTransactionOperationRequest, []byte) (string, error) {
			t.Fatal("Host apply must not run when staged payload is missing")
			return "", nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = publisher(context.Background(), request)
	if !errors.Is(err, ErrHostArgumentTransactionStagingNotFound) {
		t.Fatalf("publisher error = %v, want staging not found", err)
	}

	if _, err := NewHostArgumentTransactionStagingRecoveryPublisher(nil, func(context.Context, HostArgumentTransactionOperationRequest, []byte) (string, error) {
		return "unused", nil
	}); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("nil store error = %v, want invalid transaction", err)
	}
	if _, err := NewHostArgumentTransactionStagingRecoveryPublisher(store, nil); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("nil apply error = %v, want invalid transaction", err)
	}
}
