package interpreter

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

var errSelectiveRelease = errors.New("selective COM Release failure")

type selectiveReleaseState struct {
	attempts map[string]int
	failOnce map[string]bool
	order    []string
}

type selectiveReleaseObject struct {
	state *selectiveReleaseState
	name  string
}

func (o *selectiveReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &selectiveReleaseObject{state: o.state, name: o.name}, nil
}

func (o *selectiveReleaseObject) Close() error {
	o.state.order = append(o.state.order, o.name)
	o.state.attempts[o.name]++
	if o.state.failOnce[o.name] {
		delete(o.state.failOnce, o.name)
		return errSelectiveRelease
	}
	return nil
}

func TestEnvironmentCloseContinuesAfterIndependentReleaseFailure(t *testing.T) {
	state := &selectiveReleaseState{
		attempts: make(map[string]int),
		failOnce: map[string]bool{"B": true},
	}
	env := NewEnvironment()
	for _, name := range []string{"A", "B", "C"} {
		if err := env.Declare(name, runtime.ObjectValue(&selectiveReleaseObject{
			state: state,
			name:  name,
		}), false); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	err := env.Close()
	if !errors.Is(err, errSelectiveRelease) {
		t.Fatalf("first Close error = %v, want wrapped selective release error", err)
	}
	if want := []string{"C", "B", "A"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("first cleanup order = %v, want %v", state.order, want)
	}
	if state.attempts["A"] != 1 || state.attempts["B"] != 1 || state.attempts["C"] != 1 {
		t.Fatalf("first cleanup attempts = %v, want one attempt per variable", state.attempts)
	}

	// Successful siblings must be detached even though B failed. A retry must
	// visit only B, not release A or C a second time.
	state.order = nil
	if err := env.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if want := []string{"B"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("retry cleanup order = %v, want %v", state.order, want)
	}
	if state.attempts["A"] != 1 || state.attempts["B"] != 2 || state.attempts["C"] != 1 {
		t.Fatalf("cleanup attempts after retry = %v, want A=1 B=2 C=1", state.attempts)
	}
}


// Indexed ByRef l-value snapshots are owned by the environment in which the
// argument expression was resolved, not by the callee activation borrowing
// the proxy. Closing a nested activation must not release the snapshot; the
// owner later retries only the snapshot whose Release failed.
func TestBorrowedActivationDoesNotReleaseCallerLValueSnapshots(t *testing.T) {
	state := &selectiveReleaseState{
		attempts: make(map[string]int),
		failOnce: map[string]bool{"B": true},
	}
	owner := NewEnvironment()
	if err := owner.Declare("target", runtime.Long(1), false); err != nil {
		t.Fatalf("declare caller target: %v", err)
	}
	target, err := owner.findVariable("target")
	if err != nil {
		t.Fatalf("find caller target: %v", err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.Variables = owner
	if _, err := ctx.retainLValueVariantSnapshots([]runtime.Variant{
		runtime.ObjectValue(&selectiveReleaseObject{state: state, name: "A"}),
		runtime.ObjectValue(&selectiveReleaseObject{state: state, name: "B"}),
	}); err != nil {
		t.Fatalf("retain caller l-value snapshots: %v", err)
	}
	if len(owner.lvalueCleanup) != 2 {
		t.Fatalf("caller l-value snapshot registrations = %d, want 2", len(owner.lvalueCleanup))
	}
	borrower := NewChildEnvironment(owner)
	if err := borrower.BindReference("left", target); err != nil {
		t.Fatalf("bind borrowed ByRef alias: %v", err)
	}
	if err := borrower.Close(); err != nil {
		t.Fatalf("close borrower activation: %v", err)
	}
	if len(state.order) != 0 || state.attempts["A"] != 0 || state.attempts["B"] != 0 {
		t.Fatalf("borrower activation released caller snapshots: order=%v attempts=%v", state.order, state.attempts)
	}

	err := owner.Close()
	if !errors.Is(err, errSelectiveRelease) {
		t.Fatalf("owner Close error = %v, want retained snapshot Release failure", err)
	}
	if want := []string{"B", "A"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("owner snapshot cleanup order = %v, want %v", state.order, want)
	}
	if len(owner.lvalueCleanup) != 1 || state.attempts["A"] != 1 || state.attempts["B"] != 1 {
		t.Fatalf("owner retained snapshots=%d attempts=%v, want only failed B retained", len(owner.lvalueCleanup), state.attempts)
	}

	state.order = nil
	if err := owner.Close(); err != nil {
		t.Fatalf("retry owner Close: %v", err)
	}
	if want := []string{"B"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("retry snapshot cleanup order = %v, want %v", state.order, want)
	}
	if len(owner.lvalueCleanup) != 0 || state.attempts["A"] != 1 || state.attempts["B"] != 2 {
		t.Fatalf("snapshot cleanup after retry: pending=%d attempts=%v, want pending=0 A=1 B=2", len(owner.lvalueCleanup), state.attempts)
	}
}
