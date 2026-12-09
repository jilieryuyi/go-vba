package interpreter

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type reentrantCloneCleanupLease struct {
	close func() error
}

func (l *reentrantCloneCleanupLease) Close() error {
	if l == nil || l.close == nil {
		return nil
	}
	return l.close()
}

type reentrantCloneCleanupOwner struct {
	retainErr error
	lease     runtime.ObjectReferenceLease
}

func (o *reentrantCloneCleanupOwner) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return o.lease, o.retainErr
}

func pendingCloneCleanupForTest(t *testing.T, lease runtime.ObjectReferenceLease) error {
	t.Helper()
	owner := &reentrantCloneCleanupOwner{
		retainErr: errors.New("injected retain failure"),
		lease:     lease,
	}
	_, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(owner))
	if err == nil {
		t.Fatal("CloneOwnedObjectReferences error = nil, want rollback cleanup error")
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(err, &pending) {
		t.Fatalf("CloneOwnedObjectReferences error = %T (%v), want pending cleanup", err, err)
	}
	return err
}

func TestEnvironmentClosePreservesReentrantPendingCloneCleanup(t *testing.T) {
	env := NewEnvironment()
	var events []string
	outerCalls := 0
	nestedCalls := 0
	nestedRegistered := false

	var nestedErr error
	outerLease := &reentrantCloneCleanupLease{close: func() error {
		outerCalls++
		switch outerCalls {
		case 1:
			return errors.New("outer initial rollback failure")
		case 2:
			events = append(events, "outer-retry")
			if !nestedRegistered {
				nestedRegistered = true
				nestedLease := &reentrantCloneCleanupLease{close: func() error {
					nestedCalls++
					if nestedCalls == 1 {
						events = append(events, "nested-initial")
						return errors.New("nested initial rollback failure")
					}
					events = append(events, "nested-retry")
					return nil
				}}
				nestedErr = pendingCloneCleanupForTest(t, nestedLease)
				env.retainPendingCloneCleanup(nestedErr)
			}
			return errors.New("outer retry failure")
		default:
			events = append(events, "outer-final")
			return nil
		}
	}}
	env.retainPendingCloneCleanup(pendingCloneCleanupForTest(t, outerLease))
	// Ignore the initial rollback attempts performed while constructing the
	// pending handles; only teardown/retry order is relevant below.
	events = nil

	if err := env.Close(); err == nil {
		t.Fatal("first Close should retain both failed cleanup obligations")
	}
	if got := len(env.pendingCloneCleanup); got != 2 {
		t.Fatalf("pending clone cleanups after first Close = %d, want 2", got)
	}
	if want := []string{"outer-retry", "nested-initial"}; fmt.Sprint(events) != fmt.Sprint(want) {
		t.Fatalf("first Close events = %v, want %v", events, want)
	}

	events = nil
	if err := env.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if got := len(env.pendingCloneCleanup); got != 0 {
		t.Fatalf("pending clone cleanups after retry = %d, want 0", got)
	}
	if want := []string{"outer-final", "nested-retry"}; fmt.Sprint(events) != fmt.Sprint(want) {
		t.Fatalf("second Close events = %v, want %v", events, want)
	}
}

