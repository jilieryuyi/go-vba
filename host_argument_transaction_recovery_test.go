package govba

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type recoveryLookupFixture struct {
	resolution HostArgumentTransactionResolution
	lookupCalls int
	resolveCalls int
	panicValue any
}

func (f *recoveryLookupFixture) LookupHostArgumentTransaction(
	ctx context.Context,
	domain string,
	operationID HostArgumentTransactionOperationID,
	fingerprint string,
) (HostArgumentTransactionResolution, error) {
	f.lookupCalls++
	if f.panicValue != nil { panic(f.panicValue) }
	if err := ctx.Err(); err != nil { return HostArgumentTransactionResolution{}, err }
	if domain != "workbook" || operationID != f.resolution.OperationID || fingerprint != f.resolution.Fingerprint {
		return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionFingerprintMismatch
	}
	return f.resolution, nil
}

func (f *recoveryLookupFixture) ResolveHostArgumentTransaction(
	context.Context, string, HostArgumentTransactionOperationID, string,
) (HostArgumentTransactionResolution, error) {
	f.resolveCalls++
	return HostArgumentTransactionResolution{}, errors.New("mutating resolver must not be used by Lookup")
}

func TestHostArgumentTransactionOperationRequestLookupIsReadOnly(t *testing.T) {
	id, err := NewHostArgumentTransactionOperationID("lookup-operation")
	if err != nil { t.Fatal(err) }
	location := HostArgumentLocation{identity:"sheet1!A1", handle:"opaque"}
	request, err := NewHostArgumentTransactionOperationRequest(id, HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity:"coordinator", DomainIdentity:"workbook", OperationKind:"invoke",
		Locations:[]HostArgumentLocation{location},
	})
	if err != nil { t.Fatal(err) }
	fingerprint := request.Fingerprint
	fixture := &recoveryLookupFixture{resolution:HostArgumentTransactionResolution{
		State:HostArgumentTransactionResolutionCommitDecided,
		OperationID:id, Fingerprint:fingerprint, CommitDecisionRecorded:true,
	}}
	got, err := request.Lookup(fixture, context.Background())
	if err != nil { t.Fatal(err) }
	if got.State != HostArgumentTransactionResolutionCommitDecided {
		t.Fatalf("lookup state = %q, want CommitDecided", got.State)
	}
	if fixture.lookupCalls != 1 || fixture.resolveCalls != 0 {
		t.Fatalf("lookup calls = %d, Resolve calls = %d; want 1 and 0", fixture.lookupCalls, fixture.resolveCalls)
	}
}

func TestHostArgumentTransactionOperationRequestLookupHandlesPanicAndCancellation(t *testing.T) {
	id, err := NewHostArgumentTransactionOperationID("lookup-operation")
	if err != nil { t.Fatal(err) }
	location := HostArgumentLocation{identity:"sheet1!A1", handle:"opaque"}
	request, err := NewHostArgumentTransactionOperationRequest(id, HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity:"coordinator", DomainIdentity:"workbook", OperationKind:"invoke",
		Locations:[]HostArgumentLocation{location},
	})
	if err != nil { t.Fatal(err) }
	fingerprint := request.Fingerprint
	fixture := &recoveryLookupFixture{resolution:HostArgumentTransactionResolution{
		State:HostArgumentTransactionResolutionUnknown, OperationID:id, Fingerprint:fingerprint,
	}}
	fixture.panicValue = errors.New("lookup panic")
	if _, err := request.Lookup(fixture, context.Background()); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("panic lookup error = %v", err)
	}
	fixture.panicValue = nil
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := fixture.lookupCalls
	if _, err := request.Lookup(fixture, ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled lookup error = %v", err)
	}
	if fixture.lookupCalls != calls { t.Fatal("cancelled lookup called adapter") }
}

func TestNewHostArgumentTransactionOperationIDTrimsAndRejectsEmpty(t *testing.T) {
	id, err := NewHostArgumentTransactionOperationID("  request-2026-0001  ")
	if err != nil { t.Fatal(err) }
	if id.String() != "request-2026-0001" { t.Fatalf("ID = %q", id) }
	for _, value := range []string{"", "  \t\n ", "operation\nforged", "operation\u0000id", strings.Repeat("x", maxHostArgumentTransactionOperationIDBytes+1)} {
		if _, err := NewHostArgumentTransactionOperationID(value); !errors.Is(err, ErrInvalidHostArgumentOperationID) {
			t.Fatalf("value %q error = %v, want ErrInvalidHostArgumentOperationID", value, err)
		}
	}
}

func TestValidateHostArgumentTransactionRecoveryRequest(t *testing.T) {
	validID, err := NewHostArgumentTransactionOperationID("operation-1")
	if err != nil { t.Fatal(err) }
	validFingerprint := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if err := ValidateHostArgumentTransactionRecoveryRequest("workbook", validID, validFingerprint); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
	cases := []struct {
		name string
		domain string
		id HostArgumentTransactionOperationID
		fingerprint string
		want error
	}{
		{name:"empty domain", domain:" ", id:validID, fingerprint:validFingerprint, want:ErrInvalidHostArgumentOperationID},
		{name:"domain leading whitespace", domain:" workbook", id:validID, fingerprint:validFingerprint, want:ErrInvalidHostArgumentOperationID},
		{name:"domain control character", domain:"work\nbook", id:validID, fingerprint:validFingerprint, want:ErrInvalidHostArgumentOperationID},
		{name:"domain too long", domain:strings.Repeat("d", maxHostArgumentTransactionDomainIdentityBytes+1), id:validID, fingerprint:validFingerprint, want:ErrInvalidHostArgumentOperationID},
		{name:"empty ID", domain:"workbook", id:" ", fingerprint:validFingerprint, want:ErrInvalidHostArgumentOperationID},
		{name:"untrimmed ID", domain:"workbook", id:" operation-1 ", fingerprint:validFingerprint, want:ErrInvalidHostArgumentOperationID},
		{name:"short fingerprint", domain:"workbook", id:validID, fingerprint:"abcd", want:ErrInvalidHostArgumentTransactionFingerprint},
		{name:"uppercase fingerprint", domain:"workbook", id:validID, fingerprint:"0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF", want:ErrInvalidHostArgumentTransactionFingerprint},
		{name:"non hexadecimal fingerprint", domain:"workbook", id:validID, fingerprint:"zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz", want:ErrInvalidHostArgumentTransactionFingerprint},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateHostArgumentTransactionRecoveryRequest(test.domain, test.id, test.fingerprint)
			if !errors.Is(err, test.want) { t.Fatalf("error = %v, want %v", err, test.want) }
		})
	}
}

func TestValidateHostArgumentTransactionRecoveryText(t *testing.T) {
	cases := []struct {
		name string
		value string
		max int
		wantErr bool
	}{
		{name: "valid opaque value", value: "audit-system:txn-42", max: 64},
		{name: "empty", value: " ", max: 64, wantErr: true},
		{name: "leading whitespace", value: " audit", max: 64, wantErr: true},
		{name: "embedded newline", value: "audit\nforged", max: 64, wantErr: true},
		{name: "over limit", value: strings.Repeat("x", 65), max: 64, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateHostArgumentRecoveryText(tc.value, "test value", tc.max)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
