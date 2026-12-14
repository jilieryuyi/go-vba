package govba

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

type nestedUDTArrayStageTransaction struct {
	*bridgeTestTransaction
	owner                 *retryScalarStageNativeOwner
	retainsDuringCallback int
	arrayObject           any
	defaultObject         any
	arrayNestedObject     any
	defaultNestedObject   any
}

func nestedUDTObject(value runtime.Variant) (any, error) {
	inner, err := value.Field("Nested")
	if err != nil {
		return nil, err
	}
	ref, err := inner.Field("Reference")
	if err != nil {
		return nil, err
	}
	return ref.Object()
}

func nestedUDTArrayObject(value runtime.Variant) (any, error) {
	inner, err := value.Field("Nested")
	if err != nil {
		return nil, err
	}
	refs, err := inner.Field("References")
	if err != nil {
		return nil, err
	}
	element, err := refs.ArrayAt([]int64{0})
	if err != nil {
		return nil, err
	}
	return element.Object()
}

func (tx *nestedUDTArrayStageTransaction) StageArray(_ context.Context, _ HostArgumentLocation, value Value, metadata HostArrayArgumentMetadata) error {
	tx.retainsDuringCallback = tx.owner.retains
	element, err := value.inner.ArrayAt([]int64{0})
	if err != nil {
		return err
	}
	tx.arrayObject, err = nestedUDTObject(element)
	if err != nil {
		return err
	}
	tx.arrayNestedObject, err = nestedUDTArrayObject(element)
	if err != nil {
		return err
	}
	tx.defaultObject, err = nestedUDTObject(metadata.ElementDefault.inner)
	if err != nil {
		return err
	}
	tx.defaultNestedObject, err = nestedUDTArrayObject(metadata.ElementDefault.inner)
	return err
}

func makeNestedOwnedUDT(owner runtime.Object) runtime.Variant {
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	arrayDefault, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil {
		panic(err)
	}
	innerTemplate := runtime.UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]runtime.Variant{
		"Reference":  runtime.Nothing(),
		"References": arrayDefault,
	})
	innerValue := runtime.UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]runtime.Variant{
		"Reference":  runtime.Nothing(),
		"References": arrayDefault,
	})
	if err := innerValue.SetField("Reference", runtime.ObjectValue(owner)); err != nil {
		panic(err)
	}
	nestedArray, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil {
		panic(err)
	}
	if err := nestedArray.SetArrayAt([]int64{0}, runtime.ObjectValue(owner)); err != nil {
		panic(err)
	}
	if err := innerValue.SetField("References", nestedArray); err != nil {
		panic(err)
	}
	if err := runtime.CloseOwnedObjectReferences(nestedArray); err != nil {
		panic(err)
	}
	outerValue := runtime.UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]runtime.Variant{
		"Nested": innerTemplate,
	})
	if err := outerValue.SetField("Nested", innerValue); err != nil {
		panic(err)
	}
	if err := runtime.CloseOwnedObjectReferences(innerValue); err != nil {
		panic(err)
	}
	if err := runtime.CloseOwnedObjectReferences(arrayDefault); err != nil {
		panic(err)
	}
	return outerValue
}

func TestPublicHostTransactionAdapterStageArrayRetainsNestedUDTObjectGraph(t *testing.T) {
	owner := &retryScalarStageNativeOwner{}
	arrayDefault := runtime.UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]runtime.Variant{
		"Nested": runtime.UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]runtime.Variant{
			"Reference": runtime.Nothing(),
			"References": func() runtime.Variant {
				value, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
				if err != nil {
					t.Fatal(err)
				}
				return value
			}(),
		}),
	})
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, arrayDefault)
	if err != nil {
		t.Fatal(err)
	}
	element := makeNestedOwnedUDT(owner)
	if err := source.SetArrayAt([]int64{0}, element); err != nil {
		t.Fatalf("set nested UDT element: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(element); err != nil {
		t.Fatalf("close temporary nested UDT element: %v", err)
	}
	metadataDefault := makeNestedOwnedUDT(owner)
	metadata := HostArrayArgumentMetadata{
		ElementDefault: Value{inner: metadataDefault},
		Bounds:         []ArrayBound{{Lower: 0, Upper: 0}},
	}
	tx := &nestedUDTArrayStageTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		owner:                 owner,
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}

	if err := adapter.StageArray(context.Background(), runtime.HostArgumentTransactionLocation{
		Identity: "sheet1!A1", Handle: &struct{}{},
	}, source, metadataToRuntimeForStageTest(metadata)); err != nil {
		t.Fatalf("StageArray nested UDT: %v", err)
	}
	if tx.retainsDuringCallback != 8 {
		t.Fatalf("native retains during callback = %d, want source plus callback leases for two object edges in both array/default graphs (8)", tx.retainsDuringCallback)
	}
	if tx.arrayObject != owner || tx.defaultObject != owner || tx.arrayNestedObject != owner || tx.defaultNestedObject != owner {
		t.Fatal("nested UDT/object-array clone did not preserve native object identity at every depth")
	}
	if owner.releases != 4 {
		t.Fatalf("native releases after StageArray = %d, want four callback-scoped nested leases", owner.releases)
	}
	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close source array: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(metadataDefault); err != nil {
		t.Fatalf("close metadata UDT default: %v", err)
	}
	if owner.releases != 8 {
		t.Fatalf("final native releases = %d, want 8", owner.releases)
	}
}

type partialCloneFailureOwner struct {
	retainCalls     int
	failAt          int
	releaseFailures int
	releasePanics   int
	releases        int
}

type partialCloneFailureLease struct {
	owner  *partialCloneFailureOwner
	closed bool
}

func (owner *partialCloneFailureOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	owner.retainCalls++
	if owner.failAt > 0 && owner.retainCalls == owner.failAt {
		return nil, errors.New("injected nested Retain failure")
	}
	return &partialCloneFailureLease{owner: owner}, nil
}

