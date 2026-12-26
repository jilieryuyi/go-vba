package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"reflect"
	"strings"
	"testing"
)

// Source: internal/interpreter/class_initialize_cleanup_panic_aggregate_test.go
type constructorRollbackPanicState struct {
	closeAttempts int
	successful    int
}

type constructorRollbackPanicObject struct {
	state  *constructorRollbackPanicState
	closed bool
}

func (o *constructorRollbackPanicObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &constructorRollbackPanicObject{state: o.state}, nil
}

func (o *constructorRollbackPanicObject) Close() error {
	if o == nil || o.closed {
		return nil
	}
	o.state.closeAttempts++
	if o.state.closeAttempts == 1 {
		panic("transient constructor rollback Release panic")
	}
	o.closed = true
	o.state.successful++
	return nil
}

// Constructor rollback must contain a panic from an owned Host Release,
// retain the failed instance for Context.Close, and preserve both the
// Class_Initialize panic and the cleanup panic in the returned error chain.
func TestClassInitializePanicAndRollbackReleasePanicAreBothPreserved(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &constructorRollbackPanicState{}
	if err := ctx.DeclareVariable("rollbackPanicSource", runtime.ObjectValue(&constructorRollbackPanicObject{state: state})); err != nil {
		t.Fatalf("declare source object: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("PanicDuringConstructorInitialize", func([]runtime.Variant) (runtime.Variant, error) {
		panic("injected Class_Initialize panic")
	}); err != nil {
		t.Fatalf("register initializer callback: %v", err)
	}
	terminateCalls := 0
	if err := ctx.RegisterBuiltinFunction("MarkConstructorRollbackPanicTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		terminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register terminator callback: %v", err)
	}
	classModule := &ast.Module{
		Name: "ConstructorRollbackPanicProbe",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{
				Name: "mObject",
				Type: &ast.TypeReference{Name: "Object", IsObject: true},
			}}},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("Set mObject = rollbackPanicSource\nPanicDuringConstructorInitialize()")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkConstructorRollbackPanicTerminate()")},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}

	_, constructionErr := ctx.Evaluate(parseExpressionForContext("New ConstructorRollbackPanicProbe"))
	if !errors.Is(constructionErr, ErrClassInitializeFailed) {
		t.Fatalf("construction error = %v, want ErrClassInitializeFailed", constructionErr)
	}
	if constructionErr == nil || !strings.Contains(constructionErr.Error(), "injected Class_Initialize panic") {
		t.Fatalf("construction error = %v, want original initializer panic detail", constructionErr)
	}
	if !strings.Contains(constructionErr.Error(), "transient constructor rollback Release panic") {
		t.Fatalf("construction error = %v, want rollback cleanup panic detail", constructionErr)
	}
	if !strings.Contains(constructionErr.Error(), "cleanup failed construction") {
		t.Fatalf("construction error = %v, want cleanup failure context", constructionErr)
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after failed rollback = %d, want 1 retryable instance", got)
	}
	instance := ctx.snapshotClassInstances()[0]
	if instance.disposed || instance.initialized || instance.terminationDone {
		t.Fatalf("failed instance lifecycle state: disposed=%v initialized=%v terminationDone=%v",
			instance.disposed, instance.initialized, instance.terminationDone)
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate calls after failed initialization = %d, want 0", terminateCalls)
	}
	if state.closeAttempts != 1 || state.successful != 0 {
		t.Fatalf("rollback Close attempts=%d successful=%d, want 1 and 0", state.closeAttempts, state.successful)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("Context.Close should retry retained constructor cleanup: %v", err)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after retry = %d, want 0", got)
	}
	if state.successful != 2 {
		t.Fatalf("successful Host reference closes = %d, want class field and caller reference", state.successful)
	}
	if terminateCalls != 0 {
		t.Fatalf("Class_Terminate calls after rollback retry = %d, want 0", terminateCalls)
	}
}

