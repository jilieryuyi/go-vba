package govba

import (
	"context"
	"errors"
	"strings"
	"testing"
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
	commit   func() error
	rollback func() error
	close    func() error
}

func (f *transactionLifecycleFixture) Read(context.Context, HostArgumentLocation) (Value, error) {
	return Value{}, nil
}

func (f *transactionLifecycleFixture) Stage(context.Context, HostArgumentLocation, Value) error {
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
