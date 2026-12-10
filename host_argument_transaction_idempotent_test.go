package govba

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
)

type idempotentRequestTestCoordinator struct {
	identity string
	result HostArgumentTransactionBeginResult
	err error
	calls int
	gotID HostArgumentTransactionOperationID
	gotFingerprint string
}

func (c *idempotentRequestTestCoordinator) Identity() string { return c.identity }
func (c *idempotentRequestTestCoordinator) Begin(context.Context, string, []HostArgumentLocation) (HostArgumentTransaction, error) {
	return nil, errors.New("legacy Begin must not be called")
}
func (c *idempotentRequestTestCoordinator) BeginHostArgumentTransaction(
	_ context.Context, _ string, _ []HostArgumentLocation, id HostArgumentTransactionOperationID, fingerprint string,
) (HostArgumentTransactionBeginResult, error) {
	c.calls++
	c.gotID, c.gotFingerprint = id, fingerprint
	return c.result, c.err
}

type idempotentRequestTestTransaction struct{}
func (idempotentRequestTestTransaction) Read(context.Context, HostArgumentLocation) (Value, error) { return Value{}, nil }
func (idempotentRequestTestTransaction) Stage(context.Context, HostArgumentLocation, Value) error { return nil }
func (idempotentRequestTestTransaction) Commit(context.Context) error { return nil }
func (idempotentRequestTestTransaction) Rollback(context.Context) error { return nil }
func (idempotentRequestTestTransaction) Close() error { return nil }

func newIdempotentRequestTestRequest(t *testing.T) HostArgumentTransactionOperationRequest {
	t.Helper()
	location, err := NewHostArgumentLocation("sheet!A1", new(int))
	if err != nil { t.Fatal(err) }
	id, err := NewHostArgumentTransactionOperationID("idempotent-begin-1")
	if err != nil { t.Fatal(err) }
	request, err := NewHostArgumentTransactionOperationRequest(id, HostArgumentTransactionFingerprintInput{
		CoordinatorIdentity: "test-coordinator", DomainIdentity: "workbook-1",
		OperationKind: "procedure-call", Locations: []HostArgumentLocation{location},
	})
	if err != nil { t.Fatal(err) }
	return request
}

func TestHostArgumentTransactionOperationRequestBeginPassesStableIdentity(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	tx := idempotentRequestTestTransaction{}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionPrepared,
				OperationID: request.OperationID, Fingerprint: request.Fingerprint,
			},
		},
	}
	result, err := request.Begin(nil, coordinator)
	if err != nil { t.Fatal(err) }
	if result.Transaction == nil || coordinator.calls != 1 { t.Fatalf("result=%+v calls=%d", result, coordinator.calls) }
	if coordinator.gotID != request.OperationID || coordinator.gotFingerprint != request.Fingerprint {
		t.Fatalf("coordinator received id=%q fingerprint=%q", coordinator.gotID, coordinator.gotFingerprint)
	}
}

func TestHostArgumentTransactionOperationRequestBeginAcceptsTerminalResolution(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID, Fingerprint: request.Fingerprint, ResultToken: "result-1",
				CommitDecisionRecorded: true,
			},
			Reused: true,
		},
	}
	result, err := request.Begin(context.Background(), coordinator)
	if err != nil { t.Fatal(err) }
	if result.Transaction != nil || !result.Reused || result.Resolution.State != HostArgumentTransactionResolutionCommitted {
		t.Fatalf("unexpected terminal result: %+v", result)
	}
}

func TestHostArgumentTransactionOperationRequestBeginRejectsInvalidCoordinatorResult(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionPrepared,
				OperationID: request.OperationID, Fingerprint: request.Fingerprint,
			},
		},
	}
	if _, err := request.Begin(context.Background(), coordinator); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("missing transaction error = %v", err)
	}
	coordinator.identity = "different-coordinator"
	if _, err := request.Begin(context.Background(), coordinator); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("coordinator identity mismatch = %v", err)
	}
}