// Source: internal/interpreter/class_initialize_failure_contract_test.go
func TestClassInitializeFailureHasTypedErrorAndDoesNotRunTerminate(t *testing.T) {
	tests := []struct {
		name       string
		panicValue any
		returnErr  error
	}{
		{name: "returned error", returnErr: errors.New("initializer returned failure")},
		{name: "panic", panicValue: "initializer panic"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
			terminateCalls := 0
			if err := ctx.RegisterBuiltinFunction("FailInitialization", func([]runtime.Variant) (runtime.Variant, error) {
				if test.panicValue != nil {
					panic(test.panicValue)
				}
				return runtime.Empty(), test.returnErr
			}); err != nil {
				t.Fatal(err)
			}
			if err := ctx.RegisterBuiltinFunction("MarkUnexpectedTerminate", func([]runtime.Variant) (runtime.Variant, error) {
				terminateCalls++
				return runtime.Empty(), nil
			}); err != nil {
				t.Fatal(err)
			}
			if err := ctx.RegisterClassModule(&ast.Module{
				Name: "InitializationFailureContract",
				Kind: ast.ClassModule,
				Declarations: []ast.Declaration{
					&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
						Body: parseStatementsForContext("FailInitialization()")},
					&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
						Body: parseStatementsForContext("MarkUnexpectedTerminate()")},
				},
			}); err != nil {
				t.Fatal(err)
			}

			_, err := ctx.Evaluate(parseExpressionForContext("New InitializationFailureContract"))
			if !errors.Is(err, ErrClassInitializeFailed) {
				t.Fatalf("construction error = %v, want ErrClassInitializeFailed", err)
			}
			if test.returnErr != nil && !errors.Is(err, test.returnErr) {
				t.Fatalf("construction error = %v, want original initializer error in chain", err)
			}
			if test.panicValue != nil && !strings.Contains(err.Error(), "Class_Initialize panicked") {
				t.Fatalf("construction error = %v, want contained panic detail", err)
			}
			if terminateCalls != 0 {
				t.Fatalf("Class_Terminate calls after failed initialization = %d, want 0", terminateCalls)
			}
			if got := len(ctx.snapshotClassInstances()); got != 0 {
				t.Fatalf("fully rolled-back failed construction left %d registered instances", got)
			}
			if closeErr := ctx.Close(); closeErr != nil {
				t.Fatalf("close context after failed construction: %v", closeErr)
			}
		})
	}
}

// Source: internal/interpreter/class_initialize_multi_cleanup_failure_test.go
type typedCleanupFailure struct {
	resource string
}

func (e *typedCleanupFailure) Error() string {
	return e.resource + " Release failed"
}

var (
	errCleanupFieldA = &typedCleanupFailure{resource: "field A"}
	errCleanupFieldB = errors.New("field B Release failed")
	errCleanupStaticA = errors.New("Static A Release failed")
	errCleanupStaticB = errors.New("Static B Release failed")
)

type multiCauseReleaseState struct {
	attempts map[string]int
	order []string
	causes map[string]error
	panicOnce map[string]bool
}

type multiCauseReleaseObject struct {
	state *multiCauseReleaseState
	name string
}

func (o *multiCauseReleaseObject) CloneAutomationObjectReference() (runtime.Object, error) {
	return &multiCauseReleaseObject{state: o.state, name: o.name}, nil
}

func (o *multiCauseReleaseObject) Close() error {
	o.state.attempts[o.name]++
	o.state.order = append(o.state.order, o.name)
	if o.state.panicOnce[o.name] {
		delete(o.state.panicOnce, o.name)
		panic(o.name + " Release panic")
	}
	if cause := o.state.causes[o.name]; cause != nil {
		delete(o.state.causes, o.name)
		return cause
	}
	return nil
}

