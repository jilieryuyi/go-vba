package interpreter

import (
	"errors"
	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/runtime"
	"github.com/jilieryuyi/go-vba/internal/semantic"
	"strings"
	"testing"
	"time"
)

// Source: internal/interpreter/class_byref_indexed_test.go
func TestClassMethodByRefIndexedProperty(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	valueClass := &ast.Module{
		Name: "IndexedValue",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access:     ast.PublicAccess,
				Kind:       ast.PropertyGetProcedure,
				Name:       "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType,
				Body:       parseStatementsForContext("Item = mValue + index"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.PropertyLetProcedure,
				Name:   "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = value - index"),
			},
		},
	}
	serviceClass := &ast.Module{
		Name: "IndexedRefService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind:   ast.SubProcedure,
				Name:   "Increment",
				Parameters: []*ast.Parameter{
					{Name: "target", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("target = target + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(valueClass); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(serviceClass); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New IndexedValue"))
	if err != nil {
		t.Fatal(err)
	}
	service, err := ctx.Evaluate(parseExpressionForContext("New IndexedRefService"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("value", value); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", service); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("service.Increment(value.Item(2))")); err != nil {
		t.Fatal(err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("value.Item(2)"))
	if err != nil {
		t.Fatal(err)
	}
	converted, err := runtime.Convert(result, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := converted.Int64(); number != 3 {
		t.Fatalf("ByRef indexed property write-back = %v, want 3", result)
	}
}

// Two independently resolved indexed-property l-values that designate the
// same receiver/member/index must behave as aliases when forwarded through
// another procedure frame. Each proxy read must observe writes performed
// through the other proxy.
func TestClassMethodByRefForwardsAliasedIndexedPropertyArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	valueClass := &ast.Module{
		Name: "AliasedIndexedValue",
			Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{{Name: "index", Type: longType, Passing: ast.ByVal}},
				ReturnType: longType,
				Body: parseStatementsForContext("Item = mValue + index"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Item",
				Parameters: []*ast.Parameter{
					{Name: "index", Type: longType, Passing: ast.ByVal},
					{Name: "value", Type: longType, Passing: ast.ByVal},
				},
				Body: parseStatementsForContext("mValue = value - index"),
			},
		},
	}
	serviceClass := &ast.Module{
		Name: "AliasedIndexedValueService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "MutateAliases",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = first + second"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "ForwardAliases",
				Parameters: []*ast.Parameter{
					{Name: "left", Type: longType, Passing: ast.ByRef},
					{Name: "right", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("MutateAliases left, right"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "ForwardOuterAliases",
				Parameters: []*ast.Parameter{
					{Name: "outerLeft", Type: longType, Passing: ast.ByRef},
					{Name: "outerRight", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("ForwardAliases outerLeft, outerRight"),
			},
		},
	}
	if err := ctx.RegisterClassModule(valueClass); err != nil {
		t.Fatalf("register indexed value class: %v", err)
	}
	if err := ctx.RegisterClassModule(serviceClass); err != nil {
		t.Fatalf("register service class: %v", err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New AliasedIndexedValue"))
	if err != nil {
		t.Fatal(err)
	}
	service, err := ctx.Evaluate(parseExpressionForContext("New AliasedIndexedValueService"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("value", value); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", service); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("service.ForwardOuterAliases(value.Item(2), value.Item(2))")); err != nil {
		current, readErr := ctx.Evaluate(parseExpressionForContext("value.Item(2)"))
		t.Fatalf("forward aliased indexed-property arguments: %v (property value after failure=%v, read error=%v; outer call forwards the same indexed l-value through two ByRef frames)", err, current, readErr)
	}
	got, err := ctx.Evaluate(parseExpressionForContext("value.Item(2)"))
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := got.Int64(); numberErr != nil || number != 6 {
		t.Fatalf("indexed property value = %v, %v; want 6 after both ByRef aliases observe each other's writes", got, numberErr)
	}
}

// Source: internal/interpreter/class_byref_lvalue_test.go
func TestClassByRefWritesBackToPropertyAndArrayElement(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	boxClass := &ast.Module{
		Name: "ReferenceBox",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Access: ast.PrivateAccess, Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: longType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyGetProcedure, Name: "Value",
				ReturnType: longType,
				Body:       parseStatementsForContext("Value = mValue"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.PropertyLetProcedure, Name: "Value",
				Parameters: []*ast.Parameter{{Name: "value", Type: longType, Passing: ast.ByVal}},
				Body:       parseStatementsForContext("mValue = value"),
			},
		},
	}
	serviceClass := &ast.Module{
		Name: "ReferenceService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "Increment",
				Parameters: []*ast.Parameter{{Name: "target", Type: longType, Passing: ast.ByRef}},
				Body:       parseStatementsForContext("target = target + 1"),
			},
		},
	}
	if err := ctx.RegisterClassModule(boxClass); err != nil {
		t.Fatal(err)
	}
	if err := ctx.RegisterClassModule(serviceClass); err != nil {
		t.Fatal(err)
	}
	box, err := ctx.Evaluate(parseExpressionForContext("New ReferenceBox"))
	if err != nil {
		t.Fatal(err)
	}
	service, err := ctx.Evaluate(parseExpressionForContext("New ReferenceService"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("box", box); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", service); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("service.Increment(box.Value)")); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("box.Value"))
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := value.Int64(); number != 1 {
		t.Fatalf("ByRef property write-back = %v, want 1", value)
	}
	items := runtime.Array([]runtime.Variant{runtime.Long(10)})
	if err := ctx.DeclareVariable("items", items); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("service.Increment(items(0))")); err != nil {
		t.Fatal(err)
	}
	updated, err := ctx.Resolve("items")
	if err != nil {
		t.Fatal(err)
	}
	elements, err := updated.Elements()
	if err != nil {
		t.Fatal(err)
	}
	converted, err := runtime.Convert(elements[0], runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := converted.Int64(); number != 11 {
		t.Fatalf("ByRef array element write-back = %v, want 11", elements[0])
	}
}

func TestClassMethodParamArrayBindsToVariantArray(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	classModule := &ast.Module{
		Name: "ParamArrayService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.FunctionProcedure, Name: "SumThree",
				Parameters: []*ast.Parameter{{Name: "values", Type: &ast.TypeReference{Name: "Variant", IsVariant: true}, Passing: ast.ByVal, ParamArray: true, IsArray: true}},
				ReturnType: longType,
				Body:       parseStatementsForContext("SumThree = values(0) + values(1) + values(2)"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	service, err := ctx.Evaluate(parseExpressionForContext("New ParamArrayService"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", service); err != nil {
		t.Fatal(err)
	}
	result, err := ctx.Evaluate(parseExpressionForContext("service.SumThree(2, 3, 4)"))
	if err != nil {
		t.Fatal(err)
	}
	converted, err := runtime.Convert(result, runtime.LongKind)
	if err != nil {
		t.Fatal(err)
	}
	if number, _ := converted.Int64(); number != 9 {
		t.Fatalf("ParamArray result = %v, want 9", converted)
	}
}

func TestHostClassMethodByRefPreservesFixedStringMetadata(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	stringType := &ast.TypeReference{Name: "String"}
	fixedStringType := &ast.TypeReference{Name: "String", FixedLength: parseExpressionForContext("2")}
	classModule := &ast.Module{
		Name: "HostByRefFixedString",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.VariableDeclaration{Variables: []*ast.VariableDeclarator{{Name: "mValue", Type: stringType}}},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.SubProcedure,
				Name: "Capture",
				Parameters: []*ast.Parameter{{Name: "value", Type: fixedStringType, Passing: ast.ByRef}},
				Body: parseStatementsForContext("mValue = value"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess,
				Kind: ast.PropertyGetProcedure,
				Name: "Value",
				ReturnType: stringType,
				Body: parseStatementsForContext("Value = mValue"),
			},
		},
	}
	if err := ctx.RegisterClassModule(classModule); err != nil {
		t.Fatal(err)
	}
	value, err := ctx.Evaluate(parseExpressionForContext("New HostByRefFixedString"))
	if err != nil {
		t.Fatal(err)
	}
	object, err := value.Object()
	if err != nil {
		t.Fatal(err)
	}
	instance, ok := object.(*classInstance)
	if !ok {
		t.Fatalf("class instance type = %T", object)
	}
	if _, err := instance.InvokeMember("Capture", []runtime.Variant{runtime.String("ABCDE")}); err != nil {
		t.Fatalf("host class method invocation: %v", err)
	}
	got, err := instance.ReadMember("Value")
	if err != nil {
		t.Fatal(err)
	}
	text, err := got.Text()
	if err != nil {
		t.Fatal(err)
	}
	if text != "AB" {
		t.Fatalf("ByRef class method argument = %q, want %q", text, "AB")
	}
}

func TestClassMethodByRefForwardsAliasedArrayElementArguments(t *testing.T) {
	ctx := NewEvaluationContext(semantic.ModuleOptions{Explicit: true})
	longType := &ast.TypeReference{Name: "Long"}
	serviceClass := &ast.Module{
		Name: "AliasedArrayElementService",
		Kind: ast.ClassModule,
		Declarations: []ast.Declaration{
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "MutateAliases",
				Parameters: []*ast.Parameter{
					{Name: "first", Type: longType, Passing: ast.ByRef},
					{Name: "second", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("first = first + 1\nsecond = first + second"),
			},
			&ast.ProcedureDeclaration{
				Access: ast.PublicAccess, Kind: ast.SubProcedure, Name: "ForwardAliases",
				Parameters: []*ast.Parameter{
					{Name: "left", Type: longType, Passing: ast.ByRef},
					{Name: "right", Type: longType, Passing: ast.ByRef},
				},
				Body: parseStatementsForContext("MutateAliases left, right"),
			},
		},
	}
	if err := ctx.RegisterClassModule(serviceClass); err != nil {
		t.Fatalf("register service class: %v", err)
	}
	service, err := ctx.Evaluate(parseExpressionForContext("New AliasedArrayElementService"))
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("service", service); err != nil {
		t.Fatal(err)
	}
	if err := ctx.DeclareVariable("items", runtime.Array([]runtime.Variant{runtime.Long(2)})); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Execute(parseStatementsForContext("service.ForwardAliases(items(0), items(0))")); err != nil {
		t.Fatalf("forward aliased array-element arguments: %v", err)
	}
	items, err := ctx.Resolve("items")
	if err != nil {
		t.Fatal(err)
	}
	element, err := items.ArrayAt([]int64{0})
	if err != nil {
		t.Fatal(err)
	}
	if number, numberErr := element.Int64(); numberErr != nil || number != 6 {
		t.Fatalf("array element = %v, %v; want 6 after both ByRef aliases observe each other's writes", element, numberErr)
	}
}

// Source: internal/interpreter/class_byref_recovery_batch_lease_isolation_test.go
func TestBatchByRefRecoveryKeepsOnlyLeaseWhoseReleaseFailed(t *testing.T) {
	firstReleaseFailure := errors.New("first lease release failed")
	first := &releaseRetryRecoveryReference{
		value: runtime.Long(101),
		releaseFailure: firstReleaseFailure,
	}
	second := &releaseRetryRecoveryReference{value: runtime.Long(202)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "BatchRecoveryLeaseRelease"}},
		pendingByRefRecovery: []*hostByRefRecovery{
			{
				id: 1, argumentIndex: 0, reference: first, original: runtime.Long(11),
				status: HostByRefCompensationFailed,
				failureKind: HostByRefCompensationFailureWriteError,
				recoveryLease: first,
			},
			{
				id: 2, argumentIndex: 1, reference: second, original: runtime.Long(22),
				status: HostByRefCompensationFailed,
				failureKind: HostByRefCompensationFailureWriteError,
				recoveryLease: second,
			},
		},
		nextByRefRecoveryID: 2,
	}

	err := instance.RetryHostByRefCompensation()
	if !errors.Is(err, firstReleaseFailure) {
		t.Fatalf("batch recovery error = %v, want first lease release failure", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID != 1 {
		t.Fatalf("remaining tasks after partial batch completion = %+v, want only task 1", tasks)
	}
	if !tasks[0].RestoreCompleted || !tasks[0].RecoveryLeaseHeld ||
		tasks[0].FailureKind != HostByRefCompensationFailureReleaseError {
		t.Fatalf("remaining task state = %+v, want completed restore with held failed-release lease", tasks[0])
	}
	if first.acquireCalls != 1 || first.writeCalls != 1 || first.releaseCalls != 1 {
		t.Fatalf("first lease counts = acquire %d, write %d, release %d; want 1/1/1",
			first.acquireCalls, first.writeCalls, first.releaseCalls)
	}
	if second.acquireCalls != 1 || second.writeCalls != 1 || second.releaseCalls != 1 {
		t.Fatalf("second lease counts = acquire %d, write %d, release %d; want 1/1/1",
			second.acquireCalls, second.writeCalls, second.releaseCalls)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first Host value = %d, want 11", got)
	}
	if got, _ := second.value.Int64(); got != 22 {
		t.Fatalf("second Host value = %d, want 22", got)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry remaining lease release: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("remaining recovery tasks = %d, want 0", got)
	}
	if first.acquireCalls != 1 || first.writeCalls != 1 || first.releaseCalls != 2 {
		t.Fatalf("first lease counts after retry = acquire %d, write %d, release %d; want 1/1/2",
			first.acquireCalls, first.writeCalls, first.releaseCalls)
	}
	if second.acquireCalls != 1 || second.writeCalls != 1 || second.releaseCalls != 1 {
		t.Fatalf("completed second lease was replayed: acquire %d, write %d, release %d; want 1/1/1",
			second.acquireCalls, second.writeCalls, second.releaseCalls)
	}
}

// Source: internal/interpreter/class_byref_recovery_batch_panic_test.go
type batchPanicRecoveryReference struct {
	value      runtime.Variant
	writeCalls int
	panicWrites int
}

func (r *batchPanicRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *batchPanicRecoveryReference) Write(value runtime.Variant) error {
	r.writeCalls++
	if r.panicWrites > 0 {
		r.panicWrites--
		panic("batch restore panic")
	}
	r.value = value.Clone()
	return nil
}

func TestByRefRecoveryBatchPanicRetainsOnlyIncompleteTasksInOrder(t *testing.T) {
	first := &batchPanicRecoveryReference{value: runtime.Long(101)}
	second := &batchPanicRecoveryReference{value: runtime.Long(202), panicWrites: 1}
	third := &batchPanicRecoveryReference{value: runtime.Long(303)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "BatchRecoveryPanic"}},
		pendingByRefRecovery: []*hostByRefRecovery{
			{id: 1, argumentIndex: 0, reference: first, original: runtime.Long(11), status: HostByRefCompensationPending},
			{id: 2, argumentIndex: 1, reference: second, original: runtime.Long(22), status: HostByRefCompensationPending},
			{id: 3, argumentIndex: 2, reference: third, original: runtime.Long(33), status: HostByRefCompensationPending},
		},
		nextByRefRecoveryID: 3,
	}

	err := instance.RetryHostByRefCompensation()
	if err == nil || !strings.Contains(err.Error(), "batch restore panic") {
		t.Fatalf("batch retry error = %v, want recovered callback panic", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 2 {
		t.Fatalf("retained tasks = %d, want failed current and untouched later task", len(tasks))
	}
	if tasks[0].ID != 2 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailurePanic {
		t.Fatalf("current task after panic = %+v, want failed task 2", tasks[0])
	}
	if tasks[1].ID != 3 || tasks[1].Status != HostByRefCompensationPending {
		t.Fatalf("later task after panic = %+v, want pending task 3", tasks[1])
	}
	if first.writeCalls != 1 || second.writeCalls != 1 || third.writeCalls != 0 {
		t.Fatalf("write calls first/second/third = %d/%d/%d, want 1/1/0",
			first.writeCalls, second.writeCalls, third.writeCalls)
	}
	if got, _ := first.value.Int64(); got != 11 {
		t.Fatalf("first Host value = %d, want 11", got)
	}
	if got, _ := third.value.Int64(); got != 303 {
		t.Fatalf("third Host value = %d, want untouched 303", got)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry retained batch tasks: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after retry = %d, want 0", got)
	}
	if first.writeCalls != 1 || second.writeCalls != 2 || third.writeCalls != 1 {
		t.Fatalf("final write calls first/second/third = %d/%d/%d, want 1/2/1",
			first.writeCalls, second.writeCalls, third.writeCalls)
	}
	if got, _ := second.value.Int64(); got != 22 {
		t.Fatalf("second Host value after retry = %d, want 22", got)
	}
	if got, _ := third.value.Int64(); got != 33 {
		t.Fatalf("third Host value after retry = %d, want 33", got)
	}
}


type panickingByRefPanicStringer struct{}

func (panickingByRefPanicStringer) String() string {
	panic("injected panic while formatting panic payload")
}

type panicPayloadRecoveryReference struct {
	value runtime.Variant
	writes int
}

func (r *panicPayloadRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *panicPayloadRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if r.writes == 1 {
		panic(panickingByRefPanicStringer{})
	}
	r.value = value.Clone()
	return nil
}

func TestByRefRecoveryResetsActiveGuardWhenPanicPayloadStringerPanics(t *testing.T) {
	reference := &panicPayloadRecoveryReference{value: runtime.Long(99)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "PanicPayloadFormatterRecovery"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: reference,
			original: runtime.Long(17), status: HostByRefCompensationPending,
		}},
		nextByRefRecoveryID: 1,
	}

	firstErr := instance.RetryHostByRefCompensation()
	if firstErr == nil {
		t.Fatal("first retry succeeded despite injected callback panic")
	}
	// Calling Error must itself be safe even though the panic payload's
	// String method panics.
	_ = firstErr.Error()

	instance.byRefRecoveryMu.Lock()
	active := instance.byRefRecoveryActive
	instance.byRefRecoveryMu.Unlock()
	if active {
		t.Fatal("recovery-active guard remained set after panic handling")
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailurePanic {
		t.Fatalf("retained task after formatter panic = %+v", tasks)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry after panic-payload formatting failure: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after successful retry = %d, want 17", got)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after successful retry = %d, want 0", got)
	}
}


type panickingByRefErrorFormatter struct {
	cause error
}

func (e panickingByRefErrorFormatter) Error() string {
	panic("injected error formatter panic")
}

func (e panickingByRefErrorFormatter) Unwrap() error {
	return e.cause
}

type errorFormatterRecoveryReference struct {
	value runtime.Variant
	writes int
	failure error
}

func (r *errorFormatterRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *errorFormatterRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if r.writes == 1 {
		return r.failure
	}
	r.value = value.Clone()
	return nil
}

func TestByRefRecoveryContainsPanickingCallbackErrorFormatter(t *testing.T) {
	cause := errors.New("underlying Host write failure")
	reference := &errorFormatterRecoveryReference{
		value: runtime.Long(99),
		failure: panickingByRefErrorFormatter{cause: cause},
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "PanickingCallbackErrorFormatter"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: reference,
			original: runtime.Long(17), status: HostByRefCompensationPending,
		}},
		nextByRefRecoveryID: 1,
	}

	firstErr := instance.RetryHostByRefCompensation()
	if firstErr == nil {
		t.Fatal("first retry succeeded despite injected Host write error")
	}
	if message := firstErr.Error(); !strings.Contains(message, "error formatter panicked") {
		t.Fatalf("safe error message = %q, want formatter-panic diagnostic", message)
	}
	if !errors.Is(firstErr, cause) {
		t.Fatal("safe callback error wrapper did not preserve errors.Is cause")
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailureWriteError ||
		!strings.Contains(tasks[0].LastError, "error formatter panicked") {
		t.Fatalf("retained task after callback error formatter panic = %+v; want ordinary WriteError with safe diagnostic", tasks)
	}

	instance.byRefRecoveryMu.Lock()
	active := instance.byRefRecoveryActive
	instance.byRefRecoveryMu.Unlock()
	if active {
		t.Fatal("recovery-active guard remained set after callback error formatter panic")
	}
	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry after callback error formatter panic: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after successful retry = %d, want 17", got)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after successful retry = %d, want 0", got)
	}
}


func TestHostByRefWritebackErrorSafelyFormatsPanickingCommitError(t *testing.T) {
	cause := errors.New("underlying commit failure")
	writebackErr := &HostByRefWritebackError{
		ArgumentIndex: 2,
		CommitError: panickingByRefErrorFormatter{cause: cause},
		CompensationErrors: []error{errors.New("compensation failure")},
		PendingCompensations: 1,
	}

	message := writebackErr.Error()
	if !strings.Contains(message, "error formatter panicked") {
		t.Fatalf("writeback error message = %q, want safe formatter diagnostic", message)
	}
	if !strings.Contains(message, "pending compensations: 1") {
		t.Fatalf("writeback error message = %q, want pending compensation count", message)
	}
	if !errors.Is(writebackErr, cause) {
		t.Fatal("writeback error lost errors.Is access to wrapped commit cause")
	}
}

// Source: internal/interpreter/class_byref_recovery_callback_enqueue_panic_test.go
type enqueueThenPanicRecoveryReference struct {
	instance *classInstance
	enqueued *crossInstanceRecoveryReference
	value runtime.Variant
	writes int
	panicked bool
}

func (r *enqueueThenPanicRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *enqueueThenPanicRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if !r.panicked {
		r.panicked = true
		// Model a Host callback publishing another restore obligation and then
		// panicking before its own restore can be confirmed as complete.
		enqueueContextRecovery(r.instance, r.enqueued, 20)
		panic("restore panic after publishing another recovery task")
	}
	r.value = value.Clone()
	return nil
}

func TestHostByRefRecoveryPanicPreservesCallbackEnqueuedTask(t *testing.T) {
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryPanicEnqueue"}},
	}
	first := &enqueueThenPanicRecoveryReference{
		instance: instance,
		enqueued: &crossInstanceRecoveryReference{value: runtime.Long(80)},
		value: runtime.Long(90),
	}
	enqueueContextRecovery(instance, first, 10)

	err := instance.RetryHostByRefCompensation()
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("first retry error = %v, want HostByRefCompensationPanicError", err)
	}
	if first.writes != 1 {
		t.Fatalf("first callback writes = %d, want 1", first.writes)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 2 {
		t.Fatalf("retained tasks after panic = %d, want failed current plus callback-enqueued task", len(tasks))
	}
	if tasks[0].ID != 1 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailurePanic || tasks[0].Attempts != 1 {
		t.Fatalf("current task after panic = %+v, want failed task 1", tasks[0])
	}
	if tasks[1].ID != 2 || tasks[1].Status != HostByRefCompensationPending || tasks[1].Attempts != 0 {
		t.Fatalf("callback-enqueued task after panic = %+v, want untouched pending task 2", tasks[1])
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry after callback panic: %v", err)
	}
	if first.writes != 2 || first.enqueued.writes != 1 {
		t.Fatalf("writes after retry: original=%d enqueued=%d, want 2/1", first.writes, first.enqueued.writes)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("original Host value after retry = %d, want 10", got)
	}
	if got, _ := first.enqueued.value.Int64(); got != 20 {
		t.Fatalf("enqueued Host value after retry = %d, want 20", got)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending recovery tasks after retry = %d, want 0", got)
	}
}

// Source: internal/interpreter/class_byref_recovery_concurrent_dispose_test.go
type blockingByRefRecoveryReference struct {
	entered chan struct{}
	proceed chan struct{}
	value   runtime.Variant
}

func (r *blockingByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *blockingByRefRecoveryReference) Write(value runtime.Variant) error {
	select {
	case r.entered <- struct{}{}:
	default:
	}
	<-r.proceed
	r.value = value.Clone()
	return nil
}

func TestByRefRecoveryRejectsConcurrentRetryAndDisposal(t *testing.T) {
	reference := &blockingByRefRecoveryReference{
		entered: make(chan struct{}, 1),
		proceed: make(chan struct{}),
		value:   runtime.Long(99),
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "ConcurrentByRefRecovery"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id:            1,
			argumentIndex: 0,
			reference:     reference,
			original:      runtime.Long(17),
			status:        HostByRefCompensationPending,
			failureKind:  HostByRefCompensationFailureWriteError,
		}},
		nextByRefRecoveryID: 1,
	}

	retryDone := make(chan error, 1)
	go func() {
		retryDone <- instance.RetryHostByRefCompensationTask(1)
	}()
	select {
	case <-reference.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Host ByRef restore callback")
	}

	if err := instance.RetryHostByRefCompensationTask(1); !errors.Is(err, errHostByRefRecoveryInProgress) {
		t.Fatalf("concurrent retry error = %v, want recovery-in-progress sentinel", err)
	}
	if err := instance.dispose(); !errors.Is(err, ErrClassInstanceByRefRecoveryInProgress) {
		t.Fatalf("dispose during recovery error = %v, want recovery-in-progress sentinel", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 1 {
		t.Fatalf("pending tasks during active callback = %d, want 1", got)
	}

	close(reference.proceed)
	select {
	case err := <-retryDone:
		if err != nil {
			t.Fatalf("active recovery: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for active recovery to finish")
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after recovery = %d, want 0", got)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after recovery = %d, want 17", got)
	}
}

type blockingLeasedRecoveryReference struct {
	entered  chan struct{}
	resume   chan struct{}
	value    runtime.Variant
	writes   int
	acquires int
	releases int
}

func (r *blockingLeasedRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *blockingLeasedRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	close(r.entered)
	<-r.resume
	r.value = value.Clone()
	return nil
}

func (r *blockingLeasedRecoveryReference) AcquireArgumentRecoveryLease() (func() error, error) {
	r.acquires++
	released := false
	return func() error {
		if released {
			return errors.New("recovery lease released more than once")
		}
		released = true
		r.releases++
		return nil
	}, nil
}

func TestByRefRecoverySerializesConcurrentBatchRetriesAndLeaseRelease(t *testing.T) {
	reference := &blockingLeasedRecoveryReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		value:   runtime.Long(99),
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "ConcurrentBatchRecoveryLease"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id:            1,
			argumentIndex: 0,
			reference:     reference,
			original:      runtime.Long(17),
			status:        HostByRefCompensationPending,
			recoveryLease: reference,
		}},
		nextByRefRecoveryID: 1,
	}

	firstDone := make(chan error, 1)
	go func() { firstDone <- instance.RetryHostByRefCompensation() }()
	select {
	case <-reference.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first batch retry did not enter Host restore callback")
	}

	if err := instance.RetryHostByRefCompensation(); !errors.Is(err, errHostByRefRecoveryInProgress) {
		t.Fatalf("overlapping batch retry error = %v, want recovery-in-progress sentinel", err)
	}
	if err := instance.RetryHostByRefCompensationTask(1); !errors.Is(err, errHostByRefRecoveryInProgress) {
		t.Fatalf("targeted retry overlapping batch error = %v, want recovery-in-progress sentinel", err)
	}
	stats := instance.HostByRefCompensationQueueStats()
	if stats.Total != 1 || stats.Retrying != 1 || stats.RecoveryLeaseHeld != 1 {
		t.Fatalf("queue stats during blocked retry = %+v, want one retrying task holding its active recovery lease", stats)
	}
	if reference.writes != 1 || reference.acquires != 1 || reference.releases != 0 {
		t.Fatalf("callbacks while first retry is blocked: writes=%d acquire=%d release=%d, want 1/1/0",
			reference.writes, reference.acquires, reference.releases)
	}

	close(reference.resume)
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first batch retry: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first batch retry did not finish")
	}
	if reference.writes != 1 || reference.acquires != 1 || reference.releases != 1 {
		t.Fatalf("final callbacks: writes=%d acquire=%d release=%d, want exactly 1/1/1",
			reference.writes, reference.acquires, reference.releases)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after serialized retry = %d, want 17", got)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending recovery tasks after serialized retry = %d, want 0", pending)
	}
}

