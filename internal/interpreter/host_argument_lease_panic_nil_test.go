package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type panicNilReleaseArgumentReference struct {
	held     int
	attempts int
}

func (*panicNilReleaseArgumentReference) Read() (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func (*panicNilReleaseArgumentReference) Write(runtime.Variant) error { return nil }

func (r *panicNilReleaseArgumentReference) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error {
		r.attempts++
		if r.attempts == 1 {
			panic(nil)
		}
		r.held--
		return nil
	}, nil
}

type panicNilAcquireArgumentReference struct{}

func (*panicNilAcquireArgumentReference) Read() (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func (*panicNilAcquireArgumentReference) Write(runtime.Variant) error { return nil }

func (*panicNilAcquireArgumentReference) AcquireArgumentLease() (func() error, error) {
	panic(nil)
}

type retryablePanicNilCleanupReference struct {
	held     int
	attempts int
}

func (*retryablePanicNilCleanupReference) Read() (runtime.Variant, error) {
	return runtime.Empty(), nil
}

func (*retryablePanicNilCleanupReference) Write(runtime.Variant) error { return nil }

func (r *retryablePanicNilCleanupReference) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error {
		r.attempts++
		if r.attempts == 1 {
			return errors.New("temporary release failure after acquire panic")
		}
		r.held--
		return nil
	}, nil
}

func TestHostArgumentLeaseReleasePanicNilRemainsRetryable(t *testing.T) {
	reference := &panicNilReleaseArgumentReference{}
	release, err := acquireHostArgumentLeases([]hostArgumentLeaseRequest{
		{key: "panic-nil-release", reference: reference},
	})
	if err != nil {
		t.Fatalf("acquireHostArgumentLeases: %v", err)
	}

	firstErr := release()
	if firstErr == nil {
		t.Fatal("release panic(nil) was treated as successful cleanup")
	}
	if reference.held != 1 || reference.attempts != 1 {
		t.Fatalf("after panic(nil): held=%d attempts=%d, want 1/1", reference.held, reference.attempts)
	}
	if err := release(); err != nil {
		t.Fatalf("retry release after panic(nil): %v", err)
	}
	if reference.held != 0 || reference.attempts != 2 {
		t.Fatalf("after retry: held=%d attempts=%d, want 0/2", reference.held, reference.attempts)
	}
}

func TestHostArgumentLeaseAcquirePanicNilTransfersRollbackToContext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	first := &retryablePanicNilCleanupReference{}
	second := &panicNilAcquireArgumentReference{}

	didPanic := false
	func() {
		completed := false
		defer func() {
			if !completed {
				didPanic = true
				recovered := recover()
				var panicErr *HostArgumentLeaseAcquirePanicError
				if !errors.As(asRecoveredError(recovered), &panicErr) {
					t.Fatalf("recovered panic = %T (%v), want HostArgumentLeaseAcquirePanicError", recovered, recovered)
				}
				if panicErr.CleanupError == nil || panicErr.Cleanup == nil {
					t.Fatalf("panic error cleanup = %v / %v, want retained retry callback", panicErr.CleanupError, panicErr.Cleanup != nil)
				}
			}
		}()
		_, _ = acquireHostArgumentLeasesForContext(ctx, []hostArgumentLeaseRequest{
			{key: "first", reference: first},
			{key: "second", reference: second},
		})
		completed = true
	}()
	if !didPanic {
		t.Fatal("Host lease acquisition panic(nil) was swallowed")
	}
	if first.held != 1 || first.attempts != 1 {
		t.Fatalf("after acquisition panic: held=%d attempts=%d, want 1/1", first.held, first.attempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending context Host cleanup = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}
	if err := ctx.Close(); err == nil {
		t.Fatal("first Context.Close should report the retained cleanup failure")
	}
	if first.held != 1 || first.attempts != 2 {
		t.Fatalf("after first Context.Close: held=%d attempts=%d, want 1/2", first.held, first.attempts)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("second Context.Close should retry and complete cleanup: %v", err)
	}
	if first.held != 0 || first.attempts != 3 {
		t.Fatalf("after cleanup retry: held=%d attempts=%d, want 0/3", first.held, first.attempts)
	}
}

func asRecoveredError(value any) error {
	err, _ := value.(error)
	return err
}
