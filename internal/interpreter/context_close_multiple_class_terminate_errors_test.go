package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestEvaluationContextCloseAggregatesMultipleClassTerminatePanicsBeforeStaticTeardown(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	causeA := errors.New("Class_Terminate A panic")
	causeB := errors.New("Class_Terminate B panic")
	var callsA, callsB, callsGood int

	for _, item := range []struct {
		name string
		cause error
		calls *int
	}{
		{name: "PanicClassA", cause: causeA, calls: &callsA},
		{name: "PanicClassB", cause: causeB, calls: &callsB},
	} {
		cause, calls := item.cause, item.calls
		if err := ctx.RegisterBuiltinFunction("Terminate"+item.name, func([]runtime.Variant) (runtime.Variant, error) {
			*calls++
			panic(cause)
		}); err != nil {
			t.Fatalf("register %s: %v", item.name, err)
		}
	}
	if err := ctx.RegisterBuiltinFunction("TerminateGoodClass", func([]runtime.Variant) (runtime.Variant, error) {
		callsGood++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register successful terminator: %v", err)
	}

	for _, item := range []struct{name, body string}{
		{name: "PanicClassA", body: "TerminatePanicClassA()"},
		{name: "PanicClassB", body: "TerminatePanicClassB()"},
		{name: "GoodClass", body: "TerminateGoodClass()"},
	} {
		if err := ctx.RegisterClassModule(&ast.Module{
			Name: item.name,
			Kind: ast.ClassModule,
			Declarations: []ast.Declaration{
				&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext(item.body)},
			},
		}); err != nil {
			t.Fatalf("register class %s: %v", item.name, err)
		}
	}

	instances := make(map[string]*classInstance)
	for _, name := range []string{"PanicClassA", "PanicClassB", "GoodClass"} {
		value, err := ctx.Evaluate(parseExpressionForContext("New "+name))
		if err != nil {
			t.Fatalf("construct %s: %v", name, err)
		}
		object, err := value.Object()
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		instances[name] = object.(*classInstance)
	}

	moduleVariables := NewChildEnvironment(ctx.rootVariables)
	staticEnvironment := NewChildEnvironment(moduleVariables)
	module := &moduleRuntime{
		module:       &ast.Module{Name: "TerminateErrorDependency"},
		variables:    moduleVariables,
		staticLocals: map[string]*Environment{"held": staticEnvironment},
	}
	ctx.modules["terminateerrordependency"] = module

	firstErr := ctx.Close()
	if !errors.Is(firstErr, causeA) || !errors.Is(firstErr, causeB) {
		t.Fatalf("first Close error = %v, want both panic causes preserved", firstErr)
	}
	if instances["GoodClass"].isDisposed() == false || !instances["PanicClassA"].terminationDone || !instances["PanicClassB"].terminationDone {
		t.Fatalf("class states after first Close: good disposed=%v A terminationDone=%v B terminationDone=%v",
			instances["GoodClass"].isDisposed(), instances["PanicClassA"].terminationDone, instances["PanicClassB"].terminationDone)
	}
	if callsA != 1 || callsB != 1 || callsGood != 1 {
		t.Fatalf("Class_Terminate calls after first Close: A=%d B=%d good=%d, want 1/1/1", callsA, callsB, callsGood)
	}
	if staticEnvironment.closed || moduleVariables.closed || ctx.closed {
		t.Fatalf("dependent environments closed despite Class_Terminate failures: Static=%v module=%v context=%v",
			staticEnvironment.closed, moduleVariables.closed, ctx.closed)
	}
	if len(ctx.classInstances) != 2 {
		t.Fatalf("retained Class registry size = %d, want 2 failed instances", len(ctx.classInstances))
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after Class_Terminate panics: %v", err)
	}
	if !instances["PanicClassA"].isDisposed() || !instances["PanicClassB"].isDisposed() || !instances["GoodClass"].isDisposed() {
		t.Fatal("not all Class instances were disposed after retry")
	}
	if callsA != 1 || callsB != 1 || callsGood != 1 {
		t.Fatalf("Class_Terminate replayed on retry: A=%d B=%d good=%d", callsA, callsB, callsGood)
	}
	if !staticEnvironment.closed || !moduleVariables.closed || !ctx.closed {
		t.Fatalf("final teardown incomplete: Static=%v module=%v context=%v",
			staticEnvironment.closed, moduleVariables.closed, ctx.closed)
	}
}