// Source: internal/interpreter/class_byref_recovery_concurrent_enqueue_test.go
type blockingTargetedRecoveryReference struct {
	entered chan struct{}
	resume  chan struct{}
	value   runtime.Variant
}

func (r *blockingTargetedRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *blockingTargetedRecoveryReference) Write(value runtime.Variant) error {
	close(r.entered)
	<-r.resume
	r.value = value.Clone()
	return nil
}

func TestTargetedByRefRecoveryPreservesConcurrentlyEnqueuedTask(t *testing.T) {
	target := &blockingTargetedRecoveryReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		value:   runtime.Long(90),
	}
	later := &recordingByRefRecoveryReference{value: runtime.Long(80)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "ConcurrentRecoveryEnqueue"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: target,
			original: runtime.Long(10), status: HostByRefCompensationFailed,
		}},
		nextByRefRecoveryID: 1,
	}

	done := make(chan error, 1)
	go func() { done <- instance.RetryHostByRefCompensationTask(1) }()
	select {
	case <-target.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("targeted recovery did not enter Host callback")
	}

	instance.byRefRecoveryMu.Lock()
	laterID := instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
		id: laterID, argumentIndex: 1, reference: later,
		original: runtime.Long(20), status: HostByRefCompensationPending,
	})
	instance.byRefRecoveryMu.Unlock()

	close(target.resume)
	select {
	case err := <-done:
		if err != nil { t.Fatalf("targeted retry: %v", err) }
	case <-time.After(2 * time.Second):
		t.Fatal("targeted recovery did not finish")
	}

	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID != 2 || tasks[0].Status != HostByRefCompensationPending {
		t.Fatalf("queue after targeted retry = %+v, want only concurrently enqueued task 2 pending", tasks)
	}
	if got, _ := target.value.Int64(); got != 10 {
		t.Fatalf("target restored value = %d, want 10", got)
	}
	if later.writes != 0 {
		t.Fatalf("unselected concurrent task writes = %d, want 0", later.writes)
	}
	if stats := instance.HostByRefCompensationQueueStats(); stats.Total != 1 || stats.Pending != 1 || stats.Retrying != 0 {
		t.Fatalf("queue stats = %+v, want one pending task", stats)
	}
}

