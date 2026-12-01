package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
)

func TestClassInitializeAndTerminateLifecycle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "LifecycleProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mState", Type: &ast.TypeReference{Name: "Long"}}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Initialize",
				Body: parseStatementsForContext("mState = 1"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.SubProcedure,
				Name:       "Class_Terminate",
				Body: parseStatementsForContext("mState = 2\nMe.State = 3"),
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "State",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("State = mState"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.PropertyLetProcedure,
				Name: "State",
				Parameters: []*ast.Parameter{
					{Name: "value", Type: &ast.TypeReference{Name: "Long"}, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mState = value"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New LifecycleProbe"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	initial, err := instance.fields.Get("mState")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := initial.Int64(); number != 1 {
		t.Fatalf("Class_Initialize state = %v, want 1", initial)
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatal(err)
	}
	terminated, err := instance.fields.Get("mState")
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := terminated.Int64(); number != 3 {
		t.Fatalf("Class_Terminate state after Me.State write = %v, want 3", terminated)
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("second release must be idempotent: %v", err)
	}
	if _, err := instance.ReadMember("State"); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("member access after release error = %v, want ErrObjectDisposed", err)
	}
}

func TestClassInitializeFailureDoesNotReturnInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name:         "BrokenLifecycle",
		Kind:         ast.ClassModule,
		Declarations: []ast.Declaration{},
	}
	classModule.Declarations = append(classModule.Declarations,
		&ast.ProcedureDeclaration{
			Kind: ast.SubProcedure,
			Name: "Class_Initialize",
			Body: parseStatementsForContext("missingVariable = 1"),
		},
	)
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New BrokenLifecycle")); err == nil {
		t.Fatal("expected Class_Initialize failure")
	}
}

func TestClassTerminateInvalidSignatureStillDisposesInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "InvalidTerminator",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind:       ast.SubProcedure,
				Name:       "Class_Terminate",
				Parameters: []*ast.Parameter{{Name: "unexpected", Passing: ast.ByVal}},
			},
			&ast.ProcedureDeclaration{
				Kind:       ast.PropertyGetProcedure,
				Name:       "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body:       parseStatementsForContext("Value = 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New InvalidTerminator"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.ReleaseObject(value); !errors.Is(err, ErrUnsupportedArgument) {
		t.Fatalf("first release error = %v, want ErrUnsupportedArgument", err)
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("second release should be idempotent after cleanup: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance := object.(*classInstance)
	if !instance.disposed {
		t.Fatal("instance must be marked disposed even when terminator signature is invalid")
	}
	if _, err := instance.ReadMember("Value"); !errors.Is(err, ErrObjectDisposed) {
		t.Fatalf("member access after failed release = %v, want ErrObjectDisposed", err)
	}
}
