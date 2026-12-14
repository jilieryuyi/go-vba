package interpreter

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/lexer"
	"github.com/jilieryuyi/go-vba/internal/parser"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/typelib"
)

type testHostObject struct {
	mu        sync.RWMutex
	members   map[string]runtime.Variant
	revisions map[string]uint64
}

func (o *testHostObject) ReadMember(name string) (runtime.Variant, error) {
	o.mu.RLock()
	defer o.mu.RUnlock()
	value, ok := o.members[strings.ToLower(name)]
	if !ok {
		return runtime.Variant{}, fmt.Errorf("unknown host member %s", name)
	}
	return value.Clone(), nil
}

func (o *testHostObject) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Add") || len(arguments) != 2 {
		return runtime.Variant{}, fmt.Errorf("unsupported host invocation %s", name)
	}
	left, err := arguments[0].Int64()
	if err != nil {
		return runtime.Variant{}, err
	}
	right, err := arguments[1].Int64()
	if err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Long(int32(left + right)), nil
}

func (o *testHostObject) LetMember(name string, value runtime.Variant) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.members == nil {
		o.members = make(map[string]runtime.Variant)
	}
	key := strings.ToLower(name)
	o.members[key] = value.Clone()
	if o.revisions == nil { o.revisions = make(map[string]uint64) }
	o.revisions[key]++
	return nil
}



func (o *testHostObject) HostMemberLocationRevision(name string, arguments []runtime.NamedArgument) (uint64, error) {
	o.mu.RLock()
	defer o.mu.RUnlock()
	key := strings.ToLower(name)
	for _, argument := range arguments {
		value, err := argument.Value.Int64()
		if err != nil { return 0, err }
		key += "|" + strings.ToLower(argument.Name) + "=" + fmt.Sprint(value)
	}
	return o.revisions[key], nil
}

func (o *testHostObject) HostMemberRevision(name string) (uint64, error) {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.revisions[strings.ToLower(name)], nil
}

func (o *testHostObject) HostMemberLocationSnapshot(name string, arguments []runtime.NamedArgument) (runtime.Variant, uint64, error) {
	o.mu.RLock()
	defer o.mu.RUnlock()
	key := strings.ToLower(name)
	for _, argument := range arguments {
		value, err := argument.Value.Int64()
		if err != nil { return runtime.Variant{}, 0, err }
		key += "|" + strings.ToLower(argument.Name) + "=" + fmt.Sprint(value)
	}
	value, ok := o.members[key]
	if !ok { return runtime.Variant{}, o.revisions[key], fmt.Errorf("unknown host member location %s", key) }
	return value.Clone(), o.revisions[key], nil
}

func (o *testHostObject) SetMember(name string, value runtime.Variant) error {
	if value.Kind() != runtime.ObjectKind && value.Kind() != runtime.NothingKind {
		return fmt.Errorf("Set requires object reference")
	}
	return o.LetMember(name, value)
}

func TestHostObjectMemberReadAndInvocation(t *testing.T) {
	host := &testHostObject{members: map[string]runtime.Variant{
		"caption": runtime.String("before"),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("obj.Caption"))
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := value.Text(); text != "before" {
		t.Fatalf("member value = %q, want before", text)
	}
	value, err = ctx.Evaluate(parseExpressionForContext("obj.Add(19, 23)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 42 {
		t.Fatalf("member call result = %d, want 42", number)
	}
}

func TestHostObjectMemberLetAndSetAssignments(t *testing.T) {
	host := &testHostObject{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("obj.Caption = \"updated\"")); err != nil {
		t.Fatal(err)
	}
	if got, _ := host.members["caption"].Text(); got != "updated" {
		t.Fatalf("Let member = %q, want updated", got)
	}
	if err := ctx.Execute(parseStatementsForContext("Set obj.Child = Nothing")); err != nil {
		t.Fatal(err)
	}
	if host.members["child"].Kind() != runtime.NothingKind {
		t.Fatalf("Set member kind = %s, want Nothing", host.members["child"].Kind())
	}
}

func TestHostMemberInvocationRejectsNamedArguments(t *testing.T) {
	host := &testHostObject{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("obj.Add(left:=1, right:=2)")); err == nil {
		t.Fatal("expected positional-only host adapter to reject named arguments")
	}
}

type namedTestHostObject struct {
	called bool
}

func (o *namedTestHostObject) InvokeMemberWithNamedArguments(name string, arguments []runtime.NamedArgument) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Add") {
		return runtime.Variant{}, fmt.Errorf("unsupported host invocation %s", name)
	}
	values := make(map[string]int64, len(arguments))
	for _, argument := range arguments {
		if argument.Name == "" {
			return runtime.Variant{}, fmt.Errorf("expected named argument")
		}
		number, err := argument.Value.Int64()
		if err != nil {
			return runtime.Variant{}, err
		}
		key := strings.ToLower(argument.Name)
		if _, exists := values[key]; exists {
			return runtime.Variant{}, fmt.Errorf("duplicate named argument %s", argument.Name)
		}
		values[key] = number
	}
	left, hasLeft := values["left"]
	right, hasRight := values["right"]
	if !hasLeft || !hasRight || len(values) != 2 {
		return runtime.Variant{}, fmt.Errorf("Add requires left and right")
	}
	o.called = true
	return runtime.Long(int32(left + right)), nil
}

