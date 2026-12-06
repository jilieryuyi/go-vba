package runtime

import (
	"reflect"
	"testing"
)

type udtCleanupOrderState struct {
	order []string
}

type udtCleanupOrderObject struct {
	state *udtCleanupOrderState
	name  string
}

func (o *udtCleanupOrderObject) CloneAutomationObjectReference() (Object, error) {
	return &udtCleanupOrderObject{state: o.state, name: o.name}, nil
}

func (o *udtCleanupOrderObject) Close() error {
	o.state.order = append(o.state.order, o.name)
	return nil
}

func TestCloseOwnedObjectReferencesUsesDeterministicReverseUDTFieldOrder(t *testing.T) {
	state := &udtCleanupOrderState{}
	source := UserDefinedValueWithIdentity("CleanupRecord", "cleanup-record-v1", map[string]Variant{
		"Alpha":   ObjectValue(&udtCleanupOrderObject{state: state, name: "Alpha"}),
		"Charlie": ObjectValue(&udtCleanupOrderObject{state: state, name: "Charlie"}),
		"Bravo":   ObjectValue(&udtCleanupOrderObject{state: state, name: "Bravo"}),
	})

	owned, err := CloneOwnedObjectReferences(source)
	if err != nil {
		t.Fatalf("clone owned UDT references: %v", err)
	}
	if err := CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("close owned UDT references: %v", err)
	}
	if want := []string{"Charlie", "Bravo", "Alpha"}; !reflect.DeepEqual(state.order, want) {
		t.Fatalf("UDT field cleanup order = %v, want %v", state.order, want)
	}
}
