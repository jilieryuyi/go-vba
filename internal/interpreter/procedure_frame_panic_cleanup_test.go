package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestProcedureFrameReleasesByValObjectWhenBuiltinPanics(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterBuiltinFunction("PanicNow", func([]runtime.Variant) (runtime.Variant, error) {
		panic("simulated host panic")
	}); err != nil {
		t.Fatalf("register panic function: %v", err)
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "ProcedurePanicCleanup",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "InvokePanic",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: objectType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("PanicNow()"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	state := &environmentOwnedObjectState{}
	if err := ctx.DeclareVariable("sourceObject", runtime.ObjectValue(&environmentOwnedObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	if state.clones != 1 {
		t.Fatalf("source object AddRef count = %d, want 1", state.clones)
	}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_, _ = ctx.Evaluate(parseExpressionForContext("InvokePanic(sourceObject)"))
	}()
	if recovered != "simulated host panic" {
		t.Fatalf("recovered panic = %#v, want original host panic", recovered)
	}

	// The source slot and ByVal activation parameter each acquired one
	// independent reference. Panic unwinding must close the activation while
	// preserving the original panic value and the caller's reference.
	if state.clones != 2 {
		t.Fatalf("AddRef count after panic = %d, want 2", state.clones)
	}
	if state.releases != 1 {
		t.Fatalf("Release count after panic = %d, want activation parameter released once", state.releases)
	}
	if ctx.callDepth != 0 || ctx.executeDepth != 0 || len(ctx.callStack) != 0 {
		t.Fatalf("interpreter frame state leaked after panic: callDepth=%d executeDepth=%d callStack=%d",
			ctx.callDepth, ctx.executeDepth, len(ctx.callStack))
	}
	if ctx.Variables != ctx.rootVariables {
		t.Fatal("caller variable environment was not restored after panic")
	}
	if _, err := ctx.Variables.Get("sourceObject"); err != nil {
		t.Fatalf("caller object was invalidated by callee cleanup: %v", err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	if state.releases != 2 {
		t.Fatalf("final Release count = %d, want 2", state.releases)
	}
}