type idempotentRequestPanicCoordinator struct{}
func (idempotentRequestPanicCoordinator) Identity() string { panic("identity panic") }
func (idempotentRequestPanicCoordinator) Begin(context.Context, string, []HostArgumentLocation) (HostArgumentTransaction, error) {
	return nil, errors.New("legacy Begin must not run")
}
func (idempotentRequestPanicCoordinator) BeginHostArgumentTransaction(context.Context, string, []HostArgumentLocation, HostArgumentTransactionOperationID, string) (HostArgumentTransactionBeginResult, error) {
	return HostArgumentTransactionBeginResult{}, errors.New("idempotent Begin must not run")
}

func TestHostArgumentTransactionOperationRequestBeginContainsIdentityPanic(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	if _, err := request.Begin(context.Background(), idempotentRequestPanicCoordinator{}); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("identity panic error = %v", err)
	}
}


type idempotentRequestTrackedTransaction struct {
	closeCalls int
	closeErr error
	closeErrs []error
	onClose func() error
}

func (*idempotentRequestTrackedTransaction) Read(context.Context, HostArgumentLocation) (Value, error) {
	return Value{}, nil
}
func (*idempotentRequestTrackedTransaction) Stage(context.Context, HostArgumentLocation, Value) error {
	return nil
}
func (*idempotentRequestTrackedTransaction) Commit(context.Context) error { return nil }
func (*idempotentRequestTrackedTransaction) Rollback(context.Context) error { return nil }
func (tx *idempotentRequestTrackedTransaction) Close() error {
	tx.closeCalls++
	if tx.onClose != nil {
		if err := tx.onClose(); err != nil { return err }
	}
	if len(tx.closeErrs) > 0 {
		index := tx.closeCalls - 1
		if index >= len(tx.closeErrs) {
			return nil
		}
		return tx.closeErrs[index]
	}
	return tx.closeErr
}

func TestHostArgumentTransactionOperationRequestBeginClosesPartialHandleOnError(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	closeErr := errors.New("close partial transaction")
	tx := &idempotentRequestTrackedTransaction{closeErr: closeErr}
	beginErr := errors.New("begin initialization failed")
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{Transaction: tx},
		err: beginErr,
	}

	_, err := request.Begin(context.Background(), coordinator)
	if !errors.Is(err, beginErr) || !errors.Is(err, closeErr) {
		t.Fatalf("Begin error must preserve both initialization and cleanup failures: %v", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("partial transaction Close calls = %d, want 1", tx.closeCalls)
	}
}

func TestHostArgumentTransactionOperationRequestBeginClosesInvalidResultHandle(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	tx := &idempotentRequestTrackedTransaction{}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID,
				Fingerprint: request.Fingerprint,
			},
		},
	}

	_, err := request.Begin(context.Background(), coordinator)
	if !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("invalid result error = %v", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("rejected transaction Close calls = %d, want 1", tx.closeCalls)
	}
}

func TestHostArgumentTransactionOperationRequestBeginContainsCallbackPanic(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	coordinator := &idempotentRequestTestCoordinator{identity: "test-coordinator"}
	coordinator.result = HostArgumentTransactionBeginResult{}
	coordinator.err = nil
	// Replace the ordinary coordinator with a panic-capable implementation.
	panicking := idempotentBeginPanicCoordinator{}
	_, err := request.Begin(context.Background(), panicking)
	if !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("Begin callback panic error = %v", err)
	}
}

type idempotentBeginPanicCoordinator struct{}

func (idempotentBeginPanicCoordinator) Identity() string { return "test-coordinator" }
func (idempotentBeginPanicCoordinator) Begin(context.Context, string, []HostArgumentLocation) (HostArgumentTransaction, error) {
	return nil, errors.New("legacy Begin must not run")
}
func (idempotentBeginPanicCoordinator) BeginHostArgumentTransaction(context.Context, string, []HostArgumentLocation, HostArgumentTransactionOperationID, string) (HostArgumentTransactionBeginResult, error) {
	panic("begin panic")
}


