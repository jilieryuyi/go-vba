package govba

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/interpreter"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type bridgeTestReference struct {
	coordinator HostArgumentTransactionCoordinator
	location HostArgumentLocation
	descriptorDomain string
	descriptorCalls int
}

func (r *bridgeTestReference) Read() (Value, error) { return Long(7), nil }
func (r *bridgeTestReference) Write(Value) error { return nil }
func (r *bridgeTestReference) HostArgumentTransactionDescriptor() (HostArgumentTransactionCoordinator, string, HostArgumentLocation, error) {
	r.descriptorCalls++
	domain := r.descriptorDomain
	if domain == "" { domain = "workbook" }
	return r.coordinator, domain, r.location, nil
}

type bridgeTestCoordinator struct {
	identityCalls int
	identity string
	transaction *bridgeTestTransaction
	beginErr error
	domain string
	locations []HostArgumentLocation
}

func (c *bridgeTestCoordinator) Identity() string {
	c.identityCalls++
	if c.identity != "" { return c.identity }
	return "bridge-test"
}
func (c *bridgeTestCoordinator) Begin(_ context.Context, domain string, locations []HostArgumentLocation) (HostArgumentTransaction, error) {
	c.domain = domain
	c.locations = append([]HostArgumentLocation(nil), locations...)
	return c.transaction, c.beginErr
}

type bridgeTestTransaction struct {
	readValue Value
	staged Value
	readLocation HostArgumentLocation
	stageLocation HostArgumentLocation
	readArrayValue Value
	readArrayMetadata HostArrayArgumentMetadata
	stagedArrayValue Value
	stagedArrayMetadata HostArrayArgumentMetadata
}

func (t *bridgeTestTransaction) Read(_ context.Context, location HostArgumentLocation) (Value, error) {
	t.readLocation = location
	return t.readValue, nil
}
func (t *bridgeTestTransaction) Stage(_ context.Context, location HostArgumentLocation, value Value) error {
	t.stageLocation = location
	t.staged = value
	return nil
}
func (t *bridgeTestTransaction) ReadArray(_ context.Context, location HostArgumentLocation) (Value, HostArrayArgumentMetadata, error) {
	t.readLocation = location
	return t.readArrayValue.Clone(), t.readArrayMetadata.Clone(), nil
}
func (t *bridgeTestTransaction) StageArray(_ context.Context, location HostArgumentLocation, value Value, metadata HostArrayArgumentMetadata) error {
	t.stageLocation = location
	t.stagedArrayValue = value.Clone()
	t.stagedArrayMetadata = metadata.Clone()
	return nil
}
func (*bridgeTestTransaction) Commit(context.Context) error { return nil }
func (*bridgeTestTransaction) Rollback(context.Context) error { return nil }
func (*bridgeTestTransaction) Close() error { return nil }

var _ HostArgumentArrayTransaction = (*bridgeTestTransaction)(nil)

type bridgeRecoveryCoordinator struct {
	*bridgeTestCoordinator
	resolution HostArgumentTransactionResolution
	resolveCalls int
	resolveErr error
	lookupCalls int
	lookupErr error
}

func (c *bridgeRecoveryCoordinator) LookupHostArgumentTransaction(
	ctx context.Context,
	domain string,
	operationID HostArgumentTransactionOperationID,
	fingerprint string,
) (HostArgumentTransactionResolution, error) {
	c.lookupCalls++
	if err := ctx.Err(); err != nil { return HostArgumentTransactionResolution{}, err }
	if domain != "workbook" { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionOperationNotFound }
	if fingerprint != c.resolution.Fingerprint { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionFingerprintMismatch }
	if c.lookupErr != nil { return HostArgumentTransactionResolution{}, c.lookupErr }
	return c.resolution, nil
}

func (c *bridgeRecoveryCoordinator) ResolveHostArgumentTransaction(
	ctx context.Context,
	domain string,
	operationID HostArgumentTransactionOperationID,
	fingerprint string,
) (HostArgumentTransactionResolution, error) {
	c.resolveCalls++
	if err := ctx.Err(); err != nil { return HostArgumentTransactionResolution{}, err }
	if domain != "workbook" { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionOperationNotFound }
	if fingerprint != c.resolution.Fingerprint { return HostArgumentTransactionResolution{}, ErrHostArgumentTransactionFingerprintMismatch }
	if c.resolveErr != nil { return HostArgumentTransactionResolution{}, c.resolveErr }
	return c.resolution, nil
}

func TestPublicHostTransactionAdapterBridgesRecoveryLookup(t *testing.T) {
	fingerprint := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	cases := []struct {
		name string
		state HostArgumentTransactionResolutionState
		commitDecision bool
		abortEvidence bool
		want runtime.HostArgumentOperationStatus
	}{
		{name:"prepared", state:HostArgumentTransactionResolutionPrepared, want:runtime.HostArgumentOperationStatusReserved},
		{name:"commit decided", state:HostArgumentTransactionResolutionCommitDecided, commitDecision:true, want:runtime.HostArgumentOperationStatusCommitDecided},
		{name:"committed", state:HostArgumentTransactionResolutionCommitted, commitDecision:true, want:runtime.HostArgumentOperationStatusCompleted},
		{name:"aborted", state:HostArgumentTransactionResolutionAborted, abortEvidence:true, want:runtime.HostArgumentOperationStatusAborted},
		{name:"unknown", state:HostArgumentTransactionResolutionUnknown, want:runtime.HostArgumentOperationStatusUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolution := HostArgumentTransactionResolution{
				State:tc.state, OperationID:"operation-bridge", Fingerprint:fingerprint,
				CommitDecisionRecorded:tc.commitDecision,
			}
			if tc.abortEvidence {
				resolution.AbortEvidenceAuthority = "transaction-log"
				resolution.AbortEvidenceReference = "audit-17"
			}
			coordinator := &bridgeRecoveryCoordinator{
				bridgeTestCoordinator:&bridgeTestCoordinator{identity:"bridge-recovery"},
				resolution:resolution,
			}
			adapter := &publicHostArgumentTransactionCoordinatorAdapter{coordinator:coordinator, identity:"bridge-recovery"}
			lookup := runtime.HostArgumentOperationLookup{Domain:"workbook", OperationID:"operation-bridge", Fingerprint:fingerprint}
			got, err := adapter.LookupOperation(context.Background(), lookup)
			if err != nil { t.Fatal(err) }
			if got.Status != tc.want || got.OperationID != lookup.OperationID || got.Fingerprint != fingerprint {
				t.Fatalf("lookup = %+v, want status %q", got, tc.want)
			}
			if coordinator.lookupCalls != 1 { t.Fatalf("lookup calls = %d, want 1", coordinator.lookupCalls) }; if coordinator.resolveCalls != 0 { t.Fatalf("mutating recovery calls = %d, want 0", coordinator.resolveCalls) }
		})
	}
}

func TestPublicHostTransactionAdapterRecoveryLookupMapsErrorsAndCancellation(t *testing.T) {
	fingerprint := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	coordinator := &bridgeRecoveryCoordinator{
		bridgeTestCoordinator:&bridgeTestCoordinator{identity:"bridge-recovery"},
		resolution:HostArgumentTransactionResolution{State:HostArgumentTransactionResolutionUnknown, OperationID:"operation-bridge", Fingerprint:fingerprint},
	}
	adapter := &publicHostArgumentTransactionCoordinatorAdapter{coordinator:coordinator, identity:"bridge-recovery"}
	lookup := runtime.HostArgumentOperationLookup{Domain:"workbook", OperationID:"operation-bridge", Fingerprint:fingerprint}
	coordinator.lookupErr = ErrHostArgumentTransactionOperationNotFound
	if _, err := adapter.LookupOperation(context.Background(), lookup); !errors.Is(err, runtime.ErrHostArgumentOperationNotFound) {
		t.Fatalf("not-found error = %v", err)
	}
	coordinator.lookupErr = ErrHostArgumentTransactionFingerprintMismatch
	if _, err := adapter.LookupOperation(context.Background(), lookup); !errors.Is(err, runtime.ErrHostArgumentOperationFingerprintMismatch) {
		t.Fatalf("fingerprint error = %v", err)
	}
	coordinator.lookupErr = nil
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := coordinator.lookupCalls
	if _, err := adapter.LookupOperation(ctx, lookup); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled lookup error = %v", err)
	}
	if coordinator.lookupCalls != calls { t.Fatal("cancelled lookup entered adapter status callback") }; if coordinator.resolveCalls != 0 { t.Fatal("read-only lookup invoked mutating recovery") }
}

func TestPublicHostTransactionAdapterBridgesDescriptorAndValues(t *testing.T) {
	handle := &struct{ id string }{id: "cell-A1"}
	location, err := NewHostArgumentLocation("sheet1!A1", handle)
	if err != nil { t.Fatal(err) }
	transaction := &bridgeTestTransaction{readValue: Long(41)}
	coordinator := &bridgeTestCoordinator{transaction: transaction}
	reference := &bridgeTestReference{coordinator: coordinator, location: location}

	adapted, err := adaptPublicHostArgumentReference(reference)
	if err != nil { t.Fatalf("adapt reference: %v", err) }
	descriptorProvider, ok := adapted.(runtime.HostArgumentTransactionReference)
	if !ok { t.Fatal("adapted reference does not expose runtime transaction descriptor") }
	identityProvider, ok := adapted.(runtime.ArgumentReferenceIdentity)
	if !ok { t.Fatal("transaction adapter does not expose canonical argument identity") }
	if identity := identityProvider.ArgumentReferenceIdentity(); identity != "sheet1!A1" {
		t.Fatalf("argument identity = %q, want canonical location identity", identity)
	}
	descriptor, err := descriptorProvider.HostArgumentTransactionDescriptor()
	if err != nil { t.Fatalf("descriptor: %v", err) }
	if descriptor.CoordinatorID != "bridge-test" || descriptor.DomainIdentity != "workbook" {
		t.Fatalf("descriptor identities = %q/%q", descriptor.CoordinatorID, descriptor.DomainIdentity)
	}
	if descriptor.Location.Identity != "sheet1!A1" || descriptor.Location.Handle != handle {
		t.Fatal("opaque location was not preserved across bridge")
	}
	if reference.descriptorCalls != 1 {
		t.Fatalf("transaction descriptor callback count = %d, want 1 across identity and descriptor access", reference.descriptorCalls)
	}
	if coordinator.identityCalls != 1 {
		t.Fatalf("coordinator identity callback count = %d, want 1 during descriptor snapshot", coordinator.identityCalls)
	}
	// Even if the public adapter later changes its reported identity, the
	// runtime descriptor must retain the value validated during preflight.
	coordinator.identity = "changed-after-preflight"
	for i := 0; i < 3; i++ {
		if got := descriptor.Coordinator.Identity(); got != "bridge-test" {
			t.Fatalf("cached coordinator identity = %q, want bridge-test", got)
		}
	}
	if coordinator.identityCalls != 1 {
		t.Fatalf("coordinator identity callback count after adapter access = %d, want 1", coordinator.identityCalls)
	}

	tx, err := descriptor.Coordinator.Begin(context.Background(), descriptor.DomainIdentity, []runtime.HostArgumentTransactionLocation{descriptor.Location})
	if err != nil { t.Fatalf("begin: %v", err) }
	if coordinator.domain != "workbook" || len(coordinator.locations) != 1 || coordinator.locations[0].Handle() != handle {
		t.Fatal("Begin did not receive the original public location set")
	}
	read, err := tx.Read(context.Background(), descriptor.Location)
	if err != nil { t.Fatalf("transaction read: %v", err) }
	if got, _ := read.Int64(); got != 41 { t.Fatalf("read value = %v, want 41", read) }
	if err := tx.Stage(context.Background(), descriptor.Location, runtime.Long(99)); err != nil {
		t.Fatalf("transaction stage: %v", err)
	}
	if got, _ := transaction.staged.Int64(); got != 99 { t.Fatalf("staged public value = %v, want 99", transaction.staged) }
	if transaction.readLocation.Handle() != handle || transaction.stageLocation.Handle() != handle {
		t.Fatal("transaction location handle changed during value conversion")
	}
}

