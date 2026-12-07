package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type arrayPanicRetryState struct {
	attempts map[string]int
	order    []string
}

type arrayPanicRetryObject struct {
	state *arrayPanicRetryState
	name  string
}

func (o *arrayPanicRetryObject) CloneAutomationObjectReference() (Object, error) {
	return &arrayPanicRetryObject{state: o.state, name: o.name}, nil
}

func (o *arrayPanicRetryObject) Close() error {
	o.state.attempts[o.name]++
	o.state.order = append(o.state.order, o.name)
	if o.state.attempts[o.name] == 1 && o.name == "Charlie" {
		panic(errors.New("injected array element Release panic"))
	}
	if o.state.attempts[o.name] == 1 && o.name == "Default" {
		panic(errors.New("injected array default Release panic"))
	}
	return nil
}

func TestCloseOwnedObjectReferencesRetriesArrayElementsAfterReleasePanic(t *testing.T) {
	state := &arrayPanicRetryState{attempts: make(map[string]int)}
	source := Array([]Variant{
		ObjectValue(&arrayPanicRetryObject{state: state, name: "Alpha"}),
		ObjectValue(&arrayPanicRetryObject{state: state, name: "Bravo"}),
		ObjectValue(&arrayPanicRetryObject{state: state, name: "Charlie"}),
	})
	owned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("clone array references: %v", err)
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
		t.Fatal("CloseOwnedObjectReferences did not propagate array element Release panic")
	}
	if state.attempts["Charlie"] != 1 || state.attempts["Bravo"] != 0 || state.attempts["Alpha"] != 0 {
		t.Fatalf("attempts after panic = %#v, want only Charlie attempted", state.attempts)
	}

	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry array cleanup: %v", err)
	}
	if want := []string{"Charlie", "Charlie", "Bravo", "Alpha"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("release order across retry = %v, want %v", state.order, want)
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("idempotent array cleanup: %v", err)
	}
	if len(state.order) != 4 {
		t.Fatalf("release attempts after idempotent close = %v, want no additional release", state.order)
	}
}

func TestCloseOwnedObjectReferencesRetriesUnallocatedArrayDefaultAfterReleasePanic(t *testing.T) {
	state := &arrayPanicRetryState{attempts: make(map[string]int)}
	source := UnallocatedArrayWithDefault(ObjectValue(&arrayPanicRetryObject{state: state, name: "Default"}))
	owned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("clone array default reference: %v", err)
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
		t.Fatal("CloseOwnedObjectReferences did not propagate array default Release panic")
	}
	if state.attempts["Default"] != 1 {
		t.Fatalf("default Release attempts after panic = %d, want 1", state.attempts["Default"])
	}

	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry array default cleanup: %v", err)
	}
	if state.attempts["Default"] != 2 {
		t.Fatalf("default Release attempts after retry = %d, want 2", state.attempts["Default"])
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("idempotent array default cleanup: %v", err)
	}
	if state.attempts["Default"] != 2 {
		t.Fatalf("default Release attempts after idempotent close = %d, want 2", state.attempts["Default"])
	}
}
