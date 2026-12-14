package interpreter

import (
"errors"
"fmt"
"github.com/jilieryuyi/go-vba/internal/runtime"
"github.com/jilieryuyi/go-vba/internal/semantic"
"github.com/jilieryuyi/go-vba/internal/typelib"
"strings"
"testing"
"time"
)

type externalInterfaceDispatchHost struct {
	requests []runtime.DispatchRequest
}

func (*externalInterfaceDispatchHost) VBATypeName() string { return "ConcreteHostWidget" }
func (*externalInterfaceDispatchHost) ImplementsVBAType(name string) bool {
	return strings.EqualFold(name, "IWidget")
}
func (h *externalInterfaceDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	h.requests = append(h.requests, request)
	switch {
	case strings.EqualFold(request.MemberName, "Mutate"):
		if len(request.Arguments) != 1 || request.Arguments[0].Reference == nil {
			return runtime.Variant{}, ErrUnsupportedArgument
		}
		current, err := request.Arguments[0].Reference.Read()
		if err != nil {
			return runtime.Variant{}, err
		}
		value, err := current.Int64()
		if err != nil {
			return runtime.Variant{}, err
		}
		if err := request.Arguments[0].Reference.Write(runtime.Long(int32(value + 10))); err != nil {
			return runtime.Variant{}, err
		}
		return runtime.Empty(), nil
	case strings.EqualFold(request.MemberName, "Child") && request.InvokeKind == runtime.DispatchInvokePropertyGet:
		return runtime.Nothing(), nil
	case strings.EqualFold(request.MemberName, "Child") && request.InvokeKind == runtime.DispatchInvokePropertyPutRef:
		if len(request.Arguments) != 1 || request.Arguments[0].Value.Kind() != runtime.NothingKind {
			return runtime.Variant{}, ErrUnsupportedArgument
		}
		return runtime.Empty(), nil
	default:
		return runtime.Variant{}, ErrUnsupportedMember
	}
}

func registerExternalInterfaceDispatchFixture(t *testing.T, ctx *EvaluationContext) {
	t.Helper()
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{EXTERNAL-INTERFACE-DISPATCH}", Version: "1.0", LCID: "0"},
		Name: "ExternalInterfaceDispatch",
		Types: []typelib.Type{{
			Name: "IWidget",
			Kind: typelib.KindDispatch,
			Members: []typelib.Member{
				{
					Name: "Mutate", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod,
					Parameters: []typelib.Parameter{{
						Name: "target", Type: "Long", Direction: typelib.DirectionInOut, ByReference: true,
					}},
				},
				{
					Name: "Child", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyGet,
					ReturnType: "Object",
				},
				{
					Name: "Child", Kind: typelib.MemberProperty, InvokeKind: typelib.InvokePropertyPutRef,
					Parameters: []typelib.Parameter{{Name: "rhs", Type: "Object", Direction: typelib.DirectionIn}},
				},
			},
		}},
	}
	if err := ctx.RegisterExternalTypeLibrary(library); err != nil {
		t.Fatalf("register external interface type library: %v", err)
	}
}