func TestBatchByRefRecoveryPreservesTaskEnqueuedDuringActiveBatch(t *testing.T) {
	first := &blockingTargetedRecoveryReference{
		entered: make(chan struct{}),
		resume:  make(chan struct{}),
		value:   runtime.Long(90),
	}
	later := &recordingByRefRecoveryReference{value: runtime.Long(80)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "BatchRecoveryConcurrentEnqueue"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: first,
			original: runtime.Long(10), status: HostByRefCompensationPending,
		}},
		nextByRefRecoveryID: 1,
	}

	done := make(chan error, 1)
	go func() { done <- instance.RetryHostByRefCompensation() }()
	select {
	case <-first.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("batch recovery did not enter first Host callback")
	}

	instance.byRefRecoveryMu.Lock()
	laterID := instance.nextHostByRefRecoveryIDLocked()
	instance.pendingByRefRecovery = append(instance.pendingByRefRecovery, &hostByRefRecovery{
		id: laterID, argumentIndex: 1, reference: later,
		original: runtime.Long(20), status: HostByRefCompensationPending,
	})
	instance.byRefRecoveryMu.Unlock()

	close(first.resume)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("first batch recovery: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first batch recovery did not finish")
	}

	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID != 2 || tasks[0].Status != HostByRefCompensationPending {
		t.Fatalf("queue after batch recovery = %+v, want newly enqueued task 2 pending", tasks)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("first Host value = %d, want restored value 10", got)
	}
	if later.writes != 0 {
		t.Fatalf("newly enqueued task writes during original batch = %d, want 0", later.writes)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry newly enqueued task: %v", err)
	}
	if later.writes != 1 {
		t.Fatalf("newly enqueued task writes after next batch = %d, want 1", later.writes)
	}
	if got, _ := later.value.Int64(); got != 20 {
		t.Fatalf("newly enqueued Host value = %d, want 20", got)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending tasks after second batch = %d, want 0", pending)
	}
}

