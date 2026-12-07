package runtime

import (
	"errors"
	"reflect"
	"testing"
)

func TestAutomationResourceDependencyCleanupPanicPreservesRetryOrder(t *testing.T) {
	panicCause := errors.New("native SAFEARRAY release panic")
	var events []string
	prerequisiteAttempts := 0
	dependentAttempts := 0
	var scope AutomationResourceScope

	prerequisite, err := scope.Own(func() error {
		prerequisiteAttempts++
		events = append(events, "prerequisite")
		if prerequisiteAttempts == 1 {
			panic(panicCause)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = scope.OwnAfter(func() error {
		dependentAttempts++
		events = append(events, "dependent")
		return nil
	}, prerequisite)
	if err != nil {
		t.Fatal(err)
	}

	firstErr := scope.Close()
	if !errors.Is(firstErr, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("first Close error = %v, want panic classification", firstErr)
	}
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first Close error = %v, want original panic cause", firstErr)
	}
	if dependentAttempts != 0 {
		t.Fatalf("dependent cleanup attempts = %d, want 0 while prerequisite is pending", dependentAttempts)
	}
	if got, want := events, []string{"prerequisite"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first cleanup order = %v, want %v", got, want)
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if got, want := events, []string{"prerequisite", "prerequisite", "dependent"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order across retry = %v, want %v", got, want)
	}
	if prerequisiteAttempts != 2 || dependentAttempts != 1 {
		t.Fatalf("attempts prerequisite=%d dependent=%d, want 2 and 1", prerequisiteAttempts, dependentAttempts)
	}
}


func TestAutomationResourceScopeAggregatesIndependentCleanupPanicsAndRetriesAll(t *testing.T) {
	firstPanic := errors.New("first registered resource cleanup panic")
	secondPanic := errors.New("second registered resource cleanup panic")
	firstAttempts := 0
	secondAttempts := 0
	var events []string
	var scope AutomationResourceScope

	if _, err := scope.Own(func() error {
		firstAttempts++
		events = append(events, "first")
		if firstAttempts == 1 {
			panic(firstPanic)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := scope.Own(func() error {
		secondAttempts++
		events = append(events, "second")
		if secondAttempts == 1 {
			panic(secondPanic)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	firstErr := scope.Close()
	if !errors.Is(firstErr, ErrAutomationResourceCleanupPanicked) {
		t.Fatalf("first Close error = %v, want cleanup panic classification", firstErr)
	}
	if !errors.Is(firstErr, firstPanic) {
		t.Fatalf("first Close error = %v, want first panic cause", firstErr)
	}
	if !errors.Is(firstErr, secondPanic) {
		t.Fatalf("first Close error = %v, want second panic cause", firstErr)
	}
	if got, want := events, []string{"second", "first"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first cleanup order = %v, want %v", got, want)
	}
	status := scope.Status()
	if !status.CloseRequested || status.CleanupComplete || status.PendingResources != 2 {
		t.Fatalf("status after two cleanup panics = %+v, want close requested, incomplete, two pending", status)
	}

	if err := scope.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if got, want := events, []string{"second", "first", "second", "first"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order across retry = %v, want %v", got, want)
	}
	if firstAttempts != 2 || secondAttempts != 2 {
		t.Fatalf("cleanup attempts first=%d second=%d, want 2 each", firstAttempts, secondAttempts)
	}
	status = scope.Status()
	if !status.CleanupComplete || status.PendingResources != 0 || status.OwnedResources != 0 {
		t.Fatalf("status after successful retry = %+v, want complete with no owned resources", status)
	}
}
