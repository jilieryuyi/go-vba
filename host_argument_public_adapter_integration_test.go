package govba_test

import (
	"context"
	"errors"
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

// This test intentionally lives in package govba_test: it verifies the
// documented public Host ByRef surface without importing internal packages.
type publicAliasStore struct {
	value       govba.Value
	beginCount  int
	readCount   int
	stageCount  int
	commitCount int
	locations   []govba.HostArgumentLocation
}

type publicAliasCoordinator struct{ store *publicAliasStore }

func (c *publicAliasCoordinator) Identity() string { return "public-alias-coordinator" }

func (c *publicAliasCoordinator) Begin(_ context.Context, domain string, locations []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	if domain != "document-1" {
		return nil, errors.New("unexpected transaction domain")
	}
	c.store.beginCount++
	c.store.locations = append([]govba.HostArgumentLocation(nil), locations...)
	return &publicAliasTransaction{store: c.store, staged: c.store.value.Clone()}, nil
}

type publicAliasTransaction struct {
	store  *publicAliasStore
	staged govba.Value
	closed bool
}

func (tx *publicAliasTransaction) Read(context.Context, govba.HostArgumentLocation) (govba.Value, error) {
	tx.store.readCount++
	return tx.staged.Clone(), nil
}
func (tx *publicAliasTransaction) Stage(_ context.Context, _ govba.HostArgumentLocation, value govba.Value) error {
	tx.store.stageCount++
	tx.staged = value.Clone()
	return nil
}
func (tx *publicAliasTransaction) Commit(context.Context) error {
	tx.store.value = tx.staged.Clone()
	tx.store.commitCount++
	return nil
}
func (*publicAliasTransaction) Rollback(context.Context) error { return nil }
func (tx *publicAliasTransaction) Close() error {
	if tx.closed { return errors.New("transaction closed twice") }
	tx.closed = true
	return nil
}

type publicAliasReference struct {
	coordinator govba.HostArgumentTransactionCoordinator
	location    govba.HostArgumentLocation
}

func (*publicAliasReference) Read() (govba.Value, error) { return govba.Empty(), nil }
func (*publicAliasReference) Write(govba.Value) error    { return nil }
func (r *publicAliasReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	return r.coordinator, "document-1", r.location, nil
}

func TestExternalSessionHostByRefAdapterCommitsAliasedLocationsOnce(t *testing.T) {
	store := &publicAliasStore{value: govba.Long(1)}
	coordinator := &publicAliasCoordinator{store: store}
	firstLocation, err := govba.NewHostArgumentLocation("sheet1!A1", "first-handle")
	if err != nil { t.Fatal(err) }
	aliasLocation, err := govba.NewHostArgumentLocation("sheet1!A1", "alias-handle")
	if err != nil { t.Fatal(err) }

	session := govba.NewSession()
	source := `Public Sub UpdateAlias(ByRef first As Long, ByRef second As Long)
    first = first + 10
    second = second + 20
End Sub`
	if err := session.RegisterModule("PublicAdapter", source); err != nil { t.Fatal(err) }

	first := &publicAliasReference{coordinator: coordinator, location: firstLocation}
	alias := &publicAliasReference{coordinator: coordinator, location: aliasLocation}
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(context.Background(), "PublicAdapter", "UpdateAlias", []govba.HostProcedureArgument{
		{Reference: first, Value: govba.Empty()},
		{Reference: alias, Value: govba.Empty()},
	})
	if err != nil { t.Fatalf("invoke through public adapter: %v", err) }

	got, err := store.value.Int64()
	if err != nil || got != 31 {
		t.Fatalf("committed aliased value = %d, err = %v; want 31", got, err)
	}
	if store.beginCount != 1 || store.commitCount != 1 {
		t.Fatalf("transaction begin/commit = %d/%d; want 1/1", store.beginCount, store.commitCount)
	}
	if len(store.locations) != 1 || store.locations[0].Handle() != "first-handle" {
		t.Fatalf("canonical transaction locations = %#v; want first alias handle only", store.locations)
	}
	if store.stageCount == 0 {
		t.Fatal("VBA updates were not staged")
	}
}