func TestEvaluationContextRetainsRootForCallbackEnqueuedCloneRollback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.rootVariables
	outerCalls, nestedCalls := 0, 0
	nestedRegistered := false

	outerLease := &reentrantCloneCleanupLease{close: func() error {
		outerCalls++
		switch outerCalls {
		case 1:
			return errors.New("outer initial rollback failure")
		case 2:
			if !nestedRegistered {
				nestedRegistered = true
				nestedLease := &reentrantCloneCleanupLease{close: func() error {
					nestedCalls++
					if nestedCalls == 1 {
						return errors.New("nested initial rollback failure")
					}
					return nil
				}}
				root.retainPendingCloneCleanup(pendingCloneCleanupForTest(t, nestedLease))
			}
			return errors.New("outer retry failure")
		default:
			return nil
		}
	}}
	root.retainPendingCloneCleanup(pendingCloneCleanupForTest(t, outerLease))

	if err := ctx.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first context Close error = %v, want ErrEnvironmentCleanupPending", err)
	}
	if ctx.closed || ctx.rootVariables != root || !root.closed || len(root.pendingCloneCleanup) != 2 {
		t.Fatalf("first close state: closed=%v rootRetained=%v rootClosed=%v pending=%d",
			ctx.closed, ctx.rootVariables == root, root.closed, len(root.pendingCloneCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close: %v", err)
	}
	if !ctx.closed || len(root.pendingCloneCleanup) != 0 || outerCalls != 3 || nestedCalls != 2 {
		t.Fatalf("retry state: closed=%v pending=%d outer=%d nested=%d, want true/0/3/2",
			ctx.closed, len(root.pendingCloneCleanup), outerCalls, nestedCalls)
	}
}

func TestEvaluationContextDeduplicatesRepeatedPendingCloneCleanupHandoff(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		if releaseCalls == 1 {
			return errors.New("initial clone rollback release failure")
		}
		// The context queue is detached while Retry invokes this callback.
		// Diagnostics must still discover the retained handle and its in-flight
		// resource through the deduplication set.
		diagnostics := ctx.CleanupDiagnostics()
		if diagnostics.CloneCleanupHandles != 1 ||
			diagnostics.CloneCleanupPendingReferences != 1 ||
			diagnostics.CloneCleanupRetryingHandles != 1 ||
			diagnostics.CloneCleanupCompletedHandles != 0 {
			t.Fatalf("in-flight clone cleanup diagnostics = handles:%d refs:%d retrying:%d complete:%d, want 1/1/1/0",
				diagnostics.CloneCleanupHandles, diagnostics.CloneCleanupPendingReferences,
				diagnostics.CloneCleanupRetryingHandles, diagnostics.CloneCleanupCompletedHandles)
		}
		return nil
	}}
	pending := pendingCloneCleanupForTest(t, lease)

	ctx.retainPendingCloneCleanup(pending)
	ctx.retainPendingCloneCleanup(pending)
	if got := len(ctx.pendingCloneCleanup); got != 1 {
		t.Fatalf("duplicate handoff queued %d handles, want exactly one", got)
	}
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerCloneRollback); got != 1 {
		t.Fatalf("clone rollback dependency count=%d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should retry the single retained handle: %v", err)
	}
	if releaseCalls != 2 || len(ctx.pendingCloneCleanup) != 0 || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("final state: release calls=%d queued=%d dependencies=%d, want 2/0/0",
			releaseCalls, len(ctx.pendingCloneCleanup), ctx.cleanupDependencies.Pending())
	}
	diagnostics := ctx.CleanupDiagnostics()
	if diagnostics.CloneCleanupHandles != 0 || diagnostics.CloneCleanupPendingReferences != 0 ||
		diagnostics.CloneCleanupRetryingHandles != 0 || diagnostics.CloneCleanupCompletedHandles != 0 {
		t.Fatalf("completed clone cleanup diagnostics = handles:%d refs:%d retrying:%d complete:%d, want 0/0/0/0",
			diagnostics.CloneCleanupHandles, diagnostics.CloneCleanupPendingReferences,
			diagnostics.CloneCleanupRetryingHandles, diagnostics.CloneCleanupCompletedHandles)
	}
}

func TestEnvironmentDeduplicatesRepeatedPendingCloneCleanupHandoff(t *testing.T) {
	env := NewEnvironment()
	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		if releaseCalls == 1 {
			return errors.New("initial environment clone rollback failure")
		}
		return nil
	}}
	pending := pendingCloneCleanupForTest(t, lease)

	env.retainPendingCloneCleanup(pending)
	env.retainPendingCloneCleanup(pending)
	if got := len(env.pendingCloneCleanup); got != 1 {
		t.Fatalf("environment queued %d duplicate handles, want 1", got)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if releaseCalls != 2 || len(env.pendingCloneCleanup) != 0 {
		t.Fatalf("final state: releases=%d pending=%d, want 2/0", releaseCalls, len(env.pendingCloneCleanup))
	}
}

