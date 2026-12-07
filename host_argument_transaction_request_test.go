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

type hostArgumentTransactionRecoveryFunc func(context.Context, string, HostArgumentTransactionOperationID, string) (HostArgumentTransactionResolution, error)

func (f hostArgumentTransactionRecoveryFunc) ResolveHostArgumentTransaction(
	ctx context.Context,
	domain string,
	operationID HostArgumentTransactionOperationID,
	fingerprint string,
) (HostArgumentTransactionResolution, error) {
	return f(ctx, domain, operationID, fingerprint)
}

func TestHostArgumentTransactionResolveValidatesDurableResolution(t *testing.T) {
	location, err := NewHostArgumentLocation("sheet!A1", new(int))
	if err != nil { t.Fatal(err) }
	id, err := NewHostArgumentTransactionOperationID("resolve-validation")
	if err != nil { t.Fatal(err) }
	request, err := NewHostArgumentTransactionOperationRequest(id, HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "excel-adapter",
		DomainIdentity: "workbook-1",
		OperationKind: "procedure-call",
		Locations: []HostArgumentLocation{location},
	})
	if err != nil { t.Fatal(err) }

	valid := []struct {
		name string
		resolution HostArgumentTransactionResolution
	}{
		{name: "prepared", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionPrepared}},
		{name: "commit decided", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionCommitDecided, CommitDecisionRecorded: true}},
		{name: "committed", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionCommitted, CommitDecisionRecorded: true}},
		{name: "aborted with evidence", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionAborted, AbortEvidenceAuthority: "host-journal", AbortEvidenceReference: "entry-42"}},
		{name: "unknown before decision", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionUnknown}},
		{name: "unknown after decision", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionUnknown, CommitDecisionRecorded: true}},
	}
	for _, test := range valid {
		t.Run(test.name, func(t *testing.T) {
			resolution := test.resolution
			resolution.OperationID, resolution.Fingerprint = request.OperationID, request.Fingerprint
			got, err := request.Resolve(hostArgumentTransactionRecoveryFunc(func(context.Context, string, HostArgumentTransactionOperationID, string) (HostArgumentTransactionResolution, error) {
				return resolution, nil
			}), context.Background())
			if err != nil { t.Fatalf("Resolve rejected valid %s resolution: %v", test.name, err) }
			if got != resolution { t.Fatalf("resolution = %+v, want %+v", got, resolution) }
		})
	}

	invalid := []struct {
		name string
		resolution HostArgumentTransactionResolution
	}{
		{name: "wrong operation", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionPrepared, OperationID: "other"}},
		{name: "wrong fingerprint", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionPrepared, Fingerprint: "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"}},
		{name: "prepared with commit decision", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionPrepared, CommitDecisionRecorded: true}},
		{name: "commit decided without decision", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionCommitDecided}},
		{name: "committed without decision", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionCommitted}},
		{name: "aborted without evidence", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionAborted}},
		{name: "aborted after commit decision", resolution: HostArgumentTransactionResolution{State: HostArgumentTransactionResolutionAborted, CommitDecisionRecorded: true, AbortEvidenceAuthority: "journal", AbortEvidenceReference: "entry-1"}},
		{name: "unknown state", resolution: HostArgumentTransactionResolution{State: "invented"}},
	}
	for _, test := range invalid {
		t.Run("reject "+test.name, func(t *testing.T) {
			resolution := test.resolution
			if resolution.OperationID == "" { resolution.OperationID = request.OperationID }
			if resolution.Fingerprint == "" { resolution.Fingerprint = request.Fingerprint }
			_, err := request.Resolve(hostArgumentTransactionRecoveryFunc(func(context.Context, string, HostArgumentTransactionOperationID, string) (HostArgumentTransactionResolution, error) {
				return resolution, nil
			}), context.Background())
			if err == nil { t.Fatalf("Resolve accepted invalid %s resolution", test.name) }
		})
	}
}

func TestHostArgumentTransactionResolveDoesNotCallAdapterAfterCancellation(t *testing.T) {
	location, err := NewHostArgumentLocation("sheet!A1", new(int))
	if err != nil { t.Fatal(err) }
	id, err := NewHostArgumentTransactionOperationID("resolve-canceled")
	if err != nil { t.Fatal(err) }
	request, err := NewHostArgumentTransactionOperationRequest(id, HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "excel-adapter", DomainIdentity: "workbook-1",
		OperationKind: "procedure-call", Locations: []HostArgumentLocation{location},
	})
	if err != nil { t.Fatal(err) }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false
	_, err = request.Resolve(hostArgumentTransactionRecoveryFunc(func(context.Context, string, HostArgumentTransactionOperationID, string) (HostArgumentTransactionResolution, error) {
		called = true
		return HostArgumentTransactionResolution{}, nil
	}), ctx)
	if !errors.Is(err, context.Canceled) { t.Fatalf("Resolve error = %v, want context.Canceled", err) }
	if called { t.Fatal("recovery adapter was called after cancellation") }
}

func TestHostArgumentTransactionResolveContainsAdapterPanic(t *testing.T) {
	location, err := NewHostArgumentLocation("sheet!A1", new(int))
	if err != nil { t.Fatal(err) }
	id, err := NewHostArgumentTransactionOperationID("resolve-panic")
	if err != nil { t.Fatal(err) }
	request, err := NewHostArgumentTransactionOperationRequest(id, HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "excel-adapter", DomainIdentity: "workbook-1",
		OperationKind: "procedure-call", Locations: []HostArgumentLocation{location},
	})
	if err != nil { t.Fatal(err) }
	panicCause := errors.New("resolver transport panic")
	_, err = request.Resolve(hostArgumentTransactionRecoveryFunc(func(context.Context, string, HostArgumentTransactionOperationID, string) (HostArgumentTransactionResolution, error) {
		panic(panicCause)
	}), context.Background())
	if !errors.Is(err, ErrInvalidHostArgumentTransaction) || !errors.Is(err, panicCause) {
		t.Fatalf("Resolve error = %v, want invalid transaction and panic cause", err)
	}
}

