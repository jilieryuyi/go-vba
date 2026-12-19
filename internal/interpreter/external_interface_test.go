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

// Source: internal/interpreter/external_interface_clone_panic_concurrency_test.go
type panicWhileBlockedCloneState struct {
	closes     int
	entered    chan struct{}
	resume     chan struct{}
	panicFirst bool
}

type panicWhileBlockedCloneHost struct {
	state *panicWhileBlockedCloneState
}

func (*panicWhileBlockedCloneHost) VBATypeName() string { return "BlockedPanicCloneHost" }
func (*panicWhileBlockedCloneHost) ImplementsVBAType(name string) bool {
	return name == "IBlockedPanicCloneHost"
}
func (h *panicWhileBlockedCloneHost) CloneAutomationObjectReference() (runtime.Object, error) {
	return &panicWhileBlockedCloneHost{state: h.state}, nil
}
func (h *panicWhileBlockedCloneHost) Close() error {
	h.state.closes++
	if h.state.closes == 1 {
		close(h.state.entered)
		<-h.state.resume
		if h.state.panicFirst {
			panic("blocked clone close panic")
		}
	}
	return nil
}

func TestExternalInterfaceCloneLeaseConcurrentCloseReturnsRetryableError(t *testing.T) {
	state := &panicWhileBlockedCloneState{
		entered:    make(chan struct{}),
		resume:     make(chan struct{}),
		panicFirst: true,
	}
	view := &externalInterfaceView{
		instance:      &panicWhileBlockedCloneHost{state: state},
		interfaceName: "IBlockedPanicCloneHost",
	}
	lease, err := view.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain external clone: %v", err)
	}

	firstDone := make(chan any, 1)
	go func() {
		defer func() { firstDone <- recover() }()
		_ = lease.Close()
	}()
	select {
	case <-state.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first Close did not enter Host callback")
	}

	if err := lease.Close(); err != runtime.ErrObjectReferenceReleaseInProgress {
		t.Fatalf("concurrent Close error = %v, want ErrObjectReferenceReleaseInProgress", err)
	}
	close(state.resume)

	select {
	case recovered := <-firstDone:
		if recovered != "blocked clone close panic" {
			t.Fatalf("first Close panic = %v, want original payload", recovered)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first Close did not unwind")
	}

	if err := lease.Close(); err != nil {
		t.Fatalf("retry Close after panic: %v", err)
	}
	if state.closes != 2 {
		t.Fatalf("Host Close calls = %d, want 2 (panic then successful retry)", state.closes)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if state.closes != 2 {
		t.Fatalf("Host Close calls after idempotent Close = %d, want 2", state.closes)
	}
}

type reentrantCloneCloseState struct {
	lease  runtime.ObjectReferenceLease
	closes int
	nested error
}

type reentrantCloneCloseHost struct {
	state *reentrantCloneCloseState
}

func (*reentrantCloneCloseHost) VBATypeName() string { return "ReentrantCloneCloseHost" }
func (*reentrantCloneCloseHost) ImplementsVBAType(name string) bool {
	return name == "IReentrantCloneCloseHost"
}
func (h *reentrantCloneCloseHost) CloneAutomationObjectReference() (runtime.Object, error) {
	return &reentrantCloneCloseHost{state: h.state}, nil
}
func (h *reentrantCloneCloseHost) Close() error {
	h.state.closes++
	h.state.nested = h.state.lease.Close()
	return nil
}

func TestExternalInterfaceCloneLeaseReentrantCloseDoesNotDeadlock(t *testing.T) {
	state := &reentrantCloneCloseState{}
	view := &externalInterfaceView{
		instance:      &reentrantCloneCloseHost{state: state},
		interfaceName: "IReentrantCloneCloseHost",
	}
	lease, err := view.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain external clone: %v", err)
	}
	state.lease = lease

	done := make(chan error, 1)
	go func() { done <- lease.Close() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("outer Close: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("reentrant Host Close deadlocked on the same clone lease")
	}
	if state.nested != runtime.ErrObjectReferenceReleaseInProgress {
		t.Fatalf("reentrant Close error = %v, want ErrObjectReferenceReleaseInProgress", state.nested)
	}
	if state.closes != 1 {
		t.Fatalf("Host Close calls = %d, want exactly 1", state.closes)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if state.closes != 1 {
		t.Fatalf("Host Close calls after idempotent Close = %d, want 1", state.closes)
	}
}


type retryErrorCloneState struct {
	closes int
}

type retryErrorCloneHost struct {
	state *retryErrorCloneState
}

func (*retryErrorCloneHost) VBATypeName() string { return "RetryErrorCloneHost" }
func (*retryErrorCloneHost) ImplementsVBAType(name string) bool {
	return name == "IRetryErrorCloneHost"
}
func (h *retryErrorCloneHost) CloneAutomationObjectReference() (runtime.Object, error) {
	return &retryErrorCloneHost{state: h.state}, nil
}
func (h *retryErrorCloneHost) Close() error {
	h.state.closes++
	if h.state.closes == 1 {
		return errors.New("transient Host close failure")
	}
	return nil
}

func TestExternalInterfaceCloneLeaseRestoresRetryabilityAfterCloseError(t *testing.T) {
	state := &retryErrorCloneState{}
	view := &externalInterfaceView{
		instance:      &retryErrorCloneHost{state: state},
		interfaceName: "IRetryErrorCloneHost",
	}
	lease, err := view.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain external clone: %v", err)
	}

	if err := lease.Close(); err == nil || err.Error() != "transient Host close failure" {
		t.Fatalf("first Close error = %v, want transient Host close failure", err)
	}
	if state.closes != 1 {
		t.Fatalf("Host Close attempts after first error = %d, want 1", state.closes)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("retry Close after error: %v", err)
	}
	if state.closes != 2 {
		t.Fatalf("Host Close attempts after retry = %d, want 2", state.closes)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent Close after retry: %v", err)
	}
	if state.closes != 2 {
		t.Fatalf("Host Close attempts after completion = %d, want 2", state.closes)
	}
}


type nilPanicCloneState struct {
	closes int
}

type nilPanicCloneHost struct {
	state *nilPanicCloneState
}

func (*nilPanicCloneHost) VBATypeName() string { return "NilPanicCloneHost" }
func (*nilPanicCloneHost) ImplementsVBAType(name string) bool {
	return name == "INilPanicCloneHost"
}
func (h *nilPanicCloneHost) CloneAutomationObjectReference() (runtime.Object, error) {
	return &nilPanicCloneHost{state: h.state}, nil
}
func (h *nilPanicCloneHost) Close() error {
	h.state.closes++
	if h.state.closes == 1 {
		panic(nil)
	}
	return nil
}

func TestExternalInterfaceCloneLeaseRestoresRetryabilityAfterNilPanic(t *testing.T) {
	state := &nilPanicCloneState{}
	view := &externalInterfaceView{
		instance:      &nilPanicCloneHost{state: state},
		interfaceName: "INilPanicCloneHost",
	}
	lease, err := view.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain external clone: %v", err)
	}

	didPanic := false
	func() {
		completed := false
		defer func() {
			if !completed {
				didPanic = true
				_ = recover()
			}
		}()
		_ = lease.Close()
		completed = true
	}()
	if !didPanic {
		t.Fatal("first Close did not propagate panic(nil)")
	}
	if state.closes != 1 {
		t.Fatalf("Host Close attempts after panic(nil) = %d, want 1", state.closes)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("retry Close after panic(nil): %v", err)
	}
	if state.closes != 2 {
		t.Fatalf("Host Close attempts after retry = %d, want 2", state.closes)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent Close: %v", err)
	}
	if state.closes != 2 {
		t.Fatalf("Host Close attempts after completion = %d, want 2", state.closes)
	}
}


