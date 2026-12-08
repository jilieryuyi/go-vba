package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestHostArgumentWriteErrorExposesPrimaryAndRollbackCauses(t *testing.T) {
	writeCause := errors.New("host write failed")
	rollbackCause := errors.New("host rollback failed")
	writeErr := &HostArgumentWriteError{
		InputIndex: 2,
		Cause: writeCause,
		RollbackErrors: []HostArgumentRollbackError{
			{InputIndex: 2, Err: rollbackCause},
		},
	}

	if !errors.Is(writeErr, writeCause) {
		t.Fatal("errors.Is did not find the primary Host write failure")
	}
	if !errors.Is(writeErr, rollbackCause) {
		t.Fatal("errors.Is did not traverse rollback failures")
	}
	var rollbackErr *HostArgumentRollbackError
	if !errors.As(writeErr, &rollbackErr) {
		t.Fatal("errors.As did not expose a typed rollback failure")
	}
	if rollbackErr.InputIndex != 2 || !errors.Is(rollbackErr, rollbackCause) {
		t.Fatalf("rollback error = %#v; want argument 2 wrapping rollback cause", rollbackErr)
	}
	if !writeErr.StorageMayBeInconsistent() {
		t.Fatal("StorageMayBeInconsistent() = false with a failed rollback")
	}
}

func TestHostArgumentWriteErrorReportsConsistentStorageWhenRollbackSucceeds(t *testing.T) {
	writeCause := errors.New("host write failed")
	writeErr := &HostArgumentWriteError{
		InputIndex: 1,
		Cause: writeCause,
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatal("StorageMayBeInconsistent() = true without rollback failures")
	}
	if !errors.Is(writeErr, writeCause) {
		t.Fatal("errors.Is did not preserve the primary write failure")
	}
}

func TestHostArgumentWriteErrorNilReceiverIsSafe(t *testing.T) {
	var writeErr *HostArgumentWriteError
	if got := writeErr.Error(); got != "<nil>" {
		t.Fatalf("nil Error() = %q, want <nil>", got)
	}
	if writeErr.StorageMayBeInconsistent() {
		t.Fatal("nil StorageMayBeInconsistent() = true")
	}
	if got := writeErr.Unwrap(); got != nil {
		t.Fatalf("nil Unwrap() = %#v, want nil", got)
	}
}

func TestHostProcedureUsesSharedDeclarationValidation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostSignatureValidation",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Accept", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Passing: ast.ByVal},
				{Name: "second", Passing: ast.ByVal},
			}, nil, ""),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}
	state := ctx.modules[normalizeIdentifier("HostSignatureValidation")]
	decl := state.procedures[normalizeIdentifier("Accept")]
	// Simulate a malformed/stale declaration entering the Host boundary after
	// registration. The source and Host invocation paths must reject it alike.
	decl.Parameters[1].Name = decl.Parameters[0].Name
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostSignatureValidation", "Accept", nil,
	)
	if !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("Host invocation error = %v, want ErrUnsupportedArgument", err)
	}
}


func TestMapExecutionErrorKeepsTransactionPrimaryVBAErrorAheadOfCleanupHostError(t *testing.T) {
	primaryCause := errors.New("VBA procedure evaluation failed")
	cleanupCause := errors.New("Office Close failed")
	primary := &runtime.RuntimeError{
		Number: 728,
		Description: "primary VBA failure",
		Cause: primaryCause,
	}
	cleanup := runtime.NewHostError(91, "cleanup Host failure", "Office.Workbook.Close", "", 0, cleanupCause)
	transactionErr := &HostArgumentTransactionError{
		Outcome: HostArgumentTransactionOutcome{
			PrimaryError: primary,
			RollbackError: cleanup,
		},
	}

	mapped := MapExecutionError(transactionErr)
	if mapped == nil || mapped.Number != 728 || mapped.Description != "primary VBA failure" {
		t.Fatalf("mapped transaction error = %#v; want primary VBA metadata", mapped)
	}
	for _, cause := range []error{primaryCause, cleanupCause, primary, cleanup} {
		if !errors.Is(mapped, cause) {
			t.Errorf("mapped transaction error lost cause %v", cause)
		}
	}
	var cleanupHost *runtime.HostError
	if !errors.As(mapped, &cleanupHost) || cleanupHost == nil ||
		cleanupHost.Source != "Office.Workbook.Close" {
		t.Fatalf("cleanup HostError should remain discoverable: %#v", cleanupHost)
	}
}