func TestVariableDeduplicatesRepeatedPendingCloneCleanupHandoff(t *testing.T) {
	cell := &variable{name: "item"}
	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		if releaseCalls == 1 {
			return errors.New("initial variable clone rollback failure")
		}
		return nil
	}}
	pending := pendingCloneCleanupForTest(t, lease)

	err := fmt.Errorf("first handoff: %w", pending)
	cell.retainPendingCloneCleanup(err)
	cell.retainPendingCloneCleanup(fmt.Errorf("second handoff: %w", pending))
	if got := len(cell.pendingCloneCleanup); got != 1 {
		t.Fatalf("variable queued %d duplicate handles, want 1", got)
	}
	if err := cell.retryObjectCleanup(); err != nil {
		t.Fatalf("retryObjectCleanup: %v", err)
	}
	if releaseCalls != 2 || len(cell.pendingCloneCleanup) != 0 {
		t.Fatalf("final state: releases=%d pending=%d, want 2/0", releaseCalls, len(cell.pendingCloneCleanup))
	}
}

func TestEvaluationContextClearsCloneCleanupDedupMarkerWithoutToken(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		if releaseCalls == 1 {
			return errors.New("initial clone rollback release failure")
		}
		return nil
	}}
	err := pendingCloneCleanupForTest(t, lease)
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(err, &pending) || pending == nil {
		t.Fatalf("pending cleanup handle unavailable: %v", err)
	}

	// Simulate a retained handle whose dependency token could not be created.
	ctx.cloneCleanupTokens[pending] = nil
	ctx.pendingCloneCleanup = append(ctx.pendingCloneCleanup, pending)

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if releaseCalls != 2 {
		t.Fatalf("release calls=%d, want 2", releaseCalls)
	}
	if _, retained := ctx.cloneCleanupTokens[pending]; retained {
		t.Fatal("successful cleanup left a stale nil-token deduplication marker")
	}
	if len(ctx.pendingCloneCleanup) != 0 {
		t.Fatalf("pending clone cleanup queue length=%d, want 0", len(ctx.pendingCloneCleanup))
	}
}


func TestEvaluationContextRetainsVariableCloneCleanupEnqueuedDuringRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	root := ctx.projectEnvironment()
	child, err := NewChildEnvironmentChecked(root)
	if err != nil {
		t.Fatalf("create child Environment: %v", err)
	}
	if err := child.Declare("item", runtime.Long(1), false); err != nil {
		t.Fatalf("Declare item: %v", err)
	}
	cell, err := child.findVariable("item")
	if err != nil {
		t.Fatalf("find item: %v", err)
	}
	ctx.modules["variable-reentrant-clone"] = &moduleRuntime{
		module:       &ast.Module{Name: "VariableReentrantClone"},
		variables:    child,
		staticLocals: make(map[string]*Environment),
	}

	outerCalls, nestedCalls := 0, 0
	nestedRegistered := false
	var outerPending *runtime.PendingObjectReferenceCleanup
	outerLease := &reentrantCloneCleanupLease{close: func() error {
		outerCalls++
		switch outerCalls {
		case 1:
			return errors.New("outer initial rollback failure")
		case 2:
			if !nestedRegistered {
				nestedRegistered = true
				nestedLease := &reentrantCloneCleanupLease{close: func() error {
					nestedCalls++
					if nestedCalls == 1 {
						return errors.New("nested initial rollback failure")
					}
					return nil
				}}
				nestedErr := pendingCloneCleanupForTest(t, nestedLease)
				var nestedPending *runtime.PendingObjectReferenceCleanup
				if !errors.As(nestedErr, &nestedPending) || nestedPending == nil {
					t.Fatalf("nested pending cleanup handle unavailable: %v", nestedErr)
				}
				cell.retainPendingCloneCleanup(nestedErr)
			}
			return errors.New("outer retry failure")
		default:
			return nil
		}
	}}
	outerErr := pendingCloneCleanupForTest(t, outerLease)
	if !errors.As(outerErr, &outerPending) || outerPending == nil {
		t.Fatalf("outer pending cleanup handle unavailable: %v", outerErr)
	}
	cell.retainPendingCloneCleanup(outerErr)

	if err := ctx.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("first context Close = %v, want ErrEnvironmentCleanupPending", err)
	}
	if outerCalls != 2 || nestedCalls != 1 || len(cell.pendingCloneCleanup) != 2 {
		t.Fatalf("first close: outer=%d nested=%d variable queue=%d, want 2/1/2",
			outerCalls, nestedCalls, len(cell.pendingCloneCleanup))
	}
	if _, retained := cell.pendingCloneCleanupSet[outerPending]; !retained {
		t.Fatal("failed outer cleanup lost its variable deduplication marker")
	}
	environmentToken := child.contextCleanupToken
	if environmentToken == nil || environmentToken.Owner() != cleanupOwnerEnvironmentRetry {
		t.Fatalf("child context token = %#v, want retry owner", environmentToken)
	}
	tokenID := environmentToken.ID()
	if got := ctx.cleanupDependencies.PendingFor(cleanupOwnerEnvironmentRetry); got != 1 {
		t.Fatalf("context retry token count=%d, want 1", got)
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("registry invariant after reentrant variable cleanup: %v", err)
	}
	if ctx.closed || ctx.modules["variable-reentrant-clone"].variables != child || child.closeComplete.Load() {
		t.Fatal("context detached or completed child while variable cleanup remained pending")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close: %v", err)
	}
	if outerCalls != 3 || nestedCalls != 2 || len(cell.pendingCloneCleanup) != 0 {
		t.Fatalf("second close: outer=%d nested=%d variable queue=%d, want 3/2/0",
			outerCalls, nestedCalls, len(cell.pendingCloneCleanup))
	}
	if _, retained := cell.pendingCloneCleanupSet[outerPending]; retained {
		t.Fatal("successful retry retained outer variable deduplication marker")
	}
	if child.contextCleanupToken != nil || environmentToken.ID() != tokenID || environmentToken.Owner() != "" {
		t.Fatal("successful child cleanup did not complete and detach the original context token")
	}
	if !ctx.closed || ctx.cleanupDependencies.Pending() != 0 {
		t.Fatalf("final context state: closed=%v pending tokens=%d, want true/0",
			ctx.closed, ctx.cleanupDependencies.Pending())
	}
	if err := ctx.cleanupDependencies.Validate(); err != nil {
		t.Fatalf("registry invariant after successful context cleanup: %v", err)
	}
}


