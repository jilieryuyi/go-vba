package govba

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/interpreter"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// A failed recursive snapshot clone must keep its partial rollback obligation
// attached to the adapter. Host Close is a hard barrier until that obligation
// has been retried successfully.
type partialNestedStageArrayTransaction struct {
	*bridgeTestTransaction
	stageCalls int
	closeCalls int
	readValue Value
	readMetadata HostArrayArgumentMetadata
}

func (tx *partialNestedStageArrayTransaction) ReadArray(context.Context, HostArgumentLocation) (Value, HostArrayArgumentMetadata, error) {
	return tx.readValue, tx.readMetadata, nil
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
	// element fails. Rollback fails, and the first Close retry fails again.
	owner.failAt = owner.retainCalls + 2
	owner.releaseFailures = 4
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

	if err := adapter.Close(); err == nil {
		t.Fatal("first adapter Close succeeded, want the injected cleanup retry failure")
	}
	if owner.releases != baselineReleases || tx.closeCalls != 0 {
		t.Fatalf("after failed cleanup retry releases/Host Close = %d/%d, want %d/0", owner.releases, tx.closeCalls, baselineReleases)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("second adapter Close after pending clone rollback: %v", err)
	}
	if owner.releases != baselineReleases+1 {
		t.Fatalf("releases after successful adapter cleanup retry = %d, want %d", owner.releases, baselineReleases+1)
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


// ReadArray uses the same recursive clone primitive as StageArray. A partial
// Retain rollback must therefore remain owned by the adapter until Close.
func TestReadArrayPartialNestedCloneRollbackCompletesBeforeHostClose(t *testing.T) {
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
		t.Fatalf("construct Host array: %v", err)
	}
	element := makeNestedOwnedUDT(owner)
	if err := source.SetArrayAt([]int64{0}, element); err != nil {
		t.Fatalf("set Host array element: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(element); err != nil {
		t.Fatalf("close temporary Host element: %v", err)
	}
	metadataDefault := arrayDefault.Clone()
	metadata := HostArrayArgumentMetadata{
		ElementDefault: Value{inner: metadataDefault},
		Bounds:         []ArrayBound{{Lower: 0, Upper: 0}},
	}
	tx := &partialNestedStageArrayTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		readValue: Value{inner: source},
		readMetadata: metadata,
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	baselineRetains, baselineReleases := owner.retainCalls, owner.releases

	owner.failAt = owner.retainCalls + 2
	owner.releaseFailures = 1
	value, returnedMetadata, readErr := adapter.ReadArray(context.Background(), runtime.HostArgumentTransactionLocation{
		Identity: "sheet1!A1", Handle: &struct{}{},
	})
	if readErr == nil || !strings.Contains(readErr.Error(), "injected nested Retain failure") {
		t.Fatalf("ReadArray error = %v, want injected nested Retain failure", readErr)
	}
	if value.Kind() != runtime.EmptyKind || returnedMetadata.Bounds != nil {
		t.Fatal("ReadArray returned partially owned values after recursive clone failure")
	}
	if owner.retainCalls-baselineRetains != 2 || owner.releases != baselineReleases {
		t.Fatalf("Retain/Release deltas after partial ReadArray clone = %d/%d, want 2/0", owner.retainCalls-baselineRetains, owner.releases-baselineReleases)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls before cleanup retry = %d, want 0", tx.closeCalls)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("adapter Close after pending ReadArray clone rollback: %v", err)
	}
	if owner.releases != baselineReleases+1 || tx.closeCalls != 1 {
		t.Fatalf("after cleanup retry releases/Host Close = %d/%d, want %d/1", owner.releases, tx.closeCalls, baselineReleases+1)
	}
	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close Host array: %v", err)
	}
	if owner.releases != baselineReleases+3 {
		t.Fatalf("final releases = %d, want %d (rollback plus source element leases)", owner.releases, baselineReleases+3)
	}
}


// Metadata-default cloning happens after the array snapshot has already
// acquired its independent leases. If the metadata clone then fails during
// recursive Retain and both rollback and snapshot cleanup fail, the adapter
// must retain both cleanup obligations and drain them before Host Close.
func TestStageArrayMetadataDefaultCloneFailureRetainsBothCleanupQueues(t *testing.T) {
	owner := &partialCloneFailureOwner{}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}

	emptyNestedArray, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil {
		t.Fatalf("construct empty nested default array: %v", err)
	}
	arrayDefault := runtime.UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]runtime.Variant{
		"Nested": runtime.UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]runtime.Variant{
			"Reference":  runtime.Nothing(),
			"References": emptyNestedArray,
		}),
	})
	source, err := runtime.ArrayWithBounds(bounds, arrayDefault)
	if err != nil {
		t.Fatalf("construct source array: %v", err)
	}
	element := makeNestedOwnedUDT(owner)
	if err := source.SetArrayAt([]int64{0}, element); err != nil {
		t.Fatalf("set nested source element: %v", err)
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

	// The array snapshot has two nested object references. Let both Retains
	// succeed, then fail the second Retain in the metadata-default clone.
	// Its rollback Release, both snapshot leaves, and the first adapter retry
	// fail once. The earlier array snapshot waits for metadata rollback.
	owner.failAt = owner.retainCalls + 4
	owner.releaseFailures = 4
	stageErr := adapter.StageArray(context.Background(), runtime.HostArgumentTransactionLocation{
		Identity: "sheet1!A1", Handle: &struct{}{},
	}, source, metadataToRuntimeForStageTest(metadata))
	if stageErr == nil || !strings.Contains(stageErr.Error(), "injected nested Retain failure") {
		t.Fatalf("StageArray error = %v, want metadata-default nested Retain failure", stageErr)
	}
	if tx.stageCalls != 0 {
		t.Fatalf("Host StageArray callback calls = %d, want 0", tx.stageCalls)
	}
	if got := len(adapter.pendingCloneCleanup); got != 1 {
		t.Fatalf("pending clone cleanup handles = %d, want 1", got)
	}
	if got := len(adapter.pendingStageCleanup); got != 0 {
		t.Fatalf("independent pending stage snapshot cleanup values = %d, want 0", got)
	}
	if got := len(adapter.pendingDependentStageCleanup); got != 1 {
		t.Fatalf("dependency-blocked stage snapshot cleanup values = %d, want 1", got)
	}
	if len(adapter.pendingDependentStageCleanupTokens) != 1 || adapter.pendingDependentStageCleanupTokens[0].CanComplete() {
		t.Fatal("dependency registry did not block the earlier Stage snapshot behind Clone Rollback")
	}
	pendingTokens, edges, _, snapshotErr := adapter.cleanupDependencies.SnapshotWithDependencies()
	if snapshotErr != nil {
		t.Fatalf("snapshot Host cleanup dependency graph: %v", snapshotErr)
	}
	if len(pendingTokens) != 2 || len(edges) != 1 {
		t.Fatalf("Host dependency snapshot tokens=%d edges=%d, want 2/1", len(pendingTokens), len(edges))
	}
	if edges[0].DependentID != adapter.pendingCloneCleanupTokens[0].ID() ||
		edges[0].PrerequisiteID != adapter.pendingDependentStageCleanupTokens[0].ID() ||
		edges[0].DependentOwner != hostCleanupOwnerClone ||
		edges[0].PrerequisiteOwner != hostCleanupOwnerDependentStage {
		t.Fatalf("unexpected Host cleanup dependency edge: %+v", edges[0])
	}
	if !pendingTokens[0].Ready || pendingTokens[1].Ready {
		t.Fatalf("Host cleanup readiness must allow Clone Rollback and block dependent Stage: %+v", pendingTokens)
	}
	if err := adapter.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup dependency registry invalid before Close: %v", err)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls before cleanup = %d, want 0", tx.closeCalls)
	}

	if err := adapter.Close(); err == nil {
		t.Fatal("first adapter Close succeeded; want metadata clone rollback retry failure")
	}
	if len(adapter.pendingCloneCleanup) != 1 || len(adapter.pendingDependentStageCleanup) != 1 {
		t.Fatalf("dependent cleanup was not retained: clone=%d dependent stage=%d", len(adapter.pendingCloneCleanup), len(adapter.pendingDependentStageCleanup))
	}
	if adapter.pendingCloneCleanupTokens[0].Owner() != hostCleanupOwnerClone ||
		adapter.pendingDependentStageCleanupTokens[0].Owner() != hostCleanupOwnerDependentStage {
		t.Fatal("failed cleanup ownership was not transferred back to its retry queues")
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close crossed a pending dependency: calls=%d, want 0", tx.closeCalls)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("second adapter Close after prerequisite retry: %v", err)
	}
	if len(adapter.pendingCloneCleanup) != 0 || len(adapter.pendingStageCleanup) != 0 || len(adapter.pendingDependentStageCleanup) != 0 {
		t.Fatalf("cleanup queues remain populated after Close: clone=%d stage=%d dependent=%d", len(adapter.pendingCloneCleanup), len(adapter.pendingStageCleanup), len(adapter.pendingDependentStageCleanup))
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after cleanup = %d, want 1", tx.closeCalls)
	}
	if adapter.cleanupDependencies == nil {
		t.Fatal("cleanup dependency registry was not initialized")
	}
	if err := adapter.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup dependency registry is inconsistent after Close: %v", err)
	}
	if pending := adapter.cleanupDependencies.Pending(); pending != 0 {
		t.Fatalf("cleanup dependency registry pending obligations = %d, want 0", pending)
	}


	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close source array: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(metadataDefault); err != nil {
		t.Fatalf("close metadata default: %v", err)
	}
}


