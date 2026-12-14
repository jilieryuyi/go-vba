package interpreter

import (
	"errors"
	"strings"
	"testing"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"github.com/jilieryuyi/go-vba/internal/runtime"
)

func TestClassInitializeAndTerminateLifecycle(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	// The instance field scope is torn down as part of disposal, so observe the
	// value written through `Me` while Class_Terminate is still running.
	var terminateStates []int64
	if err := ctx.RegisterBuiltinFunction("RecordTerminateState", func(arguments []runtime.Variant) (runtime.Variant, error) {
		if len(arguments) != 1 {
			t.Fatalf("RecordTerminateState argument count = %d, want 1", len(arguments))
		}
		state, err := arguments[0].Int64()
		if err != nil {
			return runtime.Empty(), err
		}
		terminateStates = append(terminateStates, state)
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register termination state probe: %v", err)
	}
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
				Body: parseStatementsForContext("mState = 2\nMe.State = 3\nRecordTerminateState(Me.State)"),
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
	if len(terminateStates) != 1 || terminateStates[0] != 3 {
		t.Fatalf("Class_Terminate states observed through Me = %v, want [3]", terminateStates)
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
	ctx.currentObject = runtime.String("caller-object")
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
		value, err := ctx.Variables.Get("terminationCount")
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
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "TerminateFailureProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("missingVariable = 1"),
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
	if errors.Is(firstErr, ErrClassInstanceCleanupPending) {
		t.Fatalf("callback failure was incorrectly classified as pending resource cleanup: %v", firstErr)
	}
	if !instance.terminationDone {
		t.Fatal("Class_Terminate was not recorded as a completed one-shot callback")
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
	if err := ctx.Close(); err != nil {
		t.Fatalf("Close after completed disposal: %v", err)
	}
}

func TestEvaluationContextCloseReportsClassTerminateFailureWithoutRetryingCallback(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ContextTerminateFailureProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("missingVariable = 1"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New ContextTerminateFailureProbe")); err != nil {
		t.Fatalf("construct class instance: %v", err)
	}
	if len(ctx.classInstances) != 1 {
		t.Fatalf("registered class instances = %d, want 1", len(ctx.classInstances))
	}
	instance := ctx.classInstances[0]

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassTerminateFailed) {
		t.Fatalf("first Close error = %v, want ErrClassTerminateFailed", firstErr)
	}
	if !instance.terminationDone {
		t.Fatal("Class_Terminate was not recorded as a completed one-shot callback")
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
	if !ctx.closed {
		t.Fatal("context did not close after cleanup retry")
	}
}

func TestInvokeClassTerminateContainsPanicAndRestoresTeardownDepth(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	ctx.closing = true
	err := invokeClassTerminate(ctx, func() error {
		panic("injected Class_Terminate panic")
	})
	if err == nil {
		t.Fatal("invokeClassTerminate returned nil after callback panic")
	}
	if depth := ctx.teardownDepth.Load(); depth != 0 {
		t.Fatalf("teardown depth after callback panic = %d, want 0", depth)
	}
	if ctx.closed {
		t.Fatal("callback panic unexpectedly marked context closed")
	}
}



func TestClassReferenceLeaseRetriesDisposalWithoutRepeatingTerminate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ReferenceLeaseTerminateFailureProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("missingVariable = 1"),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New ReferenceLeaseTerminateFailureProbe"))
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
	lease, err := instance.RetainObjectReference()
	if err != nil {
		t.Fatalf("retain object reference: %v", err)
	}

	firstErr := lease.Close()
	if !errors.Is(firstErr, ErrClassTerminateFailed) {
		t.Fatalf("first lease close error = %v, want ErrClassTerminateFailed", firstErr)
	}
	if !instance.terminationDone || !instance.disposed {
		t.Fatalf("after failed termination: terminationDone=%v disposed=%v, want both true", instance.terminationDone, instance.disposed)
	}
	if instance.references != 0 {
		t.Fatalf("reference count after first close = %d, want 0", instance.references)
	}

	if err := lease.Close(); err != nil {
		t.Fatalf("retry lease close after completed disposal: %v", err)
	}
	if !lease.(*classInstanceReferenceLease).closed {
		t.Fatal("reference lease was not marked closed after retry")
	}
	if len(ctx.classInstances) != 0 {
		t.Fatalf("disposed instance remains registered: %d", len(ctx.classInstances))
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close evaluation context: %v", err)
	}
}


func TestContextCloseRejectsClassConstructionFromClassTerminate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ClosingCallbackChild",
		Kind: ast.ClassModule,
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ClosingCallbackParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "child", Type: &ast.TypeReference{Name: "ClosingCallbackChild"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("Set child = New ClosingCallbackChild"),
			},
		},
	}); err != nil {
		t.Fatalf("register parent class: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New ClosingCallbackParent"))
	if err != nil {
		t.Fatalf("construct parent: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read parent object: %v", err)
	}
	parent, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("parent object type = %T, want *classInstance", object)
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances before Close = %d, want 1", got)
	}

	closeErr := ctx.Close()
	if !errors.Is(closeErr, ErrClassTerminateFailed) {
		t.Fatalf("Close error = %v, want ErrClassTerminateFailed", closeErr)
	}
	if !errors.Is(closeErr, ErrEvaluationContextClosed) {
		t.Fatalf("Class_Terminate construction error was not preserved: %v", closeErr)
	}
	if !parent.terminationDone {
		t.Fatal("Class_Terminate was not marked complete after rejected construction")
	}
	if !parent.disposed {
		t.Fatal("parent instance was not disposed after rejected child construction")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after Close callback = %d, want 0; callback must not publish a child", got)
	}
	if ctx.closed {
		t.Fatal("Context marked closed despite reporting the Class_Terminate error")
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after one-shot termination callback error: %v", err)
	}
	if !ctx.closed {
		t.Fatal("Context did not finish closing on retry")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after final Close = %d, want 0", got)
	}
}


func TestClassInstanceDisposeRejectsReentrantReleaseAndRemainsRetryable(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ReentrantDisposeProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext(""),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New ReentrantDisposeProbe"))
	if err != nil {
		t.Fatalf("construct instance: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read instance: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("object type = %T, want *classInstance", object)
	}

	// Model a same-goroutine callback re-entering ReleaseObject while the
	// outer dispose owns the lifecycle transition. The inner call must not
	// claim success or unregister the instance.
	instance.referenceMu.Lock()
	instance.disposing = true
	instance.referenceMu.Unlock()
	reentrantErr := ctx.ReleaseObject(value)
	if !errors.Is(reentrantErr, ErrClassInstanceDisposalInProgress) {
		t.Fatalf("reentrant ReleaseObject error = %v, want ErrClassInstanceDisposalInProgress", reentrantErr)
	}
	if instance.disposed {
		t.Fatal("reentrant ReleaseObject marked instance disposed")
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after rejected reentrant release = %d, want 1", got)
	}

	instance.referenceMu.Lock()
	instance.disposing = false
	instance.referenceMu.Unlock()
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("outer ReleaseObject retry: %v", err)
	}
	if !instance.disposed {
		t.Fatal("instance was not disposed after the outer release resumed")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after completed release = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}

func TestNestedClassInstancesTerminateParentBeforeOwnedChild(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("terminationOrder", runtime.String("")); err != nil {
		t.Fatalf("declare termination order: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "NestedOrderChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext(`terminationOrder = terminationOrder & "C"`),
			},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "NestedOrderParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "child", Type: &ast.TypeReference{Name: "NestedOrderChild"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Initialize",
				Body: parseStatementsForContext("Set child = New NestedOrderChild"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext(`terminationOrder = terminationOrder & "P"`),
			},
		},
	}); err != nil {
		t.Fatalf("register parent class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New NestedOrderParent"))
	if err != nil {
		t.Fatalf("construct parent: %v", err)
	}
	if got := ctx.classInstanceCount(); got != 2 {
		t.Fatalf("registered parent/child instances = %d, want 2", got)
	}
	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("release parent and owned child: %v", err)
	}
	order, err := ctx.Variables.Get("terminationOrder")
	if err != nil {
		t.Fatalf("read termination order: %v", err)
	}
	if got, err := order.Text(); err != nil || got != "PC" {
		t.Fatalf("termination order = %q, %v; want PC", got, err)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after nested disposal = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestNestedChildTerminationFailureRetriesParentCleanupWithoutRepeatingTerminate(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("parentTerminationCount", runtime.String("")); err != nil {
		t.Fatalf("declare parent termination trace: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "FailingNestedCleanupChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("missingChildCleanupTarget = 1"),
			},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "SuccessfulNestedCleanupSibling",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext(`parentTerminationCount = parentTerminationCount & "S"`),
			},
		},
	}); err != nil {
		t.Fatalf("register sibling class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "NestedCleanupParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "child", Type: &ast.TypeReference{Name: "FailingNestedCleanupChild"},
			}, {
				Name: "sibling", Type: &ast.TypeReference{Name: "SuccessfulNestedCleanupSibling"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Initialize",
				Body: parseStatementsForContext("Set child = New FailingNestedCleanupChild\nSet sibling = New SuccessfulNestedCleanupSibling"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext(`parentTerminationCount = parentTerminationCount & "P"`),
			},
		},
	}); err != nil {
		t.Fatalf("register parent class: %v", err)
	}

	value, err := ctx.Evaluate(parseExpressionForContext("New NestedCleanupParent"))
	if err != nil {
		t.Fatalf("construct parent and child: %v", err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatalf("read parent object: %v", err)
	}
	parent, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("parent object type = %T, want *classInstance", object)
	}
	if got := ctx.classInstanceCount(); got != 3 {
		t.Fatalf("registered instances before release = %d, want 3", got)
	}

	firstErr := ctx.ReleaseObject(value)
	if !errors.Is(firstErr, ErrClassTerminateFailed) {
		t.Fatalf("first parent release error = %v, want nested ErrClassTerminateFailed", firstErr)
	}
	if parent.terminationDone != true {
		t.Fatal("parent Class_Terminate was not recorded as completed after first attempt")
	}
	if parent.disposed {
		t.Fatal("parent was marked disposed while its child cleanup remained pending")
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after failed nested cleanup = %d, want only parent retained", got)
	}
	trace, err := ctx.Variables.Get("parentTerminationCount")
	if err != nil {
		t.Fatalf("read parent termination trace: %v", err)
	}
	if got, err := trace.Text(); err != nil || got != "PS" {
		t.Fatalf("parent termination trace after first release = %q, %v; want PS", got, err)
	}

	if err := ctx.ReleaseObject(value); err != nil {
		t.Fatalf("retry parent release after child one-shot termination failure: %v", err)
	}
	if !parent.disposed {
		t.Fatal("parent was not disposed after nested cleanup retry")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after successful retry = %d, want 0", got)
	}
	trace, err = ctx.Variables.Get("parentTerminationCount")
	if err != nil {
		t.Fatalf("read parent termination trace after retry: %v", err)
	}
	if got, err := trace.Text(); err != nil || got != "PS" {
		t.Fatalf("parent termination trace after retry = %q, %v; Class_Terminate must remain one-shot", got, err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context: %v", err)
	}
}