func TestEnvironmentCloneCleanupDiagnosticsIncludeDetachedReentrantRetry(t *testing.T) {
	env := NewEnvironment()
	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		if releaseCalls == 1 {
			return errors.New("initial environment clone rollback failure")
		}
		handles, pending, retrying, completed, objectValues := env.cloneCleanupStatus()
		if handles != 1 || pending != 1 || retrying != 1 || completed != 0 || objectValues != 0 {
			t.Fatalf("reentrant Environment cleanup status = %d/%d/%d/%d/%d, want 1/1/1/0/0",
				handles, pending, retrying, completed, objectValues)
		}
		return nil
	}}
	pendingErr := pendingCloneCleanupForTest(t, lease)
	env.retainPendingCloneCleanup(pendingErr)

	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close: %v", err)
	}
	handles, pending, retrying, completed, objectValues := env.cloneCleanupStatus()
	if handles != 0 || pending != 0 || retrying != 0 || completed != 0 || objectValues != 0 {
		t.Fatalf("completed Environment cleanup status = %d/%d/%d/%d/%d, want all zero",
			handles, pending, retrying, completed, objectValues)
	}
	if releaseCalls != 2 {
		t.Fatalf("Host cleanup calls = %d, want initial failure plus one retry", releaseCalls)
	}
}

func TestEnvironmentCloneCleanupDiagnosticsIncludeOwnedCellOutsideOrder(t *testing.T) {
	env := NewEnvironment()
	cell := &variable{name: "detached", ownerEnvironment: env}
	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		if releaseCalls == 1 {
			return errors.New("initial detached variable clone rollback failure")
		}
		return nil
	}}
	pendingErr := pendingCloneCleanupForTest(t, lease)
	cell.retainPendingCloneCleanup(pendingErr)
	env.values["detached"] = cell

	handles, pending, retrying, completed, objectValues := env.cloneCleanupStatus()
	if handles != 1 || pending != 1 || retrying != 0 || completed != 0 || objectValues != 0 {
		t.Fatalf("detached owned-cell cleanup status = %d/%d/%d/%d/%d, want 1/1/0/0/0",
			handles, pending, retrying, completed, objectValues)
	}
	if releaseCalls != 1 {
		t.Fatalf("diagnostic snapshot invoked Host cleanup %d times, want no additional calls", releaseCalls)
	}
}