type externalInterfaceTokenLeaseState struct {
	closes int
}

type externalInterfaceTokenLease struct {
	state *externalInterfaceTokenLeaseState
}

func (lease *externalInterfaceTokenLease) Close() error {
	lease.state.closes++
	return nil
}

type tokenAwareExternalInterfaceHost struct {
	state       *externalInterfaceTokenLeaseState
	received    *runtime.ObjectReferenceOwnerToken
	tokenCalls  int
	legacyCalls int
}

func (*tokenAwareExternalInterfaceHost) VBATypeName() string { return "TokenAwareExternalInterfaceHost" }
func (*tokenAwareExternalInterfaceHost) ImplementsVBAType(name string) bool {
	return name == "ITokenAwareExternalInterfaceHost"
}
func (host *tokenAwareExternalInterfaceHost) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	host.legacyCalls++
	return &externalInterfaceTokenLease{state: host.state}, nil
}
func (host *tokenAwareExternalInterfaceHost) RetainObjectReferenceFor(owner *runtime.ObjectReferenceOwnerToken) (runtime.ObjectReferenceLease, error) {
	host.tokenCalls++
	host.received = owner
	return &externalInterfaceTokenLease{state: host.state}, nil
}

type legacyExternalInterfaceOwnerHost struct {
	state *externalInterfaceTokenLeaseState
}

