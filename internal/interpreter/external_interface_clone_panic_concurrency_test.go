package interpreter

import (
	"errors"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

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