func TestHostArgumentTransactionOperationRequestBeginRejectsInconsistentCommitDecision(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID,
				Fingerprint: request.Fingerprint,
				// A committed result without a recorded commit decision is contradictory.
			},
		},
	}
	if _, err := request.Begin(context.Background(), coordinator); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("inconsistent committed resolution error = %v", err)
	}
}


func TestHostArgumentTransactionOperationRequestBeginRequiresAbortEvidence(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	makeCoordinator := func(resolution HostArgumentTransactionResolution) *idempotentRequestTestCoordinator {
		return &idempotentRequestTestCoordinator{
			identity: "test-coordinator",
			result: HostArgumentTransactionBeginResult{Resolution: resolution, Reused: true},
		}
	}
	base := HostArgumentTransactionResolution{
		State: HostArgumentTransactionResolutionAborted,
		OperationID: request.OperationID,
		Fingerprint: request.Fingerprint,
	}
	if _, err := request.Begin(context.Background(), makeCoordinator(base)); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("Aborted without evidence error = %v", err)
	}
	incomplete := base
	incomplete.AbortEvidenceAuthority = "host-wal"
	if _, err := request.Begin(context.Background(), makeCoordinator(incomplete)); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("Aborted with incomplete evidence error = %v", err)
	}
	valid := base
	valid.AbortEvidenceAuthority = "host-wal"
	valid.AbortEvidenceReference = "wal-checkpoint-42"
	result, err := request.Begin(context.Background(), makeCoordinator(valid))
	if err != nil {
		t.Fatalf("evidence-backed Aborted resolution rejected: %v", err)
	}
	if result.Resolution.AbortEvidenceReference != "wal-checkpoint-42" {
		t.Fatalf("abort evidence not preserved: %+v", result.Resolution)
	}
}


func TestHostArgumentTransactionOperationRequestBeginSkipsCanceledContext(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	coordinator := &idempotentRequestTestCoordinator{identity: "test-coordinator"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := request.Begin(ctx, coordinator); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Begin error = %v, want context.Canceled", err)
	}
	if coordinator.calls != 0 {
		t.Fatalf("idempotent Begin calls = %d, want 0 for an already-canceled context", coordinator.calls)
	}
}


func TestHostArgumentTransactionOperationRequestBeginRetainsRejectedHandleForCleanupRetry(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	closeErr := errors.New("temporary Close failure")
	tx := &idempotentRequestTrackedTransaction{closeErrs: []error{closeErr, nil}}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID,
				Fingerprint: request.Fingerprint,
			},
		},
	}

	_, err := request.Begin(context.Background(), coordinator)
	if !errors.Is(err, ErrInvalidHostArgumentTransaction) || !errors.Is(err, closeErr) {
		t.Fatalf("Begin error must preserve validation and cleanup failures: %v", err)
	}
	var cleanupErr *HostArgumentTransactionRejectedCleanupError
	if !errors.As(err, &cleanupErr) {
		t.Fatalf("Begin error type = %T, want *HostArgumentTransactionRejectedCleanupError", err)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("initial Close calls = %d, want 1", tx.closeCalls)
	}
	if retryErr := cleanupErr.RetryCleanup(); retryErr != nil {
		t.Fatalf("RetryCleanup() error = %v", retryErr)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("Close calls after retry = %d, want 2", tx.closeCalls)
	}
	if retryErr := cleanupErr.RetryCleanup(); retryErr != nil {
		t.Fatalf("second RetryCleanup() error = %v", retryErr)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("Close calls after discharged retry = %d, want 2", tx.closeCalls)
	}
	if !errors.Is(err, closeErr) {
		t.Fatalf("original Begin error must retain initial Close failure after successful retry: %v", err)
	}
}


