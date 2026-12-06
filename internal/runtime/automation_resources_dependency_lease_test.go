package runtime

import (
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
)

func TestAutomationResourceScopeOwnAfterDuringActiveUseIsIncludedInClosePass(t *testing.T) {
	var scope AutomationResourceScope
	release, err := scope.BeginUse()
	if err != nil {
		t.Fatal(err)
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	waitForAutomationScopeClosing(t, &scope)

	var order []string
	prerequisite, err := scope.Own(func() error {
		order = append(order, "prerequisite")
		return nil
	})
	if err != nil {
		t.Fatalf("register prerequisite during active use: %v", err)
	}
	if _, err := scope.OwnAfter(func() error {
		order = append(order, "dependent")
		return nil
	}, prerequisite); err != nil {
		t.Fatalf("register dependent during active use: %v", err)
	}

	if len(order) != 0 {
		t.Fatalf("cleanup ran before lease release: %v", order)
	}
	release()
	if err := <-closeDone; err != nil {
		t.Fatalf("Close: %v", err)
	}
	if want := []string{"prerequisite", "dependent"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("cleanup order = %v, want %v", order, want)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
}

func TestAutomationResourceScopeDependencyFailureBlocksTransitiveDependents(t *testing.T) {
	transient := errors.New("root prerequisite failed once")
	rootAttempts := 0
	var calls atomic.Int32
	var order []string
	var scope AutomationResourceScope

	root, err := scope.Own(func() error {
		rootAttempts++
		order = append(order, "root")
		if rootAttempts == 1 {
			return transient
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	middle, err := scope.OwnAfter(func() error {
		calls.Add(1)
		order = append(order, "middle")
		return nil
	}, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scope.OwnAfter(func() error {
		calls.Add(1)
		order = append(order, "leaf")
		return nil
	}, middle); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.Own(func() error {
		order = append(order, "independent")
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := scope.Close(); !errors.Is(err, transient) || !errors.Is(err, ErrAutomationResourceDependencyPending) {
		t.Fatalf("first Close = %v, want root and dependency-pending errors", err)
	}
	if want := []string{"independent", "root"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("first-pass cleanup order = %v, want %v", order, want)
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("dependent cleanup calls after root failure = %d, want 0", got)
	}

	order = nil
	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if want := []string{"root", "middle", "leaf"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("retry cleanup order = %v, want %v", order, want)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("dependent cleanup calls after retry = %d, want 2", got)
	}
	if rootAttempts != 2 {
		t.Fatalf("root attempts = %d, want 2", rootAttempts)
	}
}

func TestAutomationResourceScopeOwnAfterRaceWithFinalLeaseReleaseIsAtomic(t *testing.T) {
	for iteration := 0; iteration < 128; iteration++ {
		var scope AutomationResourceScope
		release, err := scope.BeginUse()
		if err != nil {
			t.Fatal(err)
		}
		prerequisite, err := scope.Own(func() error { return nil })
		if err != nil {
			t.Fatal(err)
		}

		closeDone := make(chan error, 1)
		go func() { closeDone <- scope.Close() }()
		waitForAutomationScopeClosing(t, &scope)

		start := make(chan struct{})
		var registerErr error
		var dependentCalls atomic.Int32
		registerDone := make(chan struct{})
		go func() {
			<-start
			_, registerErr = scope.OwnAfter(func() error {
				dependentCalls.Add(1)
				return nil
			}, prerequisite)
			close(registerDone)
		}()
		go func() {
			<-start
			release()
		}()
		close(start)
		<-registerDone
		if err := <-closeDone; err != nil {
			t.Fatalf("iteration %d Close: %v", iteration, err)
		}

		if registerErr == nil {
			if got := dependentCalls.Load(); got != 1 {
				t.Fatalf("iteration %d: accepted dependent cleanup calls = %d, want 1", iteration, got)
			}
		} else {
			if got := dependentCalls.Load(); got != 0 {
				t.Fatalf("iteration %d: rejected dependent cleanup calls = %d, want 0", iteration, got)
			}
		}
		if len(scope.resources) != 0 {
			t.Fatalf("iteration %d: completed scope retained %d resources", iteration, len(scope.resources))
		}
	}
}

func TestAutomationResourceScopeCloseKeepsDependentPendingDuringIndependentPrerequisiteClose(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var scope AutomationResourceScope
	prerequisite, err := scope.Own(func() error {
		close(started)
		<-release
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var dependentCalls atomic.Int32
	dependent, err := scope.OwnAfter(func() error {
		dependentCalls.Add(1)
		return nil
	}, prerequisite)
	if err != nil {
		t.Fatal(err)
	}

	prerequisiteClose := make(chan error, 1)
	go func() { prerequisiteClose <- prerequisite.Close() }()
	<-started

	if err := scope.Close(); !errors.Is(err, ErrAutomationResourceCleanupInProgress) || !errors.Is(err, ErrAutomationResourceDependencyPending) {
		t.Fatalf("scope Close during prerequisite cleanup = %v, want in-progress and dependency-pending", err)
	}
	if dependent.isDone() {
		t.Fatal("dependent was marked done while prerequisite cleanup was active")
	}
	if got := dependentCalls.Load(); got != 0 {
		t.Fatalf("dependent cleanup calls during prerequisite cleanup = %d, want 0", got)
	}

	close(release)
	if err := <-prerequisiteClose; err != nil {
		t.Fatalf("independent prerequisite Close: %v", err)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope retry after prerequisite completion: %v", err)
	}
	if got := dependentCalls.Load(); got != 1 {
		t.Fatalf("dependent cleanup calls after retry = %d, want 1", got)
	}
}
