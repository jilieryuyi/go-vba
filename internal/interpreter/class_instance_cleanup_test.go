package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func newCleanupTestEnvironment(t *testing.T, state *environmentOwnedObjectState) *Environment {
	t.Helper()
	env := NewEnvironment()
	if err := env.Declare("item", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	return env
}

func TestClassInstanceDisposeReleasesFieldAndStaticCOMReferences(t *testing.T) {
	state := &environmentOwnedObjectState{}
	fields := newCleanupTestEnvironment(t, state)
	static := newCleanupTestEnvironment(t, state)
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "CleanupProbe"}},
		fields: fields,
		staticLocals: map[string]*Environment{"worker": static},
	}

	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("released COM references = %d, want 2", state.releases)
	}
	if !instance.disposed {
		t.Fatal("instance was not marked disposed")
	}
	if instance.fields != nil || instance.staticLocals != nil {
		t.Fatal("disposed instance retained owned environments")
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("repeated dispose: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("repeated dispose released references again: %d", state.releases)
	}
}

func TestClassInstanceDisposeRetriesFailedCOMReleaseWithoutRepeatingTermination(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	fields := newCleanupTestEnvironment(t, state)
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "CleanupProbe"}},
		fields: fields,
		initialized: false,
	}

	if err := instance.dispose(); err == nil {
		t.Fatal("expected first COM Release failure")
	}
	if instance.disposed {
		t.Fatal("instance marked disposed while owned COM reference remained")
	}
	if instance.fields == nil {
		t.Fatal("failed environment was discarded instead of retained for retry")
	}
	if state.releases != 0 {
		t.Fatalf("successful releases after injected failure = %d, want 0", state.releases)
	}

	if err := instance.dispose(); err != nil {
		t.Fatalf("retry dispose: %v", err)
	}
	if !instance.disposed || instance.fields != nil {
		t.Fatal("successful retry did not finish disposal")
	}
	if state.releases != 1 {
		t.Fatalf("successful releases after retry = %d, want 1", state.releases)
	}
}

// A failed temporary ByRef cleanup must not prevent later temporary arguments
// from being released, and a retry must visit only the failed cells.
func TestClassInstanceTemporaryArgumentCleanupRetriesOnlyFailedCells(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	firstEnv := newCleanupTestEnvironment(t, state)
	secondEnv := newCleanupTestEnvironment(t, state)
	first, err := firstEnv.findVariable("item")
	if err != nil {
		t.Fatal(err)
	}
	second, err := secondEnv.findVariable("item")
	if err != nil {
		t.Fatal(err)
	}
	first.temporary = true
	second.temporary = true

	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "CleanupProbe"}},
	}
	args := []procedureArgument{{cell: first}, {cell: second}}
	if err := instance.cleanupTemporaryArgumentCells(args); err == nil {
		t.Fatal("expected first temporary argument cleanup to fail")
	}
	if len(instance.pendingArgumentCells) != 1 || instance.pendingArgumentCells[0] != first {
		t.Fatalf("pending cleanup cells = %v, want only first argument", instance.pendingArgumentCells)
	}
	if state.releases != 1 {
		t.Fatalf("successful releases before retry = %d, want 1", state.releases)
	}
	if first.ownsObjectReferences == false {
		t.Fatal("failed first argument lost its ownership marker")
	}
	if second.ownsObjectReferences {
		t.Fatal("successfully released second argument still owns references")
	}

	if err := instance.retryTemporaryArgumentCleanup(); err != nil {
		t.Fatalf("retry temporary argument cleanup: %v", err)
	}
	if len(instance.pendingArgumentCells) != 0 {
		t.Fatalf("pending cleanup cells after retry = %d, want 0", len(instance.pendingArgumentCells))
	}
	if first.ownsObjectReferences || second.ownsObjectReferences {
		t.Fatal("temporary argument ownership remained after successful retry")
	}
	if state.releases != 2 {
		t.Fatalf("successful releases after retry = %d, want 2 (no duplicate release)", state.releases)
	}
}