func TestContextCloseDisposesThreeLevelClassGraphInReverseConstructionOrder(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("threeLevelTerminationOrder", runtime.String("")); err != nil {
		t.Fatalf("declare termination trace: %v", err)
	}
	terminationTraceCell := ctx.Variables.values[normalizeIdentifier("threeLevelTerminationOrder")]
	if terminationTraceCell == nil { t.Fatal("termination trace cell was not declared") }
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ThreeLevelGrandchild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext(`threeLevelTerminationOrder = threeLevelTerminationOrder & "G"`),
			},
		},
	}); err != nil {
		t.Fatalf("register grandchild class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ThreeLevelChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "grandchild", Type: &ast.TypeReference{Name: "ThreeLevelGrandchild"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Initialize",
				Body: parseStatementsForContext("Set grandchild = New ThreeLevelGrandchild"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext(`threeLevelTerminationOrder = threeLevelTerminationOrder & "C"`),
			},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ThreeLevelParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "child", Type: &ast.TypeReference{Name: "ThreeLevelChild"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Initialize",
				Body: parseStatementsForContext("Set child = New ThreeLevelChild"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext(`threeLevelTerminationOrder = threeLevelTerminationOrder & "P"`),
			},
		},
	}); err != nil {
		t.Fatalf("register parent class: %v", err)
	}

	if _, err := ctx.Evaluate(parseExpressionForContext("New ThreeLevelParent")); err != nil {
		t.Fatalf("construct three-level object graph: %v", err)
	}
	if got := ctx.classInstanceCount(); got != 3 {
		t.Fatalf("registered three-level instances = %d, want 3", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context with three-level graph: %v", err)
	}
	if got, err := terminationTraceCell.value.Text(); err != nil || got != "GCP" {
		t.Fatalf("Context.Close termination order = %q, %v; want reverse construction order GCP", got, err)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after Context.Close = %d, want 0", got)
	}
	if !ctx.closed {
		t.Fatal("Context.Close did not mark the context closed")
	}
}


func TestContextCloseRetriesThreeLevelGraphAfterDescendantTerminationFailure(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("threeLevelFailureOrder", runtime.String("")); err != nil {
		t.Fatalf("declare termination trace: %v", err)
	}
	terminationTraceCell := ctx.Variables.values[normalizeIdentifier("threeLevelFailureOrder")]
	if terminationTraceCell == nil { t.Fatal("termination trace cell was not declared") }
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "FailingThreeLevelGrandchild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("threeLevelFailureOrder = threeLevelFailureOrder & \"G\"\nmissingGrandchildCleanupTarget = 1"),
			},
		},
	}); err != nil {
		t.Fatalf("register grandchild class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "RetryThreeLevelChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "grandchild", Type: &ast.TypeReference{Name: "FailingThreeLevelGrandchild"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Initialize",
				Body: parseStatementsForContext("Set grandchild = New FailingThreeLevelGrandchild"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext(`threeLevelFailureOrder = threeLevelFailureOrder & "C"`),
			},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "RetryThreeLevelParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "child", Type: &ast.TypeReference{Name: "RetryThreeLevelChild"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Initialize",
				Body: parseStatementsForContext("Set child = New RetryThreeLevelChild"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext(`threeLevelFailureOrder = threeLevelFailureOrder & "P"`),
			},
		},
	}); err != nil {
		t.Fatalf("register parent class: %v", err)
	}
	if _, err := ctx.Evaluate(parseExpressionForContext("New RetryThreeLevelParent")); err != nil {
		t.Fatalf("construct three-level object graph: %v", err)
	}
	if got := ctx.classInstanceCount(); got != 3 {
		t.Fatalf("registered instances before Close = %d, want 3", got)
	}

	firstErr := ctx.Close()
	if !errors.Is(firstErr, ErrClassTerminateFailed) {
		t.Fatalf("first Close error = %v, want descendant ErrClassTerminateFailed", firstErr)
	}
	if ctx.closed {
		t.Fatal("Context marked closed despite reporting descendant termination failure")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after first Close = %d, want 0 after resource disposal", got)
	}
	if got, err := terminationTraceCell.value.Text(); err != nil || got != "GCP" {
		t.Fatalf("first Close termination order = %q, %v; want GCP", got, err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("retry Close after one-shot descendant termination failure: %v", err)
	}
	if !ctx.closed {
		t.Fatal("Context did not finish closing on retry")
	}
	if got, err := terminationTraceCell.value.Text(); err != nil || got != "GCP" {
		t.Fatalf("termination callbacks repeated on Close retry: %q, %v; want GCP", got, err)
	}
}


func TestExplicitlyReleasedChildRemainsSafeWhenParentAndContextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("mixedReleaseOrder", runtime.String("")); err != nil {
		t.Fatalf("declare lifecycle trace: %v", err)
	}
	traceCell := ctx.Variables.values[normalizeIdentifier("mixedReleaseOrder")]
	if traceCell == nil { t.Fatal("lifecycle trace cell was not declared") }
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "MixedReleaseChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext(`mixedReleaseOrder = mixedReleaseOrder & "C"`),
			},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "MixedReleaseParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "child", Type: &ast.TypeReference{Name: "MixedReleaseChild"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Initialize",
				Body: parseStatementsForContext("Set child = New MixedReleaseChild"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext(`mixedReleaseOrder = mixedReleaseOrder & "P"`),
			},
		},
	}); err != nil {
		t.Fatalf("register parent class: %v", err)
	}

	parentValue, err := ctx.Evaluate(parseExpressionForContext("New MixedReleaseParent"))
	if err != nil {
		t.Fatalf("construct parent and child: %v", err)
	}
	parentObject, err := parentValue.Object()
	if err != nil {
		t.Fatalf("read parent object: %v", err)
	}
	parent, ok := parentObject.(*classInstance)
	if !ok {
		t.Fatalf("parent object type = %T, want *classInstance", parentObject)
	}
	childCell, err := parent.fields.findVariable("child")
	if err != nil {
		t.Fatalf("find parent child field: %v", err)
	}
	childObject, err := childCell.value.Object()
	if err != nil {
		t.Fatalf("read child field object: %v", err)
	}
	child, ok := childObject.(*classInstance)
	if !ok {
		t.Fatalf("child field object type = %T, want *classInstance", childObject)
	}
	if got := ctx.classInstanceCount(); got != 2 {
		t.Fatalf("registered instances before explicit child release = %d, want 2", got)
	}

	if err := ctx.ReleaseObject(childCell.value); err != nil {
		t.Fatalf("explicitly release child while parent remains alive: %v", err)
	}
	if !child.disposed || !child.terminationDone {
		t.Fatalf("child lifecycle after explicit release: disposed=%v terminationDone=%v", child.disposed, child.terminationDone)
	}
	if parent.disposed || parent.terminationDone {
		t.Fatalf("parent was affected by child release: disposed=%v terminationDone=%v", parent.disposed, parent.terminationDone)
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after child release = %d, want parent only", got)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "C" {
		t.Fatalf("trace after child release = %q, %v; want C", got, err)
	}

	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("release parent after child was explicitly released: %v", err)
	}
	if !parent.disposed {
		t.Fatal("parent was not disposed after its field cleanup")
	}
	if !child.disposed {
		t.Fatal("child became undisposed during parent field cleanup")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after parent release = %d, want 0", got)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "CP" {
		t.Fatalf("trace after parent release = %q, %v; want CP without duplicate child termination", got, err)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close after explicit child and parent release: %v", err)
	}
	if !ctx.closed {
		t.Fatal("Context was not closed after mixed explicit release")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after Context.Close = %d, want 0", got)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "CP" {
		t.Fatalf("trace after Context.Close = %q, %v; want CP", got, err)
	}
}


