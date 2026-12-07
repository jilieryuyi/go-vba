package runtime

import (
	"errors"
	"reflect"
	"testing"
)

type mixedNestedCleanupState struct {
	attempts map[string]int
	order    []string
}

type mixedNestedCleanupObject struct {
	state *mixedNestedCleanupState
	name  string
	panicOnce bool
}

func (o *mixedNestedCleanupObject) CloneAutomationObjectReference() (Object, error) {
	return &mixedNestedCleanupObject{state: o.state, name: o.name, panicOnce: o.panicOnce}, nil
}

func (o *mixedNestedCleanupObject) Close() error {
	o.state.attempts[o.name]++
	o.state.order = append(o.state.order, o.name)
	if o.panicOnce && o.state.attempts[o.name] == 1 {
		panic(errors.New("injected mixed nested Release panic"))
	}
	return nil
}

func TestCloseOwnedObjectReferencesRetriesMixedNestedArrayUDTAfterPanic(t *testing.T) {
	state := &mixedNestedCleanupState{attempts: make(map[string]int)}
	object := func(name string, panicOnce bool) Variant {
		return ObjectValue(&mixedNestedCleanupObject{state: state, name: name, panicOnce: panicOnce})
	}

	inner := UserDefinedValueWithIdentity("InnerRecord", "mixed:InnerRecord", map[string]Variant{
		"AAfter": object("InnerAfter", false),
		"ZPanic": object("InnerPanic", true),
	})
	records := Array([]Variant{inner})
	outer := UserDefinedValueWithIdentity("OuterRecord", "mixed:OuterRecord", map[string]Variant{
		"AOuter": object("OuterAfter", false),
		"ZRecords": records,
	})
	owned, err := CloneOwnedObjectReferences(outer)
	if err != nil {
		t.Fatalf("clone mixed nested references: %v", err)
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
	if got := state.order; !reflect.DeepEqual(got, []string{"InnerPanic"}) {
		t.Fatalf("release order before retry = %v, want only InnerPanic", got)
	}

	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("retry mixed nested cleanup: %v", err)
	}
	want := []string{"InnerPanic", "InnerPanic", "InnerAfter", "OuterAfter"}
	if !reflect.DeepEqual(state.order, want) {
		t.Fatalf("release order across retry = %v, want %v", state.order, want)
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("idempotent mixed nested cleanup: %v", err)
	}
	if !reflect.DeepEqual(state.order, want) {
		t.Fatalf("idempotent close changed release order: %v, want %v", state.order, want)
	}
}
