package runtime

import "testing"

func TestMapErrorClassifiesControlFlowAndProcedureErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "return without GoSub", err: ErrReturnWithoutGoSub, want: 3},
		{name: "out of stack space", err: ErrOutOfStackSpace, want: 28},
		{name: "undefined procedure", err: ErrSubFunctionNotDefined, want: 35},
		{name: "uninitialized For loop", err: ErrForLoopNotInitialized, want: 92},
		{name: "missing Property Let", err: ErrPropertyLetNotDefined, want: 451},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mapped := MapError(test.err)
			if mapped == nil {
				t.Fatal("MapError returned nil")
			}
			if mapped.Number != test.want {
				t.Fatalf("error number = %d, want %d", mapped.Number, test.want)
			}
			definition, ok := ErrorDefinitionFor(test.want)
			if !ok {
				t.Fatalf("error %d is missing from the VBA catalog", test.want)
			}
			if mapped.Description != definition.Description {
				t.Fatalf("description = %q, want %q", mapped.Description, definition.Description)
			}
		})
	}
}

func TestVBAErrorCatalogContainsControlFlowDefinitions(t *testing.T) {
	for _, number := range []int{3, 7, 28, 35, 92, 451} {
		definition, ok := ErrorDefinitionFor(number)
		if !ok {
			t.Errorf("VBA error %d is missing", number)
			continue
		}
		if definition.Number != number || definition.Name == "" || definition.Description == "" {
			t.Errorf("VBA error %d has incomplete definition: %#v", number, definition)
		}
	}
}
