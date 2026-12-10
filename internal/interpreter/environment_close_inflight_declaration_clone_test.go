package interpreter

import (
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type environmentAdmissionCloneState struct {
	entered chan struct{}
	release chan struct{}
	mu sync.Mutex
	closeCalls int
}

type environmentAdmissionCloneObject struct {
	state *environmentAdmissionCloneState
}

func (object *environmentAdmissionCloneObject) CloneAutomationObjectReference() (runtime.Object, error) {
	close(object.state.entered)
	<-object.state.release
	return &environmentAdmissionCloneObject{state: object.state}, nil
}

func (object *environmentAdmissionCloneObject) Close() error {
	object.state.mu.Lock()
	object.state.closeCalls++
	object.state.mu.Unlock()
	return nil
}

func (state *environmentAdmissionCloneState) calls() int {
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.closeCalls
}

func TestEnvironmentCloseRejectsWhileDeclarationCloneIsInFlight(t *testing.T) {
	env := NewEnvironment()
	state := &environmentAdmissionCloneState{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	declareDone := make(chan error, 1)
	go func() {
		declareDone <- env.Declare("object", runtime.ObjectValue(
			&environmentAdmissionCloneObject{state: state},
		), false)
	}()

	<-state.entered
	if err := env.Close(); err != ErrEnvironmentClosing {
		t.Fatalf("Close during in-flight declaration clone = %v, want ErrEnvironmentClosing", err)
	}
	if got := state.calls(); got != 0 {
		t.Fatalf("object Release calls before clone commits = %d, want 0", got)
	}

	close(state.release)
	if err := <-declareDone; err != nil {
		t.Fatalf("Declare after clone callback completes: %v", err)
	}
	if got := state.calls(); got != 0 {
		t.Fatalf("object Release calls after declaration = %d, want 0 before Close", got)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close after declaration commits: %v", err)
	}
	if got := state.calls(); got != 1 {
		t.Fatalf("owned clone Release calls = %d, want exactly 1", got)
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete Close")
	}
}
