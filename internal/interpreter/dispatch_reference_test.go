package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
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

func TestEnvironmentDispatchReferenceWriteLeaseValidatesLifecycleWithoutReenteringLock(t *testing.T) {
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
	lifecycle, ok := lease.(runtime.DispatchReferenceWriteLeaseLifecycle)
	if !ok {
		t.Fatal("Environment write lease does not expose lease-aware lifecycle validation")
	}
	if err := lifecycle.ValidateDispatchReferenceWriteLease(); err != nil {
		t.Fatalf("validate active write lease: %v", err)
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	if err := lifecycle.ValidateDispatchReferenceWriteLease(); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("validate released write lease = %v, want ErrEnvironmentClosed", err)
	}
	if err := env.Close(); err != nil {
		t.Fatal(err)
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


func TestEnvironmentDispatchReferenceSnapshotTracksAcceptedWrites(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("count", runtime.Long(4), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	ref, err := env.DispatchReference("count")
	if err != nil {
		t.Fatal(err)
	}
	snapshotter, ok := ref.(runtime.DispatchReferenceSnapshot)
	if !ok {
		t.Fatal("Environment reference does not expose atomic snapshots")
	}
	initial, initialRevision, err := snapshotter.ReadDispatchReferenceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := initial.Int64(); value != 4 || initialRevision != 0 {
		t.Fatalf("initial snapshot = (%v, revision %d), want (4, 0)", initial, initialRevision)
	}
	if err := ref.Write(runtime.String("12")); err != nil {
		t.Fatal(err)
	}
	next, nextRevision, err := snapshotter.ReadDispatchReferenceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := next.Int64(); value != 12 || nextRevision != initialRevision+1 {
		t.Fatalf("updated snapshot = (%v, revision %d), want (12, revision %d)", next, nextRevision, initialRevision+1)
	}
	if err := env.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestEnvironmentAutomationWriteBackRejectsStaleRevision(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("count", runtime.Long(1), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	ref, err := env.DispatchReference("count")
	if err != nil {
		t.Fatal(err)
	}
	set, err := runtime.BindAutomationDispatchReferences(
		[]runtime.DispatchArgument{{Name: "count", ByReference: true, Reference: ref}},
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[0].Cell.Write(runtime.AutomationValue{VARTYPE: runtime.AutomationVTI4, Value: int32(99)}); err != nil {
		t.Fatal(err)
	}
	// Simulate an intervening VBA assignment while the Host Invoke is active.
	if err := ref.Write(runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	if err := set.WriteBack(); err == nil {
		t.Fatal("WriteBack unexpectedly overwrote a newer caller value")
	}
	value, err := env.Get("count")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 7 {
		t.Fatalf("caller value after stale WriteBack = %d, want 7", got)
	}
	if err := env.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestEnvironmentDispatchWriteLeaseExposesLockedRevision(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("count", runtime.Long(2), false); err != nil {
		t.Fatal(err)
	}
	ref, err := env.DispatchReference("count")
	if err != nil {
		t.Fatal(err)
	}
	lease, err := ref.(runtime.DispatchReferenceWriteLeaseProvider).BeginDispatchReferenceWrite()
	if err != nil {
		t.Fatal(err)
	}
	versioned, ok := lease.(runtime.DispatchReferenceWriteLeaseVersion)
	if !ok {
		t.Fatal("write lease does not expose its locked revision")
	}
	before, err := versioned.DispatchReferenceVersion()
	if err != nil || before != 0 {
		t.Fatalf("locked revision before write = %d, %v; want 0", before, err)
	}
	if err := lease.WriteDispatchReference(runtime.Long(5)); err != nil {
		t.Fatal(err)
	}
	after, err := versioned.DispatchReferenceVersion()
	if err != nil || after != 1 {
		t.Fatalf("locked revision after write = %d, %v; want 1", after, err)
	}
	if err := lease.Close(); err != nil {
		t.Fatal(err)
	}
	if err := env.Close(); err != nil {
		t.Fatal(err)
	}
}


func TestEnvironmentAutomationWriteBackUsesOneBatchForMultipleVariables(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("left", runtime.Long(1), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	if err := env.DeclareTyped("right", runtime.Long(2), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	left, err := env.DispatchReference("left")
	if err != nil {
		t.Fatal(err)
	}
	right, err := env.DispatchReference("right")
	if err != nil {
		t.Fatal(err)
	}
	set, err := runtime.BindAutomationDispatchReferences(
		[]runtime.DispatchArgument{
			{Name: "left", ByReference: true, Reference: left},
			{Name: "right", ByReference: true, Reference: right},
		},
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4, runtime.AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[0].Cell.Write(runtime.AutomationValue{VARTYPE: runtime.AutomationVTI4, Value: int32(11)}); err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[1].Cell.Write(runtime.AutomationValue{VARTYPE: runtime.AutomationVTI4, Value: int32(22)}); err != nil {
		t.Fatal(err)
	}
	if err := set.WriteBack(); err != nil {
		t.Fatalf("batch WriteBack: %v", err)
	}
	for name, want := range map[string]int64{"left": 11, "right": 22} {
		value, err := env.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := value.Int64(); got != want {
			t.Fatalf("%s = %d, want %d", name, got, want)
		}
	}
	if err := env.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestEnvironmentAutomationBatchRejectsStaleDestinationBeforeAnyWrite(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("left", runtime.Long(1), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	if err := env.DeclareTyped("right", runtime.Long(2), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	left, err := env.DispatchReference("left")
	if err != nil {
		t.Fatal(err)
	}
	right, err := env.DispatchReference("right")
	if err != nil {
		t.Fatal(err)
	}
	set, err := runtime.BindAutomationDispatchReferences(
		[]runtime.DispatchArgument{
			{Name: "left", ByReference: true, Reference: left},
			{Name: "right", ByReference: true, Reference: right},
		},
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4, runtime.AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[0].Cell.Write(runtime.AutomationValue{VARTYPE: runtime.AutomationVTI4, Value: int32(10)}); err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[1].Cell.Write(runtime.AutomationValue{VARTYPE: runtime.AutomationVTI4, Value: int32(20)}); err != nil {
		t.Fatal(err)
	}
	if err := right.Write(runtime.Long(99)); err != nil {
		t.Fatal(err)
	}
	if err := set.WriteBack(); err == nil {
		t.Fatal("stale batch unexpectedly committed")
	}
	leftValue, err := env.Get("left")
	if err != nil {
		t.Fatal(err)
	}
	rightValue, err := env.Get("right")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := leftValue.Int64(); got != 1 {
		t.Fatalf("left changed before batch validation: %d", got)
	}
	if got, _ := rightValue.Int64(); got != 99 {
		t.Fatalf("right = %d, want intervening value 99", got)
	}
	if err := env.Close(); err != nil {
		t.Fatal(err)
	}
}


func TestEnvironmentAutomationBatchCompensatesEarlierWritesAndRetainsFailedRestore(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("left", runtime.Long(1), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	if err := env.DeclareTyped("right", runtime.Long(2), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	left, err := env.DispatchReference("left")
	if err != nil {
		t.Fatal(err)
	}
	right, err := env.DispatchReference("right")
	if err != nil {
		t.Fatal(err)
	}
	rightCell, err := env.findVariable("right")
	if err != nil {
		t.Fatal(err)
	}
	rightCell.writeValue = func(runtime.Variant, ast.AssignmentKind) error {
		return errors.New("injected proxy write failure")
	}
	set, err := runtime.BindAutomationDispatchReferences(
		[]runtime.DispatchArgument{
			{Name: "left", ByReference: true, Reference: left},
			{Name: "right", ByReference: true, Reference: right},
		},
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4, runtime.AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[0].Cell.Write(runtime.AutomationValue{VARTYPE: runtime.AutomationVTI4, Value: int32(10)}); err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[1].Cell.Write(runtime.AutomationValue{VARTYPE: runtime.AutomationVTI4, Value: int32(20)}); err != nil {
		t.Fatal(err)
	}
	if err := set.WriteBack(); err == nil {
		t.Fatal("batch write unexpectedly succeeded")
	}
	status := set.Status()
	if status.Outcome != runtime.AutomationDispatchReferenceSetWriteBackFailed || status.PendingCompensations != 1 {
		t.Fatalf("batch failure status = %+v, want failed with one pending compensation", status)
	}
	leftValue, err := env.Get("left")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := leftValue.Int64(); got != 1 {
		t.Fatalf("earlier write was not compensated: left = %d", got)
	}
	// The failed destination's retry callback is now healthy. Recovery must
	// discharge the retained obligation without replaying the whole batch.
	rightCell.writeValue = nil
	if err := set.RetryCompensation(); err != nil {
		t.Fatalf("retry batch compensation: %v", err)
	}
	if status := set.Status(); status.PendingCompensations != 0 || !status.CompensationComplete {
		t.Fatalf("compensation status after retry = %+v", status)
	}
	if err := env.Close(); err != nil {
		t.Fatal(err)
	}
}


func TestEnvironmentDispatchReferencesExposeUniqueStableBatchLockOrder(t *testing.T) {
	first := NewEnvironment()
	second := NewEnvironment()
	child := NewChildEnvironment(first)
	for _, item := range []struct {
		env  *Environment
		name string
	}{{first, "first"}, {second, "second"}, {child, "child"}} {
		if err := item.env.Declare(item.name, runtime.Long(1), false); err != nil {
			t.Fatal(err)
		}
	}
	firstRef, err := first.DispatchReference("first")
	if err != nil { t.Fatal(err) }
	secondRef, err := second.DispatchReference("second")
	if err != nil { t.Fatal(err) }
	childRef, err := child.DispatchReference("child")
	if err != nil { t.Fatal(err) }
	orders := make([]uint64, 3)
	for index, reference := range []runtime.DispatchReference{firstRef, secondRef, childRef} {
		provider, ok := reference.(runtime.DispatchReferenceWriteBatchOrderProvider)
		if !ok { t.Fatalf("reference %d does not expose batch lock order", index) }
		orders[index] = provider.DispatchReferenceWriteBatchOrder()
		if orders[index] == 0 { t.Fatalf("reference %d returned zero lock order", index) }
	}
	if orders[0] == orders[1] || orders[0] == orders[2] || orders[1] == orders[2] {
		t.Fatalf("environment lock orders are not unique: %v", orders)
	}
	for _, env := range []*Environment{child, second, first} {
		if err := env.Close(); err != nil { t.Fatal(err) }
	}
}
