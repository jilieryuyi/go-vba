package interpreter

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/runtime"
)

type blockingHostArgumentLeaseReference struct {
	entered chan struct{}
	resume  chan struct{}
	attempts atomic.Int32
	reenter func() error
	reentrantResult chan error
	failFirst        bool
}

func (*blockingHostArgumentLeaseReference) Read() (runtime.Variant, error) {
	return runtime.Empty(), nil
}
func (*blockingHostArgumentLeaseReference) Write(runtime.Variant) error { return nil }
func (*blockingHostArgumentLeaseReference) ArgumentReferenceIdentity() string {
	return "blocking-release"
}
func (r *blockingHostArgumentLeaseReference) AcquireArgumentLease() (func() error, error) {
	return func() error {
		attempt := r.attempts.Add(1)
		if attempt == 1 {
			close(r.entered)
			if r.reenter != nil {
				r.reentrantResult <- r.reenter()
			}
			<-r.resume
			if r.failFirst {
				return errors.New("transient release failure")
			}
		}
		return nil
	}, nil
}

func TestHostArgumentLeaseReleaseRejectsConcurrentAndReentrantAttempt(t *testing.T) {
	reference := &blockingHostArgumentLeaseReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		reentrantResult: make(chan error, 1),
	}
	release, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{{
		key: "identity:blocking-release", reference: reference,
	}})
	if err != nil {
		t.Fatalf("acquire lease: %v", err)
	}

	reference.reenter = release
	firstResult := make(chan error, 1)
	go func() { firstResult <- release() }()

	select {
	case <-reference.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first release callback did not start")
	}

	if err := release(); err == nil {
		t.Fatal("concurrent release unexpectedly succeeded while first release was in progress")
	}
	select {
	case err := <-reference.reentrantResult:
		if err == nil {
			t.Fatal("reentrant release unexpectedly succeeded while first release was in progress")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("reentrant release did not return")
	}
	if got := reference.attempts.Load(); got != 1 {
		t.Fatalf("release callback attempts during overlap = %d, want 1", got)
	}

	close(reference.resume)
	select {
	case err := <-firstResult:
		if err != nil {
			t.Fatalf("first release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first release did not finish")
	}

	if err := release(); err != nil {
		t.Fatalf("release after completion: %v", err)
	}
	if got := reference.attempts.Load(); got != 1 {
		t.Fatalf("completed release callback ran again: attempts=%d, want 1", got)
	}
}

func TestHostArgumentLeaseConcurrentReleasePreservesFailedObligationForRetry(t *testing.T) {
	reference := &blockingHostArgumentLeaseReference{
		entered: make(chan struct{}),
		resume: make(chan struct{}),
		failFirst: true,
	}
	release, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{{
		key: "identity:retry-after-overlap", reference: reference,
	}})
	if err != nil {
		t.Fatalf("acquire lease: %v", err)
	}

	firstResult := make(chan error, 1)
	go func() { firstResult <- release() }()
	select {
	case <-reference.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first release callback did not start")
	}
	if err := release(); err == nil {
		t.Fatal("overlapping release unexpectedly succeeded")
	}
	close(reference.resume)
	select {
	case err := <-firstResult:
		if err == nil {
			t.Fatal("first release unexpectedly succeeded; want transient failure")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first release did not finish")
	}

	if err := release(); err != nil {
		t.Fatalf("retry retained release obligation: %v", err)
	}
	if got := reference.attempts.Load(); got != 2 {
		t.Fatalf("release callback attempts = %d, want failed attempt plus retry", got)
	}
	if err := release(); err != nil {
		t.Fatalf("release after successful retry: %v", err)
	}
	if got := reference.attempts.Load(); got != 2 {
		t.Fatalf("completed release callback ran again: attempts=%d, want 2", got)
	}
}
