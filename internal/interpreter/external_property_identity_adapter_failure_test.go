package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type externalPanickingIdentityHost struct {
	state []int
}

func (externalPanickingIdentityHost) VBATypeName() string { return "PanickingIdentityHost" }
func (externalPanickingIdentityHost) VBATypeIdentity() string { return "panicking-identity-host" }
func (externalPanickingIdentityHost) ImplementsVBAType(string) bool { return true }
func (externalPanickingIdentityHost) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}
func (externalPanickingIdentityHost) HostObjectIdentity() string {
	panic("broken adapter identity provider")
}

func TestExternalPropertyReferenceIdentityFailsClosedForPanickingAdapterIdentity(t *testing.T) {
	host := externalPanickingIdentityHost{state: []int{1}}
	if identity := externalPropertyReferenceIdentity(host, nil, "Value", nil); identity != nil {
		t.Fatalf("panicking identity provider produced identity %#v", identity)
	}
}

type externalNilPointerIdentityHost struct{}

func (*externalNilPointerIdentityHost) VBATypeName() string { return "NilPointerIdentityHost" }
func (*externalNilPointerIdentityHost) VBATypeIdentity() string { return "nil-pointer-identity-host" }
func (*externalNilPointerIdentityHost) ImplementsVBAType(string) bool { return true }
func (*externalNilPointerIdentityHost) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}
func (*externalNilPointerIdentityHost) HostObjectIdentity() string {
	panic("nil receiver")
}

func TestExternalPropertyReferenceIdentityFailsClosedForTypedNilAdapter(t *testing.T) {
	var host *externalNilPointerIdentityHost
	if identity := externalPropertyReferenceIdentity(host, nil, "Value", nil); identity != nil {
		t.Fatalf("typed nil adapter produced identity %#v", identity)
	}
}
