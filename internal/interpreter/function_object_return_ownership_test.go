package interpreter

import (
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

// A ByVal object parameter, the Function result cell, and the returned Variant
// each own independent Automation references. Closing the procedure frame must
// release only its parameter/result references, not the value handed to caller.
func TestFunctionObjectReturnTransfersIndependentOwnershipBeforeFrameClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	module := &ast.Module{
		Name: "ObjectReturnOwnershipProbe",
		Kind: ast.StandardModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.FunctionProcedure,
				Name: "EchoObject",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: objectType, Passing: ast.ByVal},
				},
				ReturnType: objectType,
				Body: parseStatementsForContext("Set EchoObject = value"),
			},
		},
	}
	if err := ctx.RegisterModule(module); err != nil {
		t.Fatalf("register module: %v", err)
	}

	state := &environmentOwnedObjectState{}
	source := runtime.ObjectValue(&environmentOwnedObject{state: state})
	if err := ctx.DeclareVariable("sourceObject", source); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	if state.clones != 1 {
		t.Fatalf("source variable AddRef count = %d, want 1", state.clones)
	}

	returned, err := ctx.Evaluate(parseExpressionForContext("EchoObject(sourceObject)"))
	if err != nil {
		t.Fatalf("invoke object-returning Function: %v", err)
	}
	if returned.Kind() != runtime.ObjectKind {
		t.Fatalf("Function result kind = %s, want Object", returned.Kind())
	}
	// source variable + ByVal parameter + Function result cell + returned value
	if state.clones != 4 {
		t.Fatalf("AddRef count after return = %d, want 4", state.clones)
	}
	// The procedure frame has already closed both its ByVal parameter and
	// Function result cell. The caller's returned reference remains alive.
	if state.releases != 2 {
		t.Fatalf("procedure-frame Release count = %d, want 2", state.releases)
	}
	object, err := returned.Object()
	if err != nil {
		t.Fatalf("read returned object: %v", err)
	}
	if _, ok := object.(*environmentOwnedObject); !ok {
		t.Fatalf("returned object type = %T, want *environmentOwnedObject", object)
	}

	if err := runtime.CloseOwnedObjectReferences(returned); err != nil {
		t.Fatalf("release caller-owned return value: %v", err)
	}
	if state.releases != 3 {
		t.Fatalf("Release count after caller releases result = %d, want 3", state.releases)
	}
	if _, err := ctx.Variables.Get("sourceObject"); err != nil {
		t.Fatalf("source variable was invalidated by Function frame cleanup: %v", err)
	}
	if err := ctx.Variables.Close(); err != nil {
		t.Fatalf("close caller environment: %v", err)
	}
	if state.releases != 4 {
		t.Fatalf("final Release count = %d, want 4", state.releases)
	}
}
