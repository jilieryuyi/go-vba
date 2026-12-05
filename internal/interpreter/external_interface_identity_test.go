package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type externalInterfaceIdentityHost struct {
	id string
}

func (*externalInterfaceIdentityHost) VBATypeName() string { return "HostAutomationObject" }
func (*externalInterfaceIdentityHost) VBATypeIdentity() string { return "host-project|HostAutomationObject" }
func (*externalInterfaceIdentityHost) ImplementsVBAType(name string) bool {
	switch normalizeIdentifier(name) {
	case "ialpha", "ibeta":
		return true
	default:
		return false
	}
}
func (h *externalInterfaceIdentityHost) VBAObjectIdentity() runtime.Object { return h }
func (*externalInterfaceIdentityHost) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func TestQueryExternalInterfacePreservesHostIdentityAcrossViews(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	host := &externalInterfaceIdentityHost{id: "one"}
	concrete := runtime.ObjectValue(host)

	alpha, err := ctx.QueryExternalInterface(concrete, "IAlpha")
	if err != nil {
		t.Fatalf("query IAlpha: %v", err)
	}
	beta, err := ctx.QueryExternalInterface(alpha, "IBeta")
	if err != nil {
		t.Fatalf("query IBeta from IAlpha view: %v", err)
	}

	same, err := runtime.ObjectIs(alpha, beta)
	if err != nil {
		t.Fatalf("compare interface views: %v", err)
	}
	if got, _ := same.Bool(); !got {
		t.Fatal("IAlpha and IBeta views of one host object must compare equal with Is")
	}
	same, err = runtime.ObjectIs(concrete, beta)
	if err != nil {
		t.Fatalf("compare concrete host object and interface view: %v", err)
	}
	if got, _ := same.Bool(); !got {
		t.Fatal("concrete host object and interface view must compare equal with Is")
	}

	object, err := beta.Object()
	if err != nil {
		t.Fatal(err)
	}
	typed, ok := object.(runtime.ObjectTypeProvider)
	if !ok || typed.VBATypeName() != "IBeta" {
		t.Fatalf("second view type = %T / %q, want IBeta", object, typed.VBATypeName())
	}
	identity, ok := object.(interface{ VBATypeIdentity() string })
	if !ok || identity.VBATypeIdentity() != "host-project|HostAutomationObject" {
		t.Fatalf("host type identity = %v, want forwarded concrete identity", identity)
	}
}

func TestExternalInterfaceViewUnwrapsNestedHostIdentityProviders(t *testing.T) {
	host := &externalInterfaceIdentityHost{id: "nested"}
	inner := &externalInterfaceView{instance: host, interfaceName: "IAlpha"}
	outer := &externalInterfaceView{instance: inner, interfaceName: "IBeta"}

	got, err := runtime.ObjectIs(
		runtime.ObjectValue(outer),
		runtime.ObjectValue(host),
	)
	if err != nil {
		t.Fatalf("compare nested host view: %v", err)
	}
	if equal, _ := got.Bool(); !equal {
		t.Fatal("nested external views must retain the original host object identity")
	}
}
