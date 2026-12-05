package govba_test

import (
	"context"
	"errors"
	"testing"

	govba "github.com/jilieryuyi/go-vba"
)

func TestDescribeHostArgumentTransactionReferenceReturnsValidatedDescriptor(t *testing.T) {
	location, err := govba.NewHostArgumentLocation("  sheet1!A1  ", "opaque-cell")
	if err != nil {
		t.Fatal(err)
	}
	reference := &externalTransactionReference{
		coordinator: externalTransactionCoordinator{},
		domain:      "  workbook-1  ",
		location:    location,
	}

	descriptor, err := govba.DescribeHostArgumentTransactionReference(reference)
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if descriptor.CoordinatorID != "test-coordinator" {
		t.Fatalf("coordinator = %q", descriptor.CoordinatorID)
	}
	if descriptor.DomainIdentity != "workbook-1" {
		t.Fatalf("domain = %q", descriptor.DomainIdentity)
	}
	if descriptor.Location.Identity() != "sheet1!A1" {
		t.Fatalf("location = %q", descriptor.Location.Identity())
	}
	if descriptor.Location.Handle() != "opaque-cell" {
		t.Fatal("opaque handle changed")
	}
}

type plainHostReference struct{}

func (plainHostReference) Read() (govba.Value, error) { return govba.Long(1), nil }
func (plainHostReference) Write(govba.Value) error    { return nil }

type invalidDescriptorReference struct {
	externalTransactionReference
	panicOnDescribe bool
}

func (r *invalidDescriptorReference) HostArgumentTransactionDescriptor() (govba.HostArgumentTransactionCoordinator, string, govba.HostArgumentLocation, error) {
	if r.panicOnDescribe {
		panic("adapter panic")
	}
	return r.coordinator, r.domain, r.location, nil
}

type emptyIdentityCoordinator struct{}

func (emptyIdentityCoordinator) Identity() string { return "  " }
func (emptyIdentityCoordinator) Begin(context.Context, string, []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	return externalTransaction{}, nil
}

type panickingIdentityCoordinator struct{}

func (panickingIdentityCoordinator) Identity() string { panic("identity panic") }
func (panickingIdentityCoordinator) Begin(context.Context, string, []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	return externalTransaction{}, nil
}

