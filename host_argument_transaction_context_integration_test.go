package govba_test

import (
	"context"
	"errors"
	"testing"

	govba "github.com/jilieryuyi/go-vba"
	"github.com/jilieryuyi/go-vba/internal/interpreter"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type contextTransferTestTransaction struct {
	govba.HostArgumentTransaction
	closeCalls int
	firstErr   error
}

func (tx *contextTransferTestTransaction) Close() error {
	tx.closeCalls++
	if tx.closeCalls == 1 {
		return tx.firstErr
	}
	return nil
}

type contextTransferTestCoordinator struct {
	govba.HostArgumentTransactionCoordinator
	transaction *contextTransferTestTransaction
}

func (*contextTransferTestCoordinator) Identity() string { return "context-transfer-test" }

func (c *contextTransferTestCoordinator) Begin(
	context.Context,
	string,
	[]govba.HostArgumentLocation,
) (govba.HostArgumentTransaction, error) {
	return nil, errors.New("legacy Begin must not be called")
}

func (c *contextTransferTestCoordinator) BeginHostArgumentTransaction(
	_ context.Context,
	_ string,
	_ []govba.HostArgumentLocation,
	operationID govba.HostArgumentTransactionOperationID,
	fingerprint string,
) (govba.HostArgumentTransactionBeginResult, error) {
	return govba.HostArgumentTransactionBeginResult{
		Transaction: c.transaction,
		Resolution: govba.HostArgumentTransactionResolution{
			State:       govba.HostArgumentTransactionResolutionCommitted,
			OperationID: operationID,
			Fingerprint: fingerprint,
			CommitDecisionRecorded: true,
		},
	}, nil
}

func TestRejectedIdempotentBeginCleanupTransfersIntoRealEvaluationContext(t *testing.T) {
	operationID, err := govba.NewHostArgumentTransactionOperationID("context-transfer-operation-001")
	if err != nil {
		t.Fatal(err)
	}
	location, err := govba.NewHostArgumentLocation("cell-A", new(struct{}))
	if err != nil {
		t.Fatal(err)
	}
	fingerprintInput := govba.HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "context-transfer-test",
		DomainIdentity:      "workbook-1",
		OperationKind:       "ByRefWrite",
		Locations:           []govba.HostArgumentLocation{location},
	}
	request, err := govba.NewHostArgumentTransactionOperationRequest(operationID, fingerprintInput)
	if err != nil {
		t.Fatal(err)
	}

	initialCloseErr := errors.New("transient adapter Close failure")
	tx := &contextTransferTestTransaction{firstErr: initialCloseErr}
	coordinator := &contextTransferTestCoordinator{transaction: tx}
	_, beginErr := request.Begin(context.Background(), coordinator)
	if !errors.Is(beginErr, govba.ErrInvalidHostArgumentTransaction) || !errors.Is(beginErr, initialCloseErr) {
		t.Fatalf("Begin error does not preserve rejected response and Close failure: %v", beginErr)
	}
	var cleanupErr *govba.HostArgumentTransactionRejectedCleanupError
	if !errors.As(beginErr, &cleanupErr) {
		t.Fatalf("Begin error type = %T, want retryable cleanup error", beginErr)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("initial Close calls = %d, want 1", tx.closeCalls)
	}

	ctx := interpreter.NewEvaluationContext(semantic.ModuleOptions{})
	if err := cleanupErr.TransferCleanupTo(ctx); err != nil {
		t.Fatalf("TransferCleanupTo real EvaluationContext: %v", err)
	}
	if err := cleanupErr.RetryCleanup(); !errors.Is(err, govba.ErrHostArgumentTransactionCleanupTransferred) {
		t.Fatalf("manual retry after transfer = %v, want ownership-transferred error", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("EvaluationContext.Close should retry transaction cleanup: %v", err)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("adapter Close calls after context teardown = %d, want exactly 2", tx.closeCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("repeated EvaluationContext.Close: %v", err)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("repeated context Close called adapter Close again: %d", tx.closeCalls)
	}
}
