package govba

import (
	"errors"
	"strings"
	"testing"
)

func TestHostArgumentTransactionRejectedCleanupErrorZeroValueIsSafe(t *testing.T) {
	var cleanupErr HostArgumentTransactionRejectedCleanupError

	message := cleanupErr.Error()
	if strings.TrimSpace(message) == "" {
		t.Fatal("zero-value Error() returned an empty message")
	}
	if causes := cleanupErr.Unwrap(); len(causes) != 0 {
		t.Fatalf("zero-value Unwrap() = %#v, want no causes", causes)
	}
	if err := cleanupErr.RetryCleanup(); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("zero-value RetryCleanup() = %v, want ErrInvalidHostArgumentTransaction", err)
	}
}

func TestHostArgumentTransactionRejectedCleanupErrorUnwrapOmitsNilCauses(t *testing.T) {
	closeErr := errors.New("close rejected transaction")
	cleanupErr := &HostArgumentTransactionRejectedCleanupError{
		initialCloseErr: closeErr,
	}

	if got := cleanupErr.Error(); !strings.Contains(got, closeErr.Error()) {
		t.Fatalf("Error() = %q, want close failure %q", got, closeErr)
	}
	causes := cleanupErr.Unwrap()
	if len(causes) != 1 || causes[0] != closeErr {
		t.Fatalf("Unwrap() = %#v, want only the non-nil close failure", causes)
	}
	if !errors.Is(cleanupErr, closeErr) {
		t.Fatalf("errors.Is(cleanupErr, closeErr) = false")
	}
}
