package interpreter

import (
	"context"
	"errors"
	"strings"
	"testing"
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
