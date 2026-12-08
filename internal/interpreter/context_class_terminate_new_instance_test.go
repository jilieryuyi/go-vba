package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A lifecycle callback runs with teardownDepth > 0 so it can finish its
// existing VBA work. If that work constructs another instance, the original
// Close snapshot cannot include it; Close must retain the context for retry.
func TestEvaluationContextCloseRetainsInstanceCreatedByClassTerminate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var spawned runtime.Variant
	var spawnedTerminationCalls int
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "SpawnedDuringTeardown",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkSpawnedTermination()")},
		},
	}); err != nil {
		t.Fatalf("register spawned class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkSpawnedTermination", func([]runtime.Variant) (runtime.Variant, error) {
		spawnedTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("SpawnDuringTermination", func([]runtime.Variant) (runtime.Variant, error) {
		value, err := ctx.Evaluate(parseExpressionForContext("New SpawnedDuringTeardown"))
		if err != nil {
			return runtime.Empty(), err
		}
		spawned = value
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register spawn callback: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "SpawnerDuringTeardown",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("SpawnDuringTermination()")},
		},
	}); err != nil {
		t.Fatalf("register spawner class: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New SpawnerDuringTeardown")); err != nil {
		t.Fatalf("construct spawner: %v", err)
	}

	firstErr := ctx.Close()
	if firstErr == nil {
		t.Fatal("first Close succeeded despite a class instance created after teardown snapshot")
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context state after first Close: closed=%v closing=%v, want retryable", ctx.closed, ctx.closing)
	}
	if _, err := spawned.Object(); err != nil {
		t.Fatalf("spawned object was not captured: %v", err)
	}
	if spawnedTerminationCalls != 0 {
		t.Fatalf("spawned Class_Terminate ran during first Close = %d, want 0", spawnedTerminationCalls)
	}
	if len(ctx.classInstances) != 1 {
		t.Fatalf("retained instance registry size = %d, want 1", len(ctx.classInstances))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !ctx.closed || ctx.closing {
		t.Fatalf("context state after retry: closed=%v closing=%v", ctx.closed, ctx.closing)
	}
	if spawnedTerminationCalls != 1 {
		t.Fatalf("spawned Class_Terminate calls = %d, want 1", spawnedTerminationCalls)
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("class instance registry after retry = %d, want 0", len(ctx.classInstances))
	}
}

// Each retry can execute another generation of Class_Terminate code. Close
// must take a fresh registry snapshot on every attempt rather than assuming
// that one retry is sufficient to drain recursively created instances.
func TestEvaluationContextCloseDrainsRecursiveClassTerminateGenerations(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var terminationCalls int
	var spawnCalls int

	if err := ctx.RegisterBuiltinFunction("SpawnNextTeardownGeneration", func([]runtime.Variant) (runtime.Variant, error) {
		spawnCalls++
		if spawnCalls <= 2 {
			_, err := ctx.Evaluate(parseExpressionForContext("New RecursiveTeardownGeneration"))
			if err != nil {
				return runtime.Empty(), err
			}
		}
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register generation spawner: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkRecursiveTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "RecursiveTeardownGeneration",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkRecursiveTermination()\nSpawnNextTeardownGeneration()"),
			},
		},
	}); err != nil {
		t.Fatalf("register recursive class: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New RecursiveTeardownGeneration")); err != nil {
		t.Fatalf("construct initial generation: %v", err)
	}

	for attempt := 1; attempt <= 3; attempt++ {
		err := ctx.Close()
		if attempt < 3 {
			if err == nil {
				t.Fatalf("Close attempt %d succeeded before recursively spawned instances were terminated", attempt)
			}
			if ctx.closed || !ctx.closing {
				t.Fatalf("Close attempt %d state: closed=%v closing=%v", attempt, ctx.closed, ctx.closing)
			}
			if want := 1; len(ctx.classInstances) != want {
				t.Fatalf("Close attempt %d retained instances = %d, want %d", attempt, len(ctx.classInstances), want)
			}
			if terminationCalls != attempt {
				t.Fatalf("termination calls after attempt %d = %d, want %d", attempt, terminationCalls, attempt)
			}
			continue
		}
		if err != nil {
			t.Fatalf("final Close attempt: %v", err)
		}
	}
	if terminationCalls != 3 || spawnCalls != 3 {
		t.Fatalf("termination/spawn calls = %d/%d, want 3/3", terminationCalls, spawnCalls)
	}
	if len(ctx.classInstances) != 0 || !ctx.closed || ctx.closing {
		t.Fatalf("final context state: instances=%d closed=%v closing=%v",
			len(ctx.classInstances), ctx.closed, ctx.closing)
	}
}

