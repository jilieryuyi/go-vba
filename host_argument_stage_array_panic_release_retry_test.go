package govba

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/interpreter"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)


func makePartialCloneNestedOwnedUDT(owner *partialCloneFailureOwner) runtime.Variant {
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}
	arrayDefault, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil {
		panic(err)
	}
	innerTemplate := runtime.UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]runtime.Variant{
		"Reference": runtime.Nothing(),
		"References": arrayDefault,
	})
	innerValue := runtime.UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]runtime.Variant{
		"Reference": runtime.Nothing(),
		"References": arrayDefault,
	})
	if err := innerValue.SetField("Reference", runtime.ObjectValue(owner)); err != nil {
		panic(err)
	}
	nestedArray, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil {
		panic(err)
	}
	if err := nestedArray.SetArrayAt([]int64{0}, runtime.ObjectValue(owner)); err != nil {
		panic(err)
	}
	if err := innerValue.SetField("References", nestedArray); err != nil {
		panic(err)
	}
	if err := runtime.CloseOwnedObjectReferences(nestedArray); err != nil {
		panic(err)
	}
	outerValue := runtime.UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]runtime.Variant{
		"Nested": innerTemplate,
	})
	if err := outerValue.SetField("Nested", innerValue); err != nil {
		panic(err)
	}
	if err := runtime.CloseOwnedObjectReferences(innerValue); err != nil {
		panic(err)
	}
	if err := runtime.CloseOwnedObjectReferences(arrayDefault); err != nil {
		panic(err)
	}
	return outerValue
}

type panicReleaseStageArrayTransaction struct {
	*bridgeTestTransaction
	closeCalls int
	stageCalls int
}

func (tx *panicReleaseStageArrayTransaction) StageArray(context.Context, HostArgumentLocation, Value, HostArrayArgumentMetadata) error {
	tx.stageCalls++
	panic("injected StageArray panic")
}

func (tx *panicReleaseStageArrayTransaction) Close() error {
	tx.closeCalls++
	return nil
}

