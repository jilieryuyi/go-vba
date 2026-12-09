package interpreter

import (
    "errors"
    "testing"
    "time"

    "github.com/jilieryuyi/go-vba/internal/runtime"
)

type panicWhileBlockedCloneState struct {
    closes int
    entered chan struct{}
    resume chan struct{}
    panicFirst bool
}

type panicWhileBlockedCloneHost struct { state *panicWhileBlockedCloneState }

func (*panicWhileBlockedCloneHost) VBATypeName() string { return "BlockedPanicCloneHost" }
func (*panicWhileBlockedCloneHost) ImplementsVBAType(name string) bool { return name == "IBlockedPanicCloneHost" }
func (h *panicWhileBlockedCloneHost) CloneAutomationObjectReference() (runtime.Object, error) {
    return &panicWhileBlockedCloneHost{state: h.state}, nil
}
func (h *panicWhileBlockedCloneHost) Close() error {
    h.state.closes++
    if h.state.closes == 1 {
        close(h.state.entered)
        <-h.state.resume
        if h.state.panicFirst { panic("blocked clone close panic") }
    }
    return nil
}

func TestExternalInterfaceCloneLeaseWaiterCanRetryAfterClosePanic(t *testing.T) {
    state := &panicWhileBlockedCloneState{entered: make(chan struct{}), resume: make(chan struct{}), panicFirst: true}
    view := &externalInterfaceView{instance: &panicWhileBlockedCloneHost{state: state}, interfaceName: "IBlockedPanicCloneHost"}
    lease, err := view.RetainObjectReference()
    if err != nil { t.Fatalf("retain external clone: %v", err) }

    firstDone := make(chan any, 1)
    go func() {
        defer func() { firstDone <- recover() }()
        _ = lease.Close()
    }()
    select {
    case <-state.entered:
    case <-time.After(2 * time.Second): t.Fatal("first Close did not enter Host callback")
    }

    secondDone := make(chan error, 1)
    go func() { secondDone <- lease.Close() }()
    select {
    case err := <-secondDone: t.Fatalf("waiting Close returned before first callback exited: %v", err)
    case <-time.After(25 * time.Millisecond):
    }
    close(state.resume)

    select {
    case recovered := <-firstDone:
        if recovered != "blocked clone close panic" { t.Fatalf("first Close panic = %v, want original payload", recovered) }
    case <-time.After(2 * time.Second): t.Fatal("first Close did not unwind")
    }
    select {
    case err := <-secondDone:
        if err != nil { t.Fatalf("waiting Close retry: %v", err) }
    case <-time.After(2 * time.Second): t.Fatal("waiting Close did not acquire lease after panic")
    }
    if state.closes != 2 { t.Fatalf("Host Close calls = %d, want 2 (panic then successful retry)", state.closes) }
    if err := lease.Close(); err != nil { t.Fatalf("idempotent Close: %v", err) }
    if state.closes != 2 { t.Fatalf("Host Close calls after idempotent Close = %d, want 2", state.closes) }
    _ = errors.New("keep errors imported")
}