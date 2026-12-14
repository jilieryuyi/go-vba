package interpreter

import (
	"errors"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

func TestEnvironmentBackedExternalByRefCompletesAutomationWriteBack(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("counter", runtime.Long(10), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := env.Close(); err != nil {
			t.Errorf("close environment: %v", err)
		}
	}()

	reference, err := env.DispatchReference("counter")
	if err != nil {
		t.Fatal(err)
	}
	parameter := typelib.Parameter{
		Name: "counter", Type: "Long",
		Direction: typelib.DirectionInOut, ByReference: true,
	}
	request, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{
			Member: typelib.Member{
				Name: "Increment", Kind: typelib.MemberMethod,
				InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{parameter},
			},
		},
		[]semantic.BoundExternalArgument{{
			Parameter: parameter, Value: runtime.Long(10), Reference: reference,
		}},
	)
	if err != nil {
		t.Fatalf("build external dispatch request: %v", err)
	}

	set, err := runtime.BindAutomationDispatchReferences(
		request.Arguments,
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4},
	)
	if err != nil {
		t.Fatalf("bind Automation ByRef references: %v", err)
	}
	if err := set.ByArgument[0].Cell.Write(runtime.AutomationValue{
		VARTYPE: runtime.AutomationVTI4, Value: int32(41),
	}); err != nil {
		t.Fatalf("write Automation result cell: %v", err)
	}
	if err := set.WriteBack(); err != nil {
		t.Fatalf("write Automation result back to Environment: %v", err)
	}

	got, err := env.Get("counter")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Int64(); value != 41 {
		t.Fatalf("Environment counter = %v, want 41", got)
	}
}

func TestEnvironmentBackedExternalByRefPreflightsAllDestinations(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("first", runtime.Long(1), false); err != nil {
		t.Fatal(err)
	}
	if err := env.Declare("fixed", runtime.Long(2), true); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := env.Close(); err != nil {
			t.Errorf("close environment: %v", err)
		}
	}()

	firstReference, err := env.DispatchReference("first")
	if err != nil {
		t.Fatal(err)
	}
	fixedReference, err := env.DispatchReference("fixed")
	if err != nil {
		t.Fatal(err)
	}
	first := typelib.Parameter{
		Name: "first", Type: "Long",
		Direction: typelib.DirectionInOut, ByReference: true,
	}
	fixed := typelib.Parameter{
		Name: "fixed", Type: "Long",
		Direction: typelib.DirectionInOut, ByReference: true,
	}
	request, err := BuildExternalDispatchRequest(
		&semantic.BoundExternalMember{
			Member: typelib.Member{
				Name: "UpdateBoth", Kind: typelib.MemberMethod,
				InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{first, fixed},
			},
		},
		[]semantic.BoundExternalArgument{
			{Parameter: first, Value: runtime.Long(1), Reference: firstReference},
			{Parameter: fixed, Value: runtime.Long(2), Reference: fixedReference},
		},
	)
	if err != nil {
		t.Fatalf("build external dispatch request: %v", err)
	}

	set, err := runtime.BindAutomationDispatchReferences(
		request.Arguments,
		[]runtime.AutomationVARTYPE{
			runtime.AutomationVTI4,
			runtime.AutomationVTI4,
		},
	)
	if err != nil {
		t.Fatalf("bind Automation ByRef references: %v", err)
	}
	for index, value := range []int32{11, 22} {
		if err := set.ByArgument[index].Cell.Write(runtime.AutomationValue{
			VARTYPE: runtime.AutomationVTI4, Value: value,
		}); err != nil {
			t.Fatalf("write Automation result cell %d: %v", index, err)
		}
	}

	if err := set.WriteBack(); !errors.Is(err, ErrConstantAssignment) {
		t.Fatalf("WriteBack error = %v, want ErrConstantAssignment", err)
	}
	for name, want := range map[string]int64{"first": 1, "fixed": 2} {
		got, err := env.Get(name)
		if err != nil {
			t.Fatal(err)
		}
		if value, _ := got.Int64(); value != want {
			t.Fatalf("%s = %v after rejected write-back, want unchanged %d", name, got, want)
		}
	}
}


