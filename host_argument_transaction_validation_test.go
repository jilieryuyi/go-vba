package govba_test

import (
	"context"
	"errors"
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

func TestDescribeHostArgumentTransactionReferenceReturnsValidatedDescriptor(t *testing.T) {
	location, err := govba.NewHostArgumentLocation("  sheet1!A1  ", "opaque-cell")
	if err != nil { t.Fatal(err) }
	coordinator := externalTransactionCoordinator{}
	reference := &externalTransactionReference{
		coordinator: coordinator, domain: "  workbook-1  ", location: location,
	}
	descriptor, err := govba.DescribeHostArgumentTransactionReference(reference)
	if err != nil { t.Fatalf("describe: %v", err) }
	if descriptor.CoordinatorID != "test-coordinator" { t.Fatalf("coordinator = %q", descriptor.CoordinatorID) }
	if descriptor.DomainIdentity != "workbook-1" { t.Fatalf("domain = %q", descriptor.DomainIdentity) }
	if descriptor.Location.Identity() != "sheet1!A1" { t.Fatalf("location = %q", descriptor.Location.Identity()) }
	if descriptor.Location.Handle() != "opaque-cell" { t.Fatal("opaque handle changed") }
}

type plainHostReference struct{}
func (plainHostReference) Read() (govba.Value, error) { return govba.Long(1), nil }
func (plainHostReference) Write(govba.Value) error { return nil }

type invalidDescriptorReference struct {
	externalTransactionReference
	panicOnDescribe bool
}
func (r *invalidDescriptorReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	if r.panicOnDescribe { panic("adapter panic") }
	return r.coordinator, r.domain, r.location, nil
}

type emptyIdentityCoordinator struct{}
func (emptyIdentityCoordinator) Identity() string { return "  " }
func (emptyIdentityCoordinator) Begin(context.Context, string, []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	return externalTransaction{}, nil
}

func TestDescribeHostArgumentTransactionReferenceRejectsInvalidDescriptors(t *testing.T) {
	location, err := govba.NewHostArgumentLocation("cell", "opaque")
	if err != nil { t.Fatal(err) }
	tests := []struct {
		name string
		ref govba.HostArgumentReference
	}{
		{name:"missing capability", ref: plainHostReference{}},
		{name:"empty domain", ref: &invalidDescriptorReference{externalTransactionReference: externalTransactionReference{coordinator: externalTransactionCoordinator{}, location: location}}},
		{name:"empty coordinator identity", ref: &invalidDescriptorReference{externalTransactionReference: externalTransactionReference{coordinator: emptyIdentityCoordinator{}, domain:"doc", location:location}}},
		{name:"descriptor panic", ref: &invalidDescriptorReference{externalTransactionReference: externalTransactionReference{coordinator: externalTransactionCoordinator{}, domain:"doc", location:location}, panicOnDescribe:true}},
	}
	for _, test := range tests { t.Run(test.name, func(t *testing.T) {
		if _, err := govba.DescribeHostArgumentTransactionReference(test.ref); !errors.Is(err, govba.ErrInvalidHostArgumentTransaction) {
			t.Fatalf("error = %v", err)
		}
	}) }
}

type panickingIdentityCoordinator struct{}
func (panickingIdentityCoordinator) Identity() string { panic("identity panic") }
func (panickingIdentityCoordinator) Begin(context.Context, string, []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	return externalTransaction{}, nil
}

func TestDescribeHostArgumentTransactionReferenceRecoversCoordinatorIdentityPanic(t *testing.T) {
	location, err := govba.NewHostArgumentLocation("cell", "opaque")
	if err != nil { t.Fatal(err) }
	reference := &externalTransactionReference{
		coordinator: panickingIdentityCoordinator{}, domain: "doc", location: location,
	}
	if _, err := govba.DescribeHostArgumentTransactionReference(reference); !errors.Is(err, govba.ErrInvalidHostArgumentTransaction) {
		t.Fatalf("error = %v, want ErrInvalidHostArgumentTransaction", err)
	}
}

func TestNewHostArgumentLocationRejectsTypedNilHandle(t *testing.T) {
	var handle *struct{ key string }
	if _, err := govba.NewHostArgumentLocation("cell", handle); !errors.Is(err, govba.ErrInvalidHostArgumentLocation) {
		t.Fatalf("typed-nil handle error = %v", err)
	}
}