func TestHostArgumentTransactionRejectedCleanupRetrySerializesConcurrentCallers(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	closeErr := errors.New("temporary Close failure")
	tx := &idempotentRequestTrackedTransaction{closeErrs: []error{closeErr, nil}}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID,
				Fingerprint: request.Fingerprint,
			},
		},
	}
	_, err := request.Begin(context.Background(), coordinator)
	var cleanupErr *HostArgumentTransactionRejectedCleanupError
	if !errors.As(err, &cleanupErr) {
		t.Fatalf("Begin error type = %T, want retryable cleanup error: %v", err, err)
	}

	const callers = 32
	var wg sync.WaitGroup
	errCh := make(chan error, callers)
	wg.Add(callers)
	for i := 0; i < callers; i++ {
		go func() {
			defer wg.Done()
			errCh <- cleanupErr.RetryCleanup()
		}()
	}
	wg.Wait()
	close(errCh)
	for retryErr := range errCh {
		if retryErr != nil && !errors.Is(retryErr, ErrHostArgumentTransactionCleanupInProgress) {
			t.Errorf("concurrent RetryCleanup() error = %v", retryErr)
		}
	}
	if tx.closeCalls != 2 {
		t.Fatalf("Close calls = %d, want initial failure plus exactly one successful retry", tx.closeCalls)
	}
}


type idempotentRequestPanicCloseTransaction struct {
	closeCalls int
}

func (*idempotentRequestPanicCloseTransaction) Read(context.Context, HostArgumentLocation) (Value, error) {
	return Value{}, nil
}
func (*idempotentRequestPanicCloseTransaction) Stage(context.Context, HostArgumentLocation, Value) error {
	return nil
}
func (*idempotentRequestPanicCloseTransaction) Commit(context.Context) error { return nil }
func (*idempotentRequestPanicCloseTransaction) Rollback(context.Context) error { return nil }
func (tx *idempotentRequestPanicCloseTransaction) Close() error {
	tx.closeCalls++
	if tx.closeCalls == 1 {
		panic("temporary close panic")
	}
	return nil
}

func TestHostArgumentTransactionRejectedCleanupRetryRecoversFromClosePanic(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	tx := &idempotentRequestPanicCloseTransaction{}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID,
				Fingerprint: request.Fingerprint,
			},
		},
	}
	_, err := request.Begin(context.Background(), coordinator)
	var cleanupErr *HostArgumentTransactionRejectedCleanupError
	if !errors.As(err, &cleanupErr) {
		t.Fatalf("Begin error type = %T, want retryable cleanup error: %v", err, err)
	}
	if !strings.Contains(err.Error(), "temporary close panic") {
		t.Fatalf("cleanup panic missing from error: %v", err)
	}
	if retryErr := cleanupErr.RetryCleanup(); retryErr != nil {
		t.Fatalf("RetryCleanup() after Close panic = %v", retryErr)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("Close calls = %d, want 2", tx.closeCalls)
	}
}


type idempotentRequestCleanupOwner struct {
	callbacks []func() error
	err error
}

func (o *idempotentRequestCleanupOwner) RetainHostArgumentTransactionCleanup(cleanup func() error) error {
	if o.err != nil {
		return o.err
	}
	o.callbacks = append(o.callbacks, cleanup)
	return nil
}