type panicOnceObjectReferenceLease struct {
	panicked bool
	closes   int
}

func (lease *panicOnceObjectReferenceLease) Close() error {
	lease.closes++
	if !lease.panicked {
		lease.panicked = true
		panic("injected one-shot Release panic")
	}
	return nil
}

type panicOnceObjectReferenceOwner struct {
	lease *panicOnceObjectReferenceLease
}

func (owner *panicOnceObjectReferenceOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return owner.lease, nil
}

type failingObjectReferenceOwner struct{}

func (*failingObjectReferenceOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return nil, errors.New("injected later Retain failure")
}

// A Release panic while PendingObjectReferenceCleanup.Retry drains a lease is
// converted to a retryable cleanup error. The adapter must retain the handle
// and keep Host Close behind the cleanup barrier.
func TestAdapterCloseRetainsPendingCloneCleanupAfterReleasePanic(t *testing.T) {
	lease := &panicOnceObjectReferenceLease{}
	value := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(&panicOnceObjectReferenceOwner{lease: lease}),
		runtime.ObjectValue(&failingObjectReferenceOwner{}),
	})
	_, cloneErr := runtime.CloneOwnedObjectReferences(value)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences succeeded, want later Retain failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want pending rollback cleanup handle", cloneErr)
	}
	if count, retrying, complete := pending.Status(); count != 1 || retrying || complete {
		t.Fatalf("pending cleanup status = (%d, %t, %t), want (1, false, false)", count, retrying, complete)
	}

	tx := &partialNestedStageArrayTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	adapter.retainPendingCloneCleanup(cloneErr)

	firstCloseErr := adapter.Close()
	if firstCloseErr == nil || !strings.Contains(firstCloseErr.Error(), "COM object Release panicked during clone rollback") {
		t.Fatalf("first Close error = %v, want the Release panic converted to a retryable cleanup error", firstCloseErr)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls after cleanup panic = %d, want 0", tx.closeCalls)
	}
	if got := len(adapter.pendingCloneCleanup); got != 1 {
		t.Fatalf("pending clone cleanup handles after panic = %d, want 1", got)
	}
	if count, retrying, complete := pending.Status(); count != 1 || retrying || complete {
		t.Fatalf("pending cleanup status after panic = (%d, %t, %t), want (1, false, false)", count, retrying, complete)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("second Close after one-shot Release panic: %v", err)
	}
	if lease.closes != 2 {
		t.Fatalf("lease Close calls = %d, want 2 (panic then successful retry)", lease.closes)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after successful retry = %d, want 1", tx.closeCalls)
	}
	if count, retrying, complete := pending.Status(); count != 0 || retrying || !complete {
		t.Fatalf("pending cleanup status after success = (%d, %t, %t), want (0, false, true)", count, retrying, complete)
	}
}


