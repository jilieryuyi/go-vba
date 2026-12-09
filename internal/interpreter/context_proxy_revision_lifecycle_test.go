package interpreter

import (
    "errors"
    "testing"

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
        if !releaseAllowed { return errors.New("temporary Host release failure") }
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