package interpreter

import (
	"context"
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestHostArgumentTransactionCommitClassifiesTerminalOutcome(t *testing.T) {
	definitiveFailure := errors.New("adapter rejected commit")
	unknownFailure := errors.New("transport lost after dispatch")
	tests := []struct {
		name          string
		configure     func(*atomicHostTransactionCoordinator)
		wantState     hostArgumentTransactionState
		wantUnknown   bool
		wantErr       bool
	}{
		{
			name: "committed",
			wantState: hostArgumentTransactionCommitted,
		},
		{
			name: "definitive failure",
			configure: func(coordinator *atomicHostTransactionCoordinator) {
				coordinator.commitErr = definitiveFailure
			},
			wantState: hostArgumentTransactionCommitFailed,
			wantErr: true,
		},
		{
			name: "unknown outcome",
			configure: func(coordinator *atomicHostTransactionCoordinator) {
				coordinator.commitErr = errors.Join(runtime.ErrHostArgumentCommitOutcomeUnknown, unknownFailure)
			},
			wantState: hostArgumentTransactionCommitOutcomeUnknown,
			wantUnknown: true,
			wantErr: true,
		},
		{
			name: "panic",
			configure: func(coordinator *atomicHostTransactionCoordinator) {
				coordinator.panicCommit = true
			},
			wantState: hostArgumentTransactionCommitOutcomeUnknown,
			wantUnknown: true,
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			coordinator := &atomicHostTransactionCoordinator{}
			if test.configure != nil {
				test.configure(coordinator)
			}
			scope := &hostArgumentTransactionScope{
				ctx: context.Background(),
				transaction: &atomicHostTransaction{owner: coordinator},
				state: hostArgumentTransactionActive,
			}

			err := scope.commit()
			if (err != nil) != test.wantErr {
				t.Fatalf("Commit error = %v, wantErr %t", err, test.wantErr)
			}
			if scope.state != test.wantState {
				t.Fatalf("state after Commit = %d, want %d", scope.state, test.wantState)
			}
			if test.wantUnknown && !errors.Is(err, runtime.ErrHostArgumentCommitOutcomeUnknown) {
				t.Fatalf("Commit error = %v, want ErrHostArgumentCommitOutcomeUnknown", err)
			}
			if coordinator.commitCalls != 1 {
				t.Fatalf("adapter Commit calls = %d, want exactly one", coordinator.commitCalls)
			}
			if coordinator.rollbackCalls != 0 {
				t.Fatalf("adapter Rollback calls = %d, want zero after Commit attempt", coordinator.rollbackCalls)
			}
		})
	}
}