// Source: internal/interpreter/class_byref_recovery_lease_panic_cause_test.go
type panicCauseRecoveryLeaseProvider struct {
	panicValue any
}

func (p *panicCauseRecoveryLeaseProvider) AcquireArgumentRecoveryLease() (func() error, error) {
	panic(p.panicValue)
}

func TestByRefRecoveryLeaseAcquisitionPanicPreservesErrorCause(t *testing.T) {
	cause := errors.New("adapter acquisition panic cause")
	release, err := acquireHostByRefRecoveryLease(&panicCauseRecoveryLeaseProvider{panicValue: cause})
	if release != nil {
		t.Fatal("acquisition panic returned a release callback; no callback was transferred")
	}
	if !errors.Is(err, cause) {
		t.Fatalf("acquisition panic error = %v, want errors.Is cause", err)
	}
	var panicErr *hostByRefRecoveryLeasePanicError
	if !errors.As(err, &panicErr) || panicErr.callback != "acquisition" {
		t.Fatalf("acquisition panic error type = %T (%v), want typed acquisition panic", err, err)
	}
}

func TestByRefRecoveryLeaseReleasePanicPreservesErrorCause(t *testing.T) {
	cause := errors.New("adapter release panic cause")
	err := releaseHostByRefRecoveryLease(func() error {
		panic(cause)
	})
	if !errors.Is(err, cause) {
		t.Fatalf("release panic error = %v, want errors.Is cause", err)
	}
	var panicErr *hostByRefRecoveryLeasePanicError
	if !errors.As(err, &panicErr) || panicErr.callback != "release" {
		t.Fatalf("release panic error type = %T (%v), want typed release panic", err, err)
	}
}

// Compile-time assertion keeps the fake aligned with the optional runtime API.
var _ runtime.ArgumentReferenceRecoveryLease = (*panicCauseRecoveryLeaseProvider)(nil)


func TestByRefRecoveryLeaseAcquisitionPanicNilIsCaptured(t *testing.T) {
	release, err := acquireHostByRefRecoveryLease(&panicCauseRecoveryLeaseProvider{panicValue: nil})
	if release != nil {
		t.Fatal("panic(nil) acquisition returned a release callback")
	}
	var panicErr *hostByRefRecoveryLeasePanicError
	if !errors.As(err, &panicErr) || panicErr.callback != "acquisition" {
		t.Fatalf("acquisition panic(nil) error = %T (%v), want typed acquisition panic", err, err)
	}
}

func TestByRefRecoveryLeaseReleasePanicNilIsCaptured(t *testing.T) {
	err := releaseHostByRefRecoveryLease(func() error {
		panic(nil)
	})
	var panicErr *hostByRefRecoveryLeasePanicError
	if !errors.As(err, &panicErr) || panicErr.callback != "release" {
		t.Fatalf("release panic(nil) error = %T (%v), want typed release panic", err, err)
	}
}

// Source: internal/interpreter/class_byref_recovery_lease_reentrant_enqueue_test.go
type releaseReentrantByRefRecoveryReference struct {
	instance *classInstance
	value runtime.Variant
	later *recordingByRefRecoveryReference
	acquireCalls int
	writeCalls int
	releaseCalls int
	reentrantRetryErr error
}

func (r *releaseReentrantByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *releaseReentrantByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writeCalls++
	r.value = value.Clone()
	return nil
}

func (r *releaseReentrantByRefRecoveryReference) AcquireArgumentRecoveryLease() (func() error, error) {
	r.acquireCalls++
	return func() error {
		r.releaseCalls++
		// Reentrant retry must be rejected while the outer batch owns the lease.
		r.reentrantRetryErr = r.instance.RetryHostByRefCompensation()
		// Enqueue a distinct obligation from inside the release callback.
		r.instance.byRefRecoveryMu.Lock()
		id := r.instance.nextHostByRefRecoveryIDLocked()
		r.instance.pendingByRefRecovery = append(r.instance.pendingByRefRecovery, &hostByRefRecovery{
			id: id, argumentIndex: 1, reference: r.later,
			original: runtime.Long(20), status: HostByRefCompensationPending,
		})
		r.instance.byRefRecoveryMu.Unlock()
		return nil
	}, nil
}

func TestByRefRecoveryPreservesTaskEnqueuedReentrantlyDuringLeaseRelease(t *testing.T) {
	later := &recordingByRefRecoveryReference{value: runtime.Long(80)}
	first := &releaseReentrantByRefRecoveryReference{
		value: runtime.Long(90), later: later,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "LeaseReleaseReentrantEnqueue"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: first,
			original: runtime.Long(10), status: HostByRefCompensationPending,
			recoveryLease: first,
		}},
		nextByRefRecoveryID: 1,
	}
	first.instance = instance

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("first recovery batch: %v", err)
	}
	if first.reentrantRetryErr != errHostByRefRecoveryInProgress {
		t.Fatalf("reentrant retry error = %v, want recovery-in-progress sentinel", first.reentrantRetryErr)
	}
	if first.acquireCalls != 1 || first.writeCalls != 1 || first.releaseCalls != 1 {
		t.Fatalf("first callback counts acquire/write/release = %d/%d/%d, want 1/1/1",
			first.acquireCalls, first.writeCalls, first.releaseCalls)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("first Host value = %d, want 10", got)
	}

	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID != 2 ||
		tasks[0].Status != HostByRefCompensationPending || tasks[0].Attempts != 0 {
		t.Fatalf("queue after lease release callback = %+v, want reentrant task 2 Pending and unattempted", tasks)
	}
	if later.writes != 0 {
		t.Fatalf("new task writes during original batch = %d, want 0", later.writes)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry reentrantly enqueued task: %v", err)
	}
	if later.writes != 1 {
		t.Fatalf("new task writes after second batch = %d, want 1", later.writes)
	}
	if got, _ := later.value.Int64(); got != 20 {
		t.Fatalf("new Host value = %d, want 20", got)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending tasks after second batch = %d, want 0", pending)
	}
}

// Source: internal/interpreter/class_byref_recovery_lease_release_retry_test.go
type releaseRetryRecoveryReference struct {
	value runtime.Variant
	acquireCalls int
	writeCalls int
	releaseCalls int
	releaseFailure error
}

func (r *releaseRetryRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *releaseRetryRecoveryReference) Write(value runtime.Variant) error {
	r.writeCalls++
	r.value = value.Clone()
	return nil
}

func (r *releaseRetryRecoveryReference) AcquireArgumentRecoveryLease() (func() error, error) {
	r.acquireCalls++
	return func() error {
		r.releaseCalls++
		if r.releaseFailure != nil {
			err := r.releaseFailure
			r.releaseFailure = nil
			return err
		}
		return nil
	}, nil
}

