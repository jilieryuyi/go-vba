package interpreter

import (
"errors"
"github.com/jilieryuyi/go-vba/internal/runtime"
"testing"

"github.com/jilieryuyi/go-vba/internal/ast"
)

func TestByRefBorrowerKeepsOwnerEnvironmentAlive(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("value", runtime.String("alive"), false); err != nil {
		t.Fatalf("declare owner value: %v", err)
	}
	cell, err := owner.findVariable("value")
	if err != nil {
		t.Fatalf("find owner cell: %v", err)
	}

	borrower := NewEnvironment()
	if err := borrower.BindReference("alias", cell); err != nil {
		t.Fatalf("bind ByRef alias: %v", err)
	}
	if err := owner.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("owner Close with active borrower = %v, want ErrEnvironmentCleanupPending", err)
	}
	if owner.closeComplete.Load() {
		t.Fatal("owner completed teardown while a ByRef borrower remained active")
	}
	got, err := borrower.Get("alias")
	if err != nil {
		t.Fatalf("read borrowed value after rejected owner Close: %v", err)
	}
	if text, _ := got.Text(); text != "alive" {
		t.Fatalf("borrowed value = %q, want alive", text)
	}

	if err := borrower.Close(); err != nil {
		t.Fatalf("close borrower: %v", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("close owner after borrower: %v", err)
	}
	if !owner.closeComplete.Load() {
		t.Fatal("owner did not complete teardown after borrower released dependency")
	}
}

func TestRejectedByRefBindingDoesNotRegisterBorrower(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("value", runtime.String("alive"), false); err != nil {
		t.Fatalf("declare owner value: %v", err)
	}
	cell, err := owner.findVariable("value")
	if err != nil {
		t.Fatalf("find owner cell: %v", err)
	}
	borrower := NewEnvironment()
	if err := borrower.Declare("alias", runtime.String("occupied"), false); err != nil {
		t.Fatalf("declare occupied alias: %v", err)
	}
	if err := borrower.BindReference("alias", cell); !errors.Is(err, ErrDuplicateVariable) {
		t.Fatalf("duplicate BindReference = %v, want ErrDuplicateVariable", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("owner Close after rejected binding: %v", err)
	}
	if err := borrower.Close(); err != nil {
		t.Fatalf("close borrower: %v", err)
	}
}


func TestByRefBorrowerRetainsOwnerDependencyAcrossFailedClose(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("first", runtime.String("one"), false); err != nil {
		t.Fatalf("declare first owner value: %v", err)
	}
	if err := owner.Declare("second", runtime.String("two"), false); err != nil {
		t.Fatalf("declare second owner value: %v", err)
	}
	first, err := owner.findVariable("first")
	if err != nil {
		t.Fatalf("find first owner cell: %v", err)
	}
	second, err := owner.findVariable("second")
	if err != nil {
		t.Fatalf("find second owner cell: %v", err)
	}

	borrower := NewEnvironment()
	if err := borrower.BindReference("firstAlias", first); err != nil {
		t.Fatalf("bind first alias: %v", err)
	}
	if err := borrower.BindReference("secondAlias", second); err != nil {
		t.Fatalf("bind second alias: %v", err)
	}
	if got := len(owner.borrowers); got != 1 {
		t.Fatalf("owner borrower registrations = %d, want one Environment-level dependency", got)
	}
	if got := len(borrower.borrowedOwners); got != 1 {
		t.Fatalf("borrower owner dependencies = %d, want one owner registration", got)
	}

	state := &parentChildReleaseState{failures: 1}
	if err := borrower.Declare("cleanupProbe", runtime.ObjectValue(&parentChildReleaseObject{state: state}), false); err != nil {
		t.Fatalf("declare borrower cleanup probe: %v", err)
	}
	if err := borrower.Close(); err == nil {
		t.Fatal("first borrower Close should fail and remain retryable")
	}
	if borrower.closeComplete.Load() {
		t.Fatal("borrower marked complete after failed cleanup")
	}
	if err := owner.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("owner Close while borrower cleanup is pending = %v, want ErrEnvironmentCleanupPending", err)
	}
	if got := len(owner.borrowers); got != 1 {
		t.Fatalf("owner borrower registrations after failed Close = %d, want 1", got)
	}

	if err := borrower.Close(); err != nil {
		t.Fatalf("retry borrower Close: %v", err)
	}
	if got := len(owner.borrowers); got != 0 {
		t.Fatalf("owner borrower registrations after successful retry = %d, want 0", got)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("owner Close after borrower retry: %v", err)
	}
	if !owner.closeComplete.Load() {
		t.Fatal("owner did not complete after borrower released its dependency")
	}
}