type orderedRetryLease struct {
	id                string
	failuresRemaining int
	calls             *[]string
}

func (lease *orderedRetryLease) Close() error {
	*lease.calls = append(*lease.calls, lease.id)
	if lease.failuresRemaining > 0 {
		lease.failuresRemaining--
		return errors.New("injected ordered Release failure")
	}
	return nil
}

type orderedRetryOwner struct {
	lease runtime.ObjectReferenceLease
}

func (owner *orderedRetryOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return owner.lease, nil
}

func makePendingCloneCleanupForTest(t *testing.T, owner runtime.ObjectReferenceOwner) error {
	t.Helper()
	value := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(owner),
		runtime.ObjectValue(&failingObjectReferenceOwner{}),
	})
	_, err := runtime.CloneOwnedObjectReferences(value)
	if err == nil {
		t.Fatal("CloneOwnedObjectReferences succeeded, want injected later Retain failure")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(err, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want retryable pending cleanup", err)
	}
	return err
}

// Cleanup handles are retried in reverse registration order. A failed handle
// must not prevent later handles in the pass from being attempted, and only
// failed handles remain queued for the next Close/retry pass.
func TestRetryPendingCloneCleanupContinuesAfterEarlierHandleFailure(t *testing.T) {
	var calls []string
	first := &orderedRetryLease{id: "first", failuresRemaining: 1, calls: &calls}
	second := &orderedRetryLease{id: "second", failuresRemaining: 1, calls: &calls}

	firstErr := makePendingCloneCleanupForTest(t, &orderedRetryOwner{lease: first})
	secondErr := makePendingCloneCleanupForTest(t, &orderedRetryOwner{lease: second})

	tx := &partialNestedStageArrayTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	adapter.retainPendingCloneCleanup(firstErr)
	adapter.retainPendingCloneCleanup(secondErr)

	if err := adapter.Close(); err == nil {
		t.Fatal("first Close succeeded, want first handle's injected retry failure")
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls after partial cleanup = %d, want 0", tx.closeCalls)
	}
	if got, want := strings.Join(calls, ","), "second,first"; got != want {
		t.Fatalf("first retry order = %q, want %q", got, want)
	}
	if got := len(adapter.pendingCloneCleanup); got != 1 {
		t.Fatalf("pending handles after partial retry = %d, want 1", got)
	}
	if pending, retrying, complete := mustPendingStatus(t, adapter.pendingCloneCleanup[0]); pending != 1 || retrying || complete {
		t.Fatalf("remaining handle status = (%d, %t, %t), want (1, false, false)", pending, retrying, complete)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("second Close after partial cleanup: %v", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after all cleanup succeeds = %d, want 1", tx.closeCalls)
	}
	if got, want := strings.Join(calls, ","), "second,first,first"; got != want {
		t.Fatalf("all retry calls = %q, want %q", got, want)
	}
	if len(adapter.pendingCloneCleanup) != 0 {
		t.Fatalf("pending handles after successful retry = %d, want 0", len(adapter.pendingCloneCleanup))
	}
}

func mustPendingStatus(t *testing.T, handle *runtime.PendingObjectReferenceCleanup) (int, bool, bool) {
	t.Helper()
	if handle == nil {
		t.Fatal("pending cleanup handle is nil")
	}
	return handle.Status()
}

func TestReadArrayMetadataDefaultCloneFailureBlocksEarlierSnapshotCleanup(t *testing.T) {
	owner := &partialCloneFailureOwner{}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	emptyNestedArray, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil { t.Fatalf("construct empty nested default array: %v", err) }
	arrayDefault := runtime.UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]runtime.Variant{
		"Nested": runtime.UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]runtime.Variant{
			"Reference": runtime.Nothing(), "References": emptyNestedArray,
		}),
	})
	source, err := runtime.ArrayWithBounds(bounds, arrayDefault)
	if err != nil { t.Fatalf("construct source array: %v", err) }
	element := makeNestedOwnedUDT(owner)
	if err := source.SetArrayAt([]int64{0}, element); err != nil { t.Fatalf("set nested source element: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(element); err != nil { t.Fatalf("close temporary nested element: %v", err) }
	metadataDefault := makeNestedOwnedUDT(owner)
	metadata := HostArrayArgumentMetadata{
		ElementDefault: Value{inner: metadataDefault},
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
	}
	tx := &partialNestedStageArrayTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		readValue: Value{inner: source},
		readMetadata: metadata,
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	baseline := owner.releases

	// ReadArray retains the array before the metadata default. Fail the
	// metadata clone after one successful Retain, then fail both rollback
	// and array snapshot cleanup plus the first adapter retry.
	owner.failAt = owner.retainCalls + 4
	owner.releaseFailures = 4
	value, returnedMetadata, readErr := adapter.ReadArray(context.Background(), runtime.HostArgumentTransactionLocation{
		Identity: "sheet1!A1", Handle: &struct{}{},
	})
	if readErr == nil || !strings.Contains(readErr.Error(), "injected nested Retain failure") {
		t.Fatalf("ReadArray error = %v, want metadata default Retain failure", readErr)
	}
	if value.Kind() != runtime.EmptyKind || returnedMetadata.Bounds != nil {
		t.Fatal("ReadArray returned partially owned values after metadata clone failure")
	}
	if len(adapter.pendingCloneCleanup) != 1 || len(adapter.pendingDependentStageCleanup) != 1 {
		t.Fatalf("ReadArray dependency queues = clone:%d dependent-stage:%d, want 1/1",
			len(adapter.pendingCloneCleanup), len(adapter.pendingDependentStageCleanup))
	}
	if len(adapter.pendingDependentStageCleanupTokens) != 1 || adapter.pendingDependentStageCleanupTokens[0].CanComplete() {
		t.Fatal("ReadArray dependency registry did not block the earlier snapshot behind metadata Clone Rollback")
	}
	pendingTokens, edges, _, snapshotErr := adapter.cleanupDependencies.SnapshotWithDependencies()
	if snapshotErr != nil {
		t.Fatalf("snapshot Host cleanup dependency graph: %v", snapshotErr)
	}
	if len(pendingTokens) != 2 || len(edges) != 1 {
		t.Fatalf("Host dependency snapshot tokens=%d edges=%d, want 2/1", len(pendingTokens), len(edges))
	}
	if edges[0].DependentID != adapter.pendingCloneCleanupTokens[0].ID() ||
		edges[0].PrerequisiteID != adapter.pendingDependentStageCleanupTokens[0].ID() ||
		edges[0].DependentOwner != hostCleanupOwnerClone ||
		edges[0].PrerequisiteOwner != hostCleanupOwnerDependentStage {
		t.Fatalf("unexpected Host cleanup dependency edge: %+v", edges[0])
	}
	if !pendingTokens[0].Ready || pendingTokens[1].Ready {
		t.Fatalf("Host cleanup readiness must allow Clone Rollback and block dependent Stage: %+v", pendingTokens)
	}
	if err := adapter.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("ReadArray cleanup dependency registry invalid before Close: %v", err)
	}
	if err := adapter.Close(); err == nil {
		t.Fatal("first Close succeeded; want metadata clone rollback retry failure")
	}
	if len(adapter.pendingCloneCleanup) != 1 || len(adapter.pendingDependentStageCleanup) != 1 || tx.closeCalls != 0 {
		t.Fatalf("first Close crossed dependency: clone=%d dependent-stage=%d Host Close=%d",
			len(adapter.pendingCloneCleanup), len(adapter.pendingDependentStageCleanup), tx.closeCalls)
	}
	if adapter.pendingCloneCleanupTokens[0].Owner() != hostCleanupOwnerClone ||
		adapter.pendingDependentStageCleanupTokens[0].Owner() != hostCleanupOwnerDependentStage {
		t.Fatal("ReadArray failed cleanup ownership was not returned to retry queues")
	}
	if err := adapter.Close(); err != nil { t.Fatalf("second Close after prerequisite retry: %v", err) }
	if len(adapter.pendingCloneCleanup) != 0 || len(adapter.pendingDependentStageCleanup) != 0 || tx.closeCalls != 1 {
		t.Fatalf("final cleanup state: clone=%d dependent-stage=%d Host Close=%d",
			len(adapter.pendingCloneCleanup), len(adapter.pendingDependentStageCleanup), tx.closeCalls)
	}
	if adapter.cleanupDependencies == nil {
		t.Fatal("cleanup dependency registry was not initialized")
	}
	if err := adapter.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup dependency registry is inconsistent after Close: %v", err)
	}
	if pending := adapter.cleanupDependencies.Pending(); pending != 0 {
		t.Fatalf("cleanup dependency registry pending obligations = %d, want 0", pending)
	}

	if owner.releases != baseline+3 {
		t.Fatalf("new releases after ordered cleanup = %d, want 3 (rollback, snapshot, metadata owner?)", owner.releases-baseline)
	}
	if err := runtime.CloseOwnedObjectReferences(source); err != nil { t.Fatalf("close source array: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(metadataDefault); err != nil { t.Fatalf("close metadata default: %v", err) }
}


func TestHostCleanupLedgerRejectsMissingQueueTokenAndRecovers(t *testing.T) {
	lease := &panicOnceObjectReferenceLease{}
	owner := &panicOnceObjectReferenceOwner{lease: lease}
	snapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
	if err != nil {
		t.Fatalf("prepare Stage snapshot: %v", err)
	}
	tx := &partialNestedStageArrayTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	adapter.retainPendingStageCleanup(snapshot)
	if len(adapter.pendingStageCleanupTokens) != 1 {
		t.Fatalf("Stage cleanup token count = %d, want 1", len(adapter.pendingStageCleanupTokens))
	}
	token := adapter.pendingStageCleanupTokens[0]

	// Simulate a bookkeeping defect: the retry payload survives, but its
	// registry token is accidentally detached. The Host Close barrier must
	// detect the mismatch rather than silently accepting an untracked lease.
	adapter.pendingStageCleanupTokens = nil
	if err := adapter.validateCleanupQueueLedger(); !errors.Is(err, interpreter.ErrCleanupDependencyInvariant) {
		t.Fatalf("ledger validation error = %v, want cleanup dependency invariant", err)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls after ledger mismatch = %d, want 0", tx.closeCalls)
	}

	// Restoring the exact token repairs bookkeeping without creating a new
	// obligation or changing the lease's ownership.
	adapter.pendingStageCleanupTokens = []*interpreter.CleanupDependencyToken{token}
	if err := adapter.validateCleanupQueueLedger(); err != nil {
		t.Fatalf("ledger validation after restoring token: %v", err)
	}
	if err := adapter.Close(); err == nil || !strings.Contains(err.Error(), "Release panicked") {
		t.Fatalf("first Close after repairing cleanup ledger = %v, want one-shot Release panic", err)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls after Release panic = %d, want 0", tx.closeCalls)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("second Close after one-shot Release panic: %v", err)
	}
	if lease.closes != 2 {
		t.Fatalf("lease Close calls = %d, want 2 (panic then retry)", lease.closes)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls = %d, want 1", tx.closeCalls)
	}
	if err := adapter.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup registry after Close: %v", err)
	}
	if pending := adapter.cleanupDependencies.Pending(); pending != 0 {
		t.Fatalf("pending cleanup tokens = %d, want 0", pending)
	}
}