type bridgePanicReference struct { calls int }
func (*bridgePanicReference) Read() (Value, error) { return Long(1), nil }
func (*bridgePanicReference) Write(Value) error { return nil }
func (r *bridgePanicReference) HostArgumentTransactionDescriptor() (HostArgumentTransactionCoordinator, string, HostArgumentLocation, error) {
	r.calls++
	panic("descriptor failure")
}

func TestPublicHostTransactionAdapterCachesDescriptorPanic(t *testing.T) {
	reference := &bridgePanicReference{}
	adapted, err := adaptPublicHostArgumentReference(reference)
	if err != nil { t.Fatalf("adapt reference: %v", err) }
	identity := adapted.(runtime.ArgumentReferenceIdentity).ArgumentReferenceIdentity()
	if identity != "" { t.Fatalf("identity after descriptor panic = %q, want empty", identity) }
	_, err = adapted.(runtime.HostArgumentTransactionReference).HostArgumentTransactionDescriptor()
	if !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("descriptor error = %v, want ErrInvalidHostArgumentTransaction", err)
	}
	if reference.calls != 1 {
		t.Fatalf("descriptor callback count = %d, want 1", reference.calls)
	}
}

type bridgeInvalidCoordinator struct { identity string }
func (c bridgeInvalidCoordinator) Identity() string { return c.identity }
func (bridgeInvalidCoordinator) Begin(context.Context, string, []HostArgumentLocation) (HostArgumentTransaction, error) {
	return &bridgeTestTransaction{}, nil
}

func TestPublicHostTransactionAdapterRejectsIncompleteDescriptorIdentity(t *testing.T) {
	location, err := NewHostArgumentLocation("sheet!A1", "opaque")
	if err != nil { t.Fatal(err) }
	cases := []struct {
		name string
		coordinator HostArgumentTransactionCoordinator
		domain string
	}{
		{name: "empty coordinator identity", coordinator: bridgeInvalidCoordinator{}, domain: "workbook"},
		{name: "whitespace domain", coordinator: bridgeInvalidCoordinator{identity: "coordinator"}, domain: "   "},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			reference := &bridgeTestReference{coordinator: test.coordinator, location: location, descriptorDomain: test.domain}
			adapted, err := adaptPublicHostArgumentReference(reference)
			if err != nil { t.Fatalf("adapt reference: %v", err) }
			_, err = adapted.(runtime.HostArgumentTransactionReference).HostArgumentTransactionDescriptor()
			if !errors.Is(err, ErrInvalidHostArgumentTransaction) {
				t.Fatalf("descriptor error = %v, want ErrInvalidHostArgumentTransaction", err)
			}
		})
	}
}

type bridgeLeaseTransactionReference struct { *bridgeTestReference }
func (*bridgeLeaseTransactionReference) AcquireArgumentLease() (func() error, error) {
	return func() error { return nil }, nil
}

type bridgeVersionedTransactionReference struct { *bridgeTestReference }
func (*bridgeVersionedTransactionReference) ReadWithVersion() (Value, string, error) {
	return Long(7), "v1", nil
}
func (*bridgeVersionedTransactionReference) CompareAndWrite(string, Value) (string, error) {
	return "v2", nil
}

type bridgeTransactionIdentityReference struct { *bridgeTestReference }
func (*bridgeTransactionIdentityReference) HostArgumentTransactionIdentity() string { return "lock-domain" }

type bridgeAllCapabilitiesReference struct { *bridgeTestReference }

func (*bridgeAllCapabilitiesReference) AcquireArgumentLease() (func() error, error) {
	return func() error { return nil }, nil
}
func (*bridgeAllCapabilitiesReference) ReadWithVersion() (Value, string, error) {
	return Long(13), "v13", nil
}
func (*bridgeAllCapabilitiesReference) CompareAndWrite(expected string, value Value) (string, error) {
	if expected != "v13" { return "", errors.New("unexpected version") }
	return "v14", nil
}
func (*bridgeAllCapabilitiesReference) HostArgumentTransactionIdentity() string {
	return "lock-domain"
}

func TestPublicHostTransactionAdapterPreservesSingleOptionalCapabilities(t *testing.T) {
	handle := &struct{ id string }{id: "cell-A1"}
	location, err := NewHostArgumentLocation("sheet1!A1", handle)
	if err != nil { t.Fatal(err) }
	newBase := func() *bridgeTestReference {
		return &bridgeTestReference{
			coordinator: &bridgeTestCoordinator{transaction: &bridgeTestTransaction{readValue: Long(1)}},
			location: location,
		}
	}
	cases := []struct {
		name string
		reference HostArgumentReference
		check func(t *testing.T, adapted runtime.ArgumentReference)
	}{
		{name: "lease", reference: &bridgeLeaseTransactionReference{newBase()}, check: func(t *testing.T, adapted runtime.ArgumentReference) {
			provider, ok := adapted.(runtime.ArgumentReferenceLease)
			if !ok { t.Fatal("lease capability was lost") }
			if _, err := provider.AcquireArgumentLease(); err != nil { t.Fatalf("acquire lease: %v", err) }
		}},
		{name: "versioned", reference: &bridgeVersionedTransactionReference{newBase()}, check: func(t *testing.T, adapted runtime.ArgumentReference) {
			provider, ok := adapted.(runtime.VersionedArgumentReference)
			if !ok { t.Fatal("versioned capability was lost") }
			value, version, err := provider.ReadWithVersion()
			if err != nil { t.Fatalf("read with version: %v", err) }
			if got, _ := value.Int64(); got != 7 || version != "v1" { t.Fatalf("read = %v/%q", value, version) }
		}},
		{name: "transaction identity", reference: &bridgeTransactionIdentityReference{newBase()}, check: func(t *testing.T, adapted runtime.ArgumentReference) {
			provider, ok := adapted.(runtime.HostArgumentTransactionIdentity)
			if !ok || provider.HostArgumentTransactionIdentity() != "lock-domain" { t.Fatal("transaction identity capability was lost") }
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			adapted, err := adaptPublicHostArgumentReference(test.reference)
			if err != nil { t.Fatalf("adapt reference: %v", err) }
			if _, ok := adapted.(runtime.HostArgumentTransactionReference); !ok { t.Fatal("transaction descriptor capability was lost") }
			if _, ok := adapted.(runtime.ArgumentReferenceIdentity); !ok { t.Fatal("canonical reference identity was lost") }
			test.check(t, adapted)
		})
	}
}


func TestPublicHostTransactionAdapterComposesAllOptionalCapabilities(t *testing.T) {
	location, err := NewHostArgumentLocation("sheet1!A1", "opaque-cell")
	if err != nil { t.Fatal(err) }
	reference := &bridgeAllCapabilitiesReference{bridgeTestReference: &bridgeTestReference{
		coordinator: &bridgeTestCoordinator{transaction: &bridgeTestTransaction{readValue: Long(1)}},
		location: location,
	}}
	adapted, err := adaptPublicHostArgumentReference(reference)
	if err != nil { t.Fatalf("adapt reference: %v", err) }
	if _, ok := adapted.(runtime.HostArgumentTransactionReference); !ok {
		t.Fatal("transaction descriptor capability was lost")
	}
	if _, ok := adapted.(runtime.ArgumentReferenceIdentity); !ok {
		t.Fatal("canonical argument identity was lost")
	}
	lease, ok := adapted.(runtime.ArgumentReferenceLease)
	if !ok { t.Fatal("lease capability was lost") }
	if _, err := lease.AcquireArgumentLease(); err != nil { t.Fatalf("acquire lease: %v", err) }
	versioned, ok := adapted.(runtime.VersionedArgumentReference)
	if !ok { t.Fatal("versioned capability was lost") }
	value, version, err := versioned.ReadWithVersion()
	if err != nil { t.Fatalf("read with version: %v", err) }
	if got, _ := value.Int64(); got != 13 || version != "v13" {
		t.Fatalf("versioned read = %v/%q", value, version)
	}
	if next, err := versioned.CompareAndWrite(version, runtime.Long(14)); err != nil || next != "v14" {
		t.Fatalf("compare and write = %q, %v", next, err)
	}
	identity, ok := adapted.(runtime.HostArgumentTransactionIdentity)
	if !ok || identity.HostArgumentTransactionIdentity() != "lock-domain" {
		t.Fatal("transaction identity capability was lost")
	}
}

type bridgeCoordinatorIdentityPanic struct { calls int }
func (c *bridgeCoordinatorIdentityPanic) Identity() string {
	c.calls++
	panic("coordinator identity failure")
}
func (*bridgeCoordinatorIdentityPanic) Begin(context.Context, string, []HostArgumentLocation) (HostArgumentTransaction, error) {
	return &bridgeTestTransaction{}, nil
}

type bridgeCoordinatorPanicReference struct {
	*bridgeTestReference
	coordinator *bridgeCoordinatorIdentityPanic
}
func (r *bridgeCoordinatorPanicReference) HostArgumentTransactionDescriptor() (HostArgumentTransactionCoordinator, string, HostArgumentLocation, error) {
	return r.coordinator, "workbook", r.location, nil
}

