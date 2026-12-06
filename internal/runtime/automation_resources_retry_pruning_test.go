package runtime

import (
	"errors"
	"testing"
)

func TestAutomationResourceScopeRetryRetainsOnlyFailedResources(t *testing.T) {
	transient := errors.New("one transient cleanup failure")
	failedAttempts := 0
	successAttempts := 0
	var scope AutomationResourceScope
	failed, err := scope.Own(func() error {
		failedAttempts++
		if failedAttempts == 1 { return transient }
		return nil
	})
	if err != nil { t.Fatal(err) }
	_, err = scope.Own(func() error { successAttempts++; return nil })
	if err != nil { t.Fatal(err) }

	if err := scope.Close(); !errors.Is(err, transient) { t.Fatalf("first Close error = %v", err) }
	if len(scope.resources) != 1 || scope.resources[0] != failed {
		t.Fatalf("pending resources = %d, want only the failed resource", len(scope.resources))
	}
	if err := scope.Close(); err != nil { t.Fatalf("retry Close: %v", err) }
	if len(scope.resources) != 0 { t.Fatalf("resources after successful retry = %d, want 0", len(scope.resources)) }
	if failedAttempts != 2 || successAttempts != 1 {
		t.Fatalf("attempts failed=%d success=%d, want 2 and 1", failedAttempts, successAttempts)
	}
	if err := scope.Close(); err != nil { t.Fatal(err) }
	if failedAttempts != 2 || successAttempts != 1 { t.Fatal("completed cleanup callbacks were repeated") }
}
