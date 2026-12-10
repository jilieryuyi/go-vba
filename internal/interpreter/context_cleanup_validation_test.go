package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestValidateCleanupAcceptsEmptyAndConsistentContext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.ValidateCleanup(); err != nil {
		t.Fatalf("new Context cleanup ledger: %v", err)
	}

	ctx.retainPendingEnumeratorCleanup(func() error { return nil })
	if err := ctx.ValidateCleanup(); err != nil {
		t.Fatalf("consistent pending enumerator ledger: %v", err)
	}
}

func TestValidateCleanupReportsQueueTokenMisplacementAndDuplicate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	entry := ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, func() error { return nil })
	ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, entry)
	// Simulate a bookkeeping defect: the same token is attached to two queues.
	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{
		token: entry.token,
		cleanup: func() error { return nil },
	})

	err := ctx.ValidateCleanup()
	if !errors.Is(err, ErrCleanupDiagnosticsInvalid) {
		t.Fatalf("ValidateCleanup error = %v, want ErrCleanupDiagnosticsInvalid", err)
	}
	for _, fragment := range []string{"host-lease", "enumerator", "also attached"} {
		if !strings.Contains(err.Error(), fragment) {
			t.Fatalf("ValidateCleanup error %q does not identify %q", err, fragment)
		}
	}
}

func TestValidateCleanupRejectsForeignAndCompletedEnvironmentTokens(t *testing.T) {
	t.Run("foreign registry", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		foreign := NewEvaluationContext(semantic.ModuleOptions{})
		environment := NewEnvironment()
		if _, err := foreign.ensureEnvironmentCleanupToken(environment, cleanupOwnerEnvironment); err != nil {
			t.Fatalf("register foreign Environment token: %v", err)
		}
		ctx.staticLocals[nil] = environment
		err := ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "different cleanup registry") {
			t.Fatalf("ValidateCleanup error = %v, want foreign registry diagnostic", err)
		}
	})

	t.Run("completed token still attached", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		environment := NewEnvironment()
		token, err := ctx.ensureEnvironmentCleanupToken(environment, cleanupOwnerEnvironment)
		if err != nil {
			t.Fatalf("register Environment token: %v", err)
		}
		if !token.Complete() {
			t.Fatal("complete Environment token")
		}
		ctx.staticLocals[nil] = environment
		err = ctx.ValidateCleanup()
		if !errors.Is(err, ErrCleanupDiagnosticsInvalid) ||
			!strings.Contains(err.Error(), "completed or unregistered token") {
			t.Fatalf("ValidateCleanup error = %v, want stale token diagnostic", err)
		}
	})
}
