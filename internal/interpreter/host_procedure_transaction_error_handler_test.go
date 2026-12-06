package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func newHostTransactionErrorHandlerFixture(t *testing.T, moduleName, body string) (*EvaluationContext, *atomicHostTransactionCoordinator, *atomicHostTransactionReference) {
	t.Helper()
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: moduleName,
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateWithErrorHandling", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, body),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	return evaluation, coordinator, reference
}

func TestHostTransactionCommitsWhenCalleeHandlesErrorWithResumeNext(t *testing.T) {
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionHandledCalleeError",
		"On Error Resume Next\nvalue = value + 1\nmissingInCallee = 42",
	)

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionHandledCalleeError",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("callee handled its own error; invocation should succeed: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want committed value 11", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 || coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}

func TestHostTransactionRollsBackWhenCalleeErrorPropagatesToCaller(t *testing.T) {
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionPropagatedCalleeError",
		"value = value + 1\nmissingInCallee = 42",
	)

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionPropagatedCalleeError",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("invocation error = %v, want ErrUnknownIdentifier", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("Host value = %d, want original value 10 after rollback", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 || coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}
