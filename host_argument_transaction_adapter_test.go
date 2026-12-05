package govba

import (
	"context"
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type bridgeTestReference struct {
	coordinator *bridgeTestCoordinator
	location HostArgumentLocation
	descriptorCalls int
}

func (r *bridgeTestReference) Read() (Value, error) { return Long(7), nil }
func (r *bridgeTestReference) Write(Value) error { return nil }
func (r *bridgeTestReference) HostArgumentTransactionDescriptor() (HostArgumentTransactionCoordinator, string, HostArgumentLocation, error) {
	r.descriptorCalls++
	return r.coordinator, "workbook", r.location, nil
}

type bridgeTestCoordinator struct {
	identityCalls int
	identity string
	transaction *bridgeTestTransaction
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
	return c.transaction, nil
}

type bridgeTestTransaction struct {
	readValue Value
	staged Value
	readLocation HostArgumentLocation
	stageLocation HostArgumentLocation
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
func (*bridgeTestTransaction) Commit(context.Context) error { return nil }
func (*bridgeTestTransaction) Rollback(context.Context) error { return nil }
func (*bridgeTestTransaction) Close() error { return nil }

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
			reference := &externalTransactionReference{coordinator: test.coordinator, domain: test.domain, location: location}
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
			provider, ok := adapted.(runtime.HostArgumentLease)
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
	lease, ok := adapted.(runtime.HostArgumentLease)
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
	return externalTransaction{}, nil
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
