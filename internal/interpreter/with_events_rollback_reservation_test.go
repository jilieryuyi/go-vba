package interpreter

import (
	"strings"
	"testing"
)

func TestWithEventsBindingReservationSurvivesRollbackCallbacks(t *testing.T) {
	instance := &classInstance{}
	release, err := instance.beginWithEventsBinding("source")
	if err != nil {
		t.Fatalf("reserve source binding: %v", err)
	}

	var sameFieldErr error
	var otherFieldRelease func()
	rollbackErr := instance.rollbackWithEventsSubscriptions("source", []func(){
		func() {
			_, sameFieldErr = instance.beginWithEventsBinding("source")
			otherFieldRelease, err = instance.beginWithEventsBinding("other")
		},
	})
	if rollbackErr != nil {
		t.Fatalf("rollback callback: %v", rollbackErr)
	}
	if sameFieldErr == nil || !strings.Contains(sameFieldErr.Error(), "already in progress") {
		t.Fatalf("same-field reentrant reservation error = %v, want already-in-progress error", sameFieldErr)
	}
	if otherFieldRelease == nil {
		t.Fatalf("independent field reservation failed: %v", err)
	}

	otherFieldRelease()
	release()

	retryRelease, err := instance.beginWithEventsBinding("source")
	if err != nil {
		t.Fatalf("reserve source after rollback completed: %v", err)
	}
	retryRelease()
}