func TestEnvironmentCloseDeduplicatesCloneCleanupSharedWithOwnedVariable(t *testing.T) {
	env := NewEnvironment()
	cell := &variable{name: "shared", ownerEnvironment: env}
	env.values["shared"] = cell

	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		if releaseCalls == 1 {
			return errors.New("initial shared clone rollback failure")
		}
		return nil
	}}
	pendingErr := pendingCloneCleanupForTest(t, lease)

	// Model a cleanup handle observed by both the operation scope and the
	// variable that owns the affected cell. Both queues may contain the same
	// pointer, but Host cleanup must execute only once after the initial fail.
	cell.retainPendingCloneCleanup(pendingErr)
	env.retainPendingCloneCleanup(pendingErr)

	if err := env.Close(); err != nil {
		t.Fatalf("Environment Close: %v", err)
	}
	if releaseCalls != 2 {
		t.Fatalf("Host cleanup calls = %d, want 2 total (initial failure + one successful retry)", releaseCalls)
	}
	if len(cell.pendingCloneCleanup) != 0 || len(env.pendingCloneCleanup) != 0 {
		t.Fatalf("shared cleanup remained queued: variable=%d environment=%d",
			len(cell.pendingCloneCleanup), len(env.pendingCloneCleanup))
	}
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(pendingErr, &pending) || pending == nil {
		t.Fatalf("pending cleanup handle unavailable: %v", pendingErr)
	}
	if _, retained := cell.pendingCloneCleanupSet[pending]; retained {
		t.Fatal("variable retained completed shared cleanup handle")
	}
	if _, retained := env.pendingCloneCleanupSet[pending]; retained {
		t.Fatal("Environment retained completed shared cleanup handle")
	}
}


func TestEnvironmentCloseRetainsVariableCloneCleanupAfterReleasePanic(t *testing.T) {
	env := NewEnvironment()
	cell := &variable{name: "panic-retry", ownerEnvironment: env}
	env.values["panic-retry"] = cell

	releaseCalls := 0
	lease := &reentrantCloneCleanupLease{close: func() error {
		releaseCalls++
		switch releaseCalls {
		case 1:
			return errors.New("initial clone rollback failure")
		case 2:
			panic("injected Host Release panic")
		default:
			return nil
		}
	}}
	pendingErr := pendingCloneCleanupForTest(t, lease)
	var pending *runtime.PendingObjectReferenceCleanup
	if !errors.As(pendingErr, &pending) || pending == nil {
		t.Fatalf("pending cleanup handle unavailable: %v", pendingErr)
	}
	cell.retainPendingCloneCleanup(pendingErr)

	firstErr := env.Close()
	if firstErr == nil {
		t.Fatal("first Environment Close should report the recovered Host panic")
	}
	if env.closeComplete.Load() {
		t.Fatal("Environment marked close complete while Variable cleanup remained pending")
	}
	if len(cell.pendingCloneCleanup) != 1 || cell.pendingCloneCleanup[0] != pending {
		t.Fatalf("Variable did not retain the original pending handle after panic: %#v", cell.pendingCloneCleanup)
	}
	if _, retained := cell.pendingCloneCleanupSet[pending]; !retained {
		t.Fatal("Variable lost its deduplication marker after Host panic")
	}

	if err := env.Close(); err != nil {
		t.Fatalf("second Environment Close should retry successfully: %v", err)
	}
	if releaseCalls != 3 {
		t.Fatalf("Host Release calls = %d, want 3 (initial failure, panic, successful retry)", releaseCalls)
	}
	if !env.closeComplete.Load() || len(cell.pendingCloneCleanup) != 0 {
		t.Fatalf("final state: closeComplete=%v pending=%d, want true/0", env.closeComplete.Load(), len(cell.pendingCloneCleanup))
	}
	if _, retained := cell.pendingCloneCleanupSet[pending]; retained {
		t.Fatal("successful retry retained the completed cleanup marker")
	}
}
