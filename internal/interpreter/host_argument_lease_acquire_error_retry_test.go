package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestHostProcedureRetriesPartialLeaseCleanupAfterLaterAcquireError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	module := &ast.Module{
		Name: "HostLeaseAcquireErrorCleanupRetry",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			procedure("Mutate", ast.SubProcedure, []*ast.Parameter{
				{Name: "first", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
				{Name: "second", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
			}, nil, "first = first + 1: second = second + 1"),
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	events := []string{}
	acquireFailure := errors.New("later Host lease acquisition failed")
	first := &retryableHostLeaseReference{
		identity: "a-first", value: runtime.Long(10), events: &events,
	}
	second := &leaseAwareHostReference{
		identity: "z-second", value: runtime.Long(20), events: &events,
		acquireErr: acquireFailure,
	}

	_, _, err := ctx.InvokePublicProcedureWithHostArguments(
		"HostLeaseAcquireErrorCleanupRetry", "Mutate",
		[]HostCallArgument{
			{Value: runtime.Empty(), Reference: first},
			{Value: runtime.Empty(), Reference: second},
		},
	)
	if !errors.Is(err, acquireFailure) {
		t.Fatalf("invocation error = %v, want acquisition failure", err)
	}
	if !errors.Is(err, errTransientHostLeaseRelease) {
		t.Fatalf("invocation error = %v, want retained cleanup failure", err)
	}
	var acquireErr *HostArgumentLeaseAcquireError
	if !errors.As(err, &acquireErr) {
		t.Fatalf("invocation error = %T, want *HostArgumentLeaseAcquireError", err)
	}
	if acquireErr.Key != "identity:z-second" {
		t.Fatalf("failed acquisition key = %q, want identity:z-second", acquireErr.Key)
	}
	if !errors.Is(acquireErr.CleanupError, errTransientHostLeaseRelease) {
		t.Fatalf("cleanup error = %v, want transient release failure", acquireErr.CleanupError)
	}
	if first.held != 1 || first.releaseAttempts != 1 {
		t.Fatalf("after failed acquisition: held=%d release attempts=%d, want 1 and 1", first.held, first.releaseAttempts)
	}
	firstValue, firstValueErr := first.value.Int64()
	if second.held != 0 || second.writes != 0 || firstValueErr != nil || firstValue != 10 {
		t.Fatalf("failed acquisition must not execute/write procedure body: first=%v (err=%v) second held/writes=%d/%d",
			first.value, firstValueErr, second.held, second.writes)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("pending context cleanup count = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}
	if want := []string{"acquire:a-first", "acquire:z-second", "release:a-first"}; len(events) != len(want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	} else {
		for i := range want {
			if events[i] != want[i] {
				t.Fatalf("events = %#v, want %#v", events, want)
			}
		}
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close cleanup retry: %v", err)
	}
	if first.held != 0 || first.releaseAttempts != 2 {
		t.Fatalf("after Context.Close: held=%d release attempts=%d, want 0 and 2", first.held, first.releaseAttempts)
	}
	if len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("pending context cleanup after retry = %d, want 0", len(ctx.pendingHostLeaseCleanup))
	}
	if len(events) != 4 || events[3] != "release:a-first" {
		t.Fatalf("final events = %#v, want one additional retry of first lease", events)
	}
}