func (*legacyExternalInterfaceOwnerHost) VBATypeName() string { return "LegacyExternalInterfaceOwnerHost" }
func (*legacyExternalInterfaceOwnerHost) ImplementsVBAType(name string) bool {
	return name == "ILegacyExternalInterfaceOwnerHost"
}
func (host *legacyExternalInterfaceOwnerHost) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &externalInterfaceTokenLease{state: host.state}, nil
}

func TestExternalInterfaceViewForwardsOwnerTokenAndTracksLease(t *testing.T) {
	state := &externalInterfaceTokenLeaseState{}
	host := &tokenAwareExternalInterfaceHost{state: state}
	view := &externalInterfaceView{instance: host, interfaceName: "ITokenAwareExternalInterfaceHost"}
	token := runtime.NewObjectReferenceOwnerToken()

	cloned, err := runtime.CloneOwnedObjectReferencesFor(runtime.ObjectValue(view), token)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferencesFor projected interface: %v", err)
	}
	if host.tokenCalls != 1 || host.legacyCalls != 0 {
		t.Fatalf("Host retain calls = token %d, legacy %d; want 1/0", host.tokenCalls, host.legacyCalls)
	}
	if host.received != token {
		t.Fatal("projected interface did not forward the receiving owner token")
	}
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("owner token status after retain = (closed %v, active %d), want (false, 1)", closed, active)
	}
	if err := runtime.CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("CloseOwnedObjectReferences: %v", err)
	}
	if closed, active := token.Status(); closed || active != 0 {
		t.Fatalf("owner token status after release = (closed %v, active %d), want (false, 0)", closed, active)
	}
	if state.closes != 1 {
		t.Fatalf("Host lease Close calls = %d, want 1", state.closes)
	}
}

func TestExternalInterfaceViewLegacyOwnerLeaseIsTrackedByReceivingToken(t *testing.T) {
	state := &externalInterfaceTokenLeaseState{}
	host := &legacyExternalInterfaceOwnerHost{state: state}
	view := &externalInterfaceView{instance: host, interfaceName: "ILegacyExternalInterfaceOwnerHost"}
	token := runtime.NewObjectReferenceOwnerToken()

	cloned, err := runtime.CloneOwnedObjectReferencesFor(runtime.ObjectValue(view), token)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferencesFor legacy projected interface: %v", err)
	}
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("owner token status after legacy retain = (closed %v, active %d), want (false, 1)", closed, active)
	}
	if err := runtime.CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("CloseOwnedObjectReferences legacy lease: %v", err)
	}
	if closed, active := token.Status(); closed || active != 0 {
		t.Fatalf("owner token status after legacy release = (closed %v, active %d), want (false, 0)", closed, active)
	}
	if state.closes != 1 {
		t.Fatalf("legacy Host lease Close calls = %d, want 1", state.closes)
	}
}