func (lease *partialCloneFailureLease) Close() error {
	if lease.closed {
		return nil
	}
	if lease.owner.releasePanics > 0 {
		lease.owner.releasePanics--
		panic("injected rollback Release panic")
	}
	if lease.owner.releaseFailures > 0 {
		lease.owner.releaseFailures--
		return errors.New("injected rollback Release failure")
	}
	lease.closed = true
	lease.owner.releases++
	return nil
}

type persistentNestedUDTArrayHostTransaction struct {
	*bridgeTestTransaction
	owner *retryScalarStageNativeOwner
	storedArray runtime.Variant
	storedDefault runtime.Variant
	closeCalls int
}

func (tx *persistentNestedUDTArrayHostTransaction) StageArray(_ context.Context, _ HostArgumentLocation, value Value, metadata HostArrayArgumentMetadata) error {
	arrayClone, err := runtime.CloneOwnedObjectReferences(value.inner)
	if err != nil { return err }
	defaultClone, err := runtime.CloneOwnedObjectReferences(metadata.ElementDefault.inner)
	if err != nil {
		_ = runtime.CloseOwnedObjectReferences(arrayClone)
		return err
	}
	tx.storedArray = arrayClone
	tx.storedDefault = defaultClone
	return nil
}

func (tx *persistentNestedUDTArrayHostTransaction) Close() error {
	tx.closeCalls++
	return nil
}

