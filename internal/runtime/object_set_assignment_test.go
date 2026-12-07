package runtime

import (
	"errors"
	"strings"
	"testing"
)

type setAssignmentLease struct {
	calls int
	failFirst bool
}

func (lease *setAssignmentLease) Close() error {
	lease.calls++
	if lease.failFirst && lease.calls == 1 {
		return errors.New("injected Release failure")
	}
	return nil
}

type setAssignmentOwner struct {
	lease *setAssignmentLease
	retainCalls int
	retainErr error
}

func (owner *setAssignmentOwner) RetainObjectReference() (ObjectReferenceLease, error) {
	owner.retainCalls++
	if owner.retainErr != nil {
		return nil, owner.retainErr
	}
	return owner.lease, nil
}

func TestSetObjectReferenceRetainsBeforeReleasingPrevious(t *testing.T) {
	oldLease := &setAssignmentLease{failFirst: true}
	newLease := &setAssignmentLease{}
	oldOwner := &setAssignmentOwner{lease: oldLease}
	newOwner := &setAssignmentOwner{lease: newLease}

	target, err := CloneOwnedObjectReferences(ObjectValue(oldOwner))
	if err != nil {
		t.Fatal(err)
	}
	if err := target.SetObjectReference(ObjectValue(newOwner)); err == nil {
		t.Fatal("expected the previous object's injected Release failure")
	}
	got, err := target.Object()
	if err != nil || got != newOwner {
		t.Fatalf("assignment target = (%v, %v), want new owner", got, err)
	}
	if oldOwner.retainCalls != 1 || newOwner.retainCalls != 1 {
		t.Fatalf("retain calls = (%d, %d), want one each", oldOwner.retainCalls, newOwner.retainCalls)
	}
	if oldLease.calls != 1 {
		t.Fatalf("old Release calls = %d, want one failed attempt", oldLease.calls)
	}

	// The failed old Release remains queued. A subsequent Set first retries
	// that obligation, then releases the currently assigned object.
	if err := target.SetObjectReference(Nothing()); err != nil {
		t.Fatalf("Set to Nothing after pending cleanup: %v", err)
	}
	if oldLease.calls != 2 || newLease.calls != 1 {
		t.Fatalf("Release calls after retry = old:%d new:%d, want old:2 new:1", oldLease.calls, newLease.calls)
	}
	if target.Kind() != NothingKind {
		t.Fatalf("target kind = %v, want Nothing", target.Kind())
	}
	if err := CloseOwnedObjectReferences(target); err != nil {
		t.Fatalf("close Nothing target: %v", err)
	}
	if oldLease.calls != 2 || newLease.calls != 1 {
		t.Fatal("idempotent close repeated an already successful Release")
	}
}

func TestSetObjectReferenceSelfAssignmentRetainsBeforeRelease(t *testing.T) {
	lease := &setAssignmentLease{}
	owner := &setAssignmentOwner{lease: lease}
	target, err := CloneOwnedObjectReferences(ObjectValue(owner))
	if err != nil {
		t.Fatal(err)
	}
	source := target
	if err := target.SetObjectReference(source); err != nil {
		t.Fatal(err)
	}
	if owner.retainCalls != 2 {
		t.Fatalf("retain calls = %d, want initial retain plus self-assignment retain", owner.retainCalls)
	}
	if lease.calls != 1 {
		t.Fatalf("Release calls = %d, want old slot lease released once", lease.calls)
	}
	if err := CloseOwnedObjectReferences(target); err != nil {
		t.Fatal(err)
	}
	if lease.calls != 2 {
		t.Fatalf("Release calls after close = %d, want 2", lease.calls)
	}
}

func TestSetObjectReferenceRejectsScalarWithoutMutation(t *testing.T) {
	lease := &setAssignmentLease{}
	owner := &setAssignmentOwner{lease: lease}
	target, err := CloneOwnedObjectReferences(ObjectValue(owner))
	if err != nil {
		t.Fatal(err)
	}
	if err := target.SetObjectReference(Long(42)); err == nil {
		t.Fatal("scalar source unexpectedly accepted")
	}
	got, err := target.Object()
	if err != nil || got != owner {
		t.Fatalf("rejected assignment changed target = (%v, %v)", got, err)
	}
	if owner.retainCalls != 1 || lease.calls != 0 {
		t.Fatalf("rejected assignment touched ownership: retain=%d release=%d", owner.retainCalls, lease.calls)
	}
}


