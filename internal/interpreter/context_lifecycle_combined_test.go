package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/source"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
)

// Source: internal/interpreter/context_lifecycle_static_order_test.go
func TestProcedureStaticLessUsesSourcePositionForNameKindTies(t *testing.T) {
	makeProcedure := func(name string, offset int) *ast.ProcedureDeclaration {
		return &ast.ProcedureDeclaration{
			Name: name,
			Kind: ast.SubProcedure,
			NodeBase: ast.NodeBase{Span: source.Span{
				Start: source.Position{Offset: offset, Line: 1, Column: offset + 1},
				End:   source.Position{Offset: offset + 1, Line: 1, Column: offset + 2},
			}},
		}
	}

	late := makeProcedure("Refresh", 90)
	early := makeProcedure("Refresh", 12)
	middle := makeProcedure("Refresh", 45)
	procedures := []*ast.ProcedureDeclaration{late, middle, early}
	sort.Slice(procedures, func(i, j int) bool {
		return procedureStaticLess(procedures[i], procedures[j], 0, 0)
	})

	if want := []*ast.ProcedureDeclaration{early, middle, late}; !reflect.DeepEqual(procedures, want) {
		t.Fatalf("same-name/same-kind procedure order = %v, want source order %v",
			[]int{procedures[0].GetSpan().Start.Offset, procedures[1].GetSpan().Start.Offset, procedures[2].GetSpan().Start.Offset},
			[]int{12, 45, 90})
	}
}

func TestProcedureStaticLessOrdersValidSpansBeforeUnknownSpans(t *testing.T) {
	valid := &ast.ProcedureDeclaration{
		Name: "Refresh",
		Kind: ast.SubProcedure,
		NodeBase: ast.NodeBase{Span: source.Span{
			Start: source.Position{Offset: 1, Line: 1, Column: 2},
			End:   source.Position{Offset: 2, Line: 1, Column: 3},
		}},
	}
	unknown := &ast.ProcedureDeclaration{Name: "Refresh", Kind: ast.SubProcedure}
	if !procedureStaticLess(valid, unknown, 0, 0) {
		t.Fatal("valid source span must sort before an unknown source span")
	}
	if procedureStaticLess(unknown, valid, 0, 0) {
		t.Fatal("unknown source span must not sort before a valid source span")
	}
}

func TestProcedureStaticLessUsesRegistrationSequenceForIdenticalSyntheticDeclarations(t *testing.T) {
	makeSynthetic := func() *ast.ProcedureDeclaration {
		return &ast.ProcedureDeclaration{Name: "Generated", Kind: ast.SubProcedure}
	}
	first := makeSynthetic()
	second := makeSynthetic()
	if !procedureStaticLess(first, second, 17, 23) {
		t.Fatal("earlier registered synthetic declaration must sort first")
	}
	if procedureStaticLess(second, first, 23, 17) {
		t.Fatal("later registered synthetic declaration must not sort first")
	}
	if procedureStaticLess(first, second, 17, 17) || procedureStaticLess(second, first, 17, 17) {
		t.Fatal("equal registration sequences must remain equivalent")
	}
}

func TestProcedureStaticEnvironmentAssignsDistinctRegistrationSequences(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := &ast.ProcedureDeclaration{Name: "Generated", Kind: ast.SubProcedure}
	second := &ast.ProcedureDeclaration{Name: "Generated", Kind: ast.SubProcedure}

	if _, err := ctx.procedureStaticEnvironment(first, ctx.Variables, nil); err != nil {
		t.Fatalf("create first Static environment: %v", err)
	}
	if _, err := ctx.procedureStaticEnvironment(second, ctx.Variables, nil); err != nil {
		t.Fatalf("create second Static environment: %v", err)
	}
	firstSequence, firstOK := ctx.staticLocalSequence[first]
	secondSequence, secondOK := ctx.staticLocalSequence[second]
	if !firstOK || !secondOK || firstSequence == 0 || secondSequence <= firstSequence {
		t.Fatalf("registration sequences = (%d, %v), (%d, %v); want distinct increasing nonzero values",
			firstSequence, firstOK, secondSequence, secondOK)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if len(ctx.staticLocalSequence) != 0 {
		t.Fatalf("registration sequence entries after Close = %d, want 0", len(ctx.staticLocalSequence))
	}
}

// Source: internal/interpreter/context_lifecycle_test.go
func TestEvaluationContextCleanupPhaseGatesFollowDependencyOrder(t *testing.T) {
	phases := []cleanupPhase{
		cleanupPhaseClassTermination,
		cleanupPhaseCloneRollback,
		cleanupPhaseVariant,
		cleanupPhaseProcedureFrame,
		cleanupPhasePersistentLValue,
		cleanupPhaseEnvironment,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	for _, phase := range phases {
		if ctx.cleanupPhaseBlocked(phase) {
			t.Fatalf("empty context unexpectedly blocks cleanup phase %d", phase)
		}
	}

	cases := []struct {
		owner string
		first cleanupPhase
	}{
		{cleanupOwnerHostLease, cleanupPhaseClassTermination},
		{cleanupOwnerEnumerator, cleanupPhaseClassTermination},
		{cleanupOwnerTransaction, cleanupPhaseClassTermination},
		{cleanupOwnerCloneRollback, cleanupPhaseVariant},
		{cleanupOwnerVariant, cleanupPhaseProcedureFrame},
		{cleanupOwnerProcedureFrame, cleanupPhasePersistentLValue},
		{cleanupOwnerLValue, cleanupPhaseEnvironment},
		{cleanupOwnerEnvironmentLValue, cleanupPhaseEnvironment},
		{cleanupOwnerEnvironmentRetry, cleanupPhaseEnvironment},
	}
	for _, tc := range cases {
		t.Run(tc.owner, func(t *testing.T) {
			token, err := ctx.cleanupDependencies.Register(tc.owner)
			if err != nil {
				t.Fatal(err)
			}
			for _, phase := range phases {
				got := ctx.cleanupPhaseBlocked(phase)
				want := phase >= tc.first
				if got != want {
					t.Errorf("phase %d blocked=%v, want %v while owner %q is pending", phase, got, want, tc.owner)
				}
			}
			if !token.Complete() {
				t.Fatal("failed to complete phase prerequisite token")
			}
			for _, phase := range phases {
				if ctx.cleanupPhaseBlocked(phase) {
					t.Errorf("phase %d remains blocked after completing owner %q", phase, tc.owner)
				}
			}
		})
	}
	if !ctx.cleanupPhaseBlocked(cleanupPhase(255)) {
		t.Fatal("unknown cleanup phase must fail closed")
	}
}

func TestEvaluationContextCleanupPhaseBlockersExplainTransitiveDependencies(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	token, err := ctx.cleanupDependencies.Register(cleanupOwnerVariant)
	if err != nil {
		t.Fatal(err)
	}
	blockers := ctx.cleanupPhaseBlockers(cleanupPhaseEnvironment)
	found := false
	for _, blocker := range blockers {
		if blocker.Owner == cleanupOwnerVariant && blocker.Pending == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("environment blockers = %+v, want variant owner with one pending obligation", blockers)
	}
	if !ctx.cleanupPhaseBlocked(cleanupPhaseEnvironment) {
		t.Fatal("environment phase should be blocked by pending Variant cleanup")
	}
	if !token.Complete() {
		t.Fatal("complete Variant dependency token")
	}
	if got := ctx.cleanupPhaseBlockers(cleanupPhaseEnvironment); len(got) != 0 {
		t.Fatalf("environment blockers after completion = %+v, want none", got)
	}

	ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, trackedVariantCleanup{})
	blockers = ctx.cleanupPhaseBlockers(cleanupPhaseEnvironment)
	found = false
	for _, blocker := range blockers {
		if blocker.Owner == "queue:persistent-lvalue" && blocker.Pending == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("environment blockers = %+v, want persistent LValue queue diagnostic", blockers)
	}
}

func TestEvaluationContextCleanupDiagnosticsDoNotDoubleCountTrackedQueueEntries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.retainPendingHostLeaseCleanup(func() error { return nil })
	blockers := ctx.cleanupPhaseBlockers(cleanupPhaseClassTermination)
	if len(blockers) != 1 || blockers[0].Owner != cleanupOwnerHostLease || blockers[0].Pending != 1 {
		t.Fatalf("tracked Host lease blockers = %+v, want one owner blocker (not a duplicate queue count)", blockers)
	}

	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{cleanup: func() error { return nil }})
	blockers = ctx.cleanupPhaseBlockers(cleanupPhaseClassTermination)
	if len(blockers) != 2 {
		t.Fatalf("mixed tracked/legacy Host lease blockers = %+v, want two distinct sources", blockers)
	}
	if blockers[0].Owner != cleanupOwnerHostLease || blockers[0].Pending != 1 ||
		blockers[1].Owner != "queue:host-lease" || blockers[1].Pending != 1 {
		t.Fatalf("mixed blockers = %+v, want one tracked and one legacy obligation", blockers)
	}
}

func TestEvaluationContextCleanupPhaseStatusesAreOrderedSnapshots(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	token, err := ctx.cleanupDependencies.Register(cleanupOwnerProcedureFrame)
	if err != nil {
		t.Fatal(err)
	}
	statuses := ctx.cleanupPhaseStatuses()
	if len(statuses) != 6 {
		t.Fatalf("phase status count = %d, want 6", len(statuses))
	}
	for i, status := range statuses {
		if int(status.Phase) != i {
			t.Fatalf("status[%d].Phase = %d, want %d", i, status.Phase, i)
		}
		wantBlocked := status.Phase >= cleanupPhasePersistentLValue
		if status.Blocked != wantBlocked {
			t.Errorf("status[%d].Blocked = %v, want %v", i, status.Blocked, wantBlocked)
		}
	}
	if len(statuses[4].Blockers) == 0 || statuses[4].Blockers[0].Owner != cleanupOwnerProcedureFrame {
		t.Fatalf("PersistentLValue blockers = %+v, want ProcedureFrame owner", statuses[4].Blockers)
	}
	statuses[4].Blockers[0].Owner = "mutated"
	if got := ctx.cleanupPhaseBlockers(cleanupPhasePersistentLValue); len(got) == 0 || got[0].Owner != cleanupOwnerProcedureFrame {
		t.Fatalf("mutating status snapshot changed live diagnostics: %+v", got)
	}
	if !token.Complete() {
		t.Fatal("complete ProcedureFrame token")
	}
	for _, status := range ctx.cleanupPhaseStatuses() {
		if status.Blocked {
			t.Errorf("phase %d remains blocked after token completion", status.Phase)
		}
	}
}

func TestEvaluationContextAggregatesHostByRefRecoveryQueues(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	first := &classInstance{}
	second := &classInstance{}
	ctx.registerClassInstance(first)
	ctx.registerClassInstance(second)
	first.pendingByRefRecovery = []*hostByRefRecovery{
		{status: HostByRefCompensationPending, failureKind: HostByRefCompensationFailureAcquireError, recoveryLease: &recoveryLeaseHostByRefReference{retryableHostByRefReference: &retryableHostByRefReference{}}},
		{status: HostByRefCompensationFailed, failureKind: HostByRefCompensationFailureReleaseError, restoreCompleted: true, recoveryLease: &recoveryLeaseHostByRefReference{retryableHostByRefReference: &retryableHostByRefReference{}}, recoveryLeaseRelease: func() error { return nil }},
	}
	second.pendingByRefRecovery = []*hostByRefRecovery{{status: HostByRefCompensationFailed, failureKind: HostByRefCompensationFailureWriteError}}
	stats := ctx.HostByRefRecoveryStats()
	want := HostByRefContextRecoveryStats{
		RegisteredInstances: 2, InstancesWithPendingRecovery: 2,
		Queue: HostByRefCompensationQueueStats{Total: 3, Pending: 1, Failed: 2, RecoveryLeaseSupported: 2, RecoveryLeaseHeld: 1, RestoreCompleted: 1, AcquireErrors: 1, WriteErrors: 1, ReleaseErrors: 1},
	}
	if stats != want { t.Fatalf("context recovery stats = %+v, want %+v", stats, want) }
	ctx.unregisterClassInstance(first)
	stats = ctx.HostByRefRecoveryStats()
	if stats.RegisteredInstances != 1 || stats.Queue.Total != 1 || stats.Queue.WriteErrors != 1 { t.Fatalf("after unregister stats = %+v, want only second instance", stats) }
}