func TestExternalInterfaceViewDispatchesByRefAndNothingProperty(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerExternalInterfaceDispatchFixture(t, ctx)

	host := &externalInterfaceDispatchHost{}
	view, err := ctx.QueryExternalInterface(runtime.ObjectValue(host), "IWidget")
	if err != nil {
		t.Fatalf("query host interface: %v", err)
	}
	if err := ctx.DeclareVariable("widget", view); err != nil {
		t.Fatalf("declare interface variable: %v", err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(32)); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("widget.Mutate counter")); err != nil {
		t.Fatalf("invoke interface method with ByRef argument: %v", err)
	}
	counter, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := counter.Int64(); got != 42 {
		t.Fatalf("ByRef counter = %v, want 42", counter)
	}

	isNothing, err := ctx.Evaluate(parseExpressionForContext("widget.Child Is Nothing"))
	if err != nil {
		t.Fatalf("read interface Property Get returning Nothing: %v", err)
	}
	if got, _ := isNothing.Bool(); !got {
		t.Fatalf("widget.Child Is Nothing = %v, want true", got)
	}
	if err := ctx.Execute(parseStatementsForContext("Set widget.Child = Nothing")); err != nil {
		t.Fatalf("Property Set Nothing through interface view: %v", err)
	}

	if len(host.requests) != 3 {
		t.Fatalf("host dispatch count = %d, want method + get + putref", len(host.requests))
	}
	wantKinds := []runtime.DispatchInvokeKind{
		runtime.DispatchInvokeMethod,
		runtime.DispatchInvokePropertyGet,
		runtime.DispatchInvokePropertyPutRef,
	}
	for i, want := range wantKinds {
		if host.requests[i].InvokeKind != want {
			t.Errorf("dispatch %d kind = %s, want %s", i, host.requests[i].InvokeKind, want)
		}
		if host.requests[i].TypeName != "IWidget" {
			t.Errorf("dispatch %d type = %q, want interface IWidget", i, host.requests[i].TypeName)
		}
	}
	if !host.requests[0].Arguments[0].ByReference || host.requests[0].Arguments[0].Reference == nil {
		t.Fatal("ByRef interface argument did not reach host as caller storage reference")
	}
}


// automationPipelineDispatchHost models the Automation adapter boundary:
// the interpreter supplies a DispatchRequest with caller-owned references,
// the adapter binds those references to Automation cells, and successful
// invocation publishes the final cell values through WriteBack.
type automationPipelineDispatchHost struct {
	failAfterCellMutation bool
	requests              []runtime.DispatchRequest
}

func (*automationPipelineDispatchHost) VBATypeName() string { return "ConcreteHostWidget" }
func (*automationPipelineDispatchHost) ImplementsVBAType(name string) bool {
	return strings.EqualFold(name, "IWidget")
}

func (h *automationPipelineDispatchHost) InvokeDispatch(request runtime.DispatchRequest) (runtime.Variant, error) {
	h.requests = append(h.requests, request)
	if !strings.EqualFold(request.MemberName, "Mutate") {
		return runtime.Variant{}, ErrUnsupportedMember
	}
	set, err := runtime.BindAutomationDispatchReferences(
		request.Arguments,
		[]runtime.AutomationVARTYPE{runtime.AutomationVTI4},
	)
	if err != nil {
		return runtime.Variant{}, err
	}
	cell := set.ByArgument[0].Cell
	current, _, err := cell.Read()
	if err != nil {
		_ = set.Discard()
		return runtime.Variant{}, err
	}
	value, ok := current.Value.(int32)
	if !ok {
		_ = set.Discard()
		return runtime.Variant{}, fmt.Errorf("Automation cell payload = %T, want int32", current.Value)
	}
	if err := cell.Write(runtime.AutomationValue{VARTYPE: runtime.AutomationVTI4, Value: value + 100}); err != nil {
		_ = set.Discard()
		return runtime.Variant{}, err
	}
	if h.failAfterCellMutation {
		if err := set.Discard(); err != nil {
			return runtime.Variant{}, err
		}
		return runtime.Variant{}, fmt.Errorf("simulated native Invoke failure after modifying temporary ByRef cell")
	}
	if err := set.WriteBack(); err != nil {
		return runtime.Variant{}, err
	}
	return runtime.Empty(), nil
}

func TestExternalInterfaceDispatchRunsAutomationByRefWriteBackPipeline(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerExternalInterfaceDispatchFixture(t, ctx)
	host := &automationPipelineDispatchHost{}
	view, err := ctx.QueryExternalInterface(runtime.ObjectValue(host), "IWidget")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("widget", view); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("widget.Mutate counter")); err != nil {
		t.Fatalf("execute Automation-backed external call: %v", err)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Int64(); value != 107 {
		t.Fatalf("counter after Automation write-back = %v, want 107", got)
	}
	if len(host.requests) != 1 || len(host.requests[0].Arguments) != 1 {
		t.Fatalf("captured dispatch requests = %#v, want one request with one argument", host.requests)
	}
	argument := host.requests[0].Arguments[0]
	if !argument.ByReference || argument.Reference == nil || argument.AutomationType != runtime.AutomationVTI4 {
		t.Fatalf("Automation ByRef metadata not preserved through interpreter: %#v", argument)
	}
}