func TestHostArgumentTransactionRejectedCleanupTransfersToContextOwner(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	closeErr := errors.New("temporary Close failure")
	tx := &idempotentRequestTrackedTransaction{closeErrs: []error{closeErr, nil}}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID,
				Fingerprint: request.Fingerprint,
			},
		},
	}
	_, err := request.Begin(context.Background(), coordinator)
	var cleanupErr *HostArgumentTransactionRejectedCleanupError
	if !errors.As(err, &cleanupErr) {
		t.Fatalf("Begin error type = %T, want retryable cleanup error: %v", err, err)
	}
	owner := &idempotentRequestCleanupOwner{}
	if transferErr := cleanupErr.TransferCleanupTo(owner); transferErr != nil {
		t.Fatalf("TransferCleanupTo: %v", transferErr)
	}
	if len(owner.callbacks) != 1 {
		t.Fatalf("registered cleanup callbacks = %d, want 1", len(owner.callbacks))
	}
	if retryErr := cleanupErr.RetryCleanup(); !errors.Is(retryErr, ErrHostArgumentTransactionCleanupTransferred) {
		t.Fatalf("manual retry after transfer = %v, want transferred sentinel", retryErr)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Close calls before owner teardown = %d, want 1", tx.closeCalls)
	}
	if retryErr := owner.callbacks[0](); retryErr != nil {
		t.Fatalf("owner cleanup callback: %v", retryErr)
	}
	if retryErr := owner.callbacks[0](); retryErr != nil {
		t.Fatalf("repeated owner cleanup callback: %v", retryErr)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("Close calls after owner cleanup = %d, want 2", tx.closeCalls)
	}
	if !errors.Is(err, closeErr) {
		t.Fatalf("original error lost initial Close failure after transfer: %v", err)
	}
}

func TestHostArgumentTransactionRejectedCleanupCannotTransferToTwoOwners(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	closeErr := errors.New("temporary Close failure")
	tx := &idempotentRequestTrackedTransaction{closeErrs: []error{closeErr, nil}}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID,
				Fingerprint: request.Fingerprint,
			},
		},
	}
	_, err := request.Begin(context.Background(), coordinator)
	var cleanupErr *HostArgumentTransactionRejectedCleanupError
	if !errors.As(err, &cleanupErr) {
		t.Fatalf("Begin error type = %T, want retryable cleanup error: %v", err, err)
	}

	firstOwner := &idempotentRequestCleanupOwner{}
	if err := cleanupErr.TransferCleanupTo(firstOwner); err != nil {
		t.Fatalf("first TransferCleanupTo: %v", err)
	}
	secondOwner := &idempotentRequestCleanupOwner{}
	if err := cleanupErr.TransferCleanupTo(secondOwner); !errors.Is(err, ErrHostArgumentTransactionCleanupTransferred) {
		t.Fatalf("second TransferCleanupTo = %v, want ownership-transferred sentinel", err)
	}
	if len(firstOwner.callbacks) != 1 || len(secondOwner.callbacks) != 0 {
		t.Fatalf("callback registrations = first:%d second:%d, want first:1 second:0", len(firstOwner.callbacks), len(secondOwner.callbacks))
	}
	if err := firstOwner.callbacks[0](); err != nil {
		t.Fatalf("first owner cleanup callback: %v", err)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("Close calls = %d, want initial failure plus one successful owner retry", tx.closeCalls)
	}
}

func TestHostArgumentTransactionRejectedCleanupTransferFailureKeepsCallerOwnership(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	closeErr := errors.New("temporary Close failure")
	tx := &idempotentRequestTrackedTransaction{closeErrs: []error{closeErr, nil}}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID,
				Fingerprint: request.Fingerprint,
			},
		},
	}
	_, err := request.Begin(context.Background(), coordinator)
	var cleanupErr *HostArgumentTransactionRejectedCleanupError
	if !errors.As(err, &cleanupErr) {
		t.Fatalf("Begin error type = %T, want retryable cleanup error: %v", err, err)
	}
	owner := &idempotentRequestCleanupOwner{err: errors.New("context is closing")}
	if transferErr := cleanupErr.TransferCleanupTo(owner); transferErr == nil {
		t.Fatal("TransferCleanupTo succeeded for rejecting owner")
	}
	if retryErr := cleanupErr.RetryCleanup(); retryErr != nil {
		t.Fatalf("caller retry after failed transfer: %v", retryErr)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("Close calls = %d, want initial failure plus caller retry", tx.closeCalls)
	}
}


type blockingIdempotentCleanupOwner struct {
	entered chan struct{}
	release chan struct{}
	mu sync.Mutex
	callbacks []func() error
}