func TestByRefRecoveryReleaseFailureRetriesLeaseWithoutRepeatingRestore(t *testing.T) {
	releaseFailure := errors.New("temporary recovery lease release failure")
	reference := &releaseRetryRecoveryReference{
		value: runtime.Long(99),
		releaseFailure: releaseFailure,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryLeaseReleaseRetry"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(17),
			status: HostByRefCompensationFailed,
			failureKind: HostByRefCompensationFailureWriteError,
			recoveryLease: reference,
		}},
		nextByRefRecoveryID: 1,
	}

	err := instance.RetryHostByRefCompensationTask(1)
	if !errors.Is(err, releaseFailure) {
		t.Fatalf("first recovery error = %v, want lease release failure", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 {
		t.Fatalf("retained tasks = %d, want 1", len(tasks))
	}
	if tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailureReleaseError ||
		!tasks[0].RestoreCompleted || !tasks[0].RecoveryLeaseHeld {
		t.Fatalf("task after release failure = %+v", tasks[0])
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 1 || reference.releaseCalls != 1 {
		t.Fatalf("first pass acquire/write/release = %d/%d/%d, want 1/1/1",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after first pass = %d, want 17", got)
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry lease release: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after release retry = %d, want 0", got)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 1 || reference.releaseCalls != 2 {
		t.Fatalf("after retry acquire/write/release = %d/%d/%d, want 1/1/2",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
}


type blockingSerializedByRefRecoveryReference struct {
	entered chan struct{}
	resume chan struct{}
	writes int
	value runtime.Variant
}

func (r *blockingSerializedByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *blockingSerializedByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	select {
	case r.entered <- struct{}{}:
	default:
	}
	<-r.resume
	return nil
}

func TestByRefRecoverySerializesRetryAndBlocksDisposeUntilCallbackReturns(t *testing.T) {
	reference := &blockingSerializedByRefRecoveryReference{
		entered: make(chan struct{}, 1),
		resume: make(chan struct{}),
		value: runtime.Long(99),
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryRetryDisposeSerialization"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(17),
			status: HostByRefCompensationFailed,
			failureKind: HostByRefCompensationFailureWriteError,
		}},
		nextByRefRecoveryID: 1,
	}

	firstResult := make(chan error, 1)
	go func() {
		firstResult <- instance.RetryHostByRefCompensationTask(1)
	}()

	select {
	case <-reference.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("first recovery did not enter Host Write callback")
	}

	if err := instance.RetryHostByRefCompensationTask(1); !errors.Is(err, errHostByRefRecoveryInProgress) {
		t.Fatalf("overlapping recovery = %v, want recovery-in-progress sentinel", err)
	}
	if err := instance.dispose(); !errors.Is(err, ErrClassInstanceByRefRecoveryInProgress) {
		t.Fatalf("Dispose during Host recovery callback = %v, want recovery-in-progress sentinel", err)
	}
	if instance.disposed {
		t.Fatal("Dispose marked instance disposed while recovery callback was still running")
	}
	if reference.writes != 1 {
		t.Fatalf("Host writes while first callback blocked = %d, want exactly 1", reference.writes)
	}

	close(reference.resume)
	select {
	case err := <-firstResult:
		if err != nil {
			t.Fatalf("first recovery result: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first recovery did not finish after Host callback was released")
	}

	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending recovery tasks after callback = %d, want 0", got)
	}
	if reference.writes != 1 {
		t.Fatalf("Host writes after recovery completion = %d, want 1", reference.writes)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("Dispose after recovery callback completion: %v", err)
	}
	if !instance.disposed {
		t.Fatal("instance was not disposed after recovery completed")
	}
}


type transientPanicByRefRecoveryReference struct {
	value runtime.Variant
	writes int
	panicked bool
}

func (r *transientPanicByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *transientPanicByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if !r.panicked {
		r.panicked = true
		panic("transient Host restore panic")
	}
	r.value = value.Clone()
	return nil
}

func TestByRefRecoveryPanicRetainsTaskClearsGateAndKeepsDisposeBlocked(t *testing.T) {
	reference := &transientPanicByRefRecoveryReference{value: runtime.Long(99)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryPanicRetry"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 3,
			reference: reference,
			original: runtime.Long(23),
			status: HostByRefCompensationFailed,
			failureKind: HostByRefCompensationFailureWriteError,
		}},
		nextByRefRecoveryID: 1,
	}

	err := instance.RetryHostByRefCompensationTask(1)
	if err == nil {
		t.Fatal("recovery after Host panic returned nil")
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 {
		t.Fatalf("tasks after callback panic = %d, want 1", len(tasks))
	}
	if tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailurePanic ||
		tasks[0].RestoreCompleted {
		t.Fatalf("task after callback panic = %+v, want retained failed panic task", tasks[0])
	}
	if reference.writes != 1 {
		t.Fatalf("Host writes after panic = %d, want 1", reference.writes)
	}
	if disposeErr := instance.dispose(); !errors.Is(disposeErr, ErrClassInstanceByRefRecoveryPending) {
		t.Fatalf("Dispose with panic-retained recovery task = %v, want recovery-pending sentinel", disposeErr)
	}
	if instance.disposed {
		t.Fatal("Dispose marked instance disposed while panic-retained recovery task remained")
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry after recovered Host panic: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after successful retry = %d, want 0", got)
	}
	if reference.writes != 2 {
		t.Fatalf("Host writes after successful retry = %d, want 2", reference.writes)
	}
	if got, _ := reference.value.Int64(); got != 23 {
		t.Fatalf("Host value after successful retry = %d, want 23", got)
	}
	if err := instance.dispose(); err != nil {
		t.Fatalf("Dispose after panic task recovered: %v", err)
	}
	if !instance.disposed {
		t.Fatal("instance was not disposed after panic task recovered")
	}
}

// Source: internal/interpreter/class_byref_recovery_panic_aggregation_test.go
type failOnceByRefRecoveryReference struct {
	value runtime.Variant
	failure error
	writes int
}

func (r *failOnceByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *failOnceByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if r.failure != nil {
		err := r.failure
		r.failure = nil
		return err
	}
	r.value = value.Clone()
	return nil
}

func TestHostByRefRecoveryPanicAggregatesEarlierFailuresAndPreservesTail(t *testing.T) {
	writeFailure := errors.New("temporary restore write failure")
	first := &failOnceByRefRecoveryReference{value: runtime.Long(90), failure: writeFailure}
	second := &panicOnceByRefRecoveryReference{value: runtime.Long(80)}
	third := &recordingByRefRecoveryReference{value: runtime.Long(70)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryPanicAggregation"}},
		pendingByRefRecovery: []*hostByRefRecovery{
			{id: 1, argumentIndex: 1, reference: first, original: runtime.Long(10), status: HostByRefCompensationFailed},
			{id: 2, argumentIndex: 2, reference: second, original: runtime.Long(20), status: HostByRefCompensationFailed},
			{id: 3, argumentIndex: 3, reference: third, original: runtime.Long(30), status: HostByRefCompensationFailed},
		},
		nextByRefRecoveryID: 3,
	}

	err := instance.RetryHostByRefCompensation()
	if !errors.Is(err, writeFailure) {
		t.Fatalf("retry error = %v, want earlier write failure preserved", err)
	}
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("retry error = %v, want panic error included", err)
	}
	if panicErr.ArgumentIndex != 2 {
		t.Fatalf("panic argument index = %d, want 2", panicErr.ArgumentIndex)
	}

	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 3 {
		t.Fatalf("retained task count = %d, want 3", len(tasks))
	}
	if tasks[0].ID != 1 || tasks[0].Status != HostByRefCompensationFailed || tasks[0].FailureKind != HostByRefCompensationFailureWriteError || tasks[0].Attempts != 1 {
		t.Fatalf("earlier failed task = %+v", tasks[0])
	}
	if tasks[1].ID != 2 || tasks[1].Status != HostByRefCompensationFailed || tasks[1].FailureKind != HostByRefCompensationFailurePanic || tasks[1].Attempts != 1 {
		t.Fatalf("panicked task = %+v", tasks[1])
	}
	if tasks[2].ID != 3 || tasks[2].Status != HostByRefCompensationPending || tasks[2].Attempts != 0 {
		t.Fatalf("unattempted tail task = %+v", tasks[2])
	}
	if third.writes != 0 {
		t.Fatalf("tail callback writes = %d, want 0", third.writes)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry after transient failures: %v", err)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("first destination = %d, want 10", got)
	}
	if got, _ := second.value.Int64(); got != 20 {
		t.Fatalf("second destination = %d, want 20", got)
	}
	if got, _ := third.value.Int64(); got != 30 {
		t.Fatalf("third destination = %d, want 30", got)
	}
	if first.writes != 2 || second.writes != 2 || third.writes != 1 {
		t.Fatalf("write attempts = %d/%d/%d, want 2/2/1", first.writes, second.writes, third.writes)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending compensation count = %d, want 0", got)
	}
}

// Source: internal/interpreter/class_byref_recovery_panic_cause_test.go
type errorValuedPanicRecoveryReference struct {
	value runtime.Variant
	cause error
	writes int
}

func (r *errorValuedPanicRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *errorValuedPanicRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if r.writes == 1 {
		panic(r.cause)
	}
	r.value = value.Clone()
	return nil
}

func TestByRefRecoveryWritePanicPreservesErrorCause(t *testing.T) {
	cause := errors.New("Host write panic cause")
	reference := &errorValuedPanicRecoveryReference{
		value: runtime.Long(99),
		cause: cause,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryWritePanicCause"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 4,
			reference: reference,
			original: runtime.Long(17),
			status: HostByRefCompensationPending,
		}},
		nextByRefRecoveryID: 1,
	}

	err := instance.RetryHostByRefCompensationTask(1)
	if !errors.Is(err, cause) {
		t.Fatalf("recovery panic error = %v, want errors.Is original panic cause", err)
	}
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("recovery error type = %T (%v), want HostByRefCompensationPanicError", err, err)
	}
	if panicErr.ArgumentIndex != 4 {
		t.Fatalf("panic argument index = %d, want 4", panicErr.ArgumentIndex)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailurePanic {
		t.Fatalf("task after write panic = %+v, want retained panic failure", tasks)
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry after error-valued panic: %v", err)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after retry = %d, want 17", got)
	}
	if reference.writes != 2 || instance.PendingHostByRefCompensations() != 0 {
		t.Fatalf("final writes/pending = %d/%d, want 2/0", reference.writes, instance.PendingHostByRefCompensations())
	}
}

