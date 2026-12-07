package runtime

import (
	"errors"
	"testing"
)

type udtPanicRetryState struct {
	attempts map[string]int
}

type udtPanicRetryObject struct {
	state *udtPanicRetryState
	name  string
}

func (o *udtPanicRetryObject) CloneAutomationObjectReference() (Object, error) {
	return &udtPanicRetryObject{state: o.state, name: o.name}, nil
}

func (o *udtPanicRetryObject) Close() error {
	o.state.attempts[o.name]++
	if o.name == "Charlie" && o.state.attempts[o.name] == 1 {
		panic(errors.New("injected nested UDT Release panic"))
	}
	return nil
}

func TestCloseOwnedObjectReferencesRetriesNestedUDTAfterFieldReleasePanic(t *testing.T) {
	state := &udtPanicRetryState{attempts: make(map[string]int)}
	source := UserDefinedValueWithIdentity("CleanupRecord", "cleanup-record-panic-v1", map[string]Variant{
		"Alpha":   ObjectValue(&udtPanicRetryObject{state: state, name: "Alpha"}),
		"Bravo":   ObjectValue(&udtPanicRetryObject{state: state, name: "Bravo"}),
		"Charlie": ObjectValue(&udtPanicRetryObject{state: state, name: "Charlie"}),
	})
	owned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("clone UDT references: %v", err)
	}

	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_ = CloseOwnedObjectReferences(owned)
	}()
	if !panicked {
		t.Fatal("CloseOwnedObjectReferences did not propagate nested Release panic")
	}
	if state.attempts["Charlie"] != 1 || state.attempts["Bravo"] != 0 || state.attempts["Alpha"] != 0 {
		t.Fatalf("attempts after panic = %#v, want Charlie=1 and siblings untouched", state.attempts)
	}

	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry UDT cleanup: %v", err)
	}
	for _, name := range []string{"Alpha", "Bravo", "Charlie"} {
		if state.attempts[name] != 1 && !(name == "Charlie" && state.attempts[name] == 2) {
			t.Fatalf("Release attempts for %s = %d, want exactly one successful release (Charlie may have one panic attempt)", name, state.attempts[name])
		}
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("idempotent UDT cleanup: %v", err)
	}
	if state.attempts["Charlie"] != 2 || state.attempts["Bravo"] != 1 || state.attempts["Alpha"] != 1 {
		t.Fatalf("attempts after idempotent close = %#v, want Charlie=2, Bravo=1, Alpha=1", state.attempts)
	}
}
