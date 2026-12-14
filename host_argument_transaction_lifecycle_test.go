package govba

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type hostileTransactionLifecycleError struct {
	cause error
}

func (e hostileTransactionLifecycleError) Error() string {
	panic("host transaction error formatter panicked")
}

func (e hostileTransactionLifecycleError) Unwrap() error {
	return e.cause
}

type hostileTransactionLifecyclePanicValue struct{}

func (hostileTransactionLifecyclePanicValue) String() string {
	panic("host transaction panic formatter panicked")
}

type transactionLifecycleFixture struct {
	read     func() (Value, error)
	readContext func(context.Context) (Value, error)
	stage    func() error
	commit   func() error
	rollback func() error
	close    func() error
}

func (f *transactionLifecycleFixture) Read(ctx context.Context, _ HostArgumentLocation) (Value, error) {
	if f.readContext != nil { return f.readContext(ctx) }
	if f.read != nil { return f.read() }
	return Value{}, nil
}

func (f *transactionLifecycleFixture) Stage(context.Context, HostArgumentLocation, Value) error {
	if f.stage != nil { return f.stage() }
	return nil
}

func (f *transactionLifecycleFixture) Commit(context.Context) error {
	if f.commit != nil { return f.commit() }
	return nil
}

func (f *transactionLifecycleFixture) Rollback(context.Context) error {
	if f.rollback != nil { return f.rollback() }
	return nil
}

func (f *transactionLifecycleFixture) Close() error {
	if f.close != nil { return f.close() }
	return nil
}

func TestPublicHostTransactionTerminalCallbacksContainHostileErrors(t *testing.T) {
	sentinel := errors.New("transaction sentinel")
	tests := []struct {
		name string
		call func(*publicHostArgumentTransactionAdapter) error
		configure func(*transactionLifecycleFixture)
	}{
		{
			name: "Commit",
			call: func(a *publicHostArgumentTransactionAdapter) error { return a.Commit(context.Background()) },
			configure: func(f *transactionLifecycleFixture) { f.commit = func() error { return hostileTransactionLifecycleError{cause: sentinel} } },
		},
		{
			name: "Rollback",
			call: func(a *publicHostArgumentTransactionAdapter) error { return a.Rollback(context.Background()) },
			configure: func(f *transactionLifecycleFixture) { f.rollback = func() error { return hostileTransactionLifecycleError{cause: sentinel} } },
		},
		{
			name: "Close",
			call: func(a *publicHostArgumentTransactionAdapter) error { return a.Close() },
			configure: func(f *transactionLifecycleFixture) { f.close = func() error { return hostileTransactionLifecycleError{cause: sentinel} } },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := &transactionLifecycleFixture{}
			test.configure(fixture)
			adapter := &publicHostArgumentTransactionAdapter{transaction: fixture}
			err := test.call(adapter)
			if err == nil { t.Fatal("expected wrapped Host error") }
			if !errors.Is(err, sentinel) { t.Fatal("wrapped error did not preserve errors.Is cause") }
			if !strings.Contains(err.Error(), "Host callback error formatter panicked") {
				t.Fatalf("error = %q, want stable formatter fallback", err)
			}
		})
	}
}