func TestNestedExternalInterfaceViewsPreserveOwnerTokenIdentity(t *testing.T) {
	state := &externalInterfaceTokenLeaseState{}
	host := &tokenAwareExternalInterfaceHost{state: state}
	inner := &externalInterfaceView{
		instance:      host,
		interfaceName: "ITokenAwareExternalInterfaceHost",
	}
	outer := &externalInterfaceView{
		instance:      inner,
		interfaceName: "INestedTokenAwareExternalInterfaceHost",
	}
	token := runtime.NewObjectReferenceOwnerToken()

	cloned, err := runtime.CloneOwnedObjectReferencesFor(runtime.ObjectValue(outer), token)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferencesFor nested projected interface: %v", err)
	}
	if host.tokenCalls != 1 || host.legacyCalls != 0 {
		t.Fatalf("Host retain calls = token %d, legacy %d; want 1/0", host.tokenCalls, host.legacyCalls)
	}
	if host.received != token {
		t.Fatal("nested interface projection changed the receiving owner token")
	}
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("owner token status after nested retain = (closed %v, active %d), want (false, 1)", closed, active)
	}
	if err := runtime.CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("CloseOwnedObjectReferences nested projection: %v", err)
	}
	if closed, active := token.Status(); closed || active != 0 {
		t.Fatalf("owner token status after nested release = (closed %v, active %d), want (false, 0)", closed, active)
	}
	if state.closes != 1 {
		t.Fatalf("Host lease Close calls = %d, want 1", state.closes)
	}
}

// Source: internal/interpreter/external_interface_clone_panic_retry_test.go
type panicOnceExternalCloneState struct {
	clones int
	closes int
	panics int
}

type panicOnceExternalCloneHost struct {
	state *panicOnceExternalCloneState
}

func (*panicOnceExternalCloneHost) VBATypeName() string { return "PanicCloneHost" }
func (*panicOnceExternalCloneHost) ImplementsVBAType(name string) bool {
	return name == "IPanicCloneHost"
}
func (h *panicOnceExternalCloneHost) CloneAutomationObjectReference() (runtime.Object, error) {
	h.state.clones++
	return &panicOnceExternalCloneHost{state: h.state}, nil
}
func (h *panicOnceExternalCloneHost) Close() error {
	h.state.closes++
	if h.state.panics > 0 {
		h.state.panics--
		panic("transient clone cleanup panic")
	}
	return nil
}

func TestExternalInterfaceCloneLeaseRestoresRetryabilityAfterClosePanic(t *testing.T) {
	state := &panicOnceExternalCloneState{panics: 1}
	view := &externalInterfaceView{
		instance:      &panicOnceExternalCloneHost{state: state},
		interfaceName: "IPanicCloneHost",
	}
	lease, err := view.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain external interface clone: %v", err)
	}
	if state.clones != 1 {
		t.Fatalf("Automation clone count = %d, want 1", state.clones)
	}

	func() {
		defer func() {
			if got := recover(); got != "transient clone cleanup panic" {
				t.Fatalf("Close panic = %v, want original panic payload", got)
			}
		}()
		_ = lease.Close()
	}()

	if state.closes != 1 {
		t.Fatalf("Host Close attempts after panic = %d, want 1", state.closes)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("retry Close after panic: %v", err)
	}
	if state.closes != 2 {
		t.Fatalf("Host Close attempts after retry = %d, want 2", state.closes)
	}
	if err := lease.Close(); err != nil {
		t.Fatalf("idempotent Close after retry: %v", err)
	}
	if state.closes != 2 {
		t.Fatalf("Host Close attempts after completion = %d, want 2", state.closes)
	}
	if state.clones != 1 {
		t.Fatalf("Automation clone count changed during retry: %d", state.clones)
	}
}

// Source: internal/interpreter/external_interface_dispatch_test.go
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

