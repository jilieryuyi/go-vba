package interpreter

import (
	"errors"
	"strings"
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


func TestHostCommitFailureIsNotSwallowedByCalleeResumeNext(t *testing.T) {
	commitFailure := errors.New("Host publication rejected after VBA returned")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostCommitFailureOutsideVBAHandler",
		"On Error Resume Next\nvalue = value + 1\nmissingInCallee = 42",
	)
	coordinator.commitErr = commitFailure

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostCommitFailureOutsideVBAHandler",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded although Host Commit failed after VBA returned")
	}
	if !errors.Is(err, commitFailure) {
		t.Fatalf("invocation error %v does not preserve Host Commit failure", err)
	}
	if errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("callee's handled VBA error leaked into invocation result: %v", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invocation error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateCommitFailed ||
		!outcome.CommitAttempted || outcome.CommitSucceeded || outcome.CommitOutcomeUnknown ||
		!errors.Is(outcome.CommitError, commitFailure) {
		t.Fatalf("Commit outcome = %#v, want definite Commit failure", outcome)
	}
	if outcome.RollbackAttempted {
		t.Fatalf("definite Commit failure after dispatch must not be rolled back automatically: %#v", outcome)
	}
	if !outcome.CloseAttempted || !outcome.CloseSucceeded {
		t.Fatalf("Close outcome = %#v, want successful Close", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("Host value = %d, want unchanged value 10 after rejected Commit", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostCommitFailureIsNotSwallowedAfterGoToResumeNextHandler(t *testing.T) {
	commitFailure := errors.New("Host Commit failed after Resume Next")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostCommitFailureAfterGoToHandler",
		"On Error GoTo Handler\nvalue = value + 1\nmissingInCallee = 42\nGoTo Done\nHandler:\nResume Next\nDone:",
	)
	coordinator.commitErr = commitFailure

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostCommitFailureAfterGoToHandler",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil || !errors.Is(err, commitFailure) {
		t.Fatalf("invocation error = %v, want Host Commit failure", err)
	}
	if errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("handled VBA error escaped the procedure: %v", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("invocation error type = %T, want *HostArgumentTransactionError", err)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateCommitFailed ||
		!transactionErr.Outcome.CommitAttempted || transactionErr.Outcome.RollbackAttempted {
		t.Fatalf("transaction outcome = %#v, want definite post-handler Commit failure", transactionErr.Outcome)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionCommitsAfterCalleeGoToHandlerResumeNext(t *testing.T) {
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionGoToHandlerCommit",
		"On Error GoTo Handler\nvalue = value + 1\nmissingInCallee = 42\nGoTo Done\nHandler:\nResume Next\nDone:",
	)

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionGoToHandlerCommit",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("handled VBA error should allow Host transaction Commit: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want committed value 11", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionCallerHandlerCommitsAfterNestedCalleeError(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostNestedCalleeErrorPropagation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("FailingCallee", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1\nmissingInNestedCallee = 42"),
			procedure("MutateWithCallerHandler", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil,
				"On Error GoTo Handler\n" +
					"FailingCallee value\n" +
					"afterCall = 1\n" +
					"GoTo Done\n" +
					"Handler:\n" +
					"capturedNumber = Err.Number\n" +
					"capturedDescription = Err.Description\n" +
					"Resume Next\n" +
					"Done:"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"afterCall": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
	} {
		if err := evaluation.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostNestedCalleeErrorPropagation",
		"MutateWithCallerHandler",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("caller handler should recover nested callee error and allow Commit: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want committed value 11", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	for name, want := range map[string]int64{"afterCall": 1} {
		value, resolveErr := evaluation.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	number, resolveErr := evaluation.Resolve("capturedNumber")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if got, valueErr := number.Int64(); valueErr != nil || got == 0 {
		t.Errorf("capturedNumber = %v, %v; want non-zero VBA error number", number, valueErr)
	}
	description, resolveErr := evaluation.Resolve("capturedDescription")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if got, valueErr := description.Text(); valueErr != nil || got == "" {
		t.Errorf("capturedDescription = %q, %v; want non-empty error description", got, valueErr)
	}
}


func TestHostTransactionCallerHandlerReceivesErrorRaisedInsideCalleeHandler(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostNestedHandlerFailurePropagation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("CalleeWithFailingHandler", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil,
				"On Error GoTo Handler\n"+
					"value = value + 1\n"+
					"missingInCallee = 42\n"+
					"GoTo Done\n"+
					"Handler:\n"+
					"missingInsideHandler = 99\n"+
					"Resume Next\n"+
					"Done:"),
			procedure("CallerHandlesHandlerFailure", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil,
				"On Error GoTo CallerHandler\n"+
					"CalleeWithFailingHandler value\n"+
					"afterCall = 1\n"+
					"GoTo Done\n"+
					"CallerHandler:\n"+
					"capturedNumber = Err.Number\n"+
					"capturedDescription = Err.Description\n"+
					"Resume Next\n"+
					"Done:"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"afterCall": runtime.Long(0),
		"capturedNumber": runtime.Long(0),
		"capturedDescription": runtime.String(""),
	} {
		if err := evaluation.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostNestedHandlerFailurePropagation",
		"CallerHandlesHandlerFailure",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("caller handler should recover error raised inside callee's active handler: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want committed value 11", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	afterCall, resolveErr := evaluation.Resolve("afterCall")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if got, valueErr := afterCall.Int64(); valueErr != nil || got != 1 {
		t.Errorf("afterCall = %v, %v; want 1 after caller Resume Next", afterCall, valueErr)
	}
	number, resolveErr := evaluation.Resolve("capturedNumber")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if got, valueErr := number.Int64(); valueErr != nil || got == 0 {
		t.Errorf("capturedNumber = %v, %v; want non-zero error number from failed handler", number, valueErr)
	}
	description, resolveErr := evaluation.Resolve("capturedDescription")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if got, valueErr := description.Text(); valueErr != nil || got == "" {
		t.Errorf("capturedDescription = %q, %v; want non-empty error description", got, valueErr)
	}
}


func TestHostTransactionRollsBackWhenNestedCalleeHandlerErrorIsUnhandled(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostNestedHandlerFailureUnhandled",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("CalleeWithFailingHandler", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil,
				"On Error GoTo Handler\n"+
					"value = value + 1\n"+
					"missingInCallee = 42\n"+
					"GoTo Done\n"+
					"Handler:\n"+
					"missingInsideHandler = 99\n"+
					"Resume Next\n"+
					"Done:"),
			procedure("CallerWithoutHandler", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "CalleeWithFailingHandler value\nafterCall = 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	if err := evaluation.DeclareVariable("afterCall", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostNestedHandlerFailureUnhandled",
		"CallerWithoutHandler",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded although the callee's active error handler raised an unhandled second error")
	}
	if !errors.Is(err, ErrUnknownIdentifier) {
		t.Fatalf("invocation error = %v, want propagated ErrUnknownIdentifier", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Fatalf("Host value = %d, want original value 10 after rollback", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Fatalf("adapter lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	afterCall, resolveErr := evaluation.Resolve("afterCall")
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	if got, valueErr := afterCall.Int64(); valueErr != nil || got != 0 {
		t.Errorf("afterCall = %v, %v; want 0 because caller did not resume", afterCall, valueErr)
	}
}


func TestHostTransactionCommitsAfterResumeRetriesOnlyFailingStatement(t *testing.T) {
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionResumeRetry",
		"On Error GoTo Handler\n"+
			"value = value + 1\n"+
			"quotient = 10 / divisor\n"+
			"GoTo Done\n"+
			"Handler:\n"+
			"divisor = 2\n"+
			"Resume\n"+
			"Done:",
	)
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
	} {
		if err := evaluation.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionResumeRetry",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("Resume should retry the failing division and allow Host Commit: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want 11; preceding ByRef mutation must not run twice", got)
	}
	quotient, err := evaluation.Resolve("quotient")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := quotient.Float64(); valueErr != nil || got != 5 {
		t.Fatalf("quotient = %v, %v; want 5 after Resume retry", quotient, valueErr)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if evaluation.resumeState.handlerActive {
		t.Fatal("error handler remained active after successful Resume retry")
	}
}


func TestHostTransactionCommitsAfterResumeNextSkipsOnlyFailingStatement(t *testing.T) {
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionResumeNext",
		"On Error GoTo Handler\n"+
			"value = value + 1\n"+
			"quotient = 10 / divisor\n"+
			"afterFailure = 7\n"+
			"GoTo Done\n"+
			"Handler:\n"+
			"Resume Next\n"+
			"Done:",
	)
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
		"afterFailure": runtime.Long(0),
	} {
		if err := evaluation.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionResumeNext",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("Resume Next should skip the failed division and continue: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want 11; completed ByRef mutation must not repeat", got)
	}
	after, err := evaluation.Resolve("afterFailure")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := after.Int64(); valueErr != nil || got != 7 {
		t.Fatalf("afterFailure = %v, %v; want 7 after Resume Next", after, valueErr)
	}
	quotient, err := evaluation.Resolve("quotient")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := quotient.Int64(); valueErr != nil || got != 0 {
		t.Fatalf("quotient = %v, %v; failed statement must remain unexecuted", quotient, valueErr)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if evaluation.resumeState.handlerActive {
		t.Fatal("error handler remained active after Resume Next")
	}
}

func TestHostTransactionCommitsAfterResumeLabelTransfer(t *testing.T) {
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionResumeLabel",
		"On Error GoTo Handler\n"+
			"value = value + 1\n"+
			"missingInCallee = 42\n"+
			"GoTo Done\n"+
			"Handler:\n"+
			"Resume Recovery\n"+
			"Recovery:\n"+
			"recovered = 9\n"+
			"Done:",
	)
	if err := evaluation.DeclareVariable("recovered", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionResumeLabel",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("Resume label should transfer control and allow Host Commit: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want 11 after label recovery", got)
	}
	recovered, err := evaluation.Resolve("recovered")
	if err != nil {
		t.Fatal(err)
	}
	if got, valueErr := recovered.Int64(); valueErr != nil || got != 9 {
		t.Fatalf("recovered = %v, %v; want 9 at Resume label target", recovered, valueErr)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if evaluation.resumeState.handlerActive {
		t.Fatal("error handler remained active after Resume label")
	}
}


func TestHostTransactionNestedCalleeResumeKeepsCallerHandlerAndContinuation(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostNestedCalleeResumeIsolation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("CalleeRetriesOwnFailure", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil,
				"On Error GoTo CalleeFailed\n"+
					"value = value + 1\n"+
					"quotient = 10 / divisor\n"+
					"Exit Sub\n"+
					"CalleeFailed:\n"+
					"divisor = 2\n"+
					"Resume"),
			procedure("CallerKeepsOwnHandler", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil,
				"On Error GoTo CallerFailed\n"+
					"CalleeRetriesOwnFailure value\n"+
					"afterCall = 1\n"+
					"Err.Raise 723, \"caller.after.callee\", \"caller handler still enabled\"\n"+
					"Exit Sub\n"+
					"CallerFailed:\n"+
					"callerErrorNumber = Err.Number\n"+
					"Resume Next"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"divisor": runtime.Long(0),
		"quotient": runtime.Long(0),
		"afterCall": runtime.Long(0),
		"callerErrorNumber": runtime.Long(0),
	} {
		if err := evaluation.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostNestedCalleeResumeIsolation",
		"CallerKeepsOwnHandler",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err != nil {
		t.Fatalf("callee Resume and caller's independent handler should complete: %v", err)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
		t.Fatalf("Host value = %d, want 11; callee Resume must not replay caller/callee completed ByRef mutation", got)
	}
	for name, want := range map[string]int64{"afterCall": 1, "callerErrorNumber": 723} {
		value, resolveErr := evaluation.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != want {
			t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
		}
	}
	// VBA floating-point division always yields a Double, so the resumed
	// assignment has to be read as a floating value.
	quotient, quotientErr := evaluation.Resolve("quotient")
	if quotientErr != nil {
		t.Fatalf("resolve quotient: %v", quotientErr)
	}
	if got, valueErr := quotient.Float64(); valueErr != nil || got != 5 {
		t.Errorf("quotient = %v, %v; want 5", quotient, valueErr)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
		coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
		t.Fatalf("Host transaction Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	if evaluation.resumeState.handlerActive {
		t.Fatal("callee or caller handler state leaked after nested Resume recovery")
	}
}


func TestHostTransactionNestedCalleeResumeNextAndLabelKeepCallerHandler(t *testing.T) {
	tests := []struct {
		name          string
		calleeBody    string
		wantRecovered int64
	}{
		{
			name: "ResumeNext",
			calleeBody: "On Error GoTo CalleeFailed\n" +
				"value = value + 1\n" +
				"missingInCallee = 42\n" +
				"calleeRecovered = 1\n" +
				"Exit Sub\n" +
				"CalleeFailed:\n" +
				"Resume Next",
			wantRecovered: 1,
		},
		{
			name: "ResumeLabel",
			calleeBody: "On Error GoTo CalleeFailed\n" +
				"value = value + 1\n" +
				"missingInCallee = 42\n" +
				"Exit Sub\n" +
				"CalleeFailed:\n" +
				"Resume Recovery\n" +
				"Recovery:\n" +
				"calleeRecovered = 2",
			wantRecovered: 2,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			module := &ast.Module{
				Name: "HostNestedCallee" + test.name,
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("RecoveringCallee", ast.SubProcedure, []*ast.Parameter{
						{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					}, nil, test.calleeBody),
					procedure("CallerOwnsIndependentHandler", ast.SubProcedure, []*ast.Parameter{
						{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					}, nil,
						"On Error GoTo CallerFailed\n"+
							"RecoveringCallee value\n"+
							"afterCall = 1\n"+
							"Err.Raise 724, \"caller.after.recovery\", \"caller handler remains enabled\"\n"+
							"Exit Sub\n"+
							"CallerFailed:\n"+
							"callerErrorNumber = Err.Number\n"+
							"Resume Next"),
				},
			}
			if err := evaluation.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			for name, initial := range map[string]runtime.Variant{
				"calleeRecovered": runtime.Long(0),
				"afterCall": runtime.Long(0),
				"callerErrorNumber": runtime.Long(0),
			} {
				if err := evaluation.DeclareVariable(name, initial); err != nil {
					t.Fatalf("declare %s: %v", name, err)
				}
			}
			coordinator := &atomicHostTransactionCoordinator{
				values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
			}
			reference := &atomicHostTransactionReference{
				coordinator: coordinator,
				domain: "workbook-1",
				location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
			}

			_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
				"HostNestedCallee"+test.name,
				"CallerOwnsIndependentHandler",
				[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
			)
			if err != nil {
				t.Fatalf("nested %s recovery and caller handler should complete: %v", test.name, err)
			}
			if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
				t.Errorf("Host value = %d, want 11; nested recovery must not replay ByRef mutation", got)
			}
			for name, want := range map[string]int64{
				"calleeRecovered": test.wantRecovered,
				"afterCall": 1,
				"callerErrorNumber": 724,
			} {
				value, resolveErr := evaluation.Resolve(name)
				if resolveErr != nil {
					t.Fatalf("resolve %s: %v", name, resolveErr)
				}
				if got, valueErr := value.Int64(); valueErr != nil || got != want {
					t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
				}
			}
			if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
				coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
				t.Errorf("Host transaction Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
					coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
			}
			if evaluation.resumeState.handlerActive {
				t.Error("handler-active state leaked after nested recovery")
			}
		})
	}
}


func TestHostTransactionThreeLevelErrorRecoveryRespectsHandlerOwnership(t *testing.T) {
	tests := []struct {
		name                  string
		middleHandlesLeaf     bool
		wantMiddleError       int64
		wantRootError         int64
		wantAfterLeaf         int64
		wantAfterMiddle       int64
	}{
		{
			name:              "MiddleHandlesLeaf",
			middleHandlesLeaf: true,
			wantMiddleError:   725,
			wantRootError:     726,
			wantAfterLeaf:     1,
			wantAfterMiddle:   1,
		},
		{
			name:            "RootHandlesPropagatedLeafError",
			wantRootError:   725,
			wantAfterLeaf:   0,
			// Resume Next in RootFailed resumes after the faulting
			// "MiddleCallsLeaf value" call, so "afterMiddle = 1" still runs.
			wantAfterMiddle: 1,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			middleBody := "value = value + 1\nLeafRaisesError\nafterLeaf = 1"
			if test.middleHandlesLeaf {
				middleBody = "On Error GoTo MiddleFailed\n" + middleBody +
					"\nExit Sub\nMiddleFailed:\nmiddleErrorNumber = Err.Number\nmiddleErrorSource = Err.Source\nmiddleErrorDescription = Err.Description\nResume Next"
			}
			rootBody := "On Error GoTo RootFailed\nMiddleCallsLeaf value\nafterMiddle = 1\n"
			if test.middleHandlesLeaf {
				rootBody += "Err.Raise 726, \"root.after.middle\", \"root handler remains enabled\"\n"
			}
			rootBody += "Exit Sub\nRootFailed:\nrootErrorNumber = Err.Number\nrootErrorSource = Err.Source\nrootErrorDescription = Err.Description\nResume Next"

			module := &ast.Module{
				Name: "HostThreeLevel" + test.name,
				Kind: ast.StandardModule,
				Declarations: []ast.Declaration{
					procedure("LeafRaisesError", ast.SubProcedure, nil, nil,
						"Err.Raise 725, \"leaf.origin\", \"leaf failure\""),
					procedure("MiddleCallsLeaf", ast.SubProcedure, []*ast.Parameter{
						{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					}, nil, middleBody),
					procedure("RootHandlesChain", ast.SubProcedure, []*ast.Parameter{
						{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
					}, nil, rootBody),
				},
			}
			if err := evaluation.RegisterModule(module); err != nil {
				t.Fatalf("register module: %v", err)
			}
			for name, initial := range map[string]runtime.Variant{
				"middleErrorNumber": runtime.Long(0),
				"middleErrorSource": runtime.String(""),
				"middleErrorDescription": runtime.String(""),
				"rootErrorNumber": runtime.Long(0),
				"rootErrorSource": runtime.String(""),
				"rootErrorDescription": runtime.String(""),
				"afterLeaf": runtime.Long(0),
				"afterMiddle": runtime.Long(0),
			} {
				if err := evaluation.DeclareVariable(name, initial); err != nil {
					t.Fatalf("declare %s: %v", name, err)
				}
			}
			coordinator := &atomicHostTransactionCoordinator{
				values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
			}
			reference := &atomicHostTransactionReference{
				coordinator: coordinator,
				domain: "workbook-1",
				location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
			}

			_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
				"HostThreeLevel"+test.name,
				"RootHandlesChain",
				[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
			)
			if err != nil {
				t.Fatalf("three-level error recovery should complete: %v", err)
			}
			if got, _ := coordinator.values["cell-A1"].Int64(); got != 11 {
				t.Errorf("Host ByRef value = %d, want 11; completed Middle mutation must not be replayed", got)
			}
			for name, want := range map[string]int64{
				"middleErrorNumber": test.wantMiddleError,
				"rootErrorNumber": test.wantRootError,
				"afterLeaf": test.wantAfterLeaf,
				"afterMiddle": test.wantAfterMiddle,
			} {
				value, resolveErr := evaluation.Resolve(name)
				if resolveErr != nil {
					t.Fatalf("resolve %s: %v", name, resolveErr)
				}
				if got, valueErr := value.Int64(); valueErr != nil || got != want {
					t.Errorf("%s = %v, %v; want %d", name, value, valueErr, want)
				}
			}
			if coordinator.beginCalls != 1 || coordinator.commitCalls != 1 ||
				coordinator.rollbackCalls != 0 || coordinator.closeCalls != 1 {
				t.Errorf("Host transaction Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/1/0/1",
					coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
			}
			wantMetadata := map[string]string{
				"rootErrorSource": "leaf.origin", "rootErrorDescription": "leaf failure",
			}
			if test.middleHandlesLeaf {
				wantMetadata["middleErrorSource"] = "leaf.origin"
				wantMetadata["middleErrorDescription"] = "leaf failure"
				wantMetadata["rootErrorSource"] = "root.after.middle"
				wantMetadata["rootErrorDescription"] = "root handler remains enabled"
			}
			for name, want := range wantMetadata {
				value, resolveErr := evaluation.Resolve(name)
				if resolveErr != nil {
					t.Fatalf("resolve %s: %v", name, resolveErr)
				}
				got, valueErr := value.Text()
				if valueErr != nil || got != want {
					t.Errorf("%s = %q, %v; want %q", name, got, valueErr, want)
				}
			}
			if evaluation.resumeState.handlerActive {
				t.Error("handler-active state leaked after three-level recovery")
			}
		})
	}
}


func TestHostTransactionThreeLevelUnhandledLeafErrorRollsBack(t *testing.T) {
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostThreeLevelUnhandledRollback",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("RollbackLeaf", ast.SubProcedure, nil, nil,
				"Err.Raise 727, \"rollback.leaf\", \"unhandled leaf failure\""),
			procedure("RollbackMiddle", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1\nRollbackLeaf\nafterLeaf = 1"),
			procedure("RollbackRoot", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "RollbackMiddle value\nafterMiddle = 1"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	for name, initial := range map[string]runtime.Variant{
		"afterLeaf": runtime.Long(0),
		"afterMiddle": runtime.Long(0),
	} {
		if err := evaluation.DeclareVariable(name, initial); err != nil {
			t.Fatalf("declare %s: %v", name, err)
		}
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10)},
	}
	reference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostThreeLevelUnhandledRollback",
		"RollbackRoot",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("unhandled Leaf error should propagate through Middle and Root")
	}

	mappedError := MapExecutionError(err)
	if mappedError == nil {
		t.Fatal("MapExecutionError returned nil for the unhandled three-level Leaf error")
	}
	if mappedError.Number != 727 || mappedError.Source != "rollback.leaf" ||
		mappedError.Description != "unhandled leaf failure" {
		t.Errorf("mapped Host-facing error = number %d, source %q, description %q; want 727, rollback.leaf, unhandled leaf failure",
			mappedError.Number, mappedError.Source, mappedError.Description)
	}
	if got, valueErr := coordinator.values["cell-A1"].Int64(); valueErr != nil || got != 10 {
		t.Errorf("Host ByRef value after rollback = %d, %v; want original value 10", got, valueErr)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Errorf("Host transaction Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
	for name := range map[string]struct{}{"afterLeaf": {}, "afterMiddle": {}} {
		value, resolveErr := evaluation.Resolve(name)
		if resolveErr != nil {
			t.Fatalf("resolve %s: %v", name, resolveErr)
		}
		if got, valueErr := value.Int64(); valueErr != nil || got != 0 {
			t.Errorf("%s = %v, %v; want 0 because execution must stop at the unhandled error", name, value, valueErr)
		}
	}
	if evaluation.resumeState.handlerActive {
		t.Error("handler-active state leaked after unhandled three-level error")
	}
}


func TestHostTransactionCleanupFailuresPreserveOriginalVBARuntimeMetadata(t *testing.T) {
	rollbackCause := errors.New("adapter rollback failed after VBA exception")
	closeCause := errors.New("adapter close failed after VBA exception")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionCleanupPreservesVBAMetadata",
		"value = value + 1\nErr.Raise 728, \"vba.primary.source\", \"primary VBA failure\"",
	)
	coordinator.panicRollbackCause = rollbackCause
	coordinator.panicCloseCause = closeCause

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionCleanupPreservesVBAMetadata",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded after VBA exception and transaction cleanup failures")
	}

	mapped := MapExecutionError(err)
	if mapped == nil {
		t.Fatal("MapExecutionError returned nil for aggregated transaction failure")
	}
	if mapped.Number != 728 || mapped.Source != "vba.primary.source" ||
		mapped.Description != "primary VBA failure" {
		t.Errorf("mapped primary VBA metadata = (%d, %q, %q); want (728, vba.primary.source, primary VBA failure)",
			mapped.Number, mapped.Source, mapped.Description)
	}

	if !errors.Is(err, rollbackCause) || !errors.Is(err, closeCause) {
		t.Errorf("aggregate error %v lost rollback or Close failure", err)
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	primary := MapExecutionError(transactionErr.Outcome.PrimaryError)
	if primary == nil || primary.Number != 728 || primary.Source != "vba.primary.source" ||
		primary.Description != "primary VBA failure" {
		t.Errorf("transaction primary error metadata = %#v", primary)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateRollbackFailed ||
		!outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!errors.Is(outcome.RollbackError, rollbackCause) {
		t.Errorf("transaction rollback outcome = %#v; want failed rollback retaining panic cause", outcome)
	}
	if !outcome.CloseAttempted || outcome.CloseSucceeded ||
		!errors.Is(outcome.CloseError, closeCause) || outcome.CommitAttempted {
		t.Errorf("transaction Close/Commit outcome = %#v; want failed Close and no Commit", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Errorf("Host value after rollback = %d, want original value 10", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Errorf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionReturnedCleanupErrorsPreserveOriginalVBAMetadata(t *testing.T) {
	rollbackFailure := errors.New("adapter returned rollback failure")
	closeFailure := errors.New("adapter returned Close failure")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionReturnedCleanupPreservesVBAMetadata",
		"value = value + 1\nErr.Raise 729, \"vba.returned.cleanup\", \"primary returned-cleanup failure\"",
	)
	coordinator.rollbackErr = rollbackFailure
	coordinator.closeErr = closeFailure

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionReturnedCleanupPreservesVBAMetadata",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded after VBA exception and returned cleanup errors")
	}

	mapped := MapExecutionError(err)
	if mapped == nil || mapped.Number != 729 ||
		mapped.Source != "vba.returned.cleanup" ||
		mapped.Description != "primary returned-cleanup failure" {
		t.Errorf("mapped VBA metadata = %#v; want Number=729 and original Source/Description", mapped)
	}
	if !errors.Is(err, rollbackFailure) || !errors.Is(err, closeFailure) {
		t.Errorf("aggregate error %v lost returned Rollback or Close error", err)
	}

	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateRollbackFailed || outcome.PrimaryError == nil {
		t.Errorf("transaction outcome = %#v; want primary error and failed rollback", outcome)
	}
	primary := MapExecutionError(outcome.PrimaryError)
	if primary == nil || primary.Number != 729 ||
		primary.Source != "vba.returned.cleanup" ||
		primary.Description != "primary returned-cleanup failure" {
		t.Errorf("structured primary error metadata = %#v", primary)
	}
	if !errors.Is(outcome.RollbackError, rollbackFailure) ||
		!errors.Is(outcome.CloseError, closeFailure) ||
		!outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!outcome.CloseAttempted || outcome.CloseSucceeded || outcome.CommitAttempted {
		t.Errorf("cleanup outcome = %#v; want both returned errors and no Commit", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Errorf("Host value after failed rollback = %d, want unchanged value 10", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Errorf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionStageFailurePreservesArgumentAndCleanupDiagnostics(t *testing.T) {
	stageFailure := errors.New("adapter rejected staged value")
	rollbackFailure := errors.New("adapter could not discard staged writes")
	closeFailure := errors.New("adapter could not close transaction")
	evaluation, coordinator, reference := newHostTransactionErrorHandlerFixture(
		t,
		"HostTransactionStageFailureDiagnostics",
		"value = value + 1",
	)
	coordinator.stageErr = stageFailure
	coordinator.rollbackErr = rollbackFailure
	coordinator.closeErr = closeFailure

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionStageFailureDiagnostics",
		"MutateWithErrorHandling",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if err == nil {
		t.Fatal("invocation succeeded after Host Stage rejected the ByRef value")
	}
	if !errors.Is(err, stageFailure) || !errors.Is(err, rollbackFailure) || !errors.Is(err, closeFailure) {
		t.Fatalf("aggregate error lost Stage/Rollback/Close causes: %v", err)
	}

	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.State != HostArgumentTransactionStateRollbackFailed {
		t.Errorf("transaction state = %q, want rollback-failed", outcome.State)
	}
	if outcome.PrimaryError == nil {
		t.Fatal("structured primary error is nil")
	}
	if !errors.Is(outcome.PrimaryError, stageFailure) {
		t.Errorf("primary error = %v, want Stage failure", outcome.PrimaryError)
	}
	if !strings.Contains(outcome.PrimaryError.Error(), "argument 1") {
		t.Errorf("primary error %q does not identify failing ByRef argument 1", outcome.PrimaryError)
	}
	if !outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!errors.Is(outcome.RollbackError, rollbackFailure) {
		t.Errorf("Rollback outcome = %#v; want failed rollback with cause", outcome)
	}
	if !outcome.CloseAttempted || outcome.CloseSucceeded ||
		!errors.Is(outcome.CloseError, closeFailure) || outcome.CommitAttempted {
		t.Errorf("Close/Commit outcome = %#v; want failed Close and no Commit", outcome)
	}
	if got, _ := coordinator.values["cell-A1"].Int64(); got != 10 {
		t.Errorf("Host value = %d, want original value 10", got)
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Errorf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionSecondByRefStageFailureReportsParameterAndDiscardsEarlierStage(t *testing.T) {
	stageFailure := errors.New("adapter rejected second staged value")
	rollbackFailure := errors.New("adapter rollback failed after partial staging")
	closeFailure := errors.New("adapter close failed after partial staging")
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostTransactionSecondStageFailure",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateTwoValues", ast.SubProcedure, []*ast.Parameter{
				{Name: "firstValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "secondValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "firstValue = firstValue + 1\nsecondValue = secondValue + 2"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{
			"cell-A1": runtime.Long(10),
			"cell-B1": runtime.Long(20),
		},
		stageErr: stageFailure,
		stageErrAt: 2,
		rollbackErr: rollbackFailure,
		closeErr: closeFailure,
	}
	firstReference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"},
	}
	secondReference := &atomicHostTransactionReference{
		coordinator: coordinator,
		domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-B1", Handle: "opaque:cell-B1"},
	}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments(
		"HostTransactionSecondStageFailure",
		"MutateTwoValues",
		[]HostCallArgument{
			{Value: runtime.Empty(), Reference: firstReference},
			{Value: runtime.Empty(), Reference: secondReference},
		},
	)
	if err == nil {
		t.Fatal("invocation succeeded after second Host Stage failed")
	}
	for _, cause := range []error{stageFailure, rollbackFailure, closeFailure} {
		if !errors.Is(err, cause) {
			t.Errorf("aggregate error %v lost cause %v", err, cause)
		}
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError: %v", err, err)
	}
	outcome := transactionErr.Outcome
	if outcome.PrimaryError == nil {
		t.Fatal("structured primary error is nil")
	}
	if !errors.Is(outcome.PrimaryError, stageFailure) {
		t.Errorf("primary error = %v, want second Stage failure", outcome.PrimaryError)
	}
	if !strings.Contains(outcome.PrimaryError.Error(), "argument 2") {
		t.Errorf("primary error %q does not identify failing argument 2", outcome.PrimaryError)
	}
	if outcome.State != HostArgumentTransactionStateRollbackFailed ||
		!outcome.RollbackAttempted || outcome.RollbackSucceeded ||
		!errors.Is(outcome.RollbackError, rollbackFailure) ||
		!outcome.CloseAttempted || outcome.CloseSucceeded ||
		!errors.Is(outcome.CloseError, closeFailure) || outcome.CommitAttempted {
		t.Errorf("transaction outcome = %#v; want failed Rollback/Close and no Commit", outcome)
	}
	if coordinator.stageCalls != 2 {
		t.Errorf("Stage calls = %d, want 2 (first staged, second rejected)", coordinator.stageCalls)
	}
	for identity, want := range map[string]int64{"cell-A1": 10, "cell-B1": 20} {
		if got, _ := coordinator.values[identity].Int64(); got != want {
			t.Errorf("Host value %s = %d, want %d; staged values must not publish partially", identity, got, want)
		}
	}
	if coordinator.beginCalls != 1 || coordinator.commitCalls != 0 ||
		coordinator.rollbackCalls != 1 || coordinator.closeCalls != 1 {
		t.Errorf("transaction lifecycle Begin/Commit/Rollback/Close = %d/%d/%d/%d, want 1/0/1/1",
			coordinator.beginCalls, coordinator.commitCalls, coordinator.rollbackCalls, coordinator.closeCalls)
	}
}


func TestHostTransactionRollbackClearsPrivateStageMutationBeforeError(t *testing.T) {
	stageFailure := errors.New("adapter mutated staging buffer then rejected argument")
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostTransactionPartialStageMutation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateTwoValues", ast.SubProcedure, []*ast.Parameter{
				{Name: "firstValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "secondValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "firstValue = firstValue + 1\nsecondValue = secondValue + 2"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10), "cell-B1": runtime.Long(20)},
		stageErr: stageFailure,
		stageErrAt: 2,
		stageMutateBeforeFailure: true,
	}
	firstReference := &atomicHostTransactionReference{coordinator: coordinator, domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"}}
	secondReference := &atomicHostTransactionReference{coordinator: coordinator, domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-B1", Handle: "opaque:cell-B1"}}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments("HostTransactionPartialStageMutation", "MutateTwoValues", []HostCallArgument{
		{Value: runtime.Empty(), Reference: firstReference},
		{Value: runtime.Empty(), Reference: secondReference},
	})
	if err == nil || !errors.Is(err, stageFailure) {
		t.Fatalf("invocation error = %v, want Stage failure", err)
	}
	if coordinator.lastTransaction == nil {
		t.Fatal("coordinator did not retain the transaction handle for inspection")
	}
	if len(coordinator.lastTransaction.staged) != 0 {
		t.Errorf("private staged values after Rollback = %#v, want empty staging buffer", coordinator.lastTransaction.staged)
	}
	for identity, want := range map[string]int64{"cell-A1": 10, "cell-B1": 20} {
		if got, _ := coordinator.values[identity].Int64(); got != want {
			t.Errorf("published Host value %s = %d, want %d", identity, got, want)
		}
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateRolledBack ||
		!transactionErr.Outcome.RollbackAttempted || !transactionErr.Outcome.RollbackSucceeded ||
		transactionErr.Outcome.CommitAttempted {
		t.Errorf("transaction outcome = %#v; want successful rollback and no Commit", transactionErr.Outcome)
	}
	if coordinator.stageCalls != 2 || coordinator.rollbackCalls != 1 || coordinator.commitCalls != 0 {
		t.Errorf("Stage/Rollback/Commit calls = %d/%d/%d, want 2/1/0",
			coordinator.stageCalls, coordinator.rollbackCalls, coordinator.commitCalls)
	}
}

func TestHostTransactionLaterStagePanicRollsBackPrivateStageMutations(t *testing.T) {
	panicCause := errors.New("adapter panicked after mutating staging buffer")
	evaluation := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostTransactionLaterStagePanic",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("MutateTwoValues", ast.SubProcedure, []*ast.Parameter{
				{Name: "firstValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "secondValue", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "firstValue = firstValue + 1\nsecondValue = secondValue + 2"),
		},
	}
	if err := evaluation.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	coordinator := &atomicHostTransactionCoordinator{
		values: map[string]runtime.Variant{"cell-A1": runtime.Long(10), "cell-B1": runtime.Long(20)},
		panicStageCause: panicCause,
		stagePanicAt: 2,
		stageMutateBeforeFailure: true,
	}
	firstReference := &atomicHostTransactionReference{coordinator: coordinator, domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-A1", Handle: "opaque:cell-A1"}}
	secondReference := &atomicHostTransactionReference{coordinator: coordinator, domain: "workbook-1",
		location: runtime.HostArgumentTransactionLocation{Identity: "cell-B1", Handle: "opaque:cell-B1"}}

	_, _, err := evaluation.InvokePublicProcedureWithHostArguments("HostTransactionLaterStagePanic", "MutateTwoValues", []HostCallArgument{
		{Value: runtime.Empty(), Reference: firstReference},
		{Value: runtime.Empty(), Reference: secondReference},
	})
	if err == nil || !errors.Is(err, panicCause) {
		t.Fatalf("invocation error = %v, want wrapped Stage panic cause", err)
	}
	if coordinator.lastTransaction == nil {
		t.Fatal("coordinator did not retain the transaction handle for inspection")
	}
	if len(coordinator.lastTransaction.staged) != 0 {
		t.Errorf("private staged values after panic rollback = %#v, want empty staging buffer", coordinator.lastTransaction.staged)
	}
	for identity, want := range map[string]int64{"cell-A1": 10, "cell-B1": 20} {
		if got, _ := coordinator.values[identity].Int64(); got != want {
			t.Errorf("published Host value %s = %d, want %d", identity, got, want)
		}
	}
	var transactionErr *HostArgumentTransactionError
	if !errors.As(err, &transactionErr) {
		t.Fatalf("error type = %T, want *HostArgumentTransactionError", err)
	}
	if transactionErr.Outcome.State != HostArgumentTransactionStateRolledBack ||
		!transactionErr.Outcome.RollbackAttempted || !transactionErr.Outcome.RollbackSucceeded ||
		transactionErr.Outcome.CommitAttempted {
		t.Errorf("transaction outcome = %#v; want successful rollback and no Commit", transactionErr.Outcome)
	}
	if coordinator.stageCalls != 2 || coordinator.rollbackCalls != 1 || coordinator.commitCalls != 0 {
		t.Errorf("Stage/Rollback/Commit calls = %d/%d/%d, want 2/1/0",
			coordinator.stageCalls, coordinator.rollbackCalls, coordinator.commitCalls)
	}
}