func TestPublicHostTransactionAdapterCachesCoordinatorIdentityPanic(t *testing.T) {
	location, err := NewHostArgumentLocation("sheet!A1", "opaque")
	if err != nil { t.Fatal(err) }
	coordinator := &bridgeCoordinatorIdentityPanic{}
	reference := &bridgeTestReference{coordinator: &bridgeTestCoordinator{transaction: &bridgeTestTransaction{}}, location: location}
	referenceWithPanic := &bridgeCoordinatorPanicReference{bridgeTestReference: reference, coordinator: coordinator}
	adapted, err := adaptPublicHostArgumentReference(referenceWithPanic)
	if err != nil { t.Fatalf("adapt reference: %v", err) }
	provider := adapted.(runtime.HostArgumentTransactionReference)
	for i := 0; i < 2; i++ {
		_, descriptorErr := provider.HostArgumentTransactionDescriptor()
		if !errors.Is(descriptorErr, ErrInvalidHostArgumentTransaction) {
			t.Fatalf("descriptor error = %v, want ErrInvalidHostArgumentTransaction", descriptorErr)
		}
	}
	if coordinator.calls != 1 {
		t.Fatalf("coordinator identity callback count = %d, want 1", coordinator.calls)
	}
}

func TestPublicHostTransactionAdapterRejectsTypedNilOpaqueHandle(t *testing.T) {
	location, err := NewHostArgumentLocation("sheet!A1", "valid")
	if err != nil { t.Fatal(err) }
	var typedNil *struct{ id string }
	reference := &bridgeTestReference{
		coordinator: &bridgeTestCoordinator{transaction: &bridgeTestTransaction{}},
		location: HostArgumentLocation{identity: location.Identity(), handle: typedNil},
	}
	adapted, err := adaptPublicHostArgumentReference(reference)
	if err != nil { t.Fatalf("adapt reference: %v", err) }
	_, err = adapted.(runtime.HostArgumentTransactionReference).HostArgumentTransactionDescriptor()
	if !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("descriptor error = %v, want ErrInvalidHostArgumentTransaction", err)
	}
}


type bridgeTestArrayReference struct {
	*bridgeTestReference
	metadata HostArrayArgumentMetadata
}
func (r *bridgeTestArrayReference) ArrayMetadata() (HostArrayArgumentMetadata, error) {
	return r.metadata.Clone(), nil
}

func TestPublicHostArrayTransactionAdapterBridgesValueAndMetadata(t *testing.T) {
	bounds := []ArrayBound{{Lower:-2, Upper:1}}
	arrayValue, err := ArrayWithBounds(bounds, Long(0))
	if err != nil { t.Fatal(err) }
	metadata := HostArrayArgumentMetadata{ElementDefault:Long(0), Bounds:bounds}
	handle := &struct{ key string }{key:"array-A1"}
	location, err := NewHostArgumentLocation("sheet1!A1", handle)
	if err != nil { t.Fatal(err) }
	transaction := &bridgeTestTransaction{
		readArrayValue:arrayValue,
		readArrayMetadata:metadata,
	}
	coordinator := &bridgeTestCoordinator{transaction:transaction}
	base := &bridgeTestReference{coordinator:coordinator, location:location}
	reference := &bridgeTestArrayReference{bridgeTestReference:base, metadata:metadata}
	adapted, err := adaptPublicHostArgumentReference(reference)
	if err != nil { t.Fatalf("adapt array reference: %v", err) }
	if _, ok := adapted.(runtime.ArrayArgumentReference); !ok { t.Fatal("array metadata capability was lost") }
	if _, ok := adapted.(runtime.HostArgumentTransactionReference); !ok { t.Fatal("transaction descriptor capability was lost") }
	if identity := adapted.(runtime.ArgumentReferenceIdentity).ArgumentReferenceIdentity(); identity != "sheet1!A1" {
		t.Fatalf("canonical array identity = %q", identity)
	}
	if identity := adapted.(runtime.ArrayArgumentReferenceIdentity).ArrayStorageIdentity(); identity != "sheet1!A1" {
		t.Fatalf("array storage identity = %q", identity)
	}
	descriptor, err := adapted.(runtime.HostArgumentTransactionReference).HostArgumentTransactionDescriptor()
	if err != nil { t.Fatalf("descriptor: %v", err) }
	tx, err := descriptor.Coordinator.Begin(context.Background(), descriptor.DomainIdentity, []runtime.HostArgumentTransactionLocation{descriptor.Location})
	if err != nil { t.Fatalf("begin: %v", err) }
	value, gotMetadata, err := tx.(runtime.HostArgumentArrayTransaction).ReadArray(context.Background(), descriptor.Location)
	if err != nil { t.Fatalf("read array: %v", err) }
	if gotBounds, boundsErr := value.ArrayBounds(); boundsErr != nil || len(gotBounds) != 1 || gotBounds[0] != (runtime.ArrayBound{Lower:-2, Upper:1}) {
		t.Fatalf("read array bounds = %#v, %v", gotBounds, boundsErr)
	}
	if len(gotMetadata.Bounds) != 1 || gotMetadata.Bounds[0] != (runtime.ArrayBound{Lower:-2, Upper:1}) {
		t.Fatalf("read metadata bounds = %#v", gotMetadata.Bounds)
	}
	if err := tx.(runtime.HostArgumentArrayTransaction).StageArray(context.Background(), descriptor.Location, value, gotMetadata); err != nil {
		t.Fatalf("stage array: %v", err)
	}
	if transaction.stageLocation.Handle() != handle || len(transaction.stagedArrayMetadata.Bounds) != 1 {
		t.Fatal("array stage did not preserve opaque location or metadata")
	}
}

func TestPublicHostTransactionAdapterPreservesPartialTransactionOnBeginError(t *testing.T) {
	beginFailure := errors.New("partial initialization failed")
	location, err := NewHostArgumentLocation("sheet1!A1", "opaque-A1")
	if err != nil { t.Fatal(err) }
	transaction := &bridgeTestTransaction{readValue: Long(12)}
	coordinator := &bridgeTestCoordinator{transaction: transaction, beginErr: beginFailure}
	reference := &bridgeTestReference{coordinator: coordinator, location: location}
	adapted, err := adaptPublicHostArgumentReference(reference)
	if err != nil { t.Fatalf("adapt reference: %v", err) }
	descriptor, err := adapted.(runtime.HostArgumentTransactionReference).HostArgumentTransactionDescriptor()
	if err != nil { t.Fatalf("descriptor: %v", err) }
	tx, beginErr := descriptor.Coordinator.Begin(context.Background(), descriptor.DomainIdentity, []runtime.HostArgumentTransactionLocation{descriptor.Location})
	if !errors.Is(beginErr, beginFailure) { t.Fatalf("Begin error = %v, want original error", beginErr) }
	if tx == nil { t.Fatal("Begin discarded the non-nil partial transaction handle") }
	if err := tx.Close(); err != nil { t.Fatalf("close partial transaction: %v", err) }
}


type bridgeTypedNilTransaction struct{}

func (*bridgeTypedNilTransaction) Read(context.Context, HostArgumentLocation) (Value, error) {
	return Value{}, nil
}
func (*bridgeTypedNilTransaction) Stage(context.Context, HostArgumentLocation, Value) error { return nil }
func (*bridgeTypedNilTransaction) Commit(context.Context) error { return nil }
func (*bridgeTypedNilTransaction) Rollback(context.Context) error { return nil }
func (*bridgeTypedNilTransaction) Close() error { return nil }

func TestPublicHostTransactionAdapterRejectsNilBeginResults(t *testing.T) {
	location, err := NewHostArgumentLocation("sheet1!A1", "opaque-A1")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		transaction *bridgeTestTransaction
		beginErr error
	}{
		{name: "nil transaction without error"},
		{name: "nil transaction with error", beginErr: errors.New("begin rejected")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			coordinator := &bridgeTestCoordinator{transaction: test.transaction, beginErr: test.beginErr}
			reference := &bridgeTestReference{coordinator: coordinator, location: location}
			adapted, err := adaptPublicHostArgumentReference(reference)
			if err != nil {
				t.Fatalf("adapt reference: %v", err)
			}
			descriptor, err := adapted.(runtime.HostArgumentTransactionReference).HostArgumentTransactionDescriptor()
			if err != nil {
				t.Fatalf("descriptor: %v", err)
			}
			tx, beginErr := descriptor.Coordinator.Begin(context.Background(), descriptor.DomainIdentity, []runtime.HostArgumentTransactionLocation{descriptor.Location})
			if tx != nil {
				t.Fatalf("Begin returned transaction %T for nil coordinator result", tx)
			}
			if test.beginErr != nil {
				if !errors.Is(beginErr, test.beginErr) {
					t.Fatalf("Begin error = %v, want original error", beginErr)
				}
			} else if !errors.Is(beginErr, ErrInvalidHostArgumentTransaction) {
				t.Fatalf("Begin error = %v, want ErrInvalidHostArgumentTransaction", beginErr)
			}
		})
	}

	t.Run("typed nil transaction", func(t *testing.T) {
		var typedNil *bridgeTypedNilTransaction
		coordinator := &bridgeTypedNilCoordinator{transaction: typedNil}
		// Use the same descriptor reference shape with a coordinator whose
		// interface result contains a nil pointer.
		typedReference := &bridgeTypedNilReference{location: location, coordinator: coordinator}
		adapted, err := adaptPublicHostArgumentReference(typedReference)
		if err != nil {
			t.Fatalf("adapt reference: %v", err)
		}
		descriptor, err := adapted.(runtime.HostArgumentTransactionReference).HostArgumentTransactionDescriptor()
		if err != nil {
			t.Fatalf("descriptor: %v", err)
		}
		tx, beginErr := descriptor.Coordinator.Begin(context.Background(), descriptor.DomainIdentity, []runtime.HostArgumentTransactionLocation{descriptor.Location})
		if tx != nil || !errors.Is(beginErr, ErrInvalidHostArgumentTransaction) {
			t.Fatalf("Begin = (%T, %v), want (nil, ErrInvalidHostArgumentTransaction)", tx, beginErr)
		}
	})
}

type bridgeTypedNilCoordinator struct {
	transaction HostArgumentTransaction
}

func (*bridgeTypedNilCoordinator) Identity() string { return "typed-nil-coordinator" }
func (c *bridgeTypedNilCoordinator) Begin(context.Context, string, []HostArgumentLocation) (HostArgumentTransaction, error) {
	return c.transaction, nil
}

type bridgeTypedNilReference struct {
	location HostArgumentLocation
	coordinator HostArgumentTransactionCoordinator
}

