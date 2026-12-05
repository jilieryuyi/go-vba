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

func TestExternalSessionMixedArrayScalarCallbacksFollowReverseArgumentOrder(t *testing.T) {
	stageFailure := errors.New("scalar stage rejected")
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(10)); err != nil { t.Fatal(err) }

	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(5)},
		versions: map[string]uint64{"doc:cell:A1": 1, "doc:array:B1": 1},
		arrayValues: map[string]govba.Value{"doc:array:B1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: bounds}},
		stageErr: stageFailure,
	}
	events := make([]string, 0, 8)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
	scalarLocation, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	arrayLocation, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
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
	source := `Public Sub ChangeBoth(ByRef values() As Long, ByRef scalar As Long)
    values(0) = 88
    scalar = 99
End Sub`
	if err := session.RegisterModule("ReverseMixedCallbackOrder", source); err != nil { t.Fatal(err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "ReverseMixedCallbackOrder", "ChangeBoth", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: arrayRef},
		{Value: govba.Empty(), Reference: scalarRef},
	})
	if !errors.Is(err, stageFailure) { t.Fatalf("invocation error = %v, want scalar Stage failure", err) }

	wantEvents := []string{
		"Begin",
		"ReadArray:doc:array:B1",
		"Read:doc:cell:A1",
		"StageArray:doc:array:B1",
		"Stage:doc:cell:A1",
		"Rollback",
		"Close",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("adapter callback order = %#v, want %#v", events, wantEvents)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	scalar, _ := store.values["doc:cell:A1"].Int64()
	element, err := store.arrayValues["doc:array:B1"].ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	arrayElement, _ := element.Int64()
	if scalar != 5 || arrayElement != 10 { t.Fatalf("partial Host publication: scalar=%d array[0]=%d, want 5 and 10", scalar, arrayElement) }
	if store.versions["doc:cell:A1"] != 1 || store.versions["doc:array:B1"] != 1 { t.Fatalf("Host versions changed after failed mixed staging: %#v", store.versions) }
	if store.beginCalls != 1 || store.commitCalls != 0 || store.rollbackCalls != 1 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/0/1/1", store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}

func TestExternalSessionMixedArrayScalarSuccessfulCommitPreservesCallbackOrder(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil { t.Fatal(err) }
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(10)); err != nil { t.Fatal(err) }

	store := &conformanceStore{
		values: map[string]govba.Value{"doc:cell:A1": govba.Long(5)},
		versions: map[string]uint64{"doc:cell:A1": 1, "doc:array:B1": 1},
		arrayValues: map[string]govba.Value{"doc:array:B1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{"doc:array:B1": {ElementDefault: govba.Long(0), Bounds: bounds}},
	}
	events := make([]string, 0, 8)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
	scalarLocation, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	arrayLocation, err := govba.NewHostArgumentLocation("doc:array:B1", "opaque-B1")
	if err != nil { t.Fatal(err) }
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
	source := `Public Sub ChangeBoth(ByRef values() As Long, ByRef scalar As Long)
    values(0) = 88
    scalar = 99
End Sub`
	if err := session.RegisterModule("SuccessfulMixedCallbackOrder", source); err != nil { t.Fatal(err) }
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "SuccessfulMixedCallbackOrder", "ChangeBoth", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: arrayRef},
		{Value: govba.Empty(), Reference: scalarRef},
	})
	if err != nil { t.Fatalf("invoke mixed scalar/array transaction: %v", err) }

	wantEvents := []string{
		"Begin",
		"ReadArray:doc:array:B1",
		"Read:doc:cell:A1",
		"StageArray:doc:array:B1",
		"Stage:doc:cell:A1",
		"Commit",
		"Close",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("adapter callback order = %#v, want %#v", events, wantEvents)
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	scalar, _ := store.values["doc:cell:A1"].Int64()
	element, err := store.arrayValues["doc:array:B1"].ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	arrayElement, _ := element.Int64()
	if scalar != 99 || arrayElement != 88 { t.Fatalf("committed values: scalar=%d array[0]=%d, want 99 and 88", scalar, arrayElement) }
	if store.versions["doc:cell:A1"] != 2 || store.versions["doc:array:B1"] != 2 { t.Fatalf("committed versions = %#v, want both locations at version 2", store.versions) }
	if store.beginCalls != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/1/0/1", store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


type orderedIdentityArrayReference struct {
	*orderedArrayReference
}

func (r *orderedIdentityArrayReference) ArgumentReferenceIdentity() string {
	return r.location.Identity()
}

func (r *orderedIdentityArrayReference) ArrayStorageIdentity() string {
	return r.location.Identity()
}

func TestExternalSessionDeduplicatesAliasedArrayByRefLocation(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(10)); err != nil {
		t.Fatal(err)
	}

	store := &conformanceStore{
		versions: map[string]uint64{"doc:array:A1": 1},
		arrayValues: map[string]govba.Value{"doc:array:A1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
			"doc:array:A1": {ElementDefault: govba.Long(0), Bounds: bounds},
		},
	}
	events := make([]string, 0, 8)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
	location, err := govba.NewHostArgumentLocation("doc:array:A1", "opaque-array-A1")
	if err != nil {
		t.Fatal(err)
	}
	base := &conformanceArrayReference{
		conformanceReference: &conformanceReference{
			coordinator: coordinator.inner,
			domain: "document-1",
			location: location,
		},
		metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
	}
	alias := &orderedIdentityArrayReference{
		orderedArrayReference: &orderedArrayReference{
			conformanceArrayReference: base,
			coordinator: coordinator,
		},
	}

	session := govba.NewSession()
	source := `Public Sub IncrementArrayAliases(ByRef firstValues() As Long, ByRef secondValues() As Long)
    firstValues(0) = firstValues(0) + 1
    secondValues(0) = secondValues(0) + 1
End Sub`
	if err := session.RegisterModule("ExternalArrayAlias", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "ExternalArrayAlias", "IncrementArrayAliases", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: alias},
		{Value: govba.Empty(), Reference: alias},
	})
	if err != nil {
		t.Fatalf("invoke aliased array procedure: %v", err)
	}

	wantEvents := []string{
		"Begin",
		"ReadArray:doc:array:A1",
		"StageArray:doc:array:A1",
		"Commit",
		"Close",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("adapter callback order = %#v, want %#v", events, wantEvents)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	element, err := store.arrayValues["doc:array:A1"].ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, _ := element.Int64()
	if value != 12 {
		t.Fatalf("aliased array element = %d, want 12", value)
	}
	if store.versions["doc:array:A1"] != 2 {
		t.Fatalf("aliased array version = %d, want one increment", store.versions["doc:array:A1"])
	}
	if store.beginCalls != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/1/0/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


func TestExternalSessionDeduplicatesDistinctArrayWrappersWithSameIdentity(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(20)); err != nil {
		t.Fatal(err)
	}

	store := &conformanceStore{
		versions: map[string]uint64{"doc:array:C1": 4},
		arrayValues: map[string]govba.Value{"doc:array:C1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
			"doc:array:C1": {ElementDefault: govba.Long(0), Bounds: bounds},
		},
	}
	events := make([]string, 0, 8)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
	location, err := govba.NewHostArgumentLocation("doc:array:C1", "opaque-array-C1")
	if err != nil {
		t.Fatal(err)
	}
	makeReference := func() *orderedIdentityArrayReference {
		base := &conformanceArrayReference{
			conformanceReference: &conformanceReference{
				coordinator: coordinator.inner,
				domain: "document-1",
				location: location,
			},
			metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
		}
		return &orderedIdentityArrayReference{
			orderedArrayReference: &orderedArrayReference{
				conformanceArrayReference: base,
				coordinator: coordinator,
			},
		}
	}
	firstWrapper := makeReference()
	secondWrapper := makeReference()
	if firstWrapper == secondWrapper {
		t.Fatal("test setup reused the same wrapper object")
	}

	session := govba.NewSession()
	source := `Public Sub UpdateArrayWrappers(ByRef firstValues() As Long, ByRef secondValues() As Long)
    firstValues(0) = firstValues(0) + 3
    secondValues(0) = secondValues(0) + 4
End Sub`
	if err := session.RegisterModule("DistinctArrayWrappers", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "DistinctArrayWrappers", "UpdateArrayWrappers", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: firstWrapper},
		{Value: govba.Empty(), Reference: secondWrapper},
	})
	if err != nil {
		t.Fatalf("invoke distinct aliased wrappers: %v", err)
	}

	wantEvents := []string{
		"Begin",
		"ReadArray:doc:array:C1",
		"StageArray:doc:array:C1",
		"Commit",
		"Close",
	}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("adapter callback order = %#v, want %#v", events, wantEvents)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	element, err := store.arrayValues["doc:array:C1"].ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, _ := element.Int64()
	if value != 27 {
		t.Fatalf("aliased array element = %d, want 27", value)
	}
	if store.versions["doc:array:C1"] != 5 {
		t.Fatalf("aliased array version = %d, want 5", store.versions["doc:array:C1"])
	}
	if store.beginCalls != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
		t.Fatalf("lifecycle = Begin:%d Commit:%d Rollback:%d Close:%d, want 1/1/0/1",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


type invalidArrayStorageIdentityReference struct {
	*orderedArrayReference
	storageIdentity string
}

func (r *invalidArrayStorageIdentityReference) ArgumentReferenceIdentity() string {
	return r.location.Identity()
}

func (r *invalidArrayStorageIdentityReference) ArrayStorageIdentity() string {
	return r.storageIdentity
}

func TestExternalSessionRejectsInvalidArrayStorageIdentityBeforeTransaction(t *testing.T) {
	for _, testCase := range []struct {
		name             string
		storageIdentity  string
	}{
		{name: "empty"},
		{name: "mismatch", storageIdentity: "doc:array:OTHER"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
			arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
			if err != nil {
				t.Fatal(err)
			}
			if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(31)); err != nil {
				t.Fatal(err)
			}
			store := &conformanceStore{
				versions: map[string]uint64{"doc:array:D1": 7},
				arrayValues: map[string]govba.Value{"doc:array:D1": arrayValue},
				arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
					"doc:array:D1": {ElementDefault: govba.Long(0), Bounds: bounds},
				},
			}
			events := make([]string, 0, 4)
			coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
			location, err := govba.NewHostArgumentLocation("doc:array:D1", "opaque-array-D1")
			if err != nil {
				t.Fatal(err)
			}
			base := &conformanceArrayReference{
				conformanceReference: &conformanceReference{
					coordinator: coordinator.inner,
					domain: "document-1",
					location: location,
				},
				metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
			}
			reference := &invalidArrayStorageIdentityReference{
				orderedArrayReference: &orderedArrayReference{
					conformanceArrayReference: base,
					coordinator: coordinator,
				},
				storageIdentity: testCase.storageIdentity,
			}

			session := govba.NewSession()
			source := `Public Sub TouchArray(ByRef values() As Long)
    values(0) = 99
End Sub`
			if err := session.RegisterModule("InvalidArrayIdentity", source); err != nil {
				t.Fatalf("register module: %v", err)
			}
			_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "InvalidArrayIdentity", "TouchArray", []govba.HostProcedureArgument{
				{Value: govba.Empty(), Reference: reference},
			})
			if err == nil {
				t.Fatal("invocation succeeded with invalid array storage identity")
			}
			if len(events) != 0 {
				t.Fatalf("adapter callbacks before identity rejection = %#v, want none", events)
			}

			store.mu.Lock()
			defer store.mu.Unlock()
			element, readErr := store.arrayValues["doc:array:D1"].ArrayAt([]int64{0})
			if readErr != nil {
				t.Fatal(readErr)
			}
			value, _ := element.Int64()
			if value != 31 || store.versions["doc:array:D1"] != 7 {
				t.Fatalf("Host array changed after preflight rejection: value=%d version=%d", value, store.versions["doc:array:D1"])
			}
			if store.beginCalls != 0 || store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 0 {
				t.Fatalf("transaction lifecycle after preflight rejection = Begin:%d Commit:%d Rollback:%d Close:%d, want all zero",
					store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
			}
		})
	}
}