func TestFailedExplicitChildReleaseDoesNotRepeatTerminateDuringParentClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("failedMixedReleaseOrder", runtime.String("")); err != nil {
		t.Fatalf("declare lifecycle trace: %v", err)
	}
	traceCell := ctx.Variables.values[normalizeIdentifier("failedMixedReleaseOrder")]
	if traceCell == nil {
		t.Fatal("lifecycle trace cell was not declared")
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "FailedMixedReleaseChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("failedMixedReleaseOrder = failedMixedReleaseOrder & \"C\"\nmissingMixedReleaseTarget = 1"),
			},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "FailedMixedReleaseParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "child", Type: &ast.TypeReference{Name: "FailedMixedReleaseChild"},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Initialize",
				Body: parseStatementsForContext("Set child = New FailedMixedReleaseChild"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext(`failedMixedReleaseOrder = failedMixedReleaseOrder & "P"`),
			},
		},
	}); err != nil {
		t.Fatalf("register parent class: %v", err)
	}

	parentValue, err := ctx.Evaluate(parseExpressionForContext("New FailedMixedReleaseParent"))
	if err != nil {
		t.Fatalf("construct parent and child: %v", err)
	}
	parentObject, err := parentValue.Object()
	if err != nil {
		t.Fatalf("read parent object: %v", err)
	}
	parent, ok := parentObject.(*classInstance)
	if !ok {
		t.Fatalf("parent object type = %T, want *classInstance", parentObject)
	}
	childCell, err := parent.fields.findVariable("child")
	if err != nil {
		t.Fatalf("find child field: %v", err)
	}
	childObject, err := childCell.value.Object()
	if err != nil {
		t.Fatalf("read child object: %v", err)
	}
	child, ok := childObject.(*classInstance)
	if !ok {
		t.Fatalf("child object type = %T, want *classInstance", childObject)
	}

	firstErr := ctx.ReleaseObject(childCell.value)
	if !errors.Is(firstErr, ErrClassTerminateFailed) {
		t.Fatalf("explicit child release error = %v, want ErrClassTerminateFailed", firstErr)
	}
	if !child.terminationDone || !child.disposed {
		t.Fatalf("child after failed callback: terminationDone=%v disposed=%v, want both true after owned resources are released", child.terminationDone, child.disposed)
	}
	if parent.disposed || parent.terminationDone {
		t.Fatal("explicit child release unexpectedly disposed or terminated its parent")
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after failed child release = %d, want parent only", got)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "C" {
		t.Fatalf("trace after failed child release = %q, %v; want C", got, err)
	}

	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("release parent after failed explicit child release: %v", err)
	}
	if !parent.disposed {
		t.Fatal("parent did not finish disposal")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after parent release = %d, want 0", got)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "CP" {
		t.Fatalf("trace after parent release = %q, %v; want CP with no repeated child callback", got, err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close after mixed failed release: %v", err)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "CP" {
		t.Fatalf("trace after Context.Close = %q, %v; want CP", got, err)
	}
}