func TestStageArrayHostOwnedNestedUDTGraphOutlivesCallbackLeases(t *testing.T) {
	owner := &retryScalarStageNativeOwner{}
	arrayDefault := runtime.UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]runtime.Variant{
		"Nested": runtime.UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]runtime.Variant{
			"Reference": runtime.Nothing(),
			"References": func() runtime.Variant {
				v, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
				if err != nil { t.Fatal(err) }
				return v
			}(),
		}),
	})
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, arrayDefault)
	if err != nil { t.Fatal(err) }
	element := makeNestedOwnedUDT(owner)
	if err := source.SetArrayAt([]int64{0}, element); err != nil { t.Fatalf("set nested UDT element: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(element); err != nil { t.Fatalf("close temporary element: %v", err) }
	metadataDefault := makeNestedOwnedUDT(owner)
	metadata := HostArrayArgumentMetadata{ElementDefault: Value{inner: metadataDefault}, Bounds: []ArrayBound{{Lower: 0, Upper: 0}}}
	tx := &persistentNestedUDTArrayHostTransaction{bridgeTestTransaction: &bridgeTestTransaction{}, owner: owner}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	if err := adapter.StageArray(context.Background(), runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}, source, metadataToRuntimeForStageTest(metadata)); err != nil {
		t.Fatalf("StageArray: %v", err)
	}
	if owner.retains != 12 || owner.releases != 4 {
		t.Fatalf("after StageArray retain/release = %d/%d, want 12/4 (source, callback, and persistent Host leases)", owner.retains, owner.releases)
	}
	if err := adapter.Close(); err != nil { t.Fatalf("adapter Close: %v", err) }
	if tx.closeCalls != 1 { t.Fatalf("Host Close calls = %d, want 1", tx.closeCalls) }
	if owner.releases != 4 { t.Fatalf("adapter Close released Host-owned leases: releases = %d, want 4", owner.releases) }
	arrayElement, err := tx.storedArray.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	arrayObject, err := nestedUDTObject(arrayElement)
	if err != nil { t.Fatal(err) }
	arrayNestedObject, err := nestedUDTArrayObject(arrayElement)
	if err != nil { t.Fatal(err) }
	defaultObject, err := nestedUDTObject(tx.storedDefault)
	if err != nil { t.Fatal(err) }
	defaultNestedObject, err := nestedUDTArrayObject(tx.storedDefault)
	if err != nil { t.Fatal(err) }
	if arrayObject != owner || arrayNestedObject != owner || defaultObject != owner || defaultNestedObject != owner {
		t.Fatal("Host-owned nested UDT graph lost native object identity after adapter Close")
	}
	if err := runtime.CloseOwnedObjectReferences(tx.storedArray); err != nil { t.Fatalf("release Host-owned array: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(tx.storedDefault); err != nil { t.Fatalf("release Host-owned metadata default: %v", err) }
	if owner.releases != 8 { t.Fatalf("releases after Host-owned graph cleanup = %d, want 8", owner.releases) }
	if err := runtime.CloseOwnedObjectReferences(source); err != nil { t.Fatalf("close source array: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(metadataDefault); err != nil { t.Fatalf("close source metadata default: %v", err) }
	if owner.releases != 12 { t.Fatalf("final native releases = %d, want 12", owner.releases) }
}

type commitFailureNestedArrayHostTransaction struct {
	*bridgeTestTransaction
	commitErr error
	storedArray runtime.Variant
	storedDefault runtime.Variant
	closeCalls int
}

func (tx *commitFailureNestedArrayHostTransaction) StageArray(_ context.Context, _ HostArgumentLocation, value Value, metadata HostArrayArgumentMetadata) error {
	arrayCopy, err := runtime.CloneOwnedObjectReferences(value.inner)
	if err != nil { return err }
	defaultCopy, err := runtime.CloneOwnedObjectReferences(metadata.ElementDefault.inner)
	if err != nil {
		_ = runtime.CloseOwnedObjectReferences(arrayCopy)
		return err
	}
	tx.storedArray, tx.storedDefault = arrayCopy, defaultCopy
	return nil
}

func (tx *commitFailureNestedArrayHostTransaction) Commit(context.Context) error { return tx.commitErr }

func (tx *commitFailureNestedArrayHostTransaction) Close() error {
	tx.closeCalls++
	if tx.storedArray.Kind() != runtime.NothingKind {
		if err := runtime.CloseOwnedObjectReferences(tx.storedArray); err != nil { return err }
		tx.storedArray = runtime.Nothing()
	}
	if tx.storedDefault.Kind() != runtime.NothingKind {
		if err := runtime.CloseOwnedObjectReferences(tx.storedDefault); err != nil { return err }
		tx.storedDefault = runtime.Nothing()
	}
	return nil
}

func TestStageArrayCommitFailureRetriesHostOwnedNestedGraphReleaseBeforeCloseCompletes(t *testing.T) {
	commitErr := errors.New("injected definitive Host Commit failure")
	owner := &retryScalarStageNativeOwner{}
	arrayDefault := runtime.UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]runtime.Variant{
		"Nested": runtime.UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]runtime.Variant{
			"Reference": runtime.Nothing(),
			"References": func() runtime.Variant {
				v, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
				if err != nil { t.Fatal(err) }
				return v
			}(),
		}),
	})
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, arrayDefault)
	if err != nil { t.Fatal(err) }
	element := makeNestedOwnedUDT(owner)
	if err := source.SetArrayAt([]int64{0}, element); err != nil { t.Fatalf("set nested UDT element: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(element); err != nil { t.Fatalf("close temporary element: %v", err) }
	metadataDefault := makeNestedOwnedUDT(owner)
	metadata := runtime.ArrayArgumentMetadata{ElementDefault: metadataDefault, Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}}
	tx := &commitFailureNestedArrayHostTransaction{bridgeTestTransaction: &bridgeTestTransaction{}, commitErr: commitErr}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	if err := adapter.StageArray(context.Background(), location, source, metadata); err != nil { t.Fatalf("StageArray: %v", err) }
	if owner.retains != 12 || owner.releases != 4 { t.Fatalf("after StageArray retain/release = %d/%d, want 12/4", owner.retains, owner.releases) }
	if err := adapter.Commit(context.Background()); !errors.Is(err, commitErr) { t.Fatalf("Commit error = %v, want injected error", err) }
	// Inject the failure only after the callback has completed: this fault belongs
	// to the Host's persistent staged graph, not the adapter's callback snapshot.
	owner.failuresRemaining = 1
	firstCloseErr := adapter.Close()
	if firstCloseErr == nil || !strings.Contains(firstCloseErr.Error(), "injected native lease release failure") {
		t.Fatalf("first Close error = %v, want retryable Host-owned Release failure", firstCloseErr)
	}
	if tx.closeCalls != 1 { t.Fatalf("Host Close attempts after first failure = %d, want 1", tx.closeCalls) }
	if owner.releases >= 12 { t.Fatalf("all native leases released despite injected failure: releases=%d", owner.releases) }
	if err := adapter.Close(); err != nil { t.Fatalf("retry adapter/Host Close: %v", err) }
	if tx.closeCalls != 2 { t.Fatalf("Host Close attempts after retry = %d, want 2", tx.closeCalls) }
	if owner.releases != 8 { t.Fatalf("releases after Host-owned graph retry = %d, want 8", owner.releases) }
	if err := adapter.Close(); err != nil { t.Fatalf("idempotent Close after success: %v", err) }
	if tx.closeCalls != 2 { t.Fatalf("Host Close attempts after idempotent Close = %d, want 2", tx.closeCalls) }
	if err := runtime.CloseOwnedObjectReferences(source); err != nil { t.Fatalf("close source array: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(metadataDefault); err != nil { t.Fatalf("close source metadata default: %v", err) }
	if owner.releases != 12 { t.Fatalf("final native releases = %d, want 12", owner.releases) }
}

func TestCloneOwnedObjectReferencesPreservesPartialNestedRollbackCleanup(t *testing.T) {
	owner := &partialCloneFailureOwner{}
	source := runtime.UserDefinedValueWithIdentity("NestedRecord", "module.NestedRecord", map[string]runtime.Variant{
		"AReference": runtime.ObjectValue(owner),
		"BReference": runtime.ObjectValue(owner),
	})
	if owner.retainCalls != 0 {
		t.Fatalf("source construction Retain calls = %d, want 0 (ObjectValue is non-owning)", owner.retainCalls)
	}

	// The clone acquires AReference, then fails while acquiring BReference.
	// Its reverse-order rollback also fails once, so the pending lease must
	// remain reachable through the returned error for an explicit retry.
	owner.failAt = owner.retainCalls + 2
	owner.releaseFailures = 1
	_, cloneErr := runtime.CloneOwnedObjectReferences(source)
	if cloneErr == nil || !strings.Contains(cloneErr.Error(), "injected nested Retain failure") {
		t.Fatalf("clone error = %v, want nested Retain failure", cloneErr)
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error %v does not expose PendingObjectReferenceCleanup", cloneErr)
	}
	if got, retrying, complete := pending.Status(); got != 1 || retrying || complete {
		t.Fatalf("pending cleanup status = (%d, %v, %v), want (1, false, false)", got, retrying, complete)
	}
	if owner.releases != 0 {
		t.Fatalf("releases after failed rollback = %d, want 0", owner.releases)
	}

	if err := pending.Retry(); err != nil {
		t.Fatalf("retry partial clone rollback: %v", err)
	}
	if got, retrying, complete := pending.Status(); got != 0 || retrying || !complete {
		t.Fatalf("pending cleanup status after retry = (%d, %v, %v), want (0, false, true)", got, retrying, complete)
	}
	if owner.releases != 1 {
		t.Fatalf("releases after rollback retry = %d, want 1", owner.releases)
	}

	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close source nested UDT: %v", err)
	}
	if owner.releases != 1 {
		t.Fatalf("final releases = %d, want 1 (the rolled-back clone lease only)", owner.releases)
	}
}


func TestOwnerTokenWaitsForPendingRecursiveCloneRollbackCleanup(t *testing.T) {
	owner := &partialCloneFailureOwner{
		failAt: 2,
		releaseFailures: 1,
	}
	source := runtime.UserDefinedValueWithIdentity("NestedRecord", "module.NestedRecord", map[string]runtime.Variant{
		"AReference": runtime.ObjectValue(owner),
		"BReference": runtime.ObjectValue(owner),
	})
	token := runtime.NewObjectReferenceOwnerToken()

	_, cloneErr := runtime.CloneOwnedObjectReferencesFor(source, token)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferencesFor succeeded, want injected second Retain failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) {
		t.Fatalf("clone error %v does not expose pending cleanup", cloneErr)
	}
	if closed, outstanding := token.Status(); closed || outstanding != 1 {
		t.Fatalf("owner token before shutdown = (closed=%v, outstanding=%d), want (false, 1)", closed, outstanding)
	}

	if outstanding := token.CloseAdmission(); outstanding != 1 {
		t.Fatalf("CloseAdmission outstanding = %d, want 1", outstanding)
	}
	select {
	case <-token.Done():
		t.Fatal("owner token Done closed while rollback cleanup remained pending")
	default:
	}

	if handles, references := token.PendingCleanupStatus(); handles != 1 || references != 1 {
		t.Fatalf("registered pending cleanup = (%d handles, %d references), want (1, 1)", handles, references)
	}
	if err := token.RetryPendingCleanups(); err != nil {
		t.Fatalf("owner retry pending clone cleanup: %v", err)
	}
	if handles, references := token.PendingCleanupStatus(); handles != 0 || references != 0 {
		t.Fatalf("registered pending cleanup after retry = (%d handles, %d references), want (0, 0)", handles, references)
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("owner token Done did not close after owner-managed cleanup completed")
	}
	if closed, outstanding := token.Status(); !closed || outstanding != 0 {
		t.Fatalf("owner token after cleanup = (closed=%v, outstanding=%d), want (true, 0)", closed, outstanding)
	}
	if owner.releases != 1 {
		t.Fatalf("underlying clone lease releases = %d, want 1", owner.releases)
	}
}