func TestStageArrayCallbackPanicAndSnapshotReleaseFailureRemainRetryable(t *testing.T) {
	owner := &partialCloneFailureOwner{}
	bounds := []runtime.ArrayBound{{Lower: 0, Upper: 0}}

	emptyNestedArray, err := runtime.ArrayWithBounds(bounds, runtime.Nothing())
	if err != nil {
		t.Fatalf("construct empty nested default array: %v", err)
	}
	arrayDefault := runtime.UserDefinedValueWithIdentity("OuterRecord", "module.OuterRecord", map[string]runtime.Variant{
		"Nested": runtime.UserDefinedValueWithIdentity("InnerRecord", "module.InnerRecord", map[string]runtime.Variant{
			"Reference":  runtime.Nothing(),
			"References": emptyNestedArray,
		}),
	})
	source, err := runtime.ArrayWithBounds(bounds, arrayDefault)
	if err != nil {
		t.Fatalf("construct source array: %v", err)
	}
	element := makePartialCloneNestedOwnedUDT(owner)
	if err := source.SetArrayAt([]int64{0}, element); err != nil {
		t.Fatalf("set nested source element: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(element); err != nil {
		t.Fatalf("close temporary nested element: %v", err)
	}

	metadataDefault := makePartialCloneNestedOwnedUDT(owner)
	metadata := runtime.ArrayArgumentMetadata{
		ElementDefault: metadataDefault,
		Bounds:         bounds,
	}
	tx := &panicReleaseStageArrayTransaction{bridgeTestTransaction: &bridgeTestTransaction{}}
	adapter := &publicHostArgumentTransactionAdapter{transaction: tx}

	baselineRetains, baselineReleases := owner.retainCalls, owner.releases
	owner.releaseFailures = 1 // Fail the first callback-snapshot release only.

	err = adapter.StageArray(context.Background(), runtime.HostArgumentTransactionLocation{
		Identity: "sheet1!A1",
		Handle:   &struct{}{},
	}, source, metadata)
	if err == nil || !strings.Contains(err.Error(), "injected StageArray panic") {
		t.Fatalf("StageArray error = %v, want callback panic", err)
	}
	if tx.stageCalls != 1 {
		t.Fatalf("Host StageArray callback calls = %d, want 1 before panic", tx.stageCalls)
	}
	if owner.retainCalls-baselineRetains != 4 {
		t.Fatalf("callback snapshot Retain delta = %d, want 4 nested object edges", owner.retainCalls-baselineRetains)
	}
	if owner.releases-baselineReleases != 3 {
		t.Fatalf("callback snapshot Release delta = %d, want 3 successful releases with one pending", owner.releases-baselineReleases)
	}
	if got := len(adapter.pendingStageCleanup); got != 1 {
		t.Fatalf("pending callback snapshot cleanup values = %d, want 1", got)
	}
	if tx.closeCalls != 0 {
		t.Fatalf("Host Close calls before cleanup retry = %d, want 0", tx.closeCalls)
	}

	if err := adapter.Close(); err != nil {
		t.Fatalf("adapter Close after callback panic and release failure: %v", err)
	}
	if owner.releases-baselineReleases != 4 {
		t.Fatalf("callback snapshot Release delta after retry = %d, want 4", owner.releases-baselineReleases)
	}
	if len(adapter.pendingStageCleanup) != 0 {
		t.Fatalf("pending callback snapshot cleanup values after retry = %d, want 0", len(adapter.pendingStageCleanup))
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Host Close calls after cleanup retry = %d, want 1", tx.closeCalls)
	}

	if err := runtime.CloseOwnedObjectReferences(source); err != nil {
		t.Fatalf("close source array: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(metadataDefault); err != nil {
		t.Fatalf("close metadata default: %v", err)
	}
	if owner.releases-baselineReleases != 8 {
		t.Fatalf("final Release delta = %d, want 8 (four callback and four source leases)", owner.releases-baselineReleases)
	}
}

func TestDependentStageSnapshotReleasePanicPreservesDependencyAndRetries(t *testing.T) {
	owner := &partialCloneFailureOwner{}
	snapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
	if err != nil {
		t.Fatalf("clone owned snapshot: %v", err)
	}
	baselineRetains, baselineReleases := owner.retainCalls, owner.releases

	registry := interpreter.NewCleanupDependencyRegistry()
	cloneRollback, err := registry.Register(hostCleanupOwnerClone)
	if err != nil {
		t.Fatalf("register Clone Rollback prerequisite: %v", err)
	}
	stageSnapshot, err := registry.Register(hostCleanupOwnerDependentStage)
	if err != nil {
		t.Fatalf("register dependent Stage snapshot: %v", err)
	}
	if err := registry.AddCleanupDependency(cloneRollback, stageSnapshot); err != nil {
		t.Fatalf("link Clone Rollback to dependent Stage snapshot: %v", err)
	}
	adapter := &publicHostArgumentTransactionAdapter{
		pendingDependentStageCleanup: []runtime.Variant{snapshot},
		pendingDependentStageCleanupTokens: []*interpreter.CleanupDependencyToken{stageSnapshot},
		cleanupDependencies: registry,
	}
	owner.releasePanics = 1

	if err := adapter.retryPendingDependentStageCleanup(); !errors.Is(err, interpreter.ErrCleanupDependencyBlocked) {
		t.Fatalf("dependent snapshot cleanup before Clone Rollback = %v, want dependency blocked", err)
	}
	if owner.releases != baselineReleases || stageSnapshot.Owner() != hostCleanupOwnerDependentStage {
		t.Fatalf("blocked cleanup changed lease/owner: releases=%d owner=%q", owner.releases-baselineReleases, stageSnapshot.Owner())
	}

	if !cloneRollback.Complete() {
		t.Fatal("complete Clone Rollback prerequisite")
	}
	if err := adapter.retryPendingDependentStageCleanup(); err == nil || !strings.Contains(err.Error(), "Release panicked") {
		t.Fatalf("first dependent snapshot cleanup = %v, want Release panic", err)
	}
	if owner.releases != baselineReleases || stageSnapshot.Owner() != hostCleanupOwnerDependentStage {
		t.Fatalf("panic retry lost lease or owner: releases=%d owner=%q", owner.releases-baselineReleases, stageSnapshot.Owner())
	}
	if got := len(adapter.pendingDependentStageCleanup); got != 1 {
		t.Fatalf("pending dependent Stage snapshots after panic = %d, want 1", got)
	}
	if got := registry.PendingFor(hostCleanupOwnerDependentStage); got != 1 {
		t.Fatalf("dependent Stage obligations after panic = %d, want 1", got)
	}

	if err := adapter.retryPendingDependentStageCleanup(); err != nil {
		t.Fatalf("second dependent snapshot cleanup: %v", err)
	}
	if owner.releases-baselineReleases != 1 {
		t.Fatalf("successful dependent snapshot releases = %d, want exactly 1", owner.releases-baselineReleases)
	}
	if registry.Pending() != 0 || len(adapter.pendingDependentStageCleanup) != 0 {
		t.Fatalf("cleanup did not converge: pending tokens=%d queue=%d", registry.Pending(), len(adapter.pendingDependentStageCleanup))
	}
	if err := runtime.CloseOwnedObjectReferences(snapshot); err != nil {
		t.Fatalf("closing already released snapshot should be idempotent: %v", err)
	}
	if owner.releases-baselineReleases != 1 {
		t.Fatalf("snapshot was released more than once: %d", owner.releases-baselineReleases)
	}
}

type completionRaceStageOwner struct {
	onClose func()
	calls int
	failFirst bool
}

type completionRaceStageLease struct {
	owner *completionRaceStageOwner
	closed bool
}

func (owner *completionRaceStageOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &completionRaceStageLease{owner: owner}, nil
}

func (lease *completionRaceStageLease) Close() error {
	if lease.closed {
		return nil
	}
	lease.owner.calls++
	if lease.owner.failFirst && lease.owner.calls == 1 {
		return errors.New("injected initial clone rollback release failure")
	}
	if lease.owner.onClose != nil {
		lease.owner.onClose()
	}
	lease.closed = true
	return nil
}

func TestStageSnapshotTokenCompletionBlockRetainsRetryQueueEntry(t *testing.T) {
	for _, queue := range []string{"stage", "dependent-stage"} {
		t.Run(queue, func(t *testing.T) {
			owner := &completionRaceStageOwner{}
			snapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
			if err != nil {
				t.Fatalf("clone snapshot: %v", err)
			}
			registry := interpreter.NewCleanupDependencyRegistry()
			var token *interpreter.CleanupDependencyToken
			var blocker *interpreter.CleanupDependencyToken
			if queue == "stage" {
				token, err = registry.Register(hostCleanupOwnerStage)
			} else {
				token, err = registry.Register(hostCleanupOwnerDependentStage)
			}
			if err != nil {
				t.Fatalf("register snapshot token: %v", err)
			}
			blocker, err = registry.Register("test.completion-blocker")
			if err != nil {
				t.Fatalf("register completion blocker: %v", err)
			}
			owner.onClose = func() {
				if err := registry.AddCleanupDependency(blocker, token); err != nil {
					panic(err)
				}
			}
			adapter := &publicHostArgumentTransactionAdapter{cleanupDependencies: registry}
			if queue == "stage" {
				adapter.pendingStageCleanup = []runtime.Variant{snapshot}
				adapter.pendingStageCleanupTokens = []*interpreter.CleanupDependencyToken{token}
			} else {
				adapter.pendingDependentStageCleanup = []runtime.Variant{snapshot}
				adapter.pendingDependentStageCleanupTokens = []*interpreter.CleanupDependencyToken{token}
			}

			var firstErr error
			if queue == "stage" {
				firstErr = adapter.retryPendingStageCleanup()
			} else {
				firstErr = adapter.retryPendingDependentStageCleanup()
			}
			if !errors.Is(firstErr, interpreter.ErrCleanupDependencyBlocked) {
				t.Fatalf("first cleanup error = %v, want blocked completion", firstErr)
			}
			if token.Owner() != func() string {
					if queue == "stage" { return hostCleanupOwnerStage }
					return hostCleanupOwnerDependentStage
				}() {
				t.Fatalf("token owner after blocked completion = %q", token.Owner())
				}
			if owner.calls != 1 {
				t.Fatalf("native Release calls after first pass = %d, want 1", owner.calls)
			}
			if queue == "stage" && len(adapter.pendingStageCleanup) != 1 {
				t.Fatalf("Stage queue entries after blocked completion = %d, want 1", len(adapter.pendingStageCleanup))
			}
			if queue == "dependent-stage" && len(adapter.pendingDependentStageCleanup) != 1 {
				t.Fatalf("dependent Stage queue entries after blocked completion = %d, want 1", len(adapter.pendingDependentStageCleanup))
			}

			if !blocker.Complete() {
				t.Fatal("complete re-entrant dependency blocker")
			}
			if queue == "stage" {
				err = adapter.retryPendingStageCleanup()
			} else {
				err = adapter.retryPendingDependentStageCleanup()
			}
			if err != nil {
				t.Fatalf("retry after blocker completion: %v", err)
			}
			if registry.Pending() != 0 {
				t.Fatalf("pending registry obligations = %d, want 0", registry.Pending())
			}
			if owner.calls != 1 {
				t.Fatalf("native Release calls after retry = %d, want exactly 1", owner.calls)
			}
		})
	}
}

type completionRaceFailRetainOwner struct{}

func (completionRaceFailRetainOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return nil, errors.New("injected terminal Retain failure")
}

func TestCloneRollbackTokenCompletionBlockRetainsRetryQueueEntry(t *testing.T) {
	owner := &completionRaceStageOwner{failFirst: true}
	source := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(owner),
		runtime.ObjectValue(completionRaceFailRetainOwner{}),
	})
	_, cloneErr := runtime.CloneOwnedObjectReferences(source)
	if cloneErr == nil {
		t.Fatal("partial clone error = nil, want failed Retain")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &pending) || pending == nil {
		t.Fatalf("partial clone error = %v, want pending rollback handle", cloneErr)
	}

	registry := interpreter.NewCleanupDependencyRegistry()
	adapter := &publicHostArgumentTransactionAdapter{cleanupDependencies: registry}
	token, retainErr := adapter.retainPendingCloneCleanup(cloneErr)
	if retainErr != nil || token == nil {
		t.Fatalf("retain pending clone cleanup token = %v, err=%v", token, retainErr)
	}
	blocker, err := registry.Register("test.clone-completion-blocker")
	if err != nil {
		t.Fatalf("register completion blocker: %v", err)
	}
	owner.onClose = func() {
		if err := registry.AddCleanupDependency(blocker, token); err != nil {
			panic(err)
		}
	}

	if err := adapter.retryPendingCloneCleanup(); !errors.Is(err, interpreter.ErrCleanupDependencyBlocked) {
		t.Fatalf("first clone cleanup retry = %v, want blocked token completion", err)
	}
	if token.Owner() != hostCleanupOwnerClone || len(adapter.pendingCloneCleanup) != 1 {
		t.Fatalf("clone retry ownership/queue = %q/%d, want %q/1", token.Owner(), len(adapter.pendingCloneCleanup), hostCleanupOwnerClone)
	}
	if owner.calls != 2 {
		t.Fatalf("native Release calls after first retry = %d, want 2 (initial failure and successful release)", owner.calls)
	}

	if !blocker.Complete() {
		t.Fatal("complete re-entrant dependency blocker")
	}
	if err := adapter.retryPendingCloneCleanup(); err != nil {
		t.Fatalf("clone cleanup retry after blocker completion: %v", err)
	}
	if registry.Pending() != 0 || len(adapter.pendingCloneCleanup) != 0 {
		t.Fatalf("clone cleanup did not converge: registry=%d queue=%d", registry.Pending(), len(adapter.pendingCloneCleanup))
	}
	if owner.calls != 2 {
		t.Fatalf("native Release calls after idempotent retry = %d, want 2", owner.calls)
	}
}

