package interpreter

import (
	"reflect"
	"testing"\n\n\t"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestContextClosePreservesNewCleanupAndPrioritizesFailedBatch(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	events := []string{}
	firstAttempts := 0
	ctx.retainPendingHostLeaseCleanup(func() error {
		firstAttempts++
		events = append(events, "older")
		if firstAttempts == 1 {
			return errTransientHostLeaseRelease
		}
		return nil
	})
	ctx.retainPendingHostLeaseCleanup(func() error {
		events = append(events, "registrar")
		ctx.retainPendingHostLeaseCleanup(func() error {
			events = append(events, "newly-registered")
			return nil
		})
		return nil
	})

	if err := ctx.Close(); err == nil {
		t.Fatal("first Close should report the failed old obligation and newly registered work")
	}
	if got, want := events, []string{"older", "registrar"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("first Close events = %#v, want %#v", got, want)
	}
	if ctx.closed {
		t.Fatal("context closed while cleanup obligations remain")
	}
	if len(ctx.pendingHostLeaseCleanup) != 2 {
		t.Fatalf("pending Host cleanup count = %d, want failed old + newly registered", len(ctx.pendingHostLeaseCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if got, want := events, []string{"older", "registrar", "older", "newly-registered"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order = %#v, want %#v", got, want)
	}
	if !ctx.closed {
		t.Fatal("context did not close after all obligations completed")
	}
	if len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("pending Host cleanup count after successful Close = %d, want 0", len(ctx.pendingHostLeaseCleanup))
	}
}

// testModuleOptions keeps this lifecycle-only test independent of module registration.
func testModuleOptions() semantic.ModuleOptions {
	return semantic.ModuleOptions{Explicit: true}
}