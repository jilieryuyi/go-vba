package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
	"strings"
	"sync"
	"testing"
	"time"
)

// Source: internal/interpreter/environment_automation_byref_integration_test.go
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

// Source: internal/interpreter/environment_byref_borrower_lifecycle_test.go
func TestByRefBorrowerKeepsOwnerEnvironmentAlive(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("value", runtime.String("alive"), false); err != nil {
		t.Fatalf("declare owner value: %v", err)
	}
	cell, err := owner.findVariable("value")
	if err != nil {
		t.Fatalf("find owner cell: %v", err)
	}

	borrower := NewEnvironment()
	if err := borrower.BindReference("alias", cell); err != nil {
		t.Fatalf("bind ByRef alias: %v", err)
	}
	if err := owner.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("owner Close with active borrower = %v, want ErrEnvironmentCleanupPending", err)
	}
	if owner.closeComplete.Load() {
		t.Fatal("owner completed teardown while a ByRef borrower remained active")
	}
	got, err := borrower.Get("alias")
	if err != nil {
		t.Fatalf("read borrowed value after rejected owner Close: %v", err)
	}
	if text, _ := got.Text(); text != "alive" {
		t.Fatalf("borrowed value = %q, want alive", text)
	}

	if err := borrower.Close(); err != nil {
		t.Fatalf("close borrower: %v", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("close owner after borrower: %v", err)
	}
	if !owner.closeComplete.Load() {
		t.Fatal("owner did not complete teardown after borrower released dependency")
	}
}

