package govba

import "testing"

func TestMutationIdempotencyKeyIsStableAndScoped(t *testing.T) {
	request := newCoordinatorTestRequest(t, "mutation-idempotency-key")
	mutation := HostArgumentTransactionMutation{Sequence: 7}
	first, err := HostArgumentTransactionMutationIdempotencyKey(request, mutation)
	if err != nil { t.Fatal(err) }
	second, err := HostArgumentTransactionMutationIdempotencyKey(request, mutation)
	if err != nil { t.Fatal(err) }
	if first != second { t.Fatalf("same identity produced different keys: %q != %q", first, second) }

	otherSequence, err := HostArgumentTransactionMutationIdempotencyKey(request, HostArgumentTransactionMutation{Sequence: 8})
	if err != nil { t.Fatal(err) }
	if first == otherSequence { t.Fatal("different mutation sequence reused the same idempotency key") }

	otherOperation := request
	otherOperation.OperationID = HostArgumentTransactionOperationID("another-operation")
	otherID, err := HostArgumentTransactionMutationIdempotencyKey(otherOperation, mutation)
	if err != nil { t.Fatal(err) }
	if first == otherID { t.Fatal("different operation identity reused the same idempotency key") }
}

func TestMutationIdempotencyKeyRejectsZeroSequence(t *testing.T) {
	request := newCoordinatorTestRequest(t, "mutation-idempotency-zero")
	if _, err := HostArgumentTransactionMutationIdempotencyKey(request, HostArgumentTransactionMutation{}); err == nil {
		t.Fatal("zero sequence accepted")
	}
}


func TestMutationIdempotencyKeyBindsDomainAndRequestFingerprint(t *testing.T) {
	request := newCoordinatorTestRequest(t, "mutation-idempotency-domain-fingerprint")
	mutation := HostArgumentTransactionMutation{Sequence: 3}
	original, err := HostArgumentTransactionMutationIdempotencyKey(request, mutation)
	if err != nil {
		t.Fatal(err)
	}

	differentDomain, err := NewHostArgumentTransactionOperationRequest(
		request.OperationID,
		HostArgumentTransactionFingerprintInput{
			CoordinatorIdentity: request.CoordinatorIdentity,
			DomainIdentity: "another-domain",
			OperationKind: request.OperationKind,
			Locations: append([]HostArgumentLocation(nil), request.Locations...),
			Metadata: append([]byte(nil), request.Metadata...),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	domainKey, err := HostArgumentTransactionMutationIdempotencyKey(differentDomain, mutation)
	if err != nil {
		t.Fatal(err)
	}
	if original == domainKey {
		t.Fatal("different transaction domain reused the same idempotency key")
	}

	differentFingerprint, err := NewHostArgumentTransactionOperationRequest(
		request.OperationID,
		HostArgumentTransactionFingerprintInput{
			CoordinatorIdentity: request.CoordinatorIdentity,
			DomainIdentity: request.DomainIdentity,
			OperationKind: request.OperationKind,
			Locations: append([]HostArgumentLocation(nil), request.Locations...),
			Metadata: append(append([]byte(nil), request.Metadata...), []byte("-different-input")...),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	fingerprintKey, err := HostArgumentTransactionMutationIdempotencyKey(differentFingerprint, mutation)
	if err != nil {
		t.Fatal(err)
	}
	if original == fingerprintKey {
		t.Fatal("different request fingerprint reused the same idempotency key")
	}
}
