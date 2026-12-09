package interpreter

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestConcurrentReleaseRunsClassTerminateExactlyOnce(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	entered := make(chan struct{})
	resume := make(chan struct{})
	var calls atomic.Int32

	if err := ctx.RegisterBuiltinFunction("BlockTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		if calls.Add(1) == 1 {
			close(entered)
			<-resume
		}
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ExactlyOnceTerminateProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("BlockTerminate()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New ExactlyOnceTerminateProbe"))
	if err != nil {
		t.Fatal(err)
	}

	firstResult := make(chan error, 1)
	go func() {
		firstResult <- ctx.ReleaseObject(value)
	}()

	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Class_Terminate did not enter its blocking callback")
	}

	secondErr := ctx.ReleaseObject(value)
	if !errors.Is(secondErr, ErrClassInstanceDisposalInProgress) {
		close(resume)
		t.Fatalf("concurrent ReleaseObject error = %v, want ErrClassInstanceDisposalInProgress", secondErr)
	}
	if got := calls.Load(); got != 1 {
		close(resume)
		t.Fatalf("Class_Terminate calls while first release is blocked = %d, want 1", got)
	}

	close(resume)
	select {
	case firstErr := <-firstResult:
		if firstErr != nil {
			t.Fatalf("first ReleaseObject failed: %v", firstErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first ReleaseObject did not finish after Class_Terminate resumed")
	}

	if got := calls.Load(); got != 1 {
		t.Fatalf("Class_Terminate calls after concurrent releases = %d, want exactly 1", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}
