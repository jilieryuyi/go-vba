package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type classHostAliasLeaseReference struct {
	*sharedIdentityHostByRefReference
	acquireCalls int
	releaseCalls int
	held int
}

func (r *classHostAliasLeaseReference) AcquireArgumentLease() (func() error, error) {
	r.acquireCalls++
	r.held++
	return func() error {
		r.releaseCalls++
		if r.held != 1 {
			return errClassHostAliasLeaseState
		}
		r.held--
		return nil
	}, nil
}

var errClassHostAliasLeaseState = errors.New("unexpected Class Host alias Lease state")

func TestClassHostAliasedByRefNegotiatesOneLeaseFromLaterWrapper(t *testing.T) {
	state := &sharedIdentityHostByRefState{value: runtime.Long(40)}
	first := &sharedIdentityHostByRefReference{state: state}
	second := &classHostAliasLeaseReference{
		sharedIdentityHostByRefReference: &sharedIdentityHostByRefReference{state: state},
	}
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	procedure := &ast.ProcedureDeclaration{
		Kind: ast.SubProcedure,
		Name: "MutateAliasedHostArgumentsWithLease",
		Parameters: []*ast.Parameter{
			{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		},
		Body: parseStatementsForContext("first = first + 1\nsecond = second + 10"),
	}
	instance := &classInstance{
		context: ctx,
		class: &classDefinition{
			module: &ast.Module{Name: "ClassHostAliasedByRefLeaseNegotiation"},
			procedures: map[string][]*ast.ProcedureDeclaration{
				normalizeIdentifier(procedure.Name): {procedure},
			},
		},
		fields: NewEnvironment(),
	}

	_, updated, err := instance.invokeNamedProcedure(procedure, []HostCallArgument{
		{Name: "first", Value: runtime.Long(40), Reference: first},
		{Name: "second", Value: runtime.Long(40), Reference: second},
	})
	if err != nil {
		t.Fatalf("invoke aliased Class Host ByRef arguments: %v", err)
	}
	if second.acquireCalls != 1 || second.releaseCalls != 1 || second.held != 0 {
		t.Fatalf("later alias Lease acquire/release/held = %d/%d/%d; want 1/1/0",
			second.acquireCalls, second.releaseCalls, second.held)
	}
	if state.reads != 1 || state.writes != 1 {
		t.Fatalf("shared Host reads/writes = %d/%d; want one snapshot and one publication",
			state.reads, state.writes)
	}
	if got, _ := state.value.Int64(); got != 51 {
		t.Fatalf("shared Host value = %d; want 51", got)
	}
	if len(updated) != 2 {
		t.Fatalf("updated argument count = %d; want 2", len(updated))
	}
	for index, argument := range updated {
		if got, convErr := argument.Value.Int64(); convErr != nil || got != 51 {
			t.Fatalf("updated argument %d = %v, %v; want 51", index+1, got, convErr)
		}
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("dispose class instance: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close EvaluationContext: %v", err)
	}
}