func TestDependentStageSiblingCleanupFailureDoesNotRepeatSuccessfulRelease(t *testing.T) {
	registry := interpreter.NewCleanupDependencyRegistry()
	cloneRollback, err := registry.Register(hostCleanupOwnerClone)
	if err != nil {
		t.Fatalf("register Clone Rollback prerequisite: %v", err)
	}
	failingOwner := &completionRaceStageOwner{failFirst: true}
	successOwner := &completionRaceStageOwner{}
	failingSnapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(failingOwner))
	if err != nil {
		t.Fatalf("clone failing dependent snapshot: %v", err)
	}
	successSnapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(successOwner))
	if err != nil {
		t.Fatalf("clone successful dependent snapshot: %v", err)
	}
	failingToken, err := registry.Register(hostCleanupOwnerDependentStage)
	if err != nil {
		t.Fatalf("register failing dependent token: %v", err)
	}
	successToken, err := registry.Register(hostCleanupOwnerDependentStage)
	if err != nil {
		t.Fatalf("register successful dependent token: %v", err)
	}
	if err := registry.AddCleanupDependency(failingToken, cloneRollback); err != nil {
		t.Fatalf("link failing dependent to Clone Rollback: %v", err)
	}
	if err := registry.AddCleanupDependency(successToken, cloneRollback); err != nil {
		t.Fatalf("link successful dependent to Clone Rollback: %v", err)
	}
	adapter := &publicHostArgumentTransactionAdapter{
		pendingDependentStageCleanup: []runtime.Variant{failingSnapshot, successSnapshot},
		pendingDependentStageCleanupTokens: []*interpreter.CleanupDependencyToken{failingToken, successToken},
		cleanupDependencies: registry,
	}

	firstErr := adapter.retryPendingDependentStageCleanup()
	if firstErr == nil || !strings.Contains(firstErr.Error(), "injected initial clone rollback release failure") {
		t.Fatalf("first sibling cleanup error = %v, want injected failure from one sibling", firstErr)
	}
	if len(adapter.pendingDependentStageCleanup) != 1 || len(adapter.pendingDependentStageCleanupTokens) != 1 {
		t.Fatalf("remaining sibling queue/token lengths = %d/%d, want 1/1", len(adapter.pendingDependentStageCleanup), len(adapter.pendingDependentStageCleanupTokens))
	}
	if failingToken.Owner() != hostCleanupOwnerDependentStage || successToken.Owner() != "" {
		t.Fatalf("sibling token owners after partial pass = failing:%q successful:%q", failingToken.Owner(), successToken.Owner())
	}
	if failingOwner.calls != 1 || successOwner.calls != 1 {
		t.Fatalf("native Release calls after partial pass = failing:%d successful:%d, want 1/1", failingOwner.calls, successOwner.calls)
	}
	if cloneRollback.CanComplete() {
		t.Fatal("Clone Rollback became completable while one dependent sibling remains")
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invariant after partial sibling failure: %v", err)
	}

	if err := adapter.retryPendingDependentStageCleanup(); err != nil {
		t.Fatalf("retry remaining sibling: %v", err)
	}
	if failingOwner.calls != 2 || successOwner.calls != 1 {
		t.Fatalf("native Release calls after retry = failing:%d successful:%d, want 2/1", failingOwner.calls, successOwner.calls)
	}
	if registry.Pending() != 1 || !cloneRollback.CanComplete() {
		t.Fatalf("registry after sibling drain = pending %d, Clone Rollback ready=%v; want 1/true", registry.Pending(), cloneRollback.CanComplete())
	}
	if !cloneRollback.Complete() {
		t.Fatal("complete Clone Rollback after all dependent siblings drained")
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invariant after final drain: %v", err)
	}
	if registry.Pending() != 0 {
		t.Fatalf("pending obligations after final drain = %d, want 0", registry.Pending())
	}
	if err := runtime.CloseOwnedObjectReferences(failingSnapshot); err != nil {
		t.Fatalf("idempotently close failed snapshot after retry: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(successSnapshot); err != nil {
		t.Fatalf("idempotently close successful snapshot: %v", err)
	}
	if failingOwner.calls != 2 || successOwner.calls != 1 {
		t.Fatalf("final native Release calls = failing:%d successful:%d, want exactly 2/1", failingOwner.calls, successOwner.calls)
	}
}

