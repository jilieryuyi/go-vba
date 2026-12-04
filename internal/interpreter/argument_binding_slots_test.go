package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestSharedArgumentSlotResolution(t *testing.T) {
	parameters := []*ast.Parameter{
		{Name: "row"},
		{Name: "column"},
		{Name: "newValue"},
	}
	if got := findNamedParameterIndex(parameters, "COLUMN", 2); got != 1 {
		t.Fatalf("named index = %d, want 1", got)
	}
	if got := findNamedParameterIndex(parameters, "newValue", 2); got != -1 {
		t.Fatalf("setter value parameter leaked into index lookup: got %d, want -1", got)
	}
	assigned := []bool{true, false, true}
	if got := nextUnassignedParameterIndex(assigned, 0, 2); got != 1 {
		t.Fatalf("next unassigned positional slot = %d, want 1", got)
	}
	if got := nextUnassignedParameterIndex(assigned, 2, 3); got != 3 {
		t.Fatalf("exhausted positional slots = %d, want 3", got)
	}
}
