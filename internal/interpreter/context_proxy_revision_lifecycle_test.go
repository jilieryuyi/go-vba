package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseReleasesProxyRevisionRegistry(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	context.sharedProxyRevision("host-property-identity")
	if len(context.proxyRevisions) != 1 {
		t.Fatalf("expected one proxy revision entry before Close, got %d", len(context.proxyRevisions))
	}
	if err := context.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if context.proxyRevisions != nil && len(context.proxyRevisions) != 0 {
		t.Fatalf("successful Close retained %d proxy revision entries", len(context.proxyRevisions))
	}
	if !context.closed {
		t.Fatal("context was not marked closed")
	}
}

func TestEvaluationContextFailedCloseRetainsProxyRevisionRegistryForRetry(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	context.sharedProxyRevision("host-property-identity")
	releaseAllowed := false
	context.retainPendingHostLeaseCleanup(func() error {
		if !releaseAllowed {
			return errors.New("temporary Host release failure")
		}
		return nil
	})

	if err := context.Close(); err == nil {
		t.Fatal("Close() unexpectedly succeeded while Host release was failing")
	}
	if len(context.proxyRevisions) != 1 {
		t.Fatalf("failed Close must retain proxy revisions for retry, got %d entries", len(context.proxyRevisions))
	}

	releaseAllowed = true
	if err := context.Close(); err != nil {
		t.Fatalf("retry Close() error = %v", err)
	}
	if context.proxyRevisions != nil && len(context.proxyRevisions) != 0 {
		t.Fatalf("successful retry retained %d proxy revision entries", len(context.proxyRevisions))
	}
}

func TestExternalProxyRejectsReadAndWriteAfterContextClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	reads, writes := 0, 0
	proxy := context.attachProxyRevision(&variable{
		name: "stale-host-property",
		readValue: func() (runtime.Variant, error) {
			reads++
			return runtime.Empty(), nil
		},
		writeValue: func(runtime.Variant, ast.AssignmentKind) error {
			writes++
			return nil
		},
	})

	if _, err := proxy.currentValue(); err != nil {
		t.Fatalf("proxy read before Close() error = %v", err)
	}
	if err := proxy.assignValue(runtime.Empty(), ast.LetAssignment); err != nil {
		t.Fatalf("proxy write before Close() error = %v", err)
	}
	if reads != 1 || writes != 1 {
		t.Fatalf("callbacks before Close() = reads %d, writes %d; want 1 each", reads, writes)
	}

	if err := context.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	if _, err := proxy.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale proxy read error = %v, want ErrEvaluationContextClosed", err)
	}
	if err := proxy.assignValue(runtime.Empty(), ast.LetAssignment); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale proxy write error = %v, want ErrEvaluationContextClosed", err)
	}
	if _, err := proxy.currentDispatchRevision(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale proxy revision error = %v, want ErrEvaluationContextClosed", err)
	}
	if reads != 1 || writes != 1 {
		t.Fatalf("stale proxy invoked Host callbacks after Close(): reads %d, writes %d", reads, writes)
	}
}

func TestAttachProxyRevisionDoesNotRecreateRegistryAfterClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	proxy := context.attachProxyRevision(&variable{
		name:              "late-proxy",
		referenceIdentity: "late-host-property",
	})
	if proxy.sharedDispatchRevision != nil {
		t.Fatal("closed context attached a shared revision counter to a new proxy")
	}
	if context.proxyRevisions != nil && len(context.proxyRevisions) != 0 {
		t.Fatalf("closed context recreated proxy revision registry with %d entries", len(context.proxyRevisions))
	}
	if revision := context.sharedProxyRevision("late-direct-identity"); revision != nil {
		t.Fatal("closed context returned a shared proxy revision counter")
	}
	if context.proxyRevisions != nil {
		t.Fatal("direct revision lookup recreated the closed proxy revision registry")
	}
}

func TestExternalProxyRejectsDispatchSnapshotAfterContextClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	snapshots := 0
	proxy := context.attachProxyRevision(&variable{
		name: "stale-dispatch-snapshot",
		readDispatchSnapshot: func() (runtime.Variant, uint64, error) {
			snapshots++
			return runtime.Long(42), 7, nil
		},
	})

	value, revision, err := proxy.currentDispatchSnapshot()
	if err != nil {
		t.Fatalf("dispatch snapshot before Close() error = %v", err)
	}
	if got, _ := value.Int64(); got != 42 || revision != 7 {
		t.Fatalf("dispatch snapshot before Close() = (%v, %d), want (42, 7)", value, revision)
	}
	if snapshots != 1 {
		t.Fatalf("snapshot callback calls before Close() = %d, want 1", snapshots)
	}

	if err := context.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if _, _, err := proxy.currentDispatchSnapshot(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale dispatch snapshot error = %v, want ErrEvaluationContextClosed", err)
	}
	if snapshots != 1 {
		t.Fatalf("stale dispatch snapshot invoked Host callback after Close(): %d calls", snapshots)
	}
}