func TestHostMemberInvocationSupportsNamedArgumentsThroughAdapter(t *testing.T) {
	host := &namedTestHostObject{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("obj.Add(right:=23, left:=19)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 42 {
		t.Fatalf("named host call result = %d, want 42", number)
	}
	if !host.called {
		t.Fatal("named host adapter was not invoked")
	}
}


func TestHostCallArgumentPreflightRunsBeforeArgumentEvaluation(t *testing.T) {
	host := &namedTestHostObject{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	_, err := ctx.Evaluate(parseExpressionForContext("obj.Add(left:=UnknownSideEffect(), LEFT:=2)"))
	if err == nil {
		t.Fatal("expected duplicate named argument error")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "duplicate named host argument") {
		t.Fatalf("argument expression was evaluated before structural validation: %v", err)
	}
	if host.called {
		t.Fatal("host adapter must not be invoked for structurally invalid arguments")
	}
}


type dispatchTestHostObject struct {
	request runtime.DispatchRequest
	called  bool
}

func (o *dispatchTestHostObject) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	o.request = request
	o.called = true
	var total int64
	for _, argument := range request.Arguments {
		value, err := argument.Value.Int64()
		if err != nil {
			return runtime.Variant{}, err
		}
		total += value
	}
	return runtime.Long(int32(total)), nil
}

func TestHostMemberInvocationPrefersDispatchContract(t *testing.T) {
	host := &dispatchTestHostObject{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("obj.Add(19, right:=23)"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 42 {
		t.Fatalf("dispatch result = %d, want 42", got)
	}
	if !host.called {
		t.Fatal("DispatchMemberInvoker was not called")
	}
	if host.request.MemberName != "Add" || host.request.InvokeKind != runtime.DispatchInvokeMethod {
		t.Fatalf("dispatch descriptor = %+v, want Add method", host.request)
	}
	if host.request.HasDISPID || host.request.LibraryIdentity != "" || host.request.TypeName != "" {
		t.Fatalf("unresolved type-library metadata should remain unset: %+v", host.request)
	}
	if len(host.request.Arguments) != 2 {
		t.Fatalf("dispatch argument count = %d, want 2", len(host.request.Arguments))
	}
	if host.request.Arguments[0].Name != "" || host.request.Arguments[1].Name != "right" {
		t.Fatalf("dispatch argument source order/names lost: %+v", host.request.Arguments)
	}
	if left, _ := host.request.Arguments[0].Value.Int64(); left != 19 {
		t.Fatalf("first dispatch argument = %d, want 19", left)
	}
}

type registeredExternalDispatchHost struct {
	dispatchTestHostObject
}

func (*registeredExternalDispatchHost) VBATypeName() string { return "IWidget" }

func (o *registeredExternalDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	o.request = request
	o.called = true
	return runtime.Long(7), nil
}

func TestRegisteredExternalMemberUsesTypeLibrarySignatureDuringVBAInvocation(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{AUTOMATION}", Version: "1.0", LCID: "0"},
		Name: "Automation",
		Types: []typelib.Type{{
			Name: "IWidget", Kind: typelib.KindDispatch,
			Members: []typelib.Member{{
				Name: "Open", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				DISPID: 42, HasDISPID: true, ReturnType: "Long",
				Parameters: []typelib.Parameter{
					{Name: "fileName", Type: "String", Direction: typelib.DirectionIn},
					{Name: "mode", Type: "Long", Direction: typelib.DirectionIn, Optional: true, HasDefault: true, Default: int64(1)},
					{Name: "locale", Type: "Long", IsLCID: true},
					{Name: "result", Type: "Long", IsRetval: true},
				},
			}},
		}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	host := &registeredExternalDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("obj.Open(\"report.xlsx\")"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 7 {
		t.Fatalf("host result = %d, want 7", got)
	}
	request := host.request
	if !host.called || request.LibraryName != "Automation" || request.TypeName != "IWidget" ||
		request.MemberName != "Open" || request.DISPID != 42 || !request.HasDISPID ||
		request.InvokeKind != runtime.DispatchInvokeMethod {
		t.Fatalf("dispatch metadata not resolved: called=%v request=%+v", host.called, request)
	}
	if len(request.Arguments) != 4 {
		t.Fatalf("got %d Automation slots, want 4", len(request.Arguments))
	}
	if request.Arguments[0].Name != "fileName" {
		t.Fatalf("first argument slot = %+v", request.Arguments[0])
	}
	if !request.Arguments[1].Missing || request.Arguments[1].Default.Kind() != runtime.LongKind {
		t.Fatalf("optional default not mapped: %+v", request.Arguments[1])
	}
	if !request.Arguments[2].IsLCID || !request.Arguments[2].Missing ||
		!request.Arguments[3].IsRetval || !request.Arguments[3].Missing {
		t.Fatalf("hidden slots not mapped: %+v %+v", request.Arguments[2], request.Arguments[3])
	}
}

func TestRegisteredExternalMemberRejectsDuplicateBinding(t *testing.T) {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{AUTOMATION}", Version: "1.0", LCID: "0"},
		Name: "Automation",
		Types: []typelib.Type{{Name: "IWidget", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "Open", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterExternalMemberBinding(symbol); err == nil {
		t.Fatal("expected duplicate external member binding to be rejected")
	}
}

type propertyDispatchHost struct {
	requests []runtime.DispatchRequest
}

func (*propertyDispatchHost) VBATypeName() string { return "IPropertyBag" }

func (o *propertyDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	o.requests = append(o.requests, request)
	if request.InvokeKind == runtime.DispatchInvokePropertyGet {
		return runtime.String("read-value"), nil
	}
	return runtime.Empty(), nil
}

func propertySymbol(kind typelib.InvokeKind, parameters ...typelib.Parameter) *semantic.Symbol {
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{PROPERTY-BAG}", Version: "1.0", LCID: "0"},
		Name: "PropertyBag",
		Types: []typelib.Type{{Name: "IPropertyBag", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "Item", Kind: typelib.MemberProperty, InvokeKind: kind, DISPID: 7, HasDISPID: true, Parameters: parameters,
		}}}},
	}
	return &semantic.Symbol{Name: "Item", Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: &library.Types[0].Members[0]}
}

type byRefDispatchHost struct {
	request runtime.DispatchRequest
}

func (*byRefDispatchHost) VBATypeName() string { return "IByRefHost" }

func (host *byRefDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.request = request
	if len(request.Arguments) == 0 || request.Arguments[0].Reference == nil {
		return runtime.Variant{}, fmt.Errorf("expected live ByRef reference in first argument")
	}
	current, err := request.Arguments[0].Reference.Read()
	if err != nil { return runtime.Variant{}, err }
	number, err := current.Int64()
	if err != nil { return runtime.Variant{}, err }
	if err := request.Arguments[0].Reference.Write(runtime.Long(int32(number + 5))); err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Empty(), nil
}

func TestRegisteredExternalByRefArgumentWritesBackToVBAVariable(t *testing.T) {
	host := &byRefDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{BYREF-HOST}", Version: "1.0", LCID: "0"},
		Name: "ByRefHost",
		Types: []typelib.Type{{Name: "IByRefHost", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{{Name: "target", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true}},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("counter", runtime.Long(7)); err != nil { t.Fatal(err) }
	if _, err := ctx.Evaluate(parseExpressionForContext("host.Mutate(counter)")); err != nil { t.Fatal(err) }
	value, err := ctx.Resolve("counter")
	if err != nil { t.Fatal(err) }
	number, _ := value.Int64()
	if number != 12 { t.Fatalf("ByRef write-back = %d, want 12", number) }
	if host.request.Arguments[0].Reference == nil || !host.request.Arguments[0].ByReference {
		t.Fatalf("dispatch did not carry a ByRef reference: %+v", host.request.Arguments[0])
	}
}

func TestRegisteredExternalByRefRejectsNonAssignableExpression(t *testing.T) {
	host := &byRefDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{BYREF-HOST-2}", Version: "1.0", LCID: "0"},
		Name: "ByRefHost",
		Types: []typelib.Type{{Name: "IByRefHost", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{{Name: "target", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true}},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if _, err := ctx.Evaluate(parseExpressionForContext("host.Mutate(1 + 2)")); err == nil {
		t.Fatal("expected a ByRef temporary expression to be rejected")
	}
}

func TestRegisteredExternalPropertyGetUsesDispatchPropertyGet(t *testing.T) {
	host := &propertyDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterExternalMemberBinding(propertySymbol(typelib.InvokePropertyGet)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("obj.Item"))
	if err != nil { t.Fatal(err) }
	if got, _ := value.Text(); got != "read-value" { t.Fatalf("property value = %q", got) }
	if len(host.requests) != 1 || host.requests[0].InvokeKind != runtime.DispatchInvokePropertyGet || host.requests[0].DISPID != 7 {
		t.Fatalf("property get dispatch = %+v", host.requests)
	}
}

func TestRegisteredExternalIndexedPropertyLetUsesDispatchPropertyPut(t *testing.T) {
	host := &propertyDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	symbol := propertySymbol(typelib.InvokePropertyPut,
		typelib.Parameter{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
		typelib.Parameter{Name: "rhs", Type: "String", Direction: typelib.DirectionIn},
	)
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("obj.Item(3) = \"changed\"")); err != nil { t.Fatal(err) }
	if len(host.requests) != 1 { t.Fatalf("got %d dispatches", len(host.requests)) }
	request := host.requests[0]
	if request.InvokeKind != runtime.DispatchInvokePropertyPut || len(request.Arguments) != 2 {
		t.Fatalf("property put request = %+v", request)
	}
	if got, _ := request.Arguments[0].Value.Int64(); got != 3 { t.Fatalf("index = %d", got) }
	if got, _ := request.Arguments[1].Value.Text(); got != "changed" { t.Fatalf("assigned value = %q", got) }
}

func TestRegisteredExternalPropertySetUsesDispatchPropertyPutRef(t *testing.T) {
	host := &propertyDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	symbol := propertySymbol(typelib.InvokePropertyPutRef,
		typelib.Parameter{Name: "rhs", Type: "Object", Direction: typelib.DirectionIn, ByReference: true},
	)
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("child", runtime.Nothing()); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("Set obj.Item = child")); err != nil { t.Fatal(err) }
	if len(host.requests) != 1 || host.requests[0].InvokeKind != runtime.DispatchInvokePropertyPutRef {
		t.Fatalf("property putref request = %+v", host.requests)
	}
}

func TestRegisteredExternalOptionalMiddleArgumentMapsLaterNamedArgument(t *testing.T) {
	host := &registeredExternalDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{AUTOMATION-OPTIONAL-MIDDLE}", Version: "1.0", LCID: "0"},
		Name: "AutomationOptionalMiddle",
		Types: []typelib.Type{{Name: "IWidget", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "Probe", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{
				{Name: "first", Type: "Long", Direction: typelib.DirectionIn},
				{Name: "middle", Type: "Long", Direction: typelib.DirectionIn, Optional: true, HasDefault: true, Default: int64(17)},
				{Name: "last", Type: "Long", Direction: typelib.DirectionIn},
			},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }

	if _, err := ctx.Evaluate(parseExpressionForContext("obj.Probe(11, last:=33)")); err != nil {
		t.Fatalf("invoke external member with omitted middle Optional and later named argument: %v", err)
	}
	request := host.request
	if !host.called || request.MemberName != "Probe" || request.InvokeKind != runtime.DispatchInvokeMethod {
		t.Fatalf("dispatch request = %+v, called=%v; want Probe method", request, host.called)
	}
	if len(request.Arguments) != 3 {
		t.Fatalf("Automation argument slots = %+v, want first/middle/last", request.Arguments)
	}
	if request.Arguments[0].Name != "first" || request.Arguments[1].Name != "middle" || request.Arguments[2].Name != "last" {
		t.Fatalf("Automation slot names = %+v, want first/middle/last in signature order", request.Arguments)
	}
	if got, err := request.Arguments[0].Value.Int64(); err != nil || got != 11 {
		t.Fatalf("first slot = %v, %v; want 11", request.Arguments[0].Value, err)
	}
	if !request.Arguments[1].Missing || request.Arguments[1].Default.Kind() != runtime.LongKind {
		t.Fatalf("omitted middle Optional slot = %+v, want Missing with Long default", request.Arguments[1])
	}
	if got, err := request.Arguments[1].Default.Int64(); err != nil || got != 17 {
		t.Fatalf("middle Optional default = %v, %v; want 17", request.Arguments[1].Default, err)
	}
	if got, err := request.Arguments[2].Value.Int64(); err != nil || got != 33 {
		t.Fatalf("later named slot = %v, %v; want 33", request.Arguments[2].Value, err)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}

func TestRegisteredExternalOptionalMissingIsPreservedAsMissing(t *testing.T) {
	host := &registeredExternalDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{AUTOMATION}", Version: "1.0", LCID: "0"},
		Name: "Automation",
		Types: []typelib.Type{{Name: "IWidget", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "Open", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{
				{Name: "path", Type: "String", Direction: typelib.DirectionIn},
				{Name: "mode", Type: "Long", Direction: typelib.DirectionIn, Optional: true},
			},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if _, err := ctx.Evaluate(parseExpressionForContext("obj.Open(\"x\", )")); err != nil { t.Fatal(err) }
	if len(host.request.Arguments) != 2 || !host.request.Arguments[1].Missing || host.request.Arguments[1].Value.Kind() != runtime.MissingKind {
		t.Fatalf("explicit Missing was not preserved: %+v", host.request.Arguments)
	}
}

func TestRegisterExternalPropertyGetAndPutForSameMember(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	get := propertySymbol(typelib.InvokePropertyGet)
	put := propertySymbol(typelib.InvokePropertyPut, typelib.Parameter{Name: "rhs", Type: "String"})
	if err := ctx.RegisterExternalMemberBinding(get); err != nil { t.Fatal(err) }
	if err := ctx.RegisterExternalMemberBinding(put); err != nil {
		t.Fatalf("Get and Put bindings for same property should coexist: %v", err)
	}
	putRef := propertySymbol(typelib.InvokePropertyPutRef, typelib.Parameter{Name: "rhs", Type: "Object"})
	if err := ctx.RegisterExternalMemberBinding(putRef); err != nil {
		t.Fatalf("Get, Put and PutRef bindings for same property should coexist: %v", err)
	}
}

func TestRegisteredExternalByRefParenthesesUseDetachedTemporary(t *testing.T) {
	host := &byRefDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{BYREF-HOST-PAREN}", Version: "1.0", LCID: "0"},
		Name: "ByRefHost",
		Types: []typelib.Type{{Name: "IByRefHost", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{{Name: "target", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true}},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("counter", runtime.Long(7)); err != nil { t.Fatal(err) }
	if _, err := ctx.Evaluate(parseExpressionForContext("host.Mutate((counter))")); err != nil { t.Fatal(err) }
	value, err := ctx.Resolve("counter")
	if err != nil { t.Fatal(err) }
	number, _ := value.Int64()
	if number != 7 { t.Fatalf("parenthesized ByRef temporary leaked write-back: %d", number) }
	if host.request.Arguments[0].Reference == nil { t.Fatal("parenthesized ByRef did not receive detached temporary reference") }
}

type byRefPropertyDispatchHost struct { value runtime.Variant }

func (*byRefPropertyDispatchHost) VBATypeName() string { return "IByRefPropertyHost" }

func (host *byRefPropertyDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	switch strings.ToLower(request.MemberName) {
	case "value":
		switch request.InvokeKind {
		case runtime.DispatchInvokePropertyGet:
			return host.value.Clone(), nil
		case runtime.DispatchInvokePropertyPut:
			if len(request.Arguments) == 0 { return runtime.Variant{}, fmt.Errorf("missing property value") }
			host.value = request.Arguments[len(request.Arguments)-1].Value.Clone()
			return runtime.Empty(), nil
		}
	case "mutate":
		if len(request.Arguments) == 0 || request.Arguments[0].Reference == nil {
			return runtime.Variant{}, fmt.Errorf("missing ByRef argument reference")
		}
		current, err := request.Arguments[0].Reference.Read()
		if err != nil { return runtime.Variant{}, err }
		number, err := current.Int64()
		if err != nil { return runtime.Variant{}, err }
		if err := request.Arguments[0].Reference.Write(runtime.Long(int32(number + 9))); err != nil { return runtime.Variant{}, err }
		return runtime.Empty(), nil
	}
	return runtime.Variant{}, fmt.Errorf("unsupported dispatch %s %s", request.MemberName, request.InvokeKind)
}

func TestRegisteredExternalByRefPropertyLValueWritesThroughPropertyPut(t *testing.T) {
	host := &byRefPropertyDispatchHost{value: runtime.Long(4)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{BYREF-PROPERTY}", Version: "1.0", LCID: "0"},
		Name: "ByRefProperty",
		Types: []typelib.Type{{Name: "IByRefPropertyHost", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet},
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{{Name: "rhs", Type: "Long"}}},
			{Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{{Name: "target", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true}}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatal(err) }
	}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if _, err := ctx.Evaluate(parseExpressionForContext("host.Mutate(host.Value)")); err != nil { t.Fatal(err) }
	if number, _ := host.value.Int64(); number != 13 {
		t.Fatalf("ByRef property value = %d, want 13", number)
	}
}


type indexedByRefPropertyHost struct {
	value runtime.Variant
	lastIndex int64
	invocations []runtime.DispatchInvokeKind
}

func (*indexedByRefPropertyHost) VBATypeName() string { return "IIndexedByRefPropertyHost" }

func (host *indexedByRefPropertyHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.invocations = append(host.invocations, request.InvokeKind)
	switch strings.ToLower(request.MemberName) {
	case "item":
		if request.InvokeKind == runtime.DispatchInvokePropertyGet {
			if len(request.Arguments) != 1 { return runtime.Variant{}, fmt.Errorf("Item get: got %d arguments, want 1", len(request.Arguments)) }
			index, err := request.Arguments[0].Value.Int64()
			if err != nil { return runtime.Variant{}, err }
			host.lastIndex = index
			return host.value.Clone(), nil
		}
		if request.InvokeKind == runtime.DispatchInvokePropertyPut {
			if len(request.Arguments) != 2 { return runtime.Variant{}, fmt.Errorf("Item put: got %d arguments, want 2", len(request.Arguments)) }
			index, err := request.Arguments[0].Value.Int64()
			if err != nil { return runtime.Variant{}, err }
			host.lastIndex = index
			host.value = request.Arguments[1].Value.Clone()
			return runtime.Empty(), nil
		}
	case "mutate":
		if len(request.Arguments) != 1 || request.Arguments[0].Reference == nil {
			return runtime.Variant{}, fmt.Errorf("Mutate: missing ByRef reference")
		}
		current, err := request.Arguments[0].Reference.Read()
		if err != nil { return runtime.Variant{}, err }
		number, err := current.Int64()
		if err != nil { return runtime.Variant{}, err }
		if err := request.Arguments[0].Reference.Write(runtime.Long(int32(number + 3))); err != nil { return runtime.Variant{}, err }
		return runtime.Empty(), nil
	}
	return runtime.Variant{}, fmt.Errorf("unsupported dispatch %s %s", request.MemberName, request.InvokeKind)
}

func TestRegisteredExternalIndexedPropertyByRefWritesThroughGetAndPut(t *testing.T) {
	host := &indexedByRefPropertyHost{value: runtime.Long(8)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{INDEXED-BYREF-PROPERTY}", Version: "1.0", LCID: "0"},
		Name: "IndexedByRefProperty",
		Types: []typelib.Type{{Name: "IIndexedByRefPropertyHost", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}}},
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}, {Name: "rhs", Type: "Long", Direction: typelib.DirectionIn}}},
			{Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{{Name: "target", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true}}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatal(err) }
	}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if _, err := ctx.Evaluate(parseExpressionForContext("host.Mutate(host.Item(5))")); err != nil { t.Fatal(err) }
	if number, _ := host.value.Int64(); number != 11 {
		t.Fatalf("indexed property ByRef write-back = %d, want 11", number)
	}
	if host.lastIndex != 5 {
		t.Fatalf("indexed property write-back used index %d, want 5", host.lastIndex)
	}
	want := []runtime.DispatchInvokeKind{
		runtime.DispatchInvokePropertyGet,
		runtime.DispatchInvokeMethod,
		runtime.DispatchInvokePropertyPut,
	}
	if len(host.invocations) != len(want) {
		t.Fatalf("got dispatch sequence %v, want %v", host.invocations, want)
	}
	for i := range want {
		if host.invocations[i] != want[i] {
			t.Fatalf("dispatch sequence = %v, want %v", host.invocations, want)
		}
	}
}


func TestHostObjectMemberInvocationFromParsedVBAProcedure(t *testing.T) {
	host := &testHostObject{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}

	source := `Option Explicit
Public Function Calculate(ByVal target As Object) As Long
    Calculate = target.Add(19, 23)
End Function
`
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("HostSourceModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register parsed VBA module: %v", err)
	}

	result, err := ctx.Evaluate(parseExpressionForContext("Calculate(obj)"))
	if err != nil {
		t.Fatalf("execute parsed VBA procedure: %v", err)
	}
	number, err := result.Int64()
	if err != nil || number != 42 {
		t.Fatalf("Calculate(obj) = %v, %v; want 42", result, err)
	}
}


func TestIndexedHostPropertyGetAndLetFromParsedVBAProcedures(t *testing.T) {
	host := &propertyDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	get := propertySymbol(typelib.InvokePropertyGet,
		typelib.Parameter{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
	)
	put := propertySymbol(typelib.InvokePropertyPut,
		typelib.Parameter{Name: "index", Type: "Long", Direction: typelib.DirectionIn},
		typelib.Parameter{Name: "rhs", Type: "String", Direction: typelib.DirectionIn},
	)
	if err := ctx.RegisterExternalMemberBinding(get); err != nil {
		t.Fatalf("register Property Get binding: %v", err)
	}
	if err := ctx.RegisterExternalMemberBinding(put); err != nil {
		t.Fatalf("register Property Let binding: %v", err)
	}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}

	source := `Option Explicit
Public Function ReadItem(ByVal target As Object) As String
    ReadItem = target.Item(3)
End Function

Public Sub WriteItem(ByVal target As Object)
    target.Item(3) = "changed"
End Sub
`
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("IndexedHostPropertyModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register parsed VBA module: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("ReadItem(obj)"))
	if err != nil {
		t.Fatalf("execute parsed Property Get: %v", err)
	}
	if got, _ := value.Text(); got != "read-value" {
		t.Fatalf("ReadItem(obj) = %q, want read-value", got)
	}
	if len(host.requests) != 1 {
		t.Fatalf("Property Get dispatch count = %d, want 1", len(host.requests))
	}
	getRequest := host.requests[0]
	if getRequest.InvokeKind != runtime.DispatchInvokePropertyGet || len(getRequest.Arguments) != 1 {
		t.Fatalf("Property Get request = %+v", getRequest)
	}
	if index, _ := getRequest.Arguments[0].Value.Int64(); index != 3 {
		t.Fatalf("Property Get index = %d, want 3", index)
	}

	if err := ctx.Execute(parseStatementsForContext("WriteItem(obj)")); err != nil {
		t.Fatalf("execute parsed Property Let: %v", err)
	}
	if len(host.requests) != 2 {
		t.Fatalf("Property Let dispatch count = %d, want 2", len(host.requests))
	}
	putRequest := host.requests[1]
	if putRequest.InvokeKind != runtime.DispatchInvokePropertyPut || len(putRequest.Arguments) != 2 {
		t.Fatalf("Property Let request = %+v", putRequest)
	}
	if index, _ := putRequest.Arguments[0].Value.Int64(); index != 3 {
		t.Fatalf("Property Let index = %d, want 3", index)
	}
	if assigned, _ := putRequest.Arguments[1].Value.Text(); assigned != "changed" {
		t.Fatalf("Property Let assigned value = %q, want changed", assigned)
	}
}


func TestIndexedHostPropertySetFromParsedVBAProcedure(t *testing.T) {
	host := &propertyDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	putRef := propertySymbol(typelib.InvokePropertyPutRef,
		typelib.Parameter{Name: "rhs", Type: "Object", Direction: typelib.DirectionIn, ByReference: true},
	)
	if err := ctx.RegisterExternalMemberBinding(putRef); err != nil {
		t.Fatalf("register Property Set binding: %v", err)
	}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("child", runtime.Nothing()); err != nil {
		t.Fatal(err)
	}

	source := `Option Explicit
Public Sub AttachChild(ByVal target As Object, ByVal value As Object)
    Set target.Item = value
End Sub
`
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("HostPropertySetModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register parsed VBA module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("AttachChild(obj, child)")); err != nil {
		t.Fatalf("execute parsed Property Set: %v", err)
	}
	if len(host.requests) != 1 {
		t.Fatalf("Property Set dispatch count = %d, want 1", len(host.requests))
	}
	request := host.requests[0]
	if request.InvokeKind != runtime.DispatchInvokePropertyPutRef {
		t.Fatalf("Property Set invoke kind = %v, want PropertyPutRef", request.InvokeKind)
	}
	if len(request.Arguments) != 1 || request.Arguments[0].Value.Kind() != runtime.NothingKind {
		t.Fatalf("Property Set arguments = %+v, want one Nothing object reference", request.Arguments)
	}
}

func TestHostByRefParameterWriteBackFromParsedVBAProcedure(t *testing.T) {
	host := &byRefDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{PARSED-BYREF-HOST}", Version: "1.0", LCID: "0"},
		Name: "ParsedByRefHost",
		Types: []typelib.Type{{Name: "IByRefHost", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{{Name: "target", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true}},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
		t.Fatalf("register Host ByRef method: %v", err)
	}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}

	source := `Option Explicit
Public Sub Increment(ByVal target As Object, ByRef amount As Long)
    target.Mutate amount
End Sub
`
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("HostByRefSourceModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register parsed VBA module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Increment(obj, counter)")); err != nil {
		t.Fatalf("execute parsed ByRef procedure: %v", err)
	}
	value, err := ctx.Resolve("counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 12 {
		t.Fatalf("counter after parsed ByRef call = %d, want 12", got)
	}
	if len(host.request.Arguments) != 1 || !host.request.Arguments[0].ByReference || host.request.Arguments[0].Reference == nil {
		t.Fatalf("Host dispatch did not receive ByRef argument: %+v", host.request.Arguments)
	}
}


type parsedHostAliasDispatch struct {
	secondObserved int64
	firstIsReference bool
	secondIsReference bool
}

func (*parsedHostAliasDispatch) VBATypeName() string { return "IParsedHostAliasDispatch" }

func (host *parsedHostAliasDispatch) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if !strings.EqualFold(request.MemberName, "MutateBoth") || request.InvokeKind != runtime.DispatchInvokeMethod {
		return runtime.Variant{}, fmt.Errorf("unexpected dispatch %s %s", request.MemberName, request.InvokeKind)
	}
	if len(request.Arguments) != 2 {
		return runtime.Variant{}, fmt.Errorf("MutateBoth got %d arguments, want 2", len(request.Arguments))
	}
	first, second := request.Arguments[0], request.Arguments[1]
	host.firstIsReference = first.ByReference && first.Reference != nil
	host.secondIsReference = second.ByReference && second.Reference != nil
	if !host.firstIsReference || !host.secondIsReference {
		return runtime.Variant{}, fmt.Errorf("expected two live ByRef references: %+v", request.Arguments)
	}
	if err := first.Reference.Write(runtime.Long(20)); err != nil {
		return runtime.Variant{}, err
	}
	observed, err := second.Reference.Read()
	if err != nil {
		return runtime.Variant{}, err
	}
	host.secondObserved, err = observed.Int64()
	if err != nil {
		return runtime.Variant{}, err
	}
	if err := second.Reference.Write(runtime.Long(int32(host.secondObserved + 2))); err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Empty(), nil
}

func TestHostByRefAliasIsPreservedThroughParsedVBAProcedure(t *testing.T) {
	host := &parsedHostAliasDispatch{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{PARSED-HOST-ALIAS}", Version: "1.0", LCID: "0"},
		Name: "ParsedHostAlias",
		Types: []typelib.Type{{Name: "IParsedHostAliasDispatch", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "MutateBoth", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{
				{Name: "first", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
				{Name: "second", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
			},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
		t.Fatalf("register Host alias method: %v", err)
	}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}

	source := `Option Explicit
Public Sub MutateAlias(ByVal target As Object, ByRef amount As Long)
    target.MutateBoth amount, amount
End Sub
`
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("HostByRefAliasModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register parsed VBA module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("MutateAlias(obj, counter)")); err != nil {
		t.Fatalf("execute parsed alias procedure: %v", err)
	}
	value, err := ctx.Resolve("counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := value.Int64(); got != 22 {
		t.Fatalf("counter after aliased Host writes = %d, want 22", got)
	}
	if host.secondObserved != 20 {
		t.Fatalf("second Host ByRef alias observed %d, want shared value 20", host.secondObserved)
	}
	if !host.firstIsReference || !host.secondIsReference {
		t.Fatalf("Host arguments did not preserve both ByRef references")
	}
}


type parsedHostMixedPassingDispatch struct {
	byValObserved int64
	byValFlag bool
	byRefFlag bool
}

func (*parsedHostMixedPassingDispatch) VBATypeName() string { return "IParsedHostMixedPassingDispatch" }

func (host *parsedHostMixedPassingDispatch) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if !strings.EqualFold(request.MemberName, "MutateMixed") || request.InvokeKind != runtime.DispatchInvokeMethod {
		return runtime.Variant{}, fmt.Errorf("unexpected dispatch %s %s", request.MemberName, request.InvokeKind)
	}
	if len(request.Arguments) != 2 {
		return runtime.Variant{}, fmt.Errorf("MutateMixed got %d arguments, want 2", len(request.Arguments))
	}
	byVal, byRef := request.Arguments[0], request.Arguments[1]
	host.byValFlag = !byVal.ByReference && byVal.Reference == nil
	host.byRefFlag = byRef.ByReference && byRef.Reference != nil
	var err error
	host.byValObserved, err = byVal.Value.Int64()
	if err != nil {
		return runtime.Variant{}, err
	}
	if !host.byRefFlag {
		return runtime.Variant{}, fmt.Errorf("second argument did not preserve ByRef metadata: %+v", byRef)
	}
	current, err := byRef.Reference.Read()
	if err != nil {
		return runtime.Variant{}, err
	}
	if got, valueErr := current.Int64(); valueErr != nil || got != 7 {
		return runtime.Variant{}, fmt.Errorf("initial ByRef value = %v, %v; want 7", current, valueErr)
	}
	if err := byRef.Reference.Write(runtime.Long(31)); err != nil {
		return runtime.Variant{}, err
	}
	// Re-read the ByVal argument after the ByRef write. It must remain the
	// call-time value rather than becoming an alias of the caller's variable.
	if got, valueErr := byVal.Value.Int64(); valueErr != nil || got != 7 {
		return runtime.Variant{}, fmt.Errorf("ByVal snapshot changed after ByRef write: %v, %v; want 7", byVal.Value, valueErr)
	}
	return runtime.Empty(), nil
}

func TestHostByValAndByRefMixedPassingFromParsedVBAProcedure(t *testing.T) {
	host := &parsedHostMixedPassingDispatch{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{PARSED-HOST-MIXED-PASSING}", Version: "1.0", LCID: "0"},
		Name: "ParsedHostMixedPassing",
		Types: []typelib.Type{{Name: "IParsedHostMixedPassingDispatch", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "MutateMixed", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{
				{Name: "snapshot", Type: "Long", Direction: typelib.DirectionIn},
				{Name: "live", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
			},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
		t.Fatalf("register Host mixed-passing method: %v", err)
	}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}

	source := `Option Explicit
Public Sub MutateMixed(ByVal target As Object, ByVal snapshot As Long, ByRef live As Long)
    target.MutateMixed snapshot, live
End Sub
`
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("HostMixedPassingModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register parsed VBA module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("MutateMixed(obj, counter, counter)")); err != nil {
		t.Fatalf("execute parsed mixed-passing procedure: %v", err)
	}
	value, err := ctx.Resolve("counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 31 {
		t.Fatalf("counter after mixed Host call = %v, %v; want 31", value, valueErr)
	}
	if host.byValObserved != 7 || !host.byValFlag || !host.byRefFlag {
		t.Fatalf("Host passing metadata/snapshot = %+v; want ByVal snapshot 7 and distinct ByRef reference", host)
	}
}


type parsedHostFailingByRefDispatch struct {
	failure error
	called bool
	byRefSeen bool
	writeBeforeFailure bool
}

func (*parsedHostFailingByRefDispatch) VBATypeName() string { return "IParsedHostFailingByRefDispatch" }

func (host *parsedHostFailingByRefDispatch) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.called = true
	if request.MemberName != "Mutate" || request.InvokeKind != runtime.DispatchInvokeMethod {
		return runtime.Variant{}, fmt.Errorf("unexpected dispatch %s %s", request.MemberName, request.InvokeKind)
	}
	if len(request.Arguments) != 1 {
		return runtime.Variant{}, fmt.Errorf("Mutate got %d arguments, want 1", len(request.Arguments))
	}
	argument := request.Arguments[0]
	host.byRefSeen = argument.ByReference && argument.Reference != nil
	if !host.byRefSeen {
		return runtime.Variant{}, fmt.Errorf("expected live ByRef argument")
	}
	// Some Host implementations can mutate an argument before reporting
	// failure. Such external side effects are not implicitly transactional.
	if host.writeBeforeFailure {
		if err := argument.Reference.Write(runtime.Long(99)); err != nil {
			return runtime.Variant{}, err
		}
	}
	// The original adapter error must survive VBA dispatch.
	return runtime.Variant{}, host.failure
}

func TestHostByRefDispatchFailureFromParsedVBAProcedurePreservesCallerValue(t *testing.T) {
	failure := fmt.Errorf("host rejected update")
	hostFailure := runtime.NewHostError(4605, "Document is locked", "Office.Document.Save", "office-help.chm", 88, failure)
	host := &parsedHostFailingByRefDispatch{failure: hostFailure}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{PARSED-BYREF-FAILURE}", Version: "1.0", LCID: "0"},
		Name: "ParsedByRefFailure",
		Types: []typelib.Type{{Name: "IParsedHostFailingByRefDispatch", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{{Name: "target", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true}},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
		t.Fatalf("register Host failing ByRef method: %v", err)
	}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	for name, initial := range map[string]runtime.Variant{
		"capturedNumber":      runtime.Long(0),
		"capturedDescription": runtime.String(""),
		"capturedSource":      runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}

	source := `Option Explicit
Public Sub TryIncrement(ByVal target As Object, ByRef amount As Long)
    target.Mutate amount
End Sub

Public Sub TryIncrementHandled(ByVal target As Object, ByRef amount As Long)
    On Error Resume Next
    target.Mutate amount
    amount = amount + 1
End Sub

Public Sub TryIncrementWithHandler(ByVal target As Object, ByRef amount As Long, ByRef number As Long, ByRef description As String, ByRef source As String)
    On Error GoTo Failed
    target.Mutate amount
    Exit Sub
Failed:
    number = Err.Number
    description = Err.Description
    source = Err.Source
    Resume Next
End Sub
`
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("HostByRefFailureModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register parsed VBA module: %v", err)
	}

	err := ctx.Execute(parseStatementsForContext("TryIncrement(obj, counter)"))
	if !errors.Is(err, failure) {
		t.Fatalf("parsed VBA Host dispatch error = %v; want original Host error", err)
	}
	if !host.called || !host.byRefSeen {
		t.Fatalf("Host dispatch state = %+v; want invoked with a live ByRef argument", host)
	}
	value, resolveErr := ctx.Resolve("counter")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 7 {
		t.Fatalf("caller value after Host rejected operation = %v, %v; want unchanged 7", value, valueErr)
	}

	// Exercise the complete HostError -> VBA error handler -> Err object path.
	if err := ctx.Execute(parseStatementsForContext(
		"TryIncrementWithHandler(obj, counter, capturedNumber, capturedDescription, capturedSource)",
	)); err != nil {
		t.Fatalf("VBA On Error GoTo handler did not handle HostError: %v", err)
	}
	for name, want := range map[string]string{
		"capturedNumber": "4605",
		"capturedDescription": "Document is locked",
		"capturedSource": "Office.Document.Save",
	} {
		got, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		if name == "capturedDescription" || name == "capturedSource" {
			textValue, valueErr := got.Text()
			if valueErr != nil || textValue != want {
				t.Errorf("%s = %q, %v; want %q", name, textValue, valueErr, want)
			}
		} else if number, valueErr := got.Int64(); valueErr != nil || fmt.Sprint(number) != want {
			t.Errorf("%s = %d, %v; want %s", name, number, valueErr, want)
		}
	}

	// In the second call the Host writes through the live ByRef reference
	// and only then returns an error. Resume Next handles the error but cannot
	// roll back a side effect already performed by the Host.
	host.writeBeforeFailure = true
	if err := ctx.Execute(parseStatementsForContext("TryIncrementHandled(obj, counter)")); err != nil {
		t.Fatalf("On Error Resume Next did not handle Host dispatch failure: %v", err)
	}
	value, err = ctx.Resolve("counter")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 100 {
		t.Fatalf("caller value after handled Host failure and continuation = %v, %v; want 100", value, valueErr)
	}
}


type failingHostPropertyDispatch struct {
	failure error
	invocations []runtime.DispatchInvokeKind
}

func (*failingHostPropertyDispatch) VBATypeName() string { return "IFailingHostPropertyDispatch" }

func (host *failingHostPropertyDispatch) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.invocations = append(host.invocations, request.InvokeKind)
	return runtime.Variant{}, host.failure
}

func TestHostPropertyGetLetSetErrorsReachVBAErrObject(t *testing.T) {
	failure := runtime.NewHostError(4622, "The document is read-only", "Office.Document.Content", "office-help.chm", 91, fmt.Errorf("read-only document"))
	host := &failingHostPropertyDispatch{failure: failure}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{HOST-PROPERTY-ERRORS}", Version: "1.0", LCID: "0"},
		Name: "HostPropertyErrors",
		Types: []typelib.Type{{Name: "IFailingHostPropertyDispatch", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet},
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{{Name: "rhs", Type: "String", Direction: typelib.DirectionIn}}},
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef, Parameters: []typelib.Parameter{{Name: "rhs", Type: "Object", Direction: typelib.DirectionIn, ByReference: true}}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
			t.Fatalf("register Host property binding (%s): %v", member.InvokeKind, err)
		}
	}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("child", runtime.Nothing()); err != nil {
		t.Fatal(err)
	}
	for name, initial := range map[string]runtime.Variant{
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
		"capturedSource": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}

	source := `Option Explicit
Public Sub ReadHostProperty(ByVal target As Object, ByRef number As Long, ByRef description As String, ByRef source As String)
    On Error GoTo Failed
    number = target.Item
    Exit Sub
Failed:
    number = Err.Number
    description = Err.Description
    source = Err.Source
    Resume Next
End Sub

Public Sub WriteHostProperty(ByVal target As Object, ByRef number As Long, ByRef description As String, ByRef source As String)
    On Error GoTo Failed
    target.Item = "updated"
    Exit Sub
Failed:
    number = Err.Number
    description = Err.Description
    source = Err.Source
    Resume Next
End Sub

Public Sub SetHostProperty(ByVal target As Object, ByVal child As Object, ByRef number As Long, ByRef description As String, ByRef source As String)
    On Error GoTo Failed
    Set target.Item = child
    Exit Sub
Failed:
    number = Err.Number
    description = Err.Description
    source = Err.Source
    Resume Next
End Sub
`
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("HostPropertyErrorModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register parsed VBA module: %v", err)
	}

	for _, call := range []string{
		"ReadHostProperty(obj, capturedNumber, capturedDescription, capturedSource)",
		"WriteHostProperty(obj, capturedNumber, capturedDescription, capturedSource)",
		"SetHostProperty(obj, child, capturedNumber, capturedDescription, capturedSource)",
	} {
		if err := ctx.Execute(parseStatementsForContext(
			call,
		)); err != nil {
			t.Fatalf("%s did not handle Host property error: %v", call, err)
		}
		for name, want := range map[string]string{
			"capturedNumber": "4622",
			"capturedDescription": "The document is read-only",
			"capturedSource": "Office.Document.Content",
		} {
			got, resolveErr := ctx.Resolve(name)
			if resolveErr != nil {
				t.Fatal(resolveErr)
			}
			if name == "capturedNumber" {
				number, valueErr := got.Int64()
				if valueErr != nil || fmt.Sprint(number) != want {
					t.Errorf("%s after %s = %d, %v; want %s", name, call, number, valueErr, want)
				}
			} else {
				value, valueErr := got.Text()
				if valueErr != nil || value != want {
					t.Errorf("%s after %s = %q, %v; want %q", name, call, value, valueErr, want)
				}
			}
		}
	}
	wantInvocations := []runtime.DispatchInvokeKind{runtime.DispatchInvokePropertyGet, runtime.DispatchInvokePropertyPut, runtime.DispatchInvokePropertyPutRef}
	if len(host.invocations) != len(wantInvocations) {
		t.Fatalf("Host property invocations = %v; want %v", host.invocations, wantInvocations)
	}
	for i, want := range wantInvocations {
		if host.invocations[i] != want {
			t.Errorf("Host property invocation %d = %v; want %v", i, host.invocations[i], want)
		}
	}
}

func TestHostHRESULTErrorReachesVBAErrHandlerFromParsedSource(t *testing.T) {
	failure := runtime.NewHostError(0, "", "Office.Range.Value", "office-help.chm", 23, runtime.NewHRESULTError(int32(-2147352571), fmt.Errorf("native Automation type mismatch")))
	host := &failingHostPropertyDispatch{failure: failure}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{HOST-HRESULT-ERROR}", Version: "1.0", LCID: "0"},
		Name: "HostHRESULTErrors",
		Types: []typelib.Type{{Name: "IFailingHostPropertyDispatch", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet},
		}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
		t.Fatalf("register Host property binding: %v", err)
	}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	for name, initial := range map[string]runtime.Variant{
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
		"capturedSource": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, initial); err != nil {
			t.Fatal(err)
		}
	}
	source := `Option Explicit
Public Sub ReadHostValue(ByVal target As Object, ByRef number As Long, ByRef description As String, ByRef source As String)
    On Error GoTo Failed
    number = target.Value
    Exit Sub
Failed:
    number = Err.Number
    description = Err.Description
    source = Err.Source
    Resume Next
End Sub
`
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 {
		t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics)
	}
	module, parseDiagnostics := parser.New(tokens).ParseModule("HostHRESULTErrorModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 {
		t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics)
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register parsed VBA module: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("ReadHostValue(obj, capturedNumber, capturedDescription, capturedSource)")); err != nil {
		t.Fatalf("VBA handler should capture the HRESULT-backed Host error: %v", err)
	}
	for name, want := range map[string]string{
		"capturedNumber":      "13",
		"capturedDescription": "Type mismatch",
		"capturedSource":      "Office.Range.Value",
	} {
		got, err := ctx.Resolve(name)
		if err != nil {
			t.Fatal(err)
		}
		if name == "capturedNumber" {
			value, valueErr := got.Int64()
			if valueErr != nil || fmt.Sprint(value) != want {
				t.Errorf("%s = %d, %v; want %s", name, value, valueErr, want)
			}
		} else {
			value, valueErr := got.Text()
			if valueErr != nil || value != want {
				t.Errorf("%s = %q, %v; want %q", name, value, valueErr, want)
			}
		}
	}
}

type typedOutputDispatchHost struct {
	value runtime.Variant
	writeErr error
	observedEmptyInput bool
}

func (*typedOutputDispatchHost) VBATypeName() string { return "ITypedOutputDispatchHost" }

func (host *typedOutputDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if request.MemberName != "Fill" || len(request.Arguments) != 1 {
		return runtime.Variant{}, fmt.Errorf("unexpected dispatch request: %#v", request)
	}
	argument := request.Arguments[0]
	host.observedEmptyInput = argument.Direction == "out" && argument.Value.Kind() == runtime.EmptyKind && argument.Reference != nil
	if !host.observedEmptyInput {
		return runtime.Variant{}, fmt.Errorf("invalid [out] argument contract: %+v", argument)
	}
	if err := argument.Reference.Write(host.value); err != nil {
		host.writeErr = err
		return runtime.Variant{}, err
	}
	return runtime.Empty(), nil
}

func TestExternalOutDispatchUsesCallerDeclaredTypeOnWriteback(t *testing.T) {
	for _, tc := range []struct {
		name string
		hostValue runtime.Variant
		want int64
		wantError bool
	}{
		{name: "convertible output", hostValue: runtime.String("42"), want: 42},
		{name: "invalid output conversion", hostValue: runtime.String("not-a-number"), want: 7, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := &typedOutputDispatchHost{value: tc.hostValue}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			library := &typelib.Library{
				Identity: typelib.Identity{GUID: "{TYPED-OUT-DISPATCH}", Version: "1.0", LCID: "0"},
				Name: "TypedOutDispatch",
				Types: []typelib.Type{{Name: "ITypedOutputDispatchHost", Kind: typelib.KindDispatch, Members: []typelib.Member{{
					Name: "Fill", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
					Parameters: []typelib.Parameter{{Name: "result", Type: "Long", Direction: typelib.DirectionOut, ByReference: true}},
				}}}},
			}
			member := &library.Types[0].Members[0]
			symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
			if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register external member: %v", err) }
			if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
			if err := ctx.Variables.DeclareTyped("result", runtime.Long(7), runtime.LongKind, false); err != nil { t.Fatal(err) }
			_, err := ctx.Evaluate(parseExpressionForContext("host.Fill(result)"))
			if (err != nil) != tc.wantError { t.Fatalf("dispatch error = %v, wantError %v", err, tc.wantError) }
			if !host.observedEmptyInput { t.Fatal("adapter did not receive Empty [out] input with a live caller reference") }
			value, resolveErr := ctx.Resolve("result")
			if resolveErr != nil { t.Fatal(resolveErr) }
			got, valueErr := value.Int64()
			if valueErr != nil || got != tc.want { t.Fatalf("caller Long after output write = %v, %v; want %d", value, valueErr, tc.want) }
			if tc.wantError && !errors.Is(host.writeErr, runtime.ErrDispatchReferenceWrite) { t.Fatalf("write error = %v, want ErrDispatchReferenceWrite", host.writeErr) }
		})
	}
}

type failingOutputDispatchHost struct {
	writeErr error
	called bool
}

func (*failingOutputDispatchHost) VBATypeName() string { return "IFailingOutputDispatchHost" }

func (host *failingOutputDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.called = true
	if request.MemberName != "Fill" || len(request.Arguments) != 1 {
		return runtime.Variant{}, fmt.Errorf("unexpected dispatch request: %#v", request)
	}
	argument := request.Arguments[0]
	if argument.Direction != "out" || argument.Reference == nil || argument.Value.Kind() != runtime.EmptyKind {
		return runtime.Variant{}, fmt.Errorf("invalid [out] argument contract: %+v", argument)
	}
	host.writeErr = argument.Reference.Write(runtime.String("not-a-number"))
	return runtime.Variant{}, host.writeErr
}

func TestExternalOutWritebackFailureFlowsThroughVBAResumeNext(t *testing.T) {
	host := &failingOutputDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{OUT-WRITEBACK-RESUME-NEXT}", Version: "1.0", LCID: "0"},
		Name: "OutWritebackResumeNext",
		Types: []typelib.Type{{Name: "IFailingOutputDispatchHost", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "Fill", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{{Name: "result", Type: "Long", Direction: typelib.DirectionOut, ByReference: true}},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register external member: %v", err) }
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.Variables.DeclareTyped("result", runtime.Long(7), runtime.LongKind, false); err != nil { t.Fatal(err) }
	if err := ctx.Variables.DeclareTyped("capturedError", runtime.Long(0), runtime.LongKind, false); err != nil { t.Fatal(err) }

	source := `Option Explicit
Public Sub FillHandled(ByVal target As Object, ByRef result As Long, ByRef errorNumber As Long)
    On Error Resume Next
    target.Fill result
    errorNumber = Err.Number
    result = result + 1
End Sub
`
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics) }
	module, parseDiagnostics := parser.New(tokens).ParseModule("OutWritebackResumeNextModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 { t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics) }
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register parsed VBA module: %v", err) }
	if err := ctx.Execute(parseStatementsForContext("FillHandled(host, result, capturedError)")); err != nil {
		t.Fatalf("On Error Resume Next did not handle output write-back failure: %v", err)
	}
	if !host.called { t.Fatal("Host adapter was not invoked") }
	if !errors.Is(host.writeErr, runtime.ErrDispatchReferenceWrite) { t.Fatalf("Host write error = %v, want ErrDispatchReferenceWrite", host.writeErr) }
	for name, want := range map[string]int64{"result": 8, "capturedError": 13} {
		value, err := ctx.Resolve(name)
		if err != nil { t.Fatal(err) }
		got, valueErr := value.Int64()
		if valueErr != nil || got != want { t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want) }
	}
}

type partialOutputDispatchHost struct {
	firstWriteErr error
	secondWriteErr error
}

func (*partialOutputDispatchHost) VBATypeName() string { return "IPartialOutputDispatchHost" }

func (host *partialOutputDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if request.MemberName != "FillBoth" || len(request.Arguments) != 2 {
		return runtime.Variant{}, fmt.Errorf("unexpected dispatch request: %#v", request)
	}
	for i, argument := range request.Arguments {
		if argument.Direction != "out" || argument.Value.Kind() != runtime.EmptyKind || argument.Reference == nil {
			return runtime.Variant{}, fmt.Errorf("invalid [out] argument %d: %+v", i, argument)
		}
	}
	if host.firstWriteErr = request.Arguments[0].Reference.Write(runtime.Long(10)); host.firstWriteErr != nil {
		return runtime.Variant{}, host.firstWriteErr
	}
	host.secondWriteErr = request.Arguments[1].Reference.Write(runtime.String("not-a-number"))
	return runtime.Variant{}, host.secondWriteErr
}

func TestExternalMultipleOutWritesKeepEarlierSuccessfulWriteWhenLaterWriteFails(t *testing.T) {
	host := &partialOutputDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{MULTI-OUT-PARTIAL-WRITE}", Version: "1.0", LCID: "0"},
		Name: "MultiOutPartialWrite",
		Types: []typelib.Type{{Name: "IPartialOutputDispatchHost", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "FillBoth", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{
				{Name: "first", Type: "Long", Direction: typelib.DirectionOut, ByReference: true},
				{Name: "second", Type: "Long", Direction: typelib.DirectionOut, ByReference: true},
			},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register external member: %v", err) }
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	for name, initial := range map[string]int32{"first": 1, "second": 2, "capturedError": 0} {
		if err := ctx.Variables.DeclareTyped(name, runtime.Long(int32(initial)), runtime.LongKind, false); err != nil { t.Fatal(err) }
	}

	source := `Option Explicit
Public Sub FillBothHandled(ByVal target As Object, ByRef first As Long, ByRef second As Long, ByRef errorNumber As Long)
    On Error Resume Next
    target.FillBoth first, second
    errorNumber = Err.Number
End Sub
`
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics) }
	module, parseDiagnostics := parser.New(tokens).ParseModule("MultiOutPartialWriteModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 { t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics) }
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register parsed VBA module: %v", err) }
	if err := ctx.Execute(parseStatementsForContext("FillBothHandled(host, first, second, capturedError)")); err != nil {
		t.Fatalf("On Error Resume Next did not handle later output write failure: %v", err)
	}
	if host.firstWriteErr != nil { t.Fatalf("first output write failed unexpectedly: %v", host.firstWriteErr) }
	if !errors.Is(host.secondWriteErr, runtime.ErrDispatchReferenceWrite) { t.Fatalf("second output write error = %v, want ErrDispatchReferenceWrite", host.secondWriteErr) }
	for name, want := range map[string]int64{"first": 10, "second": 2, "capturedError": 13} {
		value, err := ctx.Resolve(name)
		if err != nil { t.Fatal(err) }
		got, valueErr := value.Int64()
		if valueErr != nil || got != want { t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want) }
	}
}

type aliasedOutputDispatchHost struct {
	observedAlias bool
	observedWriteThrough bool
}

func (*aliasedOutputDispatchHost) VBATypeName() string { return "IAliasedOutputDispatchHost" }

func (host *aliasedOutputDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if request.MemberName != "FillBoth" || len(request.Arguments) != 2 {
		return runtime.Variant{}, fmt.Errorf("unexpected dispatch request: %#v", request)
	}
	first, second := request.Arguments[0], request.Arguments[1]
	if first.Direction != "out" || second.Direction != "out" || first.Reference == nil || second.Reference == nil {
		return runtime.Variant{}, fmt.Errorf("expected two live [out] references: %#v", request.Arguments)
	}
	firstIdentity, firstOK := first.Reference.(runtime.DispatchReferenceIdentity)
	secondIdentity, secondOK := second.Reference.(runtime.DispatchReferenceIdentity)
	if !firstOK || !secondOK {
		return runtime.Variant{}, fmt.Errorf("dispatch references do not expose alias identity")
	}
	host.observedAlias = firstIdentity.DispatchReferenceIdentity() == secondIdentity.DispatchReferenceIdentity()
	if !host.observedAlias { return runtime.Variant{}, fmt.Errorf("same VBA variable produced distinct dispatch identities") }
	if err := first.Reference.Write(runtime.Long(11)); err != nil { return runtime.Variant{}, err }
	value, err := second.Reference.Read()
	if err != nil { return runtime.Variant{}, err }
	got, err := value.Int64()
	if err != nil { return runtime.Variant{}, err }
	host.observedWriteThrough = got == 11
	if !host.observedWriteThrough { return runtime.Variant{}, fmt.Errorf("second alias read %d after first alias wrote 11", got) }
	if err := second.Reference.Write(runtime.Long(12)); err != nil { return runtime.Variant{}, err }
	return runtime.Empty(), nil
}

func TestExternalOutArgumentsPreserveAliasedCallerStorage(t *testing.T) {
	host := &aliasedOutputDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{ALIASED-OUT-ARGUMENTS}", Version: "1.0", LCID: "0"},
		Name: "AliasedOutArguments",
		Types: []typelib.Type{{Name: "IAliasedOutputDispatchHost", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "FillBoth", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{
				{Name: "first", Type: "Long", Direction: typelib.DirectionOut, ByReference: true},
				{Name: "second", Type: "Long", Direction: typelib.DirectionOut, ByReference: true},
			},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register external member: %v", err) }
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.Variables.DeclareTyped("value", runtime.Long(3), runtime.LongKind, false); err != nil { t.Fatal(err) }
	source := `Option Explicit
Public Sub FillAliased(ByVal target As Object, ByRef value As Long)
    target.FillBoth value, value
End Sub
`
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics) }
	module, parseDiagnostics := parser.New(tokens).ParseModule("AliasedOutArgumentsModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 { t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics) }
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register parsed VBA module: %v", err) }
	if err := ctx.Execute(parseStatementsForContext("FillAliased(host, value)")); err != nil { t.Fatalf("execute aliased output call: %v", err) }
	if !host.observedAlias { t.Fatal("adapter did not observe shared caller storage identity") }
	if !host.observedWriteThrough { t.Fatal("write through first argument was not visible through second argument") }
	value, err := ctx.Resolve("value")
	if err != nil { t.Fatal(err) }
	got, err := value.Int64()
	if err != nil || got != 12 { t.Fatalf("aliased caller value = %v, %v; want 12", value, err) }
}

type mixedDirectionAliasDispatchHost struct {
	observedInputValue bool
	observedOutEmpty bool
	observedSharedIdentity bool
	observedWriteThrough bool
}

func (*mixedDirectionAliasDispatchHost) VBATypeName() string { return "IMixedDirectionAliasDispatchHost" }

func (host *mixedDirectionAliasDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if request.MemberName != "UpdateBoth" || len(request.Arguments) != 2 { return runtime.Variant{}, fmt.Errorf("unexpected dispatch request: %#v", request) }
	inout, out := request.Arguments[0], request.Arguments[1]
	initial, initialErr := inout.Value.Int64()
	host.observedInputValue = inout.Direction == "inout" && initialErr == nil && initial == 3
	host.observedOutEmpty = out.Direction == "out" && out.Value.Kind() == runtime.EmptyKind
	firstIdentity, firstOK := inout.Reference.(runtime.DispatchReferenceIdentity)
	secondIdentity, secondOK := out.Reference.(runtime.DispatchReferenceIdentity)
	host.observedSharedIdentity = firstOK && secondOK && firstIdentity.DispatchReferenceIdentity() == secondIdentity.DispatchReferenceIdentity()
	if !host.observedInputValue || !host.observedOutEmpty || !host.observedSharedIdentity {
		return runtime.Variant{}, fmt.Errorf("mixed direction contract: inout=%+v out=%+v", inout, out)
	}
	if err := inout.Reference.Write(runtime.Long(21)); err != nil { return runtime.Variant{}, err }
	value, err := out.Reference.Read()
	if err != nil { return runtime.Variant{}, err }
	got, err := value.Int64()
	if err != nil { return runtime.Variant{}, err }
	host.observedWriteThrough = got == 21
	if !host.observedWriteThrough { return runtime.Variant{}, fmt.Errorf("[out] alias read %d after [in,out] wrote 21", got) }
	if err := out.Reference.Write(runtime.Long(22)); err != nil { return runtime.Variant{}, err }
	return runtime.Empty(), nil
}

func TestExternalMixedInOutAndOutArgumentsPreserveAliasSemantics(t *testing.T) {
	host := &mixedDirectionAliasDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{MIXED-DIRECTION-ALIASES}", Version: "1.0", LCID: "0"},
		Name: "MixedDirectionAliases",
		Types: []typelib.Type{{Name: "IMixedDirectionAliasDispatchHost", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "UpdateBoth", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{
				{Name: "current", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
				{Name: "result", Type: "Long", Direction: typelib.DirectionOut, ByReference: true},
			},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register external member: %v", err) }
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.Variables.DeclareTyped("value", runtime.Long(3), runtime.LongKind, false); err != nil { t.Fatal(err) }
	source := `Option Explicit
Public Sub UpdateAliased(ByVal target As Object, ByRef value As Long)
    target.UpdateBoth value, value
End Sub
`
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics) }
	module, parseDiagnostics := parser.New(tokens).ParseModule("MixedDirectionAliasesModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 { t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics) }
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register parsed VBA module: %v", err) }
	if err := ctx.Execute(parseStatementsForContext("UpdateAliased(host, value)")); err != nil { t.Fatalf("execute mixed direction alias call: %v", err) }
	if !host.observedInputValue { t.Fatal("[in,out] argument did not receive caller's initial value") }
	if !host.observedOutEmpty { t.Fatal("[out] argument did not receive Empty on entry") }
	if !host.observedSharedIdentity { t.Fatal("mixed direction arguments lost shared caller storage identity") }
	if !host.observedWriteThrough { t.Fatal("[out] alias did not observe [in,out] write") }
	value, err := ctx.Resolve("value")
	if err != nil { t.Fatal(err) }
	got, err := value.Int64()
	if err != nil || got != 22 { t.Fatalf("caller value = %v, %v; want 22", value, err) }
}

// retvalDispatchHost models an Automation adapter whose COM retval slot is
// metadata-only: the actual function result is returned from InvokeDispatch.
type retvalDispatchHost struct {
	called bool
	observedRetvalSlot bool
}

func (*retvalDispatchHost) VBATypeName() string { return "IRetvalDispatchHost" }

func (host *retvalDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.called = true
	if request.MemberName != "Transform" || len(request.Arguments) != 2 {
		return runtime.Variant{}, fmt.Errorf("unexpected dispatch request: %#v", request)
	}
	input, retval := request.Arguments[0], request.Arguments[1]
	inputValue, inputErr := input.Value.Int64()
	host.observedRetvalSlot = request.ReturnType == "Long" && inputErr == nil && inputValue == 7 && retval.IsRetval && retval.Missing && retval.Value.Kind() == runtime.MissingKind && retval.Reference == nil
	if !host.observedRetvalSlot {
		return runtime.Variant{}, fmt.Errorf("unexpected retval dispatch metadata: input=%+v retval=%+v", input, retval)
	}
	return runtime.Long(42), nil
}

func TestExternalRetvalIsReturnedAsVBAFunctionValue(t *testing.T) {
	host := &retvalDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-RETVAL-RETURN}", Version: "1.0", LCID: "0"},
		Name: "ExternalRetvalReturn",
		Types: []typelib.Type{{Name: "IRetvalDispatchHost", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "Transform", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, ReturnType: "Long",
			Parameters: []typelib.Parameter{
				{Name: "input", Type: "Long", Direction: typelib.DirectionIn},
				{Name: "result", Type: "Long", Direction: typelib.DirectionOut, IsRetval: true},
			},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register external member: %v", err) }
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.Variables.DeclareTyped("result", runtime.Long(0), runtime.LongKind, false); err != nil { t.Fatal(err) }
	source := `Option Explicit
Public Sub CaptureResult(ByVal target As Object, ByRef result As Long)
    result = target.Transform(7)
End Sub
`
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics) }
	module, parseDiagnostics := parser.New(tokens).ParseModule("ExternalRetvalReturnModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 { t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics) }
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register parsed VBA module: %v", err) }
	if err := ctx.Execute(parseStatementsForContext("CaptureResult(host, result)")); err != nil { t.Fatalf("execute external retval call: %v", err) }
	if !host.called { t.Fatal("external Automation adapter was not invoked") }
	if !host.observedRetvalSlot { t.Fatal("retval was not kept as a metadata-only reserved slot") }
	value, err := ctx.Resolve("result")
	if err != nil { t.Fatal(err) }
	got, err := value.Int64()
	if err != nil || got != 42 { t.Fatalf("VBA function result = %v, %v; want 42", value, err) }
}

func TestExternalOutWritebackFailureFlowsThroughVBAOnErrorGoToHandler(t *testing.T) {
	host := &failingOutputDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{OUT-WRITEBACK-GOTO-HANDLER}", Version: "1.0", LCID: "0"},
		Name: "OutWritebackGoToHandler",
		Types: []typelib.Type{{Name: "IFailingOutputDispatchHost", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "Fill", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
			Parameters: []typelib.Parameter{{Name: "result", Type: "Long", Direction: typelib.DirectionOut, ByReference: true}},
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register external member: %v", err) }
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.Variables.DeclareTyped("result", runtime.Long(7), runtime.LongKind, false); err != nil { t.Fatal(err) }
	if err := ctx.Variables.DeclareTyped("capturedError", runtime.Long(0), runtime.LongKind, false); err != nil { t.Fatal(err) }
	source := strings.Join([]string{
		"Option Explicit",
		"Public Sub FillHandled(ByVal target As Object, ByRef result As Long, ByRef errorNumber As Long)",
		"    On Error GoTo Handler",
		"    target.Fill result",
		"    GoTo Done",
		"Handler:",
		"    errorNumber = Err.Number",
		"    Resume Next",
		"Done:",
		"    result = result + 1",
		"End Sub",
	}, "\n")
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics) }
	module, parseDiagnostics := parser.New(tokens).ParseModule("OutWritebackGoToHandlerModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 { t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics) }
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register parsed VBA module: %v", err) }
	if err := ctx.Execute(parseStatementsForContext("FillHandled(host, result, capturedError)")); err != nil {
		t.Fatalf("On Error GoTo/Resume Next did not handle output write-back failure: %v", err)
	}
	if !host.called { t.Fatal("Host adapter was not invoked") }
	if !errors.Is(host.writeErr, runtime.ErrDispatchReferenceWrite) { t.Fatalf("Host write error = %v, want ErrDispatchReferenceWrite", host.writeErr) }
	for name, want := range map[string]int64{"result": 8, "capturedError": 13} {
		value, err := ctx.Resolve(name)
		if err != nil { t.Fatal(err) }
		got, valueErr := value.Int64()
		if valueErr != nil || got != want { t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want) }
	}
	if ctx.resumeState.handlerActive { t.Fatal("error handler remained active after Resume Next") }
}

type hostMetadataErrorDispatchHost struct {
	err error
	called bool
}

func (*hostMetadataErrorDispatchHost) VBATypeName() string { return "IHostMetadataErrorDispatchHost" }

func (host *hostMetadataErrorDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.called = true
	if request.MemberName != "Fail" || len(request.Arguments) != 0 { return runtime.Variant{}, fmt.Errorf("unexpected dispatch request: %+v", request) }
	return runtime.Empty(), host.err
}

func TestExternalHostErrorMetadataFlowsThroughVBAHandler(t *testing.T) {
	host := &hostMetadataErrorDispatchHost{err: runtime.NewHostError(440, "Workbook operation failed", "Office.Workbook.Open", "office-help.chm", 73, fmt.Errorf("native automation failure"))}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{HOST-METADATA-ERROR}", Version: "1.0", LCID: "0"},
		Name: "HostMetadataError",
		Types: []typelib.Type{{Name: "IHostMetadataErrorDispatchHost", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "Fail", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register external member: %v", err) }
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	for name, value := range map[string]runtime.Variant{
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
		"capturedSource": runtime.String(""),
		"capturedHelpFile": runtime.String(""),
		"capturedHelpContext": runtime.Long(0),
		"continued": runtime.Long(0),
	} { if err := ctx.DeclareVariable(name, value); err != nil { t.Fatal(err) } }
	source := strings.Join([]string{
		"Option Explicit",
		"Public Sub InvokeHandled(ByVal target As Object, ByRef errorNumber As Long, ByRef errorDescription As String, ByRef errorSource As String, ByRef errorHelpFile As String, ByRef errorHelpContext As Long, ByRef continuedValue As Long)",
		"    On Error GoTo Handler",
		"    target.Fail",
		"    GoTo Done",
		"Handler:",
		"    errorNumber = Err.Number",
		"    errorDescription = Err.Description",
		"    errorSource = Err.Source",
		"    errorHelpFile = Err.HelpFile",
		"    errorHelpContext = Err.HelpContext",
		"    Resume Next",
		"Done:",
		"    continuedValue = 42",
		"End Sub",
	}, "\n")
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics) }
	module, parseDiagnostics := parser.New(tokens).ParseModule("HostMetadataErrorModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 { t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics) }
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register parsed VBA module: %v", err) }
	if err := ctx.Execute(parseStatementsForContext("InvokeHandled(host, capturedNumber, capturedDescription, capturedSource, capturedHelpFile, capturedHelpContext, continued)")); err != nil { t.Fatalf("execute host metadata error handler: %v", err) }
	if !host.called { t.Fatal("host adapter was not invoked") }
	for name, want := range map[string]int64{"capturedNumber": 440, "continued": 42} {
		value, err := ctx.Resolve(name); if err != nil { t.Fatal(err) }
		got, valueErr := value.Int64(); if valueErr != nil || got != want { t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want) }
	}
	for name, want := range map[string]string{
		"capturedDescription": "Workbook operation failed",
		"capturedSource": "Office.Workbook.Open",
		"capturedHelpFile": "office-help.chm",
	} {
		value, err := ctx.Resolve(name); if err != nil { t.Fatal(err) }
		got, valueErr := value.Text(); if valueErr != nil || got != want { t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want) }
	}
	helpContext, err := ctx.Resolve("capturedHelpContext")
	if err != nil { t.Fatal(err) }
	if got, valueErr := helpContext.Int64(); valueErr != nil || got != 73 { t.Errorf("capturedHelpContext = %v, %v; want 73", got, valueErr) }
}


type hostHRESULTErrorDispatchHost struct {
	err error
	called bool
}

func (*hostHRESULTErrorDispatchHost) VBATypeName() string { return "IHostHRESULTErrorDispatchHost" }

func (host *hostHRESULTErrorDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	host.called = true
	if request.MemberName != "Fail" || len(request.Arguments) != 0 {
		return runtime.Variant{}, fmt.Errorf("unexpected dispatch request: %+v", request)
	}
	return runtime.Empty(), host.err
}

func TestExternalHRESULTErrorMapsIntoVBAHandler(t *testing.T) {
	host := &hostHRESULTErrorDispatchHost{err: runtime.NewHRESULTError(-2147352571, fmt.Errorf("native DISP_E_TYPEMISMATCH"))}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{HOST-HRESULT-ERROR}", Version: "1.0", LCID: "0"},
		Name: "HostHRESULTError",
		Types: []typelib.Type{{Name: "IHostHRESULTErrorDispatchHost", Kind: typelib.KindDispatch, Members: []typelib.Member{{
			Name: "Fail", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
		}}}},
	}
	member := &library.Types[0].Members[0]
	symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register external member: %v", err) }
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	for name, value := range map[string]runtime.Variant{
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
		"continued": runtime.Long(0),
	} { if err := ctx.DeclareVariable(name, value); err != nil { t.Fatal(err) } }
	source := strings.Join([]string{
		"Option Explicit",
		"Public Sub InvokeHandled(ByVal target As Object, ByRef errorNumber As Long, ByRef errorDescription As String, ByRef continuedValue As Long)",
		"    On Error GoTo Handler",
		"    target.Fail",
		"    GoTo Done",
		"Handler:",
		"    errorNumber = Err.Number",
		"    errorDescription = Err.Description",
		"    Resume Next",
		"Done:",
		"    continuedValue = 42",
		"End Sub",
	}, "\n")
	tokens, lexDiagnostics := lexer.New(source).Scan()
	if len(lexDiagnostics) != 0 { t.Fatalf("VBA lexer diagnostics: %+v", lexDiagnostics) }
	module, parseDiagnostics := parser.New(tokens).ParseModule("HostHRESULTErrorModule", ast.StandardModule)
	if len(parseDiagnostics) != 0 { t.Fatalf("VBA parser diagnostics: %+v", parseDiagnostics) }
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register parsed VBA module: %v", err) }
	if err := ctx.Execute(parseStatementsForContext("InvokeHandled(host, capturedNumber, capturedDescription, continued)")); err != nil { t.Fatalf("execute host metadata error handler: %v", err) }
	if !host.called { t.Fatal("host adapter was not invoked") }
	for name, want := range map[string]int64{"capturedNumber": 13, "continued": 42} {
		value, err := ctx.Resolve(name); if err != nil { t.Fatal(err) }
		got, valueErr := value.Int64(); if valueErr != nil || got != want { t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want) }
	}
	for name, want := range map[string]string{
		"capturedDescription": "Type mismatch",
	} {
		value, err := ctx.Resolve(name); if err != nil { t.Fatal(err) }
		got, valueErr := value.Text(); if valueErr != nil || got != want { t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want) }
	}
}


