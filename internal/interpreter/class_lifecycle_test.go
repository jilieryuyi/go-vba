package interpreter

import (
	"errors"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/runtime"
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
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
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

func TestClassTerminateInvalidSignatureRejectedAtRegistration(t *testing.T) {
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
		},
	}
	if err := ctx.RegisterClassModule(classModule); err == nil {
		t.Fatal("RegisterClassModule accepted a parameterized Class_Terminate")
	}
	if _, exists := ctx.classes["invalidterminator"]; exists {
		t.Fatal("invalid lifecycle declaration mutated the class registry")
	}
}


func TestClassConstructionFailureRestoresEvaluationContext(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	originalVariables := ctx.Variables
	originalOptions := ctx.Options
	classModule := &ast.Module{
		Name: "InvalidArrayBounds",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{
				Variables: []*ast.VariableDeclarator{{
					Name: "items",
					Type: &ast.TypeReference{Name: "Long"},
					IsArray: true,
					Dimensions: []*ast.ArrayBound{{
						Lower: parseExpressionForContext("0"),
						Upper: parseExpressionForContext("missingUpperBound"),
					}},
				}},
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("missingVariable = 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New InvalidArrayBounds")); err == nil {
		t.Fatal("expected construction to fail while evaluating class field bounds")
	}
	if ctx.Variables != originalVariables {
		t.Fatal("failed class construction did not restore the caller variable environment")
	}
	if ctx.Options != originalOptions {
		t.Fatal("failed class construction did not restore the caller module options")
	}
}


func TestClassInvocationRestoresCallerContextAfterProcedureError(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	classModule := &ast.Module{
		Name: "InvocationContextProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Fail",
				Body: parseStatementsForContext("missingVariable = 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil { t.Fatal(err) }
	value, err := ctx.Evaluate(parseExpressionForContext("New InvocationContextProbe"))
	if err != nil { t.Fatal(err) }
	object, err := value.Object()
	if err != nil { t.Fatal(err) }
	instance := object.(*classInstance)
	procedure := instance.findProcedure("Fail", ast.SubProcedure)
	if procedure == nil { t.Fatal("Fail procedure not registered") }

	callerVariables := NewEnvironment()
	if err := callerVariables.Declare("callerValue", runtime.Integer(9), false); err != nil { t.Fatal(err) }
	callerProcedure := &ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "CallerSentinel"}
	ctx.Variables = callerVariables
	ctx.procedures = map[string]*ast.ProcedureDeclaration{"callerSentinel": callerProcedure}
	ctx.Options = semantic.ModuleOptions{}
	ctx.currentObject = runtime.StringValue("caller-object")
	ctx.currentModule = nil

	if _, err := instance.invoke(procedure, nil); err == nil {
		t.Fatal("expected class procedure to fail")
	}
	if ctx.Variables != callerVariables {
		t.Fatal("class invocation did not restore caller variable environment")
	}
	if ctx.procedures["callersentinel"] != callerProcedure {
		t.Fatal("class invocation did not restore caller procedure registry")
	}
	if ctx.currentObject.Kind() != runtime.StringKind {
		t.Fatalf("currentObject kind after failed invocation = %v, want String", ctx.currentObject.Kind())
	}
	if text, _ := ctx.currentObject.StringValue(); text != "caller-object" {
		t.Fatalf("currentObject after failed invocation = %q, want caller-object", text)
	}
	if ctx.Options.Explicit {
		t.Fatal("class invocation did not restore caller module options")
	}
	if ctx.currentModule != nil {
		t.Fatal("class invocation did not restore caller module")
	}
}