type blockingHostCloseTransaction struct {
	*bridgeTestTransaction
	entered chan struct{}
	release chan struct{}
	closeCalls int
	once sync.Once
}

func (tx *blockingHostCloseTransaction) Close() error {
	tx.closeCalls++
	tx.once.Do(func() { close(tx.entered) })
	<-tx.release
	return nil
}

func TestPublicHostTransactionAdapterRejectsConcurrentCloseAndPreservesIdempotence(t *testing.T) {
	tx := &blockingHostCloseTransaction{bridgeTestTransaction: &bridgeTestTransaction{}, entered: make(chan struct{}), release: make(chan struct{})}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	firstClose := make(chan error, 1)
	go func() { firstClose <- adapter.Close() }()
	<-tx.entered
	concurrentErr := adapter.Close()
	close(tx.release)
	firstErr := <-firstClose
	if !errors.Is(concurrentErr, ErrInvalidHostArgumentTransaction) { t.Fatalf("concurrent Close error = %v, want ErrInvalidHostArgumentTransaction", concurrentErr) }
	if tx.closeCalls != 1 { t.Fatalf("Host Close calls while first Close is blocked = %d, want 1", tx.closeCalls) }
	if firstErr != nil { t.Fatalf("first Close: %v", firstErr) }
	if err := adapter.Close(); err != nil { t.Fatalf("idempotent Close: %v", err) }
	if tx.closeCalls != 1 { t.Fatalf("Host Close calls after idempotent Close = %d, want 1", tx.closeCalls) }
}

type blockingArrayStageTransaction struct {
	*nativeLeaseObservingArrayStageTransaction
	entered chan struct{}
	release chan struct{}
	stageOnce sync.Once
}

func (tx *blockingArrayStageTransaction) StageArray(ctx context.Context, location HostArgumentLocation, value Value, metadata HostArrayArgumentMetadata) error {
	tx.stageOnce.Do(func() { close(tx.entered) })
	<-tx.release
	return tx.nativeLeaseObservingArrayStageTransaction.StageArray(ctx, location, value, metadata)
}

