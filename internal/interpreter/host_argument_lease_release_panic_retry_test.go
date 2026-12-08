package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type panicOnceHostLeaseReference struct {
	held     int
	attempts int
	panicErr error
}

func (*panicOnceHostLeaseReference) Read() (runtime.Variant, error) { return runtime.Empty(), nil }
func (*panicOnceHostLeaseReference) Write(runtime.Variant) error   { return nil }

func (r *panicOnceHostLeaseReference) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error {
		r.attempts++
		if r.attempts == 1 {
			panic(r.panicErr)
		}
		r.held--
		return nil
	}, nil
}

func TestAcquireHostArgumentLeasesRetainsReleasePanicForRetry(t *testing.T) {
	panicCause := errors.New("transient unlock panic")
	reference := &panicOnceHostLeaseReference{panicErr: panicCause}

	release, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{
		{key: "identity:panic-once", reference: reference},
	})
	if err != nil {
		t.Fatalf("acquire lease: %v", err)
	}
	if reference.held != 1 {
		t.Fatalf("held after acquire = %d, want 1", reference.held)
	}

	firstErr := release()
	if firstErr == nil {
		t.Fatal("first release should convert the callback panic to an error")
	}
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("release error = %v, want original panic cause", firstErr)
	}
	if reference.held != 1 || reference.attempts != 1 {
		t.Fatalf("after panic: held=%d attempts=%d, want 1 and 1", reference.held, reference.attempts)
	}

	if err := release(); err != nil {
		t.Fatalf("retry release after panic: %v", err)
	}
	if reference.held != 0 || reference.attempts != 2 {
		t.Fatalf("after retry: held=%d attempts=%d, want 0 and 2", reference.held, reference.attempts)
	}
	if err := release(); err != nil {
		t.Fatalf("release after completion: %v", err)
	}
	if reference.attempts != 2 {
		t.Fatalf("completed release callback ran again: attempts=%d, want 2", reference.attempts)
	}
}
