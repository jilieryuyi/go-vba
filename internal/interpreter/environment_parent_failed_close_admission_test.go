package interpreter

import (
	"errors"
	"testing"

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