// A constructor rollback can encounter several independent Host Release
// failures. Every environment must still be visited, and only failed cells
// must remain owned for the subsequent context teardown retry.
func TestFailedClassInitializeAggregatesMultipleOwnedReferenceCleanupFailures(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	state := &multiCauseReleaseState{
		attempts: make(map[string]int),
		causes: map[string]error{
			"fieldA": errCleanupFieldA,
			"fieldB": errCleanupFieldB,
			"staticA": errCleanupStaticA,
		},
		panicOnce: map[string]bool{"staticB": true},
	}
	sources := []struct {
		variable string
		name     string
	}{
		{variable: "sourceFieldA", name: "fieldA"},
		{variable: "sourceFieldB", name: "fieldB"},
		{variable: "sourceStaticA", name: "staticA"},
		{variable: "sourceStaticB", name: "staticB"},
	}
	for _, source := range sources {
		if err := ctx.DeclareVariable(source.variable, runtime.ObjectValue(&multiCauseReleaseObject{
			state: state,
			name: source.name,
		})); err != nil {
			t.Fatalf("declare %s: %v", source.variable, err)
		}
	}

	objectType := &ast.TypeReference{Name: "Object", IsObject: true}
	classModule := &ast.Module{
		Name: "MultipleConstructorCleanupFailures",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{
				{Name: "fieldA", Type: objectType},
				{Name: "fieldB", Type: objectType},
			}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "KeepStaticA",
				Parameters: []*ast.Parameter{{Name: "item", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Static held As Object\nSet held = item"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "KeepStaticB",
				Parameters: []*ast.Parameter{{Name: "item", Type: objectType, Passing: ast.ByVal}},
				Body: parseStatementsForContext("Static held As Object\nSet held = item"),
			},
			&ast.ProcedureDeclaration{
				Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext(
					"Set fieldA = sourceFieldA\n" +
						"Set fieldB = sourceFieldB\n" +
						"KeepStaticA sourceStaticA\n" +
						"KeepStaticB sourceStaticB\n" +
						"missingVariable = 1",
				),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatalf("register class: %v", err)
	}

	_, constructionErr := ctx.Evaluate(parseExpressionForContext("New MultipleConstructorCleanupFailures"))
	if constructionErr == nil {
		t.Fatal("construction unexpectedly succeeded")
	}
	if !strings.Contains(constructionErr.Error(), "staticB Release panic") {
		t.Errorf("construction error = %v, want panic detail from Static B Release", constructionErr)
	}
	if !errors.Is(constructionErr, ErrClassInitializeFailed) {
		t.Fatalf("construction error = %v, want ErrClassInitializeFailed", constructionErr)
	}
	var typedCause *typedCleanupFailure
	if !errors.As(constructionErr, &typedCause) || typedCause == nil || typedCause.resource != "field A" {
		t.Errorf("errors.As(constructionErr) = %#v, want typed field A cleanup failure", typedCause)
	}
	for name, cause := range map[string]error{
		"fieldA": errCleanupFieldA,
		"fieldB": errCleanupFieldB,
		"staticA": errCleanupStaticA,
		} {
		if !errors.Is(constructionErr, cause) {
			t.Errorf("construction error = %v, want errors.Is for %s cause", constructionErr, name)
		}
	}
	if got, want := state.order, []string{"staticB", "staticA", "fieldB", "fieldA"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rollback cleanup order = %v, want %v", got, want)
	}
	for _, source := range sources {
		if got := state.attempts[source.name]; got != 1 {
			t.Errorf("rollback attempts for %s = %d, want 1", source.name, got)
		}
	}
	if got := ctx.classInstanceCount(); got != 1 {
		t.Fatalf("registered instances after partial rollback = %d, want 1 retryable instance", got)
	}

	state.order = nil
	if err := ctx.Close(); err != nil {
		t.Fatalf("context Close should retry every failed cleanup obligation: %v", err)
	}
	if got := ctx.classInstanceCount(); got != 0 {
		t.Fatalf("registered instances after context retry = %d, want 0", got)
	}
	// Static procedure arguments and Static locals are independent owned
	// snapshots of the same source object. Rollback releases both snapshots;
	// Context.Close then retries the failed snapshot and releases the original
	// source variable. Field assignments have one class-field snapshot plus
	// the original source variable, so their total is one attempt lower.
	wantAttempts := map[string]int{
		"fieldA":  3,
		"fieldB":  3,
		"staticA": 4,
		"staticB": 4,
	}
	for _, source := range sources {
		if got, want := state.attempts[source.name], wantAttempts[source.name]; got != want {
			t.Errorf("total attempts for %s = %d, want %d for independent source, activation/Static, and retry owners (all attempts=%v; remaining causes=%v)", source.name, got, want, state.attempts, state.causes)
		}
	}
	if got, want := state.order, []string{
		"staticB", "staticB", "staticA", "staticA", "fieldB", "fieldA",
		"staticB", "staticA", "fieldB", "fieldA",
	}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order across rollback and caller teardown = %v, want %v", got, want)
	}
}

// Source: internal/interpreter/class_initialize_nested_child_failure_test.go
func TestNestedClassInitializeFailureRollsBackBothConstructors(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	childCause := errors.New("nested child initialization failed")
	var childTerminateCalls, outerTerminateCalls int
	if err := ctx.RegisterBuiltinFunction("FailNestedChildInitialize", func([]runtime.Variant) (runtime.Variant, error) {
		return runtime.Empty(), childCause
	}); err != nil {
		t.Fatalf("register child failure callback: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkNestedFailureChildTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		childTerminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register child terminate marker: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("MarkNestedFailureOuterTerminate", func([]runtime.Variant) (runtime.Variant, error) {
		outerTerminateCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register outer terminate marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "ChildWithFailingInitialize",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("FailNestedChildInitialize()")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkNestedFailureChildTerminate()")},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("ConstructFailingNestedChild", func([]runtime.Variant) (runtime.Variant, error) {
		_, err := ctx.Evaluate(parseExpressionForContext("New ChildWithFailingInitialize"))
		return runtime.Empty(), err
	}); err != nil {
		t.Fatalf("register nested constructor callback: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "OuterWithFailingNestedChild",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("ConstructFailingNestedChild()")},
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkNestedFailureOuterTerminate()")},
		},
	}); err != nil {
		t.Fatalf("register outer class: %v", err)
	}

	_, err := ctx.Evaluate(parseExpressionForContext("New OuterWithFailingNestedChild"))
	if !errors.Is(err, ErrClassInitializeFailed) {
		t.Fatalf("construction error = %v, want ErrClassInitializeFailed", err)
	}
	if !errors.Is(err, childCause) {
		t.Fatalf("construction error = %v, want nested child cause preserved", err)
	}
	if got := len(ctx.snapshotClassInstances()); got != 0 {
		t.Fatalf("registered instances after nested constructor rollback = %d, want 0", got)
	}
	if childTerminateCalls != 0 {
		t.Fatalf("failed child Class_Terminate calls = %d, want 0", childTerminateCalls)
	}
	if outerTerminateCalls != 0 {
		t.Fatalf("failed outer Class_Terminate calls = %d, want 0", outerTerminateCalls)
	}
	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after nested constructor failure: %v", err)
	}
}

