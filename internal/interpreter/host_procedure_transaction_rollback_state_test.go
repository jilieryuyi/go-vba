package interpreter

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestHostArgumentTransactionRollbackFailureHasDistinctTerminalState(t *testing.T) {
	adapterFailure := errors.New("adapter rollback failed")
	tests := []struct {
		name      string
		configure func(*atomicHostTransactionCoordinator)
		wantError string
	}{
		{
			name: "returned error",
			configure: func(coordinator *atomicHostTransactionCoordinator) {
				coordinator.rollbackErr = adapterFailure
			},
			wantError: "adapter rollback failed",
		},
		{
			name: "panic",
			configure: func(coordinator *atomicHostTransactionCoordinator) {
				coordinator.panicRollback = true
			},
			wantError: "Rollback panicked",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			coordinator := &atomicHostTransactionCoordinator{}
			test.configure(coordinator)
			scope := &hostArgumentTransactionScope{
				ctx:         context.Background(),
				transaction: &atomicHostTransaction{owner: coordinator},
				state:       hostArgumentTransactionActive,
			}

			err := scope.rollback()
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("Rollback error = %v, want diagnostic containing %q", err, test.wantError)
			}
			if scope.state != hostArgumentTransactionRollbackFailed {
				t.Fatalf("state after failed Rollback = %d, want rollback-failed state %d",
					scope.state, hostArgumentTransactionRollbackFailed)
			}

			// A failed terminal operation must not be retried implicitly.
			secondErr := scope.rollback()
			if secondErr != nil {
				t.Fatalf("second Rollback should be a no-op, got %v", secondErr)
			}
			if coordinator.rollbackCalls != 1 {
				t.Fatalf("adapter Rollback calls = %d, want exactly one", coordinator.rollbackCalls)
			}
		})
	}
}

func TestHostArgumentTransactionSuccessfulRollbackUsesRolledBackState(t *testing.T) {
	coordinator := &atomicHostTransactionCoordinator{}
	scope := &hostArgumentTransactionScope{
		ctx:         context.Background(),
		transaction: &atomicHostTransaction{owner: coordinator},
		state:       hostArgumentTransactionActive,
	}

	if err := scope.rollback(); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if scope.state != hostArgumentTransactionRolledBack {
		t.Fatalf("state after successful Rollback = %d, want rolled-back state %d",
			scope.state, hostArgumentTransactionRolledBack)
	}
	if coordinator.rollbackCalls != 1 {
		t.Fatalf("adapter Rollback calls = %d, want 1", coordinator.rollbackCalls)
	}
}


func TestHostArgumentTransactionRollbackFailureRetainsUnknownPrivateStagingState(t *testing.T) {
	rollbackFailure := errors.New("adapter could not discard private staging state")
	coordinator := &atomicHostTransactionCoordinator{
		rollbackErr: rollbackFailure,
		rollbackPreserveStagingOnFailure: true,
	}
	tx := &atomicHostTransaction{
		owner: coordinator,
		staged: map[string]runtime.Variant{"cell-A1": runtime.Long(11)},
		stagedArrays: map[string]runtime.Variant{"array-A1": runtime.Empty()},
		stagedArrayMetadata: map[string]runtime.ArrayArgumentMetadata{
			"array-A1": {ElementDefault: runtime.Long(0)},
		},
	}
	scope := &hostArgumentTransactionScope{
		ctx: context.Background(),
		transaction: tx,
		state: hostArgumentTransactionActive,
	}

	err := scope.finish(errors.New("procedure execution failed"))
	if !errors.Is(err, rollbackFailure) {
		t.Fatalf("finish error = %v, want Rollback failure", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateRollbackFailed ||
		!transactionErr.Outcome.RollbackAttempted || transactionErr.Outcome.RollbackSucceeded ||
		!errors.Is(transactionErr.Outcome.RollbackError, rollbackFailure) {
		t.Fatalf("Rollback outcome = %#v; want explicit failed/unknown rollback", transactionErr.Outcome)
	}
	if len(tx.staged) != 1 || len(tx.stagedArrays) != 1 || len(tx.stagedArrayMetadata) != 1 {
		t.Fatalf("adapter private staged state after failed Rollback = scalar:%d array:%d metadata:%d; want retained state",
			len(tx.staged), len(tx.stagedArrays), len(tx.stagedArrayMetadata))
	}
	if coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("Commit/Rollback/Close calls = %d/%d/%d, want 0/1/1",
			coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}