func TestEvaluationContextDefersClassTerminationUntilHostLeaseCleanupSucceeds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := NewEnvironment()
	ctx.rootVariables = root
	ctx.Variables = root
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "LeaseOrderingProbe"}},
		fields: NewEnvironment(),
		initialized: false,
	}
	ctx.registerClassInstance(instance)
	leaseAttempts := 0
	ctx.retainPendingHostLeaseCleanup(func() error {
		leaseAttempts++
		if leaseAttempts == 1 { return errors.New("transient Host lease release failure") }
		return nil
	})
	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should retain the failed Host lease")
	} else {
		if !errors.Is(err, ErrHostCleanupPending) {
			t.Fatalf("Close error = %v, want ErrHostCleanupPending", err)
		}
		if !strings.Contains(err.Error(), cleanupOwnerHostLease) {
			t.Fatalf("Close error = %v, want Host lease blocker detail", err)
		}
	}
	if instance.disposed || instance.fields == nil { t.Fatal("class teardown ran before Host lease cleanup succeeded") }
	if ctx.closed || len(ctx.classInstances) != 1 { t.Fatal("context discarded the class instance after Host lease failure") }
	if err := ctx.Close(); err != nil { t.Fatalf("retry Close: %v", err) }
	if leaseAttempts != 2 || !ctx.closed || !instance.disposed { t.Fatalf("retry state: attempts=%d closed=%v disposed=%v", leaseAttempts, ctx.closed, instance.disposed) }
}

func TestEvaluationContextRetainsDependentEnvironmentsWhileClassRecoveryIsPending(t *testing.T) {
	state := &environmentOwnedObjectState{}
	root := newCleanupTestEnvironment(t, state)
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = root
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{module: &ast.Module{Name: "RecoveryDependentProbe"}},
		fields: NewEnvironment(),
		staticLocals: make(map[string]*Environment),
		pendingByRefRecovery: []*hostByRefRecovery{{}},
	}
	ctx.registerClassInstance(instance)
	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassInstanceByRefRecoveryPending) {
		t.Fatalf("Close error = %v, want pending ByRef recovery", closeErr)
	}
	if !errors.Is(closeErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("Close error = %v, want ErrClassInstanceCleanupPending", closeErr)
	}
	if ctx.closed || instance.disposed { t.Fatal("context or instance was marked disposed with pending recovery") }
	if instance.fields == nil { t.Fatal("class field environment was discarded while recovery remained pending") }
	if state.releases != 0 { t.Fatalf("dependent project references released = %d, want 0", state.releases) }
	if _, err := root.findVariable("item"); err != nil { t.Fatalf("project environment was closed despite pending instance: %v", err) }

	// Model successful completion of the retained compensation. The next Close
	// must dispose the instance first, then release its dependent project state.
	instance.byRefRecoveryMu.Lock()
	instance.pendingByRefRecovery = nil
	instance.byRefRecoveryMu.Unlock()
	if err := ctx.Close(); err != nil { t.Fatalf("Close retry: %v", err) }
	if !ctx.closed || !instance.disposed { t.Fatal("context retry did not finish class and context disposal") }
	if state.releases != 1 { t.Fatalf("project references released = %d, want 1", state.releases) }
}

func TestEvaluationContextCloseRetainsContextForOrphanedCleanupDependency(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	token, err := ctx.cleanupDependencies.Register("test:orphaned-cleanup")
	if err != nil {
		t.Fatalf("register cleanup dependency: %v", err)
	}

	err = ctx.Close()
	if !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("Close error = %v, want ErrHostCleanupPending", err)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context state after blocked Close: closed=%v closing=%v, want false/true", ctx.closed, ctx.closing)
	}
	if got := ctx.cleanupDependencies.PendingFor("test:orphaned-cleanup"); got != 1 {
		t.Fatalf("orphaned dependency count = %d, want 1", got)
	}

	if !token.Complete() {
		t.Fatal("failed to complete orphaned cleanup dependency")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close retry after dependency completion: %v", err)
	}
	if !ctx.closed {
		t.Fatal("context did not close after the final dependency completed")
	}
}

func TestEvaluationContextCloseReleasesOwnedEnvironmentsOnce(t *testing.T) {
	state := &environmentOwnedObjectState{}
	root := newCleanupTestEnvironment(t, state)
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("moduleItem", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	moduleStatic := NewChildEnvironment(moduleVariables)
	if err := moduleStatic.Declare("staticItem", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{Name: "Worker"}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = moduleVariables
	ctx.modules["probe"] = &moduleRuntime{
		module: &ast.Module{Name: "Probe"},
		variables: moduleVariables,
		staticLocals: map[string]*Environment{"worker": moduleStatic},
	}
	ctx.staticLocals[procedure] = NewChildEnvironment(root)

	// Add a fourth owned reference to the context-level Static environment.
	contextStatic := ctx.staticLocals[procedure]
	if err := contextStatic.Declare("contextStatic", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if state.releases != 4 {
		t.Fatalf("released COM references = %d, want 4", state.releases)
	}
	if !ctx.closed || ctx.closing {
		t.Fatal("context did not reach the closed state")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("repeated Close: %v", err)
	}
	if state.releases != 4 {
		t.Fatalf("repeated Close released references again: %d", state.releases)
	}
	if _, err := ctx.Evaluate(nil); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("Evaluate after Close error = %v, want ErrEvaluationContextClosed", err)
	}
}

func TestEvaluationContextCloseReportsChildEnvironmentBlockingParent(t *testing.T) {
	root := NewEnvironment()
	state := &environmentOwnedObjectState{failNext: 1}
	child := NewChildEnvironment(root)
	if err := child.Declare("moduleItem", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = child
	ctx.modules["probe"] = &moduleRuntime{
		module: &ast.Module{Name: "Probe"},
		variables: child,
	}

	err := ctx.Close()
	if err == nil {
		t.Fatal("first Close should retain the failed child Environment")
	}
	if !strings.Contains(err.Error(), "module Probe variables") {
		t.Fatalf("Close error = %v, want failed child Environment label", err)
	}
	if !strings.Contains(err.Error(), "retained parent Environment scopes") {
		t.Fatalf("Close error = %v, want parent-retention diagnostic", err)
	}
	if !strings.Contains(err.Error(), "module Probe variables") {
		t.Fatalf("Close error = %v, want child dependency in parent diagnostic", err)
	}
	if root.closed || child.closeComplete.Load() || ctx.closed {
		t.Fatalf("first Close released a dependent scope: root=%v child=%v context=%v", root.closed, child.closeComplete.Load(), ctx.closed)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !root.closed || !child.closeComplete.Load() || !ctx.closed {
		t.Fatalf("retry did not close all scopes: root=%v child=%v context=%v", root.closed, child.closeComplete.Load(), ctx.closed)
	}
	if state.releases != 1 {
		t.Fatalf("child owned references released = %d, want exactly once", state.releases)
	}
}

func TestEnvironmentParentWaitsForChildCleanupCompletion(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	parent := NewEnvironment()
	child := NewChildEnvironment(parent)
	if err := child.Declare("owned", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}

	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close before child cleanup = %v, want ErrEnvironmentCleanupPending", err)
	}
	if parent.closed {
		t.Fatal("parent became closed while its child was still active")
	}

	if err := child.Close(); err == nil {
		t.Fatal("first child Close should report the injected Release failure")
	}
	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close while child retry is pending = %v, want ErrEnvironmentCleanupPending", err)
	}
	if parent.closed {
		t.Fatal("parent closed while child cleanup retry remained pending")
	}

	if err := child.Close(); err != nil {
		t.Fatalf("child Close retry: %v", err)
	}
	if !child.closeComplete.Load() {
		t.Fatal("successful child Close did not publish completion")
	}
	parent.childrenMu.Lock()
	remainingChildren := len(parent.children)
	parent.childrenMu.Unlock()
	if remainingChildren != 0 {
		t.Fatalf("parent retained %d completed child edges, want 0", remainingChildren)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("parent Close after child completion: %v", err)
	}
	if !parent.closed || state.releases != 1 {
		t.Fatalf("parent closed=%v, child releases=%d; want true and 1", parent.closed, state.releases)
	}
}

func TestEnvironmentDependencyEdgesCoverNestedAndSiblingScopes(t *testing.T) {
	root := NewEnvironment()
	firstChild := NewChildEnvironment(root)
	secondChild := NewChildEnvironment(root)
	grandchild := NewChildEnvironment(firstChild)

	if err := firstChild.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first child Close before grandchild = %v, want ErrEnvironmentCleanupPending", err)
	}
	if err := root.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("root Close with descendants pending = %v, want ErrEnvironmentCleanupPending", err)
	}

	if err := secondChild.Close(); err != nil {
		t.Fatalf("independent sibling Close: %v", err)
	}
	if secondChild.closeComplete.Load() == false {
		t.Fatal("independent sibling did not complete")
	}
	if err := grandchild.Close(); err != nil {
		t.Fatalf("grandchild Close: %v", err)
	}
	if err := firstChild.Close(); err != nil {
		t.Fatalf("first child Close after grandchild: %v", err)
	}
	if err := root.Close(); err != nil {
		t.Fatalf("root Close after all descendants: %v", err)
	}
	if !root.closeComplete.Load() {
		t.Fatal("root did not publish completed teardown")
	}
}

func TestNewChildEnvironmentCheckedReportsExpiredParent(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Close(); err != nil {
		t.Fatalf("close parent: %v", err)
	}
	if child, err := NewChildEnvironmentChecked(parent); child != nil || !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("checked child creation = (%v, %v), want (nil, ErrEnvironmentParentClosed)", child, err)
	}

	legacy := NewChildEnvironment(parent)
	if legacy == nil || legacy.parent != nil {
		t.Fatal("legacy constructor should return an expired, detached child")
	}
	if err := legacy.Declare("plain", runtime.Empty(), false); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("legacy Declare = %v, want ErrEnvironmentParentClosed", err)
	}
	if err := legacy.DeclareTyped("typed", runtime.Empty(), runtime.EmptyKind, false); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("legacy DeclareTyped = %v, want ErrEnvironmentParentClosed", err)
	}
	if err := legacy.DeclareUserDefinedType("record", runtime.Empty(), "Record", "project:Record", false); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("legacy DeclareUserDefinedType = %v, want ErrEnvironmentParentClosed", err)
	}
}

func TestEnvironmentChildCreationRacesWithParentClose(t *testing.T) {
	for i := 0; i < 64; i++ {
		parent := NewEnvironment()
		start := make(chan struct{})
		var child *Environment
		var closeErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			child = NewChildEnvironment(parent)
		}()
		go func() {
			defer wg.Done()
			<-start
			closeErr = parent.Close()
		}()
		close(start)
		wg.Wait()

		if child == nil {
			t.Fatal("concurrent child creation returned nil")
		}
		if child.parentErr != nil {
			if child.parent != nil {
				t.Fatal("rejected child retained a stale parent pointer")
			}
			if !errors.Is(child.parentErr, ErrEnvironmentParentClosed) {
				t.Fatalf("child parent error = %v, want ErrEnvironmentParentClosed", child.parentErr)
			}
			if closeErr != nil {
				t.Fatalf("parent Close with rejected child = %v, want nil", closeErr)
			}
			if err := child.Declare("x", runtime.Empty(), false); !errors.Is(err, ErrEnvironmentParentClosed) {
				t.Fatalf("Declare on child of closed parent = %v, want ErrEnvironmentParentClosed", err)
			}
			continue
		}

		if child.parent != parent {
			t.Fatal("accepted child lost its parent link")
		}
		if !errors.Is(closeErr, ErrEnvironmentCleanupPending) {
			t.Fatalf("parent Close after child registration = %v, want ErrEnvironmentCleanupPending", closeErr)
		}
		if err := child.Close(); err != nil {
			t.Fatalf("close registered child: %v", err)
		}
		if err := parent.Close(); err != nil {
			t.Fatalf("retry parent Close: %v", err)
		}
	}
}