// Source: internal/interpreter/external_interface_identity_test.go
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
	if !ok {
		t.Fatalf("second view %T does not expose ObjectTypeProvider", object)
	}
	if got := typed.VBATypeName(); got != "IBeta" {
		t.Fatalf("second view type = %q, want IBeta", got)
	}
	identity, ok := object.(interface{ VBATypeIdentity() string })
	if !ok {
		t.Fatalf("second view %T does not expose VBATypeIdentity", object)
	}
	if got := identity.VBATypeIdentity(); got != "host-project|HostAutomationObject" {
		t.Fatalf("host type identity = %q, want forwarded concrete identity", got)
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

func TestQueryExternalInterfaceFullyUnwrapsNestedViewsAndTrimsName(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	host := &externalInterfaceIdentityHost{id: "nested-query"}
	inner := &externalInterfaceView{instance: host, interfaceName: "IAlpha"}
	outer := &externalInterfaceView{instance: inner, interfaceName: "IAlpha"}

	view, err := ctx.QueryExternalInterface(runtime.ObjectValue(outer), "  IBeta  ")
	if err != nil {
		t.Fatalf("query IBeta through nested views: %v", err)
	}
	object, err := view.Object()
	if err != nil {
		t.Fatal(err)
	}
	projected, ok := object.(*externalInterfaceView)
	if !ok {
		t.Fatalf("query returned %T, want external interface view", object)
	}
	if projected.interfaceName != "IBeta" {
		t.Fatalf("projected interface name = %q, want IBeta", projected.interfaceName)
	}
	if projected.instance != host {
		t.Fatalf("projection retained intermediate wrapper %T; want original host object", projected.instance)
	}
}

func TestQueryExternalInterfaceRejectsCyclicAndDisposedNestedViews(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	host := &externalInterfaceIdentityHost{id: "cycle"}
	first := &externalInterfaceView{instance: host, interfaceName: "IAlpha"}
	second := &externalInterfaceView{instance: first, interfaceName: "IBeta"}
	first.instance = second

	if _, err := ctx.QueryExternalInterface(runtime.ObjectValue(first), "IOther"); err != ErrObjectDisposed {
		t.Fatalf("cyclic external view error = %v, want ErrObjectDisposed", err)
	}

	disposed := &externalInterfaceView{interfaceName: "IBeta"}
	outer := &externalInterfaceView{instance: disposed, interfaceName: "IAlpha"}
	if _, err := ctx.QueryExternalInterface(runtime.ObjectValue(outer), "IOther"); err != ErrObjectDisposed {
		t.Fatalf("nested disposed view error = %v, want ErrObjectDisposed", err)
	}
}


type interfaceSpecificIdentityHost struct {
	externalInterfaceIdentityHost
}
func (h *interfaceSpecificIdentityHost) VBAInterfaceTypeIdentity(name string) string {
	switch normalizeIdentifier(name) {
	case "ialpha":
		return (typelib.TypeIdentity{
			Library: typelib.Identity{GUID: "{INTERFACE-LIB}", Version: "1.0", LCID: "0"},
			GUID: "{I-ALPHA}", Name: "IAlpha", Kind: typelib.KindDispatch,
		}).Key()
	case "ibeta":
		return (typelib.TypeIdentity{
			Library: typelib.Identity{GUID: "{INTERFACE-LIB}", Version: "1.0", LCID: "0"},
			GUID: "{I-BETA}", Name: "IBeta", Kind: typelib.KindDispatch,
		}).Key()
	default:
		return ""
	}
}

func TestExternalInterfaceViewUsesProjectedInterfaceIdentityForDispatchLookup(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	host := &interfaceSpecificIdentityHost{}
	library := &typelib.Library{
		Identity: typelib.Identity{GUID: "{INTERFACE-LIB}", Version: "1.0", LCID: "0"},
		Name: "InterfaceLibrary",
		Types: []typelib.Type{
			{Name: "IAlpha", GUID: "{I-ALPHA}", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Run", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
			}},
			{Name: "IBeta", GUID: "{I-BETA}", Kind: typelib.KindDispatch, Members: []typelib.Member{
				{Name: "Run", Kind: typelib.MemberMethod, InvokeKind: typelib.InvokeMethod},
			}},
		},
	}
	for i := range library.Types {
		symbol := &semantic.Symbol{
			Name: "Run", Kind: semantic.ExternalMemberSymbol,
			ExternalLibrary: library, ExternalType: &library.Types[i],
			ExternalMember: &library.Types[i].Members[0],
		}
		if err := ctx.RegisterExternalMemberBinding(symbol); err != nil {
			t.Fatalf("register %s.Run: %v", library.Types[i].Name, err)
		}
	}
	projected, err := ctx.QueryExternalInterface(runtime.ObjectValue(host), "IAlpha")
	if err != nil {
		t.Fatalf("query IAlpha: %v", err)
	}
	object, err := projected.Object()
	if err != nil {
		t.Fatal(err)
	}
	bound := ctx.registeredExternalMember(object, "Run", typelib.InvokeMethod)
	if bound == nil || bound.TypeName != "IAlpha" {
		t.Fatalf("projected interface resolved binding %#v, want IAlpha.Run", bound)
	}
}