func TestThreeLevelGraphSupportsLeafToRootExplicitReleaseBeforeContextClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("leafToRootReleaseOrder", runtime.String("")); err != nil {
		t.Fatalf("declare lifecycle trace: %v", err)
	}
	traceCell := ctx.Variables.values[normalizeIdentifier("leafToRootReleaseOrder")]
	if traceCell == nil {
		t.Fatal("lifecycle trace cell was not declared")
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "LeafToRootGrandchild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext(`leafToRootReleaseOrder = leafToRootReleaseOrder & "G"`)},
		},
	}); err != nil {
		t.Fatalf("register grandchild: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "LeafToRootChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "grandchild", Type: &ast.TypeReference{Name: "LeafToRootGrandchild"},
			}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("Set grandchild = New LeafToRootGrandchild")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext(`leafToRootReleaseOrder = leafToRootReleaseOrder & "C"`)},
		},
	}); err != nil {
		t.Fatalf("register child: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "LeafToRootParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "child", Type: &ast.TypeReference{Name: "LeafToRootChild"},
			}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("Set child = New LeafToRootChild")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext(`leafToRootReleaseOrder = leafToRootReleaseOrder & "P"`)},
		},
	}); err != nil {
		t.Fatalf("register parent: %v", err)
	}

	parentValue, err := ctx.Evaluate(parseExpressionForContext("New LeafToRootParent"))
	if err != nil {
		t.Fatalf("construct three-level graph: %v", err)
	}
	parentObject, err := parentValue.Object()
	if err != nil {
		t.Fatalf("read parent object: %v", err)
	}
	parent, ok := parentObject.(*classInstance)
	if !ok {
		t.Fatalf("parent type = %T, want *classInstance", parentObject)
	}
	childCell, err := parent.fields.findVariable("child")
	if err != nil {
		t.Fatalf("find child field: %v", err)
	}
	childObject, err := childCell.value.Object()
	if err != nil {
		t.Fatalf("read child object: %v", err)
	}
	child, ok := childObject.(*classInstance)
	if !ok {
		t.Fatalf("child type = %T, want *classInstance", childObject)
	}
	grandchildCell, err := child.fields.findVariable("grandchild")
	if err != nil {
		t.Fatalf("find grandchild field: %v", err)
	}
	grandchildObject, err := grandchildCell.value.Object()
	if err != nil {
		t.Fatalf("read grandchild object: %v", err)
	}
	grandchild, ok := grandchildObject.(*classInstance)
	if !ok {
		t.Fatalf("grandchild type = %T, want *classInstance", grandchildObject)
	}
	if got := ctx.classInstanceCount(); got != 3 {
		t.Fatalf("registered graph size = %d, want 3", got)
	}

	if err := ctx.ReleaseObject(grandchildCell.value); err != nil {
		t.Fatalf("release grandchild first: %v", err)
	}
	if !grandchild.disposed || child.disposed || parent.disposed {
		t.Fatalf("states after leaf release: grandchild=%v child=%v parent=%v", grandchild.disposed, child.disposed, parent.disposed)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "G" {
		t.Fatalf("trace after leaf release = %q, %v; want G", got, err)
	}
	if err := ctx.ReleaseObject(childCell.value); err != nil {
		t.Fatalf("release child after grandchild: %v", err)
	}
	if !child.disposed || !grandchild.disposed || parent.disposed {
		t.Fatalf("states after child release: grandchild=%v child=%v parent=%v", grandchild.disposed, child.disposed, parent.disposed)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "GC" {
		t.Fatalf("trace after child release = %q, %v; want GC", got, err)
	}
	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("release parent last: %v", err)
	}
	if !parent.disposed {
		t.Fatal("parent not disposed after root release")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after leaf-to-root release = %d, want 0", got)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "GCP" {
		t.Fatalf("trace after leaf-to-root release = %q, %v; want GCP without callback replay", got, err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close after leaf-to-root explicit release: %v", err)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "GCP" {
		t.Fatalf("trace after Context.Close = %q, %v; want GCP", got, err)
	}
}


func TestThreeLevelGraphRetriesFailedGrandchildReleaseBeforeAncestorRelease(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("retryLeafReleaseOrder", runtime.String("")); err != nil {
		t.Fatalf("declare lifecycle trace: %v", err)
	}
	traceCell := ctx.Variables.values[normalizeIdentifier("retryLeafReleaseOrder")]
	if traceCell == nil {
		t.Fatal("lifecycle trace cell was not declared")
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "RetryLeafGrandchild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("retryLeafReleaseOrder = retryLeafReleaseOrder & \"G\"\nmissingRetryLeafTarget = 1")},
		},
	}); err != nil {
		t.Fatalf("register grandchild: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "RetryLeafChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "grandchild", Type: &ast.TypeReference{Name: "RetryLeafGrandchild"},
			}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("Set grandchild = New RetryLeafGrandchild")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext(`retryLeafReleaseOrder = retryLeafReleaseOrder & "C"`)},
		},
	}); err != nil {
		t.Fatalf("register child: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "RetryLeafParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "child", Type: &ast.TypeReference{Name: "RetryLeafChild"},
			}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("Set child = New RetryLeafChild")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext(`retryLeafReleaseOrder = retryLeafReleaseOrder & "P"`)},
		},
	}); err != nil {
		t.Fatalf("register parent: %v", err)
	}

	parentValue, err := ctx.Evaluate(parseExpressionForContext("New RetryLeafParent"))
	if err != nil {
		t.Fatalf("construct three-level graph: %v", err)
	}
	parentObject, err := parentValue.Object()
	if err != nil {
		t.Fatalf("read parent object: %v", err)
	}
	parent, ok := parentObject.(*classInstance)
	if !ok {
		t.Fatalf("parent type = %T, want *classInstance", parentObject)
	}
	childCell, err := parent.fields.findVariable("child")
	if err != nil {
		t.Fatalf("find child field: %v", err)
	}
	childObject, err := childCell.value.Object()
	if err != nil {
		t.Fatalf("read child object: %v", err)
	}
	child, ok := childObject.(*classInstance)
	if !ok {
		t.Fatalf("child type = %T, want *classInstance", childObject)
	}
	grandchildCell, err := child.fields.findVariable("grandchild")
	if err != nil {
		t.Fatalf("find grandchild field: %v", err)
	}
	grandchildObject, err := grandchildCell.value.Object()
	if err != nil {
		t.Fatalf("read grandchild object: %v", err)
	}
	grandchild, ok := grandchildObject.(*classInstance)
	if !ok {
		t.Fatalf("grandchild type = %T, want *classInstance", grandchildObject)
	}
	if got := ctx.classInstanceCount(); got != 3 {
		t.Fatalf("registered graph size = %d, want 3", got)
	}

	firstErr := ctx.ReleaseObject(grandchildCell.value)
	if !errors.Is(firstErr, ErrClassTerminateFailed) {
		t.Fatalf("first grandchild release error = %v, want ErrClassTerminateFailed", firstErr)
	}
	if !grandchild.terminationDone || !grandchild.disposed {
		t.Fatalf("grandchild after failed release: terminationDone=%v disposed=%v, want true/true", grandchild.terminationDone, grandchild.disposed)
	}
	if child.disposed || parent.disposed {
		t.Fatalf("leaf release disposed ancestor: child=%v parent=%v", child.disposed, parent.disposed)
	}
	if got := ctx.classInstanceCount(); got != 2 {
		t.Fatalf("registered instances after failed leaf release = %d, want child and parent", got)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "G" {
		t.Fatalf("trace after failed leaf release = %q, %v; want G", got, err)
	}

	if err := ctx.ReleaseObject(grandchildCell.value); err != nil {
		t.Fatalf("retry already-terminated grandchild release: %v", err)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "G" {
		t.Fatalf("grandchild termination replayed on retry: %q, %v; want G", got, err)
	}
	if got := ctx.classInstanceCount(); got != 2 {
		t.Fatalf("registered instances after grandchild retry = %d, want 2", got)
	}

	if err := ctx.ReleaseObject(childCell.value); err != nil {
		t.Fatalf("release child after grandchild retry: %v", err)
	}
	if !child.disposed || parent.disposed {
		t.Fatalf("states after child release: child=%v parent=%v", child.disposed, parent.disposed)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "GC" {
		t.Fatalf("trace after child release = %q, %v; want GC", got, err)
	}
	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("release parent after child: %v", err)
	}
	if !parent.disposed {
		t.Fatal("parent not disposed after release")
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after ancestor release = %d, want 0", got)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "GCP" {
		t.Fatalf("trace after parent release = %q, %v; want GCP", got, err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close after failed leaf retry and ancestor release: %v", err)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "GCP" {
		t.Fatalf("trace after Context.Close = %q, %v; want GCP", got, err)
	}
}


type flakyLifecycleRecoveryReference struct {
	value      runtime.Variant
	failWrites int
	writes     int
}

func (r *flakyLifecycleRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *flakyLifecycleRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if r.failWrites > 0 {
		r.failWrites--
		return errors.New("injected Host ByRef compensation write failure")
	}
	r.value = value.Clone()
	return nil
}

func TestThreeLevelGraphRetainsGrandchildUntilIndependentRecoveryCleanupSucceeds(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("independentCleanupOrder", runtime.String("")); err != nil {
		t.Fatalf("declare lifecycle trace: %v", err)
	}
	traceCell := ctx.Variables.values[normalizeIdentifier("independentCleanupOrder")]
	if traceCell == nil {
		t.Fatal("lifecycle trace cell was not declared")
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "IndependentCleanupGrandchild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("independentCleanupOrder = independentCleanupOrder & \"G\"\nmissingIndependentCleanupTarget = 1")},
		},
	}); err != nil {
		t.Fatalf("register grandchild: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "IndependentCleanupChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "grandchild", Type: &ast.TypeReference{Name: "IndependentCleanupGrandchild"},
			}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("Set grandchild = New IndependentCleanupGrandchild")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext(`independentCleanupOrder = independentCleanupOrder & "C"`)},
		},
	}); err != nil {
		t.Fatalf("register child: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "IndependentCleanupParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "child", Type: &ast.TypeReference{Name: "IndependentCleanupChild"},
			}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("Set child = New IndependentCleanupChild")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext(`independentCleanupOrder = independentCleanupOrder & "P"`)},
		},
	}); err != nil {
		t.Fatalf("register parent: %v", err)
	}

	parentValue, err := ctx.Evaluate(parseExpressionForContext("New IndependentCleanupParent"))
	if err != nil {
		t.Fatalf("construct graph: %v", err)
	}
	parentObject, err := parentValue.Object()
	if err != nil {
		t.Fatalf("read parent: %v", err)
	}
	parent := parentObject.(*classInstance)
	childCell, err := parent.fields.findVariable("child")
	if err != nil {
		t.Fatalf("find child: %v", err)
	}
	childObject, err := childCell.value.Object()
	if err != nil {
		t.Fatalf("read child: %v", err)
	}
	child := childObject.(*classInstance)
	grandchildCell, err := child.fields.findVariable("grandchild")
	if err != nil {
		t.Fatalf("find grandchild: %v", err)
	}
	grandchildObject, err := grandchildCell.value.Object()
	if err != nil {
		t.Fatalf("read grandchild: %v", err)
	}
	grandchild := grandchildObject.(*classInstance)

	hostRef := &flakyLifecycleRecoveryReference{value: runtime.Long(99), failWrites: 1}
	enqueueConstructionRecovery(grandchild, hostRef, 17)

	firstErr := ctx.ReleaseObject(grandchildCell.value)
	if !errors.Is(firstErr, ErrClassTerminateFailed) {
		t.Fatalf("first release error = %v, want Class_Terminate failure", firstErr)
	}
	if !errors.Is(firstErr, ErrClassInstanceByRefRecoveryPending) {
		t.Fatalf("first release error = %v, want retained ByRef recovery obligation", firstErr)
	}
	if grandchild.disposed {
		t.Fatal("grandchild marked disposed while ByRef recovery remained pending")
	}
	if !grandchild.terminationDone {
		t.Fatal("failed Class_Terminate was not recorded as one-shot")
	}
	if got := ctx.classInstanceCount(); got != 3 {
		t.Fatalf("registered graph after blocked leaf release = %d, want 3", got)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "G" {
		t.Fatalf("trace after blocked leaf release = %q, %v; want G", got, err)
	}

	if err := ctx.RetryHostByRefCompensations(); err == nil {
		t.Fatal("first Host ByRef recovery unexpectedly succeeded despite injected failure")
	}
	if got := grandchild.PendingHostByRefCompensations(); got != 1 {
		t.Fatalf("pending recovery after injected failure = %d, want 1", got)
	}
	if got := ctx.classInstanceCount(); got != 3 {
		t.Fatalf("registered graph after failed recovery = %d, want 3", got)
	}
	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry Host ByRef recovery: %v", err)
	}
	if got := grandchild.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending recovery after successful retry = %d, want 0", got)
	}
	if got, err := hostRef.value.Int64(); err != nil || got != 17 {
		t.Fatalf("Host reference after compensation = %d, %v; want 17", got, err)
	}
	if hostRef.writes != 2 {
		t.Fatalf("Host compensation write attempts = %d, want 2", hostRef.writes)
	}

	if err := ctx.ReleaseObject(grandchildCell.value); err != nil {
		t.Fatalf("retry grandchild disposal after recovery: %v", err)
	}
	if !grandchild.disposed {
		t.Fatal("grandchild not disposed after recovery obligation completed")
	}
	if got := ctx.classInstanceCount(); got != 2 {
		t.Fatalf("registered instances after grandchild disposal = %d, want child and parent", got)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "G" {
		t.Fatalf("grandchild callback replayed after recovery retry: %q, %v; want G", got, err)
	}

	if err := ctx.ReleaseObject(childCell.value); err != nil {
		t.Fatalf("release child: %v", err)
	}
	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("release parent: %v", err)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after ancestor releases = %d, want 0", got)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "GCP" {
		t.Fatalf("final lifecycle trace = %q, %v; want GCP", got, err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close after independent cleanup retries: %v", err)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "GCP" {
		t.Fatalf("trace after Context.Close = %q, %v; want GCP", got, err)
	}
}