func TestRejectedByRefBindingDoesNotRegisterBorrower(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("value", runtime.String("alive"), false); err != nil {
		t.Fatalf("declare owner value: %v", err)
	}
	cell, err := owner.findVariable("value")
	if err != nil {
		t.Fatalf("find owner cell: %v", err)
	}
	borrower := NewEnvironment()
	if err := borrower.Declare("alias", runtime.String("occupied"), false); err != nil {
		t.Fatalf("declare occupied alias: %v", err)
	}
	if err := borrower.BindReference("alias", cell); !errors.Is(err, ErrDuplicateVariable) {
		t.Fatalf("duplicate BindReference = %v, want ErrDuplicateVariable", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("owner Close after rejected binding: %v", err)
	}
	if err := borrower.Close(); err != nil {
		t.Fatalf("close borrower: %v", err)
	}
}


func TestByRefBorrowerRetainsOwnerDependencyAcrossFailedClose(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("first", runtime.String("one"), false); err != nil {
		t.Fatalf("declare first owner value: %v", err)
	}
	if err := owner.Declare("second", runtime.String("two"), false); err != nil {
		t.Fatalf("declare second owner value: %v", err)
	}
	first, err := owner.findVariable("first")
	if err != nil {
		t.Fatalf("find first owner cell: %v", err)
	}
	second, err := owner.findVariable("second")
	if err != nil {
		t.Fatalf("find second owner cell: %v", err)
	}

	borrower := NewEnvironment()
	if err := borrower.BindReference("firstAlias", first); err != nil {
		t.Fatalf("bind first alias: %v", err)
	}
	if err := borrower.BindReference("secondAlias", second); err != nil {
		t.Fatalf("bind second alias: %v", err)
	}
	if got := len(owner.borrowers); got != 1 {
		t.Fatalf("owner borrower registrations = %d, want one Environment-level dependency", got)
	}
	if got := len(borrower.borrowedOwners); got != 1 {
		t.Fatalf("borrower owner dependencies = %d, want one owner registration", got)
	}

	state := &parentChildReleaseState{failures: 1}
	if err := borrower.Declare("cleanupProbe", runtime.ObjectValue(&parentChildReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare borrower cleanup probe: %v", err)
	}
	if err := borrower.Close(); err == nil {
		t.Fatal("first borrower Close should fail and remain retryable")
	}
	if borrower.closeComplete.Load() {
		t.Fatal("borrower marked complete after failed cleanup")
	}
	if err := owner.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("owner Close while borrower cleanup is pending = %v, want ErrEnvironmentCleanupPending", err)
	}
	if got := len(owner.borrowers); got != 1 {
		t.Fatalf("owner borrower registrations after failed Close = %d, want 1", got)
	}

	if err := borrower.Close(); err != nil {
		t.Fatalf("retry borrower Close: %v", err)
	}
	if got := len(owner.borrowers); got != 0 {
		t.Fatalf("owner borrower registrations after successful retry = %d, want 0", got)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("owner Close after borrower retry: %v", err)
	}
	if !owner.closeComplete.Load() {
		t.Fatal("owner did not complete after borrower released its dependency")
	}
}


func TestDirectVariableCellAccessRequiresOwnerLifecycleLease(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("value", runtime.String("before"), false); err != nil {
		t.Fatalf("declare owner value: %v", err)
	}
	cell, err := owner.findVariable("value")
	if err != nil {
		t.Fatalf("find owner cell: %v", err)
	}

	owner.dispatchMu.Lock()
	if _, err := cell.currentValue(); !errors.Is(err, ErrEnvironmentClosing) {
		t.Errorf("direct currentValue during owner teardown admission = %v, want ErrEnvironmentClosing", err)
	}
	if err := cell.assignValue(runtime.String("during"), ast.LetAssignment); !errors.Is(err, ErrEnvironmentClosing) {
		t.Errorf("direct assignValue during owner teardown admission = %v, want ErrEnvironmentClosing", err)
	}
	owner.dispatchMu.Unlock()

	if err := owner.Close(); err != nil {
		t.Fatalf("close owner: %v", err)
	}
	if _, err := cell.currentValue(); !errors.Is(err, ErrEnvironmentClosed) {
		t.Errorf("direct currentValue after owner Close = %v, want ErrEnvironmentClosed", err)
	}
	if err := cell.assignValue(runtime.String("after"), ast.LetAssignment); !errors.Is(err, ErrEnvironmentClosed) {
		t.Errorf("direct assignValue after owner Close = %v, want ErrEnvironmentClosed", err)
	}
}


func TestStagedAliasPublicationDoesNotRaceVariableAccess(t *testing.T) {
	cell := &variable{name: "staged", value: runtime.String("before")}
	cell.accessMu.Lock()
	if err := cell.publishStagedAliasSnapshot(runtime.String("during"), true); !errors.Is(err, ErrVariableBusy) {
		t.Fatalf("publish while cell is busy = %v, want ErrVariableBusy", err)
	}
	cell.accessMu.Unlock()

	if err := cell.publishStagedAliasSnapshot(runtime.String("after"), true); err != nil {
		t.Fatalf("publish after cell becomes available: %v", err)
	}
	got, err := cell.currentValue()
	if err != nil {
		t.Fatalf("read published cell: %v", err)
	}
	if text, _ := got.Text(); text != "after" {
		t.Fatalf("published value = %q, want after", text)
	}
	if revision, err := cell.currentDispatchRevision(); err != nil || revision != 1 {
		t.Fatalf("published revision = %d, err=%v; want 1", revision, err)
	}
}


func TestByRefBorrowerRejectsCrossEnvironmentDependencyCycle(t *testing.T) {
	first := NewEnvironment()
	second := NewEnvironment()
	if err := first.Declare("firstValue", runtime.String("first"), false); err != nil {
		t.Fatal(err)
	}
	if err := second.Declare("secondValue", runtime.String("second"), false); err != nil {
		t.Fatal(err)
	}
	firstCell, err := first.findVariable("firstValue")
	if err != nil {
		t.Fatal(err)
	}
	secondCell, err := second.findVariable("secondValue")
	if err != nil {
		t.Fatal(err)
	}

	// second -> first is a valid borrow edge.
	if err := second.BindReference("firstAlias", firstCell); err != nil {
		t.Fatalf("bind first dependency edge: %v", err)
	}
	// Adding first -> second would make both scopes depend on each other;
	// neither Close could release its borrowed-owner registration.
	if err := first.BindReference("secondAlias", secondCell); !errors.Is(err, ErrEnvironmentBorrowCycle) {
		t.Fatalf("cycle-forming BindReference = %v, want ErrEnvironmentBorrowCycle", err)
	}
	if _, err := first.Get("secondAlias"); !errors.Is(err, ErrUnknownVariable) {
		t.Fatalf("rejected alias lookup = %v, want ErrUnknownVariable", err)
	}

	if err := second.Close(); err != nil {
		t.Fatalf("close borrower before owner: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close owner after borrower: %v", err)
	}
}

func TestByRefBorrowerRejectsTransitiveCrossEnvironmentDependencyCycle(t *testing.T) {
	first := NewEnvironment()
	second := NewEnvironment()
	third := NewEnvironment()
	for _, item := range []struct {
		env *Environment
		name string
	}{{first, "firstValue"}, {second, "secondValue"}, {third, "thirdValue"}} {
		if err := item.env.Declare(item.name, runtime.String(item.name), false); err != nil {
			t.Fatal(err)
		}
	}

	firstCell, _ := first.findVariable("firstValue")
	secondCell, _ := second.findVariable("secondValue")
	thirdCell, _ := third.findVariable("thirdValue")
	if err := second.BindReference("firstAlias", firstCell); err != nil {
		t.Fatal(err)
	}
	if err := third.BindReference("secondAlias", secondCell); err != nil {
		t.Fatal(err)
	}
	if err := first.BindReference("thirdAlias", thirdCell); !errors.Is(err, ErrEnvironmentBorrowCycle) {
		t.Fatalf("transitive cycle-forming BindReference = %v, want ErrEnvironmentBorrowCycle", err)
	}

	if err := third.Close(); err != nil {
		t.Fatalf("close third borrower: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatalf("close second borrower: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close first owner: %v", err)
	}
}


func TestConcurrentByRefBindingsCannotCreateEnvironmentDependencyCycle(t *testing.T) {
	first := NewEnvironment()
	second := NewEnvironment()
	if err := first.Declare("firstValue", runtime.String("first"), false); err != nil {
		t.Fatal(err)
	}
	if err := second.Declare("secondValue", runtime.String("second"), false); err != nil {
		t.Fatal(err)
	}
	firstCell, _ := first.findVariable("firstValue")
	secondCell, _ := second.findVariable("secondValue")

	type bindResult struct {
		borrower *Environment
		err      error
	}
	start := make(chan struct{})
	results := make(chan bindResult, 2)
	go func() {
		<-start
		results <- bindResult{borrower: first, err: first.BindReference("secondAlias", secondCell)}
	}()
	go func() {
		<-start
		results <- bindResult{borrower: second, err: second.BindReference("firstAlias", firstCell)}
	}()
	close(start)
	firstResult, secondResult := <-results, <-results
	if !((firstResult.err == nil && errors.Is(secondResult.err, ErrEnvironmentBorrowCycle)) ||
		(secondResult.err == nil && errors.Is(firstResult.err, ErrEnvironmentBorrowCycle))) {
		t.Fatalf("concurrent BindReference results = (%v, %v), want exactly one success and one cycle rejection",
			firstResult.err, secondResult.err)
	}

	var borrower, owner *Environment
	if firstResult.err == nil {
		borrower, owner = firstResult.borrower, second
	} else {
		borrower, owner = secondResult.borrower, first
	}
	if err := borrower.Close(); err != nil {
		t.Fatalf("close successful ByRef borrower: %v", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("close ByRef storage owner: %v", err)
	}
}

func TestMultiHopByRefBorrowersKeepOriginalStorageOwnerAlive(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("value", runtime.String("stable"), false); err != nil {
		t.Fatalf("declare owner cell: %v", err)
	}
	original, err := owner.findVariable("value")
	if err != nil { t.Fatal(err) }

	firstBorrower := NewEnvironment()
	if err := firstBorrower.BindReference("firstAlias", original); err != nil { t.Fatal(err) }
	firstAlias, err := firstBorrower.findVariable("firstAlias")
	if err != nil { t.Fatal(err) }

	secondBorrower := NewEnvironment()
	if err := secondBorrower.BindReference("secondAlias", firstAlias); err != nil { t.Fatal(err) }
	if got := len(owner.borrowers); got != 2 {
		t.Fatalf("original owner borrower count = %d, want 2 direct dependencies", got)
	}
	if got := len(firstBorrower.borrowers); got != 0 {
		t.Fatalf("intermediate borrower unexpectedly owns downstream alias: %d", got)
	}

	if err := firstBorrower.Close(); err != nil {
		t.Fatalf("close intermediate borrower while downstream aliases original cell: %v", err)
	}
	if err := owner.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("close original owner while second borrower remains = %v, want ErrEnvironmentCleanupPending", err)
	}
	got, err := secondBorrower.Get("secondAlias")
	if err != nil { t.Fatalf("read second-hop alias after intermediate close: %v", err) }
	if text, _ := got.Text(); text != "stable" {
		t.Fatalf("second-hop value = %q, want stable", text)
	}

	if err := secondBorrower.Close(); err != nil {
		t.Fatalf("close second borrower: %v", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("close original owner after final borrower: %v", err)
	}
}

// Source: internal/interpreter/environment_cleanup_diagnostics_test.go
func findEnvironmentDiagnostic(diagnostics CleanupDiagnostics, scope, name string) (CleanupEnvironmentDiagnostic, bool) {
	for _, item := range diagnostics.Environments {
		if item.Scope == scope && item.Name == name {
			return item, true
		}
	}
	return CleanupEnvironmentDiagnostic{}, false
}
func TestCleanupDiagnosticsInventoriesEnvironmentScopeAliases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sharedStatic := NewEnvironment()
	moduleVariables := NewEnvironment()
	rootVariables := NewEnvironment()

	token, err := ctx.ensureEnvironmentCleanupToken(sharedStatic, cleanupOwnerEnvironment)
	if err != nil {
		t.Fatalf("register shared Static Environment: %v", err)
	}
	ctx.Variables = NewEnvironment()
	ctx.rootVariables = rootVariables
	ctx.modules["alpha"] = &moduleRuntime{
		variables: moduleVariables,
		staticLocals: map[string]*Environment{"procedure": sharedStatic},
	}
	ctx.staticLocals[nil] = sharedStatic

	diagnostics := ctx.CleanupDiagnostics()
	if len(diagnostics.Environments) != 5 {
		t.Fatalf("Environment diagnostics count = %d, want context + root + module variables + two Static aliases: %+v",
			len(diagnostics.Environments), diagnostics.Environments)
	}
	byScope := make(map[string]CleanupEnvironmentDiagnostic)
	for _, item := range diagnostics.Environments {
		key := item.Scope
		if item.Scope == "module-static" || item.Scope == "context-static" {
			key += ":" + item.Name
		}
		byScope[key] = item
	}
	root, ok := byScope["root-variables"]
	if !ok || root.HasToken {
		t.Fatalf("root Environment diagnostic = %+v, want visible untracked scope", root)
	}
	current, ok := byScope["context-variables"]
	if !ok || current.HasToken {
		t.Fatalf("current Variables diagnostic = %+v, want visible untracked scope", current)
	}
	module, ok := byScope["module-variables"]
	if !ok || module.HasToken {
		t.Fatalf("module Variables diagnostic = %+v, want visible untracked scope", module)
	}
	static, ok := byScope["module-static:alpha.procedure"]
	if !ok || !static.HasToken || !static.RegistryMatch || !static.TokenPending ||
		static.TokenID != token.ID() || static.TokenOwner != cleanupOwnerEnvironment || static.AliasCount != 2 {
		t.Fatalf("module Static diagnostic = %+v, want shared pending token and two aliases", static)
	}
	contextStatic, ok := byScope["context-static:<procedure>"]
	if !ok || contextStatic.TokenID != token.ID() || contextStatic.AliasCount != 2 {
		t.Fatalf("context Static alias diagnostic = %+v, want same Environment identity", contextStatic)
	}
	for i := range diagnostics.Environments {
		if diagnostics.Environments[i].TokenID == token.ID() {
			diagnostics.Environments[i].TokenOwner = "corrupted"
		}
	}
	next := ctx.CleanupDiagnostics()
	for _, item := range next.Environments {
		if item.TokenID == token.ID() && item.TokenOwner != cleanupOwnerEnvironment {
			t.Fatalf("mutating detached diagnostics changed live token owner: %+v", item)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestCleanupDiagnosticsMarksForeignRegistryEnvironmentToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	foreignContext := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	environment := NewEnvironment()
	localEnvironment := NewEnvironment()

	localToken, err := ctx.ensureEnvironmentCleanupToken(localEnvironment, cleanupOwnerEnvironment)
	if err != nil {
		t.Fatalf("register local Environment token: %v", err)
	}
	token, err := foreignContext.ensureEnvironmentCleanupToken(environment, cleanupOwnerEnvironment)
	if err != nil {
		t.Fatalf("register foreign Environment token: %v", err)
	}
	if token.ID() != localToken.ID() {
		t.Fatalf("test requires colliding Registry-local IDs: local=%d foreign=%d", localToken.ID(), token.ID())
	}
	ctx.staticLocals[nil] = environment

	diagnostics := ctx.CleanupDiagnostics()
	item, ok := findEnvironmentDiagnostic(diagnostics, "context-static", "<procedure>")
	if !ok {
		t.Fatalf("registered Environment is missing from the inventory: %+v", diagnostics.Environments)
	}
	if !item.HasToken || item.TokenID != token.ID() {
		t.Fatalf("foreign token identity not reported: %+v", item)
	}
	if item.RegistryMatch || item.TokenPending {
		t.Fatalf("foreign Registry token was accepted as local pending dependency: %+v", item)
	}
	if err := foreignContext.closeTrackedEnvironment(environment); err != nil {
		t.Fatalf("release foreign Environment token: %v", err)
	}
	if err := ctx.closeTrackedEnvironment(localEnvironment); err != nil {
		t.Fatalf("release local Environment token: %v", err)
	}
	delete(ctx.staticLocals, nil)
	if err := foreignContext.Close(); err != nil {
		t.Fatalf("close foreign token owner: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close local context: %v", err)
	}
}

func TestCleanupDiagnosticsMarksAttachedCompletedEnvironmentToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	environment := NewEnvironment()
	token, err := ctx.ensureEnvironmentCleanupToken(environment, cleanupOwnerEnvironment)
	if err != nil {
		t.Fatalf("register Environment token: %v", err)
	}
	if !token.Complete() {
		t.Fatal("complete Environment token")
	}
	ctx.staticLocals[nil] = environment

	diagnostics := ctx.CleanupDiagnostics()
	item, ok := findEnvironmentDiagnostic(diagnostics, "context-static", "<procedure>")
	if !ok {
		t.Fatalf("registered Environment is missing from the inventory: %+v", diagnostics.Environments)
	}
	if !item.HasToken || !item.RegistryMatch {
		t.Fatalf("completed but still attached token identity = %+v", item)
	}
	if item.TokenPending {
		t.Fatalf("completed token reported pending: %+v", item)
	}
	if item.TokenOwner != "" {
		t.Fatalf("completed token retained owner %q: %+v", item.TokenOwner, item)
	}
	if len(diagnostics.PendingDependencies) != 0 {
		t.Fatalf("pending dependencies = %d, want 0", len(diagnostics.PendingDependencies))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestCleanupDiagnosticsInventoriesLexicalParentChain(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	root := NewEnvironment()
	middle := NewChildEnvironment(root)
	leaf := NewChildEnvironment(middle)
	ctx.Variables = leaf
	ctx.rootVariables = root

	diagnostics := ctx.CleanupDiagnostics()
	parents := make(map[string]CleanupEnvironmentDiagnostic)
	for _, item := range diagnostics.Environments {
		if item.Scope == "environment-parent" {
			parents[item.Name] = item
		}
	}
	if len(parents) != 2 {
		t.Fatalf("parent Environment diagnostics = %d, want 2: %+v", len(parents), diagnostics.Environments)
	}
	first, ok := parents["context-variables:current/parent[1]"]
	if !ok || first.AliasCount != 1 {
		t.Fatalf("middle parent diagnostic = %+v, want one discovered reference", first)
	}
	second, ok := parents["context-variables:current/parent[2]"]
	if !ok || second.AliasCount != 2 {
		t.Fatalf("root parent diagnostic = %+v, want parent-chain and root-slot aliases", second)
	}
	var rootSlot CleanupEnvironmentDiagnostic
	for _, item := range diagnostics.Environments {
		if item.Scope == "root-variables" {
			rootSlot = item
		}
	}
	if rootSlot.AliasCount != 2 {
		t.Fatalf("project root alias count = %d, want 2: %+v", rootSlot.AliasCount, rootSlot)
	}
	// Teardown requires every lexical scope to be released before its parent.
	// The intermediate scope is only reachable through the parent chain, so the
	// test releases the chain explicitly before closing the context.
	if err := leaf.Close(); err != nil {
		t.Fatalf("close leaf Environment: %v", err)
	}
	if err := middle.Close(); err != nil {
		t.Fatalf("close middle Environment: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestCleanupDiagnosticsOrdersContextStaticSlotsDeterministically(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	sub := &ast.ProcedureDeclaration{Name: "Value", Kind: ast.SubProcedure}
	get := &ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyGetProcedure}
	let := &ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyLetProcedure}

	// Register in an order deliberately different from ProcedureKind order.
	letEnvironment := NewEnvironment()
	nilEnvironment := NewEnvironment()
	subEnvironment := NewEnvironment()
	getEnvironment := NewEnvironment()
	letToken, err := ctx.ensureEnvironmentCleanupToken(letEnvironment, cleanupOwnerEnvironment)
	if err != nil {
		t.Fatal(err)
	}
	nilToken, err := ctx.ensureEnvironmentCleanupToken(nilEnvironment, cleanupOwnerEnvironment)
	if err != nil { t.Fatal(err) }
	subToken, err := ctx.ensureEnvironmentCleanupToken(subEnvironment, cleanupOwnerEnvironment)
	if err != nil { t.Fatal(err) }
	getToken, err := ctx.ensureEnvironmentCleanupToken(getEnvironment, cleanupOwnerEnvironment)
	if err != nil { t.Fatal(err) }

	ctx.staticLocals[let] = letEnvironment
	ctx.staticLocals[nil] = nilEnvironment
	ctx.staticLocals[sub] = subEnvironment
	ctx.staticLocals[get] = getEnvironment

	wantIDs := []uint64{subToken.ID(), getToken.ID(), letToken.ID(), nilToken.ID()}
	for attempt := 0; attempt < 20; attempt++ {
		var gotIDs []uint64
		for _, item := range ctx.CleanupDiagnostics().Environments {
			if item.Scope == "context-static" {
				gotIDs = append(gotIDs, item.TokenID)
			}
		}
		if len(gotIDs) != len(wantIDs) {
			t.Fatalf("context Static token order = %v, want %v", gotIDs, wantIDs)
		}
		for i := range wantIDs {
			if gotIDs[i] != wantIDs[i] {
				t.Fatalf("context Static token order = %v, want ProcedureKind order %v", gotIDs, wantIDs)
			}
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestCleanupDiagnosticsOrdersModuleStaticSlotsByModuleAndProcedureName(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	zetaZulu := NewEnvironment()
	zetaAlpha := NewEnvironment()
	alphaOmega := NewEnvironment()
	alphaBeta := NewEnvironment()
	ctx.modules["zeta"] = &moduleRuntime{
		staticLocals: map[string]*Environment{
			"zulu": zetaZulu,
			"alpha": zetaAlpha,
		},
	}
	ctx.modules["alpha"] = &moduleRuntime{
		staticLocals: map[string]*Environment{
			"omega": alphaOmega,
			"beta": alphaBeta,
		},
	}

	want := []string{"alpha.beta", "alpha.omega", "zeta.alpha", "zeta.zulu"}
	for attempt := 0; attempt < 20; attempt++ {
		var got []string
		for _, item := range ctx.CleanupDiagnostics().Environments {
			if item.Scope == "module-static" {
				got = append(got, item.Name)
			}
		}
		if len(got) != len(want) {
			t.Fatalf("module Static diagnostic entries = %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("module Static diagnostic order = %v, want %v", got, want)
			}
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	for name, module := range ctx.modules {
		if module == nil {
			continue
		}
		if len(module.staticLocals) != 0 {
			t.Fatalf("module %s retained Static aliases after Context.Close: %v", name, module.staticLocals)
		}
	}
	for name, environment := range map[string]*Environment{
		"alpha.beta": alphaBeta,
		"alpha.omega": alphaOmega,
		"zeta.alpha": zetaAlpha,
		"zeta.zulu": zetaZulu,
	} {
		if !environment.closeComplete.Load() {
			t.Fatalf("module Static Environment %s was not closed by Context.Close", name)
		}
	}
}

// Source: internal/interpreter/environment_owner_token_test.go
var errEnvironmentOwnerLeaseRelease = errors.New("injected Environment owner lease release failure")

type environmentOwnerLeaseState struct {
	retains       int
	closes        int
	fail          bool
	retainedOwner *runtime.ObjectReferenceOwnerToken
}

type environmentOwnerLeaseObject struct {
	state *environmentOwnerLeaseState
}

type environmentOwnerLease struct {
	state *environmentOwnerLeaseState
}

func (o *environmentOwnerLeaseObject) RetainObjectReferenceFor(owner *runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	if owner == nil {
		return nil, runtime.ErrObjectReferenceOwnerClosed
	}
	o.state.retains++
	o.state.retainedOwner = owner
	return &environmentOwnerLease{state: o.state}, nil
}

func (lease *environmentOwnerLease) Close() error {
	lease.state.closes++
	if lease.state.fail {
		lease.state.fail = false
		return errEnvironmentOwnerLeaseRelease
	}
	return nil
}

func TestEnvironmentOwnsAndDrainsClassStyleObjectReferenceLeases(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerLeaseState{}
	if err := env.Declare("item", runtime.ObjectValue(&environmentOwnerLeaseObject{state: state}), false); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	token := env.objectReferenceOwnerToken()
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("owner status after Declare = (%v, %d), want (false, 1)", closed, active)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("Environment owner token did not drain after Close")
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("owner status after Close = (%v, %d), want (true, 0)", closed, active)
	}
	if state.retains != 1 || state.closes != 1 {
		t.Fatalf("retain/release calls = %d/%d, want 1/1", state.retains, state.closes)
	}
}

func TestEnvironmentOwnerLeaseReleaseFailureRemainsRetryable(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerLeaseState{fail: true}
	if err := env.Declare("item", runtime.ObjectValue(&environmentOwnerLeaseObject{state: state}), false); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	token := env.objectReferenceOwnerToken()
	if err := env.Close(); !errors.Is(err, errEnvironmentOwnerLeaseRelease) {
		t.Fatalf("first Close = %v, want injected release failure", err)
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment completed while an owner-aware lease remained active")
	}
	if closed, active := token.Status(); !closed || active != 1 {
		t.Fatalf("owner status after failed Close = (%v, %d), want (true, 1)", closed, active)
	}
	select {
	case <-token.Done():
		t.Fatal("owner drain notification closed after failed release")
	default:
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("owner drain notification did not close after successful retry")
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("final owner status = (%v, %d), want (true, 0)", closed, active)
	}
	if state.retains != 1 || state.closes != 2 {
		t.Fatalf("retain/release calls = %d/%d, want 1/2", state.retains, state.closes)
	}
}

func TestExternalInterfaceViewForwardsEnvironmentOwnerToken(t *testing.T) {
	state := &environmentOwnerLeaseState{}
	host := &environmentOwnerLeaseObject{state: state}
	view := &externalInterfaceView{instance: host}
	token := runtime.NewObjectReferenceOwnerToken()

	cloned, err := runtime.CloneOwnedObjectReferencesFor(runtime.ObjectValue(view), token)
	if err != nil {
		t.Fatalf("clone external interface view: %v", err)
	}
	if state.retains != 1 {
		t.Fatalf("Host owner-token retain calls = %d, want 1", state.retains)
	}
	if state.retainedOwner != token {
		t.Fatalf("external interface projection forwarded owner %p, want exact receiving token %p", state.retainedOwner, token)
	}
	if pending := token.CloseAdmission(); pending != 1 {
		t.Fatalf("CloseAdmission pending = %d, want 1", pending)
	}
	if err := runtime.CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("close projected reference: %v", err)
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("owner token did not drain after projected reference release")
	}
	if state.closes != 1 {
		t.Fatalf("Host lease release calls = %d, want 1", state.closes)
	}
}

func TestPersistentLValueSnapshotUsesEnvironmentOwnerToken(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerLeaseState{}
	ctx := &EvaluationContext{Variables: env}
	_, err := ctx.retainLValueVariantSnapshots([]runtime.Variant{
		runtime.ObjectValue(&environmentOwnerLeaseObject{state: state}),
	})
	if err != nil {
		t.Fatalf("retain l-value snapshot: %v", err)
	}
	token := env.objectReferenceOwnerToken()
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("owner status after l-value snapshot = (%v, %d), want (false, 1)", closed, active)
	}
	if state.retains != 1 {
		t.Fatalf("owner retain calls = %d, want 1", state.retains)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close: %v", err)
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("owner status after Environment Close = (%v, %d), want (true, 0)", closed, active)
	}
	if state.closes != 1 {
		t.Fatalf("owner release calls = %d, want 1", state.closes)
	}
}

func TestPersistentLValueOwnerLeaseReleaseFailureRemainsRetryable(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerLeaseState{fail: true}
	ctx := &EvaluationContext{Variables: env}
	_, err := ctx.retainLValueVariantSnapshots([]runtime.Variant{
		runtime.ObjectValue(&environmentOwnerLeaseObject{state: state}),
	})
	if err != nil {
		t.Fatalf("retain l-value snapshot: %v", err)
	}
	token := env.objectReferenceOwnerToken()
	if err := env.Close(); !errors.Is(err, errEnvironmentOwnerLeaseRelease) {
		t.Fatalf("first Environment Close = %v, want injected release failure", err)
	}
	if closed, active := token.Status(); !closed || active != 1 {
		t.Fatalf("owner status after failed Close = (%v, %d), want (true, 1)", closed, active)
	}
	select {
	case <-token.Done():
		t.Fatal("owner token drained after failed l-value snapshot release")
	default:
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close retry: %v", err)
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("owner token did not drain after l-value snapshot retry")
	}
	if state.retains != 1 || state.closes != 2 {
		t.Fatalf("retain/release calls = %d/%d, want 1/2", state.retains, state.closes)
	}
}

type environmentOwnerReentrantCloseObject struct {
	env *Environment
	state *environmentOwnerLeaseState
	closeErr error
}

func (o *environmentOwnerReentrantCloseObject) RetainObjectReferenceFor(owner *runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	if owner == nil {
		return nil, runtime.ErrObjectReferenceOwnerClosed
	}
	o.state.retains++
	o.closeErr = o.env.Close()
	return &environmentOwnerLease{state: o.state}, nil
}

func TestLValueSnapshotCloneHoldsEnvironmentLeaseAcrossHostRetain(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerLeaseState{}
	ctx := &EvaluationContext{Variables: env}
	object := &environmentOwnerReentrantCloseObject{env: env, state: state}

	_, err := ctx.retainLValueVariantSnapshots([]runtime.Variant{runtime.ObjectValue(object)})
	if err != nil {
		t.Fatalf("retain l-value snapshot: %v", err)
	}
	if !errors.Is(object.closeErr, ErrEnvironmentClosing) {
		t.Fatalf("reentrant Environment Close = %v, want ErrEnvironmentClosing", object.closeErr)
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment completed Close while a l-value snapshot was being acquired")
	}
	if state.retains != 1 || state.closes != 0 {
		t.Fatalf("retain/release calls before Environment Close = %d/%d, want 1/0", state.retains, state.closes)
	}
	token := env.objectReferenceOwnerToken()
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("owner status after snapshot acquisition = (%v, %d), want (false, 1)", closed, active)
	}
	if len(env.lvalueCleanup) != 1 {
		t.Fatalf("attached l-value snapshots = %d, want 1", len(env.lvalueCleanup))
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close after snapshot publication: %v", err)
	}
	if state.closes != 1 {
		t.Fatalf("Host lease release calls = %d, want 1", state.closes)
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("owner status after Environment Close = (%v, %d), want (true, 0)", closed, active)
	}
	select {
	case <-token.Done():
	default:
		t.Fatal("owner token did not drain after Environment Close")
	}
}


type environmentOwnerInFlightState struct {
	entered chan struct{}
	resume  chan struct{}
	closes  int
}

type environmentOwnerInFlightObject struct {
	state       *environmentOwnerInFlightState
	blockRetain bool
}

type environmentOwnerInFlightLease struct {
	state *environmentOwnerInFlightState
}

func (lease *environmentOwnerInFlightLease) Close() error {
	lease.state.closes++
	return nil
}

func (object *environmentOwnerInFlightObject) RetainObjectReferenceFor(owner *runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	if owner == nil {
		return nil, runtime.ErrObjectReferenceOwnerClosed
	}
	if object.blockRetain {
		close(object.state.entered)
		<-object.state.resume
	}
	return &environmentOwnerInFlightLease{state: object.state}, nil
}

func TestEnvironmentCloseWaitsForOwnerTokenRetainInFlight(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerInFlightState{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	object := &environmentOwnerInFlightObject{state: state}
	if err := env.Declare("item", runtime.ObjectValue(object), false); err != nil {
		t.Fatalf("Declare: %v", err)
	}
	token := env.objectReferenceOwnerToken()
	object.blockRetain = true

	cloneResult := make(chan error, 1)
	go func() {
		_, err := runtime.CloneOwnedObjectReferencesFor(runtime.ObjectValue(object), token)
		cloneResult <- err
	}()
	select {
	case <-state.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("second Host retain callback did not start")
	}

	closeErr := env.Close()
	if !errors.Is(closeErr, ErrEnvironmentCleanupPending) {
		t.Fatalf("Environment Close during in-flight retain = %v, want ErrEnvironmentCleanupPending", closeErr)
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment completed Close while an owner-token retain was in flight")
	}
	// Status counts active leases plus in-flight acquisitions, so the declared
	// variable and the blocked Retain callback both contribute (d49772fc6).
	if closed, outstanding := token.Status(); !closed || outstanding != 2 {
		t.Fatalf("owner status during in-flight retain = (%v, %d), want (true, 2)", closed, outstanding)
	}

	close(state.resume)
	select {
	case err := <-cloneResult:
		if !errors.Is(err, runtime.ErrObjectReferenceOwnerClosed) {
			t.Fatalf("late clone result = %v, want ErrObjectReferenceOwnerClosed", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight clone did not finish")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close retry after in-flight rollback: %v", err)
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete Close after in-flight retain drained")
	}
	if closed, outstanding := token.Status(); !closed || outstanding != 0 {
		t.Fatalf("final owner status = (%v, %d), want (true, 0)", closed, outstanding)
	}
	if state.closes != 2 {
		t.Fatalf("Host lease Close calls = %d, want 2", state.closes)
	}
}


var errEnvironmentOwnerRetainAfterLease = errors.New("injected owner-aware retain failure after lease acquisition")

type environmentOwnerRollbackObject struct {
	state *environmentOwnerLeaseState
}

func (o *environmentOwnerRollbackObject) RetainObjectReferenceFor(owner *runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	if owner == nil {
		return nil, runtime.ErrObjectReferenceOwnerClosed
	}
	o.state.retains++
	o.state.retainedOwner = owner
	return &environmentOwnerLease{state: o.state}, errEnvironmentOwnerRetainAfterLease
}

func TestEnvironmentCloseRetriesOwnerRegisteredRollbackAndPrunesRegistry(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerLeaseState{fail: true}
	token := env.objectReferenceOwnerToken()

	_, cloneErr := runtime.CloneOwnedObjectReferencesFor(
		runtime.ObjectValue(&environmentOwnerRollbackObject{state: state}),
		token,
	)
	if !errors.Is(cloneErr, errEnvironmentOwnerRetainAfterLease) ||
		!errors.Is(cloneErr, errEnvironmentOwnerLeaseRelease) {
		t.Fatalf("owner-aware clone error = %v, want retain and rollback Release errors", cloneErr)
	}
	if state.retainedOwner != token {
		t.Fatalf("RetainObjectReferenceFor owner = %p, want Environment token %p", state.retainedOwner, token)
	}
	if handles, refs := token.PendingCleanupStatus(); handles != 1 || refs != 1 {
		t.Fatalf("token pending registry after rollback = (%d,%d), want (1,1)", handles, refs)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("Environment cleanup queue before handoff = %d, want 0", got)
	}

	// Transfer the exact rollback handle to Environment's ordered queue. Close
	// owns the retry; the token registry is only a parallel diagnostic index.
	env.retainPendingCloneCleanup(cloneErr)
	if got := env.pendingCloneCleanupCount(); got != 1 {
		t.Fatalf("Environment cleanup queue after handoff = %d, want 1", got)
	}
	done := token.Done()
	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close: %v", err)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("Environment cleanup queue after Close = %d, want 0", got)
	}
	if handles, refs := token.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("token registry after Environment Close = (%d,%d), want (0,0)", handles, refs)
	}
	select {
	case <-done:
	default:
		t.Fatal("owner token Done remained open after Environment discharged rollback cleanup")
	}
	if state.retains != 1 || state.closes != 2 {
		t.Fatalf("Host retain/release calls = %d/%d, want 1/2", state.retains, state.closes)
	}
}


type environmentLValueExternalReleaseObject struct {
	releases int
}

func (*environmentLValueExternalReleaseObject) VBATypeName() string { return "EnvironmentLValueExternalRelease" }
func (o *environmentLValueExternalReleaseObject) Close() error {
	o.releases++
	return nil
}

func TestEnvironmentCloseSkipsExternallyCompletedLValueSnapshot(t *testing.T) {
	env := NewEnvironment()
	object := &environmentLValueExternalReleaseObject{}
	if err := env.retainLValueSnapshot(runtime.ObjectValue(object)); err != nil {
		t.Fatalf("retain indexed l-value snapshot: %v", err)
	}
	if len(env.lvalueCleanup) != 1 || env.lvalueCleanup[0].token == nil {
		t.Fatalf("l-value cleanup entries = %+v, want one tokenized snapshot", env.lvalueCleanup)
	}
	token := env.lvalueCleanup[0].token

	// A borrower/proxy owner releases the shared snapshot before Environment
	// teardown drains its fallback queue.
	if err := object.Close(); err != nil {
		t.Fatalf("external owner release: %v", err)
	}
	if !token.Complete() {
		t.Fatal("external owner failed to complete indexed l-value token")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close should discard stale snapshot entry: %v", err)
	}
	if object.releases != 1 {
		t.Fatalf("snapshot release count = %d, want exactly 1", object.releases)
	}
	if len(env.lvalueCleanup) != 0 || !env.closeComplete.Load() {
		t.Fatalf("remaining l-value entries=%d closeComplete=%v, want 0/true",
			len(env.lvalueCleanup), env.closeComplete.Load())
	}
	if pending := env.cleanupDependencies.Pending(); pending != 0 {
		t.Fatalf("Environment cleanup tokens pending = %d, want 0", pending)
	}
}


func TestEnvironmentCloseDiscardsExternallyCompletedCloneRollbackHandle(t *testing.T) {
	env := NewEnvironment()
	state := &environmentOwnerLeaseState{fail: true}
	owner := env.objectReferenceOwnerToken()

	_, cloneErr := runtime.CloneOwnedObjectReferencesFor(
		runtime.ObjectValue(&environmentOwnerRollbackObject{state: state}),
		owner,
	)
	if !errors.Is(cloneErr, errEnvironmentOwnerLeaseRelease) {
		t.Fatalf("clone rollback error = %v, want injected lease release failure", cloneErr)
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone rollback error %T does not expose pending cleanup handle", cloneErr)
	}

	// The Environment queue and owner-token registry both retain this exact
	// handle. A secondary owner wins the retry before Environment.Close.
	env.retainPendingCloneCleanup(cloneErr)
	if got := env.pendingCloneCleanupCount(); got != 1 {
		t.Fatalf("Environment rollback queue = %d, want 1", got)
	}
	if err := pending.Retry(); err != nil {
		t.Fatalf("secondary owner retry: %v", err)
	}
	if _, _, complete := pending.Status(); !complete {
		t.Fatal("secondary owner retry did not complete rollback handle")
	}
	if state.closes != 2 {
		t.Fatalf("release attempts before Environment.Close = %d, want 2 (one failed, one succeeded)", state.closes)
	}

	done := owner.Done()
	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close should discard completed rollback handle: %v", err)
	}
	if got := env.pendingCloneCleanupCount(); got != 0 {
		t.Fatalf("Environment rollback queue after Close = %d, want 0", got)
	}
	if handles, refs := owner.PendingCleanupStatus(); handles != 0 || refs != 0 {
		t.Fatalf("owner pending registry after Close = (%d,%d), want (0,0)", handles, refs)
	}
	select {
	case <-done:
	default:
		t.Fatal("owner Done remained open after stale rollback handle was pruned")
	}
	if state.closes != 2 {
		t.Fatalf("release attempts after Environment.Close = %d, want exactly 2", state.closes)
	}
	if !env.closeComplete.Load() {
		t.Fatal("Environment did not complete Close after stale rollback handle was discarded")
	}
}

// Source: internal/interpreter/environment_scope_test.go
func TestChildEnvironmentReadsParentAndShadowsLocally(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Declare("shared", runtime.Long(10), false); err != nil {
		t.Fatal(err)
	}
	child := NewChildEnvironment(parent)

	got, err := child.Get("SHARED")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Int64(); value != 10 {
		t.Fatalf("inherited value = %d, want 10", value)
	}

	if err := child.Declare("shared", runtime.Long(20), false); err != nil {
		t.Fatal(err)
	}
	got, err = child.Get("shared")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Int64(); value != 20 {
		t.Fatalf("shadowed value = %d, want 20", value)
	}
	got, err = parent.Get("shared")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Int64(); value != 10 {
		t.Fatalf("parent value = %d, want 10", value)
	}
}

func TestChildEnvironmentAssignmentUpdatesNearestExistingScope(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Declare("moduleValue", runtime.Long(1), false); err != nil {
		t.Fatal(err)
	}
	child := NewChildEnvironment(parent)
	if err := child.Declare("localValue", runtime.Long(2), false); err != nil {
		t.Fatal(err)
	}

	if err := child.Assign("moduleValue", runtime.Long(3), ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	if err := child.Assign("localValue", runtime.Long(4), ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	if err := child.Assign("missing", runtime.Long(5), ast.LetAssignment); !errors.Is(err, ErrUnknownVariable) {
		t.Fatalf("assignment to unknown name = %v, want ErrUnknownVariable", err)
	}

	parentValue, _ := parent.Get("moduleValue")
	if value, _ := parentValue.Int64(); value != 3 {
		t.Fatalf("parent assignment = %d, want 3", value)
	}
	localValue, _ := child.Get("localValue")
	if value, _ := localValue.Int64(); value != 4 {
		t.Fatalf("local assignment = %d, want 4", value)
	}
}

type environmentOwnedObjectState struct {
	clones   int // outstanding AddRef clones; successful Close decrements this count
	releases int // cumulative successful Release calls
	failNext int
}

type environmentOwnedObject struct {
	state  *environmentOwnedObjectState
	closed bool
}

func (o *environmentOwnedObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.clones++
	return &environmentOwnedObject{state: o.state}, nil
}

func (o *environmentOwnedObject) Close() error {
	if o.closed {
		return nil
	}
	if o.state.failNext > 0 {
		o.state.failNext--
		return errors.New("simulated COM Release failure")
	}
	o.closed = true
	o.state.clones--
	o.state.releases++
	return nil
}

func TestEnvironmentOwnsCOMReferencesAcrossDeclareAssignAndClose(t *testing.T) {
	state := &environmentOwnedObjectState{}
	env := NewEnvironment()
	first := runtime.ObjectValue(&environmentOwnedObject{state:state})
	if err := env.Declare("item", first, false); err != nil { t.Fatal(err) }
	if state.clones != 1 { t.Fatalf("initial AddRef clones = %d, want 1", state.clones) }

	snapshot, err := env.GetOwned("item")
	if err != nil { t.Fatal(err) }
	if state.clones != 2 { t.Fatalf("owned read clones = %d, want 2", state.clones) }
	if err := runtime.CloseOwnedObjectReferences(snapshot); err != nil { t.Fatal(err) }
	if state.releases != 1 { t.Fatalf("snapshot releases = %d, want 1", state.releases) }

	second := runtime.ObjectValue(&environmentOwnedObject{state:state})
	if err := env.Assign("item", second, ast.SetAssignment); err != nil { t.Fatal(err) }
	if state.clones != 1 { t.Fatalf("outstanding references after replacement = %d, want replacement slot only (1)", state.clones) }
	if state.releases != 2 { t.Fatalf("old slot releases = %d, want 2", state.releases) }

	if err := env.Close(); err != nil { t.Fatal(err) }
	if state.releases != 3 { t.Fatalf("scope exit releases = %d, want 3", state.releases) }
	if err := env.Close(); err != nil { t.Fatalf("second Close: %v", err) }
	if state.releases != 3 { t.Fatalf("repeated Close released twice: %d", state.releases) }
}

// A parent subtree's first close must not retry a child whose first cleanup
// already failed in the current owner lifecycle pass. A later subtree close
// is a distinct retry opportunity and may drain that child.
func TestCloseOwnedSubtreeDefersFailedChildRetryUntilLaterPass(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	parent := NewEnvironment()
	if err := parent.Declare("parentItem", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatalf("declare parent object: %v", err)
	}
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	if err := child.Declare("item", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatalf("declare child object: %v", err)
	}
	if err := child.Close(); err == nil {
		t.Fatal("expected child's first Release attempt to fail")
	}
	if err := parent.CloseOwnedSubtree(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first parent subtree close = %v, want ErrEnvironmentCleanupPending", err)
	}
	if state.releases != 0 {
		t.Fatalf("first subtree pass released %d objects; want no child retry or parent release", state.releases)
	}
	if child.closeComplete.Load() {
		t.Fatal("child marked complete after its failed first cleanup")
	}
	if parent.closeComplete.Load() {
		t.Fatal("parent marked complete while child cleanup remains pending")
	}
	if err := parent.CloseOwnedSubtree(); err != nil {
		t.Fatalf("later parent subtree retry: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("successful child and parent releases after later pass = %d, want 2", state.releases)
	}
}

// A first subtree pass must give never-attempted descendants their initial
// cleanup opportunity, while leaving previously attempted failed children for
// a later independent retry pass.
func TestCloseOwnedSubtreeClosesUnattemptedDescendantsOnFirstPass(t *testing.T) {
	state := &environmentOwnedObjectState{}
	parent := NewEnvironment()
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child: %v", err)
	}
	grandchild, err := NewChildEnvironmentChecked(child)
	if err != nil {
		t.Fatalf("create grandchild: %v", err)
	}
	if err := grandchild.Declare("item", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatalf("declare grandchild object: %v", err)
	}
	if err := parent.CloseOwnedSubtree(); err != nil {
		t.Fatalf("first parent subtree close: %v", err)
	}
	if state.releases != 1 {
		t.Fatalf("first subtree pass released %d objects, want 1", state.releases)
	}
	if !grandchild.closeComplete.Load() || !child.closeComplete.Load() {
		t.Fatal("first subtree pass left an unattempted descendant open")
	}
}

func TestEnvironmentCloseDoesNotReleaseBorrowedByRefAlias(t *testing.T) {
	state := &environmentOwnedObjectState{}
	parent := NewEnvironment()
	if err := parent.Declare("item", runtime.ObjectValue(&environmentOwnedObject{state:state}), false); err != nil { t.Fatal(err) }
	cell, err := parent.findVariable("item")
	if err != nil { t.Fatal(err) }
	child := NewChildEnvironment(parent)
	if err := child.BindReference("alias", cell); err != nil { t.Fatal(err) }

	if err := child.Close(); err != nil { t.Fatal(err) }
	if state.releases != 0 { t.Fatalf("child released parent-owned COM object: %d", state.releases) }
	if _, err := parent.Get("item"); err != nil { t.Fatalf("parent object became invalid: %v", err) }
	if err := parent.Close(); err != nil { t.Fatal(err) }
	if state.releases != 1 { t.Fatalf("parent scope releases = %d, want 1", state.releases) }
}

func TestEnvironmentCloseRetriesFailedCOMRelease(t *testing.T) {
	state := &environmentOwnedObjectState{failNext:1}
	env := NewEnvironment()
	if err := env.Declare("item", runtime.ObjectValue(&environmentOwnedObject{state:state}), false); err != nil { t.Fatal(err) }
	if err := env.Close(); err == nil { t.Fatal("expected simulated Release failure") }
	if state.releases != 0 { t.Fatalf("release count after failure = %d, want 0", state.releases) }
	if err := env.Close(); err != nil { t.Fatalf("retry Close: %v", err) }
	if state.releases != 1 { t.Fatalf("release count after retry = %d, want 1", state.releases) }
}

func TestClosedEnvironmentRejectsFurtherReadsAndAssignments(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("value", runtime.Long(1), false); err != nil { t.Fatal(err) }
	if err := env.Close(); err != nil { t.Fatal(err) }
	if _, err := env.Get("value"); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("Get after Close = %v, want ErrEnvironmentClosed", err)
	}
	if err := env.Assign("value", runtime.Long(2), ast.LetAssignment); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("Assign after Close = %v, want ErrEnvironmentClosed", err)
	}
}



type orderedCleanupState struct {
	fail bool
	order []string
}

type orderedCleanupObject struct {
	state *orderedCleanupState
	id string
}

func (o *orderedCleanupObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &orderedCleanupObject{state:o.state,id:o.id}, nil
}

func (o *orderedCleanupObject) Close() error {
	o.state.order = append(o.state.order,o.id)
	if o.state.fail { return errors.New("transient cleanup failure") }
	return nil
}

func TestEnvironmentPendingObjectCleanupRetriesInReverseAcquisitionOrder(t *testing.T) {
	state := &orderedCleanupState{fail:true}
	env := NewEnvironment()
	if err := env.Declare("item",runtime.ObjectValue(&orderedCleanupObject{state:state,id:"A"}),false); err != nil { t.Fatal(err) }
	if err := env.Assign("item",runtime.ObjectValue(&orderedCleanupObject{state:state,id:"B"}),ast.SetAssignment); err == nil {
		t.Fatal("replacement A should report failed release")
	}
	if err := env.Assign("item",runtime.ObjectValue(&orderedCleanupObject{state:state,id:"C"}),ast.SetAssignment); err == nil {
		t.Fatal("replacement B should report failed release")
	}
	cell,err:=env.findVariable("item")
	if err != nil { t.Fatal(err) }
	if len(cell.pendingObjectCleanup)!=2 { t.Fatalf("pending cleanup entries = %d, want 2",len(cell.pendingObjectCleanup)) }

	state.fail=false
	state.order=nil
	if err:=cell.retryObjectCleanup(); err!=nil { t.Fatal(err) }
	if len(state.order)!=2 || state.order[0]!="B" || state.order[1]!="A" {
		t.Fatalf("cleanup order = %v, want [B A]",state.order)
	}
	if len(cell.pendingObjectCleanup)!=0 { t.Fatalf("pending cleanup entries after success = %d, want 0",len(cell.pendingObjectCleanup)) }
	if err:=env.Close(); err!=nil { t.Fatal(err) }
}


func TestEnvironmentCloseUsesReverseDeclarationOrderAndRetriesInThatOrder(t *testing.T) {
	state := &orderedCleanupState{fail:true}
	env := NewEnvironment()
	for _, id := range []string{"A","B","C"} {
		if err := env.Declare("item"+id,runtime.ObjectValue(&orderedCleanupObject{state:state,id:id}),false); err != nil {
			t.Fatal(err)
		}
	}
	if err := env.Close(); err == nil {
		t.Fatal("expected initial cleanup failure")
	}
	if got := strings.Join(state.order,""); got != "CBA" {
		t.Fatalf("first cleanup order = %q, want CBA",got)
	}
	state.fail=false
	state.order=nil
	if err := env.Close(); err != nil {
		t.Fatalf("retry Close: %v",err)
	}
	if got := strings.Join(state.order,""); got != "CBA" {
		t.Fatalf("retry cleanup order = %q, want CBA",got)
	}
}


func TestNewChildEnvironmentCheckedRejectsClosedParent(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Close(); err != nil {
		t.Fatalf("close parent: %v", err)
	}

	child, err := NewChildEnvironmentChecked(parent)
	if child != nil {
		t.Fatal("checked constructor returned a child for a closed parent")
	}
	if !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("checked constructor error = %v, want ErrEnvironmentParentClosed", err)
	}
}

func TestLegacyChildEnvironmentConstructorReturnsExpiredScopeForClosedParent(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Close(); err != nil {
		t.Fatalf("close parent: %v", err)
	}

	child := NewChildEnvironment(parent)
	if child == nil {
		t.Fatal("legacy constructor returned nil")
	}
	if err := child.Declare("local", runtime.Long(1), false); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("Declare on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
	if err := child.Close(); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("Close on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
}

func TestParentEnvironmentCloseWaitsForChildScope(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Declare("shared", runtime.Long(1), false); err != nil {
		t.Fatal(err)
	}
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child: %v", err)
	}

	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close with active child = %v, want ErrEnvironmentCleanupPending", err)
	}
	if _, err := parent.Get("shared"); err != nil {
		t.Fatalf("parent was closed before child: %v", err)
	}
	if err := child.Close(); err != nil {
		t.Fatalf("close child: %v", err)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("close parent after child: %v", err)
	}
	if _, err := parent.Get("shared"); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("parent Get after final Close = %v, want ErrEnvironmentClosed", err)
	}
}


func TestChildEnvironmentRegistrationRacesParentCloseWithoutOrphaningScope(t *testing.T) {
	// Each iteration races the checked constructor against parent teardown.
	// The shared dispatch lock makes the result linearizable: either the child
	// is registered before Close inspects children, or construction observes
	// the closed parent. There must be no successful unregistered child.
	const iterations = 250
	for i := 0; i < iterations; i++ {
		parent := NewEnvironment()
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)

		var child *Environment
		var createErr error
		var closeErr error
		go func() {
			defer wg.Done()
			<-start
			child, createErr = NewChildEnvironmentChecked(parent)
		}()
		go func() {
			defer wg.Done()
			<-start
			closeErr = parent.Close()
		}()
		close(start)
		wg.Wait()

		switch {
		case createErr == nil:
			if child == nil {
				t.Fatalf("iteration %d: constructor succeeded with nil child", i)
			}
			if closeErr != nil && !errors.Is(closeErr, ErrEnvironmentCleanupPending) && !errors.Is(closeErr, ErrEnvironmentClosing) {
				t.Fatalf("iteration %d: parent Close with registered child = %v", i, closeErr)
			}
			if err := child.Close(); err != nil {
				t.Fatalf("iteration %d: close child: %v", i, err)
			}
		case errors.Is(createErr, ErrEnvironmentParentClosed):
			if child != nil {
				t.Fatalf("iteration %d: rejected constructor returned child", i)
			}
			if closeErr != nil && !errors.Is(closeErr, ErrEnvironmentClosing) {
				t.Fatalf("iteration %d: parent Close after rejected child = %v", i, closeErr)
			}
		default:
			t.Fatalf("iteration %d: unexpected child constructor result: child=%p err=%v", i, child, createErr)
		}

		if err := parent.Close(); err != nil {
			t.Fatalf("iteration %d: final parent Close: %v", i, err)
		}
	}
}

// Source: internal/interpreter/environment_udt_identity_test.go
func TestEnvironmentUDTDeclarationIdentityGuardsAssignments(t *testing.T) {
	env := NewEnvironment()
	initial := runtime.UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]runtime.Variant{
		"Value": runtime.Long(1),
	})
	if err := env.DeclareUserDefinedType("item", initial, "Record", "ModuleA.Record", false); err != nil {
		t.Fatalf("declare typed UDT: %v", err)
	}

	sameDeclaration := runtime.UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]runtime.Variant{
		"Value": runtime.Long(2),
	})
	if err := env.Assign("item", sameDeclaration, ast.LetAssignment); err != nil {
		t.Fatalf("assign same UDT declaration: %v", err)
	}

	otherDeclaration := runtime.UserDefinedValueWithIdentity("Record", "ModuleB.Record", map[string]runtime.Variant{
		"Value": runtime.Long(3),
	})
	if err := env.Assign("item", otherDeclaration, ast.LetAssignment); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assign same-named foreign UDT: got %v, want ErrUDTTypeMismatch", err)
	}

	got, err := env.Get("item")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := got.UserDefinedTypeIdentity()
	if err != nil || identity != "ModuleA.Record" {
		t.Fatalf("stored identity = %q, err = %v; want ModuleA.Record", identity, err)
	}
}

func TestEnvironmentTypedUDTRejectsIdentitylessHostValue(t *testing.T) {
	env := NewEnvironment()
	initial := runtime.UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]runtime.Variant{})
	if err := env.DeclareUserDefinedType("item", initial, "Record", "ModuleA.Record", false); err != nil {
		t.Fatal(err)
	}

	hostValue := runtime.UserDefinedValue("Record", map[string]runtime.Variant{})
	if err := env.Assign("item", hostValue, ast.LetAssignment); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("assign identity-less host UDT: got %v, want ErrUDTTypeMismatch", err)
	}
}

func TestEnvironmentDeclareUserDefinedTypeRequiresIdentity(t *testing.T) {
	env := NewEnvironment()
	value := runtime.UserDefinedValueWithIdentity("Record", "ModuleA.Record", map[string]runtime.Variant{})
	if err := env.DeclareUserDefinedType("item", value, "Record", "", false); !errors.Is(err, ErrUDTTypeMismatch) {
		t.Fatalf("declare UDT without identity: got %v, want ErrUDTTypeMismatch", err)
	}
}
