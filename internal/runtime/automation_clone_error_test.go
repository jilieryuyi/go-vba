package runtime

import (
	"errors"
	"testing"
)

func TestAutomationCloneErrorFormatsNilCause(t *testing.T) {
	tests := []struct {
		name string
		err  *AutomationCloneError
		want string
	}{
		{
			name: "without cleanup",
			err:  &AutomationCloneError{},
			want: "Automation value clone failed",
		},
		{
			name: "with pending cleanup",
			err:  &AutomationCloneError{Cleanup: &AutomationResourceScope{}},
			want: "Automation value clone failed (rollback cleanup remains pending)",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.err.Error(); got != test.want {
				t.Fatalf("Error() = %q, want %q", got, test.want)
			}
		})
	}
}


func TestAutomationCloneErrorNilReceiverIsSafe(t *testing.T) {
	var cloneErr *AutomationCloneError
	if got := cloneErr.Error(); got != "<nil>" {
		t.Fatalf("Error() = %q, want %q", got, "<nil>")
	}
	if got := cloneErr.Unwrap(); got != nil {
		t.Fatalf("Unwrap() = %v, want nil", got)
	}
	if err := cloneErr.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup() = %v, want nil", err)
	}
}

func TestAutomationCloneErrorUnwrapPreservesCause(t *testing.T) {
	cause := errors.New("clone provider failed")
	cloneErr := &AutomationCloneError{Cause: cause}
	if got := cloneErr.Unwrap(); got != cause {
		t.Fatalf("Unwrap() = %v, want original cause %v", got, cause)
	}
	if !errors.Is(cloneErr, cause) {
		t.Fatal("errors.Is did not find the original clone cause")
	}
}