func TestDirectVariableCellAccessRequiresOwnerLifecycleLease(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("value", runtime.String("before"), false); err != nil {
		t.Fatalf("declare owner value: %v", err)
	}
	cell, err := owner.findVariable("value")
	if err != nil {
		t.Fatalf("find owner cell: %v", err)
	}

	owner.dispatchMu.Lock()
	if _, err := cell.currentValue(); !errors.Is(err, ErrEnvironmentClosing) {
		t.Errorf("direct currentValue during owner teardown admission = %v, want ErrEnvironmentClosing", err)
	}
	if err := cell.assignValue(runtime.String("during"), ast.LetAssignment); !errors.Is(err, ErrEnvironmentClosing) {
		t.Errorf("direct assignValue during owner teardown admission = %v, want ErrEnvironmentClosing", err)
	}
	owner.dispatchMu.Unlock()

	if err := owner.Close(); err != nil {
		t.Fatalf("close owner: %v", err)
	}
	if _, err := cell.currentValue(); !errors.Is(err, ErrEnvironmentClosed) {
		t.Errorf("direct currentValue after owner Close = %v, want ErrEnvironmentClosed", err)
	}
	if err := cell.assignValue(runtime.String("after"), ast.LetAssignment); !errors.Is(err, ErrEnvironmentClosed) {
		t.Errorf("direct assignValue after owner Close = %v, want ErrEnvironmentClosed", err)
	}
}


func TestStagedAliasPublicationDoesNotRaceVariableAccess(t *testing.T) {
	cell := &variable{name: "staged", value: runtime.String("before")}
	cell.accessMu.Lock()
	if err := cell.publishStagedAliasSnapshot(runtime.String("during"), true); !errors.Is(err, ErrVariableBusy) {
		t.Fatalf("publish while cell is busy = %v, want ErrVariableBusy", err)
	}
	cell.accessMu.Unlock()

	if err := cell.publishStagedAliasSnapshot(runtime.String("after"), true); err != nil {
		t.Fatalf("publish after cell becomes available: %v", err)
	}
	got, err := cell.currentValue()
	if err != nil {
		t.Fatalf("read published cell: %v", err)
	}
	if text, _ := got.Text(); text != "after" {
		t.Fatalf("published value = %q, want after", text)
	}
	if revision, err := cell.currentDispatchRevision(); err != nil || revision != 1 {
		t.Fatalf("published revision = %d, err=%v; want 1", revision, err)
	}
}


func TestByRefBorrowerRejectsCrossEnvironmentDependencyCycle(t *testing.T) {
	first := NewEnvironment()
	second := NewEnvironment()
	if err := first.Declare("firstValue", runtime.String("first"), false); err != nil {
		t.Fatal(err)
	}
	if err := second.Declare("secondValue", runtime.String("second"), false); err != nil {
		t.Fatal(err)
	}
	firstCell, err := first.findVariable("firstValue")
	if err != nil {
		t.Fatal(err)
	}
	secondCell, err := second.findVariable("secondValue")
	if err != nil {
		t.Fatal(err)
	}

	// second -> first is a valid borrow edge.
	if err := second.BindReference("firstAlias", firstCell); err != nil {
		t.Fatalf("bind first dependency edge: %v", err)
	}
	// Adding first -> second would make both scopes depend on each other;
	// neither Close could release its borrowed-owner registration.
	if err := first.BindReference("secondAlias", secondCell); !errors.Is(err, ErrEnvironmentBorrowCycle) {
		t.Fatalf("cycle-forming BindReference = %v, want ErrEnvironmentBorrowCycle", err)
	}
	if _, err := first.Get("secondAlias"); !errors.Is(err, ErrUnknownVariable) {
		t.Fatalf("rejected alias lookup = %v, want ErrUnknownVariable", err)
	}

	if err := second.Close(); err != nil {
		t.Fatalf("close borrower before owner: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close owner after borrower: %v", err)
	}
}