func TestPublicHostTransactionAdapterCloseWaitsForActiveStageArray(t *testing.T) {
	owner := &retryScalarStageNativeOwner{}
	source, metadata, baseTx, _ := newNativeArrayStageFixture(t, owner)
	tx := &blockingArrayStageTransaction{nativeLeaseObservingArrayStageTransaction: baseTx, entered: make(chan struct{}), release: make(chan struct{})}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	stageDone := make(chan error, 1)
	go func() { stageDone <- adapter.StageArray(context.Background(), location, source, metadataToRuntimeForStageTest(metadata)) }()
	<-tx.entered
	closeDone := make(chan error, 1)
	go func() { closeDone <- adapter.Close() }()
	deadline := time.Now().Add(time.Second)
	for {
		adapter.mu.Lock()
		requested, active := adapter.closeRequested, adapter.activeOperations
		adapter.mu.Unlock()
		if requested {
			if active != 1 { t.Fatalf("active operations after Close request = %d, want 1", active) }
			break
		}
		if time.Now().After(deadline) { t.Fatal("Close did not publish its close request") }
		time.Sleep(time.Millisecond)
	}
	select {
	case err := <-closeDone:
		t.Fatalf("Close returned while StageArray callback was active: %v", err)
	case <-time.After(25 * time.Millisecond):
	}
	if tx.closeCalls != 0 { t.Fatalf("Host Close calls before StageArray exits = %d, want 0", tx.closeCalls) }
	close(tx.release)
	if err := <-stageDone; err != nil { t.Fatalf("StageArray: %v", err) }
	if err := <-closeDone; err != nil { t.Fatalf("Close after StageArray: %v", err) }
	if tx.closeCalls != 1 { t.Fatalf("Host Close calls after StageArray exits = %d, want 1", tx.closeCalls) }
	if err := runtime.CloseOwnedObjectReferences(source); err != nil { t.Fatalf("close source array: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(metadata.ElementDefault.inner); err != nil { t.Fatalf("close source metadata default: %v", err) }
	if owner.releases != 4 { t.Fatalf("final native releases = %d, want 4", owner.releases) }
}

type reentrantStageCleanupOwner struct {
	adapter *publicHostArgumentTransactionAdapter
	pending runtime.Variant
	registered bool
}

type reentrantStageCleanupLease struct {
	owner *reentrantStageCleanupOwner
	closed bool
}

func (owner *reentrantStageCleanupOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &reentrantStageCleanupLease{owner: owner}, nil
}

func (lease *reentrantStageCleanupLease) Close() error {
	if lease.closed { return nil }
	lease.closed = true
	if !lease.owner.registered {
		lease.owner.registered = true
		lease.owner.adapter.retainPendingStageCleanup(lease.owner.pending)
	}
	return nil
}

func TestPublicHostTransactionAdapterCloseDefersReentrantCleanupUntilNextPass(t *testing.T) {
	tx := &retryScalarStageCleanupTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	pendingSnapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(&retryScalarStageNativeOwner{}))
	if err != nil { t.Fatalf("clone reentrant pending snapshot: %v", err) }
	owner := &reentrantStageCleanupOwner{adapter: adapter, pending: pendingSnapshot}
	firstSnapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
	if err != nil { t.Fatalf("clone first cleanup snapshot: %v", err) }
	adapter.retainPendingStageCleanup(firstSnapshot)

	firstErr := adapter.Close()
	if firstErr == nil || !strings.Contains(firstErr.Error(), "cleanup registered during Close") { t.Fatalf("first Close error = %v, want reentrant cleanup barrier error", firstErr) }
	if tx.closeCalls != 0 { t.Fatalf("Host Close calls after first cleanup pass = %d, want 0", tx.closeCalls) }
	adapter.mu.Lock()
	pending := len(adapter.pendingStageCleanup)
	adapter.mu.Unlock()
	if pending != 1 { t.Fatalf("pending stage cleanup after reentrant registration = %d, want 1", pending) }

	if err := adapter.Close(); err != nil { t.Fatalf("second Close: %v", err) }
	if tx.closeCalls != 1 { t.Fatalf("Host Close calls after second cleanup pass = %d, want 1", tx.closeCalls) }
	if err := adapter.Close(); err != nil { t.Fatalf("idempotent third Close: %v", err) }
	if tx.closeCalls != 1 { t.Fatalf("Host Close calls after idempotent Close = %d, want 1", tx.closeCalls) }
}


type reentrantCloneCleanupOwner struct {
	adapter    *publicHostArgumentTransactionAdapter
	pending    error
	registered bool
}

type reentrantCloneCleanupLease struct {
	owner  *reentrantCloneCleanupOwner
	closed bool
}

func (owner *reentrantCloneCleanupOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &reentrantCloneCleanupLease{owner: owner}, nil
}

func (lease *reentrantCloneCleanupLease) Close() error {
	if lease.closed {
		return nil
	}
	lease.closed = true
	if !lease.owner.registered {
		lease.owner.registered = true
		lease.owner.adapter.retainPendingCloneCleanup(lease.owner.pending)
	}
	return nil
}

func TestPublicHostTransactionAdapterCloseDefersReentrantCloneRollbackUntilNextPass(t *testing.T) {
	rollbackOwner := &partialCloneFailureOwner{
		failAt: 2,
		releaseFailures: 1,
	}
	rollbackSource := runtime.UserDefinedValueWithIdentity("RollbackRecord", "module.RollbackRecord", map[string]runtime.Variant{
		"AReference": runtime.ObjectValue(rollbackOwner),
		"BReference": runtime.ObjectValue(rollbackOwner),
	})
	_, rollbackErr := runtime.CloneOwnedObjectReferences(rollbackSource)
	if rollbackErr == nil || !strings.Contains(rollbackErr.Error(), "injected nested Retain failure") {
		t.Fatalf("prepare pending rollback error = %v, want injected Retain failure", rollbackErr)
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(rollbackErr, &pending) {
		t.Fatalf("rollback error %v does not expose pending cleanup", rollbackErr)
	}

	tx := &retryScalarStageCleanupTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	owner := &reentrantCloneCleanupOwner{adapter: adapter, pending: rollbackErr}
	firstSnapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
	if err != nil {
		t.Fatalf("clone first cleanup snapshot: %v", err)
	}
	adapter.retainPendingStageCleanup(firstSnapshot)

	firstErr := adapter.Close()
	if firstErr == nil || !strings.Contains(firstErr.Error(), "cleanup registered during Close") {
		t.Fatalf("first Close error = %v, want reentrant clone-cleanup barrier error", firstErr)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls after reentrant clone cleanup registration = %d, want 0", tx.closeCalls)
	}
	adapter.mu.Lock()
	pendingClones := len(adapter.pendingCloneCleanup)
	adapter.mu.Unlock()
	if pendingClones != 1 {
		t.Fatalf("pending clone cleanup after reentrant registration = %d, want 1", pendingClones)
	}
	if rollbackOwner.releases != 0 {
		t.Fatalf("rollback lease releases before retry = %d, want 0", rollbackOwner.releases)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("second Close after clone rollback registration: %v", err)
	}
	if rollbackOwner.releases != 1 {
		t.Fatalf("rollback lease releases after second Close = %d, want 1", rollbackOwner.releases)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after clone rollback retry = %d, want 1", tx.closeCalls)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("idempotent third Close: %v", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after idempotent Close = %d, want 1", tx.closeCalls)
	}
}


type panicOnceStageReleaseOwner struct {
	panicRemaining int
	releases int
}

type panicOnceStageReleaseLease struct {
	owner *panicOnceStageReleaseOwner
	closed bool
}

func (owner *panicOnceStageReleaseOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &panicOnceStageReleaseLease{owner: owner}, nil
}

func (lease *panicOnceStageReleaseLease) Close() error {
	if lease.closed {
		return nil
	}
	if lease.owner.panicRemaining > 0 {
		lease.owner.panicRemaining--
		panic("injected stage snapshot Release panic")
	}
	lease.closed = true
	lease.owner.releases++
	return nil
}

func TestPublicHostTransactionAdapterRetriesStageCleanupAfterReleasePanic(t *testing.T) {
	owner := &panicOnceStageReleaseOwner{panicRemaining: 1}
	snapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
	if err != nil {
		t.Fatalf("clone stage cleanup snapshot: %v", err)
	}

	tx := &retryScalarStageCleanupTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	adapter.retainPendingStageCleanup(snapshot)

	firstErr := adapter.Close()
	if firstErr == nil || !strings.Contains(firstErr.Error(), "Release panicked") {
		t.Fatalf("first Close error = %v, want recovered Release panic", firstErr)
	}
	if owner.releases != 0 {
		t.Fatalf("successful releases after panic = %d, want 0", owner.releases)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls after Release panic = %d, want 0", tx.closeCalls)
	}

	adapter.mu.Lock()
	pending := len(adapter.pendingStageCleanup)
	adapter.mu.Unlock()
	if pending != 1 {
		t.Fatalf("pending stage cleanup after Release panic = %d, want 1", pending)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("second Close after Release panic: %v", err)
	}
	if owner.releases != 1 {
		t.Fatalf("successful releases after retry = %d, want 1", owner.releases)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after successful cleanup retry = %d, want 1", tx.closeCalls)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("idempotent third Close: %v", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after idempotent Close = %d, want 1", tx.closeCalls)
	}
}


