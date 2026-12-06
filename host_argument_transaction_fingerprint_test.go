package govba

import (
	"strings"
	"testing"
)

func TestComputeHostArgumentTransactionFingerprintCanonicalizesLocationOrderAndAliases(t *testing.T) {
	a, _ := NewHostArgumentLocation(" doc:A1 ", "opaque-a")
	b, _ := NewHostArgumentLocation("doc:B1", "opaque-b")
	aliasA, _ := NewHostArgumentLocation("doc:A1", "another-wrapper")
	first, err := ComputeHostArgumentTransactionFingerprint(HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: " coordinator ",
		DomainIdentity: " workbook ",
		OperationKind: " UpdatePair ",
		Locations: []HostArgumentLocation{a, b},
		Metadata: []byte("schema=1;mode=strict"),
	})
	if err != nil { t.Fatal(err) }
	second, err := ComputeHostArgumentTransactionFingerprint(HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "coordinator",
		DomainIdentity: "workbook",
		OperationKind: "UpdatePair",
		Locations: []HostArgumentLocation{aliasA, b, a},
		Metadata: []byte("schema=1;mode=strict"),
	})
	if err != nil { t.Fatal(err) }
	if first != second { t.Fatalf("fingerprints differ for equivalent location sets: %s != %s", first, second) }
	if len(first) != 64 { t.Fatalf("SHA-256 fingerprint length = %d, want 64", len(first)) }
}

func TestComputeHostArgumentTransactionFingerprintChangesWithRequestIdentity(t *testing.T) {
	location, _ := NewHostArgumentLocation("doc:A1", "opaque-a")
	base := HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "coordinator",
		DomainIdentity: "workbook",
		OperationKind: "SetValue",
		Locations: []HostArgumentLocation{location},
		Metadata: []byte("value-kind=Long"),
	}
	fingerprint, err := ComputeHostArgumentTransactionFingerprint(base)
	if err != nil { t.Fatal(err) }
	variants := []HostArgumentTransactionFingerprintInput{
		{CoordinatorIdentity: "other-coordinator", DomainIdentity: base.DomainIdentity, OperationKind: base.OperationKind, Locations: base.Locations, Metadata: base.Metadata},
		{CoordinatorIdentity: base.CoordinatorIdentity, DomainIdentity: "other-workbook", OperationKind: base.OperationKind, Locations: base.Locations, Metadata: base.Metadata},
		{CoordinatorIdentity: base.CoordinatorIdentity, DomainIdentity: base.DomainIdentity, OperationKind: "DeleteValue", Locations: base.Locations, Metadata: base.Metadata},
		{CoordinatorIdentity: base.CoordinatorIdentity, DomainIdentity: base.DomainIdentity, OperationKind: base.OperationKind, Locations: base.Locations, Metadata: []byte("value-kind=String")},
	}
	for i, variant := range variants {
		got, err := ComputeHostArgumentTransactionFingerprint(variant)
		if err != nil { t.Fatalf("variant %d: %v", i, err) }
		if got == fingerprint { t.Fatalf("variant %d produced unchanged fingerprint", i) }
	}
}

func TestComputeHostArgumentTransactionFingerprintRejectsInvalidInput(t *testing.T) {
	location, _ := NewHostArgumentLocation("doc:A1", "opaque-a")
	cases := []struct {
		name string
		input HostArgumentTransactionFingerprintInput
	}{
		{name: "missing coordinator", input: HostArgumentTransactionFingerprintInput{DomainIdentity:"workbook", OperationKind:"Set", Locations:[]HostArgumentLocation{location}}},
		{name: "missing domain", input: HostArgumentTransactionFingerprintInput{CoordinatorIdentity:"coordinator", OperationKind:"Set", Locations:[]HostArgumentLocation{location}}},
		{name: "missing kind", input: HostArgumentTransactionFingerprintInput{CoordinatorIdentity:"coordinator", DomainIdentity:"workbook", Locations:[]HostArgumentLocation{location}}},
		{name: "empty locations", input: HostArgumentTransactionFingerprintInput{CoordinatorIdentity:"coordinator", DomainIdentity:"workbook", OperationKind:"Set"}},
		{name: "invalid location", input: HostArgumentTransactionFingerprintInput{CoordinatorIdentity:"coordinator", DomainIdentity:"workbook", OperationKind:"Set", Locations:[]HostArgumentLocation{{}}}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := ComputeHostArgumentTransactionFingerprint(test.input)
			if err == nil || !strings.Contains(err.Error(), ErrInvalidHostArgumentTransaction.Error()) {
				t.Fatalf("error = %v, want ErrInvalidHostArgumentTransaction", err)
			}
		})
	}
}
