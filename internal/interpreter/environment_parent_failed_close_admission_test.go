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


func TestEnvironmentGetAndAssignHoldLifecycleReadLease(t *testing.T) {
	env := NewEnvironment()
	entered := make(chan struct{})
	release := make(chan struct{})
	cell := &variable{
		name: "proxy",
		readValue: func() (runtime.Variant, error) {
			close(entered)
			<-release
			return runtime.String("value"), nil
		},
	}
	if err := env.BindReference("proxy", cell); err != nil {
		t.Fatalf("bind proxy: %v", err)
	}

	readDone := make(chan error, 1)
	go func() {
		_, err := env.Get("proxy")
		readDone <- err
	}()
	<-entered
	if err := env.Close(); !errors.Is(err, ErrEnvironmentClosing) {
		t.Fatalf("Close during proxy read = %v, want ErrEnvironmentClosing", err)
	}
	close(release)
	if err := <-readDone; err != nil {
		t.Fatalf("proxy read: %v", err)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close after proxy read: %v", err)
	}
	if _, err := env.Get("proxy"); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("Get after Close = %v, want ErrEnvironmentClosed", err)
	}
	if err := env.Assign("proxy", runtime.String("next"), ast.LetAssignment); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("Assign after Close = %v, want ErrEnvironmentClosed", err)
	}
}


func TestEnvironmentDeclarationAndMetadataAPIsRespectLifecycleLease(t *testing.T) {
	env := NewEnvironment()
	calls := []struct {
		name string
		call func() error
	}{
		{name: "Declare", call: func() error { return env.Declare("plain", runtime.Empty(), false) }},
		{name: "DeclareTyped", call: func() error { return env.DeclareTyped("typed", runtime.Empty(), runtime.StringKind, false) }},
		{name: "DeclareUserDefinedType", call: func() error { return env.DeclareUserDefinedType("udt", runtime.Empty(), "T", "module:T", false) }},
		{name: "DeclareVariant", call: func() error { return env.DeclareVariant("variant", runtime.Empty(), false) }},
		{name: "DeclareFixedLengthString", call: func() error { return env.DeclareFixedLengthString("missing", 8) }},
		{name: "IsDeclaredVariant", call: func() error { _, err := env.IsDeclaredVariant("missing"); return err }},
	}

	env.dispatchMu.Lock()
	for _, tc := range calls {
		if err := tc.call(); !errors.Is(err, ErrEnvironmentClosing) {
			t.Errorf("%s during exclusive lifecycle transition = %v, want ErrEnvironmentClosing", tc.name, err)
		}
	}
	env.dispatchMu.Unlock()

	if err := env.Declare("plain", runtime.String("ok"), false); err != nil {
		t.Fatalf("Declare after rejected attempts: %v", err)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	for _, tc := range calls {
		if err := tc.call(); !errors.Is(err, ErrEnvironmentClosed) {
			t.Errorf("%s after Close = %v, want ErrEnvironmentClosed", tc.name, err)
		}
	}
}


func TestVariableCellSerializesReadsAndWrites(t *testing.T) {
	t.Run("write rejected during read callback", func(t *testing.T) {
		env := NewEnvironment()
		entered := make(chan struct{})
		release := make(chan struct{})
		cell := &variable{
			name: "shared",
			readValue: func() (runtime.Variant, error) {
				close(entered)
				<-release
				return runtime.String("before"), nil
			},
		}
		if err := env.BindReference("shared", cell); err != nil {
			t.Fatalf("BindReference: %v", err)
		}
		readDone := make(chan error, 1)
		go func() {
			_, err := env.Get("shared")
			readDone <- err
		}()
		<-entered
		if err := env.Assign("shared", runtime.String("after"), ast.LetAssignment); !errors.Is(err, ErrVariableBusy) {
			t.Fatalf("Assign during read callback = %v, want ErrVariableBusy", err)
		}
		close(release)
		if err := <-readDone; err != nil {
			t.Fatalf("Get: %v", err)
		}
	})

	t.Run("read rejected during write callback", func(t *testing.T) {
		env := NewEnvironment()
		entered := make(chan struct{})
		release := make(chan struct{})
		cell := &variable{
			name: "shared",
			value: runtime.String("before"),
			writeValue: func(runtime.Variant, ast.AssignmentKind) error {
				close(entered)
				<-release
				return nil
			},
		}
		if err := env.BindReference("shared", cell); err != nil {
			t.Fatalf("BindReference: %v", err)
		}
		writeDone := make(chan error, 1)
		go func() {
			writeDone <- env.Assign("shared", runtime.String("after"), ast.LetAssignment)
		}()
		<-entered
		if _, err := env.Get("shared"); !errors.Is(err, ErrVariableBusy) {
			t.Fatalf("Get during write callback = %v, want ErrVariableBusy", err)
		}
		close(release)
		if err := <-writeDone; err != nil {
			t.Fatalf("Assign: %v", err)
		}
	})
}