func TestHostCleanupLedgerRejectsDuplicateTokenAcrossPayloads(t *testing.T) {
	tx := &partialNestedStageArrayTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	adapter.retainPendingStageCleanup(runtime.Variant{})
	adapter.retainPendingStageCleanup(runtime.Variant{})
	if len(adapter.pendingStageCleanupTokens) != 2 {
		t.Fatalf("Stage cleanup token count = %d, want 2", len(adapter.pendingStageCleanupTokens))
	}
	first, second := adapter.pendingStageCleanupTokens[0], adapter.pendingStageCleanupTokens[1]

	// Two payloads must be represented by two distinct obligations. Repeating
	// one token while omitting the other used to satisfy length and owner-count
	// checks, even though the queue-to-registry mapping was not one-to-one.
	adapter.pendingStageCleanupTokens = []*interpreter.CleanupDependencyToken{first, first}
	if err := adapter.validateCleanupQueueLedger(); !errors.Is(err, interpreter.ErrCleanupDependencyInvariant) {
		t.Fatalf("duplicate-token ledger error = %v, want cleanup dependency invariant", err)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls after duplicate token mismatch = %d, want 0", tx.closeCalls)
	}

	adapter.pendingStageCleanupTokens = []*interpreter.CleanupDependencyToken{first, second}
	if err := adapter.validateCleanupQueueLedger(); err != nil {
		t.Fatalf("ledger validation after restoring distinct tokens: %v", err)
	}
	if !first.Complete() || !second.Complete() {
		t.Fatal("failed to discharge test cleanup tokens")
	}
}


