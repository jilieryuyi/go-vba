package govba

import (
	"context"
	"errors"
	"testing"
)

type idempotentRequestTestCoordinator struct {
	identity string
	result HostArgumentTransactionBeginResult
	err error
	calls int
	gotID HostArgumentTransactionOperationID
	gotFingerprint string
}

func (c *idempotentRequestTestCoordinator) Identity() string { return c.identity }
func (c *idempotentRequestTestCoordinator) Begin(context.Context, string, []HostArgumentLocation) (HostArgumentTransaction, error) {
	return nil, errors.New("legacy Begin must not be called")
}
func (c *idempotentRequestTestCoordinator) BeginHostArgumentTransaction(
	_ context.Context, _ string, _ []HostArgumentLocation, id HostArgumentTransactionOperationID, fingerprint string,
) (HostArgumentTransactionBeginResult, error) {
	c.calls++
	c.gotID, c.gotFingerprint = id, fingerprint
	return c.result, c.err
}

type idempotentRequestTestTransaction struct{}
func (idempotentRequestTestTransaction) Read(context.Context, HostArgumentLocation) (Value, error) { return Value{}, nil }
func (idempotentRequestTestTransaction) Stage(context.Context, HostArgumentLocation, Value) error { return nil }
func (idempotentRequestTestTransaction) Commit(context.Context) error { return nil }
func (idempotentRequestTestTransaction) Rollback(context.Context) error { return nil }
func (idempotentRequestTestTransaction) Close() error { return nil }

func newIdempotentRequestTestRequest(t *testing.T) HostArgumentTransactionOperationRequest {
	t.Helper()
	location, err := NewHostArgumentLocation("sheet!A1", new(int))
	if err != nil { t.Fatal(err) }
	id, err := NewHostArgumentTransactionOperationID("idempotent-begin-1")
	if err != nil { t.Fatal(err) }
	request, err := NewHostArgumentTransactionOperationRequest(id, HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "test-coordinator", DomainIdentity: "workbook-1",
		OperationKind: "procedure-call", Locations: []HostArgumentLocation{location},
	})
	if err != nil { t.Fatal(err) }
	return request
}

func TestHostArgumentTransactionOperationRequestBeginPassesStableIdentity(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	tx := idempotentRequestTestTransaction{}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionPrepared,
				OperationID: request.OperationID, Fingerprint: request.Fingerprint,
			},
		},
	}
	result, err := request.Begin(nil, coordinator)
	if err != nil { t.Fatal(err) }
	if result.Transaction == nil || coordinator.calls != 1 { t.Fatalf("result=%+v calls=%d", result, coordinator.calls) }
	if coordinator.gotID != request.OperationID || coordinator.gotFingerprint != request.Fingerprint {
		t.Fatalf("coordinator received id=%q fingerprint=%q", coordinator.gotID, coordinator.gotFingerprint)
	}
}

func TestHostArgumentTransactionOperationRequestBeginAcceptsTerminalResolution(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID, Fingerprint: request.Fingerprint, ResultToken: "result-1",
			},
			Reused: true,
		},
	}
	result, err := request.Begin(context.Background(), coordinator)
	if err != nil { t.Fatal(err) }
	if result.Transaction != nil || !result.Reused || result.Resolution.State != HostArgumentTransactionResolutionCommitted {
		t.Fatalf("unexpected terminal result: %+v", result)
	}
}

func TestHostArgumentTransactionOperationRequestBeginRejectsInvalidCoordinatorResult(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionPrepared,
				OperationID: request.OperationID, Fingerprint: request.Fingerprint,
			},
		},
	}
	if _, err := request.Begin(context.Background(), coordinator); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("missing transaction error = %v", err)
	}
	coordinator.identity = "different-coordinator"
	if _, err := request.Begin(context.Background(), coordinator); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("coordinator identity mismatch = %v", err)
	}
}

type idempotentRequestPanicCoordinator struct{}
func (idempotentRequestPanicCoordinator) Identity() string { panic("identity panic") }
func (idempotentRequestPanicCoordinator) Begin(context.Context, string, []HostArgumentLocation) (HostArgumentTransaction, error) {
	return nil, errors.New("legacy Begin must not run")
}
func (idempotentRequestPanicCoordinator) BeginHostArgumentTransaction(context.Context, string, []HostArgumentLocation, HostArgumentTransactionOperationID, string) (HostArgumentTransactionBeginResult, error) {
	return HostArgumentTransactionBeginResult{}, errors.New("idempotent Begin must not run")
}

func TestHostArgumentTransactionOperationRequestBeginContainsIdentityPanic(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	if _, err := request.Begin(context.Background(), idempotentRequestPanicCoordinator{}); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("identity panic error = %v", err)
	}
}
