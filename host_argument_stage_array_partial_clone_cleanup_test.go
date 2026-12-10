package govba

import (
	"context"
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type partialNestedStageTransaction struct {
	*bridgeTestTransaction
	closeCalls int
}

func (tx *partialNestedStageTransaction) StageArray(context.Context, HostArgumentLocation, Value, HostArrayArgumentMetadata) error {
	return nil
}

func (tx *partialNestedStageTransaction) Close() error {
	tx.closeCalls++
	return nil
}

func partialNestedUDT(owner *partialCloneFailureOwner) runtime.Variant {
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	nestedRefs, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil {
		panic(err)
	}
	if err := nestedRefs.SetArrayAt([]int64{0}, runtime.ObjectValue(owner)); err != nil {
		panic(err)
	}
	inner := runtime.UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]runtime.Variant{
		"Reference":  runtime.ObjectValue(owner),
		"References": nestedRefs,
	})
	if err := runtime.CloseOwnedObjectReferences(nestedRefs); err != nil {
		panic(err)
	}
	outer := runtime.UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]runtime.Variant{
		"Nested": inner,
	})
	if err := runtime.CloseOwnedObjectReferences(inner); err != nil {
		panic(err)
	}
	return outer
}

func TestStageArrayPartialNestedCloneRollbackKeepsHostTransactionOpenUntilRetry(t *testing.T) {
	owner := &partialCloneFailureOwner{
		failAt:          4, // two leaves in the source array, then two in metadata.
		releaseFailures: 1,
	}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	sourceDefault := partialNestedUDT(owner)
	source, err := runtime.ArrayWithBounds(bounds, sourceDefault)
	if err != nil {
		t.Fatal(err)
	}
	element := partialNestedUDT(owner)
	if err := source.SetArrayAt([]int64{0}, element); err != nil {
		t.Fatalf("set source element: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(element); err != nil {
		t.Fatalf("close temporary element: %v", err)
	}
	metadataDefault := partialNestedUDT(owner)
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: metadataDefault,
		Bounds:         bounds,
	}
	tx := &partialNestedStageTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}

	err = adapter.StageArray(context.Background(), runtime.HostArgumentTransactionLocation{
		Identity: "sheet1!A1",
		Handle:   &struct{}{},
	}, source, metadata)
	if err == nil {
		t.Fatal("StageArray succeeded, want injected nested Retain failure")
	}
	if !errors.Is(err, err) {
		t.Fatalf("unexpected StageArray error: %v", err)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls before cleanup retry = %d, want 0", tx.closeCalls)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("adapter Close retry: %v", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after cleanup retry = %d, want 1", tx.closeCalls)
	}
	if owner.releases != 3 {
		t.Fatalf("successful native releases after retry = %d, want 3 (two rollback/source-independent leases plus pending retry)", owner.releases)
	}

	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close source array: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(metadataDefault); err != nil {
		t.Fatalf("close metadata default: %v", err)
	}
}
