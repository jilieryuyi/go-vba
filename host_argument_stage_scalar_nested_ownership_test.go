package govba

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type scalarNestedUDTStageTransaction struct {
	*bridgeTestTransaction
	owner                 *retryScalarStageNativeOwner
	retainsDuringCallback int
	referenceObject       any
	arrayObject           any
	stageErr              error
	panicCallback         bool
	closeCalls            int
	stageCalls            int
}

func (tx *scalarNestedUDTStageTransaction) Stage(_ context.Context, _ HostArgumentLocation, value Value) error {
	tx.stageCalls++
	tx.retainsDuringCallback = tx.owner.retains
	var err error
	tx.referenceObject, err = nestedUDTObject(value.inner)
	if err != nil {
		return err
	}
	tx.arrayObject, err = nestedUDTArrayObject(value.inner)
	if err != nil {
		return err
	}
	if tx.panicCallback {
		panic("injected scalar Stage panic")
	}
	return tx.stageErr
}

func (tx *scalarNestedUDTStageTransaction) Close() error {
	tx.closeCalls++
	return nil
}

func TestPublicHostTransactionAdapterStageScalarNestedUDTUsesCallbackScopedNativeLeases(t *testing.T) {
	callbackErr := errors.New("injected scalar Stage callback error")
	for _, panicCallback := range []bool{false, true} {
		name := "callback error"
		if panicCallback {
			name = "callback panic"
		}
		t.Run(name, func(t *testing.T) {
			owner := &retryScalarStageNativeOwner{}
			source := makeNestedOwnedUDT(owner)
			baselineRetains, baselineReleases := owner.retains, owner.releases
			tx := &scalarNestedUDTStageTransaction{
				bridgeTestTransaction: &bridgeTestTransaction{},
				owner:                 owner,
				stageErr:              callbackErr,
				panicCallback:         panicCallback,
			}
			adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
			location := runtime.HostArgumentTransactionLocation{
				Identity: "sheet1!A1",
				Handle:   &struct{}{},
			}

			err := adapter.Stage(context.Background(), location, source)
			if err == nil {
				t.Fatal("Stage succeeded, want callback error")
			}
			if panicCallback {
				if !strings.Contains(err.Error(), "injected scalar Stage panic") {
					t.Fatalf("Stage panic error = %v, want recovered callback panic", err)
				}
			} else if !errors.Is(err, callbackErr) {
				t.Fatalf("Stage error = %v, want callback error", err)
			}
			if tx.retainsDuringCallback-baselineRetains != 2 {
				t.Fatalf("callback snapshot Retain delta = %d, want 2 nested object edges",
					tx.retainsDuringCallback-baselineRetains)
			}
			if tx.referenceObject != owner || tx.arrayObject != owner {
				t.Fatal("scalar Stage callback did not preserve nested UDT object identity")
			}
			if owner.releases-baselineReleases != 2 {
				t.Fatalf("callback snapshot Release delta = %d, want 2",
					owner.releases-baselineReleases)
			}
			if len(adapter.pendingStageCleanup) != 0 || len(adapter.pendingCloneCleanup) != 0 {
				t.Fatalf("unexpected pending cleanup queues: stage=%d clone=%d",
					len(adapter.pendingStageCleanup), len(adapter.pendingCloneCleanup))
			}
			if tx.closeCalls != 0 {
				t.Fatalf("Host Close calls before explicit teardown = %d, want 0", tx.closeCalls)
			}

			if err := adapter.Close(); err != nil {
				t.Fatalf("adapter Close: %v", err)
			}
			if tx.closeCalls != 1 {
				t.Fatalf("Host Close calls = %d, want 1", tx.closeCalls)
			}
			if err := runtime.CloseOwnedObjectReferences(source); err != nil {
				t.Fatalf("close caller-owned nested UDT: %v", err)
			}
			if owner.releases != owner.retains {
				t.Fatalf("final native Retain/Release counts = %d/%d, want balanced",
					owner.retains, owner.releases)
			}
		})
	}
}


