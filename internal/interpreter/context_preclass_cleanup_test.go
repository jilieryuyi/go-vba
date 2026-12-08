package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func newPreClassCleanupProbe(t *testing.T) (*EvaluationContext, *classInstance, *int) {
	t.Helper()

	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	terminationCalls := 0
	if err := ctx.RegisterBuiltinFunction("MarkPreClassCleanupTermination", func([]runtime.Variant) (runtime.Variant, error) {
		terminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "PreClassCleanupProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkPreClassCleanupTermination()"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New PreClassCleanupProbe"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object has type %T, want *classInstance", object)
	}
	return ctx, instance, &terminationCalls
}

func TestEvaluationContextPreClassCleanupQueuesGateClassTermination(t *testing.T) {
	transient := errors.New("transient Host cleanup failure")
	tests := []struct {
		name     string
		register func(*EvaluationContext, func() error) error
	}{
		{
			name: "ByRef lease",
			register: func(ctx *EvaluationContext, cleanup func() error) error {
				ctx.retainPendingHostLeaseCleanup(cleanup)
				return nil
			},
		},
		{
			name: "enumerator",
			register: func(ctx *EvaluationContext, cleanup func() error) error {
				ctx.retainPendingEnumeratorCleanup(cleanup)
				return nil
			},
		},
		{
			name: "rejected transaction",
			register: func(ctx *EvaluationContext, cleanup func() error) error {
				return ctx.RetainHostArgumentTransactionCleanup(cleanup)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, instance, terminationCalls := newPreClassCleanupProbe(t)
			attempts := 0
			if err := test.register(ctx, func() error {
				attempts++
				if attempts == 1 {
					return transient
				}
				return nil
			}); err != nil {
				t.Fatalf("register cleanup: %v", err)
			}

			err := ctx.Close()
			if !errors.Is(err, transient) {
				t.Fatalf("first Close error = %v, want transient cleanup error", err)
			}
			if !errors.Is(err, ErrHostCleanupPending) {
				t.Fatalf("first Close error = %v, want ErrHostCleanupPending", err)
			}
			if errors.Is(err, ErrClassInstanceCleanupPending) {
				t.Fatalf("Host cleanup failure was misclassified as class instance cleanup: %v", err)
			}
			if *terminationCalls != 0 {
				t.Fatalf("Class_Terminate ran %d times before Host cleanup succeeded", *terminationCalls)
			}
			if instance.disposed || instance.fields == nil {
				t.Fatal("class instance was disposed before Host cleanup succeeded")
			}
			if ctx.closed || len(ctx.classInstances) != 1 {
				t.Fatal("context discarded the class instance while Host cleanup remained pending")
			}

			if err := ctx.Close(); err != nil {
				t.Fatalf("retry Close: %v", err)
			}
			if attempts != 2 || *terminationCalls != 1 {
				t.Fatalf("retry attempts=%d Class_Terminate calls=%d, want 2 and 1", attempts, *terminationCalls)
			}
			if !instance.disposed || !ctx.closed || len(ctx.classInstances) != 0 {
				t.Fatal("successful retry did not finish class and context teardown")
			}
		})
	}
}
