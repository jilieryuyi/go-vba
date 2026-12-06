package runtime

import (
	"errors"
	"testing"
)

type udtRetryCleanupState struct {
	attempts int
	failures int
}

type udtRetryCleanupObject struct {
	state *udtRetryCleanupState
}

func (o *udtRetryCleanupObject) CloneAutomationObjectReference() (Object, error) {
	return &udtRetryCleanupObject{state: o.state}, nil
}

func (o *udtRetryCleanupObject) Close() error {
	o.state.attempts++
	if o.state.failures > 0 {
		o.state.failures--
		return errors.New("transient UDT field release failure")
	}
	return nil
}

func TestCloseOwnedObjectReferencesRetriesOnlyFailedUDTLeaves(t *testing.T) {
	failed := &udtRetryCleanupState{failures: 1}
	succeeded := &udtRetryCleanupState{}
	record := UserDefinedValueWithIdentity("RetryRecord", "retry-record-v1", map[string]Variant{
		"Alpha": ObjectValue(&udtRetryCleanupObject{state: succeeded}),
		"Bravo": ObjectValue(&udtRetryCleanupObject{state: failed}),
	})
	owned, err := CloneOwnedObjectReferences(record)
	if err != nil {
		t.Fatalf("clone owned UDT references: %v", err)
	}

	if err := CloseOwnedObjectReferences(owned); err == nil {
		t.Fatal("first close should report the transient field release failure")
	}
	if failed.attempts != 1 || succeeded.attempts != 1 {
		t.Fatalf("first close attempts: failed=%d succeeded=%d, want 1 each", failed.attempts, succeeded.attempts)
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry close: %v", err)
	}
	if failed.attempts != 2 {
		t.Fatalf("failed leaf attempts after retry = %d, want 2", failed.attempts)
	}
	if succeeded.attempts != 1 {
		t.Fatalf("successful sibling was released again: %d attempts, want 1", succeeded.attempts)
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("idempotent close: %v", err)
	}
	if failed.attempts != 2 || succeeded.attempts != 1 {
		t.Fatalf("close after success changed attempts: failed=%d succeeded=%d", failed.attempts, succeeded.attempts)
	}
}