func TestPublicHostTransactionAdapterRetriesCloneRollbackAfterReleasePanic(t *testing.T) {
	rollbackOwner := &partialCloneFailureOwner{
		failAt:        2,
		releasePanics: 1,
	}
	rollbackSource := runtime.UserDefinedValueWithIdentity("RollbackRecord", "module.RollbackRecord", map[string]runtime.Variant{
		"AReference": runtime.ObjectValue(rollbackOwner),
		"BReference": runtime.ObjectValue(rollbackOwner),
	})
	_, rollbackErr := runtime.CloneOwnedObjectReferences(rollbackSource)
	if rollbackErr == nil || !strings.Contains(rollbackErr.Error(), "injected nested Retain failure") {
		t.Fatalf("prepare pending rollback error = %v, want injected Retain failure", rollbackErr)
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(rollbackErr, &pending) {
		t.Fatalf("rollback error %v does not expose pending cleanup", rollbackErr)
	}
	if got, retrying, complete := pending.Status(); got != 1 || retrying || complete {
		t.Fatalf("pending rollback status = (%d, %v, %v), want (1, false, false)", got, retrying, complete)
	}

	tx := &retryScalarStageCleanupTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	adapter.retainPendingCloneCleanup(rollbackErr)

	firstErr := adapter.Close()
	if firstErr == nil || !strings.Contains(firstErr.Error(), "Retry panicked") {
		t.Fatalf("first Close error = %v, want recovered clone rollback Release panic", firstErr)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls after clone rollback panic = %d, want 0", tx.closeCalls)
	}
	if got, retrying, complete := pending.Status(); got != 1 || retrying || complete {
		t.Fatalf("pending rollback status after panic = (%d, %v, %v), want (1, false, false)", got, retrying, complete)
	}
	adapter.mu.Lock()
	pendingCount := len(adapter.pendingCloneCleanup)
	adapter.mu.Unlock()
	if pendingCount != 1 {
		t.Fatalf("adapter pending clone cleanup after panic = %d, want 1", pendingCount)
	}
	if rollbackOwner.releases != 0 {
		t.Fatalf("rollback releases after panic = %d, want 0", rollbackOwner.releases)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("second Close after clone rollback panic: %v", err)
	}
	if got, retrying, complete := pending.Status(); got != 0 || retrying || !complete {
		t.Fatalf("pending rollback status after retry = (%d, %v, %v), want (0, false, true)", got, retrying, complete)
	}
	if rollbackOwner.releases != 1 {
		t.Fatalf("rollback releases after successful retry = %d, want 1", rollbackOwner.releases)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after clone rollback retry = %d, want 1", tx.closeCalls)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("idempotent third Close: %v", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after idempotent Close = %d, want 1", tx.closeCalls)
	}
}


type crossQueueCloneRegistrationOwner struct {
	adapter *publicHostArgumentTransactionAdapter
	stage   runtime.Variant
	closed  bool
}

type crossQueueCloneRegistrationLease struct {
	owner *crossQueueCloneRegistrationOwner
}

func (owner *crossQueueCloneRegistrationOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &crossQueueCloneRegistrationLease{owner: owner}, nil
}

func (lease *crossQueueCloneRegistrationLease) Close() error {
	if lease.owner.closed {
		return nil
	}
	lease.owner.closed = true
	lease.owner.adapter.retainPendingStageCleanup(lease.owner.stage)
	return nil
}

type crossQueueStageRegistrationOwner struct {
	adapter     *publicHostArgumentTransactionAdapter
	cloneErr    error
	registered  bool
}

type crossQueueStageRegistrationLease struct {
	owner *crossQueueStageRegistrationOwner
}

func (owner *crossQueueStageRegistrationOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &crossQueueStageRegistrationLease{owner: owner}, nil
}

func (lease *crossQueueStageRegistrationLease) Close() error {
	if !lease.owner.registered {
		lease.owner.registered = true
		lease.owner.adapter.retainPendingCloneCleanup(lease.owner.cloneErr)
	}
	return nil
}

