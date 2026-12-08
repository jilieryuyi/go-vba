package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassTerminateHostCleanupHandoffKeepsContextRetryable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	cleanupFailure := errors.New("Host lease registered by Class_Terminate is still busy")
	terminationCalls := 0
	cleanupAttempts := 0

	if err := ctx.RegisterBuiltinFunction("RegisterDeferredTerminateCleanup", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		ctx.retainPendingHostLeaseCleanup(func() error {
			cleanupAttempts++
			if cleanupAttempts == 1 {
				return cleanupFailure
			}
			return nil
		})
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "TerminateCleanupHandoff",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("RegisterDeferredTerminateCleanup()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New TerminateCleanupHandoff")); err != nil {
		t.Fatalf("construct class instance: %v", err)
	}

	// Class_Terminate runs after the pre-class cleanup batches have been
	// drained. Any Host cleanup it transfers must therefore keep the context
	// alive for a later Close rather than being silently abandoned.
	firstErr := ctx.Close()
	if firstErr == nil {
		t.Fatal("first Close succeeded although Class_Terminate registered new Host cleanup")
	}
	if terminationCalls != 1 || cleanupAttempts != 0 {
		t.Fatalf("after first Close: terminate=%d cleanup=%d, want 1/0", terminationCalls, cleanupAttempts)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("after first Close: closed=%v closing=%v, want retryable teardown", ctx.closed, ctx.closing)
	}
	if len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("retained Host cleanup count = %d, want 1", len(ctx.pendingHostLeaseCleanup))
	}

	// The next Close must run the transferred cleanup before it can close the
	// dependent environments. A failed release remains queued for one more
	// retry, while Class_Terminate must not be replayed.
	secondErr := ctx.Close()
	if !errors.Is(secondErr, cleanupFailure) || !errors.Is(secondErr, ErrHostCleanupPending) {
		t.Fatalf("second Close error = %v, want Host cleanup failure and retryable-cleanup sentinel", secondErr)
	}
	if terminationCalls != 1 || cleanupAttempts != 1 {
		t.Fatalf("after second Close: terminate=%d cleanup=%d, want 1/1", terminationCalls, cleanupAttempts)
	}
	if ctx.closed || !ctx.closing || len(ctx.pendingHostLeaseCleanup) != 1 {
		t.Fatalf("after second Close: closed=%v closing=%v pending=%d", ctx.closed, ctx.closing, len(ctx.pendingHostLeaseCleanup))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("third Close should finish transferred Host cleanup: %v", err)
	}
	if terminationCalls != 1 || cleanupAttempts != 2 {
		t.Fatalf("final calls: terminate=%d cleanup=%d, want 1/2", terminationCalls, cleanupAttempts)
	}
	if !ctx.closed || ctx.closing || len(ctx.pendingHostLeaseCleanup) != 0 {
		t.Fatalf("final state: closed=%v closing=%v pending=%d", ctx.closed, ctx.closing, len(ctx.pendingHostLeaseCleanup))
	}
}

func TestClassTerminateCannotResetModuleStaticScopesDuringContextTeardown(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	staticEnvironment := NewEnvironment()
	module := &moduleRuntime{
		module: &ast.Module{Name: "Standard"},
		staticLocals: map[string]*Environment{"worker": staticEnvironment},
	}
	ctx.modules["standard"] = module

	var nestedResetErr error
	var terminationCalls int
	var registryEntriesDuringTerminate int
	if err := ctx.RegisterBuiltinFunction("AttemptStaticResetDuringTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		registryEntriesDuringTerminate = len(module.staticLocals)
		nestedResetErr = ctx.ResetModuleStaticLocals("Standard")
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "TerminateStaticResetProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("AttemptStaticResetDuringTerminate()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New TerminateStaticResetProbe")); err != nil {
		t.Fatalf("construct class instance: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Close should perform its own ordered Static reset after Class_Terminate: %v", err)
	}
	if terminationCalls != 1 {
		t.Fatalf("Class_Terminate callback calls = %d, want 1", terminationCalls)
	}
	if !errors.Is(nestedResetErr, ErrResetDuringExecution) {
		t.Fatalf("nested Static reset error = %v, want ErrResetDuringExecution", nestedResetErr)
	}
	if registryEntriesDuringTerminate != 1 {
		t.Fatalf("Static registry entries during Class_Terminate = %d, want 1", registryEntriesDuringTerminate)
	}
	if len(module.staticLocals) != 0 || !staticEnvironment.closed {
		t.Fatalf("context teardown did not reset Static storage after termination: entries=%d closed=%v",
			len(module.staticLocals), staticEnvironment.closed)
	}
	if !ctx.closed {
		t.Fatal("context did not finish teardown")
	}
}