func TestDescribeHostArgumentTransactionReferenceRejectsInvalidDescriptors(t *testing.T) {
	location, err := govba.NewHostArgumentLocation("cell", "opaque")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		ref  govba.HostArgumentReference
	}{
		{
			name: "missing capability",
			ref:  plainHostReference{},
		},
		{
			name: "empty domain",
			ref: &invalidDescriptorReference{
				externalTransactionReference: externalTransactionReference{
					coordinator: externalTransactionCoordinator{},
					location:    location,
				},
			},
		},
		{
			name: "empty coordinator identity",
			ref: &invalidDescriptorReference{
				externalTransactionReference: externalTransactionReference{
					coordinator: emptyIdentityCoordinator{},
					domain:      "doc",
					location:    location,
				},
			},
		},
		{
			name: "descriptor panic",
			ref: &invalidDescriptorReference{
				externalTransactionReference: externalTransactionReference{
					coordinator: externalTransactionCoordinator{},
					domain:      "doc",
					location:    location,
				},
				panicOnDescribe: true,
			},
		},
		{
			name: "coordinator identity panic",
			ref: &externalTransactionReference{
				coordinator: panickingIdentityCoordinator{},
				domain:      "doc",
				location:    location,
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := govba.DescribeHostArgumentTransactionReference(test.ref); !errors.Is(err, govba.ErrInvalidHostArgumentTransaction) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestNewHostArgumentLocationRejectsTypedNilHandle(t *testing.T) {
	var handle *struct{ key string }
	if _, err := govba.NewHostArgumentLocation("cell", handle); !errors.Is(err, govba.ErrInvalidHostArgumentLocation) {
		t.Fatalf("typed-nil handle error = %v", err)
	}
}

type namedTransactionCoordinator string

func (c namedTransactionCoordinator) Identity() string { return string(c) }
func (namedTransactionCoordinator) Begin(context.Context, string, []govba.HostArgumentLocation) (govba.HostArgumentTransaction, error) {
	return externalTransaction{}, nil
}

func TestDescribeHostArgumentTransactionSetDeduplicatesLocations(t *testing.T) {
	firstLocation, err := govba.NewHostArgumentLocation("sheet1!A1", "first-handle")
	if err != nil {
		t.Fatal(err)
	}
	aliasLocation, err := govba.NewHostArgumentLocation("sheet1!A1", "alias-handle")
	if err != nil {
		t.Fatal(err)
	}
	secondLocation, err := govba.NewHostArgumentLocation("sheet1!B1", "second-handle")
	if err != nil {
		t.Fatal(err)
	}
	references := []govba.HostArgumentReference{
		&externalTransactionReference{coordinator: externalTransactionCoordinator{}, domain: "book", location: firstLocation},
		&externalTransactionReference{coordinator: externalTransactionCoordinator{}, domain: "book", location: aliasLocation},
		&externalTransactionReference{coordinator: externalTransactionCoordinator{}, domain: "book", location: secondLocation},
	}

	descriptors, err := govba.DescribeHostArgumentTransactionSet(references)
	if err != nil {
		t.Fatalf("describe set: %v", err)
	}
	if len(descriptors) != 2 {
		t.Fatalf("descriptor count = %d, want 2", len(descriptors))
	}
	if descriptors[0].Location.Handle() != "first-handle" || descriptors[1].Location.Identity() != "sheet1!B1" {
		t.Fatalf("unexpected descriptor order/content: %#v", descriptors)
	}
}

func TestDescribeHostArgumentTransactionSetRejectsMixedCoordinatorOrDomain(t *testing.T) {
	locationA, err := govba.NewHostArgumentLocation("A1", "a")
	if err != nil {
		t.Fatal(err)
	}
	locationB, err := govba.NewHostArgumentLocation("B1", "b")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		refs []govba.HostArgumentReference
	}{
		{
			name: "mixed coordinators",
			refs: []govba.HostArgumentReference{
				&externalTransactionReference{coordinator: externalTransactionCoordinator{}, domain: "book", location: locationA},
				&externalTransactionReference{coordinator: namedTransactionCoordinator("other-coordinator"), domain: "book", location: locationB},
			},
		},
		{
			name: "mixed domains",
			refs: []govba.HostArgumentReference{
				&externalTransactionReference{coordinator: externalTransactionCoordinator{}, domain: "book-a", location: locationA},
				&externalTransactionReference{coordinator: externalTransactionCoordinator{}, domain: "book-b", location: locationB},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := govba.DescribeHostArgumentTransactionSet(test.refs); !errors.Is(err, govba.ErrInvalidHostArgumentTransaction) {
				t.Fatalf("error = %v, want ErrInvalidHostArgumentTransaction", err)
			}
		})
	}
}

func TestDescribeHostArgumentTransactionSetRejectsEmptyInput(t *testing.T) {
	if _, err := govba.DescribeHostArgumentTransactionSet(nil); !errors.Is(err, govba.ErrInvalidHostArgumentTransaction) {
		t.Fatalf("error = %v, want ErrInvalidHostArgumentTransaction", err)
	}
}

func TestDescribeHostArgumentTransactionReferenceRejectsZeroLocation(t *testing.T) {
	reference := &externalTransactionReference{
		coordinator: externalTransactionCoordinator{},
		domain:      "document",
		location:    govba.HostArgumentLocation{},
	}
	if _, err := govba.DescribeHostArgumentTransactionReference(reference); !errors.Is(err, govba.ErrInvalidHostArgumentTransaction) {
		t.Fatalf("error = %v, want ErrInvalidHostArgumentTransaction", err)
	}
}
