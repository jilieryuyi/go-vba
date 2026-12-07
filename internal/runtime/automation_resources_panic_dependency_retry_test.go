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
