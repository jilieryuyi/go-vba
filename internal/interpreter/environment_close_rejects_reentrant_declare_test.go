package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type environmentCloseAdmissionState struct {
	env *Environment
	declareErr error
	declareCalls int
}

type environmentCloseAdmissionObject struct {
	state *environmentCloseAdmissionState
}

func (object *environmentCloseAdmissionObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &environmentCloseAdmissionObject{state: object.state}, nil
}

func (object *environmentCloseAdmissionObject) Close() error {
	object.state.declareCalls++
	object.state.declareErr = object.state.env.Declare("late", runtime.Long(42), false)
	return nil
}

func TestEnvironmentCloseRejectsDeclarationFromReleaseCallback(t *testing.T) {
	env := NewEnvironment()
	state := &environmentCloseAdmissionState{env: env}
	if err := env.Declare("resource", runtime.ObjectValue(
		&environmentCloseAdmissionObject{state: state},
	), false); err != nil {
		t.Fatalf("declare resource: %v", err)
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Environment.Close: %v", err)
	}
	if state.declareCalls != 1 {
		t.Fatalf("Release callback calls = %d, want exactly 1", state.declareCalls)
	}
	if !errors.Is(state.declareErr, ErrEnvironmentClosed) {
		t.Fatalf("Declare from Release callback = %v, want ErrEnvironmentClosed", state.declareErr)
	}
	if _, exists := env.values["late"]; exists {
		t.Fatal("Release callback published a declaration after teardown admission closed")
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete Close")
	}
}