func TestPublicHostTransactionAdapterStageScalarNestedUDTRetainsPartialCloneRollback(t *testing.T) {
	owner := &partialCloneFailureOwner{}
	source := makePartialCloneNestedOwnedUDT(owner)
	baselineRetains, baselineReleases := owner.retainCalls, owner.releases
	owner.failAt = baselineRetains + 2
	owner.releaseFailures = 1

	tx := &scalarNestedUDTStageTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		owner:                 &retryScalarStageNativeOwner{},
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	location := runtime.HostArgumentTransactionLocation{
		Identity: "sheet1!A1",
		Handle:   &struct{}{},
	}

	stageErr := adapter.Stage(context.Background(), location, source)
	if stageErr == nil || !strings.Contains(stageErr.Error(), "injected nested Retain failure") {
		t.Fatalf("Stage error = %v, want nested Retain failure", stageErr)
	}
	if tx.stageCalls != 0 {
		t.Fatalf("Host Stage callback calls = %d, want 0 after snapshot clone failure", tx.stageCalls)
	}
	if len(adapter.pendingCloneCleanup) != 1 {
		t.Fatalf("pending clone rollback handles = %d, want 1", len(adapter.pendingCloneCleanup))
	}
	if len(adapter.pendingStageCleanup) != 0 {
		t.Fatalf("pending Stage snapshot values = %d, want 0", len(adapter.pendingStageCleanup))
	}
	if owner.releases-baselineReleases != 0 {
		t.Fatalf("successful rollback releases after injected failure = %d, want 0",
			owner.releases-baselineReleases)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls before rollback retry = %d, want 0", tx.closeCalls)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("adapter Close after partial clone rollback: %v", err)
	}
	if owner.releases-baselineReleases != 1 {
		t.Fatalf("rollback Release delta after retry = %d, want 1",
			owner.releases-baselineReleases)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after rollback retry = %d, want 1", tx.closeCalls)
	}
	if len(adapter.pendingCloneCleanup) != 0 {
		t.Fatalf("pending clone rollback handles after retry = %d, want 0", len(adapter.pendingCloneCleanup))
	}

	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close caller-owned nested UDT: %v", err)
	}
	if owner.releases != owner.retainCalls {
		t.Fatalf("final native Retain/Release counts = %d/%d, want balanced",
			owner.retainCalls, owner.releases)
	}
}


// retainingScalarStageTransaction models a Host adapter that keeps staged
// object-bearing values after Stage returns. It must acquire its own native
// references rather than retaining the callback-scoped snapshot.
type retainingScalarStageTransaction struct {
	*bridgeTestTransaction
	owner    *retryScalarStageNativeOwner
	retained runtime.Variant
	stageErr error
	closeCalls int
	rollbackCalls int
}

func (tx *retainingScalarStageTransaction) Stage(_ context.Context, _ HostArgumentLocation, value Value) error {
	owned, err := runtime.CloneOwnedObjectReferences(value.inner)
	if err != nil {
		return err
	}
	tx.retained = owned
	return tx.stageErr
}

func (tx *retainingScalarStageTransaction) Rollback(context.Context) error {
	tx.rollbackCalls++
	if tx.retained.Kind() == runtime.VariantEmpty {
		return nil
	}
	err := runtime.CloseOwnedObjectReferences(tx.retained)
	tx.retained = runtime.Variant{}
	return err
}

func (tx *retainingScalarStageTransaction) Close() error {
	tx.closeCalls++
	if tx.retained.Kind() == runtime.VariantEmpty {
		return nil
	}
	err := runtime.CloseOwnedObjectReferences(tx.retained)
	tx.retained = runtime.Variant{}
	return err
}

func TestPublicHostTransactionScalarStageHostRetentionOutlivesCallbackSnapshot(t *testing.T) {
	owner := &retryScalarStageNativeOwner{}
	source := makeNestedOwnedUDT(owner)
	baselineRetains, baselineReleases := owner.retains, owner.releases
	tx := &retainingScalarStageTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		owner: owner,
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
	location := runtime.HostArgumentTransactionLocation{
		Identity: "sheet1!A1",
		Handle: &struct{}{},
	}

	if err := adapter.Stage(context.Background(), location, source); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	// Two leases belong to the callback-scoped GoVBA snapshot and two belong
	// to the Host transaction's independently retained staging copy.
	if got := owner.retains-baselineRetains; got != 4 {
		t.Fatalf("native Retain delta after Stage = %d, want 4", got)
	}
	if got := owner.releases-baselineReleases; got != 2 {
		t.Fatalf("native Release delta after Stage = %d, want callback snapshot's 2", got)
	}
	if len(adapter.pendingStageCleanup) != 0 || len(adapter.pendingCloneCleanup) != 0 {
		t.Fatalf("unexpected adapter cleanup queues: stage=%d clone=%d",
			len(adapter.pendingStageCleanup), len(adapter.pendingCloneCleanup))
	}

	if err := adapter.Rollback(context.Background()); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if tx.rollbackCalls != 1 {
		t.Fatalf("Host Rollback calls = %d, want 1", tx.rollbackCalls)
	}
	if got := owner.releases-baselineReleases; got != 4 {
		t.Fatalf("native Release delta after Rollback = %d, want 4", got)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("adapter Close: %v", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls = %d, want 1", tx.closeCalls)
	}
	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close caller-owned source: %v", err)
	}
	if owner.releases != owner.retains {
		t.Fatalf("final native Retain/Release counts = %d/%d, want balanced",
			owner.retains, owner.releases)
	}
}
