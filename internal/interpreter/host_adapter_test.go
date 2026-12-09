package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestHostObjectFromVariantRejectsTypedNilClassInstance(t *testing.T) {
	var instance *classInstance
	value := runtime.ObjectValue(instance)

	hostObject, err := HostObjectFromVariant(value)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("HostObjectFromVariant(typed nil) error = %v, want ErrUnsupportedArgument", err)
	}
	if hostObject != nil {
		t.Fatalf("HostObjectFromVariant(typed nil) = %#v, want nil", hostObject)
	}
}

func TestIsNilHostAdapterHandlesNilAndNonNilImplementations(t *testing.T) {
	var instance *classInstance
	if !isNilHostAdapter(instance) {
		t.Fatal("typed nil class instance must be treated as nil")
	}
	if isNilHostAdapter((*classInstance)(nil)) != true {
		t.Fatal("typed nil pointer conversion must remain nil")
	}
}
