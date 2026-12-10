package govba

import (
    "context"
    "errors"
    "testing"
)

type atomicMutationObserveSpy struct {
    observeCalls int
}

func (s *atomicMutationObserveSpy) ObserveMutation(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation) (HostArgumentTransactionStateCondition, error) {
    s.observeCalls++
    return HostArgumentTransactionStateCondition{}, nil
}

func (s *atomicMutationObserveSpy) ApplyMutationAtomically(context.Context, HostArgumentTransactionOperationRequest, HostArgumentTransactionMutation, string, HostArgumentTransactionMutationFence) error {
    return nil
}

func TestAtomicMutationAdapterObserveRejectsInvalidInputsBeforeStore(t *testing.T) {
    request := newCoordinatorTestRequest(t, "atomic-adapter-observe-validation")
    mutation := newBatchMutation(1, "before", "after")
    store := &atomicMutationObserveSpy{}
    adapter, err := NewHostArgumentTransactionAtomicMutationAdapter(store)
    if err != nil {
        t.Fatal(err)
    }

    if _, err := adapter.ObserveMutation(nil, request, mutation); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
        t.Fatalf("nil context error=%v; want invalid transaction", err)
    }

    canceled, cancel := context.WithCancel(context.Background())
    cancel()
    if _, err := adapter.ObserveMutation(canceled, request, mutation); !errors.Is(err, context.Canceled) {
        t.Fatalf("canceled context error=%v; want context canceled", err)
    }

    invalidRequest := request
    invalidRequest.OperationID = ""
    if _, err := adapter.ObserveMutation(context.Background(), invalidRequest, mutation); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
        t.Fatalf("invalid request error=%v; want invalid transaction", err)
    }

    invalidMutation := mutation
    invalidMutation.ExpectedBefore = nil
    if _, err := adapter.ObserveMutation(context.Background(), request, invalidMutation); !errors.Is(err, ErrHostArgumentTransactionPayloadInvalid) {
        t.Fatalf("invalid mutation error=%v; want invalid payload", err)
    }

    if store.observeCalls != 0 {
        t.Fatalf("Host ObserveMutation calls=%d; invalid requests must not reach the store", store.observeCalls)
    }

    if _, err := adapter.ObserveMutation(context.Background(), request, mutation); err != nil {
        t.Fatalf("valid observation: %v", err)
    }
    if store.observeCalls != 1 {
        t.Fatalf("Host ObserveMutation calls=%d; want exactly one valid call", store.observeCalls)
    }
}
