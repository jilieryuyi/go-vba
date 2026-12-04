package interpreter

import (
	"errors"
	"testing"
)

func TestHostArgumentWriteErrorExposesPrimaryAndRollbackCauses(t *testing.T) {
	writeCause := errors.New("host write failed")
	rollbackCause := errors.New("host rollback failed")
	writeErr := &HostArgumentWriteError{
		InputIndex: 2,
		Cause: writeCause,
		RollbackErrors: []HostArgumentRollbackError{
			{InputIndex: 2, Err: rollbackCause},
		},
	}

	if !errors.Is(writeErr, writeCause) {
		t.Fatal("errors.Is did not find the primary Host write failure")
	}
	if !errors.Is(writeErr, rollbackCause) {
		t.Fatal("errors.Is did not traverse rollback failures")
	}
	var rollbackErr *HostArgumentRollbackError
	if !errors.As(writeErr, &rollbackErr) {
		t.Fatal("errors.As did not expose a typed rollback failure")
	}
	if rollbackErr.InputIndex != 2 || !errors.Is(rollbackErr, rollbackCause) {
		t.Fatalf("rollback error = %#v; want argument 2 wrapping rollback cause", rollbackErr)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("StorageMayBeInconsistent() = false with a failed rollback")
	}
}

func TestHostArgumentWriteErrorReportsConsistentStorageWhenRollbackSucceeds(t *testing.T) {
	writeCause := errors.New("host write failed")
	writeErr := &HostArgumentWriteError{
		InputIndex: 1,
		Cause: writeCause,
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatal("StorageMayBeInconsistent() = true without rollback failures")
	}
	if !errors.Is(writeErr, writeCause) {
		t.Fatal("errors.Is did not preserve the primary write failure")
	}
}

func TestHostArgumentWriteErrorNilReceiverIsSafe(t *testing.T) {
	var writeErr *HostArgumentWriteError
	if got := writeErr.Error(); got != "<nil>" {
		t.Fatalf("nil Error() = %q, want <nil>", got)
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatal("nil StorageMayBeInconsistent() = true")
	}
	if got := writeErr.Unwrap(); got != nil {
		t.Fatalf("nil Unwrap() = %#v, want nil", got)
	}
}