func TestEvaluationContextCloseRetriesFailedEnvironmentRelease(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	root := NewEnvironment()
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("item", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = moduleVariables
	ctx.modules["probe"] = &moduleRuntime{
		module: &ast.Module{Name: "Probe"},
		variables: moduleVariables,
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("expected first Close to report COM Release failure")
	}
	if ctx.closed || !ctx.closing {
		t.Fatal("context should remain sealed but incomplete after cleanup failure")
	}
	if ctx.modules["probe"].variables != moduleVariables {
		t.Fatal("failed module environment was discarded")
	}
	moduleToken := moduleVariables.contextCleanupToken
	if moduleToken == nil {
		t.Fatal("failed module Environment did not retain its lifecycle token")
	}
	if moduleToken.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("failed module Environment owner=%q, want %q", moduleToken.Owner(), cleanupOwnerEnvironmentRetry)
	}
	if ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry) != 1 {
		t.Fatalf("pending Environment retry tokens=%d, want 1", ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry))
	}
	if root.closed {
		t.Fatal("project root closed while module Environment cleanup remained pending")
	}
	if _, err := ctx.Evaluate(nil); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("Evaluate during retryable teardown error = %v, want ErrEvaluationContextClosed", err)
	}

	moduleRuntime := ctx.modules["probe"]
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !ctx.closed {
		t.Fatal("retry did not complete context teardown")
	}
	// A successful Close drops the whole module registry, so the released
	// environment may be unreachable through the map at all.
	if current := ctx.modules["probe"]; current != nil && current.variables != nil {
		t.Fatal("retry retained the successfully closed module environment")
	}
	if moduleRuntime != nil && moduleRuntime.variables != nil {
		t.Fatal("retry retained the successfully closed module environment")
	}
	if state.releases != 1 {
		t.Fatalf("successful COM Release count = %d, want 1", state.releases)
	}
	if ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("cleanup dependencies after module retry=%d, want 0", ctx.cleanupDependencies.Pending())
	}
	if moduleVariables.contextCleanupToken != nil {
		t.Fatal("successfully closed module Environment retained its lifecycle token")
	}
}

func TestEvaluationContextCloseRejectsActiveExecution(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.executeDepth = 1
	if err := ctx.Close(); !errors.Is(err, ErrResetDuringExecution) {
		t.Fatalf("Close during execution error = %v, want ErrResetDuringExecution", err)
	}
	if ctx.closing || ctx.closed {
		t.Fatal("Close changed lifecycle state while execution was active")
	}
}

func TestEvaluationContextCloseTerminatesTrackedClassInstancesOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	var constructionDuringTerminateErr error
	if err := ctx.RegisterBuiltinFunction("MarkTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		_, constructionDuringTerminateErr = ctx.Evaluate(parseExpressionForContext("New TrackedChild"))
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{Name: "TrackedChild", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	classModule := &ast.Module{
		Name: "TrackedLifecycle",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkTermination()"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New TrackedLifecycle"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	if len(ctx.classInstances) != 1 || ctx.classInstances[0] != instance {
		t.Fatal("constructed class instance was not registered with its owner context")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate calls = %d, want 1", terminationCalls)
	}
	if !errors.Is(constructionDuringTerminateErr, ErrEvaluationContextClosed) {
		t.Fatalf("class construction during teardown error = %v, want ErrEvaluationContextClosed", constructionDuringTerminateErr)
	}
	if !instance.disposed || len(ctx.classInstances) != 0 {
		t.Fatal("context Close did not dispose and unregister the class instance")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("repeated Close: %v", err)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate repeated after Close: %d calls", terminationCalls)
	}
}

func TestClassTerminateIsNotRepeatedWhenEnvironmentCleanupRetries(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("MarkTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "RetryTrackedLifecycle",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "item", Type: &ast.TypeReference{Name: "Object"},
			}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("MarkTermination()")},
		},
	}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New RetryTrackedLifecycle"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	state := &environmentOwnedObjectState{failNext: 1}
	if err := instance.fields.Declare("owned", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("expected injected COM Release failure")
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate calls after failed cleanup = %d, want 1", terminationCalls)
	}
	if instance.disposed || len(ctx.classInstances) != 1 {
		t.Fatal("failed instance cleanup was not retained for retry")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate repeated during retry: %d calls", terminationCalls)
	}
	if !instance.disposed || len(ctx.classInstances) != 0 || state.releases != 1 {
		t.Fatal("retry did not finish class instance cleanup")
	}
}

func TestExplicitReleaseUnregistersClassInstanceFromOwnerContext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "ExplicitReleaseTracked", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ExplicitReleaseTracked"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	if len(ctx.classInstances) != 1 {
		t.Fatalf("registered instances = %d, want 1", len(ctx.classInstances))
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("ReleaseObject: %v", err)
	}
	if !instance.disposed || len(ctx.classInstances) != 0 {
		t.Fatal("explicit ReleaseObject did not unregister the disposed instance")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after explicit release: %v", err)
	}
}

func TestContextCloseDoesNotDisposeAnotherContextsClassInstances(t *testing.T) {
	first := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	second := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, ctx := range []*EvaluationContext{first, second} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: "ContextIsolatedClass", Kind: ast.ClassModule}); err != nil {
			t.Fatal(err)
		}
	}
	value, err := second.Evaluate(parseExpressionForContext("New ContextIsolatedClass"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	if err := first.ReleaseObject(value); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("foreign ReleaseObject error = %v, want ErrUnsupportedArgument", err)
	}
	if instance.disposed || len(second.classInstances) != 1 {
		t.Fatal("foreign context was able to dispose the instance")
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close first context: %v", err)
	}
	if instance.disposed || len(second.classInstances) != 1 {
		t.Fatal("closing one context disposed an instance owned by another context")
	}
	if err := second.ReleaseObject(value); err != nil {
		t.Fatalf("release second context instance: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatalf("close second context: %v", err)
	}
}

func TestContextCloseUsesStableSnapshotWhenTerminationReleasesPeer(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var firstValue runtime.Variant
	releasingPeer := false
	terminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("TerminateAndReleasePeer", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		if firstValue.Kind() == runtime.ObjectKind && !releasingPeer {
			releasingPeer = true
			if err := ctx.ReleaseObject(firstValue); err != nil {
				return runtime.Empty(), err
			}
		}
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "PeerReleaseLifecycle",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("TerminateAndReleasePeer()")},
		},
	}); err != nil {
		t.Fatal(err)
	}
	firstValue, err := ctx.Evaluate(parseExpressionForContext("New PeerReleaseLifecycle"))
	if err != nil {
		t.Fatal(err)
	}
	secondValue, err := ctx.Evaluate(parseExpressionForContext("New PeerReleaseLifecycle"))
	if err != nil {
		t.Fatal(err)
	}
	firstObject, _ := firstValue.Object()
	secondObject, _ := secondValue.Object()
	first := firstObject.(*classInstance)
	second := secondObject.(*classInstance)

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !first.disposed || !second.disposed || len(ctx.classInstances) != 0 {
		t.Fatal("peer release during Class_Terminate caused an instance to be skipped")
	}
	if terminationCalls != 2 {
		t.Fatalf("Class_Terminate calls = %d, want 2", terminationCalls)
	}
}

func TestClassInstanceObjectReferencesDisposeAfterLastOwnedLease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("MarkReferenceTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ReferenceCountedClass",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("MarkReferenceTermination()")},
		},
	}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ReferenceCountedClass"))
	if err != nil {
		t.Fatal(err)
	}
	object, _ := value.Object()
	instance := object.(*classInstance)

	first, err := runtime.CloneOwnedObjectReferences(value)
	if err != nil { t.Fatal(err) }
	second, err := runtime.CloneOwnedObjectReferences(value)
	if err != nil {
		_ = runtime.CloseOwnedObjectReferences(first)
		t.Fatal(err)
	}
	if instance.references != 2 {
		t.Fatalf("owned reference count = %d, want 2", instance.references)
	}
	if err := runtime.CloseOwnedObjectReferences(first); err != nil { t.Fatal(err) }
	if instance.references != 1 || instance.disposed || terminationCalls != 0 {
		t.Fatal("releasing one of two references disposed the shared object")
	}
	if err := runtime.CloseOwnedObjectReferences(second); err != nil { t.Fatal(err) }
	if !instance.disposed || instance.references != 0 || terminationCalls != 1 {
		t.Fatalf("last release: disposed=%v refs=%d termination calls=%d", instance.disposed, instance.references, terminationCalls)
	}
	if err := runtime.CloseOwnedObjectReferences(second); err != nil {
		t.Fatalf("idempotent lease close: %v", err)
	}
	if terminationCalls != 1 { t.Fatalf("Class_Terminate calls = %d, want 1", terminationCalls) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}

func TestClassInstanceReferenceLeaseRetriesFailedFinalDisposal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("MarkReferenceRetryTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		return runtime.Empty(), nil
	}); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ReferenceRetryClass",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("MarkReferenceRetryTermination()")},
		},
	}); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New ReferenceRetryClass"))
	if err != nil { t.Fatal(err) }
	object, _ := value.Object()
	instance := object.(*classInstance)
	state := &environmentOwnedObjectState{failNext: 1}
	if err := instance.fields.Declare("owned", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil { t.Fatal(err) }
	owned, err := runtime.CloneOwnedObjectReferences(value)
	if err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(owned); err == nil {
		t.Fatal("expected injected final-disposal failure")
	}
	if instance.references != 0 || instance.disposed || terminationCalls != 1 {
		t.Fatalf("failed disposal state: refs=%d disposed=%v terminate=%d", instance.references, instance.disposed, terminationCalls)
	}
	if err := runtime.CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry same lease: %v", err)
	}
	if !instance.disposed || state.releases != 1 || terminationCalls != 1 {
		t.Fatal("lease retry did not finish disposal exactly once")
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}
func TestNestedArrayObjectLeaseReleasesClassInstanceReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "ArrayLeaseClass", Kind: ast.ClassModule}); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New ArrayLeaseClass"))
	if err != nil { t.Fatal(err) }
	object, _ := value.Object()
	instance := object.(*classInstance)
	array := runtime.Array([]runtime.Variant{value})
	ownedArray, err := runtime.CloneOwnedObjectReferences(array)
	if err != nil { t.Fatal(err) }
	defaultArray := runtime.UnallocatedArrayWithDefault(value)
	ownedDefaultArray, err := runtime.CloneOwnedObjectReferences(defaultArray)
	if err != nil {
		_ = runtime.CloseOwnedObjectReferences(ownedArray)
		t.Fatal(err)
	}
	if instance.references != 2 { t.Fatalf("nested owned refs = %d, want 2", instance.references) }
	if err := runtime.CloseOwnedObjectReferences(ownedArray); err != nil { t.Fatal(err) }
	if instance.references != 1 || instance.disposed { t.Fatal("closing an array element released the default-value lease") }
	if err := runtime.CloseOwnedObjectReferences(ownedDefaultArray); err != nil { t.Fatal(err) }
	if instance.references != 0 || !instance.disposed { t.Fatal("closing an owned array default did not release its nested class instance lease") }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}
