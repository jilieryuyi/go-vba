package govba

import (
	"errors"
	"sync"
	"testing"
)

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
