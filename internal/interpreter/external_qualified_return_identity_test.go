package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

type qualifiedReturnedChildHost struct {
	identity string
}

func (*qualifiedReturnedChildHost) VBATypeName() string { return "ConcreteQualifiedChild" }
func (*qualifiedReturnedChildHost) ImplementsVBAType(name string) bool {
	return strings.EqualFold(name, "IChild")
}
func (host *qualifiedReturnedChildHost) VBAInterfaceTypeIdentity(name string) string {
	if strings.EqualFold(name, "IChild") {
		return host.identity
	}
	return ""
}
func (*qualifiedReturnedChildHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if !strings.EqualFold(request.MemberName, "Ping") {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	return runtime.Long(91), nil
}

type qualifiedReturningWidgetHost struct {
	child runtime.Object
}

func (*qualifiedReturningWidgetHost) VBATypeName() string { return "ConcreteQualifiedWidget" }
func (*qualifiedReturningWidgetHost) ImplementsVBAType(name string) bool {
	return strings.EqualFold(name, "IWidget")
}
func (host *qualifiedReturningWidgetHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if strings.EqualFold(request.MemberName, "GetChild") {
		return runtime.ObjectValue(host.child), nil
	}
	return runtime.Variant{}, ErrUnsupportedMember
}

func TestExternalDispatchProjectsQualifiedReturnInterfaceByTypeIdentity(t *testing.T) {
	childLibraryID := typelib.Identity{GUID: "{QUALIFIED-CHILD-LIB}", Version: "1.0", LCID: "0"}
	rootLibraryID := typelib.Identity{GUID: "{QUALIFIED-ROOT-LIB}", Version: "1.0", LCID: "0"}
	childLibrary := &typelib.Library{
		Identity: childLibraryID,
		Name:     "ChildLibrary",
		Types: []typelib.Type{{
			Name: "IChild", Kind: typelib.KindDispatch, GUID: "{QUALIFIED-CHILD-IID}",
			Members: []typelib.Member{{
				Name: "Ping", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, ReturnType: "Long",
			}},
		}},
	}
	rootLibrary := &typelib.Library{
		Identity: rootLibraryID,
		Name:     "RootLibrary",
		References: []typelib.Identity{childLibraryID},
		Types: []typelib.Type{{
			Name: "IWidget", Kind: typelib.KindDispatch, GUID: "{QUALIFIED-WIDGET-IID}",
			Members: []typelib.Member{{
				Name: "GetChild", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				ReturnType: "IChild", ReturnTypeLibrary: &childLibraryID,
			}},
		}},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.registerExternalTypeLibraries([]*typelib.Library{childLibrary, rootLibrary}); err != nil {
		t.Fatalf("register referenced type libraries: %v", err)
	}

	childIdentity := (typelib.TypeIdentity{
		Library: childLibraryID, GUID: "{QUALIFIED-CHILD-IID}", Name: "IChild", Kind: typelib.KindDispatch,
	}).Key()
	childHost := &qualifiedReturnedChildHost{identity: childIdentity}
	widgetHost := &qualifiedReturningWidgetHost{child: childHost}
	widget, err := ctx.QueryExternalInterface(runtime.ObjectValue(widgetHost), "IWidget")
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
		t.Fatalf("assign cross-library returned interface: %v", err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("child.Ping()"))
	if err != nil {
		t.Fatalf("dispatch through qualified IChild identity: %v", err)
	}
	if got, _ := result.Int64(); got != 91 {
		t.Fatalf("IChild.Ping() = %v, want 91", result)
	}

	childHost.identity = (typelib.TypeIdentity{
		Library: rootLibraryID, GUID: "{SAME-NAME-WRONG-IID}", Name: "IChild", Kind: typelib.KindDispatch,
	}).Key()
	if err := ctx.Execute(parseStatementsForContext("Set child = widget.GetChild()")); !errors.Is(err, ErrInvalidInterfaceImplementation) {
		t.Fatalf("mismatched returned interface identity error = %v, want ErrInvalidInterfaceImplementation", err)
	}
}