func TestExternalPropertyReferenceIdentityRetainsHostPointer(t *testing.T) {
	first := &externalInterfaceIdentityHost{id: "first"}
	second := &externalInterfaceIdentityHost{id: "second"}

	firstIdentity := externalPropertyReferenceIdentity(first, nil, "Value", nil)
	reconstructed := externalPropertyReferenceIdentity(first, nil, "value", nil)
	secondIdentity := externalPropertyReferenceIdentity(second, nil, "Value", nil)

	firstKey, ok := firstIdentity.(externalPropertyReferenceKey)
	if !ok {
		t.Fatalf("first identity type = %T, want externalPropertyReferenceKey", firstIdentity)
	}
	receiver, ok := firstKey.receiver.(externalPointerObjectIdentityKey)
	if !ok {
		t.Fatalf("receiver identity type = %T, want externalPointerObjectIdentityKey", firstKey.receiver)
	}
	if receiver.object != first {
		t.Fatal("pointer identity key must retain the actual Host object")
	}
	if firstIdentity != reconstructed {
		t.Fatal("reconstructed property location for the same Host object must have equal identity")
	}
	if firstIdentity == secondIdentity {
		t.Fatal("different Host objects must not share property storage identity")
	}
}

func TestExternalVariantArgumentIdentityCanonicalizesArraysAndUDTs(t *testing.T) {
	arrayA, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: -2, Upper: 0}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	arrayClone := arrayA.Clone()
	arrayIdentity, ok := externalVariantArgumentIdentity(arrayA)
	if !ok { t.Fatal("array identity unexpectedly unavailable") }
	cloneIdentity, ok := externalVariantArgumentIdentity(arrayClone)
	if !ok || cloneIdentity != arrayIdentity {
		t.Fatalf("cloned array identity = (%q, %v), want %q", cloneIdentity, ok, arrayIdentity)
	}
	otherBounds, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 2}}, runtime.Long(0))
	if err != nil { t.Fatal(err) }
	otherIdentity, ok := externalVariantArgumentIdentity(otherBounds)
	if !ok || otherIdentity == arrayIdentity {
		t.Fatal("arrays with different lower bounds must have different identities")
	}

	udt := runtime.UserDefinedValueWithIdentity("Record", "ProjectA.Module.Record", map[string]runtime.Variant{
		"Value": runtime.Long(42),
		"Items": arrayA,
	})
	udtClone := udt.Clone()
	udtIdentity, ok := externalVariantArgumentIdentity(udt)
	if !ok { t.Fatal("UDT identity unexpectedly unavailable") }
	udtCloneIdentity, ok := externalVariantArgumentIdentity(udtClone)
	if !ok || udtCloneIdentity != udtIdentity {
		t.Fatalf("cloned UDT identity = (%q, %v), want %q", udtCloneIdentity, ok, udtIdentity)
	}
	otherUDT := runtime.UserDefinedValueWithIdentity("Record", "ProjectB.Module.Record", map[string]runtime.Variant{
		"Value": runtime.Long(42),
		"Items": arrayA,
	})
	otherUDTIdentity, ok := externalVariantArgumentIdentity(otherUDT)
	if !ok || otherUDTIdentity == udtIdentity {
		t.Fatal("same-named UDT declarations from different projects must have different identities")
	}
}

func TestExternalVariantArgumentIdentityRejectsNestedObjectValues(t *testing.T) {
	host := &externalInterfaceIdentityHost{id: "nested-object"}
	udt := runtime.UserDefinedValue("Record", map[string]runtime.Variant{
		"Child": runtime.ObjectValue(host),
	})
	if identity, ok := externalVariantArgumentIdentity(udt); ok || identity != "" {
		t.Fatalf("UDT containing an object must not receive guessed value identity %q", identity)
	}
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 1, Upper: 1}}, runtime.ObjectValue(host))
	if err != nil { t.Fatal(err) }
	if identity, ok := externalVariantArgumentIdentity(array); ok || identity != "" {
		t.Fatalf("array containing an object must not receive guessed value identity %q", identity)
	}
}

