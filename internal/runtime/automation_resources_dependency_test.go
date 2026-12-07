package runtime

import (
	"errors"
	"reflect"
	"testing"
)

func TestAutomationResourceScopeOwnAfterControlsCleanupOrder(t *testing.T) {
	var scope AutomationResourceScope
	var order []string
	first, err := scope.Own(func() error {
		order = append(order, "prerequisite")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scope.Own(func() error {
		order = append(order, "independent")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.OwnAfter(func() error {
		order = append(order, "dependent")
		return nil
	}, first); err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	want := []string{"independent", "prerequisite", "dependent"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("cleanup order = %v, want %v", order, want)
	}
}

func TestAutomationResourceScopeOwnAfterBlocksDependentsUntilRetry(t *testing.T) {
	transient := errors.New("prerequisite release failed")
	attempts := 0
	dependentCalls := 0
	var scope AutomationResourceScope
	prerequisite, err := scope.Own(func() error {
		attempts++
		if attempts == 1 {
			return transient
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scope.OwnAfter(func() error {
		dependentCalls++
		return nil
	}, prerequisite); err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); !errors.Is(err, transient) {
		t.Fatalf("first Close = %v, want prerequisite error", err)
	}
	if dependentCalls != 0 {
		t.Fatalf("dependent cleanup calls after failed prerequisite = %d, want 0", dependentCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if attempts != 2 || dependentCalls != 1 {
		t.Fatalf("attempts=%d dependentCalls=%d, want 2 and 1", attempts, dependentCalls)
	}
}

func TestAutomationResourceScopeOwnAfterRejectsInvalidDependencies(t *testing.T) {
	var scope, other AutomationResourceScope
	local, err := scope.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := other.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		deps []*AutomationResource
	}{
		{name: "nil", deps: []*AutomationResource{nil}},
		{name: "foreign", deps: []*AutomationResource{foreign}},
		{name: "duplicate", deps: []*AutomationResource{local, local}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := scope.OwnAfter(func() error { return nil }, tc.deps...); err == nil {
				t.Fatal("OwnAfter accepted invalid dependencies")
			}
		})
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceDependencyPreventsIndependentOwnershipChange(t *testing.T) {
	var scope, target AutomationResourceScope
	prerequisite, err := scope.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scope.OwnAfter(func() error { return nil }, prerequisite); err != nil {
		t.Fatal(err)
	}
	if err := prerequisite.Disown(); err == nil {
		t.Fatal("Disown succeeded for a resource with dependents")
	}
	if err := prerequisite.TransferTo(&target); err == nil {
		t.Fatal("TransferTo succeeded for a resource with dependents")
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceScopeCloseOrderDetectsDependencyCycle(t *testing.T) {
	first := &AutomationResource{}
	second := &AutomationResource{}
	first.after = []*AutomationResource{second}
	second.after = []*AutomationResource{first}
	if _, err := automationResourceCloseOrder([]*AutomationResource{first, second}); !errors.Is(err, ErrAutomationResourceDependencyCycle) {
		t.Fatalf("order error = %v, want dependency cycle", err)
	}
}

func TestAutomationResourceScopeOwnAfterRejectsReleasedPrerequisite(t *testing.T) {
	var scope AutomationResourceScope
	prerequisite, err := scope.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := prerequisite.Close(); err != nil {
		t.Fatal(err)
	}
	cleanupCalls := 0
	if _, err := scope.OwnAfter(func() error {
		cleanupCalls++
		return nil
	}, prerequisite); err == nil {
		t.Fatal("OwnAfter accepted a prerequisite no longer owned by the scope")
	}
	if cleanupCalls != 0 {
		t.Fatalf("cleanup calls = %d, want 0", cleanupCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAutomationResourceScopeOwnAfterRejectsRegistrationAfterClose(t *testing.T) {
	var scope AutomationResourceScope
	prerequisite, err := scope.Own(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	cleanupCalls := 0
	if _, err := scope.OwnAfter(func() error {
		cleanupCalls++
		return nil
	}, prerequisite); err == nil {
		t.Fatal("OwnAfter succeeded after scope close")
	}
	if cleanupCalls != 0 {
		t.Fatalf("cleanup calls = %d, want 0", cleanupCalls)
	}
}


func TestAutomationResourceScopeMultiLevelDependenciesBlockDescendantsAndRetry(t *testing.T) {
	rootFailure := errors.New("root release failed")
	rootAttempts := 0
	var events []string
	var scope AutomationResourceScope

	root, err := scope.Own(func() error {
		rootAttempts++
		events = append(events, "root")
		if rootAttempts == 1 {
			return rootFailure
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	middle, err := scope.OwnAfter(func() error {
		events = append(events, "middle")
		return nil
	}, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scope.OwnAfter(func() error {
		events = append(events, "leaf")
		return nil
	}, middle); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.Own(func() error {
		events = append(events, "independent")
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := scope.Close(); !errors.Is(err, rootFailure) {
		t.Fatalf("first Close error = %v, want root failure", err)
	}
	if got, want := events, []string{"independent", "root"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first cleanup order = %v, want %v; descendants must remain untouched", got, want)
	}
	status := scope.Status()
	if status.PendingResources != 3 || status.CleanupComplete {
		t.Fatalf("status after prerequisite failure = %+v, want three pending resources", status)
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if got, want := events, []string{"independent", "root", "root", "middle", "leaf"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order across retry = %v, want %v", got, want)
	}
	status = scope.Status()
	if !status.CleanupComplete || status.PendingResources != 0 {
		t.Fatalf("status after retry = %+v, want complete", status)
	}
}