// Source: internal/interpreter/class_byref_recovery_panic_queue_test.go
type panicOnceByRefRecoveryReference struct {
	value runtime.Variant
	panicked bool
	writes int
}

func (r *panicOnceByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *panicOnceByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if !r.panicked {
		r.panicked = true
		panic("simulated Host restore panic")
	}
	r.value = value.Clone()
	return nil
}

type recordingByRefRecoveryReference struct {
	value runtime.Variant
	writes int
}

func (r *recordingByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *recordingByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()
	return nil
}

func TestHostByRefRecoveryPanicPreservesUnattemptedTasks(t *testing.T) {
	first := &panicOnceByRefRecoveryReference{value: runtime.Long(90)}
	second := &recordingByRefRecoveryReference{value: runtime.Long(80)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryPanicQueue"}},
		pendingByRefRecovery: []*hostByRefRecovery{
			{id: 1, argumentIndex: 0, reference: first, original: runtime.Long(10), status: HostByRefCompensationFailed},
			{id: 2, argumentIndex: 1, reference: second, original: runtime.Long(20), status: HostByRefCompensationFailed},
		},
		nextByRefRecoveryID: 2,
	}

	err := instance.RetryHostByRefCompensation()
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("retry error = %v, want HostByRefCompensationPanicError", err)
	}
	if panicErr.ArgumentIndex != 0 {
		t.Fatalf("panic argument index = %d, want 0", panicErr.ArgumentIndex)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 2 {
		t.Fatalf("retained task count = %d, want 2", len(tasks))
	}
	if tasks[0].ID != 1 || tasks[0].Status != HostByRefCompensationFailed || tasks[0].FailureKind != HostByRefCompensationFailurePanic || tasks[0].Attempts != 1 {
		t.Fatalf("panicked task state = %+v", tasks[0])
	}
	if tasks[1].ID != 2 || tasks[1].Status != HostByRefCompensationPending || tasks[1].Attempts != 0 {
		t.Fatalf("unattempted task state = %+v; want pending and zero attempts", tasks[1])
	}
	if second.writes != 0 {
		t.Fatalf("later task writes after earlier panic = %d, want 0", second.writes)
	}
	if stats := instance.HostByRefCompensationQueueStats(); stats.Total != 2 || stats.Failed != 1 || stats.Pending != 1 || stats.Panics != 1 {
		t.Fatalf("queue stats after panic = %+v", stats)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry after transient panic: %v", err)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("first destination after retry = %d, want 10", got)
	}
	if got, _ := second.value.Int64(); got != 20 {
		t.Fatalf("second destination after retry = %d, want 20", got)
	}
	if first.writes != 2 || second.writes != 1 {
		t.Fatalf("write attempts after retry: first=%d second=%d, want 2/1", first.writes, second.writes)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending compensation count = %d, want 0", got)
	}
}


type panicNilOnceByRefRecoveryReference struct {
	value runtime.Variant
	panicked bool
	writes int
}

func (r *panicNilOnceByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *panicNilOnceByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if !r.panicked {
		r.panicked = true
		panic(nil)
	}
	r.value = value.Clone()
	return nil
}

func TestHostByRefRecoveryPanicNilPreservesRetryableTask(t *testing.T) {
	reference := &panicNilOnceByRefRecoveryReference{value: runtime.Long(90)}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryPanicNil"}},
		pendingByRefRecovery: []*hostByRefRecovery{
			{id: 1, argumentIndex: 0, reference: reference, original: runtime.Long(10), status: HostByRefCompensationFailed},
		},
		nextByRefRecoveryID: 1,
	}

	err := instance.RetryHostByRefCompensation()
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("retry error = %v, want HostByRefCompensationPanicError for panic(nil)", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID != 1 || tasks[0].Status != HostByRefCompensationFailed {
		t.Fatalf("retained tasks after panic(nil) = %+v, want the failed task retained", tasks)
	}
	if tasks[0].Attempts != 1 || tasks[0].FailureKind != HostByRefCompensationFailurePanic {
		t.Fatalf("task after panic(nil) = %+v, want one panic attempt", tasks[0])
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry retained task after panic(nil): %v", err)
	}
	if got, _ := reference.value.Int64(); got != 10 {
		t.Fatalf("restored Host value = %d, want 10", got)
	}
	if reference.writes != 2 || instance.PendingHostByRefCompensations() != 0 {
		t.Fatalf("after retry: writes=%d pending=%d, want 2/0", reference.writes, instance.PendingHostByRefCompensations())
	}
}

// Source: internal/interpreter/class_byref_recovery_partial_acquire_test.go
type partialAcquireRecoveryReference struct {
	value             runtime.Variant
	acquireCalls      int
	writeCalls        int
	releaseCalls      int
	acquireFailure    error
	releaseFailures   int
	releasePanics     int
	acquirePanics     int
	panicCleanupCalls int
}

func (r *partialAcquireRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *partialAcquireRecoveryReference) Write(value runtime.Variant) error {
	r.writeCalls++
	r.value = value.Clone()
	return nil
}

func (r *partialAcquireRecoveryReference) AcquireArgumentRecoveryLease() (func() error, error) {
	r.acquireCalls++
	if r.acquirePanics > 0 {
		r.acquirePanics--
		// The adapter must clean up resources that have not been transferred
		// through a returned release callback before propagating a panic.
		r.panicCleanupCalls++
		panic("acquire callback panic")
	}
	if r.acquireFailure == nil {
		return func() error {
			r.releaseCalls++
			if r.releasePanics > 0 {
				r.releasePanics--
				panic("recovery lease release panic")
			}
			return nil
		}, nil
	}
	err := r.acquireFailure
	r.acquireFailure = nil
	return func() error {
		r.releaseCalls++
		if r.releasePanics > 0 {
			r.releasePanics--
			panic("partial recovery lease release panic")
		}
		if r.releaseFailures > 0 {
			r.releaseFailures--
			return errors.New("partial lease release failed")
		}
		return nil
	}, err
}

func TestByRefRecoveryAcquirePanicRequiresAdapterSelfCleanup(t *testing.T) {
	reference := &partialAcquireRecoveryReference{
		value: runtime.Long(88),
		acquirePanics: 1,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryLeaseAcquirePanic"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(23),
			status: HostByRefCompensationPending,
			failureKind: HostByRefCompensationFailureWriteError,
			recoveryLease: reference,
		}},
		nextByRefRecoveryID: 1,
	}

	err := instance.RetryHostByRefCompensationTask(1)
	if err == nil || !strings.Contains(err.Error(), "acquisition panicked") {
		t.Fatalf("first retry error = %v, want recovered acquisition panic", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].FailureKind != HostByRefCompensationFailureAcquireError ||
		tasks[0].RecoveryLeaseHeld || tasks[0].RestoreCompleted {
		t.Fatalf("task after acquisition panic = %+v, want failed acquire without transferred lease", tasks)
	}
	if reference.acquireCalls != 1 || reference.panicCleanupCalls != 1 ||
		reference.writeCalls != 0 || reference.releaseCalls != 0 {
		t.Fatalf("after panic counts acquire/adapter-cleanup/write/release = %d/%d/%d/%d, want 1/1/0/0",
			reference.acquireCalls, reference.panicCleanupCalls, reference.writeCalls, reference.releaseCalls)
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry after adapter panic cleanup: %v", err)
	}
	if reference.acquireCalls != 2 || reference.panicCleanupCalls != 1 ||
		reference.writeCalls != 1 || reference.releaseCalls != 1 {
		t.Fatalf("final counts acquire/adapter-cleanup/write/release = %d/%d/%d/%d, want 2/1/1/1",
			reference.acquireCalls, reference.panicCleanupCalls, reference.writeCalls, reference.releaseCalls)
	}
	if got, _ := reference.value.Int64(); got != 23 {
		t.Fatalf("Host value after recovery = %d, want 23", got)
	}
}