func TestParentFirstReleaseRetainsAncestorGraphUntilGrandchildRecoveryCompletes(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("parentFirstRecoveryOrder", runtime.String("")); err != nil {
		t.Fatalf("declare lifecycle trace: %v", err)
	}
	traceCell := ctx.Variables.values[normalizeIdentifier("parentFirstRecoveryOrder")]
	if traceCell == nil {
		t.Fatal("lifecycle trace cell was not declared")
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ParentFirstGrandchild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext(`parentFirstRecoveryOrder = parentFirstRecoveryOrder & "G"`)},
		},
	}); err != nil {
		t.Fatalf("register grandchild: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ParentFirstChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "grandchild", Type: &ast.TypeReference{Name: "ParentFirstGrandchild"},
			}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("Set grandchild = New ParentFirstGrandchild")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext(`parentFirstRecoveryOrder = parentFirstRecoveryOrder & "C"`)},
		},
	}); err != nil {
		t.Fatalf("register child: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ParentFirstParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "child", Type: &ast.TypeReference{Name: "ParentFirstChild"},
			}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("Set child = New ParentFirstChild")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext(`parentFirstRecoveryOrder = parentFirstRecoveryOrder & "P"`)},
		},
	}); err != nil {
		t.Fatalf("register parent: %v", err)
	}

	parentValue, err := ctx.Evaluate(parseExpressionForContext("New ParentFirstParent"))
	if err != nil {
		t.Fatalf("construct graph: %v", err)
	}
	parentObject, err := parentValue.Object()
	if err != nil {
		t.Fatalf("read parent: %v", err)
	}
	parent := parentObject.(*classInstance)
	childCell, err := parent.fields.findVariable("child")
	if err != nil {
		t.Fatalf("find child: %v", err)
	}
	childObject, err := childCell.value.Object()
	if err != nil {
		t.Fatalf("read child: %v", err)
	}
	child := childObject.(*classInstance)
	grandchildCell, err := child.fields.findVariable("grandchild")
	if err != nil {
		t.Fatalf("find grandchild: %v", err)
	}
	grandchildObject, err := grandchildCell.value.Object()
	if err != nil {
		t.Fatalf("read grandchild: %v", err)
	}
	grandchild := grandchildObject.(*classInstance)

	hostRef := &flakyLifecycleRecoveryReference{value: runtime.Long(55)}
	enqueueConstructionRecovery(grandchild, hostRef, 23)

	firstErr := ctx.ReleaseObject(parentValue)
	if !errors.Is(firstErr, ErrClassInstanceByRefRecoveryPending) {
		t.Fatalf("parent-first release error = %v, want descendant ByRef recovery pending", firstErr)
	}
	if !parent.terminationDone || !child.terminationDone || !grandchild.terminationDone {
		t.Fatalf("one-shot termination states = parent:%v child:%v grandchild:%v; want all true",
			parent.terminationDone, child.terminationDone, grandchild.terminationDone)
	}
	if parent.disposed || child.disposed || grandchild.disposed {
		t.Fatalf("ancestor release dropped pending graph: disposed parent:%v child:%v grandchild:%v",
			parent.disposed, child.disposed, grandchild.disposed)
	}
	if got := ctx.classInstanceCount(); got != 3 {
		t.Fatalf("registered instances while descendant recovery pending = %d, want 3", got)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "PCG" {
		t.Fatalf("trace after parent-first blocked release = %q, %v; want PCG", got, err)
	}

	if err := ctx.RetryHostByRefCompensations(); err != nil {
		t.Fatalf("retry descendant Host ByRef recovery: %v", err)
	}
	if got := grandchild.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("grandchild pending recovery after retry = %d, want 0", got)
	}
	if err := ctx.ReleaseObject(parentValue); err != nil {
		t.Fatalf("retry parent-first graph release: %v", err)
	}
	if !parent.disposed || !child.disposed || !grandchild.disposed {
		t.Fatalf("graph not fully disposed after recovery: parent:%v child:%v grandchild:%v",
			parent.disposed, child.disposed, grandchild.disposed)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after graph retry = %d, want 0", got)
	}
	if got, err := traceCell.value.Text(); err != nil || got != "PCG" {
		t.Fatalf("callbacks replayed during parent retry: %q, %v; want PCG", got, err)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close after parent-first graph retry: %v", err)
	}
}


func TestFailedClassConstructionRetainsParentUntilAsNewChildCleanupRetry(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("terminationCount", runtime.Long(0)); err != nil {
		t.Fatalf("declare termination counter: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ConstructionCleanupChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("terminationCount = terminationCount + 1: Err.Raise 5, \"ConstructionCleanupChild\", \"one-shot child termination failure\""),
			},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ConstructionCleanupParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "child",
				Type: &ast.TypeReference{Name: "ConstructionCleanupChild", IsObject: true},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Initialize",
				Body: parseStatementsForContext("Set child = New ConstructionCleanupChild: Err.Raise 5, \"ConstructionCleanupParent\", \"intentional constructor failure\""),
			},
		},
	}); err != nil {
		t.Fatalf("register parent class: %v", err)
	}

	_, constructErr := ctx.Evaluate(parseExpressionForContext("New ConstructionCleanupParent"))
	if !errors.Is(constructErr, ErrClassInitializeFailed) {
		t.Fatalf("construction error = %v, want ErrClassInitializeFailed", constructErr)
	}
	if !errors.Is(constructErr, ErrClassTerminateFailed) {
		t.Fatalf("construction cleanup chain = %v, want nested ErrClassTerminateFailed", constructErr)
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after failed construction = %d, want retained parent only", got)
	}
	count, err := ctx.Evaluate(parseExpressionForContext("terminationCount"))
	if err != nil {
		t.Fatalf("read child termination count after failed construction: %v", err)
	}
	if got, _ := count.Int64(); got != 1 {
		t.Fatalf("child Class_Terminate calls after constructor rollback = %d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retry retained constructor cleanup: %v", err)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after cleanup retry = %d, want 0", got)
	}
}


type panickingLifecyclePanicValue struct{}

func (panickingLifecyclePanicValue) String() string {
	panic("hostile panic payload formatter")
}

func TestClassLifecyclePanicBoundariesContainHostilePanicFormatting(t *testing.T) {
	tests := []struct {
		name string
		invoke func(func() error) error
		want string
	}{
		{
			name: "initialize",
			invoke: func(fn func() error) error { return invokeClassInitialize(fn) },
			want: "Class_Initialize panicked: panic value formatting panicked",
		},
		{
			name: "terminate",
			invoke: func(fn func() error) error { return invokeClassTerminate(nil, fn) },
			want: "Class_Terminate panicked: panic value formatting panicked",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.invoke(func() error {
				panic(panickingLifecyclePanicValue{})
			})
			if err == nil {
				t.Fatal("lifecycle panic returned nil error")
			}
			if got := err.Error(); got != tt.want {
				t.Fatalf("lifecycle panic error = %q, want %q", got, tt.want)
			}
		})
	}
}


func TestClassInitializeContainsHostObjectFactoryPanicAndRollsBackInstance(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	factoryCalls := 0
	if err := ctx.RegisterObjectFactory("HostFactoryPanicProbe", func() (runtime.Object, error) {
		factoryCalls++
		panic("adapter factory panic")
	}); err != nil {
		t.Fatalf("register adapter object factory: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "HostFactoryPanicOwner",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "adapterObject", Type: &ast.TypeReference{Name: "Object", IsObject: true},
			}}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Initialize",
				Body: parseStatementsForContext("Set adapterObject = New HostFactoryPanicProbe"),
			},
		},
	}); err != nil {
		t.Fatalf("register owner class: %v", err)
	}

	_, err := ctx.Evaluate(parseExpressionForContext("New HostFactoryPanicOwner"))
	if !errors.Is(err, ErrClassInitializeFailed) {
		t.Fatalf("construction error = %v, want ErrClassInitializeFailed", err)
	}
	if !strings.Contains(err.Error(), "Class_Initialize panicked: adapter factory panic") {
		t.Fatalf("construction error = %v, want original adapter panic diagnostic", err)
	}
	if factoryCalls != 1 {
		t.Fatalf("adapter factory calls = %d, want exactly one", factoryCalls)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after adapter panic rollback = %d, want 0", got)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close after adapter panic rollback: %v", err)
	}
}