func TestExternalInterfaceDispatchDoesNotPublishAutomationCellOnInvokeFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerExternalInterfaceDispatchFixture(t, ctx)
	host := &automationPipelineDispatchHost{failAfterCellMutation: true}
	view, err := ctx.QueryExternalInterface(runtime.ObjectValue(host), "IWidget")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("widget", view); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("counter", runtime.Long(7)); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("widget.Mutate counter")); err == nil {
		t.Fatal("expected simulated Invoke failure")
	}
	got, err := ctx.Evaluate(parseExpressionForContext("counter"))
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Int64(); value != 7 {
		t.Fatalf("counter after failed Invoke = %v, want unchanged 7", got)
	}
}

func TestExternalInterfacePropertySetRejectsScalarBeforeHostDispatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	registerExternalInterfaceDispatchFixture(t, ctx)

	host := &externalInterfaceDispatchHost{}
	view, err := ctx.QueryExternalInterface(runtime.ObjectValue(host), "IWidget")
	if err != nil {
		t.Fatalf("query host interface: %v", err)
	}
	if err := ctx.DeclareVariable("widget", view); err != nil {
		t.Fatal(err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set widget.Child = 42")); err == nil {
		t.Fatal("expected Property Set with a scalar RHS to fail")
	}
	if len(host.requests) != 0 {
		t.Fatalf("invalid Property Set reached host dispatch: %#v", host.requests)
	}
}


type externalInterfaceLeaseFixture struct {
	retains int
	releases int
}

type externalInterfaceLeaseFixtureLease struct {
	owner *externalInterfaceLeaseFixture
	closed bool
}

func (*externalInterfaceLeaseFixture) VBATypeName() string { return "LeaseHost" }
func (*externalInterfaceLeaseFixture) ImplementsVBAType(name string) bool {
	return strings.EqualFold(name, "ILeaseHost")
}
func (h *externalInterfaceLeaseFixture) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	h.retains++
	return &externalInterfaceLeaseFixtureLease{owner: h}, nil
}
func (l *externalInterfaceLeaseFixtureLease) Close() error {
	if l == nil || l.closed {
		return nil
	}
	l.closed = true
	l.owner.releases++
	return nil
}

func TestExternalInterfaceViewRetainsUnderlyingHostObjectReference(t *testing.T) {
	host := &externalInterfaceLeaseFixture{}
	view := &externalInterfaceView{instance: host, interfaceName: "ILeaseHost"}
	owned, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(view))
	if err != nil {
		t.Fatalf("clone projected Host interface ownership: %v", err)
	}
	if host.retains != 1 || host.releases != 0 {
		t.Fatalf("Host lease counts after clone = retain:%d release:%d, want 1/0", host.retains, host.releases)
	}
	if err := runtime.CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("release projected Host interface ownership: %v", err)
	}
	if host.retains != 1 || host.releases != 1 {
		t.Fatalf("Host lease counts after release = retain:%d release:%d, want 1/1", host.retains, host.releases)
	}
}

func TestExternalInterfaceViewKeepsBorrowedHostCompatibility(t *testing.T) {
	view := &externalInterfaceView{instance: &externalInterfaceDispatchHost{}, interfaceName: "IWidget"}
	owned, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(view))
	if err != nil {
		t.Fatalf("clone borrowed Host interface ownership: %v", err)
	}
	if err := runtime.CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("release borrowed Host interface ownership: %v", err)
	}
}


type externalInterfaceCloneFixture struct {
	state *externalInterfaceCloneState
}

type externalInterfaceCloneState struct {
	clones int
	closes int
	closeFailures int
	closeEntered chan struct{}
	closeResume chan struct{}
}