func TestStageCleanupRetriesMultiLayerDependencyDAGInOrderAcrossFailures(t *testing.T) {
	registry := interpreter.NewCleanupDependencyRegistry()
	owners := []*completionRaceStageOwner{
		{failFirst: true},
		{failFirst: true},
		{failFirst: true},
	}
	snapshots := make([]runtime.Variant, len(owners))
	tokens := make([]*interpreter.CleanupDependencyToken, len(owners))
	for i, owner := range owners {
		snapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
		if err != nil {
			t.Fatalf("clone snapshot %d: %v", i, err)
		}
		snapshots[i] = snapshot
		token, err := registry.Register(hostCleanupOwnerStage)
		if err != nil {
			t.Fatalf("register Stage token %d: %v", i, err)
		}
		tokens[i] = token
	}
	// A must be released before B, and B before C. Queue order deliberately
	// differs from the first eligible cleanup order (the retry helper scans
	// from the tail and relies on the dependency graph, not slice position).
	if err := registry.AddCleanupDependency(tokens[0], tokens[1]); err != nil {
		t.Fatalf("link A before B: %v", err)
	}
	if err := registry.AddCleanupDependency(tokens[1], tokens[2]); err != nil {
		t.Fatalf("link B before C: %v", err)
	}
	adapter := &publicHostArgumentTransactionAdapter{
		pendingStageCleanup: snapshots,
		pendingStageCleanupTokens: tokens,
		cleanupDependencies: registry,
	}

	wantCalls := [][]int{
		{1, 0, 0},
		{2, 0, 0},
		{2, 1, 0},
		{2, 2, 0},
		{2, 2, 1},
		{2, 2, 2},
	}
	wantQueues := []int{3, 2, 2, 1, 1, 0}
	for pass := range wantCalls {
		err := adapter.retryPendingStageCleanup()
		if pass%2 == 0 {
			if err == nil || !strings.Contains(err.Error(), "injected initial clone rollback release failure") {
				t.Fatalf("pass %d error = %v, want the next eligible node's injected failure", pass+1, err)
			}
		} else if err != nil {
			t.Fatalf("pass %d error = %v, want successful cleanup of the next DAG node", pass+1, err)
		}
		for i, want := range wantCalls[pass] {
			if owners[i].calls != want {
				t.Fatalf("pass %d: node %d native Release calls = %d, want %d", pass+1, i, owners[i].calls, want)
			}
		}
		if got := len(adapter.pendingStageCleanup); got != wantQueues[pass] {
			t.Fatalf("pass %d: pending Stage entries = %d, want %d", pass+1, got, wantQueues[pass])
		}
		completed := pass / 2
		if pass%2 == 1 {
			completed++
		}
		for i, token := range tokens {
			wantOwner := hostCleanupOwnerStage
			if i < completed {
				wantOwner = ""
			}
			if got := token.Owner(); got != wantOwner {
				t.Fatalf("pass %d: token %d owner = %q, want %q", pass+1, i, got, wantOwner)
			}
		}
		if err := registry.Validate(); err != nil {
			t.Fatalf("pass %d: dependency registry invariant: %v", pass+1, err)
		}
	}
	if registry.Pending() != 0 {
		t.Fatalf("pending dependency tokens after DAG drain = %d, want 0", registry.Pending())
	}
	for i, snapshot := range snapshots {
		if err := runtime.CloseOwnedObjectReferences(snapshot); err != nil {
			t.Fatalf("idempotently close snapshot %d: %v", i, err)
		}
	}
	for i, owner := range owners {
		if owner.calls != 2 {
			t.Fatalf("final native Release calls for node %d = %d, want exactly 2", i, owner.calls)
		}
	}
}

