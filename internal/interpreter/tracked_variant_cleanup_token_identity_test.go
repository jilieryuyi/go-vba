package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var errTrackedVariantReleaseOnce = errors.New("tracked Variant Release failed once")

type trackedVariantRetryObject struct {
	attempts int
	closed   bool
}

func (*trackedVariantRetryObject) VBATypeName() string { return "TrackedVariantRetry" }

func (o *trackedVariantRetryObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &trackedVariantRetryObject{}, nil
}

func (o *trackedVariantRetryObject) Close() error {
	if o.closed {
		return nil
	}
	o.attempts++
	if o.attempts == 1 {
		return errTrackedVariantReleaseOnce
	}
	o.closed = true
	return nil
}

func TestTrackedVariantCleanupPreservesTokenIdentityAcrossRetry(t *testing.T) {
	tests := []struct {
		name  string
		owner string
		queue func(*EvaluationContext, runtime.Variant) *trackedVariantCleanup
	}{
		{
			name:  "temporary Variant",
			owner: cleanupOwnerVariant,
			queue: func(ctx *EvaluationContext, value runtime.Variant) *trackedVariantCleanup {
				entry := ctx.trackVariantCleanup(value)
				ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)
				return &ctx.pendingVariantCleanup[len(ctx.pendingVariantCleanup)-1]
			},
		},
		{
			name:  "persistent LValue",
			owner: cleanupOwnerLValue,
			queue: func(ctx *EvaluationContext, value runtime.Variant) *trackedVariantCleanup {
				entry := ctx.trackLValueCleanup(value)
				ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, entry)
				return &ctx.pendingLValueCleanup[len(ctx.pendingLValueCleanup)-1]
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			object := &trackedVariantRetryObject{}
			entry := test.queue(ctx, runtime.ObjectValue(object))
			if entry.token == nil {
				t.Fatal("cleanup queue entry has no dependency token")
			}
			token := entry.token
			tokenID := token.ID()
			if tokenID == 0 || token.Owner() != test.owner {
				t.Fatalf("initial token = id %d owner %q, want non-zero ID and owner %q", tokenID, token.Owner(), test.owner)
			}

			firstErr := ctx.Close()
			if !errors.Is(firstErr, errTrackedVariantReleaseOnce) {
				t.Fatalf("first Close error = %v, want transient Release failure", firstErr)
			}
			if entry.token != token || token.ID() != tokenID || token.Owner() != test.owner {
				t.Fatalf("failed cleanup changed token identity/owner: entry=%p token=%p id=%d owner=%q", entry.token, token, token.ID(), token.Owner())
			}
			if got := ctx.cleanupDependencies.PendingFor(test.owner); got != 1 {
				t.Fatalf("pending %s tokens after failure = %d, want 1", test.owner, got)
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("second Close should finish cleanup: %v", err)
			}
			if object.attempts != 2 || !object.closed {
				t.Fatalf("Release attempts=%d closed=%v, want 2/true", object.attempts, object.closed)
			}
			if got := ctx.cleanupDependencies.PendingFor(test.owner); got != 0 {
				t.Fatalf("pending %s tokens after retry = %d, want 0", test.owner, got)
			}
			if !ctx.closed {
				t.Fatal("context did not close after tracked Variant cleanup")
			}
		})
	}
}


type externallyCompletedVariantObject struct {
	releases int
}

func (*externallyCompletedVariantObject) VBATypeName() string { return "ExternallyCompletedVariant" }
func (o *externallyCompletedVariantObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &externallyCompletedVariantObject{}, nil
}
func (o *externallyCompletedVariantObject) Close() error {
	o.releases++
	return nil
}

func TestTrackedVariantQueuesDiscardExternallyCompletedTokens(t *testing.T) {
	tests := []struct {
		name string
		owner string
		enqueue func(*EvaluationContext, runtime.Variant) *trackedVariantCleanup
		queueLen func(*EvaluationContext) int
	}{
		{
			name: "temporary Variant",
			owner: cleanupOwnerVariant,
			enqueue: func(ctx *EvaluationContext, value runtime.Variant) *trackedVariantCleanup {
				entry := ctx.trackVariantCleanup(value)
				ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, entry)
				return &ctx.pendingVariantCleanup[len(ctx.pendingVariantCleanup)-1]
			},
			queueLen: func(ctx *EvaluationContext) int { return len(ctx.pendingVariantCleanup) },
		},
		{
			name: "persistent LValue",
			owner: cleanupOwnerLValue,
			enqueue: func(ctx *EvaluationContext, value runtime.Variant) *trackedVariantCleanup {
				entry := ctx.trackLValueCleanup(value)
				ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, entry)
				return &ctx.pendingLValueCleanup[len(ctx.pendingLValueCleanup)-1]
			},
			queueLen: func(ctx *EvaluationContext) int { return len(ctx.pendingLValueCleanup) },
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			object := &externallyCompletedVariantObject{}
			entry := test.enqueue(ctx, runtime.ObjectValue(object))
			if entry.token == nil || entry.token.Owner() != test.owner {
				t.Fatalf("tracked token = %#v, want owner %q", entry.token, test.owner)
			}

			// A borrower/proxy owner releases the graph before Context.Close
			// reaches the fallback queue and then discharges the shared token.
			if err := object.Close(); err != nil {
				t.Fatalf("external owner release: %v", err)
			}
			if !entry.token.Complete() {
				t.Fatal("external owner failed to complete cleanup token")
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("Close should discard completed queue entry: %v", err)
			}
			if object.releases != 1 {
				t.Fatalf("object release count = %d, want exactly 1", object.releases)
			}
			if test.queueLen(ctx) != 0 || !ctx.closed {
				t.Fatalf("queue length=%d closed=%v, want 0/true", test.queueLen(ctx), ctx.closed)
			}
			if pending := ctx.cleanupDependencies.Pending(); pending != 0 {
				t.Fatalf("pending cleanup tokens = %d, want 0", pending)
			}
			if err := ctx.ValidateCleanup(); err != nil {
				t.Fatalf("final cleanup validation: %v", err)
			}
		})
	}
}
