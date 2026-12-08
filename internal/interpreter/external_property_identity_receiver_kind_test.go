package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type externalPointerValueIdentityHost struct{}

func (externalPointerValueIdentityHost) VBATypeName() string { return "PointerValueHost" }
func (externalPointerValueIdentityHost) VBATypeIdentity() string { return "pointer-value-host" }
func (externalPointerValueIdentityHost) ImplementsVBAType(string) bool { return true }
func (externalPointerValueIdentityHost) HostObjectIdentity() string { return "same-local-key" }
func (externalPointerValueIdentityHost) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func TestExternalPropertyReferenceIdentitySeparatesPointerAndValueReceivers(t *testing.T) {
	value := externalPointerValueIdentityHost{}
	valueIdentity := externalPropertyReferenceIdentity(value, nil, "Value", nil)
	sameValueIdentity := externalPropertyReferenceIdentity(value, nil, "value", nil)
	pointerIdentity := externalPropertyReferenceIdentity(&value, nil, "VALUE", nil)
	samePointerIdentity := externalPropertyReferenceIdentity(&value, nil, "Value", nil)

	if valueIdentity == nil || valueIdentity != sameValueIdentity {
		t.Fatalf("same value receiver identity differs: %#v vs %#v", valueIdentity, sameValueIdentity)
	}
	if pointerIdentity == nil || pointerIdentity != samePointerIdentity {
		t.Fatalf("same pointer receiver identity differs: %#v vs %#v", pointerIdentity, samePointerIdentity)
	}
	if valueIdentity == pointerIdentity {
		t.Fatal("value and pointer receivers with the same adapter key must not alias")
	}
}
