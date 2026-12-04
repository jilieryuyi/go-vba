package interpreter

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type transactionalHostScalarReference struct {
	identity string
	value runtime.Variant
	writes int
	failAt map[int]error
	events *[]string
	name string
}

func (r *transactionalHostScalarReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *transactionalHostScalarReference) Write(value runtime.Variant) error {
	r.writes++
	*r.events = append(*r.events, fmt.Sprintf("%s:%d", r.name, r.writes))
	if err := r.failAt[r.writes]; err != nil {
		return err
	}
	r.value = value.Clone()
	return nil
}

func (r *transactionalHostScalarReference) ArgumentReferenceIdentity() string {
	return r.identity
}

func TestHostProcedureWriteFailureRollsBackInReverseOrderAndAggregatesFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostWriteRollbackOrder",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 10: second = second + 20"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	writeFailure := errors.New("second commit failed")
	firstRollbackFailure := errors.New("first rollback failed")
	secondRollbackFailure := errors.New("second rollback failed")
	events := make([]string, 0, 4)
	first := &transactionalHostScalarReference{
		identity: "first-location", name: "first", events: &events,
		value: runtime.Long(1),
		failAt: map[int]error{2: firstRollbackFailure},
	}
	second := &transactionalHostScalarReference{
		identity: "second-location", name: "second", events: &events,
		value: runtime.Long(2),
		failAt: map[int]error{1: writeFailure, 2: secondRollbackFailure},
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments("HostWriteRollbackOrder", "Mutate", []HostCallArgument{
		{Value: runtime.Empty(), Reference: first},
		{Value: runtime.Empty(), Reference: second},
	})
	if err == nil {
		t.Fatal("expected second Host write to fail")
	}
	var writeErr *HostArgumentWriteError
	if !errors.As(err, &writeErr) {
		t.Fatalf("error type = %T, want *HostArgumentWriteError: %v", err, err)
	}
	if writeErr.InputIndex != 2 || !errors.Is(err, writeFailure) {
		t.Fatalf("write error = %#v; want primary failure at argument 2", writeErr)
	}
	if len(writeErr.RollbackErrors) != 2 {
		t.Fatalf("rollback failures = %d, want 2: %#v", len(writeErr.RollbackErrors), writeErr.RollbackErrors)
	}
	if !errors.Is(err, firstRollbackFailure) || !errors.Is(err, secondRollbackFailure) {
		t.Fatal("aggregate error chain does not expose both rollback failures")
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("failed compensating writes must report potentially inconsistent Host storage")
	}
	wantEvents := []string{"first:1", "second:1", "second:2", "first:2"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Fatalf("Host write order = %#v, want %#v", events, wantEvents)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first Host value = %d; failed rollback should leave committed value 11", got)
	}
	if got, _ := second.value.Int64(); got != 2 {
		t.Fatalf("second Host value = %d; failed write did not mutate storage", got)
	}
	if first.writes != 2 || second.writes != 2 {
		t.Fatalf("Host writes first/second = %d/%d, want 2/2", first.writes, second.writes)
	}
}