func TestHostCleanupCloseDrainsTransitiveDependenciesAcrossQueues(t *testing.T) {
	firstLease := &countingHostCleanupLease{}
	secondLease := &countingHostCleanupLease{}
	thirdLease := &countingHostCleanupLease{}
	owners := []*panicOnceObjectReferenceOwner{
		{lease: firstLease},
		{lease: secondLease},
		{lease: thirdLease},
	}
	snapshots := make([]runtime.Variant, len(owners))
	for i, owner := range owners {
		snapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
		if err != nil {
			t.Fatalf("prepare cleanup snapshot %d: %v", i, err)
		}
		snapshots[i] = snapshot
	}

	tx := &partialNestedStageArrayTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	adapter.retainPendingStageCleanup(snapshots[0])
	adapter.retainPendingStageCleanup(snapshots[1])
	firstToken := adapter.pendingStageCleanupTokens[0]
	secondToken := adapter.pendingStageCleanupTokens[1]
	if err := adapter.cleanupDependencies.AddCleanupDependency(firstToken, secondToken); err != nil {
		t.Fatalf("link first Stage cleanup before second: %v", err)
	}
	// The third obligation lives in a different queue and cannot run until
	// the second Stage obligation has completed.
	adapter.retainPendingDependentStageCleanup(snapshots[2], secondToken)

	if err := adapter.Close(); !errors.Is(err, interpreter.ErrCleanupDependencyBlocked) {
		t.Fatalf("first Close = %v, want blocked transitive prerequisites", err)
	}
	if firstLease.closes != 1 || secondLease.closes != 0 || thirdLease.closes != 0 {
		t.Fatalf("first Close releases = %d/%d/%d, want 1/0/0",
			firstLease.closes, secondLease.closes, thirdLease.closes)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close crossed a transitive dependency chain: calls=%d, want 0", tx.closeCalls)
	}
	if len(adapter.pendingStageCleanup) != 1 || adapter.pendingStageCleanupTokens[0] != secondToken ||
		len(adapter.pendingDependentStageCleanup) != 1 {
		t.Fatalf("blocked cross-queue obligations were not retained: stage=%d dependent=%d",
			len(adapter.pendingStageCleanup), len(adapter.pendingDependentStageCleanup))
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("second Close after transitive prerequisites become ready: %v", err)
	}
	if secondLease.closes != 1 || thirdLease.closes != 1 ||
		len(adapter.pendingStageCleanup) != 0 || len(adapter.pendingDependentStageCleanup) != 0 {
		t.Fatalf("second Close did not drain chain: releases=%d/%d queues=%d/%d",
			secondLease.closes, thirdLease.closes,
			len(adapter.pendingStageCleanup), len(adapter.pendingDependentStageCleanup))
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host transaction Close calls = %d, want 1", tx.closeCalls)
	}
	if err := adapter.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup dependency registry after transitive drain: %v", err)
	}
	if pending := adapter.cleanupDependencies.Pending(); pending != 0 {
		t.Fatalf("pending cleanup obligations = %d, want 0", pending)
	}
}

