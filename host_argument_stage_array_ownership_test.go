package govba

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type nativeLeaseObservingArrayStageTransaction struct {
	*bridgeTestTransaction
	owner                 *retryScalarStageNativeOwner
	retainsDuringCallback int
	observedElement       any
	observedDefault       any
	stageErr              error
	panicCallback         bool
	closeCalls            int
}

func (tx *nativeLeaseObservingArrayStageTransaction) StageArray(_ context.Context, _ HostArgumentLocation, value Value, metadata HostArrayArgumentMetadata) error {
	tx.retainsDuringCallback = tx.owner.retains
	element, err := value.inner.ArrayAt([]int64{0})
	if err != nil {
		return err
	}
	tx.observedElement, err = element.Object()
	if err != nil {
		return err
	}
	tx.observedDefault, err = metadata.ElementDefault.inner.Object()
	if err != nil {
		return err
	}
	if tx.panicCallback {
		panic("injected array Stage panic")
	}
	return tx.stageErr
}

func (tx *nativeLeaseObservingArrayStageTransaction) Close() error {
	tx.closeCalls++
	return nil
}

func newNativeArrayStageFixture(t *testing.T, owner *retryScalarStageNativeOwner) (runtime.Variant, HostArrayArgumentMetadata, *nativeLeaseObservingArrayStageTransaction, *publicHostArgumentTransactionAdapter) {
	t.Helper()
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	array, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil {
		t.Fatal(err)
	}
	if err := array.SetArrayAt([]int64{0}, runtime.ObjectValue(owner)); err != nil {
		t.Fatal(err)
	}
	metadata := HostArrayArgumentMetadata{
		ElementDefault: Value{inner: runtime.ObjectValue(owner)},
		Bounds:         []ArrayBound{{Lower: 0, Upper: 0}},
	}
	tx := &nativeLeaseObservingArrayStageTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		owner:                 owner,
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	return array, metadata, tx, adapter
}

func TestPublicHostTransactionAdapterStageArrayUsesCallbackScopedNativeLeases(t *testing.T) {
	owner := &retryScalarStageNativeOwner{}
	source, metadata, tx, adapter := newNativeArrayStageFixture(t, owner)

	if err := adapter.StageArray(context.Background(), runtime.HostArgumentTransactionLocation{
		Identity: "sheet1!A1", Handle: &struct{}{},
	}, source, metadataToRuntimeForStageTest(metadata)); err != nil {
		t.Fatalf("StageArray: %v", err)
	}
	if tx.retainsDuringCallback != 4 {
		t.Fatalf("native retains during callback = %d, want source element/default plus two callback leases (4)", tx.retainsDuringCallback)
	}
	if tx.observedElement != owner || tx.observedDefault != owner {
		t.Fatal("StageArray callback did not preserve native object identity in both array and metadata")
	}
	if owner.releases != 2 {
		t.Fatalf("native releases after callback = %d, want two callback-scoped leases", owner.releases)
	}
	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close source array: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(metadata.ElementDefault.inner); err != nil {
		t.Fatalf("close source metadata default: %v", err)
	}
	if owner.releases != 4 {
		t.Fatalf("final native releases = %d, want 4", owner.releases)
	}
}

func TestPublicHostTransactionAdapterStageArrayRetriesBothSnapshotsBeforeHostClose(t *testing.T) {
	callbackErr := errors.New("injected array Stage callback error")
	owner := &retryScalarStageNativeOwner{failuresRemaining: 2}
	source, metadata, tx, adapter := newNativeArrayStageFixture(t, owner)
	tx.stageErr = callbackErr

	stageErr := adapter.StageArray(context.Background(), runtime.HostArgumentTransactionLocation{
		Identity: "sheet1!A1", Handle: &struct{}{},
	}, source, metadataToRuntimeForStageTest(metadata))
	if stageErr == nil || !errors.Is(stageErr, callbackErr) {
		t.Fatalf("StageArray error = %v, want callback error", stageErr)
	}
	if owner.retains != 4 || owner.releases != 0 {
		t.Fatalf("native retain/release after callback = %d/%d, want 4/0 after two injected failures", owner.retains, owner.releases)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls before cleanup retry = %d, want 0", tx.closeCalls)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("Close after pending StageArray cleanup: %v", err)
	}
	if owner.releases != 2 || tx.closeCalls != 1 {
		t.Fatalf("after cleanup retry releases/Host Close = %d/%d, want 2/1", owner.releases, tx.closeCalls)
	}
	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close source array: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(metadata.ElementDefault.inner); err != nil {
		t.Fatalf("close source metadata default: %v", err)
	}
	if owner.releases != 4 {
		t.Fatalf("final native releases = %d, want 4", owner.releases)
	}
}

func TestPublicHostTransactionAdapterStageArrayReleasesSnapshotsAfterCallbackPanic(t *testing.T) {
	owner := &retryScalarStageNativeOwner{}
	source, metadata, tx, adapter := newNativeArrayStageFixture(t, owner)
	tx.panicCallback = true

	err := adapter.StageArray(context.Background(), runtime.HostArgumentTransactionLocation{
		Identity: "sheet1!A1", Handle: &struct{}{},
	}, source, metadataToRuntimeForStageTest(metadata))
	if err == nil || !strings.Contains(err.Error(), "injected array Stage panic") {
		t.Fatalf("StageArray error = %v, want callback panic", err)
	}
	if owner.retains != 4 || owner.releases != 2 {
		t.Fatalf("native retain/release after panic = %d/%d, want 4/2", owner.retains, owner.releases)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("Close after callback panic: %v", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls = %d, want 1", tx.closeCalls)
	}
	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close source array: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(metadata.ElementDefault.inner); err != nil {
		t.Fatalf("close source metadata default: %v", err)
	}
	if owner.releases != 4 {
		t.Fatalf("final native releases = %d, want 4", owner.releases)
	}
}

func metadataToRuntimeForStageTest(metadata HostArrayArgumentMetadata) runtime.ArrayArgumentMetadata {
	return runtime.ArrayArgumentMetadata{
		ElementDefault: metadata.ElementDefault.inner,
		Bounds:         []runtime.ArrayBound{{Lower: 0, Upper: 0}},
	}
}