// Source: internal/interpreter/class_initialize_nested_construction_failure_test.go
func TestFailedClassInitializeRetainsNestedInstanceForContextTeardown(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	initCause := errors.New("outer initialization failed")
	var childTerminationCalls int
	if err := ctx.RegisterBuiltinFunction("MarkNestedChildTermination", func([]runtime.Variant) (runtime.Variant, error) {
		childTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register child terminator marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "NestedChildFromInitialize",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkNestedChildTermination()")},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("CreateNestedChildThenFail", func([]runtime.Variant) (runtime.Variant, error) {
		if _, err := ctx.Evaluate(parseExpressionForContext("New NestedChildFromInitialize")); err != nil {
			return runtime.Empty(), err
		}
		return runtime.Empty(), initCause
	}); err != nil {
		t.Fatalf("register failing initializer callback: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "OuterInitializationFailure",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("CreateNestedChildThenFail()")},
		},
	}); err != nil {
		t.Fatalf("register outer class: %v", err)
	}

	_, constructionErr := ctx.Evaluate(parseExpressionForContext("New OuterInitializationFailure"))
	if !errors.Is(constructionErr, initCause) {
		t.Fatalf("construction error = %v, want original initializer error", constructionErr)
	}
	if len(ctx.classInstances) != 1 {
		t.Fatalf("registered instances after failed outer construction = %d, want only nested child", len(ctx.classInstances))
	}
	child := ctx.classInstances[0]
	if child.className() != "NestedChildFromInitialize" {
		t.Fatalf("retained instance = %s, want NestedChildFromInitialize", child.className())
	}
	if child.disposed {
		t.Fatal("nested child was disposed as part of the failed parent's rollback")
	}
	if childTerminationCalls != 0 {
		t.Fatalf("child terminator ran before context teardown = %d, want 0", childTerminationCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after failed nested construction: %v", err)
	}
	if !ctx.closed || len(ctx.classInstances) != 0 {
		t.Fatalf("context teardown incomplete: closed=%v registered=%d", ctx.closed, len(ctx.classInstances))
	}
	if childTerminationCalls != 1 {
		t.Fatalf("nested child Class_Terminate calls = %d, want exactly 1", childTerminationCalls)
	}
}