func TestPublicHostTransactionTerminalCallbacksContainPanics(t *testing.T) {
	tests := []struct {
		name string
		call func(*publicHostArgumentTransactionAdapter) error
		configure func(*transactionLifecycleFixture)
		wantUnknown bool
	}{
		{
			name: "Commit",
			call: func(a *publicHostArgumentTransactionAdapter) error { return a.Commit(context.Background()) },
			configure: func(f *transactionLifecycleFixture) { f.commit = func() error { panic(hostileTransactionLifecyclePanicValue{}) } },
			wantUnknown: true,
		},
		{
			name: "Rollback",
			call: func(a *publicHostArgumentTransactionAdapter) error { return a.Rollback(context.Background()) },
			configure: func(f *transactionLifecycleFixture) { f.rollback = func() error { panic(hostileTransactionLifecyclePanicValue{}) } },
		},
		{
			name: "Close",
			call: func(a *publicHostArgumentTransactionAdapter) error { return a.Close() },
			configure: func(f *transactionLifecycleFixture) { f.close = func() error { panic(hostileTransactionLifecyclePanicValue{}) } },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := &transactionLifecycleFixture{}
			test.configure(fixture)
			adapter := &publicHostArgumentTransactionAdapter{transaction: fixture}
			err := test.call(adapter)
			if err == nil { t.Fatal("expected panic to become an error") }
			if !strings.Contains(err.Error(), "Host callback panic value formatter panicked") {
				t.Fatalf("error = %q, want stable panic formatter fallback", err)
			}
			if test.wantUnknown != errors.Is(err, ErrHostArgumentCommitOutcomeUnknown) {
				t.Fatalf("commit outcome unknown = %v, want %v", errors.Is(err, ErrHostArgumentCommitOutcomeUnknown), test.wantUnknown)
			}
		})
	}
}


// Concurrent Close callers must not race the underlying Host Close callback.
// The first caller owns the close attempt; a second caller receives a stable
// in-progress error and must not invoke Host Close a second time.
func TestPublicHostTransactionConcurrentCloseHasSingleCallbackOwner(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	callbackCalls := 0
	fixture := &transactionLifecycleFixture{
		close: func() error {
			callbackCalls++
			close(entered)
			<-release
			return nil
		},
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: fixture}

	firstResult := make(chan error, 1)
	go func() {
		firstResult <- adapter.Close()
	}()

	<-entered
	secondErr := adapter.Close()
	if secondErr == nil || !strings.Contains(secondErr.Error(), "Close is already in progress") {
		t.Fatalf("concurrent second Close error = %v, want already-in-progress error", secondErr)
	}
	if callbackCalls != 1 {
		t.Fatalf("Host Close callback calls while first caller is blocked = %d, want 1", callbackCalls)
	}

	close(release)
	if err := <-firstResult; err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if callbackCalls != 1 {
		t.Fatalf("Host Close callback calls after first Close = %d, want 1", callbackCalls)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("idempotent Close after concurrent attempt: %v", err)
	}
	if callbackCalls != 1 {
		t.Fatalf("Host Close callback calls after idempotent Close = %d, want 1", callbackCalls)
	}
}


// Close must wait for an operation admitted before closeRequested was set.
// This ensures the Host transaction cannot be closed while Read is still
// executing against it.

func waitForTransactionCloseRequest(t *testing.T, adapter *publicHostArgumentTransactionAdapter) {
	t.Helper()
	deadline := time.After(time.Second)
	for {
		adapter.mu.Lock()
		requested := adapter.closeRequested
		adapter.mu.Unlock()
		if requested { return }
		select {
		case <-deadline:
			t.Fatal("Close did not publish closeRequested")
		case <-time.After(time.Millisecond):
		}
	}
}

func TestPublicHostTransactionCloseWaitsForActiveRead(t *testing.T) {
	readEntered := make(chan struct{})
	releaseRead := make(chan struct{})
	closeEntered := make(chan struct{})
	fixture := &transactionLifecycleFixture{
		read: func() (Value, error) {
			close(readEntered)
			<-releaseRead
			return Value{}, nil
		},
		close: func() error {
			close(closeEntered)
			return nil
		},
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: fixture}

	readResult := make(chan error, 1)
	go func() {
		_, err := adapter.Read(context.Background(), runtime.HostArgumentTransactionLocation{})
		readResult <- err
	}()
	<-readEntered

	closeResult := make(chan error, 1)
	go func() { closeResult <- adapter.Close() }()
	waitForTransactionCloseRequest(t, adapter)

	select {
	case <-closeEntered:
		t.Fatal("Host Close entered while an admitted Read was still active")
	case <-time.After(25 * time.Millisecond):
	}

	close(releaseRead)
	if err := <-readResult; err != nil {
		t.Fatalf("Read: %v", err)
	}
	if err := <-closeResult; err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case <-closeEntered:
	default:
		t.Fatal("Host Close callback was not invoked after Read completed")
	}
}