type blockingHostReadTransaction struct {
	*partialNestedStageArrayTransaction
	entered chan struct{}
	release chan struct{}
}

func (tx *blockingHostReadTransaction) Read(context.Context, HostArgumentLocation) (Value, error) {
	close(tx.entered)
	<-tx.release
	return Value{inner: runtime.Nothing()}, nil
}

func TestHostAdapterCloseWaitsForActiveOperationAndRejectsNewOnes(t *testing.T) {
	tx := &blockingHostReadTransaction{
		partialNestedStageArrayTransaction: &partialNestedStageArrayTransaction{bridgeTestTransaction: &bridgeTestTransaction{}},
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}

	readResult := make(chan error, 1)
	go func() {
		_, err := adapter.Read(context.Background(), location)
		readResult <- err
	}()
	select {
	case <-tx.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("Read did not enter the underlying Host transaction")
	}

	closeResult := make(chan error, 1)
	go func() { closeResult <- adapter.Close() }()

	deadline := time.After(5 * time.Second)
	for {
		adapter.mu.Lock()
		requested := adapter.closeRequested
		inProgress := adapter.closeInProgress
		active := adapter.activeOperations
		adapter.mu.Unlock()
		if requested && inProgress {
			if active != 1 {
				t.Fatalf("active operations while Read is blocked = %d, want 1", active)
			}
			break
		}
		select {
		case <-deadline:
			t.Fatal("Close did not request shutdown while Read was active")
		case <-time.After(time.Millisecond):
		}
	}

	if _, err := adapter.Read(context.Background(), location); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("Read admitted after Close request: error = %v, want ErrInvalidHostArgumentTransaction", err)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("underlying Host Close ran while Read was active: calls=%d", tx.closeCalls)
	}

	close(tx.release)
	select {
	case err := <-readResult:
		if err != nil {
			t.Fatalf("active Read failed after release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("active Read did not finish after release")
	}
	select {
	case err := <-closeResult:
		if err != nil {
			t.Fatalf("Close after active Read completed: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not resume after active Read completed")
	}
	if tx.closeCalls != 1 {
		t.Fatalf("underlying Host Close calls = %d, want 1", tx.closeCalls)
	}
}

type reentrantHostCleanupLease struct {
	onClose func() error
	closes int
}

func (lease *reentrantHostCleanupLease) Close() error {
	lease.closes++
	if lease.onClose != nil {
		return lease.onClose()
	}
	return nil
}

type reentrantHostCleanupOwner struct {
	lease runtime.ObjectReferenceLease
}

func (owner *reentrantHostCleanupOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return owner.lease, nil
}

func TestHostAdapterCloseDefersCleanupRegisteredByReleaseCallback(t *testing.T) {
	tx := &partialNestedStageArrayTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}

	// Prepare an independent retryable obligation that the Release callback
	// will register after Close has detached its current clone-cleanup batch.
	deferredErr := makePendingCloneCleanupForTest(t, &orderedRetryOwner{
		lease: &orderedRetryLease{id: "callback-registered", calls: new([]string)},
	})

	callbackLease := &reentrantHostCleanupLease{}
	callbackLease.onClose = func() error {
		adapter.retainPendingCloneCleanup(deferredErr)
		return nil
	}
	initialErr := makePendingCloneCleanupForTest(t, &reentrantHostCleanupOwner{lease: callbackLease})
	adapter.retainPendingCloneCleanup(initialErr)

	firstErr := adapter.Close()
	if !errors.Is(firstErr, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("first Close error = %v, want cleanup registered during Close rejection", firstErr)
	}
	if callbackLease.closes != 1 {
		t.Fatalf("Release callback calls = %d, want 1", callbackLease.closes)
	}
	if len(adapter.pendingCloneCleanup) != 1 || len(adapter.pendingCloneCleanupTokens) != 1 {
		t.Fatalf("callback-registered clone obligations = %d/%d, want 1/1", len(adapter.pendingCloneCleanup), len(adapter.pendingCloneCleanupTokens))
	}
	if adapter.pendingCloneCleanupTokens[0] == nil || adapter.pendingCloneCleanupTokens[0].Owner() != hostCleanupOwnerClone {
		t.Fatalf("callback-registered token owner = %q, want %q", adapter.pendingCloneCleanupTokens[0].Owner(), hostCleanupOwnerClone)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("underlying Host Close calls after callback registration = %d, want 0", tx.closeCalls)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("second Close after draining callback-registered obligation: %v", err)
	}
	if callbackLease.closes != 1 {
		t.Fatalf("initial Release callback repeated = %d, want 1", callbackLease.closes)
	}
	if len(adapter.pendingCloneCleanup) != 0 || len(adapter.pendingCloneCleanupTokens) != 0 {
		t.Fatalf("pending clone cleanup after retry = %d/%d, want 0/0", len(adapter.pendingCloneCleanup), len(adapter.pendingCloneCleanupTokens))
	}
	if tx.closeCalls != 1 {
		t.Fatalf("underlying Host Close calls = %d, want 1", tx.closeCalls)
	}
}

func TestHostAdapterCloseDefersStageCleanupRegisteredByReleaseCallback(t *testing.T) {
	for _, tc := range []struct {
		name string
		register func(*publicHostArgumentTransactionAdapter)
		queueLen func(*publicHostArgumentTransactionAdapter) int
		tokenOwner string
	}{
		{
			name: "stage",
			register: func(adapter *publicHostArgumentTransactionAdapter) {
				adapter.retainPendingStageCleanup(runtime.Nothing())
			},
			queueLen: func(adapter *publicHostArgumentTransactionAdapter) int {
				return len(adapter.pendingStageCleanup)
			},
			tokenOwner: hostCleanupOwnerStage,
		},
		{
			name: "dependent-stage",
			register: func(adapter *publicHostArgumentTransactionAdapter) {
				adapter.retainPendingDependentStageCleanup(runtime.Nothing(), nil)
			},
			queueLen: func(adapter *publicHostArgumentTransactionAdapter) int {
				return len(adapter.pendingDependentStageCleanup)
			},
			tokenOwner: hostCleanupOwnerDependentStage,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx := &partialNestedStageArrayTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
			adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
			callbackLease := &reentrantHostCleanupLease{
				onClose: func() error {
					tc.register(adapter)
					return nil
				},
			}
			initialErr := makePendingCloneCleanupForTest(t, &reentrantHostCleanupOwner{lease: callbackLease})
			adapter.retainPendingCloneCleanup(initialErr)

			if err := adapter.Close(); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
				t.Fatalf("first Close = %v, want reentrant cleanup registration rejection", err)
			}
			if got := tc.queueLen(adapter); got != 1 {
				t.Fatalf("callback-registered queue length = %d, want 1", got)
			}
			var tokens []*interpreter.CleanupDependencyToken
			switch tc.name {
			case "stage":
				tokens = adapter.pendingStageCleanupTokens
			case "dependent-stage":
				tokens = adapter.pendingDependentStageCleanupTokens
			}
			if len(tokens) != 1 || tokens[0] == nil || tokens[0].Owner() != tc.tokenOwner {
				t.Fatalf("callback-registered tokens = %#v, want one token owned by %q", tokens, tc.tokenOwner)
			}
			if tx.closeCalls != 0 {
				t.Fatalf("underlying Host Close calls after callback registration = %d, want 0", tx.closeCalls)
			}
			if err := adapter.Close(); err != nil {
				t.Fatalf("second Close after draining callback-registered %s cleanup: %v", tc.name, err)
			}
			if tx.closeCalls != 1 {
				t.Fatalf("underlying Host Close calls = %d, want 1", tx.closeCalls)
			}
		})
	}
}