func (*bridgeTypedNilReference) Read() (Value, error) { return Long(1), nil }
func (*bridgeTypedNilReference) Write(Value) error { return nil }
func (r *bridgeTypedNilReference) HostArgumentTransactionDescriptor() (HostArgumentTransactionCoordinator, string, HostArgumentLocation, error) {
	return r.coordinator, "workbook", r.location, nil
}


func TestPublicHostTransactionAdapterRejectsTypedNilCoordinator(t *testing.T) {
	location, err := NewHostArgumentLocation("sheet1!A1", "opaque-A1")
	if err != nil {
		t.Fatal(err)
	}
	var coordinator *bridgeTypedNilCoordinator
	reference := &bridgeTypedNilReference{
		location: location,
		coordinator: coordinator,
	}
	adapted, err := adaptPublicHostArgumentReference(reference)
	if err != nil {
		t.Fatalf("adapt reference: %v", err)
	}
	provider := adapted.(runtime.HostArgumentTransactionReference)
	for i := 0; i < 2; i++ {
		_, descriptorErr := provider.HostArgumentTransactionDescriptor()
		if !errors.Is(descriptorErr, ErrInvalidHostArgumentTransaction) {
			t.Fatalf("descriptor error = %v, want ErrInvalidHostArgumentTransaction", descriptorErr)
		}
	}
}

func TestPublicHostTransactionAdapterRejectsMixedStageShapes(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	metadata := HostArrayArgumentMetadata{
		ElementDefault: Long(0),
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }

	for _, tc := range []struct {
		name string
		firstArray bool
	}{
		{name: "scalar then array", firstArray: false},
		{name: "array then scalar", firstArray: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			underlying := &bridgeTestTransaction{}
			adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}
			if tc.firstArray {
				if err := adapter.StageArray(context.Background(), location, array.Clone(), metadata.toRuntime()); err != nil {
					t.Fatalf("first StageArray: %v", err)
				}
				if err := adapter.Stage(context.Background(), location, runtime.Long(9)); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
					t.Fatalf("cross-shape Stage error = %v, want ErrInvalidHostArgumentTransaction", err)
				}
				if got, _ := underlying.stagedArrayValue.ArrayBounds(); len(got) != 1 {
					t.Fatalf("underlying array stage was unexpectedly replaced: %v", got)
				}
				if underlying.staged.inner.Kind() != runtime.EmptyKind { t.Fatal("conflicting scalar stage reached underlying adapter") }
			} else {
				if err := adapter.Stage(context.Background(), location, runtime.Long(9)); err != nil {
					t.Fatalf("first Stage: %v", err)
				}
				if err := adapter.StageArray(context.Background(), location, array.Clone(), metadata.toRuntime()); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
					t.Fatalf("cross-shape StageArray error = %v, want ErrInvalidHostArgumentTransaction", err)
				}
				if got, _ := underlying.staged.Int64(); got != 9 { t.Fatalf("underlying scalar stage = %v, want 9", underlying.staged) }
				if underlying.stagedArrayValue.inner.Kind() != runtime.EmptyKind { t.Fatal("conflicting array stage reached underlying adapter") }
			}
		})
	}
}

func TestPublicHostTransactionAdapterRejectsArraySnapshotMetadataMismatch(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	actual, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 3}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	underlying := &bridgeTestTransaction{
		readArrayValue: Value{inner: actual},
		readArrayMetadata: HostArrayArgumentMetadata{
			ElementDefault: Long(0),
			Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
		},
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}
	if _, _, err := adapter.ReadArray(context.Background(), location); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("ReadArray mismatch error = %v, want ErrInvalidHostArgumentTransaction", err)
	}
}

func TestPublicHostTransactionAdapterRejectsArrayStageMetadataMismatch(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	actual, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 3}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	underlying := &bridgeTestTransaction{}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
	}
	if err := adapter.StageArray(context.Background(), location, actual, metadata); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("StageArray mismatch error = %v, want ErrInvalidHostArgumentTransaction", err)
	}
	if underlying.stagedArrayValue.inner.Kind() != runtime.EmptyKind {
		t.Fatal("invalid array reached underlying Host adapter")
	}
	// Invalid input must not reserve the location's shape; a valid scalar
	// stage can still be attempted before any Host callback has run.
	if err := adapter.Stage(context.Background(), location, runtime.Long(5)); err != nil {
		t.Fatalf("valid scalar stage after rejected invalid array = %v", err)
	}
}

type failingBridgeArrayStageTransaction struct {
	*bridgeTestTransaction
	err error
	calls int
}

func (t *failingBridgeArrayStageTransaction) StageArray(_ context.Context, _ HostArgumentLocation, _ Value, _ HostArrayArgumentMetadata) error {
	t.calls++
	return t.err
}

func TestPublicHostTransactionAdapterKeepsArrayShapeAfterStageFailure(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(0),
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
	}
	stageErr := errors.New("temporary Host array staging failure")
	underlying := &failingBridgeArrayStageTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		err: stageErr,
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}

	if err := adapter.StageArray(context.Background(), location, array, metadata); !errors.Is(err, stageErr) {
		t.Fatalf("first StageArray error = %v, want wrapped staging error", err)
	}
	if err := adapter.Stage(context.Background(), location, runtime.Long(7)); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("cross-shape Stage after failed StageArray = %v, want ErrInvalidHostArgumentTransaction", err)
	}
	if underlying.calls != 1 {
		t.Fatalf("underlying StageArray calls = %d, want 1", underlying.calls)
	}
	// The original shape remains retryable: retrying StageArray does not
	// conflict with the transaction's own first-stage shape reservation.
	if err := adapter.StageArray(context.Background(), location, array, metadata); !errors.Is(err, stageErr) {
		t.Fatalf("same-shape StageArray retry error = %v, want wrapped staging error", err)
	}
	if underlying.calls != 2 {
		t.Fatalf("underlying StageArray calls after retry = %d, want 2", underlying.calls)
	}
}

func TestPublicHostTransactionAdapterClassifiesInvalidArrayMetadata(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	invalid := HostArrayArgumentMetadata{
		ElementDefault: Long(0),
		Bounds: []ArrayBound{{Lower: 2, Upper: 1}},
	}
	readAdapter := &publicHostArgumentTransactionAdapter{transaction: &bridgeTestTransaction{
		readArrayValue: Value{inner: array},
		readArrayMetadata: invalid,
	}}
	if _, _, err := readAdapter.ReadArray(context.Background(), location); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("ReadArray invalid metadata error = %v, want ErrInvalidHostArgumentTransaction", err)
	}

	writeUnderlying := &bridgeTestTransaction{}
	writeAdapter := &publicHostArgumentTransactionAdapter{transaction: writeUnderlying}
	if err := writeAdapter.StageArray(context.Background(), location, array, invalid.toRuntime()); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("StageArray invalid metadata error = %v, want ErrInvalidHostArgumentTransaction", err)
	}
	if writeUnderlying.stagedArrayValue.inner.Kind() != runtime.EmptyKind {
		t.Fatal("invalid metadata reached underlying Host adapter")
	}
	if err := writeAdapter.Stage(context.Background(), location, runtime.Long(9)); err != nil {
		t.Fatalf("valid scalar stage after invalid metadata = %v", err)
	}
}

type mutatingBridgeArrayStageTransaction struct {
	*bridgeTestTransaction
	mutatedValue int64
	mutatedBounds []ArrayBound
}

func (t *mutatingBridgeArrayStageTransaction) StageArray(_ context.Context, _ HostArgumentLocation, value Value, metadata HostArrayArgumentMetadata) error {
	if err := value.SetArrayAt([]int64{0}, Long(99)); err != nil {
		return err
	}
	metadata.Bounds[0].Lower = 10
	element, _ := value.ArrayAt([]int64{0})
	t.mutatedValue, _ = element.Int64()
	t.mutatedBounds = append([]ArrayBound(nil), metadata.Bounds...)
	return nil
}

func TestPublicHostTransactionAdapterStageArrayPassesIsolatedSnapshot(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	original, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(1))
	if err != nil { t.Fatal(err) }
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Long(1),
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 1}},
	}
	underlying := &mutatingBridgeArrayStageTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}
	if err := adapter.StageArray(context.Background(), location, original, metadata); err != nil {
		t.Fatalf("StageArray: %v", err)
	}
	got, err := original.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	gotInt, _ := got.Int64()
	if gotInt != 1 {
		t.Fatalf("caller array element after Host mutation = %d, want 1", gotInt)
	}
	if metadata.Bounds[0].Lower != 0 {
		t.Fatalf("caller metadata lower bound after Host mutation = %d, want 0", metadata.Bounds[0].Lower)
	}
	if underlying.mutatedValue != 99 || len(underlying.mutatedBounds) != 1 || underlying.mutatedBounds[0].Lower != 10 {
		t.Fatalf("Host callback did not observe its own mutable snapshot: value=%d bounds=%#v", underlying.mutatedValue, underlying.mutatedBounds)
	}
}

type sharedBridgeArrayReadTransaction struct {
	*bridgeTestTransaction
	source Value
	metadata HostArrayArgumentMetadata
}

func (t *sharedBridgeArrayReadTransaction) ReadArray(_ context.Context, _ HostArgumentLocation) (Value, HostArrayArgumentMetadata, error) {
	return t.source, t.metadata, nil
}

func TestPublicHostTransactionAdapterReadArrayReturnsIsolatedSnapshot(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 1}}, runtime.Long(4))
	if err != nil { t.Fatal(err) }
	hostValue := Value{inner: source}
	hostMetadata := HostArrayArgumentMetadata{
		ElementDefault: Long(4),
		Bounds: []ArrayBound{{Lower: 0, Upper: 1}},
	}
	underlying := &sharedBridgeArrayReadTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		source: hostValue,
		metadata: hostMetadata,
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}
	snapshot, metadata, err := adapter.ReadArray(context.Background(), location)
	if err != nil { t.Fatalf("ReadArray: %v", err) }
	if err := snapshot.SetArrayAt([]int64{0}, runtime.Long(88)); err != nil {
		t.Fatalf("mutate returned snapshot: %v", err)
	}
	metadata.Bounds[0].Lower = 10
	hostElement, err := underlying.source.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	hostInt, _ := hostElement.Int64()
	if hostInt != 4 {
		t.Fatalf("Host source element after caller mutation = %d, want 4", hostInt)
	}
	if underlying.metadata.Bounds[0].Lower != 0 {
		t.Fatalf("Host metadata lower bound after caller mutation = %d, want 0", underlying.metadata.Bounds[0].Lower)
	}
}


type closeableBridgeHostObject struct {
	closeCalls int
}

func (object *closeableBridgeHostObject) Close() error {
	object.closeCalls++
	return nil
}

type observingBridgeArrayStageTransaction struct {
	*bridgeTestTransaction
	observedObject runtime.Object
}

