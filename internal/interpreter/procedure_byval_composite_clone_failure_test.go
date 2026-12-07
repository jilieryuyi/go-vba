package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type byValCompositeReferenceState struct {
	releaseAttempts int
	releaseSuccesses int
}

type byValCompositeReferenceObject struct {
	state *byValCompositeReferenceState
	closed bool
}

func (o *byValCompositeReferenceObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &byValCompositeReferenceObject{state: o.state}, nil
}

func (o *byValCompositeReferenceObject) Close() error {
	if o.closed {
		return nil
	}
	o.state.releaseAttempts++
	if o.state.releaseAttempts == 1 {
		return errors.New("composite snapshot Release failed once")
	}
	o.closed = true
	o.state.releaseSuccesses++
	return nil
}

type byValCompositeCloneFailureObject struct{ cause error }

func (o *byValCompositeCloneFailureObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return nil, o.cause
}
func (*byValCompositeCloneFailureObject) Close() error { return nil }

func TestProcedureByValCompositeCloneFailureRetainsNestedReferences(t *testing.T) {
	tests := []struct {
		name string
		value runtime.Variant
	}{
		{
			name: "array element",
			value: runtime.Array([]runtime.Variant{
				runtime.ObjectValue(&byValCompositeReferenceObject{state: &byValCompositeReferenceState{}}),
			}),
		},
		{
			name: "nested UDT field",
			value: runtime.UserDefinedValue("CompositeRecord", map[string]runtime.Variant{
				"Child": runtime.UserDefinedValue("CompositeChild", map[string]runtime.Variant{
					"Reference": runtime.ObjectValue(&byValCompositeReferenceObject{state: &byValCompositeReferenceState{}}),
				}),
			}),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{})
			cloneErr := errors.New("later parameter clone failed")
			procedure := &ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "BindCompositeThenFail",
				Parameters: []*ast.Parameter{
					{Name: "composite", Passing: ast.ByVal},
					{Name: "later", Passing: ast.ByVal, Type: &ast.TypeReference{Name: "Object", IsObject: true}},
				},
			}
			_, err := ctx.invokeProcedureDeclaration(procedure, nil, []procedureArgument{
				{value: test.value},
				{value: runtime.ObjectValue(&byValCompositeCloneFailureObject{cause: cloneErr})},
			})
			if !errors.Is(err, cloneErr) {
				t.Fatalf("invocation error = %v, want later clone error", err)
			}

			var state *byValCompositeReferenceState
			switch test.name {
			case "array element":
				item, itemErr := test.value.ArrayAt([]int64{0})
				if itemErr != nil {
					t.Fatal(itemErr)
				}
				object, objectErr := item.Object()
				if objectErr != nil {
					t.Fatal(objectErr)
				}
				state = object.(*byValCompositeReferenceObject).state
			case "nested UDT field":
				child, fieldErr := test.value.Field("Child")
				if fieldErr != nil {
					t.Fatal(fieldErr)
				}
				ref, fieldErr := child.Field("Reference")
				if fieldErr != nil {
					t.Fatal(fieldErr)
				}
				object, objectErr := ref.Object()
				if objectErr != nil {
					t.Fatal(objectErr)
				}
				state = object.(*byValCompositeReferenceObject).state
			}

			if state.releaseAttempts != 1 || state.releaseSuccesses != 0 {
				t.Fatalf("nested reference cleanup attempts/successes = %d/%d, want 1/0",
					state.releaseAttempts, state.releaseSuccesses)
			}
			if len(ctx.pendingFrameCleanup) != 1 {
				t.Fatalf("pending activation frames = %d, want 1", len(ctx.pendingFrameCleanup))
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("Context.Close retry: %v", err)
			}
			if state.releaseAttempts != 2 || state.releaseSuccesses != 1 {
				t.Fatalf("nested reference cleanup after retry = %d/%d, want 2/1",
					state.releaseAttempts, state.releaseSuccesses)
			}
			if len(ctx.pendingFrameCleanup) != 0 || !ctx.closed {
				t.Fatalf("final context state: pending=%d closed=%v, want 0/true",
					len(ctx.pendingFrameCleanup), ctx.closed)
			}
		})
	}
}