// The lifecycle barrier applies uniformly to every transaction operation,
// not only Read. Close must wait for an admitted Stage, Commit, or Rollback.
func TestPublicHostTransactionCloseWaitsForActiveMutatingOperations(t *testing.T) {
	tests := []struct {
		name string
		configure func(*transactionLifecycleFixture, chan struct{}, chan struct{})
		invoke func(*publicHostArgumentTransactionAdapter) error
	}{
		{
			name: "Stage",
			configure: func(f *transactionLifecycleFixture, entered, release chan struct{}) {
				f.stage = func() error { close(entered); <-release; return nil }
			},
			invoke: func(a *publicHostArgumentTransactionAdapter) error {
				return a.Stage(context.Background(), runtime.HostArgumentTransactionLocation{}, runtime.Variant{})
			},
		},
		{
			name: "Commit",
			configure: func(f *transactionLifecycleFixture, entered, release chan struct{}) {
				f.commit = func() error { close(entered); <-release; return nil }
			},
			invoke: func(a *publicHostArgumentTransactionAdapter) error { return a.Commit(context.Background()) },
		},
		{
			name: "Rollback",
			configure: func(f *transactionLifecycleFixture, entered, release chan struct{}) {
				f.rollback = func() error { close(entered); <-release; return nil }
			},
			invoke: func(a *publicHostArgumentTransactionAdapter) error { return a.Rollback(context.Background()) },
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			operationEntered := make(chan struct{})
			releaseOperation := make(chan struct{})
			closeEntered := make(chan struct{})
			fixture := &transactionLifecycleFixture{
				close: func() error { close(closeEntered); return nil },
			}
			test.configure(fixture, operationEntered, releaseOperation)
			adapter := &publicHostArgumentTransactionAdapter{transaction: fixture}

			operationResult := make(chan error, 1)
			go func() { operationResult <- test.invoke(adapter) }()
			<-operationEntered

			closeResult := make(chan error, 1)
			go func() { closeResult <- adapter.Close() }()
			waitForTransactionCloseRequest(t, adapter)
			select {
			case <-closeEntered:
				t.Fatal("Host Close entered while transaction operation was active")
			case <-time.After(25 * time.Millisecond):
			}

			close(releaseOperation)
			if err := <-operationResult; err != nil {
				t.Fatalf("%s: %v", test.name, err)
			}
			if err := <-closeResult; err != nil {
				t.Fatalf("Close: %v", err)
			}
			select {
			case <-closeEntered:
			default:
				t.Fatal("Host Close callback was not invoked after operation completed")
			}
		})
	}
}


// A Host Close error leaves the adapter terminal to new operations but
// retryable: a later Close may invoke the underlying callback again.
func TestPublicHostTransactionCloseRetriesHostCloseError(t *testing.T) {
	sentinel := errors.New("transient Host Close failure")
	calls := 0
	fixture := &transactionLifecycleFixture{
		close: func() error {
			calls++
			if calls == 1 { return sentinel }
			return nil
		},
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: fixture}

	firstErr := adapter.Close()
	if !errors.Is(firstErr, sentinel) {
		t.Fatalf("first Close error = %v, want sentinel", firstErr)
	}
	adapter.mu.Lock()
	closedAfterFailure := adapter.closed
	adapter.mu.Unlock()
	if closedAfterFailure {
		t.Fatal("adapter marked closed after Host Close returned an error")
	}
	if err := adapter.beginOperation(context.Background(), "test operation"); err == nil {
		t.Fatal("operation admitted after Close had been requested")
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("second Close retry: %v", err)
	}
	adapter.mu.Lock()
	closedAfterRetry := adapter.closed
	adapter.mu.Unlock()
	if !closedAfterRetry {
		t.Fatal("adapter not marked closed after successful retry")
	}
	if calls != 2 {
		t.Fatalf("Host Close calls = %d, want 2", calls)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("third idempotent Close: %v", err)
	}
	if calls != 2 {
		t.Fatalf("Host Close calls after idempotent Close = %d, want 2", calls)
	}
}

