package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"testing"
)

// Source: internal/interpreter/context_proxy_operation_lease_test.go
func TestContextCloseRejectsActiveOwnerlessProxyOperation(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	entered := make(chan struct{})
	release := make(chan struct{})
	cell := &variable{
		name: "externalProxy",
		proxyContext: ctx,
		readValue: func() (runtime.Variant, error) {
			close(entered)
			<-release
			return runtime.String("value"), nil
		},
	}

	readDone := make(chan error, 1)
	go func() {
		_, err := cell.currentValue()
		readDone <- err
	}()
	<-entered

	if err := ctx.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("Close during active proxy callback = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	if ctx.closingState.Load() {
		t.Fatal("Context sealed itself despite an active external proxy operation")
	}

	close(release)
	if err := <-readDone; err != nil {
		t.Fatalf("proxy read after release: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after proxy operation completed: %v", err)
	}
	if !ctx.closedState.Load() {
		t.Fatal("Context did not finish Close after operation lease was released")
	}
}

func TestContextProxyOperationLeaseAllowsReentrantReads(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	calls := 0
	cell := &variable{name: "reentrantProxy", proxyContext: ctx}
	cell.readValue = func() (runtime.Variant, error) {
		calls++
		if calls == 1 {
			if _, err := cell.currentValue(); err != nil {
				return runtime.Variant{}, err
			}
		}
		return runtime.String("nested"), nil
	}

	value, err := cell.currentValue()
	if err != nil {
		t.Fatalf("reentrant proxy read: %v", err)
	}
	if got, _ := value.Text(); got != "nested" {
		t.Fatalf("proxy value = %q, want nested", got)
	}
	if calls != 2 {
		t.Fatalf("proxy callback calls = %d, want 2", calls)
	}
	if ctx.activeOperations != 0 {
		t.Fatalf("active operation leases after nested reads = %d, want 0", ctx.activeOperations)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after reentrant reads: %v", err)
	}
}

func TestContextCloseRejectsActiveOwnerlessProxyWrite(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{})
	entered := make(chan struct{})
	release := make(chan struct{})
	cell := &variable{
		name:         "externalProxy",
		proxyContext: ctx,
		writeValue: func(runtime.Variant, ast.AssignmentKind) error {
			close(entered)
			<-release
			return nil
		},
	}

	writeDone := make(chan error, 1)
	go func() {
		writeDone <- cell.assignValue(runtime.String("updated"), ast.LetAssignment)
	}()
	<-entered

	if err := ctx.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("Close during active proxy callback = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	if ctx.closingState.Load() {
		t.Fatal("Context sealed itself despite an active external proxy write")
	}

	close(release)
	if err := <-writeDone; err != nil {
		t.Fatalf("proxy write after release: %v", err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after proxy operation completed: %v", err)
	}
	if !ctx.closedState.Load() {
		t.Fatal("Context did not finish Close after operation lease was released")
	}
}

// Source: internal/interpreter/context_proxy_revision_lifecycle_test.go
type lifecycleGuardHostMember struct {
	reads     int
	writes    int
	snapshots int
}

func (host *lifecycleGuardHostMember) ReadMember(string) (runtime.Variant, error) {
	host.reads++
	return runtime.Long(5), nil
}

func (host *lifecycleGuardHostMember) LetMember(string, runtime.Variant) error {
	host.writes++
	return nil
}

func (host *lifecycleGuardHostMember) HostMemberLocationSnapshot(string, []runtime.NamedArgument) (runtime.Variant, uint64, error) {
	host.snapshots++
	return runtime.Long(5), 3, nil
}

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


func TestHostMemberCellRejectsCallbacksAfterContextClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	host := &lifecycleGuardHostMember{}
	cell, err := hostMemberCell(context, host, "Value")
	if err != nil {
		t.Fatalf("create Host member cell: %v", err)
	}

	if _, err := cell.currentValue(); err != nil {
		t.Fatalf("read Host member before Close: %v", err)
	}
	if err := cell.assignValue(runtime.Long(8), ast.LetAssignment); err != nil {
		t.Fatalf("write Host member before Close: %v", err)
	}
	if _, _, err := cell.currentDispatchSnapshot(); err != nil {
		t.Fatalf("read Host member snapshot before Close: %v", err)
	}
	if host.reads != 1 || host.writes != 1 || host.snapshots != 1 {
		t.Fatalf("callbacks before Close: reads=%d writes=%d snapshots=%d", host.reads, host.writes, host.snapshots)
	}

	if err := context.Close(); err != nil {
		t.Fatalf("Close context: %v", err)
	}
	if _, err := cell.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale Host member read = %v, want ErrEvaluationContextClosed", err)
	}
	if err := cell.assignValue(runtime.Long(9), ast.LetAssignment); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale Host member write = %v, want ErrEvaluationContextClosed", err)
	}
	if _, _, err := cell.currentDispatchSnapshot(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale Host member snapshot = %v, want ErrEvaluationContextClosed", err)
	}
	if host.reads != 1 || host.writes != 1 || host.snapshots != 1 {
		t.Fatalf("stale Host member invoked callbacks after Close: reads=%d writes=%d snapshots=%d", host.reads, host.writes, host.snapshots)
	}
}


