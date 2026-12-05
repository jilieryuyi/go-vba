package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

type returnedChildHost struct{}

func (*returnedChildHost) VBATypeName() string { return "ConcreteChild" }
func (*returnedChildHost) ImplementsVBAType(name string) bool {
	return strings.EqualFold(name, "IChild")
}
func (*returnedChildHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if !strings.EqualFold(request.MemberName, "Ping") {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	return runtime.Long(73), nil
}

type unsupportedReturnedChildHost struct{}

func (*unsupportedReturnedChildHost) VBATypeName() string { return "ConcreteUnsupportedChild" }
func (*unsupportedReturnedChildHost) ImplementsVBAType(name string) bool { return false }
func (*unsupportedReturnedChildHost) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Variant{}, ErrUnsupportedMember
}

type returningWidgetHost struct {
	child runtime.Object
}

func (*returningWidgetHost) VBATypeName() string { return "ConcreteWidget" }
func (*returningWidgetHost) ImplementsVBAType(name string) bool {
	return strings.EqualFold(name, "IWidget")
}
func (host *returningWidgetHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	switch {
	case strings.EqualFold(request.MemberName, "GetChild"):
		return runtime.ObjectValue(host.child), nil
	case strings.EqualFold(request.MemberName, "GetOptionalChild"), strings.EqualFold(request.MemberName, "OptionalChild"):
		return runtime.Nothing(), nil
	case strings.EqualFold(request.MemberName, "Child"):
		return runtime.ObjectValue(host.child), nil
	case strings.EqualFold(request.MemberName, "InvalidChild"):
		return runtime.ObjectValue(&unsupportedReturnedChildHost{}), nil
	case strings.EqualFold(request.MemberName, "GetInvalidChild"):
		return runtime.ObjectValue(&unsupportedReturnedChildHost{}), nil
	default:
		return runtime.Variant{}, ErrUnsupportedMember
	}
}

func TestExternalDispatchProjectsObjectReturnToDeclaredInterface(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{RETURNED-INTERFACES}", Version: "1.0", LCID: "0"},
		Name: "ReturnedInterfaces",
		Types: []typelib.Type{
			{
				Name: "IWidget", Kind: typelib.KindDispatch,
				Members: []typelib.Member{
					{Name: "GetChild", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, ReturnType: "IChild"},
					{Name: "GetOptionalChild", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, ReturnType: "IChild"},
					{Name: "GetInvalidChild", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, ReturnType: "IChild"},
					{Name: "Child", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, ReturnType: "IChild"},
					{Name: "OptionalChild", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, ReturnType: "IChild"},
					{Name: "InvalidChild", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, ReturnType: "IChild"},
				},
			},
			{
				Name: "IChild", Kind: typelib.KindDispatch,
				Members: []typelib.Member{
					{Name: "Ping", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, ReturnType: "Long"},
				},
			},
		},
	}
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register type library: %v", err)
	}

	host := &returningWidgetHost{child: &returnedChildHost{}}
	widget, err := ctx.QueryExternalInterface(runtime.ObjectValue(host), "IWidget")
	if err != nil {
		t.Fatalf("query IWidget: %v", err)
	}
	if err := ctx.DeclareVariable("widget", widget); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("child", runtime.Nothing()); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set child = widget.GetChild()")); err != nil {
		t.Fatalf("assign returned interface object: %v", err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("child.Ping()"))
	if err != nil {
		t.Fatalf("dispatch through projected IChild: %v", err)
	}
	if got, _ := result.Int64(); got != 73 {
		t.Fatalf("IChild.Ping() = %v, want 73", result)
	}

	if err := ctx.Execute(parseStatementsForContext("Set child = widget.GetOptionalChild()")); err != nil {
		t.Fatalf("assign Nothing returned for interface type: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set child = widget.Child")); err != nil {
		t.Fatalf("assign Property Get interface object: %v", err)
	}
	propertyResult, err := ctx.Evaluate(parseExpressionForContext("child.Ping()"))
	if err != nil {
		t.Fatalf("dispatch through Property Get projected IChild: %v", err)
	}
	if got, _ := propertyResult.Int64(); got != 73 {
		t.Fatalf("Property Get IChild.Ping() = %v, want 73", propertyResult)
	}
	if err := ctx.Execute(parseStatementsForContext("Set child = widget.OptionalChild")); err != nil {
		t.Fatalf("assign Nothing returned by Property Get: %v", err)
	}
	isNothing, err := ctx.Evaluate(parseExpressionForContext("child Is Nothing"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := isNothing.Bool(); !got {
		t.Fatalf("typed interface return of Nothing = %v, want true", isNothing)
	}
	if err := ctx.Execute(parseStatementsForContext("Set child = widget.GetInvalidChild()")); !errors.Is(err, ErrInvalidInterfaceImplementation) {
		t.Fatalf("invalid declared interface method return error = %v, want ErrInvalidInterfaceImplementation", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set child = widget.InvalidChild")); !errors.Is(err, ErrInvalidInterfaceImplementation) {
		t.Fatalf("invalid declared interface Property Get return error = %v, want ErrInvalidInterfaceImplementation", err)
	}
}
