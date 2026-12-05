package interpreter

import (
	"context"
	"testing"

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
