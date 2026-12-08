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
	if len(ctx.classInstances) != 0 {
		t.Fatalf("failed construction left %d fully-cleaned class instance(s) registered", len(ctx.classInstances))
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
	if ctx.Options.Explicit {
		t.Fatal("class invocation did not restore caller module options")
	}
	if ctx.currentModule != nil {
		t.Fatal("class invocation did not restore caller module")
	}
}


func TestSetNothingTerminatesSharedObjectOnlyAfterLastReference(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("terminationCount", runtime.Long(0)); err != nil {
		t.Fatalf("declare termination counter: %v", err)
	}
	classModule := &ast.Module{
		Name: "SharedLifetimeProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("terminationCount = terminationCount + 1"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.FunctionProcedure,
				Name: "Value",
				ReturnType: &ast.TypeReference{Name: "Long"},
				Body: parseStatementsForContext("Value = 42"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext(`
Dim first As SharedLifetimeProbe
Dim second As SharedLifetimeProbe
Set first = New SharedLifetimeProbe
Set second = first
`)); err != nil {
		t.Fatalf("create two aliases: %v", err)
	}

	assertBoolean := func(expression string, want bool) {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext(expression))
		if err != nil {
			t.Fatalf("evaluate %q: %v", expression, err)
		}
		got, err := value.Bool()
		if err != nil || got != want {
			t.Fatalf("%s = %v, %v; want %v", expression, got, err, want)
		}
	}
	assertTerminationCount := func(want int64) {
		t.Helper()
		value, err := ctx.Evaluate(parseExpressionForContext("terminationCount"))
		if err != nil {
			t.Fatalf("read terminationCount: %v", err)
		}
		got, err := value.Int64()
		if err != nil || got != want {
			t.Fatalf("terminationCount = %v, %v; want %d", got, err, want)
		}
	}

	assertBoolean("first Is Nothing", false)
	assertBoolean("second Is Nothing", false)
	if err := ctx.Execute(parseStatementsForContext("Set first = Nothing")); err != nil {
		t.Fatalf("clear first alias: %v", err)
	}
	assertBoolean("first Is Nothing", true)
	assertBoolean("second Is Nothing", false)
	assertTerminationCount(0)

	value, err := ctx.Evaluate(parseExpressionForContext("second.Value"))
	if err != nil {
		t.Fatalf("invoke object through surviving alias: %v", err)
	}
	if got, err := value.Int64(); err != nil || got != 42 {
		t.Fatalf("second.Value = %v, %v; want 42", got, err)
	}

	if err := ctx.Execute(parseStatementsForContext("Set second = Nothing")); err != nil {
		t.Fatalf("clear final alias: %v", err)
	}
	assertBoolean("second Is Nothing", true)
	assertTerminationCount(1)
	if err := ctx.Execute(parseStatementsForContext("Set first = Nothing\nSet second = Nothing")); err != nil {
		t.Fatalf("repeat Set Nothing: %v", err)
	}
	assertTerminationCount(1)

	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
	assertTerminationCount(1)
}


func TestClassTerminateFailureIsIdentifiableAndOneShot(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("terminationCount", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	terminationFailure := errors.New("injected Class_Terminate failure")
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "TerminateFailureProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("terminationCount = terminationCount + 1\nmissingVariable = 1"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New TerminateFailureProbe"))
	if err != nil {
		t.Fatalf("construct class instance: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object has type %T, want *classInstance", object)
	}

	firstErr := ctx.ReleaseObject(value)
	if !errors.Is(firstErr, ErrClassTerminateFailed) {
		t.Fatalf("first ReleaseObject error = %v, want ErrClassTerminateFailed", firstErr)
	}
	if !errors.Is(firstErr, terminationFailure) {
		t.Fatalf("first ReleaseObject error = %v, want original callback error", firstErr)
	}
	if got, err := ctx.Evaluate(parseExpressionForContext("terminationCount")); err != nil {
		t.Fatal(err)
	} else if count, _ := got.Int64(); count != 1 {
		t.Fatalf("Class_Terminate calls after first release = %d, want 1", count)
	}
	if !instance.disposed {
		t.Fatal("Class_Terminate failure prevented instance resource cleanup")
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("disposed instance remains registered: %d", len(ctx.classInstances))
	}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("repeated ReleaseObject after one-shot termination failure: %v", err)
	}
	if got, err := ctx.Evaluate(parseExpressionForContext("terminationCount")); err != nil {
		t.Fatal(err)
	} else if count, _ := got.Int64(); count != 1 {
		t.Fatalf("Class_Terminate was retried %d times, want exactly once", count)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after completed disposal: %v", err)
	}
}


func TestEvaluationContextCloseReportsClassTerminateFailureWithoutRetryingCallback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("terminationCount", runtime.Long(0)); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("injected teardown termination failure")
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextTerminateFailureProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("terminationCount = terminationCount + 1\nmissingVariable = 1"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New ContextTerminateFailureProbe")); err != nil {
		t.Fatalf("construct class instance: %v", err)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassTerminateFailed) || !errors.Is(firstErr, failure) {
		t.Fatalf("first Close error = %v, want Class_Terminate sentinel and callback error", firstErr)
	}
	if got, err := ctx.Evaluate(parseExpressionForContext("terminationCount")); err != nil {
		t.Fatal(err)
	} else if count, _ := got.Int64(); count != 1 {
		t.Fatalf("Class_Terminate calls after first Close = %d, want 1", count)
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("disposed instance remains registered after Close: %d", len(ctx.classInstances))
	}
	if ctx.closed {
		t.Fatal("context marked closed while returning a teardown error")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after one-shot callback failure: %v", err)
	}
	if got, err := ctx.Evaluate(parseExpressionForContext("terminationCount")); err != nil {
		t.Fatal(err)
	} else if count, _ := got.Int64(); count != 1 {
		t.Fatalf("Class_Terminate was retried %d times, want exactly once", count)
	}
	if !ctx.closed {
		t.Fatal("context did not close after cleanup retry")
	}
}
