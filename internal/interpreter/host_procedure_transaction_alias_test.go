package interpreter

import (
	"context"
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type duplicateStageGuardTransaction struct {
	stageCalls int
}

func (tx *duplicateStageGuardTransaction) Read(context.Context, runtime.HostArgumentTransactionLocation) (runtime.Variant, error) {
	return runtime.Long(1), nil
}
func (tx *duplicateStageGuardTransaction) Stage(context.Context, runtime.HostArgumentTransactionLocation, runtime.Variant) error {
	tx.stageCalls++
	return nil
}
func (tx *duplicateStageGuardTransaction) Commit(context.Context) error   { return nil }
func (tx *duplicateStageGuardTransaction) Rollback(context.Context) error { return nil }
func (tx *duplicateStageGuardTransaction) Close() error                   { return nil }

func TestHostArgumentTransactionScopeStagesAliasedLocationOnlyOnce(t *testing.T) {
	tx := &duplicateStageGuardTransaction{}
	location := runtime.HostArgumentTransactionLocation{Identity: "shared-cell", Handle: "opaque"}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		locations: map[int]runtime.HostArgumentTransactionLocation{
			0: location,
			1: location,
		},
	}

	if err := scope.stage(0, runtime.Long(10)); err != nil {
		t.Fatalf("first Stage: %v", err)
	}
	if err := scope.stage(1, runtime.Long(20)); err == nil {
		t.Fatal("second Stage through an alias unexpectedly succeeded")
	}
	if tx.stageCalls != 1 {
		t.Fatalf("adapter Stage calls = %d, want exactly one", tx.stageCalls)
	}
	if err := scope.stage(2, runtime.Long(30)); err == nil {
		t.Fatal("Stage for an unmapped argument unexpectedly succeeded")
	}
	if tx.stageCalls != 1 {
		t.Fatalf("adapter Stage calls after invalid argument = %d, want one", tx.stageCalls)
	}
}


type identitySnapshotCoordinator struct {
	identityCalls int
	beginCalls int
	operationCalls int
}

func (c *identitySnapshotCoordinator) Identity() string {
	c.identityCalls++
	if c.identityCalls > 1 {
		panic("Coordinator.Identity called more than once")
	}
	return "identity-snapshot-coordinator"
}

func (c *identitySnapshotCoordinator) Begin(context.Context, string, []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	c.beginCalls++
	return &duplicateStageGuardTransaction{}, nil
}

func (c *identitySnapshotCoordinator) BeginOperation(_ context.Context, _ string, operation runtime.HostArgumentTransactionOperation, _ []runtime.HostArgumentTransactionLocation) (runtime.HostArgumentTransaction, error) {
	c.operationCalls++
	if operation.Fingerprint == "" {
		return nil, errors.New("operation fingerprint is empty")
	}
	return &duplicateStageGuardTransaction{}, nil
}

type identitySnapshotReference struct {
	coordinator *identitySnapshotCoordinator
}

func (*identitySnapshotReference) Read() (runtime.Variant, error) { return runtime.Long(1), nil }
func (*identitySnapshotReference) Write(runtime.Variant) error { return nil }
func (r *identitySnapshotReference) ArgumentReferenceIdentity() string { return "cell-A1" }
func (r *identitySnapshotReference) HostArgumentTransactionDescriptor() (runtime.HostArgumentTransactionDescriptor, error) {
	return runtime.HostArgumentTransactionDescriptor{
		Coordinator: r.coordinator,
		CoordinatorID: "identity-snapshot-coordinator",
		DomainIdentity: "workbook",
		Location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque-A1"},
	}, nil
}

func TestRecoverableHostTransactionFingerprintReusesPreflightCoordinatorIdentity(t *testing.T) {
	coordinator := &identitySnapshotCoordinator{}
	reference := &identitySnapshotReference{coordinator: coordinator}
	parameters := []*ast.Parameter{{Name: "value", Passing: ast.ByRef}}
	supplied := []HostCallArgument{{Value: runtime.Empty(), Reference: reference}}
	descriptors, err := snapshotHostArgumentTransactions(parameters, supplied, []int{0}, map[int]string{0: "cell-A1"})
	if err != nil {
		t.Fatalf("snapshot transaction descriptors: %v", err)
	}
	if coordinator.identityCalls != 1 {
		t.Fatalf("Coordinator.Identity calls after preflight = %d, want 1", coordinator.identityCalls)
	}

	operation := &runtime.HostArgumentTransactionOperation{
		OperationID: "operation-identity-snapshot",
		OperationKind: "vba-procedure-call",
		ModuleName: "module",
		ProcedureName: "procedure",
	}
	scope, err := beginHostArgumentTransaction(nil, context.Background(), descriptors, operation)
	if err != nil {
		t.Fatalf("begin recoverable transaction: %v", err)
	}
	if scope == nil {
		t.Fatal("transaction scope is nil")
	}
	if coordinator.identityCalls != 1 {
		t.Fatalf("Coordinator.Identity calls after fingerprint = %d, want cached preflight value (1)", coordinator.identityCalls)
	}
	if coordinator.operationCalls != 1 || coordinator.beginCalls != 0 {
		t.Fatalf("BeginOperation/Begin calls = %d/%d, want 1/0", coordinator.operationCalls, coordinator.beginCalls)
	}
	if operation.Fingerprint == "" {
		t.Fatal("operation fingerprint was not populated")
	}
	if err := scope.finish(nil); err != nil {
		t.Fatalf("finish transaction: %v", err)
	}
}