func TestContextCloseReleasesSelfReferenceWithoutReentrantDeadlock(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("MarkSelfReferenceTermination", func([]runtime.Variant) (runtime.Variant, error) { terminationCalls++; return runtime.Empty(), nil }); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(&ast.Module{Name: "SelfReferencingClass", Kind: ast.ClassModule, Declarations: []ast.Declaration{
		&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("MarkSelfReferenceTermination()")},
	}}); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New SelfReferencingClass"))
	if err != nil { t.Fatal(err) }
	object, _ := value.Object()
	instance := object.(*classInstance)
	if err := instance.fields.Declare("selfReference", runtime.ObjectValue(instance), false); err != nil { t.Fatal(err) }
	if instance.references != 1 { t.Fatalf("self reference count = %d, want 1", instance.references) }
	if err := ctx.Close(); err != nil { t.Fatalf("Close: %v", err) }
	if !instance.disposed || instance.references != 0 || terminationCalls != 1 { t.Fatalf("self-reference cleanup: disposed=%v refs=%d terminate=%d", instance.disposed, instance.references, terminationCalls) }
}

func TestEnvironmentReplacementRetainsSameClassObjectBeforeReleasingOldSlot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "SameIdentityAssignmentClass", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New SameIdentityAssignmentClass"))
	if err != nil { t.Fatal(err) }
	object, _ := value.Object()
	instance := object.(*classInstance)
	env := NewEnvironment()
	if err := env.Declare("first", value, false); err != nil { t.Fatal(err) }
	if err := env.Declare("second", value, false); err != nil { t.Fatal(err) }
	if instance.references != 2 { t.Fatalf("initial references = %d, want 2", instance.references) }

	// Replacing one slot with the exact same object must retain the incoming
	// reference before releasing the previous slot's reference.
	if err := env.Assign("first", value, ast.SetAssignment); err != nil { t.Fatal(err) }
	if instance.references != 2 || instance.disposed {
		t.Fatalf("same-identity replacement: refs=%d disposed=%v", instance.references, instance.disposed)
	}
	if err := env.Assign("second", runtime.Nothing(), ast.SetAssignment); err != nil { t.Fatal(err) }
	if instance.references != 1 || instance.disposed {
		t.Fatalf("Set Nothing: refs=%d disposed=%v", instance.references, instance.disposed)
	}
	if err := env.Close(); err != nil { t.Fatal(err) }
	if instance.references != 0 || !instance.disposed {
		t.Fatalf("scope close: refs=%d disposed=%v", instance.references, instance.disposed)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}

func TestArrayElementReplacementTransfersClassObjectLeases(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"ArrayOldClass", "ArrayNewClass"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil { t.Fatal(err) }
	}
	oldValue, err := ctx.Evaluate(parseExpressionForContext("New ArrayOldClass"))
	if err != nil { t.Fatal(err) }
	newValue, err := ctx.Evaluate(parseExpressionForContext("New ArrayNewClass"))
	if err != nil { t.Fatal(err) }
	oldObject, _ := oldValue.Object()
	newObject, _ := newValue.Object()
	oldInstance := oldObject.(*classInstance)
	newInstance := newObject.(*classInstance)

	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, oldValue)
	if err != nil { t.Fatal(err) }
	ownedArray, err := runtime.CloneOwnedObjectReferences(array)
	if err != nil { t.Fatal(err) }
	if oldInstance.references != 2 { t.Fatalf("old object references before replacement = %d, want 2 (element and default)", oldInstance.references) }

	if err := ownedArray.SetArrayAt([]int64{0}, newValue); err != nil { t.Fatal(err) }
	if oldInstance.references != 1 || oldInstance.disposed {
		t.Fatalf("old object after element replacement: refs=%d disposed=%v", oldInstance.references, oldInstance.disposed)
	}
	if newInstance.references != 1 || newInstance.disposed {
		t.Fatalf("new object after element replacement: refs=%d disposed=%v", newInstance.references, newInstance.disposed)
	}
	if err := runtime.CloseOwnedObjectReferences(ownedArray); err != nil { t.Fatal(err) }
	if oldInstance.references != 0 || !oldInstance.disposed { t.Fatal("array close did not release old array default lease") }
	if newInstance.references != 0 || !newInstance.disposed { t.Fatal("array close did not release replacement element lease") }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}

func TestReDimPreserveRetainsClassObjectReferencesIndependently(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "ReDimLeaseClass", Kind: ast.ClassModule}); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New ReDimLeaseClass"))
	if err != nil { t.Fatal(err) }
	object, _ := value.Object()
	instance := object.(*classInstance)
	source, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, value)
	if err != nil { t.Fatal(err) }
	ownedSource, err := runtime.CloneOwnedObjectReferences(source)
	if err != nil { t.Fatal(err) }
	if instance.references != 2 { t.Fatalf("source references = %d, want 2 (default and element)", instance.references) }

	grown, err := ownedSource.ReDim([]runtime.ArrayBound{{Lower: 0, Upper: 2}}, true)
	if err != nil { t.Fatal(err) }
	if instance.references != 4 { t.Fatalf("after ReDim Preserve growth references = %d, want 6", instance.references) }
	if err := runtime.CloseOwnedObjectReferences(ownedSource); err != nil { t.Fatal(err) }
	if instance.references != 4 || instance.disposed {
		t.Fatalf("closing source array affected preserved result: refs=%d disposed=%v", instance.references, instance.disposed)
	}

	shrunk, err := grown.ReDim([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, true)
	if err != nil { t.Fatal(err) }
	if instance.references != 6 { t.Fatalf("after ReDim Preserve shrink references = %d, want 6", instance.references) }
	if err := runtime.CloseOwnedObjectReferences(grown); err != nil { t.Fatal(err) }
	if instance.references != 2 || instance.disposed {
		t.Fatalf("closing grown array affected shrunk result: refs=%d disposed=%v", instance.references, instance.disposed)
	}
	if err := runtime.CloseOwnedObjectReferences(shrunk); err != nil { t.Fatal(err) }
	if instance.references != 0 || !instance.disposed {
		t.Fatalf("closing final preserved array: refs=%d disposed=%v", instance.references, instance.disposed)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}

func TestCloseOwnedObjectReferencesDoesNotCloseBorrowedHostObject(t *testing.T) {
	state := &environmentOwnedObjectState{}
	value := runtime.ObjectValue(&environmentOwnedObject{state: state})
	if err := runtime.CloseOwnedObjectReferences(value); err != nil { t.Fatal(err) }
	if state.releases != 0 {
		t.Fatalf("closing a borrowed Variant released host object %d times", state.releases)
	}
}

func TestTemporaryByRefPropertyArgumentReleasesAssignedObject(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{Name: "TemporaryArgumentReceiver", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{Name: "TemporaryArgumentPayload", Kind: ast.ClassModule}); err != nil {
		t.Fatal(err)
	}
	receiverValue, err := ctx.Evaluate(parseExpressionForContext("New TemporaryArgumentReceiver"))
	if err != nil { t.Fatal(err) }
	receiverObject, _ := receiverValue.Object()
	receiver := receiverObject.(*classInstance)
	payloadValue, err := ctx.Evaluate(parseExpressionForContext("New TemporaryArgumentPayload"))
	if err != nil { t.Fatal(err) }
	payloadObject, _ := payloadValue.Object()
	payload := payloadObject.(*classInstance)

	argument, err := receiver.hostMemberArgument(&ast.Parameter{Name: "value", Passing: ast.ByRef}, payloadValue)
	if err != nil { t.Fatal(err) }
	if argument.cell == nil || !argument.cell.temporary {
		t.Fatal("host ByRef argument did not receive a marked temporary cell")
	}
	if err := argument.cell.assignValue(payloadValue, ast.SetAssignment); err != nil { t.Fatal(err) }
	if payload.references != 1 {
		t.Fatalf("temporary ByRef cell retained payload %d times, want 1", payload.references)
	}
	if err := receiver.cleanupTemporaryArgumentCells([]procedureArgument{argument}); err != nil {
		t.Fatal(err)
	}
	if payload.references != 0 || !payload.disposed {
		t.Fatalf("temporary ByRef cleanup left payload refs=%d disposed=%v", payload.references, payload.disposed)
	}
	if len(receiver.pendingArgumentCells) != 0 {
		t.Fatalf("successful cleanup retained %d pending temporary cells", len(receiver.pendingArgumentCells))
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}

func TestTemporaryByRefArgumentCleanupRetriesFailedFinalRelease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("FailTemporaryArgumentTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		if terminationCalls == 1 { return runtime.Empty(), errors.New("temporary termination failure") }
		return runtime.Empty(), nil
	}); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(&ast.Module{Name: "TemporaryRetryReceiver", Kind: ast.ClassModule}); err != nil { t.Fatal(err) }
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "TemporaryRetryPayload",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("FailTemporaryArgumentTermination()")},
		},
	}); err != nil { t.Fatal(err) }
	receiverValue, err := ctx.Evaluate(parseExpressionForContext("New TemporaryRetryReceiver"))
	if err != nil { t.Fatal(err) }
	receiverObject, _ := receiverValue.Object()
	receiver := receiverObject.(*classInstance)
	payloadValue, err := ctx.Evaluate(parseExpressionForContext("New TemporaryRetryPayload"))
	if err != nil { t.Fatal(err) }
	payloadObject, _ := payloadValue.Object()
	payload := payloadObject.(*classInstance)
	argument, err := receiver.hostMemberArgument(&ast.Parameter{Name: "value", Passing: ast.ByRef}, payloadValue)
	if err != nil { t.Fatal(err) }
	if err := argument.cell.assignValue(payloadValue, ast.SetAssignment); err != nil { t.Fatal(err) }

	if err := receiver.cleanupTemporaryArgumentCells([]procedureArgument{argument}); err == nil {
		t.Fatal("expected first final release to report Class_Terminate failure")
	}
	if len(receiver.pendingArgumentCells) != 1 {
		t.Fatalf("pending temporary cells = %d, want 1", len(receiver.pendingArgumentCells))
	}
	if err := receiver.retryTemporaryArgumentCleanup(); err != nil { t.Fatal(err) }
	if len(receiver.pendingArgumentCells) != 0 {
		t.Fatalf("pending temporary cells after retry = %d, want 0", len(receiver.pendingArgumentCells))
	}
	if payload.references != 0 || !payload.disposed || terminationCalls != 1 {
		t.Fatalf("retry state: refs=%d disposed=%v termination calls=%d", payload.references, payload.disposed, terminationCalls)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}

func TestEvaluationContextCloseRejectsReentrantCloseFromHostLeaseCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var nestedErr error
	calls := 0
	ctx.retainPendingHostLeaseCleanup(func() error {
		calls++
		nestedErr = ctx.Close()
		return nil
	})

	if err := ctx.Close(); err != nil {
		t.Fatalf("outer Context.Close: %v", err)
	}
	if !errors.Is(nestedErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("nested Context.Close error = %v, want ErrEvaluationContextCloseReentrant", nestedErr)
	}
	if calls != 1 {
		t.Fatalf("lease cleanup callback calls = %d, want 1", calls)
	}
	if !ctx.closed || ctx.closeActive.Load() {
		t.Fatalf("context lifecycle after Close: closed=%v closeActive=%v, want true/false", ctx.closed, ctx.closeActive.Load())
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("subsequent idempotent Close: %v", err)
	}
	if calls != 1 {
		t.Fatalf("lease cleanup callback repeated after Close: calls=%d, want 1", calls)
	}
}

func TestEvaluationContextConcurrentCloseRejectsSecondTeardownPass(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	entered := make(chan struct{})
	release := make(chan struct{})
	result := make(chan error, 1)
	var calls int
	ctx.retainPendingHostLeaseCleanup(func() error {
		calls++
		close(entered)
		<-release
		return nil
	})

	go func() {
		result <- ctx.Close()
	}()
	<-entered

	secondErr := ctx.Close()
	close(release)
	if err := <-result; err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if !errors.Is(secondErr, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("concurrent Close error = %v, want ErrEvaluationContextCloseReentrant", secondErr)
	}
	if calls != 1 {
		t.Fatalf("cleanup callback calls = %d, want 1", calls)
	}
	if !ctx.closed || ctx.closeActive.Load() {
		t.Fatalf("context after concurrent Close: closed=%v closeActive=%v, want true/false", ctx.closed, ctx.closeActive.Load())
	}
}