// A terminator can create a new instance and then fail. The new instance is
// outside the current teardown snapshot and must survive alongside the
// original error; the next Close must finish it without rerunning the failed
// instance's Class_Terminate callback.
func TestEvaluationContextCloseRetainsInstanceCreatedBeforeClassTerminateError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminateCause := errors.New("terminator failed after constructing child")
	var terminationCalls int
	var spawnCalls int

	if err := ctx.RegisterBuiltinFunction("SpawnChildThenFailTermination", func([]runtime.Variant) (runtime.Variant, error) {
		spawnCalls++
		if spawnCalls == 1 {
			if _, err := ctx.Evaluate(parseExpressionForContext("New ChildCreatedBeforeTerminateError")); err != nil {
				return runtime.Empty(), err
			}
			return runtime.Empty(), terminateCause
		}
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register spawn-and-fail callback: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkTerminateErrorGeneration", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ChildCreatedBeforeTerminateError",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkTerminateErrorGeneration()"),
			},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "SpawnerBeforeTerminateError",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("SpawnChildThenFailTermination()"),
			},
		},
	}); err != nil {
		t.Fatalf("register spawner class: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New SpawnerBeforeTerminateError")); err != nil {
		t.Fatalf("construct spawner: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, terminateCause) {
		t.Fatalf("first Close error = %v, want original terminator error", firstErr)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context state after failed terminator: closed=%v closing=%v, want retryable", ctx.closed, ctx.closing)
	}
	if len(ctx.classInstances) != 2 {
		t.Fatalf("retained class instances after failed terminator = %d, want original instance and spawned child", len(ctx.classInstances))
	}
	seenClasses := map[string]int{}
	for _, instance := range ctx.classInstances {
		seenClasses[instance.className()]++
	}
	if seenClasses["SpawnerBeforeTerminateError"] != 1 || seenClasses["ChildCreatedBeforeTerminateError"] != 1 {
		t.Fatalf("retained instance classes = %v, want one spawner and one child", seenClasses)
	}
	if terminationCalls != 0 {
		t.Fatalf("child Class_Terminate ran during the original snapshot = %d, want 0", terminationCalls)
	}
	if spawnCalls != 1 {
		t.Fatalf("spawn callback calls after first Close = %d, want 1", spawnCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !ctx.closed || ctx.closing || len(ctx.classInstances) != 0 {
		t.Fatalf("context state after retry: closed=%v closing=%v instances=%d",
			ctx.closed, ctx.closing, len(ctx.classInstances))
	}
	if terminationCalls != 1 || spawnCalls != 1 {
		t.Fatalf("termination/spawn calls after retry = %d/%d, want 1/1", terminationCalls, spawnCalls)
	}
}

// Panic is a distinct callback failure mode from an ordinary returned error.
// If Class_Terminate constructs an owned child before panicking, teardown must
// preserve both instances and the original panic payload for a later retry.
func TestEvaluationContextCloseRetainsInstanceCreatedBeforeClassTerminatePanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	panicCause := errors.New("terminator panicked after constructing child")
	var childTerminationCalls int
	var spawnCalls int

	if err := ctx.RegisterBuiltinFunction("SpawnChildThenPanicTermination", func([]runtime.Variant) (runtime.Variant, error) {
		spawnCalls++
		if _, err := ctx.Evaluate(parseExpressionForContext("New ChildCreatedBeforeTerminatePanic")); err != nil {
			return runtime.Empty(), err
		}
		panic(panicCause)
	}); err != nil {
		t.Fatalf("register spawn-and-panic callback: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkTerminatePanicChild", func([]runtime.Variant) (runtime.Variant, error) {
		childTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register child termination marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ChildCreatedBeforeTerminatePanic",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkTerminatePanicChild()"),
			},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "SpawnerBeforeTerminatePanic",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("SpawnChildThenPanicTermination()"),
			},
		},
	}); err != nil {
		t.Fatalf("register spawner class: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New SpawnerBeforeTerminatePanic")); err != nil {
		t.Fatalf("construct spawner: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, panicCause) {
		t.Fatalf("first Close error = %v, want wrapped original panic payload", firstErr)
	}
	if ctx.closed || !ctx.closing {
		t.Fatalf("context state after panic: closed=%v closing=%v, want retryable", ctx.closed, ctx.closing)
	}
	if len(ctx.classInstances) != 2 {
		t.Fatalf("retained instances after panic = %d, want original and child", len(ctx.classInstances))
	}
	seenClasses := map[string]int{}
	for _, instance := range ctx.classInstances {
		seenClasses[instance.className()]++
	}
	if seenClasses["SpawnerBeforeTerminatePanic"] != 1 || seenClasses["ChildCreatedBeforeTerminatePanic"] != 1 {
		t.Fatalf("retained instance classes = %v, want one spawner and one child", seenClasses)
	}
	if childTerminationCalls != 0 || spawnCalls != 1 {
		t.Fatalf("callbacks after first Close: child termination=%d spawn=%d, want 0/1",
			childTerminationCalls, spawnCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if !ctx.closed || ctx.closing || len(ctx.classInstances) != 0 {
		t.Fatalf("context state after retry: closed=%v closing=%v instances=%d",
			ctx.closed, ctx.closing, len(ctx.classInstances))
	}
	if childTerminationCalls != 1 || spawnCalls != 1 {
		t.Fatalf("callbacks after retry: child termination=%d spawn=%d, want 1/1",
			childTerminationCalls, spawnCalls)
	}
}

