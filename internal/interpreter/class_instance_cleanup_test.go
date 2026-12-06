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