func TestFailedClassConstructionRetainsChildAfterLaterHostFactoryPanic(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("partialConstructionTerminationCount", runtime.Long(0)); err != nil {
		t.Fatalf("declare termination counter: %v", err)
	}
	factoryCalls := 0
	if err := ctx.RegisterObjectFactory("PartialConstructionHostProbe", func() (runtime.Object, error) {
		factoryCalls++
		panic("late Host adapter panic")
	}); err != nil {
		t.Fatalf("register Host adapter factory: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "PartialConstructionChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("partialConstructionTerminationCount = partialConstructionTerminationCount + 1: Err.Raise 5, \"PartialConstructionChild\", \"one-shot child cleanup failure\""),
			},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "PartialConstructionParent",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "child", Type: &ast.TypeReference{Name: "PartialConstructionChild", IsObject: true}},
				{Name: "adapterObject", Type: &ast.TypeReference{Name: "Object", IsObject: true}},
			}},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Initialize",
				Body: parseStatementsForContext("Set child = New PartialConstructionChild: Set adapterObject = New PartialConstructionHostProbe"),
			},
		},
	}); err != nil {
		t.Fatalf("register parent class: %v", err)
	}

	_, constructErr := ctx.Evaluate(parseExpressionForContext("New PartialConstructionParent"))
	if !errors.Is(constructErr, ErrClassInitializeFailed) {
		t.Fatalf("construction error = %v, want ErrClassInitializeFailed", constructErr)
	}
	if !errors.Is(constructErr, ErrClassTerminateFailed) {
		t.Fatalf("construction cleanup chain = %v, want retained child ErrClassTerminateFailed", constructErr)
	}
	if !strings.Contains(constructErr.Error(), "late Host adapter panic") {
		t.Fatalf("construction error = %v, want original Host panic diagnostic", constructErr)
	}
	if factoryCalls != 1 {
		t.Fatalf("Host factory calls = %d, want exactly one", factoryCalls)
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after partial rollback = %d, want retained parent only", got)
	}
	count, err := ctx.Evaluate(parseExpressionForContext("partialConstructionTerminationCount"))
	if err != nil {
		t.Fatalf("read child termination count: %v", err)
	}
	if got, _ := count.Int64(); got != 1 {
		t.Fatalf("child Class_Terminate calls after rollback = %d, want 1", got)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close retry retained child cleanup: %v", err)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after cleanup retry = %d, want 0", got)
	}
	if got, err := count.Int64(); err != nil || got != 1 {
		t.Fatalf("child Class_Terminate replayed during retry: %v, %v; want 1", got, err)
	}
}


func TestFailedThreeLevelConstructionRetainsGraphUntilGrandchildByRefRecovery(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("partialGraphTerminationOrder", runtime.String("")); err != nil { t.Fatalf("declare lifecycle trace: %v", err) }
	traceCell := ctx.Variables.values[normalizeIdentifier("partialGraphTerminationOrder")]
	hostRef := &flakyLifecycleRecoveryReference{value: runtime.Long(90), failWrites: 2}
	factoryCalls := 0
	if err := ctx.RegisterObjectFactory("ThreeLevelHostPanicProbe", func() (runtime.Object, error) {
		factoryCalls++
		var grandchild *classInstance
		ctx.classInstancesMu.Lock()
		for _, instance := range ctx.classInstances {
			if instance != nil && instance.class != nil && instance.class.module != nil && instance.class.module.Name == "ThreeLevelGrandchild" {
				grandchild = instance
				break
			}
		}
		ctx.classInstancesMu.Unlock()
		if grandchild == nil {
			return nil, errors.New("Grandchild was not registered before Host factory")
		}
		enqueueConstructionRecovery(grandchild, hostRef, 25)
		panic("three-level late adapter panic")
	}); err != nil { t.Fatalf("register Host factory: %v", err) }
	if err := ctx.RegisterClassModule(&ast.Module{Name:"ThreeLevelGrandchild", Kind:ast.ClassModule, Declarations:[]ast.Declaration{
		&ast.ProcedureDeclaration{Kind:ast.SubProcedure, Name:"Class_Terminate", Body:parseStatementsForContext("partialGraphTerminationOrder = partialGraphTerminationOrder & \"G\"")},
	}}); err != nil { t.Fatalf("register Grandchild: %v", err) }
	if err := ctx.RegisterClassModule(&ast.Module{Name:"ThreeLevelChild", Kind:ast.ClassModule, Declarations:[]ast.Declaration{
		&ast.VariableDeclaration{Variables:[]*ast.VariableDeclarator{{Name:"grandchild", Type:&ast.TypeReference{Name:"ThreeLevelGrandchild", IsObject:true}}}},
		&ast.ProcedureDeclaration{Kind:ast.SubProcedure, Name:"Class_Initialize", Body:parseStatementsForContext("Set grandchild = New ThreeLevelGrandchild")},
		&ast.ProcedureDeclaration{Kind:ast.SubProcedure, Name:"Class_Terminate", Body:parseStatementsForContext("partialGraphTerminationOrder = partialGraphTerminationOrder & \"C\"")},
	}}); err != nil { t.Fatalf("register Child: %v", err) }
	if err := ctx.RegisterClassModule(&ast.Module{Name:"ThreeLevelParent", Kind:ast.ClassModule, Declarations:[]ast.Declaration{
		&ast.VariableDeclaration{Variables:[]*ast.VariableDeclarator{{Name:"child", Type:&ast.TypeReference{Name:"ThreeLevelChild", IsObject:true}}}},
		&ast.VariableDeclaration{Variables:[]*ast.VariableDeclarator{{Name:"adapterObject", Type:&ast.TypeReference{Name:"Object", IsObject:true}}}},
		&ast.ProcedureDeclaration{Kind:ast.SubProcedure, Name:"Class_Initialize", Body:parseStatementsForContext("Set child = New ThreeLevelChild: Set adapterObject = New ThreeLevelHostPanicProbe")},
	}}); err != nil { t.Fatalf("register Parent: %v", err) }
	_, constructErr := ctx.Evaluate(parseExpressionForContext("New ThreeLevelParent"))
	if !errors.Is(constructErr, ErrClassInitializeFailed) { t.Fatalf("construction error = %v, want ErrClassInitializeFailed", constructErr) }
	if !errors.Is(constructErr, ErrClassInstanceByRefRecoveryPending) { t.Fatalf("construction cleanup error = %v, want pending Grandchild compensation", constructErr) }
	if !strings.Contains(constructErr.Error(), "three-level late adapter panic") { t.Fatalf("construction error = %v, want original Host panic", constructErr) }
	if factoryCalls != 1 { t.Fatalf("Host factory calls = %d, want 1", factoryCalls) }
	if got := ctx.classInstanceCount(); got != 3 { t.Fatalf("retained graph size = %d, want Parent/Child/Grandchild", got) }
	if got, err := traceCell.value.Text(); err != nil || got != "CG" { t.Fatalf("termination trace = %q, %v; want CG", got, err) }
	var retainedGrandchild *classInstance
	ctx.classInstancesMu.Lock()
	for _, instance := range ctx.classInstances { if instance != nil && instance.class != nil && instance.class.module != nil && instance.class.module.Name == "ThreeLevelGrandchild" { retainedGrandchild = instance; break } }
	ctx.classInstancesMu.Unlock()
	if retainedGrandchild == nil || retainedGrandchild.PendingHostByRefCompensations() != 1 { t.Fatalf("retained Grandchild=%v pending=%d; want one pending task", retainedGrandchild != nil, func() int { if retainedGrandchild == nil { return -1 }; return retainedGrandchild.PendingHostByRefCompensations() }()) }
	if err := ctx.RetryHostByRefCompensations(); err == nil { t.Fatal("first compensation retry unexpectedly succeeded") }
	if got := ctx.classInstanceCount(); got != 3 { t.Fatalf("graph size after failed compensation retry = %d, want 3", got) }
	if err := ctx.RetryHostByRefCompensations(); err == nil { t.Fatal("second compensation retry unexpectedly succeeded") }
	if err := ctx.RetryHostByRefCompensations(); err != nil { t.Fatalf("third compensation retry: %v", err) }
	if got, err := hostRef.value.Int64(); err != nil || got != 25 { t.Fatalf("Host value after compensation = %d, %v; want 25", got, err) }
	if hostRef.writes != 3 { t.Fatalf("Host compensation writes = %d, want 3", hostRef.writes) }
	if err := ctx.Close(); err != nil { t.Fatalf("Context.Close after compensation retry: %v", err) }
	if got := ctx.classInstanceCount(); got != 0 { t.Fatalf("registered instances after Close = %d, want 0", got) }
	if got, err := traceCell.value.Text(); err != nil || got != "CG" { t.Fatalf("lifecycle callbacks replayed during teardown: %q, %v; want CG", got, err) }
}