func TestHostAdapterRetainsDependentStagePayloadWhenDependencyLinkFails(t *testing.T) {
	tx := &partialNestedStageArrayTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{
		transaction: tx,
		cleanupDependencies: interpreter.NewCleanupDependencyRegistry(),
	}
	prerequisite, err := adapter.cleanupDependencies.Register(hostCleanupOwnerClone)
	if err != nil {
		t.Fatalf("register prerequisite token: %v", err)
	}
	if !prerequisite.Complete() {
		t.Fatal("complete prerequisite token: want successful completion")
	}

	// A completed prerequisite is stale and cannot be linked. The Stage
	// snapshot still owns resources, so registration failure must not discard
	// its payload or silently permit the Host Close barrier.
	retainErr := adapter.retainPendingDependentStageCleanup(runtime.Nothing(), prerequisite)
	if !errors.Is(retainErr, interpreter.ErrCleanupDependencyUnknown) {
		t.Fatalf("dependent Stage retention error = %v, want ErrCleanupDependencyUnknown", retainErr)
	}
	if got := len(adapter.pendingDependentStageCleanup); got != 1 {
		t.Fatalf("dependent Stage payload count = %d, want 1", got)
	}
	if got := len(adapter.pendingDependentStageCleanupTokens); got != 1 {
		t.Fatalf("dependent Stage token count = %d, want 1", got)
	}
	token := adapter.pendingDependentStageCleanupTokens[0]
	if token == nil || token.Owner() != hostCleanupOwnerDependentStage {
		t.Fatalf("dependent Stage token = %#v, want registered dependent Stage owner", token)
	}
	if adapter.cleanupDependencyErr == nil {
		t.Fatal("cleanupDependencyErr is nil, want failed dependency link recorded")
	}

	closeErr := adapter.Close()
	if !errors.Is(closeErr, interpreter.ErrCleanupDependencyUnknown) {
		t.Fatalf("Close error = %v, want the original stale-prerequisite dependency error", closeErr)
	}
	if err := adapter.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("registry invariant after rejected dependency link: %v", err)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("underlying Host Close calls = %d, want 0 after failed dependency link", tx.closeCalls)
	}
}

