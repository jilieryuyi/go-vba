package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

var errEnvironmentCloseAdmissionRelease = errors.New("temporary Release failure")

type environmentCloseAdmissionState struct {
	env          *Environment
	declareErrs  []error
	releaseCalls int
}

type environmentCloseAdmissionObject struct {
	state *environmentCloseAdmissionState
}

func (object *environmentCloseAdmissionObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &environmentCloseAdmissionObject{state: object.state}, nil
}

func (object *environmentCloseAdmissionObject) Close() error {
	state := object.state
	state.releaseCalls++
	state.declareErrs = append(state.declareErrs,
		state.env.Declare("late", runtime.Long(42), false))
	if state.releaseCalls == 1 {
		return errEnvironmentCloseAdmissionRelease
	}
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

	if err := env.Close(); !errors.Is(err, errEnvironmentCloseAdmissionRelease) {
		t.Fatalf("first Environment.Close = %v, want temporary Release failure", err)
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment marked complete while Release cleanup remains pending")
	}
	if state.releaseCalls != 1 {
		t.Fatalf("first Release calls = %d, want 1", state.releaseCalls)
	}
	if len(state.declareErrs) != 1 || !errors.Is(state.declareErrs[0], ErrEnvironmentClosed) {
		t.Fatalf("Declare from first Release callback = %v, want ErrEnvironmentClosed", state.declareErrs)
	}
	if _, exists := env.values["late"]; exists {
		t.Fatal("Release callback published a declaration after teardown admission closed")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("retry Environment.Close: %v", err)
	}
	if state.releaseCalls != 2 {
		t.Fatalf("total Release calls = %d, want 2 (one failed attempt and one retry)", state.releaseCalls)
	}
	if len(state.declareErrs) != 2 {
		t.Fatalf("Release callback count = %d, want 2", len(state.declareErrs))
	}
	for i, err := range state.declareErrs {
		if !errors.Is(err, ErrEnvironmentClosed) {
			t.Errorf("Declare from Release callback %d = %v, want ErrEnvironmentClosed", i+1, err)
		}
	}
	if _, exists := env.values["late"]; exists {
		t.Fatal("Release retry callback published a declaration after teardown admission closed")
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete Close after cleanup retry")
	}
}