func TestEvaluationContextRetainsRejectedTransactionCleanupUntilCloseRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	attempts := 0
	cleanupErr := errors.New("transient transaction Close failure")
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		attempts++
		if attempts == 1 {
			return cleanupErr
		}
		return nil
	}); err != nil {
		t.Fatalf("RetainHostArgumentTransactionCleanup: %v", err)
	}
	if err := ctx.Close(); !errors.Is(err, cleanupErr) {
		t.Fatalf("first Close error = %v, want transaction cleanup failure", err)
	}
	if ctx.closed || len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatal("failed transaction cleanup was not retained by the context")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if !ctx.closed || len(ctx.pendingTransactionCleanup) != 0 || attempts != 2 {
		t.Fatalf("context teardown state: closed=%v pending=%d attempts=%d", ctx.closed, len(ctx.pendingTransactionCleanup), attempts)
	}
}

func TestEvaluationContextRejectsTransactionCleanupTransferAfterClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	called := false
	err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("late cleanup transfer error = %v, want ErrEvaluationContextClosed", err)
	}
	if called || len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatal("closed context accepted or executed a late cleanup callback")
	}
}

func TestEvaluationContextRejectsTransactionCleanupWhileRetryableTeardownIsPending(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	firstAttempts, secondAttempts := 0, 0
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		firstAttempts++
		if firstAttempts == 1 {
			return errors.New("first cleanup temporarily unavailable")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should retain an outstanding transaction cleanup")
	}
	if !ctx.closing || ctx.closed || ctx.closeActive.Load() {
		t.Fatal("context did not return to retryable sealed state")
	}
	// A context that has entered teardown refuses new transfers even between
	// failed Close attempts: the caller keeps ownership of the callback it
	// could not hand off, and the retained obligation is drained by retrying
	// Close rather than by accepting late work.
	err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		secondAttempts++
		return nil
	})
	if !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("late cleanup transfer during retryable teardown = %v, want ErrEvaluationContextClosed", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if firstAttempts != 2 || secondAttempts != 0 || !ctx.closed {
		t.Fatalf("cleanup attempts first=%d second=%d closed=%v, want 2/0/true", firstAttempts, secondAttempts, ctx.closed)
	}
}

func TestEvaluationContextRejectsTransactionCleanupTransferDuringCloseCallback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.closeActive.Store(true)
	called := false
	err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("cleanup transfer during Close error = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	if called || len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatal("active Close accepted a cleanup callback")
	}
	ctx.closeActive.Store(false)
}

func TestEvaluationContextRetriesTransactionCleanupAfterCallbackPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	attempts := 0
	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		attempts++
		if attempts == 1 {
			panic("transient cleanup panic")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Close(); err == nil || !strings.Contains(err.Error(), "transient cleanup panic") {
		t.Fatalf("first Close error = %v, want recovered cleanup panic", err)
	}
	if ctx.closed || len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatal("panicking transaction cleanup was not retained")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after callback panic: %v", err)
	}
	if !ctx.closed || attempts != 2 {
		t.Fatalf("closed=%v cleanup attempts=%d, want closed and 2 attempts", ctx.closed, attempts)
	}
}

func TestEvaluationContextClosePreservesCleanupRegisteredByCleanupCallbacks(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var order []string

	ctx.retainPendingHostLeaseCleanup(func() error {
		order = append(order, "lease-1")
		ctx.retainPendingHostLeaseCleanup(func() error {
			order = append(order, "lease-2")
			return nil
		})
		return nil
	})
	ctx.retainPendingEnumeratorCleanup(func() error {
		order = append(order, "enumerator-1")
		ctx.retainPendingEnumeratorCleanup(func() error {
			order = append(order, "enumerator-2")
			return nil
		})
		return nil
	})
	ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error {
		order = append(order, "transaction-1")
		// Public registration correctly rejects transfers during Close. This
		// models an internal owner transferring a newly discovered obligation.
		ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error {
			order = append(order, "transaction-2")
			return nil
		}))
		return nil
	}))

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close must remain retryable when callbacks register new obligations")
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context after first Close: closed=%v closing=%v, want false/true", ctx.closed, ctx.closing)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 || len(ctx.pendingEnumeratorCleanup) != 1 || len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatalf("new cleanup obligations were lost: leases=%d enumerators=%d transactions=%d",
			len(ctx.pendingHostLeaseCleanup), len(ctx.pendingEnumeratorCleanup), len(ctx.pendingTransactionCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	// Close drains enumerators before Host leases: an enumerator's cursor must
	// close while its provider's Host storage is still leased.
	want := []string{
		"enumerator-1", "lease-1", "transaction-1",
		"enumerator-2", "lease-2", "transaction-2",
	}
	if len(order) != len(want) {
		t.Fatalf("cleanup callback order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("cleanup callback order = %v, want %v", order, want)
		}
	}
	if !ctx.closed || len(ctx.pendingHostLeaseCleanup) != 0 || len(ctx.pendingEnumeratorCleanup) != 0 || len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatalf("final teardown state: closed=%v leases=%d enumerators=%d transactions=%d",
			ctx.closed, len(ctx.pendingHostLeaseCleanup), len(ctx.pendingEnumeratorCleanup), len(ctx.pendingTransactionCleanup))
	}
}

func TestDrainContextCleanupBatchContinuesAndRetainsFailedEntries(t *testing.T) {
	firstFailure := errors.New("release two failed")
	secondFailure := errors.New("release three failed")
	var attempted []int
	remaining, err := drainContextCleanupBatch([]int{1, 2, 3, 4}, func(value int) error {
		attempted = append(attempted, value)
		switch value {
		case 2:
			return firstFailure
		case 3:
			return secondFailure
		default:
			return nil
		}
	})
	if !errors.Is(err, firstFailure) || !errors.Is(err, secondFailure) {
		t.Fatalf("joined cleanup error = %v, want both failures", err)
	}
	if len(attempted) != 4 {
		t.Fatalf("attempted cleanup entries = %v, want all four entries", attempted)
	}
	if len(remaining) != 2 || remaining[0] != 2 || remaining[1] != 3 {
		t.Fatalf("remaining cleanup entries = %v, want [2 3]", remaining)
	}
}

func TestPrependContextCleanupRetriesPreservesOlderFirst(t *testing.T) {
	got := prependContextCleanupRetries([]string{"older-failed-1", "older-failed-2"}, []string{"registered-during-cleanup"})
	want := []string{"older-failed-1", "older-failed-2", "registered-during-cleanup"}
	if len(got) != len(want) {
		t.Fatalf("merged cleanup queue = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("merged cleanup queue = %v, want %v", got, want)
		}
	}
}

