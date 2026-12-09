package interpreter

import (
	"fmt"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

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
	_ = fmt.Sprintf("%v", state)
}
