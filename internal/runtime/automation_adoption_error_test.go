package runtime

import "testing"

func TestAutomationAdoptionErrorFormatsNilCause(t *testing.T) {
	tests := []struct {
		name string
		err  *AutomationAdoptionError
		want string
	}{
		{
			name: "without cleanup",
			err:  &AutomationAdoptionError{},
			want: "Automation Variant adoption failed",
		},
		{
			name: "with pending cleanup",
			err:  &AutomationAdoptionError{Cleanup: &AutomationResourceScope{}},
			want: "Automation Variant adoption failed (rollback cleanup remains pending)",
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