func (transaction *observingBridgeArrayStageTransaction) StageArray(_ context.Context, _ HostArgumentLocation, value Value, _ HostArrayArgumentMetadata) error {
	element, err := value.inner.ArrayAt([]int64{0})
	if err != nil { return err }
	object, err := element.Object()
	if err != nil { return err }
	transaction.observedObject = object
	return value.inner.SetArrayAt([]int64{0}, runtime.Long(99))
}

func TestPublicHostTransactionAdapterStageArrayPreservesOrdinaryHostObjectIdentity(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	hostObject := &closeableBridgeHostObject{}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	if err := array.SetArrayAt([]int64{0}, runtime.ObjectValue(hostObject)); err != nil { t.Fatal(err) }
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Nothing(),
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}},
	}
	underlying := &observingBridgeArrayStageTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}

	if err := adapter.StageArray(context.Background(), location, array, metadata); err != nil {
		t.Fatalf("StageArray: %v", err)
	}
	if underlying.observedObject != hostObject {
		t.Fatal("Host StageArray callback did not receive the original ordinary Host object identity")
	}
	if hostObject.closeCalls != 0 {
		t.Fatalf("ordinary Host object's Close calls = %d, want 0", hostObject.closeCalls)
	}
	original, err := array.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	originalObject, err := original.Object()
	if err != nil { t.Fatal(err) }
	if originalObject != hostObject {
		t.Fatal("StageArray callback mutation changed the caller's original Host array")
	}
	if hostObject.closeCalls != 0 {
		t.Fatalf("ordinary Host object's Close calls after snapshot verification = %d, want 0", hostObject.closeCalls)
	}
}


func TestPublicHostTransactionAdapterReadArrayPreservesOrdinaryHostObjectIdentity(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	hostObject := &closeableBridgeHostObject{}
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	if err := source.SetArrayAt([]int64{0}, runtime.ObjectValue(hostObject)); err != nil { t.Fatal(err) }
	hostValue := Value{inner: source}
	hostMetadata := HostArrayArgumentMetadata{
		ElementDefault: Nothing(),
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
	}
	underlying := &sharedBridgeArrayReadTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		source: hostValue,
		metadata: hostMetadata,
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}

	snapshot, metadata, err := adapter.ReadArray(context.Background(), location)
	if err != nil { t.Fatalf("ReadArray: %v", err) }
	if len(metadata.Bounds) != 1 || metadata.Bounds[0].Lower != 0 || metadata.Bounds[0].Upper != 0 {
		t.Fatalf("ReadArray metadata = %+v, want one zero-based element", metadata)
	}
	element, err := snapshot.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	gotObject, err := element.Object()
	if err != nil { t.Fatal(err) }
	if gotObject != hostObject {
		t.Fatal("ReadArray snapshot did not preserve the original ordinary Host object identity")
	}
	if hostObject.closeCalls != 0 {
		t.Fatalf("ordinary Host object's Close calls after ReadArray = %d, want 0", hostObject.closeCalls)
	}

	if err := snapshot.SetArrayAt([]int64{0}, runtime.Long(99)); err != nil {
		t.Fatalf("mutate returned snapshot: %v", err)
	}
	sourceElement, err := underlying.source.inner.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	sourceObject, err := sourceElement.Object()
	if err != nil { t.Fatal(err) }
	if sourceObject != hostObject {
		t.Fatal("mutating ReadArray snapshot changed the Host source array")
	}
	if hostObject.closeCalls != 0 {
		t.Fatalf("ordinary Host object's Close calls after snapshot mutation = %d, want 0", hostObject.closeCalls)
	}
}


type bridgeNativeReferenceOwner struct {
	retains int
	releases int
}

type bridgeNativeReferenceLease struct {
	owner *bridgeNativeReferenceOwner
	closed bool
}

func (owner *bridgeNativeReferenceOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	owner.retains++
	return &bridgeNativeReferenceLease{owner: owner}, nil
}

func (lease *bridgeNativeReferenceLease) Close() error {
	if lease.closed { return nil }
	lease.closed = true
	lease.owner.releases++
	return nil
}

func TestPublicHostTransactionAdapterReadArrayRetainsNativeObjectReferences(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	owner := &bridgeNativeReferenceOwner{}
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	if err := source.SetArrayAt([]int64{0}, runtime.ObjectValue(owner)); err != nil {
		t.Fatalf("populate Host source array: %v", err)
	}
	if owner.retains != 1 {
		t.Fatalf("source array Retain calls = %d, want 1", owner.retains)
	}
	metadata := HostArrayArgumentMetadata{
		ElementDefault: Nothing(),
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
	}
	underlying := &sharedBridgeArrayReadTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		source: Value{inner: source},
		metadata: metadata,
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}

	snapshot, _, err := adapter.ReadArray(context.Background(), location)
	if err != nil { t.Fatalf("ReadArray: %v", err) }
	if owner.retains != 2 {
		t.Fatalf("Retain calls after ReadArray = %d, want independent snapshot lease (2 total)", owner.retains)
	}
	element, err := snapshot.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	gotObject, err := element.Object()
	if err != nil { t.Fatal(err) }
	if gotObject != owner {
		t.Fatal("ReadArray snapshot did not preserve native object identity")
	}

	if err := runtime.CloseOwnedObjectReferences(snapshot); err != nil {
		t.Fatalf("close ReadArray snapshot: %v", err)
	}
	if owner.releases != 1 {
		t.Fatalf("native releases after closing snapshot = %d, want 1", owner.releases)
	}
	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close Host source array: %v", err)
	}
	if owner.releases != 2 {
		t.Fatalf("native releases after closing both arrays = %d, want 2", owner.releases)
	}
}


type nativeLeaseObservingStageTransaction struct {
	*bridgeTestTransaction
	owner *bridgeNativeReferenceOwner
	mode string
	stageErr error
	retainsDuringCallback int
	observedObject runtime.Object
}

func (transaction *nativeLeaseObservingStageTransaction) StageArray(_ context.Context, _ HostArgumentLocation, value Value, _ HostArrayArgumentMetadata) error {
	transaction.retainsDuringCallback = transaction.owner.retains
	element, err := value.inner.ArrayAt([]int64{0})
	if err != nil { return err }
	transaction.observedObject, err = element.Object()
	if err != nil { return err }
	switch transaction.mode {
	case "error":
		return transaction.stageErr
	case "panic":
		panic(transaction.stageErr)
	default:
		return nil
	}
}

func TestPublicHostTransactionAdapterStageArrayRetainsNativeReferencesForCallbackOnly(t *testing.T) {
	stageErr := errors.New("injected StageArray failure")
	for _, mode := range []string{"success", "error", "panic"} {
		t.Run(mode, func(t *testing.T) {
			location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
			owner := &bridgeNativeReferenceOwner{}
			source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
			if err != nil { t.Fatal(err) }
			if err := source.SetArrayAt([]int64{0}, runtime.ObjectValue(owner)); err != nil { t.Fatal(err) }
			if owner.retains != 1 { t.Fatalf("source retains = %d, want 1", owner.retains) }

			underlying := &nativeLeaseObservingStageTransaction{
				bridgeTestTransaction: &bridgeTestTransaction{},
				owner: owner,
				mode: mode,
				stageErr: stageErr,
			}
			adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}
			metadata := runtime.ArrayArgumentMetadata{
				ElementDefault: runtime.Nothing(),
				Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}},
			}
			gotErr := adapter.StageArray(context.Background(), location, source, metadata)

			if mode == "success" && gotErr != nil {
				t.Fatalf("StageArray error = %v, want nil", gotErr)
			}
			if mode == "error" && !errors.Is(gotErr, stageErr) {
				t.Fatalf("StageArray error = %v, want injected callback error", gotErr)
			}
			if mode == "panic" && gotErr == nil {
				t.Fatal("StageArray error = nil, want recovered callback panic")
			}
			if underlying.retainsDuringCallback != 2 {
				t.Fatalf("native retains during callback = %d, want source plus callback snapshot (2)", underlying.retainsDuringCallback)
			}
			if underlying.observedObject != owner {
				t.Fatal("StageArray callback did not observe the original native object identity")
			}
			if owner.releases != 1 {
				t.Fatalf("native releases after callback = %d, want callback snapshot released once", owner.releases)
			}
			if err := runtime.CloseOwnedObjectReferences(source); err != nil {
				t.Fatalf("close source array: %v", err)
			}
			if owner.releases != 2 {
				t.Fatalf("native releases after source close = %d, want 2 total", owner.releases)
			}
		})
	}
}


type retryableBridgeNativeOwner struct {
	retainCalls int
	releaseAttempts int
	releases int
	failuresRemaining int
}

type retryableBridgeNativeLease struct {
	owner *retryableBridgeNativeOwner
	closed bool
}

func (owner *retryableBridgeNativeOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	owner.retainCalls++
	return &retryableBridgeNativeLease{owner: owner}, nil
}

func (lease *retryableBridgeNativeLease) Close() error {
	if lease.closed { return nil }
	lease.owner.releaseAttempts++
	if lease.owner.failuresRemaining > 0 {
		lease.owner.failuresRemaining--
		return errors.New("injected native Release failure")
	}
	lease.closed = true
	lease.owner.releases++
	return nil
}

type noOpNativeStageTransaction struct { *bridgeTestTransaction }

func (transaction *noOpNativeStageTransaction) StageArray(_ context.Context, _ HostArgumentLocation, _ Value, _ HostArrayArgumentMetadata) error {
	return nil
}

func TestPublicHostTransactionAdapterRetriesFailedStageArraySnapshotReleaseOnClose(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	owner := &retryableBridgeNativeOwner{failuresRemaining: 1}
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	if err := source.SetArrayAt([]int64{0}, runtime.ObjectValue(owner)); err != nil { t.Fatal(err) }
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: runtime.Nothing(),
		Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}},
	}
	underlying := &noOpNativeStageTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}

	if err := adapter.StageArray(context.Background(), location, source, metadata); err == nil {
		t.Fatal("StageArray error = nil, want callback snapshot Release failure")
	}
	if owner.retainCalls != 2 {
		t.Fatalf("native Retain calls = %d, want source and stage snapshot (2)", owner.retainCalls)
	}
	if owner.releaseAttempts != 1 || owner.releases != 0 {
		t.Fatalf("release attempts/successes after StageArray = %d/%d, want 1/0", owner.releaseAttempts, owner.releases)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if owner.releaseAttempts != 2 || owner.releases != 1 {
		t.Fatalf("release attempts/successes after Close retry = %d/%d, want 2/1", owner.releaseAttempts, owner.releases)
	}
	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close source array: %v", err)
	}
	if owner.releaseAttempts != 3 || owner.releases != 2 {
		t.Fatalf("final release attempts/successes = %d/%d, want 3/2", owner.releaseAttempts, owner.releases)
	}
}

