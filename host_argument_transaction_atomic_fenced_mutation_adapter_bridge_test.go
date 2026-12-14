package govba

import (
	"context"
	"errors"
	"testing"
)

func TestAtomicFencedAdapterBridgeRejectsUnfencedApply(t *testing.T) {
	request := newCoordinatorTestRequest(t, "atomic-bridge-unfenced-apply")
	mutation := newBatchMutation(1, "before", "after")
	host := newAtomicFencedHostLedgerFixture()
	host.seed(request, mutation, *mutation.ExpectedBefore)

	bridge, err := NewHostArgumentTransactionAtomicFencedMutationAdapterBridge(host)
	if err != nil {
		t.Fatal(err)
	}
	err = bridge.ApplyMutation(context.Background(), request, mutation)
	if !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("unfenced ApplyMutation error=%v, want fail-closed invalid transaction", err)
	}
	if host.effects != 0 {
		t.Fatalf("unfenced bridge caused Host effects=%d, want none", host.effects)
	}
}