func TestClassInstanceReferenceSurvivesIndependentEnvironmentClose(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("terminationCount", runtime.Long(0)); err != nil {
		t.Fatalf("declare termination counter: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "CrossEnvironmentLifetimeProbe",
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
				Body: parseStatementsForContext("Value = 73"),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}

	if err := ctx.Execute(parseStatementsForContext("Dim source As CrossEnvironmentLifetimeProbe\nSet source = New CrossEnvironmentLifetimeProbe")); err != nil {
		t.Fatalf("construct and store source Class instance: %v", err)
	}
	original, err := ctx.Variables.Get("source")
	if err != nil {
		t.Fatalf("read source Class variable: %v", err)
	}
	object, err := original.Object()
	if err != nil {
		t.Fatalf("read constructed object: %v", err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("constructed object type = %T, want *classInstance", object)
	}
	initialReferences := instance.references

	receiver := NewEnvironment()
	if err := receiver.Declare("held", original, false); err != nil {
		t.Fatalf("copy object into receiving Environment: %v", err)
	}
	if got, want := instance.references, initialReferences+1; got != want {
		t.Fatalf("class instance references after receiving Environment clone = %d, want %d", got, want)
	}
	received, err := receiver.Get("held")
	if err != nil {
		t.Fatalf("read receiving Environment object: %v", err)
	}
	receivedObject, err := received.Object()
	if err != nil {
		t.Fatalf("read received object identity: %v", err)
	}
	if receivedObject != object {
		t.Fatalf("receiving Environment changed object identity: got %p, want %p", receivedObject, object)
	}

	if err := receiver.Close(); err != nil {
		t.Fatalf("close receiving Environment: %v", err)
	}
	if got, want := instance.references, initialReferences; got != want {
		t.Fatalf("class instance references after receiving Environment close = %d, want %d", got, want)
	}
	if instance.disposed {
		t.Fatal("closing receiving Environment disposed an instance still owned by the source Context")
	}
	if got, err := ctx.Evaluate(parseExpressionForContext("terminationCount")); err != nil {
		t.Fatalf("read termination count: %v", err)
	} else if count, _ := got.Int64(); count != 0 {
		t.Fatalf("Class_Terminate count after receiver close = %d, want 0", count)
	}

	if err := ctx.Execute(parseStatementsForContext("Set source = Nothing")); err != nil {
		t.Fatalf("release source Environment reference: %v", err)
	}
	if !instance.disposed {
		t.Fatal("releasing the final source reference did not dispose the class instance")
	}
	if got, err := ctx.Variables.Get("terminationCount"); err != nil {
		t.Fatalf("read final termination count: %v", err)
	} else if count, _ := got.Int64(); count != 1 {
		t.Fatalf("Class_Terminate count after final release = %d, want 1", count)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close source Context: %v", err)
	}
}

func TestClassInstanceReferenceSurvivesTwoReceivingEnvironmentsInEitherCloseOrder(t *testing.T) {
	for _, order := range []string{"left-first", "right-first"} {
		t.Run(order, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			if err := ctx.DeclareVariable("terminationCount", runtime.Long(0)); err != nil {
				t.Fatalf("declare termination counter: %v", err)
			}
			if err := ctx.RegisterClassModule(&ast.Module{
				Name: "SharedEnvironmentLifetimeProbe",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("terminationCount = terminationCount + 1")},
				},
			}); err != nil {
				t.Fatalf("register class: %v", err)
			}
			if err := ctx.Execute(parseStatementsForContext("Dim source As SharedEnvironmentLifetimeProbe\nSet source = New SharedEnvironmentLifetimeProbe")); err != nil {
				t.Fatalf("create source instance: %v", err)
			}
			source, err := ctx.Variables.Get("source")
			if err != nil {
				t.Fatalf("read source variable: %v", err)
			}
			object, err := source.Object()
			if err != nil {
				t.Fatalf("read source object: %v", err)
			}
			instance, ok := object.(*classInstance)
			if !ok {
				t.Fatalf("source object type = %T, want *classInstance", object)
			}
			left, right := NewEnvironment(), NewEnvironment()
			if err := left.Declare("held", source, false); err != nil {
				t.Fatalf("left Environment retain: %v", err)
			}
			if err := right.Declare("held", source, false); err != nil {
				t.Fatalf("right Environment retain: %v", err)
			}
			if got, want := instance.references, int64(3); got != want {
				t.Fatalf("references with three owners = %d, want %d", got, want)
			}

			first, second := left, right
			if order == "right-first" {
				first, second = right, left
			}
			if err := first.Close(); err != nil {
				t.Fatalf("close first receiver: %v", err)
			}
			if got, want := instance.references, int64(2); got != want {
				t.Fatalf("references after first receiver close = %d, want %d", got, want)
			}
			if instance.disposed {
				t.Fatal("first receiver close disposed an instance still held by two owners")
			}
			if err := second.Close(); err != nil {
				t.Fatalf("close second receiver: %v", err)
			}
			if got, want := instance.references, int64(1); got != want {
				t.Fatalf("references after second receiver close = %d, want %d", got, want)
			}
			if instance.disposed {
				t.Fatal("second receiver close disposed an instance still held by source")
			}
			if err := ctx.Execute(parseStatementsForContext("Set source = Nothing")); err != nil {
				t.Fatalf("release final source reference: %v", err)
			}
			if !instance.disposed {
				t.Fatal("final source release did not dispose the instance")
			}
			if got, err := ctx.Variables.Get("terminationCount"); err != nil {
				t.Fatalf("read termination count: %v", err)
			} else if count, _ := got.Int64(); count != 1 {
				t.Fatalf("Class_Terminate count = %d, want 1", count)
			}
			if err := ctx.Close(); err != nil {
				t.Fatalf("close source Context: %v", err)
			}
		})
	}
}

func TestEnvironmentObjectAssignmentReleasesPreviousClassAndRetainsReplacement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("terminationCount", runtime.Long(0)); err != nil {
		t.Fatalf("declare termination counter: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ReplaceableEnvironmentLifetimeProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate", Body: parseStatementsForContext("terminationCount = terminationCount + 1")},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim first As ReplaceableEnvironmentLifetimeProbe\nDim second As ReplaceableEnvironmentLifetimeProbe\nSet first = New ReplaceableEnvironmentLifetimeProbe\nSet second = New ReplaceableEnvironmentLifetimeProbe")); err != nil {
		t.Fatalf("construct source instances: %v", err)
	}
	firstValue, err := ctx.Variables.Get("first")
	if err != nil {
		t.Fatalf("read first source: %v", err)
	}
	secondValue, err := ctx.Variables.Get("second")
	if err != nil {
		t.Fatalf("read second source: %v", err)
	}
	firstObject, _ := firstValue.Object()
	secondObject, _ := secondValue.Object()
	firstInstance, firstOK := firstObject.(*classInstance)
	secondInstance, secondOK := secondObject.(*classInstance)
	if !firstOK || !secondOK || firstInstance == secondInstance {
		t.Fatalf("source instances = (%T, %T), want two distinct class instances", firstObject, secondObject)
	}
	if firstInstance.references != 1 || secondInstance.references != 1 {
		t.Fatalf("initial references = (%d, %d), want (1, 1)", firstInstance.references, secondInstance.references)
	}

	receiver := NewEnvironment()
	if err := receiver.Declare("held", firstValue, false); err != nil {
		t.Fatalf("declare receiver with first instance: %v", err)
	}
	if firstInstance.references != 2 {
		t.Fatalf("first instance references after receiver declare = %d, want 2", firstInstance.references)
	}
	if err := receiver.Assign("held", secondValue, ast.SetAssignment); err != nil {
		t.Fatalf("replace receiver object: %v", err)
	}
	if firstInstance.references != 1 {
		t.Fatalf("old instance references after replacement = %d, want source-only 1", firstInstance.references)
	}
	if firstInstance.disposed {
		t.Fatal("replacing receiver value disposed the old instance still owned by source")
	}
	if secondInstance.references != 2 {
		t.Fatalf("new instance references after replacement = %d, want 2", secondInstance.references)
	}
	held, err := receiver.Get("held")
	if err != nil {
		t.Fatalf("read replacement value: %v", err)
	}
	heldObject, err := held.Object()
	if err != nil || heldObject != secondObject {
		t.Fatalf("replacement identity = %p, err=%v; want %p", heldObject, err, secondObject)
	}
	if err := receiver.Close(); err != nil {
		t.Fatalf("close receiver: %v", err)
	}
	if secondInstance.references != 1 {
		t.Fatalf("new instance references after receiver close = %d, want source-only 1", secondInstance.references)
	}
	if firstInstance.disposed || secondInstance.disposed {
		t.Fatal("receiver teardown disposed an instance still owned by source")
	}
	if err := ctx.Execute(parseStatementsForContext("Set first = Nothing\nSet second = Nothing")); err != nil {
		t.Fatalf("release source instances: %v", err)
	}
	if !firstInstance.disposed || !secondInstance.disposed {
		t.Fatalf("final source release disposal states = (%v, %v), want both disposed", firstInstance.disposed, secondInstance.disposed)
	}
	if got, err := ctx.Variables.Get("terminationCount"); err != nil {
		t.Fatalf("read termination count: %v", err)
	} else if count, _ := got.Int64(); count != 2 {
		t.Fatalf("Class_Terminate count = %d, want 2", count)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context: %v", err)
	}
}