func (o *blockingIdempotentCleanupOwner) RetainHostArgumentTransactionCleanup(cleanup func() error) error {
	close(o.entered)
	<-o.release
	o.mu.Lock()
	o.callbacks = append(o.callbacks, cleanup)
	o.mu.Unlock()
	return nil
}

func (o *blockingIdempotentCleanupOwner) callbackCount() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.callbacks)
}

func TestHostArgumentTransactionRejectedCleanupTransferSerializesWithRetry(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	closeErr := errors.New("temporary Close failure")
	tx := &idempotentRequestTrackedTransaction{closeErrs: []error{closeErr, nil}}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID,
				Fingerprint: request.Fingerprint,
			},
		},
	}
	_, beginErr := request.Begin(nil, coordinator)
	var cleanupErr *HostArgumentTransactionRejectedCleanupError
	if !errors.As(beginErr, &cleanupErr) {
		t.Fatalf("Begin error = %T, want retryable cleanup error: %v", beginErr, beginErr)
	}

	owner := &blockingIdempotentCleanupOwner{
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
	transferDone := make(chan error, 1)
	go func() { transferDone <- cleanupErr.TransferCleanupTo(owner) }()
	<-owner.entered

	retryDone := make(chan error, 1)
	go func() { retryDone <- cleanupErr.RetryCleanup() }()
	close(owner.release)

	if err := <-transferDone; err != nil {
		t.Fatalf("TransferCleanupTo: %v", err)
	}
	if err := <-retryDone; !errors.Is(err, ErrHostArgumentTransactionCleanupTransferred) {
		t.Fatalf("RetryCleanup racing with transfer = %v, want transferred sentinel", err)
	}
	if owner.callbackCount() != 1 {
		t.Fatalf("owner callback count = %d, want exactly one", owner.callbackCount())
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Close calls before owner callback = %d, want only the initial failed attempt", tx.closeCalls)
	}
}

func TestHostArgumentTransactionRejectedCleanupRetryAllowsReentrantCallbackWithoutDeadlock(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	closeFailure := errors.New("initial Close failure")
	tx := &idempotentRequestTrackedTransaction{closeErrs: []error{closeFailure, nil}}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID,
				Fingerprint: request.Fingerprint,
			},
		},
	}
	_, err := request.Begin(context.Background(), coordinator)
	var cleanup *HostArgumentTransactionRejectedCleanupError
	if !errors.As(err, &cleanup) {
		t.Fatalf("Begin error type = %T, want retryable cleanup error: %v", err, err)
	}
	var reentrantErr error
	tx.onClose = func() error {
		reentrantErr = cleanup.RetryCleanup()
		return nil
	}
	if err := cleanup.RetryCleanup(); err != nil {
		t.Fatalf("outer RetryCleanup: %v", err)
	}
	if !errors.Is(reentrantErr, ErrHostArgumentTransactionCleanupInProgress) {
		t.Fatalf("reentrant RetryCleanup = %v, want cleanup-in-progress sentinel", reentrantErr)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("Close calls = %d, want initial failure plus one successful retry", tx.closeCalls)
	}
	if err := cleanup.RetryCleanup(); err != nil {
		t.Fatalf("RetryCleanup after successful reentrant-safe cleanup: %v", err)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("Close calls after cleanup discharged = %d, want 2", tx.closeCalls)
	}
}

func TestHostArgumentTransactionRejectedCleanupTransferDoesNotHoldStateMutexDuringOwnerCallback(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	closeFailure := errors.New("initial Close failure")
	tx := &idempotentRequestTrackedTransaction{closeErrs: []error{closeFailure, nil}}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID,
				Fingerprint: request.Fingerprint,
			},
		},
	}
	_, err := request.Begin(context.Background(), coordinator)
	var cleanup *HostArgumentTransactionRejectedCleanupError
	if !errors.As(err, &cleanup) {
		t.Fatalf("Begin error type = %T, want retryable cleanup error: %v", err, err)
	}
	owner := &reentrantIdempotentCleanupOwner{onRetain: func() error {
		return cleanup.RetryCleanup()
	}}
	if err := cleanup.TransferCleanupTo(owner); err != nil {
		t.Fatalf("TransferCleanupTo: %v", err)
	}
	if !errors.Is(owner.callbackErr, ErrHostArgumentTransactionCleanupInProgress) {
		t.Fatalf("owner reentrant RetryCleanup = %v, want cleanup-in-progress sentinel", owner.callbackErr)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Close calls during transfer = %d, want only initial failed Close", tx.closeCalls)
	}
	if err := owner.cleanup(); err != nil {
		t.Fatalf("owner cleanup: %v", err)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("Close calls after owner cleanup = %d, want 2", tx.closeCalls)
	}
}