// A failed Close attempt must release closeInProgress so a later caller can
// retry, while concurrent callers during the callback still cannot enter it.
func TestPublicHostTransactionCloseFailureReleasesInProgressState(t *testing.T) {
	sentinel := errors.New("Host Close failed")
	entered := make(chan struct{})
	release := make(chan struct{})
	calls := 0
	fixture := &transactionLifecycleFixture{
		close: func() error {
			calls++
			if calls == 1 {
				close(entered)
				<-release
				return sentinel
			}
			return nil
		},
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: fixture}
	firstResult := make(chan error, 1)
	go func() { firstResult <- adapter.Close() }()
	<-entered

	secondErr := adapter.Close()
	if secondErr == nil || !strings.Contains(secondErr.Error(), "Close is already in progress") {
		t.Fatalf("concurrent Close error = %v, want already-in-progress", secondErr)
	}
	close(release)
	if err := <-firstResult; !errors.Is(err, sentinel) {
		t.Fatalf("first Close error = %v, want sentinel", err)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("retry after failure: %v", err)
	}
	if calls != 2 {
		t.Fatalf("Host Close callback calls = %d, want 2", calls)
	}
}


// Every concurrent Close contender is rejected while one caller owns the
// close attempt. None may enter the underlying Host callback or steal ownership.
func TestPublicHostTransactionConcurrentCloseRejectsAllContenders(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	var callbackCalls int
	fixture := &transactionLifecycleFixture{
		close: func() error {
			callbackCalls++
			close(entered)
			<-release
			return errors.New("first close attempt failed")
		},
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: fixture}
	firstResult := make(chan error, 1)
	go func() { firstResult <- adapter.Close() }()
	<-entered

	const contenders = 8
	start := make(chan struct{})
	results := make(chan error, contenders)
	for i := 0; i < contenders; i++ {
		go func() {
			<-start
			results <- adapter.Close()
		}()
	}
	close(start)
	for i := 0; i < contenders; i++ {
		err := <-results
		if err == nil || !strings.Contains(err.Error(), "Close is already in progress") {
			t.Fatalf("contender %d Close error = %v, want already-in-progress", i, err)
		}
	}
	if callbackCalls != 1 {
		t.Fatalf("Host Close callback calls while contenders returned = %d, want 1", callbackCalls)
	}

	close(release)
	if err := <-firstResult; err == nil || !strings.Contains(err.Error(), "first close attempt failed") {
		t.Fatalf("owner Close error = %v, want first-attempt failure", err)
	}
	if err := adapter.Close(); err != nil {
		t.Fatalf("retry after owner failure: %v", err)
	}
	if callbackCalls != 2 {
		t.Fatalf("Host Close callback calls after retry = %d, want 2", callbackCalls)
	}
}


