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
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	after, _ := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	return HostArgumentTransactionPayload{
		SchemaVersion: HostArgumentTransactionPayloadSchemaVersion,
		AdapterIdentity: request.CoordinatorIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Mutations: []HostArgumentTransactionMutation{
			{
				Sequence: 1,
				ExpectedBefore: &before,
				ExpectedAfter: &after,
				Kind: HostArgumentTransactionMutationSetValue,
				LocationIdentity: location,
				Value: &HostArgumentTransactionValue{
					Kind: HostArgumentTransactionValueString,
					Data: json.RawMessage(`"updated value"`),
				},
			},
			{
				Sequence: 2,
				ExpectedBefore: &before,
				ExpectedAfter: &after,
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

func TestHostArgumentTransactionPayloadRejectsCoordinatorIdentityMismatch(t *testing.T) {
	request := newCoordinatorTestRequest(t, "typed-payload-adapter-identity")
	payload := validCoordinatorPayload(request)
	payload.AdapterIdentity = "different-adapter"
	if _, err := MarshalHostArgumentTransactionPayload(request, payload); !errors.Is(err, ErrHostArgumentTransactionPayloadInvalid) {
		t.Fatalf("adapter identity mismatch error=%v; want invalid payload", err)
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


func TestHostArgumentTransactionMutationRecoveryClassification(t *testing.T) {
	request := newCoordinatorTestRequest(t, "mutation-state-classification")
	mutation := validCoordinatorPayload(request).Mutations[0]
	before, err := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	if err != nil { t.Fatal(err) }
	after, err := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	if err != nil { t.Fatal(err) }
	mutation.ExpectedBefore = &before
	mutation.ExpectedAfter = &after

	disposition, err := ClassifyHostArgumentTransactionMutation(mutation, before)
	if err != nil || disposition != HostArgumentTransactionMutationApply {
		t.Fatalf("before classification = %q, %v", disposition, err)
	}
	disposition, err = ClassifyHostArgumentTransactionMutation(mutation, after)
	if err != nil || disposition != HostArgumentTransactionMutationAlreadyApplied {
		t.Fatalf("after classification = %q, %v", disposition, err)
	}
	other, err := NewHostArgumentTransactionStateCondition(true, []byte("external edit"))
	if err != nil { t.Fatal(err) }
	disposition, err = ClassifyHostArgumentTransactionMutation(mutation, other)
	if err != nil || disposition != HostArgumentTransactionMutationConflict {
		t.Fatalf("external edit classification = %q, %v", disposition, err)
	}
}

func TestHostArgumentTransactionMutationClassifiesAbsentAndRejectsMalformedDigest(t *testing.T) {
	absent, err := NewHostArgumentTransactionStateCondition(false, nil)
	if err != nil { t.Fatal(err) }
	present, err := NewHostArgumentTransactionStateCondition(true, []byte("created"))
	if err != nil { t.Fatal(err) }
	mutation := HostArgumentTransactionMutation{
		ExpectedBefore: &absent,
		ExpectedAfter: &present,
	}
	disposition, err := ClassifyHostArgumentTransactionMutation(mutation, absent)
	if err != nil || disposition != HostArgumentTransactionMutationApply {
		t.Fatalf("absent before state = %q, %v", disposition, err)
	}
	disposition, err = ClassifyHostArgumentTransactionMutation(mutation, present)
	if err != nil || disposition != HostArgumentTransactionMutationAlreadyApplied {
		t.Fatalf("present after state = %q, %v", disposition, err)
	}
	malformed := HostArgumentTransactionStateCondition{Exists: true, SHA256: "not-a-digest"}
	if _, err := ClassifyHostArgumentTransactionMutation(mutation, malformed); !errors.Is(err, ErrHostArgumentTransactionPayloadInvalid) {
		t.Fatalf("malformed observed digest error = %v", err)
	}
}

func TestHostArgumentTransactionPayloadRequiresStateConditions(t *testing.T) {
	request := newCoordinatorTestRequest(t, "mutation-state-conditions-required")
	payload := validCoordinatorPayload(request)
	payload.Mutations[0].ExpectedBefore = nil
	if _, err := MarshalHostArgumentTransactionPayload(request, payload); !errors.Is(err, ErrHostArgumentTransactionPayloadInvalid) {
		t.Fatalf("missing before condition error = %v", err)
	}
	payload = validCoordinatorPayload(request)
	payload.Mutations[0].ExpectedAfter.SHA256 = "bad"
	if _, err := MarshalHostArgumentTransactionPayload(request, payload); !errors.Is(err, ErrHostArgumentTransactionPayloadInvalid) {
		t.Fatalf("malformed after digest error = %v", err)
	}
}


func TestHostArgumentTransactionRecoveryPlanRejectsPartialConflict(t *testing.T) {
	request := newCoordinatorTestRequest(t, "mutation-recovery-plan")
	payload := validCoordinatorPayload(request)
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	after, _ := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	external, _ := NewHostArgumentTransactionStateCondition(true, []byte("external"))
	for i := range payload.Mutations {
		payload.Mutations[i].ExpectedBefore = &before
		payload.Mutations[i].ExpectedAfter = &after
	}
	plan, err := PlanHostArgumentTransactionRecovery(payload, map[uint64]HostArgumentTransactionStateCondition{
		1: before,
		2: after,
	})
	if err != nil { t.Fatal(err) }
	if len(plan) != 2 || plan[0].Disposition != HostArgumentTransactionMutationApply || plan[1].Disposition != HostArgumentTransactionMutationAlreadyApplied {
		t.Fatalf("recovery plan = %+v", plan)
	}
	if _, err := PlanHostArgumentTransactionRecovery(payload, map[uint64]HostArgumentTransactionStateCondition{
		1: before,
		2: external,
	}); !errors.Is(err, ErrHostArgumentTransactionPayloadInvalid) {
		t.Fatalf("partial conflict error = %v, want invalid/conflict", err)
	}
	if _, err := PlanHostArgumentTransactionRecovery(payload, map[uint64]HostArgumentTransactionStateCondition{
		1: before,
	}); !errors.Is(err, ErrHostArgumentTransactionPayloadInvalid) {
		t.Fatalf("missing observation error = %v, want invalid", err)
	}
}


type testMutationReceiptStore struct {
	receipts map[uint64]HostArgumentTransactionMutationReceipt
}

func (s *testMutationReceiptStore) Load(ctx context.Context, request HostArgumentTransactionOperationRequest, sequence uint64) (HostArgumentTransactionMutationReceipt, error) {
	if err := ctx.Err(); err != nil { return HostArgumentTransactionMutationReceipt{}, err }
	receipt, ok := s.receipts[sequence]
	if !ok { return HostArgumentTransactionMutationReceipt{}, ErrHostArgumentTransactionMutationReceiptNotFound }
	return receipt, nil
}

func (s *testMutationReceiptStore) Save(ctx context.Context, request HostArgumentTransactionOperationRequest, receipt HostArgumentTransactionMutationReceipt) error {
	if err := ctx.Err(); err != nil { return err }
	if s.receipts == nil { s.receipts = make(map[uint64]HostArgumentTransactionMutationReceipt) }
	s.receipts[receipt.Sequence] = receipt
	return nil
}

func TestHostArgumentTransactionMutationReceiptProgressAndTerminalStates(t *testing.T) {
	request := newCoordinatorTestRequest(t, "mutation-receipt-progress")
	store := &testMutationReceiptStore{}
	before, _ := NewHostArgumentTransactionStateCondition(true, []byte("before"))
	after, _ := NewHostArgumentTransactionStateCondition(true, []byte("after"))
	applying := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Sequence: 1,
		State: HostArgumentTransactionMutationReceiptApplying,
		ObservedState: &before,
	}
	if err := AdvanceHostArgumentTransactionMutationReceipt(context.Background(), store, request, applying); err != nil { t.Fatal(err) }
	// Repeating the same durable receipt is idempotent.
	if err := AdvanceHostArgumentTransactionMutationReceipt(context.Background(), store, request, applying); err != nil { t.Fatal(err) }
	applied := applying
	applied.State = HostArgumentTransactionMutationReceiptApplied
	applied.ObservedState = &after
	if err := AdvanceHostArgumentTransactionMutationReceipt(context.Background(), store, request, applied); err != nil { t.Fatal(err) }
	if err := AdvanceHostArgumentTransactionMutationReceipt(context.Background(), store, request, applying); !errors.Is(err, ErrHostArgumentTransactionMutationReceiptConflict) {
		t.Fatalf("terminal regression error = %v, want receipt conflict", err)
	}
}

func TestHostArgumentTransactionMutationReceiptRequiresApplyingFirst(t *testing.T) {
	request := newCoordinatorTestRequest(t, "mutation-receipt-first-state")
	store := &testMutationReceiptStore{}
	condition, _ := NewHostArgumentTransactionStateCondition(true, []byte("value"))
	receipt := HostArgumentTransactionMutationReceipt{
		DomainIdentity: request.DomainIdentity,
		OperationID: string(request.OperationID),
		Fingerprint: request.Fingerprint,
		Sequence: 1,
		State: HostArgumentTransactionMutationReceiptApplied,
		ObservedState: &condition,
	}
	if err := AdvanceHostArgumentTransactionMutationReceipt(context.Background(), store, request, receipt); !errors.Is(err, ErrInvalidHostArgumentTransactionState) {
		t.Fatalf("first Applied receipt error = %v, want invalid state", err)
	}
	receipt.State = HostArgumentTransactionMutationReceiptApplying
	receipt.Fingerprint = "different"
	if err := AdvanceHostArgumentTransactionMutationReceipt(context.Background(), store, request, receipt); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("mismatched receipt error = %v, want invalid transaction", err)
	}
}