func TestStageCleanupRetriesForkJoinDependencyDAGAcrossFailures(t *testing.T) {
	registry := interpreter.NewCleanupDependencyRegistry()
	// Root waits for both branches; the leaf waits for both branches. This
	// forms a diamond: root <- branch A/B <- leaf.
	owners := []*completionRaceStageOwner{
		{failFirst: true}, // root
		{failFirst: true}, // branch A
		{failFirst: true}, // branch B
		{failFirst: true}, // leaf
	}
	snapshots := make([]runtime.Variant, len(owners))
	tokens := make([]*interpreter.CleanupDependencyToken, len(owners))
	for i, owner := range owners {
		snapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
		if err != nil {
			t.Fatalf("clone diamond snapshot %d: %v", i, err)
		}
		snapshots[i] = snapshot
		token, err := registry.Register(hostCleanupOwnerStage)
		if err != nil {
			t.Fatalf("register diamond token %d: %v", i, err)
		}
		tokens[i] = token
	}
	for _, branch := range []int{1, 2} {
		if err := registry.AddCleanupDependency(tokens[0], tokens[branch]); err != nil {
			t.Fatalf("link root to branch %d: %v", branch, err)
		}
		if err := registry.AddCleanupDependency(tokens[branch], tokens[3]); err != nil {
			t.Fatalf("link branch %d to leaf: %v", branch, err)
		}
	}
	adapter := &publicHostArgumentTransactionAdapter{
		pendingStageCleanup: snapshots,
		pendingStageCleanupTokens: tokens,
		cleanupDependencies: registry,
	}
	wantCalls := [][]int{
		{0, 0, 0, 1},
		{0, 0, 1, 2},
		{0, 1, 2, 2},
		{1, 2, 2, 2},
		{2, 2, 2, 2},
	}
	wantQueues := []int{4, 3, 2, 1, 0}
	for pass := range wantCalls {
		err := adapter.retryPendingStageCleanup()
		if pass < 4 {
			if err == nil || !strings.Contains(err.Error(), "injected initial clone rollback release failure") {
				t.Fatalf("pass %d error = %v, want one eligible diamond node failure", pass+1, err)
			}
		} else if err != nil {
			t.Fatalf("final diamond pass error = %v, want nil", err)
		}
		for i, want := range wantCalls[pass] {
			if owners[i].calls != want {
				t.Fatalf("pass %d: diamond node %d release calls = %d, want %d", pass+1, i, owners[i].calls, want)
			}
		}
		if got := len(adapter.pendingStageCleanup); got != wantQueues[pass] {
			t.Fatalf("pass %d: pending diamond queue = %d, want %d", pass+1, got, wantQueues[pass])
		}
		if err := registry.Validate(); err != nil {
			t.Fatalf("pass %d: diamond registry invariant: %v", pass+1, err)
		}
	}
	if registry.Pending() != 0 {
		t.Fatalf("pending diamond tokens = %d, want 0", registry.Pending())
	}
	for i, snapshot := range snapshots {
		if err := runtime.CloseOwnedObjectReferences(snapshot); err != nil {
			t.Fatalf("idempotently close diamond snapshot %d: %v", i, err)
		}
	}
}