// Source: internal/interpreter/class_initialize_nested_panic_rollback_test.go
func TestPanickingClassInitializeRetainsNestedInstanceForContextTeardown(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	var childTerminationCalls int
	if err := ctx.RegisterBuiltinFunction("MarkPanicNestedChildTermination", func([]runtime.Variant) (runtime.Variant, error) {
		childTerminationCalls++
		return runtime.Empty(), nil
	}); err != nil {
		t.Fatalf("register child terminator marker: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "NestedChildFromPanickingInitialize",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Terminate",
				Body: parseStatementsForContext("MarkPanicNestedChildTermination()")},
		},
	}); err != nil {
		t.Fatalf("register child class: %v", err)
	}
	if err := ctx.RegisterBuiltinFunction("CreateNestedChildThenPanic", func([]runtime.Variant) (runtime.Variant, error) {
		if _, err := ctx.Evaluate(parseExpressionForContext("New NestedChildFromPanickingInitialize")); err != nil {
			return runtime.Empty(), err
		}
		panic("outer initializer panic")
	}); err != nil {
		t.Fatalf("register panicking initializer callback: %v", err)
	}
	if err := ctx.RegisterClassModule(&ast.Module{
		Name: "OuterPanickingInitialization",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{Kind: ast.SubProcedure, Name: "Class_Initialize",
				Body: parseStatementsForContext("CreateNestedChildThenPanic()")},
		},
	}); err != nil {
		t.Fatalf("register outer class: %v", err)
	}

	_, constructionErr := ctx.Evaluate(parseExpressionForContext("New OuterPanickingInitialization"))
	if !errors.Is(constructionErr, ErrClassInitializeFailed) {
		t.Fatalf("construction error = %v, want ErrClassInitializeFailed", constructionErr)
	}
	if constructionErr == nil || !strings.Contains(constructionErr.Error(), "outer initializer panic") {
		t.Fatalf("construction error = %v, want panic detail", constructionErr)
	}
	instances := ctx.snapshotClassInstances()
	if len(instances) != 1 {
		t.Fatalf("registered instances after failed outer construction = %d, want only nested child", len(instances))
	}
	if instances[0].className() != "NestedChildFromPanickingInitialize" {
		t.Fatalf("retained instance = %s, want NestedChildFromPanickingInitialize", instances[0].className())
	}
	if instances[0].isDisposed() {
		t.Fatal("nested child was disposed by failed parent's rollback")
	}
	if childTerminationCalls != 0 {
		t.Fatalf("nested child terminator ran before context teardown = %d, want 0", childTerminationCalls)
	}

	if err := ctx.Close(); err != nil {
		t.Fatalf("close context after panicking nested construction: %v", err)
	}
	if childTerminationCalls != 1 {
		t.Fatalf("nested child Class_Terminate calls = %d, want exactly 1", childTerminationCalls)
	}
	if got := len(ctx.snapshotClassInstances()); got != 0 {
		t.Fatalf("registered class instances after context teardown = %d, want 0", got)
	}
}
