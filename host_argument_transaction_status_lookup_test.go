package govba

import (
	"context"
	"errors"
	"testing"
)

func TestHostArgumentTransactionRegistryStatusLookupIsReadOnly(t *testing.T) {
	id, err := NewHostArgumentTransactionOperationID("registry-lookup")
	if err != nil { t.Fatal(err) }
	location := HostArgumentLocation{identity:"sheet1!A1", handle:"opaque"}
	request, err := NewHostArgumentTransactionOperationRequest(id, HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity:"coordinator", DomainIdentity:"workbook", OperationKind:"invoke",
		Locations:[]HostArgumentLocation{location},
	})
	if err != nil { t.Fatal(err) }
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	if _, created, err := request.Reserve(registry); err != nil || !created {
		t.Fatalf("Reserve created=%t err=%v", created, err)
	}
	before, err := registry.CompareAndTransition(
		request.DomainIdentity, request.OperationID, request.Fingerprint,
		HostArgumentTransactionResolutionPrepared, HostArgumentTransactionResolutionCommitDecided, "",
	)
	if err != nil { t.Fatal(err) }
	lookup, err := NewHostArgumentTransactionRegistryStatusLookup(registry)
	if err != nil { t.Fatal(err) }
	got, err := request.Lookup(lookup, context.Background())
	if err != nil { t.Fatal(err) }
	if got.State != HostArgumentTransactionResolutionCommitDecided || !got.CommitDecisionRecorded {
		t.Fatalf("lookup = %+v, want CommitDecided with durable decision", got)
	}
	after, err := registry.Get(request.DomainIdentity, request.OperationID, request.Fingerprint)
	if err != nil { t.Fatal(err) }
	if after != before {
		t.Fatalf("read-only lookup changed registry state: before=%+v after=%+v", before, after)
	}
}

func TestHostArgumentTransactionRegistryStatusLookupRejectsMissingMismatchAndCancellation(t *testing.T) {
	id, err := NewHostArgumentTransactionOperationID("registry-lookup")
	if err != nil { t.Fatal(err) }
	fingerprint := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	registry := NewMemoryHostArgumentTransactionOperationRegistry()
	lookup, err := NewHostArgumentTransactionRegistryStatusLookup(registry)
	if err != nil { t.Fatal(err) }
	if _, err := lookup.LookupHostArgumentTransaction(context.Background(), "workbook", id, fingerprint); !errors.Is(err, ErrHostArgumentTransactionOperationNotFound) {
		t.Fatalf("missing lookup error = %v", err)
	}
	if _, _, err := registry.Reserve("workbook", id, fingerprint); err != nil { t.Fatal(err) }
	otherFingerprint := "1123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if _, err := lookup.LookupHostArgumentTransaction(context.Background(), "workbook", id, otherFingerprint); !errors.Is(err, ErrHostArgumentTransactionFingerprintMismatch) {
		t.Fatalf("fingerprint mismatch error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := lookup.LookupHostArgumentTransaction(ctx, "workbook", id, fingerprint); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled lookup error = %v", err)
	}
}