func TestPublicHostTransactionSerializesStageBeforeCommitAndRejectsPostCommitOperations(t *testing.T) {
	stageEntered := make(chan struct{})
	releaseStage := make(chan struct{})
	commitEntered := make(chan struct{})
	var commitCalls int
	fixture := &transactionLifecycleFixture{
		stage: func() error {
			close(stageEntered)
			<-releaseStage
			return nil
		},
		commit: func() error {
			commitCalls++
			close(commitEntered)
			return nil
		},
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: fixture}
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	stageDone := make(chan error, 1)
	go func() { stageDone <- adapter.Stage(context.Background(), location, runtime.Long(42)) }()
	<-stageEntered
	commitStarted := make(chan struct{})
	commitDone := make(chan error, 1)
	go func() {
		close(commitStarted)
		commitDone <- adapter.Commit(context.Background())
	}()
	<-commitStarted
	// Wait until Commit has passed admission and is queued behind Stage's
	// operation lock. Merely starting its goroutine is not sufficient.
	deadline := time.Now().Add(time.Second)
	for {
		adapter.mu.Lock()
		active := adapter.activeOperations
		adapter.mu.Unlock()
		if active == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Commit did not enter adapter; active operations = %d, want 2", active)
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case <-commitEntered:
		t.Fatal("Commit callback overlapped an active Stage callback")
	default:
	}
	close(releaseStage)
	if err := <-stageDone; err != nil { t.Fatalf("Stage: %v", err) }
	if err := <-commitDone; err != nil { t.Fatalf("Commit: %v", err) }
	select {
	case <-commitEntered:
	case <-time.After(time.Second):
		t.Fatal("Commit callback did not run after Stage completed")
	}
	if commitCalls != 1 { t.Fatalf("Commit calls = %d, want 1", commitCalls) }
	if err := adapter.Stage(context.Background(), location, runtime.Long(43)); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("Stage after successful Commit error = %v, want invalid transaction", err)
	}
	if err := adapter.Rollback(context.Background()); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("Rollback after successful Commit error = %v, want invalid transaction", err)
	}
	if err := adapter.Commit(context.Background()); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("second Commit error = %v, want invalid transaction", err)
	}
}

func TestPublicHostTransactionCommitFailureIsTerminal(t *testing.T) {
	commitErr := errors.New("definite commit rejection")
	var commitCalls, rollbackCalls int
	fixture := &transactionLifecycleFixture{
		commit: func() error { commitCalls++; return commitErr },
		rollback: func() error { rollbackCalls++; return nil },
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: fixture}
	if err := adapter.Commit(context.Background()); !errors.Is(err, commitErr) { t.Fatalf("Commit error = %v, want commit rejection", err) }
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	if err := adapter.Stage(context.Background(), location, runtime.Long(9)); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("Stage after failed Commit error = %v, want invalid transaction", err)
	}
	if _, err := adapter.Read(context.Background(), location); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("Read after failed Commit error = %v, want invalid transaction", err)
	}
	if err := adapter.Commit(context.Background()); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("second Commit error = %v, want invalid transaction", err)
	}
	if err := adapter.Rollback(context.Background()); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("Rollback after definite Commit failure = %v, want invalid transaction", err)
	}
	if commitCalls != 1 || rollbackCalls != 0 { t.Fatalf("callbacks Commit=%d Rollback=%d, want 1/0", commitCalls, rollbackCalls) }
}


func TestPublicHostTransactionUnknownCommitOutcomeRejectsRollback(t *testing.T) {
	fixture := &transactionLifecycleFixture{
		commit: func() error { panic(errors.New("commit callback interrupted")) },
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: fixture}
	err := adapter.Commit(context.Background())
	if !errors.Is(err, ErrHostArgumentCommitOutcomeUnknown) {
		t.Fatalf("Commit error = %v, want unknown outcome", err)
	}
	if err := adapter.Rollback(context.Background()); !errors.Is(err, ErrInvalidHostArgumentTransaction) {
		t.Fatalf("Rollback after unknown Commit outcome = %v, want invalid transaction", err)
	}
}


