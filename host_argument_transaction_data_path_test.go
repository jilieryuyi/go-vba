package govba

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type transactionDataPathFixture struct {
	read      func() (Value, error)
	stage     func() error
	readArray func() (Value, HostArrayArgumentMetadata, error)
	stageArray func() error
	commit    func() error
	rollback  func() error
	close     func() error
}

func (f *transactionDataPathFixture) Read(context.Context, HostArgumentLocation) (Value, error) {
	if f.read != nil { return f.read() }
	return Value{}, nil
}

func (f *transactionDataPathFixture) Stage(context.Context, HostArgumentLocation, Value) error {
	if f.stage != nil { return f.stage() }
	return nil
}

func (f *transactionDataPathFixture) ReadArray(context.Context, HostArgumentLocation) (Value, HostArrayArgumentMetadata, error) {
	if f.readArray != nil { return f.readArray() }
	return Value{}, HostArrayArgumentMetadata{}, nil
}

func (f *transactionDataPathFixture) StageArray(context.Context, HostArgumentLocation, Value, HostArrayArgumentMetadata) error {
	if f.stageArray != nil { return f.stageArray() }
	return nil
}

func (f *transactionDataPathFixture) Commit(context.Context) error {
	if f.commit != nil { return f.commit() }
	return nil
}

func (f *transactionDataPathFixture) Rollback(context.Context) error {
	if f.rollback != nil { return f.rollback() }
	return nil
}

func (f *transactionDataPathFixture) Close() error {
	if f.close != nil { return f.close() }
	return nil
}

type transactionDataPathCoordinator struct {
	begin func() (HostArgumentTransaction, error)
}

func (*transactionDataPathCoordinator) Identity() string { return "data-path-coordinator" }

func (c *transactionDataPathCoordinator) Begin(context.Context, string, []HostArgumentLocation) (HostArgumentTransaction, error) {
	if c.begin != nil { return c.begin() }
	return nil, nil
}

func TestPublicHostTransactionBeginContainsPanicAndHostileError(t *testing.T) {
	sentinel := errors.New("begin sentinel")
	tests := []struct {
		name string
		begin func() (HostArgumentTransaction, error)
		wantCause error
		wantText string
	}{
		{
			name: "panicking callback",
			begin: func() (HostArgumentTransaction, error) { panic(hostileTransactionLifecyclePanicValue{}) },
			wantText: "Host callback panic value formatter panicked",
		},
		{
			name: "hostile returned error",
			begin: func() (HostArgumentTransaction, error) { return nil, hostileTransactionLifecycleError{cause: sentinel} },
			wantCause: sentinel,
			wantText: "Host callback error formatter panicked",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			coordinator := &publicHostArgumentTransactionCoordinatorAdapter{
				coordinator: &transactionDataPathCoordinator{begin: test.begin},
				identity: "data-path-coordinator",
			}
			_, err := coordinator.Begin(context.Background(), "domain", nil)
			if err == nil { t.Fatal("expected Begin failure") }
			if !strings.Contains(err.Error(), test.wantText) {
				t.Fatalf("error = %q, want %q", err, test.wantText)
			}
			if test.wantCause != nil && !errors.Is(err, test.wantCause) {
				t.Fatal("Begin wrapper did not preserve original cause")
			}
		})
	}
}

func TestPublicHostTransactionBeginPreservesPartialHandleOnError(t *testing.T) {
	sentinel := errors.New("partial begin")
	transaction := &transactionDataPathFixture{}
	coordinator := &publicHostArgumentTransactionCoordinatorAdapter{
		coordinator: &transactionDataPathCoordinator{
			begin: func() (HostArgumentTransaction, error) { return transaction, sentinel },
		},
		identity: "data-path-coordinator",
	}
	adapted, err := coordinator.Begin(context.Background(), "domain", nil)
	if !errors.Is(err, sentinel) { t.Fatalf("Begin error = %v, want partial-begin sentinel", err) }
	if adapted == nil { t.Fatal("partial transaction handle was discarded") }
	if closeErr := adapted.Close(); closeErr != nil { t.Fatalf("Close partial transaction: %v", closeErr) }
}

