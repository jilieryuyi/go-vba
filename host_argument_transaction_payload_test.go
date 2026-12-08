package govba

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
)

func validCoordinatorPayload(request HostArgumentTransactionOperationRequest) HostArgumentTransactionPayload {
	location := request.Locations[0].Identity()
	return HostArgumentTransactionPayload{
		SchemaVersion: HostArgumentTransactionPayloadSchemaVersion,
		AdapterIdentity: request.CoordinatorIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Mutations: []HostArgumentTransactionMutation{
			{
				Sequence: 1,
				Kind: HostArgumentTransactionMutationSetValue,
				LocationIdentity: location,
				Value: &HostArgumentTransactionValue{
					Kind: HostArgumentTransactionValueString,
					Data: json.RawMessage(`"updated value"`),
				},
			},
			{
				Sequence: 2,
				Kind: HostArgumentTransactionMutationInvoke,
				LocationIdentity: location,
				Member: "Recalculate",
				Value: &HostArgumentTransactionValue{
					Kind: HostArgumentTransactionValueArray,
					Data: json.RawMessage(`[1,2,3]`),
				},
				DependsOn: []uint64{1},
			},
		},
	}
}

func TestHostArgumentTransactionPayloadRoundTripAndStrictIdentity(t *testing.T) {
	request := newCoordinatorTestRequest(t, "typed-payload-roundtrip")
	payload := validCoordinatorPayload(request)
	encoded, err := MarshalHostArgumentTransactionPayload(request, payload)
	if err != nil { t.Fatal(err) }
	decoded, err := UnmarshalHostArgumentTransactionPayload(request, encoded)
	if err != nil { t.Fatal(err) }
	if decoded.SchemaVersion != HostArgumentTransactionPayloadSchemaVersion || len(decoded.Mutations) != 2 {
		t.Fatalf("decoded payload = %+v", decoded)
	}
	if decoded.Mutations[1].DependsOn[0] != 1 { t.Fatalf("dependency = %v, want [1]", decoded.Mutations[1].DependsOn) }

	other := newCoordinatorTestRequest(t, "typed-payload-different-operation")
	if _, err := UnmarshalHostArgumentTransactionPayload(other, encoded); !errors.Is(err, ErrHostArgumentTransactionPayloadInvalid) {
		t.Fatalf("decode with another request = %v, want payload identity error", err)
	}
	if _, err := UnmarshalHostArgumentTransactionPayload(request, append(encoded, []byte(` {}`)...)); !errors.Is(err, ErrHostArgumentTransactionPayloadInvalid) {
		t.Fatalf("decode with trailing JSON = %v, want invalid payload", err)
	}
}

func TestHostArgumentTransactionPayloadRejectsInvalidMutationGraph(t *testing.T) {
	request := newCoordinatorTestRequest(t, "typed-payload-invalid-graph")
	tests := []struct {
		name string
		mutate func(*HostArgumentTransactionPayload)
	}{
		{"unknown location", func(p *HostArgumentTransactionPayload) { p.Mutations[0].LocationIdentity = "other-cell" }},
		{"non-increasing sequence", func(p *HostArgumentTransactionPayload) { p.Mutations[1].Sequence = 1 }},
		{"forward dependency", func(p *HostArgumentTransactionPayload) { p.Mutations[0].DependsOn = []uint64{2} }},
		{"missing dependency", func(p *HostArgumentTransactionPayload) { p.Mutations[1].DependsOn = []uint64{99} }},
		{"duplicate dependency", func(p *HostArgumentTransactionPayload) { p.Mutations[1].DependsOn = []uint64{1, 1} }},
		{"missing value", func(p *HostArgumentTransactionPayload) { p.Mutations[0].Value = nil }},
		{"invalid JSON value", func(p *HostArgumentTransactionPayload) { p.Mutations[0].Value.Data = json.RawMessage(`{"broken"`) }},
		{"unknown value kind", func(p *HostArgumentTransactionPayload) { p.Mutations[0].Value.Kind = "native-pointer" }},
		{"unknown mutation kind", func(p *HostArgumentTransactionPayload) { p.Mutations[0].Kind = "execute-arbitrary-code" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payload := validCoordinatorPayload(request)
			test.mutate(&payload)
			if _, err := MarshalHostArgumentTransactionPayload(request, payload); !errors.Is(err, ErrHostArgumentTransactionPayloadInvalid) {
				t.Fatalf("Marshal error = %v, want invalid payload", err)
			}
		})
	}
}

func TestHostArgumentTransactionPayloadRejectsUnknownSchemaAndFields(t *testing.T) {
	request := newCoordinatorTestRequest(t, "typed-payload-schema-version")
	payload := validCoordinatorPayload(request)
	payload.SchemaVersion++
	if _, err := MarshalHostArgumentTransactionPayload(request, payload); !errors.Is(err, ErrHostArgumentTransactionPayloadVersion) {
		t.Fatalf("future schema error = %v, want unsupported version", err)
	}

	payload = validCoordinatorPayload(request)
	encoded, err := MarshalHostArgumentTransactionPayload(request, payload)
	if err != nil { t.Fatal(err) }
	withUnknownField := append(encoded[:len(encoded)-1], []byte(`, "unexpected": true}`)...)
	if _, err := UnmarshalHostArgumentTransactionPayload(request, withUnknownField); !errors.Is(err, ErrHostArgumentTransactionPayloadInvalid) {
		t.Fatalf("unknown field error = %v, want invalid payload", err)
	}
}

func TestTypedPayloadStoreRoundTrip(t *testing.T) {
	store, err := OpenFileHostArgumentTransactionStagingStore(filepath.Join(t.TempDir(), "staging"))
	if err != nil { t.Fatal(err) }
	request := newCoordinatorTestRequest(t, "typed-payload-store")
	want := validCoordinatorPayload(request)
	if err := SaveHostArgumentTransactionPayload(context.Background(), store, request, want); err != nil { t.Fatal(err) }
	got, err := LoadHostArgumentTransactionPayload(context.Background(), store, request)
	if err != nil { t.Fatal(err) }
	if got.AdapterIdentity != want.AdapterIdentity || len(got.Mutations) != len(want.Mutations) {
		t.Fatalf("loaded typed payload = %+v", got)
	}
}