func TestByRefBorrowerRejectsTransitiveCrossEnvironmentDependencyCycle(t *testing.T) {
	first := NewEnvironment()
	second := NewEnvironment()
	third := NewEnvironment()
	for _, item := range []struct {
		env *Environment
		name string
	}{{first, "firstValue"}, {second, "secondValue"}, {third, "thirdValue"}} {
		if err := item.env.Declare(item.name, runtime.String(item.name), false); err != nil {
			t.Fatal(err)
		}
	}

	firstCell, _ := first.findVariable("firstValue")
	secondCell, _ := second.findVariable("secondValue")
	thirdCell, _ := third.findVariable("thirdValue")
	if err := second.BindReference("firstAlias", firstCell); err != nil {
		t.Fatal(err)
	}
	if err := third.BindReference("secondAlias", secondCell); err != nil {
		t.Fatal(err)
	}
	if err := first.BindReference("thirdAlias", thirdCell); !errors.Is(err, ErrEnvironmentBorrowCycle) {
		t.Fatalf("transitive cycle-forming BindReference = %v, want ErrEnvironmentBorrowCycle", err)
	}

	if err := third.Close(); err != nil {
		t.Fatalf("close third borrower: %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatalf("close second borrower: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("close first owner: %v", err)
	}
}


func TestConcurrentByRefBindingsCannotCreateEnvironmentDependencyCycle(t *testing.T) {
	first := NewEnvironment()
	second := NewEnvironment()
	if err := first.Declare("firstValue", runtime.String("first"), false); err != nil {
		t.Fatal(err)
	}
	if err := second.Declare("secondValue", runtime.String("second"), false); err != nil {
		t.Fatal(err)
	}
	firstCell, _ := first.findVariable("firstValue")
	secondCell, _ := second.findVariable("secondValue")

	start := make(chan struct{})
	results := make(chan error, 2)
	go func() {
		<-start
		results <- first.BindReference("secondAlias", secondCell)
	}()
	go func() {
		<-start
		results <- second.BindReference("firstAlias", firstCell)
	}()
	close(start)
	firstErr, secondErr := <-results, <-results
	if !((firstErr == nil && errors.Is(secondErr, ErrEnvironmentBorrowCycle)) ||
		(secondErr == nil && errors.Is(firstErr, ErrEnvironmentBorrowCycle))) {
		t.Fatalf("concurrent BindReference results = (%v, %v), want exactly one success and one cycle rejection", firstErr, secondErr)
	}

	if firstErr == nil {
		if err := first.Close(); err != nil {
			t.Fatalf("close first borrower: %v", err)
		}
		if err := second.Close(); err != nil {
			t.Fatalf("close second owner: %v", err)
		}
	} else {
		if err := second.Close(); err != nil {
			t.Fatalf("close second borrower: %v", err)
		}
		if err := first.Close(); err != nil {
			t.Fatalf("close first owner: %v", err)
		}
	}
}

func TestMultiHopByRefBorrowersKeepOriginalStorageOwnerAlive(t *testing.T) {
	owner := NewEnvironment()
	if err := owner.Declare("value", runtime.String("stable"), false); err != nil {
		t.Fatalf("declare owner cell: %v", err)
	}
	original, err := owner.findVariable("value")
	if err != nil { t.Fatal(err) }

	firstBorrower := NewEnvironment()
	if err := firstBorrower.BindReference("firstAlias", original); err != nil { t.Fatal(err) }
	firstAlias, err := firstBorrower.findVariable("firstAlias")
	if err != nil { t.Fatal(err) }

	secondBorrower := NewEnvironment()
	if err := secondBorrower.BindReference("secondAlias", firstAlias); err != nil { t.Fatal(err) }
	if got := len(owner.borrowers); got != 2 {
		t.Fatalf("original owner borrower count = %d, want 2 direct dependencies", got)
	}
	if got := len(firstBorrower.borrowers); got != 0 {
		t.Fatalf("intermediate borrower unexpectedly owns downstream alias: %d", got)
	}

	if err := firstBorrower.Close(); err != nil {
		t.Fatalf("close intermediate borrower while downstream aliases original cell: %v", err)
	}
	if err := owner.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("close original owner while second borrower remains = %v, want ErrEnvironmentCleanupPending", err)
	}
	got, err := secondBorrower.Get("secondAlias")
	if err != nil { t.Fatalf("read second-hop alias after intermediate close: %v", err) }
	if text, _ := got.Text(); text != "stable" {
		t.Fatalf("second-hop value = %q, want stable", text)
	}

	if err := secondBorrower.Close(); err != nil {
		t.Fatalf("close second borrower: %v", err)
	}
	if err := owner.Close(); err != nil {
		t.Fatalf("close original owner after final borrower: %v", err)
	}
}
