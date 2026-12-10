package interpreter

import (
	"context"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type metadataMutatingOperationCoordinator struct {
	received runtime.HostArgumentTransactionOperation
}

func (*metadataMutatingOperationCoordinator) Identity() string { return "metadata-coordinator" }
func (c *metadataMutatingOperationCoordinator) Begin(context.Context, string, []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	return &metadataSnapshotTestTransaction{}, nil
}
func (c *metadataMutatingOperationCoordinator) BeginOperation(_ context.Context, _ string, operation runtime.HostArgumentTransactionOperation, _ []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	c.received = operation
	if len(operation.Metadata) > 0 {
		operation.Metadata[0] = 'X'
	}
	return &metadataSnapshotTestTransaction{}, nil
}

type metadataSnapshotTestTransaction struct{}

func (*metadataSnapshotTestTransaction) Read(context.Context, runtime.HostArgumentTransactionLocation) (runtime.Variant, error) {
	return runtime.Empty(), nil
}
func (*metadataSnapshotTestTransaction) Stage(context.Context, runtime.HostArgumentTransactionLocation, runtime.Variant) error {
	return nil
}
func (*metadataSnapshotTestTransaction) Commit(context.Context) error   { return nil }
func (*metadataSnapshotTestTransaction) Rollback(context.Context) error { return nil }
func (*metadataSnapshotTestTransaction) Close() error                   { return nil }

func TestBeginHostArgumentTransactionCopiesCallerOwnedOperationMetadata(t *testing.T) {
	coordinator := &metadataMutatingOperationCoordinator{}
	metadata := []byte("caller-metadata")
	original := append([]byte(nil), metadata...)
	operation := &runtime.HostArgumentTransactionOperation{
		OperationID: "operation-1",
		OperationKind: "procedure",
		ModuleName: "Module1",
		ProcedureName: "Mutate",
		Metadata: metadata,
	}
	descriptor := runtime.HostArgumentTransactionDescriptor{
		Coordinator: coordinator,
		CoordinatorID: "metadata-coordinator",
		DomainIdentity: "workbook-1",
		Location: runtime.HostArgumentTransactionLocation{
			Identity: "cell-A1",
			Handle: new(int),
		},
	}
	scope, err := beginHostArgumentTransaction(nil, context.Background(), map[int]runtime.HostArgumentTransactionDescriptor{0: descriptor}, operation)
	if err != nil {
		t.Fatalf("begin transaction: %v", err)
	}
	if scope == nil {
		t.Fatal("transaction scope is nil")
	}
	if string(metadata) != string(original) {
		t.Fatalf("adapter mutated caller-owned metadata: got %q, want %q", metadata, original)
	}
	if len(coordinator.received.Metadata) != len(original) || coordinator.received.Metadata[0] != 'X' {
		t.Fatalf("adapter did not receive its mutable metadata snapshot: %q", coordinator.received.Metadata)
	}
	wantFingerprint := fingerprintHostArgumentInvocation(
		"metadata-coordinator", "workbook-1", "procedure", "Module1", "Mutate",
		[]runtime.HostArgumentTransactionLocation{descriptor.Location}, original,
	)
	if coordinator.received.Fingerprint != wantFingerprint {
		t.Fatalf("fingerprint = %q, want fingerprint of original metadata %q", coordinator.received.Fingerprint, wantFingerprint)
	}
	if err := scope.finish(nil); err != nil {
		t.Fatalf("finish transaction: %v", err)
	}
}