func TestStageSnapshotReleasePanicRetainsQueueAndRetries(t *testing.T) {
	owner := &completionRaceStageOwner{}
	var panicOnce = true
	owner.onClose = func() {
		if panicOnce {
			panicOnce = false
			panic("injected native Release panic")
		}
	}
	snapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
	if err != nil {
		t.Fatalf("clone panic snapshot: %v", err)
	}
	registry := interpreter.NewCleanupDependencyRegistry()
	token, err := registry.Register(hostCleanupOwnerStage)
	if err != nil {
		t.Fatalf("register panic snapshot token: %v", err)
	}
	adapter := &publicHostArgumentTransactionAdapter{
		pendingStageCleanup: []runtime.Variant{snapshot},
		pendingStageCleanupTokens: []*interpreter.CleanupDependencyToken{token},
		cleanupDependencies: registry,
	}
	firstErr := adapter.retryPendingStageCleanup()
	if firstErr == nil || !strings.Contains(firstErr.Error(), "injected native Release panic") {
		t.Fatalf("first cleanup error = %v, want recovered native Release panic", firstErr)
	}
	if token.Owner() != hostCleanupOwnerStage || len(adapter.pendingStageCleanup) != 1 {
		t.Fatalf("panic recovery lost queue ownership: owner=%q queue=%d", token.Owner(), len(adapter.pendingStageCleanup))
	}
	if owner.calls != 1 {
		t.Fatalf("native Release calls after panic = %d, want 1", owner.calls)
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invariant after recovered panic: %v", err)
	}
	if err := adapter.retryPendingStageCleanup(); err != nil {
		t.Fatalf("retry after recovered panic: %v", err)
	}
	if owner.calls != 2 || registry.Pending() != 0 || len(adapter.pendingStageCleanup) != 0 {
		t.Fatalf("panic retry did not converge: calls=%d pending=%d queue=%d", owner.calls, registry.Pending(), len(adapter.pendingStageCleanup))
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invariant after panic retry: %v", err)
	}
}