type reentrantIdempotentCleanupOwner struct {
	onRetain func() error
	callback func() error
	callbackErr error
}

func (o *reentrantIdempotentCleanupOwner) RetainHostArgumentTransactionCleanup(callback func() error) error {
	o.callback = callback
	if o.onRetain != nil {
		o.callbackErr = o.onRetain()
	}
	return nil
}

func (o *reentrantIdempotentCleanupOwner) cleanup() error {
	if o.callback == nil { return errors.New("cleanup callback was not registered") }
	return o.callback()
}


type callbackErrorString struct {
	callback func()
}

func (e callbackErrorString) Error() string {
	if e.callback != nil { e.callback() }
	return "callback error"
}

func TestHostArgumentTransactionRejectedCleanupErrorFormattingDoesNotHoldStateMutex(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	closeFailure := errors.New("initial Close failure")
	tx := &idempotentRequestTrackedTransaction{closeErrs: []error{closeFailure, nil}}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID,
				Fingerprint: request.Fingerprint,
			},
		},
	}
	_, err := request.Begin(context.Background(), coordinator)
	var cleanup *HostArgumentTransactionRejectedCleanupError
	if !errors.As(err, &cleanup) {
		t.Fatalf("Begin error type = %T, want retryable cleanup error: %v", err, err)
	}
	cleanup.mu.Lock()
	cleanup.cause = callbackErrorString{callback: func() {
		if retryErr := cleanup.RetryCleanup(); retryErr != nil {
			t.Errorf("reentrant RetryCleanup from cause.Error: %v", retryErr)
		}
	}}
	cleanup.mu.Unlock()
	if got := cleanup.Error(); !strings.Contains(got, "callback error") {
		t.Fatalf("Error() = %q, want original callback error", got)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("Close calls = %d, want initial failure plus Error-triggered successful retry", tx.closeCalls)
	}
}

func TestHostArgumentTransactionRejectedCleanupTransferOwnerPanicRestoresCallerOwnership(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	closeFailure := errors.New("initial Close failure")
	tx := &idempotentRequestTrackedTransaction{closeErrs: []error{closeFailure, nil}}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID,
				Fingerprint: request.Fingerprint,
			},
		},
	}
	_, err := request.Begin(context.Background(), coordinator)
	var cleanup *HostArgumentTransactionRejectedCleanupError
	if !errors.As(err, &cleanup) {
		t.Fatalf("Begin error type = %T, want retryable cleanup error: %v", err, err)
	}
	owner := &panickingIdempotentCleanupOwner{}
	if transferErr := cleanup.TransferCleanupTo(owner); transferErr == nil || !strings.Contains(transferErr.Error(), "registration panicked") {
		t.Fatalf("TransferCleanupTo error = %v, want recovered owner panic", transferErr)
	}
	if retryErr := cleanup.RetryCleanup(); retryErr != nil {
		t.Fatalf("caller RetryCleanup after owner panic: %v", retryErr)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("Close calls = %d, want initial failure plus caller retry", tx.closeCalls)
	}
}

type panickingIdempotentCleanupOwner struct{}

func (*panickingIdempotentCleanupOwner) RetainHostArgumentTransactionCleanup(func() error) error {
	panic("owner registration panic")
}