func TestEnvironmentAutomationByRefRejectsWriteBackAfterOwnerScopeCloses(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("counter", runtime.Long(7), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	reference, err := env.DispatchReference("counter")
	if err != nil {
		t.Fatal(err)
	}
	set, err := runtime.BindAutomationDispatchReferences(
		[]runtime.DispatchArgument{{Name: "counter", ByReference: true, Reference: reference}},
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[0].Cell.Write(runtime.AutomationValue{
		VARTYPE: runtime.AutomationVTI4, Value: int32(99),
	}); err != nil {
		t.Fatal(err)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("close declaring Environment: %v", err)
	}

	if err := set.WriteBack(); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("WriteBack after owner close = %v, want ErrEnvironmentClosed", err)
	}
	if status := set.Status(); status.PendingCompensations != 0 {
		t.Fatalf("expired-scope write-back created compensation: %+v", status)
	}
}

func TestChildEnvironmentAutomationByRefSurvivesChildCloseWhileParentOwnsCell(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.DeclareTyped("counter", runtime.Long(7), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	child := NewChildEnvironment(parent)
	reference, err := child.DispatchReference("counter")
	if err != nil {
		t.Fatal(err)
	}
	set, err := runtime.BindAutomationDispatchReferences(
		[]runtime.DispatchArgument{{Name: "counter", ByReference: true, Reference: reference}},
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[0].Cell.Write(runtime.AutomationValue{
		VARTYPE: runtime.AutomationVTI4, Value: int32(19),
	}); err != nil {
		t.Fatal(err)
	}
	if err := child.Close(); err != nil {
		t.Fatalf("close child Environment: %v", err)
	}
	if err := set.WriteBack(); err != nil {
		t.Fatalf("write back through parent-owned reference after child close: %v", err)
	}
	got, err := parent.Get("counter")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Int64(); value != 19 {
		t.Fatalf("parent counter = %v, want 19", got)
	}
	if err := parent.Close(); err != nil {
		t.Fatal(err)
	}
}


func TestEnvironmentSingleAndBatchDispatchLeasesShareLifecycleLock(t *testing.T) {
	firstEnv := NewEnvironment()
	secondEnv := NewEnvironment()
	for _, item := range []struct {
		env  *Environment
		name string
	}{{firstEnv, "first"}, {secondEnv, "second"}, {firstEnv, "firstSibling"}} {
		if err := item.env.DeclareTyped(item.name, runtime.Long(1), runtime.LongKind, false); err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		if err := firstEnv.Close(); err != nil { t.Errorf("close first environment: %v", err) }
		if err := secondEnv.Close(); err != nil { t.Errorf("close second environment: %v", err) }
	}()
	firstRef, err := firstEnv.DispatchReference("first")
	if err != nil {
		t.Fatal(err)
	}
	secondRef, err := secondEnv.DispatchReference("second")
	if err != nil {
		t.Fatal(err)
	}
	// A batch provider only ever receives references from its own storage
	// domain: the runtime's cross-domain path (writeBackBatchDomains) groups
	// staged writes per domain and acquires one lease per domain, so a provider
	// must reject foreign references outright.
	siblingRef, err := firstEnv.DispatchReference("firstSibling")
	if err != nil {
		t.Fatal(err)
	}
	singleProvider := firstRef.(runtime.DispatchReferenceWriteLeaseProvider)
	batchProvider := firstRef.(runtime.DispatchReferenceWriteBatchProvider)

	if _, err := batchProvider.BeginDispatchReferenceWriteBatch([]runtime.DispatchReference{firstRef, secondRef}); err == nil {
		t.Fatal("batch provider accepted a reference from another storage domain")
	}

	// A single-reference lease must exclude a batch lease over the same
	// Environment, because both take that Environment's lifecycle lock.
	singleLease, err := singleProvider.BeginDispatchReferenceWrite()
	if err != nil {
		t.Fatalf("begin single lease: %v", err)
	}
	batchAcquired := make(chan runtime.DispatchReferenceWriteBatchLease, 1)
	batchErr := make(chan error, 1)
	batchStarted := make(chan struct{})
	go func() {
		close(batchStarted)
		lease, acquireErr := batchProvider.BeginDispatchReferenceWriteBatch([]runtime.DispatchReference{firstRef, siblingRef})
		if acquireErr != nil {
			batchErr <- acquireErr
			return
		}
		batchAcquired <- lease
	}()
	<-batchStarted
	select {
	case lease := <-batchAcquired:
		_ = lease.Close()
		_ = singleLease.Close()
		t.Fatal("batch lease acquired while single-reference lease held")
	case err := <-batchErr:
		// A rejected acquisition is only valid if it is the lifecycle
		// conflict, not a domain mismatch.
		_ = singleLease.Close()
		if !errors.Is(err, ErrEnvironmentClosing) {
			t.Fatalf("batch acquisition failed: %v", err)
		}
		t.Fatalf("batch acquisition rejected outright instead of blocking on the single lease: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if err := singleLease.Close(); err != nil { t.Fatalf("close single lease: %v", err) }
	var batchLease runtime.DispatchReferenceWriteBatchLease
	select {
	case batchLease = <-batchAcquired:
	case err := <-batchErr: t.Fatalf("batch acquisition after single close: %v", err)
	case <-time.After(2 * time.Second): t.Fatal("batch acquisition did not resume after single lease close")
	}

	// The reverse direction must be excluded as well.
	singleAcquired := make(chan runtime.DispatchReferenceWriteLease, 1)
	singleAcquireErr := make(chan error, 1)
	singleStarted := make(chan struct{})
	go func() {
		close(singleStarted)
		lease, acquireErr := singleProvider.BeginDispatchReferenceWrite()
		if acquireErr != nil { singleAcquireErr <- acquireErr; return }
		singleAcquired <- lease
	}()
	<-singleStarted
	select {
	case lease := <-singleAcquired:
		_ = lease.Close()
		_ = batchLease.Close()
		t.Fatal("single-reference lease acquired while batch lease held")
	case err := <-singleAcquireErr:
		_ = batchLease.Close()
		t.Fatalf("single acquisition failed: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if err := batchLease.Close(); err != nil { t.Fatalf("close batch lease: %v", err) }
	select {
	case lease := <-singleAcquired:
		if err := lease.Close(); err != nil { t.Fatalf("close resumed single lease: %v", err) }
	case err := <-singleAcquireErr: t.Fatalf("single acquisition after batch close: %v", err)
	case <-time.After(2 * time.Second): t.Fatal("single acquisition did not resume after batch lease close")
	}
}



func TestEnvironmentCloseRejectsActiveSingleAndBatchDispatchLeases(t *testing.T) {
	t.Run("single lease", func(t *testing.T) {
		env := NewEnvironment()
		if err := env.DeclareTyped("value", runtime.Long(1), runtime.LongKind, false); err != nil { t.Fatal(err) }
		reference, err := env.DispatchReference("value")
		if err != nil { t.Fatal(err) }
		provider := reference.(runtime.DispatchReferenceWriteLeaseProvider)
		lease, err := provider.BeginDispatchReferenceWrite()
		if err != nil { t.Fatal(err) }
		if err := env.Close(); !errors.Is(err, ErrEnvironmentClosing) { t.Fatalf("Close with active single lease = %v, want ErrEnvironmentClosing", err) }
		if err := lease.Close(); err != nil { t.Fatalf("release single lease: %v", err) }
		if err := env.Close(); err != nil { t.Fatalf("Close after single lease release: %v", err) }
		if _, err := provider.BeginDispatchReferenceWrite(); !errors.Is(err, ErrEnvironmentClosed) { t.Fatalf("begin single lease after Close = %v, want ErrEnvironmentClosed", err) }
	})
	t.Run("batch lease", func(t *testing.T) {
		env := NewEnvironment()
		if err := env.DeclareTyped("value", runtime.Long(2), runtime.LongKind, false); err != nil { t.Fatal(err) }
		reference, err := env.DispatchReference("value")
		if err != nil { t.Fatal(err) }
		provider := reference.(runtime.DispatchReferenceWriteBatchProvider)
		lease, err := provider.BeginDispatchReferenceWriteBatch([]runtime.DispatchReference{reference})
		if err != nil { t.Fatal(err) }
		if err := env.Close(); !errors.Is(err, ErrEnvironmentClosing) { t.Fatalf("Close with active batch lease = %v, want ErrEnvironmentClosing", err) }
		if err := lease.Close(); err != nil { t.Fatalf("release batch lease: %v", err) }
		if err := env.Close(); err != nil { t.Fatalf("Close after batch lease release: %v", err) }
		if _, err := provider.BeginDispatchReferenceWriteBatch([]runtime.DispatchReference{reference}); !errors.Is(err, ErrEnvironmentClosed) { t.Fatalf("begin batch lease after Close = %v, want ErrEnvironmentClosed", err) }
	})
}

func TestEnvironmentDispatchReferenceRevisionTracksAcceptedAssignments(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("counter", runtime.Long(3), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := env.Close(); err != nil {
			t.Errorf("close environment: %v", err)
		}
	}()

	reference, err := env.DispatchReference("counter")
	if err != nil {
		t.Fatal(err)
	}
	versioned := reference.(runtime.DispatchReferenceVersion)
	snapshot := reference.(runtime.DispatchReferenceSnapshot)

	if version, err := versioned.DispatchReferenceVersion(); err != nil || version != 0 {
		t.Fatalf("initial revision = %d, error = %v; want 0, nil", version, err)
	}
	if err := reference.Write(runtime.String("not a number")); err == nil {
		t.Fatal("Write with an invalid Long value succeeded")
	}
	if version, err := versioned.DispatchReferenceVersion(); err != nil || version != 0 {
		t.Fatalf("revision after rejected assignment = %d, error = %v; want 0, nil", version, err)
	}

	if err := reference.Write(runtime.Long(9)); err != nil {
		t.Fatalf("Write accepted value: %v", err)
	}
	value, revision, err := snapshot.ReadDispatchReferenceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 9 {
		t.Fatalf("snapshot value = %d, want 9", got)
	}
	if revision != 1 {
		t.Fatalf("snapshot revision = %d, want 1", revision)
	}
}

func TestEnvironmentProxyWriteFailureInvalidatesPendingAutomationByRefSnapshot(t *testing.T) {
	env := NewEnvironment()
	if err := env.DeclareTyped("counter", runtime.Long(5), runtime.LongKind, false); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := env.Close(); err != nil {
			t.Errorf("close environment: %v", err)
		}
	}()

	reference, err := env.DispatchReference("counter")
	if err != nil {
		t.Fatal(err)
	}
	set, err := runtime.BindAutomationDispatchReferences(
		[]runtime.DispatchArgument{{Name: "counter", ByReference: true, Reference: reference}},
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := set.ByArgument[0].Cell.Write(runtime.AutomationValue{
		VARTYPE: runtime.AutomationVTI4, Value: int32(99),
	}); err != nil {
		t.Fatal(err)
	}

	// A proxy/Host setter can report an error after an external side effect.
	// The interpreter cannot prove that no mutation happened, so the accepted
	// assignment attempt must invalidate the older Automation snapshot.
	cell, err := env.findVariable("counter")
	if err != nil {
		t.Fatal(err)
	}
	cell.writeValue = func(runtime.Variant, ast.AssignmentKind) error {
		return errors.New("proxy setter failed after partial external mutation")
	}
	if err := reference.Write(runtime.Long(7)); err == nil {
		t.Fatal("proxy write unexpectedly succeeded")
	}

	if err := set.WriteBack(); err == nil {
		t.Fatal("stale Automation WriteBack succeeded after failed proxy write")
	}
	if status := set.Status(); status.PendingCompensations != 0 {
		t.Fatalf("stale preflight rejection created compensation: %+v", status)
	}

	// The failed callback attempt is still a revision boundary, even though
	// the interpreter cannot observe or roll back its external side effects.
	snapshot := reference.(runtime.DispatchReferenceSnapshot)
	_, revision, err := snapshot.ReadDispatchReferenceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if revision != 1 {
		t.Fatalf("revision after failed proxy callback = %d, want 1", revision)
	}

	// A fresh invocation must be able to bind against the new revision and
	// successfully publish once the Host setter becomes available again.
	cell.writeValue = func(value runtime.Variant, _ ast.AssignmentKind) error {
		cell.value = value.Clone()
		return nil
	}
	fresh, err := runtime.BindAutomationDispatchReferences(
		[]runtime.DispatchArgument{{Name: "counter", ByReference: true, Reference: reference}},
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4},
	)
	if err != nil {
		t.Fatalf("bind fresh reference after failed proxy write: %v", err)
	}
	if err := fresh.ByArgument[0].Cell.Write(runtime.AutomationValue{
		VARTYPE: runtime.AutomationVTI4, Value: int32(13),
	}); err != nil {
		t.Fatal(err)
	}
	if err := fresh.WriteBack(); err != nil {
		t.Fatalf("fresh WriteBack after failed proxy callback: %v", err)
	}
	value, err := env.Get("counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 13 {
		t.Fatalf("caller value after fresh WriteBack = %d, want 13", got)
	}
}