func TestPublicHostTransactionDataCallbacksContainHostileErrors(t *testing.T) {
	sentinel := errors.New("data-path sentinel")
	tests := []struct {
		name string
		configure func(*transactionDataPathFixture)
		call func(*publicHostArgumentTransactionAdapter) error
	}{
		{
			name: "Read",
			configure: func(f *transactionDataPathFixture) { f.read = func() (Value, error) { return Value{}, hostileTransactionLifecycleError{cause: sentinel} } },
			call: func(a *publicHostArgumentTransactionAdapter) error { _, err := a.Read(context.Background(), runtime.HostArgumentTransactionLocation{}); return err },
		},
		{
			name: "Stage",
			configure: func(f *transactionDataPathFixture) { f.stage = func() error { return hostileTransactionLifecycleError{cause: sentinel} } },
			call: func(a *publicHostArgumentTransactionAdapter) error { return a.Stage(context.Background(), runtime.HostArgumentTransactionLocation{}, runtime.Variant{}) },
		},
		{
			name: "ReadArray",
			configure: func(f *transactionDataPathFixture) { f.readArray = func() (Value, HostArrayArgumentMetadata, error) { return Value{}, HostArrayArgumentMetadata{}, hostileTransactionLifecycleError{cause: sentinel} } },
			call: func(a *publicHostArgumentTransactionAdapter) error { _, _, err := a.ReadArray(context.Background(), runtime.HostArgumentTransactionLocation{}); return err },
		},
		{
			name: "StageArray",
			configure: func(f *transactionDataPathFixture) { f.stageArray = func() error { return hostileTransactionLifecycleError{cause: sentinel} } },
			call: func(a *publicHostArgumentTransactionAdapter) error { return a.StageArray(context.Background(), runtime.HostArgumentTransactionLocation{}, runtime.Variant{}, runtime.ArrayArgumentMetadata{}) },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := &transactionDataPathFixture{}
			test.configure(fixture)
			err := test.call(&publicHostArgumentTransactionAdapter{transaction: fixture})
			if err == nil { t.Fatal("expected Host callback error") }
			if !errors.Is(err, sentinel) { t.Fatal("callback error chain was not preserved") }
			if !strings.Contains(err.Error(), "Host callback error formatter panicked") {
				t.Fatalf("error = %q, want safe formatter fallback", err)
			}
		})
	}
}

func TestPublicHostTransactionDataCallbacksContainPanics(t *testing.T) {
	tests := []struct {
		name string
		configure func(*transactionDataPathFixture)
		call func(*publicHostArgumentTransactionAdapter) error
	}{
		{
			name: "Read",
			configure: func(f *transactionDataPathFixture) { f.read = func() (Value, error) { panic(hostileTransactionLifecyclePanicValue{}) } },
			call: func(a *publicHostArgumentTransactionAdapter) error { _, err := a.Read(context.Background(), runtime.HostArgumentTransactionLocation{}); return err },
		},
		{
			name: "Stage",
			configure: func(f *transactionDataPathFixture) { f.stage = func() error { panic(hostileTransactionLifecyclePanicValue{}) } },
			call: func(a *publicHostArgumentTransactionAdapter) error { return a.Stage(context.Background(), runtime.HostArgumentTransactionLocation{}, runtime.Variant{}) },
		},
		{
			name: "ReadArray",
			configure: func(f *transactionDataPathFixture) { f.readArray = func() (Value, HostArrayArgumentMetadata, error) { panic(hostileTransactionLifecyclePanicValue{}) } },
			call: func(a *publicHostArgumentTransactionAdapter) error { _, _, err := a.ReadArray(context.Background(), runtime.HostArgumentTransactionLocation{}); return err },
		},
		{
			name: "StageArray",
			configure: func(f *transactionDataPathFixture) { f.stageArray = func() error { panic(hostileTransactionLifecyclePanicValue{}) } },
			call: func(a *publicHostArgumentTransactionAdapter) error { return a.StageArray(context.Background(), runtime.HostArgumentTransactionLocation{}, runtime.Variant{}, runtime.ArrayArgumentMetadata{}) },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := &transactionDataPathFixture{}
			test.configure(fixture)
			err := test.call(&publicHostArgumentTransactionAdapter{transaction: fixture})
			if err == nil { t.Fatal("expected callback panic to become an error") }
			if !strings.Contains(err.Error(), "Host callback panic value formatter panicked") {
				t.Fatalf("error = %q, want safe panic fallback", err)
			}
		})
	}
}
