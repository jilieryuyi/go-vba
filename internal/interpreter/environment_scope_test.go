package interpreter

import (
	"errors"
	"strings"
	"sync"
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

type environmentOwnedObjectState struct {
	clones   int
	releases int
	failNext int
}

type environmentOwnedObject struct {
	state  *environmentOwnedObjectState
	closed bool
}

func (o *environmentOwnedObject) CloneAutomationObjectReference() (runtime.Object, error) {
	o.state.clones++
	return &environmentOwnedObject{state: o.state}, nil
}

func (o *environmentOwnedObject) Close() error {
	if o.closed {
		return nil
	}
	if o.state.failNext > 0 {
		o.state.failNext--
		return errors.New("simulated COM Release failure")
	}
	o.closed = true
	o.state.releases++
	return nil
}

func TestEnvironmentOwnsCOMReferencesAcrossDeclareAssignAndClose(t *testing.T) {
	state := &environmentOwnedObjectState{}
	env := NewEnvironment()
	first := runtime.ObjectValue(&environmentOwnedObject{state:state})
	if err := env.Declare("item", first, false); err != nil { t.Fatal(err) }
	if state.clones != 1 { t.Fatalf("initial AddRef clones = %d, want 1", state.clones) }

	snapshot, err := env.GetOwned("item")
	if err != nil { t.Fatal(err) }
	if state.clones != 2 { t.Fatalf("owned read clones = %d, want 2", state.clones) }
	if err := runtime.CloseOwnedObjectReferences(snapshot); err != nil { t.Fatal(err) }
	if state.releases != 1 { t.Fatalf("snapshot releases = %d, want 1", state.releases) }

	second := runtime.ObjectValue(&environmentOwnedObject{state:state})
	if err := env.Assign("item", second, ast.SetAssignment); err != nil { t.Fatal(err) }
	if state.clones != 3 { t.Fatalf("replacement AddRef clones = %d, want 3", state.clones) }
	if state.releases != 2 { t.Fatalf("old slot releases = %d, want 2", state.releases) }

	if err := env.Close(); err != nil { t.Fatal(err) }
	if state.releases != 3 { t.Fatalf("scope exit releases = %d, want 3", state.releases) }
	if err := env.Close(); err != nil { t.Fatalf("second Close: %v", err) }
	if state.releases != 3 { t.Fatalf("repeated Close released twice: %d", state.releases) }
}

func TestEnvironmentCloseDoesNotReleaseBorrowedByRefAlias(t *testing.T) {
	state := &environmentOwnedObjectState{}
	parent := NewEnvironment()
	if err := parent.Declare("item", runtime.ObjectValue(&environmentOwnedObject{state:state}), false); err != nil { t.Fatal(err) }
	cell, err := parent.findVariable("item")
	if err != nil { t.Fatal(err) }
	child := NewChildEnvironment(parent)
	if err := child.BindReference("alias", cell); err != nil { t.Fatal(err) }

	if err := child.Close(); err != nil { t.Fatal(err) }
	if state.releases != 0 { t.Fatalf("child released parent-owned COM object: %d", state.releases) }
	if _, err := parent.Get("item"); err != nil { t.Fatalf("parent object became invalid: %v", err) }
	if err := parent.Close(); err != nil { t.Fatal(err) }
	if state.releases != 1 { t.Fatalf("parent scope releases = %d, want 1", state.releases) }
}

func TestEnvironmentCloseRetriesFailedCOMRelease(t *testing.T) {
	state := &environmentOwnedObjectState{failNext:1}
	env := NewEnvironment()
	if err := env.Declare("item", runtime.ObjectValue(&environmentOwnedObject{state:state}), false); err != nil { t.Fatal(err) }
	if err := env.Close(); err == nil { t.Fatal("expected simulated Release failure") }
	if state.releases != 0 { t.Fatalf("release count after failure = %d, want 0", state.releases) }
	if err := env.Close(); err != nil { t.Fatalf("retry Close: %v", err) }
	if state.releases != 1 { t.Fatalf("release count after retry = %d, want 1", state.releases) }
}

func TestClosedEnvironmentRejectsFurtherReadsAndAssignments(t *testing.T) {
	env := NewEnvironment()
	if err := env.Declare("value", runtime.Long(1), false); err != nil { t.Fatal(err) }
	if err := env.Close(); err != nil { t.Fatal(err) }
	if _, err := env.Get("value"); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("Get after Close = %v, want ErrEnvironmentClosed", err)
	}
	if err := env.Assign("value", runtime.Long(2), ast.LetAssignment); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("Assign after Close = %v, want ErrEnvironmentClosed", err)
	}
}



type orderedCleanupState struct {
	fail bool
	order []string
}

type orderedCleanupObject struct {
	state *orderedCleanupState
	id string
}

func (o *orderedCleanupObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &orderedCleanupObject{state:o.state,id:o.id}, nil
}

func (o *orderedCleanupObject) Close() error {
	o.state.order = append(o.state.order,o.id)
	if o.state.fail { return errors.New("transient cleanup failure") }
	return nil
}