func TestCrossQueueCloneRollbackPrerequisiteBlocksDependentStageUntilRetry(t *testing.T) {
	cloneOwner := &completionRaceStageOwner{failFirst: true}
	cloneSource := runtime.Array([]runtime.Variant{
		runtime.ObjectValue(cloneOwner),
		runtime.ObjectValue(completionRaceFailRetainOwner{}),
	})
	_, cloneErr := runtime.CloneOwnedObjectReferences(cloneSource)
	if cloneErr == nil {
		t.Fatal("partial clone error = nil, want pending rollback handle")
	}
	var handle *runtime.PendingObjectReferenceCleanup
	if !errors.As(cloneErr, &handle) || handle == nil {
		t.Fatalf("partial clone error = %v, want pending rollback handle", cloneErr)
	}
	dependentOwner := &completionRaceStageOwner{}
	dependentSnapshot, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(dependentOwner))
	if err != nil {
		t.Fatalf("clone dependent Stage snapshot: %v", err)
	}

	registry := interpreter.NewCleanupDependencyRegistry()
	adapter := &publicHostArgumentTransactionAdapter{cleanupDependencies: registry}
	cloneToken, retainErr := adapter.retainPendingCloneCleanup(cloneErr)
	if retainErr != nil || cloneToken == nil {
		t.Fatalf("retain clone rollback cleanup: token=%v err=%v", cloneToken, retainErr)
	}
	if err := adapter.retainPendingDependentStageCleanup(dependentSnapshot, cloneToken); err != nil {
		t.Fatalf("retain dependent Stage cleanup: %v", err)
	}
	dependentToken := adapter.pendingDependentStageCleanupTokens[0]

	// A dependent Stage snapshot cannot be released until its Clone Rollback
	// prerequisite has completed, even though it lives in a separate queue.
	if err := adapter.retryPendingDependentStageCleanup(); !errors.Is(err, interpreter.ErrCleanupDependencyBlocked) {
		t.Fatalf("dependent Stage retry before Clone Rollback = %v, want dependency blocked", err)
	}
	if dependentToken.Owner() != hostCleanupOwnerDependentStage || dependentOwner.calls != 0 {
		t.Fatalf("blocked dependent Stage was mutated: owner=%q releases=%d", dependentToken.Owner(), dependentOwner.calls)
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invariant while cross-queue dependency is blocked: %v", err)
	}

	if err := adapter.retryPendingCloneCleanup(); err == nil || !strings.Contains(err.Error(), "injected initial clone rollback release failure") {
		t.Fatalf("first Clone Rollback retry = %v, want injected failure", err)
	}
	if cloneToken.Owner() != hostCleanupOwnerClone || len(adapter.pendingCloneCleanup) != 1 {
		t.Fatalf("failed Clone Rollback ownership/queue = %q/%d", cloneToken.Owner(), len(adapter.pendingCloneCleanup))
	}
	if err := adapter.retryPendingDependentStageCleanup(); !errors.Is(err, interpreter.ErrCleanupDependencyBlocked) {
		t.Fatalf("dependent Stage retry while Clone Rollback remains pending = %v, want blocked", err)
	}

	if err := adapter.retryPendingCloneCleanup(); err != nil {
		t.Fatalf("second Clone Rollback retry: %v", err)
	}
	if cloneOwner.calls != 2 || registry.Pending() != 1 {
		t.Fatalf("Clone Rollback completion state: releases=%d pending=%d, want 2/1", cloneOwner.calls, registry.Pending())
	}
	if err := adapter.retryPendingDependentStageCleanup(); err != nil {
		t.Fatalf("dependent Stage retry after Clone Rollback completion: %v", err)
	}
	if dependentOwner.calls != 1 || len(adapter.pendingDependentStageCleanup) != 0 || registry.Pending() != 0 {
		t.Fatalf("cross-queue cleanup did not converge: dependent releases=%d queue=%d pending=%d", dependentOwner.calls, len(adapter.pendingDependentStageCleanup), registry.Pending())
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry invariant after cross-queue cleanup: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(dependentSnapshot); err != nil {
		t.Fatalf("idempotently close dependent snapshot: %v", err)
	}
	if dependentOwner.calls != 1 {
		t.Fatalf("dependent Stage released more than once: %d", dependentOwner.calls)
	}
}

