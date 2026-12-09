package runtime

import (
	"testing"
	"time"
)

type inFlightRetainOwner struct {
	entered chan struct{}
	resume  chan struct{}
}

type inFlightRetainLease struct{}

func (inFlightRetainLease) Close() error { return nil }

func (*inFlightRetainOwner) VBATypeName() string { return "InFlightRetainOwner" }
func (*inFlightRetainOwner) ImplementsVBAType(name string) bool {
	return name == "IInFlightRetainOwner"
}
func (owner *inFlightRetainOwner) RetainObjectReferenceFor(*ObjectReferenceOwnerToken) (ObjectReferenceLease, error) {
	close(owner.entered)
	<-owner.resume
	return inFlightRetainLease{}, nil
}

func TestOwnerTokenWaitsForInFlightRetainAcrossAdmissionClose(t *testing.T) {
	token := NewObjectReferenceOwnerToken()
	owner := &inFlightRetainOwner{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
	}
	done := token.Done()
	type cloneResult struct {
		value Variant
		err   error
	}
	result := make(chan cloneResult, 1)
	go func() {
		value, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token)
		result <- cloneResult{value: value, err: err}
	}()

	select {
	case <-owner.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Host retain callback did not start")
	}
	if outstanding := token.CloseAdmission(); outstanding != 1 {
		t.Fatalf("CloseAdmission outstanding count = %d, want 1 in-flight retain", outstanding)
	}
	select {
	case <-done:
		t.Fatal("owner Done closed while a pre-admission-close retain was in flight")
	default:
	}

	close(owner.resume)
	var cloned Variant
	select {
	case got := <-result:
		if got.err != nil {
			t.Fatalf("CloneOwnedObjectReferencesFor: %v", got.err)
		}
		cloned = got.value
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight retain did not complete")
	}
	if closed, active := token.Status(); !closed || active != 1 {
		t.Fatalf("owner token status after in-flight retain = (closed %v, active %d), want (true, 1)", closed, active)
	}
	select {
	case <-done:
		t.Fatal("owner Done closed before the acquired lease was released")
	default:
	}

	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("CloseOwnedObjectReferences: %v", err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("owner Done did not close after the lease was released")
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("owner token status after release = (closed %v, active %d), want (true, 0)", closed, active)
	}
}
