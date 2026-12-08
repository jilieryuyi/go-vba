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