func TestDrainContextCleanupBatchContainsPanicsAndContinues(t *testing.T) {
	var attempted []int
	remaining, err := drainContextCleanupBatch([]int{1, 2, 3}, func(value int) error {
		attempted = append(attempted, value)
		if value == 2 {
			panic("release exploded")
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "cleanup callback panicked: release exploded") {
		t.Fatalf("cleanup error = %v, want recovered panic", err)
	}
	if len(attempted) != 3 || attempted[0] != 1 || attempted[1] != 2 || attempted[2] != 3 {
		t.Fatalf("attempted cleanup entries = %v, want [1 2 3]", attempted)
	}
	if len(remaining) != 1 || remaining[0] != 2 {
		t.Fatalf("remaining cleanup entries = %v, want [2]", remaining)
	}
}

func TestEvaluationContextCloseRetriesOlderFailedLeaseBeforeNewRegistration(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	transient := errors.New("older lease release failed")
	var order []string
	oldAttempts := 0
	ctx.retainPendingHostLeaseCleanup(func() error {
		oldAttempts++
		if oldAttempts == 1 {
			order = append(order, "old-first")
			ctx.retainPendingHostLeaseCleanup(func() error {
				order = append(order, "new")
				return nil
			})
			return transient
		}
		order = append(order, "old-retry")
		return nil
	})
	if err := ctx.Close(); !errors.Is(err, transient) {
		t.Fatalf("first Close error = %v, want original lease failure", err)
	}
	if len(ctx.pendingHostLeaseCleanup) != 2 {
		t.Fatalf("pending lease obligations = %d, want failed old plus newly registered", len(ctx.pendingHostLeaseCleanup))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	want := []string{"old-first", "old-retry", "new"}
	if len(order) != len(want) {
		t.Fatalf("cleanup order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("cleanup order = %v, want %v", order, want)
		}
	}
	if !ctx.closed {
		t.Fatal("context did not close after all lease obligations succeeded")
	}
}

func TestEvaluationContextRetainsModuleAncestorsWhileStaticCleanupFails(t *testing.T) {
	parentState := &environmentOwnedObjectState{}
	staticState := &environmentOwnedObjectState{failNext: 1}
	root := newCleanupTestEnvironment(t, parentState)
	moduleVariables := NewChildEnvironment(root)
	if err := moduleVariables.Declare("moduleItem", runtime.ObjectValue(&environmentOwnedObject{state: parentState}), false); err != nil {
		t.Fatal(err)
	}
	staticEnvironment := NewChildEnvironment(moduleVariables)
	if err := staticEnvironment.Declare("staticItem", runtime.ObjectValue(&environmentOwnedObject{state: staticState}), false); err != nil {
		t.Fatal(err)
	}
	successfulStaticState := &environmentOwnedObjectState{}
	successfulStaticEnvironment := NewChildEnvironment(moduleVariables)
	if err := successfulStaticEnvironment.Declare("staticItem", runtime.ObjectValue(&environmentOwnedObject{state: successfulStaticState}), false); err != nil {
		t.Fatal(err)
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = moduleVariables
	ctx.modules["staticprobe"] = &moduleRuntime{
		module: &ast.Module{Name: "StaticProbe"},
		variables: moduleVariables,
		staticLocals: map[string]*Environment{
			"astatic-success": successfulStaticEnvironment,
			"zstatic-failure": staticEnvironment,
		},
	}

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the injected Static environment Release failure")
	}
	if staticState.releases != 0 {
		t.Fatalf("failed Static release count = %d, want 0 successful releases", staticState.releases)
	}
	if successfulStaticState.releases != 1 || !successfulStaticEnvironment.closeComplete.Load() {
		t.Fatalf("successful sibling Static cleanup: releases=%d closed=%v, want exactly one release and closed Environment",
			successfulStaticState.releases, successfulStaticEnvironment.closeComplete.Load())
	}
	if _, exists := ctx.modules["staticprobe"].staticLocals["astatic-success"]; exists {
		t.Fatal("successfully closed sibling Static environment remained registered")
	}
	if ctx.modules["staticprobe"].staticLocals["zstatic-failure"] != staticEnvironment {
		t.Fatal("failed Static environment was removed from its retry registry")
	}
	if parentState.releases != 0 {
		t.Fatalf("parent environment released %d references while Static child remained open", parentState.releases)
	}
	if ctx.closed || ctx.modules["staticprobe"].variables != moduleVariables {
		t.Fatal("context discarded the module parent while its Static child remained pending")
	}
	if ctx.modules["staticprobe"].staticLocals["zstatic-failure"] != staticEnvironment {
		t.Fatal("failed Static environment was removed from its retry registry")
	}
	if _, err := moduleVariables.findVariable("moduleItem"); err != nil {
		t.Fatalf("module parent was closed before Static retry: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !ctx.closed {
		t.Fatal("context did not finish teardown after Static retry")
	}
	if staticState.releases != 1 {
		t.Fatalf("Static reference successful releases = %d, want 1", staticState.releases)
	}
	if successfulStaticState.releases != 1 {
		t.Fatalf("successful sibling Static reference releases after retry = %d, want exactly 1 (no duplicate release)", successfulStaticState.releases)
	}
	if parentState.releases != 2 {
		t.Fatalf("parent reference releases = %d, want module and project references (2)", parentState.releases)
	}
	// A successful teardown drops the module registries entirely.
	if ctx.modules != nil {
		if _, exists := ctx.modules["staticprobe"]; exists {
			t.Fatal("successfully closed Static environment remained registered")
		}
	}
}

func TestEvaluationContextRetainsProjectParentWhileContextStaticCleanupFails(t *testing.T) {
	parentState := &environmentOwnedObjectState{}
	staticState := &environmentOwnedObjectState{failNext: 1}
	root := newCleanupTestEnvironment(t, parentState)
	staticEnvironment := NewChildEnvironment(root)
	if err := staticEnvironment.Declare("staticItem", runtime.ObjectValue(&environmentOwnedObject{state: staticState}), false); err != nil {
		t.Fatal(err)
	}
	procedure := &ast.ProcedureDeclaration{Name: "StandaloneStaticWorker"}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.rootVariables = root
	ctx.Variables = root
	ctx.staticLocals[procedure] = staticEnvironment

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the context-level Static Release failure")
	}
	if parentState.releases != 0 {
		t.Fatalf("project parent released %d references while context Static child remained open", parentState.releases)
	}
	if ctx.closed || ctx.staticLocals[procedure] != staticEnvironment {
		t.Fatal("context discarded its project parent or Static retry entry")
	}
	if _, err := root.findVariable("item"); err != nil {
		t.Fatalf("project environment was closed before context Static retry: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !ctx.closed || staticState.releases != 1 || parentState.releases != 1 {
		t.Fatalf("retry state: closed=%v Static releases=%d parent releases=%d", ctx.closed, staticState.releases, parentState.releases)
	}
	if _, exists := ctx.staticLocals[procedure]; exists {
		t.Fatal("successfully closed context Static environment remained registered")
	}
}

type lifecycleCleanupOwner struct {
	onRelease func() error
	releases int
}

type lifecycleCleanupLease struct {
	owner *lifecycleCleanupOwner
}

func (owner *lifecycleCleanupOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &lifecycleCleanupLease{owner: owner}, nil
}

func (lease *lifecycleCleanupLease) Close() error {
	if lease == nil || lease.owner == nil {
		return nil
	}
	lease.owner.releases++
	if lease.owner.onRelease != nil {
		return lease.owner.onRelease()
	}
	return nil
}

func TestEvaluationContextStaticReleaseDefersNewHostCleanupBeforeNextStaticScope(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	var callbackOrder []string
	firstOwner := &lifecycleCleanupOwner{}
	firstOwner.onRelease = func() error {
		callbackOrder = append(callbackOrder, "static-a-release")
		ctx.retainPendingHostLeaseCleanup(func() error {
			callbackOrder = append(callbackOrder, "new-host-cleanup")
			return nil
		})
		return nil
	}
	secondOwner := &lifecycleCleanupOwner{
		onRelease: func() error {
			callbackOrder = append(callbackOrder, "static-b-release")
			return nil
		},
	}
	root := NewEnvironment()
	ctx.rootVariables = root
	ctx.Variables = root
	moduleVariables := NewChildEnvironment(root)
	ctx.modules["reentrantstatic"] = &moduleRuntime{
		module: &ast.Module{Name: "ReentrantStatic"},
		variables: moduleVariables,
		staticLocals: make(map[string]*Environment),
	}

	firstStatic := NewChildEnvironment(moduleVariables)
	if err := firstStatic.Declare("item", runtime.ObjectValue(firstOwner), false); err != nil {
		t.Fatal(err)
	}
	secondStatic := NewChildEnvironment(moduleVariables)
	if err := secondStatic.Declare("item", runtime.ObjectValue(secondOwner), false); err != nil {
		t.Fatal(err)
	}
	ctx.modules["reentrantstatic"].staticLocals["a"] = firstStatic
	ctx.modules["reentrantstatic"].staticLocals["b"] = secondStatic

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want newly registered Host cleanup pending", err)
	}
	if len(callbackOrder) != 1 || callbackOrder[0] != "static-a-release" {
		t.Fatalf("first teardown callback order = %v, want only first Static release", callbackOrder)
	}
	if firstOwner.releases != 1 || secondOwner.releases != 0 {
		t.Fatalf("Static lease releases after first pass: first=%d second=%d, want 1 and 0", firstOwner.releases, secondOwner.releases)
	}
	if ctx.modules["reentrantstatic"].staticLocals["b"] != secondStatic {
		t.Fatal("later Static environment was removed while newly registered Host cleanup was pending")
	}
	if _, err := moduleVariables.findVariable("missing"); !errors.Is(err, ErrUnknownVariable) {
		// A live environment should report a normal lookup miss, not a closed scope.
		t.Fatalf("module environment lookup error = %v, want ordinary unknown-variable error", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	want := []string{"static-a-release", "new-host-cleanup", "static-b-release"}
	if len(callbackOrder) != len(want) {
		t.Fatalf("final callback order = %v, want %v", callbackOrder, want)
	}
	for i := range want {
		if callbackOrder[i] != want[i] {
			t.Fatalf("final callback order = %v, want %v", callbackOrder, want)
		}
	}
	if firstOwner.releases != 1 || secondOwner.releases != 1 || !ctx.closed {
		t.Fatalf("final teardown state: first=%d second=%d closed=%v", firstOwner.releases, secondOwner.releases, ctx.closed)
	}
}

func TestEvaluationContextVariantCleanupRequeuesEarlierHostPhase(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := NewEnvironment()
	ctx.rootVariables = root
	ctx.Variables = root
	var order []string
	owner := &lifecycleCleanupOwner{
		onRelease: func() error {
			order = append(order, "variant-release")
			ctx.retainPendingHostLeaseCleanup(func() error {
				order = append(order, "host-retry")
				return nil
			})
			return nil
		},
	}
	owned, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
	if err != nil {
		t.Fatalf("retain Variant cleanup owner: %v", err)
	}
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, ctx.trackVariantCleanup(owned))

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want earlier Host phase to be pending", err)
	}
	if len(order) != 1 || order[0] != "variant-release" {
		t.Fatalf("first cleanup order = %v, want only Variant release", order)
	}
	if root.closed || ctx.closed {
		t.Fatal("project environment or context closed while newly registered Host cleanup remained pending")
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending Host cleanup count = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	want := []string{"variant-release", "host-retry"}
	if len(order) != len(want) {
		t.Fatalf("final cleanup order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("final cleanup order = %v, want %v", order, want)
		}
	}
	if !root.closed || !ctx.closed {
		t.Fatalf("final state: root.closed=%v context.closed=%v, want both closed", root.closed, ctx.closed)
	}
}

func TestEvaluationContextContextStaticReleaseDefersNewHostCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := NewEnvironment()
	ctx.rootVariables = root
	ctx.Variables = root
	var order []string
	owner := &lifecycleCleanupOwner{
		onRelease: func() error {
			order = append(order, "context-static-release")
			ctx.retainPendingHostLeaseCleanup(func() error {
				order = append(order, "host-retry")
				return nil
			})
			return nil
		},
	}
	procedure := &ast.ProcedureDeclaration{Name: "ContextStaticWorker"}
	staticEnvironment := NewChildEnvironment(root)
	if err := staticEnvironment.Declare("item", runtime.ObjectValue(owner), false); err != nil {
		t.Fatal(err)
	}
	ctx.staticLocals[procedure] = staticEnvironment

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want newly registered Host cleanup pending", err)
	}
	if len(order) != 1 || order[0] != "context-static-release" {
		t.Fatalf("first cleanup order = %v, want only Context Static release", order)
	}
	if root.closed || ctx.closed {
		t.Fatal("project environment or context closed before newly registered Host cleanup")
	}
	if _, exists := ctx.staticLocals[procedure]; exists {
		t.Fatal("successfully released Context Static environment remained registered")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	want := []string{"context-static-release", "host-retry"}
	if len(order) != len(want) {
		t.Fatalf("final cleanup order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("final cleanup order = %v, want %v", order, want)
		}
	}
	if !root.closed || !ctx.closed {
		t.Fatalf("final state: root.closed=%v context.closed=%v, want both closed", root.closed, ctx.closed)
	}
}

func TestEvaluationContextEnumeratorAndTransactionCleanupRequeueHostPhase(t *testing.T) {
	cases := []struct {
		name string
		register func(*EvaluationContext, func() error)
	}{
		{
			name: "enumerator",
			register: func(ctx *EvaluationContext, cleanup func() error) {
				ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, cleanup))
			},
		},
		{
			name: "transaction",
			register: func(ctx *EvaluationContext, cleanup func() error) {
				ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, cleanup))
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			root := NewEnvironment()
			ctx.rootVariables = root
			ctx.Variables = root
			var order []string
			tc.register(ctx, func() error {
				order = append(order, tc.name+"-cleanup")
				ctx.retainPendingHostLeaseCleanup(func() error {
					order = append(order, "host-retry")
					return nil
				})
				return nil
			})

			if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
				t.Fatalf("first Close error = %v, want newly registered Host cleanup pending", err)
			}
			if len(order) != 1 || order[0] != tc.name+"-cleanup" {
				t.Fatalf("first cleanup order = %v, want only %s cleanup", order, tc.name)
			}
			if root.closed || ctx.closed || len(ctx.pendingHostLeaseCleanup) != 1 {
				t.Fatalf("first pass state: root.closed=%v context.closed=%v HostPending=%d", root.closed, ctx.closed, len(ctx.pendingHostLeaseCleanup))
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("second Close: %v", err)
			}
			want := []string{tc.name + "-cleanup", "host-retry"}
			if len(order) != len(want) {
				t.Fatalf("final cleanup order = %v, want %v", order, want)
			}
			for i := range want {
				if order[i] != want[i] {
					t.Fatalf("final cleanup order = %v, want %v", order, want)
				}
			}
			if !root.closed || !ctx.closed {
				t.Fatalf("final state: root.closed=%v context.closed=%v", root.closed, ctx.closed)
			}
		})
	}
}

func TestEvaluationContextClassTerminateDefersLaterCleanupAfterRequeuingHostWork(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var order []string
	if err := ctx.RegisterBuiltinFunction("QueueHostCleanupFromTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		order = append(order, "class-terminate")
		ctx.retainPendingHostLeaseCleanup(func() error {
			order = append(order, "host-retry")
			return nil
		})
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ReentrantTerminateClass",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("QueueHostCleanupFromTerminate()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ReentrantTerminateClass"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)

	variantOwner := &lifecycleCleanupOwner{
		onRelease: func() error {
			order = append(order, "variant-release")
			return nil
		},
	}
	ownedVariant, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(variantOwner))
	if err != nil {
		t.Fatalf("retain Variant cleanup: %v", err)
	}
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, ctx.trackVariantCleanup(ownedVariant))

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want Host cleanup pending after Class_Terminate", err)
	}
	if len(order) != 1 || order[0] != "class-terminate" {
		t.Fatalf("first teardown order = %v, want only Class_Terminate", order)
	}
	if !instance.disposed || len(ctx.classInstances) != 0 {
		t.Fatal("Class instance should be disposed before the newly queued Host obligation is observed")
	}
	if variantOwner.releases != 0 || len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("later Variant cleanup ran too early: releases=%d pending=%d", variantOwner.releases, len(ctx.pendingVariantCleanup))
	}
	if ctx.closed || ctx.rootVariables != nil && ctx.rootVariables.closed {
		t.Fatal("context/project environment closed while Class_Terminate's Host cleanup remained pending")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	want := []string{"class-terminate", "host-retry", "variant-release"}
	if len(order) != len(want) {
		t.Fatalf("final teardown order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("final teardown order = %v, want %v", order, want)
		}
	}
	if variantOwner.releases != 1 || !ctx.closed {
		t.Fatalf("final state: Variant releases=%d context.closed=%v", variantOwner.releases, ctx.closed)
	}
}

