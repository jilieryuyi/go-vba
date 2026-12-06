package govba

import (
	"context"
	"errors"
	"testing"
)

func TestHostArgumentTransactionOperationRequestReserveAndResolve(t *testing.T) {
	location, err := NewHostArgumentLocation("sheet!A1", new(int))
	if err != nil { t.Fatal(err) }
	id, err := NewHostArgumentTransactionOperationID("request-1")
	if err != nil { t.Fatal(err) }
	request, err := NewHostArgumentTransactionOperationRequest(id, HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "excel-adapter",
		DomainIdentity: "workbook-1",
		OperationKind: "procedure-call",
		Locations: []HostArgumentLocation{location},
		Metadata: []byte("module=Sheet1;procedure=Update"),
	})
	if err != nil { t.Fatal(err) }
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	first, created, err := request.Reserve(registry)
	if err != nil { t.Fatal(err) }
	if !created || first.State != HostArgumentTransactionResolutionPrepared { t.Fatalf("first reserve = %+v, created=%v", first, created) }
	second, created, err := request.Reserve(registry)
	if err != nil { t.Fatal(err) }
	if created || second != first { t.Fatalf("duplicate reserve = %+v, created=%v", second, created) }
	resolver, err := NewHostArgumentTransactionRegistryResolver(registry)
	if err != nil { t.Fatal(err) }
	resolved, err := request.Resolve(resolver, context.Background())
	if err != nil { t.Fatal(err) }
	if resolved != first { t.Fatalf("resolved = %+v, want %+v", resolved, first) }
}

func TestHostArgumentTransactionOperationRequestDetectsMutation(t *testing.T) {
	location, err := NewHostArgumentLocation("sheet!A1", new(int))
	if err != nil { t.Fatal(err) }
	id, err := NewHostArgumentTransactionOperationID("request-mutation")
	if err != nil { t.Fatal(err) }
	request, err := NewHostArgumentTransactionOperationRequest(id, HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "excel-adapter",
		DomainIdentity: "workbook-1",
		OperationKind: "procedure-call",
		Locations: []HostArgumentLocation{location},
	})
	if err != nil { t.Fatal(err) }
	request.Metadata = []byte("changed")
	if err := request.Validate(); !errors.Is(err, ErrHostArgumentTransactionFingerprintMismatch) {
		t.Fatalf("mutated request error = %v", err)
	}
}

func TestHostArgumentTransactionOperationRequestRejectsInvalidOperationID(t *testing.T) {
	location, err := NewHostArgumentLocation("sheet!A1", new(int))
	if err != nil { t.Fatal(err) }
	_, err = NewHostArgumentTransactionOperationRequest("", HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "excel-adapter",
		DomainIdentity: "workbook-1",
		OperationKind: "procedure-call",
		Locations: []HostArgumentLocation{location},
	})
	if !errors.Is(err, ErrInvalidHostArgumentOperationID) {
		t.Fatalf("invalid operation ID error = %v", err)
	}
}
