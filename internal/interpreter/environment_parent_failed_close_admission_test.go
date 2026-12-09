package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

// A failed parent Close is still a terminal admission boundary: retryable
// cleanup does not make the Environment available for new lexical children.
func TestEnvironmentRejectsChildCreationAfterFailedParentClose(t *testing.T) {
	parent := NewEnvironment()
	state := &parentChildReleaseState{failures: 1}
	if err := parent.Declare("owned", runtime.ObjectValue(&parentChildReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare parent-owned object: %v", err)
	}

	if err := parent.Close(); err == nil {
		t.Fatal("first parent Close should retain the transient Release failure")
	}
	if parent.closeComplete.Load() {
		t.Fatal("parent published completion after failed Release")
	}
	if state.attempts != 1 {
		t.Fatalf("Release attempts after failed Close = %d, want 1", state.attempts)
	}

	if child, err := NewChildEnvironmentChecked(parent); !errors.Is(err, ErrEnvironmentParentClosed) || child != nil {
		t.Fatalf("child creation during retryable parent teardown = (%v, %v), want (nil, ErrEnvironmentParentClosed)", child, err)
	}
	if got := len(parent.children); got != 0 {
		t.Fatalf("parent child registry after rejected creation = %d, want 0", got)
	}

	if err := parent.Close(); err != nil {
		t.Fatalf("retry parent Close: %v", err)
	}
	if !parent.closeComplete.Load() || state.attempts != 2 {
		t.Fatalf("parent retry state: complete=%v Release attempts=%d, want true and 2", parent.closeComplete.Load(), state.attempts)
	}
}


// The legacy constructor cannot return an error. It must therefore return an
// inert scope whose public lifecycle operations preserve the admission error.
func TestLegacyChildConstructorReturnsInertScopeAfterFailedParentClose(t *testing.T) {
	parent := NewEnvironment()
	state := &parentChildReleaseState{failures: 1}
	if err := parent.Declare("owned", runtime.ObjectValue(&parentChildReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare parent-owned object: %v", err)
	}
	if err := parent.Close(); err == nil {
		t.Fatal("first parent Close should retain the transient Release failure")
	}

	before := len(parent.children)
	child := NewChildEnvironment(parent)
	if child == nil {
		t.Fatal("legacy child constructor returned nil")
	}
	if err := child.Declare("must-not-exist", runtime.Empty(), false); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("Declare on rejected legacy child = %v, want ErrEnvironmentParentClosed", err)
	}
	if err := child.Close(); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("Close on rejected legacy child = %v, want ErrEnvironmentParentClosed", err)
	}
	if got := len(parent.children); got != before {
		t.Fatalf("parent child registry changed from %d to %d after rejected legacy construction", before, got)
	}
	if state.attempts != 1 {
		t.Fatalf("parent-owned Host Release attempts = %d, want 1 (child must not retry parent cleanup)", state.attempts)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("retry parent Close: %v", err)
	}
	if state.attempts != 2 || !parent.closeComplete.Load() {
		t.Fatalf("parent retry state: attempts=%d complete=%v, want 2/true", state.attempts, parent.closeComplete.Load())
	}
}


func TestRejectedLegacyChildPreservesAdmissionErrorAcrossPublicAPIs(t *testing.T) {
	parent := NewEnvironment()
	state := &parentChildReleaseState{failures: 1}
	if err := parent.Declare("source", runtime.String("before"), false); err != nil {
		t.Fatalf("declare parent source: %v", err)
	}
	if err := parent.Declare("release-probe", runtime.ObjectValue(&parentChildReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare parent release probe: %v", err)
	}
	source := parent.values["source"]
	if err := parent.Close(); err == nil {
		t.Fatal("first parent Close should fail and remain retryable")
	}

	child := NewChildEnvironment(parent)
	if err := child.BindReference("alias", source); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Errorf("BindReference on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
	if _, err := child.Get("source"); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Errorf("Get on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
	if err := child.Assign("source", runtime.String("after"), ast.LetAssignment); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Errorf("Assign on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
	if _, err := child.IsDeclaredVariant("source"); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Errorf("IsDeclaredVariant on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
	if err := child.DeclareFixedLengthString("source", 8); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Errorf("DeclareFixedLengthString on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
	if _, err := child.localCell("source"); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Errorf("localCell on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
	if got, err := parent.Get("source"); err == nil {
		t.Errorf("parent Get after failed Close unexpectedly succeeded with %v", got)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("retry parent Close: %v", err)
	}
}
