package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"\n\t"github.com/jilieryuyi/go-vba/internal/semantic"
)

type lvalueCleanupRetryState struct {
	failNext int
	clones   int
	releases int
}

type lvalueCleanupRetryObject struct {
	state  *lvalueCleanupRetryState
	closed bool
}

func (*lvalueCleanupRetryObject) VBATypeName() string { return "ILValueCleanupRetry" }

func (o *lvalueCleanupRetryObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.clones++
	return &lvalueCleanupRetryObject{state: o.state}, nil
}

func (o *lvalueCleanupRetryObject) Close() error {
	if o.closed {
		return nil
	}
	if o.state.failNext > 0 {
		o.state.failNext--
		return errors.New("transient indexed l-value Release failure")
	}
	o.closed = true
	o.state.releases++
	return nil
}

// Environment.Close must continue releasing earlier snapshots after a later
// snapshot fails, and retain only the failed snapshot for a subsequent retry.
// Reusing the source slice as the pending buffer while iterating backwards
// would overwrite an unvisited entry and retry the failed object immediately.
func TestEnvironmentCloseDoesNotOverwriteUnvisitedLValueSnapshots(t *testing.T) {
	firstState := &lvalueCleanupRetryState{}
	secondState := &lvalueCleanupRetryState{failNext: 1}
	owner := NewEnvironment()
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.Variables = owner

	_, err := ctx.retainLValueVariantSnapshots([]runtime.Variant{
		runtime.ObjectValue(&lvalueCleanupRetryObject{state: firstState}),
		runtime.ObjectValue(&lvalueCleanupRetryObject{state: secondState}),
	})
	if err != nil {
		t.Fatalf("retain l-value snapshots: %v", err)
	}
	if firstState.clones != 1 || secondState.clones != 1 {
		t.Fatalf("snapshot clone counts = (%d, %d), want (1, 1)", firstState.clones, secondState.clones)
	}

	if err := owner.Close(); err == nil {
		t.Fatal("first Close should report the second snapshot's transient Release failure")
	}
	if firstState.releases != 1 {
		t.Fatalf("first snapshot Releases after initial Close = %d, want 1", firstState.releases)
	}
	if secondState.releases != 0 {
		t.Fatalf("second snapshot Releases after initial Close = %d, want 0 because its first Release failed", secondState.releases)
	}
	if len(owner.lvalueCleanup) != 1 {
		t.Fatalf("pending l-value snapshots after initial Close = %d, want only the failed snapshot", len(owner.lvalueCleanup))
	}

	if err := owner.Close(); err != nil {
		t.Fatalf("second Close should retry the failed snapshot: %v", err)
	}
	if firstState.releases != 1 {
		t.Fatalf("first snapshot Releases after retry = %d, want 1 (no duplicate cleanup)", firstState.releases)
	}
	if secondState.releases != 1 {
		t.Fatalf("second snapshot Releases after retry = %d, want 1", secondState.releases)
	}
	if len(owner.lvalueCleanup) != 0 {
		t.Fatalf("pending l-value snapshots after successful retry = %d, want 0", len(owner.lvalueCleanup))
	}
}