func TestHostArgumentTransactionRejectedCleanupOwnerCallbackCannotRunDuringRegistration(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	closeFailure := errors.New("initial Close failure")
	tx := &idempotentRequestTrackedTransaction{closeErrs: []error{closeFailure, nil}}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID,
				Fingerprint: request.Fingerprint,
			},
		},
	}
	_, err := request.Begin(context.Background(), coordinator)
	var cleanup *HostArgumentTransactionRejectedCleanupError
	if !errors.As(err, &cleanup) {
		t.Fatalf("Begin error type = %T, want retryable cleanup error: %v", err, err)
	}
	owner := &earlyInvokingIdempotentCleanupOwner{}
	if transferErr := cleanup.TransferCleanupTo(owner); transferErr != nil {
		t.Fatalf("TransferCleanupTo: %v", transferErr)
	}
	if !errors.Is(owner.callbackErr, ErrHostArgumentTransactionCleanupInProgress) {
		t.Fatalf("early owner callback error = %v, want cleanup-in-progress", owner.callbackErr)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Close calls during registration = %d, want 1", tx.closeCalls)
	}
	if err := owner.callback(); err != nil {
		t.Fatalf("owner callback after registration: %v", err)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("Close calls after owner callback = %d, want 2", tx.closeCalls)
	}
}

type earlyInvokingIdempotentCleanupOwner struct {
	callback func() error
	callbackErr error
}

func (o *earlyInvokingIdempotentCleanupOwner) RetainHostArgumentTransactionCleanup(callback func() error) error {
	o.callback = callback
	o.callbackErr = callback()
	return nil
}


func TestHostArgumentTransactionRejectedCleanupRetainedCallbackStaysInertWhenRegistrationFails(t *testing.T) {
	request := newIdempotentRequestTestRequest(t)
	closeFailure := errors.New("initial Close failure")
	tx := &idempotentRequestTrackedTransaction{closeErrs: []error{closeFailure, nil}}
	coordinator := &idempotentRequestTestCoordinator{
		identity: "test-coordinator",
		result: HostArgumentTransactionBeginResult{
			Transaction: tx,
			Resolution: HostArgumentTransactionResolution{
				State: HostArgumentTransactionResolutionCommitted,
				OperationID: request.OperationID,
				Fingerprint: request.Fingerprint,
			},
		},
	}
	_, err := request.Begin(context.Background(), coordinator)
	var cleanup *HostArgumentTransactionRejectedCleanupError
	if !errors.As(err, &cleanup) {
		t.Fatalf("Begin error type = %T, want retryable cleanup error: %v", err, err)
	}
	registrationErr := errors.New("owner rejected registration after retaining callback")
	owner := &retainingFailingIdempotentCleanupOwner{err: registrationErr}
	if transferErr := cleanup.TransferCleanupTo(owner); !errors.Is(transferErr, registrationErr) {
		t.Fatalf("TransferCleanupTo error = %v, want registration error", transferErr)
	}
	if owner.callback == nil {
		t.Fatal("owner did not retain callback fixture")
	}
	if callbackErr := owner.callback(); !errors.Is(callbackErr, ErrHostArgumentTransactionCleanupInProgress) {
		t.Fatalf("stale owner callback = %v, want inert callback sentinel", callbackErr)
	}
	if tx.closeCalls != 1 {
		t.Fatalf("Close calls after stale callback = %d, want only initial failed Close", tx.closeCalls)
	}
	if retryErr := cleanup.RetryCleanup(); retryErr != nil {
		t.Fatalf("caller RetryCleanup after failed transfer: %v", retryErr)
	}
	if tx.closeCalls != 2 {
		t.Fatalf("Close calls after caller retry = %d, want 2", tx.closeCalls)
	}
}

type retainingFailingIdempotentCleanupOwner struct {
	callback func() error
	err error
}

func (o *retainingFailingIdempotentCleanupOwner) RetainHostArgumentTransactionCleanup(callback func() error) error {
	o.callback = callback
	return o.err
}

