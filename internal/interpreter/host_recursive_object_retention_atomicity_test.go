package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Recursive retention is all-or-nothing: if a later leaf cannot be retained,
// every lease acquired for earlier leaves must be released.
func TestCloneOwnedObjectReferencesForRollsBackPartialArrayRetention(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for _, name := range []string{"PartialRetentionAlive", "PartialRetentionDisposed"} {
		if err := ctx.RegisterClassModule(&ast.Module{Name: name, Kind: ast.ClassModule}); err != nil {
			t.Fatalf("register %s: %v", name, err)
		}
	}

	firstValue, err := ctx.Evaluate(parseExpressionForContext("New PartialRetentionAlive"))
	if err != nil {
		t.Fatalf("construct first Class: %v", err)
	}
	firstObject, err := firstValue.Object()
	if err != nil {
		t.Fatalf("read first Class: %v", err)
	}
	first, ok := firstObject.(*classInstance)
	if !ok {
		t.Fatalf("first object type = %T, want *classInstance", firstObject)
	}
	// Evaluate(New ...) returns the raw object value; it does not create a
	// counted caller reference. Acquire the caller's lease explicitly so this
	// test can distinguish rollback of the clone's temporary lease from the
	// caller's independent ownership.
	firstLease, err := first.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain first Class caller reference: %v", err)
	}

	secondValue, err := ctx.Evaluate(parseExpressionForContext("New PartialRetentionDisposed"))
	if err != nil {
		t.Fatalf("construct second Class: %v", err)
	}
	secondObject, err := secondValue.Object()
	if err != nil {
		t.Fatalf("read second Class: %v", err)
	}
	second, ok := secondObject.(*classInstance)
	if !ok {
		t.Fatalf("second object type = %T, want *classInstance", secondObject)
	}
	if err := ctx.ReleaseObject(secondValue); err != nil {
		t.Fatalf("dispose second Class before recursive retain: %v", err)
	}
	if !second.disposed {
		t.Fatal("second Class is still alive; test requires a later leaf that rejects retention")
	}

	// Arrays preserve element order, making the first successful acquisition
	// precede the disposed leaf deterministically.
	nestedArray, err := runtime.ArrayWithBounds(
		[]runtime.ArrayBound{{Lower: 0, Upper: 0}},
		runtime.ObjectValue(second),
	)
	if err != nil {
		t.Fatalf("construct nested Array: %v", err)
	}
	record := runtime.UserDefinedValue("RetentionRecord", map[string]runtime.Variant{
		"A":      runtime.ObjectValue(first),
		"Nested": nestedArray,
	})
	graph := runtime.Array([]runtime.Variant{record})
	owner := runtime.NewObjectReferenceOwnerToken()
	if _, err := runtime.CloneOwnedObjectReferencesFor(graph, owner); err == nil {
		t.Fatal("recursive retention succeeded despite a disposed nested Class")
	}

	owner.CloseAdmission()
	if closed, outstanding := owner.Status(); !closed || outstanding != 0 {
		t.Fatalf("owner after failed recursive retain = closed:%t outstanding:%d, want true/0", closed, outstanding)
	}
	first.referenceMu.Lock()
	firstReferences := first.references
	firstDisposed := first.disposed
	first.referenceMu.Unlock()
	if firstDisposed || firstReferences != 1 {
		t.Fatalf("first Class after failed recursive retain = disposed:%t references:%d, want false/1 (caller only)", firstDisposed, firstReferences)
	}

	if err := firstLease.Close(); err != nil {
		t.Fatalf("release first Class caller reference: %v", err)
	}
	if !first.disposed {
		t.Fatal("first Class was not disposed after its caller reference was released")
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
