package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestOperationLeaseReleaseIsIdempotent(t *testing.T) {
	tests := []struct {
		name  string
		begin func(*EvaluationContext) (func(), error)
	}{
		{
			name: "internal",
			begin: func(ctx *EvaluationContext) (func(), error) {
				return ctx.beginOperation()
			},
		},
		{
			name: "external",
			begin: func(ctx *EvaluationContext) (func(), error) {
				return ctx.beginExternalOperation()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			releaseFirst, err := tt.begin(ctx)
			if err != nil {
				t.Fatalf("begin first operation: %v", err)
			}
			releaseSecond, err := tt.begin(ctx)
			if err != nil {
				t.Fatalf("begin second operation: %v", err)
			}

			releaseFirst()
			releaseFirst() // A duplicate release must not consume the second lease.

			ctx.operationMu.Lock()
			active := ctx.activeOperations
			ctx.operationMu.Unlock()
			if active != 1 {
				t.Fatalf("active operations after duplicate release = %d, want 1", active)
			}

			if err := ctx.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
				t.Fatalf("Close while second lease is active = %v, want ErrEvaluationContextCloseReentrant", err)
			}
			if ctx.closed {
				t.Fatal("context closed while second operation lease remained active")
			}

			releaseSecond()
			if err := ctx.Close(); err != nil {
				t.Fatalf("Close after all leases released: %v", err)
			}
			if !ctx.closed {
				t.Fatal("context did not close after all operation leases were released")
			}
		})
	}
}
