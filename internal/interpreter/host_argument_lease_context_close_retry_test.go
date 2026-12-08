package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

type retryOnContextCloseHostReference struct {
	value           runtime.Variant
	held            int
	releaseAttempts int
	releaseFailures int
	releaseFailure  error
}

func (r *retryOnContextCloseHostReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *retryOnContextCloseHostReference) Write(value runtime.Variant) error {
	if r.held != 1 {
		return errors.New("Host reference write occurred without its lease")
	}
	r.value = value.Clone()
	return nil
}

func (*retryOnContextCloseHostReference) ArgumentReferenceIdentity() string {
	return "context-close-retry-location"
}

func (r *retryOnContextCloseHostReference) AcquireArgumentLease() (func() error, error) {
	r.held++
	return func() error {
		r.releaseAttempts++
		if r.releaseFailures > 0 {
			r.releaseFailures--
			return r.releaseFailure
		}
		r.held--
		return nil
	}, nil
}

func TestHostArgumentLeaseReleaseIsRetriedDuringContextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseContextCloseRetry",
			Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Increment", ast.SubProcedure, []*ast.Parameter{
				{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "value = value + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatal(err)
	}

	releaseFailure := errors.New("temporary Host unlock failure")
	reference := &retryOnContextCloseHostReference{
		value: runtime.Long(10), releaseFailure: releaseFailure, releaseFailures: 2,
	}
	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostLeaseContextCloseRetry", "Increment",
		[]HostCallArgument{{Value: runtime.Empty(), Reference: reference}},
	)
	if !errors.Is(err, releaseFailure) {
		t.Fatalf("invocation error = %v, want initial lease release failure", err)
	}
	var releaseErr *HostArgumentLeaseReleaseError
	if !errors.As(err, &releaseErr) || !releaseErr.WritesCommitted {
		t.Fatalf("invocation error = %v, want committed-write lease release error", err)
	}
	if reference.held != 1 || reference.releaseAttempts != 1 {
		t.Fatalf("after invocation: held=%d releaseAttempts=%d, want 1/1", reference.held, reference.releaseAttempts)
	}
	if got, _ := reference.value.Int64(); got != 11 {
		t.Fatalf("Host value = %d, want committed value 11", got)
	}

	firstCloseErr := ctx.Close()
	if !errors.Is(firstCloseErr, releaseFailure) || !errors.Is(firstCloseErr, ErrHostCleanupPending) {
		t.Fatalf("first context Close = %v, want retained Host cleanup failure", firstCloseErr)
	}
	if reference.held != 1 || reference.releaseAttempts != 2 || ctx.closed || !ctx.closing {
		t.Fatalf("after failed Close: held=%d attempts=%d closed=%v closing=%v, want 1/2/false/true",
			reference.held, reference.releaseAttempts, ctx.closed, ctx.closing)
	}
	if err := ctx.RegisterModule(&ast.Module{Name: "MustStaySealed", Kind: ast.StandardModule}); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("RegisterModule during retryable teardown = %v, want ErrEvaluationContextClosed", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second context Close did not discharge retained Host lease: %v", err)
	}
	if reference.held != 0 || reference.releaseAttempts != 3 || !ctx.closed || ctx.closing {
		t.Fatalf("after successful retry: held=%d attempts=%d closed=%v closing=%v, want 0/3/true/false",
			reference.held, reference.releaseAttempts, ctx.closed, ctx.closing)
	}
}
