package govba_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

// orderedCoordinator/orderedTransaction record the adapter boundary without
// changing the conformance store's atomicity behavior.
type orderedCoordinator struct {
	inner  *conformanceCoordinator
	events *[]string
}

func (c *orderedCoordinator) Identity() string { return c.inner.Identity() }

func (c *orderedCoordinator) Begin(ctx context.Context, domain string, locations []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	*c.events = append(*c.events, "Begin")
	tx, err := c.inner.Begin(ctx, domain, locations)
	if err != nil {
		return tx, err
	}
	return &orderedTransaction{inner: tx, events: c.events}, nil
}

type orderedTransaction struct {
	inner  govba.HostArgumentTransaction
	events *[]string
}

func (tx *orderedTransaction) Read(ctx context.Context, location govba.HostArgumentLocation) (govba.Value, error) {
	*tx.events = append(*tx.events, "Read:"+location.Identity())
	return tx.inner.Read(ctx, location)
}

func (tx *orderedTransaction) Stage(ctx context.Context, location govba.HostArgumentLocation, value govba.Value) error {
	*tx.events = append(*tx.events, "Stage:"+location.Identity())
	return tx.inner.Stage(ctx, location, value)
}

func (tx *orderedTransaction) ReadArray(ctx context.Context, location govba.HostArgumentLocation) (govba.Value, govba.HostArrayArgumentMetadata, error) {
	*tx.events = append(*tx.events, "ReadArray:"+location.Identity())
	arrayTx := tx.inner.(govba.HostArgumentArrayTransaction)
	return arrayTx.ReadArray(ctx, location)
}

func (tx *orderedTransaction) StageArray(ctx context.Context, location govba.HostArgumentLocation, value govba.Value, metadata govba.HostArrayArgumentMetadata) error {
	*tx.events = append(*tx.events, "StageArray:"+location.Identity())
	arrayTx := tx.inner.(govba.HostArgumentArrayTransaction)
	return arrayTx.StageArray(ctx, location, value, metadata)
}

func (tx *orderedTransaction) Commit(ctx context.Context) error {
	*tx.events = append(*tx.events, "Commit")
	return tx.inner.Commit(ctx)
}

func (tx *orderedTransaction) Rollback(ctx context.Context) error {
	*tx.events = append(*tx.events, "Rollback")
	return tx.inner.Rollback(ctx)
}

func (tx *orderedTransaction) Close() error {
	*tx.events = append(*tx.events, "Close")
	return tx.inner.Close()
}

type orderedReference struct {
	*conformanceReference
	coordinator *orderedCoordinator
}

func (r *orderedReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	return r.coordinator, r.domain, r.location, nil
}

type orderedArrayReference struct {
	*conformanceArrayReference
	coordinator *orderedCoordinator
}

func (r *orderedArrayReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	return r.coordinator, r.domain, r.location, nil
}

func TestExternalSessionMixedScalarArrayCallbacksFollowArgumentOrderAndCleanup(t *testing.T) {
	stageFailure := errors.New("array stage rejected")
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(10)); err != nil {
		t.Fatal(err)
	}

	store := &conformanceStore{
		values:        map[string]govba.Value{"doc:cell:A1": govba.Long(5)},
		versions:      map[string]uint64{"doc:cell:A1": 1, "doc:array:B1": 1},
		arrayValues:   map[string]govba.Value{"doc:array:B1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: bounds}},
		stageArrayErr: stageFailure,
	}
	events := make([]string, 0, 8)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}

	scalarLocation, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil {
		t.Fatal(err)
	}
	arrayLocation, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil {
		t.Fatal(err)
	}
	scalarRef := &orderedReference{
		conformanceReference: &conformanceReference{coordinator: coordinator.inner, domain: "document-1", location: scalarLocation},
		coordinator: coordinator,
	}
	arrayRef := &orderedArrayReference{
		conformanceArrayReference: &conformanceArrayReference{
			conformanceReference: &conformanceReference{coordinator: coordinator.inner, domain: "document-1", location: arrayLocation},
			metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
		},
		coordinator: coordinator,
	}

	session := govba.NewSession()
	source := `Public Sub ChangeBoth(ByRef scalar As Long, ByRef values() As Long)
    scalar = 99
    values(0) = 88
End Sub`
	if err := session.RegisterModule("MixedCallbackOrder", source); err != nil {
		t.Fatal(err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "MixedCallbackOrder", "ChangeBoth", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: scalarRef},
		{Value: govba.Empty(), Reference: arrayRef},
	})
	if !errors.Is(err, stageFailure) {
		t.Fatalf("invocation error = %v, want array Stage failure", err)
	}

	wantEvents := []string{
		"Begin",
		"Read:doc:cell:A1",
		"ReadArray:doc:array:B1",
		"Stage:doc:cell:A1",
		"StageArray:doc:array:B1",
		"Rollback",
		"Close",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("adapter callback order = %#v, want %#v", events, wantEvents)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	scalar, _ := store.values["doc:cell:A1"].Int64()
	array, _ := store.arrayValues["doc:array:B1"].ArrayAt([]int64{0})
	arrayElement, _ := array.Int64()
	if scalar != 5 || arrayElement != 10 {
		t.Fatalf("partial Host publication: scalar=%d array[0]=%d, want 5 and 10", scalar, arrayElement)
	}
	if store.versions["doc:cell:A1"] != 1 || store.versions["doc:array:B1"] != 1 {
		t.Fatalf("Host versions changed after failed mixed staging: %#v", store.versions)
	}
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}
