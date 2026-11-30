package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestChildEnvironmentReadsParentAndShadowsLocally(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Declare("shared", runtime.Long(10), false); err != nil {
		t.Fatal(err)
	}
	child := NewChildEnvironment(parent)

	got, err := child.Get("SHARED")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Int64(); value != 10 {
		t.Fatalf("inherited value = %d, want 10", value)
	}

	if err := child.Declare("shared", runtime.Long(20), false); err != nil {
		t.Fatal(err)
	}
	got, err = child.Get("shared")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Int64(); value != 20 {
		t.Fatalf("shadowed value = %d, want 20", value)
	}
	got, err = parent.Get("shared")
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := got.Int64(); value != 10 {
		t.Fatalf("parent value = %d, want 10", value)
	}
}

func TestChildEnvironmentAssignmentUpdatesNearestExistingScope(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Declare("moduleValue", runtime.Long(1), false); err != nil {
		t.Fatal(err)
	}
	child := NewChildEnvironment(parent)
	if err := child.Declare("localValue", runtime.Long(2), false); err != nil {
		t.Fatal(err)
	}

	if err := child.Assign("moduleValue", runtime.Long(3), ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	if err := child.Assign("localValue", runtime.Long(4), ast.LetAssignment); err != nil {
		t.Fatal(err)
	}
	if err := child.Assign("missing", runtime.Long(5), ast.LetAssignment); !errors.Is(err, ErrUnknownVariable) {
		t.Fatalf("assignment to unknown name = %v, want ErrUnknownVariable", err)
	}

	parentValue, _ := parent.Get("moduleValue")
	if value, _ := parentValue.Int64(); value != 3 {
		t.Fatalf("parent assignment = %d, want 3", value)
	}
	localValue, _ := child.Get("localValue")
	if value, _ := localValue.Int64(); value != 4 {
		t.Fatalf("local assignment = %d, want 4", value)
	}
}