type lifecycleRejectingReferenceOwner struct{}

func (*lifecycleRejectingReferenceOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return nil, errors.New("injected AddRef failure")
}

func TestEvaluationContextCloneRollbackDefersNewHostCleanup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := NewEnvironment()
	ctx.rootVariables = root
	ctx.Variables = root
	var order []string
	releaseAttempts := 0
	// The first attempt fails while the clone transaction is still being built,
	// before Close. The handoff to the Host-lease phase only happens on the
	// retry that Close itself performs, which is the case this test covers:
	// the external phase has already drained when the lease appears.
	firstOwner := &lifecycleCleanupOwner{
		onRelease: func() error {
			releaseAttempts++
			switch releaseAttempts {
			case 1:
				order = append(order, "clone-release-failed")
				return errors.New("injected Release failure")
			case 2:
				order = append(order, "clone-release-retry-with-handoff")
				ctx.retainPendingHostLeaseCleanup(func() error {
					order = append(order, "host-retry")
					return nil
				})
				return errors.New("injected Release failure with Host handoff")
			}
			order = append(order, "clone-release-retry")
			return nil
		},
	}
	source := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(firstOwner),
		runtime.ObjectValue(&lifecycleRejectingReferenceOwner{}),
	})
	_, cloneErr := runtime.CloneOwnedObjectReferences(source)
	if cloneErr == nil {
		t.Fatal("CloneOwnedObjectReferences unexpectedly succeeded")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("clone error = %v, want retryable PendingObjectReferenceCleanup", cloneErr)
	}
	ctx.retainPendingCloneCleanup(pending)
	cloneEntry := ctx.pendingCloneCleanup[0]
	if cloneEntry.token == nil || cloneEntry.token.Owner() != cleanupOwnerCloneRollback {
		t.Fatalf("retained clone entry token = %#v, want Clone Rollback owner", cloneEntry.token)
	}
	cloneTokenID := cloneEntry.token.ID()
	ctx.retainPendingCloneCleanup(pending)
	if len(ctx.pendingCloneCleanup) != 1 {
		t.Fatalf("duplicate clone handoff queued %d entries, want 1", len(ctx.pendingCloneCleanup))
	}
	// A later-phase obligation pins the ordering contract: the Host lease the
	// clone rollback registers must defer the Variant drain to the next Close.
	// Otherwise the dependent graph would be disposed while the new lease is
	// still held.
	lateOwner := &lifecycleCleanupOwner{onRelease: func() error {
		order = append(order, "variant-release")
		return nil
	}}
	lateValue, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(lateOwner))
	if err != nil {
		t.Fatalf("retain Variant cleanup: %v", err)
	}
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, ctx.trackVariantCleanup(lateValue))

	if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
		t.Fatalf("first Close error = %v, want newly registered Host cleanup pending", err)
	}
	wantFirst := []string{"clone-release-failed", "clone-release-retry-with-handoff"}
	if len(order) != len(wantFirst) {
		t.Fatalf("first cleanup order = %v, want %v", order, wantFirst)
	}
	for i := range wantFirst {
		if order[i] != wantFirst[i] {
			t.Fatalf("first cleanup order = %v, want %v", order, wantFirst)
		}
	}
	if releaseAttempts != 2 || len(ctx.pendingCloneCleanup) != 1 || len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("first pass: release attempts=%d ClonePending=%d HostPending=%d", releaseAttempts, len(ctx.pendingCloneCleanup), len(ctx.pendingHostLeaseCleanup))
	}
	if lateOwner.releases != 0 || len(ctx.pendingVariantCleanup) != 1 {
		t.Fatalf("later Variant cleanup ran before the newly registered Host lease: releases=%d pending=%d", lateOwner.releases, len(ctx.pendingVariantCleanup))
	}
	if got := ctx.pendingCloneCleanup[0].token; got == nil || got.ID() != cloneTokenID || got.Owner() != cleanupOwnerCloneRollback {
		t.Fatalf("failed clone retry token = %#v, want original token ID %d and owner %q", got, cloneTokenID, cleanupOwnerCloneRollback)
	}
	if root.closed || ctx.closed {
		t.Fatal("project environment or context closed while Clone rollback and Host cleanup remained pending")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	want := []string{"clone-release-failed", "clone-release-retry-with-handoff", "host-retry", "clone-release-retry", "variant-release"}
	if len(order) != len(want) {
		t.Fatalf("final cleanup order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("final cleanup order = %v, want %v", order, want)
		}
	}
	if releaseAttempts != 3 || len(ctx.pendingCloneCleanup) != 0 || !root.closed || !ctx.closed {
		t.Fatalf("final state: release attempts=%d ClonePending=%d root.closed=%v context.closed=%v", releaseAttempts, len(ctx.pendingCloneCleanup), root.closed, ctx.closed)
	}
	if lateOwner.releases != 1 || len(ctx.pendingVariantCleanup) != 0 {
		t.Fatalf("final Variant cleanup: releases=%d pending=%d", lateOwner.releases, len(ctx.pendingVariantCleanup))
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 0 {
		t.Fatalf("successful clone rollback retry left %d pending tokens, want 0", got)
	}
	if len(ctx.cloneCleanupRetained) != 0 {
		t.Fatalf("successful clone rollback retry retained %d deduplication markers, want 0", len(ctx.cloneCleanupRetained))
	}
}

func TestEvaluationContextFrameAndLValueCleanupRequeueHostPhase(t *testing.T) {
	t.Run("frame", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		root := NewEnvironment()
		ctx.rootVariables = root
		ctx.Variables = root
		var order []string
		owner := &lifecycleCleanupOwner{onRelease: func() error {
			order = append(order, "frame-release")
			ctx.retainPendingHostLeaseCleanup(func() error {
				order = append(order, "host-retry")
				return nil
			})
			return nil
		}}
		frame := NewChildEnvironment(root)
		if err := frame.Declare("local", runtime.ObjectValue(owner), false); err != nil {
			t.Fatal(err)
		}
		ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, frame)

		if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
			t.Fatalf("first Close error = %v, want Host cleanup pending", err)
		}
		if len(order) != 1 || order[0] != "frame-release" {
			t.Fatalf("first cleanup order = %v, want only frame release", order)
		}
		if root.closed || ctx.closed {
			// Environment.Close publishes closed=true at admission, so a frame
			// that completed its own teardown reports closed=true even while the
			// Host obligation its Release callback registered defers the pass.
			// The dependent project scope is what must survive for the retry.
			t.Fatalf("first pass closed dependent scope: root=%v context=%v", root.closed, ctx.closed)
		}
		if !frame.closeComplete.Load() {
			t.Fatalf("first pass left the released frame incomplete: frame.closeComplete=%v", frame.closeComplete.Load())
		}
		if err := ctx.Close(); err != nil {
			t.Fatalf("second Close: %v", err)
		}
		want := []string{"frame-release", "host-retry"}
		if len(order) != len(want) {
			t.Fatalf("final cleanup order = %v, want %v", order, want)
		}
		for i := range want {
			if order[i] != want[i] {
				t.Fatalf("final cleanup order = %v, want %v", order, want)
			}
		}
		if !root.closed || !frame.closed || !ctx.closed {
			t.Fatalf("final state root=%v frame=%v context=%v", root.closed, frame.closed, ctx.closed)
		}
	})

	t.Run("persistent-lvalue", func(t *testing.T) {
		ctx := NewEvaluationContext(semantic.ModuleOptions{})
		root := NewEnvironment()
		ctx.rootVariables = root
		ctx.Variables = root
		var order []string
		owner := &lifecycleCleanupOwner{onRelease: func() error {
			order = append(order, "lvalue-release")
			ctx.retainPendingHostLeaseCleanup(func() error {
				order = append(order, "host-retry")
				return nil
			})
			return nil
		}}
		owned, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
		if err != nil {
			t.Fatalf("retain LValue snapshot: %v", err)
		}
		ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, ctx.trackLValueCleanup(owned))

		if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
			t.Fatalf("first Close error = %v, want Host cleanup pending", err)
		}
		if len(order) != 1 || order[0] != "lvalue-release" {
			t.Fatalf("first cleanup order = %v, want only LValue release", order)
		}
		if root.closed || ctx.closed || len(ctx.pendingHostLeaseCleanup) != 1 {
			t.Fatalf("first pass state root=%v context=%v HostPending=%d", root.closed, ctx.closed, len(ctx.pendingHostLeaseCleanup))
		}
		if err := ctx.Close(); err != nil {
			t.Fatalf("second Close: %v", err)
		}
		want := []string{"lvalue-release", "host-retry"}
		if len(order) != len(want) {
			t.Fatalf("final cleanup order = %v, want %v", order, want)
		}
		for i := range want {
			if order[i] != want[i] {
				t.Fatalf("final cleanup order = %v, want %v", order, want)
			}
		}
		if !root.closed || !ctx.closed {
			t.Fatalf("final state root=%v context=%v", root.closed, ctx.closed)
		}
	})
}

func TestEvaluationContextCloneCleanupRequeuesEnumeratorAndTransaction(t *testing.T) {
	cases := []struct {
		name string
		register func(*EvaluationContext, func() error)
	}{
		{name: "enumerator", register: func(ctx *EvaluationContext, cleanup func() error) {
			ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, cleanup))
		}},
		{name: "transaction", register: func(ctx *EvaluationContext, cleanup func() error) {
			ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, cleanup))
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			root := NewEnvironment()
			ctx.rootVariables = root
			ctx.Variables = root
			var order []string
			releaseAttempts := 0
			owner := &lifecycleCleanupOwner{}
			owner.onRelease = func() error {
				releaseAttempts++
				if releaseAttempts == 1 {
					// The first rollback must fail so the reference is retained
					// as a pending handle the teardown retry can reach.
					return errors.New("injected initial Release failure")
				}
				order = append(order, "clone-release")
				tc.register(ctx, func() error {
					order = append(order, tc.name+"-cleanup")
					return nil
				})
				return nil
			}
			source := runtime.Array([]runtime.Variant{
				runtime.ObjectValue(owner),
				runtime.ObjectValue(&lifecycleRejectingReferenceOwner{}),
			})
			_, cloneErr := runtime.CloneOwnedObjectReferences(source)
			var pending *runtime.PendingObjectReferenceCleanup
			if !errors.As(cloneErr, &pending) || pending == nil {
				t.Fatalf("clone error = %v, want retryable rollback cleanup", cloneErr)
			}
			ctx.retainPendingCloneCleanup(pending)

			if err := ctx.Close(); !errors.Is(err, ErrHostCleanupPending) {
				t.Fatalf("first Close error = %v, want newly registered %s cleanup pending", err, tc.name)
			}
			if len(order) != 1 || order[0] != "clone-release" {
				t.Fatalf("first cleanup order = %v, want only Clone release", order)
			}
			if root.closed || ctx.closed {
				t.Fatal("project environment or context closed while newly registered cleanup remained pending")
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("second Close: %v", err)
			}
			want := []string{"clone-release", tc.name + "-cleanup"}
			if len(order) != len(want) {
				t.Fatalf("final cleanup order = %v, want %v", order, want)
			}
			for i := range want {
				if order[i] != want[i] {
					t.Fatalf("final cleanup order = %v, want %v", order, want)
				}
			}
			if !root.closed || !ctx.closed {
				t.Fatalf("final state root=%v context=%v", root.closed, ctx.closed)
			}
		})
	}
}