func TestByRefRecoveryRetainsCleanupFromPartialLeaseAcquisition(t *testing.T) {
	acquireFailure := errors.New("lease acquired partially before adapter error")
	reference := &partialAcquireRecoveryReference{
		value: runtime.Long(99),
		acquireFailure: acquireFailure,
		releaseFailures: 1,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "PartialRecoveryLeaseAcquire"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(17),
			status: HostByRefCompensationPending,
			failureKind: HostByRefCompensationFailureWriteError,
			recoveryLease: reference,
		}},
		nextByRefRecoveryID: 1,
	}

	err := instance.RetryHostByRefCompensationTask(1)
	if !errors.Is(err, acquireFailure) {
		t.Fatalf("first recovery error = %v, want partial acquire error", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailureAcquireError ||
		!tasks[0].RecoveryLeaseHeld || tasks[0].RestoreCompleted {
		t.Fatalf("task after partial acquire = %+v, want retained cleanup callback and failed acquisition state", tasks)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 0 || reference.releaseCalls != 0 {
		t.Fatalf("after partial acquire counts = %d/%d/%d, want 1/0/0",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}

	if err := instance.RetryHostByRefCompensationTask(1); err == nil {
		t.Fatal("second retry error = nil, want partial lease release failure")
	}
	tasks = instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].RestoreCompleted || !tasks[0].RecoveryLeaseHeld {
		t.Fatalf("task after failed partial release = %+v, want retained cleanup-only lease", tasks)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 0 || reference.releaseCalls != 1 {
		t.Fatalf("after failed partial release counts = %d/%d/%d, want 1/0/1",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry after partial lease cleanup: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after recovery = %d, want 0", got)
	}
	if reference.acquireCalls != 2 || reference.writeCalls != 1 || reference.releaseCalls != 3 {
		t.Fatalf("final acquire/write/release counts = %d/%d/%d, want 2/1/3",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after recovery = %d, want 17", got)
	}
}

func TestByRefRecoveryReleasePanicRetainsCompletedRestoreAndRetriesRelease(t *testing.T) {
	reference := &partialAcquireRecoveryReference{
		value: runtime.Long(88),
		releasePanics: 1,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "RecoveryLeaseReleasePanic"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(23),
			status: HostByRefCompensationPending,
			failureKind: HostByRefCompensationFailureWriteError,
			recoveryLease: reference,
		}},
		nextByRefRecoveryID: 1,
	}

	err := instance.RetryHostByRefCompensationTask(1)
	if err == nil || !strings.Contains(err.Error(), "release panicked") {
		t.Fatalf("first retry error = %v, want recovered release panic", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].FailureKind != HostByRefCompensationFailureReleaseError ||
		!tasks[0].RecoveryLeaseHeld || !tasks[0].RestoreCompleted {
		t.Fatalf("task after release panic = %+v, want completed restore with retained release obligation", tasks)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 1 || reference.releaseCalls != 1 {
		t.Fatalf("after release panic acquire/write/release = %d/%d/%d, want 1/1/1",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
	if got, _ := reference.value.Int64(); got != 23 {
		t.Fatalf("Host value after first retry = %d, want 23", got)
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry retained release after panic: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after release retry = %d, want 0", got)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 1 || reference.releaseCalls != 2 {
		t.Fatalf("final acquire/write/release = %d/%d/%d, want 1/1/2",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
}


func TestByRefRecoveryPartialLeaseReleasePanicRetainsCleanupOnlyObligation(t *testing.T) {
	acquireFailure := errors.New("partial lease acquisition failed")
	reference := &partialAcquireRecoveryReference{
		value: runtime.Long(99),
		acquireFailure: acquireFailure,
		releasePanics: 1,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "PartialRecoveryLeaseReleasePanic"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1,
			argumentIndex: 0,
			reference: reference,
			original: runtime.Long(17),
			status: HostByRefCompensationPending,
			failureKind: HostByRefCompensationFailureWriteError,
			recoveryLease: reference,
		}},
		nextByRefRecoveryID: 1,
	}

	if err := instance.RetryHostByRefCompensationTask(1); !errors.Is(err, acquireFailure) {
		t.Fatalf("initial retry error = %v, want partial acquisition error", err)
	}
	if err := instance.RetryHostByRefCompensationTask(1); err == nil || !strings.Contains(err.Error(), "release panicked") {
		t.Fatalf("partial lease cleanup error = %v, want recovered release panic", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailureReleaseError ||
		!tasks[0].RecoveryLeaseHeld || tasks[0].RestoreCompleted {
		t.Fatalf("task after partial release panic = %+v, want cleanup-only lease retained", tasks)
	}
	if reference.acquireCalls != 1 || reference.writeCalls != 0 || reference.releaseCalls != 1 {
		t.Fatalf("after partial release panic acquire/write/release = %d/%d/%d, want 1/0/1",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}

	if err := instance.RetryHostByRefCompensationTask(1); err != nil {
		t.Fatalf("retry after partial release panic: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending tasks after cleanup = %d, want 0", got)
	}
	if reference.acquireCalls != 2 || reference.writeCalls != 1 || reference.releaseCalls != 3 {
		t.Fatalf("final acquire/write/release = %d/%d/%d, want 2/1/3",
			reference.acquireCalls, reference.writeCalls, reference.releaseCalls)
	}
	if got, _ := reference.value.Int64(); got != 17 {
		t.Fatalf("Host value after recovery = %d, want 17", got)
	}
}

// Source: internal/interpreter/class_byref_recovery_reentrant_enqueue_test.go
type reentrantEnqueueByRefRecoveryReference struct {
	instance *classInstance
	value    runtime.Variant
	later    *recordingByRefRecoveryReference
	writes   int
}

func (r *reentrantEnqueueByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *reentrantEnqueueByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	r.value = value.Clone()

	// A Host callback may synchronously trigger another operation that
	// creates a recovery obligation for the same class instance. The active
	// batch must not lose or accidentally consume that newly enqueued task.
	r.instance.byRefRecoveryMu.Lock()
	id := r.instance.nextHostByRefRecoveryIDLocked()
	r.instance.pendingByRefRecovery = append(r.instance.pendingByRefRecovery, &hostByRefRecovery{
		id:            id,
		argumentIndex: 1,
		reference:     r.later,
		original:      runtime.Long(20),
		status:        HostByRefCompensationPending,
	})
	r.instance.byRefRecoveryMu.Unlock()
	return nil
}

func TestBatchByRefRecoveryPreservesTaskEnqueuedReentrantlyByHostCallback(t *testing.T) {
	later := &recordingByRefRecoveryReference{value: runtime.Long(80)}
	first := &reentrantEnqueueByRefRecoveryReference{
		value: runtime.Long(90),
		later: later,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "ReentrantRecoveryEnqueue"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id:            1,
			argumentIndex: 0,
			reference:     first,
			original:      runtime.Long(10),
			status:        HostByRefCompensationPending,
		}},
		nextByRefRecoveryID: 1,
	}
	first.instance = instance

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("first batch recovery: %v", err)
	}
	if first.writes != 1 {
		t.Fatalf("first Host restore writes = %d, want 1", first.writes)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("first Host value = %d, want 10", got)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID != 2 || tasks[0].Status != HostByRefCompensationPending {
		t.Fatalf("queue after reentrant enqueue = %+v, want exactly task 2 pending", tasks)
	}
	if later.writes != 0 {
		t.Fatalf("reentrantly enqueued Host writes during original batch = %d, want 0", later.writes)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry reentrantly enqueued task: %v", err)
	}
	if later.writes != 1 {
		t.Fatalf("later Host writes after second batch = %d, want 1", later.writes)
	}
	if got, _ := later.value.Int64(); got != 20 {
		t.Fatalf("later Host value = %d, want 20", got)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending recovery tasks = %d, want 0", pending)
	}
}


type failingReentrantEnqueueByRefRecoveryReference struct {
	instance *classInstance
	value    runtime.Variant
	later    *recordingByRefRecoveryReference
	writes   int
	failure  error
}

func (r *failingReentrantEnqueueByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *failingReentrantEnqueueByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if r.writes == 1 {
		r.instance.byRefRecoveryMu.Lock()
		id := r.instance.nextHostByRefRecoveryIDLocked()
		r.instance.pendingByRefRecovery = append(r.instance.pendingByRefRecovery, &hostByRefRecovery{
			id: id, argumentIndex: 1, reference: r.later,
			original: runtime.Long(20), status: HostByRefCompensationPending,
		})
		r.instance.byRefRecoveryMu.Unlock()
		return r.failure
	}
	r.value = value.Clone()
	return nil
}

func TestBatchByRefRecoveryPreservesReentrantEnqueueWhenHostCallbackFails(t *testing.T) {
	callbackErr := errors.New("Host restore callback failed after enqueuing another obligation")
	later := &recordingByRefRecoveryReference{value: runtime.Long(80)}
	first := &failingReentrantEnqueueByRefRecoveryReference{
		value: runtime.Long(90), later: later, failure: callbackErr,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "ReentrantRecoveryEnqueueFailure"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: first,
			original: runtime.Long(10), status: HostByRefCompensationPending,
		}},
		nextByRefRecoveryID: 1,
	}
	first.instance = instance

	if err := instance.RetryHostByRefCompensation(); !errors.Is(err, callbackErr) {
		t.Fatalf("first batch recovery error = %v, want callback error", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 2 {
		t.Fatalf("queue after failed reentrant callback = %+v, want both original and newly enqueued tasks", tasks)
	}
	if tasks[0].ID != 1 || tasks[0].Status != HostByRefCompensationFailed {
		t.Fatalf("original task after callback failure = %+v, want task 1 Failed", tasks[0])
	}
	if tasks[1].ID != 2 || tasks[1].Status != HostByRefCompensationPending {
		t.Fatalf("reentrant task after callback failure = %+v, want task 2 Pending", tasks[1])
	}
	if later.writes != 0 {
		t.Fatalf("new task writes during failed batch = %d, want 0", later.writes)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry both retained obligations: %v", err)
	}
	if first.writes != 2 {
		t.Fatalf("original task writes after retry = %d, want 2 total attempts", first.writes)
	}
	if later.writes != 1 {
		t.Fatalf("new task writes after retry = %d, want exactly 1", later.writes)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("original Host value after retry = %d, want 10", got)
	}
	if got, _ := later.value.Int64(); got != 20 {
		t.Fatalf("new Host value after retry = %d, want 20", got)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending tasks after retry = %d, want 0", pending)
	}
}


type panickingReentrantEnqueueByRefRecoveryReference struct {
	instance *classInstance
	value    runtime.Variant
	later    *recordingByRefRecoveryReference
	writes   int
}

func (r *panickingReentrantEnqueueByRefRecoveryReference) Read() (runtime.Variant, error) {
	return r.value.Clone(), nil
}

func (r *panickingReentrantEnqueueByRefRecoveryReference) Write(value runtime.Variant) error {
	r.writes++
	if r.writes == 1 {
		r.instance.byRefRecoveryMu.Lock()
		id := r.instance.nextHostByRefRecoveryIDLocked()
		r.instance.pendingByRefRecovery = append(r.instance.pendingByRefRecovery, &hostByRefRecovery{
			id: id, argumentIndex: 1, reference: r.later,
			original: runtime.Long(20), status: HostByRefCompensationPending,
		})
		r.instance.byRefRecoveryMu.Unlock()
		// Only the first attempt panics: a transient Host fault must leave a
		// retryable obligation, and the retry must be able to complete.
		panic("simulated Host callback panic after enqueue")
	}
	r.value = value.Clone()
	return nil
}

func TestBatchByRefRecoveryPreservesReentrantEnqueueWhenHostCallbackPanics(t *testing.T) {
	later := &recordingByRefRecoveryReference{value: runtime.Long(80)}
	first := &panickingReentrantEnqueueByRefRecoveryReference{
		value: runtime.Long(90), later: later,
	}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "ReentrantRecoveryEnqueuePanic"}},
		pendingByRefRecovery: []*hostByRefRecovery{{
			id: 1, argumentIndex: 0, reference: first,
			original: runtime.Long(10), status: HostByRefCompensationPending,
		}},
		nextByRefRecoveryID: 1,
	}
	first.instance = instance

	err := instance.RetryHostByRefCompensation()
	var panicErr *HostByRefCompensationPanicError
	if !errors.As(err, &panicErr) {
		t.Fatalf("first batch recovery error = %v, want HostByRefCompensationPanicError", err)
	}
	if panicErr.ArgumentIndex != 0 {
		t.Fatalf("panic argument index = %d, want 0", panicErr.ArgumentIndex)
	}
	if first.writes != 1 {
		t.Fatalf("original callback writes = %d, want exactly one attempt", first.writes)
	}
	if later.writes != 0 {
		t.Fatalf("newly enqueued callback writes = %d, want 0 during interrupted batch", later.writes)
	}

	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 2 {
		t.Fatalf("queue after callback panic = %+v, want original and reentrant obligations retained", tasks)
	}
	if tasks[0].ID != 1 || tasks[0].Status != HostByRefCompensationFailed ||
		tasks[0].FailureKind != HostByRefCompensationFailurePanic || tasks[0].Attempts != 1 {
		t.Fatalf("original task after panic = %+v, want task 1 Failed with panic classification", tasks[0])
	}
	if tasks[1].ID != 2 || tasks[1].Status != HostByRefCompensationPending || tasks[1].Attempts != 0 {
		t.Fatalf("reentrant task after panic = %+v, want task 2 Pending and unattempted", tasks[1])
	}
	if got, _ := later.value.Int64(); got != 80 {
		t.Fatalf("new Host value after interrupted batch = %d, want unchanged 80", got)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry both retained obligations after panic: %v", err)
	}
	if first.writes != 2 || later.writes != 1 {
		t.Fatalf("callback attempts after retry = %d/%d, want 2/1", first.writes, later.writes)
	}
	if got, _ := first.value.Int64(); got != 10 {
		t.Fatalf("original Host value after retry = %d, want 10", got)
	}
	if got, _ := later.value.Int64(); got != 20 {
		t.Fatalf("reentrant Host value after retry = %d, want 20", got)
	}
	if pending := instance.PendingHostByRefCompensations(); pending != 0 {
		t.Fatalf("pending recovery tasks after retry = %d, want 0", pending)
	}
}

// Source: internal/interpreter/class_byref_recovery_shared_host_lease_test.go
type sharedRecoveryHostState struct {
	value runtime.Variant
	acquires int
	releases int
	writes int
}

type sharedRecoveryHostReference struct {
	state *sharedRecoveryHostState
	releaseFailure error
}

func (r *sharedRecoveryHostReference) Read() (runtime.Variant, error) {
	return r.state.value.Clone(), nil
}

func (r *sharedRecoveryHostReference) Write(value runtime.Variant) error {
	r.state.writes++
	r.state.value = value.Clone()
	return nil
}

func (r *sharedRecoveryHostReference) AcquireArgumentRecoveryLease() (func() error, error) {
	r.state.acquires++
	// Each acquisition returns its own lease token even though the references
	// address the same underlying Host location.
	released := false
	return func() error {
		if released {
			return errors.New("lease token released more than once")
		}
		r.state.releases++
		if r.releaseFailure != nil {
			err := r.releaseFailure
			r.releaseFailure = nil
			return err
		}
		released = true
		return nil
	}, nil
}

func TestByRefRecoveryUsesIndependentLeaseTokensForSharedHostState(t *testing.T) {
	releaseFailure := errors.New("first shared-state lease release failed")
	state := &sharedRecoveryHostState{value: runtime.Long(100)}
	first := &sharedRecoveryHostReference{state: state, releaseFailure: releaseFailure}
	second := &sharedRecoveryHostReference{state: state}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "SharedHostRecoveryLease"}},
		pendingByRefRecovery: []*hostByRefRecovery{
			{
				id: 1, argumentIndex: 0, reference: first, original: runtime.Long(10),
				status: HostByRefCompensationFailed,
				failureKind: HostByRefCompensationFailureWriteError,
				recoveryLease: first,
			},
			{
				id: 2, argumentIndex: 1, reference: second, original: runtime.Long(20),
				status: HostByRefCompensationFailed,
				failureKind: HostByRefCompensationFailureWriteError,
				recoveryLease: second,
			},
		},
		nextByRefRecoveryID: 2,
	}

	err := instance.RetryHostByRefCompensation()
	if !errors.Is(err, releaseFailure) {
		t.Fatalf("shared-state batch error = %v, want first lease release failure", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 1 || tasks[0].ID != 1 || !tasks[0].RestoreCompleted || !tasks[0].RecoveryLeaseHeld {
		t.Fatalf("retained shared-state task = %+v, want only first task with completed restore and held lease", tasks)
	}
	if state.acquires != 2 || state.writes != 2 || state.releases != 2 {
		t.Fatalf("shared Host counts after batch = acquire %d, write %d, release %d; want 2/2/2",
			state.acquires, state.writes, state.releases)
	}
	if got, _ := state.value.Int64(); got != 20 {
		t.Fatalf("shared Host value after ordered restores = %d, want 20", got)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry first lease token: %v", err)
	}
	if state.acquires != 2 || state.writes != 2 || state.releases != 3 {
		t.Fatalf("shared Host counts after retry = acquire %d, write %d, release %d; want 2/2/3",
			state.acquires, state.writes, state.releases)
	}
	if got, _ := state.value.Int64(); got != 20 {
		t.Fatalf("shared Host value changed during lease-only retry = %d, want 20", got)
	}
}


func TestByRefRecoveryRetainsAllFailedIndependentLeasesForSharedHostState(t *testing.T) {
	firstReleaseFailure := errors.New("first shared-state recovery lease release failed")
	secondReleaseFailure := errors.New("second shared-state recovery lease release failed")
	state := &sharedRecoveryHostState{value: runtime.Long(900)}
	first := &sharedRecoveryHostReference{state: state, releaseFailure: firstReleaseFailure}
	second := &sharedRecoveryHostReference{state: state, releaseFailure: secondReleaseFailure}
	instance := &classInstance{
		class: &classDefinition{module: &ast.Module{Name: "SharedHostRecoveryMultipleLeaseFailures"}},
		pendingByRefRecovery: []*hostByRefRecovery{
			{
				id: 1, argumentIndex: 0, reference: first, original: runtime.Long(10),
				status: HostByRefCompensationFailed,
				failureKind: HostByRefCompensationFailureWriteError,
				recoveryLease: first,
			},
			{
				id: 2, argumentIndex: 1, reference: second, original: runtime.Long(20),
				status: HostByRefCompensationFailed,
				failureKind: HostByRefCompensationFailureWriteError,
				recoveryLease: second,
			},
		},
		nextByRefRecoveryID: 2,
	}

	err := instance.RetryHostByRefCompensation()
	if !errors.Is(err, firstReleaseFailure) || !errors.Is(err, secondReleaseFailure) {
		t.Fatalf("shared-state batch error = %v, want both independent lease release failures", err)
	}
	tasks := instance.HostByRefCompensationTasks()
	if len(tasks) != 2 {
		t.Fatalf("retained task count = %d, want 2", len(tasks))
	}
	for index, task := range tasks {
		if task.ID != uint64(index+1) || !task.RestoreCompleted || !task.RecoveryLeaseHeld ||
			task.FailureKind != HostByRefCompensationFailureReleaseError {
			t.Fatalf("retained task %d = %+v, want completed restore with independently held failed-release lease", index+1, task)
		}
	}
	if state.acquires != 2 || state.writes != 2 || state.releases != 2 {
		t.Fatalf("shared Host counts after first batch = acquire %d, write %d, release %d; want 2/2/2",
			state.acquires, state.writes, state.releases)
	}
	if got, _ := state.value.Int64(); got != 20 {
		t.Fatalf("shared Host value after ordered restores = %d, want 20", got)
	}

	if err := instance.RetryHostByRefCompensation(); err != nil {
		t.Fatalf("retry both retained shared-state lease tokens: %v", err)
	}
	if got := instance.PendingHostByRefCompensations(); got != 0 {
		t.Fatalf("pending recovery tasks after lease retries = %d, want 0", got)
	}
	if state.acquires != 2 || state.writes != 2 || state.releases != 4 {
		t.Fatalf("shared Host counts after retry = acquire %d, write %d, release %d; want 2/2/4",
			state.acquires, state.writes, state.releases)
	}
	if got, _ := state.value.Int64(); got != 20 {
		t.Fatalf("shared Host value changed during lease-only retries = %d, want 20", got)
	}
}