func TestEnvironmentReplacementRetainsCommittedValueWhenPreviousTerminateFails(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	if err := ctx.DeclareVariable("terminationAttempts", runtime.Long(0)); err != nil {
		t.Fatalf("declare termination attempts: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "RetryableReplacementLifetimeProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure,
				Name: "Class_Terminate",
				Body: parseStatementsForContext("terminationAttempts = terminationAttempts + 1: If terminationAttempts = 1 Then Err.Raise 5, \"RetryableReplacementLifetimeProbe\", \"first termination attempt fails\""),
			},
		},
	}); err != nil {
		t.Fatalf("register class: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Dim first As RetryableReplacementLifetimeProbe\nDim second As RetryableReplacementLifetimeProbe\nSet first = New RetryableReplacementLifetimeProbe\nSet second = New RetryableReplacementLifetimeProbe")); err != nil {
		t.Fatalf("construct source instances: %v", err)
	}
	firstValue, err := ctx.Variables.Get("first")
	if err != nil {
		t.Fatalf("read first source: %v", err)
	}
	secondValue, err := ctx.Variables.Get("second")
	if err != nil {
		t.Fatalf("read second source: %v", err)
	}
	firstObject, _ := firstValue.Object()
	secondObject, _ := secondValue.Object()
	firstInstance, firstOK := firstObject.(*classInstance)
	secondInstance, secondOK := secondObject.(*classInstance)
	if !firstOK || !secondOK || firstInstance == secondInstance {
		t.Fatalf("source instances = (%T, %T), want distinct class instances", firstObject, secondObject)
	}
	receiver := NewEnvironment()
	if err := receiver.Declare("held", firstValue, false); err != nil {
		t.Fatalf("declare receiver: %v", err)
	}
	if err := ctx.Execute(parseStatementsForContext("Set first = Nothing")); err != nil {
		t.Fatalf("release source's first reference: %v", err)
	}
	if firstInstance.references != 1 || firstInstance.disposed {
		t.Fatalf("first instance after source release: refs=%d disposed=%v; want receiver-only live instance", firstInstance.references, firstInstance.disposed)
	}

	replaceErr := receiver.Assign("held", secondValue, ast.SetAssignment)
	if replaceErr == nil {
		t.Fatal("replacement unexpectedly succeeded despite injected old-instance Class_Terminate failure")
	}
	if !errors.Is(replaceErr, errAssignmentCommitted) {
		t.Fatalf("replacement error = %v, want committed-assignment marker", replaceErr)
	}
	if !errors.Is(replaceErr, ErrClassTerminateFailed) {
		t.Fatalf("replacement cleanup error = %v, want ErrClassTerminateFailed", replaceErr)
	}
	if got, want := secondInstance.references, int64(2); got != want {
		t.Fatalf("replacement instance references = %d, want %d", got, want)
	}
	if !firstInstance.disposed {
		t.Fatal("first instance should complete disposal even though its first Class_Terminate attempt failed")
	}
	current, err := receiver.Get("held")
	if err != nil {
		t.Fatalf("read committed replacement: %v", err)
	}
	currentObject, err := current.Object()
	if err != nil || currentObject != secondObject {
		t.Fatalf("current value identity = %p, err=%v; want replacement %p", currentObject, err, secondObject)
	}
	if got, err := ctx.Variables.Get("terminationAttempts"); err != nil {
		t.Fatalf("read termination attempts: %v", err)
	} else if count, _ := got.Int64(); count != 1 {
		t.Fatalf("termination attempts after failed replacement cleanup = %d, want 1", count)
	}

	cell := receiver.values["held"]
	if cell == nil || len(cell.pendingObjectCleanup) != 1 || cell.pendingObjectCleanupInFlight != 0 {
		t.Fatalf("pending old-value cleanup before Close = (cell=%v, queued=%d, in-flight=%d), want (present, 1, 0)", cell != nil, len(cell.pendingObjectCleanup), cell.pendingObjectCleanupInFlight)
	}
	owner := receiver.objectReferenceOwnerToken()
	if closed, outstanding := owner.Status(); closed || outstanding != 2 {
		t.Fatalf("receiver owner before Close = (closed=%v, outstanding=%d), want (false, 2: pending old lease + current replacement lease)", closed, outstanding)
	}
	if err := receiver.Close(); err != nil {
		t.Fatalf("receiver Close retrying old cleanup and releasing replacement: %v", err)
	}
	if got, err := ctx.Variables.Get("terminationAttempts"); err != nil {
		t.Fatalf("read termination attempts after retry: %v", err)
	} else if count, _ := got.Int64(); count != 1 {
		t.Fatalf("termination attempts after receiver cleanup = %d, want 1 (Class_Terminate is one-shot)", count)
	}
	if secondInstance.disposed {
		t.Fatal("receiver Close disposed the replacement while the source still owns it")
	}
	if len(cell.pendingObjectCleanup) != 0 || cell.pendingObjectCleanupInFlight != 0 || cell.hasPendingCleanupObligations() {
		t.Fatalf("pending cleanup after successful Close = (queued=%d, in-flight=%d), want zero", len(cell.pendingObjectCleanup), cell.pendingObjectCleanupInFlight)
	}
	if closed, outstanding := owner.Status(); !closed || outstanding != 0 {
		t.Fatalf("receiver owner after Close = (closed=%v, outstanding=%d), want (true, 0)", closed, outstanding)
	}
	if err := receiver.Close(); err != nil {
		t.Fatalf("repeated receiver Close should be idempotent: %v", err)
	}
	if len(cell.pendingObjectCleanup) != 0 || cell.pendingObjectCleanupInFlight != 0 {
		t.Fatalf("repeated Close recreated cleanup obligations: queued=%d in-flight=%d", len(cell.pendingObjectCleanup), cell.pendingObjectCleanupInFlight)
	}
	if err := ctx.Execute(parseStatementsForContext("Set second = Nothing")); err != nil {
		t.Fatalf("release source's second reference: %v", err)
	}
	if !secondInstance.disposed {
		t.Fatal("final source release did not dispose the replacement")
	}
	if got, err := ctx.Variables.Get("terminationAttempts"); err != nil {
		t.Fatalf("read final termination attempts: %v", err)
	} else if count, _ := got.Int64(); count != 2 {
		t.Fatalf("final termination attempts = %d, want 2 (one per instance)", count)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close Context: %v", err)
	}
}

type reentrantCleanupProbe struct {
	onClose func() error
}

func (p *reentrantCleanupProbe) RetainObjectReference() (runtime.ObjectReferenceLease, error) {
	return &reentrantCleanupProbeLease{onClose: p.onClose}, nil
}

type reentrantCleanupProbeLease struct {
	onClose func() error
	closed  bool
}

func (l *reentrantCleanupProbeLease) Close() error {
	if l.closed {
		return nil
	}
	if l.onClose != nil {
		if err := l.onClose(); err != nil {
			return err
		}
	}
	l.closed = true
	return nil
}

func TestVariableCleanupPreservesReentrantObligationsAfterDetachedBatch(t *testing.T) {
	env := NewEnvironment()
	cell := &variable{name: "reentrant", ownerEnvironment: env}
	var freshOwned runtime.Variant
	freshReleaseCount := 0
	freshObject := &reentrantCleanupProbe{}
	freshObject.onClose = func() error {
		freshReleaseCount++
		return nil
	}
	var err error
	freshOwned, err = cloneEnvironmentOwnedObjectReferences(env, runtime.ObjectValue(freshObject))
	if err != nil {
		t.Fatalf("prepare reentrant cleanup obligation: %v", err)
	}

	triggerReleaseCount := 0
	triggerObject := &reentrantCleanupProbe{}
	triggerObject.onClose = func() error {
		triggerReleaseCount++
		// Simulate a Host callback that re-enters this variable's owner and
		// registers a new obligation while the current batch is detached.
		cell.pendingObjectCleanup = append(cell.pendingObjectCleanup, freshOwned)
		return nil
	}
	triggerOwned, err := cloneEnvironmentOwnedObjectReferences(env, runtime.ObjectValue(triggerObject))
	if err != nil {
		t.Fatalf("prepare initial cleanup obligation: %v", err)
	}
	cell.pendingObjectCleanup = append(cell.pendingObjectCleanup, triggerOwned)

	if err := cell.retryObjectCleanup(); err != nil {
		t.Fatalf("retry detached cleanup batch: %v", err)
	}
	if triggerReleaseCount != 1 {
		t.Fatalf("trigger Release count = %d, want 1", triggerReleaseCount)
	}
	if freshReleaseCount != 0 {
		t.Fatalf("reentrant Release ran in the detached batch: count=%d, want 0", freshReleaseCount)
	}
	if len(cell.pendingObjectCleanup) != 1 || cell.pendingObjectCleanupInFlight != 0 {
		t.Fatalf("reentrant obligation after first pass = (queued=%d, in-flight=%d), want (1, 0)", len(cell.pendingObjectCleanup), cell.pendingObjectCleanupInFlight)
	}
	if !cell.hasPendingCleanupObligations() {
		t.Fatal("freshly registered cleanup obligation was lost")
	}
	if closed, outstanding := env.objectReferenceOwnerToken().Status(); closed || outstanding != 1 {
		t.Fatalf("owner status after first pass = (closed=%v, outstanding=%d), want (false, 1)", closed, outstanding)
	}

	if err := cell.retryObjectCleanup(); err != nil {
		t.Fatalf("retry reentrant cleanup obligation: %v", err)
	}
	if freshReleaseCount != 1 {
		t.Fatalf("fresh Release count after second pass = %d, want 1", freshReleaseCount)
	}
	if len(cell.pendingObjectCleanup) != 0 || cell.pendingObjectCleanupInFlight != 0 || cell.hasPendingCleanupObligations() {
		t.Fatalf("cleanup diagnostics after second pass = (queued=%d, in-flight=%d), want zero", len(cell.pendingObjectCleanup), cell.pendingObjectCleanupInFlight)
	}
	if closed, outstanding := env.objectReferenceOwnerToken().Status(); closed || outstanding != 0 {
		t.Fatalf("owner status after second pass = (closed=%v, outstanding=%d), want (false, 0)", closed, outstanding)
	}
	if err := env.Close(); err != nil {
		t.Fatalf("close test Environment: %v", err)
	}
}
