package govba_test

import (
	"context"
	"errors"
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

type externalTransactionReference struct {
	coordinator govba.HostArgumentTransactionCoordinator
	domain      string
	location    govba.HostArgumentLocation
}

func (r *externalTransactionReference) Read() (govba.Value, error) { return govba.Long(1), nil }
func (r *externalTransactionReference) Write(govba.Value) error   { return nil }
func (r *externalTransactionReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	return r.coordinator, r.domain, r.location, nil
}

type externalTransactionCoordinator struct{}

func (externalTransactionCoordinator) Identity() string { return "test-coordinator" }
func (externalTransactionCoordinator) Begin(context.Context, string, []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	return externalTransaction{}, nil
}

type externalTransaction struct{}

func (externalTransaction) Read(context.Context, govba.HostArgumentLocation) (govba.Value, error) {
	return govba.Long(1), nil
}
func (externalTransaction) Stage(context.Context, govba.HostArgumentLocation, govba.Value) error {
	return nil
}
func (externalTransaction) Commit(context.Context) error   { return nil }
func (externalTransaction) Rollback(context.Context) error { return nil }
func (externalTransaction) Close() error                    { return nil }

var (
	_ govba.HostArgumentTransactionReference   = (*externalTransactionReference)(nil)
	_ govba.HostArgumentTransactionCoordinator = externalTransactionCoordinator{}
	_ govba.HostArgumentTransaction            = externalTransaction{}
)

func TestExternalAdapterCanConstructOpaqueTransactionLocation(t *testing.T) {
	handle := &struct{ key string }{key: "document-cell"}
	location, err := govba.NewHostArgumentLocation("sheet1!A1", handle)
	if err != nil {
		t.Fatalf("construct location: %v", err)
	}
	if location.Identity() != "sheet1!A1" {
		t.Fatalf("identity = %q", location.Identity())
	}
	if location.Handle() != handle {
		t.Fatal("opaque handle was not preserved")
	}
}

func TestExternalAdapterCannotConstructLocationWithoutIdentityOrHandle(t *testing.T) {
	if _, err := govba.NewHostArgumentLocation("", new(int)); !errors.Is(err, govba.ErrInvalidHostArgumentLocation) {
		t.Fatalf("empty identity error = %v", err)
	}
	if _, err := govba.NewHostArgumentLocation("location", nil); !errors.Is(err, govba.ErrInvalidHostArgumentLocation) {
		t.Fatalf("nil handle error = %v", err)
	}
}

func TestExternalTransactionCoordinatorReceivesScopedLocationSet(t *testing.T) {
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-token")
	if err != nil {
		t.Fatal(err)
	}
	coordinator := externalTransactionCoordinator{}
	tx, err := coordinator.Begin(context.Background(), "document-1", []govba.HostArgumentLocation{location})
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := tx.Read(context.Background(), location); err != nil {
		t.Fatalf("read: %v", err)
	}
	if err := tx.Stage(context.Background(), location, govba.Long(2)); err != nil {
		t.Fatalf("stage: %v", err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := tx.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}


type externalContextKey struct{}

type contextCapturingCoordinator struct { seen []any }
func (c *contextCapturingCoordinator) Identity() string { return "context-capturing-coordinator" }
func (c *contextCapturingCoordinator) Begin(ctx context.Context, _ string, _ []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	c.seen = append(c.seen, ctx.Value(externalContextKey{}))
	return &contextCapturingTransaction{coordinator:c}, nil
}
type contextCapturingTransaction struct { coordinator *contextCapturingCoordinator }
func (tx *contextCapturingTransaction) Read(ctx context.Context, _ govba.HostArgumentLocation) (govba.Value, error) {
	tx.coordinator.seen = append(tx.coordinator.seen, ctx.Value(externalContextKey{}))
	return govba.Long(1), nil
}
func (tx *contextCapturingTransaction) Stage(ctx context.Context, _ govba.HostArgumentLocation, _ govba.Value) error {
	tx.coordinator.seen = append(tx.coordinator.seen, ctx.Value(externalContextKey{}))
	return nil
}
func (tx *contextCapturingTransaction) Commit(ctx context.Context) error {
	tx.coordinator.seen = append(tx.coordinator.seen, ctx.Value(externalContextKey{}))
	return nil
}
func (*contextCapturingTransaction) Rollback(context.Context) error { return nil }
func (*contextCapturingTransaction) Close() error { return nil }

func TestExternalSessionContextAwareHostInvocationPropagatesContext(t *testing.T) {
	session := govba.NewSession()
	source := `Public Sub Increment(ByRef value As Long)
    value = value + 1
End Sub`
	if err := session.RegisterModule("ExternalContext", source); err != nil { t.Fatal(err) }
	location, err := govba.NewHostArgumentLocation("doc:cell:A1", "opaque-cell")
	if err != nil { t.Fatal(err) }
	coordinator := &contextCapturingCoordinator{}
	reference := &externalTransactionReference{coordinator:coordinator, domain:"document-1", location:location}
	marker := &struct{ id string }{id:"request-42"}
	ctx := context.WithValue(context.Background(), externalContextKey{}, marker)
	_, _, err = session.InvokePublicProcedureWithHostArgumentsContext(ctx, "ExternalContext", "Increment", []govba.HostProcedureArgument{
		{Value:govba.Empty(), Reference:reference},
	})
	if err != nil { t.Fatalf("invoke: %v", err) }
	if len(coordinator.seen) != 4 { t.Fatalf("context observations = %d, want Begin/Read/Stage/Commit", len(coordinator.seen)) }
	for i, got := range coordinator.seen {
		if got != marker { t.Fatalf("operation %d got context value %#v, want marker", i, got) }
	}
}