type panickingArrayStorageIdentityReference struct {
	*orderedArrayReference
	calls int
}

func (r *panickingArrayStorageIdentityReference) ArgumentReferenceIdentity() string {
	return r.location.Identity()
}

func (r *panickingArrayStorageIdentityReference) ArrayStorageIdentity() string {
	r.calls++
	panic(errors.New("array identity callback failure"))
}

func TestExternalSessionContainsArrayStorageIdentityPanicBeforeTransaction(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(41)); err != nil {
		t.Fatal(err)
	}
	store := &conformanceStore{
		versions: map[string]uint64{"doc:array:P1": 9},
		arrayValues: map[string]govba.Value{"doc:array:P1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
			"doc:array:P1": {ElementDefault: govba.Long(0), Bounds: bounds},
		},
	}
	events := make([]string, 0, 4)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
	location, err := govba.NewHostArgumentLocation("doc:array:P1", "opaque-array-P1")
	if err != nil {
		t.Fatal(err)
	}
	base := &conformanceArrayReference{
		conformanceReference: &conformanceReference{
			coordinator: coordinator.inner,
			domain: "document-1",
			location: location,
		},
		metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
	}
	reference := &panickingArrayStorageIdentityReference{
		orderedArrayReference: &orderedArrayReference{
			conformanceArrayReference: base,
			coordinator: coordinator,
		},
	}

	session := govba.NewSession()
	source := `Public Sub TouchArray(ByRef values() As Long)
    values(0) = 100
End Sub`
	if err := session.RegisterModule("PanickingArrayIdentity", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "PanickingArrayIdentity", "TouchArray", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: reference},
	})
	if err == nil {
		t.Fatal("invocation succeeded after ArrayStorageIdentity panicked")
	}
	if reference.calls != 1 {
		t.Fatalf("ArrayStorageIdentity calls = %d, want exactly one", reference.calls)
	}
	if len(events) != 0 {
		t.Fatalf("adapter callbacks after identity panic = %#v, want none", events)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	element, err := store.arrayValues["doc:array:P1"].ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, _ := element.Int64()
	if value != 41 || store.versions["doc:array:P1"] != 9 {
		t.Fatalf("Host array changed after identity panic: value=%d version=%d", value, store.versions["doc:array:P1"])
	}
	if store.beginCalls != 0 || store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 0 {
		t.Fatalf("transaction lifecycle after identity panic = Begin:%d Commit:%d Rollback:%d Close:%d, want all zero",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


func TestExternalSessionRejectsAliasedArrayMetadataIncompatibleWithSecondDeclaration(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 0}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(51)); err != nil {
		t.Fatal(err)
	}
	store := &conformanceStore{
		versions: map[string]uint64{"doc:array:M1": 3},
		arrayValues: map[string]govba.Value{"doc:array:M1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
			"doc:array:M1": {ElementDefault: govba.Long(0), Bounds: bounds},
		},
	}
	events := make([]string, 0, 4)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
	location, err := govba.NewHostArgumentLocation("doc:array:M1", "opaque-array-M1")
	if err != nil {
		t.Fatal(err)
	}
	makeReference := func() *orderedIdentityArrayReference {
		base := &conformanceArrayReference{
			conformanceReference: &conformanceReference{
				coordinator: coordinator.inner,
				domain: "document-1",
				location: location,
			},
			metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
		}
		return &orderedIdentityArrayReference{
			orderedArrayReference: &orderedArrayReference{
				conformanceArrayReference: base,
				coordinator: coordinator,
			},
		}
	}

	session := govba.NewSession()
	source := `Public Sub ConflictingArrayDeclarations(ByRef numbers() As Long, ByRef labels() As String)
    numbers(0) = numbers(0) + 1
    labels(0) = "changed"
End Sub`
	if err := session.RegisterModule("ArrayMetadataConflict", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "ArrayMetadataConflict", "ConflictingArrayDeclarations", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: makeReference()},
		{Value: govba.Empty(), Reference: makeReference()},
	})
	if err == nil {
		t.Fatal("invocation succeeded with one array location bound to incompatible element declarations")
	}
	if len(events) != 0 {
		t.Fatalf("adapter callbacks after declaration mismatch = %#v, want none", events)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	element, err := store.arrayValues["doc:array:M1"].ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, _ := element.Int64()
	if value != 51 || store.versions["doc:array:M1"] != 3 {
		t.Fatalf("Host array changed after metadata mismatch: value=%d version=%d", value, store.versions["doc:array:M1"])
	}
	if store.beginCalls != 0 || store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 0 {
		t.Fatalf("transaction lifecycle after metadata mismatch = Begin:%d Commit:%d Rollback:%d Close:%d, want all zero",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


func TestExternalSessionRejectsAliasedArrayRankMismatchBeforeTransaction(t *testing.T) {
	bounds := []govba.ArrayBound{{Lower: 0, Upper: 1}}
	arrayValue, err := govba.ArrayWithBounds(bounds, govba.Long(0))
	if err != nil {
		t.Fatal(err)
	}
	if err := arrayValue.SetArrayAt([]int64{0}, govba.Long(61)); err != nil {
		t.Fatal(err)
	}
	store := &conformanceStore{
		versions: map[string]uint64{"doc:array:R1": 6},
		arrayValues: map[string]govba.Value{"doc:array:R1": arrayValue},
		arrayMetadata: map[string]govba.HostArrayArgumentMetadata{
			"doc:array:R1": {ElementDefault: govba.Long(0), Bounds: bounds},
		},
	}
	events := make([]string, 0, 4)
	coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
	location, err := govba.NewHostArgumentLocation("doc:array:R1", "opaque-array-R1")
	if err != nil {
		t.Fatal(err)
	}
	makeReference := func() *orderedIdentityArrayReference {
		base := &conformanceArrayReference{
			conformanceReference: &conformanceReference{
				coordinator: coordinator.inner,
				domain: "document-1",
				location: location,
			},
			metadata: govba.HostArrayArgumentMetadata{ElementDefault: govba.Long(0), Bounds: bounds},
		}
		return &orderedIdentityArrayReference{
			orderedArrayReference: &orderedArrayReference{
				conformanceArrayReference: base,
				coordinator: coordinator,
			},
		}
	}

	session := govba.NewSession()
	source := `Public Sub ConflictingArrayRanks(ByRef values() As Long, ByRef matrix(,) As Long)
    values(0) = values(0) + 1
End Sub`
	if err := session.RegisterModule("ArrayRankConflict", source); err != nil {
		t.Fatalf("register module: %v", err)
	}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "ArrayRankConflict", "ConflictingArrayRanks", []govba.HostProcedureArgument{
		{Value: govba.Empty(), Reference: makeReference()},
		{Value: govba.Empty(), Reference: makeReference()},
	})
	if err == nil {
		t.Fatal("invocation succeeded with one rank-1 array aliased to rank-2 parameter")
	}
	if len(events) != 0 {
		t.Fatalf("adapter callbacks after rank mismatch = %#v, want none", events)
	}

	store.mu.Lock()
	defer store.mu.Unlock()
	element, err := store.arrayValues["doc:array:R1"].ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, _ := element.Int64()
	if value != 61 || store.versions["doc:array:R1"] != 6 {
		t.Fatalf("Host array changed after rank mismatch: value=%d version=%d", value, store.versions["doc:array:R1"])
	}
	if store.beginCalls != 0 || store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 0 {
		t.Fatalf("transaction lifecycle after rank mismatch = Begin:%d Commit:%d Rollback:%d Close:%d, want all zero",
			store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
	}
}


type countedDescriptorReference struct {
	*orderedReference
	calls int
	panicOnDescribe bool
}

func (r *countedDescriptorReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	r.calls++
	if r.panicOnDescribe {
		panic("descriptor callback failure")
	}
	return r.coordinator, r.domain, r.location, nil
}

func TestExternalSessionSamplesTransactionDescriptorOnceAndContainsPanic(t *testing.T) {
	for _, panicOnDescribe := range []bool{false, true} {
		name := "success"
		if panicOnDescribe {
			name = "panic"
		}
		t.Run(name, func(t *testing.T) {
			store := &conformanceStore{
				values: map[string]govba.Value{"doc:cell:DESC": govba.Long(12)},
				versions: map[string]uint64{"doc:cell:DESC": 2},
			}
			events := make([]string, 0, 4)
			coordinator := &orderedCoordinator{inner: &conformanceCoordinator{store: store}, events: &events}
			location, err := govba.NewHostArgumentLocation("doc:cell:DESC", "opaque-DESC")
			if err != nil {
				t.Fatal(err)
			}
			base := &orderedReference{
				conformanceReference: &conformanceReference{coordinator: coordinator.inner, domain: "document-1", location: location},
				coordinator: coordinator,
			}
			reference := &countedDescriptorReference{orderedReference: base, panicOnDescribe: panicOnDescribe}

			session := govba.NewSession()
			source := `Public Sub Increment(ByRef value As Long)
    value = value + 1
End Sub`
			if err := session.RegisterModule("DescriptorSampling", source); err != nil {
				t.Fatal(err)
			}
			_, _, invokeErr := session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "DescriptorSampling", "Increment", []govba.HostProcedureArgument{
				{Value: govba.Empty(), Reference: reference},
			})
			if reference.calls != 1 {
				t.Fatalf("transaction descriptor callback calls = %d, want exactly one", reference.calls)
			}
			if panicOnDescribe {
				if invokeErr == nil {
					t.Fatal("invocation succeeded after descriptor callback panic")
				}
				if len(events) != 0 {
					t.Fatalf("transaction callbacks after descriptor panic = %#v, want none", events)
				}
				store.mu.Lock()
				defer store.mu.Unlock()
				value, _ := store.values["doc:cell:DESC"].Int64()
				if value != 12 || store.versions["doc:cell:DESC"] != 2 {
					t.Fatalf("Host value/version changed after descriptor panic: %d/%d", value, store.versions["doc:cell:DESC"])
				}
				if store.beginCalls != 0 || store.commitCalls != 0 || store.rollbackCalls != 0 || store.closeCalls != 0 {
					t.Fatalf("transaction lifecycle after descriptor panic = %d/%d/%d/%d, want all zero",
						store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
				}
				return
			}
			if invokeErr != nil {
				t.Fatalf("invoke: %v", invokeErr)
			}
			store.mu.Lock()
			defer store.mu.Unlock()
			value, _ := store.values["doc:cell:DESC"].Int64()
			if value != 13 || store.versions["doc:cell:DESC"] != 3 {
				t.Fatalf("committed Host value/version = %d/%d, want 13/3", value, store.versions["doc:cell:DESC"])
			}
			if store.beginCalls != 1 || store.commitCalls != 1 || store.rollbackCalls != 0 || store.closeCalls != 1 {
				t.Fatalf("transaction lifecycle = %d/%d/%d/%d, want 1/1/0/1",
					store.beginCalls, store.commitCalls, store.rollbackCalls, store.closeCalls)
			}
		})
	}
}