type failingAutomationHostObject struct {
	testHostObject
}

func (o *failingAutomationHostObject) InvokeMember(name string, arguments []runtime.Variant) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Fail") {
		return runtime.Variant{}, fmt.Errorf("unsupported host invocation %s", name)
	}
	cause := errors.New("native Automation type mismatch")
	hresult := runtime.NewHRESULTError(int32(-2147352571), cause) // DISP_E_TYPEMISMATCH
	return runtime.Variant{}, runtime.NewHostError(
		0,
		"",
		"Office.Range.Value",
		"office-help.chm",
		1305,
		hresult,
	)
}

func TestOnErrorResumeNextMapsHostAutomationFailureIntoErrObject(t *testing.T) {
	host := &failingAutomationHostObject{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"obj": runtime.ObjectValue(host),
		"ignored": runtime.Empty(),
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
		"capturedSource": runtime.String(""),
		"capturedHelpFile": runtime.String(""),
		"capturedHelpContext": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	source := "On Error Resume Next\n" +
		"ignored = obj.Fail()\n" +
		"capturedNumber = Err.Number\n" +
		"capturedDescription = Err.Description\n" +
		"capturedSource = Err.Source\n" +
		"capturedHelpFile = Err.HelpFile\n" +
		"capturedHelpContext = Err.HelpContext"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("Execute with Resume Next: %v", err)
	}
	assertLong := func(name string, want int64) {
		t.Helper()
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, err, want)
		}
	}
	assertText := func(name, want string) {
		t.Helper()
		value, err := ctx.Variables.Get(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		got, err := value.Text()
		if err != nil || got != want {
			t.Errorf("%s = %q (%v), want %q", name, got, err, want)
		}
	}
	assertLong("capturedNumber", 13)
	assertText("capturedDescription", "Type mismatch")
	assertText("capturedSource", "Office.Range.Value")
	assertText("capturedHelpFile", "office-help.chm")
	assertLong("capturedHelpContext", 1305)
}


func TestHostAutomationErrorHandlerErrClearRetainsLastErrorDescription(t *testing.T) {
	host := &failingAutomationHostObject{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"obj": runtime.ObjectValue(host),
		"ignored": runtime.Empty(),
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
		"numberAfterClear": runtime.Long(int32(-1)),
		"lastErrorAfterClear": runtime.String(""),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	source := "On Error GoTo Handler\n" +
		"ignored = obj.Fail()\n" +
		"GoTo Done\n" +
		"Handler:\n" +
		"capturedNumber = Err.Number\n" +
		"capturedDescription = Err.Description\n" +
		"Err.Clear\n" +
		"numberAfterClear = Err.Number\n" +
		"lastErrorAfterClear = Error()\n" +
		"Resume Next\n" +
		"Done:\n" +
		"continued = 42"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("Execute host Automation error handler: %v", err)
	}
	for name, want := range map[string]int64{
		"capturedNumber": 13,
		"numberAfterClear": 0,
		"continued": 42,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		got, valueErr := value.Int64()
		if valueErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"capturedDescription": "Type mismatch",
		"lastErrorAfterClear": "Type mismatch",
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		got, valueErr := value.Text()
		if valueErr != nil || got != want {
			t.Errorf("%s = %q (%v), want %q", name, got, valueErr, want)
		}
	}
}


func TestHostAutomationErrorHandlerFailureDoesNotReenterHandler(t *testing.T) {
	host := &failingAutomationHostObject{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	source := "On Error GoTo Handler\n" +
		"obj.Fail\n" +
		"GoTo Done\n" +
		"Handler:\n" +
		"missingInsideHostErrorHandler = 1\n" +
		"Done:"
	err := ctx.Execute(parseStatementsForContext(source))
	if !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("handler failure = %v, want ErrUnknownIdentifier (and no recursive handler entry)", err)
	}
}


type countingByRefHostProperty struct {
	value runtime.Variant
	reads int
	writes int
}

func (o *countingByRefHostProperty) ReadMember(name string) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Value") {
		return runtime.Variant{}, fmt.Errorf("unknown member %s", name)
	}
	o.reads++
	return o.value.Clone(), nil
}

func (o *countingByRefHostProperty) LetMember(name string, value runtime.Variant) error {
	if !strings.EqualFold(name, "Value") {
		return fmt.Errorf("unknown member %s", name)
	}
	o.writes++
	o.value = value.Clone()
	return nil
}

func (o *countingByRefHostProperty) SetMember(name string, value runtime.Variant) error {
	return o.LetMember(name, value)
}