func TestEnvironmentPendingObjectCleanupRetriesInReverseAcquisitionOrder(t *testing.T) {
	state := &orderedCleanupState{fail:true}
	env := NewEnvironment()
	if err := env.Declare("item",runtime.ObjectValue(&orderedCleanupObject{state:state,id:"A"}),false); err != nil { t.Fatal(err) }
	if err := env.Assign("item",runtime.ObjectValue(&orderedCleanupObject{state:state,id:"B"}),ast.SetAssignment); err == nil {
		t.Fatal("replacement A should report failed release")
	}
	if err := env.Assign("item",runtime.ObjectValue(&orderedCleanupObject{state:state,id:"C"}),ast.SetAssignment); err == nil {
		t.Fatal("replacement B should report failed release")
	}
	cell,err:=env.findVariable("item")
	if err != nil { t.Fatal(err) }
	if len(cell.pendingObjectCleanup)!=2 { t.Fatalf("pending cleanup entries = %d, want 2",len(cell.pendingObjectCleanup)) }

	state.fail=false
	state.order=nil
	if err:=cell.retryObjectCleanup(); err!=nil { t.Fatal(err) }
	if len(state.order)!=2 || state.order[0]!="B" || state.order[1]!="A" {
		t.Fatalf("cleanup order = %v, want [B A]",state.order)
	}
	if len(cell.pendingObjectCleanup)!=0 { t.Fatalf("pending cleanup entries after success = %d, want 0",len(cell.pendingObjectCleanup)) }
	if err:=env.Close(); err!=nil { t.Fatal(err) }
}


func TestEnvironmentCloseUsesReverseDeclarationOrderAndRetriesInThatOrder(t *testing.T) {
	state := &orderedCleanupState{fail:true}
	env := NewEnvironment()
	for _, id := range []string{"A","B","C"} {
		if err := env.Declare("item"+id,runtime.ObjectValue(&orderedCleanupObject{state:state,id:id}),false); err != nil {
			t.Fatal(err)
		}
	}
	if err := env.Close(); err == nil {
		t.Fatal("expected initial cleanup failure")
	}
	if got := strings.Join(state.order,""); got != "CBA" {
		t.Fatalf("first cleanup order = %q, want CBA",got)
	}
	state.fail=false
	state.order=nil
	if err := env.Close(); err != nil {
		t.Fatalf("retry Close: %v",err)
	}
	if got := strings.Join(state.order,""); got != "CBA" {
		t.Fatalf("retry cleanup order = %q, want CBA",got)
	}
}


func TestNewChildEnvironmentCheckedRejectsClosedParent(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Close(); err != nil {
		t.Fatalf("close parent: %v", err)
	}

	child, err := NewChildEnvironmentChecked(parent)
	if child != nil {
		t.Fatal("checked constructor returned a child for a closed parent")
	}
	if !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("checked constructor error = %v, want ErrEnvironmentParentClosed", err)
	}
}

func TestLegacyChildEnvironmentConstructorReturnsExpiredScopeForClosedParent(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Close(); err != nil {
		t.Fatalf("close parent: %v", err)
	}

	child := NewChildEnvironment(parent)
	if child == nil {
		t.Fatal("legacy constructor returned nil")
	}
	if err := child.Declare("local", runtime.Long(1), false); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("Declare on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
	if err := child.Close(); !errors.Is(err, ErrEnvironmentParentClosed) {
		t.Fatalf("Close on rejected child = %v, want ErrEnvironmentParentClosed", err)
	}
}

func TestParentEnvironmentCloseWaitsForChildScope(t *testing.T) {
	parent := NewEnvironment()
	if err := parent.Declare("shared", runtime.Long(1), false); err != nil {
		t.Fatal(err)
	}
	child, err := NewChildEnvironmentChecked(parent)
	if err != nil {
		t.Fatalf("create child: %v", err)
	}

	if err := parent.Close(); !errors.Is(err, ErrEnvironmentCleanupPending) {
		t.Fatalf("parent Close with active child = %v, want ErrEnvironmentCleanupPending", err)
	}
	if _, err := parent.Get("shared"); err != nil {
		t.Fatalf("parent was closed before child: %v", err)
	}
	if err := child.Close(); err != nil {
		t.Fatalf("close child: %v", err)
	}
	if err := parent.Close(); err != nil {
		t.Fatalf("close parent after child: %v", err)
	}
	if _, err := parent.Get("shared"); !errors.Is(err, ErrEnvironmentClosed) {
		t.Fatalf("parent Get after final Close = %v, want ErrEnvironmentClosed", err)
	}
}


func TestChildEnvironmentRegistrationRacesParentCloseWithoutOrphaningScope(t *testing.T) {
	// Each iteration races the checked constructor against parent teardown.
	// The shared dispatch lock makes the result linearizable: either the child
	// is registered before Close inspects children, or construction observes
	// the closed parent. There must be no successful unregistered child.
	const iterations = 250
	for i := 0; i < iterations; i++ {
		parent := NewEnvironment()
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)

		var child *Environment
		var createErr error
		var closeErr error
		go func() {
			defer wg.Done()
			<-start
			child, createErr = NewChildEnvironmentChecked(parent)
		}()
		go func() {
			defer wg.Done()
			<-start
			closeErr = parent.Close()
		}()
		close(start)
		wg.Wait()

		switch {
		case createErr == nil:
			if child == nil {
				t.Fatalf("iteration %d: constructor succeeded with nil child", i)
			}
			if closeErr != nil && !errors.Is(closeErr, ErrEnvironmentCleanupPending) && !errors.Is(closeErr, ErrEnvironmentClosing) {
				t.Fatalf("iteration %d: parent Close with registered child = %v", i, closeErr)
			}
			if err := child.Close(); err != nil {
				t.Fatalf("iteration %d: close child: %v", i, err)
			}
		case errors.Is(createErr, ErrEnvironmentParentClosed):
			if child != nil {
				t.Fatalf("iteration %d: rejected constructor returned child", i)
			}
			if closeErr != nil && !errors.Is(closeErr, ErrEnvironmentClosing) {
				t.Fatalf("iteration %d: parent Close after rejected child = %v", i, closeErr)
			}
		default:
			t.Fatalf("iteration %d: unexpected child constructor result: child=%p err=%v", i, child, createErr)
		}

		if err := parent.Close(); err != nil {
			t.Fatalf("iteration %d: final parent Close: %v", i, err)
		}
	}
}