type lifecycleGuardArgumentReference struct {
	reads  int
	writes int
}

func (reference *lifecycleGuardArgumentReference) Read() (runtime.Variant, error) {
	reference.reads++
	return runtime.Long(17), nil
}

func (reference *lifecycleGuardArgumentReference) Write(runtime.Variant) error {
	reference.writes++
	return nil
}

func TestClassMemberCellRejectsCallbacksAfterContextClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	instance := &classInstance{context: context}
	cell := instance.memberCell("Value")
	if err := context.Close(); err != nil {
		t.Fatalf("Close context: %v", err)
	}
	if _, err := cell.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale class member read = %v, want ErrEvaluationContextClosed", err)
	}
	if err := cell.assignValue(runtime.Long(1), ast.LetAssignment); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale class member write = %v, want ErrEvaluationContextClosed", err)
	}
}

func TestClassHostByRefArgumentRejectsCallbacksAfterContextClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	instance := &classInstance{context: context}
	reference := &lifecycleGuardArgumentReference{}
	argument, err := instance.hostMemberArgumentWithReference(
		&ast.Parameter{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByRef},
		runtime.Long(0),
		reference,
	)
	if err != nil {
		t.Fatalf("bind Host ByRef argument: %v", err)
	}
	if reference.reads != 1 || reference.writes != 0 {
		t.Fatalf("initial Host reference calls: reads=%d writes=%d, want 1/0", reference.reads, reference.writes)
	}
	if err := context.Close(); err != nil {
		t.Fatalf("Close context: %v", err)
	}
	if _, err := argument.cell.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale Host ByRef read = %v, want ErrEvaluationContextClosed", err)
	}
	if err := argument.cell.assignValue(runtime.Long(18), ast.LetAssignment); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale Host ByRef write = %v, want ErrEvaluationContextClosed", err)
	}
	if reference.reads != 1 || reference.writes != 0 {
		t.Fatalf("stale Host ByRef invoked caller callbacks after Close: reads=%d writes=%d", reference.reads, reference.writes)
	}
}


func TestLazyAsNewCellRejectsCallbacksAfterContextClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	if err := context.declareAsNew(context.Variables, &ast.VariableDeclarator{
		Name: "Item",
		Type: &ast.TypeReference{Name: "LifecycleGuardClass"},
	}); err != nil {
		t.Fatalf("declare As New cell: %v", err)
	}
	cell, err := context.Variables.findVariable("Item")
	if err != nil {
		t.Fatalf("find As New cell: %v", err)
	}
	if err := context.Close(); err != nil {
		t.Fatalf("Close context: %v", err)
	}
	if _, err := cell.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale As New read = %v, want ErrEvaluationContextClosed", err)
	}
	if err := cell.assignValue(runtime.Nothing(), ast.SetAssignment); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale As New write = %v, want ErrEvaluationContextClosed", err)
	}
}


func TestStagedAliasSnapshotRejectsPublicationAfterContextClose(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	cell := context.attachProxyRevision(&variable{name: "alias", value: runtime.Long(1)})
	beforeRevision := cell.revisionCounter().Load()
	if err := context.Close(); err != nil {
		t.Fatalf("Close context: %v", err)
	}
	if err := cell.publishStagedAliasSnapshot(runtime.Long(2), true); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale staged alias publication = %v, want ErrEvaluationContextClosed", err)
	}
	if _, err := cell.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("stale alias read = %v, want ErrEvaluationContextClosed", err)
	}
	if got := cell.revisionCounter().Load(); got != beforeRevision {
		t.Fatalf("stale publication advanced revision to %d, want %d", got, beforeRevision)
	}
	if got, err := cell.value.Int64(); err != nil || got != 1 {
		t.Fatalf("stale publication changed stored snapshot to %d (err %v), want 1", got, err)
	}
}


