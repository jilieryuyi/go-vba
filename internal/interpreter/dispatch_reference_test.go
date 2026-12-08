package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestEnvironmentDispatchReferenceReadsAndWritesVariableStorage(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("count", runtime.Long(10), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	ref, err := env.DispatchReference("COUNT")
	if err != nil {
		t.Fatal(err)
	}
	value, err := ref.Read()
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 10 {
		t.Fatalf("initial value = %d, want 10", got)
	}
	if err := ref.Write(runtime.String("27")); err != nil {
		t.Fatalf("write through dispatch reference: %v", err)
	}
	value, err = env.Get("count")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 27 {
		t.Fatalf("stored value = %d, want 27", got)
	}
	if err := env.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ref.(runtime.DispatchReferenceLifecycle).ValidateDispatchReference(); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("validation after owner close = %v, want ErrEnvironmentClosed", err)
	}
}

func TestEnvironmentDispatchReferencePreservesAliasIdentity(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("value", runtime.Long(1), false); err != nil {
		t.Fatal(err)
	}
	first, err := env.DispatchReference("value")
	if err != nil {
		t.Fatal(err)
	}
	second, err := env.DispatchReference("VALUE")
	if err != nil {
		t.Fatal(err)
	}
	firstIdentity := first.(runtime.DispatchReferenceIdentity).DispatchReferenceIdentity()
	secondIdentity := second.(runtime.DispatchReferenceIdentity).DispatchReferenceIdentity()
	if firstIdentity != secondIdentity {
		t.Fatalf("identities differ: %v != %v", firstIdentity, secondIdentity)
	}
	if err := first.Write(runtime.Long(42)); err != nil {
		t.Fatal(err)
	}
	value, err := second.Read()
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("aliased read = %d, want 42", got)
	}
}

func TestEnvironmentDispatchReferenceResolvesParentStorage(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Declare("shared", runtime.Long(3), false); err != nil {
		t.Fatal(err)
	}
	child := NewChildEnvironment(parent)
	ref, err := child.DispatchReference("shared")
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ref.Write(runtime.Long(9)); err != nil {
		t.Fatalf("parent-backed reference invalidated by child close: %v", err)
	}
	value, err := parent.Get("shared")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 9 {
		t.Fatalf("parent value = %d, want 9", got)
	}
	if err := parent.Close(); err != nil {
		t.Fatal(err)
	}
}


func TestEnvironmentDispatchReferencePreservesConstantProtection(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("fixed", runtime.Long(5), true); err != nil {
		t.Fatal(err)
	}
	ref, err := env.DispatchReference("fixed")
	if err != nil {
		t.Fatal(err)
	}
	if err := ref.Write(runtime.Long(6)); !errors.Is(err, ErrConstantAssignment) {
		t.Fatalf("write to constant = %v, want ErrConstantAssignment", err)
	}
	value, err := env.Get("fixed")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 5 {
		t.Fatalf("constant value = %d, want 5", got)
	}
	if err := env.Close(); err != nil {
		t.Fatal(err)
	}
}


func TestEnvironmentDispatchReferenceWriteLeasePinsScopeUntilReleased(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("count", runtime.Long(3), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	ref, err := env.DispatchReference("count")
	if err != nil {
		t.Fatal(err)
	}
	provider, ok := ref.(runtime.DispatchReferenceWriteLeaseProvider)
	if !ok {
		t.Fatal("Environment dispatch reference does not provide a write lease")
	}
	lease, err := provider.BeginDispatchReferenceWrite()
	if err != nil {
		t.Fatalf("begin write lease: %v", err)
	}
	if err := env.Close(); !errors.Is(err, ErrEnvironmentClosing) {
		t.Fatalf("Close while write lease is active = %v, want ErrEnvironmentClosing", err)
	}
	if err := lease.WriteDispatchReference(runtime.Long(8)); err != nil {
		t.Fatalf("write under active lease: %v", err)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("release write lease: %v", err)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close after lease release: %v", err)
	}
	if _, err := ref.Read(); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("read after scope close = %v, want ErrEnvironmentClosed", err)
	}
}

func TestEnvironmentDispatchReferenceWriteLeaseCloseIsIdempotent(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("value", runtime.Long(1), false); err != nil {
		t.Fatal(err)
	}
	ref, err := env.DispatchReference("value")
	if err != nil {
		t.Fatal(err)
	}
	lease, err := ref.(runtime.DispatchReferenceWriteLeaseProvider).BeginDispatchReferenceWrite()
	if err != nil {
		t.Fatal(err)
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("second lease Close: %v", err)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close after idempotent lease release: %v", err)
	}
}


func TestEnvironmentDispatchWriteLeaseRejectsReentrantCloseFromHostRelease(t *testing.T) {
	env := NewEnvironment()
	state := &environmentCloseReentrantState{}
	initial := &environmentCloseReentrantObject{state: state}
	initial.onClose = func() {
		state.nestedErr = env.Close()
	}
	if err := env.Declare("resource", runtime.ObjectValue(initial), false); err != nil {
		t.Fatal(err)
	}
	ref, err := env.DispatchReference("resource")
	if err != nil {
		t.Fatal(err)
	}
	if err := ref.Write(runtime.ObjectValue(&environmentCloseReentrantObject{state: state})); err != nil {
		t.Fatalf("write replacement under dispatch lease: %v", err)
	}
	if !errors.Is(state.nestedErr, ErrEnvironmentClosing) {
		t.Fatalf("reentrant Close from Host Release = %v, want ErrEnvironmentClosing", state.nestedErr)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("final Environment Close: %v", err)
	}
}