func TestPublicHostTransactionAdapterCloseDrainsCrossQueueReentrantCleanupInSeparatePasses(t *testing.T) {
	tx := &retryScalarStageCleanupTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}

	// Prepare a second, independent clone rollback handle. Its first rollback
	// Release fails, leaving a handle that the stage cleanup callback can add.
	stageRollbackOwner := &partialCloneFailureOwner{
		failAt:          2,
		releaseFailures: 1,
	}
	stageRollbackSource := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(stageRollbackOwner),
		runtime.ObjectValue(&failingObjectReferenceOwner{}),
	})
	_, stageRollbackErr := runtime.CloneOwnedObjectReferences(stageRollbackSource)
	if stageRollbackErr == nil {
		t.Fatal("prepare stage-triggered clone rollback: expected nested Retain failure")
	}
	var stagePending *runtime.PendingObjectReferenceCleanup
	if !errors.As(stageRollbackErr, &stagePending) || stagePending == nil {
		t.Fatalf("stage-triggered clone error = %v, want pending cleanup handle", stageRollbackErr)
	}

	// Releasing the initial clone rollback registers a stage snapshot. Releasing
	// that snapshot registers the second clone rollback, crossing both queues
	// within one Close pass.
	stageOwner := &crossQueueStageRegistrationOwner{
		adapter:  adapter,
		cloneErr: stageRollbackErr,
	}
	stageSnapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(stageOwner))
	if err != nil {
		t.Fatalf("clone stage snapshot: %v", err)
	}
	initialCloneOwner := &crossQueueCloneRegistrationOwner{
		adapter: adapter,
		stage:   stageSnapshot,
	}
	initialCloneSource := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(initialCloneOwner),
		runtime.ObjectValue(&failingObjectReferenceOwner{}),
	})
	_, initialCloneErr := runtime.CloneOwnedObjectReferences(initialCloneSource)
	if initialCloneErr == nil {
		t.Fatal("prepare initial clone rollback: expected nested Retain failure")
	}
	var initialPending *runtime.PendingObjectReferenceCleanup
	if !errors.As(initialCloneErr, &initialPending) || initialPending == nil {
		t.Fatalf("initial clone error = %v, want pending cleanup handle", initialCloneErr)
	}
	adapter.retainPendingCloneCleanup(initialCloneErr)

	firstCloseErr := adapter.Close()
	if firstCloseErr == nil || !strings.Contains(firstCloseErr.Error(), "cleanup registered during Close") {
		t.Fatalf("first Close error = %v, want cross-queue reentrant cleanup barrier", firstCloseErr)
	}
	if !initialCloneOwner.closed {
		t.Fatal("initial clone rollback callback did not register stage cleanup")
	}
	if !stageOwner.registered {
		t.Fatal("stage snapshot Release did not register clone rollback cleanup")
	}
	adapter.mu.Lock()
	clonePending, stagePendingCount := len(adapter.pendingCloneCleanup), len(adapter.pendingStageCleanup)
	adapter.mu.Unlock()
	if clonePending != 1 || stagePendingCount != 0 {
		t.Fatalf("queues after cross-queue pass = clone:%d stage:%d, want 1 and 0", clonePending, stagePendingCount)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls after cross-queue registration = %d, want 0", tx.closeCalls)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("second Close after cross-queue registration: %v", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after draining both queues = %d, want 1", tx.closeCalls)
	}
	adapter.mu.Lock()
	clonePending, stagePendingCount = len(adapter.pendingCloneCleanup), len(adapter.pendingStageCleanup)
	adapter.mu.Unlock()
	if clonePending != 0 || stagePendingCount != 0 {
		t.Fatalf("queues after successful Close = clone:%d stage:%d, want 0 and 0", clonePending, stagePendingCount)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("idempotent third Close: %v", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after idempotent Close = %d, want 1", tx.closeCalls)
	}
}


type metadataReleaseRetryStageArrayTransaction struct {
	*bridgeTestTransaction
	closeCalls int
	stageCalls int
}

func (tx *metadataReleaseRetryStageArrayTransaction) StageArray(context.Context, HostArgumentLocation, Value, HostArrayArgumentMetadata) error {
	tx.stageCalls++
	return nil
}

func (tx *metadataReleaseRetryStageArrayTransaction) Close() error {
	tx.closeCalls++
	return nil
}

// The metadata default is acquired after the array snapshot and released
// first. If that release fails, the adapter must retain the exact metadata
// snapshot for retry and must not close the Host transaction prematurely.
func TestStageArrayMetadataDefaultReleaseFailureRetriesBeforeHostClose(t *testing.T) {
	owner := &partialCloneFailureOwner{}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	source, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil {
		t.Fatalf("construct source array: %v", err)
	}
	if err := source.SetArrayAt([]int64{0}, runtime.ObjectValue(owner)); err != nil {
		t.Fatalf("set source object: %v", err)
	}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.ObjectValue(owner),
		Bounds:         bounds,
	}
	tx := &metadataReleaseRetryStageArrayTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}

	// StageArray releases metadata before the array. Fail the first release,
	// which belongs to the metadata-default callback snapshot.
	owner.releaseFailures = 1
	if err := adapter.StageArray(context.Background(), runtime.HostArgumentTransactionLocation{
		Identity: "sheet1!H12", Handle: &struct{}{},
	}, source, metadata); err == nil {
		t.Fatal("StageArray succeeded, want metadata-default Release failure")
	}
	if tx.stageCalls != 1 {
		t.Fatalf("Host StageArray calls = %d, want 1", tx.stageCalls)
	}
	if len(adapter.pendingStageCleanup) != 1 {
		t.Fatalf("pending Stage cleanup values = %d, want metadata snapshot only", len(adapter.pendingStageCleanup))
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls before metadata cleanup retry = %d, want 0", tx.closeCalls)
	}
	if owner.releases != 1 {
		t.Fatalf("successful callback snapshot releases = %d, want array snapshot's 1", owner.releases)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("adapter Close should retry metadata-default release: %v", err)
	}
	if len(adapter.pendingStageCleanup) != 0 {
		t.Fatalf("pending Stage cleanup after retry = %d, want 0", len(adapter.pendingStageCleanup))
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after successful cleanup = %d, want 1", tx.closeCalls)
	}
	if owner.releases != 2 {
		t.Fatalf("callback snapshot releases after retry = %d, want 2", owner.releases)
	}
	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close caller-owned source array: %v", err)
	}
	if owner.releases != owner.retainCalls {
		t.Fatalf("final native Retain/Release counts = %d/%d, want balanced", owner.retainCalls, owner.releases)
	}
}

type partialCloneRollbackHostTransaction struct {
	*bridgeTestTransaction
	closeCalls atomic.Int32
}

func (tx *partialCloneRollbackHostTransaction) StageArray(context.Context, HostArgumentLocation, Value, HostArrayArgumentMetadata) error {
	return errors.New("StageArray callback must not run after snapshot clone failure")
}

func (tx *partialCloneRollbackHostTransaction) Close() error {
	tx.closeCalls.Add(1)
	return nil
}