func TestExternalPropertyReferenceIdentityCanonicalizesInterfaceViews(t *testing.T) {
	host := &externalInterfaceIdentityHost{id: "shared-property"}
	alpha := &externalInterfaceView{instance: host, interfaceName: "IAlpha"}
	beta := &externalInterfaceView{instance: host, interfaceName: "IBeta"}
	nested := &externalInterfaceView{instance: alpha, interfaceName: "IBeta"}

	concreteIdentity := externalPropertyReferenceIdentity(host, nil, "Value", nil)
	alphaIdentity := externalPropertyReferenceIdentity(alpha, nil, "value", nil)
	betaIdentity := externalPropertyReferenceIdentity(beta, nil, "VALUE", nil)
	nestedIdentity := externalPropertyReferenceIdentity(nested, nil, "Value", nil)

	for label, identity := range map[string]any{
		"alpha view": alphaIdentity,
		"beta view": betaIdentity,
		"nested view": nestedIdentity,
	} {
		if identity == nil || identity != concreteIdentity {
			t.Errorf("%s identity = %#v, want concrete Host property identity %#v", label, identity, concreteIdentity)
		}
	}
}

type externalValueIdentityHostA struct{}
type externalValueIdentityHostB struct{}

func (externalValueIdentityHostA) VBATypeName() string { return "ValueHost" }
func (externalValueIdentityHostA) VBATypeIdentity() string { return "value-host" }
func (externalValueIdentityHostA) ImplementsVBAType(string) bool { return true }
func (externalValueIdentityHostA) HostObjectIdentity() string { return "shared-adapter-key" }
func (externalValueIdentityHostA) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func (externalValueIdentityHostB) VBATypeName() string { return "ValueHost" }
func (externalValueIdentityHostB) VBATypeIdentity() string { return "value-host" }
func (externalValueIdentityHostB) ImplementsVBAType(string) bool { return true }
func (externalValueIdentityHostB) HostObjectIdentity() string { return "shared-adapter-key" }
func (externalValueIdentityHostB) InvokeDispatch(runtime.DispatchRequest) (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func TestExternalPropertyReferenceIdentityScopesAdapterKeyByConcreteType(t *testing.T) {
	first := externalPropertyReferenceIdentity(externalValueIdentityHostA{}, nil, "Value", nil)
	sameType := externalPropertyReferenceIdentity(externalValueIdentityHostA{}, nil, "value", nil)
	otherType := externalPropertyReferenceIdentity(externalValueIdentityHostB{}, nil, "Value", nil)

	if first == nil || first != sameType {
		t.Fatalf("same concrete adapter type identities differ: %#v vs %#v", first, sameType)
	}
	if first == otherType {
		t.Fatal("equal adapter keys from different concrete Host types must not alias")
	}
}

// Source: internal/interpreter/external_interface_inheritance_cycle_test.go
func TestRegisterExternalTypeLibraryRejectsInterfaceInheritanceCycleAtomically(t *testing.T) {
	identity := typelib.Identity{GUID: "{INTERFACE-INHERITANCE-CYCLE}", Version: "1.0", LCID: "0"}
	library := &typelib.Library{
		Identity: identity,
		Name: "InterfaceInheritanceCycle",
		Types: []typelib.Type{
			{Name: "IFirst", GUID: "{INTERFACE-CYCLE-FIRST}", Kind: typelib.KindInterface, BaseType: "ISecond"},
			{Name: "ISecond", GUID: "{INTERFACE-CYCLE-SECOND}", Kind: typelib.KindInterface, BaseType: "IFirst"},
		},
	}

	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	err := ctx.RegisterExternalTypeLibrary(library)
	if err == nil || !strings.Contains(err.Error(), "cyclic external object type inheritance") {
		t.Fatalf("registration error = %v, want interface inheritance cycle error", err)
	}
	if len(ctx.externalTypeDefinitionsByIdentity) != 0 || len(ctx.externalObjectBasesByIdentity) != 0 {
		t.Fatalf("rejected inheritance cycle leaked registry state: definitions=%d bases=%d",
			len(ctx.externalTypeDefinitionsByIdentity), len(ctx.externalObjectBasesByIdentity))
	}

	// The same library identity remains available after the failed transaction.
	retry := &typelib.Library{
		Identity: identity,
		Name: "InterfaceInheritanceCycle",
		Types: []typelib.Type{{
			Name: "IHealthy", GUID: "{INTERFACE-CYCLE-HEALTHY}", Kind: typelib.KindInterface,
		}},
	}
	if err := ctx.RegisterExternalTypeLibrary(retry); err != nil {
		t.Fatalf("register clean library after rejected inheritance cycle: %v", err)
	}
}