type udtNativeStageTransaction struct {
	*bridgeTestTransaction
	owner *bridgeNativeReferenceOwner
	retainsDuringCallback int
	observedObject runtime.Object
}

func (transaction *udtNativeStageTransaction) StageArray(_ context.Context, _ HostArgumentLocation, value Value, _ HostArrayArgumentMetadata) error {
	transaction.retainsDuringCallback = transaction.owner.retains
	udt, err := value.inner.ArrayAt([]int64{0})
	if err != nil { return err }
	field, err := udt.Field("Native")
	if err != nil { return err }
	transaction.observedObject, err = field.Object()
	return err
}

func TestPublicHostTransactionAdapterStageArrayRetainsNativeReferencesInsideUDTFields(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	owner := &bridgeNativeReferenceOwner{}
	udt := runtime.UserDefinedValueWithIdentity("Record", "module.Record", map[string]runtime.Variant{
		"Native": runtime.ObjectValue(owner),
	})
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	if err := source.SetArrayAt([]int64{0}, udt); err != nil { t.Fatalf("populate UDT array: %v", err) }
	if owner.retains != 1 { t.Fatalf("source UDT retains = %d, want 1", owner.retains) }
	underlying := &udtNativeStageTransaction{bridgeTestTransaction: &bridgeTestTransaction{}, owner: owner}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}
	metadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Nothing(), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}}
	if err := adapter.StageArray(context.Background(), location, source, metadata); err != nil { t.Fatalf("StageArray: %v", err) }
	if underlying.retainsDuringCallback != 2 { t.Fatalf("retains during callback = %d, want source plus nested UDT field snapshot (2)", underlying.retainsDuringCallback) }
	if underlying.observedObject != owner { t.Fatal("UDT field object identity changed across StageArray snapshot") }
	if owner.releases != 1 { t.Fatalf("releases after StageArray = %d, want callback UDT field lease released once", owner.releases) }
	if err := runtime.CloseOwnedObjectReferences(source); err != nil { t.Fatalf("close source: %v", err) }
	if owner.releases != 2 { t.Fatalf("final releases = %d, want 2", owner.releases) }
}

type metadataDefaultNativeStageTransaction struct {
	*bridgeTestTransaction
	owner *bridgeNativeReferenceOwner
	retainsDuringCallback int
	observedObject runtime.Object
}

func (transaction *metadataDefaultNativeStageTransaction) StageArray(_ context.Context, _ HostArgumentLocation, _ Value, metadata HostArrayArgumentMetadata) error {
	transaction.retainsDuringCallback = transaction.owner.retains
	var err error
	transaction.observedObject, err = metadata.ElementDefault.inner.Object()
	return err
}

func TestPublicHostTransactionAdapterStageArrayRetainsNativeMetadataDefault(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	owner := &bridgeNativeReferenceOwner{}
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	underlying := &metadataDefaultNativeStageTransaction{bridgeTestTransaction: &bridgeTestTransaction{}, owner: owner}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}
	metadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.ObjectValue(owner), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}}
	if err := adapter.StageArray(context.Background(), location, source, metadata); err != nil { t.Fatalf("StageArray: %v", err) }
	if underlying.retainsDuringCallback != 1 { t.Fatalf("retains during callback = %d, want one metadata-default lease", underlying.retainsDuringCallback) }
	if underlying.observedObject != owner { t.Fatal("metadata default native object identity changed") }
	if owner.releases != 1 { t.Fatalf("metadata default releases = %d, want 1 after callback", owner.releases) }
	if err := runtime.CloseOwnedObjectReferences(source); err != nil { t.Fatalf("close source: %v", err) }
}

type retainingNativeStageTransaction struct {
	*bridgeTestTransaction
	staged runtime.Variant
	owner *bridgeNativeReferenceOwner
	retainsDuringCallback int
}

func (transaction *retainingNativeStageTransaction) StageArray(_ context.Context, _ HostArgumentLocation, value Value, _ HostArrayArgumentMetadata) error {
	transaction.retainsDuringCallback = transaction.owner.retains
	staged, err := runtime.CloneOwnedObjectReferences(value.inner)
	if err != nil { return err }
	transaction.staged = staged
	return nil
}

func (transaction *retainingNativeStageTransaction) Close() error {
	return runtime.CloseOwnedObjectReferences(transaction.staged)
}

func TestPublicHostTransactionAdapterHostMayRetainStageArrayWithIndependentLease(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	owner := &bridgeNativeReferenceOwner{}
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	if err := source.SetArrayAt([]int64{0}, runtime.ObjectValue(owner)); err != nil { t.Fatal(err) }
	underlying := &retainingNativeStageTransaction{bridgeTestTransaction: &bridgeTestTransaction{}, owner: owner}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}
	metadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Nothing(), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}}
	if err := adapter.StageArray(context.Background(), location, source, metadata); err != nil { t.Fatalf("StageArray: %v", err) }
	if underlying.retainsDuringCallback != 3 { t.Fatalf("retains during callback = %d, want source, callback and transaction leases (3)", underlying.retainsDuringCallback) }
	if owner.releases != 1 { t.Fatalf("releases after callback = %d, want callback lease released once", owner.releases) }
	if err := runtime.CloseOwnedObjectReferences(source); err != nil { t.Fatalf("close source: %v", err) }
	if owner.releases != 2 { t.Fatalf("releases after source close = %d, want transaction lease still active", owner.releases) }
	if err := adapter.Close(); err != nil { t.Fatalf("close transaction: %v", err) }
	if owner.releases != 3 { t.Fatalf("final releases = %d, want transaction-owned lease released", owner.releases) }
}

type blockingStageArrayTransaction struct {
	*bridgeTestTransaction
	entered chan struct{}
	release chan struct{}
	closed chan struct{}
}

func (transaction *blockingStageArrayTransaction) StageArray(context.Context, HostArgumentLocation, Value, HostArrayArgumentMetadata) error {
	close(transaction.entered)
	<-transaction.release
	return nil
}

func (transaction *blockingStageArrayTransaction) Close() error {
	close(transaction.closed)
	return nil
}

func TestPublicHostTransactionAdapterCloseWaitsForStageArrayAndRejectsNewOperations(t *testing.T) {
	transaction := &blockingStageArrayTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		entered: make(chan struct{}),
		release: make(chan struct{}),
		closed: make(chan struct{}),
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: transaction}
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	value, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	metadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Nothing(), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}}
	stageDone := make(chan error, 1)
	go func() { stageDone <- adapter.StageArray(context.Background(), location, value, metadata) }()
	<-transaction.entered
	closeDone := make(chan error, 1)
	go func() { closeDone <- adapter.Close() }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		adapter.mu.Lock()
		requested := adapter.closeRequested
		adapter.mu.Unlock()
		if requested { break }
		if time.Now().After(deadline) { t.Fatal("Close did not establish its lifecycle barrier") }
		time.Sleep(time.Millisecond)
	}
	if err := adapter.beginOperation(context.Background(), "test operation"); err == nil { t.Fatal("new operation entered after Close was requested") }
	select {
	case <-transaction.closed: t.Fatal("underlying transaction closed while StageArray callback was still running")
	default:
	}
	close(transaction.release)
	if err := <-stageDone; err != nil { t.Fatalf("StageArray: %v", err) }
	if err := <-closeDone; err != nil { t.Fatalf("Close: %v", err) }
	select {
	case <-transaction.closed:
	default: t.Fatal("underlying transaction Close was not called after StageArray completed")
	}
	if err := adapter.beginOperation(context.Background(), "post-close operation"); err == nil { t.Fatal("operation entered after adapter was closed") }
}

type countingCloseNativeStageTransaction struct {
	noOpNativeStageTransaction
	closeCalls int
}

func (transaction *countingCloseNativeStageTransaction) Close() error {
	transaction.closeCalls++
	return nil
}

func TestPublicHostTransactionAdapterDoesNotCloseHostWhileSnapshotCleanupFails(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	owner := &retryableBridgeNativeOwner{failuresRemaining: 2}
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	if err := source.SetArrayAt([]int64{0}, runtime.ObjectValue(owner)); err != nil { t.Fatal(err) }
	transaction := &countingCloseNativeStageTransaction{noOpNativeStageTransaction: noOpNativeStageTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: transaction}
	metadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Nothing(), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}}
	if err := adapter.StageArray(context.Background(), location, source, metadata); err == nil { t.Fatal("StageArray succeeded despite injected callback-snapshot Release failure") }
	if err := adapter.Close(); err == nil { t.Fatal("first Close succeeded despite injected cleanup retry failure") }
	if transaction.closeCalls != 0 { t.Fatalf("underlying Close calls after failed cleanup = %d, want 0", transaction.closeCalls) }
	if err := adapter.beginOperation(context.Background(), "operation after failed Close"); err == nil { t.Fatal("operation entered after terminal Close request") }
	if err := adapter.Close(); err != nil { t.Fatalf("second Close retry: %v", err) }
	if transaction.closeCalls != 1 { t.Fatalf("underlying Close calls after successful retry = %d, want 1", transaction.closeCalls) }
	if err := runtime.CloseOwnedObjectReferences(source); err != nil { t.Fatalf("close source: %v", err) }
}

type panicOnceBridgeNativeOwner struct {
	retainCalls int
	releaseCalls int
	panicsRemaining int
}

type panicOnceBridgeNativeLease struct {
	owner *panicOnceBridgeNativeOwner
	closed bool
}

func (owner *panicOnceBridgeNativeOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	owner.retainCalls++
	return &panicOnceBridgeNativeLease{owner: owner}, nil
}

func (lease *panicOnceBridgeNativeLease) Close() error {
	if lease.closed { return nil }
	lease.owner.releaseCalls++
	if lease.owner.panicsRemaining > 0 {
		lease.owner.panicsRemaining--
		panic(errors.New("injected native Release panic"))
	}
	lease.closed = true
	return nil
}