func TestStageArrayPartialRetainRollbackFailureIsRetriedByAdapterClose(t *testing.T) {
	owner := &partialCloneFailureOwner{releaseFailures: 1}
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Nothing())
	if err != nil {
		t.Fatalf("create source array: %v", err)
	}
	for index := int64(0); index < 2; index++ {
		if err := source.SetArrayAt([]int64{index}, runtime.ObjectValue(owner)); err != nil {
			t.Fatalf("set source element %d: %v", index, err)
		}
	}
	// The source owns two leases. During StageArray's snapshot clone, the
	// first Retain succeeds and the second fails; rollback of the first lease
	// then fails once and must be handed to the adapter for a later retry.
	owner.failAt = owner.retainCalls + 2
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Nothing(),
		Bounds:         []runtime.ArrayBound{{Lower: 0, Upper: 1}},
	}
	tx := &partialCloneRollbackHostTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}

	stageErr := adapter.StageArray(context.Background(), runtime.HostArgumentTransactionLocation{
		Identity: "sheet1!A1",
		Handle:   &struct{}{},
	}, source, metadata)
	if stageErr == nil || !strings.Contains(stageErr.Error(), "injected nested Retain failure") {
		t.Fatalf("StageArray error = %v, want partial snapshot Retain failure", stageErr)
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(stageErr, &pending) {
		t.Fatalf("StageArray error %v does not preserve PendingObjectReferenceCleanup", stageErr)
	}
	if got, retrying, complete := pending.Status(); got != 1 || retrying || complete {
		t.Fatalf("pending rollback status = (%d, %v, %v), want (1, false, false)", got, retrying, complete)
	}
	adapter.mu.Lock()
	queued := len(adapter.pendingCloneCleanup)
	adapter.mu.Unlock()
	if queued != 1 {
		t.Fatalf("adapter pending clone cleanup = %d, want 1", queued)
	}
	if tx.closeCalls.Load() != 0 {
		t.Fatalf("Host Close calls before rollback retry = %d, want 0", tx.closeCalls.Load())
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("adapter Close should retry partial snapshot rollback before Host Close: %v", err)
	}
	if got, retrying, complete := pending.Status(); got != 0 || retrying || !complete {
		t.Fatalf("pending rollback status after adapter Close = (%d, %v, %v), want (0, false, true)", got, retrying, complete)
	}
	if tx.closeCalls.Load() != 1 {
		t.Fatalf("Host Close calls after rollback retry = %d, want 1", tx.closeCalls.Load())
	}
	if owner.releases != 1 {
		t.Fatalf("rollback lease releases after adapter Close = %d, want 1", owner.releases)
	}
	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close source array: %v", err)
	}
	if owner.releases != 3 {
		t.Fatalf("final native releases = %d, want 3 (one rolled-back clone plus two source leases)", owner.releases)
	}
}


type blockingTerminalHostTransaction struct {
	*bridgeTestTransaction
	entered chan struct{}
	release chan struct{}
	operation string
	commitCalls atomic.Int32
	rollbackCalls atomic.Int32
	closeCalls atomic.Int32
	once sync.Once
}

func (tx *blockingTerminalHostTransaction) Commit(context.Context) error {
	tx.commitCalls.Add(1)
	if tx.operation == "Commit" {
		tx.once.Do(func() { close(tx.entered) })
		<-tx.release
	}
	return nil
}

func (tx *blockingTerminalHostTransaction) Rollback(context.Context) error {
	tx.rollbackCalls.Add(1)
	if tx.operation == "Rollback" {
		tx.once.Do(func() { close(tx.entered) })
		<-tx.release
	}
	return nil
}

func (tx *blockingTerminalHostTransaction) Close() error {
	tx.closeCalls.Add(1)
	return nil
}

func TestPublicHostTransactionAdapterCloseWaitsForCommitAndRollback(t *testing.T) {
	for _, operation := range []string{"Commit", "Rollback"} {
		t.Run(operation, func(t *testing.T) {
			tx := &blockingTerminalHostTransaction{
				bridgeTestTransaction: &bridgeTestTransaction{},
				entered: make(chan struct{}),
				release: make(chan struct{}),
				operation: operation,
			}
			adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
			terminalDone := make(chan error, 1)
			go func() {
				if operation == "Commit" {
					terminalDone <- adapter.Commit(context.Background())
					return
				}
				terminalDone <- adapter.Rollback(context.Background())
			}()
			select {
			case <-tx.entered:
			case <-time.After(time.Second):
				t.Fatal("terminal callback did not start")
			}

			closeDone := make(chan error, 1)
			go func() { closeDone <- adapter.Close() }()
			deadline := time.Now().Add(time.Second)
			for {
				adapter.mu.Lock()
				requested, active := adapter.closeRequested, adapter.activeOperations
				adapter.mu.Unlock()
				if requested {
					if active != 1 {
						t.Fatalf("active operations while %s is blocked = %d, want 1", operation, active)
					}
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("Close did not publish close request during %s", operation)
				}
				time.Sleep(time.Millisecond)
			}
			select {
			case err := <-closeDone:
				t.Fatalf("Close returned while %s callback was active: %v", operation, err)
			case <-time.After(25 * time.Millisecond):
			}
			if tx.closeCalls.Load() != 0 {
				t.Fatalf("Host Close calls before %s exits = %d, want 0", operation, tx.closeCalls.Load())
			}
			close(tx.release)
			if err := <-terminalDone; err != nil {
				t.Fatalf("%s: %v", operation, err)
			}
			if err := <-closeDone; err != nil {
				t.Fatalf("Close after %s: %v", operation, err)
			}
			if tx.closeCalls.Load() != 1 {
				t.Fatalf("Host Close calls after %s exits = %d, want 1", operation, tx.closeCalls.Load())
			}
			if operation == "Commit" && tx.commitCalls.Load() != 1 {
				t.Fatalf("Commit calls = %d, want 1", tx.commitCalls.Load())
			}
			if operation == "Rollback" && tx.rollbackCalls.Load() != 1 {
				t.Fatalf("Rollback calls = %d, want 1", tx.rollbackCalls.Load())
			}
			if err := adapter.Close(); err != nil {
				t.Fatalf("idempotent Close: %v", err)
			}
			if tx.closeCalls.Load() != 1 {
				t.Fatalf("Host Close calls after idempotent Close = %d, want 1", tx.closeCalls.Load())
			}
		})
	}
}