func TestEvaluationContextCleanupPhasePredicatesFollowDependencyOrder(t *testing.T) {
	var nilContext *EvaluationContext
	if nilContext.hasPendingExternalCleanup() || nilContext.hasPendingCleanupBeforeClone() ||
		nilContext.hasPendingCleanupBeforeVariant() || nilContext.hasPendingCleanupBeforeFrame() ||
		nilContext.hasPendingCleanupBeforeLValue() {
		t.Fatal("nil context must not report pending cleanup")
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	assert := func(stage string, clone, variant, frame, lvalue bool) {
		t.Helper()
		if got := ctx.hasPendingCleanupBeforeClone(); got != clone {
			t.Errorf("%s: before Clone = %v, want %v", stage, got, clone)
		}
		if got := ctx.hasPendingCleanupBeforeVariant(); got != variant {
			t.Errorf("%s: before Variant = %v, want %v", stage, got, variant)
		}
		if got := ctx.hasPendingCleanupBeforeFrame(); got != frame {
			t.Errorf("%s: before Frame = %v, want %v", stage, got, frame)
		}
		if got := ctx.hasPendingCleanupBeforeLValue(); got != lvalue {
			t.Errorf("%s: before LValue = %v, want %v", stage, got, lvalue)
		}
	}
	assert("empty", false, false, false, false)

	ctx.pendingHostLeaseCleanup = append(ctx.pendingHostLeaseCleanup, trackedCleanupObligation{cleanup: func() error { return nil }})
	assert("Host", true, true, true, true)
	ctx.pendingHostLeaseCleanup = nil
	// trackCleanupObligationEntry also registers a dependency token, so the
	// stage must complete that token when it drops the queue entry; otherwise
	// the token outlives the queue and blocks every later phase.
	enumeratorEntry := ctx.trackCleanupObligationEntry(cleanupOwnerEnumerator, func() error { return nil })
	ctx.pendingEnumeratorCleanup = append(ctx.pendingEnumeratorCleanup, enumeratorEntry)
	assert("Enumerator", true, true, true, true)
	ctx.pendingEnumeratorCleanup = nil
	if enumeratorEntry.token != nil {
		enumeratorEntry.token.Complete()
	}
	transactionEntry := ctx.trackCleanupObligationEntry(cleanupOwnerTransaction, func() error { return nil })
	ctx.pendingTransactionCleanup = append(ctx.pendingTransactionCleanup, transactionEntry)
	assert("Transaction", true, true, true, true)
	ctx.pendingTransactionCleanup = nil
	if transactionEntry.token != nil {
		transactionEntry.token.Complete()
	}
	ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, trackedCloneCleanup{})
	assert("Clone", false, true, true, true)
	ctx.pendingCloneCleanup = nil
	ctx.pendingVariantCleanup = append(ctx.pendingVariantCleanup, trackedVariantCleanup{value: runtime.Empty()})
	assert("Variant", false, false, true, true)
	ctx.pendingVariantCleanup = nil
	ctx.pendingFrameCleanup = append(ctx.pendingFrameCleanup, NewEnvironment())
	assert("Frame", false, false, false, true)
	ctx.pendingFrameCleanup = nil
	ctx.pendingLValueCleanup = append(ctx.pendingLValueCleanup, trackedVariantCleanup{value: runtime.Empty()})
	assert("LValue", false, false, false, false)
}

func TestEvaluationContextTransfersFailedEnvironmentCleanupToRetryOwner(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &lvalueCleanupRetryState{failNext: 1}
	environment := NewEnvironment()
	if err := environment.retainLValueSnapshot(ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: state})); err != nil {
		t.Fatalf("retain Environment l-value snapshot: %v", err)
	}

	if err := ctx.closeTrackedEnvironment(environment); err == nil {
		t.Fatal("first close should preserve the failed snapshot")
	}
	token := environment.contextCleanupToken
	if token == nil {
		t.Fatal("failed Environment cleanup token was not retained")
	}
	if token.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("failed Environment token owner=%q, want %q", token.Owner(), cleanupOwnerEnvironmentRetry)
	}
	if ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironment) != 0 ||
		ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry) != 1 {
		t.Fatalf("unexpected Environment dependency owners: %#v", ctx.cleanupDependencies.PendingOwners())
	}
	if !ctx.hasPendingCleanupObligations() {
		t.Fatal("retry-owned Environment token must block dependent teardown")
	}

	if err := ctx.closeTrackedEnvironment(environment); err != nil {
		t.Fatalf("retry Environment close: %v", err)
	}
	if state.releases != 1 || environment.contextCleanupToken != nil ||
		ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("successful retry state: releases=%d retainedToken=%t pending=%d",
			state.releases, environment.contextCleanupToken != nil, ctx.cleanupDependencies.Pending())
	}
}

func TestEvaluationContextTransfersProcedureFrameCleanupToRetryOwner(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	state := &lvalueCleanupRetryState{failNext: 1}
	frame := NewEnvironment()
	if err := frame.retainLValueSnapshots([]runtime.Variant{
		ownedLValueCleanupValue(t, &lvalueCleanupRetryObject{state: state}),
	}, ctx.cleanupDependencies); err != nil {
		t.Fatalf("retain procedure-frame l-value snapshot: %v", err)
	}

	if err := ctx.closeTrackedEnvironmentAs(frame, cleanupOwnerProcedureFrame); err == nil {
		t.Fatal("first procedure-frame close should retain failed snapshot")
	}
	token := frame.contextCleanupToken
	if token == nil {
		t.Fatal("failed procedure-frame cleanup token was not retained")
	}
	if token.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("procedure-frame retry owner=%q, want %q", token.Owner(), cleanupOwnerEnvironmentRetry)
	}
	if ctx.cleanupDependencies.PendingFor(cleanupOwnerProcedureFrame) != 0 ||
		ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry) != 1 {
		t.Fatalf("unexpected procedure-frame dependency owners: %#v", ctx.cleanupDependencies.PendingOwners())
	}

	if err := ctx.closeTrackedEnvironmentAs(frame, cleanupOwnerProcedureFrame); err != nil {
		t.Fatalf("retry procedure-frame close: %v", err)
	}
	if state.releases != 1 || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("procedure-frame retry result: releases=%d pending=%d", state.releases, ctx.cleanupDependencies.Pending())
	}
	if frame.contextCleanupToken != nil {
		t.Fatal("successfully closed procedure frame retained its lifecycle token")
	}
}


func TestEvaluationContextSuccessfulEnvironmentCloseDetachesCompletedToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	environment := NewEnvironment()

	if err := ctx.closeTrackedEnvironment(environment); err != nil {
		t.Fatalf("close tracked Environment: %v", err)
	}
	if environment.contextCleanupToken != nil || environment.contextCleanupRegistry != nil {
		t.Fatal("successful close retained a completed Environment token attachment")
	}
	if ctx.cleanupDependencies == nil || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("pending cleanup dependencies=%v, want zero", ctx.cleanupDependencies)
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("cleanup dependency registry invariant: %v", err)
	}
}


func TestEnvironmentCleanupRetryRemainsOwnedByOriginalContext(t *testing.T) {
	state := &environmentOwnedObjectState{failNext: 1}
	environment := NewEnvironment()
	if err := environment.Declare("owned", runtime.ObjectValue(&environmentOwnedObject{state: state}), false); err != nil {
		t.Fatalf("declare owned object: %v", err)
	}
	first := NewEvaluationContext(semantic.ModuleOptions{})
	second := NewEvaluationContext(semantic.ModuleOptions{})

	if err := first.closeTrackedEnvironment(environment); err == nil {
		t.Fatal("first context close should retain the injected release failure")
	}
	firstToken := environment.contextCleanupToken
	if firstToken == nil || firstToken.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("first context did not retain retry ownership: token=%v", firstToken)
	}

	if err := second.closeTrackedEnvironment(environment); !errors.Is(err, ErrCleanupDependencyOwnerMismatch) {
		t.Fatalf("second context close = %v, want ErrCleanupDependencyOwnerMismatch", err)
	}
	if environment.contextCleanupToken != firstToken {
		t.Fatal("second context replaced the original Environment cleanup token")
	}
	if state.releases != 0 {
		t.Fatalf("second context released the object despite foreign retry ownership: releases=%d, want 0", state.releases)
	}

	if err := first.closeTrackedEnvironment(environment); err != nil {
		t.Fatalf("original context retry: %v", err)
	}
	if !environment.closeComplete.Load() || environment.contextCleanupToken != nil ||
		environment.contextCleanupRegistry != nil {
		t.Fatal("original context retry did not complete and detach Environment ownership")
	}
	if state.releases != 1 {
		t.Fatalf("successful releases=%d, want exactly one after retry", state.releases)
	}
	if first.cleanupDependencies.Pending() != 0 {
		t.Fatalf("original context retained %d pending dependencies", first.cleanupDependencies.Pending())
	}
}

func TestEvaluationContextCloseOrdersContextStaticEnvironmentsByProcedure(t *testing.T) {
	state := &orderedCleanupState{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})

	newStatic := func(id string) *Environment {
		environment := NewEnvironment()
		if err := environment.Declare("resource", runtime.ObjectValue(&orderedCleanupObject{
			state: state,
			id:    id,
		}), false); err != nil {
			t.Fatalf("declare Static resource %s: %v", id, err)
		}
		return environment
	}

	sub := &ast.ProcedureDeclaration{Name: "Value", Kind: ast.SubProcedure}
	get := &ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyGetProcedure}
	let := &ast.ProcedureDeclaration{Name: "Value", Kind: ast.PropertyLetProcedure}
	ctx.staticLocals[let] = newStatic("property-let")
	ctx.staticLocals[nil] = newStatic("nil-procedure")
	ctx.staticLocals[sub] = newStatic("sub")
	ctx.staticLocals[get] = newStatic("property-get")

	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close: %v", err)
	}
	want := []string{"sub", "property-get", "property-let", "nil-procedure"}
	if len(state.order) != len(want) {
		t.Fatalf("Context Static release order = %v, want %v", state.order, want)
	}
	for i := range want {
		if state.order[i] != want[i] {
			t.Fatalf("Context Static release order = %v, want %v", state.order, want)
		}
	}
	if len(ctx.staticLocals) != 0 {
		t.Fatalf("Context Static entries after Close = %d, want 0", len(ctx.staticLocals))
	}
}


func TestEvaluationContextTransactionCleanupAdmissionSerializesWithCloseSeal(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	ctx.operationMu.Lock()
	result := make(chan error, 1)
	go func() {
		result <- ctx.RetainHostArgumentTransactionCleanup(func() error { return nil })
	}()

	// Model Close winning the admission lock first. A transfer that was
	// waiting to append must observe the sealed state after acquiring it.
	ctx.closing = true
	ctx.closingState.Store(true)
	ctx.operationMu.Unlock()

	if err := <-result; !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("late transaction cleanup transfer = %v, want ErrEvaluationContextClosed", err)
	}
	if len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatalf("pending transaction cleanup entries = %d, want 0", len(ctx.pendingTransactionCleanup))
	}
	if ctx.cleanupDependencies != nil && ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("pending cleanup dependency tokens = %d, want 0", ctx.cleanupDependencies.Pending())
	}
}


func TestEvaluationContextAcceptsTransactionCleanupTransferDuringActiveOperationCloseAttempt(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	releaseOperation, err := ctx.beginOperation()
	if err != nil {
		t.Fatalf("begin operation: %v", err)
	}
	ctx.closeActive.Store(true) // Close has claimed teardown but has not sealed admission.
	attempts := 0

	if err := ctx.RetainHostArgumentTransactionCleanup(func() error {
		attempts++
		return nil
	}); err != nil {
		t.Fatalf("active operation cleanup transfer during Close attempt: %v", err)
	}
	if len(ctx.pendingTransactionCleanup) != 1 {
		t.Fatalf("pending transaction cleanup entries = %d, want 1", len(ctx.pendingTransactionCleanup))
	}

	// Model the failed Close seal releasing its claim, then finish the real
	// operation lease. A later Close must own and execute the callback.
	ctx.closeActive.Store(false)
	releaseOperation()
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after operation completion: %v", err)
	}
	if attempts != 1 || !ctx.closed || len(ctx.pendingTransactionCleanup) != 0 {
		t.Fatalf("cleanup transfer result: attempts=%d closed=%v pending=%d", attempts, ctx.closed, len(ctx.pendingTransactionCleanup))
	}
}