func TestPublicHostTransactionCanceledWaiterLeavesOperationQueue(t *testing.T) {
	stageEntered := make(chan struct{})
	releaseStage := make(chan struct{})
	fixture := &transactionLifecycleFixture{
		stage: func() error {
			close(stageEntered)
			<-releaseStage
			return nil
		},
	}
	adapter := &publicHostArgumentTransactionAdapter{transaction: fixture}
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	stageDone := make(chan error, 1)
	go func() { stageDone <- adapter.Stage(context.Background(), location, runtime.Long(1)) }()
	<-stageEntered

	ctx, cancel := context.WithCancel(context.Background())
	readDone := make(chan error, 1)
	go func() {
		_, err := adapter.Read(ctx, location)
		readDone <- err
	}()
	deadline := time.Now().Add(time.Second)
	for {
		adapter.mu.Lock()
		active := adapter.activeOperations
		adapter.mu.Unlock()
		if active == 2 { break }
		if time.Now().After(deadline) {
			t.Fatalf("Read did not enter adapter; active operations = %d, want 2", active)
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case err := <-readDone:
		if !errors.Is(err, context.Canceled) { t.Fatalf("canceled Read error = %v, want context.Canceled", err) }
	case <-time.After(time.Second):
		t.Fatal("Read remained blocked after its context was canceled")
	}
	adapter.mu.Lock()
	active := adapter.activeOperations
	adapter.mu.Unlock()
	if active != 1 { t.Fatalf("active operations after canceled waiter = %d, want 1", active) }
	close(releaseStage)
	if err := <-stageDone; err != nil { t.Fatalf("Stage: %v", err) }
	if err := adapter.Close(); err != nil { t.Fatalf("Close: %v", err) }
}


func TestPublicHostTransactionCallbackReentryReturnsError(t *testing.T) {
	var adapter *publicHostArgumentTransactionAdapter
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	fixture := &transactionLifecycleFixture{
		readContext: func(ctx context.Context) (Value, error) {
			_, err := adapter.Read(ctx, location)
			return Value{}, err
		},
	}
	adapter = &publicHostArgumentTransactionAdapter{transaction: fixture}
	_, err := adapter.Read(context.Background(), location)
	if !errors.Is(err, ErrHostArgumentTransactionReentrant) {
		t.Fatalf("reentrant Read error = %v, want ErrHostArgumentTransactionReentrant", err)
	}
	if err := adapter.Close(); err != nil { t.Fatalf("Close after rejected reentry: %v", err) }
}

type reentrantArrayLifecycleTransaction struct {
	*transactionLifecycleFixture
	readArray func(context.Context) error
	stageArray func(context.Context, Value, HostArrayArgumentMetadata) error
}
func (f *reentrantArrayLifecycleTransaction) ReadArray(ctx context.Context, _ HostArgumentLocation) (Value, HostArrayArgumentMetadata, error) {
	if f.readArray != nil { return Value{}, HostArrayArgumentMetadata{}, f.readArray(ctx) }
	return Value{}, HostArrayArgumentMetadata{}, nil
}
func (f *reentrantArrayLifecycleTransaction) StageArray(ctx context.Context, _ HostArgumentLocation, value Value, metadata HostArrayArgumentMetadata) error {
	if f.stageArray != nil { return f.stageArray(ctx, value, metadata) }
	return nil
}


func TestPublicHostTransactionArrayCallbacksRejectReentry(t *testing.T) {
	location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
	var adapter *publicHostArgumentTransactionAdapter
	array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Nothing())
	if err != nil { t.Fatal(err) }
	metadata := HostArrayArgumentMetadata{ElementDefault: Value{inner: runtime.Long(0)}, Bounds: []ArrayBound{{Lower: 0, Upper: 0}}}
	arrayVariant := array
	readFixture := &reentrantArrayLifecycleTransaction{transactionLifecycleFixture: &transactionLifecycleFixture{}}
	readFixture.readArray = func(ctx context.Context) error {
		_, _, err := adapter.ReadArray(ctx, location)
		return err
	}
	adapter = &publicHostArgumentTransactionAdapter{transaction: readFixture}
	_, _, err = adapter.ReadArray(context.Background(), location)
	if !errors.Is(err, ErrHostArgumentTransactionReentrant) { t.Fatalf("ReadArray reentry error = %v", err) }
	if err := adapter.Close(); err != nil { t.Fatalf("Close after ReadArray reentry: %v", err) }

	stageFixture := &reentrantArrayLifecycleTransaction{transactionLifecycleFixture: &transactionLifecycleFixture{}}
	stageFixture.stageArray = func(ctx context.Context, value Value, hostMetadata HostArrayArgumentMetadata) error {
		return adapter.StageArray(ctx, location, value.inner, hostMetadata.toRuntime())
	}
	adapter = &publicHostArgumentTransactionAdapter{transaction: stageFixture}
	err = adapter.StageArray(context.Background(), location, arrayVariant, metadata.toRuntime())
	if !errors.Is(err, ErrHostArgumentTransactionReentrant) { t.Fatalf("StageArray reentry error = %v", err) }
	if err := adapter.Close(); err != nil { t.Fatalf("Close after StageArray reentry: %v", err) }
	if err := runtime.CloseOwnedObjectReferences(array); err != nil { t.Fatalf("close test array: %v", err) }
}

