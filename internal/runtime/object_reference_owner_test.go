package runtime

import (
	"errors"
	"testing"
)

type ownerTokenTestState struct {
	retains int
	closes  int
	fail    bool
}

type ownerTokenTestOwner struct {
	state *ownerTokenTestState
}

type ownerTokenTestLease struct {
	state *ownerTokenTestState
}

func (owner *ownerTokenTestOwner) RetainObjectReferenceFor(token *ObjectReferenceOwnerToken) (ObjectReferenceLease, error) {
	owner.state.retains++
	if closed, _ := token.Status(); closed {
		return nil, ErrObjectReferenceOwnerClosed
	}
	return &ownerTokenTestLease{state: owner.state}, nil
}

func (lease *ownerTokenTestLease) Close() error {
	lease.state.closes++
	if lease.state.fail {
		lease.state.fail = false
		return errors.New("injected release failure")
	}
	return nil
}

func TestCloneOwnedObjectReferencesForTracksOwnerLeases(t *testing.T) {
	state := &ownerTokenTestState{}
	owner := &ownerTokenTestOwner{state: state}
	token := NewObjectReferenceOwnerToken()

	cloned, err := CloneOwnedObjectReferencesFor(Array([]Variant{ObjectValue(owner)}), token)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferencesFor: %v", err)
	}
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("token status = (closed %v, active %d), want (false, 1)", closed, active)
	}
	if pending := token.CloseAdmission(); pending != 1 {
		t.Fatalf("CloseAdmission pending = %d, want 1", pending)
	}
	if _, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token); !errors.Is(err, ErrObjectReferenceOwnerClosed) {
		t.Fatalf("clone after admission close error = %v, want ErrObjectReferenceOwnerClosed", err)
	}
	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("CloseOwnedObjectReferences: %v", err)
	}
	if closed, active := token.Status(); !closed || active != 0 {
		t.Fatalf("final token status = (closed %v, active %d), want (true, 0)", closed, active)
	}
	if state.retains != 2 || state.closes != 1 {
		t.Fatalf("retain/close calls = %d/%d, want 2/1", state.retains, state.closes)
	}
}

func TestOwnerTokenLeaseReleaseFailureRemainsRetryable(t *testing.T) {
	state := &ownerTokenTestState{fail: true}
	owner := &ownerTokenTestOwner{state: state}
	token := NewObjectReferenceOwnerToken()

	cloned, err := CloneOwnedObjectReferencesFor(ObjectValue(owner), token)
	if err != nil {
		t.Fatalf("CloneOwnedObjectReferencesFor: %v", err)
	}
	if err := CloseOwnedObjectReferences(cloned); err == nil {
		t.Fatal("first close succeeded; want injected failure")
	}
	if closed, active := token.Status(); closed || active != 1 {
		t.Fatalf("status after failed release = (closed %v, active %d), want (false, 1)", closed, active)
	}
	if err := CloseOwnedObjectReferences(cloned); err != nil {
		t.Fatalf("retry CloseOwnedObjectReferences: %v", err)
	}
	if closed, active := token.Status(); closed || active != 0 {
		t.Fatalf("status after retry = (closed %v, active %d), want (false, 0)", closed, active)
	}
	if state.closes != 2 {
		t.Fatalf("close calls = %d, want 2", state.closes)
	}
}

func TestOwnerTokenCloseAdmissionIsIdempotent(t *testing.T) {
	token := NewObjectReferenceOwnerToken()
	if pending := token.CloseAdmission(); pending != 0 {
		t.Fatalf("first CloseAdmission = %d, want 0", pending)
	}
	if pending := token.CloseAdmission(); pending != 0 {
		t.Fatalf("second CloseAdmission = %d, want 0", pending)
	}
	if _, err := CloneOwnedObjectReferencesFor(Empty(), token); err != nil {
		t.Fatalf("scalar clone should not acquire an object lease: %v", err)
	}
}
