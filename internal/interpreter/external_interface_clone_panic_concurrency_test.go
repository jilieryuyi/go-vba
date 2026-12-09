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