type typedSetAssignmentOwner struct {
	setAssignmentOwner
	typeName string
	interfaces map[string]bool
	panicType bool
	panicInterface bool
}

func (owner *typedSetAssignmentOwner) VBATypeName() string {
	if owner.panicType { panic("injected type-name panic") }
	return owner.typeName
}

func (owner *typedSetAssignmentOwner) ImplementsVBAType(name string) bool {
	if owner.panicInterface { panic("injected interface-query panic") }
	return owner.interfaces[strings.ToLower(name)]
}

func TestSetObjectReferenceAsAcceptsMatchingClassAndNothing(t *testing.T) {
	lease := &setAssignmentLease{}
	owner := &typedSetAssignmentOwner{
		setAssignmentOwner: setAssignmentOwner{lease: lease},
		typeName: "Excel.Worksheet",
	}
	target := Nothing()
	if err := target.SetObjectReferenceAs(ObjectValue(owner), "excel.worksheet"); err != nil {
		t.Fatalf("assign matching class: %v", err)
	}
	if err := target.SetObjectReferenceAs(Nothing(), "Excel.Worksheet"); err != nil {
		t.Fatalf("assign Nothing to typed object variable: %v", err)
	}
	if lease.calls != 1 {
		t.Fatalf("Release calls = %d, want 1", lease.calls)
	}
}

func TestSetObjectReferenceAsAcceptsImplementedInterface(t *testing.T) {
	owner := &typedSetAssignmentOwner{
		setAssignmentOwner: setAssignmentOwner{lease: &setAssignmentLease{}},
		typeName: "ConcreteWidget",
		interfaces: map[string]bool{"iview": true},
	}
	target := Nothing()
	if err := target.SetObjectReferenceAs(ObjectValue(owner), "IView"); err != nil {
		t.Fatalf("assign implemented interface: %v", err)
	}
}

func TestSetObjectReferenceAsRejectsIncompatibleObjectWithoutMutation(t *testing.T) {
	oldLease := &setAssignmentLease{}
	oldOwner := &typedSetAssignmentOwner{
		setAssignmentOwner: setAssignmentOwner{lease: oldLease},
		typeName: "ExpectedClass",
	}
	wrongOwner := &typedSetAssignmentOwner{
		setAssignmentOwner: setAssignmentOwner{lease: &setAssignmentLease{}},
		typeName: "OtherClass",
	}
	target, err := CloneOwnedObjectReferences(ObjectValue(oldOwner))
	if err != nil { t.Fatal(err) }
	if err := target.SetObjectReferenceAs(ObjectValue(wrongOwner), "ExpectedClass"); err == nil {
		t.Fatal("incompatible object assignment unexpectedly succeeded")
	}
	got, err := target.Object()
	if err != nil || got != oldOwner {
		t.Fatalf("failed typed assignment changed target = (%v, %v)", got, err)
	}
	if oldOwner.retainCalls != 1 || oldLease.calls != 0 || wrongOwner.retainCalls != 0 {
		t.Fatalf("typed rejection touched ownership: old retain=%d old release=%d new retain=%d",
			oldOwner.retainCalls, oldLease.calls, wrongOwner.retainCalls)
	}
}

func TestSetObjectReferenceAsConvertsHostTypeCallbackPanicToError(t *testing.T) {
	owner := &typedSetAssignmentOwner{
		setAssignmentOwner: setAssignmentOwner{lease: &setAssignmentLease{}},
		panicType: true,
	}
	target := Nothing()
	if err := target.SetObjectReferenceAs(ObjectValue(owner), "ExpectedClass"); err == nil {
		t.Fatal("panicking VBATypeName callback unexpectedly accepted")
	}
	if owner.retainCalls != 0 {
		t.Fatalf("Retain calls = %d, want zero after type callback panic", owner.retainCalls)
	}
}