func TestPublicHostTransactionAdapterRetriesStageSnapshotAfterReleasePanic(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	owner := &panicOnceBridgeNativeOwner{panicsRemaining: 1}
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	if err := source.SetArrayAt([]int64{0}, runtime.ObjectValue(owner)); err != nil { t.Fatal(err) }
	transaction := &noOpNativeStageTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: transaction}
	metadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Nothing(), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}}
	if err := adapter.StageArray(context.Background(), location, source, metadata); err == nil { t.Fatal("StageArray returned nil after native Release panic") }
	if owner.retainCalls != 2 { t.Fatalf("Retain calls = %d, want 2", owner.retainCalls) }
	if owner.releaseCalls != 1 { t.Fatalf("Release calls after StageArray = %d, want 1", owner.releaseCalls) }
	if len(adapter.pendingStageCleanup) != 1 { t.Fatalf("pending cleanup count = %d, want 1", len(adapter.pendingStageCleanup)) }
	if err := adapter.Close(); err != nil { t.Fatalf("Close retry after Release panic: %v", err) }
	if owner.releaseCalls != 2 { t.Fatalf("Release calls after Close retry = %d, want 2", owner.releaseCalls) }
	if err := runtime.CloseOwnedObjectReferences(source); err != nil { t.Fatalf("close source: %v", err) }
	if owner.releaseCalls != 3 { t.Fatalf("final Release calls = %d, want 3", owner.releaseCalls) }
}


type retryCloseHostTransaction struct {
	noOpNativeStageTransaction
	closeCalls int
	firstErr error
	firstPanic bool
}

func (transaction *retryCloseHostTransaction) Close() error {
	transaction.closeCalls++
	if transaction.closeCalls == 1 {
		if transaction.firstPanic {
			panic("injected Host Close panic")
		}
		return transaction.firstErr
	}
	return nil
}

func TestPublicHostTransactionAdapterRetriesHostCloseAfterErrorOrPanic(t *testing.T) {
	for _, mode := range []string{"error", "panic"} {
		t.Run(mode, func(t *testing.T) {
			injected := errors.New("injected Host Close error")
			transaction := &retryCloseHostTransaction{
				noOpNativeStageTransaction: noOpNativeStageTransaction{
					bridgeTestTransaction: &bridgeTestTransaction{},
				},
				firstErr: injected,
				firstPanic: mode == "panic",
			}
			adapter := &publicHostArgumentTransactionAdapter{transaction: transaction}
			firstErr := adapter.Close()
			if firstErr == nil {
				t.Fatal("first Close returned nil, want injected failure")
			}
			if mode == "error" && !errors.Is(firstErr, injected) {
				t.Fatalf("first Close error = %v, want injected error", firstErr)
			}
			if mode == "panic" && !strings.Contains(firstErr.Error(), "Host transaction Close callback panicked") {
				t.Fatalf("first Close error = %v, want recovered callback panic", firstErr)
			}
			if transaction.closeCalls != 1 {
				t.Fatalf("Host Close calls after first attempt = %d, want 1", transaction.closeCalls)
			}
			if err := adapter.beginOperation(context.Background(), "operation after failed Host Close"); err == nil {
				t.Fatal("operation entered after terminal Close request")
			}
			if err := adapter.Close(); err != nil {
				t.Fatalf("second Close retry: %v", err)
			}
			if transaction.closeCalls != 2 {
				t.Fatalf("Host Close calls after retry = %d, want 2", transaction.closeCalls)
			}
			if err := adapter.Close(); err != nil {
				t.Fatalf("idempotent Close after success: %v", err)
			}
			if transaction.closeCalls != 2 {
				t.Fatalf("Host Close calls after idempotent Close = %d, want 2", transaction.closeCalls)
			}
		})
	}
}



func TestPublicHostTransactionAdapterReadArrayRetainsNativeMetadataDefault(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	owner := &bridgeNativeReferenceOwner{}
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
	if err != nil {
		t.Fatal(err)
	}
	hostMetadata := HostArrayArgumentMetadata{
		ElementDefault: Value{inner: runtime.ObjectValue(owner)},
		Bounds: []ArrayBound{{Lower: 0, Upper: 0}},
	}
	underlying := &sharedBridgeArrayReadTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		source: Value{inner: source},
		metadata: hostMetadata,
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}

	snapshot, metadata, err := adapter.ReadArray(context.Background(), location)
	if err != nil {
		t.Fatalf("ReadArray: %v", err)
	}
	if owner.retains != 1 {
		t.Fatalf("native Retain calls after ReadArray = %d, want independent metadata-default lease", owner.retains)
	}
	defaultObject, err := metadata.ElementDefault.Object()
	if err != nil {
		t.Fatalf("metadata default Object: %v", err)
	}
	if defaultObject != owner {
		t.Fatal("ReadArray metadata default did not preserve native object identity")
	}
	if err := runtime.CloseOwnedObjectReferences(metadata.ElementDefault); err != nil {
		t.Fatalf("close returned metadata default: %v", err)
	}
	if owner.releases != 1 {
		t.Fatalf("native releases after metadata default close = %d, want 1", owner.releases)
	}
	if err := runtime.CloseOwnedObjectReferences(snapshot); err != nil {
		t.Fatalf("close ReadArray snapshot: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close Host source array: %v", err)
	}
	if owner.releases != 1 {
		t.Fatalf("final native releases = %d, want 1 (metadata default only)", owner.releases)
	}
}


func TestPublicHostTransactionAdapterReadRetainsNativeObjectReference(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	owner := &bridgeNativeReferenceOwner{}
	hostValue := runtime.ObjectValue(owner)
	if owner.retains != 1 {
		t.Fatalf("Host source Retain calls = %d, want 1", owner.retains)
	}
	underlying := &bridgeTestTransaction{readValue: Value{inner: hostValue}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}

	readValue, err := adapter.Read(context.Background(), location)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if owner.retains != 2 {
		t.Fatalf("Retain calls after Read = %d, want independent interpreter lease (2 total)", owner.retains)
	}
	gotObject, err := readValue.Object()
	if err != nil {
		t.Fatalf("Read object: %v", err)
	}
	if gotObject != owner {
		t.Fatal("Read did not preserve native object identity")
	}

	if err := runtime.CloseOwnedObjectReferences(readValue); err != nil {
		t.Fatalf("close interpreter Read value: %v", err)
	}
	if owner.releases != 1 {
		t.Fatalf("native releases after closing interpreter value = %d, want 1", owner.releases)
	}
	if err := runtime.CloseOwnedObjectReferences(hostValue); err != nil {
		t.Fatalf("close Host-owned source value: %v", err)
	}
	if owner.releases != 2 {
		t.Fatalf("native releases after closing both values = %d, want 2", owner.releases)
	}
}


type nativeLeaseObservingScalarStageTransaction struct {
	*bridgeTestTransaction
	owner *bridgeNativeReferenceOwner
	retainsDuringCallback int
	observedObject any
	stageErr error
	mode string
}

func (t *nativeLeaseObservingScalarStageTransaction) Stage(_ context.Context, _ HostArgumentLocation, value Value) error {
	t.retainsDuringCallback = t.owner.retains
	object, err := value.inner.Object()
	if err != nil {
		return err
	}
	t.observedObject = object
	if t.mode == "panic" {
		panic("injected scalar Stage panic")
	}
	return t.stageErr
}

func TestPublicHostTransactionAdapterStageRetainsNativeObjectForCallbackOnly(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	owner := &bridgeNativeReferenceOwner{}
	source := runtime.ObjectValue(owner)
	if owner.retains != 1 {
		t.Fatalf("source Retain calls = %d, want 1", owner.retains)
	}
	underlying := &nativeLeaseObservingScalarStageTransaction{
		bridgeTestTransaction: &bridgeTestTransaction{},
		owner: owner,
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}

	if err := adapter.Stage(context.Background(), location, source); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	if underlying.retainsDuringCallback != 2 {
		t.Fatalf("native Retain calls during Stage callback = %d, want source plus callback snapshot (2)", underlying.retainsDuringCallback)
	}
	if underlying.observedObject != owner {
		t.Fatal("Stage callback did not observe original native object identity")
	}
	if owner.releases != 1 {
		t.Fatalf("native releases after Stage callback = %d, want callback snapshot released once", owner.releases)
	}
	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close caller-owned source: %v", err)
	}
	if owner.releases != 2 {
		t.Fatalf("native releases after closing source = %d, want 2", owner.releases)
	}
}


func TestPublicHostTransactionAdapterStageReleasesNativeSnapshotAfterCallbackFailure(t *testing.T) {
	callbackErr := errors.New("injected scalar Stage error")
	for _, mode := range []string{"error", "panic"} {
		t.Run(mode, func(t *testing.T) {
			location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
			owner := &bridgeNativeReferenceOwner{}
			source := runtime.ObjectValue(owner)
			underlying := &nativeLeaseObservingScalarStageTransaction{
				bridgeTestTransaction: &bridgeTestTransaction{},
				owner: owner,
				stageErr: callbackErr,
				mode: mode,
			}
			adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}

			err := adapter.Stage(context.Background(), location, source)
			if err == nil {
				t.Fatal("Stage error = nil, want callback failure")
			}
			if mode == "error" && !errors.Is(err, callbackErr) {
				t.Fatalf("Stage error = %v, want injected callback error", err)
			}
			if underlying.retainsDuringCallback != 2 {
				t.Fatalf("native Retain calls during callback = %d, want 2", underlying.retainsDuringCallback)
			}
			if owner.releases != 1 {
				t.Fatalf("native releases after failed callback = %d, want callback snapshot released once", owner.releases)
			}
			if err := runtime.CloseOwnedObjectReferences(source); err != nil {
				t.Fatalf("close caller-owned source: %v", err)
			}
			if owner.releases != 2 {
				t.Fatalf("native releases after closing source = %d, want 2", owner.releases)
			}
		})
	}
}


type retryScalarStageNativeOwner struct {
	retains int
	releases int
	failuresRemaining int
}

type retryScalarStageNativeLease struct {
	owner *retryScalarStageNativeOwner
	closed bool
}

func (owner *retryScalarStageNativeOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	owner.retains++
	return &retryScalarStageNativeLease{owner: owner}, nil
}

func (lease *retryScalarStageNativeLease) Close() error {
	if lease.closed {
		return nil
	}
	if lease.owner.failuresRemaining > 0 {
		lease.owner.failuresRemaining--
		return errors.New("injected native lease release failure")
	}
	lease.closed = true
	lease.owner.releases++
	return nil
}

type retryScalarStageCleanupTransaction struct {
	*bridgeTestTransaction
	closeCalls int
}

func (tx *retryScalarStageCleanupTransaction) Close() error {
	tx.closeCalls++
	return nil
}

