package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// Exit For targets the innermost active For/For Each loop only. The outer
// loop must continue and execute its tail once for every outer iteration.
func TestExitForInNestedForExitsOnlyInnermostLoop(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"i": runtime.Long(0),
		"j": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For i = 1 To 3\n" +
			"  For j = 1 To 5\n" +
			"    innerVisits = innerVisits + 1\n" +
			"    Exit For\n" +
			"  Next j\n" +
			"  outerTail = outerTail + 1\n" +
			"Next i\n" +
			"after = 29",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested Exit For: %v", err)
	}

	for name, want := range map[string]int64{
		"innerVisits": 3,
		"outerTail": 3,
		"after": 29,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


func TestExitForInNestedForEachExitsOnlyInnermostLoop(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"i": runtime.Long(0),
		"item": runtime.Long(0),
		"items": runtime.Array([]runtime.Variant{runtime.Long(4), runtime.Long(5), runtime.Long(6)}),
		"innerVisits": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For i = 1 To 2\n" +
			"  For Each item In items\n" +
			"    innerVisits = innerVisits + 1\n" +
			"    Exit For\n" +
			"  Next item\n" +
			"  outerTail = outerTail + 1\n" +
			"Next i\n" +
			"after = 31",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("nested For Each Exit For: %v", err)
	}

	for name, want := range map[string]int64{
		"innerVisits": 2,
		"outerTail": 2,
		"after": 31,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


// Exit Do must cross an active inner For without being consumed by it, while
// the enclosing outer For remains active and continues with its next pass.
func TestExitDoCrossesInnerForAndPreservesOuterFor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"i": runtime.Long(0),
		"j": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"innerTail": runtime.Long(0),
		"doTail": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For i = 1 To 2\n" +
			"  Do While True\n" +
			"    For j = 1 To 4\n" +
			"      innerVisits = innerVisits + 1\n" +
			"      If j = 2 Then Exit Do\n" +
			"      innerTail = innerTail + 1\n" +
			"    Next j\n" +
			"    doTail = doTail + 1\n" +
			"  Loop\n" +
			"  outerTail = outerTail + 1\n" +
			"Next i\n" +
			"after = 37",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("Exit Do crossing inner For: %v", err)
	}

	for name, want := range map[string]int64{
		"innerVisits": 4,
		"innerTail": 2,
		"doTail": 0,
		"outerTail": 2,
		"after": 37,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}


// With three nested loop kinds, Exit For still belongs to the nearest For,
// not the enclosing Do or outer For.
func TestExitForInThreeLevelMixedNestingTargetsNearestFor(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	for name, value := range map[string]runtime.Variant{
		"i": runtime.Long(0),
		"j": runtime.Long(0),
		"doPass": runtime.Long(0),
		"innerVisits": runtime.Long(0),
		"doTail": runtime.Long(0),
		"outerTail": runtime.Long(0),
		"after": runtime.Long(0),
	} {
		if err := ctx.DeclareVariable(name, value); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	program := parseStatementsForContext(
		"For i = 1 To 2\n" +
			"  Do While doPass = 0\n" +
			"    For j = 1 To 5\n" +
			"      innerVisits = innerVisits + 1\n" +
			"      Exit For\n" +
			"    Next j\n" +
			"    doTail = doTail + 1\n" +
			"    doPass = doPass + 1\n" +
			"  Loop\n" +
			"  outerTail = outerTail + 1\n" +
			"  doPass = 0\n" +
			"Next i\n" +
			"after = 43",
	)
	if err := ctx.Execute(program); err != nil {
		t.Fatalf("three-level mixed Exit For: %v", err)
	}

	for name, want := range map[string]int64{
		"innerVisits": 2,
		"doTail": 2,
		"outerTail": 2,
		"after": 43,
	} {
		value, err := ctx.Resolve(name)
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
}
