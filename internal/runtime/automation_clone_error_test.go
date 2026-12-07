package runtime

import "testing"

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