type blockingArrayLifecycleTransaction struct {
    *transactionLifecycleFixture
    stageArray func(context.Context) error
    readArray func(context.Context) error
}
func (f *blockingArrayLifecycleTransaction) StageArray(ctx context.Context, _ HostArgumentLocation, _ Value, _ HostArrayArgumentMetadata) error {
    if f.stageArray != nil { return f.stageArray(ctx) }
    return nil
}
func (f *blockingArrayLifecycleTransaction) ReadArray(ctx context.Context, _ HostArgumentLocation) (Value, HostArrayArgumentMetadata, error) {
    if f.readArray != nil {
        if err := f.readArray(ctx); err != nil { return Value{}, HostArrayArgumentMetadata{}, err }
    }
    return Value{}, HostArrayArgumentMetadata{}, nil
}

func TestPublicHostTransactionCanceledArrayWaiterLeavesOperationQueue(t *testing.T) {
    stageEntered := make(chan struct{})
    releaseStage := make(chan struct{})
    fixture := &blockingArrayLifecycleTransaction{transactionLifecycleFixture: &transactionLifecycleFixture{}}
    fixture.stageArray = func(context.Context) error {
        close(stageEntered)
        <-releaseStage
        return nil
    }
    adapter := &publicHostArgumentTransactionAdapter{transaction: fixture}
    location := runtime.HostArgumentTransactionLocation{Identity: "sheet1!A1", Handle: &struct{}{}}
    array, err := runtime.ArrayWithBounds([]runtime.ArrayBound{{Lower: 0, Upper: 0}}, runtime.Long(0))
    if err != nil { t.Fatal(err) }
    metadata := runtime.ArrayArgumentMetadata{ElementDefault: runtime.Long(0), Bounds: []runtime.ArrayBound{{Lower: 0, Upper: 0}}}
    stageDone := make(chan error, 1)
    go func() { stageDone <- adapter.StageArray(context.Background(), location, array, metadata) }()
    <-stageEntered

    ctx, cancel := context.WithCancel(context.Background())
    readDone := make(chan error, 1)
    go func() { _, _, err := adapter.ReadArray(ctx, location); readDone <- err }()
    deadline := time.Now().Add(time.Second)
    for {
        adapter.mu.Lock()
        active := adapter.activeOperations
        adapter.mu.Unlock()
        if active == 2 { break }
        if time.Now().After(deadline) {
            t.Fatalf("ReadArray did not enter adapter; active operations = %d, want 2", active)
        }
        time.Sleep(time.Millisecond)
    }
    cancel()
    select {
    case err := <-readDone:
        if !errors.Is(err, context.Canceled) { t.Fatalf("canceled ReadArray error = %v, want context.Canceled", err) }
    case <-time.After(time.Second):
        t.Fatal("ReadArray remained blocked after its context was canceled")
    }
    adapter.mu.Lock()
    active := adapter.activeOperations
    adapter.mu.Unlock()
    if active != 1 { t.Fatalf("active operations after canceled array waiter = %d, want 1", active) }
    close(releaseStage)
    if err := <-stageDone; err != nil { t.Fatalf("StageArray: %v", err) }
    if err := adapter.Close(); err != nil { t.Fatalf("Close: %v", err) }
    if err := runtime.CloseOwnedObjectReferences(array); err != nil { t.Fatalf("close test array: %v", err) }
}
