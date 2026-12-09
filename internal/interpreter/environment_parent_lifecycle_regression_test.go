package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestEnvironmentParentWaitsForLiveChildAndReleasesOwnership(t *testing.T) {
	parent := NewEnvironment()
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child Environment: %v", err)
	}

	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close with live child = %v, want ErrEnvironmentCleanupPending", err)
	}
	if parent.closeComplete.Load() {
		t.Fatal("parent marked complete while child is still live")
	}

	if err := child.Close(); err != nil {
		t.Fatalf("close child Environment: %v", err)
	}
	if !child.closeComplete.Load() {
		t.Fatal("child did not publish completed close")
	}

	if err := parent.Close(); err != nil {
		t.Fatalf("retry parent Close after child completion: %v", err)
	}
	if !parent.closeComplete.Load() {
		t.Fatal("parent did not complete after child ownership was released")
	}
}

func TestEnvironmentRejectsChildCreationAfterParentClose(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Close(); err != nil {
		t.Fatalf("close parent Environment: %v", err)
	}

	if child, err := NewChildEnvironmentChecked(parent); !errors.Is(err, ErrEnvironmentParentClosed) || child != nil {
		t.Fatalf("NewChildEnvironmentChecked after parent Close = (%v, %v), want (nil, ErrEnvironmentParentClosed)", child, err)
	}
}


type parentChildReleaseState struct {
	attempts int
	failures int
}

type parentChildReleaseObject struct {
	state *parentChildReleaseState
}

func (o *parentChildReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &parentChildReleaseObject{state: o.state}, nil
}

func (o *parentChildReleaseObject) Close() error {
	o.state.attempts++
	if o.state.attempts <= o.state.failures {
		return errors.New("transient child-owned object Release failure")
	}
	return nil
}

func TestEnvironmentParentRemainsBlockedUntilChildCleanupRetrySucceeds(t *testing.T) {
	parent := NewEnvironment()
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child Environment: %v", err)
	}
	state := &parentChildReleaseState{failures: 1}
	if err := child.Declare("owned", runtime.ObjectValue(&parentChildReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare child-owned object: %v", err)
	}

	if err := child.Close(); err == nil {
		t.Fatal("first child Close should report transient object Release failure")
	}
	if child.closeComplete.Load() {
		t.Fatal("child marked complete after failed object Release")
	}
	if state.attempts != 1 {
		t.Fatalf("child object Release attempts after first Close = %d, want 1", state.attempts)
	}

	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close while child cleanup is pending = %v, want ErrEnvironmentCleanupPending", err)
	}
	if parent.closeComplete.Load() {
		t.Fatal("parent marked complete while child-owned cleanup remains pending")
	}

	if err := child.Close(); err != nil {
		t.Fatalf("retry child Close: %v", err)
	}
	if !child.closeComplete.Load() || state.attempts != 2 {
		t.Fatalf("child retry state: complete=%v Release attempts=%d, want true and 2", child.closeComplete.Load(), state.attempts)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("retry parent Close after child cleanup succeeds: %v", err)
	}
	if !parent.closeComplete.Load() {
		t.Fatal("parent did not complete after child cleanup succeeded")
	}
}

func TestEnvironmentGrandparentWaitsForNestedChildTeardown(t *testing.T) {
	grandparent := NewEnvironment()
	parent, err := NewChildEnvironmentChecked(grandparent)
	if err != nil {
		t.Fatalf("create parent Environment: %v", err)
	}
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create nested child Environment: %v", err)
	}

	if err := grandparent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("grandparent Close with nested descendants = %v, want ErrEnvironmentCleanupPending", err)
	}
	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close with live child = %v, want ErrEnvironmentCleanupPending", err)
	}
	if grandparent.closeComplete.Load() || parent.closeComplete.Load() {
		t.Fatal("an ancestor completed while a descendant remained live")
	}

	if err := child.Close(); err != nil {
		t.Fatalf("close leaf child: %v", err)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("close parent after leaf child: %v", err)
	}
	if err := grandparent.Close(); err != nil {
		t.Fatalf("close grandparent after descendants: %v", err)
	}
	if !child.closeComplete.Load() || !parent.closeComplete.Load() || !grandparent.closeComplete.Load() {
		t.Fatal("nested Environment hierarchy did not fully close")
	}
}
