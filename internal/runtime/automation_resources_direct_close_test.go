package runtime

import (
	"errors"
	"testing"
)

func TestAutomationResourceDirectCloseCannotBypassPrerequisite(t *testing.T) {
	var scope AutomationResourceScope
	prerequisiteCalls := 0
	dependentCalls := 0

	prerequisite, err := scope.Own(func() error {
		prerequisiteCalls++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	dependent, err := scope.OwnAfter(func() error {
		dependentCalls++
		return nil
	}, prerequisite)
	if err != nil {
		t.Fatal(err)
	}

	if err := dependent.Close(); !errors.Is(err, ErrAutomationResourceDependencyPending) {
		t.Fatalf("dependent Close = %v, want dependency-pending error", err)
	}
	if dependentCalls != 0 {
		t.Fatalf("dependent cleanup calls = %d, want 0", dependentCalls)
	}
	if dependent.isDone() {
		t.Fatal("dependent marked done while prerequisite is pending")
	}

	if err := prerequisite.Close(); err != nil {
		t.Fatalf("prerequisite Close: %v", err)
	}
	if err := dependent.Close(); err != nil {
		t.Fatalf("dependent Close after prerequisite: %v", err)
	}
	if prerequisiteCalls != 1 || dependentCalls != 1 {
		t.Fatalf("cleanup calls prerequisite=%d dependent=%d, want 1 each", prerequisiteCalls, dependentCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close after direct releases: %v", err)
	}
}

func TestAutomationResourceDirectCloseWaitsForPrerequisiteCleanupSuccess(t *testing.T) {
	prerequisiteFailure := errors.New("native prerequisite release failed")
	prerequisiteAttempts := 0
	dependentCalls := 0
	var scope AutomationResourceScope

	prerequisite, err := scope.Own(func() error {
		prerequisiteAttempts++
		if prerequisiteAttempts == 1 {
			return prerequisiteFailure
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	dependent, err := scope.OwnAfter(func() error {
		dependentCalls++
		return nil
	}, prerequisite)
	if err != nil {
		t.Fatal(err)
	}

	if err := prerequisite.Close(); !errors.Is(err, prerequisiteFailure) {
		t.Fatalf("first prerequisite Close = %v, want native failure", err)
	}
	if err := dependent.Close(); !errors.Is(err, ErrAutomationResourceDependencyPending) {
		t.Fatalf("dependent Close after prerequisite failure = %v, want dependency-pending", err)
	}
	if dependentCalls != 0 {
		t.Fatalf("dependent cleanup calls = %d, want 0", dependentCalls)
	}

	if err := prerequisite.Close(); err != nil {
		t.Fatalf("prerequisite retry: %v", err)
	}
	if err := dependent.Close(); err != nil {
		t.Fatalf("dependent Close after successful retry: %v", err)
	}
	if prerequisiteAttempts != 2 || dependentCalls != 1 {
		t.Fatalf("prerequisite attempts=%d dependent calls=%d, want 2 and 1", prerequisiteAttempts, dependentCalls)
	}
	if err := scope.Close(); err != nil {
		t.Fatalf("scope Close: %v", err)
	}
}

func TestAutomationResourceDirectCloseCannotRaceAheadOfActivePrerequisite(t *testing.T) {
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
	dependentCalls := 0
	dependent, err := scope.OwnAfter(func() error {
		dependentCalls++
		return nil
	}, prerequisite)
	if err != nil {
		t.Fatal(err)
	}

	prerequisiteDone := make(chan error, 1)
	go func() { prerequisiteDone <- prerequisite.Close() }()
	<-started
	if err := dependent.Close(); !errors.Is(err, ErrAutomationResourceDependencyPending) {
		t.Fatalf("dependent Close during prerequisite cleanup = %v, want dependency-pending", err)
	}
	if dependentCalls != 0 {
		t.Fatalf("dependent cleanup calls = %d, want 0", dependentCalls)
	}
	close(release)
	if err := <-prerequisiteDone; err != nil {
		t.Fatalf("prerequisite Close: %v", err)
	}
	if err := dependent.Close(); err != nil {
		t.Fatalf("dependent Close after prerequisite completion: %v", err)
	}
	if dependentCalls != 1 {
		t.Fatalf("dependent cleanup calls = %d, want 1", dependentCalls)
	}
}