func TestPublicHostTransactionAdapterRetriesScalarStageSnapshotCleanupBeforeHostClose(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	owner := &retryScalarStageNativeOwner{failuresRemaining: 2}
	source := runtime.ObjectValue(owner)
	if owner.retains != 1 {
		t.Fatalf("source Retain calls = %d, want 1", owner.retains)
	}
	underlying := &retryScalarStageCleanupTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}

	stageErr := adapter.Stage(context.Background(), location, source)
	if stageErr == nil || !strings.Contains(stageErr.Error(), "injected native lease release failure") {
		t.Fatalf("Stage error = %v, want snapshot cleanup failure", stageErr)
	}
	if owner.retains != 2 || owner.releases != 0 {
		t.Fatalf("native retain/release after Stage = %d/%d, want 2/0", owner.retains, owner.releases)
	}
	if underlying.closeCalls != 0 {
		t.Fatalf("Host Close calls before cleanup retry = %d, want 0", underlying.closeCalls)
	}

	firstCloseErr := adapter.Close()
	if firstCloseErr == nil || !strings.Contains(firstCloseErr.Error(), "injected native lease release failure") {
		t.Fatalf("first Close error = %v, want pending snapshot cleanup failure", firstCloseErr)
	}
	if underlying.closeCalls != 0 {
		t.Fatalf("Host Close calls after failed cleanup retry = %d, want 0", underlying.closeCalls)
	}
	if owner.releases != 0 {
		t.Fatalf("native releases after failed retry = %d, want 0", owner.releases)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("second Close after cleanup retry: %v", err)
	}
	if owner.releases != 1 {
		t.Fatalf("native releases after successful retry = %d, want 1", owner.releases)
	}
	if underlying.closeCalls != 1 {
		t.Fatalf("Host Close calls after successful cleanup = %d, want 1", underlying.closeCalls)
	}
	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close caller-owned source: %v", err)
	}
	if owner.releases != 2 {
		t.Fatalf("final native releases = %d, want 2", owner.releases)
	}
}


// Close must retain every failed cleanup obligation when several staged
// snapshots fail in the same retry pass; a later Close retries the whole batch.
func TestPublicHostTransactionCloseRetainsAllFailedStageCleanupObligations(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	firstOwner := &retryScalarStageNativeOwner{failuresRemaining: 2}
	secondOwner := &retryScalarStageNativeOwner{failuresRemaining: 2}
	firstSource := runtime.ObjectValue(firstOwner)
	secondSource := runtime.ObjectValue(secondOwner)
	underlying := &retryScalarStageCleanupTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: underlying}

	if err := adapter.Stage(context.Background(), location, firstSource); err == nil {
		t.Fatal("first Stage succeeded despite injected snapshot cleanup failure")
	}
	if err := adapter.Stage(context.Background(), location, secondSource); err == nil {
		t.Fatal("second Stage succeeded despite injected snapshot cleanup failure")
	}
	if got := len(adapter.pendingStageCleanup); got != 2 {
		t.Fatalf("pending stage cleanup obligations = %d, want 2", got)
	}

	firstCloseErr := adapter.Close()
	if firstCloseErr == nil {
		t.Fatal("first Close succeeded despite both cleanup retries failing")
	}
	if firstOwner.releases != 0 || secondOwner.releases != 0 {
		t.Fatalf("releases after failed batch retry = %d/%d, want 0/0", firstOwner.releases, secondOwner.releases)
	}
	if got := len(adapter.pendingStageCleanup); got != 2 {
		t.Fatalf("pending obligations after failed batch retry = %d, want 2", got)
	}
	if underlying.closeCalls != 0 {
		t.Fatalf("Host Close calls after failed batch retry = %d, want 0", underlying.closeCalls)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("second Close after cleanup batch retry: %v", err)
	}
	if firstOwner.releases != 1 || secondOwner.releases != 1 {
		t.Fatalf("releases after successful batch retry = %d/%d, want 1/1", firstOwner.releases, secondOwner.releases)
	}
	if got := len(adapter.pendingStageCleanup); got != 0 {
		t.Fatalf("pending obligations after successful retry = %d, want 0", got)
	}
	if underlying.closeCalls != 1 {
		t.Fatalf("Host Close calls after successful cleanup = %d, want 1", underlying.closeCalls)
	}
	if err := runtime.CloseOwnedObjectReferences(firstSource); err != nil {
		t.Fatalf("close first caller-owned source: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(secondSource); err != nil {
		t.Fatalf("close second caller-owned source: %v", err)
	}
}

func TestPublicHostTransactionCleanupLedgerValidatesDependencyEdgeOwnership(t *testing.T) {
	registry := interpreter.NewCleanupDependencyRegistry()
	stageToken, err := registry.Register(hostCleanupOwnerStage)
	if err != nil {
		t.Fatalf("register Stage token: %v", err)
	}
	cloneToken, err := registry.Register(hostCleanupOwnerClone)
	if err != nil {
		t.Fatalf("register Clone token: %v", err)
	}
	if err := registry.AddCleanupDependency(cloneToken, stageToken); err != nil {
		t.Fatalf("add Clone-before-Stage cleanup dependency: %v", err)
	}

	adapter := &publicHostArgumentTransactionAdapter{
		pendingStageCleanup:       []runtime.Variant{{}},
		pendingCloneCleanup:       []*runtime.PendingObjectReferenceCleanup{nil},
		pendingStageCleanupTokens: []*interpreter.CleanupDependencyToken{stageToken},
		pendingCloneCleanupTokens: []*interpreter.CleanupDependencyToken{cloneToken},
		cleanupDependencies:       registry,
	}
	if err := adapter.validateCleanupQueueLedger(); err != nil {
		t.Fatalf("valid queue/token/dependency ledger rejected: %v", err)
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invalid after ledger validation: %v", err)
	}
}

func TestPublicHostTransactionCleanupLedgerRejectsQueueTokenDrift(t *testing.T) {
	mutations := []struct {
		name string
		mutate func(*publicHostArgumentTransactionAdapter, *interpreter.CleanupDependencyRegistry, *interpreter.CleanupDependencyToken, *interpreter.CleanupDependencyToken) error
	}{
		{
			name: "duplicate token across queues",
			mutate: func(adapter *publicHostArgumentTransactionAdapter, _ *interpreter.CleanupDependencyRegistry, stage, _ *interpreter.CleanupDependencyToken) error {
				adapter.pendingDependentStageCleanup = []runtime.Variant{{}}
				adapter.pendingDependentStageCleanupTokens = []*interpreter.CleanupDependencyToken{stage}
				return nil
			},
			},
		{
			name: "unrepresented registry obligation",
			mutate: func(_ *publicHostArgumentTransactionAdapter, registry *interpreter.CleanupDependencyRegistry, _, _ *interpreter.CleanupDependencyToken) error {
				_, err := registry.Register(hostCleanupOwnerStage)
				return err
			},
		},
		{
			name: "token assigned to wrong queue",
			mutate: func(adapter *publicHostArgumentTransactionAdapter, _ *interpreter.CleanupDependencyRegistry, stage, _ *interpreter.CleanupDependencyToken) error {
				adapter.pendingCloneCleanupTokens = []*interpreter.CleanupDependencyToken{stage}
				return nil
			},
		},
		{
			name: "payload without token",
			mutate: func(adapter *publicHostArgumentTransactionAdapter, _ *interpreter.CleanupDependencyRegistry, _, _ *interpreter.CleanupDependencyToken) error {
				adapter.pendingStageCleanupTokens = nil
				return nil
			},
			},
	}

	for _, test := range mutations {
		t.Run(test.name, func(t *testing.T) {
			registry := interpreter.NewCleanupDependencyRegistry()
			stageToken, err := registry.Register(hostCleanupOwnerStage)
			if err != nil { t.Fatalf("register Stage token: %v", err) }
			cloneToken, err := registry.Register(hostCleanupOwnerClone)
			if err != nil { t.Fatalf("register Clone token: %v", err) }
			if err := registry.AddCleanupDependency(cloneToken, stageToken); err != nil {
				t.Fatalf("add cleanup dependency: %v", err)
			}
			adapter := &publicHostArgumentTransactionAdapter{
				pendingStageCleanup: []runtime.Variant{{}},
				pendingCloneCleanup: []*runtime.PendingObjectReferenceCleanup{nil},
				pendingStageCleanupTokens: []*interpreter.CleanupDependencyToken{stageToken},
				pendingCloneCleanupTokens: []*interpreter.CleanupDependencyToken{cloneToken},
				cleanupDependencies: registry,
			}
			if err := test.mutate(adapter, registry, stageToken, cloneToken); err != nil {
				t.Fatalf("prepare invalid ledger: %v", err)
			}
			if err := adapter.validateCleanupQueueLedger(); !errors.Is(err, interpreter.ErrCleanupDependencyInvariant) {
				t.Fatalf("ledger validation error = %v, want ErrCleanupDependencyInvariant", err)
			}
		})
	}
}

type terminalOutcomeProbeTransaction struct {
	*bridgeTestTransaction
	operation string
	failure error
	closeCalls int
}

func (tx *terminalOutcomeProbeTransaction) Commit(context.Context) error {
	if tx.operation == "commit-panic" {
		panic("commit publication uncertain")
	}
	if tx.operation == "commit-error" {
		return tx.failure
	}
	return nil
}

func (tx *terminalOutcomeProbeTransaction) Rollback(context.Context) error {
	if tx.operation == "rollback-panic" {
		panic("rollback callback interrupted")
	}
	return nil
}

func (tx *terminalOutcomeProbeTransaction) Close() error {
	tx.closeCalls++
	return nil
}

func TestPublicHostTransactionAdapterPreservesTerminalCallbackOutcome(t *testing.T) {
	commitFailure := errors.New("commit rejected before publication")
	cases := []struct {
		name string
		operation string
		wantUnknown bool
		wantFailure error
	}{
		{name: "commit panic is outcome unknown", operation: "commit-panic", wantUnknown: true},
		{name: "commit error remains definitive", operation: "commit-error", wantFailure: commitFailure},
		{name: "rollback panic is reported", operation: "rollback-panic"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx := &terminalOutcomeProbeTransaction{
				bridgeTestTransaction: &bridgeTestTransaction{},
				operation: tc.operation,
				failure: commitFailure,
			}
			adapter := &publicHostArgumentTransactionAdapter{transaction: tx}
			var err error
			if tc.operation == "rollback-panic" {
				err = adapter.Rollback(context.Background())
			} else {
				err = adapter.Commit(context.Background())
			}
			if err == nil {
				t.Fatal("terminal callback error = nil, want failure")
			}
			if got := errors.Is(err, ErrHostArgumentCommitOutcomeUnknown); got != tc.wantUnknown {
				t.Fatalf("Commit outcome unknown marker = %v, want %v (error: %v)", got, tc.wantUnknown, err)
			}
			if tc.wantFailure != nil && !errors.Is(err, tc.wantFailure) {
				t.Fatalf("terminal callback error %v does not preserve cause %v", err, tc.wantFailure)
			}
			if err := adapter.Close(); err != nil {
				t.Fatalf("Close after %s: %v", tc.operation, err)
			}
			if tx.closeCalls != 1 {
				t.Fatalf("Host Close calls = %d, want 1", tx.closeCalls)
			}
		})
	}
}
