package interpreter

import (
	"errors"
	"testing"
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