func TestExternalProxyRemainsSealedBetweenFailedCloseAttempts(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	host := &lifecycleGuardHostMember{}
	proxy, err := hostMemberCell(context, host, "Value")
	if err != nil {
		t.Fatalf("create Host member cell: %v", err)
	}
	cleanupErr := errors.New("injected Host cleanup failure")
	attempts := 0
	context.retainPendingHostLeaseCleanup(func() error {
		attempts++
		if attempts == 1 {
			return cleanupErr
		}
		return nil
	})

	if err := context.Close(); !errors.Is(err, ErrHostCleanupPending) || !errors.Is(err, cleanupErr) {
		t.Fatalf("first Close error = %v, want retained Host cleanup failure", err)
	}
	if !context.closing || context.closed {
		t.Fatalf("context lifecycle after failed Close: closing=%t closed=%t, want true/false", context.closing, context.closed)
	}
	if _, err := proxy.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("proxy read between Close attempts = %v, want ErrEvaluationContextClosed", err)
	}
	if err := proxy.assignValue(runtime.Long(2), ast.LetAssignment); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("proxy write between Close attempts = %v, want ErrEvaluationContextClosed", err)
	}
	if host.reads != 0 || host.writes != 0 {
		t.Fatalf("sealed proxy invoked Host callbacks: reads=%d writes=%d", host.reads, host.writes)
	}

	if err := context.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("Host cleanup attempts = %d, want 2", attempts)
	}
	if _, err := proxy.currentValue(); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("proxy read after successful retry = %v, want ErrEvaluationContextClosed", err)
	}
	if host.reads != 0 || host.writes != 0 {
		t.Fatalf("stale proxy invoked Host callbacks after retry: reads=%d writes=%d", host.reads, host.writes)
	}
}


func TestPublishStagedAliasGroupAdvancesEachRevisionExactlyOnce(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	writer := context.attachProxyRevision(&variable{name: "writer", value: runtime.Long(1)})
	alias := context.attachProxyRevision(&variable{name: "alias", value: runtime.Long(1)})
	writerBefore := writer.revisionCounter().Load()
	aliasBefore := alias.revisionCounter().Load()
	writer.writeValue = func(value runtime.Variant, _ ast.AssignmentKind) error {
		return publishStagedAliasGroup([]*variable{writer, alias}, writer, value)
	}

	// Exercise the real assignment path: assignValue advances the writer
	// revision before the Host-style write callback publishes sibling aliases.
	if err := writer.assignValue(runtime.Long(9), ast.LetAssignment); err != nil {
		t.Fatalf("assign through Host-style alias callback: %v", err)
	}

	if got := writer.revisionCounter().Load(); got != writerBefore+1 {
		t.Fatalf("writer revision = %d, want exactly one increment to %d", got, writerBefore+1)
	}
	if got := alias.revisionCounter().Load(); got != aliasBefore+1 {
		t.Fatalf("alias revision = %d, want exactly one increment to %d", got, aliasBefore+1)
	}
	for name, cell := range map[string]*variable{"writer": writer, "alias": alias} {
		got, err := cell.value.Int64()
		if err != nil || got != 9 {
			t.Fatalf("%s snapshot = %d (err %v), want 9", name, got, err)
		}
	}

	writerRevision := writer.revisionCounter().Load()
	aliasRevision := alias.revisionCounter().Load()
	if err := context.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
	if err := publishStagedAliasGroup([]*variable{writer, alias}, writer, runtime.Long(11)); !errors.Is(err, ErrEvaluationContextClosed) {
		t.Fatalf("publish after Context.Close() = %v, want ErrEvaluationContextClosed", err)
	}
	if got := writer.revisionCounter().Load(); got != writerRevision {
		t.Fatalf("closed-context publication advanced writer revision to %d, want %d", got, writerRevision)
	}
	if got := alias.revisionCounter().Load(); got != aliasRevision {
		t.Fatalf("closed-context publication advanced alias revision to %d, want %d", got, aliasRevision)
	}
	for name, cell := range map[string]*variable{"writer": writer, "alias": alias} {
		got, err := cell.value.Int64()
		if err != nil || got != 9 {
			t.Fatalf("closed-context publication changed %s snapshot to %d (err %v), want 9", name, got, err)
		}
	}
}


func TestContextCloseRejectsActiveExternalDispatchRevisionCallback(t *testing.T) {
	context := NewEvaluationContext(semantic.ModuleOptions{})
	entered := make(chan struct{})
	release := make(chan struct{})
	proxy := &variable{
		name:         "external-revision",
		proxyContext: context,
		externalDispatchRevision: func() (uint64, error) {
			close(entered)
			<-release
			return 11, nil
		},
	}

	revisionDone := make(chan error, 1)
	go func() {
		revision, err := proxy.currentDispatchRevision()
		if err == nil && revision != 11 {
			revisionDone <- errors.New("external revision callback returned an unexpected value")
			return
		}
		revisionDone <- err
	}()
	<-entered

	if err := context.Close(); !errors.Is(err, ErrEvaluationContextCloseReentrant) {
		t.Fatalf("Close during external revision callback = %v, want ErrEvaluationContextCloseReentrant", err)
	}
	if context.closingState.Load() {
		t.Fatal("Context sealed itself while external revision callback was active")
	}

	close(release)
	if err := <-revisionDone; err != nil {
		t.Fatalf("external revision callback: %v", err)
	}
	if err := context.Close(); err != nil {
		t.Fatalf("Close after revision callback completed: %v", err)
	}
	if !context.closedState.Load() {
		t.Fatal("Context did not finish Close after revision callback released its lease")
	}
}