type blockingHostCleanupLease struct {
	entered chan struct{}
	release chan struct{}
	closes  int
}

func (lease *blockingHostCleanupLease) Close() error {
	lease.closes++
	close(lease.entered)
	<-lease.release
	return nil
}

type blockingHostCleanupOwner struct {
	lease runtime.ObjectReferenceLease
}

func (owner *blockingHostCleanupOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return owner.lease, nil
}

// Close is serialized while a cleanup callback is running. A competing Close
// must fail fast instead of executing the same cleanup batch or Host callback.
func TestHostAdapterConcurrentCloseIsRejectedDuringCleanup(t *testing.T) {
	lease := &blockingHostCleanupLease{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	cloneErr := makePendingCloneCleanupForTest(t, &blockingHostCleanupOwner{lease: lease})
	tx := &partialNestedStageArrayTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	adapter.retainPendingCloneCleanup(cloneErr)

	firstClose := make(chan error, 1)
	go func() {
		firstClose <- adapter.Close()
	}()

	select {
	case <-lease.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first Close did not enter the pending cleanup callback")
	}

	if err := adapter.Close(); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("concurrent Close error = %v, want ErrInvalidHostArgumentTransaction", err)
	}
	if _, err := adapter.Read(context.Background(), runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("Read during Close error = %v, want ErrInvalidHostArgumentTransaction", err)
	}
	if lease.closes != 1 || tx.closeCalls != 0 {
		t.Fatalf("during first Close: lease closes=%d Host Close calls=%d, want 1/0",
			lease.closes, tx.closeCalls)
	}

	close(lease.release)
	select {
	case err := <-firstClose:
		if err != nil {
			t.Fatalf("first Close after releasing cleanup callback: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first Close did not finish after cleanup callback was released")
	}
	if lease.closes != 1 || tx.closeCalls != 1 {
		t.Fatalf("final calls: lease closes=%d Host Close calls=%d, want 1/1",
			lease.closes, tx.closeCalls)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("Close after adapter became closed: %v", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("repeated Close invoked Host Close again: calls=%d, want 1", tx.closeCalls)
	}
}

type countingHostCleanupLease struct { closes int }

func (lease *countingHostCleanupLease) Close() error {
	lease.closes++
	return nil
}

func TestHostStageCleanupSchedulerRunsReadyTasksAndDefersBlockedPrerequisites(t *testing.T) {
	firstLease := &countingHostCleanupLease{}
	secondLease := &countingHostCleanupLease{}
	firstOwner := &panicOnceObjectReferenceOwner{lease: firstLease}
	secondOwner := &panicOnceObjectReferenceOwner{lease: secondLease}
	firstSnapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(firstOwner))
	if err != nil { t.Fatalf("prepare first Stage snapshot: %v", err) }
	secondSnapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(secondOwner))
	if err != nil { t.Fatalf("prepare second Stage snapshot: %v", err) }

	tx := &partialNestedStageArrayTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	adapter.retainPendingStageCleanup(firstSnapshot)
	adapter.retainPendingStageCleanup(secondSnapshot)
	firstToken := adapter.pendingStageCleanupTokens[0]
	secondToken := adapter.pendingStageCleanupTokens[1]
	if err := adapter.cleanupDependencies.AddCleanupDependency(firstToken, secondToken); err != nil {
		t.Fatalf("register Stage cleanup dependency: %v", err)
	}

	// Exercise the public lifecycle boundary: Close must run the ready
	// dependent cleanup, retain its blocked prerequisite, and never close the
	// underlying Host transaction while that prerequisite remains pending.
	if err := adapter.Close(); !errors.Is(err, interpreter.ErrCleanupDependencyBlocked) {
		t.Fatalf("first adapter Close = %v, want blocked prerequisite", err)
	}
	if firstLease.closes != 1 || secondLease.closes != 0 {
		t.Fatalf("first Close releases = %d/%d, want ready dependent only (1/0)", firstLease.closes, secondLease.closes)
	}
	if len(adapter.pendingStageCleanup) != 1 || len(adapter.pendingStageCleanupTokens) != 1 ||
		adapter.pendingStageCleanupTokens[0] != secondToken {
		t.Fatalf("blocked Stage task was not retained: payloads=%d tokens=%d", len(adapter.pendingStageCleanup), len(adapter.pendingStageCleanupTokens))
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host transaction Close calls while prerequisite is pending = %d, want 0", tx.closeCalls)
	}
	if !secondToken.CanComplete() {
		t.Fatal("Stage prerequisite did not become ready after dependent cleanup")
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("second adapter Close after prerequisite became ready: %v", err)
	}
	if secondLease.closes != 1 || len(adapter.pendingStageCleanup) != 0 {
		t.Fatalf("second Close releases=%d pending=%d, want 1/0", secondLease.closes, len(adapter.pendingStageCleanup))
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host transaction Close calls after all cleanup drained = %d, want 1", tx.closeCalls)
	}
	if err := adapter.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup registry invariant after scheduler passes: %v", err)
	}
}
