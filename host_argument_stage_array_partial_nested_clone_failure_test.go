package govba

import (
	"context"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// A failed recursive snapshot clone must keep its partial rollback obligation
// attached to the adapter. Host Close is a hard barrier until that obligation
// has been retried successfully.
type partialNestedStageArrayTransaction struct {
	*bridgeTestTransaction
	stageCalls int
	closeCalls int
}

func (tx *partialNestedStageArrayTransaction) StageArray(context.Context, HostArgumentLocation, Value, HostArrayArgumentMetadata) error {
	tx.stageCalls++
	return nil
}

func (tx *partialNestedStageArrayTransaction) Close() error {
	tx.closeCalls++
	return nil
}

func TestStageArrayPartialNestedCloneRollbackCompletesBeforeHostClose(t *testing.T) {
	owner := &partialCloneFailureOwner{}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}

	emptyNestedArray, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil {
		t.Fatalf("construct empty nested default array: %v", err)
	}
	arrayDefault := runtime.UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]runtime.Variant{
		"Nested": runtime.UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]runtime.Variant{
			"Reference": runtime.Nothing(),
			"References": emptyNestedArray,
		}),
	})
	source, err := runtime.ArrayWithBounds(bounds, arrayDefault)
	if err != nil {
		t.Fatalf("construct source array: %v", err)
	}

	element := makeNestedOwnedUDT(owner)
	if err := source.SetArrayAt([]int64{0}, element); err != nil {
		t.Fatalf("set nested UDT element: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(element); err != nil {
		t.Fatalf("close temporary nested element: %v", err)
	}

	metadataDefault := makeNestedOwnedUDT(owner)
	metadata := HostArrayArgumentMetadata{
		ElementDefault: Value{inner: metadataDefault},
		Bounds:         []ArrayBound{{Lower: 0, Upper: 0}},
	}
	tx := &partialNestedStageArrayTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	baselineRetains, baselineReleases := owner.retainCalls, owner.releases

	// The nested scalar object is retained first; retaining the nested array
	// element fails. Rollback of the first acquired lease also fails once.
	owner.failAt = owner.retainCalls + 2
	owner.releaseFailures = 1
	stageErr := adapter.StageArray(context.Background(), runtime.HostArgumentTransactionLocation{
		Identity: "sheet1!A1", Handle: &struct{}{},
	}, source, metadataToRuntimeForStageTest(metadata))
	if stageErr == nil || !strings.Contains(stageErr.Error(), "injected nested Retain failure") {
		t.Fatalf("StageArray error = %v, want injected nested Retain failure", stageErr)
	}
	if tx.stageCalls != 0 {
		t.Fatalf("Host StageArray callback calls = %d, want 0 after snapshot clone failure", tx.stageCalls)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls before cleanup retry = %d, want 0", tx.closeCalls)
	}
	if owner.retainCalls-baselineRetains != 2 || owner.releases != baselineReleases {
		t.Fatalf("Retain/Release deltas after partial clone = %d/%d, want 2/0 with one pending rollback lease", owner.retainCalls-baselineRetains, owner.releases-baselineReleases)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("adapter Close after pending clone rollback: %v", err)
	}
	if owner.releases != baselineReleases+1 {
		t.Fatalf("releases after adapter cleanup retry = %d, want %d", owner.releases, baselineReleases+1)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after cleanup retry = %d, want 1", tx.closeCalls)
	}

	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close source array: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(metadataDefault); err != nil {
		t.Fatalf("close metadata default: %v", err)
	}
	if owner.releases != baselineReleases+5 {
		t.Fatalf("final releases = %d, want %d (temporary, clone rollback, source element, and metadata leases)", owner.releases, baselineReleases+5)
	}
}