func (*externalInterfaceCloneFixture) VBATypeName() string { return "CloneHost" }
func (*externalInterfaceCloneFixture) ImplementsVBAType(name string) bool {
	return strings.EqualFold(name, "ICloneHost")
}
func (h *externalInterfaceCloneFixture) CloneAutomationObjectReference() (runtime.Object, error) {
	h.state.clones++
	return &externalInterfaceCloneFixture{state: h.state}, nil
}
func (h *externalInterfaceCloneFixture) Close() error {
	h.state.closes++
	if h.state.closeEntered != nil && h.state.closes == 1 {
		close(h.state.closeEntered)
		<-h.state.closeResume
	}
	if h.state.closeFailures > 0 {
		h.state.closeFailures--
		return errors.New("transient Host clone close failure")
	}
	return nil
}

func TestExternalInterfaceViewPreservesAutomationCloneOwnership(t *testing.T) {
	state := &externalInterfaceCloneState{}
	host := &externalInterfaceCloneFixture{state: state}
	view := &externalInterfaceView{instance: host, interfaceName: "ICloneHost"}
	owned, err := runtime.CloneOwnedObjectReferences(runtime.ObjectValue(view))
	if err != nil {
		t.Fatalf("clone projected Automation Host reference: %v", err)
	}
	if state.clones != 1 || state.closes != 0 {
		t.Fatalf("Automation clone counts after clone = clones:%d closes:%d, want 1/0", state.clones, state.closes)
	}
	if err := runtime.CloseOwnedObjectReferences(owned); err != nil {
		t.Fatalf("release projected Automation Host reference: %v", err)
	}
	if state.clones != 1 || state.closes != 1 {
		t.Fatalf("Automation clone counts after release = clones:%d closes:%d, want 1/1", state.clones, state.closes)
	}
}


func TestExternalInterfaceCloneLeaseRetriesFailedClose(t *testing.T) {
	state := &externalInterfaceCloneState{closeFailures: 1}
	view := &externalInterfaceView{
		instance: &externalInterfaceCloneFixture{state: state},
		interfaceName: "ICloneHost",
	}
	lease, err := view.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain external interface clone: %v", err)
	}
	if err := lease.Close(); err == nil {
		t.Fatal("first clone Close unexpectedly succeeded")
	}
	if state.closes != 1 {
		t.Fatalf("Host clone Close attempts after failure = %d, want 1", state.closes)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("retry clone Close: %v", err)
	}
	if state.closes != 2 {
		t.Fatalf("Host clone Close attempts after retry = %d, want 2", state.closes)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent clone Close: %v", err)
	}
	if state.closes != 2 {
		t.Fatalf("Host clone Close attempts after idempotent close = %d, want 2", state.closes)
	}
}


func TestExternalInterfaceCloneLeaseSerializesConcurrentClose(t *testing.T) {
	state := &externalInterfaceCloneState{
		closeEntered: make(chan struct{}),
		closeResume: make(chan struct{}),
	}
	view := &externalInterfaceView{
		instance: &externalInterfaceCloneFixture{state: state},
		interfaceName: "ICloneHost",
	}
	lease, err := view.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain external interface clone: %v", err)
	}
	first := make(chan error, 1)
	second := make(chan error, 1)
	go func() { first <- lease.Close() }()
	select {
	case <-state.closeEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("first Close did not enter Host cleanup")
	}
	go func() { second <- lease.Close() }()
	// A concurrent Close is rejected with the in-progress sentinel rather than
	// blocking until the first Host cleanup finishes.
	select {
	case err := <-second:
		if !errors.Is(err, runtime.ErrObjectReferenceReleaseInProgress) {
			t.Fatalf("concurrent Close error = %v, want ErrObjectReferenceReleaseInProgress", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("concurrent Close did not return while first cleanup was blocked")
	}
	close(state.closeResume)
	if err := <-first; err != nil {
		t.Fatalf("first Close: %v", err)
	}
	// The rejected attempt leaves the lease retryable; a completed close is
	// simply idempotent.
	if err := lease.Close(); err != nil {
		t.Fatalf("Close after completed cleanup: %v", err)
	}
	if state.closes != 1 {
		t.Fatalf("Host clone Close calls = %d, want exactly 1", state.closes)
	}
}