// Binding a Host Property ByRef argument must not re-run Property Get after
// later argument expressions have executed. The l-value getter is evaluated
// once while capturing the argument; preflight validation must use that
// captured value rather than invoking external code a second time.
func TestByRefHostPropertyGetterIsNotRepeatedDuringArgumentBinding(t *testing.T) {
	host := &countingByRefHostProperty{value: runtime.Long(10)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	module := &ast.Module{
		Name: "ByRefHostPropertySingleRead",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "NoOp",
				Parameters: []*ast.Parameter{{
					Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef,
				}},
			},
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "ChangeHostPropertyAndReturn",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext(
					"obj.Value = 20\nChangeHostPropertyAndReturn = 1",
				),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("NoOp(obj.Value, ChangeHostPropertyAndReturn())")); err != nil {
		t.Fatalf("invoke ByRef host property with later side-effecting argument: %v", err)
	}
	if host.reads != 1 {
		t.Fatalf("Host Property Get count = %d, want exactly 1 during argument capture", host.reads)
	}
	if host.writes != 1 {
		t.Fatalf("Host Property Let count = %d, want 1 from later argument expression", host.writes)
	}
	if value, err := host.value.Int64(); err != nil || value != 20 {
		t.Fatalf("host property value = %v (%v), want 20", host.value, err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


type failingByRefPropertyPutDispatchHost struct {
	value runtime.Variant
	gets int
	puts int
	mutations int
	putErr error
	getErr error
}

func (*failingByRefPropertyPutDispatchHost) VBATypeName() string { return "IFailingByRefPropertyPutHost" }

func (host *failingByRefPropertyPutDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	switch strings.ToLower(request.MemberName) {
	case "value":
		switch request.InvokeKind {
		case runtime.DispatchInvokePropertyGet:
			host.gets++
			return host.value.Clone(), nil
		case runtime.DispatchInvokePropertyPut:
			host.puts++
			if host.putErr != nil {
				return runtime.Variant{}, host.putErr
			}
			if len(request.Arguments) == 0 {
				return runtime.Variant{}, fmt.Errorf("missing property value")
			}
			host.value = request.Arguments[len(request.Arguments)-1].Value.Clone()
			return runtime.Empty(), nil
		}
	case "mutate":
		host.mutations++
		if len(request.Arguments) != 1 || request.Arguments[0].Reference == nil {
			return runtime.Variant{}, fmt.Errorf("Mutate: missing ByRef argument reference")
		}
		current, err := request.Arguments[0].Reference.Read()
		if err != nil {
			return runtime.Variant{}, err
		}
		number, err := current.Int64()
		if err != nil {
			return runtime.Variant{}, err
		}
		if err := request.Arguments[0].Reference.Write(runtime.Long(int32(number + 5))); err != nil {
			return runtime.Variant{}, err
		}
		return runtime.Empty(), nil
	}
	return runtime.Variant{}, fmt.Errorf("unsupported dispatch %s %s", request.MemberName, request.InvokeKind)
}

// A failure in the Property Put phase of a Host-backed ByRef argument must be
// reported at the VBA call site. Resume Next handles it without replaying the
// getter/method or leaking the active procedure frame.
func TestRegisteredExternalByRefPropertyPutFailureRespectsResumeNext(t *testing.T) {
	putErr := fmt.Errorf("host property put rejected")
	host := &failingByRefPropertyPutDispatchHost{
		value: runtime.Long(4),
		putErr: putErr,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{BYREF-PROPERTY-PUT-FAILURE}", Version: "1.0", LCID: "0"},
		Name: "ByRefPropertyPutFailure",
		Types: []typelib.Type{{Name: "IFailingByRefPropertyPutHost", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet},
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{{Name: "rhs", Type: "Long"}}},
			{Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{{Name: "target", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true}}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
			t.Fatalf("register external member %s: %v", member.Name, err)
		}
	}
	for name, value := range map[string]runtime.Variant{
		"host": runtime.ObjectValue(host),
		"capturedError": runtime.Long(0),
		"continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	source := "On Error Resume Next\n" +
		"host.Mutate(host.Value)\n" +
		"capturedError = Err.Number\n" +
		"continued = 1"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("Resume Next should handle Property Put failure: %v", err)
	}
	if host.gets != 1 || host.mutations != 1 || host.puts != 1 {
		t.Fatalf("Host dispatch counts = get:%d mutate:%d put:%d, want 1/1/1", host.gets, host.mutations, host.puts)
	}
	if got, valueErr := host.value.Int64(); valueErr != nil || got != 4 {
		t.Fatalf("Host property value = %v (%v), want unchanged 4 after rejected Property Put", host.value, valueErr)
	}
	captured, err := ctx.Resolve("capturedError")
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := captured.Int64(); numberErr != nil || number == 0 {
		t.Fatalf("Err.Number = %v (%v), want non-zero after Property Put failure", captured, numberErr)
	}
	continued, err := ctx.Resolve("continued")
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := continued.Int64(); numberErr != nil || number != 1 {
		t.Fatalf("continued = %v (%v), want 1 after Resume Next", continued, numberErr)
	}
	if ctx.executeDepth != 0 || ctx.callDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("execution state leaked: executeDepth=%d callDepth=%d callStack=%#v", ctx.executeDepth, ctx.callDepth, ctx.callStack)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


type repeatedHostPropertyAliasDispatch struct {
	value runtime.Variant
	gets int
	puts int
	calls int
	sharedIdentity bool
	observedAfterFirstWrite runtime.Variant
	observedAfterSecondWrite runtime.Variant
}

func (*repeatedHostPropertyAliasDispatch) VBATypeName() string { return "IRepeatedHostPropertyAliasDispatch" }

func (host *repeatedHostPropertyAliasDispatch) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	switch strings.ToLower(request.MemberName) {
	case "value":
		switch request.InvokeKind {
		case runtime.DispatchInvokePropertyGet:
			host.gets++
			return host.value.Clone(), nil
		case runtime.DispatchInvokePropertyPut:
			host.puts++
			if len(request.Arguments) == 0 {
				return runtime.Variant{}, fmt.Errorf("Value Property Put is missing its value")
			}
			host.value = request.Arguments[len(request.Arguments)-1].Value.Clone()
			return runtime.Empty(), nil
		}
	case "mutate":
		host.calls++
		if len(request.Arguments) != 2 || request.Arguments[0].Reference == nil || request.Arguments[1].Reference == nil {
			return runtime.Variant{}, fmt.Errorf("Mutate requires two ByRef references")
		}
		firstIdentity, firstOK := request.Arguments[0].Reference.(runtime.DispatchReferenceIdentity)
		secondIdentity, secondOK := request.Arguments[1].Reference.(runtime.DispatchReferenceIdentity)
		host.sharedIdentity = firstOK && secondOK && firstIdentity.DispatchReferenceIdentity() == secondIdentity.DispatchReferenceIdentity()
		if err := request.Arguments[0].Reference.Write(runtime.Long(20)); err != nil {
			return runtime.Variant{}, err
		}
		var err error
		host.observedAfterFirstWrite, err = request.Arguments[1].Reference.Read()
		if err != nil {
			return runtime.Variant{}, err
		}
		if err := request.Arguments[1].Reference.Write(runtime.Long(30)); err != nil {
			return runtime.Variant{}, err
		}
		host.observedAfterSecondWrite, err = request.Arguments[0].Reference.Read()
		if err != nil {
			return runtime.Variant{}, err
		}
		return runtime.Empty(), nil
	}
	return runtime.Variant{}, fmt.Errorf("unsupported dispatch %s %s", request.MemberName, request.InvokeKind)
}

// Repeated references to the same external Property Get l-value are separate
// Go proxy cells, but they must advertise one stable dispatch identity so an
// Automation adapter can preserve VBA ByRef aliasing.
func TestRegisteredExternalRepeatedPropertyByRefArgumentsShareDispatchIdentity(t *testing.T) {
	host := &repeatedHostPropertyAliasDispatch{value: runtime.Long(10)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{REPEATED-BYREF-PROPERTY-ALIAS}", Version: "1.0", LCID: "0"},
		Name: "RepeatedByRefPropertyAlias",
		Types: []typelib.Type{{Name: "IRepeatedHostPropertyAliasDispatch", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet},
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{{Name: "rhs", Type: "Long"}}},
			{Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
				{Name: "first", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
				{Name: "second", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
			}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
			t.Fatalf("register external member %s: %v", member.Name, err)
		}
	}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("host.Mutate(host.Value, host.Value)")); err != nil {
		t.Fatalf("invoke Host method with repeated property ByRef arguments: %v", err)
	}
	if !host.sharedIdentity {
		t.Fatal("repeated Property Get references did not expose a shared DispatchReferenceIdentity")
	}
	if got, err := host.observedAfterFirstWrite.Int64(); err != nil || got != 20 {
		t.Fatalf("second alias observed after first write = %v (%v), want 20", host.observedAfterFirstWrite, err)
	}
	if got, err := host.observedAfterSecondWrite.Int64(); err != nil || got != 30 {
		t.Fatalf("first alias observed after second write = %v (%v), want 30", host.observedAfterSecondWrite, err)
	}
	if got, err := host.value.Int64(); err != nil || got != 30 {
		t.Fatalf("Host property after aliased writes = %v (%v), want 30", host.value, err)
	}
	if host.calls != 1 || host.puts != 2 {
		t.Fatalf("Host calls/puts = %d/%d, want 1/2", host.calls, host.puts)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

type repeatedIndexedHostPropertyAliasDispatch struct {
	value runtime.Variant
	lastIndex int64
	calls int
	puts int
	sharedIdentity bool
	observedAfterFirstWrite runtime.Variant
	observedAfterSecondWrite runtime.Variant
}

func (*repeatedIndexedHostPropertyAliasDispatch) VBATypeName() string { return "IRepeatedIndexedHostPropertyAliasDispatch" }

func (host *repeatedIndexedHostPropertyAliasDispatch) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	switch strings.ToLower(request.MemberName) {
	case "item":
		if request.InvokeKind == runtime.DispatchInvokePropertyGet {
			host.lastIndex, _ = request.Arguments[0].Value.Int64()
			return host.value.Clone(), nil
		}
		if request.InvokeKind == runtime.DispatchInvokePropertyPut {
			host.puts++
			host.lastIndex, _ = request.Arguments[0].Value.Int64()
			host.value = request.Arguments[len(request.Arguments)-1].Value.Clone()
			return runtime.Empty(), nil
		}
	case "mutate":
		host.calls++
		if len(request.Arguments) != 2 || request.Arguments[0].Reference == nil || request.Arguments[1].Reference == nil {
			return runtime.Variant{}, fmt.Errorf("Mutate requires two ByRef references")
		}
		firstIdentity, firstOK := request.Arguments[0].Reference.(runtime.DispatchReferenceIdentity)
		secondIdentity, secondOK := request.Arguments[1].Reference.(runtime.DispatchReferenceIdentity)
		host.sharedIdentity = firstOK && secondOK && firstIdentity.DispatchReferenceIdentity() == secondIdentity.DispatchReferenceIdentity()
		if err := request.Arguments[0].Reference.Write(runtime.Long(20)); err != nil { return runtime.Variant{}, err }
		var err error
		host.observedAfterFirstWrite, err = request.Arguments[1].Reference.Read()
		if err != nil { return runtime.Variant{}, err }
		if err := request.Arguments[1].Reference.Write(runtime.Long(30)); err != nil { return runtime.Variant{}, err }
		host.observedAfterSecondWrite, err = request.Arguments[0].Reference.Read()
		if err != nil { return runtime.Variant{}, err }
		return runtime.Empty(), nil
	}
	return runtime.Variant{}, fmt.Errorf("unsupported dispatch %s %s", request.MemberName, request.InvokeKind)
}

func TestRegisteredExternalRepeatedIndexedPropertyByRefArgumentsShareDispatchIdentity(t *testing.T) {
	host := &repeatedIndexedHostPropertyAliasDispatch{value: runtime.Long(10)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{REPEATED-INDEXED-BYREF-PROPERTY-ALIAS}", Version: "1.0", LCID: "0"},
		Name: "RepeatedIndexedByRefPropertyAlias",
		Types: []typelib.Type{{Name: "IRepeatedIndexedHostPropertyAliasDispatch", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}}},
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}, {Name: "rhs", Type: "Long", Direction: typelib.DirectionIn}}},
			{Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
				{Name: "first", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
				{Name: "second", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
			}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register external member %s: %v", member.Name, err) }
	}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if _, err := ctx.Evaluate(parseExpressionForContext("host.Mutate(host.Item(7), host.Item(7))")); err != nil {
		t.Fatalf("invoke Host method with repeated indexed Property ByRef arguments: %v", err)
	}
	if !host.sharedIdentity { t.Fatal("repeated indexed Property Get references did not expose a shared DispatchReferenceIdentity") }
	if got, err := host.observedAfterFirstWrite.Int64(); err != nil || got != 20 {
		t.Fatalf("second indexed alias observed after first write = %v (%v), want 20", host.observedAfterFirstWrite, err)
	}
	if got, err := host.observedAfterSecondWrite.Int64(); err != nil || got != 30 {
		t.Fatalf("first indexed alias observed after second write = %v (%v), want 30", host.observedAfterSecondWrite, err)
	}
	if got, err := host.value.Int64(); err != nil || got != 30 {
		t.Fatalf("Host indexed property after aliased writes = %v (%v), want 30", host.value, err)
	}
	if host.lastIndex != 7 { t.Fatalf("indexed Property Put used index %d, want 7", host.lastIndex) }
	if host.calls != 1 || host.puts != 2 { t.Fatalf("Host calls/puts = %d/%d, want 1/2", host.calls, host.puts) }
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}

func TestRegisteredExternalDistinctIndexedPropertyByRefArgumentsDoNotShareIdentity(t *testing.T) {
	host := &repeatedIndexedHostPropertyAliasDispatch{value: runtime.Long(10)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DISTINCT-INDEXED-BYREF-PROPERTY}", Version: "1.0", LCID: "0"},
		Name: "DistinctIndexedByRefProperty",
		Types: []typelib.Type{{Name: "IRepeatedIndexedHostPropertyAliasDispatch", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}}},
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{{Name: "index", Type: "Long", Direction: typelib.DirectionIn}, {Name: "rhs", Type: "Long", Direction: typelib.DirectionIn}}},
			{Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
				{Name: "first", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
				{Name: "second", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
			}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register %s: %v", member.Name, err) }
	}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if _, err := ctx.Evaluate(parseExpressionForContext("host.Mutate(host.Item(1), host.Item(2))")); err != nil {
		t.Fatalf("invoke with distinct indexed locations: %v", err)
	}
	if host.sharedIdentity {
		t.Fatal("different indexed Host properties were incorrectly assigned the same dispatch identity")
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}

func TestRegisteredExternalPropertyByRefArgumentsOnDifferentReceiversDoNotShareIdentity(t *testing.T) {
	host := &repeatedHostPropertyAliasDispatch{value: runtime.Long(10)}
	other := &repeatedHostPropertyAliasDispatch{value: runtime.Long(40)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DISTINCT-RECEIVER-BYREF-PROPERTY}", Version: "1.0", LCID: "0"},
		Name: "DistinctReceiverByRefProperty",
		Types: []typelib.Type{{Name: "IRepeatedHostPropertyAliasDispatch", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet},
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{{Name: "rhs", Type: "Long"}}},
			{Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
				{Name: "first", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
				{Name: "second", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
			}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register %s: %v", member.Name, err) }
	}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("other", runtime.ObjectValue(other)); err != nil { t.Fatal(err) }
	if _, err := ctx.Evaluate(parseExpressionForContext("host.Mutate(host.Value, other.Value)")); err != nil {
		t.Fatalf("invoke with properties from distinct receivers: %v", err)
	}
	if host.sharedIdentity {
		t.Fatal("properties on distinct Host receivers were incorrectly assigned the same dispatch identity")
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}

type mixedHostByValByRefDispatch struct {
	value runtime.Variant
	gets int
	puts int
	byValDetached bool
	byRefPresent bool
}

func (*mixedHostByValByRefDispatch) VBATypeName() string { return "IMixedHostByValByRefDispatch" }

func (host *mixedHostByValByRefDispatch) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	switch strings.ToLower(request.MemberName) {
	case "value":
		if request.InvokeKind == runtime.DispatchInvokePropertyGet {
			host.gets++
			return host.value.Clone(), nil
		}
		if request.InvokeKind == runtime.DispatchInvokePropertyPut {
			host.puts++
			host.value = request.Arguments[len(request.Arguments)-1].Value.Clone()
			return runtime.Empty(), nil
		}
	case "mutate":
		if len(request.Arguments) != 2 {
			return runtime.Variant{}, fmt.Errorf("Mutate expects two arguments")
		}
		host.byValDetached = !request.Arguments[0].ByReference && request.Arguments[0].Reference == nil
		host.byRefPresent = request.Arguments[1].ByReference && request.Arguments[1].Reference != nil
		if !host.byValDetached || !host.byRefPresent {
			return runtime.Variant{}, fmt.Errorf("unexpected ByVal/ByRef dispatch metadata")
		}
		// A ByVal argument is only a value snapshot. The second argument is
		// the sole caller-storage reference and must be the only write-back path.
		request.Arguments[0].Value = runtime.Long(99)
		if err := request.Arguments[1].Reference.Write(runtime.Long(25)); err != nil {
			return runtime.Variant{}, err
		}
		return runtime.Empty(), nil
	}
	return runtime.Variant{}, fmt.Errorf("unsupported dispatch %s %s", request.MemberName, request.InvokeKind)
}

func TestRegisteredExternalMixedByValByRefPropertyArgumentsRemainIsolated(t *testing.T) {
	host := &mixedHostByValByRefDispatch{value: runtime.Long(10)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{MIXED-BYVAL-BYREF-PROPERTY}", Version: "1.0", LCID: "0"},
		Name: "MixedByValByRefProperty",
		Types: []typelib.Type{{Name: "IMixedHostByValByRefDispatch", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet},
			{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{{Name: "rhs", Type: "Long"}}},
			{Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
				{Name: "snapshot", Type: "Long", Direction: typelib.DirectionIn, ByReference: false},
				{Name: "target", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
			}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register %s: %v", member.Name, err) }
	}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if _, err := ctx.Evaluate(parseExpressionForContext("host.Mutate(host.Value, host.Value)")); err != nil {
		t.Fatalf("invoke mixed ByVal/ByRef Host method: %v", err)
	}
	if !host.byValDetached || !host.byRefPresent {
		t.Fatalf("dispatch argument modes: ByVal detached=%v, ByRef present=%v", host.byValDetached, host.byRefPresent)
	}
	if host.gets != 2 || host.puts != 1 {
		t.Fatalf("Host getter/setter calls = %d/%d, want 2/1", host.gets, host.puts)
	}
	if got, err := host.value.Int64(); err != nil || got != 25 {
		t.Fatalf("Host property after mixed call = %v (%v), want 25", host.value, err)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}

type partialCommitByRefPropertyHost struct {
	value     runtime.Variant
	gets      int
	puts      int
	mutations int
	putErr    error
}

func (*partialCommitByRefPropertyHost) VBATypeName() string {
	return "IPartialCommitByRefPropertyHost"
}

func (host *partialCommitByRefPropertyHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	switch strings.ToLower(request.MemberName) {
	case "value":
		switch request.InvokeKind {
		case runtime.DispatchInvokePropertyGet:
			host.gets++
			return host.value.Clone(), nil
		case runtime.DispatchInvokePropertyPut:
			host.puts++
			if host.putErr != nil {
				return runtime.Variant{}, host.putErr
			}
			if len(request.Arguments) == 0 {
				return runtime.Variant{}, fmt.Errorf("missing property value")
			}
			host.value = request.Arguments[len(request.Arguments)-1].Value.Clone()
			return runtime.Empty(), nil
		}
	case "mutate":
		host.mutations++
		if len(request.Arguments) != 2 || request.Arguments[0].Reference == nil || request.Arguments[1].Reference == nil {
			return runtime.Variant{}, fmt.Errorf("Mutate: expected two ByRef references")
		}
		if err := request.Arguments[0].Reference.Write(runtime.Long(20)); err != nil {
			return runtime.Variant{}, err
		}
		if err := request.Arguments[1].Reference.Write(runtime.Long(30)); err != nil {
			return runtime.Variant{}, err
		}
		return runtime.Empty(), nil
	}
	return runtime.Variant{}, fmt.Errorf("unsupported dispatch %s %s", request.MemberName, request.InvokeKind)
}

// Host ByRef writes are immediate rather than transactional: if a later
// property setter rejects its write, an earlier successful setter remains
// committed and VBA error handling receives the later failure.
func TestRegisteredExternalMultipleByRefPropertyWritesPreserveEarlierCommitOnLaterFailure(t *testing.T) {
	putErr := fmt.Errorf("second Host property put rejected")
	first := &partialCommitByRefPropertyHost{value: runtime.Long(4)}
	second := &partialCommitByRefPropertyHost{value: runtime.Long(8), putErr: putErr}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{BYREF-PARTIAL-COMMIT}", Version: "1.0", LCID: "0"},
		Name:     "ByRefPartialCommit",
		Types: []typelib.Type{{
			Name: "IPartialCommitByRefPropertyHost",
			Kind: typelib.KindDispatch,
			Members: []typelib.Member{
				{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet},
				{Name: "Value", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{{Name: "rhs", Type: "Long"}}},
				{Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
					{Name: "first", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
					{Name: "second", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
				}},
			},
		}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{
			Name: member.Name, Kind: semantic.ExternalMemberSymbol,
			ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member,
		}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
			t.Fatalf("register %s: %v", member.Name, err)
		}
	}
	for name, value := range map[string]runtime.Variant{
		"host": runtime.ObjectValue(first), "other": runtime.ObjectValue(second),
		"capturedError": runtime.Long(0), "continued": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	source := "On Error Resume Next\n" +
		"host.Mutate(host.Value, other.Value)\n" +
		"capturedError = Err.Number\n" +
		"continued = 1"
	if err := ctx.Execute(parseStatementsForContext(source)); err != nil {
		t.Fatalf("execute partial-commit scenario: %v", err)
	}
	captured, err := ctx.Resolve("capturedError")
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := captured.Int64(); numberErr != nil || number == 0 {
		t.Fatalf("Err.Number = %v (%v), want non-zero after second Property Put failure", captured, numberErr)
	}
	continued, err := ctx.Resolve("continued")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := continued.Int64(); valueErr != nil || got != 1 {
		t.Fatalf("continued = %v (%v), want 1", continued, valueErr)
	}
	if got, _ := first.value.Int64(); got != 20 {
		t.Errorf("first Host property = %d, want committed value 20", got)
	}
	if got, _ := second.value.Int64(); got != 8 {
		t.Errorf("second Host property = %d, want unchanged value 8", got)
	}
	if first.gets != 1 || second.gets != 1 {
		t.Errorf("Property Get counts = %d/%d, want 1/1", first.gets, second.gets)
	}
	if first.puts != 1 || second.puts != 1 {
		t.Errorf("Property Put counts = %d/%d, want 1/1", first.puts, second.puts)
	}
	if first.mutations != 1 || second.mutations != 0 {
		t.Errorf("method calls = %d/%d, want 1/0", first.mutations, second.mutations)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


type committedErrorSetHostObject struct {
	value runtime.Variant
	calls int
}

func (o *committedErrorSetHostObject) ReadMember(name string) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Child") {
		return runtime.Variant{}, fmt.Errorf("unknown host member %s", name)
	}
	return o.value.Clone(), nil
}

func (o *committedErrorSetHostObject) SetMemberWithOutcome(name string, value runtime.Variant) (bool, error) {
	if !strings.EqualFold(name, "Child") {
		return false, fmt.Errorf("unknown host member %s", name)
	}
	o.calls++
	next := value.Clone()
	if err := runtime.CloseOwnedObjectReferences(o.value); err != nil {
		_ = runtime.CloseOwnedObjectReferences(next)
		return false, err
	}
	o.value = next
	return true, errors.New("Host Property Set failed after publishing Child")
}

func TestParsedHostPropertySetPreservesCommittedError(t *testing.T) {
	host := &committedErrorSetHostObject{value: runtime.String("before")}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}

	err := ctx.Execute(parseStatementsForContext("Set obj.Child = Nothing"))
	if err == nil || !strings.Contains(err.Error(), "after publishing Child") {
		t.Fatalf("parsed Property Set error = %v, want post-publication Host error", err)
	}
	if !errors.Is(err, errAssignmentCommitted) {
		t.Fatalf("parsed Property Set error = %v, want committed-assignment marker", err)
	}
	if host.calls != 1 {
		t.Fatalf("Host Set calls = %d, want 1", host.calls)
	}
	if host.value.Kind() != runtime.NothingKind {
		t.Fatalf("published Child kind = %s, want Nothing", host.value.Kind())
	}
	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if closeErr := runtime.CloseOwnedObjectReferences(host.value); closeErr != nil {
		t.Fatal(closeErr)
	}
}


type indexedCommittedErrorHostObject struct {
	*testHostObject
	calls int
	indices []runtime.Variant
	value runtime.Variant
}

func (o *indexedCommittedErrorHostObject) SetMemberWithArgumentsWithOutcome(name string, indices []runtime.Variant, value runtime.Variant) (bool, error) {
	if !strings.EqualFold(name, "Item") {
		return false, fmt.Errorf("unknown indexed host member %s", name)
	}
	o.calls++
	o.indices = append([]runtime.Variant(nil), indices...)
	o.value = value.Clone()
	return true, errors.New("indexed Host Property Set failed after publication")
}

func TestParsedIndexedHostPropertySetPreservesCommittedError(t *testing.T) {
	host := &indexedCommittedErrorHostObject{testHostObject: &testHostObject{}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	err := ctx.Execute(parseStatementsForContext("Set obj.Item(3) = Nothing"))
	if err == nil || !strings.Contains(err.Error(), "after publication") {
		t.Fatalf("parsed indexed Property Set error = %v, want post-publication Host error", err)
	}
	if !errors.Is(err, errAssignmentCommitted) {
		t.Fatalf("parsed indexed Property Set error = %v, want committed-assignment marker", err)
	}
	if host.calls != 1 || len(host.indices) != 1 {
		t.Fatalf("indexed Set calls/indices = %d/%d, want 1/1", host.calls, len(host.indices))
	}
	if index, indexErr := host.indices[0].Int64(); indexErr != nil || index != 3 {
		t.Fatalf("indexed Set index = %v, %v; want 3", index, indexErr)
	}
	if host.value.Kind() != runtime.NothingKind {
		t.Fatalf("indexed published value kind = %s, want Nothing", host.value.Kind())
	}
	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if closeErr := runtime.CloseOwnedObjectReferences(host.value); closeErr != nil {
		t.Fatal(closeErr)
	}
}


type namedIndexedOutcomeHostObject struct {
	value runtime.Variant
	readCalls int
	writeCalls int
	lastArguments []runtime.NamedArgument
}

func (o *namedIndexedOutcomeHostObject) ReadMember(name string) (runtime.Variant, error) {
	if !strings.EqualFold(name, "Item") { return runtime.Variant{}, fmt.Errorf("unknown member %s", name) }
	return o.value.Clone(), nil
}
func (o *namedIndexedOutcomeHostObject) ReadMemberWithNamedArguments(name string, arguments []runtime.NamedArgument) (runtime.Variant, []runtime.NamedArgument, error) {
	if !strings.EqualFold(name, "Item") { return runtime.Variant{}, arguments, fmt.Errorf("unknown member %s", name) }
	o.readCalls++
	return o.value.Clone(), append([]runtime.NamedArgument(nil), arguments...), nil
}
func (o *namedIndexedOutcomeHostObject) LetMemberWithNamedArguments(name string, arguments []runtime.NamedArgument, value runtime.Variant) error {
	if !strings.EqualFold(name, "Item") { return fmt.Errorf("unknown member %s", name) }
	o.writeCalls++
	o.lastArguments = append([]runtime.NamedArgument(nil), arguments...)
	o.value = value.Clone()
	return nil
}

func (o *namedIndexedOutcomeHostObject) SetMemberWithNamedArguments(name string, arguments []runtime.NamedArgument, value runtime.Variant) error {
	_, err := o.SetMemberWithNamedArgumentsWithOutcome(name, arguments, value)
	return err
}
func (o *namedIndexedOutcomeHostObject) SetMemberWithNamedArgumentsWithOutcome(name string, arguments []runtime.NamedArgument, value runtime.Variant) (bool, error) {
	if !strings.EqualFold(name, "Item") { return false, fmt.Errorf("unknown member %s", name) }
	o.writeCalls++
	o.lastArguments = append([]runtime.NamedArgument(nil), arguments...)
	o.value = value.Clone()
	return true, errors.New("named indexed write published then failed")
}

func TestParsedNamedIndexedHostPropertySetPreservesArgumentNamesAndOutcome(t *testing.T) {
	host := &namedIndexedOutcomeHostObject{value: runtime.Nothing()}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	err := ctx.Execute(parseStatementsForContext("Set obj.Item(Index:=3) = Nothing"))
	if err == nil || !strings.Contains(err.Error(), "published then failed") { t.Fatalf("named indexed Set error = %v", err) }
	if !errors.Is(err, errAssignmentCommitted) { t.Fatalf("named indexed Set error = %v, want committed marker", err) }
	if host.readCalls != 1 || host.writeCalls != 1 { t.Fatalf("named Get/Set calls = %d/%d, want 1/1", host.readCalls, host.writeCalls) }
	if len(host.lastArguments) != 1 || !strings.EqualFold(host.lastArguments[0].Name, "Index") { t.Fatalf("named index arguments = %#v", host.lastArguments) }
	if index, indexErr := host.lastArguments[0].Value.Int64(); indexErr != nil || index != 3 { t.Fatalf("named index value = %v, %v; want 3", index, indexErr) }
	if host.value.Kind() != runtime.NothingKind { t.Fatalf("published value kind = %s, want Nothing", host.value.Kind()) }
	if closeErr := ctx.Close(); closeErr != nil { t.Fatal(closeErr) }
	if closeErr := runtime.CloseOwnedObjectReferences(host.value); closeErr != nil { t.Fatal(closeErr) }
}


func TestParsedNamedIndexedHostPropertyLetPreservesArgumentNames(t *testing.T) {
	host := &namedIndexedOutcomeHostObject{value: runtime.Long(1)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("obj.Item(Index:=3) = 42")); err != nil { t.Fatal(err) }
	if host.readCalls != 1 || host.writeCalls != 1 { t.Fatalf("named Get/Let calls = %d/%d, want 1/1", host.readCalls, host.writeCalls) }
	if len(host.lastArguments) != 1 || !strings.EqualFold(host.lastArguments[0].Name, "Index") { t.Fatalf("named index arguments = %#v", host.lastArguments) }
	if index, err := host.lastArguments[0].Value.Int64(); err != nil || index != 3 { t.Fatalf("named index value = %v, %v; want 3", index, err) }
	if value, err := host.value.Int64(); err != nil || value != 42 { t.Fatalf("published value = %v, %v; want 42", value, err) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatal(err) }
}


type failingDefaultMemberLValueHost struct {
	defaultMemberLValueHost
	invokeErr error
}

func (o *failingDefaultMemberLValueHost) InvokeDefaultWithArgumentReferences(arguments []runtime.NamedArgument) (runtime.Variant, error) {
	o.getCalls++
	o.namedIndices = append([]runtime.NamedArgument(nil), arguments...)
	for _, argument := range arguments {
		if argument.Reference == nil { continue }
		current, err := argument.Reference.Read()
		if err != nil { return runtime.Variant{}, err }
		if o.invokeErr != nil { continue }
		n, err := current.Int64()
		if err != nil { return runtime.Variant{}, err }
		if err := argument.Reference.Write(runtime.Long(int32(n + 1))); err != nil { return runtime.Variant{}, err }
	}
	if o.invokeErr != nil { return runtime.Variant{}, o.invokeErr }
	return o.value.Clone(), nil
}


type defaultMemberLValueHost struct {
	value runtime.Variant
	getCalls int
	letCalls int
	setCalls int
	indices []runtime.Variant
	setCommitted bool
	setErr error
	letNoCommit bool
	letErr error
	namedIndices []runtime.NamedArgument
}

func (o *defaultMemberLValueHost) InvokeDefault(arguments []runtime.Variant) (runtime.Variant, error) {
	o.getCalls++
	o.indices = append([]runtime.Variant(nil), arguments...)
	return o.value.Clone(), nil
}
func (o *defaultMemberLValueHost) LetDefaultWithArguments(arguments []runtime.Variant, value runtime.Variant) error {
	o.letCalls++
	o.indices = append([]runtime.Variant(nil), arguments...)
	o.value = value.Clone()
	return nil
}
func (o *defaultMemberLValueHost) LetDefaultWithArgumentsWithOutcome(arguments []runtime.Variant, value runtime.Variant) (bool, error) {
	o.letCalls++
	o.indices = append([]runtime.Variant(nil), arguments...)
	committed := !o.letNoCommit
	if committed {
		o.value = value.Clone()
	}
	return committed, o.letErr
}
func (o *defaultMemberLValueHost) SetDefaultWithArguments(arguments []runtime.Variant, value runtime.Variant) error {
	_, err := o.SetDefaultWithArgumentsWithOutcome(arguments, value)
	return err
}
func (o *defaultMemberLValueHost) SetDefaultWithArgumentsWithOutcome(arguments []runtime.Variant, value runtime.Variant) (bool, error) {
	o.setCalls++
	o.indices = append([]runtime.Variant(nil), arguments...)
	o.value = value.Clone()
	return o.setCommitted, o.setErr
}


func (o *defaultMemberLValueHost) InvokeDefaultWithArgumentReferences(arguments []runtime.NamedArgument) (runtime.Variant, error) {
	o.getCalls++
	o.namedIndices = append([]runtime.NamedArgument(nil), arguments...)
	for _, argument := range arguments {
		if argument.Reference == nil { continue }
		current, err := argument.Reference.Read()
		if err != nil { return runtime.Variant{}, err }
		n, err := current.Int64()
		if err != nil { return runtime.Variant{}, err }
		if err := argument.Reference.Write(runtime.Long(int32(n + 1))); err != nil { return runtime.Variant{}, err }
	}
	return o.value.Clone(), nil
}

func (o *defaultMemberLValueHost) InvokeDefaultWithNamedArguments(arguments []runtime.NamedArgument) (runtime.Variant, error) {
	o.getCalls++
	o.namedIndices = append([]runtime.NamedArgument(nil), arguments...)
	return o.value.Clone(), nil
}
func (o *defaultMemberLValueHost) LetDefaultWithNamedArguments(arguments []runtime.NamedArgument, value runtime.Variant) error {
	o.letCalls++
	o.namedIndices = append([]runtime.NamedArgument(nil), arguments...)
	o.value = value.Clone()
	return nil
}
func (o *defaultMemberLValueHost) SetDefaultWithNamedArguments(arguments []runtime.NamedArgument, value runtime.Variant) error {
	o.setCalls++
	o.namedIndices = append([]runtime.NamedArgument(nil), arguments...)
	o.value = value.Clone()
	return nil
}

func TestHostDefaultMemberInvocationForwardsCallerByRefIndexReference(t *testing.T) {
	host := &defaultMemberLValueHost{value: runtime.Long(91)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("result = obj(indexValue)")); err != nil { t.Fatalf("invoke default member with ByRef index: %v", err) }
	if len(host.namedIndices) != 1 || host.namedIndices[0].Reference == nil { t.Fatalf("default member argument reference = %#v; want caller reference", host.namedIndices) }
	index, err := ctx.Resolve("indexValue")
	if err != nil { t.Fatal(err) }
	if got, err := index.Int64(); err != nil || got != 5 { t.Fatalf("indexValue after Host ByRef update = %v, %v; want 5", got, err) }
	result, err := ctx.Resolve("result")
	if err != nil { t.Fatal(err) }
	if got, err := result.Int64(); err != nil || got != 91 { t.Fatalf("default invocation result = %v, %v; want 91", got, err) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatal(err) }
}

func TestHostDefaultMemberNamedInvocationForwardsCallerByRefIndexReference(t *testing.T) {
	host := &defaultMemberLValueHost{value: runtime.Long(92)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("indexValue", runtime.Long(8)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("result = obj(index:=indexValue)")); err != nil { t.Fatalf("invoke named default member with ByRef index: %v", err) }
	if len(host.namedIndices) != 1 || host.namedIndices[0].Name != "index" || host.namedIndices[0].Reference == nil { t.Fatalf("named default argument = %#v; want named caller reference", host.namedIndices) }
	index, err := ctx.Resolve("indexValue")
	if err != nil { t.Fatal(err) }
	if got, err := index.Int64(); err != nil || got != 9 { t.Fatalf("named indexValue after Host ByRef update = %v, %v; want 9", got, err) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatal(err) }
}

func TestHostDefaultMemberNamedInvocationPreservesArgumentNamesAndOrder(t *testing.T) {
	host := &defaultMemberLValueHost{value: runtime.Long(73)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("result = obj(column:=2, row:=3)")); err != nil { t.Fatal(err) }
	if host.getCalls != 1 || len(host.namedIndices) != 2 { t.Fatalf("named default invocation calls/args = %d/%d, want 1/2", host.getCalls, len(host.namedIndices)) }
	if host.namedIndices[0].Name != "column" || host.namedIndices[1].Name != "row" { t.Fatalf("named default invocation order = %#v", host.namedIndices) }
	result, err := ctx.Resolve("result")
	if err != nil { t.Fatal(err) }
	if n, err := result.Int64(); err != nil || n != 73 { t.Fatalf("named default invocation result = %v, %v; want 73", n, err) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatal(err) }
}

func TestParsedHostDefaultMemberNamedPropertyLetPreservesArgumentNamesAndOrder(t *testing.T) {
	host := &defaultMemberLValueHost{value: runtime.Long(1)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("obj(column:=2, row:=3) = 42")); err != nil { t.Fatal(err) }
	if host.getCalls != 1 || host.letCalls != 1 { t.Fatalf("default named Get/Let calls = %d/%d, want 1/1", host.getCalls, host.letCalls) }
	if len(host.namedIndices) != 2 { t.Fatalf("named default indices = %#v, want 2", host.namedIndices) }
	if host.namedIndices[0].Name != "column" || host.namedIndices[1].Name != "row" { t.Fatalf("named default argument order/names = %#v", host.namedIndices) }
	if n, err := host.namedIndices[0].Value.Int64(); err != nil || n != 2 { t.Fatalf("first named argument value = %v, %v", n, err) }
	if n, err := host.namedIndices[1].Value.Int64(); err != nil || n != 3 { t.Fatalf("second named argument value = %v, %v", n, err) }
	if n, err := host.value.Int64(); err != nil || n != 42 { t.Fatalf("default member value = %v, %v; want 42", n, err) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatal(err) }
}

func TestParsedHostDefaultMemberNamedPropertySetPreservesArgumentNamesAndOrder(t *testing.T) {
	host := &defaultMemberLValueHost{value: runtime.Nothing()}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("Set obj(column:=2, row:=3) = Nothing")); err != nil { t.Fatal(err) }
	if host.getCalls != 1 || host.setCalls != 1 { t.Fatalf("default named Get/Set calls = %d/%d, want 1/1", host.getCalls, host.setCalls) }
	if len(host.namedIndices) != 2 || host.namedIndices[0].Name != "column" || host.namedIndices[1].Name != "row" { t.Fatalf("named default Set arguments = %#v", host.namedIndices) }
	if host.value.Kind() != runtime.NothingKind { t.Fatalf("default Set value kind = %s, want Nothing", host.value.Kind()) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatal(err) }
}

func TestParsedHostDefaultMemberPropertyLet(t *testing.T) {
	host := &defaultMemberLValueHost{value: runtime.Long(1)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("obj(2) = 42")); err != nil { t.Fatal(err) }
	if host.getCalls != 1 || host.letCalls != 1 { t.Fatalf("default Get/Let calls = %d/%d, want 1/1", host.getCalls, host.letCalls) }
	if len(host.indices) != 1 { t.Fatalf("default indices = %#v, want one", host.indices) }
	if index, err := host.indices[0].Int64(); err != nil || index != 2 { t.Fatalf("default index = %v, %v; want 2", index, err) }
	if value, err := host.value.Int64(); err != nil || value != 42 { t.Fatalf("default value = %v, %v; want 42", value, err) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatal(err) }
}

func TestParsedHostDefaultMemberPropertyLetPreservesCommittedError(t *testing.T) {
	writeErr := errors.New("default member Let published before failure")
	host := &defaultMemberLValueHost{value: runtime.Long(1), letErr: writeErr}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	err := ctx.Execute(parseStatementsForContext("obj(6) = 42"))
	if err == nil || !strings.Contains(err.Error(), writeErr.Error()) {
		t.Fatalf("default Let error = %v", err)
	}
	if !errors.Is(err, errAssignmentCommitted) {
		t.Fatalf("default Let error = %v, want committed marker", err)
	}
	if host.getCalls != 1 || host.letCalls != 1 {
		t.Fatalf("default Get/Let calls = %d/%d, want 1/1", host.getCalls, host.letCalls)
	}
	if value, valueErr := host.value.Int64(); valueErr != nil || value != 42 {
		t.Fatalf("published default value = %v, %v; want 42", value, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatal(err)
	}
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil {
		t.Fatal(err)
	}
}

func TestParsedHostDefaultMemberPropertyLetRejectsUncommittedNoError(t *testing.T) {
	host := &defaultMemberLValueHost{value: runtime.Long(1), letNoCommit: true}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	err := ctx.Execute(parseStatementsForContext("obj(7) = 43"))
	if !errors.Is(err, ErrInvalidAssignment) {
		t.Fatalf("default Let error = %v, want ErrInvalidAssignment", err)
	}
	if errors.Is(err, errAssignmentCommitted) {
		t.Fatalf("default Let error = %v, must not be marked committed", err)
	}
	if value, valueErr := host.value.Int64(); valueErr != nil || value != 1 {
		t.Fatalf("uncommitted default value = %v, %v; want 1", value, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatal(err)
	}
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil {
		t.Fatal(err)
	}
}

func TestParsedHostDefaultMemberPropertySetPreservesCommittedError(t *testing.T) {
	writeErr := errors.New("default member published before failure")
	host := &defaultMemberLValueHost{value: runtime.Nothing(), setCommitted: true, setErr: writeErr}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	err := ctx.Execute(parseStatementsForContext("Set obj(4) = Nothing"))
	if err == nil || !strings.Contains(err.Error(), writeErr.Error()) { t.Fatalf("default Set error = %v", err) }
	if !errors.Is(err, errAssignmentCommitted) { t.Fatalf("default Set error = %v, want committed marker", err) }
	if host.getCalls != 1 || host.setCalls != 1 { t.Fatalf("default Get/Set calls = %d/%d, want 1/1", host.getCalls, host.setCalls) }
	if len(host.indices) != 1 { t.Fatalf("default indices = %#v, want one", host.indices) }
	if index, indexErr := host.indices[0].Int64(); indexErr != nil || index != 4 { t.Fatalf("default index = %v, %v; want 4", index, indexErr) }
	if host.value.Kind() != runtime.NothingKind { t.Fatalf("published default value kind = %s, want Nothing", host.value.Kind()) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatal(err) }
}


func TestParsedHostDefaultMemberPropertySetRejectsUnknownNoErrorOutcome(t *testing.T) {
	host := &defaultMemberLValueHost{value: runtime.Nothing(), setCommitted: false}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	err := ctx.Execute(parseStatementsForContext("Set obj(5) = Nothing"))
	if !errors.Is(err, ErrInvalidAssignment) {
		t.Fatalf("default Set error = %v, want ErrInvalidAssignment for uncommitted nil outcome", err)
	}
	if host.getCalls != 1 || host.setCalls != 1 {
		t.Fatalf("default Get/Set calls = %d/%d, want 1/1", host.getCalls, host.setCalls)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatal(err) }
}


type multiNamedIndexedByRefHost struct {
	value runtime.Variant
	gets int
	puts int
	mutations int
	indices [][]runtime.DispatchArgument
	sharedIdentity bool
}

func (*multiNamedIndexedByRefHost) VBATypeName() string { return "IMultiNamedIndexedByRefHost" }

func (host *multiNamedIndexedByRefHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	switch strings.ToLower(request.MemberName) {
	case "cell":
		switch request.InvokeKind {
		case runtime.DispatchInvokePropertyGet:
			host.gets++
			if len(request.Arguments) != 2 { return runtime.Variant{}, fmt.Errorf("Cell Get arguments = %d, want 2", len(request.Arguments)) }
			host.indices = append(host.indices, append([]runtime.DispatchArgument(nil), request.Arguments...))
			return host.value.Clone(), nil
		case runtime.DispatchInvokePropertyPut:
			host.puts++
			if len(request.Arguments) != 3 { return runtime.Variant{}, fmt.Errorf("Cell Put arguments = %d, want 3", len(request.Arguments)) }
			host.indices = append(host.indices, append([]runtime.DispatchArgument(nil), request.Arguments[:2]...))
			host.value = request.Arguments[2].Value.Clone()
			return runtime.Empty(), nil
		}
	case "mutate":
		host.mutations++
		if len(request.Arguments) != 2 || request.Arguments[0].Reference == nil || request.Arguments[1].Reference == nil {
			return runtime.Variant{}, fmt.Errorf("Mutate requires two live ByRef references")
		}
		first, firstOK := request.Arguments[0].Reference.(runtime.DispatchReferenceIdentity)
		second, secondOK := request.Arguments[1].Reference.(runtime.DispatchReferenceIdentity)
		host.sharedIdentity = firstOK && secondOK && first.DispatchReferenceIdentity() == second.DispatchReferenceIdentity()
		if err := request.Arguments[0].Reference.Write(runtime.Long(41)); err != nil { return runtime.Variant{}, err }
		observed, err := request.Arguments[1].Reference.Read()
		if err != nil { return runtime.Variant{}, err }
		if got, valueErr := observed.Int64(); valueErr != nil || got != 41 {
			return runtime.Variant{}, fmt.Errorf("second alias observed %v (%v), want 41", observed, valueErr)
		}
		return runtime.Empty(), request.Arguments[1].Reference.Write(runtime.Long(42))
	}
	return runtime.Variant{}, fmt.Errorf("unsupported dispatch %s %s", request.MemberName, request.InvokeKind)
}

func TestRegisteredExternalMultiNamedIndexedPropertyByRefAliasesShareStorage(t *testing.T) {
	host := &multiNamedIndexedByRefHost{value: runtime.Long(10)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{MULTI-NAMED-INDEXED-BYREF}", Version: "1.0", LCID: "0"},
		Name: "MultiNamedIndexedByRef",
		Types: []typelib.Type{{Name: "IMultiNamedIndexedByRefHost", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Cell", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, Parameters: []typelib.Parameter{
				{Name: "row", Type: "Long", Direction: typelib.DirectionIn},
				{Name: "column", Type: "Long", Direction: typelib.DirectionIn},
			}},
			{Name: "Cell", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{
				{Name: "row", Type: "Long", Direction: typelib.DirectionIn},
				{Name: "column", Type: "Long", Direction: typelib.DirectionIn},
				{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
			}},
			{Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
				{Name: "first", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
				{Name: "second", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
			}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register %s: %v", member.Name, err) }
	}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	_, err := ctx.Evaluate(parseExpressionForContext("host.Mutate(host.Cell(column:=3, row:=2), host.Cell(row:=2, column:=3))"))
	if err != nil { t.Fatalf("invoke multi-named indexed Host ByRef aliases: %v", err) }
	if !host.sharedIdentity { t.Fatal("same named indexed Host property with reordered named arguments did not share ByRef identity") }
	if host.gets != 2 || host.puts != 2 || host.mutations != 1 {
		t.Fatalf("Host dispatch counts get=%d put=%d mutate=%d, want 2/2/1", host.gets, host.puts, host.mutations)
	}
	if got, valueErr := host.value.Int64(); valueErr != nil || got != 42 {
		t.Fatalf("multi-named indexed Host property value = %v (%v), want 42", host.value, valueErr)
	}
	if len(host.indices) != 4 { t.Fatalf("captured index vectors = %d, want 4", len(host.indices)) }
	for i, args := range host.indices {
		if len(args) != 2 { t.Fatalf("index vector %d has %d args, want 2", i, len(args)) }
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}


func TestHostDefaultMemberInvocationForwardsMemberPropertyByRefReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceModule := &ast.Module{
		Name: "DefaultMemberPropertyArgumentSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: longType, Body: parseStatementsForContext("Value = stored"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "newValue", Type: longType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("stored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceModule); err != nil { t.Fatalf("register source class: %v", err) }
	source, err := ctx.Evaluate(parseExpressionForContext("New DefaultMemberPropertyArgumentSource"))
	if err != nil { t.Fatalf("create source object: %v", err) }
	if err := ctx.DeclareVariable("source", source); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("source.Value = 4")); err != nil { t.Fatalf("initialize source property: %v", err) }

	host := &defaultMemberLValueHost{value: runtime.Long(91)}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("result = obj(source.Value)")); err != nil {
		t.Fatalf("invoke default member with member-property ByRef argument: %v", err)
	}
	if len(host.namedIndices) != 1 || host.namedIndices[0].Reference == nil {
		t.Fatalf("default member did not receive a live member-property reference: %#v", host.namedIndices)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("source.Value"))
	if err != nil { t.Fatalf("read source property after Host ByRef write: %v", err) }
	if got, valueErr := value.Int64(); valueErr != nil || got != 5 {
		t.Fatalf("source.Value after Host ByRef write = %v (%v), want 5", value, valueErr)
	}
	result, err := ctx.Resolve("result")
	if err != nil { t.Fatal(err) }
	if got, valueErr := result.Int64(); valueErr != nil || got != 91 {
		t.Fatalf("default member result = %v (%v), want 91", result, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


// A Host dispatch error after ByRef argument capture must unwind the
// invocation cleanly; the same EvaluationContext must remain reusable.
func TestHostDefaultMemberUDTByRefDispatchFailureAllowsContextReuse(t *testing.T) {
	dispatchErr := errors.New("simulated default-member dispatch failure")
	host := &failingDefaultMemberLValueHost{
		defaultMemberLValueHost: defaultMemberLValueHost{value: runtime.Long(96)},
		invokeErr: dispatchErr,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	record := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Count": runtime.Long(4),
		"Items": runtime.Array([]runtime.Variant{runtime.Long(20)}),
	})
	if err := ctx.DeclareVariable("record", record); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }

	firstErr := ctx.Execute(parseStatementsForContext("result = obj(record.Count, record.Items(0))"))
	if !errors.Is(firstErr, dispatchErr) {
		t.Fatalf("first Host dispatch error = %v, want original dispatch error", firstErr)
	}
	if host.getCalls != 1 || len(host.namedIndices) != 2 {
		t.Fatalf("failed Host invocation calls/arguments = %d/%d, want 1/2", host.getCalls, len(host.namedIndices))
	}
	for i, argument := range host.namedIndices {
		if argument.Reference == nil {
			t.Fatalf("captured argument %d has no ByRef reference: %#v", i+1, argument)
		}
	}
	result, err := ctx.Resolve("result")
	if err != nil { t.Fatal(err) }
	if result.Kind() != runtime.EmptyKind {
		t.Fatalf("assignment target changed after failed invocation: %v, want Empty", result)
	}

	// Retry in the same context after the adapter stops failing. This catches
	// stale argument frames, error state, and reference leases from the first call.
	host.invokeErr = nil
	if err := ctx.Execute(parseStatementsForContext("result = obj(record.Count, record.Items(0))")); err != nil {
		t.Fatalf("reuse EvaluationContext after Host dispatch failure: %v", err)
	}
	if host.getCalls != 2 || len(host.namedIndices) != 4 {
		t.Fatalf("reused Host invocation calls/arguments = %d/%d, want 2/4", host.getCalls, len(host.namedIndices))
	}
	count, err := ctx.Evaluate(parseExpressionForContext("record.Count"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := count.Int64(); valueErr != nil || got != 5 {
		t.Fatalf("record.Count after successful retry = %v (%v), want 5", count, valueErr)
	}
	item, err := ctx.Evaluate(parseExpressionForContext("record.Items(0)"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := item.Int64(); valueErr != nil || got != 21 {
		t.Fatalf("record.Items(0) after successful retry = %v (%v), want 21", item, valueErr)
	}
	result, err = ctx.Resolve("result")
	if err != nil { t.Fatal(err) }
	if got, valueErr := result.Int64(); valueErr != nil || got != 96 {
		t.Fatalf("result after successful retry = %v (%v), want 96", result, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


// UDT l-values must keep their storage identity when forwarded through a
// VBA procedure activation and then across the Host default-member boundary.
func TestHostDefaultMemberUDTByRefReferencesSurviveProcedureForwarding(t *testing.T) {
	host := &defaultMemberLValueHost{value: runtime.Long(97)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("record", runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Count": runtime.Long(4),
		"Items": runtime.Array([]runtime.Variant{runtime.Long(20)}),
	})); err != nil { t.Fatal(err) }

	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostDefaultMemberUDTForwarding",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardUDTLocationsToHost",
				Parameters: []*ast.Parameter{
					{Name: "count", Type: longType, Passing: ast.ByRef},
					{Name: "item", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("result = obj(count, item)"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register forwarding module: %v", err) }
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ForwardUDTLocationsToHost record.Count, record.Items(0)")); err != nil {
		t.Fatalf("forward UDT ByRef locations through procedure to Host: %v", err)
	}
	if host.getCalls != 1 || len(host.namedIndices) != 2 {
		t.Fatalf("Host invocation calls/arguments = %d/%d, want 1/2", host.getCalls, len(host.namedIndices))
	}
	for i, argument := range host.namedIndices {
		if argument.Reference == nil {
			t.Fatalf("forwarded Host argument %d lost its ByRef reference: %#v", i+1, argument)
		}
	}
	count, err := ctx.Evaluate(parseExpressionForContext("record.Count"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := count.Int64(); valueErr != nil || got != 5 {
		t.Fatalf("record.Count after forwarded Host write = %v (%v), want 5", count, valueErr)
	}
	item, err := ctx.Evaluate(parseExpressionForContext("record.Items(0)"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := item.Int64(); valueErr != nil || got != 21 {
		t.Fatalf("record.Items(0) after forwarded Host write = %v (%v), want 21", item, valueErr)
	}
	result, err := ctx.Resolve("result")
	if err != nil { t.Fatal(err) }
	if got, valueErr := result.Int64(); valueErr != nil || got != 97 {
		t.Fatalf("default-member result after forwarding = %v (%v), want 97", result, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


// UDT scalar fields and UDT array-field elements must remain live ByRef
// locations when forwarded through a Host default-member invocation.
type replacingParentDefaultMemberHost struct {
	defaultMemberLValueHost
	context *EvaluationContext
	replacementName string
}

func (o *replacingParentDefaultMemberHost) InvokeDefaultWithArgumentReferences(arguments []runtime.NamedArgument) (runtime.Variant, error) {
	o.getCalls++
	o.namedIndices = append([]runtime.NamedArgument(nil), arguments...)
	if len(arguments) != 1 || arguments[0].Reference == nil {
		return runtime.Variant{}, fmt.Errorf("expected one live ByRef argument")
	}
	// Replace the nested UDT value after the l-value has been captured but
	// before the Host writes through the borrowed reference.
	if err := o.context.Execute(parseStatementsForContext("root.Child = " + o.replacementName)); err != nil {
		return runtime.Variant{}, fmt.Errorf("replace parent UDT field: %w", err)
	}
	if err := arguments[0].Reference.Write(runtime.Long(101)); err != nil {
		return runtime.Variant{}, err
	}
	return o.value.Clone(), nil
}

// A nested UDT field reference represents a storage path, not a snapshot of
// the child UDT value present when the ByRef argument was captured.
// The same storage-path rule applies when the captured leaf is an array
// element inside a nested UDT that is replaced during Host dispatch.
// Parent replacement must still follow the original caller storage path
// when the nested l-value crosses a VBA procedure ByRef activation first.
// The array-element form must preserve the same storage path across a
// procedure ByRef activation and a Host-side parent replacement.
func TestHostDefaultMemberNestedUDTArrayElementTracksParentReplacementThroughProcedure(t *testing.T) {
	host := &replacingParentDefaultMemberHost{
		defaultMemberLValueHost: defaultMemberLValueHost{value: runtime.Long(103)},
		replacementName: "replacement",
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	host.context = ctx
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("root", runtime.UserDefinedValue("Root", map[string]runtime.Variant{
		"Child": runtime.UserDefinedValue("Child", map[string]runtime.Variant{"Values": runtime.Array([]runtime.Variant{runtime.Long(1)})}),
	})); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("replacement", runtime.UserDefinedValue("Child", map[string]runtime.Variant{
		"Values": runtime.Array([]runtime.Variant{runtime.Long(100)}),
	})); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }

	module := &ast.Module{
		Name: "NestedUDTArrayParentReplacementForwarding",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardNestedArrayLocation",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("result = obj(value)"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register forwarding module: %v", err) }
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ForwardNestedArrayLocation root.Child.Values(0)")); err != nil {
		t.Fatalf("forward nested UDT array ByRef through procedure and Host: %v", err)
	}
	if len(host.namedIndices) != 1 || host.namedIndices[0].Reference == nil {
		t.Fatalf("Host did not receive forwarded nested UDT array ByRef reference: %#v", host.namedIndices)
	}
	current, err := ctx.Evaluate(parseExpressionForContext("root.Child.Values(0)"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := current.Int64(); valueErr != nil || got != 101 {
		t.Fatalf("replacement child array element after forwarded Host write = %v (%v), want 101", current, valueErr)
	}
	result, err := ctx.Resolve("result")
	if err != nil { t.Fatal(err) }
	if got, valueErr := result.Int64(); valueErr != nil || got != 103 {
		t.Fatalf("Host result after procedure forwarding = %v (%v), want 103", result, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


func TestHostDefaultMemberNestedUDTByRefTracksParentReplacementThroughProcedure(t *testing.T) {
	host := &replacingParentDefaultMemberHost{
		defaultMemberLValueHost: defaultMemberLValueHost{value: runtime.Long(102)},
		replacementName: "replacement",
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	host.context = ctx
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("root", runtime.UserDefinedValue("Root", map[string]runtime.Variant{
		"Child": runtime.UserDefinedValue("Child", map[string]runtime.Variant{"Count": runtime.Long(1)}),
	})); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("replacement", runtime.UserDefinedValue("Child", map[string]runtime.Variant{
		"Count": runtime.Long(100),
	})); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }

	module := &ast.Module{
		Name: "NestedUDTParentReplacementForwarding",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "ForwardNestedLocation",
				Parameters: []*ast.Parameter{{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef}},
				Body: parseStatementsForContext("result = obj(value)"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register forwarding module: %v", err) }
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("ForwardNestedLocation root.Child.Count")); err != nil {
		t.Fatalf("forward nested UDT ByRef through procedure and Host: %v", err)
	}
	if len(host.namedIndices) != 1 || host.namedIndices[0].Reference == nil {
		t.Fatalf("Host did not receive forwarded nested UDT ByRef reference: %#v", host.namedIndices)
	}
	current, err := ctx.Evaluate(parseExpressionForContext("root.Child.Count"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := current.Int64(); valueErr != nil || got != 101 {
		t.Fatalf("replacement child Count after forwarded Host write = %v (%v), want 101", current, valueErr)
	}
	result, err := ctx.Resolve("result")
	if err != nil { t.Fatal(err) }
	if got, valueErr := result.Int64(); valueErr != nil || got != 102 {
		t.Fatalf("Host result after procedure forwarding = %v (%v), want 102", result, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


func TestHostDefaultMemberNestedUDTArrayElementByRefTracksParentReplacement(t *testing.T) {
	host := &replacingParentDefaultMemberHost{
		defaultMemberLValueHost: defaultMemberLValueHost{value: runtime.Long(99)},
		replacementName: "replacement",
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	host.context = ctx
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("root", runtime.UserDefinedValue("Root", map[string]runtime.Variant{
		"Child": runtime.UserDefinedValue("Child", map[string]runtime.Variant{"Values": runtime.Array([]runtime.Variant{runtime.Long(1)})}),
	})); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("replacement", runtime.UserDefinedValue("Child", map[string]runtime.Variant{
		"Values": runtime.Array([]runtime.Variant{runtime.Long(100)}),
	})); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("result = obj(root.Child.Values(0))")); err != nil {
		t.Fatalf("invoke Host after replacing nested UDT array parent: %v", err)
	}
	current, err := ctx.Evaluate(parseExpressionForContext("root.Child.Values(0)"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := current.Int64(); valueErr != nil || got != 101 {
		t.Fatalf("replacement parent's array element after Host write = %v (%v), want 101", current, valueErr)
	}
	if len(host.namedIndices) != 1 || host.namedIndices[0].Reference == nil {
		t.Fatalf("Host did not receive nested UDT array-element reference: %#v", host.namedIndices)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


func TestHostDefaultMemberNestedUDTByRefTracksParentFieldReplacement(t *testing.T) {
	host := &replacingParentDefaultMemberHost{
		defaultMemberLValueHost: defaultMemberLValueHost{value: runtime.Long(98)},
		replacementName: "replacement",
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	host.context = ctx
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("root", runtime.UserDefinedValue("Root", map[string]runtime.Variant{
		"Child": runtime.UserDefinedValue("Child", map[string]runtime.Variant{"Count": runtime.Long(1)}),
	})); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("replacement", runtime.UserDefinedValue("Child", map[string]runtime.Variant{
		"Count": runtime.Long(100),
	})); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("result = obj(root.Child.Count)")); err != nil {
		t.Fatalf("invoke Host after replacing nested UDT parent: %v", err)
	}
	if len(host.namedIndices) != 1 || host.namedIndices[0].Reference == nil {
		t.Fatalf("Host did not receive nested UDT ByRef reference: %#v", host.namedIndices)
	}
	current, err := ctx.Evaluate(parseExpressionForContext("root.Child.Count"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := current.Int64(); valueErr != nil || got != 101 {
		t.Fatalf("replacement parent field after Host write = %v (%v), want 101", current, valueErr)
	}
	result, err := ctx.Resolve("result")
	if err != nil { t.Fatal(err) }
	if got, valueErr := result.Int64(); valueErr != nil || got != 98 {
		t.Fatalf("Host result after parent replacement = %v (%v), want 98", result, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


func TestHostDefaultMemberInvocationForwardsUDTFieldAndArrayElementByRefReferences(t *testing.T) {
	host := &defaultMemberLValueHost{value: runtime.Long(94)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	items := runtime.Array([]runtime.Variant{runtime.Long(20)})
	record := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Count": runtime.Long(4),
		"Items": items,
	})
	if err := ctx.DeclareVariable("record", record); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("result = obj(record.Count, record.Items(0), record.Items(0))")); err != nil {
		t.Fatalf("invoke default member with UDT field ByRef arguments: %v", err)
	}
	if len(host.namedIndices) != 3 {
		t.Fatalf("Host received %d arguments, want 3", len(host.namedIndices))
	}
	for i, argument := range host.namedIndices {
		if argument.Reference == nil {
			t.Fatalf("argument %d lost its UDT storage reference: %#v", i+1, argument)
		}
	}
	first, firstOK := host.namedIndices[1].Reference.(interface{ ArgumentReferenceIdentity() string })
	second, secondOK := host.namedIndices[2].Reference.(interface{ ArgumentReferenceIdentity() string })
	if !firstOK || !secondOK || first.ArgumentReferenceIdentity() == "" || first.ArgumentReferenceIdentity() != second.ArgumentReferenceIdentity() {
		t.Fatalf("repeated UDT array-field element did not preserve alias identity: %#v", host.namedIndices)
	}

	count, err := ctx.Evaluate(parseExpressionForContext("record.Count"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := count.Int64(); valueErr != nil || got != 5 {
		t.Fatalf("record.Count after Host ByRef write = %v (%v), want 5", count, valueErr)
	}
	element, err := ctx.Evaluate(parseExpressionForContext("record.Items(0)"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := element.Int64(); valueErr != nil || got != 22 {
		t.Fatalf("record.Items(0) after aliased Host ByRef writes = %v (%v), want 22", element, valueErr)
	}
	result, err := ctx.Resolve("result")
	if err != nil { t.Fatal(err) }
	if got, valueErr := result.Int64(); valueErr != nil || got != 94 {
		t.Fatalf("default member result = %v (%v), want 94", result, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


// A ByRef element reference must retain the full parent chain when the
// array is nested inside multiple UDT fields.
func TestHostDefaultMemberInvocationForwardsMultiLevelNestedUDTArrayElementByRef(t *testing.T) {
	host := &defaultMemberLValueHost{value: runtime.Long(95)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	line := runtime.UserDefinedValue("LineItem", map[string]runtime.Variant{
		"Values": runtime.Array([]runtime.Variant{runtime.Long(30)}),
	})
	invoice := runtime.UserDefinedValue("Invoice", map[string]runtime.Variant{
		"Item": line,
	})
	if err := ctx.DeclareVariable("invoice", invoice); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("result = obj(invoice.Item.Values(0), invoice.Item.Values(0))")); err != nil {
		t.Fatalf("invoke default member with multi-level nested UDT array ByRef arguments: %v", err)
	}
	if len(host.namedIndices) != 2 || host.namedIndices[0].Reference == nil || host.namedIndices[1].Reference == nil {
		t.Fatalf("Host arguments did not retain nested UDT references: %#v", host.namedIndices)
	}
	first, firstOK := host.namedIndices[0].Reference.(interface{ ArgumentReferenceIdentity() string })
	second, secondOK := host.namedIndices[1].Reference.(interface{ ArgumentReferenceIdentity() string })
	if !firstOK || !secondOK || first.ArgumentReferenceIdentity() == "" || first.ArgumentReferenceIdentity() != second.ArgumentReferenceIdentity() {
		t.Fatalf("same deeply nested array element lost alias identity: %#v", host.namedIndices)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("invoice.Item.Values(0)"))
	if err != nil { t.Fatal(err) }
	if got, valueErr := value.Int64(); valueErr != nil || got != 32 {
		t.Fatalf("deeply nested UDT array element after Host ByRef writes = %v (%v), want 32", value, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


func TestHostDefaultMemberInvocationForwardsArrayElementByRefReference(t *testing.T) {
	host := &defaultMemberLValueHost{value: runtime.Long(93)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("items", runtime.Array([]runtime.Variant{runtime.Long(12)})); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("result = obj(items(0))")); err != nil {
		t.Fatalf("invoke default member with array-element ByRef argument: %v", err)
	}
	if len(host.namedIndices) != 1 || host.namedIndices[0].Reference == nil {
		t.Fatalf("default member did not receive array-element reference: %#v", host.namedIndices)
	}
	items, err := ctx.Resolve("items")
	if err != nil { t.Fatal(err) }
	element, err := items.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if got, valueErr := element.Int64(); valueErr != nil || got != 13 {
		t.Fatalf("array element after Host ByRef write = %v (%v), want 13", element, valueErr)
	}
	result, err := ctx.Resolve("result")
	if err != nil { t.Fatal(err) }
	if got, valueErr := result.Int64(); valueErr != nil || got != 93 {
		t.Fatalf("default member result = %v (%v), want 93", result, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


func TestHostDefaultMemberInvocationForwardsAliasedArrayElementReferences(t *testing.T) {
	host := &defaultMemberLValueHost{value: runtime.Long(7)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("items", runtime.Array([]runtime.Variant{runtime.Long(12)})); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("result = obj(items(0), items(0))")); err != nil {
		t.Fatalf("invoke default member with aliased array-element arguments: %v", err)
	}
	if len(host.namedIndices) != 2 {
		t.Fatalf("Host received %d default-member arguments, want 2", len(host.namedIndices))
	}
	first, firstOK := host.namedIndices[0].Reference.(interface{ ArgumentReferenceIdentity() string })
	second, secondOK := host.namedIndices[1].Reference.(interface{ ArgumentReferenceIdentity() string })
	if !firstOK || !secondOK {
		t.Fatalf("array-element references do not expose identity: %#v", host.namedIndices)
	}
	if first.ArgumentReferenceIdentity() == "" || first.ArgumentReferenceIdentity() != second.ArgumentReferenceIdentity() {
		t.Fatalf("same array element produced different reference identities: %q vs %q", first.ArgumentReferenceIdentity(), second.ArgumentReferenceIdentity())
	}
	items, err := ctx.Resolve("items")
	if err != nil { t.Fatal(err) }
	element, err := items.ArrayAt([]int64{0})
	if err != nil { t.Fatal(err) }
	if got, valueErr := element.Int64(); valueErr != nil || got != 14 {
		t.Fatalf("aliased array element after two Host ByRef writes = %v (%v), want 14", element, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


func TestHostDefaultMemberInvocationForwardsClassIndexedPropertyByRefReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceModule := &ast.Module{
		Name: "IndexedByRefPropertySource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType, Body: parseStatementsForContext("Item = stored + index"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("stored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceModule); err != nil { t.Fatalf("register indexed property class: %v", err) }
	source, err := ctx.Evaluate(parseExpressionForContext("New IndexedByRefPropertySource"))
	if err != nil { t.Fatalf("create indexed property object: %v", err) }
	if err := ctx.DeclareVariable("source", source); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("source.Item(2) = 10")); err != nil {
		t.Fatalf("initialize indexed property: %v", err)
	}
	host := &defaultMemberLValueHost{value: runtime.Long(94)}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("result = obj(source.Item(2))")); err != nil {
		t.Fatalf("pass indexed class property ByRef to default member: %v", err)
	}
	if len(host.namedIndices) != 1 || host.namedIndices[0].Reference == nil {
		t.Fatalf("default member did not receive indexed class property reference: %#v", host.namedIndices)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("source.Item(2)"))
	if err != nil { t.Fatalf("read indexed property after ByRef writeback: %v", err) }
	if got, valueErr := value.Int64(); valueErr != nil || got != 15 {
		t.Fatalf("source.Item(2) after Host ByRef writeback = %v (%v), want 15", value, valueErr)
	}
	result, err := ctx.Resolve("result")
	if err != nil { t.Fatal(err) }
	if got, valueErr := result.Int64(); valueErr != nil || got != 94 {
		t.Fatalf("default member result = %v (%v), want 94", result, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


func TestHostDefaultMemberInvocationKeepsClassMethodCallAsValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceModule := &ast.Module{
		Name: "MethodValueArgumentSource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "Calculate",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType, Body: parseStatementsForContext("Calculate = stored + index"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceModule); err != nil { t.Fatalf("register method class: %v", err) }
	source, err := ctx.Evaluate(parseExpressionForContext("New MethodValueArgumentSource"))
	if err != nil { t.Fatalf("create method object: %v", err) }
	if err := ctx.DeclareVariable("source", source); err != nil { t.Fatal(err) }
	host := &defaultMemberLValueHost{value: runtime.Long(95)}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("result = obj(source.Calculate(2))")); err != nil {
		t.Fatalf("pass ordinary class method result to default member: %v", err)
	}
	if len(host.namedIndices) != 1 { t.Fatalf("Host received %d arguments, want 1", len(host.namedIndices)) }
	if host.namedIndices[0].Reference != nil {
		t.Fatal("ordinary Function result was incorrectly exposed as a ByRef storage reference")
	}
	if got, valueErr := host.namedIndices[0].Value.Int64(); valueErr != nil || got != 2 {
		t.Fatalf("ordinary Function argument = %v (%v), want 2", host.namedIndices[0].Value, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


func TestHostDefaultMemberInvocationKeepsReadOnlyClassPropertyAsValue(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceModule := &ast.Module{
		Name: "ReadOnlyIndexedPropertySource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType, Body: parseStatementsForContext("Item = index + 3"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceModule); err != nil { t.Fatalf("register read-only property class: %v", err) }
	source, err := ctx.Evaluate(parseExpressionForContext("New ReadOnlyIndexedPropertySource"))
	if err != nil { t.Fatalf("create read-only property object: %v", err) }
	if err := ctx.DeclareVariable("source", source); err != nil { t.Fatal(err) }
	host := &defaultMemberLValueHost{value: runtime.Long(96)}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("result = obj(source.Item(2))")); err != nil {
		t.Fatalf("pass read-only Property Get result to default member: %v", err)
	}
	if len(host.namedIndices) != 1 { t.Fatalf("Host received %d arguments, want 1", len(host.namedIndices)) }
	if host.namedIndices[0].Reference != nil {
		t.Fatal("read-only Property Get was incorrectly exposed as writable ByRef storage")
	}
	if got, valueErr := host.namedIndices[0].Value.Int64(); valueErr != nil || got != 5 {
		t.Fatalf("read-only Property Get argument = %v (%v), want 5", host.namedIndices[0].Value, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


func TestIndexedPropertyAccessorMismatchPreflightDoesNotEvaluateIndex(t *testing.T) {
	cases := []struct {
		name string
		source string
	}{
		{name: "explicit positional", source: "source.Item(1 / 0) = 10"},
		{name: "explicit named", source: "source.Item(row:=1 / 0) = 10"},
		{name: "With positional", source: "With source\n.Item(1 / 0) = 10\nEnd With"},
		{name: "With named", source: "With source\n.Item(row:=1 / 0) = 10\nEnd With"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			longType := &ast.TypeReference{Name: "Long"}
			sourceModule := &ast.Module{
				Name: "MismatchedIndexedPropertySource",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.ProcedureDeclaration{
						Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
						Parameters: []*ast.Parameter{{Name: "row", Type: longType, Passing: ast.ByVal}},
						ReturnType: longType, Body: parseStatementsForContext("Item = row"),
					},
					&ast.ProcedureDeclaration{
						Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
						Parameters: []*ast.Parameter{
							{Name: "column", Type: longType, Passing: ast.ByVal},
							{Name: "newValue", Type: longType, Passing: ast.ByVal},
						},
						Body: parseStatementsForContext(""),
					},
				},
			}
			if err := ctx.RegisterClassModule(sourceModule); err != nil {
				t.Fatalf("register mismatched indexed property class: %v", err)
			}
			source, err := ctx.Evaluate(parseExpressionForContext("New MismatchedIndexedPropertySource"))
			if err != nil {
				t.Fatalf("create indexed property object: %v", err)
			}
			if err := ctx.DeclareVariable("source", source); err != nil {
				t.Fatal(err)
			}
			// Division by zero proves that neither positional nor named index
			// expressions ran before the accessor-family preflight.
			err = ctx.Execute(parseStatementsForContext(testCase.source))
			if !errors.Is(err, ErrUnsupportedArgument) {
				t.Fatalf("mismatched accessor family error = %v, want ErrUnsupportedArgument before index evaluation", err)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
		})
	}
}

func TestIndexedPropertyValidGetLetAcceptsPositionalAndNamedArguments(t *testing.T) {
	cases := []struct {
		name string
		assignment string
		read string
	}{
		{name: "explicit positional", assignment: "source.Item(2 + 3) = 10", read: "result = source.Item(2 + 3)"},
		{name: "explicit named", assignment: "source.Item(row:=2 + 3) = 10", read: "result = source.Item(row:=2 + 3)"},
		{name: "With positional", assignment: "With source\n.Item(2 + 3) = 10\nEnd With", read: "With source\nresult = .Item(2 + 3)\nEnd With"},
		{name: "With named", assignment: "With source\n.Item(row:=2 + 3) = 10\nEnd With", read: "With source\nresult = .Item(row:=2 + 3)\nEnd With"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			longType := &ast.TypeReference{Name: "Long"}
			sourceModule := &ast.Module{
				Name: "ValidIndexedPropertySource",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.ProcedureDeclaration{
						Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
						Parameters: []*ast.Parameter{{Name: "row", Type: longType, Passing: ast.ByVal}},
						ReturnType: longType, Body: parseStatementsForContext("Item = row"),
					},
					&ast.ProcedureDeclaration{
						Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
						Parameters: []*ast.Parameter{
							{Name: "row", Type: longType, Passing: ast.ByVal},
							{Name: "newValue", Type: longType, Passing: ast.ByVal},
						},
						Body: parseStatementsForContext(""),
					},
				},
			}
			if err := ctx.RegisterClassModule(sourceModule); err != nil {
				t.Fatalf("register valid indexed property class: %v", err)
			}
			source, err := ctx.Evaluate(parseExpressionForContext("New ValidIndexedPropertySource"))
			if err != nil {
				t.Fatalf("create indexed property object: %v", err)
			}
			if err := ctx.DeclareVariable("source", source); err != nil {
				t.Fatal(err)
			}
			if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil {
				t.Fatal(err)
			}
			if err := ctx.Execute(parseStatementsForContext(testCase.assignment)); err != nil {
				t.Fatalf("valid indexed Property Let: %v", err)
			}
			if err := ctx.Execute(parseStatementsForContext(testCase.read)); err != nil {
				t.Fatalf("valid indexed Property Get: %v", err)
			}
			result, err := ctx.Resolve("result")
			if err != nil {
				t.Fatal(err)
			}
			if got, err := result.Int64(); err != nil || got != 5 {
				t.Fatalf("indexed Property Get result = %v (%v), want 5", result, err)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close context: %v", err)
			}
		})
	}
}

type indexedPropertyEvaluationOrderHost struct {
	sequence []int64
	getIndices [][]int64
	putIndices [][]int64
	getOptional []int64
	putOptional []int64
	putValues []int64
	putErr error
	getErr error
}

func (*indexedPropertyEvaluationOrderHost) VBATypeName() string { return "IIndexedPropertyEvaluationOrderHost" }

func (host *indexedPropertyEvaluationOrderHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	switch strings.ToLower(request.MemberName) {
	case "nextindex":
		if request.InvokeKind != runtime.DispatchInvokeMethod || len(request.Arguments) != 1 {
			return runtime.Variant{}, fmt.Errorf("NextIndex expects one marker argument")
		}
		marker, err := request.Arguments[0].Value.Int64()
		if err != nil { return runtime.Variant{}, err }
		host.sequence = append(host.sequence, marker)
		return runtime.Long(int32(marker * 10)), nil
	case "item":
		indices := make([]int64, 0, 2)
		for i := 0; i < len(request.Arguments) && i < 2; i++ {
			value, err := request.Arguments[i].Value.Int64()
			if err != nil { return runtime.Variant{}, err }
			indices = append(indices, value)
		}
		switch request.InvokeKind {
		case runtime.DispatchInvokePropertyGet:
			host.getIndices = append(host.getIndices, indices)
			if len(request.Arguments) > 2 {
				optional, err := dispatchOptionalInt64(request.Arguments[2])
				if err != nil { return runtime.Variant{}, err }
				host.getOptional = append(host.getOptional, optional)
			}
			if host.getErr != nil {
				return runtime.Variant{}, host.getErr
			}
			return runtime.Long(77), nil
		case runtime.DispatchInvokePropertyPut:
			host.putIndices = append(host.putIndices, indices)
			if len(request.Arguments) > 3 {
				optional, err := dispatchOptionalInt64(request.Arguments[2])
				if err != nil { return runtime.Variant{}, err }
				host.putOptional = append(host.putOptional, optional)
			}
			if len(request.Arguments) < 4 { return runtime.Variant{}, fmt.Errorf("Item Put requires indexes and value arguments") }
			value, err := request.Arguments[len(request.Arguments)-1].Value.Int64()
			if err != nil { return runtime.Variant{}, err }
			host.putValues = append(host.putValues, value)
			if host.putErr != nil {
				return runtime.Variant{}, host.putErr
			}
			return runtime.Empty(), nil
		}
	}
	return runtime.Variant{}, fmt.Errorf("unsupported dispatch %s %s", request.MemberName, request.InvokeKind)
}

// dispatchOptionalInt64 reads an omitted Optional argument slot the way an
// adapter must: an omitted slot carries the Missing sentinel in Value and the
// declared default separately in Default.
func dispatchOptionalInt64(argument runtime.DispatchArgument) (int64, error) {
	if argument.Missing || argument.Value.Kind() == runtime.MissingKind || argument.Value.Kind() == runtime.EmptyKind {
		if !argument.HasDefault {
			return 0, fmt.Errorf("omitted argument %q has no declared default", argument.Name)
		}
		return argument.Default.Int64()
	}
	return argument.Value.Int64()
}

func TestIndexedPropertyArgumentExpressionsEvaluateOnceInSourceOrder(t *testing.T) {
	cases := []struct {
		name string
		assignment string
		read string
		wantSequence []int64
		wantPutIndices []int64
		wantGetIndices []int64
	}{
		{
			name: "explicit positional",
			assignment: "host.Item(host.NextIndex(1), host.NextIndex(2)) = 99",
			read: "result = host.Item(host.NextIndex(3), host.NextIndex(4))",
			wantSequence: []int64{1, 2, 3, 4},
			wantPutIndices: []int64{10, 20}, wantGetIndices: []int64{30, 40},
		},
		{
			name: "explicit named reversed source order",
			assignment: "host.Item(column:=host.NextIndex(2), row:=host.NextIndex(1)) = 99",
			read: "result = host.Item(column:=host.NextIndex(4), row:=host.NextIndex(3))",
			wantSequence: []int64{2, 1, 4, 3},
			wantPutIndices: []int64{10, 20}, wantGetIndices: []int64{30, 40},
		},
		{
			name: "With positional",
			assignment: "With host\n.Item(.NextIndex(1), .NextIndex(2)) = 99\nEnd With",
			read: "With host\nresult = .Item(.NextIndex(3), .NextIndex(4))\nEnd With",
			wantSequence: []int64{1, 2, 3, 4},
			wantPutIndices: []int64{10, 20}, wantGetIndices: []int64{30, 40},
		},
		{
			name: "With named reversed source order",
			assignment: "With host\n.Item(column:=.NextIndex(2), row:=.NextIndex(1)) = 99\nEnd With",
			read: "With host\nresult = .Item(column:=.NextIndex(4), row:=.NextIndex(3))\nEnd With",
			wantSequence: []int64{2, 1, 4, 3},
			wantPutIndices: []int64{10, 20}, wantGetIndices: []int64{30, 40},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			host := &indexedPropertyEvaluationOrderHost{}
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			library := &typelib.Library{
				Identity: typelib.Identity{GUID: "{INDEXED-PROPERTY-EVALUATION-ORDER}", Version: "1.0", LCID: "0"},
				Name: "IndexedPropertyEvaluationOrder",
				Types: []typelib.Type{{Name: "IIndexedPropertyEvaluationOrderHost", Kind: typelib.KindDispatch, Members: []typelib.Member{
					{Name: "NextIndex", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{{Name: "marker", Type: "Long", Direction: typelib.DirectionIn}}, ReturnType: "Long"},
					{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, Parameters: []typelib.Parameter{
						{Name: "row", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "column", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "layer", Type: "Long", Direction: typelib.DirectionIn, Optional: true, HasDefault: true, Default: int64(5)},
					}, ReturnType: "Long"},
					{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{
						{Name: "row", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "column", Type: "Long", Direction: typelib.DirectionIn},
						{Name: "layer", Type: "Long", Direction: typelib.DirectionIn, Optional: true, HasDefault: true, Default: int64(5)},
						{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
					}},
				}}},
			}
			for i := range library.Types[0].Members {
				member := &library.Types[0].Members[i]
				symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
				if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register %s: %v", member.Name, err) }
			}
			if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
			if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }
			if err := ctx.Execute(parseStatementsForContext(testCase.assignment)); err != nil {
				t.Fatalf("assign indexed Property Put: %v", err)
			}
			if err := ctx.Execute(parseStatementsForContext(testCase.read)); err != nil {
				t.Fatalf("read indexed Property Get: %v", err)
			}
			if len(host.sequence) != len(testCase.wantSequence) { t.Fatalf("index expression evaluations = %v, want %v", host.sequence, testCase.wantSequence) }
			for i, want := range testCase.wantSequence {
				if host.sequence[i] != want { t.Fatalf("evaluation order = %v, want %v", host.sequence, testCase.wantSequence) }
			}
			if len(host.putIndices) != 1 || !equalInt64Values(host.putIndices[0], testCase.wantPutIndices) {
				t.Fatalf("Property Put index arguments = %v, want %v", host.putIndices, testCase.wantPutIndices)
			}
			if len(host.getIndices) != 1 || !equalInt64Values(host.getIndices[0], testCase.wantGetIndices) {
				t.Fatalf("Property Get index arguments = %v, want %v", host.getIndices, testCase.wantGetIndices)
			}
			if len(host.putValues) != 1 || host.putValues[0] != 99 { t.Fatalf("Property Put values = %v, want [99]", host.putValues) }
			if !equalInt64Values(host.getOptional, []int64{5}) {
				t.Fatalf("omitted optional Get index = %v, want default [5]", host.getOptional)
			}
			if !equalInt64Values(host.putOptional, []int64{5}) {
				t.Fatalf("omitted optional Put index = %v, want default [5]", host.putOptional)
			}
			if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
		})
	}
}

type indexedOptionalMiddleHost struct {
	sequence []int64
	requests []runtime.DispatchRequest
}

func (*indexedOptionalMiddleHost) VBATypeName() string { return "IIndexedOptionalMiddleHost" }

func (host *indexedOptionalMiddleHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	if strings.EqualFold(request.MemberName, "NextIndex") {
		if len(request.Arguments) != 1 { return runtime.Variant{}, fmt.Errorf("NextIndex expects one argument") }
		marker, err := request.Arguments[0].Value.Int64()
		if err != nil { return runtime.Variant{}, err }
		host.sequence = append(host.sequence, marker)
		return runtime.Long(int32(marker * 10)), nil
	}
	if strings.EqualFold(request.MemberName, "Item") {
		host.requests = append(host.requests, request)
		if request.InvokeKind == runtime.DispatchInvokePropertyGet { return runtime.Long(71), nil }
		return runtime.Empty(), nil
	}
	return runtime.Variant{}, fmt.Errorf("unsupported dispatch %s", request.MemberName)
}

func TestIndexedPropertyOptionalMiddleArgumentMapsLaterNamedIndex(t *testing.T) {
	host := &indexedOptionalMiddleHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{INDEXED-OPTIONAL-MIDDLE}", Version: "1.0", LCID: "0"},
		Name: "IndexedOptionalMiddle",
		Types: []typelib.Type{{Name: "IIndexedOptionalMiddleHost", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "NextIndex", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
				Parameters: []typelib.Parameter{{Name: "marker", Type: "Long", Direction: typelib.DirectionIn}}, ReturnType: "Long"},
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet,
				Parameters: []typelib.Parameter{
					{Name: "row", Type: "Long", Direction: typelib.DirectionIn},
					{Name: "layer", Type: "Long", Direction: typelib.DirectionIn, Optional: true, HasDefault: true, Default: int64(17)},
					{Name: "column", Type: "Long", Direction: typelib.DirectionIn},
				}, ReturnType: "Long"},
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
				Parameters: []typelib.Parameter{
					{Name: "row", Type: "Long", Direction: typelib.DirectionIn},
					{Name: "layer", Type: "Long", Direction: typelib.DirectionIn, Optional: true, HasDefault: true, Default: int64(17)},
					{Name: "column", Type: "Long", Direction: typelib.DirectionIn},
					{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
				}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatalf("register %s: %v", member.Name, err) }
	}
	if err := ctx.DeclareVariable("host", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("host.Item(column:=host.NextIndex(2), row:=host.NextIndex(1)) = 99")); err != nil {
		t.Fatalf("indexed Property Put with omitted middle Optional argument: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("result = host.Item(column:=host.NextIndex(4), row:=host.NextIndex(3))")); err != nil {
		t.Fatalf("indexed Property Get with omitted middle Optional argument: %v", err)
	}
	if !equalInt64Values(host.sequence, []int64{2, 1, 4, 3}) {
		t.Fatalf("named index expressions evaluated in order %v, want [2 1 4 3] exactly once", host.sequence)
	}
	if len(host.requests) != 2 { t.Fatalf("Item dispatch count = %d, want Property Put and Get", len(host.requests)) }
	for i, request := range host.requests {
		wantKind := runtime.DispatchInvokePropertyPut
		wantNames := []string{"row", "layer", "column", "rhs"}
		if i == 1 { wantKind = runtime.DispatchInvokePropertyGet; wantNames = []string{"row", "layer", "column"} }
		if request.InvokeKind != wantKind { t.Fatalf("request %d kind = %v, want %v", i, request.InvokeKind, wantKind) }
		if len(request.Arguments) != len(wantNames) { t.Fatalf("request %d arguments = %+v, want %d slots", i, request.Arguments, len(wantNames)) }
		for slot, name := range wantNames {
			if !strings.EqualFold(request.Arguments[slot].Name, name) { t.Fatalf("request %d slot %d name = %q, want %q", i, slot, request.Arguments[slot].Name, name) }
		}
		if !request.Arguments[1].Missing { t.Fatalf("request %d middle Optional slot = %+v, want Missing", i, request.Arguments[1]) }
		if got, err := request.Arguments[1].Default.Int64(); err != nil || got != 17 {
			t.Fatalf("request %d middle Optional default = %v (%v), want 17", i, request.Arguments[1].Default, err)
		}
	}
	for i, want := range []int64{10, 20} {
		if got, err := host.requests[0].Arguments[[]int{0, 2}[i]].Value.Int64(); err != nil || got != want {
			t.Fatalf("Put slot %d = %v (%v), want %d", i, host.requests[0].Arguments[[]int{0, 2}[i]].Value, err, want)
		}
	}
	for i, want := range []int64{30, 40} {
		if got, err := host.requests[1].Arguments[[]int{0, 2}[i]].Value.Int64(); err != nil || got != want {
			t.Fatalf("Get slot %d = %v (%v), want %d", i, host.requests[1].Arguments[[]int{0, 2}[i]].Value, err, want)
		}
	}
	if got, err := host.requests[0].Arguments[3].Value.Int64(); err != nil || got != 99 {
		t.Fatalf("Property Put value = %v (%v), want 99", host.requests[0].Arguments[3].Value, err)
	}
	result, err := ctx.Resolve("result")
	if err != nil { t.Fatal(err) }
	if got, err := result.Int64(); err != nil || got != 71 { t.Fatalf("Property Get result = %v (%v), want 71", result, err) }
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}

func TestHostDefaultMemberForwardsExternalIndexedPropertyByRefWithoutReevaluation(t *testing.T) {
	indexed := &indexedPropertyEvaluationOrderHost{}
	outer := &defaultMemberLValueHost{value: runtime.Long(91)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DEFAULT-MEMBER-EXTERNAL-INDEXED-BYREF}", Version: "1.0", LCID: "0"},
		Name: "DefaultMemberExternalIndexedByRef",
		Types: []typelib.Type{{Name: "IIndexedPropertyEvaluationOrderHost", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "NextIndex", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{{Name: "marker", Type: "Long", Direction: typelib.DirectionIn}}, ReturnType: "Long"},
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, Parameters: []typelib.Parameter{{Name: "row", Type: "Long", Direction: typelib.DirectionIn}, {Name: "column", Type: "Long", Direction: typelib.DirectionIn}}, ReturnType: "Long"},
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{{Name: "row", Type: "Long", Direction: typelib.DirectionIn}, {Name: "column", Type: "Long", Direction: typelib.DirectionIn}, {Name: "rhs", Type: "Long", Direction: typelib.DirectionIn}}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
			t.Fatalf("register %s: %v", member.Name, err)
		}
	}
	if err := ctx.DeclareVariable("indexed", runtime.ObjectValue(indexed)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("outer", runtime.ObjectValue(outer)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("result = outer(indexed.Item(indexed.NextIndex(1), indexed.NextIndex(2)))")); err != nil {
		t.Fatalf("invoke outer default member with external indexed property ByRef argument: %v", err)
	}
	if !equalInt64Values(indexed.sequence, []int64{1, 2}) {
		t.Fatalf("index expressions evaluated %v, want [1 2] exactly once in source order", indexed.sequence)
	}
	if len(indexed.getIndices) != 1 || !equalInt64Values(indexed.getIndices[0], []int64{10, 20}) {
		t.Fatalf("indexed Property Get calls = %v, want one call with [10 20]", indexed.getIndices)
	}
	if len(indexed.putIndices) != 1 || !equalInt64Values(indexed.putIndices[0], []int64{10, 20}) {
		t.Fatalf("indexed Property Put calls = %v, want one call with [10 20]", indexed.putIndices)
	}
	if len(indexed.putValues) != 1 || indexed.putValues[0] != 78 {
		t.Fatalf("indexed Property Put values = %v, want [78] after outer Host increments the ByRef value", indexed.putValues)
	}
	if len(outer.namedIndices) != 1 || outer.namedIndices[0].Reference == nil {
		t.Fatalf("outer default-member arguments = %#v, want one live ByRef reference", outer.namedIndices)
	}
	result, err := ctx.Resolve("result")
	if err != nil { t.Fatal(err) }
	if got, err := result.Int64(); err != nil || got != 91 {
		t.Fatalf("outer default-member result = %v, %v; want 91", got, err)
	}
	// A later ByRef write must surface the indexed Property Put failure.
	// The original indexed location is retained by the argument reference;
	// failure must not trigger a second Get or silently redirect the write.
	putFailure := errors.New("indexed Property Put failed")
	indexed.putErr = putFailure
	err = ctx.Execute(parseStatementsForContext("result = outer(indexed.Item(indexed.NextIndex(1), indexed.NextIndex(2)))"))
	if !errors.Is(err, putFailure) {
		t.Fatalf("nested external indexed ByRef setter error = %v; want %v", err, putFailure)
	}
	if len(indexed.sequence) != 4 || !equalInt64Values(indexed.sequence[2:], []int64{1, 2}) {
		t.Fatalf("index expressions after failed ByRef write = %v; want appended [1 2]", indexed.sequence)
	}
	if len(indexed.getIndices) != 2 || len(indexed.putIndices) != 2 {
		t.Fatalf("Get/Put counts after failed ByRef write = %d/%d; want 2/2", len(indexed.getIndices), len(indexed.putIndices))
	}
	// A Property Get failure occurs before the outer Host receives its
	// argument reference. It must propagate without attempting a Put.
	indexed.putErr = nil
	getFailure := errors.New("indexed Property Get failed")
	indexed.getErr = getFailure
	err = ctx.Execute(parseStatementsForContext("result = outer(indexed.Item(indexed.NextIndex(1), indexed.NextIndex(2)))"))
	if !errors.Is(err, getFailure) {
		t.Fatalf("nested external indexed ByRef getter error = %v; want %v", err, getFailure)
	}
	if len(indexed.getIndices) != 3 || len(indexed.putIndices) != 2 {
		t.Fatalf("Get/Put counts after failed ByRef Get = %d/%d; want 3/2", len(indexed.getIndices), len(indexed.putIndices))
	}
	// The same external indexed Property Put failure must enter the normal
	// VBA Resume Next path when it occurs while forwarding a ByRef argument.
	indexed.getErr = nil
	indexed.putErr = errors.New("indexed Property Put handled by Resume Next")
	if err := ctx.DeclareVariable("capturedError", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("continued", runtime.Long(0)); err != nil { t.Fatal(err) }
	module := &ast.Module{
		Name: "ExternalIndexedByRefResumeNext",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure, Name: "Run",
			Body: parseStatementsForContext("On Error Resume Next\nresult = outer(indexed.Item(indexed.NextIndex(1), indexed.NextIndex(2)))\ncapturedError = Err.Number\ncontinued = 1"),
		}},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register Resume Next module: %v", err) }
	if err := ctx.Execute(parseStatementsForContext("Run")); err != nil {
		t.Fatalf("Resume Next should handle external indexed Property Put failure: %v", err)
	}
	captured, err := ctx.Resolve("capturedError")
	if err != nil { t.Fatal(err) }
	if number, numberErr := captured.Int64(); numberErr != nil || number == 0 {
		t.Fatalf("captured Err.Number = %v (%v), want non-zero", captured, numberErr)
	}
	continued, err := ctx.Resolve("continued")
	if err != nil { t.Fatal(err) }
	if number, numberErr := continued.Int64(); numberErr != nil || number != 1 {
		t.Fatalf("continued = %v (%v), want 1 after Resume Next", continued, numberErr)
	}
	// A failed indexed Property Get must also be handled by Resume Next
	// before the outer default-member Host receives the ByRef argument.
	indexed.putErr = nil
	indexed.getErr = errors.New("indexed Property Get handled by Resume Next")
	if err := ctx.DeclareVariable("capturedGetError", runtime.Long(0)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("continuedGet", runtime.Long(0)); err != nil { t.Fatal(err) }
	getModule := &ast.Module{
		Name: "ExternalIndexedByRefGetResumeNext",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure, Name: "RunGetFailure",
			Body: parseStatementsForContext("On Error Resume Next\nresult = outer(indexed.Item(indexed.NextIndex(1), indexed.NextIndex(2)))\ncapturedGetError = Err.Number\ncontinuedGet = 1"),
		}},
	}
	if err := ctx.RegisterModule(getModule); err != nil { t.Fatalf("register Get Resume Next module: %v", err) }
	getCallsBefore := len(indexed.getIndices)
	putCallsBefore := len(indexed.putIndices)
	if err := ctx.Execute(parseStatementsForContext("RunGetFailure")); err != nil {
		t.Fatalf("Resume Next should handle external indexed Property Get failure: %v", err)
	}
	capturedGet, err := ctx.Resolve("capturedGetError")
	if err != nil { t.Fatal(err) }
	if number, numberErr := capturedGet.Int64(); numberErr != nil || number == 0 {
		t.Fatalf("captured Get Err.Number = %v (%v), want non-zero", capturedGet, numberErr)
	}
	continuedGet, err := ctx.Resolve("continuedGet")
	if err != nil { t.Fatal(err) }
	if number, numberErr := continuedGet.Int64(); numberErr != nil || number != 1 {
		t.Fatalf("continuedGet = %v (%v), want 1 after Resume Next", continuedGet, numberErr)
	}
	if len(indexed.getIndices) != getCallsBefore+1 || len(indexed.putIndices) != putCallsBefore {
		t.Fatalf("Get/Put calls after handled Get failure = %d/%d, want %d/%d", len(indexed.getIndices), len(indexed.putIndices), getCallsBefore+1, putCallsBefore)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context after Host accessor failures: %v", err) }
}

func equalInt64Values(got, want []int64) bool {
	if len(got) != len(want) { return false }
	for i := range want { if got[i] != want[i] { return false } }
	return true
}

func TestValidateIndexedPropertyAccessorSignatures(t *testing.T) {
	makeParameter := func(name, typeName string, passing ast.PassingMode, optional bool) *ast.Parameter {
		return &ast.Parameter{Name: name, Type: &ast.TypeReference{Name: typeName}, Passing: passing, Optional: optional}
	}
	getter := &ast.ProcedureDeclaration{
		Kind: ast.PropertyGetProcedure, Name: "Item", ReturnType: &ast.TypeReference{Name: "Long"},
		Parameters: []*ast.Parameter{makeParameter("row", "Long", ast.ByVal, false)},
	}
	validLet := &ast.ProcedureDeclaration{
		Kind: ast.PropertyLetProcedure, Name: "Item",
		Parameters: []*ast.Parameter{makeParameter("row", "Long", ast.ByVal, false), makeParameter("value", "Long", ast.ByRef, false)},
	}
	if err := validateIndexedPropertyAccessorSignatures("Item", getter, validLet, nil); err != nil {
		t.Fatalf("matching Get/Let signatures rejected: %v", err)
	}
	cases := []struct {
		name string
		index *ast.Parameter
	}{
		{name: "parameter name", index: makeParameter("column", "Long", ast.ByVal, false)},
		{name: "parameter type", index: makeParameter("row", "String", ast.ByVal, false)},
		{name: "passing mode", index: makeParameter("row", "Long", ast.ByRef, false)},
		{name: "optional flag", index: makeParameter("row", "Long", ast.ByVal, true)},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			mismatched := &ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{test.index, makeParameter("value", "Long", ast.ByRef, false)},
			}
			if err := validateIndexedPropertyAccessorSignatures("Item", getter, mismatched, nil); err == nil {
				t.Fatal("mismatched accessor signature was accepted")
			}
		})
	}
	shortSetter := &ast.ProcedureDeclaration{Kind: ast.PropertySetProcedure, Name: "Item", Parameters: []*ast.Parameter{makeParameter("row", "Long", ast.ByVal, false)}}
	if err := validateIndexedPropertyAccessorSignatures("Item", getter, nil, shortSetter); err == nil {
		t.Fatal("Property Set without its trailing value parameter was accepted")
	}
	wrongValueType := &ast.ProcedureDeclaration{Kind: ast.PropertyLetProcedure, Name: "Item", Parameters: []*ast.Parameter{makeParameter("row", "Long", ast.ByVal, false), makeParameter("value", "String", ast.ByRef, false)}}
	if err := validateIndexedPropertyAccessorSignatures("Item", getter, wrongValueType, nil); err == nil {
		t.Fatal("Property Let value type differing from Property Get return type was accepted")
	}
	defaultGetter := &ast.ProcedureDeclaration{Kind: ast.PropertyGetProcedure, Name: "Item", ReturnType: &ast.TypeReference{Name: "Long"}, Parameters: []*ast.Parameter{{Name: "row", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal, Optional: true, Default: &ast.IdentifierExpression{NodeBase: ast.NodeBase{ErlLine: 11}, Name: "defaultRow"}}}}
	matchingDefault := &ast.ProcedureDeclaration{Kind: ast.PropertyLetProcedure, Name: "Item", Parameters: []*ast.Parameter{{Name: "row", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal, Optional: true, Default: &ast.IdentifierExpression{NodeBase: ast.NodeBase{ErlLine: 22}, Name: "defaultRow"}}, makeParameter("value", "Long", ast.ByRef, false)}}
	if err := validateIndexedPropertyAccessorSignatures("Item", defaultGetter, matchingDefault, nil); err != nil {
		t.Fatalf("matching Optional default expressions rejected: %v", err)
	}
	mismatchedDefault := &ast.ProcedureDeclaration{Kind: ast.PropertyLetProcedure, Name: "Item", Parameters: []*ast.Parameter{{Name: "row", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal, Optional: true, Default: &ast.IdentifierExpression{Name: "otherDefault"}}, makeParameter("value", "Long", ast.ByRef, false)}}
	if err := validateIndexedPropertyAccessorSignatures("Item", defaultGetter, mismatchedDefault, nil); err == nil {
		t.Fatal("different Optional default expressions were accepted")
	}
}


type namedDefaultMemberByRefSetterHost struct {
	*defaultMemberLValueHost
}

func (o *namedDefaultMemberByRefSetterHost) LetDefaultWithNamedArguments(arguments []runtime.NamedArgument, value runtime.Variant) error {
	o.letCalls++
	o.namedIndices = append([]runtime.NamedArgument(nil), arguments...)
	for _, argument := range arguments {
		if argument.Reference == nil {
			return fmt.Errorf("named default-member setter argument %q has no ByRef reference", argument.Name)
		}
		current, err := argument.Reference.Read()
		if err != nil {
			return err
		}
		number, err := current.Int64()
		if err != nil {
			return err
		}
		if err := argument.Reference.Write(runtime.Long(int32(number + 10))); err != nil {
			return err
		}
	}
	o.value = value.Clone()
	return nil
}

func TestHostNamedDefaultMemberLetForwardsByRefArgumentReference(t *testing.T) {
	base := &defaultMemberLValueHost{value: runtime.Long(1)}
	host := &namedDefaultMemberByRefSetterHost{defaultMemberLValueHost: base}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(4)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("obj(index:=indexValue) = 99")); err != nil {
		t.Fatalf("assign named default member: %v", err)
	}
	if host.letCalls != 1 {
		t.Fatalf("named default-member Let calls = %d, want 1", host.letCalls)
	}
	if len(host.namedIndices) != 1 || host.namedIndices[0].Name != "index" || host.namedIndices[0].Reference == nil {
		t.Fatalf("named setter arguments = %#v; want index with live ByRef reference", host.namedIndices)
	}
	index, err := ctx.Resolve("indexValue")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := index.Int64(); err != nil || got != 14 {
		t.Fatalf("indexValue after setter ByRef write = %v, %v; want 14", got, err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatal(err)
	}
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil {
		t.Fatal(err)
	}
}


type namedDefaultMemberByRefSetHost struct {
	*defaultMemberLValueHost
}

func (o *namedDefaultMemberByRefSetHost) SetDefaultWithNamedArguments(arguments []runtime.NamedArgument, value runtime.Variant) error {
	o.setCalls++
	o.namedIndices = append([]runtime.NamedArgument(nil), arguments...)
	for _, argument := range arguments {
		if argument.Reference == nil {
			return fmt.Errorf("named default-member Set argument %q has no ByRef reference", argument.Name)
		}
		current, err := argument.Reference.Read()
		if err != nil {
			return err
		}
		number, err := current.Int64()
		if err != nil {
			return err
		}
		if err := argument.Reference.Write(runtime.Long(int32(number + 20))); err != nil {
			return err
		}
	}
	o.value = value.Clone()
	return nil
}

func TestHostNamedDefaultMemberSetForwardsByRefArgumentReference(t *testing.T) {
	base := &defaultMemberLValueHost{value: runtime.Nothing()}
	host := &namedDefaultMemberByRefSetHost{defaultMemberLValueHost: base}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexValue", runtime.Long(6)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set obj(index:=indexValue) = Nothing")); err != nil {
		t.Fatalf("assign named default member with Set: %v", err)
	}
	if host.setCalls != 1 {
		t.Fatalf("named default-member Set calls = %d, want 1", host.setCalls)
	}
	if len(host.namedIndices) != 1 || host.namedIndices[0].Name != "index" || host.namedIndices[0].Reference == nil {
		t.Fatalf("named Set arguments = %#v; want index with live ByRef reference", host.namedIndices)
	}
	index, err := ctx.Resolve("indexValue")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := index.Int64(); err != nil || got != 26 {
		t.Fatalf("indexValue after Set ByRef write = %v, %v; want 26", got, err)
	}
	if host.value.Kind() != runtime.NothingKind {
		t.Fatalf("default member Set value kind = %s, want Nothing", host.value.Kind())
	}
	if err := ctx.Close(); err != nil {
		t.Fatal(err)
	}
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil {
		t.Fatal(err)
	}
}


func TestHostDefaultMemberNamedByRefAliasesShareCallerStorage(t *testing.T) {
	host := &defaultMemberLValueHost{value: runtime.Long(77)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("sharedIndex", runtime.Long(3)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("otherIndex", runtime.Long(3)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("result = obj(column:=sharedIndex, row:=sharedIndex, depth:=otherIndex)")); err != nil {
		t.Fatalf("invoke default member with aliased ByRef arguments: %v", err)
	}
	if len(host.namedIndices) != 3 {
		t.Fatalf("Host received %d named arguments, want 3", len(host.namedIndices))
	}
	for i, name := range []string{"column", "row", "depth"} {
		if host.namedIndices[i].Name != name || host.namedIndices[i].Reference == nil {
			t.Fatalf("argument %d = %#v; want %s with ByRef reference", i, host.namedIndices[i], name)
		}
	}
	firstIdentity, ok := host.namedIndices[0].Reference.(interface{ ArgumentReferenceIdentity() string })
	if !ok || firstIdentity.ArgumentReferenceIdentity() == "" {
		t.Fatal("first aliased argument does not expose a stable storage identity")
	}
	secondIdentity, ok := host.namedIndices[1].Reference.(interface{ ArgumentReferenceIdentity() string })
	if !ok || secondIdentity.ArgumentReferenceIdentity() != firstIdentity.ArgumentReferenceIdentity() {
		t.Fatal("two references to sharedIndex do not expose the same storage identity")
	}
	thirdIdentity, ok := host.namedIndices[2].Reference.(interface{ ArgumentReferenceIdentity() string })
	if !ok || thirdIdentity.ArgumentReferenceIdentity() == firstIdentity.ArgumentReferenceIdentity() {
		t.Fatal("reference to otherIndex unexpectedly aliases sharedIndex")
	}
	shared, err := ctx.Resolve("sharedIndex")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := shared.Int64(); err != nil || got != 5 {
		t.Fatalf("aliased caller variable after two Host writes = %v, %v; want 5", got, err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatal(err)
	}
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil {
		t.Fatal(err)
	}
}


func TestExternalIndexedPropertyReferenceIdentityTracksReceiverAndIndices(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	firstHost := &indexedPropertyEvaluationOrderHost{}
	secondHost := &indexedPropertyEvaluationOrderHost{}
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-INDEXED-REFERENCE-IDENTITY}", Version: "1.0", LCID: "0"},
		Name: "ExternalIndexedReferenceIdentity",
		Types: []typelib.Type{{
			Name: "IIndexedPropertyEvaluationOrderHost",
			Kind: typelib.KindDispatch,
			Members: []typelib.Member{
				{Name: "NextIndex", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
					Parameters: []typelib.Parameter{{Name: "marker", Type: "Long", Direction: typelib.DirectionIn}}, ReturnType: "Long"},
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet,
					Parameters: []typelib.Parameter{{Name: "row", Type: "Long", Direction: typelib.DirectionIn}, {Name: "column", Type: "Long", Direction: typelib.DirectionIn}}, ReturnType: "Long"},
				{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut,
					Parameters: []typelib.Parameter{{Name: "row", Type: "Long", Direction: typelib.DirectionIn}, {Name: "column", Type: "Long", Direction: typelib.DirectionIn}, {Name: "rhs", Type: "Long", Direction: typelib.DirectionIn}}},
			},
		}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{
			Name: member.Name, Kind: semantic.ExternalMemberSymbol,
			ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member,
		}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
			t.Fatalf("register %s: %v", member.Name, err)
		}
	}
	if err := ctx.DeclareVariable("indexed", runtime.ObjectValue(firstHost)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("indexedOther", runtime.ObjectValue(secondHost)); err != nil {
		t.Fatal(err)
	}

	resolve := func(expression string) *variable {
		t.Helper()
		cell, err := ctx.resolveLValue(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("resolve %s: %v", expression, err)
		}
		if cell.referenceIdentity == nil {
			t.Fatalf("resolve %s returned no stable external property identity", expression)
		}
		return cell
	}
	first := resolve("indexed.Item(indexed.NextIndex(1), indexed.NextIndex(2))")
	sameLocation := resolve("indexed.Item(indexed.NextIndex(1), indexed.NextIndex(2))")
	differentIndices := resolve("indexed.Item(indexed.NextIndex(1), indexed.NextIndex(3))")
	differentReceiver := resolve("indexedOther.Item(indexedOther.NextIndex(1), indexedOther.NextIndex(2))")

	if first.referenceIdentity != sameLocation.referenceIdentity {
		t.Fatal("independent proxies for the same receiver and evaluated indices must share reference identity")
	}
	if first.referenceIdentity == differentIndices.referenceIdentity {
		t.Fatal("proxies with different evaluated indices must not share reference identity")
	}
	if first.referenceIdentity == differentReceiver.referenceIdentity {
		t.Fatal("proxies for different Host receivers must not share reference identity")
	}
	if !equalInt64Values(firstHost.sequence, []int64{1, 2, 1, 2, 1, 3}) {
		t.Fatalf("first Host index evaluation order = %v; want [1 2 1 2 1 3]", firstHost.sequence)
	}
	if !equalInt64Values(secondHost.sequence, []int64{1, 2}) {
		t.Fatalf("second Host index evaluation order = %v; want [1 2]", secondHost.sequence)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func TestRegisteredExternalIndexedPropertySetPreservesOptionalMiddleAndNamedIndices(t *testing.T) {
	host := &propertyDispatchHost{}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	symbol := propertySymbol(typelib.InvokePropertyPutRef,
		typelib.Parameter{Name: "row", Type: "Long", Direction: typelib.DirectionIn},
		typelib.Parameter{Name: "layer", Type: "Long", Direction: typelib.DirectionIn, Optional: true, HasDefault: true, Default: int64(17)},
		typelib.Parameter{Name: "column", Type: "Long", Direction: typelib.DirectionIn},
		typelib.Parameter{Name: "rhs", Type: "Object", Direction: typelib.DirectionIn},
	)
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	assignedObject := &testHostObject{}
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(assignedObject)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("Set obj.Item(column:=40, row:=10) = child")); err != nil {
		t.Fatalf("execute indexed external Property Set with omitted middle Optional: %v", err)
	}
	if len(host.requests) != 1 { t.Fatalf("got %d dispatch requests, want 1", len(host.requests)) }
	request := host.requests[0]
	if request.InvokeKind != runtime.DispatchInvokePropertyPutRef || request.MemberName != "Item" {
		t.Fatalf("dispatch = %+v, want Item PropertyPutRef", request)
	}
	if len(request.Arguments) != 4 { t.Fatalf("dispatch slots = %d, want 4: %+v", len(request.Arguments), request.Arguments) }
	for i, name := range []string{"row", "layer", "column", "rhs"} {
		if request.Arguments[i].Name != name { t.Errorf("slot %d name = %q, want %q", i, request.Arguments[i].Name, name) }
	}
	if got, err := request.Arguments[0].Value.Int64(); err != nil || got != 10 {
		t.Errorf("row slot = %v (%v), want 10", request.Arguments[0].Value, err)
	}
	middle := request.Arguments[1]
	if !middle.Missing || middle.Value.Kind() != runtime.MissingKind || !middle.Optional || !middle.HasDefault {
		t.Fatalf("middle Optional slot = %+v, want Missing with default metadata", middle)
	}
	if got, err := middle.Default.Int64(); err != nil || got != 17 {
		t.Fatalf("middle Optional default = %v (%v), want 17", middle.Default, err)
	}
	if got, err := request.Arguments[2].Value.Int64(); err != nil || got != 40 {
		t.Errorf("column slot = %v (%v), want 40", request.Arguments[2].Value, err)
	}
	valueSlot := request.Arguments[3]
	if !valueSlot.IsPropertyValue || valueSlot.Missing {
		t.Fatalf("rhs slot = %+v, want DISPID_PROPERTYPUT value", valueSlot)
	}
	gotObject, err := valueSlot.Value.Object()
	if err != nil { t.Fatalf("read rhs object: %v", err) }
	if gotObject != assignedObject { t.Fatalf("rhs object identity = %p, want %p", gotObject, assignedObject) }
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}

type countingNestedMemberHost struct {
	members map[string]runtime.Variant
	reads   map[string]int
}

func (host *countingNestedMemberHost) ReadMember(name string) (runtime.Variant, error) {
	if host.reads == nil { host.reads = make(map[string]int) }
	key := strings.ToLower(name)
	host.reads[key]++
	value, ok := host.members[key]
	if !ok { return runtime.Variant{}, fmt.Errorf("unknown nested member %s", name) }
	return value.Clone(), nil
}

func (host *countingNestedMemberHost) LetMember(name string, value runtime.Variant) error {
	if host.members == nil { host.members = make(map[string]runtime.Variant) }
	host.members[strings.ToLower(name)] = value.Clone()
	return nil
}

func (host *countingNestedMemberHost) SetMember(name string, value runtime.Variant) error {
	if value.Kind() != runtime.ObjectKind && value.Kind() != runtime.NothingKind {
		return fmt.Errorf("Set requires object reference")
	}
	return host.LetMember(name, value)
}

func TestRegisteredExternalPropertySetEvaluatesNestedReceiverGettersExactlyOnce(t *testing.T) {
	dispatchHost := &propertyDispatchHost{}
	middle := &countingNestedMemberHost{members: map[string]runtime.Variant{
		"child": runtime.ObjectValue(dispatchHost),
	}}
	root := &countingNestedMemberHost{members: map[string]runtime.Variant{
		"child": runtime.ObjectValue(middle),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	symbol := propertySymbol(typelib.InvokePropertyPutRef,
		typelib.Parameter{Name: "rhs", Type: "Object", Direction: typelib.DirectionIn},
	)
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("root", runtime.ObjectValue(root)); err != nil { t.Fatal(err) }
	assigned := &testHostObject{}
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(assigned)); err != nil { t.Fatal(err) }

	if err := ctx.Execute(parseStatementsForContext("Set root.Child.Child.Item = child")); err != nil {
		t.Fatalf("execute nested receiver Property Set: %v", err)
	}
	if root.reads["child"] != 1 || middle.reads["child"] != 1 {
		t.Fatalf("nested receiver getters evaluated more than once: root=%d middle=%d", root.reads["child"], middle.reads["child"])
	}
	if len(dispatchHost.requests) != 1 || dispatchHost.requests[0].InvokeKind != runtime.DispatchInvokePropertyPutRef {
		t.Fatalf("nested PropertyPutRef dispatches = %+v, want exactly one PropertyPutRef", dispatchHost.requests)
	}
	if !dispatchHost.requests[0].Arguments[0].IsPropertyValue {
		t.Fatalf("nested PropertyPutRef value slot missing property-value marker: %+v", dispatchHost.requests[0].Arguments[0])
	}
	got, err := dispatchHost.requests[0].Arguments[0].Value.Object()
	if err != nil { t.Fatalf("read assigned object: %v", err) }
	if got != assigned { t.Fatalf("assigned object identity = %p, want %p", got, assigned) }
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}


// A failure in an intermediate nested receiver getter must stop l-value
// resolution before the external PropertyPutRef is dispatched. The already
// evaluated receiver prefix must not be re-read while propagating the error.
func TestRegisteredExternalPropertySetStopsAfterNestedReceiverGetterFailure(t *testing.T) {
	dispatchHost := &propertyDispatchHost{}
	middle := &countingNestedMemberHost{members: map[string]runtime.Variant{}}
	root := &countingNestedMemberHost{members: map[string]runtime.Variant{
		"child": runtime.ObjectValue(middle),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	symbol := propertySymbol(typelib.InvokePropertyPutRef,
		typelib.Parameter{Name: "rhs", Type: "Object", Direction: typelib.DirectionIn},
	)
	if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("root", runtime.ObjectValue(root)); err != nil {
		t.Fatal(err)
	}
	assigned := &testHostObject{}
	if err := ctx.DeclareVariable("child", runtime.ObjectValue(assigned)); err != nil {
		t.Fatal(err)
	}

	err := ctx.Execute(parseStatementsForContext("Set root.Child.Child.Item = child"))
	if err == nil || !strings.Contains(err.Error(), "unknown nested member child") {
		t.Fatalf("nested receiver getter error = %v, want unknown nested member child", err)
	}
	if root.reads["child"] != 1 || middle.reads["child"] != 1 {
		t.Fatalf("nested receiver reads = root:%d middle:%d, want exactly one each",
			root.reads["child"], middle.reads["child"])
	}
	if len(dispatchHost.requests) != 0 {
		t.Fatalf("external dispatch occurred after receiver resolution failed: %+v", dispatchHost.requests)
	}
	if closeErr := ctx.Close(); closeErr != nil {
		t.Fatalf("close context: %v", closeErr)
	}
}


// A nested Host member receiver must be resolved once when an external
// indexed Property Get is captured as a ByRef argument for a default member.
// The later Host write-back must target the same indexed property location.
func TestHostDefaultMemberForwardsNestedExternalIndexedPropertyByRefWithoutReceiverReevaluation(t *testing.T) {
	indexed := &indexedPropertyEvaluationOrderHost{}
	root := &countingNestedMemberHost{members: map[string]runtime.Variant{
		"child": runtime.ObjectValue(indexed),
	}}
	outer := &defaultMemberLValueHost{value: runtime.Long(91)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{DEFAULT-MEMBER-NESTED-EXTERNAL-INDEXED-BYREF}", Version: "1.0", LCID: "0"},
		Name: "DefaultMemberNestedExternalIndexedByRef",
		Types: []typelib.Type{{Name: "IIndexedPropertyEvaluationOrderHost", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "NextIndex", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{{Name: "marker", Type: "Long", Direction: typelib.DirectionIn}}, ReturnType: "Long"},
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, Parameters: []typelib.Parameter{{Name: "row", Type: "Long", Direction: typelib.DirectionIn}, {Name: "column", Type: "Long", Direction: typelib.DirectionIn}}, ReturnType: "Long"},
			{Name: "Item", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{{Name: "row", Type: "Long", Direction: typelib.DirectionIn}, {Name: "column", Type: "Long", Direction: typelib.DirectionIn}, {Name: "rhs", Type: "Long", Direction: typelib.DirectionIn}}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
			t.Fatalf("register %s: %v", member.Name, err)
		}
	}
	for name, value := range map[string]runtime.Variant{
		"root": runtime.ObjectValue(root),
		"outer": runtime.ObjectValue(outer),
		"result": runtime.Empty(),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("result = outer(root.Child.Item(root.Child.NextIndex(1), root.Child.NextIndex(2)))")); err != nil {
		t.Fatalf("forward nested external indexed Property ByRef argument: %v", err)
	}
	if root.reads["child"] != 3 {
		t.Fatalf("nested Child getter reads = %d, want 3 (one per explicit receiver occurrence)", root.reads["child"])
	}
	if !equalInt64Values(indexed.sequence, []int64{1, 2}) {
		t.Fatalf("nested index evaluation sequence = %v, want [1 2]", indexed.sequence)
	}
	if len(indexed.getIndices) != 1 || !equalInt64Values(indexed.getIndices[0], []int64{10, 20}) {
		t.Fatalf("nested indexed Property Get calls = %v, want one call with [10 20]", indexed.getIndices)
	}
	if len(indexed.putIndices) != 1 || !equalInt64Values(indexed.putIndices[0], []int64{10, 20}) {
		t.Fatalf("nested indexed Property Put calls = %v, want one call with [10 20]", indexed.putIndices)
	}
	if len(indexed.putValues) != 1 || indexed.putValues[0] != 78 {
		t.Fatalf("nested indexed Property Put values = %v, want [78]", indexed.putValues)
	}
	if len(outer.namedIndices) != 1 || outer.namedIndices[0].Reference == nil {
		t.Fatalf("outer default-member arguments = %#v, want one live ByRef reference", outer.namedIndices)
	}
	result, err := ctx.Resolve("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := result.Int64(); valueErr != nil || got != 91 {
		t.Fatalf("outer default-member result = %v (%v), want 91", result, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


// Reconstructing the same external indexed-property l-value through a
// nested Host receiver must preserve storage identity across ByRef aliases.
func TestNestedHostReceiverExternalIndexedPropertyByRefAliasesShareStorage(t *testing.T) {
	indexed := &multiNamedIndexedByRefHost{value: runtime.Long(10)}
	root := &countingNestedMemberHost{members: map[string]runtime.Variant{
		"child": runtime.ObjectValue(indexed),
	}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{NESTED-HOST-RECEIVER-INDEXED-BYREF-ALIASES}", Version: "1.0", LCID: "0"},
		Name: "NestedHostReceiverIndexedByRefAliases",
		Types: []typelib.Type{{Name: "IMultiNamedIndexedByRefHost", Kind: typelib.KindDispatch, Members: []typelib.Member{
			{Name: "Cell", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet, Parameters: []typelib.Parameter{
				{Name: "row", Type: "Long", Direction: typelib.DirectionIn},
				{Name: "column", Type: "Long", Direction: typelib.DirectionIn},
			}},
			{Name: "Cell", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPut, Parameters: []typelib.Parameter{
				{Name: "row", Type: "Long", Direction: typelib.DirectionIn},
				{Name: "column", Type: "Long", Direction: typelib.DirectionIn},
				{Name: "rhs", Type: "Long", Direction: typelib.DirectionIn},
			}},
			{Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod, Parameters: []typelib.Parameter{
				{Name: "first", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
				{Name: "second", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true},
			}},
		}}},
	}
	for i := range library.Types[0].Members {
		member := &library.Types[0].Members[i]
		symbol := &semantic.Symbol{Name: member.Name, Kind: semantic.ExternalMemberSymbol, ExternalLibrary: library, ExternalType: &library.Types[0], ExternalMember: member}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
			t.Fatalf("register %s: %v", member.Name, err)
		}
	}
	if err := ctx.DeclareVariable("root", runtime.ObjectValue(root)); err != nil { t.Fatal(err) }

	_, err := ctx.Evaluate(parseExpressionForContext("root.Child.Mutate(root.Child.Cell(column:=3, row:=2), root.Child.Cell(row:=2, column:=3))"))
	if err != nil {
		t.Fatalf("invoke nested external indexed-property ByRef aliases: %v", err)
	}
	if root.reads["child"] != 3 {
		t.Fatalf("nested Child getter reads = %d, want 3 (one for each explicit receiver occurrence)", root.reads["child"])
	}
	if !indexed.sharedIdentity {
		t.Fatal("same nested external indexed property with reordered named arguments did not share ByRef identity")
	}
	if indexed.gets != 2 || indexed.puts != 2 || indexed.mutations != 1 {
		t.Fatalf("nested Host dispatch counts get=%d put=%d mutate=%d, want 2/2/1", indexed.gets, indexed.puts, indexed.mutations)
	}
	if got, valueErr := indexed.value.Int64(); valueErr != nil || got != 42 {
		t.Fatalf("nested indexed property value = %v (%v), want 42", indexed.value, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
}


type objectByRefDefaultMemberHost struct {
	*defaultMemberLValueHost
	replacement runtime.Object
}

func (host *objectByRefDefaultMemberHost) InvokeDefaultWithArgumentReferences(arguments []runtime.NamedArgument) (runtime.Variant, error) {
	host.getCalls++
	host.namedIndices = append([]runtime.NamedArgument(nil), arguments...)
	for _, argument := range arguments {
		if argument.Reference == nil {
			continue
		}
		if err := argument.Reference.Write(runtime.ObjectValue(host.replacement)); err != nil {
			return runtime.Variant{}, err
		}
	}
	return host.value.Clone(), nil
}

func TestHostDefaultMemberInvocationForwardsClassIndexedPropertySetByRefReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	objectType := &ast.TypeReference{Name: "Object"}
	sourceModule := &ast.Module{
		Name: "IndexedByRefObjectPropertySource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "stored", Type: objectType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: objectType, Body: parseStatementsForContext("Set Item = stored"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertySetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("Set stored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceModule); err != nil {
		t.Fatalf("register indexed object property class: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New IndexedByRefObjectPropertySource"))
	if err != nil {
		t.Fatalf("create indexed object property: %v", err)
	}
	if err := ctx.DeclareVariable("source", source); err != nil {
		t.Fatal(err)
	}
	initial := &testHostObject{}
	if err := ctx.DeclareVariable("initial", runtime.ObjectValue(initial)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set source.Item(2) = initial")); err != nil {
		t.Fatalf("initialize indexed object Property Set: %v", err)
	}

	replacement := &testHostObject{}
	host := &objectByRefDefaultMemberHost{
		defaultMemberLValueHost: &defaultMemberLValueHost{value: runtime.Long(95)},
		replacement: replacement,
	}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("result = obj(source.Item(2))")); err != nil {
		t.Fatalf("pass indexed class Property Set target ByRef: %v", err)
	}
	if len(host.namedIndices) != 1 || host.namedIndices[0].Reference == nil {
		t.Fatalf("default member did not receive indexed Property Set reference: %#v", host.namedIndices)
	}

	got, err := ctx.Evaluate(parseExpressionForContext("source.Item(2)"))
	if err != nil {
		t.Fatalf("read indexed object property after ByRef Set: %v", err)
	}
	gotObject, err := got.Object()
	if err != nil {
		t.Fatalf("read object stored by indexed Property Set: %v", err)
	}
	if gotObject != replacement {
		t.Fatalf("indexed Property Set object = %p, want replacement %p", gotObject, replacement)
	}
	result, err := ctx.Resolve("result")
	if err != nil {
		t.Fatal(err)
	}
	if number, err := result.Int64(); err != nil || number != 95 {
		t.Fatalf("default invocation result = %v (%v), want 95", result, err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil {
		t.Fatalf("close Host result: %v", err)
	}
}


// A failed intermediate getter in a nested indexed ByRef argument must
// abort argument binding before the Host default member is invoked.
func TestHostDefaultMemberNestedByRefGetterFailureStopsInvocation(t *testing.T) {
	middle := &countingNestedMemberHost{members: map[string]runtime.Variant{}}
	root := &countingNestedMemberHost{members: map[string]runtime.Variant{
		"child": runtime.ObjectValue(middle),
	}}
	host := &defaultMemberLValueHost{value: runtime.Long(17)}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("root", runtime.ObjectValue(root)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }

	err := ctx.Execute(parseStatementsForContext("result = obj(root.Child.Missing.Item(2))"))
	if err == nil || !strings.Contains(err.Error(), "unknown nested member Missing") {
		t.Fatalf("nested ByRef getter error = %v, want unknown nested member Missing", err)
	}
	if root.reads["child"] != 1 || middle.reads["missing"] != 1 {
		t.Fatalf("nested getter reads = root.Child:%d middle.Missing:%d, want one each", root.reads["child"], middle.reads["missing"])
	}
	if host.getCalls != 0 || len(host.namedIndices) != 0 {
		t.Fatalf("Host default member invoked after argument getter failure: calls=%d args=%#v", host.getCalls, host.namedIndices)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatal(err) }
}

func TestHostDefaultMemberInvocationPreservesAliasedClassIndexedPropertyReferences(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	sourceModule := &ast.Module{
		Name: "AliasedIndexedByRefPropertySource",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "stored", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType, Body: parseStatementsForContext("Item = stored + index"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "newValue", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("stored = newValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(sourceModule); err != nil {
		t.Fatalf("register indexed property class: %v", err)
	}
	source, err := ctx.Evaluate(parseExpressionForContext("New AliasedIndexedByRefPropertySource"))
	if err != nil {
		t.Fatalf("create indexed property object: %v", err)
	}
	sourceObject, err := source.Object()
	if err != nil { t.Fatalf("get indexed property object: %v", err) }
	root := &countingNestedMemberHost{members: map[string]runtime.Variant{"child": runtime.ObjectValue(sourceObject)}}
	if err := ctx.DeclareVariable("root", runtime.ObjectValue(root)); err != nil { t.Fatal(err) }
	if err := ctx.Execute(parseStatementsForContext("root.Child.Item(2) = 10")); err != nil {
		t.Fatalf("initialize nested indexed property: %v", err)
	}

	host := &defaultMemberLValueHost{value: runtime.Long(96)}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("result = obj(root.Child.Item(2), root.Child.Item(2), root.Child.Item(3))")); err != nil {
		t.Fatalf("pass nested aliased indexed property references to default member: %v", err)
	}
	if root.reads["child"] != 4 {
		t.Fatalf("nested receiver getter reads before final verification = %d, want 4 (initialization plus three arguments)", root.reads["child"])
	}
	if len(host.namedIndices) != 3 {
		t.Fatalf("Host received %d arguments, want 3", len(host.namedIndices))
	}
	first, firstOK := host.namedIndices[0].Reference.(interface{ ArgumentReferenceIdentity() string })
	second, secondOK := host.namedIndices[1].Reference.(interface{ ArgumentReferenceIdentity() string })
	if !firstOK || !secondOK {
		t.Fatalf("indexed property references do not expose identity: %#v", host.namedIndices)
	}
	if first.ArgumentReferenceIdentity() == "" || first.ArgumentReferenceIdentity() != second.ArgumentReferenceIdentity() {
		t.Fatalf("same indexed property produced different reference identities: %q vs %q", first.ArgumentReferenceIdentity(), second.ArgumentReferenceIdentity())
	}
	third, thirdOK := host.namedIndices[2].Reference.(interface{ ArgumentReferenceIdentity() string })
	if !thirdOK {
		t.Fatalf("third indexed property reference does not expose identity: %#v", host.namedIndices[2])
	}
	if third.ArgumentReferenceIdentity() == "" || third.ArgumentReferenceIdentity() == first.ArgumentReferenceIdentity() {
		t.Fatalf("different index unexpectedly aliases the first property: %q", third.ArgumentReferenceIdentity())
	}

	value, err := ctx.Evaluate(parseExpressionForContext("root.Child.Item(2)"))
	if err != nil {
		t.Fatalf("read nested indexed property after aliased ByRef writes: %v", err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 22 {
		t.Fatalf("root.Child.Item(2) after aliased and distinct-index Host writes = %v (%v), want 22", value, valueErr)
	}
	if root.reads["child"] != 5 {
		t.Fatalf("total nested receiver getter reads = %d, want 5 including final verification", root.reads["child"])
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil {
		t.Fatalf("close Host result: %v", err)
	}
}


// A UDT array element used as a member receiver must remain a live ByRef
// location when passed to a Host default member, rather than becoming a
// detached value snapshot.
func TestHostDefaultMemberByRefFromUDTArrayElementReceiver(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "DefaultMemberUDTArrayElementReceiver",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{
				{Name: "Value", Type: longType},
			}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records",
				Type: &ast.TypeReference{Name: "Record"},
				IsArray: true,
				Dimensions: []*ast.ArrayBound{{
					Lower: parseExpressionForContext("0"),
					Upper: parseExpressionForContext("0"),
				}},
			}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	host := &defaultMemberLValueHost{value: runtime.Long(12)}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil {
		t.Fatal(err)
	}
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext("records(0).Value = 7")); err != nil {
		t.Fatalf("initialize UDT array element: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("result = obj(records(0).Value)")); err != nil {
		t.Fatalf("invoke Host default member with UDT array element field: %v", err)
	}
	if len(host.namedIndices) != 1 || host.namedIndices[0].Reference == nil {
		t.Fatalf("Host did not receive a live ByRef reference: %#v", host.namedIndices)
	}
	array, err := ctx.Evaluate(parseExpressionForContext("records"))
	if err != nil {
		t.Fatal(err)
	}
	element, err := array.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	value, err := element.Field("Value")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := value.Int64(); valueErr != nil || got != 8 {
		t.Fatalf("records(0).Value = %v (%v), want 8 after Host ByRef mutation", value, valueErr)
	}
	result, err := ctx.Resolve("result")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := result.Int64(); valueErr != nil || got != 12 {
		t.Fatalf("Host default-member result = %v (%v), want 12", result, valueErr)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil {
		t.Fatalf("close Host result: %v", err)
	}
}


// The indexed call form records(0).Items(0) is parsed as a CallExpression
// whose callee is a member expression. Its receiver is itself an array
// element, so default-member argument binding must retain the full l-value.
func TestHostDefaultMemberByRefFromNestedUDTArrayFieldElement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "DefaultMemberNestedUDTArrayFieldElement",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{{
				Name: "Items", Type: longType, IsArray: true,
				Dimensions: []*ast.ArrayBound{{}},
			}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: &ast.TypeReference{Name: "Record"}, IsArray: true,
				Dimensions: []*ast.ArrayBound{{}},
			}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	host := &defaultMemberLValueHost{value: runtime.Long(12)}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim records(0 To 0)\nReDim records(0).Items(0 To 0)\nrecords(0).Items(0) = 7")); err != nil {
		t.Fatalf("initialize nested UDT array field: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("obj(records(0).Items(0))")); err != nil {
		t.Fatalf("invoke default member with nested UDT array element: %v", err)
	}
	if len(host.namedIndices) != 1 || host.namedIndices[0].Reference == nil {
		t.Fatalf("Host did not receive nested array element ByRef: %#v", host.namedIndices)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("records(0).Items(0)"))
	if err != nil { t.Fatalf("read nested array element: %v", err) }
	if got, valueErr := value.Int64(); valueErr != nil || got != 8 {
		t.Fatalf("records(0).Items(0) = %v (%v), want 8", value, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


// Multidimensional parent and nested arrays must preserve their declared
// non-zero/negative bounds while forwarding the final element as Host ByRef.
func TestHostDefaultMemberByRefFromMultidimensionalNestedUDTArrayField(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "DefaultMemberMultidimensionalNestedUDTArrayField",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{{
				Name: "Items", Type: longType, IsArray: true,
				Dimensions: []*ast.ArrayBound{{}},
			}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: &ast.TypeReference{Name: "Record"}, IsArray: true,
				Dimensions: []*ast.ArrayBound{{}, {}},
			}}},
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	host := &defaultMemberLValueHost{value: runtime.Long(12)}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim records(1 To 2, -1 To 0)\n"+
			"ReDim records(2, 0).Items(-2 To -1)\n"+
			"records(2, 0).Items(-2) = 7")); err != nil {
		t.Fatalf("initialize multidimensional nested arrays: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("obj(records(2, 0).Items(-2))")); err != nil {
		t.Fatalf("invoke default member with multidimensional nested element: %v", err)
	}
	if len(host.namedIndices) != 1 || host.namedIndices[0].Reference == nil {
		t.Fatalf("Host did not receive multidimensional nested ByRef: %#v", host.namedIndices)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("records(2, 0).Items(-2)"))
	if err != nil { t.Fatalf("read multidimensional nested element: %v", err) }
	if got, valueErr := value.Int64(); valueErr != nil || got != 8 {
		t.Fatalf("records(2, 0).Items(-2) = %v (%v), want 8", value, valueErr)
	}
	array, err := ctx.Evaluate(parseExpressionForContext("records"))
	if err != nil { t.Fatal(err) }
	bounds, err := array.ArrayBounds()
	if err != nil { t.Fatal(err) }
	if len(bounds) != 2 || bounds[0].Lower != 1 || bounds[0].Upper != 2 || bounds[1].Lower != -1 || bounds[1].Upper != 0 {
		t.Fatalf("parent array bounds = %#v, want [1..2, -1..0]", bounds)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


// A captured Host ByRef reference to a nested dynamic-array field must
// follow the field's storage when a later argument Erases and rebuilds it.
func TestHostDefaultMemberByRefRefreshesAfterLaterArgumentReplacesNestedArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "DefaultMemberNestedArrayReplacementRefresh",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{{
				Name: "Items", Type: longType, IsArray: true,
				Dimensions: []*ast.ArrayBound{{}},
			}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "records", Type: &ast.TypeReference{Name: "Record"}, IsArray: true,
				Dimensions: []*ast.ArrayBound{{}},
			}}},
			procedure("EraseAndRebuildNestedField", ast.FunctionProcedure, []*ast.Parameter{{
				Name: "values", Type: longType, Passing: ast.ByRef, IsArray: true,
				Dimensions: []*ast.ArrayBound{{}},
			}}, longType,
				"Erase values\nReDim values(0 To 1)\nvalues(0) = 40\nEraseAndRebuildNestedField = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	host := &defaultMemberLValueHost{value: runtime.Long(12)}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("result", runtime.Empty()); err != nil { t.Fatal(err) }
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim records(0 To 0)\nReDim records(0).Items(0 To 0)\nrecords(0).Items(0) = 7")); err != nil {
		t.Fatalf("initialize nested array field: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"result = obj(records(0).Items(0), EraseAndRebuildNestedField(records(0).Items))")); err != nil {
		t.Fatalf("invoke Host default member after nested array replacement: %v", err)
	}
	if len(host.namedIndices) != 2 || host.namedIndices[0].Reference == nil {
		t.Fatalf("Host did not receive expected references: %#v", host.namedIndices)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("records(0).Items(0)"))
	if err != nil { t.Fatalf("read rebuilt nested array element: %v", err) }
	if got, valueErr := value.Int64(); valueErr != nil || got != 41 {
		t.Fatalf("rebuilt records(0).Items(0) = %v (%v), want 41 after captured ByRef write", value, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


// A ByRef field reference captured before a later argument replaces the
// containing UDT array element must resolve against the replacement element.
func TestHostDefaultMemberByRefRefreshesAfterParentUDTArrayElementReplacement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	udtType := &ast.TypeReference{Name: "Record"}
	module := &ast.Module{
		Name: "DefaultMemberParentUDTReplacementRefresh",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.UserTypeDeclaration{Name: "Record", Fields: []*ast.VariableDeclarator{{Name: "Value", Type: longType}}},
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "records", Type: udtType, IsArray: true, Dimensions: []*ast.ArrayBound{{}}},
				{Name: "replacement", Type: udtType},
			}},
			procedure("ReplaceRecordAndReturn", ast.FunctionProcedure, []*ast.Parameter{{
				Name: "target", Type: udtType, Passing: ast.ByRef,
			}}, longType, "target = replacement\nReplaceRecordAndReturn = 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil { t.Fatalf("register module: %v", err) }
	host := &defaultMemberLValueHost{value: runtime.Long(12)}
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.ExecuteModule(module.Name, parseStatementsForContext(
		"ReDim records(0 To 0)\nrecords(0).Value = 7\nreplacement.Value = 40")); err != nil {
		t.Fatalf("initialize parent and replacement UDT: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(
		"obj(records(0).Value, ReplaceRecordAndReturn(records(0)))")); err != nil {
		t.Fatalf("invoke Host default member after parent UDT replacement: %v", err)
	}
	if len(host.namedIndices) != 2 || host.namedIndices[0].Reference == nil {
		t.Fatalf("Host did not receive captured field reference: %#v", host.namedIndices)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("records(0).Value"))
	if err != nil { t.Fatalf("read replacement UDT field: %v", err) }
	if got, valueErr := value.Int64(); valueErr != nil || got != 41 {
		t.Fatalf("records(0).Value = %v (%v), want 41 after replacement and Host ByRef write", value, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatalf("close context: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatalf("close Host result: %v", err) }
}


// partialWriteFailingDefaultMemberHost models a Host callback that performs
// an externally visible ByRef write and then fails before processing the
// remaining arguments. Such callback effects are not implicitly reversible.
type partialWriteFailingDefaultMemberHost struct {
	defaultMemberLValueHost
	failure error
}

func (o *partialWriteFailingDefaultMemberHost) InvokeDefaultWithArgumentReferences(arguments []runtime.NamedArgument) (runtime.Variant, error) {
	o.getCalls++
	o.namedIndices = append([]runtime.NamedArgument(nil), arguments...)
	if len(arguments) < 2 || arguments[0].Reference == nil || arguments[1].Reference == nil {
		return runtime.Variant{}, fmt.Errorf("expected two live ByRef arguments")
	}
	first, err := arguments[0].Reference.Read()
	if err != nil {
		return runtime.Variant{}, err
	}
	number, err := first.Int64()
	if err != nil {
		return runtime.Variant{}, err
	}
	if err := arguments[0].Reference.Write(runtime.Long(int32(number + 10))); err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Variant{}, o.failure
}

func TestHostDefaultMemberPartialByRefWritesRemainVisibleAfterHostFailure(t *testing.T) {
	cause := errors.New("Office callback failed after first write")
	hostFailure := runtime.NewHostError(4605, "Document is locked", "Office.Document.Update", "office-help.chm", 88, cause)
	host := &partialWriteFailingDefaultMemberHost{
		defaultMemberLValueHost: defaultMemberLValueHost{value: runtime.Long(12)},
		failure: hostFailure,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("obj", runtime.ObjectValue(host)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("first", runtime.Long(7)); err != nil { t.Fatal(err) }
	if err := ctx.DeclareVariable("second", runtime.Long(20)); err != nil { t.Fatal(err) }

	err := ctx.Execute(parseStatementsForContext("obj(first, second)"))
	if !errors.Is(err, cause) {
		t.Fatalf("Host invocation error = %v, want original callback cause", err)
	}
	var mapped *runtime.RuntimeError
	if !errors.As(err, &mapped) || mapped == nil {
		t.Fatalf("Host failure did not retain mapped VBA error metadata: %v", err)
	}
	if mapped.Number != 4605 || mapped.Description != "Document is locked" ||
		mapped.Source != "Office.Document.Update" || mapped.HelpFile != "office-help.chm" || mapped.HelpContext != 88 {
		t.Fatalf("mapped Host error metadata = %#v, want original Host metadata", mapped)
	}
	first, err := ctx.Resolve("first")
	if err != nil { t.Fatal(err) }
	if got, valueErr := first.Int64(); valueErr != nil || got != 17 {
		t.Fatalf("first argument after partial Host write = %v (%v), want 17", first, valueErr)
	}
	second, err := ctx.Resolve("second")
	if err != nil { t.Fatal(err) }
	if got, valueErr := second.Int64(); valueErr != nil || got != 20 {
		t.Fatalf("second argument after Host failure = %v (%v), want unchanged 20", second, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatal(err) }
}


func TestHostDefaultMemberPartialByRefFailureResumesVBAAndPreservesErr(t *testing.T) {
	cause := errors.New("Office callback failed after first write")
	hostFailure := runtime.NewHostError(4605, "Document is locked", "Office.Document.Update", "office-help.chm", 88, cause)
	host := &partialWriteFailingDefaultMemberHost{
		defaultMemberLValueHost: defaultMemberLValueHost{value: runtime.Long(13)},
		failure: hostFailure,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"obj": runtime.ObjectValue(host),
		"first": runtime.Long(7),
		"second": runtime.Long(20),
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
		"capturedSource": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil { t.Fatal(err) }
	}

	err := ctx.Execute(parseStatementsForContext(
		"On Error Resume Next\n" +
			"obj(first, second)\n" +
			"capturedNumber = Err.Number\n" +
			"capturedDescription = Err.Description\n" +
			"capturedSource = Err.Source\n" +
			"second = second + 1",
	))
	if err != nil { t.Fatalf("On Error Resume Next did not continue after Host callback failure: %v", err) }

	for name, want := range map[string]int64{"first":17, "second":21, "capturedNumber":4605} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil { t.Fatal(resolveErr) }
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"capturedDescription":"Document is locked",
		"capturedSource":"Office.Document.Update",
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil { t.Fatal(resolveErr) }
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q (%v), want %q", name, got, valueErr, want)
		}
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatal(err) }
}


func TestHostDefaultMemberPartialByRefFailureGoToHandlerResumesNextAndPreservesErr(t *testing.T) {
	cause := errors.New("Office callback failed after first write")
	hostFailure := runtime.NewHostError(4605, "Document is locked", "Office.Document.Update", "office-help.chm", 88, cause)
	host := &partialWriteFailingDefaultMemberHost{
		defaultMemberLValueHost: defaultMemberLValueHost{value: runtime.Long(14)},
		failure: hostFailure,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"obj": runtime.ObjectValue(host),
		"first": runtime.Long(7),
		"second": runtime.Long(20),
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
		"capturedSource": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil { t.Fatal(err) }
	}

	err := ctx.Execute(parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"obj(first, second)\n" +
			"second = second + 1\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"capturedNumber = Err.Number\n" +
			"capturedDescription = Err.Description\n" +
			"capturedSource = Err.Source\n" +
			"Resume Next\n" +
			"Done:",
	))
	if err != nil { t.Fatalf("GoTo handler did not recover Host callback failure: %v", err) }

	for name, want := range map[string]int64{"first":17, "second":21, "capturedNumber":4605} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil { t.Fatal(resolveErr) }
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"capturedDescription":"Document is locked",
		"capturedSource":"Office.Document.Update",
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil { t.Fatal(resolveErr) }
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q (%v), want %q", name, got, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatalf("error handler remains active after Resume Next: %+v", ctx.resumeState)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil { t.Fatal(err) }
}


// A failed publication may have partially changed its destination. The
// coordinator must therefore attempt to restore that destination as well as
// every earlier committed destination, in reverse order, while leaving later
// destinations untouched.
func TestHostClassByRefWritebackCompensatesFailingDestinationAndEarlierWrites(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "HostByRefPartialCommit", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "UpdateAll",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "third", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = second + 1\nthird = third + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New HostByRefPartialCommit"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance, ok := object.(*classInstance)
	if !ok { t.Fatalf("class object = %T, want *classInstance", object) }

	commitErr := errors.New("second destination rejected commit")
	first := &failingHostArgumentReference{
		identity: "first-location", value: runtime.Long(10),
	}
	second := &failingHostArgumentReference{
		identity: "second-location", value: runtime.Long(20),
		writeErrByCall: map[int]error{1: commitErr},
	}
	third := &failingHostArgumentReference{
		identity: "third-location", value: runtime.Long(30),
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("UpdateAll", []HostCallArgument{
		{Name: "first", Value: runtime.Long(10), Reference: first},
		{Name: "second", Value: runtime.Long(20), Reference: second},
		{Name: "third", Value: runtime.Long(30), Reference: third},
	})
	if !errors.Is(err, commitErr) {
		t.Fatalf("writeback error = %v, want second destination failure", err)
	}
	for name, ref := range map[string]*failingHostArgumentReference{
		"first": first, "second": second, "third": third,
	} {
		if ref.writes != map[string]int{"first": 2, "second": 2, "third": 0}[name] {
			t.Errorf("%s writes = %d, want %d", name, ref.writes, map[string]int{"first": 2, "second": 2, "third": 0}[name])
		}
	}
	for _, item := range []struct {
		name string
		ref *failingHostArgumentReference
		want int64
	}{{"first", first, 10}, {"second", second, 20}, {"third", third, 30}} {
		got, valueErr := item.ref.value.Int64()
		if valueErr != nil || got != item.want {
			t.Errorf("%s after compensation = %d (%v), want %d", item.name, got, valueErr, item.want)
		}
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}


type retryableHostByRefReference struct {
	identity string
	value runtime.Variant
	failures map[int]error
	panics map[int]any
	writes int
}

func (r *retryableHostByRefReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}
func (r *retryableHostByRefReference) Write(value runtime.Variant) error {
	r.writes++
	if panicValue, ok := r.panics[r.writes]; ok { panic(panicValue) }
	if err := r.failures[r.writes]; err != nil { return err }
	r.value = value.Clone()
	return nil
}
func (r *retryableHostByRefReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func TestHostClassByRefFailedCompensationCanBeRetried(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "RetryHostByRef", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "UpdateBoth",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = second + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New RetryHostByRef"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance, ok := object.(*classInstance)
	if !ok { t.Fatalf("class object = %T, want *classInstance", object) }

	commitErr := errors.New("second destination commit failed")
	leaseAcquireErr := errors.New("recovery lease unavailable during initial compensation")
	restoreErr := errors.New("first destination restore failed once")
	first := &recoveryLeaseHostByRefReference{retryableHostByRefReference: &retryableHostByRefReference{
		identity: "retry-first", value: runtime.Long(10),
		failures: map[int]error{2: restoreErr},
	}, acquireErr: leaseAcquireErr}
	second := &retryableHostByRefReference{
		identity: "retry-second", value: runtime.Long(20),
		failures: map[int]error{1: commitErr},
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("UpdateBoth", []HostCallArgument{
		{Name: "first", Value: runtime.Long(10), Reference: first},
		{Name: "second", Value: runtime.Long(20), Reference: second},
	})
	if !errors.Is(err, commitErr) || !errors.Is(err, restoreErr) || !errors.Is(err, leaseAcquireErr) {
		t.Fatalf("writeback error = %v, want commit and restore causes", err)
	}
	var writebackErr *HostByRefWritebackError
	if !errors.As(err, &writebackErr) {
		t.Fatalf("writeback error type = %T, want *HostByRefWritebackError", err)
	}
	if writebackErr.PendingCompensations != 1 || instance.PendingHostByRefCompensations() != 1 {
		t.Fatalf("pending compensation count error=%d instance=%d, want 1",
			writebackErr.PendingCompensations, instance.PendingHostByRefCompensations())
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID == 0 || tasks[0].ArgumentIndex != 1 ||
		tasks[0].Status != HostByRefCompensationPending || tasks[0].LastError == "" || tasks[0].Attempts != 1 || tasks[0].FailureKind != HostByRefCompensationFailureAcquireError || !tasks[0].RecoveryLeaseSupported || tasks[0].RecoveryLeaseHeld || tasks[0].RestoreCompleted {
		t.Fatalf("initial task snapshot = %+v, want identified pending task with compensation error", tasks)
	}
	first.acquireErr = nil
	if retryErr := instance.RetryHostByRefCompensation(); retryErr != nil {
		t.Fatalf("retry compensation: %v", retryErr)
	}
	if first.acquisitions != 2 || first.releases != 1 {
		t.Fatalf("recovery lease acquisitions=%d releases=%d, want 2/1", first.acquisitions, first.releases)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending compensations after retry = %d, want 0", got)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("first destination after retry = %d, want restored 10", got)
	}
	if got, _ := second.value.Int64(); got != 20 {
		t.Fatalf("second destination after compensation = %d, want 20", got)
	}
	if first.writes != 3 || second.writes != 2 {
		t.Fatalf("write counts first=%d second=%d, want 3 and 2", first.writes, second.writes)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}


func TestHostClassByRefMultipleCompensationsRemainRetryableAcrossFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "RetryMultipleHostByRef", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "UpdateAll",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
					{Name: "third", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = second + 1\nthird = third + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New RetryMultipleHostByRef"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance, ok := object.(*classInstance)
	if !ok { t.Fatalf("class object = %T, want *classInstance", object) }

	commitErr := errors.New("third destination commit failed")
	secondRestoreErr := errors.New("second destination restore failed")
	firstRestoreErr := errors.New("first destination restore failed")
	secondRetryErr := errors.New("second destination retry failed once")
	firstRetryErr := errors.New("first destination retry failed once")
	first := &retryableHostByRefReference{
		identity: "multi-first", value: runtime.Long(10),
		failures: map[int]error{2: firstRestoreErr, 3: firstRetryErr},
	}
	second := &retryableHostByRefReference{
		identity: "multi-second", value: runtime.Long(20),
		failures: map[int]error{2: secondRestoreErr, 3: secondRetryErr},
	}
	third := &retryableHostByRefReference{
		identity: "multi-third", value: runtime.Long(30),
		failures: map[int]error{1: commitErr},
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("UpdateAll", []HostCallArgument{
		{Name: "first", Value: runtime.Long(10), Reference: first},
		{Name: "second", Value: runtime.Long(20), Reference: second},
		{Name: "third", Value: runtime.Long(30), Reference: third},
	})
	for _, cause := range []error{commitErr, secondRestoreErr, firstRestoreErr} {
		if !errors.Is(err, cause) { t.Errorf("initial writeback error %v does not contain %v", err, cause) }
	}
	if got := instance.PendingHostByRefCompensations(); got != 2 {
		t.Fatalf("pending compensation count = %d, want 2", got)
	}
	retryErr := instance.RetryHostByRefCompensation()
	if !errors.Is(retryErr, secondRetryErr) || !errors.Is(retryErr, firstRetryErr) {
		t.Fatalf("first retry error = %v, want both retry failures", retryErr)
	}
	if got := instance.PendingHostByRefCompensations(); got != 2 {
		t.Fatalf("pending compensation count after failed retry = %d, want 2", got)
	}
	if retryErr := instance.RetryHostByRefCompensation(); retryErr != nil {
		t.Fatalf("second retry should complete all restores: %v", retryErr)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending compensation count after successful retry = %d, want 0", got)
	}
	for _, item := range []struct {
		name string
		ref *retryableHostByRefReference
		want int64
	}{{"first", first, 10}, {"second", second, 20}, {"third", third, 30}} {
		if got, valueErr := item.ref.value.Int64(); valueErr != nil || got != item.want {
			t.Errorf("%s after recovery = %d (%v), want %d", item.name, got, valueErr, item.want)
		}
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}


func TestHostClassByRefCompensationRetryContainsCallbackPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	module := &ast.Module{
		Name: "PanicRetryHostByRef", Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "UpdateBoth",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = second + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New PanicRetryHostByRef"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance, ok := object.(*classInstance)
	if !ok { t.Fatalf("class object = %T, want *classInstance", object) }

	commitErr := errors.New("second commit rejected")
	callbackPanic := errors.New("temporary Host callback panic")
	first := &retryableHostByRefReference{
		identity: "panic-retry-first", value: runtime.Long(10),
		failures: map[int]error{2: errors.New("initial restore failed")},
		panics: map[int]any{3: callbackPanic},
	}
	second := &retryableHostByRefReference{
		identity: "panic-retry-second", value: runtime.Long(20),
		failures: map[int]error{1: commitErr},
	}
	_, _, err = instance.InvokeMemberWithNamedArguments("UpdateBoth", []HostCallArgument{
		{Name: "first", Value: runtime.Long(10), Reference: first},
		{Name: "second", Value: runtime.Long(20), Reference: second},
	})
	if !errors.Is(err, commitErr) { t.Fatalf("initial writeback error = %v, want commit error", err) }
	if got := instance.PendingHostByRefCompensations(); got != 1 {
		t.Fatalf("pending before retry = %d, want 1", got)
	}
	retryErr := instance.RetryHostByRefCompensation()
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(retryErr, &panicErr) {
		t.Fatalf("retry error = %T (%v), want HostByRefCompensationPanicError", retryErr, retryErr)
	}
	if panicErr.ArgumentIndex != 1 || panicErr.PanicValue != callbackPanic {
		t.Fatalf("panic error = %+v, want argument 1 and original panic value", panicErr)
	}
	if got := instance.PendingHostByRefCompensations(); got != 1 {
		t.Fatalf("pending after callback panic = %d, want retained 1", got)
	}
	if retryErr := instance.RetryHostByRefCompensation(); retryErr != nil {
		t.Fatalf("retry after callback panic: %v", retryErr)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending after successful retry = %d, want 0", got)
	}
	if got, valueErr := first.value.Int64(); valueErr != nil || got != 10 {
		t.Fatalf("first destination after retry = %d (%v), want 10", got, valueErr)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}


type blockingRecoveryReference struct {
	entered chan struct{}
	release chan struct{}
	writeErr error
}

func (r *blockingRecoveryReference) Read() (runtime.Variant, error) {
	return runtime.Long(1), nil
}
func (r *blockingRecoveryReference) Write(runtime.Variant) error {
	close(r.entered)
	<-r.release
	return r.writeErr
}
func (r *blockingRecoveryReference) ArgumentReferenceIdentity() string { return "blocking-recovery" }

func TestHostByRefRetryKeepsOlderFailuresAheadOfConcurrentEntries(t *testing.T) {
	oldErr := errors.New("older restore still failing")
	oldReference := &blockingRecoveryReference{
		entered: make(chan struct{}), release: make(chan struct{}), writeErr: oldErr,
	}
	oldItem := &hostByRefRecovery{
		argumentIndex: 1, reference: oldReference, original: runtime.Long(1),
	}
	newReference := &retryableHostByRefReference{
		identity: "newer-recovery", value: runtime.Long(2),
	}
	newItem := &hostByRefRecovery{
		argumentIndex: 2, reference: newReference, original: runtime.Long(2),
	}
	instance := &classInstance{pendingByRefRecovery: []*hostByRefRecovery{oldItem}}
	oldItem.id = instance.nextHostByRefRecoveryIDLocked()
	oldItem.status = HostByRefCompensationPending
	retryDone := make(chan error, 1)
	go func() { retryDone <- instance.RetryHostByRefCompensation() }()
	<-oldReference.entered

	inFlight := instance.HostByRefCompensationTasks()
	if len(inFlight) != 1 || inFlight[0].Status != HostByRefCompensationRetrying {
		t.Fatalf("in-flight task snapshot = %+v, want retrying", inFlight)
	}
	instance.byRefRecoveryMu.Lock()
	newItem.id = instance.nextHostByRefRecoveryIDLocked()
	newItem.status = HostByRefCompensationPending
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, newItem)
	instance.byRefRecoveryMu.Unlock()
	close(oldReference.release)

	if err := <-retryDone; !errors.Is(err, oldErr) {
		t.Fatalf("retry error = %v, want older restore error", err)
	}
	instance.byRefRecoveryMu.Lock()
	defer instance.byRefRecoveryMu.Unlock()
	if len(instance.pendingByRefRecovery) != 2 {
		t.Fatalf("pending entries = %d, want 2", len(instance.pendingByRefRecovery))
	}
	if instance.pendingByRefRecovery[0] != oldItem || instance.pendingByRefRecovery[1] != newItem {
		t.Fatalf("pending queue order = [%p, %p], want older entry %p before newer entry %p",
			instance.pendingByRefRecovery[0], instance.pendingByRefRecovery[1], oldItem, newItem)
	}
	if oldItem.status != HostByRefCompensationFailed || newItem.status != HostByRefCompensationPending {
		t.Fatalf("retained task states = %q/%q, want failed/pending", oldItem.status, newItem.status)
	}
	if oldItem.id == 0 || newItem.id == 0 || oldItem.id == newItem.id {
		t.Fatalf("task IDs = %d/%d, want distinct non-zero IDs", oldItem.id, newItem.id)
	}
}


func TestHostByRefRetryPanicPreservesCompletedAndUnattemptedTaskStates(t *testing.T) {
	panicValue := errors.New("middle restore panicked")
	completedRef := &retryableHostByRefReference{identity: "completed", value: runtime.Long(1)}
	panicRef := &retryableHostByRefReference{
		identity: "panicking", value: runtime.Long(2), panics: map[int]any{1: panicValue},
	}
	unattemptedRef := &retryableHostByRefReference{identity: "unattempted", value: runtime.Long(3)}
	instance := &classInstance{}
	for index, reference := range []runtime.ArgumentReference{completedRef, panicRef, unattemptedRef} {
		item := &hostByRefRecovery{
			argumentIndex: index + 1, reference: reference,
			original: runtime.Long(int32(int64(index + 1))),
			status: HostByRefCompensationPending,
		}
		item.id = instance.nextHostByRefRecoveryIDLocked()
		instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, item)
	}

	err := instance.RetryHostByRefCompensation()
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) || panicErr.ArgumentIndex != 2 || panicErr.PanicValue != panicValue {
		t.Fatalf("retry error = %#v, want panic for argument 2", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 2 {
		t.Fatalf("retained tasks = %+v, want panicking and unattempted only", tasks)
	}
	if tasks[0].ArgumentIndex != 2 || tasks[0].Status != HostByRefCompensationFailed || tasks[0].LastError == "" || tasks[0].Attempts != 1 || tasks[0].FailureKind != HostByRefCompensationFailurePanic {
		t.Fatalf("panicking task = %+v, want failed argument 2 with diagnostic", tasks[0])
	}
	if tasks[1].ArgumentIndex != 3 || tasks[1].Status != HostByRefCompensationPending {
		t.Fatalf("unattempted task = %+v, want pending argument 3", tasks[1])
	}
	if completedRef.writes != 1 || panicRef.writes != 1 || unattemptedRef.writes != 0 {
		t.Fatalf("callback writes = %d/%d/%d, want 1/1/0", completedRef.writes, panicRef.writes, unattemptedRef.writes)
	}
}


func TestHostByRefRetryCanTargetSingleTaskWithoutTouchingOthers(t *testing.T) {
	firstFailure := errors.New("first task unavailable")
	firstRef := &retryableHostByRefReference{
		identity: "first", value: runtime.Long(10),
	}
	secondRef := &retryableHostByRefReference{identity: "second", value: runtime.Long(20)}
	instance := &classInstance{}
	first := &hostByRefRecovery{argumentIndex: 1, reference: firstRef, original: runtime.Long(1), status: HostByRefCompensationFailed, lastError: firstFailure.Error()}
	first.id = instance.nextHostByRefRecoveryIDLocked()
	second := &hostByRefRecovery{argumentIndex: 2, reference: secondRef, original: runtime.Long(2), status: HostByRefCompensationPending}
	second.id = instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = []*hostByRefRecovery{first, second}

	if err := instance.RetryHostByRefCompensationTask(second.id); err != nil {
		t.Fatalf("retry second task: %v", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID != first.id || tasks[0].Status != HostByRefCompensationFailed || tasks[0].Attempts != 0 {
		t.Fatalf("tasks after targeted retry = %+v, want only untouched first failed task", tasks)
	}
	if tasksAfterTargetedRetry := instance.HostByRefCompensationTasks(); len(tasksAfterTargetedRetry) != 1 || tasksAfterTargetedRetry[0].Attempts != 0 {
		t.Fatalf("untouched task attempts = %+v, want zero", tasksAfterTargetedRetry)
	}
	if firstRef.writes != 0 || secondRef.writes != 1 {
		t.Fatalf("callback writes = %d/%d, want 0/1", firstRef.writes, secondRef.writes)
	}
	if err := instance.RetryHostByRefCompensationTask(second.id); !errors.Is(err, ErrHostByRefCompensationTaskNotFound) {
		t.Fatalf("retry completed task error = %v, want task-not-found", err)
	}
	if err := instance.RetryHostByRefCompensationTask(first.id); err != nil {
		t.Fatalf("retry first task: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after both targeted retries = %d, want 0", got)
	}
	if firstRef.writes != 1 || secondRef.writes != 1 {
		t.Fatalf("final callback writes = %d/%d, want 1/1", firstRef.writes, secondRef.writes)
	}
}

func TestHostByRefRetryUnknownTaskDoesNotStartRetryPass(t *testing.T) {
	instance := &classInstance{}
	if err := instance.RetryHostByRefCompensationTask(42); !errors.Is(err, ErrHostByRefCompensationTaskNotFound) {
		t.Fatalf("unknown task retry error = %v, want task-not-found", err)
	}
	if instance.byRefRecoveryActive {
		t.Fatal("unknown task retry unexpectedly activated a retry pass")
	}
}


// A panic later in a retry pass must not hide ordinary callback failures that
// were already observed earlier in the same pass.
func TestHostByRefRetryPanicPreservesEarlierWriteErrors(t *testing.T) {
	firstErr := errors.New("first restore failed")
	panicValue := errors.New("second restore panicked")
	first := &retryableHostByRefReference{
		identity: "first-error", value: runtime.Long(1),
		failures: map[int]error{1: firstErr},
	}
	second := &retryableHostByRefReference{
		identity: "second-panic", value: runtime.Long(2),
		panics: map[int]any{1: panicValue},
	}
	third := &retryableHostByRefReference{
		identity: "third-unattempted", value: runtime.Long(3),
	}
	instance := &classInstance{}
	for index, reference := range []runtime.ArgumentReference{first, second, third} {
		item := &hostByRefRecovery{
			argumentIndex: index + 1,
			reference: reference,
			original: runtime.Long(int32(int64(index + 1))),
			status: HostByRefCompensationPending,
		}
		item.id = instance.nextHostByRefRecoveryIDLocked()
		instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, item)
	}

	err := instance.RetryHostByRefCompensation()
	if !errors.Is(err, firstErr) {
		t.Fatalf("retry error = %v, want earlier write failure preserved", err)
	}
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) || panicErr.ArgumentIndex != 2 || panicErr.PanicValue != panicValue {
		t.Fatalf("retry error = %#v, want panic for argument 2 alongside first failure", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 3 {
		t.Fatalf("retained tasks = %+v, want failed, panicked, and unattempted tasks", tasks)
	}
	want := []struct {
		status HostByRefCompensationStatus
		attempts uint64
		failure HostByRefCompensationFailureKind
	}{
		{HostByRefCompensationFailed, 1, HostByRefCompensationFailureWriteError},
		{HostByRefCompensationFailed, 1, HostByRefCompensationFailurePanic},
		{HostByRefCompensationPending, 0, HostByRefCompensationFailureNone},
	}
	for i, expected := range want {
		if tasks[i].Status != expected.status || tasks[i].Attempts != expected.attempts || tasks[i].FailureKind != expected.failure {
			t.Errorf("task %d = %+v, want status=%q attempts=%d failure=%q", i, tasks[i], expected.status, expected.attempts, expected.failure)
		}
	}
}


func TestClassInstanceDisposalWaitsForHostByRefCompensation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ByRefRecoveryLifetimeProbe", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New ByRefRecoveryLifetimeProbe"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance, ok := object.(*classInstance)
	if !ok { t.Fatalf("object = %T, want *classInstance", object) }

	callback := &retryableHostByRefReference{identity: "lifetime", value: runtime.Long(7)}
	item := &hostByRefRecovery{argumentIndex: 1, reference: callback, original: runtime.Long(7), status: HostByRefCompensationPending}
	instance.byRefRecoveryMu.Lock()
	item.id = instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, item)
	instance.byRefRecoveryMu.Unlock()

	if err := ctx.ReleaseObject(value); !errors.Is(err, ErrClassInstanceByRefRecoveryPending) {
		t.Fatalf("release with pending compensation = %v, want ErrClassInstanceByRefRecoveryPending", err)
	}
	instance.referenceMu.Lock()
	disposed, terminating, fieldsPresent := instance.disposed, instance.terminationDone, instance.fields != nil
	instance.referenceMu.Unlock()
	// Class_Terminate runs before the compensation barrier so a termination body
	// can enqueue recovery work itself; only the field teardown is deferred.
	if disposed || !terminating || !fieldsPresent {
		t.Fatalf("blocked disposal state: disposed=%t terminationDone=%t fieldsPresent=%t; want false/true/true", disposed, terminating, fieldsPresent)
	}
	if tasks := instance.HostByRefCompensationTasks(); len(tasks) != 1 || tasks[0].Status != HostByRefCompensationPending {
		t.Fatalf("task after blocked disposal = %+v, want unchanged pending task", tasks)
	}
	if err := instance.RetryHostByRefCompensation(); err != nil { t.Fatalf("retry compensation: %v", err) }
	if err := ctx.ReleaseObject(value); err != nil { t.Fatalf("release after compensation: %v", err) }
	instance.referenceMu.Lock()
	disposed, fieldsPresent = instance.disposed, instance.fields != nil
	instance.referenceMu.Unlock()
	if !disposed || fieldsPresent { t.Fatalf("final disposal: disposed=%t fieldsPresent=%t; want true/false", disposed, fieldsPresent) }
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}

func TestClassInstanceDisposalRejectsActiveHostByRefRetry(t *testing.T) {
	instance := &classInstance{}
	instance.byRefRecoveryMu.Lock()
	instance.byRefRecoveryActive = true
	instance.byRefRecoveryMu.Unlock()
	if err := instance.beginHostByRefRecoveryShutdown(); !errors.Is(err, ErrClassInstanceByRefRecoveryInProgress) {
		t.Fatalf("shutdown guard = %v, want ErrClassInstanceByRefRecoveryInProgress", err)
	}
	instance.byRefRecoveryMu.Lock()
	instance.byRefRecoveryActive = false
	instance.byRefRecoveryMu.Unlock()
}


func TestClassInstanceReferenceLeaseRetriesAfterByRefRecovery(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{Name: "ByRefRecoveryLeaseProbe", Kind: ast.ClassModule}
	if err := ctx.RegisterClassModule(module); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New ByRefRecoveryLeaseProbe"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance, ok := object.(*classInstance)
	if !ok { t.Fatalf("object = %T, want *classInstance", object) }

	lease, err := instance.RetainObjectReference()
	if err != nil { t.Fatalf("retain object reference: %v", err) }
	callback := &retryableHostByRefReference{identity: "lease-lifetime", value: runtime.Long(11)}
	item := &hostByRefRecovery{
		argumentIndex: 1, reference: callback, original: runtime.Long(11),
		status: HostByRefCompensationPending,
	}
	instance.byRefRecoveryMu.Lock()
	item.id = instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, item)
	instance.byRefRecoveryMu.Unlock()

	if err := lease.Close(); !errors.Is(err, ErrClassInstanceByRefRecoveryPending) {
		t.Fatalf("first lease close = %v, want ErrClassInstanceByRefRecoveryPending", err)
	}
	instance.referenceMu.Lock()
	references, referenceDisposing, disposed := instance.references, instance.referenceDisposing, instance.disposed
	instance.referenceMu.Unlock()
	if references != 0 || !referenceDisposing || disposed {
		t.Fatalf("after blocked lease close: references=%d referenceDisposing=%t disposed=%t; want 0/true/false",
			references, referenceDisposing, disposed)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry compensation: %v", err)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("retry lease close after compensation: %v", err)
	}
	instance.referenceMu.Lock()
	references, referenceDisposing, disposed = instance.references, instance.referenceDisposing, instance.disposed
	instance.referenceMu.Unlock()
	if references != 0 || !referenceDisposing || !disposed {
		t.Fatalf("after successful lease close: references=%d referenceDisposing=%t disposed=%t; want 0/true/true",
			references, referenceDisposing, disposed)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}


type recoveryLeaseHostByRefReference struct {
	*retryableHostByRefReference
	acquisitions int
	releases int
	releaseErr error
	acquireErr error
	releasePanic bool
}

func (r *recoveryLeaseHostByRefReference) AcquireArgumentRecoveryLease() (func() error, error) {
	r.acquisitions++
	if r.acquireErr != nil { return nil, r.acquireErr }
	return func() error {
		r.releases++
		if r.releasePanic { panic("release callback panic") }
		return r.releaseErr
	}, nil
}

func TestHostByRefRecoveryLeaseAcquisitionFailureRetriesBeforeRestore(t *testing.T) {
	instance := &classInstance{}
	acquireErr := errors.New("recovery storage is temporarily unavailable")
	base := &retryableHostByRefReference{identity: "recovery-lease-acquire", value: runtime.Long(55)}
	reference := &recoveryLeaseHostByRefReference{retryableHostByRefReference: base, acquireErr: acquireErr}
	item := &hostByRefRecovery{
		argumentIndex: 1, reference: reference, recoveryLease: reference,
		original: runtime.Long(8), status: HostByRefCompensationPending,
	}
	instance.byRefRecoveryMu.Lock()
	item.id = instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, item)
	instance.byRefRecoveryMu.Unlock()
	if err := instance.RetryHostByRefCompensation(); !errors.Is(err, acquireErr) {
		t.Fatalf("first retry = %v, want acquisition error", err)
	}
	if base.writes != 0 || instance.PendingHostByRefCompensations() != 1 {
		t.Fatalf("after failed acquisition: writes=%d pending=%d, want 0/1", base.writes, instance.PendingHostByRefCompensations())
	}
	if tasks := instance.HostByRefCompensationTasks(); len(tasks) != 1 || tasks[0].FailureKind != HostByRefCompensationFailureAcquireError {
		t.Fatalf("task snapshot = %+v, want acquire_error", tasks)
	}
	reference.acquireErr = nil
	if err := instance.RetryHostByRefCompensation(); err != nil { t.Fatalf("retry after lease becomes available: %v", err) }
	if base.writes != 1 || reference.acquisitions != 2 || reference.releases != 1 || instance.PendingHostByRefCompensations() != 0 {
		t.Fatalf("writes=%d acquisitions=%d releases=%d pending=%d, want 1/2/1/0", base.writes, reference.acquisitions, reference.releases, instance.PendingHostByRefCompensations())
	}
}
func TestHostByRefCompensationQueueStats(t *testing.T) {
	instance := &classInstance{}
	instance.pendingByRefRecovery = []*hostByRefRecovery{
		{status: HostByRefCompensationPending, failureKind: HostByRefCompensationFailureAcquireError, recoveryLease: &recoveryLeaseHostByRefReference{retryableHostByRefReference: &retryableHostByRefReference{}}},
		{status: HostByRefCompensationFailed, failureKind: HostByRefCompensationFailureWriteError, restoreCompleted: true},
		{status: HostByRefCompensationFailed, failureKind: HostByRefCompensationFailureReleaseError, recoveryLease: &recoveryLeaseHostByRefReference{retryableHostByRefReference: &retryableHostByRefReference{}}, recoveryLeaseRelease: func() error { return nil }, restoreCompleted: true},
		{status: HostByRefCompensationRetrying, failureKind: HostByRefCompensationFailurePanic},
	}
	stats := instance.HostByRefCompensationQueueStats()
	want := HostByRefCompensationQueueStats{Total: 4, Pending: 1, Retrying: 1, Failed: 2, RecoveryLeaseSupported: 2, RecoveryLeaseHeld: 1, RestoreCompleted: 2, AcquireErrors: 1, WriteErrors: 1, ReleaseErrors: 1, Panics: 1}
	if stats != want { t.Fatalf("queue stats = %+v, want %+v", stats, want) }
	if got := (&classInstance{}).HostByRefCompensationQueueStats(); got != (HostByRefCompensationQueueStats{}) { t.Fatalf("empty queue stats = %+v, want zero", got) }
}

func TestHostByRefRecoveryTaskSnapshotExposesLeaseCleanupState(t *testing.T) {
	instance := &classInstance{}
	base := &retryableHostByRefReference{identity: "snapshot-lease-state", value: runtime.Long(40)}
	reference := &recoveryLeaseHostByRefReference{retryableHostByRefReference: base, releaseErr: errors.New("release temporarily unavailable")}
	release, err := reference.AcquireArgumentRecoveryLease()
	if err != nil { t.Fatal(err) }
	item := &hostByRefRecovery{argumentIndex: 1, reference: reference, original: runtime.Long(4), status: HostByRefCompensationPending, recoveryLease: reference, recoveryLeaseRelease: release, restoreCompleted: true}
	instance.byRefRecoveryMu.Lock()
	item.id = instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, item)
	instance.byRefRecoveryMu.Unlock()
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || !tasks[0].RecoveryLeaseSupported || !tasks[0].RecoveryLeaseHeld || !tasks[0].RestoreCompleted {
		t.Fatalf("task snapshot = %+v, want supported+held+restore-completed", tasks)
	}
	if err := instance.RetryHostByRefCompensation(); err == nil { t.Fatal("expected release failure") }
	tasks = instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || !tasks[0].RecoveryLeaseSupported || !tasks[0].RecoveryLeaseHeld || !tasks[0].RestoreCompleted || tasks[0].FailureKind != HostByRefCompensationFailureReleaseError {
		t.Fatalf("failed-release snapshot = %+v, want lease held and restore complete", tasks)
	}
	reference.releaseErr = nil
	if err := instance.RetryHostByRefCompensation(); err != nil { t.Fatalf("retry release: %v", err) }
	if base.writes != 0 || reference.releases != 2 { t.Fatalf("writes=%d releases=%d, want 0/2", base.writes, reference.releases) }
}
func TestHostByRefRecoveryLeaseReleaseRetriesWithoutRewriting(t *testing.T) {
	instance := &classInstance{}
	releaseErr := errors.New("lease release temporarily unavailable")
	base := &retryableHostByRefReference{identity: "recovery-lease-release", value: runtime.Long(44)}
	reference := &recoveryLeaseHostByRefReference{retryableHostByRefReference: base, releaseErr: releaseErr}
	release, err := reference.AcquireArgumentRecoveryLease()
	if err != nil { t.Fatal(err) }
	item := &hostByRefRecovery{
		argumentIndex: 1, reference: reference, original: runtime.Long(7),
		status: HostByRefCompensationPending, recoveryLeaseRelease: release,
	}
	instance.byRefRecoveryMu.Lock()
	item.id = instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, item)
	instance.byRefRecoveryMu.Unlock()

	if err := instance.RetryHostByRefCompensation(); !errors.Is(err, releaseErr) {
		t.Fatalf("first retry = %v, want release error", err)
	}
	if !item.restoreCompleted || base.writes != 1 || instance.PendingHostByRefCompensations() != 1 {
		t.Fatalf("after release failure: restoreCompleted=%t writes=%d pending=%d", item.restoreCompleted, base.writes, instance.PendingHostByRefCompensations())
	}
	reference.releaseErr = nil
	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry release: %v", err)
	}
	if base.writes != 1 {
		t.Fatalf("restore writes = %d, want exactly 1; release retry must not rewrite", base.writes)
	}
	if reference.releases != 2 || instance.PendingHostByRefCompensations() != 0 {
		t.Fatalf("releases=%d pending=%d, want 2/0", reference.releases, instance.PendingHostByRefCompensations())
	}
}

func TestHostByRefRecoveryLeaseReleasePanicRetriesWithoutRewriting(t *testing.T) {
	instance := &classInstance{}
	base := &retryableHostByRefReference{identity: "recovery-lease-release-panic", value: runtime.Long(90)}
	reference := &recoveryLeaseHostByRefReference{retryableHostByRefReference: base, releasePanic: true}
	release, err := reference.AcquireArgumentRecoveryLease()
	if err != nil { t.Fatal(err) }
	item := &hostByRefRecovery{
		argumentIndex: 1, reference: reference, original: runtime.Long(6),
		status: HostByRefCompensationPending, recoveryLeaseRelease: release,
	}
	instance.byRefRecoveryMu.Lock()
	item.id = instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, item)
	instance.byRefRecoveryMu.Unlock()
	if err := instance.RetryHostByRefCompensation(); err == nil { t.Fatal("expected release panic to be reported") }
	if !item.restoreCompleted || item.failureKind != HostByRefCompensationFailureReleaseError || base.writes != 1 || instance.PendingHostByRefCompensations() != 1 {
		t.Fatalf("after release panic: restored=%t failure=%s writes=%d pending=%d", item.restoreCompleted, item.failureKind, base.writes, instance.PendingHostByRefCompensations())
	}
	reference.releasePanic = false
	if err := instance.RetryHostByRefCompensation(); err != nil { t.Fatalf("retry release after panic: %v", err) }
	if base.writes != 1 || reference.releases != 2 || instance.PendingHostByRefCompensations() != 0 {
		t.Fatalf("writes=%d releases=%d pending=%d, want 1/2/0", base.writes, reference.releases, instance.PendingHostByRefCompensations())
	}
}
func TestHostByRefRecoveryUsesRetainedReferenceNotInvocationIdentity(t *testing.T) {
	instance := &classInstance{}
	original := &retryableHostByRefReference{identity: "location-generation-1", value: runtime.Long(99)}
	replacement := &retryableHostByRefReference{identity: "location-generation-2", value: runtime.Long(500)}
	item := &hostByRefRecovery{
		argumentIndex: 2,
		reference: original,
		original: runtime.Long(17),
		status: HostByRefCompensationPending,
	}
	instance.byRefRecoveryMu.Lock()
	item.id = instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, item)
	instance.byRefRecoveryMu.Unlock()

	// ArgumentReferenceIdentity is scoped to one invocation. Changing the
	// adapter's invocation token must not redirect a retained task to another
	// wrapper or a newly allocated storage location.
	original.identity = "location-generation-2"
	if err := instance.RetryHostByRefCompensationTask(item.id); err != nil {
		t.Fatalf("retry retained reference: %v", err)
	}
	got, err := original.value.Int64()
	if err != nil { t.Fatal(err) }
	if got != 17 { t.Fatalf("original reference value = %d, want restored value 17", got) }
	replacementValue, err := replacement.value.Int64()
	if err != nil { t.Fatal(err) }
	if replacementValue != 500 {
		t.Fatalf("replacement reference value = %d, want untouched value 500", replacementValue)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending compensation count = %d, want 0", pending)
	}
}

func TestHostDefaultMemberPartialByRefFailureInsideHandlerDoesNotReenterAndPreservesPrimaryErr(t *testing.T) {
	cause := errors.New("Office callback failed after first write")
	hostFailure := runtime.NewHostError(4605, "Document is locked", "Office.Document.Update", "office-help.chm", 88, cause)
	host := &partialWriteFailingDefaultMemberHost{
		defaultMemberLValueHost: defaultMemberLValueHost{value: runtime.Long(15)},
		failure: hostFailure,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"obj": runtime.ObjectValue(host),
		"first": runtime.Long(7),
		"second": runtime.Long(20),
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
		"capturedSource": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	err := ctx.Execute(parseStatementsForContext(
		"On Error GoTo Handler\n" +
			"obj(first, second)\n" +
			"GoTo Done\n" +
			"Handler:\n" +
			"capturedNumber = Err.Number\n" +
			"capturedDescription = Err.Description\n" +
			"capturedSource = Err.Source\n" +
			"missingInsideHandler = 1\n" +
			"Done:",
	))
	if !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("handler failure = %v, want ErrUnknownIdentifier without recursive handler entry", err)
	}

	for name, want := range map[string]int64{"first": 17, "second": 20, "capturedNumber": 4605} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"capturedDescription": "Document is locked",
		"capturedSource": "Office.Document.Update",
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q (%v), want %q", name, got, valueErr, want)
		}
	}
	if ctx.resumeState.handlerActive {
		t.Fatalf("failed handler remains active: %+v", ctx.resumeState)
	}
	if err := ctx.Close(); err != nil {
		t.Fatal(err)
	}
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil {
		t.Fatal(err)
	}
}

func TestHostDefaultMemberHandlerFailurePropagatesToCallerHandlerAcrossProcedureFrames(t *testing.T) {
	cause := errors.New("Office callback failed after first write")
	hostFailure := runtime.NewHostError(4605, "Document is locked", "Office.Document.Update", "office-help.chm", 88, cause)
	host := &partialWriteFailingDefaultMemberHost{
		defaultMemberLValueHost: defaultMemberLValueHost{value: runtime.Long(16)},
		failure: hostFailure,
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostDefaultMemberNestedHandlerFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("FailingHostCall", ast.SubProcedure, nil, nil,
				"On Error GoTo LocalHandler\n"+
					"obj(first, second)\n"+
					"Exit Sub\n"+
					"LocalHandler:\n"+
					"Err.Raise 4606, \"LocalHandler\", \"secondary handler failure\"\n"),
			procedure("Caller", ast.SubProcedure, nil, nil,
				"On Error GoTo CallerHandler\n"+
					"FailingHostCall\n"+
					"afterCall = afterCall + 1\n"+
					"GoTo Done\n"+
					"CallerHandler:\n"+
					"capturedNumber = Err.Number\n"+
					"capturedDescription = Err.Description\n"+
					"capturedSource = Err.Source\n"+
					"Resume Next\n"+
					"Done:"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, value := range map[string]runtime.Variant{
		"obj": runtime.ObjectValue(host),
		"first": runtime.Long(7),
		"second": runtime.Long(20),
		"afterCall": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
		"capturedSource": runtime.String(""),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatal(err)
		}
	}

	if err := ctx.Execute(parseStatementsForContext("Caller")); err != nil {
		t.Fatalf("caller handler did not recover the callee handler failure: %v", err)
	}

	for name, want := range map[string]int64{
		"first": 17,
		"second": 20,
		"afterCall": 1,
		"capturedNumber": 4606,
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v (%v), want %d", name, value, valueErr, want)
		}
	}
	for name, want := range map[string]string{
		"capturedDescription": "secondary handler failure",
		"capturedSource": "LocalHandler",
	} {
		value, resolveErr := ctx.Resolve(name)
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		if got, valueErr := value.Text(); valueErr != nil || got != want {
			t.Errorf("%s = %q (%v), want %q", name, got, valueErr, want)
		}
	}
	if err := ctx.Close(); err != nil {
		t.Fatal(err)
	}
	if err := runtime.CloseOwnedObjectReferences(host.value); err != nil {
		t.Fatal(err)
	}
}


func TestHostMemberRevisionProviderConcurrentMutationAndSnapshotReads(t *testing.T) {
	host := &testHostObject{members: map[string]runtime.Variant{"value": runtime.Long(0)}}
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cell, err := hostMemberCell(ctx, host, "Value")
	if err != nil { t.Fatal(err) }

	const writes = 500
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 1; i <= writes; i++ {
			if err := host.LetMember("value", runtime.Long(int32(i))); err != nil {
				t.Errorf("Host mutation %d: %v", i, err)
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		var previous uint64
		for i := 0; i < writes; i++ {
			revision, err := cell.currentDispatchRevision()
			if err != nil {
				t.Errorf("read Host revision: %v", err)
				return
			}
			if revision < previous {
				t.Errorf("Host revision moved backwards: %d after %d", revision, previous)
				return
			}
			previous = revision
		}
	}()
	wg.Wait()
	final, err := cell.currentDispatchRevision()
	if err != nil { t.Fatalf("read final Host revision: %v", err) }
	if final != writes {
		t.Fatalf("final Host revision = %d, want %d", final, writes)
	}
	if err := ctx.Close(); err != nil { t.Fatal(err) }
}
